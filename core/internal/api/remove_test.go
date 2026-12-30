package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// remover is a fake niwa cleanup: it records each removal's root and id and
// answers answer. When hold is set, each removal closes entered and waits
// until hold is closed, answering answer, or until its context ends,
// answering unreadable as niwarun does for a killed run.
type remover struct {
	answer  niwarun.Answer
	hold    chan struct{}
	entered chan struct{}

	mu    sync.Mutex
	calls []string
}

func (r *remover) Remove(ctx context.Context, root niwarun.Folder, id niwarun.SessionID) niwarun.Answer {
	r.mu.Lock()
	r.calls = append(r.calls, root.Arg()+" "+id.Arg())
	r.mu.Unlock()
	if r.hold != nil {
		close(r.entered)
		select {
		case <-r.hold:
		case <-ctx.Done():
			return niwarun.Answer{Outcome: niwarun.Unreadable}
		}
	}
	return r.answer
}

func (r *remover) ran() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.calls...)
}

func removeServer(src tasks.TaskSource, r *remover) *Server {
	srv := testServer(nil, src, &conversations{}, nil)
	srv.SetRemover(r)
	srv.SetStarting(Starting{Niwa: &starter{}, Version: niwarun.VersionReady})
	return srv
}

func postRemove(t *testing.T, srv *Server, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	return send(t, srv.Handler(), "POST", "/api/tasks/"+id+"/remove", body, acting)
}

func decodeRemove(t *testing.T, rec *httptest.ResponseRecorder) ActResult {
	t.Helper()
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var res ActResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Declined == nil {
		t.Fatalf("%s carries no declined list", rec.Body.String())
	}
	return res
}

// The body is empty or an object with no members, within 64 bytes; any
// other is refused before the task is looked up and niwa isn't run.
func TestRemoveBody(t *testing.T) {
	for name, body := range map[string]string{
		"empty":           "",
		"an empty object": "{}",
		"white space":     " \n{ }\n",
		"64 bytes":        "{}" + strings.Repeat(" ", 62),
	} {
		t.Run(name, func(t *testing.T) {
			r := &remover{answer: niwarun.Answer{Outcome: niwarun.Removed}}
			if res := decodeRemove(t, postRemove(t, removeServer(&source{}, r), "d1", body)); res.Result != "removed" {
				t.Fatalf("answer %+v, want removed", res)
			}
		})
	}
	for name, body := range map[string]string{
		"65 bytes":       "{}" + strings.Repeat(" ", 63),
		"a member":       `{"force":true}`,
		"null":           "null",
		"an array":       "[]",
		"a string":       `"{}"`,
		"two objects":    "{}{}",
		"trailing text":  "{} x",
		"an open object": "{",
	} {
		t.Run(name, func(t *testing.T) {
			r := &remover{answer: niwarun.Answer{Outcome: niwarun.Removed}}
			rec := postRemove(t, removeServer(&source{}, r), "d1", body)
			if rec.Code != 400 || !strings.Contains(rec.Body.String(), "bad-request") {
				t.Fatalf("got %d %s, want 400 bad-request", rec.Code, rec.Body.String())
			}
			if calls := r.ran(); len(calls) != 0 {
				t.Fatalf("niwa ran: %q", calls)
			}
		})
	}
}

func TestRemoveOfAnUnlistedTaskIs404(t *testing.T) {
	r := &remover{answer: niwarun.Answer{Outcome: niwarun.Removed}}
	if rec := postRemove(t, removeServer(&source{}, r), "nope", "{}"); rec.Code != 404 {
		t.Fatalf("got %d %s, want 404", rec.Code, rec.Body.String())
	}
	if calls := r.ran(); len(calls) != 0 {
		t.Fatalf("niwa ran: %q", calls)
	}
}

