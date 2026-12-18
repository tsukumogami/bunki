package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// sessionSource lists one session per task id, each with the harness
// session id sessions gives it ("" for none) in a folder of its own.
type sessionSource struct {
	sessions map[string]string
}

func (f sessionSource) Sessions(context.Context, tasks.Roots) tasks.SourceResult {
	var ss []tasks.Session
	for id, sid := range f.sessions {
		ss = append(ss, tasks.Session{DispatchID: id, SessionID: sid, SessionName: id,
			InstancePath: "/w/" + id, WorkspaceRoot: "/ws", Agent: "claude"})
	}
	return tasks.SourceResult{Mode: tasks.ModeListing, Sessions: ss}
}

// heldNeeds stands in for koto's needs read: each read signals on started
// with its anchor and waits until that anchor's hold is released, then
// answers one open need raised by the anchor itself. It counts the reads
// per anchor, notes whether two for one anchor, or more than NeedsSlots in
// all, were ever in flight at once, and keeps the error each read's context
// had once released.
type heldNeeds struct {
	started chan string
	// slowStop, set before any read, has a cancelled read still wait for
	// its hold, as a koto still being killed does.
	slowStop bool

	mu       sync.Mutex
	holds    map[string]chan struct{}
	calls    map[string]int
	running  map[string]int
	total    int
	overlap  bool
	overfull bool
	ctxErrs  []error
}

func newHeldNeeds() *heldNeeds {
	return &heldNeeds{started: make(chan string, 16), holds: map[string]chan struct{}{},
		calls: map[string]int{}, running: map[string]int{}}
}

func (k *heldNeeds) hold(a string) chan struct{} {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.holds[a] == nil {
		k.holds[a] = make(chan struct{})
	}
	return k.holds[a]
}

// release lets a's reads in flight, and any later one, answer.
func (k *heldNeeds) release(a string) { close(k.hold(a)) }

func (k *heldNeeds) Needs(ctx context.Context, anchor kotorun.Anchor) (kotorun.Result, error) {
	a := anchor.Arg()
	k.mu.Lock()
	k.calls[a]++
	k.running[a]++
	k.total++
	k.overlap = k.overlap || k.running[a] > 1
	k.overfull = k.overfull || k.total > NeedsSlots
	k.mu.Unlock()
	defer func() {
		k.mu.Lock()
		k.running[a]--
		k.total--
		k.mu.Unlock()
	}()
	hold := k.hold(a)
	k.started <- a
	if k.slowStop {
		<-hold
	} else {
		select {
		case <-hold:
		case <-ctx.Done():
		}
	}
	k.mu.Lock()
	k.ctxErrs = append(k.ctxErrs, ctx.Err())
	k.mu.Unlock()
	if ctx.Err() != nil {
		return kotorun.Result{}, ctx.Err()
	}
	return kotorun.Result{Stdout: []byte(`{"v":1,"items":[{"identity":"` + a + `/000000000001","question":"Ship it?","raised_by":"` + a +
		`","age_seconds":7,"waiting_on":"person:owner","kind":"open"}],"unread":[],"limits":[],"covered":["` + a + `"]}`)}, nil
}

func (k *heldNeeds) callsFor(a string) int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.calls[a]
}

// needsServer serves tasks with the given harness session ids, reading
// needs through koto, and returns the handler and a channel that gets a
// value each time a request joins an anchor's read in flight.
func needsServer(sessions map[string]string, koto *heldNeeds) (*Server, http.Handler, chan struct{}) {
	srv := testServer(nil, sessionSource{sessions}, &conversations{}, nil)
	srv.SetNeeds(koto)
	joined := make(chan struct{}, 16)
	srv.needJoined = func() { joined <- struct{}{} }
	return srv, srv.Handler(), joined
}

