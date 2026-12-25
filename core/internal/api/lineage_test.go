package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/watch"
)

const LineageSlots = watch.LineageSlots

// listing is a task source that reports the sessions it holds, and their
// workspaces unless it holds others. failing makes it report none, a problem
// and an unread list, as a niwa run that failed does.
type listing struct {
	mu         sync.Mutex
	sessions   []tasks.Session
	workspaces []tasks.Workspace
	failing    bool
	calls      int
}

func (l *listing) Sessions(context.Context, tasks.Roots) tasks.SourceResult {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	if l.failing {
		return tasks.SourceResult{
			Mode:     tasks.ModeListing,
			Problems: []tasks.Problem{{Subject: "niwa", Error: "couldn't run niwa"}},
			Unread:   true,
		}
	}
	workspaces := slices.Clone(l.workspaces)
	if workspaces == nil {
		workspaces = workspacesOf(l.sessions)
	}
	return tasks.SourceResult{Mode: tasks.ModeListing, Sessions: append([]tasks.Session{}, l.sessions...), Workspaces: workspaces}
}

// name has the next listings name workspaces.
func (l *listing) name(workspaces ...tasks.Workspace) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.workspaces = workspaces
}

func (l *listing) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.calls
}

// fail switches the source between failing and answering.
func (l *listing) fail(failing bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failing = failing
}

// session is a listed session in root. With a dispatch id the list shows it
// under that id; without, under its session id.
func session(root, dispatch, id string) tasks.Session {
	return tasks.Session{DispatchID: dispatch, SessionID: id, InstancePath: root + "/inst", WorkspaceRoot: root, Agent: "claude"}
}

// lineageNiwa stands in for niwa's lineage listing. answer gives each run's
// result by the folder it's run in; a run in a folder with no answer exits 2,
// as a niwa without the command does. When hold is set a run signals on
// started and then waits for hold to close or its context to end; with
// deaf set it waits for hold alone, so a test decides when a slot is freed.
type lineageNiwa struct {
	hold    chan struct{}
	started chan string
	deaf    bool

	mu      sync.Mutex
	answer  map[string]niwarun.Result
	dirs    []string
	running int
	most    int
}

func (n *lineageNiwa) Lineage(ctx context.Context, dir string) (niwarun.Result, error) {
	n.mu.Lock()
	n.dirs = append(n.dirs, dir)
	n.running++
	if n.running > n.most {
		n.most = n.running
	}
	n.mu.Unlock()
	defer func() {
		n.mu.Lock()
		n.running--
		n.mu.Unlock()
	}()
	if n.hold != nil {
		if n.started != nil {
			n.started <- dir
		}
		done := ctx.Done()
		if n.deaf {
			done = nil
		}
		select {
		case <-n.hold:
		case <-done:
			return niwarun.Result{}, errors.New("niwa didn't finish in time")
		}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if res, ok := n.answer[dir]; ok {
		return res, nil
	}
	return niwarun.Result{ExitCode: 2}, nil
}

func (n *lineageNiwa) set(dir string, res niwarun.Result) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.answer == nil {
		n.answer = map[string]niwarun.Result{}
	}
	n.answer[dir] = res
}

// runs reports the folders niwa was run in so far and the most runs that
// were ever in flight at once.
func (n *lineageNiwa) runs() ([]string, int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string{}, n.dirs...), n.most
}

// lineageOut is a niwa.lineage.list/v1 document whose entries are the given
// child, parent pairs of niwa session ids, each as niwa writes an entry.
func lineageOut(pairs ...string) niwarun.Result {
	var entries []string
	for i := 0; i+1 < len(pairs); i += 2 {
		entries = append(entries, fmt.Sprintf(
			`{"schema":"niwa.lineage/v1","dispatch_id":"d-x","instance":"ws+x","agent":"claude","origin":"dispatch",`+
				`"written_at":"2026-11-30T10:00:00Z","session_id":%q,"parent_session":{"id":%q,"source":"observed"},`+
				`"parent_dispatch":{"id":"d-p","source":"observed"},"principal":"dev","purpose":"secret purpose"}`,
			pairs[i], pairs[i+1]))
	}
	return niwarun.Result{Stdout: []byte(`{"schema":"niwa.lineage.list/v1","entries":[` + strings.Join(entries, ",") + `]}`)}
}

