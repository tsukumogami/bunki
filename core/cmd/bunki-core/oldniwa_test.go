package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// With niwa v0.70.0, which bunki-core starts no session and removes none with,
// a person who opened bunki-core by itself still sees their sessions, reads a
// conversation and sends a message.
func TestWhatGoesOnWithAnOlderNiwa(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(fixture.OldNiwaVersion, " 0.70.0") {
		t.Fatalf("the older niwa answers %q, want version 0.70.0", fixture.OldNiwaVersion)
	}
	if err := l.SetNiwaVersion(fixture.OldNiwaVersion); err != nil {
		t.Fatal(err)
	}
	s := start(t, l, l.NiwaDir)
	cred := s.exchange(t)
	if got := s.workspaces(t, cred).State; got != "too-old" {
		t.Fatalf("workspaces state = %s, want too-old", got)
	}
	id := s.taskID(t, cred)
	status, body := do(t, "GET", s.base+"api/tasks/"+id+"/conversation", "", map[string]string{guard.CredentialHeader: cred})
	var conversation struct {
		Status string
		Items  []any
	}
	if err := json.Unmarshal(body, &conversation); status != 200 || err != nil || conversation.Status != "ok" || len(conversation.Items) == 0 {
		t.Errorf("conversation = %d %s, want its items", status, body)
	}
	status, body = do(t, "POST", s.base+"api/tasks/"+id+"/messages", `{"text":"heron","mode":"now"}`,
		map[string]string{"Origin": s.origin, guard.CredentialHeader: cred})
	var sent struct{ Result string }
	if err := json.Unmarshal(body, &sent); status != 200 || err != nil || sent.Result != "delivered" {
		t.Errorf("send = %d %s, want delivered", status, body)
	}
}
