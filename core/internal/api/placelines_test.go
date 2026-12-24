package api

import (
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// A line goes beside a call only when exactly one can be its request's; in
// every other case it stays after the group.
func TestPlaceLines(t *testing.T) {
	at := func(s int) time.Time { return time.Date(2026, 11, 30, 10, 0, s, 0, time.UTC) }
	call := func(id, input string, made, done int) transcript.Call {
		c := transcript.Call{Burst: "a", ID: id, Tool: "Bash", Input: input, At: at(made)}
		if done > 0 {
			c.Done = at(done)
		}
		return c
	}
	unsure := func(c transcript.Call) transcript.Call {
		c.Unsure = true
		return c
	}
	line := func(id string) pagedata.Item {
		return pagedata.Item{ID: id, Kind: pagedata.KindPermission, Tool: "Bash", Time: at(50).Format(time.RFC3339Nano)}
	}
	other := call("b", "y", 1, 2)
	other.Tool = "Read"

	for name, c := range map[string]struct {
		calls []transcript.Call
		asked map[string]permreq.Asked
		want  string
	}{
		"the one call":              {[]transcript.Call{call("a", "x", 1, 20), call("b", "y", 1, 20)}, map[string]permreq.Asked{"l": {At: at(5), Input: "x"}}, "a l b"},
		"no result yet":             {[]transcript.Call{call("a", "x", 1, 0), call("b", "y", 1, 0)}, map[string]permreq.Asked{"l": {At: at(5), Input: "x"}}, "a l b"},
		"the last call":             {[]transcript.Call{call("a", "y", 1, 2), call("b", "x", 3, 20)}, map[string]permreq.Asked{"l": {At: at(5), Input: "x"}}, "a l"},
		"an equal call before":      {[]transcript.Call{call("a", "x", 1, 2), call("b", "x", 3, 20), call("c", "y", 21, 22)}, map[string]permreq.Asked{"l": {At: at(5), Input: "x"}}, "a l c"},
		"an equal call later":       {[]transcript.Call{call("a", "x", 1, 20), call("b", "x", 21, 0)}, map[string]permreq.Asked{"l": {At: at(5), Input: "x"}}, "a l b"},
		"two equal calls open":      {[]transcript.Call{call("a", "x", 1, 20), call("b", "x", 1, 20)}, map[string]permreq.Asked{"l": {At: at(5), Input: "x"}}, "a l"},
		"another input":             {[]transcript.Call{call("a", "y", 1, 20), call("b", "z", 1, 20)}, map[string]permreq.Asked{"l": {At: at(5), Input: "x"}}, "a l"},
		"another tool":              {[]transcript.Call{other, call("b", "z", 3, 0)}, map[string]permreq.Asked{"l": {At: at(1), Input: "y"}}, "a l"},
		"one that can't be told":    {[]transcript.Call{unsure(call("a", "y", 1, 20)), call("b", "x", 1, 20), call("c", "z", 2, 3)}, map[string]permreq.Asked{"l": {At: at(5), Input: "x"}}, "a l"},
		"only one that can't":       {[]transcript.Call{unsure(call("a", "x", 1, 20)), call("b", "z", 2, 3)}, map[string]permreq.Asked{"l": {At: at(5), Input: "x"}}, "a l"},
		"two requests for one call": {[]transcript.Call{call("a", "x", 1, 0), call("b", "y", 1, 0)}, map[string]permreq.Asked{"l": {At: at(5), Input: "x"}, "m": {At: at(6), Input: "x"}}, "a l m"},
		"nothing known of it":       {[]transcript.Call{call("a", "", 1, 0), call("b", "y", 1, 0)}, nil, "a l"},
	} {
		t.Run(name, func(t *testing.T) {
			lines := []pagedata.Item{line("l")}
			if len(c.asked) == 2 {
				lines = append(lines, line("m"))
			}
			items := []pagedata.Item{{ID: "a", Kind: pagedata.KindBurst, Calls: len(c.calls), Tools: []string{"Bash"}}}
			got, n := "", 0
			for _, it := range placeLines(items, lines, c.calls, c.asked) {
				if got != "" {
					got += " "
				}
				got += it.ID
				n += it.Calls
			}
			if got != c.want || n != len(c.calls) {
				t.Fatalf("got %q counting %d calls, want %q counting %d", got, n, c.want, len(c.calls))
			}
		})
	}
}
