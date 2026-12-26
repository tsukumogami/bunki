package watch

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// workspace makes a workspace's folders, written an hour ago, and returns its
// root.
func workspace(t testing.TB) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range folders {
		folder(t, filepath.Join(root, name))
	}
	old := time.Now().Add(-time.Hour)
	file(t, filepath.Join(root, workspaceConfig), "", old)
	age(t, filepath.Dir(filepath.Join(root, workspaceConfig)), old)
	for _, name := range folders {
		age(t, filepath.Join(root, name), old)
	}
	return root
}

func folder(t testing.TB, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
}

func file(t testing.TB, path, text string, at time.Time) {
	t.Helper()
	folder(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	age(t, path, at)
}

func age(t testing.TB, path string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

// Each folder that says niwa's answer could differ sets off one run of the read
// it's a sign for, and no other.
func TestFolderSigns(t *testing.T) {
	for i, name := range folders {
		t.Run(name, func(t *testing.T) {
			root := workspace(t)
			c := newClocked(t, listed(root+":a"))
			c.SetLineage(c.niwa.lineage)
			c.step(5*time.Second, false)
			if lists, trees := c.niwa.counts(root); lists != 1 || trees != 1 {
				t.Fatalf("with nothing written, %d listings and %d lineage reads ran, want 1 of each", lists, trees)
			}
			age(t, filepath.Join(root, name), c.now())
			c.step(10*time.Second, false)
			wantLists, wantTrees := 2, 1
			if i == lineageFolder {
				wantLists, wantTrees = 1, 2
			}
			if lists, trees := c.niwa.counts(root); lists != wantLists || trees != wantTrees {
				t.Errorf("a write to %s made it %d listings and %d lineage reads, want %d and %d", name, lists, trees, wantLists, wantTrees)
			}
		})
	}
}

// A folder written while the first listing ran sets off another, though no
// look saw it any other way, and though its time can be from just before.
func TestWrittenDuringTheFirstListing(t *testing.T) {
	for _, after := range []time.Duration{time.Millisecond, -10 * time.Millisecond} {
		root := workspace(t)
		c := newClocked(t, listed(root+":a"))
		c.tick()
		c.settle()
		age(t, filepath.Join(root, folders[0]), c.now().Add(after))
		c.jump(Tick)
		c.step(5*time.Second, false)
		if lists, _ := c.niwa.counts(root); lists != 2 {
			t.Errorf("with the folder dated %v after the listing began, %d ran, want 2", after, lists)
		}
	}
}

// A link, or a file where a folder should be, counts as missing: it's a sign
// when it takes the folder's place, and nothing behind it is one.
func TestOtherKindsAreMissing(t *testing.T) {
	for _, kind := range []string{"a link", "a file", "nothing"} {
		t.Run(kind, func(t *testing.T) {
			root, elsewhere := workspace(t), workspace(t)
			c := newClocked(t, listed(root+":a"))
			c.step(5*time.Second, false)
			path := filepath.Join(root, folders[0])
			if err := os.RemoveAll(path); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "a link":
				if err := os.Symlink(filepath.Join(elsewhere, folders[0]), path); err != nil {
					t.Fatal(err)
				}
			case "a file":
				file(t, path, "", c.now())
			}
			c.step(5*time.Second, false)
			if lists, _ := c.niwa.counts(root); lists != 2 {
				t.Fatalf("with %s in the folder's place, %d listings ran, want 2", kind, lists)
			}
			age(t, filepath.Join(elsewhere, folders[0]), c.now())
			if kind == "a file" {
				age(t, path, c.now())
			}
			c.step(5*time.Second, false)
			if lists, _ := c.niwa.counts(root); lists != 2 {
				t.Errorf("a write behind %s made it %d listings, want 2", kind, lists)
			}
		})
	}
}

// withHarness gives c a harness folder with a record of session s-a.
func withHarness(t *testing.T, c *clocked) string {
	t.Helper()
	c.HarnessHome = t.TempDir()
	record(t, c, 1, "s-a", c.now().Add(-time.Hour))
	return c.HarnessHome
}

func record(t testing.TB, c *clocked, pid int, session string, at time.Time) {
	t.Helper()
	file(t, filepath.Join(c.HarnessHome, "sessions", fmt.Sprintf("%d.json", pid)), `{"sessionId":"`+session+`","status":"busy"}`, at)
}

// A status record of a session bunki doesn't know sets off one listing, and no
// more, however often it's written, when niwa doesn't list the session.
func TestUnknownRecord(t *testing.T) {
	c := newClocked(t, listed("/ws:a"))
	withHarness(t, c)
	record(t, c, 2, "s-old", c.now().Add(-time.Hour))
	c.step(5*time.Second, false)
	if lists, _ := c.niwa.counts(""); lists != 1 {
		t.Fatalf("%d listings ran for records older than the first, want 1", lists)
	}
	for i := range 20 {
		record(t, c, 3, "s-new", c.now())
		record(t, c, 1, "s-a", c.now())
		c.step(time.Second, false)
		if lists, _ := c.niwa.counts(""); i > 5 && lists != 2 {
			t.Fatalf("a record of a session niwa doesn't list made it %d listings, want 2", lists)
		}
	}
	c.niwa.set(func() { c.niwa.result = listed("/ws:a", "/ws:b") })
	record(t, c, 4, "s-b", c.now())
	c.step(5*time.Second, false)
	c.wantSessions("after a session's first record", "d-a", "d-b")
}

// A record written right after a listing began can be dated a little before it,
// and still has niwa asked again, once. When niwa doesn't list the session then
// either, that's the end of it, however often the record is written.
func TestRecordDatedJustBeforeTheListing(t *testing.T) {
	for _, s := range []struct {
		before time.Duration
		more   int
	}{{10 * time.Millisecond, 1}, {clockLag, 1}, {clockLag + time.Millisecond, 0}} {
		t.Run(s.before.String(), func(t *testing.T) {
			c := newClocked(t, listed("/ws:a"))
			withHarness(t, c)
			c.step(5*time.Second, false)
			c.List(context.Background())
			c.Loop.mu.Lock()
			began := c.list.last.at
			c.Loop.mu.Unlock()
			lists, _ := c.niwa.counts("")
			record(t, c, 2, "s-new", began.Add(-s.before))
			for range 30 {
				c.step(time.Second, false)
				record(t, c, 2, "s-new", c.now())
			}
			if after, _ := c.niwa.counts(""); after-lists != s.more {
				t.Errorf("a record dated %v before a listing had %d more run, want %d", s.before, after-lists, s.more)
			}
		})
	}
}

// A listed session's job state file sets off a listing when it goes, or the
// name in it changes, and not when anything else in it does.
func TestJobState(t *testing.T) {
	res := listed("/ws:a")
	res.Sessions[0].ShortID, res.Sessions[0].CurrentName = "short", "one"
	c := newClocked(t, res)
	path := filepath.Join(withHarness(t, c), "jobs", "short", "state.json")
	file(t, path, `{"name":"one","state":"working"}`, c.now().Add(-time.Hour))
	c.step(5*time.Second, false)
	for _, s := range []struct {
		what, text string
		want       int
	}{
		{"another state", `{"name":"one","state":"done"}`, 1},
		{"half a file", `{"name":"o`, 1},
		{"another name", `{"name":"two","state":"done"}`, 2},
	} {
		file(t, path, s.text, c.now())
		c.step(5*time.Second, false)
		if lists, _ := c.niwa.counts(""); lists != s.want {
			t.Fatalf("after %s in the job state, %d listings ran, want %d", s.what, lists, s.want)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	c.step(5*time.Second, false)
	if lists, _ := c.niwa.counts(""); lists != 3 {
		t.Errorf("after the job state went, %d listings ran, want 3", lists)
	}
}

// The records in a sessions folder that's a link are read, as the marker reads
// them for the page's list.
func TestLinkedSessionsFolder(t *testing.T) {
	c := newClocked(t, listed("/ws:a"))
	home := withHarness(t, c)
	moved := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.Rename(filepath.Join(home, "sessions"), moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, filepath.Join(home, "sessions")); err != nil {
		t.Fatal(err)
	}
	c.step(5*time.Second, false)
	c.Loop.mu.Lock()
	defer c.Loop.mu.Unlock()
	if p := c.places[harness]; p == nil || !p.looked {
		t.Fatal("the harness's folder wasn't looked at")
	}
	if _, ok := c.records["s-a"]; !ok || len(c.records) != 1 {
		t.Errorf("behind a link, the records are %+v, want the one of s-a", c.records)
	}
}

// A record or a job state that's a link or a folder counts as missing, and a
// short id that isn't one never goes into a path.
func TestHarnessOtherKinds(t *testing.T) {
	for _, kind := range []string{"a link", "a folder"} {
		t.Run(kind, func(t *testing.T) { testHarnessOtherKind(t, kind) })
	}
}

func testHarnessOtherKind(t *testing.T, kind string) {
	res := listed("/ws:a", "/ws:b")
	res.Sessions[0].ShortID, res.Sessions[1].ShortID = "short", "../jobs/short"
	c := newClocked(t, res)
	home := withHarness(t, c)
	target := filepath.Join(t.TempDir(), "elsewhere.json")
	file(t, target, `{"sessionId":"s-x","name":"x"}`, c.now().Add(time.Minute))
	folder(t, filepath.Join(home, "jobs", "short"))
	for _, path := range []string{"sessions/7.json", "jobs/short/state.json"} {
		if kind == "a folder" {
			folder(t, filepath.Join(home, path))
		} else if err := os.Symlink(target, filepath.Join(home, path)); err != nil {
			t.Fatal(err)
		}
	}
	c.look = func(path string) (fs.FileInfo, error) {
		if strings.HasPrefix(path, filepath.Join(home, "jobs")) && path != filepath.Join(home, "jobs", "short", "state.json") {
			t.Errorf("looked at %s", path)
		}
		return fsread.Lstat(path)
	}
	c.step(5*time.Second, false)
	if lists, _ := c.niwa.counts(""); lists != 1 {
		t.Errorf("%s in each file's place made it %d listings, want 1", kind, lists)
	}
	if looks := c.jobLooks(); len(looks) != 1 {
		t.Errorf("the job states to look at are %+v, want one", looks)
	}
	c.Loop.mu.Lock()
	defer c.Loop.mu.Unlock()
	if _, ok := c.records["s-a"]; !ok || len(c.records) != 1 {
		t.Errorf("with %s in a record's place, the records are %+v, want the other one alone", kind, c.records)
	}
	if j, looked := c.places[harness].jobs["s-a"]; !looked || j.there {
		t.Errorf("with %s in its place, the job state is %+v (looked at: %v), want it missing", kind, j, looked)
	}
}

// hangAt has every look under dir wait until the returned function is called.
func hangAt(c *clocked, dir string) (release func()) {
	gate := make(chan struct{})
	c.look = func(path string) (fs.FileInfo, error) {
		if strings.HasPrefix(path, dir+string(filepath.Separator)) {
			<-gate
		}
		return fsread.Lstat(path)
	}
	return func() { close(gate) }
}

// A look that hangs holds up no other look and no commit. After 10 seconds its
// workspace is out of date, until it comes back, and no second look is sent
// after it.
func TestLookHangs(t *testing.T) {
	one, two := workspace(t), workspace(t)
	c := newClocked(t, listed(one+":a", two+":b"))
	release := hangAt(c, one)
	c.tick()
	c.until("the first listing", func() bool { return !c.listEntry().Waiting })
	c.jump(Tick)
	ticking := func(d time.Duration) {
		for ; d > 0; d -= Tick {
			c.tick()
			c.until("the other workspace's look", func() bool {
				c.Loop.mu.Lock()
				defer c.Loop.mu.Unlock()
				p := c.places[two]
				return c.list.running == nil && (p == nil || !p.busy)
			})
			c.jump(Tick)
		}
	}
	ticking(2 * time.Second)
	c.Loop.mu.Lock()
	out := c.places[one].out
	c.Loop.mu.Unlock()
	ticking(out.Add(10 * time.Second).Sub(c.now()))
	if stale := c.listEntry().StaleWorkspaces; len(stale) != 0 {
		t.Errorf("inside 10 seconds, the workspaces out of date are %+v", stale)
	}
	ticking(Tick)
	if stale := c.listEntry().StaleWorkspaces; len(stale) != 1 {
		t.Errorf("at 10 seconds, the workspaces out of date are %+v, want one", stale)
	}
	c.niwa.set(func() { c.niwa.result = listed(one+":a", two+":b", two+":c") })
	age(t, filepath.Join(two, folders[0]), c.now())
	ticking(4 * time.Second)
	c.wantSessions("with one workspace's look hanging", "d-a", "d-b", "d-c")
	stale := c.listEntry().StaleWorkspaces
	if len(stale) != 1 || stale[0].Root != one || stale[0].Reason == "" {
		t.Errorf("after 10 seconds, the workspaces out of date are %+v, want %s", stale, one)
	}
	c.Loop.mu.Lock()
	hung := c.places[one]
	c.Loop.mu.Unlock()

	// Off the list and on again, the workspace still has its one look.
	c.niwa.set(func() { c.niwa.result = listed(two + ":b") })
	c.List(context.Background())
	ticking(2 * time.Second)
	c.niwa.set(func() { c.niwa.result = listed(one+":a", two+":b") })
	c.List(context.Background())
	ticking(2 * time.Second)
	c.Loop.mu.Lock()
	if c.places[one] != hung {
		t.Error("a second look was sent after one that hangs")
	}
	c.Loop.mu.Unlock()

	release()
	c.settle()
	if stale := c.listEntry().StaleWorkspaces; len(stale) != 0 {
		t.Errorf("once the look came back, the workspaces out of date are %+v", stale)
	}
}

// When it's the harness's folder that hangs, every workspace is out of date.
func TestHarnessHangs(t *testing.T) {
	c := newClocked(t, listed("/one:a", "/two:"))
	release := hangAt(c, withHarness(t, c))
	for range 50 {
		c.tick()
		c.until("the listing", func() bool { return !c.listEntry().Waiting })
		c.jump(Tick)
	}
	if stale := c.listEntry().StaleWorkspaces; len(stale) != 2 || stale[0].Root != "/one" || stale[1].Root != "/two" {
		t.Errorf("the workspaces out of date are %+v, want both", stale)
	}
	release()
	c.settle()
	if stale := c.listEntry().StaleWorkspaces; len(stale) != 0 {
		t.Errorf("once the look came back, the workspaces out of date are %+v", stale)
	}
}

// With a niwa too old to list, the workspaces looked at are the ones bunki-core
// was told of.
func TestRecordsMode(t *testing.T) {
	root := workspace(t)
	res := listed(root + ":a")
	res.Mode, res.Workspaces = tasks.ModeRecords, nil
	c := newClocked(t, res, root)
	c.step(5*time.Second, false)
	age(t, filepath.Join(root, folders[0]), c.now())
	c.step(5*time.Second, false)
	if lists, _ := c.niwa.counts(""); lists != 2 {
		t.Errorf("a write in a workspace bunki was told of made it %d listings, want 2", lists)
	}
}
