package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/spelling"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

const addr = "127.0.0.1:7471"

// cred is the credential of the server testServer made last; get and serve
// send it unless told otherwise.
var cred string

// testServer makes a server with a fresh guard, spends its start code and
// keeps the credential in cred.
func testServer(roots []string, src tasks.TaskSource, conv ConversationSource, m Messenger) *Server {
	g, err := guard.New(addr)
	if err != nil {
		panic(err)
	}
	_, code, _ := strings.Cut(g.Link(), "#")
	c, ok := g.Exchange(code)
	if !ok {
		panic("the start code wasn't accepted")
	}
	cred = c
	if m == nil {
		m = &messenger{}
	}
	return New(g, roots, src, conv, m, page)
}

// messenger records the retasks it's asked for and answers with answer.
type messenger struct {
	answer niwarun.Answer
	calls  []string
}

func (m *messenger) Retask(_ context.Context, dir string, target niwarun.Target, prompt niwarun.Prompt) niwarun.Answer {
	m.calls = append(m.calls, dir+" "+target.Arg()+" "+prompt.Arg())
	return m.answer
}

func (m *messenger) RetaskInterrupt(_ context.Context, dir string, target niwarun.Target, prompt niwarun.Prompt) niwarun.Answer {
	m.calls = append(m.calls, "interrupt "+dir+" "+target.Arg()+" "+prompt.Arg())
	return m.answer
}

var page = fstest.MapFS{
	"index.html":       {Data: []byte("<!doctype html><title>bunki</title>")},
	"assets/app-1.js":  {Data: []byte("console.log(1)")},
	"assets/app-1.css": {Data: []byte("body{}")},
	// Not a real font, so its type can't come from sniffing the bytes.
	"assets/face-1.woff2": {Data: []byte("not a font")},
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

	// currentName is the session's current_name, as niwa reports it for a
	// session renamed after dispatch; empty for none.
	currentName string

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
	sessions := []tasks.Session{{
		DispatchID: "d1", SessionID: id, SessionName: "fix the report", CurrentName: s.currentName,
		InstancePath: "/ws/inst", WorkspaceRoot: "/ws", Agent: "claude",
	}}
	return tasks.SourceResult{Mode: tasks.ModeListing, Sessions: sessions, Workspaces: workspacesOf(sessions)}
}

// workspacesOf are the workspaces of sessions, each once and ok, as niwa's
// listing names them.
func workspacesOf(sessions []tasks.Session) []tasks.Workspace {
	var out []tasks.Workspace
	for _, s := range sessions {
		if w := (tasks.Workspace{Root: s.WorkspaceRoot, State: tasks.WorkspaceOK}); !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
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
	srv := testServer(nil, src, &conversations{}, nil)
	joined := make(chan struct{})
	srv.watch.Joined = func() { joined <- struct{}{} }
	return src, srv.Handler(), joined
}

// serve sends a GET for path under ctx in the background; the recorder
// arrives on the returned channel once the handler has returned.
func serve(ctx context.Context, h http.Handler, path string) chan *httptest.ResponseRecorder {
	done := make(chan *httptest.ResponseRecorder, 1)
	req := httptest.NewRequestWithContext(ctx, "GET", "http://"+addr+path, nil)
	req.Header.Set(guard.CredentialHeader, cred)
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

	mu     sync.Mutex
	window pagedata.ConversationWindow
}

func (c *conversations) ConversationWithCalls(ctx context.Context, t tasks.Task, w pagedata.ConversationWindow) (pagedata.Conversation, []transcript.Call) {
	c.mu.Lock()
	c.window = w
	c.mu.Unlock()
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
	}, nil
}

func (c *conversations) CallsWithLater(_ context.Context, _ tasks.Task, _ pagedata.Conversation, calls []transcript.Call) ([]transcript.Call, error) {
	return calls, nil
}

func (*conversations) CallText(_ context.Context, _ tasks.Task, p transcript.CallPlace) (pagedata.CallText, transcript.CallPlace) {
	return pagedata.CallText{Status: pagedata.CallTextNotInRecord}, p
}

