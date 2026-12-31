package refusal

import (
	"fmt"
	"strings"
	"testing"
)

// documented are the reason words niwa v0.49.0 documents for dispatch and
// retask refusals, copy-kept from v0.71.0, the five around the hand-over as
// v0.73.0 gives them, session-unplaced (tsukumogami/niwa#2253), and bunki's own,
// each with the sentence the page shows for it.
var documented = []struct{ word, sentence string }{
	{"not-in-workspace", "niwa couldn't tell which workspace this belongs to."},
	{"environment-unusable", "niwa can't use the tool search path bunki passed it."},
	{"usage", "niwa didn't accept the request bunki made. This is a bug in bunki."},
	{"failed", "niwa couldn't finish the request."},
	{"disk-floor", "There isn't enough free disk space to start a session."},
	{"session-unknown", "niwa started the session but couldn't confirm it."},
	{"detach-required", "niwa needs to start this session in the background. This is a bug in bunki."},
	{"busy", "This session is still working."},
	{"held-for-person", "This session is waiting for you to answer it where it's running."},
	{"unknown-target", "niwa no longer knows this session, so it can't take messages."},
	{"invalid-record", "niwa's record of this session can't be read."},
	{"job-entry-gone", "This session is gone from the harness, so it can't take messages."},
	{"instance-gone", "This session's niwa instance is gone, so it can't take messages."},
	{"transcript-gone", "This session's conversation record is gone, so it can't take messages."},
	{"options-drift", "This session's saved settings no longer match how it was started."},
	{"policy-tightened", "Your permission settings are now stricter than this session was started with."},
	{"concurrency", "Another niwa command is acting on this session right now. Try again in a moment."},
	{"build-forks", "The installed harness is too old for niwa to continue this session."},
	{"copy-left", "niwa couldn't confirm that this session took your message, so bunki can't tell whether it arrived. Look at the conversation before sending it again."},
	{"copy-started", "niwa reported that a copy of this session started and was removed, so bunki can't tell whether your message arrived. Look at the conversation before sending it again."},
	{"copy-kept", "niwa reported that it stopped a copy of this session and kept its files, so bunki can't tell whether your message arrived. Look at the conversation before sending it again."},
	{"wake-unconfirmed", "niwa tried to wake this session with your message, but couldn't confirm that it arrived. It may have arrived, or it may still arrive when the session next starts, so sending it again could deliver it twice. Look at the conversation first."},
	{"woke-with-drift", "This session woke with other settings than it was started with, so niwa tried to stop it again. Your message may have arrived, so look at the conversation before sending it again."},
	{"session-unplaced", "niwa found another session beside this one when it tried to wake it with your message, and couldn't confirm that the message arrived. It may have arrived, or it may still arrive when this session next starts. Look at the sessions before sending it again."},
	{"stop-failed", "niwa couldn't confirm that this session stopped, so it didn't give it your message. The message wasn't sent, and the session may be stopped."},
	{"settle-timeout", "This session took too long to stop, so niwa didn't give it your message. The message wasn't sent, and the session may be stopped."},
	{"stray-session", "Another session is using this session's niwa instance, so your message wasn't sent."},
	{"session-gone", "This session was removed from Claude Code, so it can't be resumed or messaged."},
	// bunki's own, for any send but a declining one.
	{"waiting", "This session is waiting on you, so bunki didn't send this message."},
	// bunki's own, for a session it runs itself.
	{"own-session", "bunki can't reach this session. Nothing was sent."},
	{"own-unplaced", "bunki couldn't open the sessions it runs itself, and this may be one of them. Nothing was sent."},
	{"own-command", "A message can't start with /compact or /clear. Nothing was sent."},
	{"own-stopped", "This session isn't running, so it can't take messages. Nothing was sent."},
	{"own-finished", "This session has ended, so it can't take messages. Nothing was sent."},
	{"own-removed", "This session was removed, so it can't take messages. Nothing was sent."},
	{"own-not-got", "This session stopped before it got your message. Nothing was sent."},
	// bunki's own, for a held message niwa kept refusing as busy at the turn's end.
	{"busy-at-turn-end", "niwa still reads this session as working though its turn has ended, so bunki stopped holding this message."},
}

