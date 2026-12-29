package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/kotostore"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// The values of the made-up settings files these tests write.
var madeUpValues = []string{"store.invalid", "made-up-bucket", "made-up-region", "made-up-access", "made-up-secret"}

const madeUpSettings = `{"env": {
	"KOTO_SESSION_BACKEND": "cloud", "KOTO_SESSION_CLOUD_ENDPOINT": "https://store.invalid",
	"KOTO_SESSION_CLOUD_BUCKET": "made-up-bucket", "KOTO_SESSION_CLOUD_REGION": "made-up-region",
	"KOTO_SESSION_CLOUD_ACCESS_KEY": "made-up-access", "KOTO_SESSION_CLOUD_SECRET_KEY": "made-up-secret"}}`

// instanceSource lists one session per id, each in a folder of the test's, whose
// harness session id is the id itself.
type instanceSource struct{ folders map[string]string }

func (f instanceSource) Sessions(context.Context, tasks.Roots) tasks.SourceResult {
	var ss []tasks.Session
	for id, folder := range f.folders {
		ss = append(ss, tasks.Session{DispatchID: id, SessionID: id, SessionName: id, InstancePath: folder, WorkspaceRoot: "/ws", Agent: "claude"})
	}
	return tasks.SourceResult{Mode: tasks.ModeListing, Sessions: ss}
}

// answerKoto stands in for koto for one question. Its tree's needs answer names
// raiser, histories are given in turn, the last one again and again, and answer
// is what an answer ends as. It keeps what each answer was given.
type answerKoto struct {
	raiser  string
	listing string
	listErr error
	content kotorun.Result
	answer  func(ctx context.Context) (kotorun.Result, error)

	mu        sync.Mutex
	histories []string
	read      int
	listed    []string
	sent      []string
}

func (k *answerKoto) identity() string { return k.raiser + "/000000000007" }

func (k *answerKoto) Needs(context.Context, kotorun.Anchor) (kotorun.Result, error) {
	return kotorun.Result{Stdout: []byte(fmt.Sprintf(`{"v":1,"items":[{"identity":%q,"question":"Ship it?","raised_by":%q,"age_seconds":600,
		"waiting_on":"person:owner","kind":"open","options":[{"label":"Yes","meaning":"ship"},{"label":"Do it another way","meaning":"say how"}]}],
		"unread":[],"limits":[],"covered":["x"]}`, k.identity(), k.raiser))}, nil
}

func (k *answerKoto) Content(context.Context, kotorun.NeedID) (kotorun.Result, error) {
	return k.content, nil
}

func (k *answerKoto) List(_ context.Context, dir kotorun.Dir) (kotorun.Result, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.listed = append(k.listed, dir.Arg())
	return kotorun.Result{Stdout: []byte(k.listing)}, k.listErr
}

func (k *answerKoto) History(_ context.Context, id kotorun.NeedID) (kotorun.Result, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	h := k.histories[min(k.read, len(k.histories)-1)]
	k.read++
	if h == "" {
		return kotorun.Result{}, errors.New("koto didn't finish")
	}
	return kotorun.Result{Stdout: []byte(strings.ReplaceAll(h, "IDENTITY", id.Arg()))}, nil
}

func (k *answerKoto) AnswerNeed(ctx context.Context, s kotostore.Settings, dir kotorun.Dir, o kotorun.Option, n kotorun.SessionName, d kotorun.Decision) (kotorun.Result, error) {
	k.mu.Lock()
	k.sent = append(k.sent, fmt.Sprintf("%s %s %s %s %v", dir.Arg(), o.Arg(), n.Arg(), d.Arg(), s.Known()))
	k.mu.Unlock()
	if k.answer == nil {
		return kotorun.Result{}, nil
	}
	return k.answer(ctx)
}

func (k *answerKoto) sentCount() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.sent)
}

const (
	openNow      = `{"v":1,"identity":"IDENTITY","open":true,"answer":null}`
	answeredNo   = `{"v":1,"identity":"IDENTITY","open":false,"answer":{"option":"No","settled_by":"person"}}`
	answeredOurs = `{"v":1,"identity":"IDENTITY","open":false,"answer":{"option":"Yes","settled_by":"person-program","program":"bunki"}}`
	withdrawn    = `{"v":1,"identity":"IDENTITY","open":false,"answer":null,"closed_by":{"kind":"withdrawn"}}`
)

