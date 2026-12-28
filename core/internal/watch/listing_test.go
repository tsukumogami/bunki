package watch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/spelling"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// Before niwa has answered, the store says bunki waits for it, and after, what
// niwa listed.
func TestFirstListing(t *testing.T) {
	c := newClocked(t, listed("/ws:a", "/ws:b"))
	release := c.niwa.hold()
	defer release()
	c.tick()
	if l := c.listEntry(); !l.Waiting || l.OutOfDate != nil || len(l.Sessions) != 0 {
		t.Errorf("before niwa's first answer the list reads %+v, want one that waits for niwa", l)
	}
	release()
	c.settle()
	if l := c.listEntry(); l.Waiting || l.OutOfDate != nil {
		t.Errorf("after niwa's first answer the list reads %+v", l)
	}
	c.wantSessions("after niwa's first answer", "d-a", "d-b")
}

// A listing that fails keeps the sessions, says since when they're out of date
// and why, and is tried again 5 seconds later, sign or no sign.
func TestListingFails(t *testing.T) {
	c := newClocked(t, listed("/ws:a"))
	c.step(3*time.Second, false)
	since := stamped(c.now())
	c.niwa.set(func() { c.niwa.result = failing("the registry is locked") })
	c.Sent()
	c.tick()
	c.settle()
	outOfDate := func(when string) {
		t.Helper()
		l := c.listEntry()
		if l.OutOfDate == nil || l.OutOfDate.Since != since || l.OutOfDate.Reason != "the registry is locked" {
			t.Errorf("%s, the list is out of date: %+v, want since %s for the registry", when, l.OutOfDate, since)
		}
		c.wantSessions(when, "d-a")
	}
	outOfDate("after a listing failed")

	c.Loop.mu.Lock()
	c.list.signed = true
	c.Loop.mu.Unlock()
	c.jump(Tick)
	c.step(5*time.Second-2*Tick, false)
	if lists, _ := c.niwa.counts(""); lists != 2 {
		t.Errorf("inside 5 seconds of a failure, %d listings ran, want 2", lists)
	}
	c.step(3*Tick, false)
	if lists, _ := c.niwa.counts(""); lists != 3 {
		t.Errorf("5 seconds after a failure, %d listings ran, want 3", lists)
	}
	outOfDate("after a second one failed")

	c.niwa.set(func() { c.niwa.result = listed("/ws:b") })
	c.step(5*time.Second+Tick, false)
	if l := c.listEntry(); l.OutOfDate != nil {
		t.Errorf("once niwa answered again, the list is out of date: %+v", l.OutOfDate)
	}
	c.wantSessions("once niwa answered again", "d-b")
}

// A listing that runs 10 seconds has failed, though it hasn't come back: the
// next one starts 5 seconds later, and what the old one says counts for
// nothing.
func TestListingHangs(t *testing.T) {
	c := newClocked(t, listed("/ws:a"))
	c.step(3*time.Second, false)
	c.niwa.set(func() { c.niwa.result = listed("/ws:late") })
	c.niwa.hold()
	c.Sent()
	c.tick()
	<-c.niwa.entered
	c.jump(Tick)
	c.step(10*time.Second-2*Tick, true)
	if l := c.listEntry(); l.OutOfDate != nil {
		t.Errorf("inside 10 seconds, the list is out of date: %+v", l.OutOfDate)
	}
	c.step(2*Tick, true)
	if l := c.listEntry(); l.OutOfDate == nil || l.OutOfDate.Reason != "niwa didn't answer in 10 seconds" {
		t.Errorf("after 10 seconds, the list is out of date: %+v", l.OutOfDate)
	}
	c.wantSessions("after 10 seconds", "d-a")

	gate := c.niwa.gate
	c.niwa.set(func() { c.niwa.gate, c.niwa.result = nil, listed("/ws:a", "/ws:b") })
	c.step(5*time.Second-2*Tick, false)
	if lists, _ := c.niwa.counts(""); lists != 2 {
		t.Errorf("inside 5 seconds of giving the second up, %d listings ran, want 2", lists)
	}
	c.step(3*Tick, false)
	if lists, _ := c.niwa.counts(""); lists != 3 {
		t.Errorf("%d listings ran, want a third 5 seconds after the second was given up", lists)
	}
	if l := c.listEntry(); l.OutOfDate != nil {
		t.Errorf("once niwa answered again, the list is out of date: %+v", l.OutOfDate)
	}
	close(gate)
	if !c.WaitReads(context.Background()) {
		t.Fatal("the listing that hung never ended")
	}
	c.wantSessions("after the listing that hung ended", "d-a", "d-b")
}

// A listing begun before niwa answered a start, a removal or a send is thrown
// away and run again, whoever waits for it.
func TestListingBegunTooEarly(t *testing.T) {
	for name, act := range map[string]func(*clocked){
		"a start":   func(c *clocked) { c.Started() },
		"a send":    func(c *clocked) { c.Sent() },
		"a removal": func(c *clocked) { c.RemovalEnded("d-b", niwarun.Removed) },
	} {
		t.Run(name, func(t *testing.T) {
			c := newClocked(t, listed("/ws:a", "/ws:b"))
			c.step(3*time.Second, false)
			release := c.niwa.hold()
			defer release()
			got := make(chan *Listing, 1)
			go func() { got <- c.List(context.Background()) }()
			<-c.niwa.entered

			c.niwa.set(func() { c.niwa.result = listed("/ws:a", "/ws:c") })
			act(c)
			release()
			l := <-got
			if s := l.Result.Sessions; len(s) != 2 || s[1].DispatchID != "d-c" {
				t.Errorf("whoever waited got %+v, want what niwa lists since", s)
			}
			c.wantSessions("after the newer listing", "d-a", "d-c")
			if lists, _ := c.niwa.counts(""); lists != 3 {
				t.Errorf("%d listings ran, want 3", lists)
			}
		})
	}
}

