package transcript

import (
	"bytes"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// bigRecord writes a record of turns, turns turns long, that holds every
// shape the reader knows: prompts, text, bursts, text mid-turn, multi-block
// lines, a thinking block before text, lines with no uuid, tool results,
// sidechain and meta lines, unknown commands, notification-opened turns,
// turns with no closing text, a turn before the first prompt, and bulky tool
// results. Each line has a time a second after the one before it.
func bigRecord(turns int) []byte {
	var b bytes.Buffer
	n := 0
	at := func() string {
		n++
		return fmt.Sprintf("2026-12-01T%02d:%02d:%02dZ", (n/3600)%24, (n/60)%60, n%60)
	}
	write := func(s string) { b.WriteString(s + "\n") }
	line := func(kind, id, rest string) {
		uuid := ""
		if id != "" {
			uuid = `"uuid":"` + id + `",`
		}
		write(`{"type":"` + kind + `",` + uuid + `"sessionId":"` + fixtureSession + `","timestamp":"` + at() + `",` + rest + `}`)
	}
	user := func(id, text string) {
		line("user", id, `"origin":{"kind":"human"},"message":{"content":`+strconv.Quote(text)+`}`)
	}
	asst := func(id, content string) { line("assistant", id, `"message":{"content":`+content+`}`) }
	result := func(id string, size int) {
		line("user", id, `"message":{"content":[{"type":"tool_result","tool_use_id":"x","content":"`+strings.Repeat("r", size)+`"}]}`)
	}
	text := func(s string) string { return `[{"type":"text","text":` + strconv.Quote(s) + `}]` }
	tool := func(name string) string { return `[{"type":"tool_use","name":"` + name + `"}]` }

	// A turn before the first prompt.
	asst("s1", tool("Read"))
	result("s2", 10)
	asst("s3", text("said before any prompt"))
	for i := range turns {
		p := fmt.Sprintf("t%d-", i)
		switch i % 7 {
		case 0:
			user(p+"p", fmt.Sprintf("prompt %d", i))
			asst(p+"a1", text("plain answer "+strconv.Itoa(i)))
		case 1:
			user(p+"p", fmt.Sprintf("prompt %d", i))
			asst(p+"a1", tool("Read"))
			result(p+"r1", 2000)
			asst(p+"a2", tool("Grep"))
			result(p+"r2", 100)
			asst(p+"a3", text("mid-turn "+strconv.Itoa(i)))
			asst(p+"a4", tool("Edit"))
			result(p+"r3", 50)
			asst(p+"a5", text("closing "+strconv.Itoa(i)))
		case 2:
			user(p+"p", fmt.Sprintf("prompt %d", i))
			asst(p+"a1", text("says something, then calls"))
			asst(p+"a2", tool("Bash"))
			result(p+"r1", 10)
			// No closing text: the turn ends on a call.
		case 3:
			line("system", p+"u", `"subtype":"informational","content":"Unknown command: /shirabe:work-on"`)
			asst(p+"a1", `[{"type":"thinking","thinking":"hm"},{"type":"text","text":"after thinking"},{"type":"tool_use","name":"Read"}]`)
			result(p+"r1", 10)
			asst("", text("no uuid, mid-turn"))
			asst("", tool("Write"))
			result("", 10)
		case 4:
			line("user", p+"n", `"origin":{"kind":"task-notification"},"message":{"content":"A background run finished."}`)
			asst(p+"a1", text("reply to a notification"))
			line("user", p+"m", `"isMeta":true,"message":{"content":"meta"}`)
			line("assistant", p+"sc", `"isSidechain":true,"message":{"content":`+text("sidechain")+`}`)
			asst(p+"a2", `[{"type":"text","text":"two blocks"},{"type":"text","text":"in one line"}]`)
		case 5:
			user(p+"p", fmt.Sprintf("prompt %d", i))
			asst(p+"a1", tool("Read"))
			result(p+"r1", 30000)
			asst(p+"a2", text("   "))
			asst(p+"a3", tool("Read"))
			result(p+"r2", 10)
			asst(p+"a4", text("after a blank text"))
		case 6:
			user(p+"p", fmt.Sprintf("prompt %d", i))
			write(`{"type":"file-history-snapshot","messageId":"x"}`)
			asst(p+"a1", text("short"))
		}
	}
	return b.Bytes()
}

// same compares two runs of items: every field, ids included, but for a
// no_closing item's id, which a window opened mid-turn names by its first
// line.
func same(t *testing.T, got, want []pagedata.Item, what string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d items, want %d\n got:\n  %s\nwant:\n  %s", what, len(got), len(want),
			strings.Join(brief(got), "\n  "), strings.Join(brief(want), "\n  "))
	}
	for i := range got {
		g, w := got[i], want[i]
		if g.Kind == pagedata.KindNoClosing && w.Kind == pagedata.KindNoClosing {
			continue
		}
		if fmt.Sprint(brief([]pagedata.Item{g})) != fmt.Sprint(brief([]pagedata.Item{w})) || g.Calls != w.Calls {
			t.Fatalf("%s: item %d is %v, want %v", what, i, brief([]pagedata.Item{g}), brief([]pagedata.Item{w}))
		}
	}
}

