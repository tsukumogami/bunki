package api

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/hookclient"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/core/internal/watch"
)

// watched is a server whose watch loop runs, with a real marker, held store and
// request table. niwa lists sessions s1 and s2 as d1 and d2.
type watched struct {
	t     *testing.T
	srv   *Server
	h     http.Handler
	list  *listing
	niwa  *messenger
	held  *held.Store
	table *viewCounter
	hook  string // the request table's socket
	home  string // the harness's folder

	mu    sync.Mutex
	lines []store.Line
}

// viewCounter counts the times a conversation is said to be open.
type viewCounter struct {
	*permreq.Table
	views atomic.Int32
}

func (v *viewCounter) Viewed(taskID, sessionID string) {
	v.views.Add(1)
	v.Table.Viewed(taskID, sessionID)
}

func newWatched(t *testing.T, before func(*watched)) *watched {
	t.Helper()
	w := &watched{t: t, list: &listing{}, niwa: &messenger{}, home: t.TempDir()}
	w.lists(listedAs("d1", "s1"), listedAs("d2", "s2"))
	w.says("s1", `"status":"busy"`)
	w.says("s2", `"status":"busy"`)

	dir, err := os.MkdirTemp("", "watched")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	w.hook = filepath.Join(dir, "hook.sock")
	ln, err := net.Listen("unix", w.hook)
	if err != nil {
		t.Fatal(err)
	}
	w.table = &viewCounter{Table: permreq.New(func(_ context.Context, session string) (string, bool) {
		return strings.Replace(session, "s", "d", 1), true
	}, 0)}
	if w.held, err = held.Load(openData(t), func() ([]string, error) { return []string{"/ws"}, nil }); err != nil {
		t.Fatal(err)
	}

	src := transcript.Source{Home: w.home}
	marker := marks.New(src)
	marker.SetHeld(w.table.Card)
	marker.SetObserve(marks.WhenRead(w.table.Observe))
	w.srv = testServer(nil, w.list, &conversations{}, w.niwa)
	w.srv.SetHeld(w.held)
	w.srv.SetRequests(w.table)
	w.srv.SetMarks(marker)
	w.srv.SetStatus(watch.Status{Mark: marker.MarkRecords, LastLine: src.LastTurnLine, DialogTags: src.DialogTags})
	w.srv.starting.HarnessHome = w.home
	w.h = w.srv.Handler()
	if before != nil {
		before(w)
	}

	ctx, cancel := context.WithCancel(context.Background())
	var running sync.WaitGroup
	running.Add(3)
	go func() { defer running.Done(); w.table.Serve(ctx, ln) }()
	go func() { defer running.Done(); w.srv.Watch(ctx) }()
	r := w.srv.store.Reader(store.Interest{Windows: []store.Window{{Workspace: "/ws"}}})
	go func() {
		defer running.Done()
		for {
			line, err := r.Next(ctx)
			if err != nil {
				return
			}
			w.mu.Lock()
			w.lines = append(w.lines, line)
			w.mu.Unlock()
		}
	}()
	t.Cleanup(func() { cancel(); running.Wait() })
	w.until("the first marks", func() bool { return w.entry("d1").Mark == pagedata.MarkWorking })
	return w
}

func listedAs(id, sid string) tasks.Session {
	return tasks.Session{DispatchID: id, SessionID: sid, SessionName: id, InstancePath: "/ws/" + id, WorkspaceRoot: "/ws", Agent: "claude", Exists: "yes"}
}

func (w *watched) lists(sessions ...tasks.Session) {
	w.list.mu.Lock()
	defer w.list.mu.Unlock()
	w.list.sessions = sessions
}

// says writes the harness's status record of a session.
func (w *watched) says(session, status string) {
	w.t.Helper()
	path := filepath.Join(w.home, "sessions", strings.TrimPrefix(session, "s")+".json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"sessionId":"`+session+`",`+status+`}`), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// asks has a session's hook ask for input's sake, and returns once the table
// holds the request.
func (w *watched) asks(session, tool, input string) net.Conn {
	w.t.Helper()
	conn, err := net.Dial("unix", w.hook)
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() { _ = conn.Close() })
	before := w.table.Changes()
	if _, err := conn.Write([]byte(`{"v":1,"session_id":"` + session + `","tool_name":"` + tool + `","tool_input":` + input + "}\n")); err != nil {
		w.t.Fatal(err)
	}
	w.until("the request to be held", func() bool { return w.table.Changes() != before })
	return conn
}

func (w *watched) until(what string, ok func() bool) {
	w.t.Helper()
	for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			w.t.Fatalf("waited 20 seconds for %s", what)
		}
	}
}

