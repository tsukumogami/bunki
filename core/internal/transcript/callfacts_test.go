package transcript

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// recordLine is a line of the fixture session at the second at, whose message
// holds content. more is what stands beside the message, starting with a comma.
func recordLine(typ, id string, at int, content, more string) string {
	return fmt.Sprintf(`{"type":%q,"uuid":%q,"sessionId":%q,"timestamp":"2026-11-30T10:%02d:%02dZ","message":{"content":%s}%s}`+"\n",
		typ, id, fixtureSession, at/60, at%60, content, more)
}

func promptAt(id string, at int) string {
	return recordLine("user", id, at, `"Go on."`, `,"origin":{"kind":"human"}`)
}

func callAt(use, tool string, at int, input string) string {
	return recordLine("assistant", "l-"+use, at, fmt.Sprintf(`[{"type":"tool_use","id":%q,"name":%q,"input":%s}]`, use, tool, input), "")
}

func resultAt(use string, at int, failed bool, more string) string {
	return recordLine("user", "r-"+use, at, fmt.Sprintf(`[{"type":"tool_result","tool_use_id":%q,"is_error":%v,"content":"12345"}]`, use, failed), more)
}

func textAt(id string, at int) string {
	return recordLine("assistant", id, at, `[{"type":"text","text":"On it."}]`, "")
}

func noticeText(use, status string) string {
	return "<task-notification>\n<task-id>t</task-id>\n<tool-use-id>" + use + "</tool-use-id>\n<status>" + status + "</status>\n<summary>It says <status>failed</status>.</summary>\n</task-notification>"
}

func noticeAt(use, status string, at int) string {
	return recordLine("user", "n-"+use, at, strconv.Quote(noticeText(use, status)), `,"origin":{"kind":"task-notification"}`)
}

func attachedAt(use, status string, at int) string {
	return fmt.Sprintf(`{"type":"attachment","uuid":"at-%s","sessionId":%q,"timestamp":"2026-11-30T10:00:%02dZ","attachment":{"type":"queued_command","commandMode":"task-notification","prompt":%s}}`+"\n",
		use, fixtureSession, at, strconv.Quote(noticeText(use, status)))
}

const (
	bash       = `{"command":"make"}`
	background = `,"toolUseResult":{"stdout":"","backgroundTaskId":"b1"}`
)

// setupLines is setupBytes for a record of lines, in which @ is the session's
// folder.
func setupLines(t *testing.T, lines ...string) (Source, tasks.Task, string) {
	t.Helper()
	src, task, path := setupBytes(t, nil)
	record := strings.ReplaceAll(strings.Join(lines, ""), "@", task.Session.InstancePath)
	if err := os.WriteFile(path, []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}
	return src, task, path
}

// listed are the calls the items list, in order.
func listed(items []pagedata.Item) []pagedata.CallFact {
	var out []pagedata.CallFact
	for _, it := range items {
		out = append(out, it.List...)
	}
	return out
}

func factsOf(t *testing.T, lines ...string) []pagedata.CallFact {
	t.Helper()
	src, task, _ := setupLines(t, lines...)
	return listed(src.Conversation(t.Context(), task, pagedata.ConversationWindow{}).Items)
}

func states(calls []pagedata.CallFact) string {
	var out []string
	for _, c := range calls {
		out = append(out, c.State)
	}
	return strings.Join(out, " ")
}

