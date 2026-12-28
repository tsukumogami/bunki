package marks

import (
	"testing"
	"time"
)

// TestMovedOn asks whether session s1 has left its permission wait, under each
// reading of its status record.
func TestMovedOn(t *testing.T) {
	const (
		busy = `{"sessionId":"s1","status":"busy"}`
		asks = `{"sessionId":"s1","status":"waiting","waitingFor":"permission prompt"}`
	)
	for _, c := range []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"a permission prompt", map[string]string{"1.json": asks}, false},
		{"busy", map[string]string{"1.json": busy}, true},
		{"busy beside a stale waitingFor", map[string]string{"1.json": `{"sessionId":"s1","status":"busy","waitingFor":"permission prompt"}`}, true},
		{"idle", map[string]string{"1.json": `{"sessionId":"s1","status":"idle"}`}, true},
		{"a question", map[string]string{"1.json": `{"sessionId":"s1","status":"waiting","waitingFor":"input needed"}`}, true},
		{"no record", nil, false},
		{"another session's record", map[string]string{"2.json": `{"sessionId":"s2","status":"busy"}`}, false},
		{"another session's beside its own", map[string]string{"1.json": asks, "2.json": `{"sessionId":"s2","status":"busy"}`}, false},
		{"a record that isn't whole", map[string]string{"1.json": `{"sessionId":"s1","status":"bu`}, false},
		{"an unknown status", map[string]string{"1.json": `{"sessionId":"s1","status":"resting"}`}, false},
		{"a waitingFor of no known shape", map[string]string{"1.json": `{"sessionId":"s1","status":"waiting","waitingFor":7}`}, false},
		{"two records", map[string]string{"1.json": busy, "2.json": busy}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			for name, body := range c.files {
				h.write(t, name, body)
			}
			if got := newMarker(h.home, nil, nil, time.Now).MovedOn("s1"); got != c.want {
				t.Errorf("moved on is %v, want %v", got, c.want)
			}
		})
	}
}
