package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// A word for a session bunki doesn't know keeps no request open, nor does one
// for a session bunki runs that spells its workspace another way.
func TestAWordForAnotherSession(t *testing.T) {
	s := newHostedStage(t)
	s.says(t, "present", "d1")
	answer := s.ask(bash("make"))
	s.card(t)
	s.says(t, "left", "d1")
	for _, word := range []string{
		`{"workspace":"/ws","task":"no-such-task","state":"present","window":"other","word":1}`,
		`{"workspace":"/ws/","task":"d1","state":"present","window":"other","word":2}`,
	} {
		if rec := postPresence(t, s.srv, word); rec.Code != 404 {
			t.Fatalf("%s gave %d, want 404", word, rec.Code)
		}
	}
	if s.hosted.Owns("no-such-task") {
		t.Error("the holder took a session from a word")
	}
	s.advance(permreq.LeftWait)
	if a := answered(t, answer); a.Allow {
		t.Error("the request was allowed")
	}
}

// The page writes a session's workspace as the list it was served does. When that
// changes with a request open, the holder has heard so before the page can say a
// word with it, from the list and from the watch loop alike.
func TestAWordAsTheListWritesTheWorkspace(t *testing.T) {
	for _, c := range []struct {
		name string
		read func(*hostedStage)
	}{
		{"the list", func(s *hostedStage) {
			if rec := get(t, s.h, "GET", "/api/tasks", nil); !strings.Contains(rec.Body.String(), `"/disk/ws"`) {
				t.Fatalf("the list is %d %s", rec.Code, rec.Body.String())
			}
		}},
		{"the watch loop", func(s *hostedStage) {
			ts, _ := tasks.Shape(s.list.Sessions(context.Background(), tasks.Roots{}), tasks.Roots{})
			s.srv.own(ts, make([]marks.Mark, len(ts)))
		}},
	} {
		s := newHostedStage(t)
		s.says(t, "present", "d1")
		answer := s.ask(bash("make"))
		card := s.card(t)
		s.list.mu.Lock()
		for i := range s.list.sessions {
			s.list.sessions[i].WorkspaceRoot = "/disk/ws"
		}
		s.list.mu.Unlock()
		c.read(s)
		post := func(workspace, state string) {
			t.Helper()
			if rec := postPresence(t, s.srv, s.next(workspace, "d1", state)); rec.Code != 200 && rec.Code != 204 && state != presenceLeft {
				t.Fatalf("%s, %s in %s: %d %s", c.name, state, workspace, rec.Code, rec.Body.String())
			}
		}
		post("/ws", "left")
		post("/disk/ws", "open")
		s.advance(permreq.LeftWait)
		if got := s.hosted.Card("d1"); got == nil || got.ID != card.ID {
			t.Fatalf("%s: the card is %+v, want the request still open", c.name, got)
		}
		s.answer(t, "d1", card.ID, `{"answer":"deny"}`, 200, `{"applied":true}`)
		answered(t, answer)
	}
}

// A present that arrives after the left that followed it opens nothing, nor
// does such an open.
func TestAWordOvertakenByALeft(t *testing.T) {
	s := newHostedStage(t)
	s.says(t, "present", "d1")
	answer := s.ask(bash("make"))
	s.card(t)
	late, older := s.next("/ws", "d1", "present"), s.next("/ws", "d1", "open")
	s.says(t, "left", "d1")
	if rec := postPresence(t, s.srv, late); rec.Code != 200 {
		t.Fatalf("the late present gave %d", rec.Code)
	}
	if rec := postPresence(t, s.srv, older); rec.Code != 204 {
		t.Fatalf("the late open gave %d", rec.Code)
	}
	s.advance(permreq.LeftWait)
	if a := answered(t, answer); a.Allow {
		t.Error("the request was allowed")
	}
	if ls := lines(s.read(t, "d1")); len(ls) != 1 || ls[0].Reason != pagedata.RefusedLeft {
		t.Errorf("the lines are %+v", ls)
	}
}