// A call's row has words, a kind and files, and nothing else of its input.
func TestWhatACallIsSaidToDo(t *testing.T) {
	long := strings.Repeat("é", 300)
	for name, c := range map[string]struct {
		tool, input       string
		kind, about, file string
	}{
		"a described command":         {"Bash", `{"command":"planted","description":"Build it"}`, "command", "Build it", ""},
		"a description of two lines":  {"Bash", `{"command":"planted","description":" Build\n it "}`, "command", " Build\n it ", ""},
		"a blank description":         {"Bash", `{"command":"git status","description":" \n"}`, "command", "Ran git", ""},
		"a command":                   {"Bash", `{"command":"git status"}`, "command", "Ran git", ""},
		"a command that sets a value": {"Bash", `{"command":"TOKEN=planted npm test"}`, "command", "Ran a command", ""},
		"a command by its path":       {"Bash", `{"command":"./run.sh"}`, "command", "Ran run.sh", ""},
		"a command in a folder":       {"Bash", `{"command":"/home/planted/run.sh -v"}`, "command", "Ran run.sh", ""},
		"a folder as a command":       {"Bash", `{"command":"/planted/"}`, "command", "Ran a command", ""},
		"a quoted command":            {"Bash", `{"command":"\"planted\" x"}`, "command", "Ran a command", ""},
		"no command":                  {"Bash", `{}`, "command", "Ran a command", ""},
		"a command of another type":   {"Bash", `{"command":["planted"],"description":"Build it"}`, "command", "Build it", ""},
		"a long description":          {"Bash", `{"command":"x","description":"` + long + `"}`, "command", strings.Repeat("é", 199) + "…", ""},
		"a read":                      {"Read", `{"file_path":"@/a/b.go"}`, "read", "Read a/b.go", "a/b.go"},
		"a read outside":              {"Read", `{"file_path":"/planted/b.go"}`, "read", "Read b.go", "b.go"},
		"a read beside the folder":    {"Read", `{"file_path":"@-planted/b.go"}`, "read", "Read b.go", "b.go"},
		"a read that climbs out":      {"Read", `{"file_path":"@/../planted/b.go"}`, "read", "Read b.go", "b.go"},
		"a read of no file":           {"Read", `{"description":"planted"}`, "read", "Used Read", ""},
		"a change":                    {"Edit", `{"file_path":"@/b.go","old_string":"planted"}`, "change", "Changed b.go", "b.go"},
		"a change outside":            {"Edit", `{"file_path":"/planted/b.go"}`, "change", "Changed b.go", "b.go"},
		"a write":                     {"Write", `{"file_path":"@/b.go","content":"planted"}`, "change", "Changed b.go", "b.go"},
		"a change of several places":  {"MultiEdit", `{"file_path":"@/b.go","edits":[{"old_string":"planted"}]}`, "change", "Changed b.go", "b.go"},
		"a notebook":                  {"NotebookEdit", `{"notebook_path":"@/b.ipynb"}`, "change", "Changed b.ipynb", "b.ipynb"},
		"an agent":                    {"Agent", `{"description":"Look around","prompt":"planted"}`, "agent", "Look around", ""},
		"another tool":                {"mcp__mail__send", `{"description":"planted","file_path":"/planted/x"}`, "other", "Used mcp__mail__send", ""},
		"no fields":                   {"TodoRead", `{}`, "other", "Used TodoRead", ""},
	} {
		t.Run(name, func(t *testing.T) {
			got := factsOf(t, promptAt("p1", 0), callAt("a", c.tool, 1, c.input))
			if len(got) != 1 {
				t.Fatalf("%d calls, want 1", len(got))
			}
			var files []string
			if c.file != "" {
				files = []string{c.file}
			}
			f := got[0]
			if f.Kind != c.kind || f.About != c.about || !reflect.DeepEqual(f.Files, files) || f.FileCount != len(files) {
				t.Errorf("got %+v, want %s %q %q", f, c.kind, c.about, files)
			}
			if utf8.RuneCountInString(f.About) > 200 {
				t.Errorf("the words have %d characters", utf8.RuneCountInString(f.About))
			}
		})
	}
}

// A file's path as the agent wrote it starts where the session was.
func TestAFileNamedFromWhereTheSessionWas(t *testing.T) {
	for cwd, want := range map[string]string{`,"cwd":"@/sub"`: "sub/b.go", `,"cwd":"/planted"`: "b.go", ``: "b.go", `,"cwd":7`: "b.go"} {
		l := recordLine("assistant", "l1", 1, `[{"type":"tool_use","id":"a","name":"Read","input":{"file_path":"./b.go"}}]`, cwd)
		if got := factsOf(t, promptAt("p1", 0), l); len(got) != 1 || got[0].About != "Read "+want {
			t.Errorf("with %q: %+v, want %s", cwd, got, want)
		}
	}
}

