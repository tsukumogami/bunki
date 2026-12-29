package watch

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// signing is a Loop over sessions a and b of one workspace, whose files are on
// disk with niwa's configuration and the harness's folder, all an hour old. Its
// niwa takes a second to list.
type signing struct {
	*marking
	root string
	jobs string // the folder of the harness's job states
}

func newSigning(t *testing.T) *signing {
	t.Helper()
	root := workspace(t)
	c := &signing{marking: newMarking(t, root+":a", root+":b"), root: root}
	old := c.now().Add(-time.Hour)
	c.jobs = filepath.Join(c.HarnessHome, "jobs")
	for i := range c.niwa.result.Sessions {
		s := &c.niwa.result.Sessions[i]
		s.ShortID, s.CurrentName = "short-"+s.SessionName, s.SessionName
		file(t, c.job(s.SessionName), `{"name":"`+s.SessionName+`"}`, old)
	}
	c.NiwaConfig = niwarun.ConfigFile(t.TempDir(), "")
	file(t, c.NiwaConfig, "", old)
	age(t, filepath.Dir(c.NiwaConfig), old)
	c.SetLineage(c.niwa.lineage)
	c.passes(5 * time.Second)
	c.wantRuns("at the start", 1, 1)
	return c
}

func (c *signing) job(session string) string {
	return filepath.Join(c.jobs, "short-"+session, "state.json")
}

// lists has niwa answer another way from now on.
func (c *signing) lists(change func(*tasks.SourceResult)) {
	c.niwa.set(func() {
		res := c.niwa.result
		res.Sessions = append([]tasks.Session(nil), res.Sessions...)
		res.Workspaces = append([]tasks.Workspace(nil), res.Workspaces...)
		change(&res)
		c.niwa.result = res
	})
}

func (c *signing) running() (at time.Time, is bool) {
	c.Loop.mu.Lock()
	defer c.Loop.mu.Unlock()
	if cur := c.list.running; cur != nil {
		return cur.at, true
	}
	return time.Time{}, false
}

// passes steps, with a niwa that answers a listing a second after it began.
func (c *signing) passes(d time.Duration) {
	c.t.Helper()
	release := c.niwa.hold()
	for ; d > 0; d -= Tick {
		if at, is := c.running(); is && c.now().Sub(at) >= time.Second {
			release()
			c.settle()
			release = c.niwa.hold()
		}
		c.stepWith("niwa", Tick)
	}
	release()
	c.settle()
}

func (c *signing) wantRuns(when string, lists, trees int) {
	c.t.Helper()
	if l, n := c.niwa.counts(c.root); l != lists || n != trees {
		c.t.Fatalf("%s, %d listings and %d lineage reads ran in all, want %d and %d", when, l, n, lists, trees)
	}
}

func (c *signing) touch(path string) { age(c.t, filepath.Join(c.root, path), c.now()) }

func remove(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
}