// whole is the record's every item, read from its start.
func whole(t *testing.T, src Source, task tasks.Task) pagedata.Conversation {
	t.Helper()
	doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{Mode: pagedata.WindowFrom, At: 0})
	if doc.Status != pagedata.StatusOK || doc.Start != "0" || doc.Earlier {
		t.Fatalf("whole read: status %q error %q start %q earlier %v", doc.Status, doc.Error, doc.Start, doc.Earlier)
	}
	return doc
}

func cursorOf(t *testing.T, s string) int64 {
	t.Helper()
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatalf("cursor %q: %v", s, err)
	}
	return n
}

// A record far larger than the window sends only the window: its last
// items, the whole record's from the window's start on.
func TestLatestWindowIsTheRecordsEnd(t *testing.T) {
	record := bigRecord(700)
	src, task, _ := setupBytes(t, record)
	all := whole(t, src, task).Items
	if len(all) < 2000 {
		t.Fatalf("the record makes only %d items", len(all))
	}
	for _, limit := range []int{0, 1, 5, 40} {
		doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{Limit: limit})
		want := limit
		if want == 0 {
			want = pagedata.DefaultWindow
		}
		if doc.Status != pagedata.StatusOK || !doc.Earlier {
			t.Fatalf("limit %d: status %q error %q earlier %v", limit, doc.Status, doc.Error, doc.Earlier)
		}
		if n := len(doc.Items); n < want || n > want+12 {
			t.Fatalf("limit %d: the window holds %d items", limit, n)
		}
		same(t, doc.Items, all[len(all)-len(doc.Items):], fmt.Sprintf("limit %d", limit))
		if doc.End != strconv.Itoa(len(record)) {
			t.Fatalf("limit %d: end %q, want the record's length %d", limit, doc.End, len(record))
		}
		if start := cursorOf(t, doc.Start); start <= 0 || start >= int64(len(record)) || record[start-1] != '\n' {
			t.Fatalf("limit %d: start %q isn't a line start inside the record", limit, doc.Start)
		}
		for _, it := range doc.Items {
			if it.Request != nil && *it.Request {
				t.Fatalf("limit %d: the latest window's prompt %s says it's the request", limit, it.ID)
			}
		}
	}
}

// Walking Earlier windows back from the latest one to the record's start
// gives the whole record's items, in order, none missing and none twice.
func TestEarlierWindowsWalkBackToTheStart(t *testing.T) {
	src, task, _ := setupBytes(t, bigRecord(200))
	all := whole(t, src, task).Items
	for _, limit := range []int{1, 3, 7, 40, 500} {
		doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{Limit: limit})
		items := doc.Items
		reads := 1
		for doc.Earlier {
			start := cursorOf(t, doc.Start)
			doc = src.Conversation(t.Context(), task, pagedata.ConversationWindow{Limit: limit, Mode: pagedata.WindowBefore, At: start})
			if doc.Status != pagedata.StatusOK || doc.End != strconv.FormatInt(start, 10) {
				t.Fatalf("limit %d: before %d answered status %q end %q", limit, start, doc.Status, doc.End)
			}
			if len(doc.Items) == 0 {
				t.Fatalf("limit %d: the window before %d is empty", limit, start)
			}
			items = append(append([]pagedata.Item{}, doc.Items...), items...)
			reads++
		}
		if doc.Start != "0" {
			t.Fatalf("limit %d: the walk ended at %q, not the record's start", limit, doc.Start)
		}
		same(t, items, all, fmt.Sprintf("limit %d after %d reads", limit, reads))
		requests := 0
		for _, it := range items {
			if it.Request != nil && *it.Request {
				requests++
			}
		}
		if requests != 1 {
			t.Fatalf("limit %d: %d prompts say they're the request, want 1", limit, requests)
		}
	}
}