// Joining takes as long as the folder's path, for every call of a line, so a path
// longer than any real one isn't joined.
func TestAFileOfACallWithAVeryLongFolder(t *testing.T) {
	cwd := "@/sub" + strings.Repeat("/.", 2048)
	l := recordLine("assistant", "l1", 1, `[{"type":"tool_use","id":"a","name":"Read","input":{"file_path":"./b.go"}}]`, `,"cwd":"`+cwd+`"`)
	if got := factsOf(t, promptAt("p1", 0), l); len(got) != 1 || got[0].About != "Read b.go" {
		t.Errorf("%+v: the file is joined to a cwd longer than 4096 bytes, want b.go", got)
	}
}

// The folder's length is taken as the record has it, before it's read, since
// reading it costs its length too.
func TestAVeryLongFolderIsntRead(t *testing.T) {
	cwd := "@/sub" + strings.Repeat(`\u002f.`, 600) // 1,200 bytes and more once read
	l := recordLine("assistant", "l1", 1, `[{"type":"tool_use","id":"a","name":"Read","input":{"file_path":"./b.go"}}]`, `,"cwd":"`+cwd+`"`)
	if got := factsOf(t, promptAt("p1", 0), l); len(got) != 1 || got[0].About != "Read b.go" {
		t.Errorf("%+v, want b.go", got)
	}
}

// A file is named with its folder only when its path clearly lies in the
// session's folder, where the session is here. A path that can be read in another
// way gives its last part alone.
func TestAFilesFolderShowsOnlyInside(t *testing.T) {
	for file, want := range map[string]string{
		"a/b.go":                 "a/b.go",
		"./a/b.go":               "a/b.go",
		"a/../b.go":              "b.go",
		"_a/.b/c.go":             "_a/.b/c.go",
		"é/b.go":                 "é/b.go",
		" a/b.go\n":              "a/b.go",
		" @/a/b.go ":             "a/b.go",
		"@/$a/b:c.go":            "$a/b:c.go",
		"~/planted/b.go":         "b.go",
		"~planted/b.go":          "b.go",
		"~/b.go":                 "b.go",
		" ~/planted/b.go":        "b.go",
		"\ufeff~/planted/b.go":   "b.go",
		" /planted/b.go":         "b.go",
		"\t/planted/b.go":        "b.go",
		"/planted/b.go ":         "b.go",
		"../planted/b.go":        "b.go",
		"a/../../planted/b.go":   "b.go",
		"./../planted/b.go":      "b.go",
		"(planted)/b.go":         "b.go",
		"../inst-planted/b.go":   "b.go",
		"@-planted/b.go":         "b.go",
		"@/../inst-planted/b.go": "b.go",
		"$HOME/planted/b.go":     "b.go",
		"${HOME}/planted/b.go":   "b.go",
		"%HOME%/planted/b.go":    "b.go",
		"file:///planted/b.go":   "b.go",
		`C:\planted\b.go`:        "b.go",
		`C:\planted\`:            "planted",
		`a\..\..\planted\b.go`:   "b.go",
		`@/a\..\..\planted\b.go`: "b.go",
		`\\planted\b.go`:         "b.go",
		`"/planted/b.go`:         "b.go",
		"/":                      "/",
	} {
		t.Run(file, func(t *testing.T) {
			input, err := json.Marshal(map[string]string{"file_path": file})
			if err != nil {
				t.Fatal(err)
			}
			got := factsOf(t, promptAt("p1", 0),
				recordLine("assistant", "l1", 1, `[{"type":"tool_use","id":"a","name":"Read","input":`+string(input)+`}]`, `,"cwd":"@"`))
			if len(got) != 1 || got[0].About != "Read "+want || !reflect.DeepEqual(got[0].Files, []string{want}) {
				t.Errorf("got %+v, want %q", got, want)
			}
		})
	}
}

// A path as long as a line may be isn't sent whole: the row's words and the
// file's name are cut, each to its own length.
func TestALongFileName(t *testing.T) {
	for _, n := range []int{1024, 1025, 5000} {
		name := strings.Repeat("é", n)
		words, file := "Read "+strings.Repeat("é", 194)+"…", name
		if n > 1024 {
			file = strings.Repeat("é", 1023) + "…"
		}
		got := factsOf(t, promptAt("p1", 0), callAt("a", "Read", 1, `{"file_path":"@/`+name+`"}`))
		if len(got) != 1 || got[0].About != words || !reflect.DeepEqual(got[0].Files, []string{file}) {
			t.Errorf("a name of %d characters: %+v", n, got)
		}
	}
}