// A run of acts can't keep the list from ever being read: after two listings
// thrown away the next one stands, but for a session removed meanwhile, and
// another follows it.
func TestListingUnderASteadyRunOfActs(t *testing.T) {
	c := newClocked(t, listed("/ws:a", "/ws:b"))
	c.niwa.hold()
	for i := range maxThrown + 1 {
		c.tick()
		<-c.niwa.entered
		if i == maxThrown {
			break
		}
		gate := c.niwa.gate
		c.niwa.set(func() { c.niwa.gate = make(chan struct{}) })
		c.Sent()
		close(gate)
	}
	c.RemovalEnded("d-b", niwarun.Removed)
	gate := c.niwa.gate
	c.niwa.set(func() { c.niwa.gate, c.niwa.result = nil, listed("/ws:a", "/ws:c") })
	close(gate)
	c.settle()
	c.wantSessions("after the listing that stands", "d-a")
	c.tick()
	c.settle()
	c.wantSessions("after the one that follows", "d-a", "d-c")
}

// A session niwa removed is gone from every lookup at once, and one niwa gave
// no readable answer about isn't acted on until a listing has said.
func TestRemovalEnds(t *testing.T) {
	c := newClocked(t, listed("/ws:a", "/ws:b"))
	c.step(3*time.Second, false)
	c.niwa.set(func() { c.niwa.result = listed("/ws:b") })

	c.RemovalEnded("d-a", niwarun.Removed)
	if _, found := c.Session("d-a"); found != NotYet {
		t.Errorf("a removed session is %v at once, want not listed yet", found)
	}
	c.wantSessions("right after a removal", "d-b")
	if _, found := c.ForAct(context.Background(), "d-a"); found != NotListed {
		t.Errorf("an act on a removed session finds it %v, want not listed", found)
	}

	c.RemovalEnded("d-b", niwarun.Refused)
	if _, found := c.ForAct(context.Background(), "d-b"); found != Listed {
		t.Errorf("an act on a session niwa wouldn't remove finds it %v, want listed", found)
	}
	if lists, _ := c.niwa.counts(""); lists != 2 {
		t.Errorf("%d listings ran, want 2: a refusal needs none", lists)
	}
	c.niwa.set(func() { c.niwa.result = listed("/ws:") })
	c.RemovalEnded("d-b", niwarun.Unreadable)
	if _, found := c.ForAct(context.Background(), "d-b"); found != NotListed {
		t.Errorf("an act on a session niwa may have removed finds it %v, want not listed", found)
	}
}

// A session niwa may have removed isn't acted on while its workspace can't be
// read either: a listing that says nothing of the session hasn't said it's
// still there.
func TestRemovalEndsWithItsWorkspaceUnread(t *testing.T) {
	ctx := context.Background()
	c := newClocked(t, listed("/one:a", "/one:b", "/two:c"))
	c.List(ctx)
	unread := listed("/two:c")
	unread.Workspaces = append(unread.Workspaces, tasks.Workspace{Root: "/one", State: tasks.WorkspaceSessionsUnreadable})
	c.niwa.set(func() { c.niwa.result = unread })
	c.RemovalEnded("d-b", niwarun.Unreadable)
	for range 2 {
		if _, found := c.ForAct(ctx, "d-b"); found != WorkspaceUnread {
			t.Errorf("with its workspace unread, an act on a session niwa may have removed finds it %v, want a workspace unread", found)
		}
		if _, found := c.BySession(ctx, "s-b"); found != WorkspaceUnread {
			t.Errorf("with its workspace unread, a permission request of a session niwa may have removed finds it %v, want a workspace unread", found)
		}
	}
	if _, found := c.ForAct(ctx, "d-a"); found != Listed {
		t.Errorf("with its workspace unread, an act on another session finds it %v, want listed", found)
	}
	c.niwa.set(func() { c.niwa.result = listed("/one:a", "/one:b", "/two:c") })
	if _, found := c.ForAct(ctx, "d-b"); found != Listed {
		t.Errorf("once niwa lists it again, an act on the session finds it %v, want listed", found)
	}

	// One niwa said it removed stays out, whatever can't be read, but an act
	// on it finds its own workspace unread until that one reads again.
	c.niwa.set(func() { c.niwa.result = unread })
	c.RemovalEnded("d-b", niwarun.Removed)
	if _, found := c.ForAct(ctx, "d-b"); found != WorkspaceUnread {
		t.Errorf("with its workspace unread, an act on a removed session finds it %v, want a workspace unread", found)
	}
	c.wantSessions("with the removed session's workspace unread", "d-a", "d-c")
}

