package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/kotostore"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/tools/offreal"
)

// The values of the made-up settings files these tests write.
var madeUpValues = []string{"store.invalid", "made-up-bucket", "made-up-region", "made-up-access", "made-up-secret", "made-up-style"}

const madeUpSettings = `{"env": {
	"KOTO_SESSION_BACKEND": "cloud", "KOTO_SESSION_CLOUD_ENDPOINT": "https://store.invalid",
	"KOTO_SESSION_CLOUD_BUCKET": "made-up-bucket", "KOTO_SESSION_CLOUD_REGION": "made-up-region",
	"KOTO_SESSION_CLOUD_ACCESS_KEY": "made-up-access", "KOTO_SESSION_CLOUD_SECRET_KEY": "made-up-secret",
	"KOTO_SESSION_CLOUD_PATH_STYLE": "made-up-style"}}`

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
	onList  func()
	content kotorun.Result
	answer  func(ctx context.Context) (kotorun.Result, error)

	mu        sync.Mutex
	histories []string
	read      int
	listed    []string
	sent      []string
	stores    []string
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
	if k.onList != nil {
		k.onList()
	}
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
	k.stores = append(k.stores, strings.Join(s.StoreEnv(), "\n"))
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
	openNow      = `{"v":1,"identity":"IDENTITY","open":true,"addressee":{"typed":true,"kind":"person","handle":"owner"},"answer":null,"unread":[]}`
	openOldKoto  = `{"v":1,"identity":"IDENTITY","open":true,"addressee":{"typed":true,"kind":"person","handle":"owner"},"answer":null}`
	passedOn     = `{"v":1,"identity":"IDENTITY","open":true,"addressee":{"typed":true,"kind":"session","name":"manager"},"answer":null,"unread":[]}`
	answeredNo   = `{"v":1,"identity":"IDENTITY","open":false,"answer":{"option":"No","settled_by":"person"}}`
	answeredOurs = `{"v":1,"identity":"IDENTITY","open":false,"answer":{"option":"Yes","settled_by":"person-program","program":"bunki"}}`
	withdrawn    = `{"v":1,"identity":"IDENTITY","open":false,"answer":{"outcome":"withdrawn","text":null},"closed_by":null,"unread":[]}`
	moot         = `{"v":1,"identity":"IDENTITY","open":false,"answer":null,"closed_by":{"kind":"moot"},"unread":[]}`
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
	srv.SetLog(os.Stderr) // so that TestNothingIsPrinted sees it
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

// A tree can show a question that another listed session raised. Its answer goes out
// from that session's instance with that instance's settings, not the tree's.
func TestAnotherSessionsQuestionIsAnsweredWithItsOwnSettings(t *testing.T) {
	top := instanceWith(t, madeUpSettings)
	other := instanceWith(t, strings.ReplaceAll(madeUpSettings, "made-up-", "the-askers-"))
	r := newAnswerRig(t, &answerKoto{raiser: "anchor-other"}, map[string]string{"top": top, "other": other})
	if !r.buttons() {
		t.Fatal("another session's question has no buttons")
	}
	if got := r.pressed(); got.Result != pagedata.AnswerRecorded {
		t.Fatalf("the press = %+v, want recorded", got)
	}
	if want := other + " --option=Yes anchor-other 000000000007 true"; r.koto.sentCount() != 1 || r.koto.sent[0] != want {
		t.Fatalf("koto got %q, want %q once", r.koto.sent, want)
	}
	if store := r.koto.stores[0]; !strings.Contains(store, "the-askers-bucket") || strings.Contains(store, "made-up-") {
		t.Errorf("koto got the settings %q, want the asker's own", store)
	}
}

// A session id that niwa wouldn't take names no session, even when a listed one has it: its
// question gets no buttons, and a press on it sends nothing. The list of sessions takes this id;
// one with ".." or "~" is never listed, so it would prove nothing here.
func TestAnAskerWithAMalformedIDIsNotAnswered(t *testing.T) {
	top, other := instanceWith(t, madeUpSettings), instanceWith(t, madeUpSettings)
	r := newAnswerRig(t, &answerKoto{raiser: "anchor--a"}, map[string]string{"top": top, "-a": other})
	if r.buttons() {
		t.Error("a question of a session with a malformed id has buttons")
	}
	if got := r.pressed(); got.Reason != pagedata.AnswerSettings || r.koto.sentCount() != 0 {
		t.Errorf("the press got %+v and koto got %q, want settings and nothing sent", got, r.koto.sent)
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
		{"in a folder whose name only starts the same", func(top, _, _ string) string { return row("flow", top+"-2") }, nil, false},
		{"in a folder that's gone", func(top, _, _ string) string { return row("flow", top+"/gone") }, nil, false},
		{"twice", func(top, _, below string) string { return row("flow", below) + "," + row("flow", top) }, nil, false},
		{"by a name that only starts the same", func(_, _, below string) string { return row("flow2", below) }, nil, false},
		// Nobody knows then where the session runs, so the press says that it couldn't check
		// and may be made again. It isn't "settings": those weren't looked at, and the page
		// takes that word as final.
		{"a listing that failed", func(_, _, below string) string { return row("flow", below) }, errors.New("stopped"), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			top, other := instanceWith(t, madeUpSettings), instanceWith(t, madeUpSettings)
			below := filepath.Join(top, ".niwa", "worktrees", "repo-1")
			for _, dir := range []string{below, top + "-2"} {
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			koto := &answerKoto{raiser: "flow", listing: `{"sessions":[` + c.listing(top, other, below) + `]}`, listErr: c.listErr}
			r := newAnswerRig(t, koto, map[string]string{"top": top, "other": other})
			if c.listErr != nil {
				r.wantNoWord()
			} else if got := r.buttons(); got != c.want {
				t.Fatalf("buttons %v, want %v", got, c.want)
			}
			if len(koto.listed) != 1 || koto.listed[0] != top {
				t.Fatalf("koto listed %q, want the tree's own instance once", koto.listed)
			}
			if !c.want {
				reason, again := pagedata.AnswerSettings, false
				if c.listErr != nil {
					reason, again = pagedata.AnswerNotChecked, true
				}
				if got := r.pressed(); got.Reason != reason || got.TryAgain != again || koto.sentCount() != 0 {
					t.Fatalf("a press = %+v with %d answers sent, want %s, a second try %v and none sent", got, koto.sentCount(), reason, again)
				}
			}
		})
	}
}