// Each state comes from what the record says of the call, one case at a time
// and then all of them in one turn.
func TestStateOfACall(t *testing.T) {
	cases := []struct {
		name, want string
		// lines come after the call, whose id is use.
		lines func(use string) []string
		ended bool
	}{
		{"no result", "running", func(string) []string { return nil }, false},
		{"a result", "done", func(u string) []string { return []string{resultAt(u, 5, false, "")} }, true},
		{"an error", "failed", func(u string) []string { return []string{resultAt(u, 5, true, "")} }, true},
		{"an error whose fields have other types", "failed", func(u string) []string {
			return []string{resultAt(u, 5, true, `,"toolDenialKind":7,"toolCallEnded":{},"interruptedBySendNow":"true","toolUseResult":[]`)}
		}, true},
		{"a person's refusal", "denied", func(u string) []string {
			return []string{resultAt(u, 5, true, `,"toolDenialKind":"user-rejected","permissionDecision":{"decision":"reject","source":"user_reject"}`)}
		}, true},
		{"a refusal with nobody there", "denied", func(u string) []string {
			return []string{resultAt(u, 5, true, `,"toolDenialKind":"user-rejected","permissionDecision":{"decision":"reject","source":"config"}`)}
		}, true},
		{"a refusal whose question the host never answered", "denied", func(u string) []string {
			return []string{resultAt(u, 5, true, `,"toolDenialKind":"permission-rule","toolDenialUnanswered":"stream-closed","permissionDecision":{"decision":"reject","source":"config"}`)}
		}, true},
		{"a rule's refusal", "denied", func(u string) []string {
			return []string{resultAt(u, 5, true, `,"toolDenialKind":"permission-rule"`)}
		}, true},
		{"no word from the automatic mode", "denied", func(u string) []string {
			return []string{resultAt(u, 5, true, `,"toolDenialKind":"automode-unavailable"`)}
		}, true},
		{"a block by the automatic mode", "denied", func(u string) []string {
			return []string{resultAt(u, 5, true, `,"toolDenialKind":"automode-blocked","permissionDecision":{"decision":"reject","source":"config"}`)}
		}, true},
		{"called off by Claude Code itself", "stopped", func(u string) []string {
			return []string{resultAt(u, 5, true, `,"toolDenialKind":"cancelled"`)}
		}, true},
		{"an interruption", "stopped", func(u string) []string {
			return []string{resultAt(u, 5, true, `,"toolDenialKind":"interrupted"`)}
		}, true},
		{"stopped while it ran", "stopped", func(u string) []string {
			return []string{resultAt(u, 5, true, `,"toolDenialKind":"user-rejected","toolCallEnded":"stopped_during_run"`)}
		}, true},
		{"stopped by a message", "stopped", func(u string) []string {
			return []string{resultAt(u, 5, true, `,"toolDenialKind":"user-rejected","interruptedBySendNow":true`)}
		}, true},
		{"stopped by a shutdown", "stopped", func(u string) []string {
			return []string{resultAt(u, 5, true, `,"toolDenialKind":"user-rejected","interruptedByShutdown":true`)}
		}, true},
		{"an end the harness doesn't know", "unknown", func(u string) []string {
			return []string{resultAt(u, 5, true, `,"toolDenialKind":"interrupted","toolCallEnded":"end_unknown"`)}
		}, false},
		{"in the background", "background", func(u string) []string { return []string{resultAt(u, 5, false, background)} }, false},
		{"an agent in the background", "background", func(u string) []string {
			return []string{resultAt(u, 5, false, `,"toolUseResult":{"isAsync":true,"status":"async_launched"}`)}
		}, false},
		{"a task of a list", "done", func(u string) []string {
			return []string{resultAt(u, 5, false, `,"toolUseResult":{"taskId":"7"}`)}
		}, true},
		{"completed in the background", "done", func(u string) []string {
			return []string{resultAt(u, 5, false, background), noticeAt(u, "completed", 6)}
		}, true},
		{"failed in the background", "failed", func(u string) []string {
			return []string{resultAt(u, 5, false, background), noticeAt(u, "failed", 6)}
		}, true},
		{"stopped in the background", "stopped", func(u string) []string {
			return []string{resultAt(u, 5, false, background), noticeAt(u, "stopped", 6)}
		}, true},
		{"killed in the background", "stopped", func(u string) []string {
			return []string{resultAt(u, 5, false, background), attachedAt(u, "killed", 6)}
		}, true},
		{"a notice that came first", "done", func(u string) []string {
			return []string{attachedAt(u, "completed", 6), resultAt(u, 5, false, background)}
		}, true},
		{"a notice of another state", "background", func(u string) []string {
			return []string{resultAt(u, 5, false, background), noticeAt(u, "half done", 6)}
		}, false},
		{"a notice a person typed", "background", func(u string) []string {
			return []string{resultAt(u, 5, false, background), recordLine("user", "n-"+u, 6, strconv.Quote(noticeText(u, "completed")), `,"origin":{"kind":"human"}`)}
		}, false},
	}
	all := []string{promptAt("p1", 0)}
	var tail, want []string
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := factsOf(t, append([]string{promptAt("p1", 0), callAt("a", "Bash", 1, bash)}, c.lines("a")...)...)
			if states(got) != c.want || (got[0].EndedAt != "") != c.ended {
				t.Errorf("got %+v, want %s, ended: %v", got, c.want, c.ended)
			}
		})
		if c.name == "a notice a person typed" {
			continue // it starts a turn, which would end the others
		}
		use := fmt.Sprintf("c%d", i)
		all = append(all, callAt(use, "Bash", 1, bash))
		tail = append(tail, c.lines(use)...)
		want = append(want, c.want)
	}
	if got := states(factsOf(t, append(all, tail...)...)); got != strings.Join(want, " ") {
		t.Errorf("all at once:\n got %s\nwant %s", got, strings.Join(want, " "))
	}
}

