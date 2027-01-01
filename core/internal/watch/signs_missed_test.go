package watch

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/spelling"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// Cases of TestNiwaOnSignsAlone in which a change could be missed: no look saw
// what it changed from, or nothing on disk moves when it comes.

// A session whose end no mark tells of has its listing too, once: one that ended
// before the first look at it, one whose mark was unknown all along, and one niwa
// can't tell of.
func testEndOutOfSight(t *testing.T) {
	for _, tc := range []struct {
		name  string
		job   string // its job state's name as the first look comes, "" for none
		lists int
	}{
		{"with no job state", "", 2},
		{"with its job state there", "a", 1},
	} {
		t.Run("before the first look, "+tc.name, func(t *testing.T) {
			root := workspace(t)
			c := &signing{marking: newMarking(t, root+":a"), root: root}
			c.jobs = filepath.Join(c.HarnessHome, "jobs")
			c.lists(func(res *tasks.SourceResult) {
				res.Sessions[0].ShortID, res.Sessions[0].CurrentName = "short-a", "a"
			})
			file(t, c.job("a"), `{"name":"a"}`, c.now().Add(-time.Hour))
			c.says(1, "s-a", busyRecord)
			// The first look is held back, so that the end comes before it.
			c.Loop.mu.Lock()
			c.ticks, c.last = 1, c.now()
			c.Loop.mu.Unlock()
			c.tick()
			c.settle()
			c.wantRuns("at the start", 1, 0)
			remove(t, filepath.Join(c.HarnessHome, "sessions", "1.json"))
			want := pagedata.MarkNotRunning
			if tc.job == "" {
				// niwa counts it as gone only once its job is.
				remove(t, filepath.Dir(c.job("a")))
				c.lists(func(res *tasks.SourceResult) { res.Sessions[0].Exists = "no" })
				want = pagedata.MarkGone
			}
			c.jump(Tick)
			c.passes(5 * time.Second)
			c.wantMark("5 seconds later", "d-a", want)
			c.passes(time.Hour)
			c.wantRuns("an hour later", tc.lists, 0)
		})
	}
	t.Run("with two processes", func(t *testing.T) {
		c := newSigning(t)
		c.says(1, "s-a", busyRecord)
		c.says(3, "s-a", busyRecord)
		c.passes(time.Minute)
		c.wantMark("while both run", "d-a", pagedata.MarkUnknown)
		remove(t, filepath.Join(c.HarnessHome, "sessions", "3.json"))
		c.ends(1)
		c.passes(5 * time.Second)
		c.wantMark("once both ended", "d-a", pagedata.MarkGone)
		c.passes(time.Hour)
		c.wantRuns("an hour after both ended", 2, 1)
	})
	t.Run("while niwa can't tell of it", func(t *testing.T) {
		c := newSigning(t)
		c.lists(func(res *tasks.SourceResult) { res.Sessions[0].Exists = "unknown" })
		// Its job state stays half written, so that only the end is a sign.
		file(t, c.job("a"), `{"na`, c.now())
		c.says(1, "s-a", busyRecord)
		c.touch(folders[0])
		c.passes(time.Minute)
		c.wantMark("while it works", "d-a", pagedata.MarkWorking)
		lists, _ := c.niwa.counts(c.root)
		c.ends(1)
		c.passes(5 * time.Second)
		c.wantMark("once it ended", "d-a", pagedata.MarkGone)
		c.passes(time.Hour)
		c.wantRuns("an hour after it ended", lists+1, 1)
	})
}

