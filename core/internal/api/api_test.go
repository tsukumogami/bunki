package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

const addr = "127.0.0.1:7471"

var page = fstest.MapFS{
	"index.html":       {Data: []byte("<!doctype html><title>bunki</title>")},
	"assets/app-1.js":  {Data: []byte("console.log(1)")},
	"assets/app-1.css": {Data: []byte("body{}")},
}

// source reports one session, s1 unless sessionID is set; when hold is set,
// it blocks until hold is closed, after signalling on started. It keeps the
// roots it was last asked with, counts its calls, notes whether two were ever
// in flight at once, and keeps the error its context had once it was
// released. While panics is set it panics instead of answering.
type source struct {
	hold      chan struct{}
	started   chan struct{}
	sessionID string
	roots     tasks.Roots

	mu      sync.Mutex
	calls   int
	running int
	overlap bool
	ctxErr  error
	panics  bool
}

func (s *source) Sessions(ctx context.Context, roots tasks.Roots) tasks.SourceResult {
	s.mu.Lock()
	s.roots = roots
	s.calls++
	s.running++
	if s.running > 1 {
		s.overlap = true
	}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.running--
		s.mu.Unlock()
	}()
	if s.hold != nil {
		s.started <- struct{}{}
		<-s.hold
	}
	s.mu.Lock()
	s.ctxErr = ctx.Err()
	panics := s.panics
	s.mu.Unlock()
	if panics {
		panic("the source failed")
	}
	id := s.sessionID
	if id == "" {
		id = "s1"
	}
	return tasks.SourceResult{Mode: tasks.ModeListing, Sessions: []tasks.Session{{
		DispatchID: "d1", SessionID: id, SessionName: "fix the report", InstancePath: "/ws/inst",
		WorkspaceRoot: "/ws", Agent: "claude",
	}}}
}

// stats reports the calls so far, whether two were ever in flight at once,
// and the context error the last released call saw.
func (s *source) stats() (calls int, overlap bool, ctxErr error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls, s.overlap, s.ctxErr
}

// heldServer is a server over a held source whose joined hook signals on the
// returned channel each time a request joins the read in flight.
func heldServer() (*source, http.Handler, chan struct{}) {
	src := &source{hold: make(chan struct{}), started: make(chan struct{})}
	srv := New(addr, nil, src, &conversations{}, page)
	joined := make(chan struct{})
	srv.joined = func() { joined <- struct{}{} }
	return src, srv.Handler(), joined
}

// serve sends a GET for path under ctx in the background; the recorder
// arrives on the returned channel once the handler has returned.
func serve(ctx context.Context, h http.Handler, path string) chan *httptest.ResponseRecorder {
	done := make(chan *httptest.ResponseRecorder, 1)
	req := httptest.NewRequestWithContext(ctx, "GET", "http://"+addr+path, nil)
	go func() {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		done <- rec
	}()
	return done
}

func checkTaskList(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != 200 {
		t.Fatalf("task list got %d, want 200", rec.Code)
	}
	var doc pagedata.TaskList
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Tasks) != 1 || doc.Tasks[0].Name != "fix the report" {
		t.Fatalf("doc = %+v", doc)
	}
}

type conversations struct {
	hold    chan struct{}
	started chan struct{}
}

func (c *conversations) Conversation(ctx context.Context, t tasks.Task) pagedata.Conversation {
	if c.hold != nil {
		c.started <- struct{}{}
		<-c.hold
	}
	yes := true
	return pagedata.Conversation{
		Schema: pagedata.ConversationSchema,
		Task:   pagedata.ConversationTask{ID: t.Entry.ID, Name: t.Entry.Name},
		Status: pagedata.StatusOK,
		Items:  []pagedata.Item{{ID: "u1", Kind: pagedata.KindPrompt, Text: "from " + t.Session.SessionID, Request: &yes}},
	}
}