func lineagePath(root string) string {
	return "/api/lineage?root=" + url.QueryEscape(root)
}

// lineageServer is a server over the sessions and the stand-in niwa.
func lineageServer(n *lineageNiwa, sessions ...tasks.Session) (*Server, *listing) {
	src := &listing{sessions: sessions}
	srv := testServer(nil, src, &conversations{}, nil)
	srv.SetLineage(n)
	return srv, src
}

func readLineage(t *testing.T, rec *httptest.ResponseRecorder) pagedata.Lineage {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("lineage got %d (%s), want 200", rec.Code, rec.Body.String())
	}
	var doc pagedata.Lineage
	dec := json.NewDecoder(rec.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if doc.Schema != pagedata.LineageSchema {
		t.Fatalf("schema is %q, want %q", doc.Schema, pagedata.LineageSchema)
	}
	if doc.Links == nil {
		t.Fatal("links is null; the document always carries a list")
	}
	return doc
}

func wantLineage(t *testing.T, doc pagedata.Lineage, root, status string, links ...pagedata.LineageLink) {
	t.Helper()
	if links == nil {
		links = []pagedata.LineageLink{}
	}
	want := pagedata.Lineage{Schema: pagedata.LineageSchema, WorkspaceRoot: root, Status: status, Links: links}
	if !reflect.DeepEqual(doc, want) {
		t.Fatalf("lineage is %+v, want %+v", doc, want)
	}
}

func link(id, parent string) pagedata.LineageLink {
	return pagedata.LineageLink{ID: id, Parent: parent}
}

// TestLineageLinks is the route's answer for a listed root: the links in the
// list's ids, sorted by child, and nothing else of niwa's record.
func TestLineageLinks(t *testing.T) {
	n := &lineageNiwa{}
	n.set("/ws/alpha", lineageOut("s-c", "s-a", "s-b", "s-a", "s-gone", "s-a"))
	srv, _ := lineageServer(n,
		session("/ws/alpha", "", "s-a"),
		session("/ws/alpha", "d-b", "s-b"),
		session("/ws/alpha", "d-c", "s-c"),
		session("/ws/beta", "", "s-z"),
	)
	rec := get(t, srv.Handler(), "GET", lineagePath("/ws/alpha"), nil)
	body := rec.Body.String()
	wantLineage(t, readLineage(t, rec), "/ws/alpha", pagedata.StatusOK, link("d-b", "s-a"), link("d-c", "s-a"))
	for _, kept := range []string{"s-b", "s-c", "observed", "2026-11-30", "secret purpose", "principal", "d-p"} {
		if strings.Contains(body, kept) {
			t.Fatalf("the answer holds %q from niwa's record: %s", kept, body)
		}
	}
	if dirs, _ := n.runs(); !reflect.DeepEqual(dirs, []string{"/ws/alpha"}) {
		t.Fatalf("niwa ran in %q, want one run in /ws/alpha", dirs)
	}
}