// Each of niwa's answers becomes the page's: removed, refused with bunki's
// removal sentence and niwa's detail, or unreadable, which is also what a
// run niwarun stopped at RemoveTimeout answers.
func TestRemoveAnswers(t *testing.T) {
	cases := []struct {
		name   string
		answer niwarun.Answer
		want   ActResult
	}{
		{"removed", niwarun.Answer{Outcome: niwarun.Removed}, ActResult{Result: "removed"}},
		{"refused", niwarun.Answer{Outcome: niwarun.Refused, Reason: "session-running", Detail: "session s1 is running"},
			ActResult{Result: "refused", Reason: "session-running", Sentence: "The session wasn't removed: it's still running. Stop it first.", Detail: "session s1 is running"}},
		{"refused with an unknown word", niwarun.Answer{Outcome: niwarun.Refused, Reason: "made-up", Detail: "d"},
			ActResult{Result: "refused", Reason: "made-up", Sentence: "The session wasn't removed.", Detail: "d"}},
		{"unreadable or timed out", niwarun.Answer{Outcome: niwarun.Unreadable}, ActResult{Result: "unreadable", Sentence: UnreadableSentence}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := &remover{answer: c.answer}
			res := decodeRemove(t, postRemove(t, removeServer(&source{}, r), "d1", "{}"))
			if res.Result != c.want.Result || res.Reason != c.want.Reason || res.Sentence != c.want.Sentence || res.Detail != c.want.Detail || len(res.Declined) != 0 {
				t.Fatalf("answer %+v, want %+v", res, c.want)
			}
			// The id and root are the listed task's, never the request's.
			if calls := r.ran(); len(calls) != 1 || calls[0] != "/ws s1" {
				t.Fatalf("niwa ran %q, want one removal of s1 from /ws", calls)
			}
		})
	}
	t.Run("no remover", func(t *testing.T) {
		srv := testServer(nil, &source{}, &conversations{}, nil)
		if res := decodeRemove(t, postRemove(t, srv, "d1", "{}")); res.Result != "unreadable" {
			t.Fatalf("answer %+v, want unreadable", res)
		}
	})
}

// rootSource lists one session, d1, with sessionID and root as given.
type rootSource struct{ sessionID, root string }

func (s rootSource) Sessions(context.Context, tasks.Roots) tasks.SourceResult {
	return tasks.SourceResult{Mode: tasks.ModeListing, Sessions: []tasks.Session{{
		DispatchID: "d1", SessionID: s.sessionID, SessionName: "fix the report", InstancePath: "/ws/inst",
		WorkspaceRoot: s.root, Agent: "claude",
	}}}
}

// A listed task whose session id or workspace root doesn't validate answers
// unreadable, and niwa isn't run.
func TestRemoveOfAnInvalidTaskIsUnreadable(t *testing.T) {
	// The listing already drops a session whose id isn't a token or whose
	// root isn't absolute; these pass it but not the removal's own checks.
	for name, src := range map[string]rootSource{
		"dash-led id":          {"-s1", "/ws"},
		"id of 129 characters": {strings.Repeat("s", 129), "/ws"},
		"system root":          {"s1", "/"},
		"root with a control":  {"s1", "/ws\x01"},
	} {
		t.Run(name, func(t *testing.T) {
			r := &remover{answer: niwarun.Answer{Outcome: niwarun.Removed}}
			srv := removeServer(src, r)
			res := decodeRemove(t, postRemove(t, srv, "d1", "{}"))
			if res.Result != "unreadable" || res.Sentence != UnreadableSentence {
				t.Fatalf("answer %+v, want unreadable", res)
			}
			if calls := r.ran(); len(calls) != 0 {
				t.Fatalf("niwa ran: %q", calls)
			}
		})
	}
}

