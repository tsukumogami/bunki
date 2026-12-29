package conversation

import (
	"encoding/json"
	"reflect"
	"strings"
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
		"done in that millisecond":  {[]transcript.Call{call("a", "x", 1, 0), call("b", "x", 1, 5)}, map[string]permreq.Asked{"l": {At: at(5).Add(100 * time.Microsecond), Input: "x"}}, "a l"},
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

// Each part of a group split by a line has the place of its own first call.
func TestPartsHaveTheirPlace(t *testing.T) {
	at := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	calls := []transcript.Call{
		{Burst: "a", ID: "a", Tool: "Bash", Input: "x", At: at, Offset: 100},
		{Burst: "a", ID: "b", Tool: "Bash", Input: "y", At: at, Offset: 200},
		{Burst: "a", ID: "c", Tool: "Bash", Input: "z", At: at, Offset: 300},
	}
	items := []pagedata.Item{{ID: "a", Kind: pagedata.KindBurst, Calls: 3, Tools: []string{"Bash"}, Offset: 100}}
	lines := []pagedata.Item{{ID: "l", Kind: pagedata.KindPermission, Tool: "Bash", Time: at.Add(time.Minute).Format(time.RFC3339Nano)}}
	got := map[string]int64{}
	for _, it := range placeLines(items, lines, calls, map[string]permreq.Asked{"l": {At: at.Add(time.Second), Input: "x"}}) {
		got[it.ID] = it.Offset
	}
	if want := map[string]int64{"a": 100, "l": 0, "b": 200}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the items are at %v, want %v", got, want)
	}
}

// Lines of one millisecond keep their order and go after an item of that
// same millisecond, whether or not a call is found for them.
func TestPlaceLinesOfOneMillisecond(t *testing.T) {
	at := time.Date(2026, 11, 30, 10, 0, 5, int(123*time.Millisecond), time.UTC)
	stamp := func(t time.Time) string { return t.Format(time.RFC3339Nano) }
	items := []pagedata.Item{
		{ID: "a", Kind: pagedata.KindBurst, Calls: 2, Tools: []string{"Bash"}},
		{ID: "message", Kind: pagedata.KindMessage, Time: stamp(at)},
		{ID: "later", Kind: pagedata.KindMessage, Time: stamp(at.Add(time.Millisecond))},
	}
	lines := []pagedata.Item{
		{ID: "z", Kind: pagedata.KindPermission, Tool: "Bash", Time: stamp(at)},
		{ID: "l", Kind: pagedata.KindPermission, Tool: "Bash", Time: stamp(at)},
		{ID: "b", Kind: pagedata.KindPermission, Tool: "Bash", Time: stamp(at)},
	}
	ids := func(items []pagedata.Item) []string {
		var out []string
		for _, it := range items {
			out = append(out, it.ID)
		}
		return out
	}
	if got, want := ids(placeLines(items, lines, nil, nil)), []string{"a", "message", "z", "l", "b", "later"}; !reflect.DeepEqual(got, want) {
		t.Errorf("with no call found: %v, want %v", got, want)
	}

	// The requests of both calls were raised in the call's own millisecond.
	calls := []transcript.Call{
		{Burst: "a", ID: "a", Tool: "Bash", Input: "x", At: at},
		{Burst: "a", ID: "a2", Tool: "Bash", Input: "y", At: at},
	}
	asked := map[string]permreq.Asked{
		"z": {At: at.Add(100 * time.Microsecond), Input: "x"},
		"l": {At: at.Add(200 * time.Microsecond), Input: "y"},
	}
	if got, want := ids(placeLines(items, lines, calls, asked)), []string{"a", "z", "a2", "l", "message", "b", "later"}; !reflect.DeepEqual(got, want) {
		t.Errorf("with their calls found: %v, want %v", got, want)
	}
}

// A session with no permission lines has its items as they were.
func TestPlaceLinesWithNone(t *testing.T) {
	items := []pagedata.Item{
		{ID: "p", Kind: pagedata.KindPrompt, Text: "Tidy up."},
		{ID: "a", Kind: pagedata.KindBurst, Calls: 2, Tools: []string{"Bash", "Read"}},
		{ID: "n", Kind: pagedata.KindNoClosing},
	}
	calls := []transcript.Call{{Burst: "a", ID: "a", Tool: "Bash", Input: "x"}, {Burst: "a", ID: "b", Tool: "Read", Input: "y"}}
	if got := placeLines(items, nil, calls, nil); !reflect.DeepEqual(got, items) {
		t.Fatalf("got %+v, want %+v", got, items)
	}
}

// A conversation with no items yet stays an empty list, which the page reads,
// and not a null one.
func TestPlaceLinesWithNoItems(t *testing.T) {
	if got := placeLines([]pagedata.Item{}, nil, nil, nil); got == nil || len(got) != 0 {
		t.Fatalf("got %#v, want an empty list that isn't nil", got)
	}
}

