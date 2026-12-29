package api

import (
	"context"
	"encoding/json"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// "Interrupt and send" for a session that has stopped on the person since the
// page last read it declines nothing and sends nothing: the message is held for
// the turn's end, or refused where bunki can't hold it, and the answer says the
// session waits.
func TestInterruptNeverDeclines(t *testing.T) { neverDeclines(t, modeInterrupt) }

// A plain "Send", from a page that hasn't read yet that the session stopped on the
// person, does the same.
func TestPlainSendNeverDeclines(t *testing.T) { neverDeclines(t, modeNow) }

func neverDeclines(t *testing.T, mode string) {
	for _, c := range []struct {
		name string
		mark string
		card bool
	}{
		{"a pending request", pagedata.MarkWorking, true},
		{"marked Waiting without a request", pagedata.MarkWaiting, false},
	} {
		for _, keeps := range []bool{true, false} {
			name, want := c.name+", held", "held"
			if !keeps {
				name, want = c.name+", nowhere to hold it", "refused"
			}
			t.Run(name, func(t *testing.T) {
				m := &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
				srv := testServer(nil, &source{}, &conversations{}, m)
				if keeps {
					srv, _ = storeServer(t, openData(t), m)
				}
				srv.SetMarks(markedAs(c.mark))
				reqs := &requests{}
				if c.card {
					reqs.card = &pagedata.Card{ID: "r1", Tool: "Bash", Text: "make release"}
				}
				srv.SetRequests(reqs)
				rec := post(t, srv, "d1", "heron", mode)
				var got ActResult
				if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				if len(reqs.declined) != 0 || got.RequestDeclined {
					t.Errorf("it declines what the session waits on: declined %q, answer %s", reqs.declined, rec.Body.String())
				}
				if len(m.calls) != 0 {
					t.Errorf("it sends the message: retask calls %q", m.calls)
				}
				if got.Result != want || got.Reason != "waiting" {
					t.Errorf("answer %s, want %s with the reason waiting", rec.Body.String(), want)
				}
			})
		}
	}
}

// A message held that way stays while the session is marked Waiting and goes out as
// any other held message once the turn has ended. The test sets the marks itself. The
// interrupt declines nothing, so the person's answer still reaches the request.
func TestAnInterruptHeldForAWaitGoesAtTheTurnsEnd(t *testing.T) {
	m := &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
	srv, st := storeServer(t, openData(t), m)
	srv.SetMarks(markedAs(pagedata.MarkWorking))
	reqs := &requests{card: &pagedata.Card{ID: "r1", Tool: "Bash", Text: "make release"}}
	srv.SetRequests(reqs)
	post(t, srv, "d1", "heron", "interrupt")

	var mark atomic.Value
	mark.Store(pagedata.MarkWaiting)
	looks := make(chan struct{})
	loop := &held.Deliverer{
		Store: st, Niwa: m,
		Tasks: func(context.Context) ([]tasks.Task, bool) { return nil, true },
		Mark: func(tasks.Task) string {
			select {
			case looks <- struct{}{}:
			default:
			}
			return mark.Load().(string)
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() { loop.Run(ctx); close(ended) }()
	defer func() { cancel(); <-ended }()

	<-looks
	<-looks // so the first look is over, and sent nothing
	if got := st.All()["d1"]; got.State != pagedata.HeldWaiting || got.Text != "heron" {
		t.Fatalf("while the request is open the message is %+v, want it waiting", got)
	}
	if rec := send(t, srv.Handler(), "POST", "/api/tasks/d1/requests/r1", `{"answer":"allow"}`, acting); rec.Code != 200 {
		t.Fatalf("the answer got %d %s", rec.Code, rec.Body.String())
	}
	mark.Store(pagedata.MarkYourTurn)
	eventually(t, "the delivery", func() bool { return st.All()["d1"].State == pagedata.HeldDelivered })
	cancel()
	<-ended
	if want := []string{"/ws s1 heron"}; !slices.Equal(m.calls, want) {
		t.Errorf("retask calls %q, want %q", m.calls, want)
	}
	if len(reqs.declined) != 0 || len(reqs.applied) != 1 {
		t.Errorf("declined %q and applied %q, want only the person's answer", reqs.declined, reqs.applied)
	}
}

// The same for a session bunki runs itself, stopped on a request or on a question.
func TestInterruptNeverDeclinesInAnOwnSession(t *testing.T) { neverDeclinesInOwn(t, modeInterrupt) }

func TestPlainSendNeverDeclinesInAnOwnSession(t *testing.T) { neverDeclinesInOwn(t, modeNow) }

func neverDeclinesInOwn(t *testing.T, mode string) {
	for _, open := range []string{"request", "question"} {
		for _, keeps := range []bool{true, false} {
			want, name := "held", "a "+open+", held"
			if !keeps {
				want, name = "refused", "a "+open+", nowhere to hold it"
			}
			t.Run(name, func(t *testing.T) {
				s := newOwnStage(t)
				s.m.own.Working = true
				if open == "request" {
					s.request(t)
				} else {
					s.hosted.Viewed(permreq.View{Workspace: "/ws", Task: "d1", Window: "w", Word: 1, Open: true})
					s.ask(child.Request{ID: "theirs", Tool: "AskUserQuestion", Question: true, Input: json.RawMessage(
						`{"questions":[{"question":"Which?","header":"Pick","options":[{"label":"A","description":"a"},{"label":"B","description":"b"}],"multiSelect":false}]}`)})
					eventually(t, "the question", func() bool { return s.hosted.Question("d1") != nil })
				}
				if !keeps {
					s.srv.held = nil
				}
				got := s.post(t, mode, "heron")
				if asked := s.m.asked(); len(asked) != 0 || got.RequestDeclined {
					t.Errorf("the manager was asked %q, answer %+v; want nothing sent or declined", asked, got)
				}
				if got.Result != want || got.Reason != "waiting" {
					t.Errorf("answer %+v, want %s with the reason waiting", got, want)
				}
				if !s.srv.asksPerson("d1") {
					t.Error("what the session waits on is gone")
				}
			})
		}
	}
}