// With no run by the clock, each change that niwa's answers would show has a
// sign: it runs what it's a sign for once, and it's served within 5 seconds.
func TestNiwaOnSignsAlone(t *testing.T) {
	other := workspace(t)
	drop := func(res *tasks.SourceResult) { res.Sessions = res.Sessions[:1] }
	gone := func(state string) func(*tasks.SourceResult) {
		return func(res *tasks.SourceResult) { res.Workspaces[0].State, res.Sessions = state, nil }
	}
	for _, s := range []struct {
		name string
		// answer is how niwa's listing changes, happens what moves on disk.
		answer  func(*tasks.SourceResult)
		happens func(*signing)
		lists   int // the listings it runs
		trees   int // the lineage reads it runs
		served  func(*signing) bool
	}{
		{"nothing changes", nil, func(*signing) {}, 0, 0, nil},
		{"a session started", func(res *tasks.SourceResult) {
			res.Sessions = append(res.Sessions, listed(res.Workspaces[0].Root+":c").Sessions...)
		}, func(c *signing) { c.touch(".niwa/sessions"); c.touch(".niwa-launch") }, 1, 0,
			func(c *signing) bool { return len(c.listEntry().Sessions) == 3 }},
		{"a session stopped", func(res *tasks.SourceResult) { res.Sessions[1].Exists = "no" },
			func(c *signing) { remove(c.t, filepath.Dir(c.job("b"))) }, 1, 0,
			func(c *signing) bool { return c.entry("d-b").Mark == pagedata.MarkGone }},
		{"a session renamed", func(res *tasks.SourceResult) { res.Sessions[1].CurrentName = "new" },
			func(c *signing) { file(c.t, c.job("b"), `{"name":"new"}`, c.now()) }, 1, 0,
			func(c *signing) bool { return c.entry("d-b").Name == "new" }},
		{"a session removed", drop, func(c *signing) { c.touch(".niwa/sessions") }, 1, 0,
			func(c *signing) bool { return len(c.listEntry().Sessions) == 1 }},
		{"a session handed on", nil, func(c *signing) {
			c.niwa.set(func() { c.niwa.links = map[string][]string{c.root: {"s-b", "s-a"}} })
			c.touch(".niwa-lineage")
		}, 0, 1, func(c *signing) bool { return c.entry("d-b").Parent == "d-a" }},
		{"a mode set", func(res *tasks.SourceResult) { res.Sessions[1].NiwaMode = "auto" },
			func(c *signing) { c.touch(".niwa/sessions") }, 1, 0,
			func(c *signing) bool { return c.held("d-b").NiwaMode == "auto" }},
		{"a session put under review", func(res *tasks.SourceResult) {
			res.Sessions = append(res.Sessions, listed(res.Workspaces[0].Root+":review").Sessions...)
		}, func(c *signing) { c.touch(".niwa/watch") }, 1, 0,
			func(c *signing) bool { return len(c.listEntry().Sessions) == 3 }},
		{"a workspace added", func(res *tasks.SourceResult) {
			res.Workspaces = append(res.Workspaces, listed(other+":").Workspaces...)
		}, func(c *signing) { c.configures("two") }, 1, 0,
			func(c *signing) bool { ws, _ := c.Workspaces(); return len(ws) == 2 }},
		{"a workspace taken out", func(res *tasks.SourceResult) { res.Workspaces, res.Sessions = nil, nil },
			func(c *signing) { c.configures("") }, 1, 0,
			func(c *signing) bool { return len(c.listEntry().Sessions) == 0 }},
		{"niwa's configuration removed", func(res *tasks.SourceResult) { res.Workspaces, res.Sessions = nil, nil },
			func(c *signing) { remove(c.t, c.NiwaConfig) }, 1, 0,
			func(c *signing) bool { return len(c.listEntry().Sessions) == 0 }},
		{"a workspace's folder removed", gone("root-missing"), func(c *signing) { remove(c.t, c.root) }, 1, 1,
			func(c *signing) bool { return len(c.listEntry().Sessions) == 0 }},
		{"a workspace's configuration removed", gone("not-a-workspace"),
			func(c *signing) { remove(c.t, filepath.Join(c.root, ".niwa/workspace.toml")) }, 1, 0,
			func(c *signing) bool { return len(c.listEntry().Sessions) == 0 }},
	} {
		t.Run(s.name, func(t *testing.T) {
			c := newSigning(t)
			c.passes(10 * time.Minute)
			c.wantRuns("before anything changed", 1, 1)
			if s.answer != nil {
				c.lists(s.answer)
			}
			s.happens(c)
			if s.served != nil && s.served(c) {
				t.Fatal("it's served before niwa ran, so the test shows nothing")
			}
			c.passes(5 * time.Second)
			if s.served != nil && !s.served(c) {
				t.Errorf("5 seconds later it isn't served: %+v", c.listEntry())
			}
			c.passes(10 * time.Minute)
			c.wantRuns("ten minutes later", 1+s.lists, 1+s.trees)
		})
	}
	t.Run("a configuration file that's a link", testLinkedConfig)
	t.Run("a session with a mode stops", testStopSigns)
	t.Run("a session with a mode stops while the look hangs", testStopWhileHung)
	t.Run("a session's process ends", testEndSigns)
	t.Run("a session's process ends as the folder of the records goes", testEndWithNoFolder)
	t.Run("two sessions' processes end together", testEndTogether)
	t.Run("a session's process ends while a listing runs", testEndInAListing)
	t.Run("a session's process ends out of sight", testEndOutOfSight)
	t.Run("niwa can't tell whether a session is there", testExistsUnknown)
	t.Run("a job's folder outlasts its job state", testSlowRemoval)
	t.Run("an answer that's no listing", testNoListing)
	t.Run("two workspaces list one session", testTwoAnswers)
	t.Run("a workspace comes back", testWorkspaceBack)
	t.Run("a workspace comes before the first look at it", testWorkspaceBeforeLook)
	t.Run("a named workspace comes back", testNamedWorkspaceBack)
	t.Run("a named workspace with a relative path", testRelativeRoot)
	t.Run("a workspace that can't be looked at", testHungWorkspace)
	t.Run("a workspace niwa can't read", testUnreadWorkspaceRuns)
	t.Run("niwa's configuration that can't be looked at", testHungConfig)
	t.Run("a failed listing", testFailedListing)
	t.Run("a failed lineage read", testFailedLineage)
	t.Run("the clock jumps", testJumps)
	t.Run("Refresh", testRefresh)
	t.Run("a sign while a listing runs", testSignInAListing)
	t.Run("an older listing answers last", testOlderListingLast)
	t.Run("a sign while a lineage read runs", testSignInALineageRead)
	t.Run("changed before the first look", testBeforeTheFirstLook)
}

