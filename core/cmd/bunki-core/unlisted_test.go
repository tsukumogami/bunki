package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// niwa lists a session only a moment after it started it, so the session's
// first permission request can come before. Here the listing is held back for
// 3 seconds past the request, which is over a second longer than bunki needs
// to run niwa once and find the session missing. The request waits meanwhile,
// and the card shows once niwa has written the session's record.
func TestRequestBeforeItsSessionIsListed(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	answer := filepath.Join(l.NiwaDir, "sessions.stdout.txt")
	listSessions(t, l, nil)
	data := handOffDir(t)
	core := startTestCore(t, l, data, "")
	cred := core.s.exchange(t)
	c := fixture.Client{Base: core.s.base, Origin: core.s.origin, Credential: cred}

	if err := fixture.SetPermissionPrompt(l); err != nil {
		t.Fatal(err)
	}
	hook, err := fixture.RunHook(data, l.Root, fixture.HookInput(fixture.SessionID, fixture.DeniedCommand))
	if err != nil {
		t.Fatal(err)
	}
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until); time.Sleep(50 * time.Millisecond) {
		if !hook.Running() {
			t.Fatal("bunki closes the request without an answer and shows no card, before niwa lists the session")
		}
	}

	// niwa lists the session, having written its record.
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
	listed := time.Now()
	// The count of changes is all that's asked for until the request is held:
	// any other read would have bunki run niwa itself.
	for seq := 0; seq == 0; time.Sleep(50 * time.Millisecond) {
		var changes struct{ Seq int }
		if err := c.Do("GET", "api/changes", "", &changes); err != nil {
			t.Fatal(err)
		}
		if seq = changes.Seq; seq == 0 && time.Since(listed) > fixture.CardLimit {
			t.Fatalf("no request was held within %s of niwa listing its session", fixture.CardLimit)
		}
	}
	t.Logf("the request was held %s after niwa listed the session", time.Since(listed).Round(100*time.Millisecond))
	card, err := c.WaitCard(fixture.DispatchID, "")
	if err != nil {
		t.Fatal(err)
	}
	status, body, err := c.Answer(fixture.DispatchID, card.ID, "allow")
	if err != nil || status != 200 {
		t.Fatalf("the answer got %d %s (%v), want 200", status, body, err)
	}
	if out, err := hook.Wait(fixture.CardLimit); err != nil || out != fixture.AllowLine+"\n" {
		t.Fatalf("the hook printed %q (%v), want the allow", out, err)
	}
}