func get(t *testing.T, h http.Handler, method, path string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	return send(t, h, method, path, "", headers)
}

// send makes a request with body, carrying the credential unless headers
// set the credential header themselves ("" to send none).
func send(t *testing.T, h http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://"+addr+path, strings.NewReader(body))
	req.Header.Set(guard.CredentialHeader, cred)
	for k, v := range headers {
		if k == "Host" {
			req.Host = v
			continue
		}
		if v == "" {
			req.Header.Del(k)
			continue
		}
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestGuard(t *testing.T) {
	h := testServer(nil, &source{}, &conversations{}, nil).Handler()
	own := "http://" + addr
	none := map[string]string{guard.CredentialHeader: ""}
	cases := []struct {
		name    string
		method  string
		path    string
		headers map[string]string
		want    int
		reason  string
	}{
		{"page", "GET", "/", none, 200, ""},
		{"asset", "GET", "/assets/app-1.js", none, 200, ""},
		{"asset directory", "GET", "/assets/", none, 404, ""},
		{"api with the credential", "GET", "/api/tasks", nil, 200, ""},
		{"api with own origin", "GET", "/api/tasks", map[string]string{"Origin": own}, 200, ""},
		{"api same-origin fetch", "GET", "/api/tasks", map[string]string{"Sec-Fetch-Site": "same-origin"}, 200, ""},
		{"api without the credential", "GET", "/api/tasks", none, 403, guard.ReasonCredential},
		{"api with a wrong credential", "GET", "/api/tasks", map[string]string{guard.CredentialHeader: "nope"}, 403, guard.ReasonCredential},
		{"conversation without the credential", "GET", "/api/tasks/d1/conversation", none, 403, guard.ReasonCredential},
		{"call without the credential", "GET", "/api/tasks/d1/calls/0123456789abcdef", none, 403, guard.ReasonCredential},
		{"call for another host", "GET", "/api/tasks/d1/calls/0123456789abcdef", map[string]string{"Host": "evil.example:7471"}, 403, guard.ReasonHost},
		{"call from another origin", "GET", "/api/tasks/d1/calls/0123456789abcdef", map[string]string{"Origin": "http://evil.example"}, 403, guard.ReasonOrigin},
		{"call", "GET", "/api/tasks/d1/calls/0123456789abcdef", nil, 200, ""},
		{"call of an unknown task", "GET", "/api/tasks/nope/calls/0123456789abcdef", nil, 404, ""},
		{"call that's no id", "GET", "/api/tasks/d1/calls/..%2F..%2Fetc", nil, 400, ""},
		{"call of an agent with none to read", "GET", "/api/tasks/d1/calls/0123456789abcdef?agent=a1", nil, 404, ""},
		{"wrong host", "GET", "/", map[string]string{"Host": "localhost:7471"}, 403, guard.ReasonHost},
		{"rebinding host", "GET", "/api/tasks", map[string]string{"Host": "evil.example:7471"}, 403, guard.ReasonHost},
		{"other origin", "GET", "/api/tasks", map[string]string{"Origin": "http://evil.example"}, 403, guard.ReasonOrigin},
		{"other port origin", "GET", "/api/tasks", map[string]string{"Origin": "http://127.0.0.1:9999"}, 403, guard.ReasonOrigin},
		{"null origin", "GET", "/api/tasks", map[string]string{"Origin": "null"}, 403, guard.ReasonOrigin},
		{"cross-site", "GET", "/api/tasks", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403, guard.ReasonOrigin},
		{"same-site", "GET", "/api/tasks", map[string]string{"Sec-Fetch-Site": "same-site"}, 403, guard.ReasonOrigin},
		{"send without origin", "POST", "/api/tasks/d1/messages", nil, 403, guard.ReasonOrigin},
		{"send from another port", "POST", "/api/tasks/d1/messages", map[string]string{"Origin": "http://127.0.0.1:7472"}, 403, guard.ReasonOrigin},
		{"send without the credential", "POST", "/api/tasks/d1/messages", map[string]string{"Origin": own, guard.CredentialHeader: ""}, 403, guard.ReasonCredential},
		{"exchange without origin", "POST", "/api/session", none, 403, guard.ReasonOrigin},
		{"post page", "POST", "/", nil, 405, ""},
		{"delete api list", "DELETE", "/api/tasks", map[string]string{"Origin": own}, 405, ""},
		{"start without origin", "POST", "/api/tasks", nil, 403, guard.ReasonOrigin},
		{"start from another port", "POST", "/api/tasks", map[string]string{"Origin": "http://127.0.0.1:7472"}, 403, guard.ReasonOrigin},
		{"workspaces without the credential", "GET", "/api/workspaces", none, 403, guard.ReasonCredential},
		{"run-as without the credential", "GET", "/api/run-as", none, 403, guard.ReasonCredential},
		{"put conversation", "PUT", "/api/tasks/d1/conversation", map[string]string{"Origin": own}, 405, ""},
		{"post unknown route", "POST", "/nowhere", nil, 405, ""},
		{"unknown task", "GET", "/api/tasks/nope/conversation", nil, 404, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := send(t, h, c.method, c.path, "", c.headers)
			if rec.Code != c.want {
				t.Fatalf("status %d, want %d", rec.Code, c.want)
			}
			if c.reason != "" {
				var doc struct{ Reason string }
				if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || doc.Reason != c.reason {
					t.Fatalf("body %q, want reason %q", rec.Body.String(), c.reason)
				}
			}
			checkHeaders(t, rec, strings.HasPrefix(c.path, "/api/"))
		})
	}
}

func TestExchange(t *testing.T) {
	g, err := guard.New(addr)
	if err != nil {
		t.Fatal(err)
	}
	h := New(g, nil, &source{}, &conversations{}, &messenger{}, page).Handler()
	_, code, _ := strings.Cut(g.Link(), "#")
	own := map[string]string{"Origin": "http://" + addr, guard.CredentialHeader: ""}

	if rec := send(t, h, "POST", "/api/session", `{"code":"wrong"}`, own); rec.Code != 403 || !strings.Contains(rec.Body.String(), guard.ReasonLinkUsed) {
		t.Fatalf("a wrong code got %d %q", rec.Code, rec.Body.String())
	}
	rec := send(t, h, "POST", "/api/session", `{"code":"`+code+`"}`, own)
	var doc struct{ Credential string }
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || rec.Code != 200 || doc.Credential == "" {
		t.Fatalf("exchange got %d %q", rec.Code, rec.Body.String())
	}
	if rec := get(t, h, "GET", "/api/tasks", map[string]string{guard.CredentialHeader: doc.Credential}); rec.Code != 200 {
		t.Fatalf("the exchanged credential got %d", rec.Code)
	}
	if rec := send(t, h, "POST", "/api/session", `{"code":"`+code+`"}`, own); rec.Code != 403 || !strings.Contains(rec.Body.String(), guard.ReasonLinkUsed) {
		t.Fatalf("a replayed code got %d %q", rec.Code, rec.Body.String())
	}
	big := `{"code":"` + strings.Repeat("a", 2048) + `"}`
	if rec := send(t, h, "POST", "/api/session", big, own); rec.Code != 400 {
		t.Fatalf("an oversized exchange got %d", rec.Code)
	}
}

func TestSendMessage(t *testing.T) {
	own := map[string]string{"Origin": "http://" + addr}
	cases := []struct {
		name   string
		answer niwarun.Answer
		want   ActResult
	}{
		{"delivered", niwarun.Answer{Outcome: niwarun.Delivered, Declined: []niwarun.Declined{{Tool: "Bash", Label: "run"}, {Label: "ask"}}},
			ActResult{Result: "delivered", Declined: []niwarun.Declined{{Tool: "Bash", Label: "run"}, {Tool: "an unnamed tool", Label: "ask"}}}},
		{"refused", niwarun.Answer{Outcome: niwarun.Refused, Reason: "busy", Detail: "<b>working</b>"},
			ActResult{Result: "refused", Reason: "busy", Sentence: "This session is still working.", Detail: "<b>working</b>", Declined: []niwarun.Declined{}}},
		{"refused while another niwa command has the lock", niwarun.Answer{Outcome: niwarun.Refused, Reason: "concurrency", Detail: "niwa retask holds the instance lock"},
			ActResult{Result: "refused", Reason: "concurrency", Sentence: "Another niwa command is acting on this session right now. Try again in a moment.", Detail: "niwa retask holds the instance lock", Declined: []niwarun.Declined{}}},
		{"refused with an unknown word", niwarun.Answer{Outcome: niwarun.Refused, Reason: "new-word"},
			ActResult{Result: "refused", Reason: "new-word", Sentence: "niwa refused this request (reason: `new-word`).", Declined: []niwarun.Declined{}}},
		{"unreadable", niwarun.Answer{Outcome: niwarun.Unreadable},
			ActResult{Result: "unreadable", Sentence: UnreadableSentence, Declined: []niwarun.Declined{}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := &messenger{answer: c.answer}
			h := testServer(nil, &source{}, &conversations{}, m).Handler()
			rec := send(t, h, "POST", "/api/tasks/d1/messages", `{"text":"heron","mode":"now"}`, own)
			if rec.Code != 200 {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}
			var got ActResult
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			gotJSON, _ := json.Marshal(got)
			wantJSON, _ := json.Marshal(c.want)
			if string(gotJSON) != string(wantJSON) {
				t.Fatalf("answer %s, want %s", gotJSON, wantJSON)
			}
			if len(m.calls) != 1 || m.calls[0] != "/ws s1 heron" {
				t.Fatalf("retask calls %q, want one for s1 from /ws", m.calls)
			}
		})
	}
}

// A session renamed after dispatch is listed under its new name, and a
// message to it still goes to its session id: the name never picks the
// target.
func TestSendToARenamedSessionTargetsItsID(t *testing.T) {
	own := map[string]string{"Origin": "http://" + addr}
	m := &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
	h := testServer(nil, &source{currentName: "heron watch"}, &conversations{}, m).Handler()
	rec := get(t, h, "GET", "/api/tasks", own)
	var list pagedata.TaskList
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Tasks) != 1 || list.Tasks[0].Name != "heron watch" || list.Tasks[0].ID != "d1" {
		t.Fatalf("tasks = %+v, want d1 named heron watch", list.Tasks)
	}
	rec = send(t, h, "POST", "/api/tasks/d1/messages", `{"text":"heron","mode":"now"}`, own)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"delivered"`) {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if len(m.calls) != 1 || m.calls[0] != "/ws s1 heron" {
		t.Fatalf("retask calls %q, want one for s1 from /ws", m.calls)
	}
}

func TestSendMessageRefusesBadRequests(t *testing.T) {
	own := map[string]string{"Origin": "http://" + addr}
	cases := []struct {
		name, path, body string
		want             int
	}{
		{"empty text", "/api/tasks/d1/messages", `{"text":"  ","mode":"now"}`, 400},
		{"no mode", "/api/tasks/d1/messages", `{"text":"hi"}`, 400},
		{"other mode", "/api/tasks/d1/messages", `{"text":"hi","mode":"later"}`, 400},
		{"hold with no store", "/api/tasks/d1/messages", `{"text":"hi","mode":"hold"}`, 400},
		{"not json", "/api/tasks/d1/messages", `hi`, 400},
		{"too long", "/api/tasks/d1/messages", `{"text":"` + strings.Repeat("a", niwarun.MaxPrompt+1) + `","mode":"now"}`, 400},
		{"unknown task", "/api/tasks/nope/messages", `{"text":"hi","mode":"now"}`, 404},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := &messenger{}
			h := testServer(nil, &source{}, &conversations{}, m).Handler()
			if rec := send(t, h, "POST", c.path, c.body, own); rec.Code != c.want {
				t.Fatalf("status %d, want %d", rec.Code, c.want)
			}
			if len(m.calls) != 0 {
				t.Fatalf("niwa was asked: %q", m.calls)
			}
		})
	}
}

// A font file is answered as font/woff2 with nosniff, whatever the host's
// MIME table says: the page's browser loads it under no other type.
func TestFontAsset(t *testing.T) {
	h := testServer(nil, &source{}, &conversations{}, &messenger{}).Handler()
	// A stylesheet's font request carries no credential.
	none := map[string]string{guard.CredentialHeader: ""}
	rec := send(t, h, "GET", "/assets/face-1.woff2", "", none)
	if rec.Code != 200 {
		t.Fatalf("status %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "font/woff2" {
		t.Errorf("Content-Type = %q, want font/woff2", ct)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if rec.Body.String() != "not a font" {
		t.Errorf("body = %q", rec.Body.String())
	}
	if rec := send(t, h, "GET", "/assets/gone-1.woff2", "", none); rec.Code != 404 || rec.Header().Get("Content-Type") == "font/woff2" {
		t.Errorf("a missing font: status %d, Content-Type %q", rec.Code, rec.Header().Get("Content-Type"))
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
	h := testServer(nil, &source{}, &conversations{}, nil).Handler()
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
	h := testServer(nil, &source{}, &conversations{}, nil).Handler()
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
	h := testServer(nil, &source{}, conv, nil).Handler()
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
	h := testServer([]string{dir, missing}, src, &conversations{}, nil).Handler()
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
	h := testServer(nil, src, &conversations{}, nil).Handler()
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
	srv := testServer(nil, src, &conversations{}, nil)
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

// A send or an interrupt refused with a reason saying the task can't take
// messages any more makes the list show can_message false, with the reason
// and its sentence; any other answer leaves it true. A held delivery's
// refusal arrives through NoteRefusal the same way.
func TestCanMessage(t *testing.T) {
	own := map[string]string{"Origin": "http://" + addr}
	canMessage := func(t *testing.T, h http.Handler) pagedata.TaskEntry {
		t.Helper()
		var doc pagedata.TaskList
		if err := json.Unmarshal(get(t, h, "GET", "/api/tasks", nil).Body.Bytes(), &doc); err != nil || len(doc.Tasks) != 1 {
			t.Fatalf("task list %+v %v", doc, err)
		}
		return doc.Tasks[0]
	}
	cases := []struct {
		mode   string
		answer niwarun.Answer
		want   bool
	}{
		{"now", niwarun.Answer{Outcome: niwarun.Delivered}, true},
		{"now", niwarun.Answer{Outcome: niwarun.Unreadable}, true},
		{"now", niwarun.Answer{Outcome: niwarun.Refused, Reason: "busy"}, true},
		{"now", niwarun.Answer{Outcome: niwarun.Refused, Reason: "concurrency"}, true},
		{"now", niwarun.Answer{Outcome: niwarun.Refused, Reason: "unknown-target"}, false},
		{"now", niwarun.Answer{Outcome: niwarun.Refused, Reason: "job-entry-gone"}, false},
		{"interrupt", niwarun.Answer{Outcome: niwarun.Refused, Reason: "instance-gone"}, false},
		{"now", niwarun.Answer{Outcome: niwarun.Refused, Reason: "transcript-gone"}, false},
	}
	for _, c := range cases {
		t.Run(c.mode+" "+string(c.answer.Outcome)+" "+c.answer.Reason, func(t *testing.T) {
			h := testServer(nil, &source{}, &conversations{}, &messenger{answer: c.answer}).Handler()
			if e := canMessage(t, h); !e.CanMessage {
				t.Fatalf("before the send: %+v", e)
			}
			if rec := send(t, h, "POST", "/api/tasks/d1/messages", `{"text":"heron","mode":"`+c.mode+`"}`, own); rec.Code != 200 {
				t.Fatalf("send %d %s", rec.Code, rec.Body.String())
			}
			e := canMessage(t, h)
			if e.CanMessage != c.want {
				t.Fatalf("after the send: %+v, want can_message %v", e, c.want)
			}
			if !c.want && (e.MessageReason != c.answer.Reason || e.MessageSentence != refusal.Sentence(c.answer.Reason)) {
				t.Fatalf("after the send: %+v, want the reason and its sentence", e)
			}
		})
	}

	s := testServer(nil, &source{}, &conversations{}, nil)
	h := s.Handler()
	s.NoteRefusal("d1", "held-for-person")
	if e := canMessage(t, h); !e.CanMessage {
		t.Fatalf("held-for-person took the box away: %+v", e)
	}
	s.NoteRefusal("d1", "transcript-gone")
	if e := canMessage(t, h); e.CanMessage || e.MessageReason != "transcript-gone" {
		t.Fatalf("a held delivery's transcript-gone: %+v", e)
	}

	// The refusal was about the session the message went to. Once niwa lists
	// the task with another, as after a resume in a terminal, it can take
	// messages again.
	src := &changingSource{sessions: map[string]string{"d1": "s-old"}}
	h = testServer(nil, src, &conversations{}, &messenger{answer: niwarun.Answer{Outcome: niwarun.Refused, Reason: "unknown-target"}}).Handler()
	canMessage(t, h)
	src.add("d1", "s-new")
	if rec := send(t, h, "POST", "/api/tasks/d1/messages", `{"text":"heron","mode":"now"}`, own); rec.Code != 200 {
		t.Fatalf("send %d %s", rec.Code, rec.Body.String())
	}
	if e := canMessage(t, h); !e.CanMessage || e.MessageReason != "" {
		t.Fatalf("listed with another session since the refusal: %+v, want can_message true", e)
	}
}

// A message to a session bunki reads as gone is turned away with
// session-gone and its sentence in every mode, hold included: niwa isn't
// run and nothing is held. A session read as not running or waiting is
// sent to as before.
func TestSendToAGoneSessionIsRefused(t *testing.T) {
	newServer := func(t *testing.T, mark string) (*Server, *messenger, *held.Store) {
		t.Helper()
		m := &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
		srv := testServer(nil, &source{}, &conversations{}, m)
		srv.SetMarks(markedAs(mark))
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
		srv.SetHeld(store)
		return srv, m, store
	}
	sentence := "This session was removed from Claude Code, so it can't be resumed or messaged."
	for _, mode := range []string{"now", "interrupt", "decline", "hold"} {
		t.Run("gone "+mode, func(t *testing.T) {
			srv, m, store := newServer(t, pagedata.MarkGone)
			rec := send(t, srv.Handler(), "POST", "/api/tasks/d1/messages", `{"text":"heron","mode":"`+mode+`"}`, acting)
			if rec.Code != 200 {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}
			var got ActResult
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Result != "refused" || got.Reason != "session-gone" || got.Sentence != sentence {
				t.Fatalf("answer %s, want refused/session-gone with its sentence", rec.Body.String())
			}
			if len(m.calls) != 0 {
				t.Fatalf("niwa ran: %q", m.calls)
			}
			if all := store.All(); len(all) != 0 {
				t.Fatalf("a message was held: %+v", all)
			}
		})
	}
	for _, c := range []struct {
		mark, mode, result string
		calls              int
	}{{pagedata.MarkNotRunning, "now", "delivered", 1}, {pagedata.MarkWaiting, "decline", "held", 0}} {
		t.Run(c.mark+" "+c.mode, func(t *testing.T) {
			srv, m, _ := newServer(t, c.mark)
			rec := send(t, srv.Handler(), "POST", "/api/tasks/d1/messages", `{"text":"heron","mode":"`+c.mode+`"}`, acting)
			var got ActResult
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Result != c.result || len(m.calls) != c.calls {
				t.Fatalf("answer %s, retask calls %q; want %s with %d", rec.Body.String(), m.calls, c.result, c.calls)
			}
		})
	}
}

// A niwa that doesn't give its list of workspaces holds a window's page up for
// firstListWait and no longer.
func TestThePageDoesntWaitForASlowNiwa(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv := testServer(nil, &source{}, &conversations{}, nil)
		folders := spelling.New()
		srv.SetFolders(folders)
		defer folders.Read().End()
		began := time.Now()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/?workspace=%2Fws", nil)
		req.Host = addr
		srv.Handler().ServeHTTP(rec, req)
		if took := time.Since(began); rec.Code != http.StatusOK || took != firstListWait {
			t.Errorf("the page is answered %d after %s, want it there after %s", rec.Code, took, firstListWait)
		}
	})
}
