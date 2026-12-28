package refusal

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/tsukumogami/bunki/core/internal/shown"
)

// niwa's reason words for a removal it refused because the session's instance
// holds work, and because it couldn't check whether it does.
const (
	UnpushedWork = "unpushed-work"
	CheckFailed  = "check-failed"
)

// KeptSentence is the page's sentence for such a refusal when niwa names the
// work. It doesn't say that the work isn't pushed, as the sentence without a list
// does: niwa's list also holds files, stashes and files outside any repository.
const KeptSentence = "This session's instance holds work that may be saved nowhere else, so niwa didn't remove the session."

// The notes that follow the list: niwa couldn't check some of what's there, so
// the list may not be all of it, or a listed piece is of a kind bunki doesn't
// know and has no step.
const (
	UncheckedNote   = "niwa couldn't check everything here, so there may be more."
	UnexplainedNote = "bunki can't explain all of what niwa names here. Look at it before you remove anything."
)

// What follows a refusal's sentence when there's no list. bunki never guesses
// what the work is: it says to look.
const (
	LookUnchecked = "niwa couldn't check everything here, so it can't say that nothing would be lost. Look at what the session's instance holds before you remove anything."
	LookUntold    = "bunki can't tell what the work is. Look at niwa's answer below, and at what the instance holds, before you remove anything."
)

// Loss is one piece of work niwa names in the losses of a refused removal.
// Check, Evidence and Paths come only with the kind held.
type Loss struct {
	Repo     string   `json:"repo"`
	Kind     string   `json:"kind"`
	Detail   string   `json:"detail"`
	Check    string   `json:"check"`
	Evidence string   `json:"evidence"`
	Paths    []string `json:"paths"`
}

// Kept is the work a refused removal left in place, as the page lists it:
// where each piece is, how many more there are, a note when there may be work
// niwa didn't name or a piece has no step, and what to do about them. With work
// in Found there's always a step or a note: the page counts on it.
type Kept struct {
	Found []string `json:"found"`
	More  int      `json:"more"`
	Note  string   `json:"note,omitempty"`
	Steps []string `json:"steps"`
}

const (
	maxFound = 8   // pieces of work the page lists
	maxPiece = 400 // characters of one of them
	maxNames = 3   // paths one of them names
)

// What to do about each sort of work. Each step asks only for what niwa's own
// rule accepts, and none promises a removal: niwa judges everything again. niwa's
// own advice also has niwa release add for commits a merged pull request holds,
// and git stash show -p to save a stash. They're left out on purpose: the first
// lets work go that bunki can't tell is merged, and the second leaves out a
// stash's untracked files and what binary files hold.
const (
	stepPush       = "Push the commits to the GitHub repository they were cloned from, on a branch that has no pull request or an open one."
	stepPushAgain  = "Push the commits of a closed or merged pull request again, under a new branch name. niwa doesn't count the old branch as a safe place for them."
	stepBranch     = "Put the commits that are on no branch on a new branch, and push it."
	stepChanged    = "Commit and push the changed files. If one shouldn't be pushed, copy it somewhere else and restore the committed version. A copy alone isn't enough: niwa keeps the session while a file differs from the last commit."
	stepNew        = "Commit and push the new files, or copy them somewhere else and then delete them from the repository's folder."
	stepStash      = "Apply each stash, commit and push the work, then drop the stash: niwa keeps the session while one is left."
	stepWorktree   = "Push what the worktree outside the instance holds and copy the ignored files you need from it. Then remove it with git worktree remove, or move it into the instance with git worktree move."
	stepRepository = "Look first at what niwa names in the repository. Then push a commit, a branch or a tag; copy a new or ignored file somewhere else and delete it from the repository's folder; end a sparse checkout with git sparse-checkout disable and delete info/sparse-checkout from its git folder; clear another index flag with git update-index --no-skip-worktree or --no-assume-unchanged, and commit and push the change it hid, or copy the file somewhere else and restore the committed version; unlock a worktree, or copy what you need from it and remove it with git worktree remove."
	stepOutside    = "Copy the files that are in no repository out of the instance, then delete them there."
	stepJobWork    = "Look first at what niwa names in the session's job folder. Then push it, or copy its repository somewhere else and delete it there."
	stepJobFiles   = "Copy the files that niwa names in the session's job folder somewhere else, then delete them there."
	stepNamedFiles = "Copy the files somebody named to be kept somewhere else: removing the session deletes them. Then take them out of .niwa/keep.json in its instance, or delete that file when it names nothing else, since niwa keeps the session while they're in it."
	stepRetain     = "Somebody marked this session to be kept. Once nobody needs it, delete the file " + retainMark + " from its instance."
	stepMark       = "Somebody marked this session to be kept. Once nobody needs it, take away the mark that niwa names."
	stepRecords    = "Look at what niwa says of its own records, and make the instance's .niwa folder readable if it isn't. bunki can't say what else settles it."
)

// retainMark is the file in an instance that has niwa keep it.
const retainMark = ".niwa/dispatch-retain"

// branchRe finds the branch at the start of a loss's detail, the only place
// niwa gives it. It's for showing only: which step goes with a loss never
// depends on niwa's text, since that can change and quotes names from the
// repository. With other words, the work is listed without its branch.
var branchRe = regexp.MustCompile(`^branch ([^ :]+)(?:: |$)`)

// How a piece reads when it's in niwa's words, and when niwa gave none.
const (
	niwasWords  = "In niwa's words: "
	undescribed = "Work niwa doesn't describe"
)

