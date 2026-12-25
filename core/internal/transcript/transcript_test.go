package transcript

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

const fixtureSession = "7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b"

func TestRecordPath(t *testing.T) {
	got := RecordPath("/h/.claude", "/Users/dev/ws/inst_1.x", "abc")
	want := "/h/.claude/projects/-Users-dev-ws-inst-1-x/abc.jsonl"
	if got != want {
		t.Fatalf("RecordPath = %q, want %q", got, want)
	}
}

// setup copies the two-turn fixture record into a harness home and returns
// a source and a task pointing at it.
func setup(t *testing.T) (Source, tasks.Task, string) {
	t.Helper()
	return setupRecord(t, "record.jsonl")
}

// setupRecord copies testdata/harness/<name> into a fresh harness home as
// the fixture session's record.
func setupRecord(t *testing.T, name string) (Source, tasks.Task, string) {
	t.Helper()
	record, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "harness", name))
	if err != nil {
		t.Fatal(err)
	}
	return setupBytes(t, record)
}

// setupBytes writes record into a fresh harness home as the fixture
// session's record and returns a source, a task pointing at it, and the
// record's path.
func setupBytes(t *testing.T, record []byte) (Source, tasks.Task, string) {
	t.Helper()
	home := t.TempDir()
	instance := filepath.Join(t.TempDir(), "inst")
	path := RecordPath(home, instance, fixtureSession)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, record, 0o600); err != nil {
		t.Fatal(err)
	}
	task := tasks.Task{
		Entry:   pagedata.TaskEntry{ID: "d1", Name: "fix-report-export"},
		Session: tasks.Session{SessionID: fixtureSession, InstancePath: instance, Agent: "claude"},
	}
	return Source{Home: home}, task, path
}

// brief writes each item as one line, so a test can compare a whole
// conversation at once and a failure shows it.
func brief(items []pagedata.Item) []string {
	out := []string{}
	for _, it := range items {
		switch it.Kind {
		case pagedata.KindPrompt:
			request := it.Request != nil && *it.Request
			out = append(out, fmt.Sprintf("prompt %s request=%v %s %q", it.ID, request, it.Time, it.Text))
		case pagedata.KindBurst:
			out = append(out, fmt.Sprintf("burst %s %d %s", it.ID, it.Calls, strings.Join(it.Tools, ",")))
		case pagedata.KindClosing, pagedata.KindMessage:
			out = append(out, fmt.Sprintf("%s %s %s %q", it.Kind, it.ID, it.Time, it.Text))
		default:
			out = append(out, it.Kind+" "+it.ID)
		}
	}
	return out
}