// While niwa's listing hangs, a word for a session it hasn't listed yet waits,
// but the holder has it already: the request shows, and the left after it counts
// however late the present is answered.
func TestHostedHearsPresenceWhileNiwaIsSlow(t *testing.T) {
	src := &stagedSource{started: make(chan int, 10), gates: map[int]chan struct{}{2: make(chan struct{}), 3: make(chan struct{})}}
	srv := testServer(nil, src, &conversations{}, nil)
	srv.SetStarting(Starting{Niwa: &starter{}, Version: niwarun.VersionReady})
	srv.SetPresence(&presenceTable{answer: "none"})
	h := permreq.NewHosted(nil)
	h.Restore("d9", "/ws", nil)
	srv.SetHosted(h)
	checkTaskList(t, <-serve(context.Background(), srv.Handler(), "/api/tasks"))
	<-src.started

	ended := make(chan child.Answer, 1)
	ctx, end := context.WithCancel(context.Background())
	defer end()
	go func() {
		a := h.Answerer("d9", nil)(ctx, bash("ls"))
		a.Handed(true)
		ended <- a
	}()
	post := func(body string) <-chan *httptest.ResponseRecorder {
		rec := make(chan *httptest.ResponseRecorder, 1)
		go func() { rec <- send(t, srv.Handler(), "POST", "/api/presence", body, acting) }()
		return rec
	}
	shown := func(want bool) {
		t.Helper()
		for stop := time.Now().Add(20 * time.Second); (h.Card("d9") != nil) != want; time.Sleep(time.Millisecond) {
			if time.Now().After(stop) {
				t.Fatalf("the request showing is never %t", want)
			}
		}
	}
	present := post(`{"workspace":"/ws","task":"d9","state":"present","window":"w","word":1}`)
	shown(true)
	left := post(`{"workspace":"/ws","task":"d9","state":"left","window":"w","word":2}`)
	select {
	case rec := <-present:
		t.Fatalf("the present was answered %d while niwa hung", rec.Code)
	case <-time.After(50 * time.Millisecond):
	}
	close(src.gates[2])
	close(src.gates[3])
	for _, rec := range []<-chan *httptest.ResponseRecorder{present, left} {
		if got := <-rec; got.Code != 404 {
			t.Errorf("a word for a session niwa doesn't list got %d", got.Code)
		}
	}
	// The first request goes, so that a second can show whether the left counted.
	h.Refuse("d9", permreq.WhyInterrupted, false)
	<-ended
	go func() { h.Answerer("d9", nil)(ctx, bash("ls")) }()
	time.Sleep(20 * time.Millisecond)
	if h.Card("d9") != nil {
		t.Error("the conversation is open after its left")
	}
}

// open tells the holder that a window still has its conversation open, and
// nobody else: neither the presence table nor niwa hears of it. It's answered
// the same whatever it names, unless it isn't in shape.
func TestOpenReachesTheHolderAlone(t *testing.T) {
	s := newHostedStage(t)
	table, niwa := &presenceTable{answer: "held"}, &starter{}
	s.srv.SetPresence(table)
	s.srv.SetStarting(Starting{Niwa: niwa, Version: niwarun.VersionReady})
	answer := s.ask(bash("ls"))
	for _, word := range []string{
		`{"workspace":"/nowhere","task":"d1","state":"open","window":"w","word":9}`,
		`{"workspace":"/ws","task":"d2","state":"open","window":"w","word":9}`,
		`{"workspace":"/ws","task":"no-such-task","state":"open","window":"w","word":9}`,
	} {
		if rec := postPresence(t, s.srv, word); rec.Code != 204 || rec.Body.Len() != 0 {
			t.Errorf("%s: %d %s, want an empty 204", word, rec.Code, rec.Body.String())
		}
	}
	if s.hosted.Card("d1") != nil {
		t.Error("an open that names something else opened d1's conversation")
	}
	if rec := postPresence(t, s.srv, s.next("/ws", "d1", "open")); rec.Code != 204 {
		t.Errorf("an open for d1: %d, want 204", rec.Code)
	}
	for stop := time.Now().Add(20 * time.Second); s.hosted.Card("d1") == nil; time.Sleep(time.Millisecond) {
		if time.Now().After(stop) {
			t.Fatal("the open didn't open d1's conversation")
		}
	}
	for _, word := range []string{
		`{"workspace":"ws","task":"d1","state":"open","window":"w","word":10}`,
		`{"workspace":"/ws","task":null,"state":"open","window":"w","word":10}`,
		`{"workspace":"/ws","task":"","state":"open","window":"w","word":10}`,
		`{"workspace":"/ws","task":"d1","state":"open","word":10}`,
		`{"workspace":"/ws","task":"d1","state":"open","window":"w"}`,
		`{"workspace":"/ws","task":"d1","state":"open","window":"w","word":-1}`,
		`{"workspace":"/ws","task":"d1","state":"open","window":"w","word":"10"}`,
		`{"workspace":"/ws","task":"d1","state":"open","window":"0123456789012345678901234567890123456789012345678901234567890123x","word":10}`,
	} {
		if rec := postPresence(t, s.srv, word); rec.Code != 400 {
			t.Errorf("%s: %d, want 400", word, rec.Code)
		}
	}
	if got := table.recorded(); len(got) != 0 || niwa.listings != 0 || s.list.count() != 0 {
		t.Errorf("the table heard %q, and niwa listed workspaces %d times and sessions %d times", got, niwa.listings, s.list.count())
	}
	s.hosted.Refuse("d1", permreq.WhyStopped, true)
	answered(t, answer)
}

