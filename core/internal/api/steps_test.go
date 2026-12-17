package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// folderSource lists one session per task id, each in the instance folder
// paths gives it.
type folderSource struct {
	paths map[string]string
}

func (f folderSource) Sessions(context.Context, tasks.Roots) tasks.SourceResult {
	var ss []tasks.Session
	for id, p := range f.paths {
		ss = append(ss, tasks.Session{DispatchID: id, SessionID: "s-" + id, SessionName: id,
			InstancePath: p, WorkspaceRoot: "/ws", Agent: "claude"})
	}
	return tasks.SourceResult{Mode: tasks.ModeListing, Sessions: ss}
}

// heldKoto stands in for a koto that has --steps: each steps listing
// signals on started with its folder and waits until that folder's hold is
// released, then answers one running workflow. The plain listing, which a
// read runs only after a refusal, fails, so a read that runs it answers
// unreadable. It counts the listings per folder, notes whether two
// for one folder, or more than StepSlots in all, were ever in flight at
// once, and keeps the error each listing's context had once released.
type heldKoto struct {
	started chan string
	// slowStop, set before any listing, has a cancelled listing still wait
	// for its hold, as a koto still being killed does.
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

func newHeldKoto() *heldKoto {
	return &heldKoto{started: make(chan string, 16), holds: map[string]chan struct{}{},
		calls: map[string]int{}, running: map[string]int{}}
}

func (k *heldKoto) hold(dir string) chan struct{} {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.holds[dir] == nil {
		k.holds[dir] = make(chan struct{})
	}
	return k.holds[dir]
}

// release lets dir's listings in flight, and any later one, answer.
func (k *heldKoto) release(dir string) { close(k.hold(dir)) }

// errPlainListing is the plain listing's answer: a koto that has --steps
// is never asked for it.
var errPlainListing = errors.New("the plain listing ran after a steps listing koto answered")

func (k *heldKoto) List(context.Context, kotorun.Dir) (kotorun.Result, error) {
	return kotorun.Result{}, errPlainListing
}

func (k *heldKoto) ListSteps(ctx context.Context, dir kotorun.Dir) (kotorun.Result, error) {
	d := dir.Arg()
	k.mu.Lock()
	k.calls[d]++
	k.running[d]++
	k.total++
	k.overlap = k.overlap || k.running[d] > 1
	k.overfull = k.overfull || k.total > StepSlots
	k.mu.Unlock()
	defer func() {
		k.mu.Lock()
		k.running[d]--
		k.total--
		k.mu.Unlock()
	}()
	hold := k.hold(d)
	k.started <- d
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
	return kotorun.Result{Stdout: []byte(`{"sessions":[{"id":"scope-x","state":"hop_prd","status":"running","kind":"workflow","parent_workflow":null,"finished_at":"2026-12-13T14:27:37.960Z"}]}`)}, nil
}

func (k *heldKoto) callsFor(dir string) int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.calls[dir]
}

// stepsServer serves tasks in the folders paths names, reading steps
// through koto, and returns the handler and a channel that gets a value
// each time a request joins a folder's read in flight.
func stepsServer(paths map[string]string, koto *heldKoto) (*Server, http.Handler, chan struct{}) {
	srv := testServer(nil, folderSource{paths}, &conversations{}, nil)
	srv.SetSteps(koto)
	joined := make(chan struct{}, 16)
	srv.stepJoined = func() { joined <- struct{}{} }
	return srv, srv.Handler(), joined
}

