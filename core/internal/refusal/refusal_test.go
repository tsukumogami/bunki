package refusal

import (
	"strings"
	"testing"
)

// documented are the reason words niwa v0.49.0 documents for dispatch and
// retask refusals; each must have its own sentence.
var documented = []string{
	"not-in-workspace", "disk-floor", "environment-unusable", "session-unknown", "failed", "usage",
	"detach-required", "busy", "held-for-person", "unknown-target", "invalid-record", "job-entry-gone",
	"instance-gone", "transcript-gone", "options-drift", "policy-tightened", "concurrency", "build-forks",
}

func TestEveryDocumentedWordHasItsOwnSentence(t *testing.T) {
	seen := map[string]string{}
	for _, w := range documented {
		s := Sentence(w)
		if strings.Contains(s, "reason: `") {
			t.Errorf("%s has only the fallback", w)
		}
		if other, ok := seen[s]; ok {
			t.Errorf("%s and %s share a sentence", w, other)
		}
		seen[s] = w
	}
}

func TestUnknownWordGetsTheFallback(t *testing.T) {
	if got := Sentence("made-up-reason"); got != "niwa refused this request (reason: `made-up-reason`)." {
		t.Fatalf("Sentence = %q", got)
	}
}
