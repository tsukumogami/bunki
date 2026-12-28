package main

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// These tests read an earlier part of a conversation, as the page's Earlier
// messages does, after a window that has a permission line ahead of it.

// lists reads the conversation route and returns the answer's two lists as
// sent: items, and items_with_lines, nil when the answer has none.
func (s *lineSession) lists(query string) (items, withLines []pagedata.Item, raw string) {
	s.t.Helper()
	req := httptest.NewRequest("GET", "http://"+fixtureAddr+"/api/tasks/"+convTaskID+"/conversation"+query, nil)
	req.Header.Set(guard.CredentialHeader, s.cred)
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		s.t.Fatalf("GET conversation = %d: %s", rec.Code, rec.Body.String())
	}
	checkConversationSchema(s.t, rec.Body.Bytes())
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		s.t.Fatal(err)
	}
	if err := json.Unmarshal(doc["items"], &items); err != nil {
		s.t.Fatal(err)
	}
	if with, ok := doc["items_with_lines"]; ok {
		if err := json.Unmarshal(with, &withLines); err != nil {
			s.t.Fatal(err)
		}
	}
	seen := map[string]bool{}
	for _, it := range withLines {
		if seen[it.ID] {
			s.t.Fatalf("two items have the id %q:\n  %s", it.ID, strings.Join(drawn(withLines), "\n  "))
		}
		seen[it.ID] = true
		// Joined again, the parts of a split group don't show a call listed in
		// the wrong one.
		if it.Kind == pagedata.KindBurst && len(it.List)+it.More != it.Calls {
			s.t.Fatalf("the group %q has %d calls and lists %d, with %d before them", it.ID, it.Calls, len(it.List), it.More)
		}
	}
	var whole pagedata.Conversation
	if err := json.Unmarshal(rec.Body.Bytes(), &whole); err != nil {
		s.t.Fatal(err)
	}
	sameInStore(s.t, s.srv, s.handler, s.cred, whole)
	return items, withLines, string(doc["items"])
}

// lineIDs are the ids of the permission lines among items, in order.
func lineIDs(items []pagedata.Item) string {
	var out []string
	for _, it := range items {
		if it.Kind == pagedata.KindPermission {
			out = append(out, it.ID)
		}
	}
	return strings.Join(out, " ")
}

// A line the first answer has ahead of its window comes back in the earlier
// part's answer beside its own call, under the same id and without the mark.
func TestLineComesBesideItsCallInTheEarlierPart(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash("make"))
	s.text("m1", "And a file.")
	s.call("c2", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.raise("Bash", bash("make"))
	s.allow()

	doc := s.read("?limit=2")
	s.want("the first answer", doc.Items, "allowed "+unidentified+"make", "And a file.", "1: Read", "no closing")
	_, withLines, _ := s.lists("?before=" + doc.Start)
	if withLines == nil {
		t.Fatalf("the earlier part has the call but not its line, which stays %q", doc.Items[0].Text)
	}
	s.want("the earlier part", withLines, "Tidy up.", "1: Bash", "allowed make")
	if got, want := lineIDs(withLines), doc.Items[0].ID; got != want {
		t.Fatalf("the line has the id %q in the earlier part and %q ahead of the window", got, want)
	}
}

// An added line goes again when a second one fits only its call: the part read
// again has neither, and both are ahead of the later window, marked.
func TestAddedLineGoesWhenAnotherFitsItsCall(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash("make"))
	s.call("c2", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.text("m1", "And a file.")
	s.call("c3", "Read", map[string]any{"file_path": "/ws/b.go"})
	s.raise("Bash", bash("make"))
	s.allow()
	start := s.read("?limit=2").Start
	_, withLines, _ := s.lists("?before=" + start)
	s.want("the earlier part", withLines, "Tidy up.", "1: Bash", "allowed make", "1: Read")

	s.raise("Bash", bash("make"))
	s.deny()
	items, withLines, _ := s.lists("?before=" + start)
	if withLines != nil {
		t.Fatalf("two lines fit one call, and the answer has %q", drawn(withLines))
	}
	s.want("the earlier part's items", items, "Tidy up.", "2: Bash, Read")
	s.want("the first answer", s.read("?limit=2").Items,
		"allowed "+unidentified+"make", "denied "+unidentified+"make", "And a file.", "1: Read", "no closing")
}