// TestLineageRefusals covers the requests the route turns away, and shows
// none of them starts niwa.
func TestLineageRefusals(t *testing.T) {
	n := &lineageNiwa{}
	n.set("/ws/alpha", lineageOut("s-b", "s-a"))
	srv, _ := lineageServer(n, session("/ws/alpha", "", "s-a"), session("/ws/alpha", "", "s-b"))
	h := srv.Handler()

	cases := []struct {
		name, path string
		want       int
	}{
		{"no root", "/api/lineage", http.StatusBadRequest},
		{"an empty root", "/api/lineage?root=", http.StatusBadRequest},
		{"a relative root", "/api/lineage?root=ws/alpha", http.StatusBadRequest},
		{"a root still percent-encoded once decoded", "/api/lineage?root=%252Fws%252Falpha", http.StatusBadRequest},
		{"a root no listed session has", lineagePath("/ws/other"), http.StatusNotFound},
		{"a listed root with a trailing slash", lineagePath("/ws/alpha/"), http.StatusNotFound},
		{"a listed root reached through ..", lineagePath("/ws/beta/../alpha"), http.StatusNotFound},
		{"a listed root with a doubled slash", lineagePath("/ws//alpha"), http.StatusNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := get(t, h, "GET", c.path, nil)
			if rec.Code != c.want {
				t.Fatalf("got %d (%s), want %d", rec.Code, rec.Body.String(), c.want)
			}
		})
	}

	t.Run("without the credential", func(t *testing.T) {
		none := map[string]string{"X-Bunki-Credential": ""}
		lin := get(t, h, "GET", lineagePath("/ws/alpha"), none)
		list := get(t, h, "GET", "/api/tasks", none)
		if lin.Code != http.StatusForbidden || lin.Code != list.Code || lin.Body.String() != list.Body.String() {
			t.Fatalf("lineage answered %d %s, the task list %d %s; want the same refusal",
				lin.Code, lin.Body.String(), list.Code, list.Body.String())
		}
	})

	t.Run("a session list that was read and holds no session", func(t *testing.T) {
		// A read that worked and found nothing is still a read list, so the
		// root isn't a listed one: 404, not the unread list's answer.
		empty, _ := lineageServer(n)
		if rec := get(t, empty.Handler(), "GET", lineagePath("/ws/alpha"), nil); rec.Code != http.StatusNotFound {
			t.Fatalf("got %d (%s), want 404", rec.Code, rec.Body.String())
		}
	})

	if dirs, _ := n.runs(); len(dirs) != 0 {
		t.Fatalf("a refused request ran niwa in %q", dirs)
	}

	t.Run("a request that ends before the list is read", func(t *testing.T) {
		held := &source{hold: make(chan struct{}), started: make(chan struct{})}
		srv := testServer(nil, held, &conversations{}, nil)
		srv.SetLineage(n)
		ctx, cancel := context.WithCancel(context.Background())
		done := serve(ctx, srv.Handler(), lineagePath("/ws"))
		<-held.started
		cancel()
		rec := <-done
		close(held.hold)
		if rec.Body.Len() != 0 {
			t.Fatalf("the route wrote %q for a request that had ended", rec.Body.String())
		}
	})
}

// TestLineageWhileTheListIsUnread shows what the route answers while the
// session list itself can't be read: 200 saying unreadable with no links for
// any absolute root, the answer a failed lineage read gives, and never 404,
// which would tell the page the root is gone. No niwa lineage run starts, a
// missing or relative root is still 400, and the links are back once the
// list reads again.
func TestLineageWhileTheListIsUnread(t *testing.T) {
	n := &lineageNiwa{}
	n.set("/ws/alpha", lineageOut("s-b", "s-a"))
	srv, src := lineageServer(n, session("/ws/alpha", "", "s-a"), session("/ws/alpha", "", "s-b"))
	h := srv.Handler()

	src.fail(true)
	for _, root := range []string{"/ws/alpha", "/ws/never-listed"} {
		rec := get(t, h, "GET", lineagePath(root), nil)
		if rec.Code == http.StatusNotFound {
			t.Fatalf("%s got 404 while the session list couldn't be read; want 200 saying unreadable", root)
		}
		wantLineage(t, readLineage(t, rec), root, pagedata.StatusUnreadable)
	}
	for _, path := range []string{"/api/lineage", "/api/lineage?root=ws/alpha"} {
		if rec := get(t, h, "GET", path, nil); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s got %d while the session list couldn't be read, want 400", path, rec.Code)
		}
	}
	if dirs, _ := n.runs(); len(dirs) != 0 {
		t.Fatalf("niwa's lineage ran in %q with no session list read", dirs)
	}

	src.fail(false)
	wantLineage(t, readLineage(t, get(t, h, "GET", lineagePath("/ws/alpha"), nil)), "/ws/alpha", pagedata.StatusOK, link("s-b", "s-a"))
	if rec := get(t, h, "GET", lineagePath("/ws/never-listed"), nil); rec.Code != http.StatusNotFound {
		t.Fatalf("an unlisted root got %d once the list read again, want 404", rec.Code)
	}

	t.Run("a source that panics", func(t *testing.T) {
		broken := &source{panics: true}
		srv := testServer(nil, broken, &conversations{}, nil)
		srv.SetLineage(n)
		before, _ := n.runs()
		wantLineage(t, readLineage(t, get(t, srv.Handler(), "GET", lineagePath("/ws"), nil)), "/ws", pagedata.StatusUnreadable)
		if after, _ := n.runs(); len(after) != len(before) {
			t.Fatalf("niwa's lineage ran in %q after the list read failed", after[len(before):])
		}
	})
}