// entry is what the store holds for a session, empty when it has none.
func (w *watched) entry(id string) store.Session {
	v, _ := w.srv.store.Get(store.SessionKey(id))
	e, _ := v.(store.Session)
	return e
}

func (w *watched) listEntry() store.List {
	v, _ := w.srv.store.Get(store.ListKey)
	l, _ := v.(store.List)
	return l
}

// replay takes in what line changes, as a window does.
func replay(line store.Line, sent map[store.Key]store.Value) {
	if line.Whole {
		clear(sent)
	}
	for k, v := range line.Put {
		sent[k] = v
	}
	for _, k := range line.Drop {
		delete(sent, k)
	}
}

// caughtUp waits until the lines collected say of keys what the store holds.
// The store has a commit before its line is collected, so a test that waited on
// the store alone could still get the line of a commit from before.
func (w *watched) caughtUp(keys ...store.Key) {
	w.t.Helper()
	w.until("the lines to say what the store holds", func() bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		sent := map[store.Key]store.Value{}
		for _, l := range w.lines {
			replay(l, sent)
		}
		for _, k := range keys {
			if held, _ := w.srv.store.Get(k); !reflect.DeepEqual(sent[k], held) {
				return false
			}
		}
		return true
	})
}

// commits are the values the store has sent for key, up to the one it holds.
func (w *watched) commits(key store.Key) []store.Value {
	w.t.Helper()
	w.caughtUp(key)
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []store.Value
	for _, l := range w.lines {
		if v, ok := l.Put[key]; ok {
			out = append(out, v)
		}
	}
	return out
}

