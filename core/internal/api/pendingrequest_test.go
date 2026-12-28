package api

import (
	"encoding/json"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// TestPendingRequestWithoutATable: bunki-core runs without a request table
// when the hook's socket can't be opened, and the delivery loop still asks
// before each send.
func TestPendingRequestWithoutATable(t *testing.T) {
	srv := testServer(nil, &source{}, &conversations{}, nil)
	if got := srv.PendingRequest("d1"); got != "" {
		t.Errorf("the pending request is %q, want none", got)
	}
	if got := srv.WaitsOnPerson("d1"); got != nil {
		t.Errorf("the session waits on %+v, want nothing", got)
	}
}

// A session bunki runs itself waits on a person by its own holder, for a question
// too, with a request table or without one.
func TestAnOwnSessionWaitsOnAPerson(t *testing.T) {
	question := child.Request{ID: "theirs", Tool: "AskUserQuestion", Input: json.RawMessage(
		`{"questions":[{"question":"Which?","header":"Pick","multiSelect":false,"options":[{"label":"One","description":"a"},{"label":"Two","description":"b"}]}]}`)}
	for name, req := range map[string]child.Request{"a request": bash("make"), "a question": question} {
		for _, table := range []bool{true, false} {
			s := newHostedStage(t)
			if !table {
				s.srv.requests = nil
			}
			look := func(id string) {
				t.Helper()
				got := ""
				if c := s.srv.WaitsOnPerson("d1"); c != nil {
					got = c.ID
				}
				if pending := s.srv.PendingRequest("d1"); got != id || pending != id {
					t.Errorf("%s, table %v: it waits on %q and %q is pending, want %q", name, table, got, pending, id)
				}
			}
			look("")
			s.hosted.Viewed(permreq.View{Workspace: "/ws", Task: "d1", Window: "w", Word: 1, Open: true})
			s.ask(req)
			id := ""
			eventually(t, name, func() bool {
				if c := s.hosted.Card("d1"); c != nil {
					id = c.ID
				}
				if q := s.hosted.Question("d1"); q != nil {
					id = q.ID
				}
				return id != ""
			})
			look(id)
		}
	}
}
