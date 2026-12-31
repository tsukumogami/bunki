package api

import (
	"encoding/json"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// After a refusal that leaves it open whether niwa handed the message over,
// the page's next look at the session lists the sessions again, as after a
// delivery. After one that says it didn't, the listing bunki has will do.
func TestARefusalThatMayHaveArrivedMakesTheListStale(t *testing.T) {
	for reason, want := range map[string]int{
		"copy-left":        2,
		"copy-started":     2,
		"copy-kept":        2,
		"wake-unconfirmed": 2,
		"woke-with-drift":  2,
		"session-unplaced": 2,
		"stop-failed":      1,
		"settle-timeout":   1,
		"stray-session":    1,
		"options-drift":    1,
	} {
		src := &source{}
		srv := testServer(nil, src, &conversations{}, &messenger{answer: niwarun.Answer{Outcome: niwarun.Refused, Reason: reason}})
		rec := send(t, srv.Handler(), "POST", "/api/tasks/d1/messages", `{"text":"heron","mode":"now"}`, acting)
		var res map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != 200 || res["reason"] != reason {
			t.Fatalf("%s: the send answered %d %s", reason, rec.Code, rec.Body.String())
		}
		if rec := get(t, srv.Handler(), "GET", "/api/tasks/d1/conversation", nil); rec.Code != 200 {
			t.Fatalf("%s: the conversation answered %d", reason, rec.Code)
		}
		if calls, _, _ := src.stats(); calls != want {
			t.Errorf("%s: niwa listed the sessions %d times, want %d", reason, calls, want)
		}
	}
}
