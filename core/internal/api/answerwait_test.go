package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

const (
	notKnown = `{"reason":"not_known"}`
	pickA    = `{"answer":"choose","picks":[{"question":0,"options":[0]}]}`
)

var whichOne = child.Request{ID: "theirs", Tool: "AskUserQuestion", Question: true, Input: json.RawMessage(
	`{"questions":[{"question":"Which one?","header":"Pick","options":[{"label":"A"},{"label":"B"}],"multiSelect":false}]}`)}

// askStuck puts a request of d1's to the holder and keeps its reply from being
// queued until sent says whether it was. handed is closed once the holder knows.
func (s *hostedStage) askStuck(req child.Request) (sent chan<- bool, handed <-chan struct{}) {
	say, done := make(chan bool), make(chan struct{})
	go func() {
		a := s.answerer(context.Background(), req)
		a.Handed(<-say)
		close(done)
	}()
	return say, done
}

// shownID is the id of the card or question the document has, or "".
func shownID(d pagedata.Conversation) string {
	switch {
	case d.Card != nil:
		return d.Card.ID
	case d.Question != nil:
		return d.Question.ID
	}
	return ""
}

// A click whose reply is stuck is told so, in an answer that says neither that
// it was applied nor that it wasn't. Until more is known a reload, or a second
// window, gets nothing to press for that request, and a second press is
// refused. The conversation then says how it ended, and the change count tells
// every open page to read it.
func TestAnAnswerThatIsNotKnownYet(t *testing.T) {
	for _, c := range []struct {
		name, body, outcome string
		req                 child.Request
	}{
		{"allow", allowIt, pagedata.OutcomeAllowed, bash("ls")},
		{"deny", denyIt, pagedata.OutcomeDenied, bash("ls")},
		{"answer a question", pickA, pagedata.OutcomeAnswered, whichOne},
		{"close a question", denyIt, pagedata.OutcomeDismissed, whichOne},
	} {
		for _, went := range []bool{true, false} {
			name := c.name + ", and it goes"
			if !went {
				name = c.name + ", and it's dropped"
			}
			t.Run(name, func(t *testing.T) {
				s := newHostedStage(t)
				s.says(t, "present", "d1")
				sent, handed := s.askStuck(c.req)
				id := shownID(s.until(t, "request", func(d pagedata.Conversation) bool { return shownID(d) != "" }))

				ctx, leave := context.WithCancel(context.Background())
				clicked := make(chan *httptest.ResponseRecorder, 1)
				go func() {
					req := httptest.NewRequestWithContext(ctx, "POST", "http://"+addr+"/api/tasks/d1/requests/"+id, strings.NewReader(c.body))
					req.Header.Set(guard.CredentialHeader, cred)
					req.Header.Set("Origin", "http://"+addr)
					rec := httptest.NewRecorder()
					s.h.ServeHTTP(rec, req)
					clicked <- rec
				}()
				s.until(t, "claim", func(d pagedata.Conversation) bool { return shownID(d) == "" })
				leave()
				select {
				case rec := <-clicked:
					if rec.Code != 202 || rec.Body.String() != notKnown+"\n" {
						t.Errorf("the click was told %d %s", rec.Code, rec.Body.String())
					}
				case <-time.After(permreq.HandWait * 3 / 5):
					t.Fatal("the click goes on waiting for a page that left")
				}
				if doc := s.read(t, "d1"); shownID(doc) != "" || len(lines(doc)) != 0 {
					t.Errorf("the page shows %s and the lines %+v", shownID(doc), lines(doc))
				}
				s.answer(t, "d1", id, c.body, 409, endedAnswer)

				changes := s.srv.hosted.Changes()
				sent <- went
				<-handed
				want := c.outcome
				if !went {
					want = pagedata.OutcomeRefused
				}
				if ls := lines(s.read(t, "d1")); len(ls) != 1 || ls[0].ID != "request-"+id || ls[0].Outcome != want {
					t.Errorf("the conversation says %+v, want %s", ls, want)
				}
				if s.srv.hosted.Changes() == changes {
					t.Error("no open page is told to read the conversation again")
				}
			})
		}
	}
}

// A page that goes away ends its click's wait well before the limit, and its
// answer still counts.
func TestAPageThatLeavesEndsItsClick(t *testing.T) {
	s := newHostedStage(t)
	s.says(t, "present", "d1")
	sent, handed := s.askStuck(bash("ls"))
	card := s.card(t)
	returned := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.h.ServeHTTP(w, r)
		close(returned)
	}))
	defer srv.Close()

	ctx, leave := context.WithCancel(context.Background())
	go func() {
		req, err := http.NewRequestWithContext(ctx, "POST", srv.URL+"/api/tasks/d1/requests/"+card.ID, strings.NewReader(allowIt))
		if err != nil {
			t.Error(err)
			return
		}
		req.Host = addr
		req.Header.Set(guard.CredentialHeader, cred)
		req.Header.Set("Origin", "http://"+addr)
		if resp, err := http.DefaultClient.Do(req); err == nil {
			resp.Body.Close()
		}
	}()
	s.until(t, "claim", func(d pagedata.Conversation) bool { return d.Card == nil })
	leave()
	select {
	case <-returned:
	case <-time.After(permreq.HandWait * 3 / 5):
		t.Error("the click goes on waiting for a page that left")
	}
	sent <- true
	<-handed
	if ls := lines(s.read(t, "d1")); len(ls) != 1 || ls[0].Outcome != pagedata.OutcomeAllowed {
		t.Errorf("the conversation says %+v", ls)
	}
}
