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
		"edits that aren't objects": {"MultiEdit", `{"edits":["a",{"old_string":"c"}]}`,
			parts("edits", "a", "removed", "c")},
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

	// More parts than are given: the first and the last of them are.
	many := of(slices.Repeat([]int{1}, 1000)...)
	got := cutParts(many)
	if len(got) != maxParts || got[maxParts/2-1].LeftOut != 600 {
		t.Errorf("of 1000 parts %d are given, with %+v", len(got), got[maxParts/2-1])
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
		t           *testing.T
		dir         string // where the harness keeps the session's results
		path, name  string // of the record, and what the harness calls the file
		size        int
		beside, two string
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
		"removed":         {func(*kept) {}, false},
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

// Links and ".." on the way to the record are never followed.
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
		t.Run(name, func(t *testing.T) {
			src, task, path := setupLines(t, record...)
			p := placed(t, src, task, "a")
			plant(t, &src, &task, path)
			doc, _ := src.CallText(t.Context(), task, p)
			wantStatus(t, doc, pagedata.CallTextUnreadable)
		})
	}
}
