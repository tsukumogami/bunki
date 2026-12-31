package store

import (
	"context"
	"slices"
	"strings"
)

// Interest is what a reader's windows show.
type Interest struct{ Windows []Window }

// Window is what one window shows. The store covers entries by Workspace and
// Open alone. Start, Record and Silent are for whoever reads the harness's
// files and commits what's found: how much of a conversation to read, and
// whether a window still answers.
type Window struct {
	// Workspace is the folder of the workspace it shows, as spelling settles it,
	// which is how the entries name it too. It's compared as plain text.
	Workspace string

	// Named is that workspace as the window itself names it, which may be by a
	// link. The reader is told which folder it was settled to. It's empty when
	// there's nobody to tell.
	Named string

	// Open is the id of the session whose conversation is open, or empty.
	Open string

	// Start is the place in the record from which the window holds the
	// conversation; nil when it holds none, since 0 is the record's first
	// place. Record is the Talk.Record that place is in. A start in another
	// record than the one now read counts as none.
	Start  *int64
	Record string

	// Silent is how many seconds ago the window last answered; 0 while it
	// answers.
	Silent int
}

// The kinds of line. A reader gives commits only; the feed adds the others.
const (
	LineHello  = "hello"
	LineCommit = "commit"
	LineBeat   = "beat"
)

// Line is one line of what a window is told.
type Line struct {
	Kind string `json:"kind"`

	// Feed is the feed's id, on a hello.
	Feed string `json:"feed,omitempty"`

	// Seq is the number of the last commit the line takes in. A commit line
	// without one is from a store that has had none.
	Seq uint64 `json:"seq,omitempty"`

	// Whole is set when the line carries everything the reader's interest
	// covers, and so replaces all that was sent before it.
	Whole bool `json:"whole,omitempty"`

	// Folders gives the folder of each workspace the windows show, by the name
	// the window has for it. The entries name a workspace by that folder. A name
	// niwa hasn't listed yet leads to itself. They replace the ones sent before,
	// and a line that isn't whole has them only when they changed.
	Folders map[string]string `json:"folders,omitempty"`

	// Put are the entries that are new or changed, but for conversations,
	// which are in Talks. Drop are the keys, in order, that are gone or that
	// the interest no longer covers.
	Put   map[Key]Value `json:"put,omitempty"`
	Talks map[Key]Tail  `json:"talks,omitempty"`
	Drop  []Key         `json:"drop,omitempty"`
}

// Tail is a conversation as a reader is sent it: the first Keep items it was
// last sent still stand, and Items are all that follow them now.
type Tail struct {
	// Head is the conversation without its items.
	Head  Talk       `json:"head"`
	Keep  int        `json:"keep"`
	Items []TalkItem `json:"items"`
}

// Reader gives one feed the entries its interest covers, as they change. It
// holds no values and no list of changes, only the number each entry had when
// it was sent, so a reader that falls behind costs no more than one that
// doesn't, and gets the latest values once. A Reader that's no longer used
// needs no closing.
type Reader struct {
	store *Store

	// The store's lock guards the rest.
	covers coverage

	// sent holds, for each entry the reader has been sent and that hasn't
	// been dropped since, its number then.
	sent map[Key]uint64

	// folders are the Line.Folders it was last sent.
	folders map[string]string

	// whole is set when the next line carries everything.
	whole bool
}

// Reader makes a reader. Its first line is whole and is there at once, also
// when there's nothing in it.
func (s *Store) Reader(in Interest) *Reader {
	return &Reader{store: s, covers: coverageOf(in), sent: map[Key]uint64{}, whole: true}
}

// SetInterest replaces what the reader's windows show. When the store holds an
// entry that this newly covers, the next line is whole. When it only covers
// less, the next line drops what's no longer covered. It may be called while
// Next waits.
//
// A whole line sends every open conversation again from its first item, which
// opening a session or changing workspace costs. In return the other end
// starts over from it, and never adds to something it may not hold.
func (r *Reader) SetInterest(in Interest) {
	covers := coverageOf(in)
	s := r.store
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range s.entries {
		if s.covered(covers, k) && !s.covered(r.covers, k) {
			r.whole = true
			break
		}
	}
	r.covers = covers
	s.wake()
}

