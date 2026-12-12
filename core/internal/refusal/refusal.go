// Package refusal holds the sentence bunki shows for each reason word niwa
// v0.49.0 documents for `niwa dispatch` and `niwa retask` refusals. A sentence
// is chosen by the reason word alone, never by niwa's wording; niwa's detail
// is shown beneath it as plain text.
package refusal

// sentences maps each documented reason word to its sentence.
var sentences = map[string]string{
	// Both commands.
	"not-in-workspace":     "niwa couldn't tell which workspace this belongs to.",
	"environment-unusable": "niwa can't use the tool search path bunki passed it.",
	"usage":                "niwa didn't accept the request bunki made. This is a bug in bunki.",
	"failed":               "niwa couldn't finish the request.",

	// niwa dispatch.
	"disk-floor":      "There isn't enough free disk space to start a task.",
	"session-unknown": "niwa started the task but couldn't confirm its session.",
	"detach-required": "niwa needs to start this task in the background. This is a bug in bunki.",

	// niwa retask.
	"busy":             "This task is still working.",
	"held-for-person":  "This task is waiting for you to answer it in its own session.",
	"unknown-target":   "niwa no longer knows this task, so it can't take messages.",
	"invalid-record":   "niwa's record of this task can't be read.",
	"job-entry-gone":   "This task's session is gone from the harness, so it can't take messages.",
	"instance-gone":    "This task's niwa instance is gone, so it can't take messages.",
	"transcript-gone":  "This task's conversation record is gone, so it can't take messages.",
	"options-drift":    "This task's saved settings no longer match how it was started.",
	"policy-tightened": "Your permission settings are now stricter than this task was started with.",
	"concurrency":      "Another niwa command is acting on this task right now. Try again in a moment.",
	"build-forks":      "The installed harness is too old for niwa to continue this task.",
}

// gone are the retask reason words that say the task can't take messages
// any more: trying again won't help, so the page stops offering to send.
var gone = map[string]bool{
	"unknown-target":  true,
	"job-entry-gone":  true,
	"instance-gone":   true,
	"transcript-gone": true,
}

// Gone reports whether reason says the task can no longer take messages.
func Gone(reason string) bool {
	return gone[reason]
}

// Sentence returns the sentence for reason, or the fallback naming the word
// when the table has none.
func Sentence(reason string) string {
	if s, ok := sentences[reason]; ok {
		return s
	}
	return "niwa refused this request (reason: `" + reason + "`)."
}