// configures writes niwa's configuration as niwa does, another file in its
// place.
func (c *signing) configures(text string) {
	c.t.Helper()
	file(c.t, c.NiwaConfig+".new", text, c.now())
	if err := os.Rename(c.NiwaConfig+".new", c.NiwaConfig); err != nil {
		c.t.Fatal(err)
	}
}

// niwa follows a link to a configuration file, so the file it leads to is the one
// whose change is a sign.
func testLinkedConfig(t *testing.T) {
	for _, tc := range []struct {
		name string
		path func(*signing) string
	}{
		{"niwa's own", func(c *signing) string { return c.NiwaConfig }},
		{"a workspace's", func(c *signing) string { return filepath.Join(c.root, workspaceConfig) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newSigning(t)
			path, target := tc.path(c), filepath.Join(t.TempDir(), "elsewhere.toml")
			file(t, target, "one", c.now().Add(-time.Hour))
			remove(t, path)
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
			c.passes(10 * time.Minute)
			c.wantRuns("after the link was made", 2, 1)
			file(t, target, "two", c.now())
			c.passes(5 * time.Second)
			c.wantRuns("after the file it leads to changed", 3, 1)
			c.passes(10 * time.Minute)
			c.wantRuns("ten minutes later", 3, 1)
		})
	}
}

// held is the session of the entry id as last listed.
func (c *signing) held(id string) tasks.Session {
	c.Loop.mu.Lock()
	defer c.Loop.mu.Unlock()
	for _, t := range c.known.tasks {
		if t.Entry.ID == id {
			return t.Session
		}
	}
	return tasks.Session{}
}

// A stop runs the listing when niwa holds the session's mode, once, though the
// mark is unknown for a while before it, as when the record is half written. One
// of a session with no mode doesn't.
func testStopSigns(t *testing.T) {
	c := newSigning(t)
	c.lists(func(res *tasks.SourceResult) { res.Sessions[0].NiwaMode = "auto" })
	c.touch(".niwa/sessions")
	c.passes(5 * time.Second)
	c.wantRuns("with a mode set", 2, 1)

	c.says(1, "s-a", busyRecord)
	c.says(2, "s-b", busyRecord)
	c.passes(time.Minute)
	c.wantMark("while it works", "d-a", pagedata.MarkWorking)
	c.wantRuns("while both work", 2, 1)

	c.says(2, "s-b", idleRecord)
	c.passes(time.Minute)
	c.wantMark("once it stopped", "d-b", pagedata.MarkYourTurn)
	c.wantRuns("once the one with no mode stopped", 2, 1)

	used := c.now()
	c.lists(func(res *tasks.SourceResult) { res.Sessions[0].Activity = tasks.Activity{Known: true, At: &used} })
	file(t, filepath.Join(c.HarnessHome, "sessions", "1.json"), `{"pid":`, c.now())
	c.passes(10 * time.Second)
	c.wantMark("while its record is half written", "d-a", pagedata.MarkUnknown)
	c.wantRuns("while its record is half written", 2, 1)
	// A question shows at once, while an idle session goes on as working for a few
	// seconds, which would show the stop without the mark from before.
	c.says(1, "s-a", questionRecord)
	c.passes(5 * time.Second)
	if at := c.held("d-a").Activity.At; at == nil || !at.Equal(used) {
		t.Errorf("5 seconds after it stopped, it was last used at %v, want %v", at, used)
	}
	c.passes(10 * time.Minute)
	c.wantRuns("once the one with a mode stopped", 3, 1)

	c.says(1, "s-a", idleRecord)
	c.passes(time.Minute)
	c.wantMark("once it's idle", "d-a", pagedata.MarkYourTurn)
	c.wantRuns("once it went on for a few seconds and stopped", 4, 1)
	c.says(1, "s-a", questionRecord)
	c.passes(time.Minute)
	c.wantMark("once it asks again", "d-a", pagedata.MarkWaiting)
	c.wantRuns("from one stop to another", 4, 1)
}

