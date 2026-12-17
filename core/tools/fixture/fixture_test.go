package fixture

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// The long conversation reads back as exactly the items it was written as,
// in order, each with its own text, and its latest window as its last
// items.
func TestWriteLongConversation(t *testing.T) {
	root := t.TempDir()
	l := Layout{ClaudeHome: filepath.Join(root, "claude-home"), Instance: filepath.Join(root, "workspace", "inst-1")}
	const n = 500
	if err := l.WriteLongConversation(n); err != nil {
		t.Fatal(err)
	}
	task := tasks.Task{
		Entry:   pagedata.TaskEntry{ID: "d1", Name: TaskName},
		Session: tasks.Session{SessionID: SessionID, InstancePath: l.Instance, Agent: "claude"},
	}
	// The whole record, read from its start: the page reaches it by loading
	// earlier messages until there are none.
	doc := transcript.Source{Home: l.ClaudeHome}.Conversation(t.Context(), task, pagedata.ConversationWindow{Mode: pagedata.WindowFrom, At: 0})
	if doc.Status != pagedata.StatusOK {
		t.Fatalf("status %q, error %q", doc.Status, doc.Error)
	}
	if len(doc.Items) != n {
		t.Fatalf("got %d items, want %d", len(doc.Items), n)
	}
	for i, item := range doc.Items {
		want := LongItemText(i+1, n)
		if item.Text != want {
			t.Fatalf("item %d reads %q, want %q", i+1, item.Text, want)
		}
		wantKind := pagedata.KindPrompt
		if i%2 == 1 {
			wantKind = pagedata.KindClosing
		}
		if item.Kind != wantKind {
			t.Fatalf("item %d is a %s, want %s", i+1, item.Kind, wantKind)
		}
	}
}

func TestLongConversationLatestWindow(t *testing.T) {
	root := t.TempDir()
	l := Layout{ClaudeHome: filepath.Join(root, "claude-home"), Instance: filepath.Join(root, "workspace", "inst-1")}
	const n = 500
	if err := l.WriteLongConversation(n); err != nil {
		t.Fatal(err)
	}
	task := tasks.Task{
		Entry:   pagedata.TaskEntry{ID: "d1", Name: TaskName},
		Session: tasks.Session{SessionID: SessionID, InstancePath: l.Instance, Agent: "claude"},
	}
	doc := transcript.Source{Home: l.ClaudeHome}.Conversation(t.Context(), task, pagedata.ConversationWindow{})
	if doc.Status != pagedata.StatusOK || !doc.Earlier || len(doc.Items) != pagedata.DefaultWindow {
		t.Fatalf("status %q, %d items, earlier %v; want ok, %d items and earlier", doc.Status, len(doc.Items), doc.Earlier, pagedata.DefaultWindow)
	}
	for i, item := range doc.Items {
		if want := LongItemText(n-pagedata.DefaultWindow+i+1, n); item.Text != want {
			t.Fatalf("window item %d reads %q, want %q", i, item.Text, want)
		}
	}
}

func TestWriteLongConversationRefusesAnOddCount(t *testing.T) {
	l := Layout{ClaudeHome: t.TempDir(), Instance: t.TempDir()}
	if err := l.WriteLongConversation(499); err == nil {
		t.Fatal("an odd item count was accepted")
	}
}

// A cleanup call passes only as exactly `cleanup --json -- <id>` for a
// session the fixture answers, from the workspace folder; planted calls with
// an extra flag, another id or another folder fail.
func TestCheckCleanupCall(t *testing.T) {
	root := t.TempDir()
	l := Layout{Workspace: filepath.Join(root, "workspace")}
	for _, id := range []string{RemovedSessionID, RefusedRemovalID} {
		if err := CheckCleanupCall(l, Call{Args: []string{"cleanup", "--json", "--", id}, Dir: l.Workspace}); err != nil {
			t.Errorf("the cleanup of %s failed: %v", id, err)
		}
	}
	for name, c := range map[string]Call{
		"an extra flag":       {Args: []string{"cleanup", "--json", "--discard-unpushed", "--", RemovedSessionID}, Dir: l.Workspace},
		"a trailing flag":     {Args: []string{"cleanup", "--json", "--", RemovedSessionID, "--force"}, Dir: l.Workspace},
		"no --json":           {Args: []string{"cleanup", "--", RemovedSessionID}, Dir: l.Workspace},
		"another id":          {Args: []string{"cleanup", "--json", "--", "other-session"}, Dir: l.Workspace},
		"two ids":             {Args: []string{"cleanup", "--json", "--", RemovedSessionID, RefusedRemovalID}, Dir: l.Workspace},
		"another folder":      {Args: []string{"cleanup", "--json", "--", RemovedSessionID}, Dir: root},
		"the instance folder": {Args: []string{"cleanup", "--json", "--", RemovedSessionID}, Dir: filepath.Join(l.Workspace, "inst-1")},
	} {
		err := CheckCleanupCall(l, c)
		if err == nil {
			t.Errorf("planted %s passed", name)
			continue
		}
		if !strings.Contains(err.Error(), "cleanup") {
			t.Errorf("planted %s: %v doesn't name the cleanup", name, err)
		}
		t.Logf("planted %s: %v", name, err)
	}
}

// The koto call check admits the steps listing and the plain one only, and
// a plain one only right after a steps one from the same folder.
func TestKotoCallsProblem(t *testing.T) {
	const inst = "/w/inst-1"
	steps := Call{Args: []string{"session", "list", "--steps", "--execution-dir", inst}, Dir: inst, At: time.Now()}
	plain := Call{Args: []string{"session", "list", "--execution-dir", inst}, Dir: inst, At: time.Now()}
	other := plain
	other.Dir = "/w/inst-2"
	stepsElsewhere := steps
	stepsElsewhere.Dir = "/w/inst-2"
	stepsAfter := Call{Args: []string{"session", "list", "--execution-dir", inst, "--steps"}, Dir: inst}
	for name, calls := range map[string][]Call{
		"one read":          {steps, plain},
		"two reads":         {steps, plain, steps, plain},
		"a steps read kept": {steps, steps, plain},
	} {
		if err := kotoCallsProblem(calls, inst); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, calls := range map[string][]Call{
		"no call":                        nil,
		"no plain listing":               {steps},
		"a plain listing alone":          {plain},
		"a plain listing first":          {plain, steps},
		"two plain listings in a row":    {steps, plain, plain},
		"a plain listing from elsewhere": {steps, other},
		"a steps listing from elsewhere": {stepsElsewhere, plain},
		"--steps after the folder":       {stepsAfter, plain},
	} {
		if err := kotoCallsProblem(calls, inst); err == nil {
			t.Errorf("%s: no problem reported", name)
		}
	}
}