// A session bunki has listed goes by its own workspace once it's gone: another
// that can't be read says nothing of it. One bunki never listed may be in any.
func TestAGoneSessionGoesByItsOwnWorkspace(t *testing.T) {
	ctx := context.Background()
	unread := func(root string, sessions ...string) tasks.SourceResult {
		res := listed(sessions...)
		res.Workspaces = append(res.Workspaces, tasks.Workspace{Root: root, State: tasks.WorkspaceMidRefresh})
		return res
	}
	for name, end := range map[string]func(*clocked){
		"niwa removed it":              func(c *clocked) { c.RemovalEnded("d-b", niwarun.Removed) },
		"niwa may have removed it":     func(c *clocked) { c.RemovalEnded("d-b", niwarun.Unreadable) },
		"niwa just stopped listing it": func(*clocked) {},
	} {
		t.Run(name, func(t *testing.T) {
			c := newClocked(t, listed("/one:a", "/one:b", "/two:c"))
			c.List(ctx)
			look := func(when string, want Found) {
				t.Helper()
				if _, found := c.ForAct(ctx, "d-b"); found != want {
					t.Errorf("%s, an act on it finds it %v, want %v", when, found, want)
				}
				if _, found := c.BySession(ctx, "s-b"); found != want {
					t.Errorf("%s, a permission request of it finds it %v, want %v", when, found, want)
				}
			}
			c.niwa.set(func() { c.niwa.result = unread("/two", "/one:a") })
			end(c)
			c.List(ctx)
			for range 2 {
				look("with another workspace unread", NotListed)
			}
			if _, found := c.ForAct(ctx, "d-never"); found != WorkspaceUnread {
				t.Errorf("with a workspace unread, an act on a session never listed finds it %v, want a workspace unread", found)
			}
			c.niwa.set(func() { c.niwa.result = unread("/one", "/two:c") })
			c.List(ctx)
			look("with its own workspace unread", WorkspaceUnread)
		})
	}
}

// When a folder above a workspace can't be searched, niwa can't follow a link to
// it and names it by the path it was registered with, which isn't the one its
// sessions were listed under. A session whose workspace the listing doesn't name
// may so be in any unread one: it stays known, and one that's gone isn't said to
// be. Once the listing names its workspace again, that's the only one it goes by.
func TestASessionWhoseWorkspaceIsNamedAnotherWay(t *testing.T) {
	ctx := context.Background()
	c := newClocked(t, listed("/real:a", "/real:b", "/two:c"))
	c.List(ctx)
	c.RemovalEnded("d-b", niwarun.Removed)
	unread := listed("/two:c")
	unread.Workspaces = append(unread.Workspaces, tasks.Workspace{Root: "/link", State: tasks.WorkspaceRootUnreadable})
	since := stamped(c.now())
	c.niwa.set(func() { c.niwa.result = unread })
	for range 2 {
		c.List(ctx)
		c.wantSessions("with its workspace named another way", "d-a", "d-c")
		// The page finds a session's workspace by the session's own spelling of it.
		var stale []string
		for _, w := range c.listEntry().StaleWorkspaces {
			stale = append(stale, w.Root+" since "+w.Since)
		}
		if want := []string{"/link since " + since, "/real since " + since}; !slices.Equal(stale, want) {
			t.Errorf("with it named another way, the workspaces out of date are %q, want %q", stale, want)
		}
		c.jump(3 * time.Second)
		if _, found := c.ForAct(ctx, "d-a"); found != Listed {
			t.Errorf("an act on a session listed before finds it %v, want still listed", found)
		}
		if _, found := c.ForAct(ctx, "d-b"); found != WorkspaceUnread {
			t.Errorf("an act on a session that's gone finds it %v, want a workspace unread", found)
		}
		if _, found := c.BySession(ctx, "s-b"); found != WorkspaceUnread {
			t.Errorf("a permission request of a session that's gone finds it %v, want a workspace unread", found)
		}
	}
	elsewhere := listed("/real:", "/two:c")
	elsewhere.Workspaces = append(elsewhere.Workspaces, tasks.Workspace{Root: "/three", State: tasks.WorkspaceRootUnreadable})
	c.niwa.set(func() { c.niwa.result = elsewhere })
	c.List(ctx)
	c.wantSessions("with its workspace read and another unread", "d-c")
	for _, id := range []string{"d-a", "d-b"} {
		if _, found := c.ForAct(ctx, id); found != NotListed {
			t.Errorf("with its workspace read, an act on %s finds it %v, want not listed", id, found)
		}
	}
}

// A workspace niwa has dropped can't be told from one it names another way while
// any can't be read, so its sessions stay until all are read.
func TestSessionsOfADroppedWorkspaceGoOnceAllAreRead(t *testing.T) {
	ctx := context.Background()
	c := newClocked(t, listed("/dropped:a", "/two:c"))
	c.List(ctx)
	unread := listed("/two:c")
	unread.Workspaces = append(unread.Workspaces, tasks.Workspace{Root: "/three", State: tasks.WorkspaceMidRefresh})
	c.niwa.set(func() { c.niwa.result = unread })
	c.List(ctx)
	c.wantSessions("with another workspace unread", "d-a", "d-c")
	c.niwa.set(func() { c.niwa.result = listed("/two:c", "/three:") })
	c.List(ctx)
	c.wantSessions("once every workspace is read", "d-c")
	if _, found := c.ForAct(ctx, "d-a"); found != NotListed {
		t.Errorf("once every workspace is read, an act on it finds it %v, want not listed", found)
	}
}