// ends has the processes with these numbers end. The scripted niwa then counts their
// sessions as gone, which only makes the listing show in what's served: niwa itself
// goes by a session's job, not by its process.
func (c *signing) ends(pids ...int) {
	c.t.Helper()
	c.lists(func(res *tasks.SourceResult) {
		for _, pid := range pids {
			res.Sessions[pid-1].Exists = "no"
		}
	})
	for _, pid := range pids {
		remove(c.t, filepath.Join(c.HarnessHome, "sessions", strconv.Itoa(pid)+".json"))
	}
}

// The end of a session's process runs the listing once, whatever the session was
// doing and whether or not niwa holds its mode.
func testEndSigns(t *testing.T) {
	for _, tc := range []struct{ name, record, mark, mode string }{
		{"while it works", busyRecord, pagedata.MarkWorking, "auto"},
		{"while it works, with no mode", busyRecord, pagedata.MarkWorking, ""},
		{"while it asks", questionRecord, pagedata.MarkWaiting, "auto"},
		{"while it asks, with no mode", questionRecord, pagedata.MarkWaiting, ""},
		{"at its turn", idleRecord, pagedata.MarkYourTurn, "auto"},
		{"at its turn, with no mode", idleRecord, pagedata.MarkYourTurn, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newSigning(t)
			c.lists(func(res *tasks.SourceResult) { res.Sessions[0].NiwaMode = tc.mode })
			c.touch(".niwa/sessions")
			c.says(1, "s-a", tc.record)
			c.passes(time.Minute)
			c.wantMark("before it ends", "d-a", tc.mark)
			lists, _ := c.niwa.counts(c.root)

			c.ends(1)
			c.passes(5 * time.Second)
			c.wantMark("5 seconds after it ended", "d-a", pagedata.MarkGone)
			c.passes(time.Hour)
			c.wantRuns("an hour after it ended", lists+1, 1)
		})
	}
}

// Sessions that end together run one listing between them.
func testEndTogether(t *testing.T) {
	c := newSigning(t)
	c.says(1, "s-a", busyRecord)
	c.says(2, "s-b", questionRecord)
	c.passes(time.Minute)
	c.wantRuns("before they end", 1, 1)

	c.ends(1, 2)
	c.passes(5 * time.Second)
	c.wantMark("5 seconds after both ended", "d-a", pagedata.MarkGone)
	c.wantMark("5 seconds after both ended", "d-b", pagedata.MarkGone)
	c.passes(time.Hour)
	c.wantRuns("an hour after both ended", 2, 1)
}

// A listing that began before a session ended can't know of it, so one more
// follows.
func testEndInAListing(t *testing.T) {
	c := newSigning(t)
	c.says(1, "s-a", questionRecord)
	c.passes(time.Minute)
	c.wantRuns("before it ends", 1, 1)

	release := c.niwa.hold()
	c.touch(".niwa/sessions")
	c.until("a listing to run", func() bool {
		c.stepWith("niwa", Tick)
		_, is := c.running()
		return is
	})
	c.ends(1)
	c.stepWith("niwa", 2*time.Second)
	c.wantMark("while the listing runs", "d-a", pagedata.MarkNotRunning)
	c.wantRuns("while the listing runs", 2, 1)

	release()
	c.settle()
	c.passes(5 * time.Second)
	c.wantMark("5 seconds after the listing", "d-a", pagedata.MarkGone)
	c.passes(time.Hour)
	c.wantRuns("an hour later", 3, 1)
}