// The person goes from d9, which niwa hasn't listed yet, to d1. niwa hangs, so
// d9's left isn't answered, and the page's present for d1 waits for that. The
// open it says at once keeps d1's request answerable meanwhile.
func TestASwitchWhileNiwaHangs(t *testing.T) {
	s := newHostedStage(t)
	src := &stagedSource{started: make(chan int, 10), gates: map[int]chan struct{}{2: make(chan struct{})}}
	srv := testServer(nil, src, &conversations{}, nil)
	srv.SetStarting(Starting{Niwa: &starter{}, Version: niwarun.VersionReady})
	srv.SetPresence(&presenceTable{answer: "none"})
	srv.SetHosted(s.hosted)
	s.hosted.Restore("d9", "/ws", nil)
	checkTaskList(t, <-serve(context.Background(), srv.Handler(), "/api/tasks"))
	<-src.started

	open := func(task string) {
		t.Helper()
		rec := make(chan *httptest.ResponseRecorder, 1)
		word := s.next("/ws", task, "open")
		go func() { rec <- send(t, srv.Handler(), "POST", "/api/presence", word, acting) }()
		select {
		case got := <-rec:
			if got.Code != 204 {
				t.Fatalf("the open for %s gave %d", task, got.Code)
			}
		case <-time.After(20 * time.Second):
			close(src.gates[2])
			t.Fatalf("the open for %s waits for niwa", task)
		}
	}
	open("d9")
	left := make(chan *httptest.ResponseRecorder, 1)
	word := s.next("/ws", "d9", "left")
	go func() { left <- send(t, srv.Handler(), "POST", "/api/presence", word, acting) }()
	<-src.started
	open("d1")
	answer := s.ask(bash("ls"))
	for stop := time.Now().Add(20 * time.Second); s.hosted.Card("d1") == nil; time.Sleep(time.Millisecond) {
		if time.Now().After(stop) {
			t.Fatal("the request never shows")
		}
	}
	s.advance(10 * permreq.NotOpenWait)
	select {
	case rec := <-left:
		t.Fatalf("the left was answered %d while niwa hung", rec.Code)
	default:
	}
	card := s.hosted.Card("d1")
	if card == nil {
		t.Fatal("the request is gone")
	}
	if got := s.hosted.ApplyAnswer(t.Context(), "d1", card.ID, true, ""); got != "" {
		t.Errorf("the click gave %q", got)
	}
	if a := answered(t, answer); !a.Allow {
		t.Error("the request was refused")
	}
	close(src.gates[2])
	<-left
}

// A present that waited for a left has a lower number than the open that went
// ahead of it. The holder ignores it, and the presence table still gets it.
func TestAPresentAfterItsOpen(t *testing.T) {
	s := newHostedStage(t)
	table := &presenceTable{answer: "held"}
	s.srv.SetPresence(table)
	s.srv.Tasks(context.Background())
	present, ahead := s.next("/ws", "d1", "present"), s.next("/ws", "d1", "open")
	for _, w := range []struct {
		word string
		code int
	}{{ahead, 204}, {present, 200}} {
		if rec := postPresence(t, s.srv, w.word); rec.Code != w.code {
			t.Fatalf("%s gave %d, want %d", w.word, rec.Code, w.code)
		}
	}
	if got := table.recorded(); len(got) != 1 || got[0] != "/ws|d1|present" {
		t.Errorf("the table heard %q, want the present", got)
	}
}

// Two windows have d1 open. One leaving doesn't close it.
func TestTwoWindowsAtTheRoute(t *testing.T) {
	s := newHostedStage(t)
	s.says(t, "present", "d1")
	other := `{"workspace":"/ws","task":"d1","state":"open","window":"other","word":1}`
	if rec := postPresence(t, s.srv, other); rec.Code != 204 {
		t.Fatalf("the other window's open gave %d", rec.Code)
	}
	answer := s.ask(bash("ls"))
	s.card(t)
	s.says(t, "left", "d1")
	s.advance(permreq.LeftWait)
	card := s.hosted.Card("d1")
	if card == nil {
		t.Fatal("the request is gone while a window has the conversation open")
	}
	if got := s.hosted.ApplyAnswer(t.Context(), "d1", card.ID, true, ""); got != "" {
		t.Errorf("the click gave %q", got)
	}
	if a := answered(t, answer); !a.Allow {
		t.Error("the request was refused")
	}
}
