package api

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// These tests hold what a request for a session gets when the listing it would
// be in, or a workspace it may be in, wasn't read: 503 with a reason of its own,
// which the page tells from 404, the answer for a session a whole listing was
// read without.

// unreadAct is a request that does something to session d-b.
type unreadAct struct{ name, path, body string }

var unreadActs = []unreadAct{
	{"a message", "/api/tasks/d-b/messages", `{"text":"go on","mode":"now"}`},
	{"an interrupting message", "/api/tasks/d-b/messages", `{"text":"go on","mode":"interrupt"}`},
	{"a declining message", "/api/tasks/d-b/messages", `{"text":"go on","mode":"decline"}`},
	{"a message to hold", "/api/tasks/d-b/messages", `{"text":"go on","mode":"hold"}`},
	{"a removal", "/api/tasks/d-b/remove", `{}`},
	{"an answer to a permission request", "/api/tasks/d-b/requests/r1", allowIt},
	{"an answer to a question", "/api/tasks/d-b/requests/r1", `{"answer":"choose","picks":[{"question":0,"options":[0]}]}`},
}

// unreadStage is a server with everything an act could reach.
type unreadStage struct {
	n      *overlapNiwa
	srv    *Server
	sends  *overlapSends
	store  *held.Store
	holder *fakeHosted
}

func newUnreadStage(t *testing.T, sessions ...string) *unreadStage {
	t.Helper()
	s := &unreadStage{n: newOverlapNiwa(sessions...), holder: &fakeHosted{open: map[string]bool{"d-b": true}}}
	s.srv, s.sends = overlapServer(s.n)
	st, err := held.Load(openData(t), func() ([]string, error) { return []string{overlapRoot}, nil })
	if err != nil {
		t.Fatal(err)
	}
	s.store = st
	s.srv.SetHeld(st)
	s.srv.SetRequests(niwaHeld{s.holder})
	return s
}

// done lists what reached niwa, the held messages and what holds the requests,
// for any session.
func (s *unreadStage) done() []string {
	s.sends.mu.Lock()
	defer s.sends.mu.Unlock()
	var done []string
	for _, to := range s.sends.to {
		done = append(done, "sent to "+to)
	}
	if s.n.count(removalRun) != 0 {
		done = append(done, "removal")
	}
	for id := range s.store.All() {
		done = append(done, "held for "+id)
	}
	for _, id := range s.holder.applied {
		done = append(done, "answered "+id)
	}
	return done
}

// untouched fails the test when an act reached anything.
func (s *unreadStage) untouched(t *testing.T) {
	t.Helper()
	if done := s.done(); len(done) != 0 {
		t.Errorf("bunki did %q, want nothing", done)
	}
}

func wantUnread(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != 503 || got != `{"reason":"sessions-unreadable"}` {
		t.Errorf("got %d %s, want 503 with the reason sessions-unreadable", rec.Code, got)
	}
}

func wantNoSuchSession(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != 404 || got != noSuchSession {
		t.Errorf("got %d %s, want 404 %s", rec.Code, got, noSuchSession)
	}
}

// After a listing that failed, an act on a session bunki doesn't know gets 503
// and has done nothing, a message neither sent nor held. Once a listing is read
// it goes ahead, or gets 404 when the session isn't in it.
func TestAnActAfterAFailedListing(t *testing.T) {
	for _, act := range unreadActs {
		t.Run(act.name, func(t *testing.T) {
			for _, there := range []bool{true, false} {
				s := newUnreadStage(t, "a")
				if there {
					s.n.add("b")
				}
				post := func() *httptest.ResponseRecorder {
					return send(t, s.srv.Handler(), "POST", act.path, act.body, acting)
				}
				s.n.breakReads(true)
				wantUnread(t, post())
				s.untouched(t)

				s.n.breakReads(false)
				rec := post()
				if there {
					if done := s.done(); rec.Code != 200 || len(done) == 0 {
						t.Errorf("once niwa listed the session, got %d %s and bunki did %q, want 200 and the act done", rec.Code, rec.Body, done)
					}
					continue
				}
				wantNoSuchSession(t, rec)
				s.untouched(t)
			}
		})
	}
}

// unreadStates are the states of a workspace niwa names but can't read.
var unreadStates = []string{tasks.WorkspaceRootUnreadable, tasks.WorkspaceMidRefresh, tasks.WorkspaceSessionsUnreadable}

