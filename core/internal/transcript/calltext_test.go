package transcript

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// answerAt is a call's result with content, and with more beside it.
func answerAt(use string, at int, content, more string) string {
	return recordLine("user", "r-"+use, at, fmt.Sprintf(`[{"type":"tool_result","tool_use_id":%q,"content":%s}]`, use, content), more)
}

// placed is where a read of the whole record finds the call the harness gave the
// id use.
func placed(t *testing.T, src Source, task tasks.Task, use string) CallPlace {
	t.Helper()
	_, calls := src.ConversationWithCalls(t.Context(), task, pagedata.ConversationWindow{Mode: pagedata.WindowFrom})
	for _, p := range Places(calls) {
		if p.use == use {
			return p
		}
	}
	t.Fatalf("no place for the call %s", use)
	return CallPlace{}
}

func writes(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(strings.Join(lines, "")), 0o600); err != nil {
		t.Fatal(err)
	}
}

// capsOf has reads for a call's text stop at caps.
func capsOf(t *testing.T, caps fsread.Caps) {
	old := textCaps
	textCaps = caps
	t.Cleanup(func() { textCaps = old })
}

func parts(texts ...string) []pagedata.CallPart {
	var out []pagedata.CallPart
	for i := 0; i < len(texts); i += 2 {
		out = append(out, pagedata.CallPart{Label: texts[i], Text: texts[i+1]})
	}
	return out
}

func wantStatus(t *testing.T, doc pagedata.CallText, want string) {
	t.Helper()
	if doc.Status != want {
		t.Errorf("the status is %q, want %q", doc.Status, want)
	}
	if hasInput := want == pagedata.CallTextOK || want == pagedata.CallTextNoResult; !hasInput && doc.Input != nil || hasInput && doc.Input == nil {
		t.Errorf("with the status %q the input is %+v", doc.Status, doc.Input)
	}
	if (doc.Result != nil) != (want == pagedata.CallTextOK) {
		t.Errorf("with the status %q the result is %+v", doc.Status, doc.Result)
	}
}

func TestTheInputOfACall(t *testing.T) {
	for name, c := range map[string]struct {
		tool, input string
		want        []pagedata.CallPart
	}{
		"a command": {"Bash", `{"command":"go test ./...\necho \"é\"","description":"Test it","timeout":60000}`,
			parts("command", "go test ./...\necho \"é\"", "description", "Test it", "timeout", "60000")},
		"a read": {"Read", `{"file_path":"/ws/a.go","offset":10,"limit":20}`,
			parts("file", "/ws/a.go", "offset", "10", "limit", "20")},
		"a change": {"Edit", `{"file_path":"/ws/a.go","old_string":"a\n","new_string":""}`,
			parts("file", "/ws/a.go", "removed", "a\n", "added", "")},
		"a change of two edits": {"MultiEdit", `{"file_path":"/ws/a.go","edits":[{"old_string":"a","new_string":"b"},{"old_string":"c","new_string":"d","replace_all":true}]}`,
			parts("file", "/ws/a.go", "removed", "a", "added", "b", "removed", "c", "added", "d", "replace_all", "true")},
		"edits with the new text first": {"MultiEdit", `{"file_path":"/ws/a.go","edits":[{"new_string":"b","old_string":"a"},{"new_string":"d","old_string":"c"}]}`,
			parts("file", "/ws/a.go", "removed", "a", "added", "b", "removed", "c", "added", "d")},
		"an edit with a field between its texts": {"Edit", `{"new_string":"b","replace_all":true,"old_string":"a"}`,
			parts("removed", "a", "replace_all", "true", "added", "b")},
		"the same fields of another tool": {"mcp__text__swap", `{"new_string":"b","old_string":"a"}`, parts("new_string", "b", "old_string", "a")},
		"edits with one text each": {"MultiEdit", `{"file_path":"/ws/a.go","edits":[{"new_string":"b"},{"old_string":"c"}]}`,
			parts("file", "/ws/a.go", "added", "b", "removed", "c")},
		"edits that aren't objects": {"MultiEdit", `{"edits":["a",{"old_string":"c"}]}`,
			parts("edits", "a", "removed", "c")},
		"a list of edits in an edit": {"MultiEdit", `{"edits":[{"old_string":"a","edits":[{"old_string":"b"}]}]}`,
			parts("removed", "a", "edits", `[{"old_string":"b"}]`)},
		"a write":     {"Write", `{"file_path":"/ws/a.go","content":"package a\n"}`, parts("file", "/ws/a.go", "added", "package a\n")},
		"a notebook":  {"NotebookEdit", `{"notebook_path":"/ws/a.ipynb","new_source":"1"}`, parts("file", "/ws/a.ipynb", "added", "1")},
		"an agent":    {"Agent", `{"description":"Look","prompt":"Look around."}`, parts("description", "Look", "prompt", "Look around.")},
		"another":     {"mcp__mail__send", `{"to":["a","b"],"old_string":"x","urgent":null}`, parts("to", `["a","b"]`, "old_string", "x", "urgent", "null")},
		"no fields":   {"TodoRead", `{}`, []pagedata.CallPart{}},
		"no object":   {"Odd", `"text"`, parts("input", "text")},
		"no input":    {"Odd", `null`, parts("input", "null")},
		"a long name": {"Odd", `{"` + strings.Repeat("é", 101) + `":"x"}`, parts(strings.Repeat("é", 99)+"…", "x")},
	} {
		t.Run(name, func(t *testing.T) {
			src, task, _ := setupLines(t, promptAt("p1", 0), callAt("a", c.tool, 1, c.input), resultAt("a", 2, false, ""))
			p := placed(t, src, task, "a")
			doc, _ := src.CallText(t.Context(), task, p)
			wantStatus(t, doc, pagedata.CallTextOK)
			if !reflect.DeepEqual(doc.Input.Parts, c.want) {
				t.Errorf("the input is %+v, want %+v", doc.Input.Parts, c.want)
			}
			if doc.Schema != pagedata.CallTextSchema || doc.Session != task.Entry.ID || doc.Call != p.ID {
				t.Errorf("the document is of %q, %q and %q", doc.Schema, doc.Session, doc.Call)
			}
		})
	}
}