// A workspace named with --workspace-root that bunki-core can't use counts as
// one bunki is held to while niwa says it can't read it either: its .niwa folder
// is set aside in a refresh, or the folder can't be searched. A named folder niwa
// says nothing of is still only a mistake.
func TestNamedWorkspaceUnread(t *testing.T) {
	ctx := context.Background()
	for _, at := range []struct {
		state string
		spoil func(t *testing.T, root string)
	}{
		{tasks.WorkspaceMidRefresh, func(t *testing.T, root string) {
			if err := os.Rename(filepath.Join(root, ".niwa"), filepath.Join(root, ".niwa.prev")); err != nil {
				t.Fatal(err)
			}
		}},
		{tasks.WorkspaceRootUnreadable, func(t *testing.T, root string) {
			if os.Geteuid() == 0 {
				t.Skip("root can search any folder")
			}
			if err := os.Chmod(root, 0o600); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(root, 0o700) })
		}},
	} {
		t.Run(at.state, func(t *testing.T) {
			root, mistyped := workspace(t), t.TempDir()
			for _, first := range []bool{false, true} {
				c := newClocked(t, listed(root+":a"), root, mistyped)
				if !first {
					c.List(ctx)
					if _, found := c.ForAct(ctx, "d-z"); found != NotListed {
						t.Errorf("with a mistyped root and the other read, an unknown session is %v, want not listed", found)
					}
					at.spoil(t, root)
				}
				why := tasks.Problem{Subject: root, Error: "niwa can't read it", Workspace: true}
				c.niwa.set(func() {
					c.niwa.result = tasks.SourceResult{Mode: tasks.ModeListing, Problems: []tasks.Problem{why},
						Workspaces: []tasks.Workspace{{Root: root, State: at.state}}}
				})
				c.List(ctx)
				if _, found := c.ForAct(ctx, "d-z"); found != WorkspaceUnread {
					t.Errorf("first listing %v: an unknown session is %v, want a workspace unread", first, found)
				}
				if !first {
					if _, found := c.ForAct(ctx, "d-a"); found != Listed {
						t.Errorf("a session listed before is %v, want still listed", found)
					}
					c.wantSessions("with the named workspace unread", "d-a")
				}
				var said []string
				for _, p := range c.listEntry().Problems {
					if p.Subject == root {
						said = append(said, p.Error)
					}
				}
				if !slices.Equal(said, []string{why.Error}) {
					t.Errorf("first listing %v: the list says %q of the workspace, want niwa's state alone", first, said)
				}
				if n := len(c.listEntry().Problems); n != 2 {
					t.Errorf("first listing %v: the list has %d problems, want the mistyped root's too", first, n)
				}
			}
		})
	}
}

// A mistyped root doesn't make a workspace nobody named count.
func TestMistypedRootWithAnotherWorkspaceUnread(t *testing.T) {
	c := newClocked(t, tasks.SourceResult{Mode: tasks.ModeListing, Workspaces: []tasks.Workspace{
		{Root: "/other", State: tasks.WorkspaceMidRefresh},
	}}, t.TempDir())
	if _, found := c.ForAct(context.Background(), "d-z"); found != NotListed {
		t.Errorf("an unknown session is %v, want not listed", found)
	}
}

// While niwa can't read a workspace, a session bunki never listed may be in it,
// so nobody says it isn't listed. A workspace bunki isn't held to doesn't count:
// bunki would never list its sessions.
func TestUnknownSessionWithAWorkspaceUnread(t *testing.T) {
	ctx := context.Background()
	one, two := workspace(t), workspace(t)
	for _, state := range []string{tasks.WorkspaceRootUnreadable, tasks.WorkspaceMidRefresh, tasks.WorkspaceSessionsUnreadable} {
		for _, at := range []struct {
			name   string
			unread string
			roots  []string
			want   Found
		}{
			{"any workspace, held to none", two, nil, WorkspaceUnread},
			{"the workspace bunki is held to", one, []string{one}, WorkspaceUnread},
			{"a workspace bunki isn't held to", two, []string{one}, NotListed},
		} {
			t.Run(state+", "+at.name, func(t *testing.T) {
				unread := tasks.SourceResult{Mode: tasks.ModeListing, Workspaces: []tasks.Workspace{
					{Root: one, State: tasks.WorkspaceOK}, {Root: two, State: tasks.WorkspaceOK},
				}}
				for i, w := range unread.Workspaces {
					if w.Root == at.unread {
						unread.Workspaces[i].State = state
					}
				}
				// Once as the first listing, once after one that read them all.
				for _, first := range []bool{true, false} {
					c := newClocked(t, unread, at.roots...)
					if !first {
						c.niwa.set(func() { c.niwa.result = listed(one+":a", two+":c") })
						c.List(ctx)
						if _, found := c.ForAct(ctx, "d-b"); found != NotListed {
							t.Errorf("with every workspace read, an unknown session is %v, want not listed", found)
						}
						c.niwa.set(func() { c.niwa.result = unread })
					}
					if _, found := c.ForAct(ctx, "d-b"); found != at.want {
						t.Errorf("first listing %v: an act on an unknown session finds it %v, want %v", first, found, at.want)
					}
					if _, found := c.BySession(ctx, "s-b"); found != at.want {
						t.Errorf("first listing %v: a permission request of an unknown session finds it %v, want %v", first, found, at.want)
					}
				}
			})
		}
	}
}

