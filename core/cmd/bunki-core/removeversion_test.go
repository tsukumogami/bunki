package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// TestNoRemovalWithAnOlderNiwa: a niwa that turns too old, or gives no
// version, while bunki-core runs and with its file unchanged removes nothing,
// and the same request goes through once niwa is new enough.
func TestNoRemovalWithAnOlderNiwa(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The fixture's one session is running, which niwa refuses to remove; here
	// niwa removes it.
	answer := strings.ReplaceAll(fixture.CleanupRemoved, fixture.RemovedSessionID, fixture.SessionID)
	for name, text := range map[string]string{"stdout.txt": answer + "\n", "exit.txt": "0"} {
		if err := os.WriteFile(filepath.Join(l.NiwaDir, "cleanup."+fixture.SessionID+"."+name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := start(t, l, l.NiwaDir)
	cred := s.exchange(t)
	if got := s.workspaces(t, cred).State; got != api.StateReady {
		t.Fatalf("workspaces state at start = %s, want ready", got)
	}
	id := s.list(t, cred).Tasks[0].ID
	remove := func() api.ActResult {
		t.Helper()
		status, body := do(t, "POST", s.base+"api/tasks/"+id+"/remove", "{}", map[string]string{guard.CredentialHeader: cred, "Origin": s.origin})
		var res api.ActResult
		if err := json.Unmarshal(body, &res); status != 200 || err != nil {
			t.Fatalf("remove = %d %s (%v)", status, body, err)
		}
		return res
	}
	cleanups := func() (n int) {
		for _, c := range niwaCalls(t, l) {
			if c.Args[0] == "cleanup" {
				n++
			}
		}
		return n
	}
	const getIt = "bunki needs niwa v0.71.0 or later. To install or update it, run this in a terminal: curl -fsSL https://raw.githubusercontent.com/tsukumogami/niwa/main/install.sh | sh"
	for _, c := range []struct{ answer, reason, sentence string }{
		{fixture.OldNiwaVersion, "too-old", getIt},
		{fixture.DevNiwaVersion, "version-unknown", "bunki can't read this niwa's version, so it won't remove a session with it. " + getIt},
	} {
		// Past the least time between probes, so the removal reads again.
		time.Sleep(niwarun.ProbeGap + 200*time.Millisecond)
		if err := l.SetNiwaVersion(c.answer); err != nil {
			t.Fatal(err)
		}
		res := remove()
		if res.Result != "refused" || res.Reason != c.reason || res.Sentence != c.sentence {
			t.Errorf("with %q, remove = %+v, want refused, %s and %q", c.answer, res, c.reason, c.sentence)
		}
		if n := cleanups(); n != 0 {
			t.Fatalf("with %q, niwa ran %d cleanups, want none", c.answer, n)
		}
	}
	time.Sleep(niwarun.ProbeGap + 200*time.Millisecond)
	if err := l.SetNiwaVersion(fixture.NiwaVersion); err != nil {
		t.Fatal(err)
	}
	if res := remove(); res.Result != "removed" || cleanups() != 1 {
		t.Fatalf("with a new enough niwa, remove = %+v after %d cleanups, want removed after one", res, cleanups())
	}
	calls := niwaCalls(t, l)
	for i, c := range calls {
		if c.Args[0] == "cleanup" {
			t.Logf("the cleanup started %v after its version probe did", c.At.Sub(calls[i-1].At))
		}
	}
}