func get(t *testing.T, h http.Handler, method, path string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://"+addr+path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestGuard(t *testing.T) {
	h := New(addr, nil, &source{}, &conversations{}, page).Handler()
	cases := []struct {
		name    string
		method  string
		path    string
		headers map[string]string
		want    int
	}{
		{"page", "GET", "/", nil, 200},
		{"asset", "GET", "/assets/app-1.js", nil, 200},
		{"asset directory", "GET", "/assets/", nil, 404},
		{"api without origin", "GET", "/api/tasks", nil, 200},
		{"api with own origin", "GET", "/api/tasks", map[string]string{"Origin": "http://" + addr}, 200},
		{"api same-origin fetch", "GET", "/api/tasks", map[string]string{"Sec-Fetch-Site": "same-origin"}, 200},
		{"wrong host", "GET", "/", map[string]string{"Host": "localhost:7471"}, 403},
		{"rebinding host", "GET", "/api/tasks", map[string]string{"Host": "evil.example:7471"}, 403},
		{"other origin", "GET", "/api/tasks", map[string]string{"Origin": "http://evil.example"}, 403},
		{"other port origin", "GET", "/api/tasks", map[string]string{"Origin": "http://127.0.0.1:9999"}, 403},
		{"cross-site", "GET", "/api/tasks", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		{"post page", "POST", "/", nil, 405},
		{"post api", "POST", "/api/tasks", nil, 405},
		{"put conversation", "PUT", "/api/tasks/d1/conversation", nil, 405},
		{"post unknown route", "POST", "/nowhere", nil, 405},
		{"unknown task", "GET", "/api/tasks/nope/conversation", nil, 404},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(c.method, "http://"+addr+c.path, nil)
			for k, v := range c.headers {
				if k == "Host" {
					req.Host = v
					continue
				}
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != c.want {
				t.Fatalf("status %d, want %d", rec.Code, c.want)
			}
			checkHeaders(t, rec, strings.HasPrefix(c.path, "/api/"))
		})
	}
}

func checkHeaders(t *testing.T, rec *httptest.ResponseRecorder, api bool) {
	t.Helper()
	h := rec.Header()
	if got := h.Get("Content-Security-Policy"); got != "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'" {
		t.Errorf("CSP = %q", got)
	}
	if h.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing nosniff")
	}
	if h.Get("Referrer-Policy") != "no-referrer" {
		t.Error("missing no-referrer")
	}
	if api && h.Get("Cache-Control") != "no-store" {
		t.Error("API response without no-store")
	}
	for name := range h {
		if name == "Set-Cookie" || strings.HasPrefix(name, "Access-Control-") {
			t.Errorf("unexpected header %s", name)
		}
	}
}

func TestTaskList(t *testing.T) {
	h := New(addr, nil, &source{}, &conversations{}, page).Handler()
	rec := get(t, h, "GET", "/api/tasks", nil)
	var doc pagedata.TaskList
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Schema != "bunki.task-list/v1" || doc.Mode != "listing" || len(doc.Tasks) != 1 || doc.Tasks[0].Name != "fix the report" {
		t.Fatalf("doc = %+v", doc)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", ct)
	}
}

func TestConversation(t *testing.T) {
	h := New(addr, nil, &source{}, &conversations{}, page).Handler()
	rec := get(t, h, "GET", "/api/tasks/d1/conversation", nil)
	var doc pagedata.Conversation
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Task.Name != "fix the report" || len(doc.Items) != 1 || !*doc.Items[0].Request {
		t.Fatalf("doc = %+v", doc)
	}
}

func TestThirdConversationGets503(t *testing.T) {
	conv := &conversations{hold: make(chan struct{}), started: make(chan struct{})}
	h := New(addr, nil, &source{}, conv, page).Handler()
	done := make(chan int, 2)
	for range 2 {
		go func() { done <- get(t, h, "GET", "/api/tasks/d1/conversation", nil).Code }()
		<-conv.started
	}
	if code := get(t, h, "GET", "/api/tasks/d1/conversation", nil).Code; code != 503 {
		t.Fatalf("third conversation got %d, want 503", code)
	}
	close(conv.hold)
	for range 2 {
		if code := <-done; code != 200 {
			t.Fatalf("held conversation got %d, want 200", code)
		}
	}
}