// The marks beside the message are a result's only when it's alone on its line.
func TestMarksBesideTwoResults(t *testing.T) {
	both := recordLine("user", "r-ab", 5, `[{"type":"tool_result","tool_use_id":"a","is_error":true,"content":"x"},{"type":"tool_result","tool_use_id":"b","is_error":true,"content":"x"}]`, `,"toolDenialKind":"user-rejected"`)
	if got := states(factsOf(t, promptAt("p1", 0), callAt("a", "Bash", 1, bash), callAt("b", "Bash", 1, bash), both)); got != "failed failed" {
		t.Errorf("the calls are %q, want both failed", got)
	}
}

// In an older record a notice has no origin.
func TestANoticeWithNoOrigin(t *testing.T) {
	notice := recordLine("user", "n-a", 6, strconv.Quote(noticeText("a", "completed")), "")
	if got := states(factsOf(t, promptAt("p1", 0), callAt("a", "Bash", 1, bash), resultAt("a", 5, false, background), notice)); got != "done" {
		t.Errorf("the call is %q, want done", got)
	}
}

func TestToolsWhoseTaskIsInTheBackground(t *testing.T) {
	for _, tool := range []string{"Monitor", "Workflow"} {
		got := factsOf(t, promptAt("p1", 0), callAt("a", tool, 1, `{"command":"x"}`), resultAt("a", 2, false, `,"toolUseResult":{"taskId":"7"}`))
		if states(got) != "background" {
			t.Errorf("%s: got %+v", tool, got)
		}
	}
}

// What isn't known of a call isn't sent at all: no zero that reads as a count.
func TestWhatIsntKnownIsLeftOut(t *testing.T) {
	got, err := json.Marshal(factsOf(t, promptAt("p1", 0), callAt("a", "Bash", 1, bash)))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"files", "file_count", "ended_at", "size"} {
		if strings.Contains(string(got), `"`+field+`"`) {
			t.Errorf("%s is in %s", field, got)
		}
	}
}

