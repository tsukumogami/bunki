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
