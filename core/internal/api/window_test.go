package api

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/core/internal/watch"
)

// The watch loop and the conversation route share the two places there are for
// a conversation read: while the loop has both, the route says it's busy.
func TestTheRouteSharesTheLoopsSlots(t *testing.T) {
	conv := &conversations{hold: make(chan struct{}), started: make(chan struct{}, 10)}
	w := newWatched(t, func(w *watched) { w.srv.conversations = conv })
	w.srv.watch.SetFeed("f", store.Interest{Windows: []store.Window{{Open: "d1"}, {Open: "d2"}}})
	<-conv.started
	<-conv.started
	code := make(chan int, 1)
	go func() { code <- get(t, w.h, "GET", "/api/tasks/d1/conversation", nil).Code }()
	select {
	case got := <-code:
		if got != 503 {
			t.Errorf("with two reads under way, the route answers %d, want 503", got)
		}
	case <-conv.started:
		t.Error("with two reads under way, the route began a third")
	}
	close(conv.hold)
	w.until("both conversations", func() bool {
		_, one := w.srv.store.Get(store.TalkKey("d1"))
		_, two := w.srv.store.Get(store.TalkKey("d2"))
		return one && two
	})
	w.until("the route's turn", func() bool { return get(t, w.h, "GET", "/api/tasks/d1/conversation", nil).Code == 200 })
	if n := w.table.views.Load(); n != 0 {
		t.Errorf("the loop said %d times that a conversation is on screen", n)
	}
}

// A session's last message is in its entry when its turn ended, and not when
// the turn ended without one.
func TestTheClosingMessageIsInTheEntry(t *testing.T) {
	w := newWatched(t, func(w *watched) {
		w.srv.conversations = transcript.Source{Home: w.home}
	})
	w.srv.watch.SetFeed("f", store.Interest{Windows: []store.Window{{Workspace: "/ws"}}})
	const (
		prompt = `{"type":"user","uuid":"p","sessionId":"s1","origin":{"kind":"human"},"message":{"content":"Tidy up."}}` + "\n"
		reply  = `{"type":"assistant","uuid":"m","sessionId":"s1","message":{"content":[{"type":"text","text":"All tidy."}]}}` + "\n"
		call   = `{"type":"assistant","uuid":"c","sessionId":"s1","message":{"content":[{"type":"tool_use","id":"t","name":"Read","input":{}}]}}` + "\n"
		end    = `{"type":"system","subtype":"turn_duration","uuid":"e","sessionId":"s1"}` + "\n"
	)
	path := transcript.RecordPath(w.home, "/ws/d1", "s1")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	writes := func(text string) {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writes(prompt + call + reply + end)
	w.says("s1", `"status":"idle"`)
	w.until("the closing message", func() bool { c := w.entry("d1").Closing; return c != nil && c.Text == "All tidy." })
	w.says("s1", `"status":"busy"`)
	w.until("the next turn", func() bool { return w.entry("d1").Mark == pagedata.MarkWorking })
	writes(prompt + call + reply + end + prompt + call)
	if got := w.srv.readClosing(sessionTask(t, w, "d1")); got.Closing != nil || got.Ended {
		t.Errorf("a turn that ends with a call gives %+v", got)
	}
}

func sessionTask(t *testing.T, w *watched, id string) tasks.Task {
	t.Helper()
	task, found := w.srv.watch.Session(id)
	if found != watch.Listed {
		t.Fatalf("no session %s", id)
	}
	return task
}

// The conversation route passes the window the query names to the source,
// and refuses a query it can't read with 400 before reading anything.
func TestConversationWindowQuery(t *testing.T) {
	cases := []struct {
		query string
		want  pagedata.ConversationWindow
		bad   bool
	}{
		{query: "", want: pagedata.ConversationWindow{Limit: 40}},
		{query: "?limit=7", want: pagedata.ConversationWindow{Limit: 7}},
		{query: "?limit=500&from=0", want: pagedata.ConversationWindow{Limit: 500, Mode: pagedata.WindowFrom, At: 0}},
		{query: "?from=1234", want: pagedata.ConversationWindow{Limit: 40, Mode: pagedata.WindowFrom, At: 1234}},
		{query: "?before=99", want: pagedata.ConversationWindow{Limit: 40, Mode: pagedata.WindowBefore, At: 99}},
		{query: "?limit=0", bad: true},
		{query: "?limit=501", bad: true},
		{query: "?limit=07", bad: true},
		{query: "?limit=x", bad: true},
		{query: "?limit=1&limit=2", bad: true},
		{query: "?from=1&before=2", bad: true},
		{query: "?from=", bad: true},
		{query: "?from=-1", bad: true},
		{query: "?from=%2B1", bad: true},
		{query: "?from=01", bad: true},
		{query: "?before=1e3", bad: true},
		{query: "?before=99999999999999999999", bad: true},
		{query: "?from=1&from=2", bad: true},
	}
	for _, c := range cases {
		conv := &conversations{}
		h := testServer(nil, &source{}, conv, nil).Handler()
		rec := get(t, h, "GET", "/api/tasks/d1/conversation"+c.query, nil)
		switch {
		case c.bad && rec.Code != 400:
			t.Errorf("%q: got %d, want 400", c.query, rec.Code)
		case !c.bad && rec.Code != 200:
			t.Errorf("%q: got %d, want 200", c.query, rec.Code)
		case !c.bad && conv.window != c.want:
			t.Errorf("%q: source got %+v, want %+v", c.query, conv.window, c.want)
		}
	}
}
