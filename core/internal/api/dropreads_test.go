package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// heldRetask is a niwa whose retask answers delivered once hold is closed,
// after closing entered.
type heldRetask struct {
	messenger
	entered, hold chan struct{}
}

func (h *heldRetask) Retask(context.Context, string, niwarun.Target, niwarun.Prompt) niwarun.Answer {
	close(h.entered)
	<-h.hold
	return niwarun.Answer{Outcome: niwarun.Delivered}
}

// nextListIsNew fails unless a list request made now starts read want of src
// and is answered, while the read before it is still held.
func nextListIsNew(t *testing.T, srv *Server, src *stagedSource, want int) {
	t.Helper()
	select {
	case rec := <-serve(context.Background(), srv.Handler(), "/api/tasks"):
		checkTaskList(t, rec)
	case <-time.After(5 * time.Second):
		t.Fatal("the list request waited on the read that began before niwa answered")
	}
	if n := <-src.started; n != want {
		t.Fatalf("read %d started, want %d", n, want)
	}
}

// A list request after a start's answer doesn't join a listing that began
// before it, which can't hold the started session. (A removal's is
// TestRemovalAnswerIsFollowedByAFreshListRead.)
func TestAStartAnswerIsFollowedByAFreshListRead(t *testing.T) {
	src := &stagedSource{started: make(chan int, 10), gates: map[int]chan struct{}{1: make(chan struct{})}}
	srv := testServer(nil, src, &conversations{}, nil)
	srv.SetStarting(Starting{Niwa: &starter{
		workspaces: []niwarun.Workspace{{Name: "w", Root: "/w"}},
		answer:     niwarun.Answer{Outcome: niwarun.Started, ID: "d2"},
	}, Version: niwarun.VersionReady})
	before := serve(context.Background(), srv.Handler(), "/api/tasks")
	<-src.started
	if res := decodeStart(t, postStart(t, srv, `{"workspace":"/w","run_as":"plain","text":"fix it"}`)); res.Result != "started" {
		t.Fatalf("start got %+v", res)
	}
	nextListIsNew(t, srv, src, 2)
	close(src.gates[1])
	checkTaskList(t, <-before)
}

// The same for a delivered message, since niwa may have restarted the
// session to deliver it.
func TestADeliveryIsFollowedByAFreshListRead(t *testing.T) {
	src := &stagedSource{started: make(chan int, 10), gates: map[int]chan struct{}{2: make(chan struct{})}}
	niwa := &heldRetask{entered: make(chan struct{}), hold: make(chan struct{})}
	srv := testServer(nil, src, &conversations{}, niwa)
	sent := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		sent <- send(t, srv.Handler(), "POST", "/api/tasks/d1/messages", `{"text":"go on","mode":"now"}`, acting)
	}()
	<-src.started
	<-niwa.entered
	before := serve(context.Background(), srv.Handler(), "/api/tasks")
	if n := <-src.started; n != 2 {
		t.Fatalf("read %d started, want 2", n)
	}
	close(niwa.hold)
	if rec := <-sent; rec.Code != 200 {
		t.Fatalf("message got %d: %s", rec.Code, rec.Body)
	}
	nextListIsNew(t, srv, src, 3)
	close(src.gates[2])
	checkTaskList(t, <-before)
}