func TestTheResultOfACall(t *testing.T) {
	for name, c := range map[string]struct {
		content string
		want    pagedata.CallResult
	}{
		"text":           {`"ok\n"`, pagedata.CallResult{Head: "ok\n"}},
		"no text":        {`""`, pagedata.CallResult{}},
		"no content":     {`null`, pagedata.CallResult{}},
		"text in blocks": {`[{"type":"text","text":"a"},{"type":"text","text":"b\n"},{"type":"text","text":"c"}]`, pagedata.CallResult{Head: "a\nb\nc"}},
		"an image":       {`[{"type":"text","text":"a"},{"type":"image","source":{"type":"base64","data":"planted"}}]`, pagedata.CallResult{Head: "a", Images: 1}},
		"another block":  {`[{"type":"tool_reference","tool_name":"planted"},{"type":"image"}]`, pagedata.CallResult{Images: 1, Others: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			src, task, _ := setupLines(t, promptAt("p1", 0), callAt("a", "Bash", 1, bash), answerAt("a", 2, c.content, ""))
			doc, _ := src.CallText(t.Context(), task, placed(t, src, task, "a"))
			wantStatus(t, doc, pagedata.CallTextOK)
			if !reflect.DeepEqual(*doc.Result, c.want) {
				t.Errorf("the result is %+v, want %+v", *doc.Result, c.want)
			}
		})
	}
}

func TestACallWithNoResultYet(t *testing.T) {
	src, task, path := setupLines(t, promptAt("p1", 0), callAt("a", "Bash", 1, bash), callAt("b", "Bash", 2, bash), resultAt("b", 3, false, ""))
	p := placed(t, src, task, "a")
	doc, _ := src.CallText(t.Context(), task, p)
	wantStatus(t, doc, pagedata.CallTextNoResult)

	// Its result comes in, and is found from the call's line on.
	record, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	writes(t, path, string(record), answerAt("a", 4, `"late"`, ""))
	doc, found := src.CallText(t.Context(), task, p)
	wantStatus(t, doc, pagedata.CallTextOK)
	if doc.Result.Head != "late" || found.result != int64(len(record)) || found.call != p.call {
		t.Errorf("the result is %+v at %+v", doc.Result, found)
	}
	if again, _ := src.CallText(t.Context(), task, found); !reflect.DeepEqual(again, doc) {
		t.Errorf("at its place, the text is %+v, want %+v", again, doc)
	}
}

// One of several calls and results of a line, and a call with no id.
func TestACallAmongOthers(t *testing.T) {
	src, task, _ := setupLines(t, promptAt("p1", 0),
		recordLine("assistant", "l1", 1, `[{"type":"tool_use","name":"Bash","input":{"command":"none"}},{"type":"tool_use","id":"a","name":"Bash","input":{"command":"one"}},{"type":"tool_use","id":"b","name":"Bash","input":{"command":"two"}}]`, ""),
		recordLine("user", "r1", 2, `[{"type":"tool_result","tool_use_id":"a","content":"1"},{"type":"tool_result","tool_use_id":"b","content":"2"}]`, ""))
	for use, want := range map[string]string{"a": "one 1", "b": "two 2"} {
		doc, _ := src.CallText(t.Context(), task, placed(t, src, task, use))
		wantStatus(t, doc, pagedata.CallTextOK)
		if got := doc.Input.Parts[0].Text + " " + doc.Result.Head; got != want {
			t.Errorf("the call %s is told as %q, want %q", use, got, want)
		}
	}
	doc, _ := src.CallText(t.Context(), task, placed(t, src, task, ""))
	wantStatus(t, doc, pagedata.CallTextNoResult)
	if doc.Input.Parts[0].Text != "none" {
		t.Errorf("the call with no id is told as %+v", doc.Input.Parts)
	}

	// With no id on its line either, another call at its place can't be told from it.
	src, task, path := setupLines(t, promptAt("p1", 0), recordLine("assistant", "", 1, `[{"type":"tool_use","name":"Bash","input":{"command":"one"}}]`, ""))
	p := placed(t, src, task, "")
	writes(t, path, promptAt("p1", 0), recordLine("assistant", "", 1, `[{"type":"tool_use","name":"Bash","input":{"command":"two"}}]`, ""))
	doc, _ = src.CallText(t.Context(), task, p)
	wantStatus(t, doc, pagedata.CallTextNotInRecord)
}

// 256 KiB are given whole, and of more the two ends, with no character cut.
func TestALongText(t *testing.T) {
	kib := func(n int) string { return strings.Repeat("0123456789abcde\n", n*64) }
	two := "x" + strings.Repeat("é", 1<<20) + "y"
	for name, text := range map[string]string{
		"256 KiB":                   kib(256),
		"one byte more":             kib(256) + "x",
		"2 MiB":                     kib(2048),
		"2 MiB of long characters":  two,
		"2 MiB of longer ones":      strings.Repeat("日", 700000),
		"2 MiB of the longest ones": "xy" + strings.Repeat("😀", 1<<19),
	} {
		t.Run(name, func(t *testing.T) {
			src, task, _ := setupLines(t, promptAt("p1", 0),
				callAt("a", "Bash", 1, `{"command":`+strconv.Quote(text)+`}`), answerAt("a", 2, strconv.Quote(text), ""))
			doc, _ := src.CallText(t.Context(), task, placed(t, src, task, "a"))
			wantStatus(t, doc, pagedata.CallTextOK)
			if len(doc.Input.Parts) != 1 {
				t.Fatalf("the input has %d parts, want one", len(doc.Input.Parts))
			}
			in, out := doc.Input.Parts[0], doc.Result
			for side, got := range map[string]struct {
				head, tail string
				leftOut    int64
			}{"input": {in.Text, in.Tail, in.LeftOut}, "result": {out.Head, out.Tail, out.LeftOut}} {
				if len(text) <= 256<<10 {
					if got.head != text || got.tail != "" || got.leftOut != 0 {
						t.Errorf("the %s isn't whole: %d and %d bytes, %d left out", side, len(got.head), len(got.tail), got.leftOut)
					}
					continue
				}
				if !strings.HasPrefix(text, got.head) || !strings.HasSuffix(text, got.tail) || !utf8.ValidString(got.head) || !utf8.ValidString(got.tail) {
					t.Errorf("the %s isn't the two ends in whole characters", side)
				}
				for end, n := range map[string]int{"start": len(got.head), "end": len(got.tail)} {
					if n > 128<<10 || n <= 128<<10-utf8.UTFMax {
						t.Errorf("the %s has %d bytes of the %s", side, n, end)
					}
				}
				if int(got.leftOut)+len(got.head)+len(got.tail) != len(text) {
					t.Errorf("the %s has %d bytes left out", side, got.leftOut)
				}
			}
		})
	}
}