// A second removal of a session while one runs is refused without running
// niwa again; once the first ends, the session can be removed again.
func TestRemovalRunningRefusesASecond(t *testing.T) {
	r := &remover{answer: niwarun.Answer{Outcome: niwarun.Refused, Reason: "session-running"}, hold: make(chan struct{}), entered: make(chan struct{})}
	srv := removeServer(&source{}, r)
	first := make(chan *httptest.ResponseRecorder, 1)
	go func() { first <- postRemove(t, srv, "d1", "{}") }()
	<-r.entered

	res := decodeRemove(t, postRemove(t, srv, "d1", ""))
	if res.Result != "refused" || res.Reason != "removal-running" || res.Sentence != "This session is already being removed." {
		t.Fatalf("second removal got %+v, want refused/removal-running", res)
	}
	if calls := r.ran(); len(calls) != 1 {
		t.Fatalf("niwa ran %q, want once", calls)
	}
	close(r.hold)
	if res := decodeRemove(t, <-first); res.Result != "refused" || res.Reason != "session-running" {
		t.Fatalf("first removal got %+v", res)
	}

	// The set is cleared whatever the outcome: the next removal runs.
	r.hold = nil
	r.answer = niwarun.Answer{Outcome: niwarun.Removed}
	if res := decodeRemove(t, postRemove(t, srv, "d1", "{}")); res.Result != "removed" {
		t.Fatalf("removal after the first ended got %+v, want removed", res)
	}
	if calls := r.ran(); len(calls) != 2 {
		t.Fatalf("niwa ran %q, want twice", calls)
	}
}

// Shutdown gives a removal in flight the grace and then cancels it, inside
// ShutdownLimit, and the removal answers unreadable; a removal asked for
// once bunki-core is stopping answers unreadable without running niwa.
func TestStopRunsCutsARemovalShort(t *testing.T) {
	r := &remover{answer: niwarun.Answer{Outcome: niwarun.Removed}, hold: make(chan struct{}), entered: make(chan struct{})}
	srv := removeServer(&source{}, r)
	answered := make(chan *httptest.ResponseRecorder, 1)
	go func() { answered <- postRemove(t, srv, "d1", "{}") }()
	<-r.entered

	if took := stopRuns(srv, RunGrace); took > ShutdownLimit {
		t.Fatalf("StopRuns took %v with a removal in flight, over %v", took, ShutdownLimit)
	}
	if res := decodeRemove(t, <-answered); res.Result != "unreadable" || res.Sentence != UnreadableSentence {
		t.Fatalf("the removal cut short got %+v, want unreadable", res)
	}
	if res := decodeRemove(t, postRemove(t, srv, "d1", "{}")); res.Result != "unreadable" {
		t.Fatalf("a removal after StopRuns got %+v, want unreadable", res)
	}
	if calls := r.ran(); len(calls) != 1 {
		t.Fatalf("niwa ran %q, want once", calls)
	}
}

// On removed, the gone entry niwa's refusal left is dropped; a held
// message for the session is left alone.
func TestRemovedDropsTheGoneEntryAndLeavesTheHeldMessage(t *testing.T) {
	d, err := appdata.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := d.MakeDir(held.Dir); err != nil {
		t.Fatal(err)
	}
	store, err := held.Load(d, func() ([]string, error) { return []string{"/ws"}, nil })
	if err != nil {
		t.Fatal(err)
	}
	r := &remover{answer: niwarun.Answer{Outcome: niwarun.Refused, Reason: "session-running"}}
	srv := removeServer(&source{}, r)
	srv.SetHeld(store)
	if res := decodeRemove(t, send(t, srv.Handler(), "POST", "/api/tasks/d1/messages", `{"text":"heron","mode":"hold"}`, acting)); res.Result != "held" {
		t.Fatalf("hold got %+v", res)
	}
	srv.NoteRefusal("d1", "unknown-target")
	canMessage := func() bool {
		var list pagedata.TaskList
		rec := get(t, srv.Handler(), "GET", "/api/tasks", nil)
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
			t.Fatal(err)
		}
		return list.Tasks[0].CanMessage
	}

	// A refusal keeps the gone entry.
	decodeRemove(t, postRemove(t, srv, "d1", "{}"))
	if canMessage() {
		t.Fatal("a refused removal dropped the gone entry")
	}
	r.answer = niwarun.Answer{Outcome: niwarun.Removed}
	decodeRemove(t, postRemove(t, srv, "d1", "{}"))
	if !canMessage() {
		t.Fatal("the gone entry outlived the removal")
	}
	if all := store.All(); len(all) != 1 {
		t.Fatalf("the held messages are %+v, want the one held", all)
	}
}