// The listing after one that was thrown away starts once niwa is gone, so they
// never run side by side.
func TestThrownAwayListingEndsFirst(t *testing.T) {
	c := newClocked(t, listed("/ws:a"))
	list, began, gone := c.cfg.List, make(chan struct{}, 10), make(chan struct{})
	c.cfg.List = func(ctx context.Context, roots tasks.Roots) tasks.SourceResult {
		c.niwa.set(func() { c.niwa.running++; c.niwa.most = max(c.niwa.most, c.niwa.running) })
		defer c.niwa.set(func() { c.niwa.running-- })
		began <- struct{}{}
		if len(began) > 1 {
			return list(ctx, roots)
		}
		<-ctx.Done()
		<-gone
		return failing("niwa was stopped")
	}
	c.tick()
	c.until("the first listing to begin", func() bool { return len(began) == 1 })
	c.Sent()
	c.Loop.mu.Lock()
	// However slow the machine, the time the next one waits for it doesn't run
	// out here.
	c.list.leaving.told = time.Now().Add(time.Hour)
	c.Loop.mu.Unlock()
	c.tick()
	// Time for the next to begin, were it not to wait.
	time.Sleep(50 * time.Millisecond)
	if n := len(began); n != 1 {
		t.Errorf("with the first niwa still there, %d listings began, want 1", n)
	}
	close(gone)
	c.settle()
	c.wantSessions("after the second listing", "d-a")
	c.niwa.mu.Lock()
	defer c.niwa.mu.Unlock()
	// The one that answers is counted twice, by this test and by the fake.
	if c.niwa.most != 2 {
		t.Errorf("the count of listings side by side reached %d, want 2", c.niwa.most)
	}
}

// Listings that never come back don't pile up: past maxStuck no further one is
// started, the list says why, and one that comes back makes room again.
func TestStuckListingsDontPileUp(t *testing.T) {
	c := newClocked(t, listed("/ws:a"))
	c.step(3*time.Second, false)
	release := c.niwa.hold()
	defer release()
	c.Sent()
	for range 3 * maxStuck {
		c.Loop.mu.Lock()
		if c.list.leaving != nil {
			// As if the time a run waits for the one before had passed.
			c.list.leaving.told = time.Time{}
		}
		c.Loop.mu.Unlock()
		before, _ := c.niwa.counts("")
		c.tick()
		began := false
		c.until("a listing to begin or to be refused", func() bool {
			lists, _ := c.niwa.counts("")
			c.Loop.mu.Lock()
			defer c.Loop.mu.Unlock()
			began = lists > before
			return began || c.list.running == nil
		})
		if began {
			c.Loop.mu.Lock()
			c.list.giveUp("niwa didn't answer in 10 seconds")
			c.Loop.mu.Unlock()
		}
		c.jump(5 * time.Second)
	}
	if lists, _ := c.niwa.counts(""); lists != 1+maxStuck {
		t.Errorf("%d listings ran with none coming back, want %d after the first", lists, maxStuck)
	}
	if l := c.listEntry(); l.OutOfDate == nil || l.OutOfDate.Reason != stuck {
		t.Errorf("with every listing stuck, the list is out of date: %+v", l.OutOfDate)
	}
	c.wantSessions("with every listing stuck", "d-a")
	release()
	if !c.WaitReads(context.Background()) {
		t.Fatal("the stuck listings never ended")
	}
	c.List(context.Background())
	if l := c.listEntry(); l.OutOfDate != nil {
		t.Errorf("once the stuck listings came back, the list is out of date: %+v", l.OutOfDate)
	}
}

// Every way a lookup can end.
func TestFound(t *testing.T) {
	ctx := context.Background()
	c := newClocked(t, listed("/ws:a"))
	want := func(when, id string, want Found) {
		t.Helper()
		if task, found := c.Session(id); found != want || (found == Listed) != (task.Entry.ID == id) {
			t.Errorf("%s, %s is %v, want %v", when, id, found, want)
		}
	}
	want("before niwa answered", "d-a", NotYet)
	c.List(ctx)
	want("once listed", "d-a", Listed)
	want("once listed", "d-b", NotListed)
	c.Started()
	want("after a start", "d-a", Listed)
	want("after a start", "d-b", NotYet)
	c.niwa.set(func() { c.niwa.result = failing("no") })
	c.List(ctx)
	want("after a failure", "d-a", Listed)
	want("after a failure", "d-b", ListingFailed)
	if _, found := c.ForAct(ctx, "d-b"); found != ListingFailed {
		t.Errorf("an act after a failure ends %v, want the listing failed", found)
	}
	ended, end := context.WithCancel(ctx)
	end()
	release := c.niwa.hold()
	defer release()
	if _, found := c.ForAct(ended, "d-b"); found != NotYet {
		t.Errorf("an act whose request ended finds %v, want not listed yet", found)
	}
}