// realFolder is a new folder, named with every link followed.
func realFolder(t *testing.T) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// instanceWith makes an instance folder with a settings file holding data.
func instanceWith(t *testing.T, data string) string {
	t.Helper()
	dir := realFolder(t)
	if err := os.Mkdir(filepath.Join(dir, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude", "settings.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// answerRig is a server for one session, top, whose tree holds koto's one
// question, already shown to the page with its content.
type answerRig struct {
	t    *testing.T
	srv  *Server
	h    http.Handler
	koto *answerKoto
	need pagedata.Need
}

func newAnswerRig(t *testing.T, koto *answerKoto, folders map[string]string) *answerRig {
	t.Helper()
	if koto.raiser == "" {
		koto.raiser = "anchor-top"
	}
	if koto.histories == nil {
		koto.histories = []string{openNow}
	}
	if koto.content.Stdout == nil {
		koto.content = saysSomething
	}
	srv := testServer(nil, instanceSource{folders}, &conversations{}, nil)
	srv.SetNeeds(koto)
	srv.SetContents(koto)
	srv.SetAnswers(koto)
	r := &answerRig{t: t, srv: srv, h: srv.Handler(), koto: koto}
	t.Cleanup(srv.contents.stop)
	eventually(t, "the question's content", func() bool {
		doc := needsDoc(t, get(t, r.h, "GET", "/api/tasks/top/needs", nil))
		if len(doc.Needs) != 1 {
			t.Fatalf("needs = %+v, want one", doc)
		}
		r.need = doc.Needs[0]
		return r.need.Content.Status != pagedata.ContentReading
	})
	return r
}

func (r *answerRig) path() string { return "/api/tasks/top/needs/" + r.koto.identity() + "/answer" }

func (r *answerRig) buttons() bool {
	r.t.Helper()
	rec := get(r.t, r.h, "GET", r.path(), nil)
	var doc pagedata.NeedAnswer
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &doc) != nil || doc.Schema != pagedata.NeedAnswerSchema {
		r.t.Fatalf("the look got %d %q", rec.Code, rec.Body.String())
	}
	return doc.Buttons
}

func (r *answerRig) press() *httptest.ResponseRecorder {
	r.t.Helper()
	return send(r.t, r.h, "POST", r.path(), `{"choice":"`+r.need.Choices[0].Key+`"}`, acting)
}

// pressed is a press's document, without its schema.
func (r *answerRig) pressed() pagedata.NeedAnswered {
	r.t.Helper()
	rec := r.press()
	var doc pagedata.NeedAnswered
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &doc) != nil || doc.Schema != pagedata.NeedAnsweredSchema {
		r.t.Fatalf("the press got %d %q", rec.Code, rec.Body.String())
	}
	return doc
}

func TestAPressRecordsTheChosenOptionFromTheAskersInstance(t *testing.T) {
	dir := instanceWith(t, madeUpSettings)
	r := newAnswerRig(t, &answerKoto{}, map[string]string{"top": dir})
	if !r.buttons() {
		t.Fatal("a question whose instance has its settings has no buttons")
	}
	if r.koto.sentCount() != 0 {
		t.Fatal("the look sent an answer")
	}
	if got := r.pressed(); got.Result != pagedata.AnswerRecorded || got.Reason != "" || got.TryAgain {
		t.Fatalf("the press = %+v, want recorded", got)
	}
	if want := dir + " --option=Yes anchor-top 000000000007 true"; r.koto.sentCount() != 1 || r.koto.sent[0] != want {
		t.Fatalf("koto got %q, want %q once", r.koto.sent, want)
	}
	if other := r.need.Choices[1]; other.Key != "" || !other.OwnWords {
		t.Errorf("the option that needs the person's own words = %+v, want no key and the mark", other)
	}
}

// The usual asker is a workflow in a worktree below the instance's folder.
func TestAWorkflowsQuestionIsAnsweredFromItsInstance(t *testing.T) {
	for _, c := range []struct {
		name string
		// at says which folder the workflow ran in, from the two instances'.
		listing func(top, other, below string) string
		listErr error
		want    bool
	}{
		{"in a worktree below", func(_, _, below string) string { return row("flow", below) }, nil, true},
		{"in the folder itself", func(top, _, _ string) string { return row("flow", top) }, nil, true},
		{"in another listed instance", func(_, other, _ string) string { return row("flow", other) }, nil, true},
		{"in no listed instance", func(_, _, _ string) string { return row("flow", "/") }, nil, false},
		{"in a folder that's gone", func(top, _, _ string) string { return row("flow", top+"/gone") }, nil, false},
		{"twice", func(top, _, below string) string { return row("flow", below) + "," + row("flow", top) }, nil, false},
		{"by a name that only starts the same", func(_, _, below string) string { return row("flow2", below) }, nil, false},
		{"a listing that failed", func(_, _, below string) string { return row("flow", below) }, errors.New("stopped"), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			top, other := instanceWith(t, madeUpSettings), instanceWith(t, madeUpSettings)
			below := filepath.Join(top, ".niwa", "worktrees", "repo-1")
			if err := os.MkdirAll(below, 0o700); err != nil {
				t.Fatal(err)
			}
			koto := &answerKoto{raiser: "flow", listing: `{"sessions":[` + c.listing(top, other, below) + `]}`, listErr: c.listErr}
			r := newAnswerRig(t, koto, map[string]string{"top": top, "other": other})
			if got := r.buttons(); got != c.want {
				t.Fatalf("buttons %v, want %v", got, c.want)
			}
			if len(koto.listed) != 1 || koto.listed[0] != top {
				t.Fatalf("koto listed %q, want the tree's own instance once", koto.listed)
			}
			if !c.want {
				if got := r.pressed(); got.Reason != pagedata.AnswerSettings || koto.sentCount() != 0 {
					t.Fatalf("a press = %+v with %d answers sent, want none sent", got, koto.sentCount())
				}
			}
		})
	}
}

