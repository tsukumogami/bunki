package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
)

// ofCall gives line, a tool or a result line, the call id use.
func ofCall(line map[string]any, use string) map[string]any {
	block := line["message"].(map[string]any)["content"].([]any)[0].(map[string]any)
	if block["type"] == "tool_use" {
		block["id"] = use
	} else {
		block["tool_use_id"] = use
	}
	return line
}

// What a call was given and answered stays in bunki-core, but for the words of
// its row: neither the route nor the store has any of the rest.
func TestConversationFixturesGiveAwayNoInput(t *testing.T) {
	e := newConvEnv(t)
	const at = "2026-11-30T10:00:05Z"
	calls := []struct {
		tool  string
		input map[string]any
		about string
	}{
		{"Bash", map[string]any{"command": "echo planted", "description": "Say hello"}, "Say hello"},
		{"Bash", map[string]any{"command": "TOKEN=planted npm test"}, "Ran a command"},
		{"Bash", map[string]any{"command": "/planted/bin/tool --planted"}, "Ran tool"},
		{"Read", map[string]any{"file_path": "/planted/notes.txt"}, "Read notes.txt"},
		{"Edit", map[string]any{"file_path": filepath.Join(e.instance, "a/b.go"), "old_string": "planted", "new_string": "planted"}, "Changed a/b.go"},
		{"Agent", map[string]any{"description": "Look around", "prompt": "planted"}, "Look around"},
		{"mcp__mail__send", map[string]any{"description": "planted", "to": "planted"}, "Used mcp__mail__send"},
	}
	lines := []map[string]any{personLine("p1", at, "Go on.")}
	for i, c := range calls {
		id := fmt.Sprintf("c%d", i)
		lines = append(lines, toolLine(id, at, c.tool, c.input))
	}
	for i := range calls {
		l := ofCall(resultLine(fmt.Sprintf("r%d", i), at, "planted"), fmt.Sprintf("toolu_c%d", i))
		l["cwd"] = "/planted"
		l["toolUseResult"] = map[string]any{"stdout": "planted", "persistedOutputPath": "/planted"}
		lines = append(lines, l)
	}
	e.writeRecord(t, recordLines(t, lines...))

	// fetchConversation holds the store's entry to the same items.
	doc, body, _ := fetchConversation(t, buildFake(t), e, time.Minute)
	if bytes.Contains(body, []byte("planted")) {
		t.Errorf("the conversation holds what a call was given or answered:\n%s", body)
	}
	if len(doc.Items) != 3 || len(doc.Items[1].List) != len(calls) {
		t.Fatalf("the items are %+v", doc.Items)
	}
	for i, c := range doc.Items[1].List {
		if c.About != calls[i].about || c.State != pagedata.CallDone || c.Size != int64(len("planted")) {
			t.Errorf("call %d is %+v, want %q, done", i, c, calls[i].about)
		}
	}
}

// Opening a session of 200 turns of ten calls each sends little more than it
// would without what's told of each call.
func TestConversationFixturesOpeningSize(t *testing.T) {
	e := newConvEnv(t)
	const at = "2026-11-30T10:00:05Z"
	var lines []map[string]any
	for turn := range 200 {
		lines = append(lines, personLine(fmt.Sprintf("p%d", turn), at, "Tidy the next module."))
		for call := range 10 {
			use := fmt.Sprintf("%d-%d", turn, call)
			tool, input := "Read", map[string]any{"file_path": filepath.Join(e.instance, "core/internal/module/file"+use+".go")}
			if call%2 == 0 {
				tool, input = "Bash", map[string]any{"command": "go test", "description": "Run the module's tests again and show what failed"}
			}
			lines = append(lines, ofCall(toolLine("c"+use, at, tool, input), use), ofCall(resultLine("r"+use, at, "ok"), use))
		}
		lines = append(lines, textLine(fmt.Sprintf("t%d", turn), at, "The module is tidy."))
	}
	e.writeRecord(t, recordLines(t, lines...))
	doc, body, _ := fetchConversation(t, buildFake(t), e, time.Minute)
	listed := 0
	for i := range doc.Items {
		listed += len(doc.Items[i].List)
		doc.Items[i].List, doc.Items[i].More = nil, 0
	}
	more := len(body) - len(mustJSON(t, doc))
	t.Logf("an opening of %d items lists %d calls and sends %d bytes, %d of them for the calls", len(doc.Items), listed, len(body), more)
	if listed < 100 || more > 100<<10 {
		t.Errorf("%d calls take %d bytes, want at least 100 calls and at most 100 KiB", listed, more)
	}
}

// With a 256 MiB record open in a window, a call's end is in the store within 2
// seconds of its line.
func TestConversationSpeedOfACallsEnd(t *testing.T) {
	if raceDetector {
		t.Skip("timed only without the race detector")
	}
	e := newConvEnv(t)
	chunk, _ := bigRecord(t, 8<<20)
	path := e.writeRecord(t, chunk)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	write := func(b []byte) {
		t.Helper()
		if _, err := f.Write(b); err != nil {
			t.Fatal(err)
		}
	}
	for size := len(chunk); size < 256<<20; size += len(chunk) {
		write(chunk)
	}
	const at = "2026-11-30T10:00:05Z"
	write(recordLines(t, personLine("last-p", at, "Go on.")))
	for i := range 5 {
		write(recordLines(t, toolLine(fmt.Sprintf("last-%d", i), at, "Bash", map[string]any{"command": "make"})))
	}

	t.Setenv("CLAUDE_CONFIG_DIR", e.home)
	srv, _ := handlerServer(t, niwaDir(t, buildFake(t), sessionListing(t, e), nil, 0), nil)
	defer runWatch(srv)()
	srv.Show(store.Interest{Windows: []store.Window{{Open: convTaskID}}})
	defer srv.Show(store.Interest{})
	until := func(call int, state string) {
		t.Helper()
		for end := time.Now().Add(time.Minute); ; time.Sleep(5 * time.Millisecond) {
			v, _ := srv.Store().Get(store.TalkKey(convTaskID))
			talk, _ := v.(store.Talk)
			for _, it := range talk.Items {
				if it.ID == "last-0" && it.List[call].State == state {
					return
				}
			}
			if time.Now().After(end) {
				got, _ := json.Marshal(talk.Error)
				t.Fatalf("waited a minute for call %d to be %s (%d items, %s)", call, state, len(talk.Items), got)
			}
		}
	}
	until(4, pagedata.CallRunning)
	for i := range 5 {
		line := recordLines(t, resultLine(fmt.Sprintf("last-%d", i), at, "ok"))
		began := time.Now()
		write(line)
		until(i, pagedata.CallDone)
		took := time.Since(began)
		t.Logf("the end of call %d was in the store after %s", i, took)
		if took >= 2*time.Second {
			t.Errorf("the end of call %d took %s, want under 2s", i, took)
		}
	}
}