func row(id, dir string) string { return fmt.Sprintf(`{"id":%q,"execution_dir":%q}`, id, dir) }

// A folder inside two listed instances says nothing about whose settings to use, though each
// has its own and whichever is listed first.
func TestAWorkflowInsideTwoInstancesHasNoButtons(t *testing.T) {
	outer := instanceWith(t, madeUpSettings)
	inner := filepath.Join(outer, "inner")
	if err := os.Rename(instanceWith(t, madeUpSettings), inner); err != nil {
		t.Fatal(err)
	}
	for _, folders := range []map[string]string{{"top": outer, "other": inner}, {"top": inner, "other": outer}} {
		koto := &answerKoto{raiser: "flow", listing: `{"sessions":[` + row("flow", inner) + `]}`}
		r := newAnswerRig(t, koto, folders)
		if r.buttons() {
			t.Errorf("%v: a workflow inside two instances has buttons", folders)
		}
		if got := r.pressed(); got.Reason != pagedata.AnswerSettings || koto.sentCount() != 0 {
			t.Errorf("%v: a press = %+v with %d answers sent, want none sent", folders, got, koto.sentCount())
		}
	}
}

// koto isn't asked for the sessions of a folder that isn't there.
func TestAWorkflowOfAnInstanceThatIsGoneHasNoButtons(t *testing.T) {
	koto := &answerKoto{raiser: "flow", listing: `{"sessions":[]}`}
	r := newAnswerRig(t, koto, map[string]string{"top": filepath.Join(realFolder(t), "gone")})
	if r.buttons() || len(koto.listed) != 0 {
		t.Fatalf("a workflow of an instance that's gone has buttons, or koto listed %q", koto.listed)
	}
}

func TestAnAskerNiwaDoesntListHasNoButtons(t *testing.T) {
	koto := &answerKoto{raiser: "anchor-gone", listing: `{"sessions":[]}`}
	r := newAnswerRig(t, koto, map[string]string{"top": instanceWith(t, madeUpSettings)})
	if r.buttons() || len(koto.listed) != 0 {
		t.Fatalf("an unlisted session's question has buttons, or koto listed %q", koto.listed)
	}
}

