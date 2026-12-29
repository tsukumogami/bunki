package api

import (
	"context"
	"encoding/json"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// "Interrupt and send" for a session that has stopped on the person since the
// page last read it declines nothing and sends nothing: the message is held for
// the turn's end, or refused where bunki can't hold it, and the answer says the
// session waits.
func TestInterruptNeverDeclines(t *testing.T) {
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
				rec := post(t, srv, "d1", "heron", "interrupt")
				var got ActResult
				if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				if len(reqs.declined) != 0 || got.RequestDeclined {
					t.Errorf("it declines what the session waits on: declined %q, answer %s", reqs.declined, rec.Body.String())
				}
				if len(m.calls) != 0 {
					t.Errorf("it sends the message the plain way: retask calls %q", m.calls)
				}
				if got.Result != want || got.Reason != "waiting" {
					t.Errorf("answer %s, want %s with the reason waiting", rec.Body.String(), want)
				}
			})
		}
	}
}

// A message held that way goes out as any other held message once the person has
// answered the request and the turn has ended, and it declines nothing.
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
