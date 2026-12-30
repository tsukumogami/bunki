package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
)

// wantNoWord looks, and wants what a look says that couldn't find out: neither yes
// nor no, and no reason.
func (r *answerRig) wantNoWord() {
	r.t.Helper()
	rec := get(r.t, r.h, "GET", r.path(), nil)
	if rec.Code != 503 || rec.Body.String() != "busy, try again\n" {
		r.t.Errorf("the look got %d %q, want a 503 that says neither yes nor no", rec.Code, rec.Body.String())
	}
}

// refusedList is answerKoto with a listing koto refuses.
type refusedList struct{ *answerKoto }

func (k refusedList) List(ctx context.Context, dir kotorun.Dir) (kotorun.Result, error) {
	res, err := k.answerKoto.List(ctx, dir)
	res.ExitCode = 1
	return res, err
}

// The page keeps a no, so a look says it only when koto gave its word: a read of
// the listing or of the question that failed is no no, and the next look, once
// koto answers, says yes.
func TestAWorkflowsFailedLookIsNotANo(t *testing.T) {
	top := instanceWith(t, madeUpSettings)
	listing := `{"sessions":[` + row("flow", top) + `]}`
	for name, fail := range map[string]func(r *answerRig){
		"a listing that failed":     func(r *answerRig) { r.koto.listErr = errors.New("stopped") },
		"a listing koto refused":    func(r *answerRig) { r.srv.SetAnswers(refusedList{r.koto}) },
		"a listing out of shape":    func(r *answerRig) { r.koto.listing = `{}` },
		"a listing cut short":       func(r *answerRig) { r.koto.listing = listing[:len(listing)-2] },
		"a listing with no name":    func(r *answerRig) { r.koto.listing = `{"sessions":[{}]}` },
		"a question not read":       func(r *answerRig) { r.koto.histories = []string{""} },
		"a history out of shape":    func(r *answerRig) { r.koto.histories = []string{"{}"} },
		"a history of another need": func(r *answerRig) { r.koto.histories = []string{strings.ReplaceAll(openNow, "IDENTITY", "other/1")} },
	} {
		t.Run(name, func(t *testing.T) {
			r := newAnswerRig(t, &answerKoto{raiser: "flow", listing: listing}, map[string]string{"top": top})
			fail(r)
			r.wantNoWord()
			r.koto.listErr, r.koto.listing, r.koto.histories = nil, listing, []string{openNow}
			r.srv.SetAnswers(r.koto)
			if !r.buttons() {
				t.Error("the look after it says no")
			}
		})
	}
}

// What koto did say is a no, however often the page asks: an instance its listing
// doesn't tell for sure, settings that can't be used, and a question that isn't the
// person's to answer now.
func TestAWorkflowsLookSaysARealNo(t *testing.T) {
	top := instanceWith(t, madeUpSettings)
	in := row("flow", top)
	for _, c := range []struct{ name, folder, rows, history string }{
		{"not in the listing", top, row("flow2", top), openNow},
		{"twice in the listing", top, in + "," + in, openNow},
		{"in no listed instance", top, row("flow", "/"), openNow},
		{"in the listing with no folder", top, `{"id":"flow"}`, openNow},
		{"no settings", realFolder(t), "", openNow},
		{"answered", top, in, answeredNo},
		{"withdrawn", top, in, withdrawn},
		{"passed on", top, in, passedOn},
		{"an older koto", top, in, openOldKoto},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.rows == "" {
				c.rows = row("flow", c.folder)
			}
			koto := &answerKoto{raiser: "flow", listing: `{"sessions":[` + c.rows + `]}`, histories: []string{c.history}}
			if newAnswerRig(t, koto, map[string]string{"top": c.folder}).buttons() {
				t.Error("the look says yes")
			}
		})
	}
}

