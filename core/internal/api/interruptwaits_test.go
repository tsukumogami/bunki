package api

import (
	"encoding/json"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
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
