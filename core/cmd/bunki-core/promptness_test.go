package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// The promptness limits: how long after the fake niwa or the harness
// records a change the page's reads must show it.
const (
	startedLimit      = 5 * time.Second
	conversationLimit = 10 * time.Second
	markLimit         = 10 * time.Second
	deliveryLimit     = 15 * time.Second
	lineageLimit      = 10 * time.Second
	// waitingLimit is how soon a task shows as Waiting once its record
	// reads waiting; leaving Waiting has markLimit.
	waitingLimit = 5 * time.Second
	// cardLimit is how soon a permission request's card shows once its
	// hook asks, and cardGoneLimit how soon the card of a request answered
	// in the session goes once its record leaves the wait: two readings.
	cardLimit     = 5 * time.Second
	cardGoneLimit = 10 * time.Second
	// declinedGoneLimit is how soon a card goes once a "Decline and send"
	// on it answers delivered.
	declinedGoneLimit = 5 * time.Second
)

// The lineage the promptness test reads while it measures: this many
// workspaces, each with a record of this many entries.
const (
	lineageWorkspaces = 4
	lineageEntries    = 200
)

// promptTasks is how many tasks the promptness test lists.
const promptTasks = 20

// promptSession is the i-th of the promptness test's sessions, busy in its
// turn: its process record says busy and its transcript ends with a reply.
func promptSession(i int) markSession {
	return markSession{
		id:     fmt.Sprintf("%08x-1111-4222-8333-%012x", i, i),
		name:   fmt.Sprintf("prompt-task-%02d", i),
		pid:    5000 + i,
		status: "busy",
		lines:  []string{markPrompt, markReply},
	}
}