// The page asks for the list and the selected conversation together; both
// need the task list, and they share one niwa run instead of one being
// refused.
func TestConcurrentReadsShareOneNiwaRun(t *testing.T) {
	src, h, joined := heldServer()
	first := serve(context.Background(), h, "/api/tasks")
	<-src.started
	conv := serve(context.Background(), h, "/api/tasks/d1/conversation")
	second := serve(context.Background(), h, "/api/tasks")
	<-joined
	<-joined
	close(src.hold)

	checkTaskList(t, <-first)
	checkTaskList(t, <-second)
	rec := <-conv
	var doc pagedata.Conversation
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if rec.Code != 200 || doc.Task.Name != "fix the report" {
		t.Fatalf("conversation got %d, %+v, want 200 and the task", rec.Code, doc)
	}
	if calls, overlap, _ := src.stats(); calls != 1 || overlap {
		t.Fatalf("source ran %d times (two at once: %v), want once", calls, overlap)
	}
}

// A read that has finished isn't reused: the next request runs niwa again.
func TestFinishedReadIsNotReused(t *testing.T) {
	src, h, joined := heldServer()
	first := serve(context.Background(), h, "/api/tasks")
	<-src.started
	second := serve(context.Background(), h, "/api/tasks")
	<-joined
	close(src.hold)
	checkTaskList(t, <-first)
	checkTaskList(t, <-second)

	third := serve(context.Background(), h, "/api/tasks")
	<-src.started
	checkTaskList(t, <-third)
	if calls, overlap, _ := src.stats(); calls != 2 || overlap {
		t.Fatalf("source ran %d times (two at once: %v), want twice, one after the other", calls, overlap)
	}
}

// A task source that panics doesn't stop the server or leave anyone waiting:
// every request on that read gets a task list naming the failure, and the
// next request starts a new read.
func TestPanickingSourceFailsTheReadForEveryWaiter(t *testing.T) {
	src, h, joined := heldServer()
	src.panics = true
	first := serve(context.Background(), h, "/api/tasks")
	<-src.started
	second := serve(context.Background(), h, "/api/tasks")
	<-joined
	close(src.hold)

	for _, done := range []chan *httptest.ResponseRecorder{first, second} {
		rec := <-done
		var doc pagedata.TaskList
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		if rec.Code != 200 || len(doc.Tasks) != 0 || len(doc.Problems) != 1 || doc.Problems[0].Subject != "bunki-core" {
			t.Fatalf("got %d, %+v, want 200 and the failed read as a problem", rec.Code, doc)
		}
	}

	src.mu.Lock()
	src.panics = false
	src.mu.Unlock()
	third := serve(context.Background(), h, "/api/tasks")
	<-src.started
	checkTaskList(t, <-third)
	if calls, overlap, _ := src.stats(); calls != 2 || overlap {
		t.Fatalf("source ran %d times (two at once: %v), want twice, one after the other", calls, overlap)
	}
}

// A request whose client goes away stops waiting at once and writes nothing;
// the read goes on, uncancelled, for the request still waiting, whether the
// one that went away started the read or joined it.
func TestCancelledWaiterLeavesTheReadRunning(t *testing.T) {
	for _, starter := range []bool{true, false} {
		name := "joiner cancelled"
		if starter {
			name = "starter cancelled"
		}
		t.Run(name, func(t *testing.T) {
			src, h, joined := heldServer()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			startCtx, joinCtx := context.Background(), ctx
			if starter {
				startCtx, joinCtx = ctx, context.Background()
			}
			started := serve(startCtx, h, "/api/tasks")
			<-src.started
			join := serve(joinCtx, h, "/api/tasks")
			<-joined

			gone, stays := join, started
			if starter {
				gone, stays = started, join
			}
			cancel()
			rec := <-gone
			if rec.Body.Len() != 0 || rec.Header().Get("Content-Type") != "" {
				t.Fatalf("cancelled request wrote %q (Content-Type %q), want nothing", rec.Body.String(), rec.Header().Get("Content-Type"))
			}
			select {
			case <-stays:
				t.Fatal("the other request returned before the read was released")
			default:
			}

			close(src.hold)
			checkTaskList(t, <-stays)
			calls, overlap, ctxErr := src.stats()
			if calls != 1 || overlap {
				t.Fatalf("source ran %d times (two at once: %v), want once", calls, overlap)
			}
			if ctxErr != nil {
				t.Fatalf("the read's context ended: %v", ctxErr)
			}
		})
	}
}