// With niwa hanging, a lookup of a session bunki knows doesn't wait, however
// old what it knows is.
func TestKnownSessionDoesntWait(t *testing.T) {
	c := newClocked(t, listed("/ws:a"))
	c.step(3*time.Second, false)
	c.jump(time.Hour)
	release := c.niwa.hold()
	defer release()
	c.Sent()
	c.tick()
	<-c.niwa.entered
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, found := c.ForAct(ctx, "d-a"); found != Listed {
		t.Errorf("a send with niwa hanging finds its session %v, want listed", found)
	}
	if _, found := c.BySession(ctx, "s-a"); found != Listed {
		t.Errorf("a permission request with niwa hanging finds its session %v, want listed", found)
	}
	if ts, ok := c.Tasks(ctx); !ok || len(ts) != 1 {
		t.Errorf("a loop with niwa hanging gets %d sessions and %v, want 1", len(ts), ok)
	}
}

// Ten acts on sessions niwa doesn't list set off one listing between them, and
// a listing that had begun before an act isn't taken as the last word.
func TestMisses(t *testing.T) {
	ctx := context.Background()
	c := newClocked(t, listed("/ws:a"))
	c.List(ctx)
	joined := make(chan struct{}, 20)
	c.Joined = func() { joined <- struct{}{} }
	release := c.niwa.hold()
	found := make(chan Found, 10)
	miss := func(id string) {
		_, f := c.ForAct(ctx, id)
		found <- f
	}
	go miss("d-x")
	<-c.niwa.entered
	for range 9 {
		go miss("d-x")
		<-joined
	}
	release()
	for range 10 {
		if f := <-found; f != NotListed {
			t.Errorf("an act on no session ends %v, want not listed", f)
		}
	}
	if lists, _ := c.niwa.counts(""); lists != 2 {
		t.Errorf("ten misses at once made it %d listings, want 2", lists)
	}

	// The page's own listing is under way, without the session just started.
	release = c.niwa.hold()
	go c.List(ctx)
	<-c.niwa.entered
	c.niwa.set(func() { c.niwa.result = listed("/ws:a", "/ws:new") })
	go miss("d-new")
	<-joined
	release()
	if f := <-found; f != Listed {
		t.Errorf("an act on a session started a moment ago ends %v, want listed", f)
	}
	if lists, _ := c.niwa.counts(""); lists != 4 {
		t.Errorf("%d listings ran, want 4", lists)
	}
}

// A loop that looks every second for a session niwa doesn't list sets off one
// listing in 30 seconds.
func TestWant(t *testing.T) {
	c := newClocked(t, listed("/ws:a"))
	c.step(10*time.Second, false)
	for range 30 {
		c.Tasks(context.Background())
		c.Want([]string{"d-a", "d-x"})
		c.step(time.Second, false)
	}
	if lists, _ := c.niwa.counts(""); lists != 2 {
		t.Errorf("30 seconds of looking for a missing session made it %d listings, want 2", lists)
	}
	c.Want(nil)
	c.Want([]string{"d-x"})
	c.step(time.Second, false)
	if lists, _ := c.niwa.counts(""); lists != 3 {
		t.Errorf("wanted anew, the session made it %d listings, want 3", lists)
	}
}

// Listings run one at a time, and one only a sign asks for starts at least 2
// seconds after the one before ended.
func TestOneListingAtATime(t *testing.T) {
	c := newClocked(t, listed("/ws:a"))
	c.tick()
	c.settle()
	c.Loop.mu.Lock()
	c.list.signed = true
	c.Loop.mu.Unlock()
	c.jump(Tick)
	c.step(2*time.Second-2*Tick, false)
	if lists, _ := c.niwa.counts(""); lists != 1 {
		t.Fatalf("inside 2 seconds of a listing, a sign made it %d, want 1", lists)
	}
	release := c.niwa.hold()
	defer release()
	c.step(2*Tick, true)
	<-c.niwa.entered
	joined := make(chan struct{}, 5)
	c.Joined = func() { joined <- struct{}{} }
	for range 5 {
		go c.List(context.Background())
	}
	for range 5 {
		<-joined
	}
	c.step(5*time.Second, true)
	release()
	c.settle()
	ran := func(when string, want int) {
		t.Helper()
		c.niwa.mu.Lock()
		defer c.niwa.mu.Unlock()
		if c.niwa.most != 1 || c.niwa.lists != want {
			t.Errorf("%s, %d listings ran, %d at once, want %d, one at a time", when, c.niwa.lists, c.niwa.most, want)
		}
	}
	ran("after a listing five others joined", 2)

	// That one took 5 seconds, and the 2 count from its end.
	c.Loop.mu.Lock()
	c.list.signed = true
	c.Loop.mu.Unlock()
	c.step(2*time.Second-Tick, false)
	ran("inside 2 seconds of its end", 2)
	c.step(2*Tick, false)
	ran("2 seconds after its end", 3)
}

