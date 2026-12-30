package main

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	bunkiheld "github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// buildCore builds the bunki-core the runs below start, once for all of them.
func buildCore(t *testing.T) string {
	t.Helper()
	root, err := fixture.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "bunki-core")
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./core/cmd/bunki-core")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("bunki-core didn't build: %v\n%s", err, out)
	}
	return bin
}

// TestRun takes the stand-in session through whole runs, each with a
// bunki-core built from this checkout and the plugin's own hook.
func TestRun(t *testing.T) {
	bin := buildCore(t)
	withCore := func(t *testing.T) *bench {
		b := newBench(t)
		b.coreBin = bin
		return b
	}
	finished := func(t *testing.T, b *bench, code, want int) {
		t.Helper()
		if code != want {
			t.Errorf("exit %d, want %d; it printed:\n%s", code, want, b.out)
		}
		b.onlyOurs()
		b.quietOnceStopped()
		// quietOnceStopped knows a start by this call, so one has to be there.
		// The run itself asks for niwa's version too, but not from /.
		probed := false
		for _, c := range b.calls() {
			probed = probed || c.Kind == fixture.RunProbe && c.Dir == "/"
		}
		if !probed {
			t.Error("no start of bunki-core shows in niwa's calls")
		}
		if len(b.verbs("stop")) != 1 || len(b.verbs("cleanup")) != 1 {
			t.Errorf("the session was stopped %d times and cleaned up %d times, want one of each", len(b.verbs("stop")), len(b.verbs("cleanup")))
		}
		if _, err := os.Stat(b.work); !os.IsNotExist(err) {
			t.Errorf("the run's folder is still there (%v)", err)
		}
	}
	// failed checks the record: these entries failed with these words in
	// their reasons, and every other passed.
	failed := func(t *testing.T, b *bench, want map[string]string) {
		t.Helper()
		record := b.record()
		for _, id := range covered() {
			line := lineOf(record, "- "+id+": ")
			if why, ok := want[id]; ok {
				if !strings.HasPrefix(line, "- "+id+": fail (") || !strings.Contains(line, why) {
					t.Errorf("the record says %q, want %s failed over %q", line, id, why)
				}
			} else if line != "- "+id+": pass" {
				t.Errorf("the record says %q, want %s passed; it printed:\n%s", line, id, b.out)
			}
		}
	}
	// removal checks the record's line on the removal, and that a session that
	// stays is named in the output too.
	removal := func(t *testing.T, b *bench, want string) {
		t.Helper()
		if line := lineOf(b.record(), "- removal: "); line != "- removal: "+want {
			t.Errorf("the record says %q, want %q; it printed:\n%s", line, want, b.out)
		}
		out, left := b.out.String(), strings.HasPrefix(want, "not removed")
		if stays := "the session may still be there: its id is " + sessionID + ", and niwa lists it under a name that starts with " +
			listedStart(b.name(t)) + "\n"; !strings.Contains(out, "removal: "+want+"\n") || strings.Contains(out, stays) != left {
			t.Errorf("it printed:\n%s\nwant %q, and the session named as left: %v", out, want, left)
		}
	}

	t.Run("every step passes", func(t *testing.T) {
		b := withCore(t)
		// The stand-in niwa makes no folder for the session it starts, and
		// bunki-core asks koto for the steps only of a folder that's there.
		if err := os.Mkdir(b.instancePath(), 0o700); err != nil {
			t.Fatal(err)
		}
		// The question stays on the card for a moment only, but is read as often
		// as the real run needs it to be: bunki forgets the conversation in time.
		b.lim.stand, b.lim.lapse = 2*time.Second, defaults.lapse
		s := b.play(&standIn{})
		finished(t, b, b.run(context.Background()), 0)
		failed(t, b, nil)
		removal(t, b, "removed")
		if !slices.Equal(s.left, []string{""}) {
			t.Errorf("the hook of the second question printed %q, want it to end once and with nothing", s.left)
		}
		// The two commands of the first turn are allowed. Of those asked for by
		// message, the first and third are, and the second is denied. The fourth is
		// declined by a message, which ends its hook with no answer or none.
		var words []string
		for _, answer := range s.answers {
			for _, word := range []string{"allow", "deny"} {
				if strings.Contains(answer, `"`+word+`"`) {
					words = append(words, word)
				}
			}
		}
		if !slices.Equal(words, []string{"allow", "allow", "allow", "deny", "allow"}) {
			t.Errorf("the requests were answered %q", s.answers)
		}
		acceptedByTheCheck(t, b)
		for _, private := range []string{b.work, b.l.Root, b.name(t), sessionID, caller} {
			if strings.Contains(b.record(), private) {
				t.Errorf("the record holds %q", private)
			}
		}
		if out := b.out.String(); strings.Contains(out, caller) || !strings.Contains(out, "niwa cleanup -- "+sessionID) ||
			strings.Index(out, "named "+namePrefix) > strings.Index(out, "started session "+sessionID) {
			t.Errorf("it printed:\n%s\nwant the name, then the id with the command that removes it, and never the calling session's id", out)
		}
		// Nothing was held at the end, so bunki-core ran on through the removal:
		// each start prints what it reads with.
		if _, removal, ok := strings.Cut(b.out.String(), "removing session "); !ok || strings.Contains(removal, "bunki-core reads with") ||
			strings.Contains(removal, "bunki-core is stopped") {
			t.Errorf("it printed:\n%s\nwant the same bunki-core running to the end", b.out)
		}
		for _, c := range b.calls() {
			key := slices.Contains(c.Env, callerKey+"=stand-in-key")
			ours := c.Args[0] == "dispatch" || c.Args[0] == "stop" || c.Args[0] == "cleanup"
			if ours && !key {
				t.Errorf("niwa was run with %q without the caller's key", c.Args)
			}
		}
		// bunki-core reads who started whom by itself, and niwa takes the
		// workspace from the folder it's run in.
		lineages := b.verbs("lineage")
		if len(lineages) == 0 {
			t.Error("bunki-core never read who started whom, so nothing shows where it does")
		}
		for _, c := range lineages {
			if resolve(c.Dir) != resolve(b.l.Workspace) {
				t.Errorf("niwa was run with %q from %s, want this run's workspace, %s", c.Args, c.Dir, b.l.Workspace)
			}
		}
		everyCommandIsRecorded(t, b)
		kotoIsOnlyRead(t, b)
		// finished has held every message to this session, with somebody else's
		// in niwa's list. One message alone stops a turn.
		var over []string
		for _, c := range b.verbs("retask") {
			if slices.Contains(c.Args, "--interrupt") {
				over = append(over, c.Args[len(c.Args)-1])
			}
		}
		if !slices.Equal(over, []string{"PING3"}) {
			t.Errorf("the session was interrupted with %q, want PING3 alone", over)
		}
		// The question of the first turn is asked for in no message, and the
		// first message is the one that ends it, sent by the run itself.
		if sent := messages(b); sent[0] != "NEXT" || slices.Contains(sent[1:], "NEXT") || slices.Contains(sent, "QUESTION") {
			t.Errorf("the messages were %q, want NEXT first and only once, and never QUESTION", sent)
		}
		if !strings.Contains(b.record(), "\n"+nextNote+"\n") {
			t.Errorf("the record doesn't say who ended the question:\n%s", b.record())
		}
	})

	t.Run("a session that is refused its question", func(t *testing.T) {
		b := withCore(t)
		b.play(&standIn{first: func(s *standIn) { s.reply("REFUSED") }})
		finished(t, b, b.run(context.Background()), 1)
		failed(t, b, map[string]string{
			"answer-a-question":      string(notBegun),
			"answer-in-the-terminal": "the session ended its first turn without a question open, so bunki had none to show"})
		if sent := messages(b); sent[0] != "RUN 1" || slices.Contains(sent, "NEXT") || slices.Contains(sent, "QUESTION") {
			t.Errorf("the messages were %q, want RUN 1 first, with nothing to decline and the question not asked for again", sent)
		}
		if strings.Contains(b.record(), "sent once more") {
			t.Errorf("the record says something was sent again:\n%s", b.record())
		}
	})

	// The question on the card fails, and the one left to the terminal still
	// gives a result of its own.
	t.Run("a session that goes on with the other option", func(t *testing.T) {
		b := withCore(t)
		b.play(&standIn{choice: func(option string) int {
			if option != pickedOption {
				t.Errorf("the session was given %q, want %q", option, pickedOption)
			}
			return notPicked
		}})
		finished(t, b, b.run(context.Background()), 1)
		failed(t, b, map[string]string{"answer-a-question": string(wentElse)})
		if sent := messages(b); sent[0] != "NEXT" || slices.Contains(sent[1:], "NEXT") {
			t.Errorf("the messages were %q, want NEXT first and only once", sent)
		}
	})

	// The stand-in makes no folder for the session, so the one niwa named isn't
	// there. What niwa says of any other command is in its error text too. The
	// steps passed, so the run does, and a release takes the record.
	t.Run("a removal niwa doesn't finish", func(t *testing.T) {
		b := withCore(t)
		b.play(&standIn{})
		b.answer("stderr.txt", "marker-of-another-command\n")
		b.answer("cleanup.stdout.txt", `{"schema":"niwa.refusal/v1","reason":"cleanup-incomplete","detail":"marker-in-the-answer"}`)
		b.answer("cleanup.stderr.txt", "marker-in-the-error-text\n")
		b.answer("cleanup.exit.txt", "1")
		finished(t, b, b.run(context.Background()), 0)
		failed(t, b, nil)
		removal(t, b, "not removed, session "+b.name(t)+" (cleanup-incomplete)")
		acceptedByTheCheck(t, b)
		out := b.out.String()
		for _, want := range []string{"niwa cleanup said: marker-in-the-answer\n", "niwa cleanup said: marker-in-the-error-text\n"} {
			if !strings.Contains(out, want) {
				t.Errorf("it printed:\n%s\nwant %q", out, want)
			}
		}
		if strings.Contains(out, "marker-of-another-command") || strings.Contains(b.record(), "marker") {
			t.Errorf("it printed:\n%s\nand recorded:\n%s\nwant only the cleanup's own words printed, and none recorded", out, b.record())
		}
	})

	// Every step passes as it's taken. What is wrong shows only at the end: a
	// second NEXT, in the last turn, and a session niwa goes on listing.
	t.Run("a message that comes twice, and a removal that leaves the session", func(t *testing.T) {
		b := withCore(t)
		b.play(&standIn{takes: func(s *standIn, text string) bool {
			if text == "NEXT" {
				b.answer(afterCleanup, b.listDoc("ok", s.name))
			}
			if text != "PONG" {
				return false
			}
			// Ahead of the reply, since the run counts for the last time as soon
			// as it sees that.
			s.prompt(stoppedLine + "\n\nNEXT")
			s.reply("GOT " + text)
			return true
		}})
		finished(t, b, b.run(context.Background()), 1)
		const kept = "niwa answered that it removed the session, but its list still holds the session's id"
		failed(t, b, map[string]string{"answer-in-the-terminal": string(nextMore)})
		removal(t, b, "not removed, session "+b.name(t)+" ("+kept+")")
		out := b.out.String()
		for _, want := range []string{"couldn't confirm that session " + sessionID + " was removed: " + kept,
			"in its workspace: niwa cleanup -- " + sessionID + "\n"} {
			if !strings.Contains(out, want) {
				t.Errorf("it doesn't say %q:\n%s", want, out)
			}
		}
	})

	// After a refusal nothing more is asked of the session but its removal.
	// The answer changes a second after the last message niwa takes, when the
	// stand-in niwa has long read the one it gave.
	for _, c := range []struct {
		name  string
		after string // the last message niwa takes
		next  string // the one it refuses
		want  map[string]string
	}{
		{"a message niwa refuses", "PING2", "RUN 3", map[string]string{
			"interrupt-a-session":          string(messageRefused),
			"decline-with-a-message":       "not tried: " + string(messageRefused),
			"follow-workflow-steps":        "not tried: " + string(messageRefused),
			"keep-sessions-after-quitting": "not tried: " + string(messageRefused),
		}},
		{"a message niwa refuses while bunki-core is stopped", "PING4", "PONG", map[string]string{
			"keep-sessions-after-quitting": "niwa refused the message sent while bunki-core was stopped",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := withCore(t)
			refuses := false
			b.play(&standIn{takes: func(s *standIn, text string) bool {
				if refuses {
					return true
				}
				if text != c.after {
					return false
				}
				time.Sleep(time.Second)
				refuses = true
				b.answer("retask.stdout.txt", refusing("session-unreadable"))
				b.answer("retask.exit.txt", "1")
				s.reply("GOT " + text)
				return true
			}})
			finished(t, b, b.run(context.Background()), 1)
			failed(t, b, c.want)
			sent := messages(b)
			if len(sent) < 2 || !slices.Equal(sent[len(sent)-2:], []string{c.after, c.next}) {
				t.Errorf("the messages were %q, want them to end with %s and then %s once", sent, c.after, c.next)
			}
			if out := b.out.String(); !strings.Contains(out, ": session-unreadable\n") {
				t.Errorf("it printed:\n%s\nwant the reason niwa gave", out)
			}
		})
	}

	// bunki-core asks niwa for the held message by itself, once the command has
	// ended. Its answer changes a second after RUN 1, as above.
	for _, c := range []struct {
		name, answer string
		want         fault
		again        bool // bunki-core may ask niwa for it more than once
	}{
		{"a held message niwa refuses", refusing("session-unreadable"), messageRefused, false},
		{"a held message whose answer can't be read", "not an answer", answerUnread, false},
		{"a message still held when the wait for its reply ends", fixture.RetaskBusy, "no reply to PING1 within 8 seconds", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := withCore(t)
			b.lim.reply = 8 * time.Second
			b.play(&standIn{takes: func(_ *standIn, text string) bool {
				if text == "RUN 1" {
					time.Sleep(time.Second)
					b.answer("retask.stdout.txt", c.answer)
					b.answer("retask.exit.txt", "1")
				}
				return text == "PING1"
			}})
			finished(t, b, b.run(context.Background()), 1)
			want := map[string]string{"hold-a-message": string(c.want)}
			for _, id := range []string{"answer-a-permission-request", "send-a-message", "read-a-conversation", "interrupt-a-session",
				"decline-with-a-message", "follow-workflow-steps", "keep-sessions-after-quitting"} {
				want[id] = "not tried: " + string(c.want)
			}
			failed(t, b, want)
			sent := messages(b)
			if c.again {
				sent = slices.Compact(sent)
			}
			if !slices.Equal(sent, []string{"NEXT", "RUN 1", "PING1"}) {
				t.Errorf("the messages were %q, want NEXT, RUN 1 and then PING1 alone", sent)
			}
			if out := b.out.String(); c.again && !strings.Contains(out, "taking back a message bunki still holds for the session") {
				t.Errorf("it printed:\n%s\nwant the message held to the end, and then taken back", out)
			}
		})
	}

	// bunki-core itself keeps a message niwa refuses as busy, and would send it
	// again once the session is stopped.
	t.Run("a message niwa refuses as busy", func(t *testing.T) {
		b := withCore(t)
		refuses := false
		b.play(&standIn{takes: func(s *standIn, text string) bool {
			if refuses {
				return true
			}
			if text != "PING2" {
				return false
			}
			time.Sleep(time.Second)
			refuses = true
			b.answer("retask.stdout.txt", fixture.RetaskBusy)
			b.answer("retask.exit.txt", "1")
			s.reply("GOT " + text)
			return true
		}})
		finished(t, b, b.run(context.Background()), 1)
		if out := b.out.String(); !strings.Contains(out, "taking back a message bunki still holds for the session") ||
			strings.Contains(out, "wasn't taken back") {
			t.Errorf("it printed:\n%s\nwant the held message taken back", out)
		}
	})

	// A third start would work here, and send the message. What is held when the
	// second one fails is copied, since the run's folder is gone at the end.
	t.Run("a message still held when bunki-core doesn't start again", func(t *testing.T) {
		b := withCore(t)
		starts, kept := filepath.Join(b.l.Root, "starts"), filepath.Join(b.l.Root, "kept")
		b.coreBin = filepath.Join(b.l.Root, "core-that-fails-once")
		b.write(b.coreBin, "#!/bin/sh\nprintf x >>'"+starts+"'\n"+
			"if [ \"$(cat '"+starts+"')\" = xx ]; then\n  cp -R '"+filepath.Join(dataDir(b.work), bunkiheld.Dir)+"' '"+kept+"'\n  exit 1\nfi\n"+
			"exec '"+bin+"' \"$@\"\n")
		if err := os.Chmod(b.coreBin, 0o700); err != nil {
			t.Fatal(err)
		}
		b.play(&standIn{})
		finished(t, b, b.run(context.Background()), 1)
		if got, err := os.ReadFile(starts); err != nil || string(got) != "xx" {
			t.Errorf("bunki-core was started %d times (%v), want twice", len(got), err)
		}
		files, _ := filepath.Glob(filepath.Join(kept, "*"))
		if !slices.ContainsFunc(files, func(path string) bool {
			data, _ := os.ReadFile(path)
			return strings.Contains(string(data), "PING1")
		}) {
			t.Errorf("PING1 is in none of the held messages' files %q", files)
		}
		if sent := messages(b); !slices.Equal(sent, []string{"NEXT", "RUN 1"}) {
			t.Errorf("the messages were %q, want NEXT and then RUN 1 alone", sent)
		}
		const over = "bunki-core didn't start again"
		want := map[string]string{"hold-a-message": over}
		for _, id := range []string{"answer-a-permission-request", "send-a-message", "read-a-conversation", "interrupt-a-session",
			"decline-with-a-message", "follow-workflow-steps", "keep-sessions-after-quitting"} {
			want[id] = "not tried: " + over
		}
		// NEXT was sent, and nothing runs to show whether it came once.
		want["answer-in-the-terminal"] = string(nextUnread)
		failed(t, b, want)
		removal(t, b, "removed (niwa removed the session, but bunki-core wasn't running to show its list)")
	})

	t.Run("a session whose record names no Claude Code", func(t *testing.T) {
		b := withCore(t)
		b.play(&standIn{unnamed: true})
		finished(t, b, b.run(context.Background()), 2)
		if b.record() != "" || !strings.Contains(b.out.String(), "doesn't say which Claude Code ran it, so no record was written") {
			t.Errorf("it printed:\n%s\nand wrote:\n%s", b.out, b.record())
		}
	})

	t.Run("a session koto doesn't know, and that doesn't answer an interruption", func(t *testing.T) {
		b := withCore(t)
		b.lim.reply = 5 * time.Second
		if err := fixture.SetWait(b.l.KotoDir, fixture.NeedsReply{Exit: 2}); err != nil {
			t.Fatal(err)
		}
		b.play(&standIn{takes: func(s *standIn, text string) bool {
			if text != "PING3" {
				return false
			}
			s.reply("no")
			return true
		}})
		finished(t, b, b.run(context.Background()), 1)
		failed(t, b, map[string]string{"interrupt-a-session": "no reply to PING3 within 5 seconds",
			"follow-workflow-steps": "as when koto doesn't know the session"})
	})

	// The commands asked for again have to wait to be let go, as the first ones
	// would have: PING1 is held behind one and PING3 sent over the other.
	t.Run("a prompt that isn't followed is sent once more", func(t *testing.T) {
		b := withCore(t)
		missed := []string{"RUN 1", "PING2", "RUN 3"}
		sent := map[string]int{}
		b.play(&standIn{takes: func(s *standIn, text string) bool {
			sent[text]++
			if !slices.Contains(missed, text) || sent[text] > 1 {
				return false
			}
			s.reply("Hello.")
			return true
		}})
		finished(t, b, b.run(context.Background()), 0)
		failed(t, b, nil)
		for _, text := range missed {
			if sent[text] != 2 || !strings.Contains(b.record(), "The session didn't follow "+text+" in time, so it was sent once more.") {
				t.Errorf("%s was sent %d times; the record:\n%s", text, sent[text], b.record())
			}
		}
		acceptedByTheCheck(t, b)
	})

	// The turn before has ended, and so reads as the last one for as long as
	// the session hasn't written the message down.
	t.Run("a session that writes each message down late", func(t *testing.T) {
		b := withCore(t)
		b.play(&standIn{late: func(text string) time.Duration {
			if text == "NEXT" || text == "PING2" || strings.HasPrefix(text, "RUN ") {
				return time.Second
			}
			return 0
		}})
		finished(t, b, b.run(context.Background()), 0)
		failed(t, b, nil)
		sent := messages(b)
		slices.Sort(sent)
		if once := slices.Compact(slices.Clone(sent)); !slices.Equal(sent, once) || strings.Contains(b.record(), "sent once more") {
			t.Errorf("the messages were %q, want each once; the record:\n%s", sent, b.record())
		}
	})

	t.Run("a command that runs with no request", func(t *testing.T) {
		b := withCore(t)
		b.play(&standIn{takes: func(s *standIn, text string) bool {
			if text != "RUN 1" {
				return false
			}
			s.run(s.script+" 1", s.ended)
			return true
		}})
		finished(t, b, b.run(context.Background()), 1)
		want := map[string]string{}
		for _, id := range covered() {
			want[id] = "not tried: a command ran with no request"
		}
		for _, id := range []string{"start-a-session", "see-workspace-sessions", "answer-a-question", "answer-in-the-terminal", "choose-how-it-runs"} {
			delete(want, id)
		}
		want["tell-session-state"], want["answer-a-permission-request"] = "a command ran with no request", "a command ran with no request"
		failed(t, b, want)
	})

	t.Run("a request for anything else is denied", func(t *testing.T) {
		b := withCore(t)
		s := b.play(&standIn{ask: func(n string) string { return "echo " + n }})
		finished(t, b, b.run(context.Background()), 1)
		if len(s.answers) == 0 || slices.ContainsFunc(s.answers, func(a string) bool { return !strings.Contains(a, `"deny"`) }) {
			t.Errorf("the requests were answered %q, want each denied", s.answers)
		}
		if line := lineOf(b.record(), "- answer-a-permission-request: "); !strings.Contains(line, string(strange)) {
			t.Errorf("the record says %q", line)
		}
	})

	t.Run("a signal ends the steps and the session is still removed", func(t *testing.T) {
		b := withCore(t)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		b.play(&standIn{takes: func(s *standIn, text string) bool {
			if text != "PING3" {
				return false
			}
			cancel() // over a command that hasn't ended
			return true
		}})
		b.write(filepath.Join(b.checkout, recordFile), "an earlier record\n")
		finished(t, b, b.run(ctx), 2)
		if got := b.record(); got != "an earlier record\n" {
			t.Errorf("the record now reads:\n%s", got)
		}
	})

	// It's told to stop twelve seconds early, and so is over by ten minutes.
	// It gave no id, so the session stays, though niwa lists one of its name.
	t.Run("a dispatch still going near ten minutes", func(t *testing.T) {
		b := withCore(t)
		clock := newHandClock()
		clock.still = true
		b.clock = clock
		b.answer("dispatch.sleep.txt", "600")
		s := b.play(&standIn{})
		code := make(chan int, 1)
		go func() { code <- b.run(context.Background()) }()
		// The listing alone isn't enough to wait for: the run could then stop before
		// the first turn starts, and that turn needs the run's folder, gone by then.
		waitFor(t, "the session's first request", func() bool {
			s.mu.Lock()
			defer s.mu.Unlock()
			return s.hook != nil
		})
		clock.Advance(10*time.Minute - rollback - time.Second)
		select {
		case <-code:
			t.Fatal("it stopped more than twelve seconds before ten minutes were over")
		case <-time.After(300 * time.Millisecond):
		}
		clock.Advance(time.Second)
		got := <-code
		out := b.out.String()
		if got != 2 || b.record() != "" || len(b.verbs("stop", "cleanup")) != 0 {
			t.Errorf("exit %d, verbs %v, record %q", got, b.calls(), b.record())
		}
		for _, want := range []string{"niwa didn't finish starting the session", "a session may be left", "no session's id is known",
			"a name that starts with " + listedStart(b.name(t)) + ","} {
			if !strings.Contains(out, want) {
				t.Errorf("it doesn't say %q:\n%s", want, out)
			}
		}
		if strings.Contains(out, "the session may still be there") {
			t.Errorf("it says a session was left that it never found:\n%s", out)
		}
	})

	t.Run("a step that never finishes, and a removal still going near 25 minutes", func(t *testing.T) {
		b := withCore(t)
		clock := newHandClock()
		clock.still = true
		clock.now = clock.now.In(time.FixedZone("", 60*60)) // the record's time is UTC wherever it runs
		b.clock = clock
		b.answer("cleanup.sleep.txt", "600")
		b.lim.reply = time.Hour                                              // so only the ten minutes can end the step
		b.play(&standIn{takes: func(*standIn, string) bool { return true }}) // it never replies
		code := make(chan int, 1)
		go func() { code <- b.run(context.Background()) }()
		waitFor(t, "the first message", func() bool { return len(b.verbs("retask")) > 0 })
		clock.Advance(10*time.Minute - time.Second)
		time.Sleep(300 * time.Millisecond)
		if len(b.verbs("stop")) != 0 {
			t.Error("the steps stopped before ten minutes were over")
		}
		clock.Advance(time.Second)
		waitFor(t, "the cleanup", func() bool { return len(b.verbs("cleanup")) == 1 })
		// The last twenty of the 25 minutes' seconds are bunki-core's to stop in.
		clock.Advance(15*time.Minute - b.lim.coreStop - time.Second)
		select {
		case <-code:
			t.Fatal("the removal was given up before its time was over")
		case <-time.After(300 * time.Millisecond):
		}
		clock.Advance(time.Second)
		if got := <-code; got != 1 {
			t.Errorf("exit %d, want 1", got)
		}
		// The run began at nine.
		if line := lineOf(b.record(), "- date: "); line != "- date: 2027-01-12T09:24:40Z" {
			t.Errorf("the record says %q", line)
		}
		if line := lineOf(b.record(), "- tell-session-state: "); !strings.Contains(line, "cut short: the time for the steps was over") {
			t.Errorf("the record says %q", line)
		}
		const why = "the removal didn't finish in the time kept for it"
		removal(t, b, "not removed, session "+b.name(t)+" ("+why+")")
		// The cleanup may have been over when its time was, so no more is said.
		if out := b.out.String(); !strings.Contains(out, "couldn't confirm that session "+sessionID+" was removed: "+why) ||
			!strings.Contains(out, "niwa cleanup -- "+sessionID) {
			t.Errorf("it printed:\n%s", out)
		}
	})

	// The wait for the program is whole though the steps took all their time, and
	// the last cleanup, and what follows it, still end by themselves.
	t.Run("a step that never finishes, and a program that never lets go", func(t *testing.T) {
		b := withCore(t)
		clock := newHandClock()
		clock.still = true
		b.clock = clock
		b.answer("cleanup.stdout.txt", refusing(instanceInUse, instanceInUse))
		b.answer("cleanup.exit.txt", "1")
		b.lim.reply = time.Hour
		b.play(&standIn{takes: func(*standIn, string) bool { return true }}) // it never replies
		code := make(chan int, 1)
		go func() { code <- b.run(context.Background()) }()
		waitFor(t, "the first message", func() bool { return len(b.verbs("retask")) > 0 })
		clock.Advance(10*time.Minute - time.Second)
		clock.run()
		if got := <-code; got != 1 {
			t.Errorf("exit %d, want 1", got)
		}
		b.onlyOurs()
		b.quietOnceStopped()
		if s, c := len(b.verbs("stop")), len(b.verbs("cleanup")); s != 1 || c != 78 {
			t.Errorf("niwa was asked to stop %d times and clean up %d times, want 1 and 78", s, c)
		}
		// The last try is the last thing before the record.
		if line := lineOf(b.record(), "- date: "); line != "- date: 2027-01-12T09:22:50Z" {
			t.Errorf("the record says %q", line)
		}
		removal(t, b, "not removed, session "+b.name(t)+" (instance-in-use)")
		out := b.out.String()
		for _, want := range []string{"trying again for up to 13m0s\n", "in the way, in niwa's words: instance-in-use\n", "still using its instance: node\n",
			"couldn't confirm that session " + sessionID + " was removed: " + string(stillInUse),
			"in its workspace: niwa cleanup -- " + sessionID + "\n"} {
			if !strings.Contains(out, want) {
				t.Errorf("it doesn't say %q:\n%s", want, out)
			}
		}
		if strings.Contains(out, "didn't finish in the time kept for it") {
			t.Errorf("a cleanup was cut off:\n%s", out)
		}
	})

	// bunki's own start and this command's have to stay the same but for the
	// two things named here.
	t.Run("the dispatch is bunki's own", func(t *testing.T) {
		b := withCore(t)
		if err := b.check(context.Background()); err != nil {
			t.Fatal(err)
		}
		h, err := newHand(b.tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := h.startCore(context.Background()); err != nil {
			t.Fatal(err)
		}
		defer h.stopCore()
		var runAs struct {
			Options []struct {
				ID string `json:"id"`
			} `json:"options"`
		}
		if err := h.core.do(context.Background(), "GET", "api/run-as", nil, &runAs); err != nil {
			t.Fatal(err)
		}
		at := slices.IndexFunc(runAs.Options, func(o struct {
			ID string `json:"id"`
		}) bool {
			return strings.HasPrefix(o.ID, "plain")
		})
		var started any
		if err := h.core.do(context.Background(), "POST", "api/tasks",
			map[string]string{"workspace": h.root, "run_as": runAs.Options[at].ID, "text": h.firstPrompt(), "name": h.name}, &started); err != nil {
			t.Fatal(err)
		}
		h.lim.reply = time.Millisecond // nobody plays the session here
		h.start(context.Background())
		runs := b.verbs("dispatch")
		if len(runs) != 2 {
			t.Fatalf("niwa was asked to start %d sessions, want bunki's and this command's", len(runs))
		}
		bunki, ours := runs[0], runs[1]
		i := slices.Index(ours.Args, model[0])
		if i < 0 || !reflect.DeepEqual(ours.Args[i:i+2], model) || !reflect.DeepEqual(slices.Delete(slices.Clone(ours.Args), i, i+2), bunki.Args) {
			t.Errorf("bunki passes\n%q\nand this command\n%q\nwhich may differ by %q alone", bunki.Args, ours.Args, model)
		}
		env := slices.DeleteFunc(slices.Clone(ours.Env), func(kv string) bool { return kv == callerKey+"=stand-in-key" })
		slices.Sort(env)
		slices.Sort(bunki.Env)
		if len(env) != len(ours.Env)-1 || !reflect.DeepEqual(env, bunki.Env) {
			t.Errorf("bunki gives niwa\n%q\nand this command\n%q\nwhich may differ by %s alone", bunki.Env, ours.Env, callerKey)
		}
		if ours.Dir != bunki.Dir {
			t.Errorf("bunki runs niwa from %s and this command from %s", bunki.Dir, ours.Dir)
		}
		var a, c map[string][]string
		if json.Unmarshal([]byte(bunki.Stdin), &a) != nil || json.Unmarshal([]byte(ours.Stdin), &c) != nil || len(a) == 0 || !reflect.DeepEqual(a, c) {
			t.Errorf("bunki's environment document is\n%s\nand this command's\n%s", bunki.Stdin, ours.Stdin)
		}
		seen := map[string]bool{}
		for _, dir := range c["path"] {
			if seen[dir] {
				t.Errorf("the environment document names %s twice", dir)
			}
			seen[dir] = true
		}

		// Two things are passed to the session, and bunki-core's credential is
		// in neither. A failure says where it was found, never what it is.
		if len(c) != 2 || len(c["path"]) == 0 || len(c["plugin_dirs"]) != 1 {
			t.Fatalf("the environment document has %d fields, want path and plugin_dirs, with one folder in the second", len(c))
		}
		if h.core.credential == "" {
			t.Fatal("there's no credential to look for")
		}
		if strings.Contains(ours.Stdin, h.core.credential) {
			t.Error("the environment document holds bunki-core's credential")
		}
		read := 0
		err = filepath.WalkDir(c["plugin_dirs"][0], func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			data, err := os.ReadFile(path)
			if strings.Contains(string(data), h.core.credential) {
				t.Errorf("%s, in the plugin's folder, holds bunki-core's credential", d.Name())
			}
			read++
			return err
		})
		if err != nil || read == 0 {
			t.Errorf("%d files of the plugin's folder were read (%v)", read, err)
		}

		if args := h.core.cmd.Args; !slices.Equal(args[1:3], []string{"--port", "0"}) || strings.HasSuffix(h.core.base, ":7471/") {
			t.Errorf("bunki-core was started with %q and listens on %s, want a free port", args[1:3], h.core.base)
		}
	})
}

