package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// egretSession is the second session TestRefusalsAndDeclined lists.
const egretSession = "b2000000-0000-4000-8000-000000000002"

// niwaFile writes one of the fake niwa's answer files.
func niwaFile(t *testing.T, l fixture.Layout, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(l.NiwaDir, name), []byte(content+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// byName returns the listed task named name.
func byName(t *testing.T, list pagedata.TaskList, name string) pagedata.TaskEntry {
	t.Helper()
	for _, e := range list.Tasks {
		if e.Name == name {
			return e
		}
	}
	t.Fatalf("no task named %s in %+v", name, list.Tasks)
	return pagedata.TaskEntry{}
}

// TestRefusalsAndDeclined is the step's core check, against the fake niwa
// listing two tasks. A send niwa refuses with unknown-target reads the
// sentence for it, and from then on the task list shows that task, and only
// that one, as unable to take messages. A send to the other task that niwa
// delivers with a declined call naming no tool shows "an unnamed tool".
func TestRefusalsAndDeclined(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	listSessions(t, l, []fixture.Listed{
		{SessionID: fixture.SessionID, Name: "heron-task", InstancePath: l.Instance, Exists: "yes"},
		{SessionID: egretSession, Name: "egret-task", InstancePath: l.Instance, Exists: "yes"},
	})
	// The fake niwa picks its answer by the message, the retask's last
	// argument.
	niwaFile(t, l, "retask.heron.stdout.txt",
		`{"schema":"niwa.refusal/v1","command":"retask","reason":"unknown-target","detail":"no session <i>x</i>"}`)
	niwaFile(t, l, "retask.heron.exit.txt", "1")
	niwaFile(t, l, "retask.egret.stdout.txt",
		`{"schema":"niwa.retask/v1","declined":[{"tool":"Bash","label":"run the tests"},{"label":"ask the user"}]}`)

	s := start(t, l, l.NiwaDir)
	cred := s.exchange(t)
	before := s.list(t, cred)
	heron, egret := byName(t, before, "heron-task"), byName(t, before, "egret-task")
	if !heron.CanMessage || !egret.CanMessage {
		t.Fatalf("before any send: %+v", before.Tasks)
	}

	got := s.message(t, cred, heron.ID, "heron", "now")
	if got["result"] != "refused" || got["reason"] != "unknown-target" ||
		got["sentence"] != "niwa no longer knows this session, so it can't take messages." || got["detail"] != "no session <i>x</i>" {
		t.Fatalf("the heron send answered %v", got)
	}
	t.Logf("heron send: %v", got["sentence"])

	status, body := do(t, "GET", s.base+"api/tasks", "", map[string]string{guard.CredentialHeader: cred})
	if status != 200 {
		t.Fatalf("task list = %d %s", status, body)
	}
	checkSchema(t, body)
	after := s.list(t, cred)
	heron, egret = byName(t, after, "heron-task"), byName(t, after, "egret-task")
	if heron.CanMessage || heron.MessageReason != "unknown-target" ||
		heron.MessageSentence != "niwa no longer knows this session, so it can't take messages." {
		t.Fatalf("after the refusal heron is %+v, want can_message false with the unknown-target sentence", heron)
	}
	if !egret.CanMessage || egret.MessageReason != "" {
		t.Fatalf("after heron's refusal egret is %+v, want can_message true", egret)
	}
	t.Logf("task list: heron can_message=%v, egret can_message=%v", heron.CanMessage, egret.CanMessage)

	got = s.message(t, cred, egret.ID, "egret", "now")
	declined, _ := got["declined"].([]any)
	if got["result"] != "delivered" || len(declined) != 2 {
		t.Fatalf("the egret send answered %v", got)
	}
	tools := []string{}
	for _, d := range declined {
		m, _ := d.(map[string]any)
		tools = append(tools, m["tool"].(string)+" ("+m["label"].(string)+")")
	}
	if strings.Join(tools, ", ") != "Bash (run the tests), an unnamed tool (ask the user)" {
		t.Fatalf("declined calls %q", tools)
	}
	t.Logf("egret send declined: %s", strings.Join(tools, ", "))

	calls := retaskCalls(t, l)
	if len(calls) != 2 || calls[0].Args[len(calls[0].Args)-2] != fixture.SessionID || calls[1].Args[len(calls[1].Args)-2] != egretSession {
		t.Fatalf("niwa calls %+v", calls)
	}
}