func row(id, dir string) string { return fmt.Sprintf(`{"id":%q,"execution_dir":%q}`, id, dir) }

// A folder inside two listed instances says nothing about whose settings to use.
func TestAWorkflowInsideTwoInstancesHasNoButtons(t *testing.T) {
	outer := instanceWith(t, madeUpSettings)
	inner := filepath.Join(outer, "inner")
	if err := os.Mkdir(inner, 0o700); err != nil {
		t.Fatal(err)
	}
	koto := &answerKoto{raiser: "flow", listing: `{"sessions":[` + row("flow", inner) + `]}`}
	if newAnswerRig(t, koto, map[string]string{"top": outer, "other": inner}).buttons() {
		t.Fatal("a workflow inside two instances has buttons")
	}
}

func TestAnAskerNiwaDoesntListHasNoButtons(t *testing.T) {
	koto := &answerKoto{raiser: "anchor-gone", listing: `{"sessions":[]}`}
	r := newAnswerRig(t, koto, map[string]string{"top": instanceWith(t, madeUpSettings)})
	if r.buttons() || len(koto.listed) != 0 {
		t.Fatalf("an unlisted session's question has buttons, or koto listed %q", koto.listed)
	}
}

// The settings are read again at the press, so one that can't be used by then
// sends nothing.
func TestSettingsThatWentAwaySendNothing(t *testing.T) {
	dir := instanceWith(t, madeUpSettings)
	r := newAnswerRig(t, &answerKoto{}, map[string]string{"top": dir})
	if !r.buttons() {
		t.Fatal("no buttons")
	}
	if err := os.Chmod(filepath.Join(dir, ".claude", "settings.json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := r.pressed(); got.Result != pagedata.AnswerNotRecorded || got.Reason != pagedata.AnswerSettings || got.TryAgain {
		t.Fatalf("the press = %+v, want not recorded for its settings", got)
	}
	if r.koto.sentCount() != 0 {
		t.Fatal("an answer was sent")
	}
	if r.buttons() {
		t.Fatal("a settings file others can read gives buttons")
	}
}

func TestNothingIsSentUnlessTheQuestionIsOpen(t *testing.T) {
	for _, c := range []struct {
		name, history string
		want          pagedata.NeedAnswered
	}{
		{"answered elsewhere", answeredNo, pagedata.NeedAnswered{Result: pagedata.AnswerAnswered, Answer: &pagedata.ShownText{Text: "No"}}},
		{"closed", withdrawn, pagedata.NeedAnswered{Result: pagedata.AnswerAnswered, Reason: pagedata.AnswerClosed}},
		{"unread", "", pagedata.NeedAnswered{Result: pagedata.AnswerNotRecorded, Reason: pagedata.AnswerNotChecked, TryAgain: true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newAnswerRig(t, &answerKoto{histories: []string{c.history}}, map[string]string{"top": instanceWith(t, madeUpSettings)})
			got := r.pressed()
			c.want.Schema = pagedata.NeedAnsweredSchema
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("the press = %+v, want %+v", got, c.want)
			}
			if r.koto.sentCount() != 0 {
				t.Error("an answer was sent")
			}
		})
	}
}

