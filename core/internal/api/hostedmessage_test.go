package api

import (
	"encoding/json"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// A message to a session bunki runs itself is refused in every mode, whatever
// niwa and the marks say of it: niwa isn't run, nothing is held, and a request
// the session has open stays open. One to niwa's own session goes as before.
func TestAMessageToASessionBunkiRunsItself(t *testing.T) {
	const sentence = "bunki can't send messages to this session yet. Nothing was sent."
	for _, c := range []struct{ name, id, mark string }{
		{"niwa lists it", "d1", pagedata.MarkWaiting},
		{"niwa doesn't list it", "d9", pagedata.MarkWaiting},
		{"it reads as gone", "d1", pagedata.MarkGone},
	} {
		for _, mode := range []string{modeNow, modeInterrupt, modeDecline, modeHold} {
			t.Run(c.name+", "+mode, func(t *testing.T) {
				// The store first: the last server made has the credential.
				_, st := storeServer(t, openData(t), nil)
				s := newHostedStage(t)
				niwa := &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
				s.srv.messenger = niwa
				s.srv.SetHeld(st)
				s.srv.SetMarks(markedAs(c.mark))
				s.answerer = s.hosted.Answerer(c.id, nil)
				s.hosted.Restore(c.id, "/ws", nil)
				s.hosted.Viewed(permreq.View{Workspace: "/ws", Task: c.id, Window: "w", Word: 1, Open: true})
				before := s.hosted.Changes()
				s.ask(bash("make"))
				eventually(t, "the card", func() bool { return s.hosted.Changes() > before })
				id := s.hosted.Card(c.id).ID

				rec := send(t, s.h, "POST", "/api/tasks/"+c.id+"/messages", `{"text":"heron","mode":"`+mode+`"}`, acting)
				if len(niwa.calls) != 0 {
					t.Errorf("the message goes to niwa: %q", niwa.calls)
				}
				var got ActResult
				if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 200 ||
					got.Result != resultRefused || got.Reason != "own-session" || got.Sentence != sentence {
					t.Errorf("answer %d %s, want refused/own-session with its sentence", rec.Code, rec.Body.String())
				}
				if all := st.All(); len(all) != 0 {
					t.Errorf("a message was held: %+v", all)
				}
				if card := s.hosted.Card(c.id); card == nil || card.ID != id {
					t.Errorf("the card is %+v, want the request still open", card)
				}
			})
		}
	}

	s := newHostedStage(t)
	niwa := &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
	s.srv.messenger = niwa
	if rec := send(t, s.h, "POST", "/api/tasks/d2/messages", `{"text":"heron","mode":"now"}`, acting); rec.Code != 200 || len(niwa.calls) != 1 {
		t.Errorf("a message to niwa's own session got %d %s and niwa ran %q", rec.Code, rec.Body.String(), niwa.calls)
	}
}