// sameAsTheRoutes checks that d1's entry says what the page's list and
// conversation answer.
func (w *watched) sameAsTheRoutes(when string) {
	w.t.Helper()
	var list pagedata.TaskList
	var doc pagedata.Conversation
	for path, into := range map[string]any{"/api/tasks": &list, "/api/tasks/d1/conversation": &doc} {
		if rec := get(w.t, w.h, "GET", path, nil); json.Unmarshal(rec.Body.Bytes(), into) != nil {
			w.t.Fatalf("%s: %s = %d %s", when, path, rec.Code, rec.Body)
		}
	}
	var want store.Session
	for _, e := range list.Tasks {
		if e.ID == "d1" {
			want = store.Session{
				Mark: e.Mark, Wait: e.Wait, Card: doc.Card, Question: doc.Question, Notice: doc.Notice, Held: e.Held,
				CanMessage: e.CanMessage, MessageReason: e.MessageReason, MessageSentence: e.MessageSentence,
			}
		}
	}
	for _, b := range list.HeldBeside {
		if b.ID == "d1" {
			want.HeldBeside = &b.Held
		}
	}
	e := w.entry("d1")
	got := store.Session{
		Mark: e.Mark, Wait: e.Wait, Card: e.Card, Question: e.Question, Notice: e.Notice, Held: e.Held, HeldBeside: e.HeldBeside,
		CanMessage: e.CanMessage, MessageReason: e.MessageReason, MessageSentence: e.MessageSentence,
	}
	if a, b := asJSON(w.t, got), asJSON(w.t, want); a != b {
		w.t.Errorf("%s, the store says\n%s\nand the routes\n%s", when, a, b)
	}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const (
	permissionWait = `"status":"waiting","waitingFor":"permission prompt"`
	questionWait   = `"status":"waiting","waitingFor":"input needed"`
	oneQuestion    = `{"questions":[{"question":"Which one?","header":"Pick","options":[{"label":"A"},{"label":"B"}]}]}`
)

// Everything bunki itself knows of a session is in its entry at the next look
// and goes at the next look after it ends, each in one commit, and always as
// the page's routes say it.
func TestWhatBunkiKnowsIsInTheStore(t *testing.T) {
	w := newWatched(t, nil)
	const gone = "niwa's word that it can't be messaged"
	post := func(method, path, body string) {
		t.Helper()
		if rec := send(t, w.h, method, path, body, acting); rec.Code != 200 {
			t.Fatalf("%s %s = %d %s", method, path, rec.Code, rec.Body)
		}
	}
	for _, c := range []struct {
		name       string
		begin, end func()
		there      func(store.Session) bool
	}{
		{"a permission request",
			func() { w.asks("s1", "Bash", `{"command":"ls"}`) },
			func() { post("POST", "/api/tasks/d1/requests/"+w.table.Pending("d1"), `{"answer":"deny"}`) },
			func(e store.Session) bool { return e.Card != nil && e.Mark == pagedata.MarkWaiting && e.Wait.Card }},
		{"a question",
			func() { w.table.Table.Viewed("d1", "s1"); w.asks("s1", hookclient.QuestionTool, oneQuestion) },
			func() {
				post("POST", "/api/tasks/d1/requests/"+w.table.Question("d1").ID, `{"answer":"choose","picks":[{"question":0,"options":[0]}]}`)
			},
			func(e store.Session) bool { return e.Question != nil }},
		{"a hand-off notice",
			func() { w.says("s1", permissionWait) },
			func() { w.says("s1", `"status":"busy"`) },
			func(e store.Session) bool {
				return e.Notice != nil && e.Notice.Kind == pagedata.WaitPermission && e.Mark == pagedata.MarkWaiting
			}},
		{"a held message",
			func() { post("POST", "/api/tasks/d1/messages", `{"text":"plover","mode":"hold"}`) },
			func() { post("DELETE", "/api/tasks/d1/held", "") },
			func(e store.Session) bool {
				return e.Held != nil && e.Held.ID != "" && e.Held.Text == "plover" && e.Held.State == pagedata.HeldWaiting
			}},
		{"a message handed back",
			func() {
				if _, err := w.held.HandBack(heldTask1, "egret"); err != nil {
					t.Fatal(err)
				}
			},
			func() { post("DELETE", "/api/tasks/d1/held", "") },
			func(e store.Session) bool { return e.Held != nil && e.Held.State == pagedata.HeldReturned }},
		// Last, since it ends with niwa listing d1 with another session.
		{gone,
			func() {
				w.niwa.answer = niwarun.Answer{Outcome: niwarun.Refused, Reason: "instance-gone"}
				post("POST", "/api/tasks/d1/messages", `{"text":"heron","mode":"now"}`)
			},
			func() {
				w.lists(listedAs("d1", "s3"), listedAs("d2", "s2"))
				w.says("s3", `"status":"busy"`)
			},
			func(e store.Session) bool { return !e.CanMessage && e.MessageReason == "instance-gone" }},
	} {
		// Each step changes the entry once, and it stays so past the next look.
		step := func(what string, act func(), shown bool) {
			t.Helper()
			n := len(w.commits(store.SessionKey("d1")))
			act()
			from := time.Now()
			w.until(what, func() bool { return c.there(w.entry("d1")) == shown })
			if took := time.Since(from); took > 2500*time.Millisecond {
				t.Errorf("%s took %v, want it at the next look", what, took)
			}
			want := 1
			if c.name == gone && !shown {
				// The other session's mark comes with the look after the listing.
				want = 2
				w.until("the other session's mark", func() bool { return w.entry("d1").Mark == pagedata.MarkWorking })
			}
			w.sameAsTheRoutes(what)
			time.Sleep(1300 * time.Millisecond)
			if got := w.commits(store.SessionKey("d1"))[n:]; len(got) != want {
				t.Errorf("%s changed the entry in %d commits, want %d: %s", what, len(got), want, asJSON(t, got))
			}
			if c.there(w.entry("d1")) != shown {
				t.Errorf("%s didn't last to the next look", what)
			}
		}
		step(c.name+" beginning", c.begin, true)
		step(c.name+" ending", c.end, false)
	}
}

// A session's wait names the tool its held request is for, and holds nothing else
// of the request: not its command, a path or an argument, in the feed or in the
// page's list. When the session's next request is for another tool, the feed says
// so, and it never sends the one's name beside the other's card.
func TestAWaitNamesTheToolAlone(t *testing.T) {
	w := newWatched(t, nil)
	planted := []string{"frobnicate", "plover", "/made/up/heron", "egret"}
	w.asks("s1", "Bash", `{"command":"frobnicate --plover /made/up/heron","description":"egret"}`)
	w.until("the first request's tool", func() bool { e := w.entry("d1"); return e.Wait != nil && e.Wait.Tool == "Bash" })
	if got, want := asJSON(t, w.entry("d1").Wait), `{"kind":"permission","card":true,"tool":"Bash"}`; got != want {
		t.Errorf("the feed's wait is %s, want %s", got, want)
	}
	// The card alone has the request's text, for the person who answers it.
	bare := w.entry("d1")
	if bare.Card == nil || !strings.Contains(bare.Card.Text, planted[0]) {
		t.Fatalf("the card is %+v, want it to show the command", bare.Card)
	}
	bare.Card = nil
	list := get(t, w.h, "GET", "/api/tasks", nil).Body.String()
	if !strings.Contains(list, `"tool":"Bash"`) {
		t.Errorf("the list doesn't name the tool: %s", list)
	}
	for _, s := range planted {
		if strings.Contains(asJSON(t, bare), s) {
			t.Errorf("the feed's entry has %q outside its card", s)
		}
		if strings.Contains(list, s) {
			t.Errorf("the list has %q", s)
		}
	}
	w.sameAsTheRoutes("with the first request")

	// The table takes the next request once a look has seen the session out of
	// its wait, and closes the connection of one that comes sooner.
	w.until("the next request to be held", func() bool {
		conn, err := net.Dial("unix", w.hook)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		if _, err := conn.Write([]byte(`{"v":1,"session_id":"s1","tool_name":"Edit","tool_input":{"file_path":"/made/up/heron"}}` + "\n")); err != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
		c := w.table.Card("d1")
		return c != nil && c.Tool == "Edit"
	})
	w.until("the next request's tool", func() bool { e := w.entry("d1"); return e.Wait != nil && e.Wait.Tool == "Edit" })
	for _, v := range w.commits(store.SessionKey("d1")) {
		if e, _ := v.(store.Session); e.Card != nil && (e.Wait == nil || e.Wait.Tool != e.Card.Tool) {
			t.Errorf("the feed sent the wait %s beside a card for %s", asJSON(t, e.Wait), e.Card.Tool)
		}
	}
}

// Marks worked out while another request was held don't fit the cards, so the
// watch loop is told to work them out again.
func TestAMarkOfTheRequestBeforeIsWorkedOutAgain(t *testing.T) {
	srv := testServer(nil, &listing{}, &conversations{}, &messenger{})
	srv.SetRequests(&requests{card: &pagedata.Card{ID: "r2", Tool: "Edit"}})
	ts := []tasks.Task{{Entry: pagedata.TaskEntry{ID: "d1"}, Session: listedAs("d1", "s1")}}
	for tool, want := range map[string]bool{"Bash": true, "Edit": false} {
		read := []marks.Mark{{Mark: pagedata.MarkWaiting, Wait: &pagedata.Wait{Kind: pagedata.WaitPermission, Card: true, Tool: tool}}}
		if got := srv.own(ts, read).Changed; got != want {
			t.Errorf("a mark for %s beside a card for Edit: changed %v, want %v", tool, got, want)
		}
	}
}

// Both of a session's held messages are in its entry, each with its id. While
// its session isn't listed, or is marked gone, they're in the list instead, as
// the page's list has them, and no commit has them in both places or, once
// listed, in neither.
func TestHeldMessagesMoveBetweenListAndEntry(t *testing.T) {
	w := newWatched(t, func(w *watched) {
		w.srv.SetRequestsInTerminal()
		for _, text := range []string{"egret", "plover"} {
			task := held.Task{ID: "d3", SessionID: "s3", Target: "s3", Workspace: "/ws", Name: "third"}
			add := w.held.Hold
			if text == "egret" {
				add = w.held.HandBack
			}
			if _, err := add(task, text); err != nil {
				t.Fatal(err)
			}
		}
	})
	texts := func(shown, beside *pagedata.Held) string {
		var out []string
		for _, h := range []*pagedata.Held{shown, beside} {
			if h != nil && h.ID != "" {
				out = append(out, h.Text)
			}
		}
		return strings.Join(out, " ")
	}
	elsewhere := func(l store.List) string {
		var out []string
		for _, h := range l.HeldElsewhere {
			out = append(out, h.ID+" "+h.Name+" "+texts(h.Held, h.HeldBeside))
		}
		return strings.Join(out, ", ")
	}
	if !w.listEntry().RequestsInTerminal {
		t.Error("the list doesn't say that requests are answered in the terminal")
	}
	w.until("the messages in the list", func() bool { return elsewhere(w.listEntry()) == "d3 third egret plover" })
	w.lists(listedAs("d1", "s1"), listedAs("d2", "s2"), listedAs("d3", "s3"))
	w.says("s3", `"status":"busy"`)
	w.until("the messages in the entry", func() bool { e := w.entry("d3"); return texts(e.Held, e.HeldBeside) == "egret plover" })
	w.until("the entry's mark", func() bool { return w.entry("d3").Mark == pagedata.MarkWorking })

	// Still listed, but gone: the page shows no such session to find them in.
	gone := listedAs("d3", "s3")
	gone.Exists = "no"
	if err := os.Remove(filepath.Join(w.home, "sessions", "3.json")); err != nil {
		t.Fatal(err)
	}
	w.lists(listedAs("d1", "s1"), listedAs("d2", "s2"), gone)
	w.says("s8", `"status":"busy"`) // An unknown session has niwa asked again.
	w.until("the session to be gone", func() bool { return w.entry("d3").Mark == pagedata.MarkGone })
	var page pagedata.TaskList
	if rec := get(t, w.h, "GET", "/api/tasks", nil); json.Unmarshal(rec.Body.Bytes(), &page) != nil {
		t.Fatalf("the page's list = %d %s", rec.Code, rec.Body)
	}
	if e := w.entry("d3"); e.Held != nil || e.HeldBeside != nil || elsewhere(w.listEntry()) != "d3 third egret plover" ||
		len(page.HeldElsewhere) != 1 || page.HeldElsewhere[0].ID != "d3" {
		t.Errorf("a gone session's messages: %+v and %+v in its entry, %q in the store's list, %+v in the page's",
			e.Held, e.HeldBeside, elsewhere(w.listEntry()), page.HeldElsewhere)
	}

	w.lists(listedAs("d1", "s1"), listedAs("d2", "s2"))
	w.says("s9", `"status":"busy"`)
	w.until("the session to leave the store", func() bool { return w.entry("d3").ID == "" })
	if got := elsewhere(w.listEntry()); got != "d3 third egret plover" {
		t.Errorf("once niwa lists the session no more, the list has %q", got)
	}

	w.caughtUp(store.ListKey, store.SessionKey("d3"))
	w.mu.Lock()
	defer w.mu.Unlock()
	now, places := map[store.Key]store.Value{}, []string{}
	for _, l := range w.lines {
		replay(l, now)
		list, _ := now[store.ListKey].(store.List)
		e, listed := now[store.SessionKey("d3")].(store.Session)
		inList, inEntry := elsewhere(list) != "", e.Held != nil || e.HeldBeside != nil
		if inList && inEntry || listed && inEntry == (e.Mark == pagedata.MarkGone) {
			t.Errorf("a commit has the messages in the list: %v, and in the entry: %v (listed: %v)", inList, inEntry, listed)
		}
		if place := map[bool]string{true: "entry", false: "list"}[inEntry]; (inList || inEntry) && !slices.Contains(places[max(0, len(places)-1):], place) {
			places = append(places, place)
		}
	}
	if !reflect.DeepEqual(places, []string{"list", "entry", "list"}) {
		t.Errorf("the messages were in %q", places)
	}
}

// With no window open and none ever opened, a permission request answered in
// its own terminal is closed by the loop's readings alone, once its record has
// been out of waiting for 5 seconds. A question no window has open is let go as
// soon as with no loop, which never says that a conversation is open.
func TestTheLoopAndTheRequestTable(t *testing.T) {
	w := newWatched(t, nil)
	closed := func(conn net.Conn) <-chan time.Time {
		at := make(chan time.Time, 1)
		go func() {
			b := make([]byte, 256)
			for {
				if _, err := conn.Read(b); err != nil {
					at <- time.Now()
					return
				}
			}
		}()
		return at
	}
	// Straight to the table, so that it isn't counted: the page said so once.
	viewed := time.Now()
	w.table.Table.Viewed("d2", "s2")
	w.says("s2", questionWait)
	question := closed(w.asks("s2", hookclient.QuestionTool, oneQuestion))
	w.until("the question", func() bool { return w.entry("d2").Question != nil })

	w.says("s1", permissionWait)
	request := closed(w.asks("s1", "Bash", `{"command":"ls"}`))
	w.until("the card", func() bool { return w.entry("d1").Card != nil })
	time.Sleep(1500 * time.Millisecond) // Past the first look's own time.
	answered := time.Now()
	w.says("s1", `"status":"busy"`)
	select {
	case ended := <-request:
		if took := ended.Sub(answered); took < 5*time.Second {
			t.Errorf("the request was closed after %v, sooner than a page's two readings can", took)
		}
	case <-time.After(15 * time.Second): // It takes up to 9.
		t.Fatal("the request answered in its terminal is still held after 15 seconds")
	}

	select {
	case at := <-question:
		if took := at.Sub(viewed); took < permreq.ViewedFor-100*time.Millisecond || took > permreq.ViewedFor+1500*time.Millisecond {
			t.Errorf("the question was let go %v after its conversation was last open, want %v", took, permreq.ViewedFor)
		}
	case <-time.After(permreq.ViewedFor + 5*time.Second):
		t.Fatalf("the question is still held, and the loop said %d times that a conversation is open", w.table.views.Load())
	}
	w.until("the question to go from the store", func() bool { return w.entry("d2").Question == nil })
	if n := w.table.views.Load(); n != 0 {
		t.Errorf("the loop said %d times that a conversation is open", n)
	}
}