func TestEveryDocumentedWordHasItsSentence(t *testing.T) {
	for _, c := range documented {
		if got := Sentence(c.word); got != c.sentence {
			t.Errorf("Sentence(%q) = %q, want %q", c.word, got, c.sentence)
		}
	}
	if len(sentences) != len(documented) {
		t.Errorf("the table has %d words, the test %d", len(sentences), len(documented))
	}
}

func TestEveryDocumentedWordHasItsOwnSentence(t *testing.T) {
	seen := map[string]string{}
	for _, c := range documented {
		s := Sentence(c.word)
		if strings.Contains(s, "reason: `") {
			t.Errorf("%s has only the fallback", c.word)
		}
		if other, ok := seen[s]; ok {
			t.Errorf("%s and %s share a sentence", c.word, other)
		}
		seen[s] = c.word
	}
}

func TestUnknownWordGetsTheFallback(t *testing.T) {
	if got := Sentence("made-up-reason"); got != "niwa refused this request (reason: `made-up-reason`)." {
		t.Fatalf("Sentence = %q", got)
	}
}

func TestGoneWords(t *testing.T) {
	for _, c := range documented {
		want := c.word == "unknown-target" || c.word == "job-entry-gone" || c.word == "instance-gone" || c.word == "transcript-gone"
		if Gone(c.word) != want {
			t.Errorf("Gone(%q) = %v, want %v", c.word, !want, want)
		}
	}
	if Gone("made-up-reason") {
		t.Error("an unknown word is gone")
	}
}

// bunki treats the three copy words, wake-unconfirmed, woke-with-drift and
// session-unplaced as leaving it open whether the message arrived. Only the copy
// words lose niwa's detail.
func TestUnsureWordsLoseNiwasDetail(t *testing.T) {
	const detail = "a person stops and removes it in Claude Code"
	words := []string{"made-up-reason", ""}
	for _, c := range documented {
		words = append(words, c.word)
	}
	for _, word := range words {
		unsure, want := false, detail
		if word == "copy-left" || word == "copy-started" || word == "copy-kept" {
			unsure, want = true, ""
		}
		if word == "wake-unconfirmed" || word == "woke-with-drift" || word == "session-unplaced" {
			unsure = true
		}
		if Unsure(word) != unsure {
			t.Errorf("Unsure(%q) = %v, want %v", word, !unsure, unsure)
		}
		if got := Detail(word, detail); got != want {
			t.Errorf("Detail(%q) = %q, want %q", word, got, want)
		}
	}
}

// retryDocumented are the reason words niwa v0.49.0 documents for
// `niwa workspace retry` refusals, each with the page's sentence.
var retryDocumented = []struct{ word, sentence string }{
	{"instance-unknown", "niwa didn't record this workspace before it was cut off, so it can't be retried from here."},
	{"instance-locked", "Something else is using this workspace right now. Try again shortly."},
	{"repo-unknown", "niwa doesn't list this repository in the workspace."},
	{"repo-cloned", "This repository is already cloned."},
	{"repo-path-occupied", "A leftover copy of this repository is in the workspace's folder, so niwa won't clone over it. Remove that folder and retry."},
	{"url-invalid", "niwa won't use this repository's address."},
	{"url-credentials", "This repository's address carries a password or token."},
	{"repo-name-invalid", "niwa can't use this repository's name."},
	{"group-name-invalid", "niwa can't use this repository's group name."},
	{"workspace-unknown", "niwa no longer knows this workspace."},
	{"not-in-workspace", "This folder isn't a niwa workspace any more."},
	{"usage", "niwa didn't accept the retry command bunki sent. This is a bug in bunki."},
	{"failed", "niwa stopped partway through the retry."},
}

func TestEveryRetryWordHasItsSentence(t *testing.T) {
	for _, c := range retryDocumented {
		if got := RetrySentence(c.word); got != c.sentence {
			t.Errorf("RetrySentence(%q) = %q, want %q", c.word, got, c.sentence)
		}
	}
	if len(retrySentences) != len(retryDocumented) {
		t.Errorf("the table has %d words, the test %d", len(retrySentences), len(retryDocumented))
	}
	if got, want := RetrySentence("something-new"), "niwa refused this request (reason: `something-new`)."; got != want {
		t.Errorf("RetrySentence of an unknown word = %q, want %q", got, want)
	}
	if got, want := RetrySentence("busy"), "niwa refused this request (reason: `busy`)."; got != want {
		t.Errorf("RetrySentence uses the dispatch table: %q, want %q", got, want)
	}
}