// While bunki's own look at a workspace hangs, the list says it's out of date
// and the listing runs once a minute. Both end when the look comes back.
func testHungWorkspace(t *testing.T) {
	c := newSigning(t)
	c.hangs(t, filepath.Join(c.root, folders[0]), c.root, 1)
}

func testHungConfig(t *testing.T) {
	c := newSigning(t)
	c.hangs(t, c.NiwaConfig, niwaPlace, 0)
}

// hangs has every look at path wait, and checks what the Loop does for ten
// minutes of it and after. stale is how many workspaces are out of date.
func (c *signing) hangs(t *testing.T, path, place string, stale int) {
	gate, entered := make(chan struct{}), make(chan struct{}, 1)
	c.Loop.mu.Lock()
	c.look = func(p string) (fs.FileInfo, error) {
		if p == path {
			select {
			case entered <- struct{}{}:
			default:
			}
			<-gate
		}
		return fsread.Lstat(p)
	}
	c.Loop.mu.Unlock()
	ticks := func(d time.Duration) {
		for ; d > 0; d -= Tick {
			c.tick()
			c.until("everything but the look that hangs", func() bool {
				c.Loop.mu.Lock()
				defer c.Loop.mu.Unlock()
				for name, p := range c.places {
					if p.busy && name != place {
						return false
					}
				}
				return c.list.running == nil && c.tree(c.root).run.running == nil
			})
			c.jump(Tick)
		}
	}
	ticks(2 * time.Second)
	<-entered
	ticks(10 * time.Minute)
	if got := c.listEntry().StaleWorkspaces; len(got) != stale {
		t.Errorf("while the look hangs, the workspaces out of date are %+v, want %d", got, stale)
	}
	lists, trees := c.niwa.counts(c.root)
	if lists < 10 || lists > 11 || trees != 1 {
		t.Errorf("ten minutes of it ran %d listings and %d lineage reads in all, want 10 or 11 and 1", lists, trees)
	}
	close(gate)
	c.settle()
	if got := c.listEntry().StaleWorkspaces; len(got) != 0 {
		t.Errorf("once the look came back, the workspaces out of date are %+v", got)
	}
	c.passes(10 * time.Minute)
	c.wantRuns("ten minutes after the look came back", lists, trees)
}

// While niwa can't read a workspace, whichever way it says so, the list says it's
// out of date and the listing runs once a minute. The first that reads it ends
// both and brings what happened there meanwhile, though no file moved.
func testUnreadWorkspaceRuns(t *testing.T) {
	for _, state := range []string{tasks.WorkspaceSessionsUnreadable, tasks.WorkspaceRootUnreadable, tasks.WorkspaceMidRefresh} {
		t.Run(state, func(t *testing.T) {
			c := newSigning(t)
			was := c.niwa.result.Sessions
			c.lists(func(res *tasks.SourceResult) { res.Workspaces[0].State, res.Sessions = state, nil })
			c.touch(".niwa/sessions")
			c.passes(5 * time.Second)
			c.wantRuns("once it can't be read", 2, 1)
			c.passes(5 * time.Minute)
			if got := c.listEntry(); len(got.StaleWorkspaces) != 1 || len(got.Sessions) != 2 {
				t.Errorf("the workspaces out of date are %+v, want one, and the sessions %v, want the two it had",
					got.StaleWorkspaces, got.Sessions)
			}
			lists, _ := c.niwa.counts("")
			if lists < 6 || lists > 7 {
				t.Errorf("five minutes of it made it %d listings, want 6 or 7", lists)
			}
			// Nothing on disk moves when it can be read again.
			c.lists(func(res *tasks.SourceResult) {
				res.Workspaces[0].State = tasks.WorkspaceOK
				res.Sessions = append(append(res.Sessions, was...), listed(c.root+":c").Sessions...)
			})
			c.passes(65 * time.Second)
			if got := c.listEntry(); len(got.StaleWorkspaces) != 0 || len(got.Sessions) != 3 {
				t.Errorf("a minute after it could be read, the workspaces out of date are %+v, want none, and the sessions %v, want three",
					got.StaleWorkspaces, got.Sessions)
			}
			c.passes(10 * time.Minute)
			c.wantRuns("ten minutes after it could be read", lists+1, 1)
		})
	}
}

