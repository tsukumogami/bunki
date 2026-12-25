package transcript

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// shortLines lowers the reader's line cap to limit bytes for the test, so a
// line past it needn't be 16 MiB long.
func shortLines(t *testing.T, limit int) {
	t.Helper()
	caps := fsread.RecordCaps
	fsread.RecordCaps.MaxLine = limit
	t.Cleanup(func() { fsread.RecordCaps = caps })
}

const testLimit = 1000

// tooLong is a text past testLimit.
var tooLong = strings.Repeat("x", testLimit+1)

func textLine(id, text string) string {
	return assistantLine(id, `[{"type":"text","text":"`+text+`"}]`)
}

func toolLine(id string) string {
	return assistantLine(id, `[{"type":"tool_use","name":"Read"}]`)
}

// omittedAt is the item that stands for the line at place i of ls.
func omittedAt(ls []string, i int) string {
	return fmt.Sprintf("omitted line@%d", len(strings.Join(ls[:i], "\n"))+min(i, 1))
}

func TestASkippedLineShowsAtItsPlace(t *testing.T) {
	shortLines(t, testLimit)
	long := userLine("long", `"`+tooLong+`"`)
	longText := textLine("long", tooLong)
	cases := []struct {
		name string
		ls   []string
		// want has "omitted" where the item of the next skipped line goes.
		want []string
	}{
		{"a prompt", []string{userLine("p1", `"go"`), textLine("t1", "one"), long, textLine("t2", "two")},
			[]string{`prompt p1 request=true  "go"`, `message t1  "one"`, "omitted", `closing t2  "two"`}},
		{"the first prompt", []string{long, textLine("t1", "one"), userLine("p2", `"again"`), textLine("t2", "two")},
			[]string{"omitted", `closing t1  "one"`, `prompt p2 request=false  "again"`, `closing t2  "two"`}},
		{"a text", []string{userLine("p1", `"go"`), toolLine("c1"), longText, toolLine("c2"), textLine("t1", "one")},
			[]string{`prompt p1 request=true  "go"`, "burst c1 1 Read", "omitted", "burst c2 1 Read", `closing t1  "one"`}},
		{"the last line of a turn that said something", []string{userLine("p1", `"go"`), textLine("t1", "one"), longText, turnEndL},
			[]string{`prompt p1 request=true  "go"`, `message t1  "one"`, "omitted"}},
		{"the last line of a turn that said nothing", []string{userLine("p1", `"go"`), longText, turnEndL, userLine("p2", `"again"`)},
			[]string{`prompt p1 request=true  "go"`, "omitted", `prompt p2 request=false  "again"`, "no_closing p2:no-closing"}},
		{"a line before a turn's last call", []string{userLine("p1", `"go"`), longText, toolLine("c1")},
			[]string{`prompt p1 request=true  "go"`, "omitted", "burst c1 1 Read", "no_closing p1:no-closing"}},
		{"two in a row", []string{userLine("p1", `"go"`), longText, long, textLine("t1", "one")},
			[]string{`prompt p1 request=true  "go"`, "omitted", "omitted", `closing t1  "one"`}},
		{"the only line", []string{long}, []string{"omitted"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var places []string
			for i, l := range c.ls {
				if len(l) > testLimit {
					places = append(places, omittedAt(c.ls, i))
				}
			}
			want := slices.Clone(c.want)
			for i := range want {
				if want[i] == "omitted" {
					want[i], places = places[0], places[1:]
				}
			}
			src, task, _ := setupBytes(t, lines(c.ls...))
			doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{})
			if got := brief(doc.Items); !reflect.DeepEqual(got, want) {
				t.Fatalf("the skipped line is missing from the conversation, with nothing in its place, or what's around it is wrong:\n  %s\nwant:\n  %s",
					strings.Join(got, "\n  "), strings.Join(want, "\n  "))
			}
		})
	}
}

// Windows walked back from the latest one hold the items a read of the whole
// record gives, each skipped line's exactly once.
func TestSkippedLinesInWindows(t *testing.T) {
	shortLines(t, testLimit)
	var ls []string
	skipped := 0
	for i, l := range strings.Split(strings.TrimSuffix(string(bigRecord(60)), "\n"), "\n") {
		if i%13 == 5 {
			ls = append(ls, textLine("long", tooLong))
		}
		ls = append(ls, l)
	}
	for _, l := range ls {
		if len(l) > testLimit {
			skipped++
		}
	}
	src, task, _ := setupBytes(t, lines(ls...))
	all := whole(t, src, task)
	count := 0
	for _, it := range all.Items {
		if it.Kind == "omitted" {
			count++
		}
	}
	if count != skipped || skipped < 10 {
		t.Fatalf("the whole record shows %d skipped lines of %d", count, skipped)
	}

	for _, limit := range []int{1, 2, 3, 7, 20} {
		win := pagedata.ConversationWindow{Limit: limit}
		var got []pagedata.Item
		for range len(ls) + 1 {
			doc := src.Conversation(t.Context(), task, win)
			if doc.Status != pagedata.StatusOK {
				t.Fatalf("limit %d: status %q error %q", limit, doc.Status, doc.Error)
			}
			got = append(slices.Clone(doc.Items), got...)
			if !doc.Earlier {
				break
			}
			win = pagedata.ConversationWindow{Mode: pagedata.WindowBefore, At: cursorOf(t, doc.Start), Limit: limit}
		}
		same(t, got, all.Items, fmt.Sprintf("windows of %d", limit))
	}
}