// stagedSource lists one session, s1. Each call signals its number on
// started; a call whose number has a gate waits for the gate to close.
type stagedSource struct {
	started chan int
	gates   map[int]chan struct{}

	mu    sync.Mutex
	calls int
}

func (s *stagedSource) Sessions(ctx context.Context, roots tasks.Roots) tasks.SourceResult {
	s.mu.Lock()
	s.calls++
	n := s.calls
	gate := s.gates[n]
	s.mu.Unlock()
	s.started <- n
	if gate != nil {
		<-gate
	}
	return (&source{}).Sessions(ctx, roots)
}

func (s *stagedSource) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

// After a removal's answer, the next list request starts a read of its own
// rather than joining one that began before the removal ended, and that
// older read finishing doesn't clear the newer one.
func TestRemovalAnswerIsFollowedByAFreshListRead(t *testing.T) {
	src := &stagedSource{started: make(chan int, 10), gates: map[int]chan struct{}{2: make(chan struct{}), 4: make(chan struct{})}}
	r := &remover{answer: niwarun.Answer{Outcome: niwarun.Removed}, hold: make(chan struct{}), entered: make(chan struct{})}
	srv := removeServer(src, r)
	joined := make(chan struct{}, 10)
	srv.watch.Joined = func() { joined <- struct{}{} }
	h := srv.Handler()
	ctx := context.Background()

	// Read 1 finds the task for the removal, which then runs.
	removed := make(chan *httptest.ResponseRecorder, 1)
	go func() { removed <- postRemove(t, srv, "d1", "{}") }()
	<-src.started
	<-r.entered

	// Read 2 starts while the removal runs and is held.
	before := serve(ctx, h, "/api/tasks")
	if n := <-src.started; n != 2 {
		t.Fatalf("read %d started, want 2", n)
	}
	close(r.hold)
	if res := decodeRemove(t, <-removed); res.Result != "removed" {
		t.Fatalf("removal got %+v", res)
	}

	// A request after the answer starts read 3 instead of joining read 2.
	select {
	case rec := <-serve(ctx, h, "/api/tasks"):
		checkTaskList(t, rec)
	case <-time.After(5 * time.Second):
		t.Fatal("the list request after the removal waited on the read that began before it")
	}
	if n := <-src.started; n != 3 {
		t.Fatalf("read %d started, want 3", n)
	}

	// Read 4 is in flight when read 2 ends; read 2 mustn't clear it, so
	// the next request joins read 4.
	after := serve(ctx, h, "/api/tasks")
	if n := <-src.started; n != 4 {
		t.Fatalf("read %d started, want 4", n)
	}
	close(src.gates[2])
	checkTaskList(t, <-before)
	joining := serve(ctx, h, "/api/tasks")
	select {
	case <-joined:
	case <-time.After(5 * time.Second):
		t.Fatal("the request didn't join read 4")
	}
	close(src.gates[4])
	checkTaskList(t, <-after)
	checkTaskList(t, <-joining)
	if n := src.count(); n != 4 {
		t.Fatalf("the source ran %d times, want 4", n)
	}
}

// Only a niwa known to be new enough removes a session: with any other the
// page is told why, niwa isn't run, and the version is read again for each
// try.
func TestRemoveNeedsANewEnoughNiwa(t *testing.T) {
	for _, c := range removalsHeldBack {
		t.Run(string(c.version), func(t *testing.T) {
			r := &remover{answer: niwarun.Answer{Outcome: niwarun.Removed}}
			srv := removeServer(&source{}, r)
			v := &versionReader{Version: c.version}
			srv.SetStarting(Starting{Niwa: &starter{}, Version: v})
			res := decodeRemove(t, postRemove(t, srv, "d1", ""))
			if calls := r.ran(); len(calls) != 0 {
				t.Fatalf("Remove never runs on a niwa whose version is %s, but it ran %q", c.version, calls)
			}
			if res.Result != "refused" || res.Reason != c.reason || res.Sentence != c.sentence {
				t.Fatalf("got %+v, want refused, %s and %q", res, c.reason, c.sentence)
			}
			if v.fresh != 1 {
				t.Fatalf("the version was read afresh %d times, want once before the removal", v.fresh)
			}
		})
	}
}

