package api

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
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

// Once niwa started a session or took a message, sent from the page or held
// and delivered later, the next lookup lists sessions again, but a permission
// request, the page's recent=1 read after it and a needs read go on with the
// list from before: no session was removed, and a request raised just after
// has to be held and marked without waiting for a listing. The listing
// the lookup starts is held here, so anything that waited on it would hang.
func TestAfterAStartOrAMessageOnlyALookupListsAgain(t *testing.T) {
	for _, c := range []struct {
		what string
		// before is how many listings have run once niwa has answered: a
		// message from the page looks its session up in a new one.
		before int
		sent   func(t *testing.T, srv *Server)
	}{
		{"a message from the page", 2, func(t *testing.T, srv *Server) {
			if rec := send(t, srv.Handler(), "POST", "/api/tasks/d1/messages", `{"text":"go on","mode":"now"}`, acting); rec.Code != 200 {
				t.Fatalf("message got %d: %s", rec.Code, rec.Body)
			}
		}},
		{"a held message", 1, func(_ *testing.T, srv *Server) { srv.NoteSent() }},
		{"a start", 1, func(t *testing.T, srv *Server) {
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
			src := &stagedSource{started: make(chan int, 10), gates: map[int]chan struct{}{c.before + 1: make(chan struct{})}}
			srv := testServer(nil, src, &conversations{}, &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}})
			at := time.Unix(1000, 0)
			srv.now = func() time.Time { return at }
			checkTaskList(t, <-serve(context.Background(), srv.Handler(), "/api/tasks"))
			at = at.Add(RecentList)
			c.sent(t, srv)
			for range c.before {
				<-src.started
			}

			fromOldList := func(when string) {
				t.Helper()
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if id, ok := srv.TaskForSession(ctx, "s1"); !ok || id != "d1" {
					t.Errorf("%s, the permission hook's lookup got %q %v, want d1 from the last list", when, id, ok)
				}
				if res := srv.recentRead(ctx); len(res.result.Sessions) != 1 {
					t.Errorf("%s, a needs read's list holds %d sessions, want 1", when, len(res.result.Sessions))
				}
				select {
				case rec := <-serve(ctx, srv.Handler(), "/api/tasks?recent=1"):
					checkTaskList(t, rec)
				case <-ctx.Done():
					t.Errorf("%s, recent=1 waited for a new listing", when)
				}
			}
			fromOldList("right after it")
			if n := src.count(); n != c.before {
				t.Fatalf("niwa listed %d times, want only the %d up to then", n, c.before)
			}

			looked := make(chan struct{})
			go func() {
				srv.lookupRead(context.Background())
				close(looked)
			}()
			if n := <-src.started; n != c.before+1 {
				t.Fatalf("the lookup started read %d, want %d", n, c.before+1)
			}
			fromOldList("with the lookup's listing still running")
			close(src.gates[c.before+1])
			<-looked
			srv.lookupRead(context.Background())
			if n := src.count(); n != c.before+1 {
				t.Fatalf("niwa listed %d times, want none more once a listing after it answered", n)
			}
		})
	}
}
