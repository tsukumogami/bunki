package fixture

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// The long conversation reads back as exactly the items it was written as,
// in order, each with its own text.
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
	doc := transcript.Source{Home: l.ClaudeHome}.Conversation(t.Context(), task)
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
