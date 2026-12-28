package makes

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// Each line of a make niwa printed changes the state to exactly what it says,
// before the next line comes. TestMakeWorkspace in core/cmd/bunki-core has the
// page's side of it: how soon the state shows there.
func TestEachRecordedLineShowsBeforeTheNext(t *testing.T) {
	stream, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "niwa", "v0.49.0", "make-api-web.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(stream)), "\n")
	answer := len(lines) - 1

	// Written out by hand: the steps, then the repositories.
	want := []string{
		"config=running |",
		"config=done |",
		"config=done register=running |",
		"config=done register=done |",
		"config=done register=done clone=running |",
		"config=done register=done clone=running | api=waiting web=waiting",
		"config=done register=done clone=running | api=cloning web=waiting",
		"config=done register=done clone=running | api=cloning web=cloning",
		"config=done register=done clone=running | api=cloning web=cloned",
		"config=done register=done clone=running | api=cloned web=cloned",
		"config=done register=done clone=done | api=cloned web=cloned",
		"config=done register=done clone=done content=running | api=cloned web=cloned",
		"config=done register=done clone=done content=done | api=cloned web=cloned",
	}
	if len(want) != answer {
		t.Fatalf("the recording has %d lines before its answer, want %d", answer, len(want))
	}

	d, _ := openDir(t)
	f := newFake()
	m := New(context.Background(), d, f, testGrace)
	if _, err := m.Start(request(t)); err != nil {
		t.Fatal(err)
	}
	for i, line := range lines[:answer] {
		f.say(t, line)
		got := shown(m.State())
		for deadline := time.Now().Add(5 * time.Second); got != want[i] && time.Now().Before(deadline); got = shown(m.State()) {
			time.Sleep(10 * time.Millisecond)
		}
		if got != want[i] {
			t.Fatalf("after line %d the state is %q, want %q", i, got, want[i])
		}
	}
	f.say(t, lines[answer])
	f.finish(m, niwarun.StreamResult{})
	if st := m.State(); st.Current != nil || st.Last == nil || st.Last.Result != Finished {
		t.Fatalf("state after niwa's answer = %+v %+v, want the make finished", st.Current, st.Last)
	}
}

// shown is st's current make as its steps, then its repositories.
func shown(st State) string {
	if st.Current == nil {
		return "no make"
	}
	var steps, repos []string
	for _, s := range st.Current.Steps {
		steps = append(steps, s.Name+"="+s.State)
	}
	for _, r := range st.Current.Repos {
		repos = append(repos, r.Name+"="+r.State)
	}
	return strings.TrimSpace(strings.Join(steps, " ") + " | " + strings.Join(repos, " "))
}
