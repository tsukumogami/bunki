package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// A request answered in the terminal before niwa lists its session gets no card
// once the session is listed. Claude Code leaves its hook running, so only the
// session's status record tells: bunki lets the hook go and never holds the
// request.
func TestRequestAnsweredBeforeItsSessionIsListed(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	answer := filepath.Join(l.NiwaDir, "sessions.stdout.txt")
	listSessions(t, l, nil)
	data := handOffDir(t)
	core := startTestCore(t, l, data, "")
	c := fixture.Client{Base: core.s.base, Origin: core.s.origin, Credential: core.s.exchange(t)}

	// bunki lists once as it starts, and next only for the request.
	listings := func() int {
		runs, err := l.NiwaRuns()
		if err != nil {
			t.Fatal(err)
		}
		return runs["listing"]
	}
	waitListings := func(n int) {
		t.Helper()
		for until := time.Now().Add(fixture.CardLimit); listings() < n; time.Sleep(50 * time.Millisecond) {
			if time.Now().After(until) {
				t.Fatalf("niwa has listed %d times within %s, want %d", listings(), fixture.CardLimit, n)
			}
		}
	}
	waitListings(1)
	if err := fixture.SetPermissionPrompt(l); err != nil {
		t.Fatal(err)
	}
	hook, err := fixture.RunHook(data, l.Root, fixture.HookInput(fixture.SessionID, fixture.DeniedCommand))
	if err != nil {
		t.Fatal(err)
	}
	// The request has reached bunki once niwa is run for it. One found sooner
	// than ReadingGap after that isn't checked against the record.
	waitListings(2)
	time.Sleep(permreq.ReadingGap + time.Second)
	if err := fixture.SetIdle(l); err != nil {
		t.Fatal(err)
	}
	if !hook.Running() {
		t.Fatal("the hook ended before niwa listed the session")
	}

	if err := os.Remove(answer); err != nil {
		t.Fatal(err)
	}
	records := filepath.Join(l.Workspace, ".niwa", "sessions")
	if err := os.MkdirAll(records, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(records, "written.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := hook.Wait(fixture.CardLimit); err != nil || out != "" {
		t.Fatalf("the hook printed %q (%v), want it let go with nothing", out, err)
	}
	var changes struct{ Seq int }
	if err := c.Do("GET", "api/changes", "", &changes); err != nil {
		t.Fatal(err)
	}
	if changes.Seq != 0 {
		t.Errorf("the count of changes is %d, want 0: the request was held, and its card shown", changes.Seq)
	}
}
