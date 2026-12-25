// Package signals reads koto's change signal: the file koto appends a line to
// for each command that wrote something bunki may be showing. A Watcher looks at
// it four times a second and says what the new lines touch, so bunki asks koto
// again only then.
//
// A line says only "look again"; nothing in it is ever shown, logged, believed
// or used as a path. What the Watcher can't follow, a file cut short, replaced or
// holding a line it doesn't know, is a change of everything.
//
// koto leaves no sign that it's alive when nothing changes, so a quiet file and
// one koto no longer writes to look the same. Only a file that was there and
// isn't, or can't be read, is said to be out of date.
package signals

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
)

// Tick is how often the file is looked at. A look at one that hasn't moved is
// one stat.
const Tick = 250 * time.Millisecond

// askAgain is how long a koto that writes no signal is left before it's asked
// again where one is, for the day it's updated.
const askAgain = time.Minute

// slept is how much time between two looks means the computer slept: a line may
// have been written and cut again, so everything is asked afresh.
const slept = 5 * time.Second

// caps bound what one look reads. koto cuts the file at 256 KiB and writes no
// line over 4 KiB.
var caps = fsread.Caps{MaxBytes: 1 << 20, MaxLine: 8 << 10}

// version is the version of koto's lines this package reads.
const version = 1

// PathIn is where koto says it writes its changes, from what `koto session dir
// --json` printed, and "" when that koto writes none this package can read.
func PathIn(answer []byte) string {
	var doc struct {
		Changes struct {
			Version int    `json:"version"`
			Path    string `json:"path"`
		} `json:"changes"`
	}
	if json.Unmarshal(answer, &doc) != nil || doc.Changes.Version != version {
		return ""
	}
	if p := doc.Changes.Path; filepath.IsAbs(p) && filepath.Clean(p) == p {
		return p
	}
	return ""
}

// Kinds are which of a session's reads could answer differently.
type Kinds struct {
	Question bool
	Wait     bool
	Mode     bool
	// Session is one that was made, linked, moved or removed: any read.
	Session bool
	Step    bool
}

// Change is one koto session a command changed.
type Change struct {
	Session string
	Kinds   Kinds

	// Anchors hold the session, and Above are the others whose open questions
	// can include it. With none of either it's in no anchor's tree.
	Anchors []string
	Above   []string

	// Raisers are the sessions whose needs the written answers are for.
	Raisers []string

	// Dir is the folder its run works in, "" when koto didn't say.
	Dir string
}

// State is whether the signals can be relied on.
type State int

// The states.
const (
	// Never is a file that hasn't been seen since the Watcher began: this koto
	// writes none, so whoever would wait for a signal has to ask on a timer.
	Never State = iota
	// Following is a file being read.
	Following
	// Lost is one that was being read and can't be any more.
	Lost
)

// Watcher follows the file Find names.
type Watcher struct {
	// Find asks koto where the file is, "" when it writes none. It's called
	// until it names one, then never again.
	Find func(ctx context.Context) string

	// Changed is told what new lines touch, or with all set, that anything may
	// have changed. It's called from Run's goroutine, before State says
	// Following again after Lost.
	Changed func(changes []Change, all bool)

	// Now is the clock; nil is time.Now.
	Now func() time.Time

	mu     sync.Mutex
	state  State
	since  time.Time
	reason string

	// The rest is only Look's. info is the file as last read, last the last
	// line read of it and lastAt where that starts, which is where the next look
	// reads from: a file koto cut and wrote again has another line there.
	path   string
	asked  time.Time
	looked time.Time
	info   fs.FileInfo
	last   []byte
	lastAt int64
}

// State is how the signals stand and, while they're Lost, since when and why.
func (w *Watcher) State() (state State, since time.Time, reason string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.state, w.since, w.reason
}