func TestNoRetrySentences(t *testing.T) {
	for _, c := range []struct{ word, sentence string }{
		{NoRetryNotListed, "bunki ended before niwa listed the repositories, so they can't be retried from here."},
		{NoRetryUnreadable, "bunki couldn't read its record of this workspace."},
		{"instance-unknown", RetrySentence("instance-unknown")},
		{"something-new", "niwa refused this request (reason: `something-new`)."},
	} {
		if got := NoRetrySentence(c.word); got != c.sentence {
			t.Errorf("NoRetrySentence(%q) = %q, want %q", c.word, got, c.sentence)
		}
	}
	if len(noRetrySentences) != 2 {
		t.Errorf("the no-retry table has %d words, the test 2", len(noRetrySentences))
	}
}

func TestCloneSentences(t *testing.T) {
	for _, c := range []struct{ word, sentence string }{
		{"unreachable", "This repository couldn't be reached. Check the address and that your account can read it."},
		{"network", "A network problem stopped this clone. Check your connection and retry."},
		{"other", "This repository didn't clone (reason: `other`)."},
		{"disk-full", "This repository didn't clone (reason: `disk-full`)."},
	} {
		if got := CloneSentence(c.word); got != c.sentence {
			t.Errorf("CloneSentence(%q) = %q, want %q", c.word, got, c.sentence)
		}
	}
	if len(cloneSentences) != 2 {
		t.Errorf("the clone table has %d words, the test 2", len(cloneSentences))
	}
}

// makeDocumented are the reason words niwa v0.49.0's program-results guide
// lists for `niwa workspace make`, each with the design's sentence.
var makeDocumented = []struct{ word, sentence string }{
	{"repos-empty", "List at least one repository."},
	{"name-invalid", "niwa can't use this workspace name."},
	{"repo-name-invalid", "niwa can't use a repository name you gave."},
	{"derived-name-invalid", "niwa can't make a name from one of these addresses. Give it one with `name=`."},
	{"group-name-invalid", "niwa can't use a group name you gave."},
	{"repo-name-duplicate", "Two repositories have the same name."},
	{"derived-name-duplicate", "Two repositories end up with the same name. Give one a name with `name=`."},
	{"url-empty", "A repository line has no address."},
	{"url-credentials", "A repository address carries a password or token. Remove it and sign in to the host instead."},
	{"url-invalid", "niwa won't use one of these addresses."},
	{"folder-invalid", "niwa can't use this folder."},
	{"folder-not-empty", "This folder isn't empty. Choose an empty or new folder."},
	{"folder-in-workspace", "This folder is inside another workspace."},
	{"folder-in-instance", "This folder is inside a workspace's instance."},
	{"name-registered", "A workspace with this name already exists elsewhere. Choose another name."},
	{"usage", "niwa didn't accept the make command bunki sent. This is a bug in bunki."},
	{"failed", "niwa stopped partway and took back what it had made."},
}

func TestMakeRefusalsHaveTheirSentences(t *testing.T) {
	seen := map[string]string{}
	for _, c := range makeDocumented {
		got := MakeSentence(c.word)
		if got != c.sentence {
			t.Errorf("MakeSentence(%q) = %q, want %q", c.word, got, c.sentence)
		}
		if other, ok := seen[got]; ok {
			t.Errorf("%s and %s share a sentence", c.word, other)
		}
		seen[got] = c.word
	}
	if len(makeSentences) != len(makeDocumented) {
		t.Errorf("the table has %d words, the test %d", len(makeSentences), len(makeDocumented))
	}
	for _, word := range []string{"something-new", "busy", "instance-unknown"} {
		if got, want := MakeSentence(word), "niwa refused this request (reason: `"+word+"`)."; got != want {
			t.Errorf("MakeSentence(%q) = %q, want %q", word, got, want)
		}
	}
}