// A workspace niwa can't read keeps its sessions as last listed, and is said to
// be out of date by itself, while the others go on.
func TestUnreadWorkspace(t *testing.T) {
	for _, state := range []string{tasks.WorkspaceSessionsUnreadable, tasks.WorkspaceMidRefresh, tasks.WorkspaceRootUnreadable} {
		c := newClocked(t, listed("/one:a", "/two:b"))
		c.step(3*time.Second, false)
		since := stamped(c.now())
		res := listed("/two:c")
		res.Workspaces = append(res.Workspaces, tasks.Workspace{Root: "/one", State: state})
		c.niwa.set(func() { c.niwa.result = res })
		c.List(context.Background())
		c.jump(3 * time.Second)
		c.List(context.Background())
		c.wantSessions("with /one "+state, "d-a", "d-c")
		stale := c.listEntry().StaleWorkspaces
		if len(stale) != 1 || stale[0].Root != "/one" || stale[0].Since != since || stale[0].Reason == "" {
			t.Errorf("with /one %s, the workspaces out of date are %+v, want /one since %s", state, stale, since)
		}
		c.niwa.set(func() { c.niwa.result = listed("/one:", "/two:c") })
		c.List(context.Background())
		c.wantSessions("once /one reads again", "d-c")
		if stale := c.listEntry().StaleWorkspaces; len(stale) != 0 {
			t.Errorf("once /one reads again, the workspaces out of date are %+v", stale)
		}
	}
}

// A Loop held to one workspace has nothing of another's in the store.
func TestScopeOfOne(t *testing.T) {
	one, two := workspace(t), workspace(t)
	res := listed(one+":a", one+":b", two+":c")
	res.Workspaces = append(res.Workspaces, tasks.Workspace{Root: two + "/broken", State: tasks.WorkspaceSessionsUnreadable})
	res.Problems = []tasks.Problem{{Subject: two + "/broken", Error: "unreadable", Workspace: true}}
	c := newClocked(t, res, one)
	c.niwa.links = map[string][]string{one: {"s-b", "s-a"}, two: {"s-c", "s-a"}}
	c.SetLineage(c.niwa.lineage)
	c.step(10*time.Second, false)
	c.wantSessions("held to one workspace", "d-a", "d-b")
	if l := c.listEntry(); len(l.Problems) != 0 || len(l.StaleWorkspaces) != 0 {
		t.Errorf("held to one workspace, the list tells of another's trouble: %+v", l)
	}
	for _, key := range []store.Key{store.SessionKey("d-c"), store.LineageKey(two)} {
		if _, ok := c.store.Get(key); ok {
			t.Errorf("held to one workspace, the store holds %s", key)
		}
	}
	if _, trees := c.niwa.counts(two); trees != 0 {
		t.Errorf("held to one workspace, the other's lineage was read %d times", trees)
	}
	if _, looked := c.places[two]; looked {
		t.Error("held to one workspace, the other's folder was looked at")
	}
}

// The workspaces are the ones of the last listing that worked, and there are
// none to go by before niwa has answered.
func TestWorkspaces(t *testing.T) {
	c := newClocked(t, listed("/one:a", "/two:"))
	if ws, ok := c.Workspaces(); ok || len(ws) != 0 {
		t.Errorf("before niwa answered, the workspaces are %q, %v", ws, ok)
	}
	c.List(context.Background())
	want := []string{"/one", "/two"}
	if ws, ok := c.Workspaces(); !ok || !slices.Equal(ws, want) {
		t.Errorf("the workspaces are %q, %v, want %q", ws, ok, want)
	}
	c.niwa.set(func() { c.niwa.result = failing("no answer") })
	c.List(context.Background())
	if ws, ok := c.Workspaces(); !ok || !slices.Equal(ws, want) {
		t.Errorf("after a listing that failed, the workspaces are %q, %v, want %q", ws, ok, want)
	}
	c.niwa.set(func() { c.niwa.result = listed("/two:b") })
	c.List(context.Background())
	if ws, ok := c.Workspaces(); !ok || !slices.Equal(ws, []string{"/two"}) {
		t.Errorf("with /one gone from niwa's listing, the workspaces are %q, %v", ws, ok)
	}
}

// What niwa prints that's no listing is answered from the session records,
// which name no workspace. The ones niwa named before stay, and a niwa that has
// never listed has none.
func TestWorkspacesOutlastAnswersThatAreNoListing(t *testing.T) {
	records := tasks.SourceResult{Mode: tasks.ModeRecords}
	c := newClocked(t, records)
	c.List(context.Background())
	if ws, ok := c.Workspaces(); ok || len(ws) != 0 {
		t.Errorf("a niwa too old to list names %q, %v", ws, ok)
	}
	c.niwa.set(func() { c.niwa.result = listed("/one:a") })
	c.List(context.Background())
	for range 2 {
		c.niwa.set(func() { c.niwa.result = records })
		c.List(context.Background())
		if ws, ok := c.Workspaces(); !ok || !slices.Equal(ws, []string{"/one"}) {
			t.Errorf("after an answer that's no listing, the workspaces are %q, %v, want /one still", ws, ok)
		}
	}
	c.niwa.set(func() { c.niwa.result = listed("/two:b") })
	c.List(context.Background())
	if ws, ok := c.Workspaces(); !ok || !slices.Equal(ws, []string{"/two"}) {
		t.Errorf("after the next listing the workspaces are %q, %v, want /two", ws, ok)
	}
}

// Whoever waits for the first listing to end shares it, goes on when it has
// failed too, and stops waiting with their own context.
func TestFirstEnded(t *testing.T) {
	c := newClocked(t, failing("no answer"))
	release := c.niwa.hold()
	defer release()
	c.tick()
	<-c.niwa.entered
	gone, leave := context.WithCancel(context.Background())
	leave()
	if c.FirstEnded(gone) {
		t.Error("a wait that was given up says the first listing has ended")
	}
	ended := make(chan bool, 1)
	go func() { ended <- c.FirstEnded(context.Background()) }()
	select {
	case <-ended:
		t.Fatal("the wait ended before the listing did")
	case <-time.After(50 * time.Millisecond):
	}
	release()
	if !<-ended {
		t.Error("the wait was given up, though its context goes on")
	}
	if !c.FirstEnded(gone) {
		t.Error("once a listing has ended there's still a wait")
	}
	if lists, _ := c.niwa.counts(""); lists != 1 {
		t.Errorf("niwa listed %d times, want once", lists)
	}
}