// A call from before the window fits a request like any other, and a line
// that is its, or could be, stands ahead of the window's items, beside no call
// of theirs, and says that its call wasn't identified. No other line does.
func TestPlaceLinesWithCallsBeforeTheWindow(t *testing.T) {
	at := func(s int) time.Time { return time.Date(2026, 11, 30, 10, 0, s, 0, time.UTC) }
	call := func(burst, id, tool, input string, made, done int) transcript.Call {
		c := transcript.Call{Burst: burst, ID: id, Tool: tool, Input: input, At: at(made)}
		if done > 0 {
			c.Done = at(done)
		}
		return c
	}
	unread := func(done int) transcript.Call {
		c := transcript.Call{Unsure: true}
		if done > 0 {
			c.Done = at(done)
		}
		return c
	}
	unsure := call("", "", "Bash", "y", 1, 0)
	unsure.Unsure = true

	for name, c := range map[string]struct {
		earlier transcript.Call
		input   string
		want    string
	}{
		"an equal one waiting":         {call("", "", "Bash", "x", 1, 0), "x", "l t a"},
		"an equal one that was done":   {call("", "", "Bash", "x", 1, 3), "x", "t a l b"},
		"an equal one done since":      {call("", "", "Bash", "x", 1, 6), "x", "l t a"},
		"the only one that fits":       {call("", "", "Bash", "z", 1, 0), "z", "l t a"},
		"another input":                {call("", "", "Bash", "z", 1, 0), "x", "t a l b"},
		"an input that can't be told":  {call("", "", "Bash", "x", 1, 0), "", "l t a"},
		"no input, and it was done":    {call("", "", "Bash", "x", 1, 3), "", "t a l"},
		"another tool":                 {call("", "", "Read", "x", 1, 0), "x", "t a l b"},
		"one that can't be told":       {unsure, "x", "l t a"},
		"ones that weren't read":       {unread(0), "x", "l t a"},
		"ones not read, over by then":  {unread(3), "x", "t a l b"},
		"ones not read, over since it": {unread(6), "x", "l t a"},
	} {
		t.Run(name, func(t *testing.T) {
			calls := []transcript.Call{c.earlier, call("a", "a", "Bash", "x", 2, 0), call("a", "b", "Bash", "y", 2, 0)}
			items := []pagedata.Item{{ID: "t", Kind: pagedata.KindMessage, Time: at(2).Format(time.RFC3339Nano)}, {ID: "a", Kind: pagedata.KindBurst, Calls: 2, Tools: []string{"Bash"}}}
			lines := []pagedata.Item{{ID: "l", Kind: pagedata.KindPermission, Tool: "Bash", Text: "make", Time: at(50).Format(time.RFC3339Nano)}}
			text := "make"
			if strings.HasPrefix(c.want, "l") {
				text = "(call not identified) make"
			}
			got, n := "", 0
			for _, it := range placeLines(items, lines, calls, map[string]permreq.Asked{"l": {At: at(5), Input: c.input}}) {
				if got != "" {
					got += " "
				}
				got += it.ID
				n += it.Calls
				if it.ID == "l" && it.Text != text {
					t.Errorf("the line reads %q, want %q", it.Text, text)
				}
			}
			if got != c.want || n != 2 {
				t.Fatalf("got %q counting %d calls, want %q counting 2", got, n, c.want)
			}
		})
	}
}