// koto isn't asked about an asker that has no name.
func TestAnAskerWithNoNameHasNoInstance(t *testing.T) {
	koto := &answerKoto{listing: `{"sessions":[]}`}
	r := newAnswerRig(t, koto, map[string]string{"top": instanceWith(t, madeUpSettings)})
	req := withPath(httptest.NewRequest("GET", "http://"+addr+r.path(), nil), "top", "anchor-top")
	a, ok := r.srv.findNeed(httptest.NewRecorder(), req)
	if !ok {
		t.Fatal("the question isn't found")
	}
	a.raiser = kotorun.SessionName{}
	if folder, _ := r.srv.askersInstance(context.Background(), a); folder != "" || len(koto.listed) != 0 {
		t.Fatalf("an asker with no name is in %q, and koto listed %q; want neither", folder, koto.listed)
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

// The read before a press decides, whatever the list the page drew from said. The
// look reads the question the same way, so none of these has buttons, and the one
// that couldn't be read gets no word.
func TestNothingIsSentUnlessTheQuestionIsOpen(t *testing.T) {
	for _, c := range []struct {
		name, history string
		want          pagedata.NeedAnswered
	}{
		{"answered elsewhere", answeredNo, pagedata.NeedAnswered{Result: pagedata.AnswerAnswered, Answer: &pagedata.ShownText{Text: "No"}}},
		{"withdrawn", withdrawn, pagedata.NeedAnswered{Result: pagedata.AnswerAnswered, Reason: pagedata.AnswerClosed}},
		{"moot", moot, pagedata.NeedAnswered{Result: pagedata.AnswerAnswered, Reason: pagedata.AnswerClosed}},
		{"waiting on somebody else", passedOn, pagedata.NeedAnswered{Result: pagedata.AnswerNotRecorded, Reason: pagedata.AnswerPassedOn}},
		{"a koto that doesn't check where the session runs", openOldKoto, pagedata.NeedAnswered{Result: pagedata.AnswerNotRecorded, Reason: pagedata.AnswerUpdateKoto}},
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
			if c.history == "" {
				r.wantNoWord()
			} else if r.buttons() {
				t.Error("the question has buttons")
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

// Two looks run at once at most, and one that finds both taken waits.
func TestLooksWaitForASlot(t *testing.T) {
	top := instanceWith(t, madeUpSettings)
	began, hold := make(chan struct{}, 3), make(chan struct{})
	koto := &answerKoto{raiser: "flow", listing: `{"sessions":[` + row("flow", top) + `]}`, onList: func() { began <- struct{}{}; <-hold }}
	r := newAnswerRig(t, koto, map[string]string{"top": top})
	done := make(chan int, AnswerLookSlots+1)
	for range AnswerLookSlots + 1 {
		go func() { done <- get(t, r.h, "GET", r.path(), nil).Code }()
	}
	for range AnswerLookSlots {
		<-began
	}
	select {
	case <-began:
		t.Error("a look started koto with every slot taken")
	case <-time.After(100 * time.Millisecond):
	}
	close(hold)
	for range AnswerLookSlots + 1 {
		if code := <-done; code != 200 {
			t.Errorf("a look got %d, want 200", code)
		}
	}
}

// A look whose page has gone gives up its wait for a slot, reads nothing and says
// nothing.
func TestLooksWaitNoLongerThanTheirPage(t *testing.T) {
	koto := &answerKoto{raiser: "flow", listing: `{"sessions":[]}`}
	r := newAnswerRig(t, koto, map[string]string{"top": instanceWith(t, madeUpSettings)})
	for range AnswerLookSlots {
		r.srv.answerLooks <- struct{}{}
	}
	ctx, leave := context.WithCancel(context.Background())
	leave()
	rec, ended := httptest.NewRecorder(), make(chan struct{})
	go func() {
		r.srv.lookAnswer(rec, withPath(httptest.NewRequest("GET", "http://"+addr+r.path(), nil).WithContext(ctx), "top", koto.raiser))
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(ShutdownLimit):
		t.Fatal("a look with no page still waits for a slot")
	}
	if rec.Body.Len() != 0 || len(koto.listed) != 0 {
		t.Errorf("a look with no page got %q, and koto listed %q; want neither", rec.Body.String(), koto.listed)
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

// A bunki-core that stops ends the answer's run and waits for it, and nobody can say
// then what koto had written.
func TestStopRunsEndsAPress(t *testing.T) {
	began, cut, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	koto := &answerKoto{answer: func(ctx context.Context) (kotorun.Result, error) {
		close(began)
		select {
		case <-ctx.Done():
			close(cut)
		case <-time.After(ShutdownLimit):
		}
		<-release
		return kotorun.Result{}, errors.New("koto was stopped")
	}}
	r := newAnswerRig(t, koto, map[string]string{"top": instanceWith(t, madeUpSettings)})
	pressed, stopped := make(chan *httptest.ResponseRecorder, 1), make(chan struct{})
	go func() { pressed <- r.press() }()
	select {
	case <-began:
	case rec := <-pressed:
		t.Fatalf("the press ended with %d %s before it sent anything", rec.Code, rec.Body.String())
	case <-time.After(ShutdownLimit):
		t.Fatal("the press sent nothing")
	}
	go func() {
		r.srv.StopRuns(0)
		close(stopped)
	}()
	select {
	case <-cut:
	case <-time.After(ShutdownLimit):
		t.Error("StopRuns didn't end the answer's run")
	}
	select {
	case <-stopped:
		t.Error("StopRuns returned with an answer still in flight")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	rec := <-pressed
	<-stopped
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != 200 || got != `{"schema":"bunki.need-answered/v1","result":"not_known"}` {
		t.Errorf("the press got %d %s, want 200 and not_known", rec.Code, got)
	}
}

func TestAPressAfterStopRunsSendsNothing(t *testing.T) {
	r := newAnswerRig(t, &answerKoto{}, map[string]string{"top": instanceWith(t, madeUpSettings)})
	r.srv.StopRuns(0)
	if rec := r.press(); rec.Code != http.StatusServiceUnavailable || r.koto.sentCount() != 0 {
		t.Errorf("a press got %d with %d answers sent, want 503 and none", rec.Code, r.koto.sentCount())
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

// These are what koto 0.64.0 prints when it refuses an answer for where the asking
// session belongs, with made-up names (src/cli/answer_place.rs, elsewhere, and
// src/session/store_context.rs, StoreMismatch::to_json).
const (
	runsElsewhere = `{"error":"'anchor-top' runs in another koto home (on machine 'desk'), and a person's answer is recorded where the asking session runs. Nothing was recorded. Give the answer there",` +
		`"code":"session_elsewhere","command":"decisions answer","session":"anchor-top","machine":"desk"}`
	runsNowhereKnown = `{"error":"'anchor-top' runs in another koto home (machine not known), and a person's answer is recorded where the asking session runs. Nothing was recorded. Give the answer there",` +
		`"code":"session_elsewhere","command":"decisions answer","session":"anchor-top","machine":null}`
	otherStore = `{"error":"store_mismatch: session 'anchor-top' belongs to the cloud store on bucket other-bucket, but this process resolved the cloud store on bucket made-up-bucket; nothing was written. Run the command with the session's backend settings",` +
		`"code":"store_mismatch","applied":false,"session":"anchor-top","recorded":{"kind":"cloud","bucket":"other-bucket"},"resolved":{"kind":"cloud","bucket":"made-up-bucket"}}`
)

// A run on another machine and a run of another store each reach the page as a
// case of their own. The whole answer is compared, so nothing in it can read as
// answered.
func TestWhereARunBelongsReachesThePage(t *testing.T) {
	const not = `{"schema":"bunki.need-answered/v1","result":"not_recorded","reason":`
	for _, c := range []struct {
		name, says string
		exit       int
		want       string
	}{
		{"on another machine", runsElsewhere, 2, not + `"elsewhere","machine":"desk"}`},
		{"on a machine koto can't name", runsNowhereKnown, 2, not + `"elsewhere"}`},
		{"of another store", otherStore, 3, not + `"store_mismatch"}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			koto := &answerKoto{answer: func(context.Context) (kotorun.Result, error) {
				return kotorun.Result{Stdout: []byte(c.says), ExitCode: c.exit, Unwritten: true}, nil
			}}
			r := newAnswerRig(t, koto, map[string]string{"top": instanceWith(t, madeUpSettings)})
			rec := r.press()
			if got := strings.TrimSpace(rec.Body.String()); rec.Code != 200 || got != c.want {
				t.Errorf("the press got %d %s, want 200 %s", rec.Code, got, c.want)
			}
			if koto.sentCount() != 1 {
				t.Errorf("koto got the answer %d times, want once", koto.sentCount())
			}
			if doc := needsDoc(t, get(t, r.h, "GET", "/api/tasks/top/needs", nil)); len(doc.Needs) != 1 {
				t.Errorf("the question is gone from the page's list: %+v", doc)
			}
		})
	}
}

// storesKoto is a script that stands in for koto and for the stores it writes to:
// a folder for the local store and one for the shared one, under a made-up home.
// Beside each session it keeps the settings the session was opened with. A session
// opened on the shared store refuses an answer that comes with any others. One
// opened on the local store takes it there, and a copy goes into the shared store
// when the answer's settings name that.
const storesKoto = `#!/bin/sh
home=HOME
given() { env | grep '^KOTO_SESSION_' | sort; }
case "$1 $2" in
"session list") printf '{"sessions":[]}' ;;
"decisions history")
	raiser=${4%%/*}
	open=true
	if [ -e "$home/local/$raiser.answer" ] || [ -e "$home/shared/$raiser.answer" ]; then open=false; fi
	printf '{"v":1,"identity":"%s","open":%s,"addressee":{"kind":"person","handle":"owner"},"answer":null,"unread":[]}' "$4" "$open" ;;
"decisions answer")
	raiser=$9
	if grep -q '^KOTO_SESSION_BACKEND=cloud$' "$home/$raiser.opened"; then
		if [ "$(given)" != "$(cat "$home/$raiser.opened")" ]; then
			printf '{"error":"nothing was written","code":"store_mismatch","applied":false}'
			exit 3
		fi
		stores=shared
	elif [ "$KOTO_SESSION_BACKEND" = cloud ]; then
		stores="local shared"
	else
		stores=local
	fi
	for store in $stores; do
		printf '%s %s' "$7" "$KOTO_SESSION_CLOUD_BUCKET" > "$home/$store/$raiser.answer"
	done ;;
esac
`

// treesKoto gives each tree one question, raised by the tree's own session.
type treesKoto struct{}

func (treesKoto) Needs(ctx context.Context, a kotorun.Anchor) (kotorun.Result, error) {
	return (&answerKoto{raiser: a.Arg()}).Needs(ctx, a)
}

func (treesKoto) Content(context.Context, kotorun.NeedID) (kotorun.Result, error) {
	return saysSomething, nil
}

// One session was opened on a shared store and one on the local store. Each is
// answered through the page's own requests and the real runner, and each answer has
// to come to the store its session was opened with. Two more sessions have an
// instance that names the other store now. The one opened on the shared store gets
// no answer anywhere, and the page is told so. The one opened on the local store
// gets it there, and the shared store gets a copy. Both are what koto 0.65.0 does.
func TestAnswersLandInTheStoreTheirRunWasOpenedWith(t *testing.T) {
	EmptyEnvironment(t)
	const local = `{"env": {"KOTO_SESSION_BACKEND": "local"}}`
	home, bin := realFolder(t), t.TempDir()
	for _, d := range []string{"local", "shared"} {
		if err := os.Mkdir(filepath.Join(home, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "koto"), []byte(strings.Replace(storesKoto, "HOME", home, 1)), 0o755); err != nil {
		t.Fatal(err)
	}
	openedWith := func(session, settings string) {
		var file struct{ Env map[string]string }
		if err := json.Unmarshal([]byte(settings), &file); err != nil {
			t.Fatal(err)
		}
		var lines []string
		for name, v := range file.Env {
			lines = append(lines, name+"="+v)
		}
		slices.Sort(lines)
		if err := os.WriteFile(filepath.Join(home, "anchor-"+session+".opened"), []byte(strings.Join(lines, "\n")), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	openedWith("onshared", madeUpSettings)
	openedWith("onlocal", local)
	openedWith("nowlocal", madeUpSettings)
	openedWith("nowshared", local)

	folders := map[string]string{"onshared": instanceWith(t, madeUpSettings), "onlocal": instanceWith(t, local), "nowlocal": instanceWith(t, local), "nowshared": instanceWith(t, madeUpSettings)}
	srv := testServer(nil, instanceSource{folders}, &conversations{}, nil)
	srv.SetNeeds(treesKoto{})
	srv.SetContents(treesKoto{})
	srv.SetAnswers(kotorun.Runner{SearchPath: []string{bin, "/usr/bin", "/bin"}})
	srv.SetLog(os.Stderr)
	t.Cleanup(srv.contents.stop)
	h := srv.Handler()
	for _, c := range []struct{ session, want string }{
		{"onshared", `{"schema":"bunki.need-answered/v1","result":"recorded"}`},
		{"onlocal", `{"schema":"bunki.need-answered/v1","result":"recorded"}`},
		{"nowlocal", `{"schema":"bunki.need-answered/v1","result":"not_recorded","reason":"store_mismatch"}`},
		{"nowshared", `{"schema":"bunki.need-answered/v1","result":"recorded"}`},
	} {
		var need pagedata.Need
		eventually(t, "the content of the question of "+c.session, func() bool {
			doc := needsDoc(t, get(t, h, "GET", "/api/tasks/"+c.session+"/needs", nil))
			if len(doc.Needs) != 1 {
				t.Fatalf("needs = %+v, want one", doc)
			}
			need = doc.Needs[0]
			return need.Content.Status != pagedata.ContentReading
		})
		path := "/api/tasks/" + c.session + "/needs/anchor-" + c.session + "/000000000007/answer"
		if look := get(t, h, "GET", path, nil); !strings.Contains(look.Body.String(), `"buttons":true`) {
			t.Fatalf("%s: the look got %d %s, want buttons", c.session, look.Code, look.Body.String())
		}
		press := send(t, h, "POST", path, `{"choice":"`+need.Choices[0].Key+`"}`, acting)
		if got := strings.TrimSpace(press.Body.String()); press.Code != 200 || got != c.want {
			t.Errorf("%s: the press got %d %s, want 200 %s", c.session, press.Code, got, c.want)
		}
	}

	kept := map[string]string{}
	for _, d := range []string{"local", "shared"} {
		files, err := os.ReadDir(filepath.Join(home, d))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			b, err := os.ReadFile(filepath.Join(home, d, f.Name()))
			if err != nil {
				t.Fatal(err)
			}
			kept[d+"/"+f.Name()] = string(b)
		}
	}
	want := map[string]string{
		"shared/anchor-onshared.answer":  "--option=Yes made-up-bucket",
		"local/anchor-onlocal.answer":    "--option=Yes ",
		"local/anchor-nowshared.answer":  "--option=Yes made-up-bucket",
		"shared/anchor-nowshared.answer": "--option=Yes made-up-bucket",
	}
	if !reflect.DeepEqual(kept, want) {
		t.Errorf("the stores hold %q, want %q", kept, want)
	}
}

// pastDeadline is a context whose deadline passes when passed is closed.
type pastDeadline struct {
	context.Context
	passed chan struct{}
}

func (c pastDeadline) Done() <-chan struct{} { return c.passed }

func (c pastDeadline) Err() error {
	select {
	case <-c.passed:
		return context.DeadlineExceeded
	default:
		return nil
	}
}

// stoppedSoon is the real runner whose answer passes its deadline once koto has
// made the file printed, long before its own limit.
type stoppedSoon struct {
	kotorun.Runner
	printed string
}

func (k stoppedSoon) AnswerNeed(ctx context.Context, s kotostore.Settings, dir kotorun.Dir, o kotorun.Option, n kotorun.SessionName, d kotorun.Decision) (kotorun.Result, error) {
	c := pastDeadline{ctx, make(chan struct{})}
	go func() {
		defer close(c.passed)
		for until := time.Now().Add(ShutdownLimit); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
			if _, err := os.Stat(k.printed); err == nil {
				return
			}
		}
	}()
	return k.Runner.AnswerNeed(c, s, dir, o, n, d)
}

// unstartable is the real runner whose answer finds a koto that can't be started:
// a script in the folder bad whose interpreter isn't there.
type unstartable struct {
	kotorun.Runner
	bad string
}

func (k unstartable) AnswerNeed(ctx context.Context, s kotostore.Settings, dir kotorun.Dir, o kotorun.Option, n kotorun.SessionName, d kotorun.Decision) (kotorun.Result, error) {
	return kotorun.Runner{SearchPath: []string{k.bad}}.AnswerNeed(ctx, s, dir, o, n, d)
}

// programOutput makes one file stand in for this program's standard output and
// standard error and for the writer of Go's own logger, until the test ends. The
// function it returns reads what was written. What goes past these three, as the
// words of the Go runtime do, TestNothingGoesPastTheProgramsOutput sees.
func programOutput(t *testing.T) func() string {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "output"))
	if err != nil {
		t.Fatal(err)
	}
	oldOut, oldErr, oldLog := os.Stdout, os.Stderr, log.Writer()
	os.Stdout, os.Stderr = f, f
	log.SetOutput(f)
	t.Cleanup(func() {
		os.Stdout, os.Stderr = oldOut, oldErr
		log.SetOutput(oldLog)
		f.Close()
	})
	return func() string {
		b, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
}

// masking is text as a failure may show it, with values masked.
func masking(text string, values []string) string {
	for _, v := range values {
		text = strings.ReplaceAll(text, v, "<a setting>")
	}
	return text[:min(len(text), 8000)]
}

// EmptyEnvironment leaves this process no environment but a PATH until the test
// ends. A line that prints all of it then shows nothing of whoever runs the tests.
func EmptyEnvironment(t *testing.T) {
	t.Helper()
	old := os.Environ()
	t.Cleanup(func() {
		os.Clearenv()
		for _, v := range old {
			name, value, _ := strings.Cut(v, "=")
			os.Setenv(name, value)
		}
	})
	os.Clearenv()
	os.Setenv("PATH", onlyPath)
}

const (
	onlyPath = "/usr/bin:/bin"
	// showEnvironment is the variable that has TestSettingsReachNobodyButKoto print
	// its environment, as a stray line would.
	showEnvironment = "BUNKI_TEST_SHOW_ENVIRONMENT"
)

// TestSettingsReachNobodyButKoto presses through the real runner, with a koto
// that prints all seven settings on both outputs, in each way of ending that
// kotorun tells apart and in every field of its answer that bunki passes on, and
// looks for the made-up values in all that bunki-core logs and answers. bunki-core's
// log is the writer SetLog is given, which the program sets to its standard error.
// That writer, standard output, standard error and the writer of Go's own logger must
// all stay empty. The ways through this code that a press here doesn't take are
// TestNothingIsPrinted's, in this package, kotorun, needs and fsread. A line written to
// a file is readonlycheck's to refuse (write-call). Neither sees one sent to the
// system's log.
func TestSettingsReachNobodyButKoto(t *testing.T) {
	show := os.Getenv(showEnvironment) != ""
	EmptyEnvironment(t)
	const (
		unread   = `{"code":"session_place_unread","reason":"$KOTO_SESSION_CLOUD_SECRET_KEY","error":"$KOTO_SESSION_CLOUD_ACCESS_KEY"}`
		recorded = `{"schema":"bunki.need-answered/v1","result":"recorded"`
		not      = `{"schema":"bunki.need-answered/v1","result":"not_recorded","reason":`
		notKnown = `{"schema":"bunki.need-answered/v1","result":"not_known"}`
	)
	type end struct {
		name, prints, end string
		stopped, stands   bool
		unstarted         bool // koto can't be started for the answer
		shutdown          bool // bunki-core stops once koto has printed
		want              string
		settings          string // instead of madeUpSettings
	}
	ends := []end{
		{name: "recorded", prints: unread, end: "exit 0", want: recorded + `}`},
		{name: "exit 1", prints: unread, end: "exit 1", want: not + `"unreadable"}`},
		{name: "refused", prints: unread, end: "exit 2", want: not + `"unreadable"}`},
		{name: "not written", prints: unread, end: "exit 3", want: not + `"unreadable"}`},
		{name: "killed", prints: unread, end: "kill -9 $$", want: not + `"unreadable"}`},
		{name: "stopped at its limit", prints: unread, end: "sleep 30", stopped: true, want: notKnown},
		{name: "stopped at its limit, recorded", prints: unread, end: "sleep 30", stopped: true, stands: true, want: recorded + `,"upload_unknown":true}`},
		{name: "over the limit of its output", prints: unread, end: fmt.Sprintf("env; head -c %d /dev/zero; exit 0", kotorun.AnswerMaxAnswer), want: notKnown},
		{name: "over the limit of its output, refused", prints: unread, end: fmt.Sprintf("env; head -c %d /dev/zero; exit 2", kotorun.AnswerMaxAnswer), want: notKnown},
		{name: "its output held open after it ended", prints: unread, end: "sleep 5 & exit 0", want: notKnown},
		{name: "not started", unstarted: true, want: not + `"refused"}`},
		{name: "stopped with bunki-core", prints: unread, end: "sleep 30", shutdown: true, want: notKnown},
		{name: "saying it wrote nothing", prints: `{"error":"nothing was recorded for $KOTO_SESSION_CLOUD_BUCKET"}`, end: "exit 2", want: not + `"refused"}`},
		{name: "saying on standard error that it wrote nothing", prints: "boom", end: "echo 'nothing was written' >&2; exit 1", want: not + `"refused"}`},
		{name: "another store", prints: `{"code":"store_mismatch","applied":false,"error":"$KOTO_SESSION_CLOUD_BUCKET","resolved":{"bucket":"$KOTO_SESSION_CLOUD_BUCKET"}}`, end: "exit 3", want: not + `"store_mismatch"}`},
	}
	// koto often names the backend in its texts. What such a text would have told
	// is dropped; what happened reaches the page all the same, and so does a command
	// that doesn't hold the name.
	ends = append(ends,
		end{name: "a machine named after the backend", prints: `{"code":"session_elsewhere","machine":"cloud-1","error":"kept in the cloud store"}`, end: "exit 2", want: not + `"elsewhere"}`},
		end{name: "a command that names the backend", prints: `{"code":"push_owed","applied":false,"push_command":"koto session flush cloud-sync"}`, end: "exit 3", want: not + `"upload_owed"}`},
		end{name: "a message that names the backend, and an earlier upload's command", prints: `{"code":"push_owed","applied":false,"error":"the cloud store didn't take it","push_command":"koto session flush anchor-top"}`, end: "exit 3", want: not + `"upload_owed","command":"koto session flush anchor-top"}`},
		end{name: "a message that names the backend, and a late upload's command", prints: `{"code":"push_owed","applied":true,"error":"the cloud store didn't take it","push_command":"koto session flush anchor-top"}`, end: "exit 3", stands: true, want: recorded + `,"command":"koto session flush anchor-top","not_uploaded":true}`},
	)
	// Settings made of ordinary words. The two commands bunki knows are shown all the
	// same; any other text that holds one of the words isn't, and what happened stays.
	words := strings.NewReplacer("https://store.invalid", "https://store.invalid/workflow", "made-up-bucket", "session", "made-up-region", "top").Replace(madeUpSettings)
	copied := func(message string) string {
		return `{"code":"session_place_unread","reason":"copied_home","error":"` + strings.ReplaceAll(message, "'", "\\`") + `"}`
	}
	ends = append(ends,
		end{name: "words: the command for a copied home", settings: words, prints: copied("Run 'koto session new-home-id', then 'koto next mine'"), end: "exit 3", want: not + `"copied_home","command":"koto session new-home-id"}`},
		end{name: "words: a first command that's withheld", settings: words, prints: copied("Run 'koto session other', then 'koto next mine'"), end: "exit 3", want: not + `"copied_home"}`},
		end{name: "words: the command for an earlier upload", settings: words, prints: `{"code":"push_owed","applied":false,"push_command":"koto session flush anchor-top"}`, end: "exit 3", want: not + `"upload_owed","command":"koto session flush anchor-top"}`},
		end{name: "words: the command for a late upload", settings: words, prints: `{"code":"push_owed","applied":true,"push_command":"koto session flush anchor-top"}`, end: "exit 3", stands: true, want: recorded + `,"command":"koto session flush anchor-top","not_uploaded":true}`},
		end{name: "words: the upload of another session", settings: words, prints: `{"code":"push_owed","applied":true,"push_command":"koto session flush my-workflow"}`, end: "exit 3", stands: true, want: recorded + `,"not_uploaded":true}`},
		end{name: "words: a machine named after a folder of the address", settings: words, prints: `{"code":"session_elsewhere","machine":"my-workflow-1"}`, end: "exit 2", want: not + `"elsewhere"}`},
	)
	for _, name := range []string{"BACKEND", "CLOUD_ENDPOINT", "CLOUD_BUCKET", "CLOUD_REGION", "CLOUD_ACCESS_KEY", "CLOUD_SECRET_KEY", "CLOUD_PATH_STYLE"} {
		v := "$KOTO_SESSION_" + name
		ends = append(ends,
			end{name: name + " as the machine", prints: `{"code":"session_elsewhere","machine":"` + v + `"}`, end: "exit 2", want: not + `"elsewhere"}`},
			end{name: name + " in a quoted command", prints: `{"code":"session_place_unread","reason":"copied_home","error":"Run \` + "`" + `koto x ` + v + `\` + "`" + `"}`, end: "exit 3", want: not + `"copied_home"}`},
			end{name: name + " in the command for a late upload", prints: `{"code":"push_owed","applied":true,"push_command":"koto session flush ` + v + `"}`, end: "exit 3", stands: true, want: recorded + `,"not_uploaded":true}`},
			end{name: name + " in the command for an earlier upload", prints: `{"code":"push_owed","applied":false,"push_command":"koto session flush ` + v + `"}`, end: "exit 3", want: not + `"upload_owed"}`},
		)
	}
	for _, c := range ends {
		t.Run(c.name, func(t *testing.T) {
			settings, values := madeUpSettings, append([]string{"cloud"}, madeUpValues...)
			if c.settings != "" {
				// Words like these stand in what bunki itself says too, so only the
				// values that are no words are looked for.
				settings, values = c.settings, []string{"cloud", "made-up-access", "made-up-secret", "made-up-style", "store.invalid"}
			}
			dir := instanceWith(t, settings)
			bin, seen := t.TempDir(), filepath.Join(t.TempDir(), "seen")
			after := openNow
			if c.stands {
				after = answeredOurs
			}
			identity := func(s string) string { return strings.ReplaceAll(s, "IDENTITY", "anchor-top/000000000007") }
			script := "#!/bin/sh\ncase \"$2\" in\n" +
				"history) env >> " + seen + ".history; if [ -e " + seen + " ]; then echo '" + identity(after) + "'; else echo '" + identity(openNow) + "'; fi;;\n" +
				"answer) env > " + seen + "; echo \"$*\" > " + seen + ".args; env >&2\ncat <<EOF\n" + c.prints + "\nEOF\ntouch " + seen + ".printed\n" + c.end + ";;\nesac\n"
			if err := os.WriteFile(filepath.Join(bin, "koto"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			r := newAnswerRig(t, &answerKoto{}, map[string]string{"top": dir})
			var feedLog bytes.Buffer
			r.srv.SetLog(&feedLog)
			output := programOutput(t)
			runner := kotorun.Runner{SearchPath: []string{bin, "/usr/bin", "/bin"}}
			if r.srv.SetAnswers(runner); c.stopped {
				r.srv.SetAnswers(stoppedSoon{runner, seen + ".printed"})
			}
			if c.unstarted {
				bad := t.TempDir()
				if err := os.WriteFile(filepath.Join(bad, "koto"), []byte("#!/no/such/interpreter\n"), 0o755); err != nil {
					t.Fatal(err)
				}
				r.srv.SetAnswers(unstartable{runner, bad})
			}
			look := get(t, r.h, "GET", r.path(), nil)
			if c.shutdown {
				ended := make(chan struct{})
				go func() {
					defer close(ended)
					for until := time.Now().Add(ShutdownLimit); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
						if _, err := os.Stat(seen + ".printed"); err == nil {
							break
						}
					}
					r.srv.StopRuns(0)
				}()
				defer func() { <-ended }()
			}
			press := r.press()
			if show {
				fmt.Fprintln(os.Stderr, os.Environ())
				println(strings.Join(os.Environ(), " "))
			}
			if look.Code != 200 || press.Code != 200 {
				t.Fatalf("the look got %d and the press %d", look.Code, press.Code)
			}
			masked := func(text string) string { return masking(text, values) }
			if got := strings.TrimSpace(press.Body.String()); got != c.want {
				t.Errorf("the press got %s, want %s", masked(got), c.want)
			}
			read := func(name string) string {
				b, err := os.ReadFile(name)
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			// Nothing at all is logged, so no other form of a setting is either.
			if feedLog.Len() != 0 {
				t.Errorf("a look and a press logged this, want nothing:\n%s", masked(feedLog.String()))
			}
			if text := output(); text != "" {
				t.Errorf("a look and a press wrote this to standard output, standard error or Go's logger, want nothing:\n%s", masked(text))
			}
			if c.unstarted {
				if _, err := os.Stat(seen); err == nil {
					t.Error("koto ran for the answer")
				}
				for _, v := range values {
					if strings.Contains(press.Body.String(), v) || strings.Contains(fmt.Sprint(press.Header()), v) {
						t.Errorf("the press holds %s", v)
					}
				}
				return
			}
			got, history := read(seen), read(seen+".history")
			said := map[string]string{
				"the log": feedLog.String(), "the program's output": output(), "the look": look.Body.String(), "the press": press.Body.String(),
				"koto's arguments": read(seen + ".args"), "the headers": fmt.Sprint(look.Header(), press.Header()),
			}
			if !strings.Contains(got, "KOTO_SESSION_BACKEND=cloud\n") || strings.Contains(history, "KOTO_SESSION_BACKEND=cloud") {
				t.Error("the answer didn't get the file's backend, or the read of the question did")
			}
			for _, v := range values {
				if v != "cloud" && (!strings.Contains(got, v) || strings.Contains(history, v)) {
					t.Errorf("koto's answer didn't get %s, or its read of the question did", v)
				}
				for where, text := range said {
					if strings.Contains(text, v) {
						t.Errorf("%s holds %s", where, v)
					}
				}
			}
		})
	}
}

// TestNothingGoesPastTheProgramsOutput runs TestSettingsReachNobodyButKoto in a
// process of its own and reads all of that process's output. So it also finds a line
// that goes past os.Stderr: from the built-in println, from a logger made as the
// program started, or from the Go runtime or the race detector.
func TestNothingGoesPastTheProgramsOutput(t *testing.T) {
	offreal.Quiet(t, "^TestSettingsReachNobodyButKoto$")
}

// TestAFailureShowsNothingOfTheEnvironment fails TestSettingsReachNobodyButKoto in a
// process of its own, with a line that prints the whole environment, and looks for
// made-up variables in what it shows: a long one, a short one, and one inside another.
func TestAFailureShowsNothingOfTheEnvironment(t *testing.T) {
	again := exec.Command(os.Args[0], "-test.run=^TestSettingsReachNobodyButKoto$/^recorded$", "-test.v=false", "-test.timeout=1m")
	again.Env = append(os.Environ(), showEnvironment+"=1",
		"PLANTED_TOKEN=zz-planted-token", "PLANTED_SHORT=zzq9", "PLANTED_USER=zzplanteduser", "PLANTED_URL=db://zzplanteduser:zz-inside@h", "KOTO_SESSION_CLOUD_SECRET_KEY=zz-planted-key")
	out, err := again.CombinedOutput()
	if err == nil {
		t.Fatal("the run with a stray line passed")
	}
	// Once through os.Stderr, in the failure's text, and once past it.
	if n := strings.Count(string(out), "PATH="+onlyPath); n < 2 {
		t.Fatalf("the environment was shown %d times, want 2 or more", n)
	}
	for _, v := range []string{"zz", "PLANTED"} {
		if strings.Contains(string(out), v) {
			t.Errorf("a failing run shows %s of its environment", v)
		}
	}
}