func needsDoc(t *testing.T, rec *httptest.ResponseRecorder) pagedata.Needs {
	t.Helper()
	if rec.Code != 200 {
		t.Fatalf("needs got %d %q, want 200", rec.Code, rec.Body.String())
	}
	var doc pagedata.Needs
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// checkNeed fails unless doc is task id's ok document with the one need
// the fake raises under anchor-<sid>, its raiser matched to raiserID.
func checkNeed(t *testing.T, doc pagedata.Needs, id, sid, raiserID string) {
	t.Helper()
	a := "anchor-" + sid
	if doc.Schema != pagedata.NeedsSchema || doc.TaskID != id || doc.Status != pagedata.NeedsOK || len(doc.Needs) != 1 ||
		doc.Needs[0].Identity != a+"/000000000001" || doc.Needs[0].RaisedBy != (pagedata.NeedRaiser{Name: a, TaskID: raiserID}) {
		t.Fatalf("needs = %+v, want task %s ok with %s/000000000001 raised by %s (task %q)", doc, id, a, a, raiserID)
	}
}

// Requests for one task, and for another task with the same session,
// made while the anchor's koto read is in flight share that read: koto
// runs once, and each answer carries its own task id.
func TestNeedsReadsOfOneAnchorShareOneKotoRun(t *testing.T) {
	koto := newHeldNeeds()
	_, h, joined := needsServer(map[string]string{"t1": "s1", "t2": "s1"}, koto)
	first := serve(context.Background(), h, "/api/tasks/t1/needs")
	<-koto.started
	again := serve(context.Background(), h, "/api/tasks/t1/needs")
	other := serve(context.Background(), h, "/api/tasks/t2/needs")
	<-joined
	<-joined
	koto.release("anchor-s1")

	a, b, c := needsDoc(t, <-first), needsDoc(t, <-again), needsDoc(t, <-other)
	for _, d := range []struct {
		doc pagedata.Needs
		id  string
	}{{a, "t1"}, {b, "t1"}, {c, "t2"}} {
		if d.doc.TaskID != d.id || d.doc.Status != pagedata.NeedsOK || len(d.doc.Needs) != 1 || d.doc.Needs[0].Identity != "anchor-s1/000000000001" {
			t.Fatalf("needs = %+v, want task %s ok with anchor-s1/000000000001", d.doc, d.id)
		}
	}
	if n := koto.callsFor("anchor-s1"); n != 1 || koto.overlap {
		t.Fatalf("koto ran %d times for the anchor (two at once: %v), want once", n, koto.overlap)
	}

	// Two listed tasks have the raiser's session id, so it's matched to
	// neither.
	if a.Needs[0].RaisedBy.TaskID != "" || c.Needs[0].RaisedBy.TaskID != "" {
		t.Fatalf("raisers = %+v and %+v, want no task for a session two tasks share", a.Needs[0].RaisedBy, c.Needs[0].RaisedBy)
	}

	// The read is done and nothing of it is kept, so the next request
	// starts a new one.
	checkNeed(t, needsDoc(t, <-serve(context.Background(), h, "/api/tasks/t2/needs")), "t2", "s1", "")
	if n := koto.callsFor("anchor-s1"); n != 2 {
		t.Fatalf("koto ran %d times after the read was done, want a second run", n)
	}
}

// An id the task list doesn't hold is 404, without koto.
func TestNeedsOfAnUnlistedTaskIs404(t *testing.T) {
	koto := newHeldNeeds()
	_, h, _ := needsServer(map[string]string{"t1": "s1"}, koto)
	rec := <-serve(context.Background(), h, "/api/tasks/not-listed/needs")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("needs of an unlisted task got %d, want 404", rec.Code)
	}
	if n := len(koto.calls); n != 0 {
		t.Fatalf("koto ran %d times for an unlisted task", n)
	}
}

// A listed task whose session id can't be named to koto (one tasks lists,
// as a plain token, but that starts with '-' or '.') answers unreadable,
// without koto and without a slot. A task with no session id isn't listed
// at all, so the needs package's own tests cover that row.
func TestNeedsWithoutAnAnchorRunNoKoto(t *testing.T) {
	koto := newHeldNeeds()
	_, h, _ := needsServer(map[string]string{"odd": "-rf", "dot": ".x"}, koto)
	for _, id := range []string{"odd", "dot"} {
		doc := needsDoc(t, <-serve(context.Background(), h, "/api/tasks/"+id+"/needs"))
		if doc.TaskID != id || doc.Status != pagedata.NeedsUnreadable || doc.Needs == nil || len(doc.Needs) != 0 {
			t.Fatalf("needs of %s = %+v, want unreadable with an empty list", id, doc)
		}
	}
	if n := len(koto.calls); n != 0 {
		t.Fatalf("koto ran %d times", n)
	}
}