// When a call ended and how much it answered, by the harness's own count when
// it kept the answer elsewhere.
func TestWhenACallEndedAndItsSize(t *testing.T) {
	blocks := recordLine("user", "r-b", 6, `[{"type":"tool_result","tool_use_id":"b","content":[{"type":"text","text":"é"},{"type":"image","source":{}},{"type":"text","text":"abc"}]}]`, "")
	got := factsOf(t, promptAt("p1", 0),
		callAt("a", "Bash", 1, bash), callAt("b", "Bash", 2, bash), callAt("c", "Bash", 3, bash), callAt("d", "Bash", 4, bash),
		resultAt("a", 5, false, ""), blocks, resultAt("c", 7, false, `,"toolUseResult":{"persistedOutputSize":123456}`))
	var sizes []int64
	for _, c := range got {
		sizes = append(sizes, c.Size)
	}
	if want := []int64{5, 5, 123456, 0}; !reflect.DeepEqual(sizes, want) {
		t.Errorf("sizes %v, want %v", sizes, want)
	}
	for i, ended := range []string{"2026-11-30T10:00:05Z", "2026-11-30T10:00:06Z", "2026-11-30T10:00:07Z", ""} {
		if at := fmt.Sprintf("2026-11-30T10:00:%02dZ", i+1); got[i].At != at || got[i].EndedAt != ended {
			t.Errorf("call %d began at %s and ended at %q, want %s and %q", i, got[i].At, got[i].EndedAt, at, ended)
		}
	}
	for name, c := range map[string]struct {
		lines []string
		ended string
		size  int64
	}{
		"an error":               {[]string{resultAt("a", 5, true, "")}, "2026-11-30T10:00:05Z", 5},
		"a refusal":              {[]string{resultAt("a", 5, true, `,"toolDenialKind":"user-rejected"`)}, "2026-11-30T10:00:05Z", 5},
		"sent to the background": {[]string{resultAt("a", 5, false, background)}, "", 0},
		"a notice after that":    {[]string{resultAt("a", 5, false, background), noticeAt("a", "completed", 6)}, "2026-11-30T10:00:06Z", 0},
		"a notice ahead of that": {[]string{attachedAt("a", "failed", 4), resultAt("a", 5, false, background)}, "2026-11-30T10:00:04Z", 0},
	} {
		got := factsOf(t, append([]string{promptAt("p1", 0), callAt("a", "Bash", 1, bash)}, c.lines...)...)
		if len(got) != 1 || got[0].EndedAt != c.ended || got[0].Size != c.size {
			t.Errorf("%s: got %+v, want its end %q and size %d", name, got, c.ended, c.size)
		}
	}
}

// unknownCommandLine is what a command the harness doesn't know leaves.
var unknownCommandLine = fmt.Sprintf(`{"type":"system","subtype":"informational","uuid":"u1","sessionId":%q,"timestamp":"2026-11-30T10:00:08Z","content":"Unknown command: /x"}`+"\n", fixtureSession)

// What comes after a call with no result: other calls' results leave it at
// work, a turn or a part that can't be read makes it unknown, and a result that
// comes after all says how it ended.
func TestACallWithNoResult(t *testing.T) {
	shortLines(t, testLimit)
	call := promptAt("p1", 0) + callAt("a", "Bash", 1, bash) + callAt("b", "Bash", 1, bash)
	big := recordLine("user", "r-a", 6, `[{"type":"tool_result","tool_use_id":"a","content":"`+tooLong+`"}]`, "")
	for name, c := range map[string]struct {
		after []string
		want  string
	}{
		"another call's result":            {[]string{resultAt("b", 5, false, "")}, "running done"},
		"text after it":                    {[]string{textAt("t1", 3)}, "running running"},
		"the next prompt":                  {[]string{resultAt("b", 5, false, ""), promptAt("p2", 6)}, "unknown done"},
		"an unknown command":               {[]string{unknownCommandLine}, "unknown unknown"},
		"a result after such a command":    {[]string{unknownCommandLine, resultAt("a", 9, false, "")}, "done unknown"},
		"a result after the next prompt":   {[]string{promptAt("p2", 6), resultAt("a", 7, true, "")}, "failed unknown"},
		"an error and then a prompt":       {[]string{resultAt("a", 5, true, ""), promptAt("p2", 6)}, "failed unknown"},
		"a result too long to read":        {[]string{big}, "unknown unknown"},
		"a line too long, then a result":   {[]string{big, resultAt("b", 7, false, "")}, "unknown done"},
		"a line that isn't JSON":           {[]string{"{\"type\":\"us\n"}, "unknown unknown"},
		"a blank line":                     {[]string{"\n"}, "running running"},
		"background, then the next turn":   {[]string{resultAt("a", 5, false, background), promptAt("p2", 6)}, "background unknown"},
		"background, then a line too long": {[]string{resultAt("a", 5, false, background), big}, "background unknown"},
		"a subagent's turn":                {[]string{strings.Replace(promptAt("p2", 6), `"type":"user"`, `"type":"user","isSidechain":true`, 1)}, "running running"},
	} {
		t.Run(name, func(t *testing.T) {
			got := factsOf(t, append([]string{call}, c.after...)...)
			if states(got) != c.want {
				t.Fatalf("got %q, want %q", states(got), c.want)
			}
			if strings.HasPrefix(c.want, "unknown") && (got[0].Size != 0 || got[0].EndedAt != "") {
				t.Errorf("a call whose end isn't known has %+v", got[0])
			}
		})
	}
}