// niwa can't tell whether a session is there while its job state is half written.
// Once that can be read, the sessions are listed once more, and not again if niwa
// still can't tell.
func testExistsUnknown(t *testing.T) {
	for _, tc := range []struct{ name, exists, mark string }{
		{"niwa can then", "yes", pagedata.MarkNotRunning},
		{"niwa still can't", "unknown", pagedata.MarkUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newSigning(t)
			c.lists(func(res *tasks.SourceResult) { res.Sessions[0].Exists = "unknown" })
			file(t, c.job("a"), `{"na`, c.now())
			c.touch(folders[0])
			c.passes(time.Minute)
			c.wantMark("while it's half written", "d-a", pagedata.MarkUnknown)
			lists, _ := c.niwa.counts(c.root)

			c.lists(func(res *tasks.SourceResult) { res.Sessions[0].Exists = tc.exists })
			file(t, c.job("a"), `{"name":"a"}`, c.now())
			c.passes(5 * time.Second)
			c.wantMark("5 seconds after it was whole", "d-a", tc.mark)
			c.passes(time.Hour)
			c.wantRuns("an hour after it was whole", lists+1, 1)
		})
	}
}

// A job's folder that takes a while to go outlasts its job state, and until it's gone
// niwa can't tell whether the session is there. The sessions are listed once more
// after such an answer, and not again if niwa still can't tell.
func testSlowRemoval(t *testing.T) {
	for _, tc := range []struct{ name, exists, mark string }{
		{"niwa can tell then", "no", pagedata.MarkGone},
		{"niwa still can't", "unknown", pagedata.MarkUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newSigning(t)
			lists, trees := c.niwa.counts(c.root)
			c.lists(func(res *tasks.SourceResult) { res.Sessions[0].Exists = "unknown" })
			remove(t, c.job("a"))
			c.passes(3 * time.Second)
			c.wantRuns("while the folder is there", lists+1, trees)
			c.wantMark("while the folder is there", "d-a", pagedata.MarkUnknown)

			c.lists(func(res *tasks.SourceResult) { res.Sessions[0].Exists = tc.exists })
			remove(t, filepath.Dir(c.job("a")))
			c.passes(5 * time.Second)
			c.wantMark("5 seconds after it went", "d-a", tc.mark)
			c.passes(time.Hour)
			c.wantRuns("an hour after it went", lists+2, trees)
		})
	}
}

// An answer that's no listing is served from the session records, and niwa is
// asked again once a minute until it lists, though nothing on disk moves.
func testNoListing(t *testing.T) {
	c := newSigning(t)
	was := c.niwa.result
	c.niwa.set(func() { c.niwa.result = tasks.SourceResult{Mode: tasks.ModeRecords} })
	c.touch(folders[0])
	c.passes(5 * time.Second)
	c.wantRuns("with an answer that's no listing", 2, 1)
	c.wantSessions("from the records")
	c.niwa.set(func() { c.niwa.result = was })
	c.passes(50 * time.Second)
	c.wantRuns("within a minute of it", 2, 1)
	c.passes(15 * time.Second)
	c.wantSessions("a minute after it", "d-a", "d-b")
	lists, trees := c.niwa.counts(c.root)
	if lists != 3 {
		t.Errorf("a minute after it, %d listings ran in all, want 3", lists)
	}
	c.passes(time.Hour)
	c.wantRuns("an hour after niwa listed again", lists, trees)
}

// comesBack has the folder at root go and come back as it was, as when its disk is
// taken out and put in again: the times on its files are the old ones.
func comesBack(t *testing.T, root string, away func()) {
	t.Helper()
	if err := os.Rename(root, root+"-away"); err != nil {
		t.Fatal(err)
	}
	away()
	if err := os.Rename(root+"-away", root); err != nil {
		t.Fatal(err)
	}
	for _, path := range append([]string{workspaceConfig}, folders[:]...) {
		info, err := os.Stat(filepath.Join(root, path))
		if err != nil || time.Since(info.ModTime()) < time.Hour/2 {
			t.Fatalf("%s came back with a new time (%v), so the test shows nothing", path, err)
		}
	}
}