// messages are the texts niwa was asked to send the session, in order.
func messages(b *bench) []string {
	b.t.Helper()
	var sent []string
	for _, c := range b.verbs("retask") {
		sent = append(sent, c.Args[len(c.Args)-1])
	}
	if len(sent) == 0 {
		b.t.Fatal("niwa was asked to send the session nothing")
	}
	return sent
}

// everyCommandIsRecorded holds each run of niwa, bunki-core's own included, to
// the commands the record lists.
func everyCommandIsRecorded(t *testing.T, b *bench) {
	t.Helper()
	name, record := b.name(t), b.record()
	for _, c := range b.calls() {
		words := []string{"niwa"}
		for _, arg := range c.Args {
			switch {
			case arg == sessionID || arg == caller:
				arg = aSession
			case arg == b.instance:
				arg = aFolder
			case arg == name:
				arg = aName
			case strings.Contains(arg, "\n"):
				arg = aPrompt
			}
			words = append(words, arg)
		}
		if line := "- `" + strings.Join(words, " ") + "`"; lineOf(record, line) != line {
			t.Errorf("niwa was run with %q, and the record has no line %q", c.Args, line)
		}
	}
}

// kotoIsOnlyRead holds each run of koto to a read about this run's session.
func kotoIsOnlyRead(t *testing.T, b *bench) {
	t.Helper()
	calls, err := fixture.ReadCalls(b.l.KotoLog())
	if err != nil {
		t.Fatal(err)
	}
	folder := b.instancePath()
	reads := [][]string{
		{"version"},
		{"session", "list", "--steps", "--execution-dir", folder},
		{"session", "list", "--execution-dir", folder}, // when koto refuses --steps
		{"decisions", "open", "--person", "owner", "--at", "anchor-" + sessionID, "--format", "v1"},
		{"wait", "show", "--harness-session", sessionID, "--format", "v1"},
		{"session", "mode", "get", sessionID},
		// The one need koto lists for this run's session. The read runs in the
		// background, so a run may end before it.
		fixture.ContentArgs(fixture.NeedIdentity),
	}
	kinds := map[string]bool{}
	for _, c := range calls {
		if !slices.ContainsFunc(reads, func(read []string) bool { return slices.Equal(read, c.Args) }) {
			t.Errorf("koto was run with %q, which isn't a read about this run's session", c.Args)
		}
		kinds[c.Kind] = true
	}
	for _, kind := range []string{"steps", "needs", "wait", "mode"} {
		if !kinds[kind] {
			t.Errorf("koto wasn't asked for the %s, so nothing was held to a read", kind)
		}
	}
}