// While niwa can't read a workspace, an act on a session bunki doesn't know gets
// 503 too and has done nothing, whether an earlier listing read the workspace
// or this is the first. Another workspace that reads fine changes nothing. Once
// every workspace is read it gets 404.
func TestAnActWithAWorkspaceUnread(t *testing.T) {
	for _, state := range unreadStates {
		for _, act := range unreadActs {
			t.Run(state+", "+act.name, func(t *testing.T) {
				for _, first := range []bool{true, false} {
					s := newUnreadStage(t, "a")
					s.n.setBeside(tasks.WorkspaceOK)
					post := func() *httptest.ResponseRecorder {
						return send(t, s.srv.Handler(), "POST", act.path, act.body, acting)
					}
					if !first {
						wantNoSuchSession(t, post())
					}
					s.n.setState(state)
					wantUnread(t, post())
					s.n.setState("")
					wantNoSuchSession(t, post())
					s.untouched(t)
				}
			})
		}
	}
}

// A conversation read gets the 503 as well, for a session that was listed and
// for one that never was.
func TestAConversationReadWithAWorkspaceUnread(t *testing.T) {
	for _, state := range unreadStates {
		for _, first := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, first listing %v", state, first), func(t *testing.T) {
				s := newUnreadStage(t, "a")
				read := func(id string) *httptest.ResponseRecorder {
					return get(t, s.srv.Handler(), "GET", "/api/tasks/"+id+"/conversation", nil)
				}
				if !first {
					if rec := read("d-a"); rec.Code != 200 {
						t.Fatalf("with the workspace read, got %d %s, want 200", rec.Code, rec.Body)
					}
					wantNoSuchSession(t, read("d-b"))
				}
				s.n.setState(state)
				<-serve(context.Background(), s.srv.Handler(), "/api/tasks")
				wantUnread(t, read("d-a"))
				wantUnread(t, read("d-b"))
				s.n.setState("")
				<-serve(context.Background(), s.srv.Handler(), "/api/tasks")
				if rec := read("d-a"); rec.Code != 200 {
					t.Errorf("once the workspace was read again, got %d %s, want 200", rec.Code, rec.Body)
				}
				wantNoSuchSession(t, read("d-b"))
			})
		}
	}
}

// A session that was removed gets 404 while another workspace can't be read, and
// 503 while its own can't. One bunki never listed gets 503 for either.
func TestARemovedSessionGoesByItsOwnWorkspace(t *testing.T) {
	for _, state := range unreadStates {
		t.Run(state, func(t *testing.T) {
			s := newUnreadStage(t, "a", "b")
			h := s.srv.Handler()
			list := func() { <-serve(context.Background(), h, "/api/tasks") }
			list()
			if rec := send(t, h, "POST", "/api/tasks/d-b/remove", `{}`, acting); rec.Code != 200 {
				t.Fatalf("the removal got %d %s", rec.Code, rec.Body)
			}
			ask := func(id string, want func(*testing.T, *httptest.ResponseRecorder)) {
				t.Helper()
				want(t, get(t, h, "GET", "/api/tasks/"+id+"/conversation", nil))
				want(t, send(t, h, "POST", "/api/tasks/"+id+"/messages", `{"text":"go on","mode":"now"}`, acting))
			}
			s.n.setBeside(state)
			for range 2 {
				list()
				ask("d-b", wantNoSuchSession)
				ask("d-never", wantUnread)
			}
			s.n.setBeside(tasks.WorkspaceOK)
			s.n.setState(state)
			list()
			ask("d-b", wantUnread)
			s.n.setState("")
			list()
			ask("d-b", wantNoSuchSession)
		})
	}
}

// otherUnread is a niwa that read one workspace and couldn't read another.
type otherUnread struct{ one, two string }

func (o otherUnread) Sessions(context.Context, tasks.Roots) tasks.SourceResult {
	return tasks.SourceResult{Mode: tasks.ModeListing, Workspaces: []tasks.Workspace{
		{Root: o.one, State: tasks.WorkspaceOK}, {Root: o.two, State: tasks.WorkspaceMidRefresh},
	}}
}

// A workspace bunki-core isn't held to doesn't turn an unknown id into a 503:
// bunki would never list its sessions.
func TestAWorkspaceOutsideTheScopeUnread(t *testing.T) {
	one, two := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(one, ".niwa"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		roots []string
		want  func(*testing.T, *httptest.ResponseRecorder)
	}{{[]string{one}, wantNoSuchSession}, {nil, wantUnread}} {
		h := testServer(c.roots, otherUnread{one, two}, &conversations{}, nil).Handler()
		c.want(t, get(t, h, "GET", "/api/tasks/d-b/conversation", nil))
		c.want(t, send(t, h, "POST", "/api/tasks/d-b/messages", `{"text":"go on","mode":"now"}`, acting))
	}
}