// TestLineageUnreadable is every way niwa's side can fail, each a 200 saying
// unreadable with no links.
func TestLineageUnreadable(t *testing.T) {
	cases := map[string]niwarun.Result{
		"exit 1":                    {ExitCode: 1},
		"exit 2":                    {ExitCode: 2},
		"exit 1 with a document":    {ExitCode: 1, Stdout: lineageOut("s-b", "s-a").Stdout},
		"not a document":            {Stdout: []byte("no lineage here")},
		"another schema name":       {Stdout: []byte(`{"schema":"niwa.lineage.list/v2","entries":[]}`)},
		"another document entirely": {Stdout: []byte(`{"schema":"niwa.sessions/v1","sessions":[]}`)},
		"nothing printed":           {},
	}
	for name, res := range cases {
		t.Run(name, func(t *testing.T) {
			n := &lineageNiwa{}
			n.set("/ws/alpha", res)
			srv, _ := lineageServer(n, session("/ws/alpha", "", "s-a"), session("/ws/alpha", "", "s-b"))
			wantLineage(t, readLineage(t, get(t, srv.Handler(), "GET", lineagePath("/ws/alpha"), nil)), "/ws/alpha", pagedata.StatusUnreadable)
		})
	}

	t.Run("no reader", func(t *testing.T) {
		srv := testServer(nil, &listing{sessions: []tasks.Session{session("/ws/alpha", "", "s-a")}}, &conversations{}, nil)
		wantLineage(t, readLineage(t, get(t, srv.Handler(), "GET", lineagePath("/ws/alpha"), nil)), "/ws/alpha", pagedata.StatusUnreadable)
	})
}

// TestLineagePerRoot shows one root's failure leaves another's answer alone,
// that nothing is kept between requests (ok, then unreadable with no stale
// link, then ok again), and that no entries is ok, not unreadable.
func TestLineagePerRoot(t *testing.T) {
	n := &lineageNiwa{}
	n.set("/ws/alpha", lineageOut("s-b", "s-a"))
	n.set("/ws/beta", niwarun.Result{ExitCode: 1})
	n.set("/ws/gamma", lineageOut())
	srv, _ := lineageServer(n,
		session("/ws/alpha", "", "s-a"), session("/ws/alpha", "", "s-b"),
		session("/ws/beta", "", "s-y"), session("/ws/beta", "", "s-z"),
		session("/ws/gamma", "", "s-g"),
	)
	h := srv.Handler()
	ask := func(root string) pagedata.Lineage {
		t.Helper()
		return readLineage(t, get(t, h, "GET", lineagePath(root), nil))
	}

	wantLineage(t, ask("/ws/beta"), "/ws/beta", pagedata.StatusUnreadable)
	wantLineage(t, ask("/ws/alpha"), "/ws/alpha", pagedata.StatusOK, link("s-b", "s-a"))
	wantLineage(t, ask("/ws/gamma"), "/ws/gamma", pagedata.StatusOK)

	n.set("/ws/alpha", niwarun.Result{ExitCode: 1})
	wantLineage(t, ask("/ws/alpha"), "/ws/alpha", pagedata.StatusUnreadable)
	n.set("/ws/alpha", lineageOut("s-b", "s-a"))
	wantLineage(t, ask("/ws/alpha"), "/ws/alpha", pagedata.StatusOK, link("s-b", "s-a"))
}