// The parts of an input share what's given of it.
func TestALongInputOfSeveralParts(t *testing.T) {
	k := 1 << 10
	of := func(sizes ...int) (out []pagedata.CallPart) {
		for _, n := range sizes {
			out = append(out, pagedata.CallPart{Text: strings.Repeat("x", n)})
		}
		return out
	}
	for name, c := range map[string]struct {
		parts []pagedata.CallPart
		want  []string // each part's Text, Tail and LeftOut, in bytes
	}{
		"in all short enough":   {of(100*k, 0, 156*k), []string{"102400 0 0", "0 0 0", "159744 0 0"}},
		"a part with both ends": {of(10*k, 300*k, 10*k), []string{"10240 0 0", "120832 120832 65536", "10240 0 0"}},
		"parts between":         {of(200*k, 50*k, 0, 60*k, 200*k), []string{"131072 0 124928", "0 0 61440", "0 131072 73728"}},
		"a cut between parts":   {of(128*k, 5, 128*k), []string{"131072 0 5", "131072 0 0"}},
	} {
		var got []string
		for _, p := range cutParts(c.parts) {
			got = append(got, fmt.Sprintf("%d %d %d", len(p.Text), len(p.Tail), p.LeftOut))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: the parts are %q, want %q", name, got, c.want)
		}
	}

	// An input of too many parts is given as it is, so none goes missing unseen.
	for _, edits := range []int{(maxParts - 1) / 2, maxParts/2 + 1} {
		input := `{"file_path":"/f","edits":[` + strings.Repeat(`{"old_string":"","new_string":"b"},`, edits-1) + `{"old_string":"","new_string":"b"}]}`
		got := cutParts(partsOf("MultiEdit", json.RawMessage(input)))
		if whole := len(got) == 1 && got[0] == (pagedata.CallPart{Label: "input", Text: input}); whole != (2*edits+1 > maxParts) || !whole && len(got) != 2*edits+1 {
			t.Errorf("%d edits are given in %d parts, the first one %.80q", edits, len(got), got[0].Text)
		}
	}
	// And none of it is taken apart past that.
	allocs := func(input string) float64 {
		return testing.AllocsPerRun(1, func() { partsOf("MultiEdit", json.RawMessage(input)) })
	}
	for name, of := range map[string]func(n int) string{
		"edits":  func(n int) string { return `{"edits":[` + strings.Repeat(`0,`, n) + `0]}` },
		"fields": func(n int) string { return `{` + strings.Repeat(`"a":0,`, n) + `"a":0}` },
	} {
		if few, many := allocs(of(2*maxParts)), allocs(of(20*maxParts)); many > 1.5*few {
			t.Errorf("ten times the %s take %.0f allocations, not %.0f", name, many, few)
		}
	}
}

