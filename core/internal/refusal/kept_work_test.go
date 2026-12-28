package refusal

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// What the window says of each sort of work niwa names, and what to do about
// it. The steps are what niwa 0.74.0's own rule accepts.
func TestKeepNamesEachSortOfWork(t *testing.T) {
	const words = "In niwa's words: "
	for _, c := range []struct {
		name  string
		loss  Loss
		found string
		step  string
	}{
		{"commits never pushed", Loss{Repo: "public/bunki", Kind: "unpushed", Detail: "branch main: 1 commit not on origin/main; pushed but not matched by content"},
			"public/bunki, branch main: commits that aren't pushed", stepPush},
		{"a branch only here", Loss{Repo: "public/bunki", Kind: "local-only", Detail: "branch fix/a: 2 commits not on origin/main; no remote branch holds them"},
			"public/bunki, branch fix/a: commits that aren't pushed", stepPush},
		{"a detail without a branch", Loss{Repo: "public/bunki", Kind: "unpushed", Detail: "something else"},
			"public/bunki: commits that aren't pushed", stepPush},
		{"a closed pull request", Loss{Repo: "public/bunki", Kind: "unlanded", Detail: "branch a: 1 commit not on origin/main; its PR #9 was closed without merging, so nothing keeps origin/a"},
			"public/bunki, branch a: pushed commits whose pull request was closed or doesn't hold them", stepPushAgain},
		{"commits on no branch", Loss{Repo: "public/bunki", Kind: "detached", Detail: "2 commits not on origin/main"},
			"public/bunki: commits on no branch", stepBranch},
		{"changed files", Loss{Repo: "public/bunki", Kind: "dirty", Detail: "2 modified or staged"},
			"public/bunki: changed files that aren't committed (2 modified or staged)", stepChanged},
		{"new files", Loss{Repo: "public/bunki", Kind: "untracked", Detail: "1 untracked"},
			"public/bunki: new files that aren't committed (1 untracked)", stepNew},
		{"a stash", Loss{Repo: "public/bunki", Kind: "stash", Detail: "1 stash entry"},
			"public/bunki: stashed changes (1 stash entry)", stepStash},
		{"a worktree elsewhere", Loss{Repo: "public/bunki", Kind: "external-wt", Detail: "linked worktree outside instance: /home/me/wt"},
			"public/bunki: a worktree outside the instance (linked worktree outside instance: /home/me/wt)", stepWorktree},
		{"a repository niwa can't print", Loss{Kind: "stash"},
			"A repository niwa doesn't name: stashed changes", stepStash},
		{"a repository's work", Loss{Kind: "held", Check: "repository", Evidence: "public/bunki: local tags no proof remote lists at the same object: tag v1", Paths: []string{"public/bunki"}},
			words + "public/bunki: local tags no proof remote lists at the same object: tag v1", stepRepository},
		{"a commit only the log holds, which has no path", Loss{Kind: "held", Check: "repository", Evidence: "public/bunki: commit a5e2bc9 is on no branch"},
			words + "public/bunki: commit a5e2bc9 is on no branch", stepRepository},
		{"a repository in the job folder", Loss{Kind: "held", Check: "repository", Evidence: "work in x", Paths: []string{"job:x"}},
			words + "work in x", stepJobWork},
		{"files in no repository", Loss{Kind: "held", Check: "outside", Evidence: "files outside every repository: notes.md", Paths: []string{"notes.md"}},
			words + "files outside every repository: notes.md", stepOutside},
		{"files niwa gives no words for", Loss{Kind: "held", Check: "outside", Paths: []string{"a", "b", "c", "d", "e"}},
			"a, b, c and 2 more", stepOutside},
		{"files in the job folder", Loss{Kind: "held", Check: "outside", Evidence: "files", Paths: []string{"job:tmp/a"}},
			words + "files", stepJobFiles},
		{"files named to be kept", Loss{Kind: "held", Check: "named files", Evidence: "it holds files the keep record names: a", Paths: []string{"a"}},
			words + "it holds files the keep record names: a", stepNamedFiles},
		{"a session marked to be kept", Loss{Kind: "held", Check: "hold", Evidence: "held by " + retainMark + ": a demo", Paths: []string{retainMark}},
			words + "held by " + retainMark + ": a demo", stepRetain},
		{"another mark", Loss{Kind: "held", Check: "hold", Evidence: "held by a record", Paths: []string{".niwa/other"}},
			words + "held by a record", stepMark},
		{"niwa's own records", Loss{Kind: "held", Check: "records", Evidence: "no launch record"},
			words + "no launch record", stepRecords},
		{"nothing but the check", Loss{Kind: "held", Check: "repository"},
			"Work niwa doesn't describe", stepRepository},
	} {
		t.Run(c.name, func(t *testing.T) {
			k := Keep([]Loss{c.loss}, false)
			if k == nil {
				t.Fatal("nothing is listed")
			}
			if !slices.Equal(k.Found, []string{c.found}) || k.More != 0 || k.Note != "" {
				t.Errorf("found %q and %d more, want %q", k.Found, k.More, c.found)
			}
			if !slices.Equal(k.Steps, []string{c.step}) {
				t.Errorf("steps %q, want %q", k.Steps, c.step)
			}
		})
	}
}