// A listing that failed runs again 5 seconds later until one works, and a sign
// brings it no sooner.
func testFailedListing(t *testing.T) {
	c := newSigning(t)
	was := c.niwa.result
	c.niwa.set(func() { c.niwa.result = failing("the registry is locked") })
	c.touch(".niwa/sessions")
	c.step(2*time.Second, false)
	c.wantRuns("once a listing failed", 2, 1)
	c.touch(".niwa/sessions")
	c.step(3*time.Second, false)
	c.wantRuns("within 5 seconds of it, with a sign", 2, 1)
	c.niwa.set(func() { c.niwa.result = was })
	c.step(3*time.Second, false)
	c.wantRuns("after 5 seconds", 3, 1)
	c.step(10*time.Minute, false)
	c.wantRuns("once one worked", 3, 1)
}

// A lineage read that failed runs again a minute later, and sooner when a
// session is handed on meanwhile.
func testFailedLineage(t *testing.T) {
	c := newSigning(t)
	c.niwa.set(func() { c.niwa.broken[c.root] = true })
	c.touch(".niwa-lineage")
	c.step(5*time.Second, false)
	c.wantRuns("once a lineage read failed", 1, 2)
	c.step(50*time.Second, false)
	c.wantRuns("within a minute of it", 1, 2)
	c.step(10*time.Second, false)
	c.wantRuns("after a minute", 1, 3)
	c.niwa.set(func() { c.niwa.broken[c.root], c.niwa.links[c.root] = false, []string{"s-b", "s-a"} })
	c.touch(".niwa-lineage")
	c.step(5*time.Second, false)
	c.wantRuns("within 5 seconds of a session handed on", 1, 4)
	c.wantParent("once it was handed on", "d-b", "d-a")
	c.step(10*time.Minute, false)
	c.wantRuns("once one worked", 1, 4)
}

// A clock set 6 seconds either way has both run once.
func testJumps(t *testing.T) {
	c := newSigning(t)
	for i, by := range []time.Duration{6 * time.Second, -6 * time.Second} {
		c.jump(by)
		c.step(5*time.Second, false)
		c.wantRuns("5 seconds after a jump of "+by.String(), 2+i, 2+i)
		c.step(10*time.Minute, false)
		c.wantRuns("ten minutes after a jump of "+by.String(), 2+i, 2+i)
	}
}

func testRefresh(t *testing.T) {
	c := newSigning(t)
	c.List(context.Background())
	c.wantRuns("after Refresh", 2, 1)
	c.step(10*time.Minute, false)
	c.wantRuns("ten minutes after Refresh", 2, 1)
}

// A listing under way may have read a file before it changed, so a sign then
// has one more follow it, whose answer is the one that stays.
func testSignInAListing(t *testing.T) {
	c := newSigning(t)
	release := c.niwa.hold()
	defer release()
	c.touch(".niwa/sessions")
	c.stepWith("niwa", time.Second)
	c.wantRuns("with a listing held up", 2, 1)
	c.lists(func(res *tasks.SourceResult) { res.Sessions = res.Sessions[:1] })
	c.touch(".niwa/sessions")
	c.stepWith("niwa", 5*time.Second)
	c.wantRuns("with a sign while it's held up", 2, 1)
	release()
	c.settle()
	c.wantSessions("once the older answer came", "d-a", "d-b")
	c.step(5*time.Second, false)
	c.wantSessions("5 seconds later", "d-a")
	c.step(10*time.Minute, false)
	c.wantRuns("ten minutes later", 3, 1)
	c.wantSessions("ten minutes later", "d-a")
}