func TestNamedRootsReachTheSource(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".niwa"), 0o700); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing")
	src := &source{}
	h := New(addr, []string{dir, missing}, src, &conversations{}, page).Handler()
	rec := get(t, h, "GET", "/api/tasks", nil)
	if !src.roots.Named || len(src.roots.Usable) != 1 || src.roots.Usable[0].Path != dir {
		t.Fatalf("source got roots %+v, want %s usable", src.roots, dir)
	}
	var doc pagedata.TaskList
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	// The source's one session is under /ws, which wasn't named.
	if len(doc.Tasks) != 0 {
		t.Fatalf("tasks = %+v, want none outside the named roots", doc.Tasks)
	}
	if len(doc.Problems) != 1 || doc.Problems[0].Subject != missing || !strings.Contains(doc.Problems[0].Error, "unreadable") {
		t.Fatalf("problems = %+v, want the missing root named as unreadable", doc.Problems)
	}
}

// A resumed task gets a new session id under the same dispatch id; the page
// keeps the task id it selected, and the conversation follows the new
// session.
func TestChangedSessionKeepsTheTaskAndSelection(t *testing.T) {
	src := &source{}
	h := New(addr, nil, src, &conversations{}, page).Handler()
	var before pagedata.TaskList
	if err := json.Unmarshal(get(t, h, "GET", "/api/tasks", nil).Body.Bytes(), &before); err != nil {
		t.Fatal(err)
	}
	src.sessionID = "s2"
	var after pagedata.TaskList
	if err := json.Unmarshal(get(t, h, "GET", "/api/tasks", nil).Body.Bytes(), &after); err != nil {
		t.Fatal(err)
	}
	if len(before.Tasks) != 1 || len(after.Tasks) != 1 || before.Tasks[0].ID != after.Tasks[0].ID {
		t.Fatalf("task ids changed: %+v then %+v", before.Tasks, after.Tasks)
	}
	rec := get(t, h, "GET", "/api/tasks/"+before.Tasks[0].ID+"/conversation", nil)
	var conv pagedata.Conversation
	if err := json.Unmarshal(rec.Body.Bytes(), &conv); err != nil {
		t.Fatal(err)
	}
	if rec.Code != 200 || len(conv.Items) != 1 || conv.Items[0].Text != "from s2" {
		t.Fatalf("status %d, conversation %+v, want the new session's", rec.Code, conv)
	}
}

// When the server's own context ends, a task-list read in flight is
// cancelled, so the niwa run it holds ends with the server.
func TestServerStopCancelsTheReadInFlight(t *testing.T) {
	src := &source{hold: make(chan struct{}), started: make(chan struct{})}
	srv := New(addr, nil, src, &conversations{}, page)
	life, stop := context.WithCancel(context.Background())
	defer stop()
	h := srv.HTTPServer(life).Handler
	reqCtx, cancelReq := context.WithCancel(context.Background())
	defer cancelReq()
	done := serve(reqCtx, h, "/api/tasks")
	<-src.started
	stop()
	cancelReq()
	<-done
	close(src.hold)
	for deadline := time.Now().Add(5 * time.Second); ; {
		if calls, _, ctxErr := src.stats(); calls == 1 && ctxErr != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the read's context wasn't cancelled when the server stopped")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
