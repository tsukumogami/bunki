package watch

import (
	"context"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/store"
)

func (c *clocked) wantParent(when, id, parent string) {
	c.t.Helper()
	v, ok := c.store.Get(store.SessionKey(id))
	if !ok {
		c.t.Errorf("%s, the store has no %s", when, id)
		return
	}
	if got := v.(store.Session).Parent; got != parent {
		c.t.Errorf("%s, %s was started by %q, want %q", when, id, got, parent)
	}
}

func (c *clocked) wantLineage(when, root, status string) {
	c.t.Helper()
	v, _ := c.store.Get(store.LineageKey(root))
	if got, _ := v.(store.Lineage); got.Status != status {
		c.t.Errorf("%s, the lineage of %s is %q, want %q", when, root, got.Status, status)
	}
}

// A lineage read that fails marks its workspace's lineage alone, and who
// started whom stays.
func TestLineageFails(t *testing.T) {
	c := newClocked(t, listed("/one:a", "/one:b", "/two:c", "/two:d"))
	c.niwa.links = map[string][]string{"/one": {"s-b", "s-a"}, "/two": {"s-d", "s-c"}}
	c.List(context.Background())
	c.wantLineage("before any read", "/one", store.LineageNotRead)
	c.SetLineage(c.niwa.lineage)
	c.step(3*time.Second, false)
	c.wantLineage("once read", "/one", store.LineageRead)
	c.wantParent("once read", "d-b", "d-a")

	c.niwa.set(func() { c.niwa.broken["/one"] = true })
	c.Started()
	c.step(3*time.Second, false)
	c.wantLineage("once it failed", "/one", store.LineageFailed)
	c.wantLineage("once the other failed", "/two", store.LineageRead)
	c.wantParent("once it failed", "d-b", "d-a")
	c.wantParent("once the other failed", "d-d", "d-c")
	if l := c.listEntry(); l.OutOfDate != nil || len(l.StaleWorkspaces) != 0 {
		t.Errorf("a failed lineage read marks the list: %+v", l)
	}

	// It's tried again after a minute, and the one that worked isn't.
	_, one := c.niwa.counts("/one")
	_, two := c.niwa.counts("/two")
	c.step(50*time.Second, false)
	if _, after := c.niwa.counts("/one"); after != one {
		t.Errorf("a failed lineage read ran %d more times within a minute", after-one)
	}
	c.step(15*time.Second, false)
	if _, after := c.niwa.counts("/one"); after != one+1 {
		t.Errorf("a failed lineage read ran %d more times just after a minute, want 1", after-one)
	}
	if _, after := c.niwa.counts("/two"); after != two {
		t.Errorf("a lineage read that worked ran %d more times", after-two)
	}
}

// A lineage read begun before a start is thrown away and run again: whoever
// waits for it, and the store, get the new session's link.
func TestLineageBegunTooEarly(t *testing.T) {
	c := newClocked(t, listed("/ws:a", "/ws:b"))
	c.SetLineage(c.niwa.lineage)
	gate := make(chan struct{})
	c.niwa.treeGate = gate
	c.List(context.Background())
	c.tick()
	<-c.niwa.entered
	joined := make(chan struct{}, 1)
	c.LineageJoined = func() { joined <- struct{}{} }
	got := make(chan int, 1)
	go func() {
		entries, _, _ := c.Lineage(context.Background(), "/ws")
		got <- len(entries)
	}()
	<-joined

	c.niwa.set(func() { c.niwa.treeGate, c.niwa.links["/ws"] = nil, []string{"s-b", "s-a"} })
	c.Started()
	c.tick()
	c.settle()
	c.wantParent("with the older read held up", "d-b", "d-a")
	close(gate)
	if n := <-got; n != 1 {
		t.Errorf("whoever waited for the older read got %d links, want 1", n)
	}
	c.settle()
	c.wantParent("after the older read ended", "d-b", "d-a")
}

// A workspace's lineage goes with its last session.
func TestLineageOfNoSession(t *testing.T) {
	c := newClocked(t, listed("/one:a", "/two:b"))
	c.SetLineage(c.niwa.lineage)
	c.step(3*time.Second, false)
	c.niwa.set(func() { c.niwa.result = listed("/one:a", "/two:") })
	c.List(context.Background())
	if _, ok := c.store.Get(store.LineageKey("/two")); ok {
		t.Error("a workspace with no session keeps its lineage")
	}
	_, before := c.niwa.counts("/two")
	c.step(2*time.Minute, false)
	if _, after := c.niwa.counts("/two"); after != before {
		t.Errorf("the lineage of a workspace with no session was read %d more times", after-before)
	}
}