// The same for a listing bunki gave up on because niwa took too long.
func TestAnActAfterAListingThatTookTooLong(t *testing.T) {
	for _, act := range unreadActs {
		t.Run(act.name, func(t *testing.T) {
			s := newUnreadStage(t, "a", "b")
			release := s.n.holdNext(listRead)
			defer release()
			var mu sync.Mutex
			at := time.Unix(1000, 0)
			s.srv.now = func() time.Time {
				mu.Lock()
				defer mu.Unlock()
				return at
			}
			joined := make(chan struct{}, 10)
			s.srv.watch.Joined = func() { joined <- struct{}{} }
			ctx, stop := context.WithCancel(context.Background())
			watching := make(chan struct{})
			go func() {
				defer close(watching)
				s.srv.Watch(ctx)
			}()
			defer func() {
				stop()
				<-watching
			}()
			<-s.n.entered
			got := make(chan *httptest.ResponseRecorder, 1)
			go func() { got <- send(t, s.srv.Handler(), "POST", act.path, act.body, acting) }()
			select {
			case <-joined:
			case <-time.After(20 * time.Second):
				t.Fatal("the act didn't wait for the listing under way")
			}
			// The clock goes on in steps too small to pass for a machine that
			// slept, until bunki gives the listing up.
			step := time.NewTicker(100 * time.Millisecond)
			defer step.Stop()
			late := time.After(20 * time.Second)
			for {
				select {
				case rec := <-got:
					wantUnread(t, rec)
					s.untouched(t)
					return
				case <-step.C:
					mu.Lock()
					at = at.Add(time.Second)
					mu.Unlock()
				case <-late:
					t.Fatal("no answer in 20 seconds")
				}
			}
		})
	}
}

// An act whose request ends before a listing has answered gets the 503 too, not
// the empty 200 a handler that writes nothing gives: when bunki-core is
// stopping, the page is still there to read it.
func TestAnActThatEndsBeforeTheListing(t *testing.T) {
	for _, act := range unreadActs {
		t.Run(act.name, func(t *testing.T) {
			s := newUnreadStage(t, "a", "b")
			release := s.n.holdNext(listRead)
			defer release()
			ctx, end := context.WithCancel(context.Background())
			req := httptest.NewRequestWithContext(ctx, "POST", "http://"+addr+act.path, strings.NewReader(act.body))
			req.Header.Set(guard.CredentialHeader, cred)
			for k, v := range acting {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			answered := make(chan struct{})
			go func() {
				defer close(answered)
				s.srv.Handler().ServeHTTP(rec, req)
			}()
			<-s.n.entered
			end()
			<-answered
			wantUnread(t, rec)
			s.untouched(t)
		})
	}
}

// A message waits for a listing that will fail. A session starts meanwhile, a
// newer listing has it, and only then does the older one end. The message goes
// by the newer one. The stage has a request open for that session, which would hold
// the message, so it's let go of first.
func TestAnOlderFailedListingDoesntTurnAnActAway(t *testing.T) {
	s := newUnreadStage(t, "a")
	delete(s.holder.open, "d-b")
	s.n.breakReads(true)
	release := s.n.holdNext(listRead)
	defer release()
	got := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		got <- send(t, s.srv.Handler(), "POST", "/api/tasks/d-b/messages", `{"text":"go on","mode":"now"}`, acting)
	}()
	<-s.n.entered
	s.n.breakReads(false)
	s.n.add("b")
	s.srv.watch.Started()
	if rec := <-serve(context.Background(), s.srv.Handler(), "/api/tasks"); !strings.Contains(rec.Body.String(), "d-b") {
		t.Fatalf("the newer listing answered %s, want d-b in it", rec.Body)
	}
	release()
	if rec := <-got; rec.Code != 200 || !s.sends.sent("b") {
		t.Errorf("the message got %d %s, and reached niwa: %v, want it sent", rec.Code, rec.Body, s.sends.sent("b"))
	}
}

// A conversation read gets the 503 as well, so the page keeps what it shows
// instead of saying the session is no longer listed, and the next read after a
// listing that worked gets the conversation.
func TestAConversationReadAfterAFailedListing(t *testing.T) {
	s := newUnreadStage(t, "a")
	read := func(id string) *httptest.ResponseRecorder {
		return get(t, s.srv.Handler(), "GET", "/api/tasks/"+id+"/conversation", nil)
	}
	if rec := read("d-a"); rec.Code != 200 {
		t.Fatalf("before the failure, got %d %s, want 200", rec.Code, rec.Body)
	}
	s.n.breakReads(true)
	<-serve(context.Background(), s.srv.Handler(), "/api/tasks")
	wantUnread(t, read("d-a"))
	s.n.breakReads(false)
	if rec := read("d-a"); rec.Code != 200 {
		t.Errorf("after a listing that worked, got %d %s, want 200", rec.Code, rec.Body)
	}
	wantNoSuchSession(t, read("d-b"))
}
