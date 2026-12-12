// Package refusal holds the sentence bunki shows for each reason word niwa
// v0.49.0 documents for `niwa dispatch`, `niwa retask` and
// `niwa workspace retry` refusals, and for each clone reason niwa gives a
// repository that didn't clone. A sentence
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

// retrySentences maps each reason word niwa v0.49.0 documents for a
// `niwa workspace retry` refusal to its sentence.
var retrySentences = map[string]string{
	"instance-unknown":   "niwa didn't record this workspace before it was cut off, so it can't be retried from here.",
	"instance-locked":    "Something else is using this workspace right now. Try again shortly.",
	"repo-unknown":       "niwa doesn't list this repository in the workspace.",
	"repo-cloned":        "This repository is already cloned.",
	"repo-path-occupied": "A leftover copy of this repository is in the workspace's folder, so niwa won't clone over it. Remove that folder and retry.",
	"url-invalid":        "niwa won't use this repository's address.",
	"url-credentials":    "This repository's address carries a password or token.",
	"repo-name-invalid":  "niwa can't use this repository's name.",
	"group-name-invalid": "niwa can't use this repository's group name.",
	"workspace-unknown":  "niwa no longer knows this workspace.",
	"not-in-workspace":   "This folder isn't a niwa workspace any more.",
	"usage":              "niwa didn't accept the retry command bunki sent. This is a bug in bunki.",
	"failed":             "niwa stopped partway through the retry.",
}

// RetrySentence returns the sentence for a retry refusal's reason, or the
// fallback naming the word when the table has none.
func RetrySentence(reason string) string {
	if s, ok := retrySentences[reason]; ok {
		return s
	}
	return "niwa refused this request (reason: `" + reason + "`)."
}

// The words bunki itself gives a record no retry can work for, beside
// niwa's instance-unknown.
const (
	// NoRetryNotListed is a make cut off before niwa listed its
	// repositories: there is no repository name to retry.
	NoRetryNotListed = "not-listed"
	// NoRetryUnreadable is a record bunki couldn't read back.
	NoRetryUnreadable = "unreadable"
)

// noRetrySentences maps bunki's own no-retry words to their sentences.
var noRetrySentences = map[string]string{
	NoRetryNotListed:  "bunki ended before niwa listed the repositories, so they can't be retried from here.",
	NoRetryUnreadable: "bunki couldn't read its record of this workspace.",
}

// NoRetrySentence returns the sentence for why a record can't be retried:
// bunki's own words first, then niwa's retry refusal words.
func NoRetrySentence(word string) string {
	if s, ok := noRetrySentences[word]; ok {
		return s
	}
	return RetrySentence(word)
}

// cloneSentences maps each clone reason niwa gives a repository that didn't
// clone to its sentence.
var cloneSentences = map[string]string{
	"unreachable": "This repository couldn't be reached. Check the address and that your account can read it.",
	"network":     "A network problem stopped this clone. Check your connection and retry.",
}

// CloneSentence returns the sentence for a repository's clone reason; other
// and any word the table doesn't hold get the sentence naming the word.
func CloneSentence(reason string) string {
	if s, ok := cloneSentences[reason]; ok {
		return s
	}
	return "This repository didn't clone (reason: `" + reason + "`)."
}