func wantItems(t *testing.T, got []pagedata.Item, want []string) {
	t.Helper()
	if b := brief(got); !reflect.DeepEqual(b, want) {
		t.Fatalf("items:\n  %s\nwant:\n  %s", strings.Join(b, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestConversationTwoTurns(t *testing.T) {
	src, task, _ := setup(t)
	doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{})
	if doc.Schema != "bunki.conversation/v1" || doc.Status != "ok" {
		t.Fatalf("schema=%q status=%q error=%q", doc.Schema, doc.Status, doc.Error)
	}
	if doc.Task.ID != "d1" || doc.Task.Name != "fix-report-export" {
		t.Fatalf("task = %+v", doc.Task)
	}
	wantItems(t, doc.Items, []string{
		`prompt a0000000-0000-4000-8000-000000000001 request=true 2026-11-30T10:00:05.12Z "Fix the flaky report export and add a test that covers <b>empty</b> reports."`,
		`burst a0000000-0000-4000-8000-000000000002 1 Read`,
		`closing a0000000-0000-4000-8000-000000000006 2026-11-30T10:01:00Z "The export now handles empty reports, and a test covers it."`,
		`prompt a0000000-0000-4000-8000-000000000008 request=false 2026-11-30T10:03:00Z "Also note the fix in the changelog."`,
		`burst a0000000-0000-4000-8000-000000000010 3 Grep,Edit`,
		`message a0000000-0000-4000-8000-000000000016 2026-11-30T10:03:20Z "Running the tests before I finish."`,
		`burst a0000000-0000-4000-8000-000000000017 1 Bash`,
		`closing a0000000-0000-4000-8000-000000000020 2026-11-30T10:05:00Z "The changelog now notes the export fix."`,
	})

	again := src.Conversation(t.Context(), task, pagedata.ConversationWindow{})
	if !reflect.DeepEqual(again, doc) {
		t.Fatalf("a second read differs:\n%v\nfirst read:\n%v", brief(again.Items), brief(doc.Items))
	}
}

// The conversation's task name is the one the task list shows, so a session
// renamed after dispatch carries its current name in the header too.
func TestConversationNamesARenamedSessionByItsCurrentName(t *testing.T) {
	src, task, _ := setup(t)
	s := task.Session
	s.DispatchID = "d1"
	s.WorkspaceRoot = "/ws"
	s.SessionName = "fix-report-export"
	s.CurrentName = "Report export – take 2"
	shaped, _ := tasks.Shape(tasks.SourceResult{Sessions: []tasks.Session{s}}, tasks.Roots{})
	if len(shaped) != 1 {
		t.Fatalf("shaped %d tasks, want 1", len(shaped))
	}
	doc := src.Conversation(t.Context(), shaped[0], pagedata.ConversationWindow{})
	if doc.Status != "ok" || doc.Task.ID != "d1" || doc.Task.Name != "Report export – take 2" {
		t.Fatalf("status %q task %+v, want ok and d1 named Report export – take 2", doc.Status, doc.Task)
	}
}

func TestConversationTurnBeforeTheFirstPrompt(t *testing.T) {
	src, task, _ := setupRecord(t, "before-prompt.jsonl")
	doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{})
	if doc.Status != "ok" {
		t.Fatalf("status=%q error=%q", doc.Status, doc.Error)
	}
	wantItems(t, doc.Items, []string{
		`burst c0000000-0000-4000-8000-000000000001 2 Read`,
		`message c0000000-0000-4000-8000-000000000005 2026-11-30T12:00:05Z "Text said mid-turn, before more calls."`,
		`burst c0000000-0000-4000-8000-000000000006 1 Glob`,
		`no_closing start:no-closing`,
		`prompt c0000000-0000-4000-8000-000000000008 request=true 2026-11-30T12:00:08Z "Now write the summary."`,
		`closing c0000000-0000-4000-8000-000000000009 2026-11-30T12:00:09Z "Summary written."`,
		`prompt c0000000-0000-4000-8000-000000000010 request=false 2026-11-30T12:00:10Z "And push it."`,
		`burst c0000000-0000-4000-8000-000000000011 1 Bash`,
		`no_closing c0000000-0000-4000-8000-000000000010:no-closing`,
	})
}

func TestConversationLeavesOutBookkeeping(t *testing.T) {
	src, task, _ := setupRecord(t, "bookkeeping.jsonl")
	doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{})
	if doc.Status != "ok" {
		t.Fatalf("status=%q error=%q", doc.Status, doc.Error)
	}
	wantItems(t, doc.Items, []string{
		`prompt b0000000-0000-4000-8000-000000000001 request=true 2026-11-30T11:00:01Z "Tidy the build script."`,
		`burst b0000000-0000-4000-8000-000000000014 1 Bash`,
		`closing b0000000-0000-4000-8000-000000000017 2026-11-30T11:00:17Z "The build script is tidy."`,
	})
}

// userLine and assistantLine build record lines for the assembler tests.
func userLine(id, content string) string {
	return `{"type":"user","uuid":"` + id + `","sessionId":"` + fixtureSession + `","origin":{"kind":"human"},"message":{"content":` + content + `}}`
}

func assistantLine(id, content string) string {
	return `{"type":"assistant","uuid":"` + id + `","sessionId":"` + fixtureSession + `","message":{"content":` + content + `}}`
}

func shape(lines ...string) []pagedata.Item {
	r := reader{sessionID: fixtureSession}
	at := int64(0)
	for _, l := range lines {
		if !r.line([]byte(l), at) {
			break
		}
		at += int64(len(l)) + 1
	}
	r.closeTurn()
	return r.items
}

func TestTurnAssembler(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		want  []string
	}{
		{
			name:  "a prompt with nothing after it has no closing message yet",
			lines: []string{userLine("p1", `"go"`)},
			want:  []string{`prompt p1 request=true  "go"`, `no_closing p1:no-closing`},
		},
		{
			name: "the last text before the next prompt is the closing message, earlier text a message",
			lines: []string{
				userLine("p1", `"go"`),
				assistantLine("t1", `[{"type":"text","text":"first"}]`),
				assistantLine("t2", `[{"type":"text","text":"second"}]`),
				userLine("p2", `"next"`),
			},
			want: []string{
				`prompt p1 request=true  "go"`,
				`message t1  "first"`,
				`closing t2  "second"`,
				`prompt p2 request=false  "next"`,
				`no_closing p2:no-closing`,
			},
		},
		{
			name: "text followed by more calls is a message and splits the bursts",
			lines: []string{
				userLine("p1", `"go"`),
				assistantLine("c1", `[{"type":"tool_use","name":"Read"}]`),
				assistantLine("t1", `[{"type":"text","text":"mid-turn"}]`),
				assistantLine("c2", `[{"type":"tool_use","name":"Edit"}]`),
			},
			want: []string{`prompt p1 request=true  "go"`, `burst c1 1 Read`, `message t1  "mid-turn"`, `burst c2 1 Edit`, `no_closing p1:no-closing`},
		},
		{
			name: "a call with no name counts as unknown",
			lines: []string{
				userLine("p1", `"go"`),
				assistantLine("c1", `[{"type":"tool_use"}]`),
				assistantLine("c2", `[{"type":"tool_use","name":"Read"}]`),
				assistantLine("c3", `[{"type":"tool_use"}]`),
			},
			want: []string{`prompt p1 request=true  "go"`, `burst c1 3 unknown,Read`, `no_closing p1:no-closing`},
		},
		{
			name: "a line holding several blocks is read in block order",
			lines: []string{
				userLine("p1", `"go"`),
				assistantLine("m1", `[{"type":"tool_use","name":"Read"},{"type":"thinking","thinking":"x"},{"type":"text","text":"done"}]`),
			},
			want: []string{`prompt p1 request=true  "go"`, `burst m1 1 Read`, `closing m1#2  "done"`},
		},
		{
			name: "assistant content given as a string is text",
			lines: []string{
				userLine("p1", `"go"`),
				assistantLine("t1", `"plain answer"`),
			},
			want: []string{`prompt p1 request=true  "go"`, `closing t1  "plain answer"`},
		},
		{
			name: "blank text is not a closing message",
			lines: []string{
				userLine("p1", `"go"`),
				assistantLine("c1", `[{"type":"tool_use","name":"Read"}]`),
				assistantLine("t1", `[{"type":"text","text":"  \n"}]`),
			},
			want: []string{`prompt p1 request=true  "go"`, `burst c1 1 Read`, `no_closing p1:no-closing`},
		},
		{
			name: "text before the first prompt closes the turn before it",
			lines: []string{
				assistantLine("t0", `[{"type":"text","text":"hello"}]`),
				userLine("p1", `"go"`),
			},
			want: []string{`closing t0  "hello"`, `prompt p1 request=true  "go"`, `no_closing p1:no-closing`},
		},
		{
			name:  "an empty record has no items",
			lines: nil,
			want:  []string{},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wantItems(t, shape(c.lines...), c.want)
		})
	}
}

