package permreq

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// A line's time is the time its request ended, to the millisecond, so it never
// reads as before something the record has first. What the request asked is
// kept as when it was raised and a digest of its whole input.
func TestLineTimeAndWhatWasAsked(t *testing.T) {
	tb, path := table(t)
	input := `{"command":"` + strings.Repeat("a", 5000) + ` end"}`
	before := time.Now()
	raise(t, path, "s1", "Bash", input)
	id := waitCard(t, tb, "d1")
	held := time.Now()
	if reason := tb.ApplyAnswer("d1", id, false, ""); reason != "" {
		t.Fatal(reason)
	}

	lines, asked := tb.Lines("d1"), tb.Asked("d1")
	if len(lines) != 1 || len(asked) != 1 {
		t.Fatalf("lines %+v, asked %+v, want one of each", lines, asked)
	}
	ended, err := time.Parse(time.RFC3339Nano, lines[0].Time)
	if err != nil || ended.Before(held.Truncate(time.Millisecond)) {
		t.Errorf("the line's time is %s (%v), before the request was answered (%s)", lines[0].Time, err, held.UTC().Format(time.RFC3339Nano))
	}
	a := asked[lines[0].ID]
	if a.At.Before(before) || a.At.After(held) {
		t.Errorf("raised at %s, want between %s and %s", a.At, before, held)
	}
	if a.Input != transcript.InputDigest(json.RawMessage(input)) || a.Input == "" {
		t.Errorf("input digest %q isn't the whole input's", a.Input)
	}
	if len(tb.Asked("d2")) != 0 {
		t.Error("another task has what this one's request asked")
	}
}

// A line's time is printed to the millisecond, as the page shows it, and two
// lines of one millisecond stay in the order their requests ended.
func TestLineTimeIsInMilliseconds(t *testing.T) {
	tb, _ := table(t)
	at := time.Date(2026, 11, 30, 10, 0, 5, 123456789, time.UTC)
	tb.mu.Lock()
	tb.lines["d1"] = []line{{id: "z", at: at}, {id: "a", at: at.Add(time.Microsecond)}, {id: "m", at: at.Add(time.Millisecond)}}
	tb.mu.Unlock()

	var got []string
	for _, l := range tb.Lines("d1") {
		got = append(got, l.ID+" "+l.Time)
	}
	want := []string{"request-z 2026-11-30T10:00:05.123Z", "request-a 2026-11-30T10:00:05.123Z", "request-m 2026-11-30T10:00:05.124Z"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