// waitFor polls cond every 100 milliseconds until it holds or limit has
// passed since from, and returns how long after from it first held. It
// fails the test at the limit.
func waitFor(t *testing.T, what string, from time.Time, limit time.Duration, cond func() bool) time.Duration {
	t.Helper()
	for {
		if cond() {
			took := time.Since(from)
			t.Logf("%s: %s (limit %s)", what, took.Round(10*time.Millisecond), limit)
			return took
		}
		if time.Since(from) > limit {
			t.Fatalf("%s: not within %s", what, limit)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// TestPromptness lists 20 tasks and measures, against fixed limits, how
// long the page's reads take to show its changes: a started task, a new
// conversation item, a mark change, a task starting and stopping to wait, a
// permission card shown and gone, a card gone after "Decline and send" and
// a held message's delivery. It uses
// bunki-core's own intervals; nothing is shortened for the test.
func TestPromptness(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var sessions []markSession
	var listed []fixture.Listed
	for i := 1; i <= promptTasks; i++ {
		s := promptSession(i)
		sessions = append(sessions, s)
		listed = append(listed, writeMarkSession(t, l, s))
	}
	// Four workspaces, each with a lineage record of 200 entries: the
	// fixture's, holding the 20 tasks, and three more of two sessions each.
	roots := []string{l.Workspace}
	lineage := map[string][]fixture.LineageEntry{
		l.Workspace: {{Session: sessions[1].id, Parent: sessions[0].id}},
	}
	for w := 1; w < lineageWorkspaces; w++ {
		root := filepath.Join(l.Root, fmt.Sprintf("prompt-ws-%d", w))
		parent := markSession{id: fmt.Sprintf("%08x-5555-4666-8777-%012x", w, 1), name: fmt.Sprintf("prompt-ws-%d-parent", w)}
		child := markSession{id: fmt.Sprintf("%08x-5555-4666-8777-%012x", w, 2), name: fmt.Sprintf("prompt-ws-%d-child", w)}
		listed = append(listed, sessionIn(t, l, root, parent), sessionIn(t, l, root, child))
		roots = append(roots, root)
		lineage[root] = []fixture.LineageEntry{{Session: child.id, Parent: parent.id}}
	}
	writeLineage := func(root string) {
		t.Helper()
		entries := append([]fixture.LineageEntry{}, lineage[root]...)
		for i := len(entries); i < lineageEntries; i++ {
			// Sessions niwa no longer lists, which make up most of a record.
			entries = append(entries, fixture.LineageEntry{
				Session: fmt.Sprintf("%08x-9999-4aaa-8bbb-%012x", i, i),
				Parent:  fmt.Sprintf("%08x-9999-4aaa-8bbb-%012x", i-1, i-1),
			})
		}
		setLineage(t, l, root, fixture.LineageAnswer{Stdout: fixture.LineageList(entries...)})
	}
	for _, root := range roots {
		writeLineage(root)
	}
	listSessions(t, l, listed)
	listedTasks := promptTasks + 2*(lineageWorkspaces-1)

	data := filepath.Join(t.TempDir(), "data")
	s, _ := startIn(t, l, l.NiwaDir, data)
	cred := s.exchange(t)
	list := s.list(t, cred)
	if len(list.Tasks) != listedTasks {
		t.Fatalf("%d tasks listed, want %d", len(list.Tasks), listedTasks)
	}

	// While the limits below are measured, every workspace's lineage is read
	// again and again, as the page does on its 5 second tick, only sooner.
	stopReads := make(chan struct{})
	readsDone := make(chan int, 1)
	go func() {
		reads := 0
		for {
			for _, root := range roots {
				select {
				case <-stopReads:
					readsDone <- reads
					return
				default:
				}
				if code, status, err := s.askLineage(cred, root); err == nil && code == 200 && status == pagedata.StatusOK {
					reads++
				}
			}
			select {
			case <-stopReads:
				readsDone <- reads
				return
			case <-time.After(time.Second):
			}
		}
	}()
	t.Cleanup(func() {
		close(stopReads)
		reads := <-readsDone
		if reads < len(roots) {
			t.Errorf("only %d lineage reads answered ok while the limits were measured, want each of the %d workspaces read", reads, len(roots))
		}
		t.Logf("%d lineage reads of %d entries each answered ok while the limits were measured", reads, lineageEntries)
	})
	ids := map[string]string{}
	for _, e := range list.Tasks {
		ids[e.Name] = e.ID
	}

	t.Run("started task listed", func(t *testing.T) {
		res := s.start(t, cred, startBody(t, l.Workspace, "shirabe:work-on", "fix the login redirect", "login-fix"))
		if res.Result != "started" {
			t.Fatalf("start = %+v", res)
		}
		// niwa reports the started task in its listing from now on.
		startedSession := writeMarkSession(t, l, markSession{id: "c4d5e6f7-0a1b-4c2d-9e3f-4a5b6c7d8e9f", name: "login-fix"})
		listSessions(t, l, append(append([]fixture.Listed{}, listed...), startedSession))
		reported := time.Now()
		waitFor(t, "started task listed", reported, startedLimit, func() bool {
			for _, e := range s.list(t, cred).Tasks {
				if e.Name == "login-fix" {
					return true
				}
			}
			return false
		})
	})

	t.Run("conversation item", func(t *testing.T) {
		p := sessions[4]
		id := ids[p.name]
		path := transcript.RecordPath(l.ClaudeHome, filepath.Join(l.Workspace, p.name), p.id)
		const marker = "promptness: the export is fixed"
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		line := strings.ReplaceAll(`{"type":"assistant","sessionId":"%s","message":{"content":[{"type":"text","text":"`+marker+`"}]}}`, "%s", p.id)
		if _, err := f.WriteString(line + "\n"); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		recorded := time.Now()
		waitFor(t, "conversation item shown", recorded, conversationLimit, func() bool {
			var conv pagedata.Conversation
			status, body := do(t, "GET", s.base+"api/tasks/"+id+"/conversation", "", map[string]string{guard.CredentialHeader: cred})
			if status != 200 || json.Unmarshal(body, &conv) != nil {
				t.Fatalf("conversation = %d %s", status, body)
			}
			for _, item := range conv.Items {
				if item.Text == marker {
					return true
				}
			}
			return false
		})
	})

	t.Run("mark change", func(t *testing.T) {
		p := sessions[6]
		if got := s.marksByName(t, cred)[p.name]; got != pagedata.MarkWorking {
			t.Fatalf("%s is marked %q before its turn ends, want working", p.name, got)
		}
		path := transcript.RecordPath(l.ClaudeHome, filepath.Join(l.Workspace, p.name), p.id)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteString(strings.ReplaceAll(markTurnEnd, "%s", p.id) + "\n"); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		if err := fixture.ProcessRecord(l.ClaudeHome, p.pid, p.id, "idle", nil); err != nil {
			t.Fatal(err)
		}
		changed := time.Now()
		waitFor(t, "mark changed to your_turn", changed, markLimit, func() bool {
			return s.marksByName(t, cred)[p.name] == pagedata.MarkYourTurn
		})
	})

	t.Run("waiting and back", func(t *testing.T) {
		p := sessions[10]
		if got := s.marksByName(t, cred)[p.name]; got != pagedata.MarkWorking {
			t.Fatalf("%s is marked %q before it waits, want working", p.name, got)
		}
		if err := fixture.ProcessRecord(l.ClaudeHome, p.pid, p.id, "waiting", "permission prompt"); err != nil {
			t.Fatal(err)
		}
		recorded := time.Now()
		waitFor(t, "task shown as waiting", recorded, waitingLimit, func() bool {
			return s.marksByName(t, cred)[p.name] == pagedata.MarkWaiting
		})
		if err := fixture.ProcessRecord(l.ClaudeHome, p.pid, p.id, "busy", nil); err != nil {
			t.Fatal(err)
		}
		left := time.Now()
		waitFor(t, "task left waiting", left, markLimit, func() bool {
			return s.marksByName(t, cred)[p.name] == pagedata.MarkWorking
		})
	})

	t.Run("permission card", func(t *testing.T) {
		p := sessions[12]
		id := ids[p.name]
		card := func() *pagedata.Card {
			var conv pagedata.Conversation
			status, body := do(t, "GET", s.base+"api/tasks/"+id+"/conversation", "", map[string]string{guard.CredentialHeader: cred})
			if status != 200 || json.Unmarshal(body, &conv) != nil {
				t.Fatalf("conversation = %d %s", status, body)
			}
			return conv.Card
		}
		if err := fixture.ProcessRecord(l.ClaudeHome, p.pid, p.id, "waiting", "permission prompt"); err != nil {
			t.Fatal(err)
		}
		// The harness runs the hook through sh with its own search path;
		// bunki-core read its own when it started.
		t.Setenv("PATH", l.NiwaDir+string(os.PathListSeparator)+"/usr/bin"+string(os.PathListSeparator)+"/bin")
		hook, err := fixture.RunHook(data, l.Root, fixture.HookInput(p.id, "make release"))
		if err != nil {
			t.Fatal(err)
		}
		asked := time.Now()
		waitFor(t, "card shown", asked, cardLimit, func() bool {
			c := card()
			return c != nil && c.Text == "make release"
		})
		// Answered in the session: the record leaves the wait and the
		// hook lingers. The page's refreshes read the task list, and each
		// read is a reading.
		if err := fixture.ProcessRecord(l.ClaudeHome, p.pid, p.id, "busy", nil); err != nil {
			t.Fatal(err)
		}
		left := time.Now()
		waitFor(t, "card gone after an answer in the session (two readings)", left, cardGoneLimit, func() bool {
			s.list(t, cred)
			return card() == nil
		})
		if out, err := hook.Wait(fixture.CardLimit); err != nil || out != "" {
			t.Fatalf("the lingering hook printed %q (%v), want nothing", out, err)
		}
	})

	t.Run("card declined by a message", func(t *testing.T) {
		p := sessions[14]
		id := ids[p.name]
		card := func() *pagedata.Card {
			var conv pagedata.Conversation
			status, body := do(t, "GET", s.base+"api/tasks/"+id+"/conversation", "", map[string]string{guard.CredentialHeader: cred})
			if status != 200 || json.Unmarshal(body, &conv) != nil {
				t.Fatalf("conversation = %d %s", status, body)
			}
			return conv.Card
		}
		if err := fixture.ProcessRecord(l.ClaudeHome, p.pid, p.id, "waiting", "permission prompt"); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", l.NiwaDir+string(os.PathListSeparator)+"/usr/bin"+string(os.PathListSeparator)+"/bin")
		hook, err := fixture.RunHook(data, l.Root, fixture.HookInput(p.id, "make deploy"))
		if err != nil {
			t.Fatal(err)
		}
		waitFor(t, "card shown before Decline and send", time.Now(), cardLimit, func() bool {
			c := card()
			return c != nil && c.Text == "make deploy"
		})
		got := s.message(t, cred, id, "promptness: skip the deploy", "decline")
		answered := time.Now()
		if got["result"] != "delivered" || got["request_declined"] != true {
			t.Fatalf("Decline and send answered %v, want delivered with the request declined", got)
		}
		waitFor(t, "card gone after Decline and send answered delivered", answered, declinedGoneLimit, func() bool {
			return card() == nil
		})
		if out, err := hook.Wait(fixture.CardLimit); err != nil || out != "" {
			t.Fatalf("the declined request's hook printed %q (%v), want nothing", out, err)
		}
	})

	t.Run("held delivery", func(t *testing.T) {
		p := sessions[8]
		id := ids[p.name]
		// The task stays in its turn, so niwa refuses as busy until it
		// accepts; bunki-core tries again on its own interval.
		answerRetask(t, l, fixture.RetaskBusy, 1)
		if got := s.message(t, cred, id, "promptness: and add a test", "hold"); got["result"] != "held" {
			t.Fatalf("hold answered %v, want held", got)
		}
		// Wait for one refused attempt, so the measurement starts just
		// after an attempt: the longest wait the next one can have.
		held := time.Now()
		waitFor(t, "first attempt refused as busy", held, 30*time.Second, func() bool {
			return len(retasks(t, l)) > 0
		})
		answerRetask(t, l, fixture.RetaskDelivered, 0)
		accepted := time.Now()
		waitFor(t, "held message delivered", accepted, deliveryLimit, func() bool {
			for _, e := range s.list(t, cred).Tasks {
				if e.ID == id {
					return e.Held != nil && e.Held.State == pagedata.HeldDelivered
				}
			}
			return false
		})
	})

	t.Run("lineage link", func(t *testing.T) {
		// A session one of the listed tasks started: niwa lists it and its
		// workspace's lineage record names its parent from now on.
		parent := sessions[2]
		child := markSession{id: "e5f6a7b8-1c2d-4e3f-8a4b-5c6d7e8f9a0b", name: "prompt-child"}
		want := pagedata.LineageLink{ID: child.id, Parent: parent.id}
		has := func() bool {
			code, body := s.lineage(t, cred, l.Workspace)
			var doc pagedata.Lineage
			if code != 200 || json.Unmarshal(body, &doc) != nil {
				t.Fatalf("lineage = %d %s", code, body)
			}
			return slices.Contains(doc.Links, want)
		}
		if has() {
			t.Fatal("the link is reported before niwa lists the session")
		}
		lineage[l.Workspace] = append(lineage[l.Workspace], fixture.LineageEntry{Session: child.id, Parent: parent.id})
		writeLineage(l.Workspace)
		if has() {
			t.Fatal("the link is reported for a session niwa doesn't list")
		}
		listSessions(t, l, append(append([]fixture.Listed{}, listed...), writeMarkSession(t, l, child)))
		recorded := time.Now()
		waitFor(t, "session reported under its parent", recorded, lineageLimit, has)
	})
}
