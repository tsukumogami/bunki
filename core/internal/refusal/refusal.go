// Package refusal holds the sentence bunki shows for each reason word niwa
// v0.49.0 documents for `niwa dispatch`, `niwa retask`, `niwa workspace make`,
// `niwa workspace retry` and `niwa cleanup` refusals, for each clone reason niwa gives a
// repository that didn't clone, and for each make form field bunki refuses
// before niwa runs. Seven retask words come from newer versions: copy-kept from
// v0.71.0, the five around the hand-over of a message, read in v0.73.0, and
// session-unplaced, which niwa printed in no release yet when it was added here
// (tsukumogami/niwa#2253). A sentence is chosen by the reason word, never by
// niwa's wording; niwa's detail is shown beneath it as plain text, except for
// the three copy words.
// A removal refused with instance-in-use or removal-gate has a sentence that
// goes by everything niwa lists as blocking, and by whether niwarun found that
// the workspace's check ran out of time (RemoveBlockedSentence).
package refusal

// sentences maps each documented reason word to its sentence.
var sentences = map[string]string{
	// Both commands.
	"not-in-workspace":     "niwa couldn't tell which workspace this belongs to.",
	"environment-unusable": "niwa can't use the tool search path bunki passed it.",
	"usage":                "niwa didn't accept the request bunki made. This is a bug in bunki.",
	"failed":               "niwa couldn't finish the request.",

	// niwa dispatch.
	"disk-floor":      "There isn't enough free disk space to start a session.",
	"session-unknown": "niwa started the session but couldn't confirm it.",
	"detach-required": "niwa needs to start this session in the background. This is a bug in bunki.",

	// niwa retask.
	"busy":             "This session is still working.",
	"held-for-person":  "This session is waiting for you to answer it where it's running.",
	"unknown-target":   "niwa no longer knows this session, so it can't take messages.",
	"invalid-record":   "niwa's record of this session can't be read.",
	"job-entry-gone":   "This session is gone from the harness, so it can't take messages.",
	"instance-gone":    "This session's niwa instance is gone, so it can't take messages.",
	"transcript-gone":  "This session's conversation record is gone, so it can't take messages.",
	"options-drift":    "This session's saved settings no longer match how it was started.",
	"policy-tightened": "Your permission settings are now stricter than this session was started with.",
	"concurrency":      "Another niwa command is acting on this session right now. Try again in a moment.",
	"build-forks":      "The installed harness is too old for niwa to continue this session.",

	// niwa retask, before niwa hands the message over: it wasn't sent.
	"stop-failed":    "niwa couldn't confirm that this session stopped, so it didn't give it your message. The message wasn't sent, and the session may be stopped.",
	"settle-timeout": "This session took too long to stop, so niwa didn't give it your message. The message wasn't sent, and the session may be stopped.",
	"stray-session":  "Another session is using this session's niwa instance, so your message wasn't sent.",

	// niwa retask, once it tried to wake the session with the message, which may
	// have arrived. niwa gives session-unplaced when it found another session
	// beside this one. That word and wake-unconfirmed also cover a message Claude
	// Code saved for the session's next start. Unsure names these three too.
	"wake-unconfirmed": "niwa tried to wake this session with your message, but couldn't confirm that it arrived. It may have arrived, or it may still arrive when the session next starts, so sending it again could deliver it twice. Look at the conversation first.",
	"woke-with-drift":  "This session woke with other settings than it was started with, so niwa tried to stop it again. Your message may have arrived, so look at the conversation before sending it again.",
	"session-unplaced": "niwa found another session beside this one when it tried to wake it with your message, and couldn't confirm that the message arrived. It may have arrived, or it may still arrive when this session next starts. Look at the sessions before sending it again.",

	// niwa retask, when niwa took what the wake started for a copy of the
	// session. Unsure names these three too.
	"copy-left":    "niwa couldn't confirm that this session took your message, so bunki can't tell whether it arrived. Look at the conversation before sending it again.",
	"copy-started": "niwa reported that a copy of this session started and was removed, so bunki can't tell whether your message arrived. Look at the conversation before sending it again.",
	"copy-kept":    "niwa reported that it stopped a copy of this session and kept its files, so bunki can't tell whether your message arrived. Look at the conversation before sending it again.",

	// bunki's own, for a session it reads as gone: niwa isn't asked.
	SessionGone: "This session was removed from Claude Code, so it can't be resumed or messaged.",

	// bunki's own: niwa isn't asked.
	Waiting: "This session is waiting on you, so bunki didn't send this message.",

	// bunki's own, for a session it runs itself: niwa isn't asked.
	OwnSession:  "bunki can't reach this session. Nothing was sent.",
	OwnUnplaced: "bunki couldn't open the sessions it runs itself, and this may be one of them. Nothing was sent.",
	OwnCommand:  "A message can't start with /compact or /clear. Nothing was sent.",
	OwnStopped:  "This session isn't running, so it can't take messages. Nothing was sent.",
	OwnFinished: "This session has ended, so it can't take messages. Nothing was sent.",
	OwnRemoved:  "This session was removed, so it can't take messages. Nothing was sent.",
	OwnNotGot:   "This session stopped before it got your message. Nothing was sent.",

	// bunki's own, for a held message niwa kept refusing as busy after the
	// session's turn had ended, as bunki reads it.
	BusyAtTurnEnd: "niwa still reads this session as working though its turn has ended, so bunki stopped holding this message.",
}

