package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// What niwa's refusals around the hand-over share, from its golden files.
const (
	niwaMayBeStopped = " The worker may have been left stopped; it stays resumable with another niwa retask."
	niwaMayHaveActed = " The prompt may already have been acted on: check niwa sessions rs+work-0123abcd --last-message before sending it again."
)

// handOverRefusals are the retask refusals niwa gives once it has begun to
// stop or wake the session, and the one for another session in its instance.
// arrived says that niwa may have handed the message over. The details are
// niwa's own, from internal/cli/testdata/retask_flagless in niwa, but for the
// saved message's, which niwa has no golden file for: that one follows
// internal/cli/retask.go. session-unplaced's is the text planned for
// tsukumogami/niwa#2253, which no niwa release prints yet.
var handOverRefusals = []struct {
	name, word, detail, sentence string
	arrived                      bool
}{
	{
		"wake-unconfirmed", "wake-unconfirmed",
		"retask woke session 11111111-2222-4333-8444-555555555555 but couldn't confirm the same session took the task (Claude Code didn't show it running)." + niwaMayHaveActed,
		wakeUnconfirmed, true,
	},
	{
		"wake-unconfirmed with the message saved", "wake-unconfirmed",
		"the worker is stopped, and Claude Code refused to start session 11111111-2222-4333-8444-555555555555 again because it doesn't trust /work/ws. Claude Code reported saving the task to deliver when the session next starts, so sending it again could deliver it twice. To have it trusted, start Claude Code there once.",
		wakeUnconfirmed, true,
	},
	{
		"woke-with-drift", "woke-with-drift",
		"the wake continued session 11111111-2222-4333-8444-555555555555, but the options Claude Code saved for it afterwards differ from its launch record at --permission-mode (the saved value isn't the recorded one), so retask stopped it again. Dispatch the work again." + niwaMayHaveActed,
		"This session woke with other settings than it was started with, so niwa tried to stop it again. Your message may have arrived, so look at the conversation before sending it again.", true,
	},
	{
		"session-unplaced", "session-unplaced",
		"While retask woke session 11111111-2222-4333-8444-555555555555, session 22222222-2222-4222-8222-222222222222 (short id 22222222) appeared in the same instance, and niwa can't tell whether the wake started it. niwa left it running. You'll find it under that short id in Claude Code's own list of sessions; a list made from niwa's records may not show it. Session 11111111-2222-4333-8444-555555555555 is not seen running. The task may have arrived, so don't send it again before you have looked at both.",
		"niwa found another session beside this one when it tried to wake it with your message, and couldn't confirm that the message arrived. It may have arrived, or it may still arrive when this session next starts. Look at the sessions before sending it again.", true,
	},
	{
		"stop-failed", "stop-failed",
		"Claude Code's stop of session 11111111 failed (exit status 1)." + niwaMayBeStopped,
		"niwa couldn't confirm that this session stopped, so it didn't give it your message. The message wasn't sent, and the session may be stopped.", false,
	},
	{
		"settle-timeout", "settle-timeout",
		"session 11111111-2222-4333-8444-555555555555 still showed a live process 60ms after Claude Code's stop, and a wake before the stop settles starts a copy, so retask didn't wake it." + niwaMayBeStopped,
		"This session took too long to stop, so niwa didn't give it your message. The message wasn't sent, and the session may be stopped.", false,
	},
	{
		"stray-session", "stray-session",
		"another Claude Code session is rooted in the instance (22222222); retask doesn't act on an instance holding a session it didn't dispatch, and leaves that session alone",
		"Another session is using this session's niwa instance, so your message wasn't sent.", false,
	},
}

const wakeUnconfirmed = "niwa tried to wake this session with your message, but couldn't confirm that it arrived. It may have arrived, or it may still arrive when the session next starts, so sending it again could deliver it twice. Look at the conversation first."

// The members planned for niwa's session-unplaced refusal beside its reason and
// detail. bunki reads none of them, and the advice to stop a session must not
// reach the page.
const (
	unplacedAdvice  = "Both may be working on the same task. Look at both in Claude Code now, and stop the one that shouldn't be there."
	unplacedMembers = `,"session":"11111111-2222-4333-8444-555555555555"` +
		`,"other_sessions":[{"session_id":"22222222-2222-4222-8222-222222222222","short_id":"22222222"}]` +
		`,"advice":"` + unplacedAdvice + `"}`
)