// What's told once the record has changed since the call's place was noted is never
// another call's.
func TestARecordThatChanged(t *testing.T) {
	before := []string{promptAt("p1", 0), callAt("a", "Bash", 1, `{"command":"mine"}`), answerAt("a", 2, `"my result"`, ""), textAt("t1", 3)}
	other := []string{promptAt("p1", 0), callAt("z", "Bash", 1, `{"command":"else"}`), answerAt("z", 2, `"no result"`, ""), textAt("t1", 3)}
	for name, c := range map[string]struct {
		after []string
		want  string
	}{
		"another call at its place":             {other, pagedata.CallTextNotInRecord},
		"a record cut short before the call":    {before[:1], pagedata.CallTextNotInRecord},
		"a record cut short inside its line":    {[]string{before[0], before[1][:40]}, pagedata.CallTextNotInRecord},
		"an empty record":                       {nil, pagedata.CallTextNotInRecord},
		"a record cut short after the call":     {before[:2], pagedata.CallTextNoResult},
		"the call further on":                   {append(slices.Clone(other), before...), pagedata.CallTextOK},
		"the call further on, in a line's part": {append([]string{textAt("t0", 0)}, before...), pagedata.CallTextOK},
		"another result at the result's place":  {[]string{before[0], before[1], answerAt("z", 2, `"no result"`, ""), before[2]}, pagedata.CallTextOK},
		"the call in a line that isn't told": {[]string{before[0],
			strings.Replace(before[1], `"type":"assistant"`, `"type":"assistant","isSidechain":true`, 1), before[2]}, pagedata.CallTextNotInRecord},
	} {
		t.Run(name, func(t *testing.T) {
			src, task, path := setupLines(t, before...)
			p := placed(t, src, task, "a")
			writes(t, path, c.after...)
			doc, found := src.CallText(t.Context(), task, p)
			wantStatus(t, doc, c.want)
			if raw, _ := json.Marshal(doc); strings.Contains(string(raw), "else") || strings.Contains(string(raw), "no result") {
				t.Errorf("another call's words are in %s", raw)
			}
			if c.want == pagedata.CallTextOK {
				if doc.Input.Parts[0].Text != "mine" || doc.Result.Head != "my result" {
					t.Errorf("the text is %+v and %+v", doc.Input, doc.Result)
				}
				if again, same := src.CallText(t.Context(), task, found); !reflect.DeepEqual(again, doc) || same != found {
					t.Errorf("at the place found, the text is %+v", again)
				}
			}
		})
	}

	src, task, path := setupLines(t, before...)
	p := placed(t, src, task, "a")
	if doc, _ := src.CallText(t.Context(), task, CallPlace{}); doc.Status != pagedata.CallTextNotInRecord {
		t.Errorf("a call that isn't known of is %q", doc.Status)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	for _, p := range []CallPlace{p, {}} {
		doc, _ := src.CallText(t.Context(), task, p)
		wantStatus(t, doc, pagedata.CallTextRecordGone)
	}
}

// No result can name a call without an id, so nothing after its line is read for one.
func TestACallWithNoIDEndsTheRead(t *testing.T) {
	call := recordLine("assistant", "l1", 1, `[{"type":"tool_use","name":"Bash","input":{"command":"none"}}]`, "")
	src, task, path := setupLines(t, promptAt("p1", 0), call)
	p := placed(t, src, task, "")
	capsOf(t, fsread.Caps{MaxBytes: 2000, MaxLine: 1000})
	for name, before := range map[string]string{"at its place": promptAt("p1", 0), "at another place": textAt("t", 1)} {
		writes(t, path, before, call, strings.Repeat(textAt("t", 1), 20))
		if doc, _ := src.CallText(t.Context(), task, p); doc.Status != pagedata.CallTextNoResult {
			t.Errorf("%s, the status is %q, want %q", name, doc.Status, pagedata.CallTextNoResult)
		}
	}
}

// A search that couldn't reach far enough to tell says so, and so does one that
// passed a line too long to read where the result could be.
func TestASearchThatStops(t *testing.T) {
	filler := strings.Repeat(textAt("t", 1), 20)
	call, result := callAt("a", "Bash", 1, bash), resultAt("a", 2, false, "")
	long := textAt("t", 1)[:20] + strings.Repeat("x", 5000) + "\n"
	for name, c := range map[string]struct {
		caps  fsread.Caps
		after []string
		want  string
	}{
		"the call past the limit":            {fsread.Caps{MaxBytes: 2000, MaxLine: 1000}, []string{filler, call, result}, pagedata.CallTextUnreadable},
		"all within the limit":               {fsread.Caps{MaxBytes: 20000, MaxLine: 1000}, []string{filler, call, result}, pagedata.CallTextOK},
		"a long line before the call":        {fsread.Caps{MaxBytes: 20000, MaxLine: 1000}, []string{long, call, result}, pagedata.CallTextOK},
		"a long line in place of the result": {fsread.Caps{MaxBytes: 20000, MaxLine: 1000}, []string{filler, call, long}, pagedata.CallTextUnreadable},
		"a long line and the result":         {fsread.Caps{MaxBytes: 20000, MaxLine: 1000}, []string{filler, call, long, result}, pagedata.CallTextOK},
	} {
		t.Run(name, func(t *testing.T) {
			src, task, path := setupLines(t, promptAt("p1", 0), call, result)
			p := placed(t, src, task, "a")
			writes(t, path, c.after...)
			capsOf(t, c.caps)
			if doc, _ := src.CallText(t.Context(), task, p); doc.Status != c.want {
				t.Errorf("the status is %q, want %q", doc.Status, c.want)
			}
		})
	}
}

// ends is a context that has ended by the nth time it's asked.
type ends struct {
	context.Context
	n, asked int
}

func (e *ends) Err() error {
	if e.asked++; e.asked >= e.n {
		return context.Canceled
	}
	return nil
}

func TestADroppedRequestStopsTheRead(t *testing.T) {
	src, task, path := setupLines(t, promptAt("p1", 0), callAt("a", "Bash", 1, bash))
	p := placed(t, src, task, "a")
	writes(t, path, strings.Repeat(textAt("t", 1), 1000), callAt("a", "Bash", 1, bash))
	ctx := &ends{Context: t.Context(), n: 5}
	doc, _ := src.CallText(ctx, task, p)
	wantStatus(t, doc, pagedata.CallTextUnreadable)
	if ctx.asked > 10 {
		t.Errorf("the read went on for %d lines", ctx.asked-ctx.n)
	}
}

// A result the harness kept in a file of its own is read from it, when the file is
// what the harness wrote, in the session's own folder.
func TestAResultInAFileOfItsOwn(t *testing.T) {
	const name = "b1.txt"
	whole := strings.Repeat("a line of it\n", 30000)
	type kept struct {
		t    *testing.T
		dir  string // where the harness keeps the session's results
		name string // what the harness calls the file
		size int
	}
	write := func(k *kept, path, text string) {
		k.t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			k.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			k.t.Fatal(err)
		}
	}
	link := func(k *kept, to, at string) {
		k.t.Helper()
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			k.t.Fatal(err)
		}
		if err := os.Symlink(to, at); err != nil {
			k.t.Fatal(err)
		}
	}
	for title, c := range map[string]struct {
		set  func(*kept)
		read bool
	}{
		"as it was written": {func(k *kept) { write(k, filepath.Join(k.dir, name), whole) }, true},
		"named in a folder elsewhere": {func(k *kept) {
			write(k, filepath.Join(k.dir, name), whole)
			k.name = "/planted/../" + name
		}, true},
		"removed": {func(*kept) {}, false},
		"of a size no file has": {func(k *kept) {
			write(k, filepath.Join(k.dir, name), whole)
			k.size = anySize
		}, false},
		"of another size": {func(k *kept) { write(k, filepath.Join(k.dir, name), whole+"x") }, false},
		"a link": {func(k *kept) {
			write(k, filepath.Join(k.dir, "..", name), whole)
			link(k, filepath.Join(k.dir, "..", name), filepath.Join(k.dir, name))
		}, false},
		"in a linked folder": {func(k *kept) {
			write(k, filepath.Join(filepath.Dir(k.dir), "real", name), whole)
			link(k, filepath.Join(filepath.Dir(k.dir), "real"), k.dir)
		}, false},
		"in a session's folder that's a link": {func(k *kept) {
			real := filepath.Join(k.t.TempDir(), "session")
			write(k, filepath.Join(real, keptResults, name), whole)
			link(k, real, filepath.Dir(k.dir))
		}, false},
		"only outside the session's folder": {func(k *kept) {
			k.name = filepath.Join(k.t.TempDir(), name)
			write(k, k.name, whole)
		}, false},
		"named by its folder": {func(k *kept) {
			write(k, filepath.Join(k.dir, name), whole)
			k.name = k.dir + "/"
		}, false},
		"named as the folder above": {func(k *kept) {
			write(k, filepath.Join(k.dir, name), whole)
			k.name = k.dir + "/.."
		}, false},
		"a folder": {func(k *kept) { write(k, filepath.Join(k.dir, name, "x"), whole) }, false},
	} {
		t.Run(title, func(t *testing.T) {
			src, task, path := setupLines(t)
			real, err := fsread.Resolve(path)
			if err != nil {
				t.Fatal(err)
			}
			k := &kept{t: t, dir: filepath.Join(strings.TrimSuffix(real, ".jsonl"), keptResults), size: len(whole)}
			k.name = filepath.Join(k.dir, name)
			c.set(k)
			// The result's text names a file that isn't to be read.
			secret := filepath.Join(t.TempDir(), "secret")
			write(k, secret, "planted")
			head := "Saved to " + secret
			writes(t, path, promptAt("p1", 0), callAt("a", "Bash", 1, bash), answerAt("a", 2, strconv.Quote(head),
				fmt.Sprintf(`,"toolUseResult":{"stdout":"x","persistedOutputPath":%q,"persistedOutputSize":%d}`, k.name, k.size)))
			doc, _ := src.CallText(t.Context(), task, placed(t, src, task, "a"))
			wantStatus(t, doc, pagedata.CallTextOK)
			want := pagedata.CallResult{Head: head, RestGone: true}
			if c.read {
				want = pagedata.CallResult{Head: whole[:halfText], Tail: whole[len(whole)-halfText:], LeftOut: int64(len(whole) - 2*halfText)}
			}
			if !reflect.DeepEqual(*doc.Result, want) {
				t.Errorf("the result starts %.80q and ends %.20q, with %d left out and its rest gone %v", doc.Result.Head, doc.Result.Tail, doc.Result.LeftOut, doc.Result.RestGone)
			}
		})
	}
}