// The earlier part's items, which a page that doesn't know items_with_lines
// joins to what it holds, are the same bytes before the line's request as
// after it. The other list differs from them only by the line and the group it
// splits, whose first part keeps the group's id.
func TestEarlierPartKeepsItsItems(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.ask("c0", "Bash", bash("make first"))
	s.call("c1", "Bash", bash("make one"))
	s.call("c2", "Bash", bash("make two"))
	s.call("c3", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.text("m1", "And again.")
	s.call("c4", "Read", map[string]any{"file_path": "/ws/b.go"})
	start := s.read("?limit=2").Start
	items, withLines, before := s.lists("?before=" + start)
	s.want("the earlier part", items, "Tidy up.", "1: Bash", "allowed make first", "3: Bash, Read")
	if withLines != nil {
		t.Fatalf("no line waits for its call, and the answer has %q", drawn(withLines))
	}
	if list := items[3].List; list[0].About != "Ran make" || list[2].About != "Read a.go" {
		t.Fatalf("the group lists %+v, want its calls in order", list)
	}

	s.raise("Bash", bash("make two"))
	s.allow()
	items, withLines, after := s.lists("?before=" + start)
	if after != before {
		t.Fatalf("the items changed:\n%s\nthey were:\n%s", after, before)
	}
	s.want("with the line", withLines, "Tidy up.", "1: Bash", "allowed make first", "2: Bash", "allowed make two", "1: Read")
	if got, want := withLines[3].ID, items[3].ID; got != want {
		t.Fatalf("the group's first part has the id %q, want the group's, %q", got, want)
	}
	if withLines[5].ID != "c3" {
		t.Fatalf("the group's second part has the id %q, want its first call's, c3", withLines[5].ID)
	}
	if got := without(items, withLines); !reflect.DeepEqual(got, items) {
		t.Fatalf("without the line and the split:\n  %+v\nthe items are:\n  %+v", got, items)
	}

	// A second line cuts the first part again, and every id stays.
	held := withLines
	if got, want := states(items[3]), "running running running"; got != want {
		t.Fatalf("before any result the calls are %q, want %q", got, want)
	}
	s.result("c2")
	// The result shows in its call's state, end and size, and nothing else of the
	// items changes.
	ended, _, before := s.lists("?before=" + start)
	if c2 := ended[3].List[1]; c2.State != pagedata.CallDone {
		t.Fatalf("the call with a result is %+v, want it done", c2)
	}
	if got, want := states(ended[3]), "running done running"; got != want {
		t.Fatalf("after the second call's result the calls are %q, want %q", got, want)
	}
	if got, want := withoutEnds(ended), withoutEnds(items); !reflect.DeepEqual(got, want) {
		t.Fatalf("after a result the items are:\n  %+v\nthey were:\n  %+v", got, want)
	}
	items = ended
	s.raise("Bash", bash("make one"))
	s.deny()
	_, withLines, after = s.lists("?before=" + start)
	if after != before {
		t.Fatalf("the items changed with a second line:\n%s\nthey were:\n%s", after, before)
	}
	s.want("with both lines", withLines, "Tidy up.", "1: Bash", "allowed make first", "1: Bash", "denied make one", "1: Bash", "allowed make two", "1: Read")
	if got := without(items, withLines); !reflect.DeepEqual(got, items) {
		t.Fatalf("without the lines and the splits:\n  %+v\nthe items are:\n  %+v", got, items)
	}
	if again := withLines[3]; again.ID != held[3].ID || again.Calls != 1 || held[3].Calls != 2 {
		t.Fatalf("the part cut again is %+v, and it was %+v: want its id, with one call fewer", again, held[3])
	}
	now := map[string]bool{}
	for _, it := range withLines {
		now[it.ID] = true
	}
	for _, it := range slices.Concat(items, held) {
		if !now[it.ID] {
			t.Errorf("the item %s went when the second line came", it.ID)
		}
	}
}

// states are the states of the calls the group it lists, in order.
func states(it pagedata.Item) string {
	var out []string
	for _, c := range it.List {
		out = append(out, c.State)
	}
	return strings.Join(out, " ")
}

// withoutEnds is items without what a result changes of a call.
func withoutEnds(items []pagedata.Item) []pagedata.Item {
	out := slices.Clone(items)
	for i := range out {
		out[i].List = slices.Clone(out[i].List)
		for j := range out[i].List {
			c := &out[i].List[j]
			c.State, c.EndedAt, c.Size = "", "", 0
		}
	}
	return out
}

// without is withLines with the lines items doesn't have taken out, and the
// groups each stood between joined under the first one's id, their lists of calls
// too.
func without(items, withLines []pagedata.Item) []pagedata.Item {
	has := map[string]bool{}
	for _, it := range items {
		has[it.ID] = true
	}
	var out []pagedata.Item
	join := false
	for _, it := range withLines {
		if it.Kind == pagedata.KindPermission && !has[it.ID] {
			join = true
			continue
		}
		if join && it.Kind == pagedata.KindBurst {
			first := &out[len(out)-1]
			first.Calls += it.Calls
			first.List = slices.Concat(first.List, it.List)
			for _, tool := range it.Tools {
				if !slices.Contains(first.Tools, tool) {
					first.Tools = append(slices.Clone(first.Tools), tool)
				}
			}
			continue
		}
		join = false
		out = append(out, it)
	}
	return out
}

// Two calls in one line of the record have two ids, the second's with its
// place in the line, and so does the group's part that starts at the second.
func TestSplitBetweenTwoCallsOfOneRecordLine(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.write(recordLine("assistant", "both", stamp(), []any{
		map[string]any{"type": "tool_use", "id": "toolu_c1", "name": "Bash", "input": bash("make")},
		map[string]any{"type": "tool_use", "id": "toolu_c2", "name": "Bash", "input": bash("make test")},
	}))
	s.text("m1", "And a file.")
	s.call("c3", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.raise("Bash", bash("make"))
	s.allow()
	_, withLines, _ := s.lists("?before=" + s.read("?limit=2").Start)
	s.want("the earlier part", withLines, "Tidy up.", "1: Bash", "allowed make", "1: Bash")
	if withLines[1].ID != "both" || withLines[3].ID != "both#1" {
		t.Fatalf("the parts have the ids %q and %q, want both and both#1", withLines[1].ID, withLines[3].ID)
	}
}

// tooLong writes line, which is too long to read once the line cap is lowered
// to 4 KiB, so it needn't be 16 MiB.
func (s *lineSession) tooLong(line map[string]any) {
	s.t.Helper()
	caps := fsread.RecordCaps
	fsread.RecordCaps.MaxLine = 4 << 10
	s.t.Cleanup(func() { fsread.RecordCaps = caps })
	s.write(line)
}

// longCall is a line of the record with a long text and beside it a call with
// the id id: the line is too long though its call is small.
func longCall(id, tool string, input map[string]any) map[string]any {
	return recordLine("assistant", id, stamp(), []any{
		map[string]any{"type": "text", "text": strings.Repeat("t", 8<<10)},
		map[string]any{"type": "tool_use", "id": "toolu_" + id, "name": tool, "input": input},
	})
}

// A line too long to read ends the group before it, so its item is never
// inside one. A request raised before that line, or in another turn, isn't for
// a call in it, so its line is placed, and splits only the group its call is in.
func TestLineIsPlacedNearAnItemLeftOut(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p0", "First.")
	s.tooLong(longCall("c0", "Bash", bash("make test")))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash("make"))
	s.call("c2", "Bash", bash("make test"))
	s.call("c3", "Bash", bash("make lint"))
	s.raise("Bash", bash("make test"))
	time.Sleep(3 * time.Millisecond)
	s.text("m1", "And a file.")
	s.tooLong(longCall("c4", "Bash", bash("make test")))
	s.call("c5", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.text("m2", "And another.")
	s.call("c6", "Read", map[string]any{"file_path": "/ws/b.go"})
	start := s.read("?limit=2").Start
	items, withLines, before := s.lists("?before=" + start)
	s.want("the items", items, "First.", "", "Tidy up.", "3: Bash", "And a file.", "", "1: Read")
	if items[1].Kind != pagedata.KindOmitted || items[5].Kind != pagedata.KindOmitted {
		t.Fatalf("the items are %+v, want the second and the sixth left out", items)
	}
	if withLines != nil {
		t.Fatalf("no line has ended, and the answer has %q", drawn(withLines))
	}
	s.allow()
	items, withLines, after := s.lists("?before=" + start)
	if after != before {
		t.Fatalf("the items changed:\n%s\nthey were:\n%s", after, before)
	}
	s.want("with the line", withLines, "First.", "", "Tidy up.", "2: Bash", "allowed make test", "1: Bash", "And a file.", "", "1: Read")
	if got := without(items, withLines); !reflect.DeepEqual(got, items) {
		t.Fatalf("without the line and the split:\n  %+v\nthe items are:\n  %+v", got, items)
	}
}

// A line that can't be tied to one call of the earlier part isn't in its
// answer, so the page keeps the marked one it holds.
func TestEarlierPartLeavesOutALineItCannotPlace(t *testing.T) {
	for name, run := range map[string]func(s *lineSession){
		"two equal calls in the part": func(s *lineSession) {
			s.call("c1", "Bash", bash("make"))
			s.call("c2", "Bash", bash("make"))
			s.text("m1", "And again.")
			s.raise("Bash", bash("make"))
			s.allow()
		},
		"an equal call after the part": func(s *lineSession) {
			s.call("c1", "Bash", bash("make"))
			s.text("m1", "And again.")
			s.call("c2", "Bash", bash("make"))
			s.raise("Bash", bash("make"))
			s.allow()
		},
		// The part shows its call waiting still, its result being later.
		"its call was done by then": func(s *lineSession) {
			s.call("c1", "Bash", bash("make"))
			s.text("m1", "And again.")
			s.result("c1")
			s.raise("Bash", bash("make"))
			s.allow()
		},
		// The line too long to read has the request's own call beside a text.
		"an equal call in a line too long to read, after it": func(s *lineSession) {
			s.call("c1", "Bash", bash("make"))
			s.tooLong(longCall("c2", "Bash", bash("make")))
			s.text("m1", "And again.")
			s.raise("Bash", bash("make"))
			s.allow()
		},
		"an equal call in a line too long to read, before it": func(s *lineSession) {
			s.tooLong(longCall("c2", "Bash", bash("make")))
			s.call("c1", "Bash", bash("make"))
			s.text("m1", "And again.")
			s.raise("Bash", bash("make"))
			s.allow()
		},
		// The first call's result can't be read, so it could be waiting still.
		"an equal call's result is too long to read": func(s *lineSession) {
			s.call("c1", "Bash", bash("make"))
			s.tooLong(resultLine("c1", stamp(), strings.Repeat("r", 8<<10)))
			s.call("c2", "Bash", bash("make"))
			s.text("m1", "And again.")
			s.raise("Bash", bash("make"))
			s.allow()
		},
		// What's past the read's end could be an equal call.
		"more follows the part than is read": func(s *lineSession) {
			s.call("c1", "Bash", bash("make"))
			s.text("m1", "And again.")
			s.call("c2", "Read", map[string]any{"file_path": "/ws/b.go"})
			s.write(resultLine("c2", stamp(), strings.Repeat("r", 5<<20)))
			s.raise("Bash", bash("make"))
			s.allow()
		},
		"two lines for one call": func(s *lineSession) {
			s.call("c1", "Bash", bash("make"))
			s.text("m1", "And again.")
			s.raise("Bash", bash("make"))
			s.allow()
			s.raise("Bash", bash("make"))
			s.deny()
		},
		"a line in the part has the call": func(s *lineSession) {
			s.call("c1", "Bash", bash("make"))
			s.raise("Bash", bash("make"))
			s.allow()
			s.text("m1", "And again.")
			s.raise("Bash", bash("make"))
			s.deny()
		},
		"its call is after the part, an equal one done by then": func(s *lineSession) {
			s.call("c1", "Bash", bash("make"))
			s.text("m1", "And again.")
			s.result("c1")
			s.call("c2", "Bash", bash("make"))
			s.raise("Bash", bash("make"))
			s.allow()
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newLineSession(t, buildFake(t))
			s.prompt("p1", "Tidy up.")
			run(s)
			s.call("last", "Read", map[string]any{"file_path": "/ws/a.go"})
			doc := s.read("?limit=2")
			if _, withLines, _ := s.lists("?before=" + doc.Start); withLines != nil {
				t.Fatalf("the earlier part places the line:\n  %s", strings.Join(drawn(withLines), "\n  "))
			}
		})
	}
}

// A line whose call is earlier than the part is left to a part before it, and
// that one places it: each part's answer looks past the parts after it.
func TestLineComesInThePartThatHasItsCall(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash("make"))
	s.text("m1", "And a file.")
	s.call("c2", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.text("m2", "And one more.")
	s.call("c3", "Read", map[string]any{"file_path": "/ws/b.go"})
	s.raise("Bash", bash("make"))
	s.allow()

	latest := s.read("?limit=2")
	marked := "allowed " + unidentified + "make"
	s.want("the first answer", latest.Items, marked, "And one more.", "1: Read", "no closing")
	middle, withLines, _ := s.lists("?limit=2&before=" + latest.Start)
	s.want("the part between", middle, "And a file.", "1: Read")
	if withLines != nil {
		t.Fatalf("the part between places the line of an earlier call: %q", drawn(withLines))
	}
	start := s.read("?limit=2&before=" + latest.Start).Start
	first, withLines, _ := s.lists("?limit=2&before=" + start)
	s.want("the first part", first, "Tidy up.", "1: Bash")
	s.want("the first part with the line", withLines, "Tidy up.", "1: Bash", "allowed make")
}

// A request answered in the session leaves its line only once bunki notices,
// here after its call's result and the next prompt. The part before that
// prompt places it, and the whole turn is there, its missing closing included.
func TestLineThatEndedAfterTheNextPromptComesInTheEarlierPart(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash("make"))
	s.raise("Bash", bash("make"))
	s.result("c1")
	s.prompt("p2", "Once more.")
	s.call("c2", "Bash", bash("make"))
	now := time.Now()
	s.table.Observe(fixture.SessionID, now.Add(2*permreq.ReadingGap), false, true)
	s.table.Observe(fixture.SessionID, now.Add(4*permreq.ReadingGap), false, true)

	doc := s.read("?limit=2")
	s.want("the first answer", doc.Items, "ended_in_session "+unidentified+"make", "Once more.", "1: Bash", "no closing")
	items, withLines, _ := s.lists("?before=" + doc.Start)
	s.want("the earlier part's items", items, "Tidy up.", "1: Bash", "no closing")
	s.want("the earlier part", withLines, "Tidy up.", "1: Bash", "ended_in_session make", "no closing")
}

// Only an earlier part's answer has the second list: the latest window's and
// a poll's never do.
func TestOnlyAnEarlierPartHasTheSecondList(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash("make"))
	s.text("m1", "And a file.")
	s.call("c2", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.raise("Bash", bash("make"))
	s.allow()
	start := s.read("?limit=2").Start
	for _, query := range []string{"", "?limit=2", "?from=0", "?from=" + start} {
		if _, withLines, _ := s.lists(query); withLines != nil {
			t.Errorf("%q has a second list: %q", query, drawn(withLines))
		}
	}
}