// TestLineageSharedRead shows requests for one root that arrive while its
// read runs cause one niwa run, and that the read outlives the request that
// started it.
func TestLineageSharedRead(t *testing.T) {
	n := &lineageNiwa{hold: make(chan struct{}), started: make(chan string, 2)}
	n.set("/ws/alpha", lineageOut("s-b", "s-a"))
	srv, _ := lineageServer(n, session("/ws/alpha", "", "s-a"), session("/ws/alpha", "", "s-b"))
	joined := make(chan struct{})
	srv.watch.LineageJoined = func() { joined <- struct{}{} }
	h := srv.Handler()

	first, leave := context.WithCancel(context.Background())
	gone := serve(first, h, lineagePath("/ws/alpha"))
	<-n.started

	var waiting []chan *httptest.ResponseRecorder
	for i := 0; i < 5; i++ {
		waiting = append(waiting, serve(context.Background(), h, lineagePath("/ws/alpha")))
		<-joined
	}

	// The requester that started the read goes away; the read goes on.
	leave()
	if rec := <-gone; rec.Body.Len() != 0 {
		t.Fatalf("the route wrote %q for a request that had ended", rec.Body.String())
	}
	close(n.hold)
	for _, w := range waiting {
		wantLineage(t, readLineage(t, <-w), "/ws/alpha", pagedata.StatusOK, link("s-b", "s-a"))
	}
	if dirs, _ := n.runs(); len(dirs) != 1 {
		t.Fatalf("six requests for one root ran niwa %d times, want 1", len(dirs))
	}

	// Nothing is kept: the next request reads again.
	wantLineage(t, readLineage(t, get(t, h, "GET", lineagePath("/ws/alpha"), nil)), "/ws/alpha", pagedata.StatusOK, link("s-b", "s-a"))
	if dirs, _ := n.runs(); len(dirs) != 2 {
		t.Fatalf("a request after the read ended ran niwa %d times in all, want 2", len(dirs))
	}
}

// TestLineageSlots asks for more roots than there are slots: no more than
// LineageSlots reads run at once, the ones past that wait, and a read still
// waiting when its limit is up answers unreadable without running niwa.
func TestLineageSlots(t *testing.T) {
	const roots = LineageSlots + 4
	// The runs holding the slots don't end at their limit here, so the reads
	// past the slots can only time out waiting.
	n := &lineageNiwa{hold: make(chan struct{}), started: make(chan string, roots+1), deaf: true}
	var sessions []tasks.Session
	for i := 0; i < roots; i++ {
		root := fmt.Sprintf("/ws/r%02d", i)
		n.set(root, lineageOut("s-b-"+root[4:], "s-a-"+root[4:]))
		sessions = append(sessions, session(root, "", "s-a-"+root[4:]), session(root, "", "s-b-"+root[4:]))
	}
	srv, _ := lineageServer(n, sessions...)
	srv.watch.LineageLimit = time.Second
	h := srv.Handler()

	answers := map[string]chan *httptest.ResponseRecorder{}
	for i := 0; i < roots; i++ {
		root := fmt.Sprintf("/ws/r%02d", i)
		answers[root] = serve(context.Background(), h, lineagePath(root))
	}
	running := map[string]bool{}
	for i := 0; i < LineageSlots; i++ {
		running[<-n.started] = true
	}

	// The four past the slots wait their whole limit for one and answer
	// unreadable, having run nothing.
	asked := time.Now()
	for root, ch := range answers {
		if !running[root] {
			wantLineage(t, readLineage(t, <-ch), root, pagedata.StatusUnreadable)
		}
	}
	if waited := time.Since(asked); waited > 3*time.Second {
		t.Fatalf("the reads past the slots answered after %s, want about the 1 second limit", waited)
	}
	dirs, most := n.runs()
	if most != LineageSlots || len(dirs) != LineageSlots {
		t.Fatalf("niwa ran %d times with %d at once; want %d runs, all at once", len(dirs), most, LineageSlots)
	}

	// With the slots free again the held reads answer and a new one runs.
	close(n.hold)
	for root := range running {
		tail := root[4:]
		wantLineage(t, readLineage(t, <-answers[root]), root, pagedata.StatusOK, link("s-b-"+tail, "s-a-"+tail))
	}
	var waited string
	for root := range answers {
		if !running[root] {
			waited = root
			break
		}
	}
	tail := waited[4:]
	wantLineage(t, readLineage(t, get(t, h, "GET", lineagePath(waited), nil)), waited, pagedata.StatusOK, link("s-b-"+tail, "s-a-"+tail))
}