// SessionGone is the reason word bunki gives a message to a session it
// reads as gone, whose Claude Code job niwa says no longer exists. bunki
// turns the message away itself and niwa isn't run.
const SessionGone = "session-gone"

// Waiting is the reason word bunki gives any message but a declining one to a
// session that waits on a person: sending it would decline what the session
// waits on. The answer to one that bunki holds instead carries the word too;
// the held message doesn't.
const Waiting = "waiting"

// The reason words bunki gives a message to a session whose process it holds
// itself. niwa must never get one, so it's turned away when the session can't take
// it.
const (
	// OwnSession is for one the session manager has no answer about.
	OwnSession = "own-session"
	// OwnUnplaced is for any session while bunki couldn't open its own, so that
	// nobody can say whose it is.
	OwnUnplaced = "own-unplaced"
	// OwnCommand is for a message that opens with a command niwa sends to none of
	// its sessions either.
	OwnCommand = "own-command"
	// OwnStopped, OwnFinished and OwnRemoved are for one with no process.
	OwnStopped  = "own-stopped"
	OwnFinished = "own-finished"
	OwnRemoved  = "own-removed"
	// OwnNotGot is for a message that waited in the session's process when that
	// ended, and never reached it.
	OwnNotGot = "own-not-got"
)

// BusyAtTurnEnd is the reason word bunki gives a held message it hands
// back after niwa refused it as busy for a minute while bunki read the
// session's turn as ended. niwa's detail goes with it.
const BusyAtTurnEnd = "busy-at-turn-end"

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

// copied are the retask reason words niwa gives when it took what the wake
// started for a copy of the session. niwa can be wrong about that: the "copy"
// can be the session itself.
var copied = map[string]bool{
	"copy-left":    true,
	"copy-started": true,
	"copy-kept":    true,
}

// unconfirmed are the other retask reason words niwa gives after it tried to
// wake the session with the message. A new word after which the message may have
// arrived belongs here, or in copied when its detail must not be shown:
// may_have_arrived, the new listing right after it and the reason kept when
// returned texts join all go by Unsure.
var unconfirmed = map[string]bool{
	"wake-unconfirmed": true,
	"woke-with-drift":  true,
	"session-unplaced": true,
}

// Unsure reports whether reason is one bunki treats as leaving it open whether
// the message arrived.
func Unsure(reason string) bool {
	return copied[reason] || unconfirmed[reason]
}

// Detail returns what to show beneath a dispatch or retask refusal's sentence:
// niwa's detail, or nothing when reason is one of the three copy words. For
// those niwa tells a person to stop, remove or wake a session, and following
// that can end the session the message went to.
func Detail(reason, detail string) string {
	if copied[reason] {
		return ""
	}
	return detail
}

// Sentence returns the sentence for reason, or the fallback naming the word
// when the table has none.
func Sentence(reason string) string {
	if s, ok := sentences[reason]; ok {
		return s
	}
	return "niwa refused this request (reason: `" + reason + "`)."
}

// makeSentences maps each reason word niwa v0.49.0 documents for a
// `niwa workspace make` refusal to its sentence.
var makeSentences = map[string]string{
	"repos-empty":            "List at least one repository.",
	"name-invalid":           "niwa can't use this workspace name.",
	"repo-name-invalid":      "niwa can't use a repository name you gave.",
	"derived-name-invalid":   "niwa can't make a name from one of these addresses. Give it one with `name=`.",
	"group-name-invalid":     "niwa can't use a group name you gave.",
	"repo-name-duplicate":    "Two repositories have the same name.",
	"derived-name-duplicate": "Two repositories end up with the same name. Give one a name with `name=`.",
	"url-empty":              "A repository line has no address.",
	"url-credentials":        "A repository address carries a password or token. Remove it and sign in to the host instead.",
	"url-invalid":            "niwa won't use one of these addresses.",
	"folder-invalid":         "niwa can't use this folder.",
	"folder-not-empty":       "This folder isn't empty. Choose an empty or new folder.",
	"folder-in-workspace":    "This folder is inside another workspace.",
	"folder-in-instance":     "This folder is inside a workspace's instance.",
	"name-registered":        "A workspace with this name already exists elsewhere. Choose another name.",
	"usage":                  "niwa didn't accept the make command bunki sent. This is a bug in bunki.",
	"failed":                 "niwa stopped partway and took back what it had made.",
}

