package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// lastCall is the id the page has for the last call of a conversation's items.
func lastCall(t *testing.T, items []pagedata.Item) string {
	t.Helper()
	for i := len(items) - 1; i >= 0; i-- {
		if l := items[i].List; len(l) > 0 {
			return l[len(l)-1].ID
		}
	}
	t.Fatalf("no call in %d items", len(items))
	return ""
}

// open has a window show the session's conversation until the test ends, and
// returns once the conversation is there.
func (h agentHome) open(t *testing.T) *feedReader {
	t.Helper()
	feed := h.s.feed(t, h.cred, window("", convTaskID))
	feed.until("the conversation's entry", func(l feedLineOf) bool { _, ok := l.Talks["talk/"+convTaskID]; return ok })
	return feed
}

func (h agentHome) call(t *testing.T, id, query string) (pagedata.CallText, string) {
	t.Helper()
	var doc pagedata.CallText
	body := h.fetch(t, "/calls/"+id+query, "bunki.call.v1.json", &doc)
	return doc, string(body)
}

// TestEndToEndCallText asks a built bunki-core, named by BUNKI_CORE_BIN, for the text
// of a session's call and of one its agent made, and again once the record is gone.
func TestEndToEndCallText(t *testing.T) {
	bin := os.Getenv("BUNKI_CORE_BIN")
	if bin == "" {
		t.Skip("set BUNKI_CORE_BIN to a built bunki-core to run the end-to-end test")
	}
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const at = "2026-11-30T10:00:00Z"
	listed := writeMarkSession(t, l, markSession{id: fixture.SessionID, name: "calls"})
	listSessions(t, l, []fixture.Listed{listed})
	record := transcript.RecordPath(l.ClaudeHome, filepath.Join(l.Workspace, "calls"), fixture.SessionID)
	agents := filepath.Join(strings.TrimSuffix(record, ".jsonl"), "subagents")
	if err := os.MkdirAll(agents, 0o700); err != nil {
		t.Fatal(err)
	}
	for path, lines := range map[string][]byte{
		record: recordLines(t, personLine("p1", at, "Say it."),
			toolLine("a1", at, "Bash", map[string]any{"command": "echo hello"}), resultLine("a1", at, "hello")),
		filepath.Join(agents, "agent-one.jsonl"): recordLines(t, of("one", recordLine("user", "b0", at, "Look.")),
			of("one", toolLine("b1", at, "Bash", map[string]any{"command": "echo there"})), of("one", resultLine("b1", at, "there"))),
	} {
		if err := os.WriteFile(path, lines, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	_, c, _, _ := startCore(t, bin, l)
	var list pagedata.TaskList
	if err := c.Do("GET", "api/tasks", "", &list); err != nil || len(list.Tasks) != 1 {
		t.Fatalf("the sessions are %+v: %v", list.Tasks, err)
	}
	id := list.Tasks[0].ID
	feed := started{base: c.Base, origin: c.Origin}.feed(t, c.Credential, window(l.Workspace, id))
	feed.until("the conversation's entry", func(l feedLineOf) bool { _, ok := l.Talks["talk/"+id]; return ok })

	var talk pagedata.Conversation
	if err := c.Do("GET", "api/tasks/"+id+"/conversation", "", &talk); err != nil {
		t.Fatal(err)
	}
	var agent pagedata.AgentConversation
	if err := c.Do("GET", "api/tasks/"+id+"/agents/one/conversation", "", &agent); err != nil {
		t.Fatal(err)
	}
	own, its := lastCall(t, talk.Items), lastCall(t, agent.Items)+"?agent=one"
	want := func(call, status, command, result string) {
		t.Helper()
		var doc pagedata.CallText
		if err := c.Do("GET", "api/tasks/"+id+"/calls/"+call, "", &doc); err != nil {
			t.Fatal(err)
		}
		gave, said := "", ""
		if doc.Input != nil {
			gave = doc.Input.Parts[0].Text
		}
		if doc.Result != nil {
			said = doc.Result.Head
		}
		if doc.Status != status || gave != command || said != result {
			t.Errorf("the call %s is %q, given %q, and answered %q, want %q, %q and %q", call, doc.Status, gave, said, status, command, result)
		}
	}
	want(own, pagedata.CallTextOK, "echo hello", "hello")
	want(its, pagedata.CallTextOK, "echo there", "there")
	if err := os.Remove(filepath.Join(agents, "agent-one.jsonl")); err != nil {
		t.Fatal(err)
	}
	want(its, pagedata.CallTextRecordGone, "", "")
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	want(own, pagedata.CallTextRecordGone, "", "")
}

// With a record of 256 MiB a call's text is answered within a second when the record
// only grew, for its latest part and its first, and within 10 when it was rewritten.
func TestConversationSpeedOfACall(t *testing.T) {
	if raceDetector {
		t.Skip("timed only without the race detector")
	}
	const size = 256 << 20
	// The filler's calls have the same ids each time, and the first and last don't.
	filler, _ := bigRecord(t, 8<<20)
	turn := func(id string) []byte {
		const at = "2026-11-30T10:00:00Z"
		return recordLines(t, personLine("p-"+id, at, "Say it."),
			toolLine(id, at, "Bash", map[string]any{"command": "echo " + id}), resultLine(id, at, id), textLine("t-"+id, at, "Said."))
	}
	h := newAgentHome(t, nil)
	// write lays out a record that starts with first and ends with last.
	write := func(first, last []byte) {
		t.Helper()
		f, err := os.Create(h.record)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		out := bufio.NewWriter(f)
		written := len(first) + len(last)
		_, _ = out.Write(first)
		for ; written+len(filler) <= size; written += len(filler) {
			_, _ = out.Write(filler)
		}
		_, _ = out.Write(last)
		if err := out.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	write(turn("early"), turn("late"))
	h.open(t)
	ids := map[string]string{}
	var latest, first pagedata.Conversation
	h.fetch(t, "/conversation", "bunki.conversation.v1.json", &latest)
	ids["late"] = lastCall(t, latest.Items)
	h.fetch(t, fmt.Sprintf("/conversation?before=%d", len(turn("early"))), "bunki.conversation.v1.json", &first)
	ids["early"] = lastCall(t, first.Items)

	within := func(when string, limit time.Duration) {
		t.Helper()
		for _, use := range []string{"early", "late"} {
			began := time.Now()
			doc, body := h.call(t, ids[use], "")
			took := time.Since(began)
			t.Logf("%s, the %s call after %s", when, use, took)
			if doc.Status != pagedata.CallTextOK || doc.Result.Head != use {
				t.Fatalf("%s, the %s call is %s", when, use, body)
			}
			if took >= limit {
				t.Errorf("%s, the %s call took %s, want under %s", when, use, took, limit)
			}
		}
	}
	f, err := os.OpenFile(h.record, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write(turn("more")); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	within("with the record grown", time.Second)
	// Each call is further on than it was: the first at the end, where the whole
	// record is read to find it, and the last just past it.
	write(turn("other"), append(turn("early"), turn("late")...))
	within("with the record rewritten", 10*time.Second)
}