// Without losses, or with one bunki doesn't know, there's no list: the window
// says what it says of any refusal. unverified and scan-error alone say only
// that niwa couldn't tell.
func TestKeepListsNothingItCannotName(t *testing.T) {
	known := Loss{Repo: "public/bunki", Kind: "stash"}
	for name, losses := range map[string][]Loss{
		"no losses":        nil,
		"an unknown kind":  {known, {Repo: "public/bunki", Kind: "made-up"}},
		"no kind":          {known, {}},
		"an unknown check": {known, {Kind: "held", Check: "made-up", Evidence: "x"}},
		"unverified":       {{Repo: "public/bunki", Kind: "unverified", Detail: "branch a: pushed"}},
		"scan-error":       {{Repo: "public/bunki", Kind: "scan-error", Detail: "git status failed"}},
	} {
		for _, unchecked := range []bool{false, true} {
			if k := Keep(losses, unchecked); k != nil {
				t.Errorf("%s, unchecked %v: %+v, want nothing", name, unchecked, k)
			}
		}
	}
}

// Work niwa names is listed also when niwa couldn't check the rest, with a note
// that there may be more and no step for what it couldn't check.
func TestKeepNotesWhatNiwaCouldNotCheck(t *testing.T) {
	known := Loss{Repo: "public/bunki", Kind: "stash"}
	for name, k := range map[string]*Kept{
		"niwa's own checks": Keep([]Loss{known}, true),
		"unverified":        Keep([]Loss{{Repo: "public/koto", Kind: "unverified", Detail: "branch a: x"}, known}, false),
		"scan-error":        Keep([]Loss{known, {Repo: "public/koto", Kind: "scan-error", Detail: "x"}}, false),
	} {
		if k == nil || !slices.Equal(k.Found, []string{"public/bunki: stashed changes"}) || k.More != 0 ||
			k.Note != UncheckedNote || !slices.Equal(k.Steps, []string{stepStash}) {
			t.Errorf("%s: %+v, want the stash, its step and the note", name, k)
		}
	}
}

// The step goes by niwa's fields, never by its text, which names what the
// repository holds.
func TestAStepNeverGoesByNiwasText(t *testing.T) {
	for _, text := range []string{"", "branch stashes: untracked files: x", "job:a", retainMark, "commit a is on no branch, tag, stash or remote"} {
		if k := Keep([]Loss{{Repo: "r", Kind: "unpushed", Detail: text}}, false); k == nil || !slices.Equal(k.Steps, []string{stepPush}) {
			t.Errorf("unpushed with detail %q: %+v", text, k)
		}
		if k := Keep([]Loss{{Kind: "held", Check: "repository", Evidence: text}}, false); k == nil || !slices.Equal(k.Steps, []string{stepRepository}) {
			t.Errorf("held with evidence %q: %+v", text, k)
		}
	}
}

// A long list is cut and says how many more there are. Work that is listed
// twice counts once, and a sort of work the list has no room for keeps its step.
func TestKeepCutsALongList(t *testing.T) {
	var losses []Loss
	for i := range 12 {
		l := Loss{Repo: fmt.Sprintf("public/r%d", i), Kind: "unpushed", Detail: "branch main: ahead"}
		losses = append(losses, l, l)
	}
	losses = append(losses, Loss{Repo: "public/last", Kind: "stash"})
	k := Keep(losses, false)
	if k == nil || len(k.Found) != maxFound || k.More != 5 {
		t.Fatalf("got %+v, want %d pieces and 5 more", k, maxFound)
	}
	if !slices.Equal(k.Steps, []string{stepPush, stepStash}) {
		t.Errorf("steps %q, want each once", k.Steps)
	}
	if k := Keep(losses[:2*maxFound], false); k.More != 0 || len(k.Found) != maxFound {
		t.Errorf("a list that fits: %+v", k)
	}
}

// Characters that hide or turn text are taken out of what niwa names, and a
// very long name is cut.
func TestKeepCleansNiwasText(t *testing.T) {
	k := Keep([]Loss{
		{Repo: "pub\u202elic/\x1b[31mr\u2066", Kind: "stash", Detail: "a\nb\u200b"},
		{Kind: "held", Check: "outside", Evidence: strings.Repeat("x", 2*maxPiece)},
	}, false)
	if want := "public/[31mr: stashed changes (a b)"; k.Found[0] != want {
		t.Errorf("found %q, want %q", k.Found[0], want)
	}
	if n := len([]rune(k.Found[1])); n != maxPiece || !strings.HasSuffix(k.Found[1], "…") {
		t.Errorf("a long text has %d characters: %q", n, k.Found[1])
	}
}

// No step names a niwa command that deletes the work.
func TestNoStepDeletesTheWork(t *testing.T) {
	for _, s := range []string{stepPush, stepPushAgain, stepBranch, stepChanged, stepNew, stepStash, stepWorktree, stepRepository,
		stepOutside, stepJobWork, stepJobFiles, stepNamedFiles, stepRetain, stepMark, stepRecords, KeptSentence} {
		if strings.Contains(s, "niwa cleanup") || strings.Contains(s, "--") {
			t.Errorf("a step with a command that deletes: %q", s)
		}
	}
}