// With both needs slots held by reads of two anchors, a read of a third
// answers 503 at once, while reads that start no koto still answer. The
// steps slots are apart: a steps read still starts koto, and with both
// steps slots held a needs read still starts koto too. Once a needs slot
// frees, the third anchor's read starts koto.
func TestNeedsSlotsAreApartFromStepSlots(t *testing.T) {
	needsKoto, stepsKoto := newHeldNeeds(), newHeldKoto()
	dirs := []string{stepsFolder(t), stepsFolder(t), stepsFolder(t)}
	src := mixedSource{sessions: map[string]string{"ta": "sa", "tb": "sb", "tc": "sc", "odd": "-rf"},
		paths: map[string]string{"fa": dirs[0], "fb": dirs[1], "fc": dirs[2]}}
	srv := testServer(nil, src, &conversations{}, nil)
	srv.SetNeeds(needsKoto)
	srv.SetSteps(stepsKoto)
	h := srv.Handler()

	ra := serve(context.Background(), h, "/api/tasks/ta/needs")
	rb := serve(context.Background(), h, "/api/tasks/tb/needs")
	<-needsKoto.started
	<-needsKoto.started

	began := time.Now()
	rec := <-serve(context.Background(), h, "/api/tasks/tc/needs")
	if took := time.Since(began); rec.Code != http.StatusServiceUnavailable || took > 500*time.Millisecond {
		t.Fatalf("the third anchor's read got %d after %s, want 503 at once", rec.Code, took)
	}
	if n := needsKoto.callsFor("anchor-sc"); n != 0 {
		t.Fatalf("koto ran %d times for the refused anchor", n)
	}
	if doc := needsDoc(t, <-serve(context.Background(), h, "/api/tasks/odd/needs")); doc.Status != pagedata.NeedsUnreadable {
		t.Fatalf("needs of a task koto can't be asked about with both slots held = %+v, want unreadable", doc)
	}

	// Both needs slots are held; the steps reads still get theirs.
	sa := serve(context.Background(), h, "/api/tasks/fa/steps")
	sb := serve(context.Background(), h, "/api/tasks/fb/steps")
	<-stepsKoto.started
	<-stepsKoto.started
	if rec := <-serve(context.Background(), h, "/api/tasks/fc/steps"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("a third steps read got %d, want 503", rec.Code)
	}

	// Both of each are held; a needs slot frees and the third anchor reads.
	needsKoto.release("anchor-sa")
	checkNeed(t, needsDoc(t, <-ra), "ta", "sa", "ta")
	needsKoto.release("anchor-sc")
	checkNeed(t, needsDoc(t, <-serve(context.Background(), h, "/api/tasks/tc/needs")), "tc", "sc", "tc")
	if n := needsKoto.callsFor("anchor-sc"); n != 1 {
		t.Fatalf("koto ran %d times for the third anchor once a slot freed, want once", n)
	}
	needsKoto.release("anchor-sb")
	checkNeed(t, needsDoc(t, <-rb), "tb", "sb", "tb")

	stepsKoto.release(dirs[0])
	stepsKoto.release(dirs[1])
	checkRunning(t, stepsDoc(t, <-sa), "fa")
	checkRunning(t, stepsDoc(t, <-sb), "fb")
	if needsKoto.overfull || stepsKoto.overfull {
		t.Fatalf("more reads ran at once than slots allow: needs %v, steps %v", needsKoto.overfull, stepsKoto.overfull)
	}
}

// mixedSource lists tasks with harness session ids and tasks in instance
// folders, together.
type mixedSource struct {
	sessions map[string]string
	paths    map[string]string
}

func (m mixedSource) Sessions(ctx context.Context, r tasks.Roots) tasks.SourceResult {
	res := sessionSource{m.sessions}.Sessions(ctx, r)
	res.Sessions = append(res.Sessions, folderSource{m.paths}.Sessions(ctx, r).Sessions...)
	return res
}