// A workspace that goes has one listing, and one more when it comes back.
func testWorkspaceBack(t *testing.T) {
	c := newSigning(t)
	was := c.niwa.result
	comesBack(t, c.root, func() {
		c.lists(func(res *tasks.SourceResult) { res.Workspaces[0].State, res.Sessions = "root-missing", nil })
		c.passes(10 * time.Minute)
		c.wantSessions("while it's away")
		if lists, _ := c.niwa.counts(c.root); lists != 2 {
			t.Errorf("while it's away, %d listings ran in all, want 2", lists)
		}
		c.niwa.set(func() { c.niwa.result = was })
	})
	c.passes(5 * time.Second)
	c.wantSessions("5 seconds after it came back", "d-a", "d-b")
	_, trees := c.niwa.counts(c.root)
	c.passes(time.Hour)
	c.wantRuns("an hour after it came back", 3, trees)
}

// A workspace niwa found missing, but which is there by the first look at it with
// old times on its files, has one listing more. One that niwa goes on calling
// missing has no others.
func testWorkspaceBeforeLook(t *testing.T) {
	for _, tc := range []struct {
		name  string
		found bool // whether niwa finds it when asked again
		want  []string
	}{
		{"found", true, []string{"d-a"}},
		{"still missing for niwa", false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := workspace(t)
			c := &signing{marking: newMarking(t, root+":a"), root: root}
			was := c.niwa.result
			c.lists(func(res *tasks.SourceResult) { res.Workspaces[0].State, res.Sessions = "root-missing", nil })
			c.passes(Tick)
			c.wantRuns("at the start", 1, 0)
			if tc.found {
				c.niwa.set(func() { c.niwa.result = was })
			}
			c.passes(5 * time.Second)
			c.wantSessions("5 seconds later", tc.want...)
			c.passes(time.Hour)
			c.wantRuns("an hour later", 2, 0)
		})
	}
}

// Two workspaces list one session, and niwa's answers on whether it's there differ
// while its job state is gone: each answer has its listing once. The sessions aren't
// listed again at every look.
func testTwoAnswers(t *testing.T) {
	one, two := workspace(t), workspace(t)
	c := &signing{marking: newMarking(t, one+":a", two+":b"), root: one}
	c.jobs = filepath.Join(c.HarnessHome, "jobs")
	c.lists(func(res *tasks.SourceResult) {
		for i := range res.Sessions {
			s := &res.Sessions[i]
			s.SessionID, s.ShortID, s.CurrentName = "s-a", "short-a", "a"
		}
	})
	file(t, c.job("a"), `{"name":"a"}`, c.now().Add(-time.Hour))
	c.passes(5 * time.Second)
	c.lists(func(res *tasks.SourceResult) { res.Sessions[1].Exists = "unknown" })
	remove(t, c.job("a"))
	c.touch(".niwa/sessions")
	c.passes(10 * time.Second)
	lists, _ := c.niwa.counts("")
	c.passes(time.Hour)
	if after, _ := c.niwa.counts(""); after != lists {
		t.Errorf("an hour in which nothing changed ran %d listings, want none", after-lists)
	}
}