// A window counts each skipped line as one item, and the calls on either side
// of one as two bursts, so it starts no earlier than its limit asks.
func TestSkippedLinesCountTowardsAWindow(t *testing.T) {
	shortLines(t, testLimit)
	long := textLine("long", tooLong)
	before := []string{userLine("p1", `"go"`), textLine("t1", "one"), userLine("p2", `"again"`), textLine("t2", "two")}
	for name, tc := range map[string]struct {
		after []string
		limit int
		items int
	}{
		"two in a row":  {[]string{long, long, userLine("p3", `"more"`), textLine("t3", "three")}, 5, 5},
		"between calls": {[]string{toolLine("c1"), long, toolLine("c2")}, 4, 5},
	} {
		t.Run(name, func(t *testing.T) {
			src, task, _ := setupBytes(t, lines(append(slices.Clone(before), tc.after...)...))
			doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{Limit: tc.limit})
			if len(doc.Items) != tc.items || doc.Items[0].ID != "t2" {
				t.Fatalf("the window holds %q, want %d items from t2 on", brief(doc.Items), tc.items)
			}
		})
	}
}

// A skipped line can't start a window or come right after one: a cursor at one
// gives the latest window.
func TestACursorAtASkippedLine(t *testing.T) {
	shortLines(t, testLimit)
	ls := []string{userLine("p1", `"go"`), textLine("t1", "one"), textLine("long", tooLong), textLine("t2", "two"), userLine("p2", `"again"`), textLine("t3", "three")}
	src, task, _ := setupBytes(t, lines(ls...))
	at := int64(len(lines(ls[:2]...)))
	latest := src.Conversation(t.Context(), task, pagedata.ConversationWindow{Limit: 2})
	wantItems(t, latest.Items, []string{`prompt p2 request=false  "again"`, `closing t3  "three"`})
	for _, mode := range []pagedata.WindowMode{pagedata.WindowFrom, pagedata.WindowBefore} {
		doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{Mode: mode, At: at, Limit: 2})
		if doc.Start != latest.Start || doc.End != latest.End {
			t.Fatalf("mode %v: the window is %q to %q, want the latest, %q to %q", mode, doc.Start, doc.End, latest.Start, latest.End)
		}
	}
}

// A record whose first line is skipped is another session's when the next one
// is, however far back the window starts.
func TestAnotherSessionsRecordAfterASkippedLine(t *testing.T) {
	shortLines(t, testLimit)
	theirs := strings.Replace(textLine("t0", "theirs"), fixtureSession, "someone-else", 1)
	src, task, _ := setupBytes(t, lines(textLine("long", tooLong), theirs, userLine("p1", `"go"`), textLine("t1", "one"), userLine("p2", `"again"`), textLine("t2", "two")))
	for _, w := range []pagedata.ConversationWindow{{Limit: 2}, {}} {
		if doc := src.Conversation(t.Context(), task, w); doc.Status != pagedata.StatusNothingRecorded {
			t.Fatalf("%+v: status %q, want nothing_recorded", w, doc.Status)
		}
	}
}

// Polls of a window that starts past the record's start, made as skipped lines
// are written in pieces, answer what a fresh read does.
func TestSkippedLinesInPolls(t *testing.T) {
	shortLines(t, testLimit)
	var ls []string
	for i, l := range strings.Split(strings.TrimSuffix(string(bigRecord(40)), "\n"), "\n") {
		if i%7 == 5 {
			ls = append(ls, textLine("long", tooLong))
		}
		ls = append(ls, l)
	}
	half := len(lines(ls[:len(ls)/2]...))
	record := lines(ls...)
	src, task, path := setupBytes(t, record[:half])
	polled := src
	polled.polls = newPollCache()
	latest := src.Conversation(t.Context(), task, pagedata.ConversationWindow{Limit: 10})
	if latest.Status != pagedata.StatusOK || !latest.Earlier {
		t.Fatalf("latest window: status %s, earlier %v", latest.Status, latest.Earlier)
	}
	from := pagedata.ConversationWindow{Mode: pagedata.WindowFrom, At: cursorOf(t, latest.Start)}

	omitted := func(items []pagedata.Item) (n int) {
		for _, it := range items {
			if it.Kind == "omitted" {
				n++
			}
		}
		return n
	}
	for at, step := half, 997; ; at += step {
		got := polled.Conversation(t.Context(), task, from)
		want := src.Conversation(t.Context(), task, from)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("poll at %d bytes of %d:\n got %+v\nwant %+v", at, len(record), got, want)
		}
		if at >= len(record) {
			if first, last := omitted(latest.Items), omitted(got.Items); last < first+5 {
				t.Fatalf("the polls showed %d skipped lines, up from %d; want at least 5 more", last, first)
			}
			return
		}
		appendTo(t, path, record[at:min(at+step, len(record))])
	}
}