// A koto bunki stopped may have recorded the answer: that's never said to be not
// recorded, and the question is read again.
func TestAStoppedAnswerIsReadAgain(t *testing.T) {
	stopped := func(context.Context) (kotorun.Result, error) {
		return kotorun.Result{}, errors.New("koto didn't finish")
	}
	for after, want := range map[string]string{openNow: pagedata.AnswerNotKnown, "": pagedata.AnswerNotKnown, answeredOurs: pagedata.AnswerRecorded, answeredNo: pagedata.AnswerNotRecorded} {
		koto := &answerKoto{histories: []string{openNow, after}, answer: stopped}
		r := newAnswerRig(t, koto, map[string]string{"top": instanceWith(t, madeUpSettings)})
		if got := r.pressed(); got.Result != want || got.TryAgain {
			t.Errorf("after %q the press = %+v, want %s", after, got, want)
		}
		if koto.read != 2 {
			t.Errorf("the question was read %d times, want before and after", koto.read)
		}
	}
}

func TestOnePressAtATimePerQuestion(t *testing.T) {
	hold, began := make(chan struct{}), make(chan struct{})
	koto := &answerKoto{answer: func(ctx context.Context) (kotorun.Result, error) {
		close(began)
		<-hold
		return kotorun.Result{}, ctx.Err()
	}}
	r := newAnswerRig(t, koto, map[string]string{"top": instanceWith(t, madeUpSettings)})
	first := make(chan *httptest.ResponseRecorder)
	go func() { first <- r.press() }()
	<-began
	if rec := r.press(); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "answering") {
		t.Errorf("a second press got %d %q, want 409", rec.Code, rec.Body.String())
	}
	close(hold)
	if rec := <-first; rec.Code != 200 || koto.sentCount() != 1 {
		t.Errorf("the first press got %d, with %d sent; want 200 and one", rec.Code, koto.sentCount())
	}
	koto.answer = nil
	if got := r.pressed(); got.Result != pagedata.AnswerRecorded {
		t.Errorf("a press after the first ended = %+v", got)
	}
}

// The page going away doesn't end koto's run, which may be writing.
func TestAPressGoesOnWithoutItsPage(t *testing.T) {
	ctx, leave := context.WithCancel(context.Background())
	var ended error
	koto := &answerKoto{answer: func(run context.Context) (kotorun.Result, error) {
		leave()
		time.Sleep(20 * time.Millisecond)
		ended = run.Err()
		return kotorun.Result{}, nil
	}}
	r := newAnswerRig(t, koto, map[string]string{"top": instanceWith(t, madeUpSettings)})
	req := httptest.NewRequest("POST", "http://"+addr+r.path(), strings.NewReader(`{"choice":"`+r.need.Choices[0].Key+`"}`)).WithContext(ctx)
	req.Header.Set("X-Bunki-Credential", cred)
	r.srv.pressAnswer(httptest.NewRecorder(), withPath(req, "top", koto.raiser))
	if koto.sentCount() != 1 || ended != nil {
		t.Fatalf("%d answers were sent, and the run's context ended with %v", koto.sentCount(), ended)
	}
}

func withPath(r *http.Request, id, session string) *http.Request {
	r.SetPathValue("id", id)
	r.SetPathValue("session", session)
	r.SetPathValue("decision", "000000000007")
	return r
}

