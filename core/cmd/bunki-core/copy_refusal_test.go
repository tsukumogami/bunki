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

// What niwa's copy refusals share, from its golden files.
const (
	niwaCopyStarted = "Claude Code started a copy of session 11111111-2222-4333-8444-555555555555"
	niwaLostOptions = " The copy saved its launch without --permission-mode, --name and --settings (or with another value), so it doesn't run as the worker does."
	niwaActedOn     = " The prompt may already have been acted on: check niwa sessions rs+work-0123abcd --last-message before sending it again. Claude Code printed on the wake, quoted as data: \"note: session 11111111 could not be continued, so this started a copy as c0de0001. `claude attach 11111111` opens the original.\"."
)

// copyRefusals are the retask refusals that leave it open whether the
// message arrived, each with niwa's own detail, from
// internal/cli/testdata/retask_flagless in niwa, its lines joined with "; "
// as the --json document joins them. Each tells a person to remove, stop or
// wake a session.
var copyRefusals = []struct{ word, detail, sentence string }{
	{
		"copy-left",
		niwaCopyStarted + " instead of continuing it, and retask could not remove it (Claude Code's removal failed on it)." + niwaLostOptions +
			" No niwa command reaches a copy, which has no session record, so a person stops and removes it in Claude Code:; short id c0de0001; The worker may have been left stopped; it stays resumable with another niwa retask." + niwaActedOn,
		"niwa couldn't confirm that this session took your message, so bunki can't tell whether it arrived. Look at the conversation before sending it again.",
	},
	{
		"copy-started",
		niwaCopyStarted + ", short id c0de0001, instead of continuing it, and retask removed the copy. The worker itself is left stopped; niwa retask rs+work-0123abcd <prompt> wakes it in place." + niwaLostOptions + niwaActedOn,
		"niwa reported that a copy of this session started and was removed, so bunki can't tell whether your message arrived. Look at the conversation before sending it again.",
	},
	{
		"copy-kept",
		niwaCopyStarted + " instead of continuing it. retask stopped the copy with short id c0de0001 and left it in place, because removing it would delete its job directory ($HOME/claude-config/jobs/c0de0001), which holds work niwa didn't find anywhere else: job:tmp/copywork: untracked files: notes.txt. First save what is worth keeping there: commit and push it, or copy it somewhere else. Then a person removes the session in Claude Code (short id c0de0001); no niwa command reaches it, since it has no session record." + niwaLostOptions +
			" The worker itself is left stopped; niwa retask rs+work-0123abcd <prompt> wakes it in place. While a kept copy is still there, niwa retask refuses the worker with stray-session." + niwaActedOn,
		"niwa reported that it stopped a copy of this session and kept its files, so bunki can't tell whether your message arrived. Look at the conversation before sending it again.",
	},
}

// copyRefusal is the document niwa prints for reason with detail.
func copyRefusal(t *testing.T, reason, detail string) string {
	t.Helper()
	doc, err := json.Marshal(map[string]string{"schema": "niwa.refusal/v1", "command": "retask", "reason": reason, "detail": detail})
	if err != nil {
		t.Fatal(err)
	}
	return string(doc)
}

// A message sent now that niwa refuses with one of the copy words is
// answered with that word's sentence and none of niwa's detail, and isn't sent
// again.
func TestCopyRefusalOfAMessageSentNow(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := start(t, l, l.NiwaDir)
	cred := s.exchange(t)
	id := s.taskID(t, cred)
	for _, c := range copyRefusals {
		answerRetask(t, l, copyRefusal(t, c.word, c.detail), 1)
		got := s.message(t, cred, id, "heron", "now")
		if got["result"] != "refused" || got["reason"] != c.word || got["sentence"] != c.sentence {
			t.Errorf("%s: the send answered %v, want the sentence %q", c.word, got, c.sentence)
		}
		if d, _ := got["detail"].(string); d != "" {
			t.Errorf("%s: niwa's detail is shown: %q", c.word, d)
		}
	}
	if n := len(retasks(t, l)); n != len(copyRefusals) {
		t.Errorf("niwa was asked %d times for %d messages", n, len(copyRefusals))
	}
}

// A held message niwa refuses with one of the copy words is handed back with
// that word's sentence and none of niwa's detail, also when it's read back
// from a file that holds the detail, and the loop doesn't send it again.
func TestCopyRefusalOfAHeldMessage(t *testing.T) {
	type run struct {
		l        fixture.Layout
		data, id string
		stop     func()
	}
	runs := make([]run, len(copyRefusals))
	check := func(when string, i int, s started, cred string, h *pagedata.Held) {
		t.Helper()
		c := copyRefusals[i]
		if h == nil || h.State != pagedata.HeldReturned || h.Text != "heron" || h.Reason != c.word || h.Sentence != c.sentence {
			t.Errorf("%s: %s: %+v, want heron returned with the sentence %q", c.word, when, h, c.sentence)
		}
		if h != nil && h.Detail != "" {
			t.Errorf("%s: %s: niwa's detail is shown: %q", c.word, when, h.Detail)
		}
		status, body := do(t, "GET", s.base+"api/tasks", "", map[string]string{guard.CredentialHeader: cred})
		if status != 200 || strings.Contains(string(body), "c0de0001") {
			t.Errorf("%s: %s: the list names the copy: %d %s", c.word, when, status, body)
		}
	}
	// All the fixtures come first: a start replaces the PATH they build with.
	for i, c := range copyRefusals {
		l, err := fixture.Create(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		answerRetask(t, l, copyRefusal(t, c.word, c.detail), 1)
		runs[i].l = l
	}
	for i, c := range copyRefusals {
		l, data := runs[i].l, filepath.Join(t.TempDir(), "data")
		s, stop := startIn(t, l, l.NiwaDir, data)
		cred := s.exchange(t)
		id := s.taskID(t, cred)
		if got := s.message(t, cred, id, "heron", "hold"); got["result"] != "held" {
			t.Fatalf("%s: hold answered %v", c.word, got)
		}
		// The fixture's session is idle, so its turn has ended.
		check("handed back", i, s, cred, s.waitHeld(t, cred, pagedata.HeldReturned, 10*time.Second))
		runs[i] = run{l, data, id, stop}
	}

	// The loop tries a waiting message again 5 seconds after its last try.
	time.Sleep(7 * time.Second)
	for i, r := range runs {
		c := copyRefusals[i]
		if n := len(retasks(t, r.l)); n != 1 {
			t.Errorf("%s: niwa was asked %d times, want once", c.word, n)
		}
		r.stop()
		// The file has to hold the detail, or the restart shows nothing.
		if m := readHeld(t, r.data, r.id); m["detail"] != c.detail {
			t.Fatalf("%s: the file's detail is %q, want niwa's", c.word, m["detail"])
		}
		s, stop := startIn(t, r.l, r.l.NiwaDir, r.data)
		cred := s.exchange(t)
		check("after a restart", i, s, cred, s.held(t, cred))
		stop()
	}
}