// handOverRefusal is the document niwa prints for a refusal with word and
// detail, with the further members session-unplaced has.
func handOverRefusal(t *testing.T, word, detail string) string {
	t.Helper()
	doc := copyRefusal(t, word, detail)
	if word == "session-unplaced" {
		doc = strings.TrimSuffix(doc, "}") + unplacedMembers
	}
	return doc
}

// withoutAdvice checks that doc, which bunki-core served the page, holds
// neither niwa's advice nor its list of the other sessions.
func withoutAdvice(t *testing.T, name, doc string) {
	t.Helper()
	for _, part := range []string{unplacedAdvice, `"advice"`, `"other_sessions"`} {
		if strings.Contains(doc, part) {
			t.Errorf("%s: the page is served %s: %s", name, part, doc)
		}
	}
}

// A message sent now that niwa refuses around the hand-over is answered with
// that word's sentence, niwa's detail and whether it may have arrived, and
// isn't sent again. niwa's advice reaches neither the answer nor the list.
func TestHandOverRefusalOfAMessageSentNow(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := start(t, l, l.NiwaDir)
	cred := s.exchange(t)
	id := s.taskID(t, cred)
	for _, c := range handOverRefusals {
		answerRetask(t, l, handOverRefusal(t, c.word, c.detail), 1)
		got := s.message(t, cred, id, "heron", "now")
		if got["result"] != "refused" || got["reason"] != c.word || got["sentence"] != c.sentence {
			t.Errorf("%s: the send answered %v, want the sentence %q", c.name, got, c.sentence)
		}
		if got["detail"] != c.detail {
			t.Errorf("%s: the detail is %q, want niwa's", c.name, got["detail"])
		}
		if arrived, _ := got["may_have_arrived"].(bool); arrived != c.arrived {
			t.Errorf("%s: may_have_arrived is %v, want %v", c.name, arrived, c.arrived)
		}
		answer, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		withoutAdvice(t, c.name, string(answer))
		status, body := do(t, "GET", s.base+"api/tasks", "", map[string]string{guard.CredentialHeader: cred})
		if status != 200 {
			t.Errorf("%s: the list answered %d", c.name, status)
		}
		withoutAdvice(t, c.name, string(body))
	}
	if n := len(retasks(t, l)); n != len(handOverRefusals) {
		t.Errorf("niwa was asked %d times for %d messages", n, len(handOverRefusals))
	}
}

// A held message niwa refuses around the hand-over is handed back with the
// same and without niwa's advice, and the loop doesn't send it again.
func TestHandOverRefusalOfAHeldMessage(t *testing.T) {
	layouts := make([]fixture.Layout, len(handOverRefusals))
	// All the fixtures come first: a start replaces the PATH they build with.
	for i, c := range handOverRefusals {
		l, err := fixture.Create(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		answerRetask(t, l, handOverRefusal(t, c.word, c.detail), 1)
		layouts[i] = l
	}
	// Every message is held before the first is waited for, so the loops'
	// waits run side by side.
	servers, creds := make([]started, len(layouts)), make([]string, len(layouts))
	for i, c := range handOverRefusals {
		s, stop := startIn(t, layouts[i], layouts[i].NiwaDir, filepath.Join(t.TempDir(), "data"))
		defer stop()
		servers[i], creds[i] = s, s.exchange(t)
		if got := s.message(t, creds[i], s.taskID(t, creds[i]), "heron", "hold"); got["result"] != "held" {
			t.Fatalf("%s: hold answered %v", c.name, got)
		}
	}
	for i, c := range handOverRefusals {
		s, cred := servers[i], creds[i]
		// The fixture's session is idle, so its turn has ended.
		h := s.waitHeld(t, cred, pagedata.HeldReturned, 10*time.Second)
		if h == nil || h.Text != "heron" || h.Reason != c.word || h.Sentence != c.sentence || h.Detail != c.detail {
			t.Errorf("%s: %+v, want heron returned with the sentence %q and niwa's detail", c.name, h, c.sentence)
		}
		status, body := do(t, "GET", s.base+"api/tasks", "", map[string]string{guard.CredentialHeader: cred})
		if arrived := strings.Contains(string(body), `"may_have_arrived":true`); status != 200 || arrived != c.arrived {
			t.Errorf("%s: the list answered %d and may_have_arrived %v, want %v", c.name, status, arrived, c.arrived)
		}
		withoutAdvice(t, c.name, string(body))
	}
	// The loop tries a waiting message again 5 seconds after its last try.
	time.Sleep(7 * time.Second)
	for i, c := range handOverRefusals {
		if n := len(retasks(t, layouts[i])); n != 1 {
			t.Errorf("%s: niwa was asked %d times, want once", c.name, n)
		}
	}
}