// A window past a skipped line can't call its first prompt the request: the
// skipped line may have been it.
func TestTheRequestAfterASkippedLine(t *testing.T) {
	shortLines(t, testLimit)
	src, task, _ := setupBytes(t, lines(userLine("long", `"`+tooLong+`"`), textLine("t1", "one"), userLine("p2", `"again"`), textLine("t2", "two")))
	doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{Limit: 2})
	wantItems(t, doc.Items, []string{`prompt p2 request=false  "again"`, `closing t2  "two"`})
	if !doc.Earlier {
		t.Fatal("the window says nothing comes before it")
	}
}

// A line that's too long but has no newline yet is still being written: it
// shows once it's whole, once, in the same place on every later poll.
func TestALongLineStillBeingWritten(t *testing.T) {
	shortLines(t, testLimit)
	first := lines(userLine("p1", `"go"`), textLine("t1", "one"))
	src, task, path := setupBytes(t, first)
	src.polls = newPollCache()
	poll := func() []pagedata.Item {
		t.Helper()
		doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{Mode: pagedata.WindowFrom, At: 0})
		if doc.Status != pagedata.StatusOK {
			t.Fatalf("status %q error %q", doc.Status, doc.Error)
		}
		return doc.Items
	}
	before := []string{`prompt p1 request=true  "go"`, `closing t1  "one"`}
	wantItems(t, poll(), before)

	long := lines(textLine("long", tooLong+tooLong))
	for cut := range bytes.SplitAfterSeq(long[:len(long)-1], []byte("xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx")) {
		appendTo(t, path, cut)
		wantItems(t, poll(), before)
	}
	appendTo(t, path, []byte("\n"))
	omitted := fmt.Sprintf("omitted line@%d", len(first))
	after := []string{`prompt p1 request=true  "go"`, `message t1  "one"`, omitted}
	for range 3 {
		wantItems(t, poll(), after)
	}
	appendTo(t, path, lines(textLine("t2", "two")))
	for range 2 {
		wantItems(t, poll(), append(slices.Clone(after), `closing t2  "two"`))
	}
}

// With the last line skipped, the line before it isn't the last one: a turn
// that ended before it says nothing about the turn it's in.
func TestLastTurnLineWhenItWasSkipped(t *testing.T) {
	shortLines(t, testLimit)
	long := userLine("long", `"`+tooLong+`"`)
	src, task, _ := setupBytes(t, lines(userL, assistantL, turnEndL, long, bookL))
	if got, err := src.LastTurnLine(task); !isSkipped(err) {
		t.Fatalf("LastTurnLine = %+v, %v; want an error saying a line was skipped, not an earlier line", got, err)
	}

	src, task, _ = setupBytes(t, lines(userL, long, turnEndL))
	if got, err := src.LastTurnLine(task); err != nil || !got.TurnEnded() {
		t.Fatalf("LastTurnLine = %+v, %v; want the line after the skipped one", got, err)
	}
	src, task, _ = setupBytes(t, append(lines(userL, turnEndL), long...))
	if got, err := src.LastTurnLine(task); err != nil || !got.TurnEnded() {
		t.Fatalf("LastTurnLine = %+v, %v; a long line still being written isn't a skipped one", got, err)
	}
}

// With the last question skipped, an earlier question's tags aren't its.
func TestDialogTagsWhenTheQuestionWasSkipped(t *testing.T) {
	shortLines(t, testLimit)
	asked := askLine(t, "Ship it? [need "+needA+"]")
	long := askLine(t, "Which? [need "+needB+"] "+tooLong)
	src, task, _ := setupBytes(t, lines(userL, asked, userL, long))
	if got, err := src.DialogTags(task); got != nil || !isSkipped(err) {
		t.Fatalf("DialogTags = %q, %v; want no tags and an error saying a line was skipped", got, err)
	}

	src, task, _ = setupBytes(t, lines(userL, long, userL, asked))
	if got, err := src.DialogTags(task); err != nil || !slices.Equal(got, []string{needA}) {
		t.Fatalf("DialogTags = %q, %v; want the tags of the question after the skipped line", got, err)
	}
}

// isSkipped reports whether err says a line was skipped, and not that the
// record has no turn-bearing line.
func isSkipped(err error) bool {
	return err != nil && !errors.Is(err, ErrNoTurnLine) && strings.Contains(err.Error(), "too long")
}