// A run past one read's cap leaves what it didn't get to as not known.
func TestACallAtTheEndOfWhatOneReadTakes(t *testing.T) {
	lines := []string{promptAt("p1", 0), callAt("a", "Bash", 1, bash)}
	rest := []string{textAt("t1", 3), resultAt("a", 5, false, "")}
	src, task, _ := setupLines(t, append(lines, rest...)...)
	from := pagedata.ConversationWindow{Mode: pagedata.WindowFrom}
	caps := fsread.RecordCaps
	t.Cleanup(func() { fsread.RecordCaps = caps })
	fsread.RecordCaps.MaxBytes = int64(len(strings.Join(lines, "")) + 5)
	for _, polls := range []*pollCache{nil, newPollCache()} {
		src.polls = polls
		for range 2 {
			if got := states(listed(src.Conversation(t.Context(), task, from).Items)); got != "unknown" {
				t.Errorf("the state is %q, want unknown", got)
			}
		}
	}
}

// A run of more calls than are listed has its latest, in order, and says how
// many came before.
func TestALongRun(t *testing.T) {
	lines := []string{promptAt("p1", 0)}
	for i := range 205 {
		lines = append(lines, callAt(fmt.Sprintf("c%d", i), "Bash", 1, fmt.Sprintf(`{"command":"x","description":"call %d"}`, i)))
	}
	src, task, _ := setupLines(t, lines...)
	items := src.Conversation(t.Context(), task, pagedata.ConversationWindow{}).Items
	if len(items) != 3 || items[1].Calls != 205 || items[1].More != 5 || len(items[1].List) != 200 {
		t.Fatalf("items %+v", brief(items))
	}
	for i, c := range items[1].List {
		if c.About != fmt.Sprintf("call %d", i+5) {
			t.Fatalf("call %d of the list is %q", i, c.About)
		}
	}
}

// A call keeps its id when it's read from another place, and one with the same
// input has another.
func TestACallsID(t *testing.T) {
	first := promptAt("p1", 0) + callAt("a", "Bash", 1, bash)
	second := promptAt("p2", 2) + callAt("b", "Bash", 3, bash) + callAt("", "Bash", 4, bash) + callAt("", "Bash", 4, bash)
	src, task, _ := setupLines(t, first, strings.Replace(second, `"l-"`, `"l-x"`, 1))
	all := listed(src.Conversation(t.Context(), task, pagedata.ConversationWindow{Mode: pagedata.WindowFrom}).Items)
	part := listed(src.Conversation(t.Context(), task, pagedata.ConversationWindow{Mode: pagedata.WindowFrom, At: int64(len(first))}).Items)
	if len(all) != 4 || !reflect.DeepEqual(all[1:], part) {
		t.Fatalf("read whole:\n%+v\nand from the second turn:\n%+v", all, part)
	}
	// The id comes from the harness's own: these are the hashes of "a" and "b".
	if all[0].ID != "ca978112ca1bbdca" || all[1].ID != "3e23e8160039594a" {
		t.Errorf("the ids are %q and %q", all[0].ID, all[1].ID)
	}
	seen := map[string]bool{}
	for _, c := range all {
		if len(c.ID) != 16 || seen[c.ID] {
			t.Errorf("the id %q isn't 16 characters of its own", c.ID)
		}
		seen[c.ID] = true
	}
}