// piece is one piece of work as the page lists it, and what to do about it.
type piece struct{ text, step string }

// Keep says what the work of a refused removal is and what to do about it, or
// nothing when niwa named none. Work of a kind or check bunki doesn't know is
// listed first, in niwa's words, with a note to look at it and no step: a long
// list that left it out would send the person to nothing. unchecked is
// whether niwa names checks it couldn't make. The kinds unverified and
// scan-error say the same: no work was found, so they give a note only.
func Keep(losses []Loss, unchecked bool) *Kept {
	k := &Kept{Steps: []string{}}
	var known, unexplained []string
	for _, l := range losses {
		if l.Kind == "unverified" || l.Kind == "scan-error" {
			unchecked = true
			continue
		}
		p, ok := scanned(l)
		if l.Kind == "held" {
			p, ok = held(l)
		}
		if !ok {
			p = piece{text: inNiwasWords(l)}
		}
		// Work bunki knows has its step, also where the list has no room for it.
		if p.step != "" && !slices.Contains(k.Steps, p.step) {
			k.Steps = append(k.Steps, p.step)
		}
		// Two pieces that read alike are both listed. niwa merges true repeats among
		// what its scan for unpushed work finds, and keeps apart those whose repo or
		// detail it had to leave out. It merges none of the kind held.
		if text := shown.Line(p.text, maxPiece); ok {
			known = append(known, text)
		} else {
			unexplained = append(unexplained, text)
		}
	}
	found := slices.Concat(unexplained, known)
	if len(found) == 0 {
		return nil
	}
	k.Found = found[:min(len(found), maxFound)]
	k.More = len(found) - len(k.Found)
	var notes []string
	if unchecked {
		notes = append(notes, UncheckedNote)
	}
	if len(unexplained) > 0 {
		notes = append(notes, UnexplainedNote)
	}
	k.Note = strings.Join(notes, " ")
	return k
}

// Look is what to add to the sentence of a refusal whose losses Keep makes no
// list of: niwa's answer names no work then, but the instance may hold some. It's
// empty for a refusal over anything else.
func Look(reason string, losses []Loss, unchecked bool) string {
	switch {
	case unchecked, len(losses) > 0:
		return LookUnchecked
	case reason == UnpushedWork:
		return LookUntold
	}
	return ""
}

// inNiwasWords is a loss bunki doesn't know, as niwa gives it.
func inNiwasWords(l Loss) string {
	var words []string
	for _, w := range []string{l.Repo, l.Kind, l.Check, l.Detail, l.Evidence} {
		if w != "" {
			words = append(words, w)
		}
	}
	if len(words) == 0 {
		return undescribed
	}
	return niwasWords + strings.Join(words, ": ")
}

// scanned is a loss of niwa's look for unpushed work.
func scanned(l Loss) (piece, bool) {
	at, detail := l.Repo, l.Detail
	if at == "" {
		at = "A repository niwa doesn't name"
	}
	if m := branchRe.FindStringSubmatch(detail); m != nil {
		at += ", branch " + m[1]
		detail = detail[len(m[0]):]
	}
	if detail != "" {
		detail = " (" + detail + ")"
	}
	switch l.Kind {
	// niwa's detail can say of commits that were never pushed that they were
	// (tsukumogami/niwa#2121), so it isn't shown for commits.
	case "unpushed", "local-only":
		return piece{at + ": commits niwa doesn't find on the remote", stepPush}, true
	case "unlanded":
		return piece{at + ": pushed commits whose pull request was closed or doesn't hold them", stepPushAgain}, true
	case "detached":
		return piece{at + ": commits on no branch", stepBranch}, true
	case "dirty":
		return piece{at + ": changed files that aren't committed" + detail, stepChanged}, true
	case "untracked":
		return piece{at + ": new files that aren't committed" + detail, stepNew}, true
	case "stash":
		return piece{at + ": stashed changes" + detail, stepStash}, true
	case "external-wt":
		return piece{at + ": a worktree outside the instance" + detail, stepWorktree}, true
	}
	return piece{}, false
}

// held is a loss of niwa's removal rule, listed in niwa's words: niwa has no
// word for what a check found, only the evidence, which is for a person to read
// (tsukumogami/niwa#2123).
func held(l Loss) (piece, bool) {
	p := piece{text: undescribed}
	switch {
	case l.Evidence != "":
		p.text = niwasWords + l.Evidence
	case len(l.Paths) > maxNames:
		p.text = fmt.Sprintf("%s and %d more", strings.Join(l.Paths[:maxNames], ", "), len(l.Paths)-maxNames)
	case len(l.Paths) > 0:
		p.text = strings.Join(l.Paths, ", ")
	}
	// The session's job folder isn't in the instance, but goes with the session.
	job := slices.ContainsFunc(l.Paths, func(path string) bool { return strings.HasPrefix(path, "job:") })
	switch l.Check {
	case "repository":
		p.step = stepRepository
		if job {
			p.step = stepJobWork
		}
	case "outside":
		p.step = stepOutside
		if job {
			p.step = stepJobFiles
		}
	case "named files":
		p.step = stepNamedFiles
	case "hold":
		p.step = stepMark
		switch {
		case slices.Contains(l.Paths, retainMark):
			p.step = stepRetain
		case slices.Contains(l.Paths, ".niwa"): // the folder itself: niwa couldn't look for a mark
			p.step = stepRecords
		}
	case "records":
		p.step = stepRecords
	default:
		return piece{}, false
	}
	return p, true
}