func TestMakeFormSentences(t *testing.T) {
	for _, c := range []struct{ got, want string }{
		{FieldNameEmpty, "Give the workspace a name."},
		{FieldNameRule, "Use letters, digits, '.', '_' and '-', starting with a letter or digit."},
		{FieldRepoCount, "List between 1 and 20 repositories."},
		{FieldRepoLine, "This repository line can't be used."},
		{FieldFolderAbs, "Give the full path of the folder."},
		{FieldFolderNoParent, "This folder's parent doesn't exist. Create it first or choose another folder."},
	} {
		if c.got != c.want {
			t.Errorf("field sentence %q, want %q", c.got, c.want)
		}
	}
}

// removal are the reason words a removal can be refused with, niwa's and
// bunki's own removal-running, each with its sentence.
var removal = []struct{ word, sentence string }{
	{"removal-running", "This session is already being removed."},
	{"session-running", "The session wasn't removed: it's still running. Stop it first."},
	{"unpushed-work", "The session wasn't removed: it has work that isn't pushed."},
	{"instance-shared", "The session wasn't removed: another session uses the same folder."},
	{"instance-in-use", "The session wasn't removed: something still uses its folder. You can try again in a few minutes."},
	{"removal-gate", "The session wasn't removed: a check stopped the removal."},
	{"cleanup-incomplete", "Only part of the session was removed. Try removing it again."},
	{"removal-record-unwritten", "The session wasn't removed: its removal couldn't be recorded."},
	{"short-id-shared", "The session wasn't removed: it couldn't be told apart from another one."},
	{"ambiguous-target", "The session wasn't removed: it couldn't be told apart from another one."},
	{"unknown-target", "The session wasn't found. Check the session list."},
	{"state-unknown", "The session wasn't removed: its state couldn't be read."},
	{"invalid-record", "The session wasn't removed: its record is damaged."},
	{"concurrency", "The session wasn't removed: something else was being done with it. Try removing it again."},
	{"agent-unsupported", "The session wasn't removed: sessions of this kind can't be removed here."},
	{"workspace-unknown", "The session wasn't removed: its workspace isn't known."},
	{"not-in-workspace", "The session wasn't removed: its workspace wasn't found in its folder."},
	{"usage", "The session wasn't removed: bunki asked for it in a way that wasn't accepted."},
	{"failed", "The session couldn't be removed."},
}

func TestEveryRemovalWordHasItsSentence(t *testing.T) {
	for _, c := range removal {
		if got := RemoveSentence(c.word); got != c.sentence {
			t.Errorf("RemoveSentence(%q) = %q, want %q", c.word, got, c.sentence)
		}
	}
	if len(removeSentences) != len(removal) {
		t.Errorf("the table has %d words, the test %d", len(removeSentences), len(removal))
	}
	for _, word := range []string{"made-up-reason", "busy", "session-gone", ""} {
		if got := RemoveSentence(word); got != "The session wasn't removed." {
			t.Errorf("RemoveSentence(%q) = %q, want the general sentence", word, got)
		}
	}
}

// The page shows a removal's sentence as it is, to a person who may know
// nothing of niwa. niwa's own words stand under it. This is every reason niwa
// refuses for; the three sentences of the api package that say to install or
// update niwa name it on purpose.
func TestNoRemovalSentenceNamesNiwaOrAnInstance(t *testing.T) {
	check := func(what, sentence string) {
		t.Helper()
		if low := strings.ToLower(sentence); strings.Contains(low, "niwa") || strings.Contains(low, "instance") {
			t.Errorf("%s: %q", what, sentence)
		}
	}
	check("the general sentence", RemoveGeneral)
	reasons := []string{"made-up-reason"}
	for word := range removeSentences {
		reasons = append(reasons, word)
	}
	for _, reason := range reasons {
		check(reason, RemoveSentence(reason))
		for set := range 8 {
			var blockers []string
			for i, b := range []string{InstanceInUse, RemovalGate, "unpushed-work"} {
				if set&(1<<i) != 0 {
					blockers = append(blockers, b)
				}
			}
			for _, late := range []bool{false, true} {
				check(fmt.Sprintf("%s, blocked by %v, the check out of time: %t", reason, blockers, late), RemoveBlockedSentence(reason, blockers, late))
			}
		}
	}
}
