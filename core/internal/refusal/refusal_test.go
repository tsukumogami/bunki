package refusal

import (
	"strings"
	"testing"
)

// documented are the reason words niwa v0.49.0 documents for dispatch and
// retask refusals, each with the sentence the page shows for it.
var documented = []struct{ word, sentence string }{
	{"not-in-workspace", "niwa couldn't tell which workspace this belongs to."},
	{"environment-unusable", "niwa can't use the tool search path bunki passed it."},
	{"usage", "niwa didn't accept the request bunki made. This is a bug in bunki."},
	{"failed", "niwa couldn't finish the request."},
	{"disk-floor", "There isn't enough free disk space to start a task."},
	{"session-unknown", "niwa started the task but couldn't confirm its session."},
	{"detach-required", "niwa needs to start this task in the background. This is a bug in bunki."},
	{"busy", "This task is still working."},
	{"held-for-person", "This task is waiting for you to answer it in its own session."},
	{"unknown-target", "niwa no longer knows this task, so it can't take messages."},
	{"invalid-record", "niwa's record of this task can't be read."},
	{"job-entry-gone", "This task's session is gone from the harness, so it can't take messages."},
	{"instance-gone", "This task's niwa instance is gone, so it can't take messages."},
	{"transcript-gone", "This task's conversation record is gone, so it can't take messages."},
	{"options-drift", "This task's saved settings no longer match how it was started."},
	{"policy-tightened", "Your permission settings are now stricter than this task was started with."},
	{"concurrency", "Another niwa command is acting on this task right now. Try again in a moment."},
	{"build-forks", "The installed harness is too old for niwa to continue this task."},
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
