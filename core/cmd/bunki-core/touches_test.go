package main

import (
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// A started bunki-core knows its own data folder, so a request that names
// it carries the warning that it touches bunki's own files, and one that
// doesn't carries none.
func TestStartedCoreWarnsOfItsOwnFolder(t *testing.T) {
	// The race detector otherwise keeps each hook a second at its exit.
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	data := handOffDir(t)
	core := startTestCore(t, l, data, "")
	cred := core.s.exchange(t)
	c := fixture.Client{Base: core.s.base, Origin: core.s.origin, Credential: cred}
	id := core.s.taskID(t, cred)
	last := ""
	for _, ask := range []struct {
		command string
		touches bool
	}{
		{"cat '" + data + "/state.json'", true},
		{"cat /somewhere/else/state.json", false},
	} {
		if err := fixture.SetPermissionPrompt(l); err != nil {
			t.Fatal(err)
		}
		hook, err := fixture.RunHook(data, l.Root, fixture.HookInput(fixture.SessionID, ask.command))
		if err != nil {
			t.Fatal(err)
		}
		card, err := c.WaitCard(id, last)
		if err != nil {
			t.Fatal(err)
		}
		last = card.ID
		var doc pagedata.Conversation
		if err := c.Do("GET", "api/tasks/"+id+"/conversation", "", &doc); err != nil {
			t.Fatal(err)
		}
		if doc.Card == nil || doc.Card.Text != fixture.CardOf(ask.command) || doc.Card.TouchesBunki != ask.touches {
			t.Errorf("the request for %q shows %+v, want the warning: %v", ask.command, doc.Card, ask.touches)
		}
		if status, body, err := c.Answer(id, card.ID, "deny"); err != nil || status != 200 {
			t.Fatalf("denying it = %d %s (%v)", status, body, err)
		}
		if _, err := hook.Wait(5 * time.Second); err != nil {
			t.Fatal(err)
		}
	}
}