// Where no line of the record was left out that could hold a line's call, the
// items are these bytes, whatever was left out elsewhere: in another turn, or
// after a message written since the request.
func TestPlaceLinesKeepsTheItemsBytes(t *testing.T) {
	at := func(s int) time.Time { return time.Date(2026, 11, 30, 10, 0, s, 0, time.UTC) }
	item := func(id, kind string, s int) pagedata.Item {
		it := pagedata.Item{ID: id, Kind: kind}
		if s > 0 {
			it.Time = at(s).Format(time.RFC3339Nano)
		}
		return it
	}
	line := func(id string, s int) pagedata.Item {
		l := item(id, pagedata.KindPermission, s)
		l.Tool, l.Text, l.Outcome = "Bash", "make "+id, pagedata.OutcomeAllowed
		return l
	}
	burst := pagedata.Item{ID: "a", Kind: pagedata.KindBurst, Calls: 4, Tools: []string{"Bash", "Read"}}
	call := func(id, tool, input string) transcript.Call {
		return transcript.Call{Burst: "a", ID: id, Tool: tool, Input: input, At: at(11)}
	}
	calls := []transcript.Call{{Tool: "Bash", Input: "v", At: at(1)}, call("a", "Bash", "x"), call("b", "Read", "r"), call("c", "Bash", "y"), call("d", "Bash", "y")}
	lines := []pagedata.Item{line("l1", 15), line("l2", 16), line("l3", 17), line("l4", 31)}
	asked := map[string]permreq.Asked{
		"l1": {At: at(12), Input: "x"}, // a's
		"l2": {At: at(13), Input: "y"}, // c's or d's
		"l3": {At: at(14), Input: "v"}, // a call's from before the items
		"l4": {At: at(30), Input: "z"}, // no call's
	}
	prompt, message := item("p1", pagedata.KindPrompt, 10), item("m1", pagedata.KindMessage, 20)
	first, next, end := item("m0", pagedata.KindMessage, 5), item("p2", pagedata.KindPrompt, 40), item("n", pagedata.KindNoClosing, 0)
	left := func(id string) pagedata.Item { return item(id, pagedata.KindOmitted, 0) }

	const (
		// The line of the call from before the items, and the item it's ahead of.
		opening = `{"id":"l3","kind":"permission","time":"2026-11-30T10:00:17Z","text":"(call not identified) make l3","tool":"Bash","outcome":"allowed"},` +
			`{"id":"m0","kind":"message","time":"2026-11-30T10:00:05Z"},`
		turn = `{"id":"p1","kind":"prompt","time":"2026-11-30T10:00:10Z"},` +
			`{"id":"a","kind":"burst","calls":1,"tools":["Bash"]},` +
			`{"id":"l1","kind":"permission","time":"2026-11-30T10:00:15Z","text":"make l1","tool":"Bash","outcome":"allowed"},` +
			`{"id":"b","kind":"burst","calls":3,"tools":["Read","Bash"]},` +
			`{"id":"l2","kind":"permission","time":"2026-11-30T10:00:16Z","text":"make l2","tool":"Bash","outcome":"allowed"},` +
			`{"id":"m1","kind":"message","time":"2026-11-30T10:00:20Z"},`
		after = `{"id":"l4","kind":"permission","time":"2026-11-30T10:00:31Z","text":"make l4","tool":"Bash","outcome":"allowed"},` +
			`{"id":"p2","kind":"prompt","time":"2026-11-30T10:00:40Z"},`
	)
	for name, c := range map[string]struct {
		items []pagedata.Item
		want  string
	}{
		"nothing left out": {
			[]pagedata.Item{first, prompt, burst, message, next, end},
			`[` + opening + turn + after + `{"id":"n","kind":"no_closing"}]`,
		},
		"in other turns, and after a later message": {
			[]pagedata.Item{first, left("o0"), prompt, burst, message, left("o1"), next, left("o2")},
			`[` + opening + `{"id":"o0","kind":"omitted"},` + turn + `{"id":"o1","kind":"omitted"},` + after + `{"id":"o2","kind":"omitted"}]`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			placed := placeLines(c.items, lines, calls, asked)
			for i := range placed {
				placed[i].List = nil // these calls have no facts; TestPartsListTheirOwnCalls has some that do
			}
			got, err := json.Marshal(placed)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != c.want {
				t.Fatalf("the items are\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}

// Lines go among the conversation's items after the item they follow: before
// the first later item, else before a trailing no_closing item.
func TestMergeLines(t *testing.T) {
	item := func(id, kind, at string) pagedata.Item { return pagedata.Item{ID: id, Kind: kind, Time: at} }
	items := []pagedata.Item{
		item("p1", pagedata.KindPrompt, "2026-12-01T10:00:00.120Z"),
		item("b1", pagedata.KindBurst, ""),
		item("c1", pagedata.KindClosing, "2026-12-01T10:05:00Z"),
		item("p2", pagedata.KindPrompt, "2026-12-01T10:10:00Z"),
		item("b2", pagedata.KindBurst, ""),
		item("n", pagedata.KindNoClosing, ""),
	}
	lines := []pagedata.Item{
		item("l1", pagedata.KindPermission, "2026-12-01T10:01:00Z"),
		item("l2", pagedata.KindPermission, "2026-12-01T10:11:00Z"),
	}
	var got []string
	for _, it := range mergeLines(items, lines) {
		got = append(got, it.ID)
	}
	if want := "p1,b1,l1,c1,p2,b2,l2,n"; strings.Join(got, ",") != want {
		t.Fatalf("merged %s, want %s", strings.Join(got, ","), want)
	}
	got = got[:0]
	for _, it := range mergeLines(items[:4], lines) {
		got = append(got, it.ID)
	}
	if want := "p1,b1,l1,c1,p2,l2"; strings.Join(got, ",") != want {
		t.Fatalf("merged %s, want %s", strings.Join(got, ","), want)
	}
	if out := mergeLines(items, nil); len(out) != len(items) {
		t.Fatal("no lines changed the items")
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
