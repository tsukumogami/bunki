package transcript

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

func commandLine(id string) string {
	return `{"type":"system","subtype":"informational","uuid":"` + id + `","sessionId":"` + fixtureSession + `","content":"Unknown command: /shirabe:plan"}`
}

func ids(items []pagedata.Item) []string {
	out := []string{}
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}

func noIDTwice(t *testing.T, items []pagedata.Item) {
	t.Helper()
	seen := map[string]bool{}
	for _, id := range ids(items) {
		if seen[id] {
			t.Errorf("two items have the id %s", id)
		}
		seen[id] = true
	}
}

// commandTurns holds turns that start at an unknown command and end with no
// closing text, beside every other way a turn starts and ends.
var commandTurns = []string{
	toolLine("a0"),
	commandLine("s1"),
	toolLine("a1"),
	commandLine("s2"),
	toolLine("a2"),
	commandLine("s3"),
	commandLine(""),
	toolLine("a3"),
	userLine("p1", `"go"`),
	toolLine("a4"),
	textLine("a5", "said"),
	toolLine("a6"),
	textLine("a7", "said"),
	userLine("p2", `"again"`),
	toolLine("a8"),
	commandLine("s4"),
	textLine("a9", "said"),
	toolLine("a10"),
}

// A turn that starts at an unknown command and ends with no closing text has
// its no_closing item named by that line, so two such turns never share an id.
// The one before the record's first prompt or command stays start:no-closing,
// and a command with nothing after it still gets no such item.
func TestTurnsFromUnknownCommandsHaveTheirOwnIDs(t *testing.T) {
	src, task, _ := setupBytes(t, []byte(strings.Join(commandTurns, "\n")+"\n"))
	items := whole(t, src, task).Items
	noIDTwice(t, items)
	unnamed := placeID(int64(len(strings.Join(commandTurns[:6], "\n")) + 1))
	want := []string{
		"a0", "start:no-closing",
		"s1", "a1", "s1:no-closing",
		"s2", "a2", "s2:no-closing",
		"s3",
		unnamed, "a3", unnamed + ":no-closing",
		"p1", "a4", "a5", "a6", "a7",
		"p2", "a8", "p2:no-closing",
		"s4", "a9", "a10", "s4:no-closing",
	}
	if got := ids(items); !reflect.DeepEqual(got, want) {
		t.Fatalf("ids:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// A window from any line one can start at gives the whole record's items from
// that line on, ids included, and the window before it the ones ahead of it.
// Only a window that opens mid-turn, at a text line, differs, in the id of that
// turn's no_closing item (TestWindowOpeningMidTurn).
func TestWindowsGiveTheWholeRecordsIDs(t *testing.T) {
	src, task, _ := setupBytes(t, []byte(strings.Join(commandTurns, "\n")+"\n"))
	all := whole(t, src, task).Items
	at := int64(0)
	starts := map[string]int{}
	for i, l := range commandTurns {
		start := at
		at += int64(len(l)) + 1
		if i == 0 {
			continue
		}
		doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{Mode: pagedata.WindowFrom, At: start})
		if cursorOf(t, doc.Start) != start {
			continue // no window starts at this line
		}
		kind := doc.Items[0].Kind
		starts[kind]++
		want := ids(all[len(all)-len(doc.Items):])
		if doc.Items[0].ID == "a9" {
			want[len(want)-1] = "a9:no-closing"
		}
		if got := ids(doc.Items); !reflect.DeepEqual(got, want) {
			t.Errorf("the window from the %s at line %d has the ids %v, want %v", kind, i, got, want)
		}
		before := src.Conversation(t.Context(), task, pagedata.ConversationWindow{Mode: pagedata.WindowBefore, At: start, Limit: 500})
		if got, want := ids(before.Items), ids(all[:len(all)-len(doc.Items)]); !reflect.DeepEqual(got, want) {
			t.Errorf("the window before line %d has the ids %v, want %v", i, got, want)
		}
	}
	want := map[string]int{pagedata.KindUnknownCommand: 5, pagedata.KindPrompt: 2, pagedata.KindMessage: 2, pagedata.KindClosing: 1}
	if !reflect.DeepEqual(starts, want) {
		t.Errorf("windows started at %v, want %v", starts, want)
	}
}

// Polls that read on from where the last one stopped give a turn the id a read
// of the whole record does, also when its command came in an earlier poll.
func TestPollsKeepACommandTurnsID(t *testing.T) {
	src, task, path := setupBytes(t, nil)
	src.polls = newPollCache()
	fresh := src
	fresh.polls = nil
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	for i, l := range commandTurns {
		if _, err := f.WriteString(l + "\n"); err != nil {
			t.Fatal(err)
		}
		got, want := whole(t, src, task).Items, whole(t, fresh, task).Items
		noIDTwice(t, got)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("after line %d the poll has the ids %v, want %v", i, ids(got), ids(want))
		}
	}
}

// Lines added to a record end its open turn and leave the items read before as
// they were, ids included, for a poll that reads on and for a read afresh.
func TestIDsStayWhenTheOpenTurnEnds(t *testing.T) {
	for _, next := range []string{commandLine("s2"), userLine("p1", `"go"`)} {
		src, task, path := setupBytes(t, []byte(strings.Join([]string{commandLine("s1"), toolLine("a1")}, "\n")+"\n"))
		polled := src
		polled.polls = newPollCache()
		first := whole(t, polled, task).Items
		if got, want := ids(first), []string{"s1", "a1", "s1:no-closing"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("the open turn's ids are %v, want %v", got, want)
		}
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.WriteString(next + "\n" + toolLine("a2") + "\n")
		if err := errors.Join(err, f.Close()); err != nil {
			t.Fatal(err)
		}
		for what, s := range map[string]Source{"a poll": polled, "a read afresh": src} {
			items := whole(t, s, task).Items
			noIDTwice(t, items)
			if len(items) != len(first)+3 || !reflect.DeepEqual(items[:len(first)], first) {
				t.Errorf("%s has the ids %v, want %v and three more", what, ids(items), ids(first))
			}
		}
	}
}
