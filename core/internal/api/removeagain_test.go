package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// What niwa 0.72.1 gives as the detail of each of the two refusals that can
// pass by themselves.
const (
	inUseDetail = "1 process is still using instance inst-1: 4100 (node build); nothing was removed; " +
		"end it by hand with kill 4100 once nobody needs it, then run niwa cleanup again"
	gateHead = "the workspace's before-removal gate kept instance inst-1: "
	gateTail = "; once that is settled, run niwa cleanup again"
)

// A refusal that can pass by itself says that trying again in a few minutes is
// enough, and only such a one does. A check says so when niwa's answer shows
// that its time ran out.
func TestARefusedRemovalSaysWhenToTryAgain(t *testing.T) {
	type blocker struct {
		Reason string `json:"reason"`
		Detail string `json:"detail"`
	}
	inUse := blocker{"instance-in-use", inUseDetail}
	gate := func(why string) blocker { return blocker{"removal-gate", gateHead + why + gateTail} }
	const (
		used     = "Something still uses this session's folder, so niwa didn't remove the session. You can try again in a few minutes."
		stopped  = "A check stopped the removal, so niwa didn't remove the session."
		late     = "A check before the removal ran out of time, so niwa didn't remove the session. You can try again in a few minutes."
		both     = "Something still uses this session's folder and a check stopped the removal, so niwa didn't remove the session. Trying again in a few minutes helps only once the check allows it."
		bothLate = "Something still uses this session's folder and a check before the removal ran out of time, so niwa didn't remove the session. You can try again in a few minutes."
		more     = "Something still uses this session's folder, so niwa didn't remove the session. Trying again in a few minutes helps only once the rest of what niwa names is settled."
	)
	for _, c := range []struct {
		name     string
		blockers []blocker
		want     string
	}{
		{"a program in the folder", []blocker{inUse}, used},
		{"a check that found an open question", []blocker{gate(`reason from before_remove: "an open question holds it"`)}, stopped},
		{"a check whose own words speak of time", []blocker{gate(`reason from before_remove: "the run: before_remove timed out after 30s"`)}, stopped},
		{"a check that couldn't start", []blocker{gate("before_remove could not run: the shell exited with status 127")}, stopped},
		{"a check that timed out", []blocker{gate("before_remove timed out after 30s")}, late},
		{"a check there was no time left for", []blocker{gate("this step's 2m0s before_remove time ran out before it could ask")}, late},
		{"a check whose settings took too long", []blocker{gate("this step's before_remove time ran out while its secrets and settings were looked up")}, late},
		{"a check the pass had no time for", []blocker{gate("the pass's time ran out before before_remove could ask")}, late},
		{"both, the check with a reason", []blocker{gate(`reason from before_remove: "an unfinished run"`), inUse}, both},
		{"both, the check timed out", []blocker{gate("before_remove timed out after 30s"), inUse}, bothLate},
		{"a program and unpushed work", []blocker{inUse, {"unpushed-work", "2 commits aren't pushed"}}, more},
		{"a check that timed out and unpushed work", []blocker{gate("before_remove timed out after 30s"), {"unpushed-work", "2 commits aren't pushed"}}, stopped},
	} {
		t.Run(c.name, func(t *testing.T) {
			detail := c.blockers[0].Detail
			if len(c.blockers) > 1 {
				detail = "2 things block the cleanup of instance inst-1; nothing was removed\n1. " + detail + "\n2. " + c.blockers[1].Detail
			}
			doc, err := json.Marshal(map[string]any{
				"schema": "niwa.refusal/v1", "command": "cleanup", "request": map[string]string{"target": "s1"},
				"reason": c.blockers[0].Reason, "detail": detail, "blockers": c.blockers,
			})
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "answer.json"), doc, 0o600); err != nil {
				t.Fatal(err)
			}
			script := "#!/bin/sh\n/bin/cat '" + filepath.Join(dir, "answer.json") + "'\nexit 1\n"
			if err := os.WriteFile(filepath.Join(dir, "niwa"), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			srv := removeServer(rootSource{"s1", t.TempDir()}, &remover{})
			srv.SetRemover(niwarun.Runner{SearchPath: []string{dir}})
			res := decodeRemove(t, postRemove(t, srv, "d1", "{}"))
			if res.Result != "refused" || res.Reason != c.blockers[0].Reason || res.Detail != detail {
				t.Fatalf("answer %+v, want niwa's refusal", res)
			}
			if res.Sentence != c.want {
				t.Errorf("the window says %q, want %q", res.Sentence, c.want)
			}
			// niwa's text, beneath, is where ending a program is spoken of.
			if strings.Contains(res.Sentence, "kill") || strings.Contains(res.Sentence, " end ") {
				t.Errorf("the window's own sentence says to end a program: %q", res.Sentence)
			}
		})
	}
}