func TestAPressNamesAListedQuestionAndItsOption(t *testing.T) {
	r := newAnswerRig(t, &answerKoto{}, map[string]string{"top": instanceWith(t, madeUpSettings), "other": instanceWith(t, madeUpSettings)})
	good := `{"choice":"` + r.need.Choices[0].Key + `"}`
	for _, c := range []struct {
		name, path, body string
		code             int
	}{
		{"no body", r.path(), ``, 400},
		{"no choice", r.path(), `{}`, 400},
		{"a choice that isn't text", r.path(), `{"choice":1}`, 400},
		{"too long a body", r.path(), `{"choice":"` + strings.Repeat("a", 2000) + `"}`, 400},
		{"a label for a key", r.path(), `{"choice":"Yes"}`, 404},
		{"another question", "/api/tasks/top/needs/anchor-top/000000000008/answer", good, 404},
		{"another session's tree", "/api/tasks/other/needs/anchor-top/000000000007/answer", good, 404},
		{"a session that isn't listed", "/api/tasks/gone/needs/anchor-top/000000000007/answer", good, 404},
	} {
		if rec := send(t, r.h, "POST", c.path, c.body, acting); rec.Code != c.code {
			t.Errorf("%s: %d %q, want %d", c.name, rec.Code, rec.Body.String(), c.code)
		}
		if c.code == 404 && c.path != r.path() {
			if rec := get(t, r.h, "GET", c.path, nil); rec.Code != 404 {
				t.Errorf("a look at %s: %d, want 404", c.name, rec.Code)
			}
		}
	}
	if r.koto.sentCount() != 0 {
		t.Error("an answer was sent")
	}
}

// A press needs what every act of the page does.
func TestAPressIsGuarded(t *testing.T) {
	r := newAnswerRig(t, &answerKoto{}, map[string]string{"top": instanceWith(t, madeUpSettings)})
	for name, headers := range map[string]map[string]string{
		"no credential": {"X-Bunki-Credential": "", "Origin": acting["Origin"]},
		"no origin":     {},
	} {
		if rec := send(t, r.h, "POST", r.path(), `{"choice":"`+r.need.Choices[0].Key+`"}`, headers); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d, want 403", name, rec.Code)
		}
	}
	if r.koto.sentCount() != 0 {
		t.Error("an answer was sent")
	}
}

func TestNoAnswererNoQuestion(t *testing.T) {
	r := newAnswerRig(t, &answerKoto{}, map[string]string{"top": instanceWith(t, madeUpSettings)})
	r.srv.answers = nil
	if rec := r.press(); rec.Code != 404 {
		t.Errorf("a press without a koto got %d, want 404", rec.Code)
	}
}

// TestSettingsReachNobodyButKoto presses through the real runner, with a koto
// that gives its environment back in every way it can fail, and looks for the
// made-up values in all that bunki-core logs and answers.
func TestSettingsReachNobodyButKoto(t *testing.T) {
	for name, end := range map[string]string{"recorded": "exit 0", "exit 1": "exit 1", "refused": "exit 2", "not written": "exit 3", "killed": "kill -9 $$"} {
		t.Run(name, func(t *testing.T) {
			dir := instanceWith(t, madeUpSettings)
			bin, seen := t.TempDir(), filepath.Join(t.TempDir(), "seen")
			script := "#!/bin/sh\ncase \"$2\" in\n" +
				"history) printf '{\"v\":1,\"identity\":\"anchor-top/000000000007\",\"open\":true}'; env >> " + seen + ".history;;\n" +
				"answer) env > " + seen + "; echo \"$*\" > " + seen + ".args; printf '{\"code\":\"session_place_unread\",\"reason\":\"%s\",\"error\":\"%s\"}' \"$KOTO_SESSION_CLOUD_SECRET_KEY\" \"$KOTO_SESSION_CLOUD_ACCESS_KEY\"; env >&2; " + end + ";;\nesac\n"
			if err := os.WriteFile(filepath.Join(bin, "koto"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			r := newAnswerRig(t, &answerKoto{}, map[string]string{"top": dir})
			var log bytes.Buffer
			r.srv.SetLog(&log)
			r.srv.SetAnswers(kotorun.Runner{SearchPath: []string{bin, "/usr/bin", "/bin"}})
			look := get(t, r.h, "GET", r.path(), nil)
			press := r.press()
			if look.Code != 200 || press.Code != 200 {
				t.Fatalf("the look got %d and the press %d", look.Code, press.Code)
			}
			read := func(name string) string {
				b, err := os.ReadFile(name)
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			got := read(seen)
			for _, v := range madeUpValues {
				if !strings.Contains(got, v) {
					t.Errorf("koto's answer didn't get %s", v)
				}
				for where, text := range map[string]string{
					"the log": log.String(), "the look": look.Body.String(), "the press": press.Body.String(),
					"koto's arguments": read(seen + ".args"), "the read of the question": read(seen + ".history"),
					"the headers": fmt.Sprint(look.Header(), press.Header()),
				} {
					if strings.Contains(text, v) {
						t.Errorf("%s holds %s", where, v)
					}
				}
			}
		})
	}
}