// A listing given up on, whose answer comes after a later one's, changes
// nothing.
func testOlderListingLast(t *testing.T) {
	c := newSigning(t)
	release := c.niwa.hold()
	defer release()
	c.touch(".niwa/sessions")
	c.stepWith("niwa", 5*time.Second)
	c.wantRuns("with a listing held up", 2, 1)
	c.lists(func(res *tasks.SourceResult) { res.Sessions = res.Sessions[:1] })
	c.niwa.set(func() { c.niwa.gate = nil })
	for range 15 * time.Second / Tick {
		c.tick()
		c.until("the later listing and the looks", func() bool {
			c.Loop.mu.Lock()
			defer c.Loop.mu.Unlock()
			for _, p := range c.places {
				if p.busy {
					return false
				}
			}
			if c.list.leaving != nil {
				// As if the time a run waits for the one before had passed.
				c.list.leaving.told = time.Time{}
			}
			lists, _ := c.niwa.counts("")
			return c.list.running == nil || c.list.running.started && lists == 2
		})
		c.jump(Tick)
	}
	c.wantRuns("once it was given up", 3, 1)
	c.wantSessions("once a later one answered", "d-a")
	release()
	c.until("the older one to end", func() bool {
		c.Loop.mu.Lock()
		defer c.Loop.mu.Unlock()
		return c.list.out == 0
	})
	c.wantSessions("once the older one answered", "d-a")
	c.step(10*time.Minute, false)
	c.wantRuns("ten minutes later", 3, 1)
	c.wantSessions("ten minutes later", "d-a")
}

// A sign while a lineage read runs has one more follow it too. An older one
// whose answer comes last is in TestLineageBegunTooEarly.
func testSignInALineageRead(t *testing.T) {
	c := newSigning(t)
	gate := make(chan struct{})
	c.niwa.set(func() { c.niwa.treeGate = gate })
	c.touch(".niwa-lineage")
	ticks := func(d time.Duration) {
		for ; d > 0; d -= Tick {
			c.tick()
			c.until("the looks", func() bool {
				c.Loop.mu.Lock()
				defer c.Loop.mu.Unlock()
				for _, p := range c.places {
					if p.busy {
						return false
					}
				}
				return c.list.running == nil
			})
			c.jump(Tick)
		}
	}
	ticks(time.Second)
	c.until("the lineage read to begin", func() bool { _, trees := c.niwa.counts(c.root); return trees == 2 })
	c.niwa.set(func() { c.niwa.treeGate, c.niwa.links[c.root] = nil, []string{"s-b", "s-a"} })
	c.touch(".niwa-lineage")
	ticks(2 * time.Second)
	c.wantRuns("with a sign while a lineage read is held up", 1, 2)
	close(gate)
	c.settle()
	c.wantParent("once the older answer came", "d-b", "")
	c.step(5*time.Second, false)
	c.wantParent("5 seconds later", "d-b", "d-a")
	c.step(10*time.Minute, false)
	c.wantRuns("ten minutes later", 1, 3)
	c.wantParent("ten minutes later", "d-b", "d-a")
}

// What changes between the first listing and the first look has nothing to be
// told from, and a file that went has no time: its folder's says it.
func testBeforeTheFirstLook(t *testing.T) {
	for _, name := range []string{workspaceConfig, ".niwa", "the root", "niwa's configuration"} {
		root := workspace(t)
		c := newClocked(t, listed(root+":a"))
		c.NiwaConfig = niwarun.ConfigFile(t.TempDir(), "")
		file(t, c.NiwaConfig, "", c.now().Add(-time.Hour))
		age(t, filepath.Dir(c.NiwaConfig), c.now().Add(-time.Hour))
		// The first look is held back, so that the change comes before it.
		c.Loop.mu.Lock()
		c.ticks, c.last = 1, c.now()
		c.Loop.mu.Unlock()
		c.tick()
		c.settle()
		path := filepath.Join(root, strings.TrimPrefix(name, "the root"))
		if name == "niwa's configuration" {
			path = c.NiwaConfig
		}
		remove(t, path)
		c.jump(Tick)
		c.step(5*time.Second, false)
		if lists, _ := c.niwa.counts(""); lists != 2 {
			t.Errorf("with %s gone before the first look, %d listings ran, want 2", name, lists)
		}
	}
}
