package main

import (
	"slices"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// TestScriptWaits runs the scripted session's wait and mode part
// (fixture.ScriptWaits) against bunki-core in this process, with the
// fixture session's turn ended: the three routes answer what the fake koto
// says, can't tell when it fails or overruns, and answer again after. The
// end-to-end test and the sentinel run the same part inside the whole
// script against a built binary. From koto-calls.log it then checks that
// every read ran from /, that the three overrun reads were cut (none logged
// an end) and that every other read ended by itself within the cut.
func TestScriptWaits(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.EndTurn(l); err != nil {
		t.Fatal(err)
	}
	s := start(t, l, l.Path())
	cred := s.exchange(t)
	id := s.taskID(t, cred)
	if got := s.marksByName(t, cred)[fixture.TaskName]; got != pagedata.MarkYourTurn {
		t.Fatalf("the fixture task is marked %q, want your_turn", got)
	}
	c := fixture.Client{Base: s.base, Origin: s.origin, Credential: cred}
	if err := fixture.ScriptWaits(l, c, id, t.Logf); err != nil {
		t.Fatal(err)
	}

	calls, err := fixture.ReadCalls(l.KotoLog())
	if err != nil {
		t.Fatal(err)
	}
	kinds := [][]string{fixture.WaitArgs(fixture.SessionID), fixture.RaiserWaitArgs("anchor-" + fixture.SessionID), fixture.ModeArgs(fixture.SessionID)}
	counts := map[int]int{}
	cut := 0
	for _, call := range calls {
		k := slices.IndexFunc(kinds, func(args []string) bool { return slices.Equal(args, call.Args) })
		if k < 0 {
			continue
		}
		if call.Dir != "/" {
			t.Errorf("koto ran %q from %s, want /", call.Args, call.Dir)
		}
		counts[k]++
		took, ended := call.Ended()
		switch {
		case !ended:
			cut++
		case took > kotorun.Timeout:
			t.Errorf("koto's %q ran %s, past the %s cut", call.Args, took, kotorun.Timeout)
		}
	}
	for k, want := range []int{fixture.ScriptWaitReads, fixture.ScriptRaiserReads, fixture.ScriptModeReads} {
		if counts[k] != want {
			t.Errorf("koto ran %q %d times, want %d", kinds[k], counts[k], want)
		}
	}
	// One harness, one raiser and one mode read overran.
	if cut != 3 {
		t.Errorf("%d reads logged no end, want the 3 overrun reads", cut)
	}
}
