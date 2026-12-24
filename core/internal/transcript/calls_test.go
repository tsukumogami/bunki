package transcript

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

func TestInputDigest(t *testing.T) {
	digest := func(s string) string { return InputDigest(json.RawMessage(s)) }
	base := digest(`{"command":"make","timeout":1}`)
	if base == "" || digest(` { "timeout": 1, "command": "make" }`) != base {
		t.Error("the keys' order or the spacing changed the digest")
	}
	for _, other := range []string{`{"command":"make","timeout":2}`, `{"command":"make"}`, `{"command":"make","timeout":"1"}`} {
		if digest(other) == base {
			t.Errorf("%s has the digest of another input", other)
		}
	}
	if digest(`{"n":9007199254740993}`) == digest(`{"n":9007199254740992}`) {
		t.Error("two long numbers have one digest")
	}
	for _, none := range []string{``, `null`, `"make"`, `[1]`, `{"a":`} {
		if d := digest(none); d != "" {
			t.Errorf("%q has the digest %s", none, d)
		}
	}
}

// readCalls reads lines as a record and returns its calls as
// "<burst> <id> <second made>-<second done>", with "?" for one it's unsure of.
func readCalls(t *testing.T, lines ...string) []string {
	t.Helper()
	r := reader{sessionID: "s", startSeen: true}
	at := int64(0)
	for _, l := range lines {
		if !r.line([]byte(l), at) {
			t.Fatalf("the reader stopped at %s", l)
		}
		at += int64(len(l)) + 1
	}
	r.closeTurn()
	var out []string
	for _, c := range r.calls {
		s := c.Burst + " " + c.ID + " " + c.At.Format("5") + "-"
		if !c.Done.IsZero() {
			s += c.Done.Format("5")
		}
		if c.Unsure {
			s += "?"
		}
		out = append(out, s)
	}
	return out
}

func recordOf(typ, id, second, content string) string {
	return `{"type":"` + typ + `","uuid":"` + id + `","sessionId":"s","timestamp":"2026-11-30T10:00:0` + second + `Z","message":{"content":` + content + `}}`
}

func TestCalls(t *testing.T) {
	use := func(id, input string) string {
		return `{"type":"tool_use","id":"` + id + `","name":"Edit","input":` + input + `}`
	}
	result := func(id string) string { return `{"type":"tool_result","tool_use_id":"` + id + `","content":"ok"}` }
	got := readCalls(t,
		recordOf("user", "p1", "0", `"Go."`),
		recordOf("assistant", "l1", "1", `[`+use("a", `{"x":1}`)+`,`+use("b", `{"x":2}`)+`]`),
		recordOf("user", "r1", "2", `[`+result("b")+`]`),
		recordOf("assistant", "l2", "3", `[{"type":"text","text":"More."}]`),
		recordOf("assistant", "l3", "4", `[`+use("c", `{"file_path":"a.go"}`)+`,`+use("n", `{"notebook_path":"a.ipynb"}`)+`,`+use("d", `{"file_path":"/ws/a.go"}`)+`,`+use("", `{"x":1}`)+`,`+use("e", `7`)+`]`),
		recordOf("user", "r2", "5", `[`+result("d")+`,`+result("nobody's")+`]`),
		// The next prompt ends what had no result, and its turn's result
		// can't end an earlier turn's call.
		recordOf("user", "p2", "6", `"Again."`),
		recordOf("assistant", "l4", "7", `[`+use("a", `{"x":1}`)+`]`),
		recordOf("user", "r3", "8", `[`+result("c")+`]`),
	)
	want := []string{
		"l1 l1 1-6", "l1 l1#1 1-2",
		"l3 l3 4-6?", "l3 l3#1 4-6?", "l3 l3#2 4-5", "l3 l3#3 4-6?", "l3 l3#4 4-6?",
		"l4 l4 7-",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("calls:\n%q\nwant:\n%q", got, want)
	}
}

// A poll that reads on from the last one has the calls a fresh read has, a
// result that came since among them, and leaves those it gave before alone.
func TestPolledCalls(t *testing.T) {
	use := func(id string) string {
		return `[{"type":"tool_use","id":"` + id + `","name":"Bash","input":{"command":"` + id + `"}}]`
	}
	result := func(id string) string {
		return `[{"type":"tool_result","tool_use_id":"` + id + `","content":"ok"}]`
	}
	line := func(typ, id, second, content string) string {
		return strings.Replace(recordOf(typ, id, second, content), `"sessionId":"s"`, `"sessionId":"`+fixtureSession+`"`, 1) + "\n"
	}
	src, task, path := setupBytes(t, []byte(line("user", "p1", "0", `"Go."`)+line("assistant", "l1", "1", use("a"))))
	polled := src
	polled.polls = newPollCache()
	from := pagedata.ConversationWindow{Mode: pagedata.WindowFrom}

	_, before := polled.ConversationWithCalls(t.Context(), task, from)
	if len(before) != 1 || !before[0].Done.IsZero() {
		t.Fatalf("calls = %+v, want one with no result", before)
	}
	for _, l := range []string{
		line("assistant", "l2", "2", use("b")),
		line("user", "r1", "3", result("a")),
		line("user", "p2", "4", `"Again."`),
		line("assistant", "l3", "5", use("c")),
	} {
		appendTo(t, path, []byte(l))
		_, got := polled.ConversationWithCalls(t.Context(), task, from)
		_, want := src.ConversationWithCalls(t.Context(), task, from)
		if len(want) == 0 || !reflect.DeepEqual(got, want) {
			t.Fatalf("after %s: calls\n got %+v\nwant %+v", l, got, want)
		}
	}
	if !before[0].Done.IsZero() {
		t.Error("a later poll changed the calls an earlier one gave")
	}
}
