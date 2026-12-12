package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// Transcript lines the mark fixtures end with. Only their kind and subtype
// matter to a mark.
const (
	markPrompt  = `{"type":"user","sessionId":"%s","message":{"content":"do the thing"}}`
	markReply   = `{"type":"assistant","sessionId":"%s","message":{"content":[{"type":"text","text":"done"}]}}`
	markTurnEnd = `{"type":"system","subtype":"turn_duration","sessionId":"%s","durationMs":2100}`
)

// markSession is one session the mark fixtures list: its harness process
// record (pid 0 for none) and the lines its transcript holds.
type markSession struct {
	id, name   string
	pid        int
	status     string
	waitingFor any
	lines      []string
	want       string
}

// writeMarkSession lays out s's instance, transcript and process record in
// the fixture.
func writeMarkSession(t *testing.T, l fixture.Layout, s markSession) fixture.Listed {
	t.Helper()
	instance := filepath.Join(l.Workspace, s.name)
	if err := os.MkdirAll(instance, 0o700); err != nil {
		t.Fatal(err)
	}
	if len(s.lines) > 0 {
		var b strings.Builder
		for _, line := range s.lines {
			b.WriteString(strings.ReplaceAll(line, "%s", s.id))
			b.WriteByte('\n')
		}
		path := transcript.RecordPath(l.ClaudeHome, instance, s.id)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if s.pid != 0 {
		if err := fixture.ProcessRecord(l.ClaudeHome, s.pid, s.id, s.status, s.waitingFor); err != nil {
			t.Fatal(err)
		}
	}
	return fixture.Listed{SessionID: s.id, Name: s.name, InstancePath: instance, Exists: "yes"}
}

// listSessions has the fake niwa list exactly these sessions.
func listSessions(t *testing.T, l fixture.Layout, listed []fixture.Listed) {
	t.Helper()
	doc, err := fixture.SessionListing(l, listed...)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.NiwaDir, "sessions.stdout.txt"), append(doc, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

// marksByName reads the task list and returns each task's mark by name.
func (s started) marksByName(t *testing.T, cred string) map[string]string {
	t.Helper()
	status, body := do(t, "GET", s.base+"api/tasks", "", map[string]string{guard.CredentialHeader: cred})
	if status != 200 {
		t.Fatalf("task list = %d %s", status, body)
	}
	checkSchema(t, body)
	var list pagedata.TaskList
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range list.Tasks {
		out[e.Name] = e.Mark
	}
	t.Logf("marks: %v", out)
	return out
}

func wantMarks(t *testing.T, got map[string]string, sessions []markSession) {
	t.Helper()
	for _, s := range sessions {
		if got[s.name] != s.want {
			t.Errorf("%s is marked %q, want %q", s.name, got[s.name], s.want)
		}
	}
	if len(got) != len(sessions) {
		t.Errorf("%d tasks listed, want %d", len(got), len(sessions))
	}
}

// TestMarks is the step's check: six sessions in the states the harness
// records, marked through GET /api/tasks against the fake niwa. Each read
// starts no program but the niwa listing.
func TestMarks(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	six := []markSession{
		{id: "a1000000-0000-4000-8000-000000000001", name: "mid-turn", pid: 4101, status: "busy",
			lines: []string{markPrompt, markReply}, want: pagedata.MarkWorking},
		{id: "a1000000-0000-4000-8000-000000000002", name: "turn-ended", pid: 4102, status: "idle",
			lines: []string{markPrompt, markReply, markTurnEnd}, want: pagedata.MarkYourTurn},
		{id: "a1000000-0000-4000-8000-000000000003", name: "subagent-running", pid: 4103, status: "busy",
			lines: []string{markPrompt, markReply, markTurnEnd}, want: pagedata.MarkWorking},
		{id: "a1000000-0000-4000-8000-000000000004", name: "permission", pid: 4104, status: "waiting",
			waitingFor: "permission", lines: []string{markPrompt, markReply}, want: pagedata.MarkWorking},
		{id: "a1000000-0000-4000-8000-000000000005", name: "question", pid: 4105, status: "waiting",
			waitingFor: "question", lines: []string{markPrompt, markReply}, want: pagedata.MarkWorking},
		{id: "a1000000-0000-4000-8000-000000000006", name: "stopped",
			lines: []string{markPrompt, markReply, markTurnEnd}, want: pagedata.MarkNotRunning},
	}
	var listed []fixture.Listed
	for _, s := range six {
		listed = append(listed, writeMarkSession(t, l, s))
	}
	listSessions(t, l, listed)

	s := start(t, l, l.NiwaDir)
	cred := s.exchange(t)
	wantMarks(t, s.marksByName(t, cred), six)

	t.Run("an unreadable record", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads a file with no permissions")
		}
		seventh := markSession{id: "a1000000-0000-4000-8000-000000000007", name: "unreadable", pid: 4107,
			status: "busy", lines: []string{markPrompt}, want: pagedata.MarkUnknown}
		listSessions(t, l, append(listed, writeMarkSession(t, l, seventh)))
		record := filepath.Join(l.ClaudeHome, "sessions", "4107.json")
		if err := os.Chmod(record, 0); err != nil {
			t.Fatal(err)
		}
		got := s.marksByName(t, cred)
		// The unreadable record might be any session's, so the one with
		// no record of its own can't be called not running either.
		all := append([]markSession{}, six...)
		all[5].want = pagedata.MarkUnknown
		wantMarks(t, got, append(all, seventh))

		if err := os.Remove(record); err != nil {
			t.Fatal(err)
		}
		listSessions(t, l, listed)
		wantMarks(t, s.marksByName(t, cred), six)
	})

	t.Run("the sessions directory turns unreadable", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads a directory with no permissions")
		}
		dir := filepath.Join(l.ClaudeHome, "sessions")
		if err := os.Chmod(dir, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
		got := s.marksByName(t, cred)
		for _, x := range six {
			if got[x.name] != pagedata.MarkUnknown {
				t.Errorf("%s is marked %q once the records are unreadable, want unknown", x.name, got[x.name])
			}
		}
	})

	for _, c := range retaskCalls(t, l) {
		t.Errorf("reading marks ran niwa %q", c.Args)
	}
}
