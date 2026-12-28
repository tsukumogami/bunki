package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/refusal"
)

// unpushedAnswer is what niwa 0.74.0 answered in a trial for a session whose
// clone held one commit that was never pushed, with the instance's name and the
// session's id shortened.
const unpushedAnswer = `{"schema":"niwa.refusal/v1","command":"cleanup","request":{"target":"s1"},"reason":"unpushed-work",
"detail":"instance inst-1 holds work that isn't safe to lose; nothing was removed; to let this work go, a session above it in its dispatch lineage, or a person from a terminal outside any agent session, runs niwa cleanup --discard-unpushed s1 from the workspace root, which removes the instance anyway and deletes the work",
"losses":[
{"repo":"public/bunki","kind":"unpushed","detail":"branch main: 1 commit not on origin/main; 1 commit beyond origin/main not pushed; pushed but not matched by content: if a merged pull request holds these commits, release branch main with niwa release add"},
{"kind":"held","check":"repository","evidence":"public/bunki: commits the clone URL does not show: branch main, HEAD at commit a5e2bc9498b2","paths":["public/bunki"]},
{"kind":"held","check":"repository","evidence":"public/bunki: pushed but not matched by content: branch main; if a merged pull request holds these commits, release the branch with niwa release add","paths":["public/bunki"]}],
"removal_answer":"held","blockers":[{"reason":"unpushed-work","detail":"d"}]}`

// removeWith removes a session with a niwa that refuses with answer, and gives
// what the page gets.
func removeWith(t *testing.T, answer string) ActResult {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "answer.json"), []byte(answer), 0o600); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n/bin/cat '" + filepath.Join(dir, "answer.json") + "'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "niwa"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	srv := removeServer(rootSource{"s1", t.TempDir()}, &remover{})
	srv.SetRemover(niwarun.Runner{SearchPath: []string{dir}})
	return decodeRemove(t, postRemove(t, srv, "d1", "{}"))
}

func TestARefusedRemovalNamesTheWork(t *testing.T) {
	res := removeWith(t, unpushedAnswer)
	if res.Result != "refused" || res.Reason != "unpushed-work" || res.Sentence != refusal.KeptSentence {
		t.Fatalf("answer %+v", res)
	}
	want := []string{
		"public/bunki, branch main: commits niwa doesn't find on the remote",
		"In niwa's words: public/bunki: commits the clone URL does not show: branch main, HEAD at commit a5e2bc9498b2",
		"In niwa's words: public/bunki: pushed but not matched by content: branch main; if a merged pull request holds these commits, release the branch with niwa release add",
	}
	if res.Kept == nil || !slices.Equal(res.Kept.Found, want) || res.Kept.More != 0 || len(res.Kept.Steps) != 2 || res.Kept.Note != "" {
		t.Fatalf("kept %+v, want %q and two steps", res.Kept, want)
	}
	// The command that deletes the work is only in niwa's detail, which the page
	// draws last.
	if said := strings.Join(append(res.Kept.Found, res.Kept.Steps...), "\n"); strings.Contains(said, "discard") {
		t.Errorf("the list or a step names the command that deletes the work:\n%s", said)
	}
	if !strings.Contains(res.Detail, "--discard-unpushed") {
		t.Errorf("niwa's detail went missing: %q", res.Detail)
	}
}

// The work bunki knows is listed also beside checks niwa couldn't make, which
// its document keeps apart from the losses, and beside a kind bunki doesn't know.
func TestARefusedRemovalNotesWhatItCannotExplain(t *testing.T) {
	unchecked := strings.Replace(unpushedAnswer, `"removal_answer":"held"`, `"removal_answer":"held-and-could-not-check",
"checks":[{"check":"repository","attempted":"compare branch a in public/koto with its remote","reason":"the remote didn't answer"}]`, 1)
	unknown := strings.Replace(unpushedAnswer, `"losses":[`, `"losses":[{"repo":"public/koto","kind":"made-up","detail":"x"},`, 1)
	for _, c := range []struct {
		answer, note string
		found        int
	}{{unchecked, refusal.UncheckedNote, 3}, {unknown, refusal.UnexplainedNote, 4}} {
		res := removeWith(t, c.answer)
		if res.Sentence != refusal.KeptSentence || res.Kept == nil || len(res.Kept.Found) != c.found || res.Kept.Note != c.note || len(res.Kept.Steps) != 2 {
			t.Errorf("answer %+v with kept %+v, want %d pieces, two steps and %q", res, res.Kept, c.found, c.note)
		}
	}
}

// With no work named there's no list: the reason's own sentence and niwa's
// detail, and between them to look first where the instance may hold work. Every
// other refusal reads as it did, also when niwa names work beside its reason.
func TestRefusalsWithoutAList(t *testing.T) {
	const holds = "This session's instance holds work that isn't pushed, so niwa didn't remove the session."
	edit := func(change func(doc map[string]any)) string {
		var doc map[string]any
		if err := json.Unmarshal([]byte(unpushedAnswer), &doc); err != nil {
			t.Fatal(err)
		}
		change(doc)
		out, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	for _, c := range []struct{ name, answer, sentence string }{
		{"no losses", edit(func(d map[string]any) { delete(d, "losses") }), holds + " " + refusal.LookUntold},
		{"empty losses", edit(func(d map[string]any) { d["losses"] = []any{} }), holds + " " + refusal.LookUntold},
		{"losses of another shape", edit(func(d map[string]any) { d["losses"] = "some" }), holds + " " + refusal.LookUntold},
		{"nothing but what niwa couldn't check", edit(func(d map[string]any) {
			d["losses"] = []any{map[string]any{"repo": "public/bunki", "kind": "unverified", "detail": "branch a: x"}, map[string]any{"kind": "scan-error"}}
		}), holds + " " + refusal.LookUnchecked},
		{"a running session that holds work", edit(func(d map[string]any) { d["reason"] = "session-running" }),
			"This session is still running, so niwa won't remove it. Stop it first."},
		{"nothing but checks that couldn't run", edit(func(d map[string]any) {
			delete(d, "losses")
			d["reason"], d["checks"] = "check-failed", []any{map[string]any{"check": "repository", "attempted": "a", "reason": "b"}}
		}), "niwa refused to remove the session. " + refusal.LookUnchecked},
		{"a failed check niwa doesn't name", edit(func(d map[string]any) {
			delete(d, "losses")
			d["reason"] = "check-failed"
		}), "niwa refused to remove the session."},
	} {
		t.Run(c.name, func(t *testing.T) {
			res := removeWith(t, c.answer)
			if res.Result != "refused" || res.Sentence != c.sentence || res.Kept != nil || !strings.HasPrefix(res.Detail, "instance inst-1 holds work") {
				t.Errorf("answer %+v with kept %+v, want %q, niwa's detail and no list", res, res.Kept, c.sentence)
			}
		})
	}
}

func TestARefusalsDetailHidesNothing(t *testing.T) {
	res := removeWith(t, `{"schema":"niwa.refusal/v1","reason":"session-running","detail":"a\u202eb\u001b[31m\nc"}`)
	if want := "ab[31m\nc"; res.Detail != want {
		t.Errorf("detail %q, want %q", res.Detail, want)
	}
}
