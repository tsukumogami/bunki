package api

import (
	"context"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/lineage"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// LineageSlots is how many lineage reads, and so `niwa lineage list` runs,
// may be in flight at once across every workspace root. A read past that
// waits for a slot instead of being refused: the page asks for every root on
// the same tick, and a refusal would show a workspace as unreadable only
// because it has many neighbours.
const LineageSlots = 8

// LineageLimit is how long one lineage read may take from the moment it's
// asked for, the wait for a slot included, before its root answers
// unreadable. It's niwa's own limit for the run, so a read that got its slot
// at once is cut by whichever comes first.
const LineageLimit = niwarun.LineageTimeout

// LineageReader runs niwa's lineage listing in a workspace's folder.
// niwarun.Runner is the real one.
type LineageReader interface {
	Lineage(ctx context.Context, dir string) (niwarun.Result, error)
}

// lineageReads is the server's lineage state: the reader, the slots, and the
// read in flight per workspace root. Nothing is kept once a read is given.
type lineageReads struct {
	reader LineageReader

	// limit is LineageLimit, but for tests, which shorten it.
	limit time.Duration

	once  sync.Once
	slots chan struct{}

	// mu guards reading, the read in flight for each root.
	mu      sync.Mutex
	reading map[string]*lineageRead

	// joined, when set, is called each time a request joins a read already
	// in flight. Only tests set it, as with the task list's.
	joined func()
}

// lineageRead is one shared read of a root's lineage. entries and ok are set
// before done is closed and never after.
type lineageRead struct {
	done    chan struct{}
	entries []lineage.Entry
	ok      bool
}

// SetLineage has the server read lineage through r. Without it, every
// workspace's lineage answers unreadable and the list shows flat.
func (s *Server) SetLineage(r LineageReader) {
	s.lineageReads.reader = r
}

// lineageDoc answers which listed sessions of one workspace root were
// dispatched by which. The root must be, character for character, the
// workspace root of a session the list shows now: that is checked before
// anything runs, so the folder niwa is started in is always one niwa itself
// reported, never one a request made up. A root that only looks like a
// listed one (a trailing slash, a `..`, a second layer of percent-encoding)
// is not a listed one, and gets 404.
//
// That 404 is only for a session list that was read and doesn't hold the
// root. While the list itself can't be read, no root is known to be listed
// or not, so an absolute root gets the same 200 saying unreadable that a
// failed lineage read gives, and still nothing runs: a 404 there would tell
// the page the root is gone when the read only failed for now.
//
// Whatever goes wrong with niwa's side, a non-zero exit, output that isn't
// the document, no answer in time, is a 200 saying unreadable with no links,
// so one workspace's failure reads the same to the page however it failed
// and never touches another workspace's answer.
func (s *Server) lineageDoc(w http.ResponseWriter, r *http.Request) {
	root := r.URL.Query().Get("root")
	if root == "" || !filepath.IsAbs(root) {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	found, _, unread, ok := s.listFrom(r.Context(), s.lookupRead(r.Context()))
	if !ok {
		// The request ended before the list was read; nobody is there to
		// answer.
		return
	}
	doc := pagedata.Lineage{
		Schema:        pagedata.LineageSchema,
		WorkspaceRoot: root,
		Status:        pagedata.StatusUnreadable,
		Links:         []pagedata.LineageLink{},
	}
	listed := false
	for _, t := range found {
		if t.Entry.WorkspaceRoot == root {
			listed = true
			break
		}
	}
	if !listed {
		if unread {
			writeJSON(w, doc)
			return
		}
		http.Error(w, "no listed session has that workspace root", http.StatusNotFound)
		return
	}

	read := s.sharedLineage(r.Context(), root)
	select {
	case <-read.done:
	case <-r.Context().Done():
		return
	}
	if read.ok {
		// Each request joins niwa's entries to the list it read itself, so
		// the ids it answers are ids of the list that request saw.
		doc.Status = pagedata.StatusOK
		doc.Links = lineage.Join(read.entries, found, root)
	}
	writeJSON(w, doc)
}

// sharedLineage returns the lineage read in flight for root, starting one
// when there's none. Like the task list's shared read it runs under the
// server's context, not the request's, so the page that asked first going
// away doesn't fail the answer another is waiting on, and the server
// stopping cancels it. It's cleared before done is closed.
func (s *Server) sharedLineage(ctx context.Context, root string) *lineageRead {
	l := &s.lineageReads
	l.once.Do(func() { l.slots = make(chan struct{}, LineageSlots) })
	l.mu.Lock()
	if read := l.reading[root]; read != nil {
		l.mu.Unlock()
		if l.joined != nil {
			l.joined()
		}
		return read
	}
	read := &lineageRead{done: make(chan struct{})}
	if l.reading == nil {
		l.reading = map[string]*lineageRead{}
	}
	l.reading[root] = read
	l.mu.Unlock()

	ctx = context.WithoutCancel(ctx)
	if s.life != nil {
		ctx = s.life
	}
	limit := l.limit
	if limit == 0 {
		limit = LineageLimit
	}
	s.niwaReads.begin()
	go func() {
		defer s.niwaReads.end()
		defer func() {
			// As in sharedRead: a panic here would stop the server, so the
			// waiters get an unreadable answer instead.
			if recover() != nil {
				read.entries, read.ok = nil, false
			}
			l.mu.Lock()
			delete(l.reading, root)
			l.mu.Unlock()
			close(read.done)
		}()
		read.entries, read.ok = l.read(ctx, root, limit)
	}()
	return read
}

// read waits for a slot, runs niwa and parses what it printed. limit covers
// all of it.
func (l *lineageReads) read(ctx context.Context, root string, limit time.Duration) ([]lineage.Entry, bool) {
	if l.reader == nil {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	select {
	case l.slots <- struct{}{}:
		defer release(l.slots)
	case <-ctx.Done():
		return nil, false
	}
	if ctx.Err() != nil {
		// The slot and the limit arrived together; the limit wins, so a
		// read that's out of time never starts niwa.
		return nil, false
	}
	res, err := l.reader.Lineage(ctx, root)
	if err != nil || res.ExitCode != 0 {
		return nil, false
	}
	entries, err := lineage.Parse(res.Stdout)
	if err != nil {
		return nil, false
	}
	return entries, true
}