// With niwa's listing hanging, a message to a session bunki knows, a held one, its
// withdrawal, a removal, an answer to a request and a presence word go ahead at
// once, and a permission request finds its session. The presence word has niwa
// list no workspaces either.
func TestActsDontWaitForAHangingListing(t *testing.T) {
	src := &stagedSource{started: make(chan int, 10), gates: map[int]chan struct{}{2: make(chan struct{}), 3: make(chan struct{})}}
	m := &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
	srv := testServer(nil, src, &conversations{}, m)
	r := &remover{answer: niwarun.Answer{Outcome: niwarun.Removed}}
	srv.SetRemover(r)
	srv.SetStarting(Starting{Version: niwarun.VersionReady})
	st, err := held.Load(openData(t), func() ([]string, error) { return []string{"/ws"}, nil })
	if err != nil {
		t.Fatal(err)
	}
	srv.SetHeld(st)
	reqs := &requests{card: &pagedata.Card{ID: "r1", Tool: "Bash", Text: "ls"}}
	srv.SetRequests(reqs)
	table, niwa := &presenceTable{answer: "held"}, &starter{}
	srv.SetPresence(table)
	srv.SetStarting(Starting{Niwa: niwa, Version: niwarun.VersionReady})
	checkTaskList(t, <-serve(context.Background(), srv.Handler(), "/api/tasks"))
	<-src.started
	hanging := serve(context.Background(), srv.Handler(), "/api/tasks")
	<-src.started
	defer func() {
		close(src.gates[2])
		close(src.gates[3])
		<-hanging
	}()

	post := func(what, method, path, body, want string) {
		t.Helper()
		answered := make(chan *httptest.ResponseRecorder, 1)
		go func() { answered <- send(t, srv.Handler(), method, path, body, acting) }()
		select {
		case rec := <-answered:
			if rec.Code != 200 || !strings.Contains(rec.Body.String(), want) {
				t.Fatalf("%s got %d: %s, want %s", what, rec.Code, rec.Body, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("%s wasn't answered within a second", what)
		}
	}
	second, done := context.WithTimeout(context.Background(), time.Second)
	defer done()
	if id, ok := srv.TaskForSession(second, "s1"); !ok || id != "d1" {
		t.Errorf("a permission request found %q, %v, want d1", id, ok)
	}
	post("an answer to a request", "POST", "/api/tasks/d1/requests/r1", allowIt, `"applied":true`)
	if len(reqs.applied) != 1 {
		t.Errorf("applied %q, want one answer", reqs.applied)
	}
	post("a presence word", "POST", "/api/presence", presentIn("/ws", "d1"), `"lease":"held"`)
	if got := table.recorded(); len(got) != 1 || niwa.listings != 0 {
		t.Errorf("recorded %q after niwa listed its workspaces %d times, want one word and no run", got, niwa.listings)
	}
	if n := src.count(); n != 2 {
		t.Errorf("niwa listed its sessions %d times, want only the listing that hangs since the first", n)
	}
	post("a held message", "POST", "/api/tasks/d1/messages", `{"text":"plover","mode":"hold"}`, `"held"`)
	post("its withdrawal", "DELETE", "/api/tasks/d1/held", "", "")
	post("a message", "POST", "/api/tasks/d1/messages", `{"text":"go on","mode":"now"}`, `"delivered"`)
	if len(m.calls) != 1 {
		t.Errorf("niwa was given %q, want one message", m.calls)
	}
	post("a removal", "POST", "/api/tasks/d1/remove", "{}", `"removed"`)
	if calls := r.ran(); len(calls) != 1 {
		t.Errorf("niwa ran %q, want one removal", calls)
	}
}

// Ten messages at once to sessions niwa doesn't list set off one listing
// between them, and each is answered 404 with niwa never given it.
func TestMissesShareOneListing(t *testing.T) {
	src := &stagedSource{started: make(chan int, 20), gates: map[int]chan struct{}{2: make(chan struct{})}}
	m := &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
	srv := testServer(nil, src, &conversations{}, m)
	joined := make(chan struct{}, 20)
	checkTaskList(t, <-serve(context.Background(), srv.Handler(), "/api/tasks"))
	srv.watch.Joined = func() { joined <- struct{}{} }
	got := make(chan *httptest.ResponseRecorder, 10)
	for range 10 {
		go func() {
			got <- send(t, srv.Handler(), "POST", "/api/tasks/nope/messages", `{"text":"go on","mode":"now"}`, acting)
		}()
	}
	for range 9 {
		<-joined
	}
	close(src.gates[2])
	for range 10 {
		if rec := <-got; rec.Code != 404 || strings.TrimSpace(rec.Body.String()) != "no session with that id is listed" {
			t.Errorf("a message to no session got %d: %s", rec.Code, rec.Body)
		}
	}
	if n := src.count(); n != 2 || len(m.calls) != 0 {
		t.Errorf("niwa listed %d times and was given %q, want 2 and nothing", n, m.calls)
	}
}

// With no page open, a held message whose session niwa doesn't list has the
// sessions listed once, not on each of the loop's looks.
func TestAHeldMessageForAMissingSessionListsOnce(t *testing.T) {
	src := &source{}
	srv := testServer(nil, src, &conversations{}, nil)
	st, err := held.Load(openData(t), func() ([]string, error) { return []string{"/ws"}, nil })
	if err != nil {
		t.Fatal(err)
	}
	srv.SetHeld(st)
	if _, err := st.Hold(held.Task{ID: "d9", SessionID: "s9", Target: "s9", Workspace: "/ws", Name: "gone"}, "plover"); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	watching := make(chan struct{})
	go func() {
		defer close(watching)
		srv.Watch(ctx)
	}()
	for until := time.Now().Add(6 * time.Second); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
		if found, ok := srv.Tasks(ctx); !ok || len(found) != 1 {
			t.Fatalf("the loop got %+v, %v, want the one session", found, ok)
		}
	}
	stop()
	<-watching
	if n, _, _ := src.stats(); n != 2 {
		t.Errorf("niwa listed %d times, want the first and one for the message", n)
	}
}

// Once niwa started a session or took a message, sent from the page or held
// and delivered later, the next lookup lists sessions again, but a permission
// request, the page's recent=1 read after it and a needs read go on with the
// list from before: no session was removed, and a request raised just after
// has to be held and marked without waiting for a listing. The listing
// the lookup starts is held here, so anything that waited on it would hang.
func TestAfterAStartOrAMessageOnlyALookupListsAgain(t *testing.T) {
	for _, c := range []struct {
		what string
		sent func(t *testing.T, srv *Server)
	}{
		{"a message from the page", func(t *testing.T, srv *Server) {
			if rec := send(t, srv.Handler(), "POST", "/api/tasks/d1/messages", `{"text":"go on","mode":"now"}`, acting); rec.Code != 200 {
				t.Fatalf("message got %d: %s", rec.Code, rec.Body)
			}
		}},
		{"a held message", func(_ *testing.T, srv *Server) { srv.NoteSent() }},
		{"a start", func(t *testing.T, srv *Server) {
			srv.SetStarting(Starting{Niwa: &starter{
				workspaces: []niwarun.Workspace{{Name: "w", Root: "/w"}},
				answer:     niwarun.Answer{Outcome: niwarun.Started, ID: "d2"},
			}, Version: niwarun.VersionReady})
			if res := decodeStart(t, postStart(t, srv, `{"workspace":"/w","run_as":"plain","text":"fix it"}`)); res.Result != "started" {
				t.Fatalf("start got %+v", res)
			}
		}},
	} {
		t.Run(c.what, func(t *testing.T) {
			src := &stagedSource{started: make(chan int, 10), gates: map[int]chan struct{}{2: make(chan struct{})}}
			srv := testServer(nil, src, &conversations{}, &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}})
			at := time.Unix(1000, 0)
			srv.now = func() time.Time { return at }
			checkTaskList(t, <-serve(context.Background(), srv.Handler(), "/api/tasks"))
			at = at.Add(RecentList)
			c.sent(t, srv)
			<-src.started

			fromOldList := func(when string) {
				t.Helper()
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if id, ok := srv.TaskForSession(ctx, "s1"); !ok || id != "d1" {
					t.Errorf("%s, the permission hook's lookup got %q %v, want d1 from the last list", when, id, ok)
				}
				if res := srv.recentRead(ctx); len(res.Result.Sessions) != 1 {
					t.Errorf("%s, a needs read's list holds %d sessions, want 1", when, len(res.Result.Sessions))
				}
				select {
				case rec := <-serve(ctx, srv.Handler(), "/api/tasks?recent=1"):
					checkTaskList(t, rec)
				case <-ctx.Done():
					t.Errorf("%s, recent=1 waited for a new listing", when)
				}
			}
			fromOldList("right after it")
			if n := src.count(); n != 1 {
				t.Fatalf("niwa listed %d times, want only the one up to then", n)
			}

			looked := make(chan struct{})
			go func() {
				srv.lookupRead(context.Background())
				close(looked)
			}()
			if n := <-src.started; n != 2 {
				t.Fatalf("the lookup started read %d, want 2", n)
			}
			fromOldList("with the lookup's listing still running")
			close(src.gates[2])
			<-looked
			srv.lookupRead(context.Background())
			if n := src.count(); n != 2 {
				t.Fatalf("niwa listed %d times, want none more once a listing after it answered", n)
			}
		})
	}
}