func TestConversationOtherAgent(t *testing.T) {
	src, task, _ := setup(t)
	task.Session.Agent = "codex"
	if doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{}); doc.Status != "other_agent" {
		t.Fatalf("status = %q", doc.Status)
	}
}

func TestConversationNothingRecorded(t *testing.T) {
	src, task, _ := setup(t)
	task.Session.SessionID = "00000000-0000-4000-8000-000000000000"
	if doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{}); doc.Status != "nothing_recorded" {
		t.Fatalf("status = %q", doc.Status)
	}
}

func TestConversationFromAnotherSession(t *testing.T) {
	src, task, path := setup(t)
	other := "11111111-1111-4111-8111-111111111111"
	record, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), other+".jsonl"), record, 0o600); err != nil {
		t.Fatal(err)
	}
	task.Session.SessionID = other
	doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{})
	if doc.Status != "nothing_recorded" || len(doc.Items) != 0 {
		t.Fatalf("status = %q items = %d", doc.Status, len(doc.Items))
	}
}

func TestConversationRefusesARecordOutsideProjects(t *testing.T) {
	src, task, path := setup(t)
	outside := filepath.Join(t.TempDir(), "elsewhere.jsonl")
	record, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, record, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Fatal(err)
	}
	doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{})
	if doc.Status != "unreadable" || !strings.Contains(doc.Error, path) {
		t.Fatalf("status = %q error = %q", doc.Status, doc.Error)
	}
}

