package transcript

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"sync"

	"github.com/tsukumogami/bunki/core/internal/fsread"
)

// maxPolls is how many polled windows a pollCache keeps a reader for.
const maxPolls = 32

// pollCache keeps, for each window the page polls (?from=<start>), the
// reader as the last read of it left it and the offset that read stopped
// at, so the next poll reads only the lines written since. A poll runs the
// same reader over the same lines a read from the window's start would, so
// it answers the same window.
//
// An entry is used only while the record is the same file, no shorter than
// the offset, and the offset is still a line start; a harness record only
// grows, and anything else is read again from the window's start.
type pollCache struct {
	mu      sync.Mutex
	entries map[pollKey]*pollEntry
	uses    uint64
}

type pollKey struct {
	path, sessionID string
	start           int64
}

type pollEntry struct {
	info fs.FileInfo
	r    reader
	end  int64
	used uint64
}

func newPollCache() *pollCache {
	return &pollCache{entries: map[pollKey]*pollEntry{}}
}

// window assembles the window that starts at the cut start and runs to the
// end of the record at path, as assemble(path, sessionID, start, 0) does,
// reading only what the last poll of it didn't. A nil cache reads it whole.
func (c *pollCache) window(path, sessionID string, start int64) (window, bool, error) {
	if c == nil {
		return assemble(path, sessionID, start, 0)
	}
	info, err := fsread.Lstat(path)
	if err != nil {
		return assemble(path, sessionID, start, 0)
	}
	key := pollKey{path: path, sessionID: sessionID, start: start}
	r, at, hit := c.get(key, info)
	if !hit {
		var other bool
		r, other, err = openReader(path, sessionID, start, 0)
		switch {
		case err != nil:
			return window{start: start}, false, err
		case other:
			return window{start: start, otherSession: true}, true, nil
		}
		at = start
	}

	end := at
	caps := fsread.RecordCaps
	caps.MaxBytes -= at - start
	if caps.MaxBytes > 0 {
		end, err = fsread.LinesFrom(path, caps, at, r.line, r.omit)
	}
	if hit && errors.Is(err, fsread.ErrNotLineStart) {
		// The record changed under the kept reader: read it again.
		c.drop(key)
		return assemble(path, sessionID, start, 0)
	}
	win := window{start: start}
	switch {
	case err != nil:
		return win, false, err
	case r.otherSession:
		win.otherSession = true
		return win, true, nil
	case r.stale || !r.startSeen:
		return win, false, nil
	}
	c.put(key, info, r.clone(), end)
	r.closeTurn()
	win.items = r.items
	win.calls = r.calls
	win.end = end
	win.startTime = r.startTime
	win.endTime = r.stopTime
	return win, true, nil
}

// get returns a copy of the reader kept for key and the offset it stopped
// at, when the record, whose file info is info, is still the one it read.
func (c *pollCache) get(key pollKey, info fs.FileInfo) (reader, int64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[key]
	if e == nil || !os.SameFile(e.info, info) || info.Size() < e.end {
		return reader{}, 0, false
	}
	c.uses++
	e.used = c.uses
	return e.r.clone(), e.end, true
}

// put keeps r, which stopped at end, for key, unless a read that got
// further is kept already. Past maxPolls entries, the one used least
// recently goes.
func (c *pollCache) put(key pollKey, info fs.FileInfo, r reader, end int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.uses++
	if e := c.entries[key]; e != nil && os.SameFile(e.info, info) && e.end > end {
		e.used = c.uses
		return
	}
	c.entries[key] = &pollEntry{info: info, r: r, end: end, used: c.uses}
	if len(c.entries) <= maxPolls {
		return
	}
	var oldest pollKey
	least := c.uses + 1
	for k, e := range c.entries {
		if e.used < least {
			oldest, least = k, e.used
		}
	}
	delete(c.entries, oldest)
}

func (c *pollCache) drop(key pollKey) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, key)
}

// clone returns a copy of r that reading on doesn't share state with r.
func (r reader) clone() reader {
	out := r
	out.items = slices.Clone(r.items)
	out.calls = slices.Clone(r.calls)
	if b := r.turn.burst; b != nil {
		cb := *b
		cb.tools = slices.Clone(b.tools)
		out.turn.burst = &cb
	}
	if p := r.turn.pending; p != nil {
		cp := *p
		out.turn.pending = &cp
	}
	return out
}