// A request whose client goes away stops waiting and writes nothing; the
// shared read goes on, uncancelled, for the request still waiting.
func TestNeedsCancelledWaiterLeavesTheReadRunning(t *testing.T) {
	for _, starter := range []bool{true, false} {
		name := "joiner cancelled"
		if starter {
			name = "starter cancelled"
		}
		t.Run(name, func(t *testing.T) {
			koto := newHeldNeeds()
			_, h, joined := needsServer(map[string]string{"t1": "s1", "t2": "s1"}, koto)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			startCtx, joinCtx := context.Background(), ctx
			if starter {
				startCtx, joinCtx = ctx, context.Background()
			}
			started := serve(startCtx, h, "/api/tasks/t1/needs")
			<-koto.started
			join := serve(joinCtx, h, "/api/tasks/t2/needs")
			<-joined

			gone, stays, staysID := join, started, "t1"
			if starter {
				gone, stays, staysID = started, join, "t2"
			}
			cancel()
			rec := <-gone
			if rec.Body.Len() != 0 || rec.Header().Get("Content-Type") != "" {
				t.Fatalf("cancelled request wrote %q, want nothing", rec.Body.String())
			}
			koto.release("anchor-s1")
			doc := needsDoc(t, <-stays)
			if doc.TaskID != staysID || doc.Status != pagedata.NeedsOK || len(doc.Needs) != 1 {
				t.Fatalf("needs = %+v, want task %s ok with one need", doc, staysID)
			}
			if n := koto.callsFor("anchor-s1"); n != 1 || koto.ctxErrs[0] != nil {
				t.Fatalf("koto ran %d times, its context error %v; want once, uncancelled", n, koto.ctxErrs[0])
			}
		})
	}
}

// When the server's own context ends, a needs read in flight is cancelled
// and its waiters get unreadable.
func TestServerStopCancelsTheNeedsRead(t *testing.T) {
	koto := newHeldNeeds()
	srv, _, _ := needsServer(map[string]string{"t1": "s1"}, koto)
	life, stop := context.WithCancel(context.Background())
	defer stop()
	h := srv.HTTPServer(life).Handler
	done := serve(context.Background(), h, "/api/tasks/t1/needs")
	<-koto.started
	stop()
	select {
	case rec := <-done:
		if doc := needsDoc(t, rec); doc.Status != pagedata.NeedsUnreadable || doc.TaskID != "t1" || len(doc.Needs) != 0 {
			t.Fatalf("needs after the stop = %+v, want unreadable", doc)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the needs read didn't end when the server stopped")
	}
	if len(koto.ctxErrs) != 1 || koto.ctxErrs[0] == nil {
		t.Fatalf("the read's context errors = %v, want it cancelled", koto.ctxErrs)
	}
}

// StopRuns cancels a needs read in flight, waits for it to end, even one
// whose koto doesn't stop at once, and refuses new ones, well within
// ShutdownLimit.
func TestStopRunsEndsTheNeedsRead(t *testing.T) {
	for _, slow := range []bool{false, true} {
		name := "koto stops when cancelled"
		if slow {
			name = "koto stops a little after"
		}
		t.Run(name, func(t *testing.T) {
			koto := newHeldNeeds()
			koto.slowStop = slow
			srv, h, _ := needsServer(map[string]string{"t1": "s1", "t2": "s2"}, koto)
			reqCtx, cancelReq := context.WithCancel(context.Background())
			defer cancelReq()
			done := serve(reqCtx, h, "/api/tasks/t1/needs")
			<-koto.started
			if slow {
				cancelReq()
				<-done
			}

			began := time.Now()
			stopped := make(chan struct{})
			go func() {
				srv.StopRuns(0)
				close(stopped)
			}()
			if slow {
				select {
				case <-stopped:
					t.Fatal("StopRuns returned with a needs read still in flight")
				case <-time.After(200 * time.Millisecond):
				}
				koto.release("anchor-s1")
			}
			select {
			case <-stopped:
			case <-time.After(ShutdownLimit):
				t.Fatalf("StopRuns didn't end the needs read within %s", ShutdownLimit)
			}
			if took := time.Since(began); took > ShutdownLimit {
				t.Fatalf("StopRuns took %s, past %s", took, ShutdownLimit)
			}
			if !slow {
				if doc := needsDoc(t, <-done); doc.Status != pagedata.NeedsUnreadable {
					t.Fatalf("needs cut off by StopRuns = %+v, want unreadable", doc)
				}
				if len(koto.ctxErrs) != 1 || koto.ctxErrs[0] == nil {
					t.Fatalf("the read's context errors = %v, want it cancelled", koto.ctxErrs)
				}
			}
			if rec := <-serve(context.Background(), h, "/api/tasks/t2/needs"); rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("a needs read after StopRuns got %d %s, want 503", rec.Code, rec.Body.String())
			}
			if n := koto.callsFor("anchor-s2"); n != 0 {
				t.Fatalf("koto ran %d times after StopRuns", n)
			}
		})
	}
}

