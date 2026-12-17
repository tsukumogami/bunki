package api

import (
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// The conversation route passes the window the query names to the source,
// and refuses a query it can't read with 400 before reading anything.
func TestConversationWindowQuery(t *testing.T) {
	cases := []struct {
		query string
		want  pagedata.ConversationWindow
		bad   bool
	}{
		{query: "", want: pagedata.ConversationWindow{Limit: 40}},
		{query: "?limit=7", want: pagedata.ConversationWindow{Limit: 7}},
		{query: "?limit=500&from=0", want: pagedata.ConversationWindow{Limit: 500, Mode: pagedata.WindowFrom, At: 0}},
		{query: "?from=1234", want: pagedata.ConversationWindow{Limit: 40, Mode: pagedata.WindowFrom, At: 1234}},
		{query: "?before=99", want: pagedata.ConversationWindow{Limit: 40, Mode: pagedata.WindowBefore, At: 99}},
		{query: "?limit=0", bad: true},
		{query: "?limit=501", bad: true},
		{query: "?limit=07", bad: true},
		{query: "?limit=x", bad: true},
		{query: "?limit=1&limit=2", bad: true},
		{query: "?from=1&before=2", bad: true},
		{query: "?from=", bad: true},
		{query: "?from=-1", bad: true},
		{query: "?from=%2B1", bad: true},
		{query: "?from=01", bad: true},
		{query: "?before=1e3", bad: true},
		{query: "?before=99999999999999999999", bad: true},
		{query: "?from=1&from=2", bad: true},
	}
	for _, c := range cases {
		conv := &conversations{}
		h := testServer(nil, &source{}, conv, nil).Handler()
		rec := get(t, h, "GET", "/api/tasks/d1/conversation"+c.query, nil)
		switch {
		case c.bad && rec.Code != 400:
			t.Errorf("%q: got %d, want 400", c.query, rec.Code)
		case !c.bad && rec.Code != 200:
			t.Errorf("%q: got %d, want 200", c.query, rec.Code)
		case !c.bad && conv.window != c.want:
			t.Errorf("%q: source got %+v, want %+v", c.query, conv.window, c.want)
		}
	}
}

// Each permission line shows in exactly one window: the one whose time range
// holds it. The latest window's range has no end, and the first window's no
// start; a line with no time goes with the latest window.
func TestLinesWithin(t *testing.T) {
	line := func(id, at string) pagedata.Item {
		return pagedata.Item{ID: id, Kind: pagedata.KindPermission, Time: at}
	}
	lines := []pagedata.Item{
		line("a", "2026-12-01T10:00:00Z"),
		line("b", "2026-12-01T10:05:00Z"),
		line("c", "2026-12-01T10:10:00Z"),
		line("n", ""),
	}
	ids := func(items []pagedata.Item) string {
		var out []string
		for _, it := range items {
			out = append(out, it.ID)
		}
		return strings.Join(out, ",")
	}
	cases := []struct{ start, end, want string }{
		{"", "", "a,b,c,n"},
		{"", "2026-12-01T10:05:00Z", "a"},
		{"2026-12-01T10:05:00Z", "2026-12-01T10:10:00Z", "b"},
		{"2026-12-01T10:10:00Z", "", "c,n"},
	}
	for _, c := range cases {
		if got := ids(linesWithin(lines, c.start, c.end)); got != c.want {
			t.Errorf("start %q end %q: got %s, want %s", c.start, c.end, got, c.want)
		}
	}
}