func stepsFolder(t *testing.T) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func stepsDoc(t *testing.T, rec *httptest.ResponseRecorder) pagedata.Steps {
	t.Helper()
	if rec.Code != 200 {
		t.Fatalf("steps got %d %q, want 200", rec.Code, rec.Body.String())
	}
	var doc pagedata.Steps
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func checkRunning(t *testing.T, doc pagedata.Steps, id string) {
	t.Helper()
	if doc.Schema != pagedata.StepsSchema || doc.TaskID != id || doc.Status != pagedata.StepsRunning ||
		len(doc.Runs) != 1 || doc.Runs[0].ID != "scope-x" {
		t.Fatalf("steps = %+v, want task %s running scope-x", doc, id)
	}
}

// Requests for one task, and for another task in the same folder, made
// while the folder's koto read is in flight share that read: koto runs
// once, every request gets the same runs, and each answer carries its own
// task id.
func TestStepsReadsOfOneFolderShareOneKotoRun(t *testing.T) {
	dir := stepsFolder(t)
	koto := newHeldKoto()
	_, h, joined := stepsServer(map[string]string{"t1": dir, "t2": dir}, koto)
	first := serve(context.Background(), h, "/api/tasks/t1/steps")
	<-koto.started
	again := serve(context.Background(), h, "/api/tasks/t1/steps")
	other := serve(context.Background(), h, "/api/tasks/t2/steps")
	<-joined
	<-joined
	koto.release(dir)

	checkRunning(t, stepsDoc(t, <-first), "t1")
	checkRunning(t, stepsDoc(t, <-again), "t1")
	checkRunning(t, stepsDoc(t, <-other), "t2")
	if n := koto.callsFor(dir); n != 1 || koto.overlap {
		t.Fatalf("koto ran %d times for the folder (two at once: %v), want once", n, koto.overlap)
	}

	// The read is done, so the next request starts a new one.
	checkRunning(t, stepsDoc(t, <-serve(context.Background(), h, "/api/tasks/t2/steps")), "t2")
	if n := koto.callsFor(dir); n != 2 {
		t.Fatalf("koto ran %d times after the read was done, want a second run", n)
	}
}

// With both slots held by reads of two folders, a read of a third folder
// answers 503 at once, while reads that start no koto still answer and take
// no slot. Once a slot frees, the third folder's read starts koto.
func TestStepsSlotsCountOnlyKotoReads(t *testing.T) {
	a, b, c := stepsFolder(t), stepsFolder(t), stepsFolder(t)
	gone := filepath.Join(stepsFolder(t), "gone")
	unclean := filepath.Join(a, "x") + "/../" + filepath.Base(a)
	koto := newHeldKoto()
	_, h, _ := stepsServer(map[string]string{"ta": a, "tb": b, "tc": c, "gone": gone, "unclean": unclean}, koto)

	ra := serve(context.Background(), h, "/api/tasks/ta/steps")
	rb := serve(context.Background(), h, "/api/tasks/tb/steps")
	<-koto.started
	<-koto.started

	began := time.Now()
	rec := <-serve(context.Background(), h, "/api/tasks/tc/steps")
	if took := time.Since(began); rec.Code != http.StatusServiceUnavailable || took > 500*time.Millisecond {
		t.Fatalf("the third folder's read got %d after %s, want 503 at once", rec.Code, took)
	}
	if n := koto.callsFor(c); n != 0 {
		t.Fatalf("koto ran %d times for the refused folder", n)
	}

	for _, want := range []struct{ id, status string }{{"gone", pagedata.StepsNone}, {"unclean", pagedata.StepsUnreadable}} {
		doc := stepsDoc(t, <-serve(context.Background(), h, "/api/tasks/"+want.id+"/steps"))
		if doc.TaskID != want.id || doc.Status != want.status || doc.Runs != nil {
			t.Fatalf("steps of %s with both slots held = %+v, want %s", want.id, doc, want.status)
		}
	}

	koto.release(a)
	checkRunning(t, stepsDoc(t, <-ra), "ta")
	koto.release(c)
	checkRunning(t, stepsDoc(t, <-serve(context.Background(), h, "/api/tasks/tc/steps")), "tc")
	if n := koto.callsFor(c); n != 1 {
		t.Fatalf("koto ran %d times for the third folder once a slot freed, want once", n)
	}
	koto.release(b)
	checkRunning(t, stepsDoc(t, <-rb), "tb")
	if koto.overfull {
		t.Fatalf("more than %d koto reads ran at once", StepSlots)
	}
}

// A request whose client goes away stops waiting and writes nothing; the
// shared read goes on, uncancelled, for the request still waiting, whether
// the one that went away started it or joined it, and koto isn't started
// again.
func TestStepsCancelledWaiterLeavesTheReadRunning(t *testing.T) {
	for _, starter := range []bool{true, false} {
		name := "joiner cancelled"
		if starter {
			name = "starter cancelled"
		}
		t.Run(name, func(t *testing.T) {
			dir := stepsFolder(t)
			koto := newHeldKoto()
			_, h, joined := stepsServer(map[string]string{"t1": dir, "t2": dir}, koto)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			startCtx, joinCtx := context.Background(), ctx
			if starter {
				startCtx, joinCtx = ctx, context.Background()
			}
			started := serve(startCtx, h, "/api/tasks/t1/steps")
			<-koto.started
			join := serve(joinCtx, h, "/api/tasks/t2/steps")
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
			select {
			case <-stays:
				t.Fatal("the other request returned before the read was released")
			default:
			}

			koto.release(dir)
			checkRunning(t, stepsDoc(t, <-stays), staysID)
			if n := koto.callsFor(dir); n != 1 {
				t.Fatalf("koto ran %d times, want once", n)
			}
			if koto.ctxErrs[0] != nil {
				t.Fatalf("the shared read's context ended: %v", koto.ctxErrs[0])
			}
		})
	}
}

// When the server's own context ends, a steps read in flight is cancelled,
// so koto ends with the server, and its waiters get unreadable.
func TestServerStopCancelsTheStepsRead(t *testing.T) {
	dir := stepsFolder(t)
	koto := newHeldKoto()
	srv, _, _ := stepsServer(map[string]string{"t1": dir}, koto)
	life, stop := context.WithCancel(context.Background())
	defer stop()
	h := srv.HTTPServer(life).Handler
	done := serve(context.Background(), h, "/api/tasks/t1/steps")
	<-koto.started
	stop()
	select {
	case rec := <-done:
		doc := stepsDoc(t, rec)
		if doc.Status != pagedata.StepsUnreadable || doc.TaskID != "t1" {
			t.Fatalf("steps after the stop = %+v, want unreadable", doc)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the steps read didn't end when the server stopped")
	}
	if len(koto.ctxErrs) != 1 || koto.ctxErrs[0] == nil {
		t.Fatalf("the read's context errors = %v, want it cancelled", koto.ctxErrs)
	}
}

// StopRuns cancels a steps read in flight and waits for it to end, and
// refuses a new one once it has begun, so bunki-core never exits while
// koto is still being ended, even when the server's context hasn't ended,
// as when the server failed.
func TestStopRunsEndsTheStepsRead(t *testing.T) {
	dir, other := stepsFolder(t), stepsFolder(t)
	koto := newHeldKoto()
	srv, h, _ := stepsServer(map[string]string{"t1": dir, "t2": other}, koto)
	done := serve(context.Background(), h, "/api/tasks/t1/steps")
	<-koto.started

	stopped := make(chan struct{})
	go func() {
		srv.StopRuns(0)
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("StopRuns didn't end the steps read in flight")
	}
	if doc := stepsDoc(t, <-done); doc.Status != pagedata.StepsUnreadable {
		t.Fatalf("steps cut off by StopRuns = %+v, want unreadable", doc)
	}
	if len(koto.ctxErrs) != 1 || koto.ctxErrs[0] == nil {
		t.Fatalf("the read's context errors = %v, want it cancelled", koto.ctxErrs)
	}
	if rec := <-serve(context.Background(), h, "/api/tasks/t2/steps"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("a steps read after StopRuns got %d, want 503", rec.Code)
	}
	if n := koto.callsFor(other); n != 0 {
		t.Fatalf("koto ran %d times after StopRuns", n)
	}
}

// StopRuns waits for a steps read in flight to end, even one whose koto
// doesn't stop at once when cancelled.
func TestStopRunsWaitsForTheStepsRead(t *testing.T) {
	dir, other := stepsFolder(t), stepsFolder(t)
	koto := newHeldKoto()
	koto.slowStop = true
	srv, h, _ := stepsServer(map[string]string{"t1": dir, "t2": other}, koto)
	reqCtx, cancelReq := context.WithCancel(context.Background())
	done := serve(reqCtx, h, "/api/tasks/t1/steps")
	<-koto.started
	cancelReq()
	<-done

	stopped := make(chan struct{})
	go func() {
		srv.StopRuns(0)
		close(stopped)
	}()
	select {
	case <-stopped:
		t.Fatal("StopRuns returned with a steps read still in flight")
	case <-time.After(200 * time.Millisecond):
	}
	koto.release(dir)
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("StopRuns didn't return once the steps read ended")
	}
	if rec := <-serve(context.Background(), h, "/api/tasks/t2/steps"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("a steps read after StopRuns got %d, want 503", rec.Code)
	}
	if n := koto.callsFor(other); n != 0 {
		t.Fatalf("koto ran %d times after StopRuns", n)
	}
}

// panickingKoto stands in for a koto lister whose steps listing panics,
// counting its calls.
type panickingKoto struct {
	mu    sync.Mutex
	calls int
}

func (k *panickingKoto) List(context.Context, kotorun.Dir) (kotorun.Result, error) {
	return kotorun.Result{}, errPlainListing
}

func (k *panickingKoto) ListSteps(context.Context, kotorun.Dir) (kotorun.Result, error) {
	k.mu.Lock()
	k.calls++
	k.mu.Unlock()
	panic("lister failed")
}

// A lister that panics answers unreadable instead of stopping bunki-core,
// and frees its slot and its folder's flight: more reads in a row than
// there are slots each start koto again and none gets 503.
func TestStepsPanickingListerAnswersUnreadable(t *testing.T) {
	dir := stepsFolder(t)
	koto := &panickingKoto{}
	srv := testServer(nil, folderSource{map[string]string{"t1": dir}}, &conversations{}, nil)
	srv.SetSteps(koto)
	h := srv.Handler()
	reads := StepSlots + 1
	for i := 0; i < reads; i++ {
		doc := stepsDoc(t, <-serve(context.Background(), h, "/api/tasks/t1/steps"))
		if doc.Status != pagedata.StepsUnreadable || doc.TaskID != "t1" || doc.Runs != nil {
			t.Fatalf("read %d with a panicking lister = %+v, want unreadable", i+1, doc)
		}
	}
	koto.mu.Lock()
	calls := koto.calls
	koto.mu.Unlock()
	if calls != reads {
		t.Fatalf("the lister ran %d times for %d reads, want once per read", calls, reads)
	}
	stopped := make(chan struct{})
	go func() {
		srv.StopRuns(0)
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("StopRuns waited on a read that had panicked")
	}
}