// No koto at all, or one that can't be started, says nothing either: neither for the
// listing a workflow's question needs nor for the read of a session's own.
func TestAWorkflowsLookWithNoKotoIsNotANo(t *testing.T) {
	none, bad := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(bad, "koto"), []byte("#!/no/such/interpreter\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{"no koto": none, "a koto that can't be started": bad} {
		for asker, raiser := range map[string]string{"a workflow": "flow", "a session": "anchor-top"} {
			t.Run(name+", asked by "+asker, func(t *testing.T) {
				r := newAnswerRig(t, &answerKoto{raiser: raiser}, map[string]string{"top": instanceWith(t, madeUpSettings)})
				r.srv.SetAnswers(kotorun.Runner{SearchPath: []string{dir}})
				r.wantNoWord()
			})
		}
	}
}

// stoppedLook is the real runner whose listing, or read of the question, passes its
// deadline once koto has made the file printed, long before its own limit.
type stoppedLook struct {
	kotorun.Runner
	printed string
	listing bool
}

func (k stoppedLook) limit(ctx context.Context, stop bool) context.Context {
	if !stop {
		return ctx
	}
	c := pastDeadline{ctx, make(chan struct{})}
	go func() {
		defer close(c.passed)
		for until := time.Now().Add(ShutdownLimit); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
			if _, err := os.Stat(k.printed); err == nil {
				return
			}
		}
	}()
	return c
}

func (k stoppedLook) List(ctx context.Context, dir kotorun.Dir) (kotorun.Result, error) {
	return k.Runner.List(k.limit(ctx, k.listing), dir)
}

func (k stoppedLook) History(ctx context.Context, id kotorun.NeedID) (kotorun.Result, error) {
	return k.Runner.History(k.limit(ctx, !k.listing), id)
}

// A koto that's too slow for a look is stopped at its limit, through the real
// runner. By then it has printed a whole answer that would make it a yes, and its
// environment. The look says neither yes nor no, and nothing of what koto printed is
// in its answer or the log.
func TestAStoppedLookIsNotANo(t *testing.T) {
	EmptyEnvironment(t)
	const marker = "made-up-output"
	for _, slow := range []string{"", "list", "history"} {
		t.Run("slow: "+slow, func(t *testing.T) {
			dir, bin := instanceWith(t, madeUpSettings), t.TempDir()
			printed := filepath.Join(t.TempDir(), "printed")
			answers := func(verb, says string) string {
				end := "exit 0"
				if verb == slow {
					end = "echo " + marker + "; env; touch " + printed + "; sleep 30"
				}
				return verb + ") echo '" + says + "'; " + end + ";;\n"
			}
			script := "#!/bin/sh\ncase \"$2\" in\n" +
				answers("list", `{"sessions":[`+row("flow", dir)+`]}`) +
				answers("history", strings.ReplaceAll(openNow, "IDENTITY", "flow/000000000007")) + "esac\n"
			if err := os.WriteFile(filepath.Join(bin, "koto"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			r := newAnswerRig(t, &answerKoto{raiser: "flow"}, map[string]string{"top": dir})
			var feedLog bytes.Buffer
			r.srv.SetLog(&feedLog)
			output := programOutput(t)
			runner := kotorun.Runner{SearchPath: []string{bin, "/usr/bin", "/bin"}}
			if slow == "" {
				if r.srv.SetAnswers(runner); !r.buttons() {
					t.Fatal("a koto that answers in time gives no buttons")
				}
				return
			}
			r.srv.SetAnswers(stoppedLook{runner, printed, slow == "list"})
			rec := get(t, r.h, "GET", r.path(), nil)
			if _, err := os.Stat(printed); err != nil {
				t.Fatal("koto wasn't slow")
			}
			if rec.Code != 503 || rec.Body.String() != "busy, try again\n" {
				t.Errorf("the look got %d %s, want a 503 that says neither yes nor no", rec.Code, masking(rec.Body.String(), append(madeUpValues, marker)))
			}
			for where, text := range map[string]string{"the log": feedLog.String(), "the program's output": output()} {
				if text != "" {
					t.Errorf("%s holds %d bytes, want nothing", where, len(text))
				}
			}
			for _, v := range append([]string{marker, onlyPath}, madeUpValues...) {
				if strings.Contains(fmt.Sprint(rec.Header()), v) {
					t.Error("the headers hold what koto printed, or a setting")
				}
			}
		})
	}
}