// MakeSentence returns the sentence for a make refusal's reason, or the
// fallback naming the word when the table has none.
func MakeSentence(reason string) string {
	if s, ok := makeSentences[reason]; ok {
		return s
	}
	return "niwa refused this request (reason: `" + reason + "`)."
}

// The sentences for a make form field bunki refuses before niwa runs, shown
// next to the field at fault. The page holds the same text.
const (
	FieldNameEmpty      = "Give the workspace a name."
	FieldNameRule       = "Use letters, digits, '.', '_' and '-', starting with a letter or digit."
	FieldRepoCount      = "List between 1 and 20 repositories."
	FieldRepoLine       = "This repository line can't be used."
	FieldFolderAbs      = "Give the full path of the folder."
	FieldFolderNoParent = "This folder's parent doesn't exist. Create it first or choose another folder."
)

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

// RemovalRunning is the reason word bunki gives a removal of a session it is
// already removing: the second request is turned away and niwa isn't run.
const RemovalRunning = "removal-running"

// The two reason words of a refused removal that can pass by themselves:
// something still uses the session's folder, and the workspace's own check
// before a removal stopped it.
const (
	InstanceInUse = "instance-in-use"
	RemovalGate   = "removal-gate"
)

const tryAgainSoon = "You can try again in a few minutes."

// removeSentences maps each reason word a `niwa cleanup` refusal can carry,
// and bunki's own removal-running, to its sentence. The removal has its own
// table because several of its words (unknown-target, concurrency,
// invalid-record, usage) already carry message sentences in the shared one.
// They name neither niwa nor an instance: the page shows them to everyone who
// removes a session, with niwa's own words under them. A removal niwa isn't
// asked for has its sentences in the api package, where three do name niwa.
var removeSentences = map[string]string{
	RemovalRunning:             "This session is already being removed.",
	"session-running":          "The session wasn't removed: it's still running. Stop it first.",
	"unpushed-work":            "The session wasn't removed: it has work that isn't pushed.",
	"instance-shared":          "The session wasn't removed: another session uses the same folder.",
	InstanceInUse:              "The session wasn't removed: something still uses its folder. " + tryAgainSoon,
	RemovalGate:                "The session wasn't removed: a check stopped the removal.",
	"cleanup-incomplete":       "Only part of the session was removed. Try removing it again.",
	"removal-record-unwritten": "The session wasn't removed: its removal couldn't be recorded.",
	"short-id-shared":          "The session wasn't removed: it couldn't be told apart from another one.",
	"ambiguous-target":         "The session wasn't removed: it couldn't be told apart from another one.",
	"unknown-target":           "The session wasn't found. Check the session list.",
	"state-unknown":            "The session wasn't removed: its state couldn't be read.",
	"invalid-record":           "The session wasn't removed: its record is damaged.",
	"concurrency":              "The session wasn't removed: something else was being done with it. Try removing it again.",
	"agent-unsupported":        "The session wasn't removed: sessions of this kind can't be removed here.",
	"workspace-unknown":        "The session wasn't removed: its workspace isn't known.",
	"not-in-workspace":         "The session wasn't removed: its workspace wasn't found in its folder.",
	"usage":                    "The session wasn't removed: bunki asked for it in a way that wasn't accepted.",
	"failed":                   "The session couldn't be removed.",
}

// RemoveGeneral is the sentence for a removal refused with a word the table
// doesn't hold.
const RemoveGeneral = "The session wasn't removed."

// RemoveSentence returns the sentence for a removal refusal's reason, or
// RemoveGeneral when the table has none.
func RemoveSentence(reason string) string {
	if s, ok := removeSentences[reason]; ok {
		return s
	}
	return RemoveGeneral
}

// RemoveBlockedSentence returns the sentence for a refused removal. For
// InstanceInUse and RemovalGate, which can pass by themselves, it goes by all
// that keeps the removal from going ahead, blockers, or reason alone when
// there's no list, and says to try again only as far as that helps. The check
// passes by itself only when its time ran out, gateTimedOut. Any other reason
// has the sentence RemoveSentence gives.
func RemoveBlockedSentence(reason string, blockers []string, gateTimedOut bool) string {
	used, gate, more := reason == InstanceInUse, reason == RemovalGate, false
	for _, b := range blockers {
		switch b {
		case InstanceInUse:
			used = true
		case RemovalGate:
			gate = true
		default:
			more = true
		}
	}
	if reason != InstanceInUse && reason != RemovalGate {
		return RemoveSentence(reason)
	}
	const inUse = "The session wasn't removed: something still uses its folder"
	switch {
	case used && more:
		return inUse + ". Trying again in a few minutes helps only once everything else in the way is settled."
	case used && gate && !gateTimedOut:
		return inUse + ", and a check stopped the removal. Trying again in a few minutes helps only once the check allows it."
	case used && gate:
		return inUse + ", and a check ran out of time. " + tryAgainSoon
	case gate && gateTimedOut && !more:
		return "The session wasn't removed: a check ran out of time. " + tryAgainSoon
	}
	return RemoveSentence(reason)
}