// A workspace has to pass what `niwa workspace list`'s have to: a folder that
// is a workspace, with an absolute root that holds no control character, each
// once, and only so many.
func TestWorkspacesAreChecked(t *testing.T) {
	res := listed("/one:a")
	res.Workspaces = append(res.Workspaces, []tasks.Workspace{
		{Root: "relative", State: tasks.WorkspaceOK},
		{Root: "", State: tasks.WorkspaceOK},
		{Root: "/with\na line", State: tasks.WorkspaceOK},
		{Root: "/one/", State: tasks.WorkspaceOK},
		{Root: "/no-root", State: "root-missing"},
		{Root: "/no-workspace", State: "not-a-workspace"},
		{Root: "/locked", State: tasks.WorkspaceRootUnreadable},
		{Root: "/refreshing", State: tasks.WorkspaceMidRefresh},
		{Root: "/no-state"},
		{Root: "/unread-sessions", State: tasks.WorkspaceSessionsUnreadable},
		{Root: "/two/../two", State: tasks.WorkspaceOK},
	}...)
	c := newClocked(t, res)
	c.List(context.Background())
	if ws, ok := c.Workspaces(); !ok || !slices.Equal(ws, []string{"/one", "/unread-sessions", "/two"}) {
		t.Errorf("the workspaces are %q, %v, want /one, /unread-sessions and /two", ws, ok)
	}

	many := listed()
	for i := range niwarun.MaxWorkspaces + 1 {
		many.Workspaces = append(many.Workspaces, tasks.Workspace{Root: fmt.Sprintf("/w%d", i), State: tasks.WorkspaceOK})
	}
	c.niwa.set(func() { c.niwa.result = many })
	c.List(context.Background())
	if ws, _ := c.Workspaces(); len(ws) != niwarun.MaxWorkspaces || ws[0] != "/w0" {
		t.Errorf("of %d workspaces, %d are kept, want the first %d", len(many.Workspaces), len(ws), niwarun.MaxWorkspaces)
	}
}

// A listing that panics fails like any other.
func TestListingPanics(t *testing.T) {
	c := newClocked(t, listed("/ws:a"))
	c.List(context.Background())
	list := c.cfg.List
	c.cfg.List = func(context.Context, tasks.Roots) tasks.SourceResult { panic("the source failed") }
	l := c.List(context.Background())
	if !l.Result.Unread || len(l.Result.Problems) != 1 || l.Result.Problems[0].Subject != "bunki-core" {
		t.Errorf("a listing that panicked gave %+v", l.Result)
	}
	c.wantSessions("after a listing panicked", "d-a")
	c.cfg.List = list
	if l := c.List(context.Background()); l.Result.Unread {
		t.Errorf("the listing after one that panicked gave %+v", l.Result)
	}
}

// A workspace named through a link keeps its sessions while the link can't be
// followed, and is out of date meanwhile, whether niwa still lists it or not.
func TestNamedLinkOutOfReach(t *testing.T) {
	root, link := workspace(t), filepath.Join(t.TempDir(), "link")
	leads := func(to string) {
		t.Helper()
		if err := os.Remove(link); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		if err := os.Symlink(to, link); err != nil {
			t.Fatal(err)
		}
	}
	leads(root)
	c := newClocked(t, listed(root+":a", root+":b", "/other:c"), link)
	c.Folders = spelling.New()
	c.List(context.Background())
	c.wantSessions("with the link followed", "d-a", "d-b")
	if stale := c.listEntry().StaleWorkspaces; len(stale) != 0 {
		t.Fatalf("with the link followed, out of date are %+v", stale)
	}
	// A link to itself can't be followed.
	leads(link)
	for _, answer := range []tasks.SourceResult{listed(root+":a", root+":b", "/other:c"), listed("/other:c")} {
		c.niwa.set(func() { c.niwa.result = answer })
		c.List(context.Background())
		c.wantSessions("with the link out of reach", "d-a", "d-b")
		stale := c.listEntry().StaleWorkspaces
		if len(stale) != 1 || stale[0].Root != root {
			t.Errorf("with the link out of reach, out of date are %+v, want %s", stale, root)
		}
		if _, found := c.ForAct(context.Background(), "d-a"); found != Listed {
			t.Errorf("an act on a session known before finds it %v, want listed", found)
		}
	}
	// niwa reads the workspace by another spelling, so a session it no longer
	// lists there is gone.
	c.niwa.set(func() { c.niwa.result = listed(root+":a", "/other:c") })
	c.List(context.Background())
	c.wantSessions("with niwa's own reading of the workspace", "d-a")
	leads(root)
	c.List(context.Background())
	c.wantSessions("with the link followed again", "d-a")
	if stale := c.listEntry().StaleWorkspaces; len(stale) != 0 {
		t.Errorf("with the link followed again, out of date are %+v", stale)
	}
}