// What the harness kept without saying where is in a file named after the call.
func TestAResultInAFileNamedAfterItsCall(t *testing.T) {
	const whole = "all of the result"
	marked := keptMark + "\nFull output saved to: /planted/b2.txt"
	for name, c := range map[string]struct {
		use, text string
		set       func(t *testing.T, dir string)
		want      pagedata.CallResult
	}{
		"as it was written": {"toolu_01-a", marked, func(t *testing.T, dir string) {
			writes(t, filepath.Join(dir, "toolu_01-a.txt"), whole)
		}, pagedata.CallResult{Head: whole}},
		"not marked": {"toolu_01-a", "Saved.", func(t *testing.T, dir string) {
			writes(t, filepath.Join(dir, "toolu_01-a.txt"), whole)
		}, pagedata.CallResult{Head: "Saved."}},
		"gone, with another's there": {"toolu_01-a", marked, func(t *testing.T, dir string) {
			writes(t, filepath.Join(dir, "b2.txt"), "planted")
		}, pagedata.CallResult{Head: marked, RestGone: true}},
		"a link": {"toolu_01-a", marked, func(t *testing.T, dir string) {
			writes(t, filepath.Join(dir, "b2.txt"), "planted")
			if err := os.Symlink(filepath.Join(dir, "b2.txt"), filepath.Join(dir, "toolu_01-a.txt")); err != nil {
				t.Fatal(err)
			}
		}, pagedata.CallResult{Head: marked, RestGone: true}},
		"a folder": {"toolu_01-a", marked, func(t *testing.T, dir string) {
			if err := os.Mkdir(filepath.Join(dir, "toolu_01-a.txt"), 0o700); err != nil {
				t.Fatal(err)
			}
		}, pagedata.CallResult{Head: marked, RestGone: true}},
		"of an id that climbs": {"../up", marked, func(t *testing.T, dir string) {
			writes(t, filepath.Join(filepath.Dir(dir), "up.txt"), "planted")
		}, pagedata.CallResult{Head: marked, RestGone: true}},
	} {
		t.Run(name, func(t *testing.T) {
			src, task, path := setupLines(t)
			real, err := fsread.Resolve(path)
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(strings.TrimSuffix(real, ".jsonl"), keptResults)
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			c.set(t, dir)
			writes(t, path, promptAt("p1", 0), callAt(c.use, "Grep", 1, `{"pattern":"x"}`), answerAt(c.use, 2, strconv.Quote(c.text), `,"toolUseResult":{"mode":"content"}`))
			doc, _ := src.CallText(t.Context(), task, placed(t, src, task, c.use))
			wantStatus(t, doc, pagedata.CallTextOK)
			if *doc.Result != c.want {
				t.Errorf("the result is %+v, want %+v", *doc.Result, c.want)
			}
		})
	}
}