// name is the name the run gave its session.
func (b *bench) name(t *testing.T) string {
	t.Helper()
	runs := b.verbs("dispatch")
	if len(runs) != 1 {
		t.Fatalf("niwa was asked to start %d sessions, want one", len(runs))
	}
	return runs[0].Args[slices.Index(runs[0].Args, "--name")+1]
}

// lineOf is the line of text that starts with start, or "".
func lineOf(text, start string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, start) {
			return line
		}
	}
	return ""
}

// acceptedByTheCheck runs the release's own check on the record, beside the
// real list, with a gh that names the record's versions as the newest.
func acceptedByTheCheck(t *testing.T, b *bench) {
	t.Helper()
	root, err := fixture.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	list, err := os.ReadFile(filepath.Join(root, "docs", "window-list.md"))
	if err != nil {
		t.Fatal(err)
	}
	b.write(filepath.Join(b.checkout, "docs", "window-list.md"), string(list))
	bin := t.TempDir()
	b.write(filepath.Join(bin, "gh"), `#!/bin/sh
[ "$#" -eq 4 ] && [ "$1 $3" = "api --jq" ] || exit 64
case $2 in
  "repos/tsukumogami/niwa/releases?per_page=100") tag=v`+strings.TrimPrefix(fixture.NiwaVersion, "niwa version ")+` ;;
  "repos/tsukumogami/koto/releases?per_page=100") tag=v0.61.1 ;;
  "repos/tsukumogami/shirabe/releases?per_page=100") tag=v`+fixture.ShirabeVersion+` ;;
  "repos/anthropics/claude-code/releases?per_page=100") tag=v`+claudeRan+` ;;
  *) exit 1 ;;
esac
echo '[{"tag_name":"'"$tag"'","draft":false,"prerelease":false}]' | jq -r "$4"
`)
	if err := os.Chmod(filepath.Join(bin, "gh"), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", filepath.Join(root, "scripts", "check-window-record.sh"), b.version)
	cmd.Dir = b.checkout
	// jq looks for a .jq in the home folder each time it runs.
	cmd.Env = append(os.Environ(), "HOME="+b.l.Home, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("the release's check refuses the record (%v):\n%s\n%s", err, out, b.record())
	}
}