// Run looks at the file until ctx ends.
func (w *Watcher) Run(ctx context.Context) {
	t := time.NewTicker(Tick)
	defer t.Stop()
	for {
		w.Look(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Look reads what's new. Run calls it; a test may in its place.
func (w *Watcher) Look(ctx context.Context) {
	// Round strips the clock that stands still while the computer sleeps.
	now := w.now().Round(0)
	if w.path == "" {
		if !w.asked.IsZero() && now.Sub(w.asked) < askAgain && !now.Before(w.asked) {
			return
		}
		w.asked = now
		if w.path = w.Find(ctx); w.path == "" {
			return
		}
	}
	if gap := now.Sub(w.looked); !w.looked.IsZero() && (gap > slept || gap < 0) {
		w.info = nil
	}
	w.looked = now

	info, err := fsread.Lstat(w.path)
	if err == nil {
		err = ownFile(info)
	}
	if err != nil {
		w.lose(err)
		return
	}
	before := w.info
	fresh := before == nil || !os.SameFile(before, info) || info.Size() < before.Size()
	if !fresh && info.Size() == before.Size() && info.ModTime().Equal(before.ModTime()) {
		return
	}
	at := w.lastAt
	if fresh {
		at, w.last = 0, nil
	}
	// Until the line last read is met again where it was, the file is another.
	met := fresh || w.last == nil
	var changes []Change
	all, other := fresh, false
	_, err = fsread.LinesFrom(w.path, caps, at, func(line []byte, start int64) bool {
		if !met {
			met = true
			other = !bytes.Equal(line, w.last)
			return !other
		}
		if len(line) == 0 {
			return true
		}
		w.last, w.lastAt = bytes.Clone(line), start
		some, more := parse(line)
		changes = append(changes, some...)
		all = all || more
		return true
	}, func(int64) bool { all = true; return true })
	if errors.Is(err, fsread.ErrNotLineStart) || other {
		// The next look reads it from the start.
		w.info = nil
		return
	}
	if err != nil {
		w.lose(err)
		return
	}
	w.info = info
	if all {
		changes = nil
	}
	if all || len(changes) > 0 {
		w.Changed(changes, all)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.state, w.since, w.reason = Following, time.Time{}, ""
}

func (w *Watcher) now() time.Time {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now()
}

// errNotOwn is a file someone else could have written.
var errNotOwn = errors.New("not the person's own file")

// ownFile refuses what isn't a file of the person's that only they can write:
// another's lines could have bunki run koto over and over.
func ownFile(info fs.FileInfo) error {
	if !info.Mode().IsRegular() {
		return fsread.ErrNotRegular
	}
	if !fsread.OwnedAlone(info) {
		return errNotOwn
	}
	// A stat works on a file whose reading is refused.
	if info.Mode().Perm()&0o400 == 0 {
		return fs.ErrPermission
	}
	return nil
}

// lose notes that the file can't be read. One that never could is a koto that
// has written none yet.
func (w *Watcher) lose(err error) {
	w.info = nil
	now := w.now()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.state != Following {
		return
	}
	w.state, w.since = Lost, now
	switch {
	case errors.Is(err, fs.ErrNotExist):
		w.reason = "koto's record of changes is gone"
	case errors.Is(err, fs.ErrPermission):
		w.reason = "koto's record of changes can't be opened"
	case errors.Is(err, errNotOwn):
		w.reason = "koto's record of changes can be written by someone else"
	default:
		w.reason = "koto's record of changes can't be read"
	}
}

// parse reads one line. more says anything may have changed: koto said so, or
// the line isn't one this package knows.
func parse(line []byte) (changes []Change, more bool) {
	var doc struct {
		V       int  `json:"v"`
		More    bool `json:"more"`
		Changes []struct {
			Session string   `json:"session"`
			Kinds   []string `json:"kinds"`
			Anchors []string `json:"anchors"`
			Above   []string `json:"above"`
			Raisers []string `json:"raisers"`
			Dir     string   `json:"dir"`
		} `json:"changes"`
	}
	if json.Unmarshal(line, &doc) != nil || doc.V != version || doc.More || len(doc.Changes) == 0 {
		return nil, true
	}
	for _, c := range doc.Changes {
		out := Change{Session: c.Session, Anchors: c.Anchors, Above: c.Above, Raisers: c.Raisers, Dir: c.Dir}
		for _, k := range c.Kinds {
			switch k {
			case "question":
				out.Kinds.Question = true
			case "wait":
				out.Kinds.Wait = true
			case "mode":
				out.Kinds.Mode = true
			case "step":
				out.Kinds.Step = true
			case "session":
				out.Kinds.Session = true
			default:
				return nil, true
			}
		}
		if c.Session == "" || out.Kinds == (Kinds{}) {
			return nil, true
		}
		changes = append(changes, out)
	}
	return changes, false
}