// An earlier part's calls have what the record past its end says of them, as
// far as that's read, and the fields that place a permission line don't change.
func TestAnEarlierPartsCalls(t *testing.T) {
	calls := promptAt("p1", 0) + callAt("a", "Bash", 1, bash) + callAt("b", "Bash", 1, bash) + resultAt("b", 2, false, background)
	big := recordLine("user", "r-z", 9, `[{"type":"tool_result","tool_use_id":"z","content":"`+strings.Repeat("r", int(laterCaps.MaxBytes))+`"}]`, "")
	for name, c := range map[string]struct {
		past []string
		want string
	}{
		"nothing more":                {[]string{textAt("t1", 3)}, "running background"},
		"a notice alone":              {[]string{textAt("t1", 3), noticeAt("b", "completed", 4)}, "running background"},
		"a result and a notice":       {[]string{textAt("t1", 3), resultAt("a", 4, true, ""), noticeAt("b", "killed", 5)}, "failed background"},
		"a notice and then a result":  {[]string{textAt("t1", 3), noticeAt("b", "completed", 4), resultAt("a", 5, false, "")}, "done background"},
		"the next turn":               {[]string{promptAt("p2", 4)}, "unknown background"},
		"an unknown command":          {[]string{textAt("t1", 3), unknownCommandLine}, "unknown background"},
		"sent to the background":      {[]string{textAt("t1", 3), resultAt("a", 4, false, background)}, "background background"},
		"a result in the next turn":   {[]string{promptAt("p2", 4), resultAt("a", 5, false, "")}, "done background"},
		"a turn later on":             {[]string{textAt("t1", 3), promptAt("p2", 4)}, "unknown background"},
		"further than is read":        {[]string{textAt("t1", 3), big, resultAt("a", 4, false, "")}, "unknown background"},
		"a part that can't be read":   {[]string{textAt("t1", 3), "{\n"}, "unknown background"},
		"a result, and much after it": {[]string{textAt("t1", 3), resultAt("a", 4, false, ""), big}, "done background"},
	} {
		t.Run(name, func(t *testing.T) {
			src, task, _ := setupLines(t, append([]string{calls}, c.past...)...)
			doc, own := src.ConversationWithCalls(t.Context(), task, pagedata.ConversationWindow{Mode: pagedata.WindowBefore, At: int64(len(calls))})
			if doc.End != strconv.Itoa(len(calls)) {
				t.Fatalf("the part ends at %s, want %d", doc.End, len(calls))
			}
			if got := states(listed(doc.Items)); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			if next := strings.HasPrefix(c.past[0], promptAt("p2", 4)); own[0].Done.IsZero() == next {
				t.Errorf("the first call is done at %v", own[0].Done)
			}
		})
	}
}

// Polls that read on have what a fresh read has, and a document given before
// stays as it was while two others read the same conversation. Run with -race.
func TestPolledFacts(t *testing.T) {
	src, task, path := setupLines(t, promptAt("p1", 0), callAt("a", "Bash", 1, bash), callAt("f", "Read", 1, `{"file_path":"@/a.go"}`))
	polled := src
	polled.polls = newPollCache()
	from := pagedata.ConversationWindow{Mode: pagedata.WindowFrom}
	read := func(s Source) []pagedata.Item { return s.Conversation(t.Context(), task, from).Items }
	first := read(polled)
	was, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []string{
		resultAt("a", 2, false, background),
		callAt("b", "Bash", 3, bash),
		promptAt("p2", 4),
		noticeAt("a", "failed", 5),
		resultAt("b", 6, false, ""),
	} {
		appendTo(t, path, []byte(l))
		var both sync.WaitGroup
		var got [2][]pagedata.Item
		for i := range got {
			both.Go(func() { got[i] = read(polled) })
		}
		now, err := json.Marshal(first)
		if err != nil {
			t.Fatal(err)
		}
		if string(now) != string(was) {
			t.Fatalf("a later read changed an earlier one's items:\n got %s\nwant %s", now, was)
		}
		both.Wait()
		want := read(src)
		for _, g := range got {
			if !reflect.DeepEqual(g, want) {
				t.Fatalf("after %s\n got %+v\nwant %+v", l, g, want)
			}
		}
	}
	if got := states(listed(read(polled))); got != "failed unknown done" {
		t.Errorf("the states are %q", got)
	}
}
