package api

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// A session's log that can't be written doesn't hold up the person's click: the
// reply is on its way to the session by then, and the click says so.
func TestAClickWhileTheLogStalls(t *testing.T) {
	for _, c := range []struct{ body, outcome string }{
		{allowIt, pagedata.OutcomeAllowed},
		{denyIt, pagedata.OutcomeDenied},
	} {
		s := newHostedStage(t)
		stalled, written := make(chan struct{}), make(chan permreq.Line, 1)
		s.answerer = s.hosted.Answerer("d1", func(l permreq.Line) {
			<-stalled
			written <- l
		})
		s.says(t, "present", "d1")
		reply := s.ask(bash("ls"))
		card := s.card(t)

		clicked := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			clicked <- send(t, s.h, "POST", "/api/tasks/d1/requests/"+card.ID, c.body, acting)
		}()
		select {
		case rec := <-clicked:
			if rec.Code != 200 || rec.Body.String() != applied+"\n" {
				t.Errorf("the click was told %d %s", rec.Code, rec.Body.String())
			}
		case <-time.After(3 * time.Second):
			t.Error("the click never returns while the log is stuck")
		}
		if ls := lines(s.read(t, "d1")); len(ls) != 1 || ls[0].Outcome != c.outcome {
			t.Errorf("the conversation says %+v", ls)
		}

		close(stalled)
		if l := <-written; l.Outcome != c.outcome {
			t.Errorf("the log says %+v", l)
		}
		if a := answered(t, reply); a.Allow != (c.body == allowIt) || !a.ByPerson {
			t.Errorf("the session was told %+v", a)
		}
	}
}