// wantUnreadable checks doc is unreadable with no items and an error naming
// path and containing reason.
func wantUnreadable(t *testing.T, doc pagedata.Conversation, path, reason string) {
	t.Helper()
	if doc.Status != "unreadable" || len(doc.Items) != 0 {
		t.Fatalf("status = %q with %d items, want unreadable with none", doc.Status, len(doc.Items))
	}
	if !strings.Contains(doc.Error, path) || !strings.Contains(doc.Error, reason) {
		t.Fatalf("error = %q, want it to name %s and say %q", doc.Error, path, reason)
	}
}

func TestConversationRefusesASymlinkedDirectory(t *testing.T) {
	src, task, path := setup(t)
	outside := t.TempDir()
	record, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, filepath.Base(path)), record, 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(path)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, dir); err != nil {
		t.Fatal(err)
	}
	wantUnreadable(t, src.Conversation(t.Context(), task, pagedata.ConversationWindow{}), path, "outside the harness's projects directory")
}

func TestConversationRefusesDotDotInTheInstancePath(t *testing.T) {
	src, task, _ := setup(t)
	// Built by hand, since filepath.Join would clean the ".." away. A record
	// is written where the climbing path maps to, so the refusal can only
	// come from the "..".
	task.Session.InstancePath = filepath.Dir(task.Session.InstancePath) + "/elsewhere/../inst"
	path := RecordPath(src.Home, task.Session.InstancePath, fixtureSession)
	writeRecordAt(t, path)
	wantUnreadable(t, src.Conversation(t.Context(), task, pagedata.ConversationWindow{}), path, `the instance path has a ".." segment`)
}

func TestConversationRefusesDotDotInTheHome(t *testing.T) {
	src, task, _ := setup(t)
	src.Home = src.Home + "/sub/.."
	path := RecordPath(src.Home, task.Session.InstancePath, fixtureSession)
	wantUnreadable(t, src.Conversation(t.Context(), task, pagedata.ConversationWindow{}), path, `the harness home has a ".." segment`)
}

func TestConversationRefusesASessionIDThatClimbs(t *testing.T) {
	src, task, _ := setup(t)
	task.Session.SessionID = "../../" + fixtureSession
	path := RecordPath(src.Home, task.Session.InstancePath, task.Session.SessionID)
	writeRecordAt(t, path)
	wantUnreadable(t, src.Conversation(t.Context(), task, pagedata.ConversationWindow{}), path, "the session id isn't a plain file name")
}