// TestLineageSlotFreed shows a read past the slots runs once one is free,
// inside its limit.
func TestLineageSlotFreed(t *testing.T) {
	const roots = LineageSlots + 1
	n := &lineageNiwa{hold: make(chan struct{}), started: make(chan string, roots)}
	var sessions []tasks.Session
	for i := 0; i < roots; i++ {
		root := fmt.Sprintf("/ws/r%02d", i)
		n.set(root, lineageOut())
		sessions = append(sessions, session(root, "", "s-"+root[4:]))
	}
	srv, _ := lineageServer(n, sessions...)
	h := srv.Handler()
	var answers []chan *httptest.ResponseRecorder
	for i := 0; i < roots; i++ {
		answers = append(answers, serve(context.Background(), h, lineagePath(fmt.Sprintf("/ws/r%02d", i))))
	}
	for i := 0; i < LineageSlots; i++ {
		<-n.started
	}
	close(n.hold)
	for _, ch := range answers {
		if doc := readLineage(t, <-ch); doc.Status != pagedata.StatusOK {
			t.Fatalf("%s answered %s, want ok", doc.WorkspaceRoot, doc.Status)
		}
	}
	if dirs, most := n.runs(); len(dirs) != roots || most > LineageSlots {
		t.Fatalf("niwa ran %d times with %d at once; want %d runs and never more than %d at once", len(dirs), most, roots, LineageSlots)
	}
}

// TestLineageStopsWithServer shows the server's context ending cancels a
// lineage read in flight, so no niwa run outlives the server.
func TestLineageStopsWithServer(t *testing.T) {
	n := &lineageNiwa{hold: make(chan struct{}), started: make(chan string, 1)}
	srv, _ := lineageServer(n, session("/ws/alpha", "", "s-a"))
	life, stop := context.WithCancel(context.Background())
	h := srv.HTTPServer(life).Handler
	done := serve(context.Background(), h, lineagePath("/ws/alpha"))
	<-n.started
	stop()
	select {
	case rec := <-done:
		wantLineage(t, readLineage(t, rec), "/ws/alpha", pagedata.StatusUnreadable)
	case <-time.After(5 * time.Second):
		t.Fatal("the lineage read was still running 5 seconds after the server stopped")
	}
}

// TestLineageLeavesTheListAlone shows a lineage read that never answers
// doesn't hold the task list.
func TestLineageLeavesTheListAlone(t *testing.T) {
	n := &lineageNiwa{hold: make(chan struct{}), started: make(chan string, 1)}
	defer close(n.hold)
	srv, _ := lineageServer(n, session("/ws/alpha", "", "s-a"))
	h := srv.Handler()
	serve(context.Background(), h, lineagePath("/ws/alpha"))
	<-n.started
	select {
	case rec := <-serve(context.Background(), h, "/api/tasks"):
		if rec.Code != http.StatusOK {
			t.Fatalf("the task list got %d, want 200", rec.Code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the task list didn't answer within 5 seconds of a hanging lineage read")
	}
}