// panickingNeeds stands in for a needs reader that panics.
type panickingNeeds struct {
	mu    sync.Mutex
	calls int
}

func (k *panickingNeeds) Needs(context.Context, kotorun.Anchor) (kotorun.Result, error) {
	k.mu.Lock()
	k.calls++
	k.mu.Unlock()
	panic("reader failed")
}

// A reader that panics answers unreadable instead of stopping bunki-core,
// and frees its slot and its anchor's flight.
func TestNeedsPanickingReaderAnswersUnreadable(t *testing.T) {
	koto := &panickingNeeds{}
	srv := testServer(nil, sessionSource{map[string]string{"t1": "s1"}}, &conversations{}, nil)
	srv.SetNeeds(koto)
	h := srv.Handler()
	reads := NeedsSlots + 1
	for i := 0; i < reads; i++ {
		doc := needsDoc(t, <-serve(context.Background(), h, "/api/tasks/t1/needs"))
		if doc.Status != pagedata.NeedsUnreadable || doc.TaskID != "t1" || len(doc.Needs) != 0 {
			t.Fatalf("read %d with a panicking reader = %+v, want unreadable", i+1, doc)
		}
	}
	koto.mu.Lock()
	calls := koto.calls
	koto.mu.Unlock()
	if calls != reads {
		t.Fatalf("the reader ran %d times for %d reads, want once per read", calls, reads)
	}
}

// Without a reader, every needs read of a listed task is unreadable.
func TestNeedsWithoutAReaderIsUnreadable(t *testing.T) {
	srv := testServer(nil, sessionSource{map[string]string{"t1": "s1"}}, &conversations{}, nil)
	doc := needsDoc(t, <-serve(context.Background(), srv.Handler(), "/api/tasks/t1/needs"))
	if doc.Status != pagedata.NeedsUnreadable || doc.TaskID != "t1" {
		t.Fatalf("needs without a reader = %+v, want unreadable", doc)
	}
}

// countingSource lists task t1 with session s1 and counts its reads; with
// fail set a read gives no list.
type countingSource struct {
	mu    sync.Mutex
	reads int
	fail  bool
}

func (c *countingSource) Sessions(ctx context.Context, roots tasks.Roots) tasks.SourceResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reads++
	if c.fail {
		return tasks.SourceResult{Mode: tasks.ModeListing, Unread: true, Problems: []tasks.Problem{{Subject: "niwa", Error: "no answer"}}}
	}
	return sessionSource{map[string]string{"t1": "s1"}}.Sessions(ctx, roots)
}

func (c *countingSource) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reads
}

func (c *countingSource) setFail(fail bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fail = fail
}

// A needs request uses the last task-list read that gave a list while it's
// at most RecentList old, rather than waiting for niwa again; an older one,
// or one a failed list read came after, isn't used. The task list itself
// always reads afresh (bunki#178).
func TestNeedsReuseARecentListRead(t *testing.T) {
	src := &countingSource{}
	srv := testServer(nil, src, &conversations{}, nil)
	koto := newHeldNeeds()
	koto.release("anchor-s1")
	srv.SetNeeds(koto)
	at := time.Unix(1000, 0)
	srv.now = func() time.Time { return at }
	h := srv.Handler()
	needs := func(why string, wantReads int) {
		t.Helper()
		doc := needsDoc(t, <-serve(context.Background(), h, "/api/tasks/t1/needs"))
		if doc.Status != pagedata.NeedsOK {
			t.Fatalf("%s: needs = %+v, want ok", why, doc)
		}
		if n := src.count(); n != wantReads {
			t.Fatalf("%s: niwa listed %d times, want %d", why, n, wantReads)
		}
	}

	needs("the first needs request reads the list", 1)
	at = at.Add(RecentList)
	needs("a needs request RecentList later uses that read", 1)
	needs("and so does the next", 1)
	at = at.Add(time.Millisecond)
	needs("a read older than RecentList isn't used", 2)

	if rec := <-serve(context.Background(), h, "/api/tasks"); rec.Code != 200 || src.count() != 3 {
		t.Fatalf("the task list got %d after %d reads, want 200 after a read of its own", rec.Code, src.count())
	}
	needs("a needs request uses the task list's read", 3)

	src.setFail(true)
	<-serve(context.Background(), h, "/api/tasks")
	src.setFail(false)
	needs("after a failed list read, a needs request reads afresh", 5)
}