// A server that was given no version to read refuses a removal as if niwa were
// missing, rather than running a niwa it knows nothing about.
func TestRemoveWithNoVersionToRead(t *testing.T) {
	r := &remover{answer: niwarun.Answer{Outcome: niwarun.Removed}}
	srv := testServer(nil, &source{}, &conversations{}, nil)
	srv.SetRemover(r)
	res := decodeRemove(t, postRemove(t, srv, "d1", ""))
	if calls := r.ran(); len(calls) != 0 {
		t.Fatalf("Remove never runs with no version to read, but it ran %q", calls)
	}
	if res.Result != "refused" || res.Reason != "missing" || res.Sentence != RemoveNiwaMissingSentence {
		t.Fatalf("got %+v, want refused as with no niwa", res)
	}
}

// howToGetNiwa is how a sentence tells a person to install or update niwa.
const howToGetNiwa = "To install or update it, run this in a terminal: curl -fsSL https://raw.githubusercontent.com/tsukumogami/niwa/main/install.sh | sh"

// removalsHeldBack are the readings that hold a removal back, and what the
// page is told with each, word for word.
var removalsHeldBack = []struct {
	version          niwarun.Version
	reason, sentence string
}{
	{niwarun.VersionTooOld, "too-old", "The session wasn't removed: bunki needs niwa v" + niwarun.MinimumVersion + " or later. " + howToGetNiwa},
	{niwarun.VersionMissing, "missing", "The session wasn't removed: bunki can't find niwa. " + howToGetNiwa},
	{niwarun.VersionUnread, "unreadable", "The session wasn't removed: a check before it took too long. Try again in a moment."},
	{niwarun.VersionUnknown, "version-unknown", "The session wasn't removed: bunki can't read this niwa's version. bunki needs niwa v" + niwarun.MinimumVersion + " or later. " + howToGetNiwa},
}

// heldVersion is a ready niwa whose fresh reading waits until read is closed.
type heldVersion struct {
	niwarun.Version
	asked, read chan struct{}
}

func (v *heldVersion) ReadFresh() niwarun.Version {
	v.asked <- struct{}{}
	<-v.read
	return v.Version
}

// A second removal that comes while the first still reads niwa's version is
// refused at once: it doesn't wait for a reading and then remove again. A
// removal held back by the version leaves the session free for the next try.
func TestASecondRemovalDoesNotWaitForTheVersion(t *testing.T) {
	r := &remover{answer: niwarun.Answer{Outcome: niwarun.Removed}}
	srv := removeServer(&source{}, r)
	v := &heldVersion{Version: niwarun.VersionReady, asked: make(chan struct{}, 2), read: make(chan struct{})}
	srv.SetStarting(Starting{Niwa: &starter{}, Version: v})
	first := make(chan *httptest.ResponseRecorder, 1)
	go func() { first <- postRemove(t, srv, "d1", "{}") }()
	<-v.asked
	second := make(chan *httptest.ResponseRecorder, 1)
	go func() { second <- postRemove(t, srv, "d1", "{}") }()
	select {
	case rec := <-second:
		if res := decodeRemove(t, rec); res.Result != "refused" || res.Reason != "removal-running" {
			t.Errorf("second removal got %+v, want refused/removal-running", res)
		}
	case <-v.asked:
		t.Error("the second removal read niwa's version, want it refused before that")
	}
	close(v.read)
	if res := decodeRemove(t, <-first); res.Result != "removed" {
		t.Fatalf("first removal got %+v, want removed", res)
	}

	srv.SetStarting(Starting{Niwa: &starter{}, Version: niwarun.VersionTooOld})
	for range 2 {
		if res := decodeRemove(t, postRemove(t, srv, "d1", "{}")); res.Reason != "too-old" {
			t.Fatalf("with an older niwa, a removal got %+v, want too-old each time", res)
		}
	}
	if calls := r.ran(); len(calls) != 1 {
		t.Fatalf("niwa ran %q, want once", calls)
	}
}