// No file is read for what a result's text says of one, though it's the file of another
// call of the session.
func TestAResultThatNamesAnotherCallsFile(t *testing.T) {
	src, task, path := setupLines(t)
	other := filepath.Join(strings.TrimSuffix(path, ".jsonl"), keptResults, "b2.txt")
	if err := os.MkdirAll(filepath.Dir(other), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("planted"), 0o600); err != nil {
		t.Fatal(err)
	}
	fields := fmt.Sprintf(`,"toolUseResult":{"persistedOutputPath":%q,"persistedOutputSize":7}`, other)
	for name, c := range map[string]struct {
		text, beside string
		several      bool // the line has another result
		gone         bool
	}{
		"as a command printed it":     {"Saved to " + other, "", false, false},
		"with a command's own output": {other, `,"toolUseResult":{"stdout":"` + other + `"}`, false, false},
		"as the harness says it":      {keptMark + "\nFull output saved to: " + other, "", false, true},
		"on a line of two results":    {keptMark + "\nFull output saved to: " + other, fields, true, true},
	} {
		t.Run(name, func(t *testing.T) {
			answer := answerAt("a", 2, strconv.Quote(c.text), c.beside)
			if c.several {
				one := answerAt("b", 2, `"of b"`, "")
				one = one[strings.Index(one, `{"type":"tool_result"`):]
				answer = strings.Replace(answer, `{"type":"tool_result"`, one[:strings.Index(one, "}")+1]+`,{"type":"tool_result"`, 1)
			}
			writes(t, path, promptAt("p1", 0), callAt("a", "Bash", 1, bash), answer)
			doc, _ := src.CallText(t.Context(), task, placed(t, src, task, "a"))
			wantStatus(t, doc, pagedata.CallTextOK)
			if want := (pagedata.CallResult{Head: c.text, RestGone: c.gone}); *doc.Result != want {
				t.Errorf("the result is %+v, want %+v", *doc.Result, want)
			}
		})
	}
}

// Neither cut of a file the harness kept falls inside a character.
func TestTheCutsOfAKeptFile(t *testing.T) {
	src, task, path := setupLines(t)
	whole := "x" + strings.Repeat("\u20ac", halfText) // three bytes each
	kept := filepath.Join(strings.TrimSuffix(path, ".jsonl"), keptResults, "b1.txt")
	if err := os.MkdirAll(filepath.Dir(kept), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kept, []byte(whole), 0o600); err != nil {
		t.Fatal(err)
	}
	writes(t, path, promptAt("p1", 0), callAt("a", "Bash", 1, bash), answerAt("a", 2, `"x"`,
		fmt.Sprintf(`,"toolUseResult":{"persistedOutputPath":%q,"persistedOutputSize":%d}`, kept, len(whole))))
	doc, _ := src.CallText(t.Context(), task, placed(t, src, task, "a"))
	wantStatus(t, doc, pagedata.CallTextOK)
	r := *doc.Result
	if !strings.HasPrefix(whole, r.Head) || !strings.HasSuffix(whole, r.Tail) || r.LeftOut != int64(len(whole)-len(r.Head)-len(r.Tail)) || r.RestGone {
		t.Errorf("the result has %d and %d bytes with %d left out", len(r.Head), len(r.Tail), r.LeftOut)
	}
	for _, end := range []string{r.Head, r.Tail} {
		if !utf8.ValidString(end) || len(end) <= halfText-utf8.UTFMax || len(end) == halfText {
			t.Errorf("an end of %d bytes was cut inside a character, or not at all", len(end))
		}
	}
}

// A call that isn't known of has no record read for it.
func TestAnUnknownCallReadsNothing(t *testing.T) {
	src, task, path := setupLines(t, promptAt("p1", 0), callAt("a", "Bash", 1, bash))
	p := placed(t, src, task, "a")
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	doc, _ := src.CallText(t.Context(), task, p)
	wantStatus(t, doc, pagedata.CallTextUnreadable)
	doc, _ = src.CallText(t.Context(), task, CallPlace{})
	wantStatus(t, doc, pagedata.CallTextNotInRecord)
}

// moveAndLink moves what's at from to to, and leaves a link to it in its place.
func moveAndLink(t *testing.T, from, to string) {
	t.Helper()
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(to, from); err != nil {
		t.Fatal(err)
	}
}

// linkedPlaces put links where the user can choose the place: at the harness's home,
// and at its folder of all records.
var linkedPlaces = map[string]func(t *testing.T, home string){
	"the home":                  func(t *testing.T, home string) { moveAndLink(t, home, filepath.Join(t.TempDir(), "home")) },
	"the folder of all records": linkProjects,
	"both": func(t *testing.T, home string) {
		linkProjects(t, home)
		moveAndLink(t, home, filepath.Join(t.TempDir(), "home"))
	},
	"the folder of all records, to one beside it": func(t *testing.T, home string) {
		moveAndLink(t, filepath.Join(home, "projects"), filepath.Join(home, "real"))
	},
	"the folder of all records, through another link": func(t *testing.T, home string) {
		linkProjects(t, home)
		moveAndLink(t, filepath.Join(home, "projects"), filepath.Join(home, "between"))
	},
}

// linkProjects has the harness's folder of all records somewhere else, behind a link.
func linkProjects(t *testing.T, home string) {
	t.Helper()
	moveAndLink(t, filepath.Join(home, "projects"), filepath.Join(t.TempDir(), "projects"))
}