// Next returns the next line, waiting until there's one. Everything committed
// since the last line is in it, each entry once with its latest value. It
// fails only with the context's error. One goroutine at a time calls it.
func (r *Reader) Next(ctx context.Context) (Line, error) {
	for {
		if err := ctx.Err(); err != nil {
			return Line{}, err
		}
		line, news := r.take()
		if news == nil {
			return line, nil
		}
		select {
		case <-ctx.Done():
		case <-news:
		}
	}
}

// take makes the line of all that differs from what the reader was sent, and
// counts it as sent. When nothing does, it returns what to wait on instead.
func (r *Reader) take() (Line, <-chan struct{}) {
	s := r.store
	s.mu.Lock()
	defer s.mu.Unlock()

	line := Line{Kind: LineCommit, Seq: s.seq, Whole: r.whole, Put: map[Key]Value{}, Talks: map[Key]Tail{}}
	if r.whole {
		clear(r.sent)
	}
	for k := range r.sent {
		if s.entries[k] == nil || !s.covered(r.covers, k) {
			line.Drop = append(line.Drop, k)
			delete(r.sent, k)
		}
	}
	slices.Sort(line.Drop)
	for k, e := range s.entries {
		last, sent := r.sent[k]
		if sent && last == e.seq || !s.covered(r.covers, k) {
			continue
		}
		if talk, ok := e.value.(Talk); ok {
			line.Talks[k] = e.tail(talk, last)
		} else {
			line.Put[k] = e.value
		}
		r.sent[k] = e.seq
	}
	if r.whole || !sameFolders(r.folders, r.covers.folders) {
		line.Folders = r.covers.folders
	}
	if !r.whole && len(line.Folders)+len(line.Put)+len(line.Talks)+len(line.Drop) == 0 {
		return Line{}, s.news
	}
	r.whole, r.folders = false, r.covers.folders
	return line, nil
}

// sameFolders says whether two maps lead the same names to the same folders.
func sameFolders(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for name, folder := range a {
		if other, ok := b[name]; !ok || other != folder {
			return false
		}
	}
	return true
}

// tail is the conversation for a reader last sent it at the commit last, or
// never when that's 0. A position whose number is no higher was there then and
// hasn't changed since. An item that changed and changed back in between is
// sent again, since the reader keeps a number and not the items it was sent.
func (e *entry) tail(talk Talk, last uint64) Tail {
	keep := 0
	for keep < len(e.changed) && e.changed[keep] <= last {
		keep++
	}
	items := append([]TalkItem{}, talk.Items[keep:]...)
	talk.Items = nil
	return Tail{Head: talk, Keep: keep, Items: items}
}

// coverage is an Interest as the keys are held against it.
type coverage struct {
	windows    bool
	workspaces map[string]bool
	open       map[string]bool
	folders    map[string]string // Line.Folders, never changed once made
}

func coverageOf(in Interest) coverage {
	c := coverage{windows: len(in.Windows) > 0, workspaces: map[string]bool{}, open: map[string]bool{}, folders: map[string]string{}}
	for _, w := range in.Windows {
		if w.Named != "" {
			c.folders[w.Named] = w.Workspace
		}
		if w.Workspace != "" {
			c.workspaces[w.Workspace] = true
		}
		if w.Open != "" {
			c.open[w.Open] = true
		}
	}
	return c
}

// covered says whether a key is part of what the windows show: the list, the
// sessions of the workspaces they show with those workspaces' lineage, needs
// and raisers, and the open sessions with their conversations and steps. The
// needs of a tree and its raisers belong to its top session's workspace, so
// they're covered only while the store holds that session. The lock is held.
func (s *Store) covered(c coverage, k Key) bool {
	kind, rest := k.split()
	switch kind {
	case kindList:
		return c.windows
	case kindSession:
		return c.open[rest] || c.workspaces[s.workspaceOf(rest)]
	case kindTalk, kindSteps:
		return c.open[rest]
	case kindNeeds:
		return c.workspaces[s.workspaceOf(rest)]
	case kindRaiser:
		top, _, _ := strings.Cut(rest, "/")
		return c.workspaces[s.workspaceOf(top)]
	case kindLineage:
		return c.workspaces[rest]
	}
	return false
}

// workspaceOf is the workspace of a session the store holds, or empty. No
// interest covers the empty workspace, so the needs and raisers of a tree whose
// top session the store doesn't hold are never sent. The lock is held.
func (s *Store) workspaceOf(id string) string {
	e := s.entries[SessionKey(id)]
	if e == nil {
		return ""
	}
	return e.value.(Session).WorkspaceRoot
}
