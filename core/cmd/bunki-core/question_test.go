package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// TestEndToEndQuestion runs the plugin's own hook command for a question, as
// the harness would, against the test-built bunki-core: with no conversation
// open, or one read by a page that doesn't say it draws questions, the hook ends
// at once with no output; with one open that does, the question shows,
// closing it ends the hook with no output, and picking an option prints the
// call's input with the answer in it. No real Claude Code runs, so that it
// takes that output isn't shown here.
func TestEndToEndQuestion(t *testing.T) {
	// The race detector otherwise keeps each hook a second at its exit.
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	data := handOffDir(t)
	core := startTestCore(t, l, data, "")
	cred := core.s.exchange(t)
	c := fixture.Client{Base: core.s.base, Origin: core.s.origin, Credential: cred}
	id := core.s.taskID(t, cred)
	const asked = `{"questions":[{"question":"Which one?","header":"Pick","options":[{"label":"A <b>"},{"label":"B"}],"multiSelect":false}]}`
	hook := func() *fixture.Hook {
		t.Helper()
		h, err := fixture.RunHook(data, l.Root, []byte(`{"session_id":"`+fixture.SessionID+`","hook_event_name":"PermissionRequest","tool_name":"AskUserQuestion","tool_input":`+asked+`}`))
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	read := func(from string) (doc pagedata.Conversation) {
		t.Helper()
		if err := c.Do("GET", "api/tasks/"+id+"/conversation"+from, "", &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	shows := func(from string) *pagedata.Question {
		t.Helper()
		deadline := time.Now().Add(fixture.CardLimit)
		for time.Now().Before(deadline) {
			if q := read(from).Question; q != nil {
				return q
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("the question doesn't show")
		return nil
	}

	// atOnce checks the question is let go with no wait a person would notice: a
	// hook that waits out its first-word limit takes 2 seconds. A busy machine can
	// slow one run, so the fastest of three counts.
	atOnce := func(what string) {
		t.Helper()
		fastest := time.Hour
		for range 3 {
			fastest = min(fastest, waitHook(t, hook(), 5*time.Second, what))
		}
		if fastest >= 900*time.Millisecond {
			t.Fatalf("%s: the hook took %s at its fastest, want it to end at once", what, fastest)
		}
	}

	doc := read("")
	atOnce("with no conversation open")

	from := "?from=" + doc.Start
	read(from)
	atOnce("read by a page that draws no questions")
	if q := read(from).Question; q != nil {
		t.Fatalf("shows %+v to a page that draws no questions", q)
	}

	from += "&questions=1"
	read(from)
	h := hook()
	q := shows(from)
	if status, body, err := c.Answer(id, q.ID, "deny"); err != nil || status != 200 {
		t.Fatalf("closing it = %d %s (%v)", status, body, err)
	}
	waitHook(t, h, 5*time.Second, "closed")

	h = hook()
	q = shows(from)
	var applied struct{ Applied bool }
	if err := c.Do("POST", "api/tasks/"+id+"/requests/"+q.ID, `{"answer":"choose","picks":[{"question":0,"options":[0]}]}`, &applied); err != nil || !applied.Applied {
		t.Fatalf("the answer applied %v (%v)", applied.Applied, err)
	}
	out, err := h.Wait(5 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		HookSpecificOutput struct {
			HookEventName string
			Decision      struct {
				Behavior     string
				UpdatedInput struct {
					Questions []struct{ Question string }
					Answers   map[string]string
				}
			}
		}
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("the hook printed %q: %v", out, err)
	}
	d := got.HookSpecificOutput.Decision
	if got.HookSpecificOutput.HookEventName != "PermissionRequest" || d.Behavior != "allow" || len(d.UpdatedInput.Questions) != 1 ||
		len(d.UpdatedInput.Answers) != 1 || d.UpdatedInput.Answers["Which one?"] != "A <b>" || strings.Count(out, "\n") != 1 {
		t.Fatalf("the hook printed %q", out)
	}
}

// TestEndToEndQuestionWithoutARecord asks a question of a session that has just
// started, so that it has no record and no read of its conversation has a window
// to name. A read that doesn't say the page draws questions has none held for
// it, and the first read that does is enough for the question to show.
func TestEndToEndQuestionWithoutARecord(t *testing.T) {
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(transcript.RecordPath(l.ClaudeHome, l.Instance, fixture.SessionID)); err != nil {
		t.Fatal(err)
	}
	data := handOffDir(t)
	core := startTestCore(t, l, data, "")
	cred := core.s.exchange(t)
	c := fixture.Client{Base: core.s.base, Origin: core.s.origin, Credential: cred}
	id := core.s.taskID(t, cred)
	hook := func() *fixture.Hook {
		t.Helper()
		h, err := fixture.RunHook(data, l.Root, []byte(`{"session_id":"`+fixture.SessionID+`","hook_event_name":"PermissionRequest","tool_name":"AskUserQuestion","tool_input":{"questions":[{"question":"Which one?","options":[{"label":"A"},{"label":"B"}]}]}}`))
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	read := func(query string) (doc pagedata.Conversation) {
		t.Helper()
		if err := c.Do("GET", "api/tasks/"+id+"/conversation"+query, "", &doc); err != nil {
			t.Fatal(err)
		}
		if doc.Status != pagedata.StatusNothingRecorded || doc.Start != "" {
			t.Fatalf("the session has a record: status %q, start %q", doc.Status, doc.Start)
		}
		return doc
	}

	read("")
	waitHook(t, hook(), 5*time.Second, "read by a page that draws no questions")
	if q := read("").Question; q != nil {
		t.Fatalf("shows %+v to a page that draws no questions", q)
	}

	read("?questions=1")
	h := hook()
	// These reads don't say that the page draws questions, so that only the one
	// before the question counts.
	var q *pagedata.Question
	for deadline := time.Now().Add(fixture.CardLimit); q == nil; q = read("").Question {
		if time.Now().After(deadline) {
			t.Fatal("a question raised after the page's first read goes back to the session at once")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if status, body, err := c.Answer(id, q.ID, "deny"); err != nil || status != 200 {
		t.Fatalf("closing it = %d %s (%v)", status, body, err)
	}
	waitHook(t, h, 5*time.Second, "closed")
}