// The harness's home can be a link, and so can its folder of all records: that's
// where the user has them. A call of the session's own gives its text there, and one
// of an agent's, each with a result in a file of its own too.
func TestACallWhereTheUserLinkedTheFolder(t *testing.T) {
	const whole = "all of the result"
	for name, place := range linkedPlaces {
		t.Run(name, func(t *testing.T) {
			h := newAgentsHome(t)
			own := filepath.Dir(h.dir)
			if err := os.Mkdir(filepath.Join(own, keptResults), 0o700); err != nil {
				t.Fatal(err)
			}
			writes(t, filepath.Join(own, keptResults, "b1.txt"), whole)
			kept := map[string]any{"persistedOutputPath": filepath.Join(own, keptResults, "b1.txt"), "persistedOutputSize": len(whole)}
			writes(t, h.record, promptAt("p1", 0), callAt("a", "Bash", 1, bash), resultAt("a", 2, false, ""), callAt("b", "Bash", 3, bash),
				answerAt("b", 4, `"output"`, fmt.Sprintf(`,"toolUseResult":{"persistedOutputPath":%q,"persistedOutputSize":%d}`, kept["persistedOutputPath"], len(whole))))
			h.add(h.agentPath("one"), asked("one", 0, "human", "Look.", ""), ran("one", 1, "a"), got("one", 2, "a", nil), ran("one", 3, "b"), got("one", 4, "b", kept))
			place(t, h.r.src.Home)

			for _, use := range []string{"a", "b"} {
				doc, _ := h.r.src.CallText(t.Context(), h.task, placed(t, h.r.src, h.task, use))
				for who, doc := range map[string]pagedata.CallText{"the session": doc, "its agent": h.callText("one", h.agentPlace("one", use))} {
					wantStatus(t, doc, pagedata.CallTextOK)
					if use == "b" && !reflect.DeepEqual(*doc.Result, pagedata.CallResult{Head: whole}) {
						t.Errorf("the kept result of %s is %+v", who, *doc.Result)
					}
				}
			}

			// No link in the session's own folder is followed there either.
			moveAndLink(t, filepath.Join(own, keptResults), filepath.Join(own, "real"))
			doc, _ := h.r.src.CallText(t.Context(), h.task, placed(t, h.r.src, h.task, "b"))
			for who, doc := range map[string]pagedata.CallText{"the session": doc, "its agent": h.callText("one", h.agentPlace("one", "b"))} {
				if !doc.Result.RestGone || doc.Result.Head != "output" {
					t.Errorf("with the folder of kept results a link, the result of %s is %+v", who, *doc.Result)
				}
			}
		})
	}
}

// Links below the folder of all records and ".." on the way to the record are never
// followed, wherever that folder is.
func TestACallOfARecordThatCantBeRead(t *testing.T) {
	record := []string{promptAt("p1", 0), callAt("a", "Bash", 1, bash), resultAt("a", 2, false, "")}
	for name, plant := range map[string]func(t *testing.T, src *Source, task *tasks.Task, path string){
		"the record a link": func(t *testing.T, _ *Source, _ *tasks.Task, path string) {
			if err := os.Rename(path, path+".real"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(path+".real", path); err != nil {
				t.Fatal(err)
			}
		},
		"its folder a link": func(t *testing.T, _ *Source, _ *tasks.Task, path string) {
			real := filepath.Join(t.TempDir(), "real")
			if err := os.Rename(filepath.Dir(path), real); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(real, filepath.Dir(path)); err != nil {
				t.Fatal(err)
			}
		},
		"its folder a link to one beside it": func(t *testing.T, _ *Source, _ *tasks.Task, path string) {
			moveAndLink(t, filepath.Dir(path), filepath.Dir(path)+"-real")
		},
		"a .. in the session's folder": func(_ *testing.T, _ *Source, task *tasks.Task, _ string) {
			task.Session.InstancePath += "/x/.."
		},
		"a .. in the home": func(_ *testing.T, src *Source, _ *tasks.Task, _ string) { src.Home += "/x/.." },
		"no home":          func(_ *testing.T, src *Source, _ *tasks.Task, _ string) { src.HomeErr = os.ErrNotExist },
		"the record a folder": func(t *testing.T, _ *Source, _ *tasks.Task, path string) {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
		},
	} {
		for _, elsewhere := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, all records behind a link %v", name, elsewhere), func(t *testing.T) {
				src, task, path := setupLines(t, record...)
				if elsewhere {
					linkProjects(t, src.Home)
				}
				p := placed(t, src, task, "a")
				plant(t, &src, &task, path)
				doc, _ := src.CallText(t.Context(), task, p)
				wantStatus(t, doc, pagedata.CallTextUnreadable)
			})
		}
	}
}

// agentPlace is where a read of agent id's whole conversation finds the call the
// harness gave the id use.
func (h *agentsHome) agentPlace(id, use string) CallPlace {
	h.t.Helper()
	_, places, ok := h.r.Conversation(h.task, id, pagedata.ConversationWindow{Mode: pagedata.WindowFrom, Limit: pagedata.MaxWindow})
	for _, p := range places {
		if ok && p.use == use {
			return p
		}
	}
	h.t.Fatalf("no place for the call %s of agent %s", use, id)
	return CallPlace{}
}

func (h *agentsHome) callText(id string, p CallPlace) pagedata.CallText {
	h.t.Helper()
	doc, _, ok := h.r.CallText(h.t.Context(), h.task, id, p)
	if !ok {
		h.t.Fatalf("the session has no agent %q", id)
	}
	return doc
}

func TestTheTextOfAnAgentsCall(t *testing.T) {
	h := newAgentsHome(t)
	// The same harness ids are in the session's record and another agent's.
	h.add(h.record, sessionLine("assistant", 1, ran("x", 1, "early")), sessionLine("user", 2, got("x", 2, "early", nil)))
	h.add(h.agentPath("two"), ran("two", 1, "early"), got("two", 2, "early", nil))
	h.add(h.agentPath("one"), asked("one", 0, "human", "Look.", ""), ran("one", 1, "early"), got("one", 2, "early", nil))
	for i := range 60 {
		h.add(h.agentPath("one"), said("one", float64(3+i), "Still looking."))
	}
	h.add(h.agentPath("one"), ran("one", 70, "late"), got("one", 71, "late", nil), ran("one", 72, "still"))

	for use, want := range map[string]string{"early": pagedata.CallTextOK, "late": pagedata.CallTextOK, "still": pagedata.CallTextNoResult} {
		doc := h.callText("one", h.agentPlace("one", use))
		wantStatus(t, doc, want)
		if doc.Agent != "one" || doc.Session != h.task.Entry.ID || doc.Input.Parts[0].Text != "make "+use {
			t.Errorf("the call %s is %+v", use, doc)
		}
		if doc.Result != nil && doc.Result.Head != "output" {
			t.Errorf("the call %s answered %+v", use, doc.Result)
		}
	}

	// A line of another agent in the record isn't this one's.
	p := h.agentPlace("one", "late")
	writes(t, h.agentPath("one"), jsonLine(t, asked("one", 0, "human", "Look.", "")), jsonLine(t, ran("two", 70, "late")))
	wantStatus(t, h.callText("one", p), pagedata.CallTextNotInRecord)

	if err := os.Remove(h.agentPath("one")); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, h.callText("one", p), pagedata.CallTextRecordGone)
	if doc, _, ok := h.r.CallText(t.Context(), h.task, "one", CallPlace{}); ok || doc.Input != nil {
		t.Errorf("a call that isn't known of, of an agent that isn't there, is %+v", doc)
	}
}