// A window that opens in the middle of a turn ending with no closing text
// names its no_closing item by its first line, and is otherwise the record's.
func TestWindowOpeningMidTurn(t *testing.T) {
	lines := []string{
		userLine("p1", `"go"`),
		assistantLine("a1", `[{"type":"tool_use","name":"Read"}]`),
		assistantLine("a2", `[{"type":"text","text":"one"}]`),
		assistantLine("a3", `[{"type":"tool_use","name":"Bash"}]`),
	}
	src, task, _ := setupBytes(t, []byte(strings.Join(lines, "\n")+"\n"))
	doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{Limit: 2})
	wantItems(t, doc.Items, []string{
		`message a2  "one"`,
		`burst a3 1 Bash`,
		`no_closing a2:no-closing`,
	})
	if !doc.Earlier {
		t.Fatal("the window says nothing is before it")
	}
	doc = src.Conversation(t.Context(), task, pagedata.ConversationWindow{Limit: 2, Mode: pagedata.WindowBefore, At: cursorOf(t, doc.Start)})
	wantItems(t, doc.Items, []string{
		`prompt p1 request=true  "go"`,
		`burst a1 1 Read`,
	})
}

// A poll from the latest window's start after the record grows gives the
// items it had and the new ones after them, from the same start.
func TestPollFromTheWindowsStartAfterAnAppend(t *testing.T) {
	src, task, path := setupBytes(t, bigRecord(100))
	first := src.Conversation(t.Context(), task, pagedata.ConversationWindow{})
	from := cursorOf(t, first.Start)

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	added := userLine("new-p", `"one more thing"`) + "\n" + assistantLine("new-a1", `[{"type":"tool_use","name":"Read"}]`) + "\n" +
		assistantLine("new-a2", `[{"type":"text","text":"done"}]`) + "\n" + `{"type":"assistant","uuid":"partial"`
	if _, err := f.WriteString(added); err != nil {
		t.Fatal(err)
	}
	f.Close()

	poll := src.Conversation(t.Context(), task, pagedata.ConversationWindow{Mode: pagedata.WindowFrom, At: from})
	if poll.Start != first.Start || poll.Earlier != first.Earlier {
		t.Fatalf("the poll starts at %q (earlier %v), want %q (earlier %v)", poll.Start, poll.Earlier, first.Start, first.Earlier)
	}
	same(t, poll.Items[:len(first.Items)], first.Items, "the poll's first items")
	wantItems(t, poll.Items[len(first.Items):], []string{
		`prompt new-p request=false  "one more thing"`,
		`burst new-a1 1 Read`,
		`closing new-a2  "done"`,
	})
	if cursorOf(t, poll.End) <= cursorOf(t, first.End) {
		t.Fatalf("the poll ends at %q, no later than %q", poll.End, first.End)
	}
}

// A cursor the reader can't use, past the end, inside a line or at a line
// that isn't a cut, gives the latest window, whose start says so.
func TestStaleCursorsGiveTheLatestWindow(t *testing.T) {
	record := bigRecord(100)
	src, task, _ := setupBytes(t, record)
	latest := src.Conversation(t.Context(), task, pagedata.ConversationWindow{})
	result := int64(bytes.Index(record, []byte(`"uuid":"t1-r1"`)))
	result = int64(bytes.LastIndexByte(record[:result], '\n')) + 1
	inside := cursorOf(t, latest.Start) + 3
	for _, w := range []pagedata.ConversationWindow{
		{Mode: pagedata.WindowFrom, At: int64(len(record)) + 100},
		{Mode: pagedata.WindowFrom, At: int64(len(record))},
		{Mode: pagedata.WindowFrom, At: inside},
		{Mode: pagedata.WindowFrom, At: result},
		{Mode: pagedata.WindowBefore, At: 0},
		{Mode: pagedata.WindowBefore, At: int64(len(record)) + 100},
		{Mode: pagedata.WindowBefore, At: inside},
		{Mode: pagedata.WindowBefore, At: result},
	} {
		doc := src.Conversation(t.Context(), task, w)
		if doc.Status != pagedata.StatusOK || doc.Start != latest.Start || doc.End != latest.End {
			t.Fatalf("%+v: status %q start %q end %q, want the latest window %q to %q", w, doc.Status, doc.Start, doc.End, latest.Start, latest.End)
		}
		same(t, doc.Items, latest.Items, fmt.Sprintf("%+v", w))
	}
}

