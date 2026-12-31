package transcript

import (
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
)

func TestLastPrompt(t *testing.T) {
	line := func(at, more string) string {
		return `{"type":"user","sessionId":"` + fixtureSession + `","timestamp":"2026-01-02T03:04:` + at + `Z",` + more + `}`
	}
	first := line("05", `"message":{"content":"Tidy up."}`)
	last := line("06.5", `"message":{"content":"Build it."}`)
	for _, c := range []struct {
		name   string
		record []byte
		want   string // "" for none
		err    bool
	}{
		{"the newest of two", lines(first, assistantL, turnEndL, last, assistantL, turnEndL), "06.5", false},
		{"what isn't a person's", lines(first,
			line("07", `"message":{"content":[{"type":"tool_result","content":"ok"}]}`),
			line("08", `"isMeta":true,"message":{"content":"x"}`),
			line("09", `"isSidechain":true,"message":{"content":"x"}`),
			line("10", `"isCompactSummary":true,"message":{"content":"x"}`)), "05", false},
		{"none", lines(assistantL), "", false},
		{"a line too long to read after it", lines(first, line("07", `"message":{"content":"`+strings.Repeat("x", fsread.RecordCaps.MaxLine)+`"}`)), "", true},
		{"a prompt with no time", lines(first, userL), "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			src, task, _ := setupBytes(t, c.record)
			got, err := src.LastPrompt(task)
			if (err != nil) != c.err {
				t.Fatalf("the error is %v", err)
			}
			var want time.Time
			if c.want != "" {
				want, _ = time.Parse(time.RFC3339Nano, "2026-01-02T03:04:"+c.want+"Z")
			}
			if !got.Equal(want) {
				t.Errorf("LastPrompt = %v, want %v", got, want)
			}
		})
	}
}
