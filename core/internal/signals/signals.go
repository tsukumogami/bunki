// Package signals reads koto's change signal: the file koto appends a line to
// each time it writes something bunki may be showing. A Watcher looks at it four
// times a second and says what the new lines touch, so bunki asks koto again
// only then. It starts no process.
//
// A line says only "look again"; nothing in it is ever shown or believed. What
// the Watcher can't follow, a file cut short, replaced or holding a line it
// doesn't know, is a change of everything.
//
// koto leaves no sign that it's alive when nothing changes, so a quiet file and
// one koto no longer writes to look the same. Only a file that was there and
// isn't, or can't be read, is said to be out of date.
package signals

import (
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

// caps bound what one look reads. koto cuts the file at 256 KB, and its lines
// are a few hundred bytes.
var caps = fsread.Caps{MaxBytes: 4 << 20, MaxLine: 16 << 10}

// PathUnder is where koto keeps the file for a person whose home is home. koto
// runs without KOTO_HOME or KOTO_SESSIONS_BASE under bunki (niwarun.Env), so it
// reads the sessions there too.
func PathUnder(home string) string {
	return filepath.Join(home, ".koto", "sessions", ".changes")
}

// The kinds of change koto names.
const (
	Need = "need"
	Wait = "wait"
	Mode = "mode"
	Tree = "tree"
	Run  = "run"
)

// Change is one line: which kind of thing changed, in which koto session, the
// anchors that session is held by, and for an answer to a need the id of the
// session that raised it.
type Change struct {
	Kind    string
	Session string
	Anchors []string
	Target  string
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

// Watcher follows the file at Path.
type Watcher struct {
	Path string

	// Changed is told what new lines touch, or with all set, that anything may
	// have changed. It's called from Run's goroutine, before State says
	// Following again after Lost.
	Changed func(changes []Change, all bool)

	// Now is the clock Since is told by; nil is time.Now.
	Now func() time.Time

	mu     sync.Mutex
	state  State
	since  time.Time
	reason string

	// info and at are the file as last read, and how far. Only look uses them.
	info fs.FileInfo
	at   int64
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
		w.Look()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Look reads what's new. Run calls it; a test may in its place.
func (w *Watcher) Look() {
	info, err := fsread.Lstat(w.Path)
	if err == nil && !info.Mode().IsRegular() {
		err = fsread.ErrNotRegular
	}
	if err != nil {
		w.lose(err)
		return
	}
	before, at := w.info, w.at
	fresh := before == nil || !os.SameFile(before, info) || info.Size() < at
	if !fresh && info.Size() == before.Size() && info.ModTime().Equal(before.ModTime()) {
		// A stat works on a file whose reading is refused, so one just made
		// unreadable is noticed here by its mode.
		if info.Mode().Perm()&0o400 == 0 {
			w.lose(fs.ErrPermission)
		}
		return
	}
	if fresh {
		at = 0
	}
	var changes []Change
	all := fresh
	end, err := fsread.LinesFrom(w.Path, caps, at, func(line []byte, _ int64) bool {
		if c, ok := parse(line); ok {
			changes = append(changes, c)
		} else {
			all = true
		}
		return true
	}, func(int64) bool { all = true; return true })
	if errors.Is(err, fsread.ErrNotLineStart) {
		// The file was cut and has grown past where it had been read to. The
		// next look reads it from the start.
		w.info, w.at = nil, 0
		return
	}
	if err != nil {
		w.lose(err)
		return
	}
	w.info, w.at = info, end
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

// lose notes that the file can't be read. One that never could is a koto that
// writes none.
func (w *Watcher) lose(err error) {
	w.info, w.at = nil, 0
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.state != Following {
		return
	}
	now := time.Now
	if w.Now != nil {
		now = w.Now
	}
	w.state, w.since = Lost, now()
	switch {
	case errors.Is(err, fs.ErrNotExist):
		w.reason = "koto's record of changes is gone"
	case errors.Is(err, fs.ErrPermission):
		w.reason = "koto's record of changes can't be opened"
	default:
		w.reason = "koto's record of changes can't be read"
	}
}

func parse(line []byte) (Change, bool) {
	var doc struct {
		V       int      `json:"v"`
		Kind    string   `json:"kind"`
		Session string   `json:"session"`
		Anchors []string `json:"anchors"`
		Target  string   `json:"target"`
	}
	if json.Unmarshal(line, &doc) != nil || doc.V != 1 || doc.Session == "" {
		return Change{}, false
	}
	switch doc.Kind {
	case Need, Wait, Mode, Tree, Run:
		return Change{Kind: doc.Kind, Session: doc.Session, Anchors: doc.Anchors, Target: doc.Target}, true
	}
	return Change{}, false
}