// Nothing is opened for an agent the session hasn't got, or through a link.
func TestAnAgentsCallOpensNothingElse(t *testing.T) {
	plant := func(t *testing.T) (*agentsHome, CallPlace) {
		h := newAgentsHome(t)
		h.add(h.agentPath("one"), asked("one", 0, "human", "Look.", ""), ran("one", 1, "a"), got("one", 2, "a", nil))
		return h, h.agentPlace("one", "a")
	}
	h, p := plant(t)
	for _, path := range []string{filepath.Join(h.dir, "agent-a.b.jsonl"), filepath.Join(filepath.Dir(h.dir), "agent-up.jsonl")} {
		h.add(path, ran("one", 1, "a"), got("one", 2, "a", nil))
	}
	if err := os.Symlink(h.agentPath("one"), h.agentPath("linked")); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", "two", "linked", "a.b", "..", "../up", "../subagents/agent-one", "x/../one", `..\one`, "one.jsonl", "one\x00"} {
		if doc, _, ok := h.r.CallText(t.Context(), h.task, id, CallPlace{}); ok || doc.Input != nil {
			t.Errorf("agent %q was opened: %+v", id, doc)
		}
		if doc, _, _ := h.r.CallText(t.Context(), h.task, id, p); doc.Status != pagedata.CallTextRecordGone || doc.Input != nil {
			t.Errorf("a known call of agent %q is %+v", id, doc)
		}
	}
	for name, link := range map[string]struct {
		at     func(h *agentsHome) string
		status string // as if the agent weren't there, but for the folder the record is in too
	}{
		"the agent's record":   {func(h *agentsHome) string { return h.agentPath("one") }, pagedata.CallTextRecordGone},
		"the agents' folder":   {func(h *agentsHome) string { return h.dir }, pagedata.CallTextRecordGone},
		"the session's folder": {func(h *agentsHome) string { return filepath.Dir(h.dir) }, pagedata.CallTextRecordGone},
		"the records' folder":  {func(h *agentsHome) string { return filepath.Dir(h.record) }, pagedata.CallTextUnreadable},
	} {
		for _, elsewhere := range []bool{false, true} {
			for _, beside := range []bool{false, true} {
				h, p := plant(t)
				if elsewhere {
					linkProjects(t, h.r.src.Home)
				}
				at := link.at(h)
				to := filepath.Join(t.TempDir(), "moved")
				if beside {
					to = at + "-real"
				}
				moveAndLink(t, at, to)
				if doc, _, _ := h.r.CallText(t.Context(), h.task, "one", p); doc.Status != link.status || doc.Input != nil || doc.Result != nil {
					t.Errorf("with %s a link to %s, and all records behind one %v, the call is %+v", name, to, elsewhere, doc)
				}
			}
		}
	}
	h, p = plant(t)
	h.task.Session.InstancePath += "/x/.."
	if doc, _, _ := h.r.CallText(t.Context(), h.task, "one", p); doc.Input != nil {
		t.Errorf("with .. in the session's folder, the call is %+v", doc)
	}
}

// An agent's long result is in the session's own folder, beside the agents'.
func TestAnAgentsResultInAFileOfItsOwn(t *testing.T) {
	const whole = "all of the result"
	for name, c := range map[string]struct {
		set  func(t *testing.T, own string)
		read bool
		// path is what the record names, from the session's own folder.
		path string
	}{
		"as it was written": {set: func(t *testing.T, own string) { writes(t, filepath.Join(own, keptResults, "b1.txt"), whole) }, read: true},
		"removed":           {set: func(*testing.T, string) {}},
		"of another size":   {set: func(t *testing.T, own string) { writes(t, filepath.Join(own, keptResults, "b1.txt"), whole+"x") }},
		"a link": {set: func(t *testing.T, own string) {
			writes(t, filepath.Join(own, "real.txt"), whole)
			if err := os.Symlink(filepath.Join(own, "real.txt"), filepath.Join(own, keptResults, "b1.txt")); err != nil {
				t.Fatal(err)
			}
		}},
		"in the agents' folder": {set: func(t *testing.T, own string) { writes(t, filepath.Join(own, "subagents", "b1.txt"), whole) }},
		"in the agents' folder, as named": {
			set:  func(t *testing.T, own string) { writes(t, filepath.Join(own, "subagents", "b1.txt"), whole) },
			path: "subagents/b1.txt",
		},
		"out of the session's folder, as named": {
			set:  func(t *testing.T, own string) { writes(t, filepath.Join(filepath.Dir(own), "b1.txt"), whole) },
			path: "../b1.txt",
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newAgentsHome(t)
			real, err := fsread.Resolve(h.dir)
			if err != nil {
				t.Fatal(err)
			}
			own := filepath.Dir(real)
			if err := os.Mkdir(filepath.Join(own, keptResults), 0o700); err != nil {
				t.Fatal(err)
			}
			c.set(t, own)
			if c.path == "" {
				c.path = keptResults + "/b1.txt"
			}
			h.add(h.agentPath("one"), asked("one", 0, "human", "Look.", ""), ran("one", 1, "a"), got("one", 2, "a", map[string]any{
				"persistedOutputPath": own + "/" + c.path, "persistedOutputSize": len(whole)}))
			want := pagedata.CallResult{Head: "output", RestGone: true}
			if c.read {
				want = pagedata.CallResult{Head: whole}
			}
			doc := h.callText("one", h.agentPlace("one", "a"))
			wantStatus(t, doc, pagedata.CallTextOK)
			if !reflect.DeepEqual(*doc.Result, want) {
				t.Errorf("the result is %+v, want %+v", *doc.Result, want)
			}
		})
	}
}