func TestConversationRefusesASymlinkedRecordInsideProjects(t *testing.T) {
	src, task, path := setup(t)
	inside := filepath.Join(filepath.Dir(path), "real-record.jsonl")
	if err := os.Rename(path, inside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(inside, path); err != nil {
		t.Fatal(err)
	}
	wantUnreadable(t, src.Conversation(t.Context(), task, pagedata.ConversationWindow{}), path, "the record is a symlink")
}

func TestConversationRefusesAFIFOWithoutBlocking(t *testing.T) {
	src, task, path := setup(t)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan pagedata.Conversation, 1)
	go func() { done <- src.Conversation(t.Context(), task, pagedata.ConversationWindow{}) }()
	select {
	case doc := <-done:
		wantUnreadable(t, doc, path, "isn't a regular file")
	case <-time.After(time.Second):
		t.Fatal("reading a FIFO record didn't return within 1 second")
	}
}

func TestConversationRefusesADirectoryRecord(t *testing.T) {
	src, task, path := setup(t)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	wantUnreadable(t, src.Conversation(t.Context(), task, pagedata.ConversationWindow{}), path, "isn't a regular file")
}

// writeRecordAt writes the fixture record at path, making its directories.
func writeRecordAt(t *testing.T, path string) {
	t.Helper()
	record, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "harness", "record.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, record, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDotDotMeansASegmentOnly(t *testing.T) {
	cases := map[string]bool{
		"/home/dev/.claude":     false,
		"/home/dev/a..b":        false,
		"/home/dev/..hidden":    false,
		"/home/dev/../other":    true,
		"..":                    true,
		"/home/dev/inst/..":     true,
		"/home/dev/inst/../../": true,
	}
	for p, want := range cases {
		if got := hasDotDot(p); got != want {
			t.Errorf("hasDotDot(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestConversationSkipsAnOversizedLine(t *testing.T) {
	long := strings.Repeat("x", fsread.RecordCaps.MaxLine+1)
	record := strings.Join([]string{
		userLine("p1", `"go"`),
		assistantLine("big", `[{"type":"text","text":"`+long+`"}]`),
		assistantLine("t1", `[{"type":"text","text":"after the long line"}]`),
		"",
	}, "\n")
	src, task, _ := setupBytes(t, []byte(record))
	doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{})
	if doc.Status != "ok" {
		t.Fatalf("status=%q error=%q", doc.Status, doc.Error)
	}
	wantItems(t, doc.Items, []string{`prompt p1 request=true  "go"`, fmt.Sprintf("omitted line@%d", len(userLine("p1", `"go"`))+1), `closing t1  "after the long line"`})
}

func TestRecordCaps(t *testing.T) {
	if fsread.RecordCaps.MaxBytes != 256<<20 || fsread.RecordCaps.MaxLine != 16<<20 {
		t.Fatalf("RecordCaps = %+v, want 256 MB per record and 16 MB per line", fsread.RecordCaps)
	}
}

func TestPromptTextFallbackWithoutOrigin(t *testing.T) {
	cases := []struct {
		content string
		prompt  bool
	}{
		{`"plain words"`, true},
		{`"<command-name>/clear</command-name>"`, false},
		{`"  <task-notification>done</task-notification>"`, false},
		{`"[Request interrupted by user]"`, false},
		{`[{"type":"text","text":"look"},{"type":"image","source":{}}]`, true},
		{`[{"type":"tool_result","content":"x"}]`, false},
		{`null`, false},
		{`""`, false},
	}
	for _, c := range cases {
		var l line
		l.Message.Content = []byte(c.content)
		if _, ok := promptText(l); ok != c.prompt {
			t.Errorf("content %s: prompt=%v, want %v", c.content, ok, c.prompt)
		}
	}
	var l line
	l.Origin = &origin{Kind: "task-notification"}
	l.Message.Content = []byte(`"plain words"`)
	if _, ok := promptText(l); ok {
		t.Error("a line with a non-human origin was read as a prompt")
	}
}