// A session whose mode turns on what niwa says has its listing as it leaves a
// request bunki holds, though the look at the harness's records hangs, and once: the
// look that comes back finds it told of. Until it has hung for 10 seconds nothing is out of date, so
// that no listing runs for that.
func testRequestLeftWhileHung(t *testing.T) {
	c := newSigning(t)
	asks := false
	own := c.Status.Own
	c.Status.Own = func(ts []tasks.Task, read []marks.Mark) Own {
		c.mu.Lock()
		if asks {
			for i := range ts {
				if ts[i].Session.SessionID == "s-a" {
					read[i].Mark = pagedata.MarkWaiting
				}
			}
		}
		c.mu.Unlock()
		return own(ts, read)
	}
	c.lists(func(res *tasks.SourceResult) { res.Sessions[0].NiwaMode = "auto" })
	c.touch(folders[0])
	asksKoto(t, c.marking).shows(c.root)
	c.says(1, "s-a", busyRecord)
	c.passes(time.Minute)
	c.wantMark("while it works", "d-a", pagedata.MarkWorking)
	lists, trees := c.niwa.counts(c.root)

	release := hangAt(c.clocked, c.HarnessHome)
	c.stepWith("the harness", 2*time.Second)
	// Each tick works the marks out again in a goroutine no step waits for, and does
	// nothing while the one before is still at it. So what's asked changes between two
	// of them: one that read it as it was would leave the only tick here without effect.
	c.gathering.Lock()
	c.set(func() { asks = true })
	c.gathering.Unlock()
	c.tick()
	c.until("the request", func() bool { return c.entry("d-a").Mark == pagedata.MarkWaiting })
	c.stepWith("the harness", 2*time.Second-Tick) // The next tick is one that works them out.
	c.wantRuns("while it asks", lists, trees)
	c.gathering.Lock() // As above.
	c.set(func() { asks = false })
	c.gathering.Unlock()
	c.tick()
	c.until("the request to go", func() bool { return c.entry("d-a").Mark == pagedata.MarkWorking })
	c.stepWith("the harness", 3*time.Second)
	c.wantRuns("while the look hangs", lists+1, trees)
	release()
	c.settle()
	c.passes(time.Hour)
	c.wantRuns("an hour after the look came back", lists+1, trees)
}

// A look that can't read the harness's folder tells of no end, and the end it hid
// is told of once the folder can be read. A folder that's gone does tell of one:
// with no record no process runs.
func testEndWithNoFolder(t *testing.T) {
	for _, gone := range []bool{false, true} {
		c := newSigning(t)
		c.says(1, "s-a", busyRecord)
		c.passes(time.Minute)
		// The last listing is seconds old, so none runs for the folder within a minute.
		c.touch(folders[0])
		c.passes(5 * time.Second)
		c.wantRuns("before the folder went", 2, 1)
		sessions := filepath.Join(c.HarnessHome, "sessions")
		remove(t, sessions)
		if gone {
			c.passes(5 * time.Second)
			c.wantRuns("5 seconds after the folder went", 3, 1)
			continue
		}
		file(t, sessions, "", c.now())
		c.passes(40 * time.Second)
		c.wantRuns("while the folder can't be read", 2, 1)
		remove(t, sessions)
		folder(t, sessions)
		c.passes(5 * time.Second)
		c.wantRuns("5 seconds after it can be read, without the record", 3, 1)
	}
}

// A --workspace-root that's no absolute path never becomes a workspace, so niwa
// isn't asked again for it.
func testRelativeRoot(t *testing.T) {
	root := workspace(t)
	c := newClocked(t, listed(root+":a"), root, "relative")
	c.step(5*time.Second, false)
	if problems := c.listEntry().Problems; len(problems) != 1 {
		t.Errorf("the list tells of %+v, want the relative path alone", problems)
	}
	c.step(time.Hour, false)
	if lists, _ := c.niwa.counts(""); lists != 1 {
		t.Errorf("in an hour %d listings ran, want 1", lists)
	}
}

// A workspace named with --workspace-root isn't looked at while it's away, so niwa
// is asked once a minute until it's back.
func testNamedWorkspaceBack(t *testing.T) {
	root := workspace(t)
	c := newClocked(t, listed(root+":a"), root)
	c.Folders = spelling.New()
	c.step(5*time.Second, false)
	c.wantSessions("at the start", "d-a")
	comesBack(t, root, func() {
		c.step(5*time.Second, false)
		c.wantSessions("while it's away")
	})
	c.step(65*time.Second, false)
	c.wantSessions("a minute after it came back", "d-a")
	lists, _ := c.niwa.counts("")
	c.step(time.Hour, false)
	if after, _ := c.niwa.counts(""); after != lists {
		t.Errorf("the hour after it came back ran %d listings, want none", after-lists)
	}
}
