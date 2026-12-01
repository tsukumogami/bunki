package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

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
// roots it was last asked with.
type source struct {
	hold      chan struct{}
	started   chan struct{}
	sessionID string
	roots     tasks.Roots
}

func (s *source) Sessions(ctx context.Context, roots tasks.Roots) tasks.SourceResult {
	s.roots = roots
	if s.hold != nil {
		s.started <- struct{}{}
		<-s.hold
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

func TestSecondNiwaRunGets503(t *testing.T) {
	src := &source{hold: make(chan struct{}), started: make(chan struct{})}
	h := New(addr, nil, src, &conversations{}, page).Handler()
	done := make(chan int, 1)
	go func() { done <- get(t, h, "GET", "/api/tasks", nil).Code }()
	<-src.started
	if code := get(t, h, "GET", "/api/tasks", nil).Code; code != 503 {
		t.Fatalf("second task list got %d, want 503", code)
	}
	if code := get(t, h, "GET", "/api/tasks/d1/conversation", nil).Code; code != 503 {
		t.Fatalf("conversation needing niwa got %d, want 503", code)
	}
	close(src.hold)
	if code := <-done; code != 200 {
		t.Fatalf("held task list got %d, want 200", code)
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