// A record that begins with another session's line is nothing recorded
// for this session, however far back the window starts.
func TestWindowOfAnotherSessionsRecord(t *testing.T) {
	record := bytes.Replace(bigRecord(100), []byte(fixtureSession), []byte("someone-else"), 1)
	src, task, _ := setupBytes(t, record)
	for _, w := range []pagedata.ConversationWindow{{}, {Mode: pagedata.WindowFrom, At: 0}} {
		if doc := src.Conversation(t.Context(), task, w); doc.Status != pagedata.StatusNothingRecorded {
			t.Fatalf("%+v: status %q, want nothing_recorded", w, doc.Status)
		}
	}
}

// The latest window of a large record reads its end and the record's first
// lines, not the whole record: measured as the bytes this process reads,
// on Linux, where /proc/self/io counts them.
func TestLatestWindowReadsLittleOfALargeRecord(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("reads are counted through /proc/self/io")
	}
	record := bigRecord(4000)
	src, task, _ := setupBytes(t, record)
	before, ok := readBytes(t)
	if !ok {
		t.Skip("/proc/self/io isn't readable here")
	}
	doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{})
	after, _ := readBytes(t)
	if doc.Status != pagedata.StatusOK || len(doc.Items) < pagedata.DefaultWindow {
		t.Fatalf("status %q, %d items", doc.Status, len(doc.Items))
	}
	read := after - before
	t.Logf("the latest window of a %d-byte record read %d bytes", len(record), read)
	if read > 1<<20 || read*10 > int64(len(record)) {
		t.Fatalf("the latest window read %d bytes of a %d-byte record", read, len(record))
	}
}

// readBytes is the rchar count of /proc/self/io: bytes this process read.
func readBytes(t *testing.T) (int64, bool) {
	t.Helper()
	data, err := os.ReadFile("/proc/self/io")
	if err != nil {
		return 0, false
	}
	for _, l := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(l, "rchar: "); ok {
			n, err := strconv.ParseInt(v, 10, 64)
			return n, err == nil
		}
	}
	return 0, false
}

// Every item has the place of a line of the record that made it, in the record's
// order, whichever window it's read in, and also when the page's polls read on
// from where they stopped.
func TestItemsHaveTheirPlace(t *testing.T) {
	for name, record := range map[string][]byte{
		"turns of every kind":           bigRecord(40),
		"turns from an unknown command": []byte(strings.Join(commandTurns, "\n") + "\n"),
	} {
		t.Run(name, func(t *testing.T) { itemsHaveTheirPlace(t, record) })
	}
}

func itemsHaveTheirPlace(t *testing.T, record []byte) {
	t.Helper()
	src, task, _ := setupBytes(t, record)
	src.polls = newPollCache()
	whole := src.Conversation(t.Context(), task, pagedata.ConversationWindow{Mode: pagedata.WindowFrom, At: 0})
	places := map[string]int64{}
	last := int64(0)
	for _, it := range whole.Items {
		if it.Offset < last {
			t.Errorf("item %s is at %d, before the one ahead of it at %d", it.ID, it.Offset, last)
		}
		last = it.Offset
		if it.Offset > 0 && record[it.Offset-1] != '\n' {
			t.Errorf("item %s is at %d, where no line starts", it.ID, it.Offset)
		}
		line, _, _ := bytes.Cut(record[it.Offset:], []byte("\n"))
		id, _, _ := strings.Cut(it.ID, "#")
		if it.Kind != pagedata.KindNoClosing && !bytes.Contains(line, []byte(`"uuid":"`+id+`"`)) && id != placeID(it.Offset) {
			t.Errorf("item %s is at the line %.80s", it.ID, line)
		}
		places[it.ID] = it.Offset
	}
	for limit := 1; limit < 60; limit++ {
		doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{Limit: limit})
		start, err := strconv.ParseInt(doc.Start, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		tail := whole.Items[len(whole.Items)-len(doc.Items):]
		for i, it := range doc.Items {
			if it.Offset != tail[i].Offset || it.Offset < start {
				t.Errorf("in a window from %d, item %s is at %d, want %d", start, it.ID, it.Offset, tail[i].Offset)
			}
		}
	}
	again := src.Conversation(t.Context(), task, pagedata.ConversationWindow{Mode: pagedata.WindowFrom, At: 0})
	for _, it := range again.Items {
		if it.Offset != places[it.ID] {
			t.Errorf("read on, item %s is at %d, want %d", it.ID, it.Offset, places[it.ID])
		}
	}
}
