package transcript

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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

// setup copies the fixture record into a harness home and returns a source
// and a task pointing at it.
func setup(t *testing.T) (Source, tasks.Task, string) {
	t.Helper()
	home := t.TempDir()
	instance := filepath.Join(t.TempDir(), "inst")
	record, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "harness", "record.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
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

func TestConversationKeepsPersonPromptsOnly(t *testing.T) {
	src, task, _ := setup(t)
	doc := src.Conversation(t.Context(), task)
	if doc.Schema != "bunki.conversation/v1" || doc.Status != "ok" {
		t.Fatalf("schema=%q status=%q error=%q", doc.Schema, doc.Status, doc.Error)
	}
	if doc.Task.ID != "d1" || doc.Task.Name != "fix-report-export" {
		t.Fatalf("task = %+v", doc.Task)
	}
	if len(doc.Items) != 2 {
		t.Fatalf("got %d items, want 2: %+v", len(doc.Items), doc.Items)
	}
	first, second := doc.Items[0], doc.Items[1]
	if first.Kind != "prompt" || first.Request == nil || !*first.Request {
		t.Fatalf("first item = %+v, want the request", first)
	}
	if !strings.HasPrefix(first.Text, "Fix the flaky report export") {
		t.Fatalf("request text = %q", first.Text)
	}
	if first.ID != "a0000000-0000-4000-8000-000000000001" || first.Time != "2026-11-30T10:00:05.12Z" {
		t.Fatalf("request id=%q time=%q", first.ID, first.Time)
	}
	if second.Request == nil || *second.Request || second.Text != "Also note the fix in the changelog." {
		t.Fatalf("second item = %+v", second)
	}
}

func TestConversationOtherAgent(t *testing.T) {
	src, task, _ := setup(t)
	task.Session.Agent = "codex"
	if doc := src.Conversation(t.Context(), task); doc.Status != "other_agent" {
		t.Fatalf("status = %q", doc.Status)
	}
}

func TestConversationNothingRecorded(t *testing.T) {
	src, task, _ := setup(t)
	task.Session.SessionID = "00000000-0000-4000-8000-000000000000"
	if doc := src.Conversation(t.Context(), task); doc.Status != "nothing_recorded" {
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
	doc := src.Conversation(t.Context(), task)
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
	doc := src.Conversation(t.Context(), task)
	if doc.Status != "unreadable" || !strings.Contains(doc.Error, path) {
		t.Fatalf("status = %q error = %q", doc.Status, doc.Error)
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
