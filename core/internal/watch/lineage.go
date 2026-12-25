package watch

import (
	"context"
	"time"

	"github.com/tsukumogami/bunki/core/internal/lineage"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/store"
)

// LineageSlots is how many lineage reads, and so `niwa lineage list` runs, may
// be under way at once across every workspace. A read past that waits for a
// slot instead of being refused: the page asks for every workspace on the same
// tick, and a refusal would show one as unreadable only because it has many
// neighbours.
const LineageSlots = 8

// LineageLimit is how long one lineage read may take from the moment it's asked
// for, the wait for a slot included, before it has failed. It's niwa's own
// limit for the run, so a read that got its slot at once is cut by whichever
// comes first.
const LineageLimit = niwarun.LineageTimeout

// tree is who started whom in one workspace.
type tree struct {
	run *runner[[]lineage.Entry]

	// entries are from the last read that worked.
	entries []lineage.Entry
}

// status is how the last read went. The Loop's lock is held.
func (t *tree) status() string {
	switch {
	case t.run.last == nil:
		return store.LineageNotRead
	case t.run.last.reason != "":
		return store.LineageFailed
	}
	return store.LineageRead
}

// SetLineage has the Loop read lineage through read, which runs niwa in the
// folder it's given. Without it, no workspace's lineage is ever read.
func (l *Loop) SetLineage(read func(ctx context.Context, root string) (niwarun.Result, error)) {
	l.readLineage = read
}

// Lineage reads who started whom in the workspace at root, from
// the last read while nothing says it could be different, or else sharing the read
// under way when it began after everything bunki did so far. read is false when
// it failed, and ok when ctx ended first. The folder is the one niwa runs in,
// so root has to be one niwa itself listed.
func (l *Loop) Lineage(ctx context.Context, root string) (entries []lineage.Entry, read, ok bool) {
	l.mu.Lock()
	t := l.tree(root)
	if last := t.run.last; last != nil && last.reason == "" && !t.run.signed && t.run.running == nil &&
		last.began == t.run.acts && l.ticking() && l.now().Sub(t.run.ended) <= RecentList {
		// The Loop has looked at its folder since and it hasn't moved.
		l.mu.Unlock()
		return last.answer, true, true
	}
	l.mu.Unlock()
	cur := t.run.get(ctx, false)
	if cur == nil {
		return nil, false, false
	}
	return cur.answer, cur.reason == "", true
}

// ticking says the Loop is running, so a sign would have been seen. Its lock is
// held.
func (l *Loop) ticking() bool { return l.ticks > 0 && l.now().Sub(l.last) <= jump }

// tree is the workspace's, made when it's first asked for. The Loop's lock is
// held.
func (l *Loop) tree(root string) *tree {
	t := l.trees[root]
	if t != nil {
		return t
	}
	t = &tree{}
	t.run = &runner[[]lineage.Entry]{
		l:      l,
		read:   func(ctx context.Context) ([]lineage.Entry, string) { return l.readTree(ctx, root) },
		failed: func(string) []lineage.Entry { return nil },
		took: func(cur *run[[]lineage.Entry]) {
			if cur.reason == "" {
				t.entries = cur.answer
			}
			l.publish()
		},
		joined: func() {
			if l.LineageJoined != nil {
				l.LineageJoined()
			}
		},
	}
	l.trees[root] = t
	return t
}

// readTree waits for a slot, runs niwa and reads what it printed, all within
// the limit.
func (l *Loop) readTree(ctx context.Context, root string) ([]lineage.Entry, string) {
	const failed = "niwa's lineage record couldn't be read"
	if l.readLineage == nil {
		return nil, failed
	}
	ctx, cancel := context.WithTimeout(ctx, l.LineageLimit)
	defer cancel()
	select {
	case l.slots <- struct{}{}:
		defer func() { <-l.slots }()
	case <-ctx.Done():
		return nil, failed
	}
	if ctx.Err() != nil {
		// The slot and the limit arrived together; the limit wins, so a read
		// that's out of time never starts niwa.
		return nil, failed
	}
	res, err := l.readLineage(ctx, root)
	if err != nil || res.ExitCode != 0 {
		return nil, failed
	}
	entries, err := lineage.Parse(res.Stdout)
	if err != nil {
		return nil, failed
	}
	return entries, ""
}

// signLineage is told that a workspace's lineage folder moved. On the first
// look at it only a folder written since the last read began is news. The
// Loop's lock is held.
func (l *Loop) signLineage(root string, first bool, written time.Time) {
	t := l.trees[root]
	if t == nil || first && t.run.covers(written) {
		return
	}
	t.run.signed = true
}
