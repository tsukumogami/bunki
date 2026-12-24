package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// probeArgs is the version probe's command line.
var probeArgs = []string{"sessions", "--json", "bunki-version-probe"}

// waitState asks for the workspaces, as a person reopening the new-session
// box does, until the document's state is want. The time allowed is far more
// than the change needs, for a loaded machine.
func (s started) waitState(t *testing.T, cred, want string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		got := s.workspaces(t, cred).State
		if got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("workspaces state = %s, want %s: the page keeps the old reading until bunki-core restarts", got, want)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// replaceNiwa puts a new file in the fake niwa's place whose version probe
// is answered with answer, as an upgrade or a downgrade does.
func replaceNiwa(t *testing.T, l fixture.Layout, answer string) {
	t.Helper()
	niwa := filepath.Join(l.NiwaDir, "niwa")
	program, err := os.ReadFile(niwa)
	if err != nil {
		t.Fatal(err)
	}
	setProbeAnswer(t, l, answer)
	next := niwa + ".next"
	if err := os.WriteFile(next, program, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, niwa); err != nil {
		t.Fatal(err)
	}
}

func setProbeAnswer(t *testing.T, l fixture.Layout, answer string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(l.NiwaDir, "sessions.bunki-version-probe.stdout.txt"), []byte(answer+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// probes counts the version probes niwa ran.
func probes(t *testing.T, l fixture.Layout) int {
	t.Helper()
	n := 0
	for _, c := range niwaCalls(t, l) {
		if slices.Equal(c.Args, probeArgs) {
			n++
		}
	}
	return n
}

// TestNiwaChangesWhileRunning is bunki#18: niwa is installed, upgraded,
// downgraded and removed while bunki-core runs, and the page's next asks say
// so without a restart.
func TestNiwaChangesWhileRunning(t *testing.T) {
	for _, c := range []struct {
		what   string
		before func(t *testing.T, l fixture.Layout)
		from   string
		change func(t *testing.T, l fixture.Layout)
		to     string
	}{
		{"installed", hideNiwa, api.StateMissing, showNiwa, api.StateReady},
		{"upgraded", func(t *testing.T, l fixture.Layout) { setProbeAnswer(t, l, fixture.ProbeUsage) }, api.StateTooOld,
			func(t *testing.T, l fixture.Layout) { replaceNiwa(t, l, fixture.ProbeRefusal) }, api.StateReady},
		// An old niwa still answers `niwa workspace list --json`, so nothing
		// but its version tells.
		{"downgraded", nil, api.StateReady,
			func(t *testing.T, l fixture.Layout) { replaceNiwa(t, l, fixture.ProbeUsage) }, api.StateTooOld},
		{"removed", nil, api.StateReady, hideNiwa, api.StateMissing},
	} {
		t.Run(c.what, func(t *testing.T) {
			l, err := fixture.Create(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if c.before != nil {
				c.before(t, l)
			}
			s := start(t, l, l.NiwaDir)
			cred := s.exchange(t)
			if got := s.workspaces(t, cred).State; got != c.from {
				t.Fatalf("workspaces state at start = %s, want %s", got, c.from)
			}
			c.change(t, l)
			s.waitState(t, cred, c.to)

			// A start agrees with the document: it runs only with a niwa
			// that's ready, and once.
			want, dispatches := "refused", 0
			if c.to == api.StateReady {
				want, dispatches = "started", 1
			}
			res := s.start(t, cred, startBody(t, l.Workspace, "plain", "fix it", ""))
			if res.Result != want {
				t.Fatalf("start = %+v, want %s", res, want)
			}
			if c.to != api.StateReady && res.Reason != c.to {
				t.Fatalf("start refused with %q, want %q", res.Reason, c.to)
			}
			if got := dispatchRuns(t, l); got != dispatches {
				t.Fatalf("niwa ran %d dispatches, want %d", got, dispatches)
			}
		})
	}
}

// TestNoProbeWhileNiwaIsReady: with a ready niwa whose calls succeed, the
// probe at start is the only one, however often the page asks.
func TestNoProbeWhileNiwaIsReady(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := start(t, l, l.NiwaDir)
	cred := s.exchange(t)
	// Asks go on past the least time between probes, so that time isn't
	// what keeps the count at one.
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if got := s.workspaces(t, cred).State; got != api.StateReady {
			t.Fatalf("workspaces state = %s, want ready", got)
		}
	}
	if res := s.start(t, cred, startBody(t, l.Workspace, "plain", "fix it", "")); res.Result != "started" {
		t.Fatalf("start = %+v, want started", res)
	}
	if got := s.workspaces(t, cred).State; got != api.StateReady {
		t.Fatalf("workspaces state after a start = %s, want ready", got)
	}
	if n := probes(t, l); n != 1 {
		t.Fatalf("niwa ran %d version probes, want the one at start", n)
	}
}

func hideNiwa(t *testing.T, l fixture.Layout) {
	t.Helper()
	niwa := filepath.Join(l.NiwaDir, "niwa")
	if err := os.Rename(niwa, niwa+".hidden"); err != nil {
		t.Fatal(err)
	}
}

func showNiwa(t *testing.T, l fixture.Layout) {
	t.Helper()
	niwa := filepath.Join(l.NiwaDir, "niwa")
	if err := os.Rename(niwa+".hidden", niwa); err != nil {
		t.Fatal(err)
	}
}

// dispatchRuns counts the dispatches niwa ran; none when niwa never ran.
func dispatchRuns(t *testing.T, l fixture.Layout) int {
	t.Helper()
	n := 0
	for _, c := range niwaCalls(t, l) {
		if len(c.Args) > 0 && c.Args[0] == "dispatch" {
			n++
		}
	}
	return n
}
