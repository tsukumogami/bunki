package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/refusal"
)

var heldTask1 = held.Task{ID: "d1", SessionID: "s1", Target: "s1", Workspace: "/ws", Name: "fix the report"}

// storeServer is a server for niwa over what dir holds, as bunki-core has it
// after a start.
func storeServer(t *testing.T, dir *appdata.Dir, niwa Messenger) (*Server, *held.Store) {
	t.Helper()
	st, err := held.Load(dir, func() ([]string, error) { return []string{"/ws"}, nil })
	if err != nil {
		t.Fatal(err)
	}
	if st.Unreadable() {
		t.Fatal("a held file couldn't be read")
	}
	srv := testServer(nil, &source{}, &conversations{}, niwa)
	srv.SetHeld(st)
	return srv, st
}

func openData(t *testing.T) *appdata.Dir {
	t.Helper()
	d, err := appdata.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

// heldOnList is what the task list shows for the one session: the message in
// the field the page reads and the one beside it, nil for none.
func heldOnList(t *testing.T, srv *Server) (shown, beside *pagedata.Held) {
	t.Helper()
	rec := send(t, srv.Handler(), "GET", "/api/tasks", "", nil)
	var list pagedata.TaskList
	if err := json.Unmarshal(rec.Body.Bytes(), &list); rec.Code != 200 || err != nil || len(list.Tasks) != 1 || len(list.HeldBeside) > 1 || len(list.HeldElsewhere) != 0 {
		t.Fatalf("task list = %d %s", rec.Code, rec.Body.String())
	}
	if len(list.HeldBeside) == 1 {
		if list.HeldBeside[0].ID != "d1" || list.HeldBeside[0].Name != heldTask1.Name {
			t.Fatalf("held_beside = %+v", list.HeldBeside)
		}
		beside = &list.HeldBeside[0].Held
	}
	return list.Tasks[0].Held, beside
}

// heldBoth hands "egret" back and then holds "plover" from the page.
func heldBoth(t *testing.T, srv *Server, st *held.Store) (shown, beside *pagedata.Held) {
	t.Helper()
	if _, err := st.HandBack(heldTask1, "egret"); err != nil {
		t.Fatal(err)
	}
	if rec := send(t, srv.Handler(), "POST", "/api/tasks/d1/messages", `{"text":"plover","mode":"hold"}`, acting); rec.Code != 200 {
		t.Fatalf("hold = %d %s", rec.Code, rec.Body.String())
	}
	shown, beside = heldOnList(t, srv)
	if shown == nil || beside == nil || shown.Text != "egret" || shown.State != pagedata.HeldReturned || shown.Sentence != HeldReturnedUnreadable ||
		beside.Text != "plover" || beside.State != pagedata.HeldWaiting {
		t.Fatalf("the list shows %+v and %+v, want egret returned and plover waiting", shown, beside)
	}
	return shown, beside
}

// One message handed back and another then held are both on the list, each
// with its own id, after a restart too.
func TestBothHeldMessagesAreListed(t *testing.T) {
	d := openData(t)
	srv, st := storeServer(t, d, nil)
	shown, beside := heldBoth(t, srv, st)
	if shown.ID == "" || beside.ID == "" || shown.ID == beside.ID {
		t.Fatalf("ids %q and %q, want one each", shown.ID, beside.ID)
	}
	srv, _ = storeServer(t, d, nil)
	if s, b := heldOnList(t, srv); !reflect.DeepEqual(s, shown) || !reflect.DeepEqual(b, beside) {
		t.Fatalf("after a restart %+v and %+v, want %+v and %+v", s, b, shown, beside)
	}
}

// Both messages of a session that isn't listed, or is read as gone, are on
// the list too, one in held_elsewhere and one in held_beside.
func TestBothHeldMessagesOfASessionNotListed(t *testing.T) {
	for name, listed := range map[string][]pagedata.TaskEntry{
		"not listed": nil,
		"gone":       {{ID: "d1", Mark: pagedata.MarkGone}},
	} {
		srv, st := storeServer(t, openData(t), nil)
		heldBoth(t, srv, st)
		list := pagedata.TaskList{Tasks: listed}
		srv.addHeld(&list)
		if len(list.HeldElsewhere) != 1 || list.HeldElsewhere[0].Held.Text != "egret" || len(list.HeldBeside) != 1 || list.HeldBeside[0].Held.Text != "plover" {
			t.Errorf("%s: %+v beside %+v, want egret elsewhere and plover beside", name, list.HeldElsewhere, list.HeldBeside)
		}
		if len(listed) == 1 && listed[0].Held != nil {
			t.Errorf("%s: its entry lists %+v", name, listed[0].Held)
		}
	}
}

// The route takes out the message its query names and leaves the other. One
// it doesn't have, and a query it can't read, change nothing.
func TestTakeOutByID(t *testing.T) {
	take := func(srv *Server, query string) *httptest.ResponseRecorder {
		return send(t, srv.Handler(), "DELETE", "/api/tasks/d1/held"+query, "", acting)
	}
	for _, first := range []string{"egret", "plover"} {
		srv, st := storeServer(t, openData(t), nil)
		shown, beside := heldBoth(t, srv, st)

		other := strings.Repeat("0", 32)
		if rec := take(srv, "?message="+other); rec.Code != 404 || !strings.Contains(rec.Body.String(), held.ErrNoSuch.Error()) {
			t.Errorf("an id that's neither's = %d %s, want 404 saying so", rec.Code, rec.Body.String())
		}
		for _, query := range []string{"?message=", "?message", "?&", "?id=" + shown.ID, "?message=" + shown.ID + "&message=" + beside.ID, "?message=" + shown.ID + "&x=1", "?message=%zz"} {
			if rec := take(srv, query); rec.Code != 400 {
				t.Errorf("%s = %d %s, want 400", query, rec.Code, rec.Body.String())
			}
		}
		if s, b := heldOnList(t, srv); !reflect.DeepEqual(s, shown) || !reflect.DeepEqual(b, beside) {
			t.Fatalf("those requests left %+v and %+v", s, b)
		}

		id, left := shown.ID, beside
		if first == "plover" {
			id, left = beside.ID, shown
		}
		if rec := take(srv, "?message="+id); rec.Code != 200 || rec.Body.String() != `{"text":"`+first+`"}`+"\n" {
			t.Errorf("taking out %s = %d %s", first, rec.Code, rec.Body.String())
		}
		if s, b := heldOnList(t, srv); b != nil || !reflect.DeepEqual(s, left) {
			t.Errorf("taking out %s left %+v and %+v, want %+v", first, s, b, left)
		}
		if rec := take(srv, "?message="+id); rec.Code != 404 {
			t.Errorf("taking out %s again = %d, want 404", first, rec.Code)
		}
	}
}

// With no id the route takes the message in the field the page reads.
func TestTakeOutWithNoIDTakesTheOneShown(t *testing.T) {
	srv, st := storeServer(t, openData(t), nil)
	heldBoth(t, srv, st)
	for _, want := range []string{"egret", "plover"} {
		shown, _ := heldOnList(t, srv)
		rec := send(t, srv.Handler(), "DELETE", "/api/tasks/d1/held", "", acting)
		if rec.Code != 200 || shown.Text != want || rec.Body.String() != `{"text":"`+want+`"}`+"\n" {
			t.Fatalf("with %q shown, taking out = %d %s", shown.Text, rec.Code, rec.Body.String())
		}
	}
	if rec := send(t, srv.Handler(), "DELETE", "/api/tasks/d1/held", "", acting); rec.Code != 404 {
		t.Fatalf("with none left = %d, want 404", rec.Code)
	}
}

// crowd is a fake niwa that never answers a retask before its context ends,
// and tells entered of each one.
type crowd struct{ entered chan struct{} }

func (c crowd) Retask(ctx context.Context, _ string, _ niwarun.Target, _ niwarun.Prompt) niwarun.Answer {
	c.entered <- struct{}{}
	<-ctx.Done()
	return niwarun.Answer{Outcome: niwarun.Unreadable}
}

func (c crowd) RetaskInterrupt(ctx context.Context, dir string, target niwarun.Target, prompt niwarun.Prompt) niwarun.Answer {
	return c.Retask(ctx, dir, target, prompt)
}

// post is a message to the session with text, as the page sends it. An id
// that isn't empty goes in the body too, where the route ignores it today.
func post(t *testing.T, srv *Server, id, text, mode string) *httptest.ResponseRecorder {
	t.Helper()
	text = strings.ReplaceAll(text, "\n", `\n`)
	body := `{"text":"` + text + `","mode":"` + mode + `"}`
	if id != "" {
		body = `{"id":"` + id + `",` + body[1:]
	}
	return send(t, srv.Handler(), "POST", "/api/tasks/d1/messages", body, acting)
}

// Text on its way as bunki-core stops is kept beside all that's handed back
// already, whatever their length, with a message still waiting, and is shown
// after the next start.
func TestASendCutShortIsKeptWhateverItsLength(t *testing.T) {
	for _, char := range []string{"a", "<", ">", "&"} {
		d := openData(t)
		niwa := crowd{entered: make(chan struct{}, 1)}
		srv, st := storeServer(t, d, niwa)
		returned, sent := strings.Repeat(char, 100<<10), strings.Repeat(char, 60<<10)
		if _, err := st.HandBack(heldTask1, returned); err != nil {
			t.Fatal(err)
		}
		if _, err := st.Hold(heldTask1, "plover"); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			post(t, srv, "", sent, "now")
		}()
		<-niwa.entered
		srv.StopRuns(time.Millisecond)
		<-done

		srv, _ = storeServer(t, d, nil)
		shown, beside := heldOnList(t, srv)
		if want := returned + "\n\nplover\n\n" + sent; shown == nil || shown.Text != want || shown.State != pagedata.HeldReturned || beside != nil {
			t.Fatalf("%s: after the next start %d bytes shown, want %d returned and nothing beside", char, len(shown.Text), len(want))
		}

		// That's over the limit for more, so a send is refused without niwa.
		none := &messenger{}
		srv, _ = storeServer(t, d, none)
		for _, mode := range []string{"now", "interrupt", "hold"} {
			if rec := post(t, srv, "", "osprey", mode); rec.Code != 400 || !strings.Contains(rec.Body.String(), held.ErrTooLong.Error()) {
				t.Errorf("%s: a new %s send = %d %s, want 400 for one too long", char, mode, rec.Code, rec.Body.String())
			}
		}
		if len(none.calls) != 0 {
			t.Errorf("%s: niwa was asked %q", char, none.calls)
		}
	}
}

// Direct sends on their way to one session hold at most 1 MiB between them,
// with an id from the page or without; one more is refused before niwa is
// asked, and each of the others is kept when bunki-core stops.
func TestSendsOnTheirWayAreBounded(t *testing.T) {
	d := openData(t)
	niwa := crowd{entered: make(chan struct{}, 32)}
	srv, _ := storeServer(t, d, niwa)
	const n = held.MaxOnTheWay / niwarun.MaxPrompt
	done := make(chan struct{}, n)
	for i := range n {
		id := ""
		if i%2 == 1 {
			id = fmt.Sprintf("%032x", i)
		}
		go func() {
			post(t, srv, id, strings.Repeat("a", niwarun.MaxPrompt), "now")
			done <- struct{}{}
		}()
	}
	for range n {
		<-niwa.entered
	}
	for _, id := range []string{"", strings.Repeat("b", 32)} {
		answered := make(chan *httptest.ResponseRecorder, 1)
		go func() { answered <- post(t, srv, id, "b", "now") }()
		select {
		case rec := <-answered:
			if rec.Code != 400 || !strings.Contains(rec.Body.String(), held.ErrOnTheWay.Error()) {
				t.Errorf("one more with id %q = %d %s, want 400", id, rec.Code, rec.Body.String())
			}
		case <-niwa.entered:
			t.Errorf("niwa was asked for one more with id %q", id)
		}
	}
	srv.StopRuns(time.Millisecond)
	for range n {
		<-done
	}
	srv, _ = storeServer(t, d, nil)
	if shown, _ := heldOnList(t, srv); shown == nil || strings.Count(shown.Text, "a") != held.MaxOnTheWay {
		t.Fatal("not all that was on its way is shown after the next start")
	}
}

// A send niwa has answered makes room for the next.
func TestAnAnsweredSendMakesRoom(t *testing.T) {
	niwa := &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
	srv, _ := storeServer(t, openData(t), niwa)
	for range held.MaxOnTheWay/niwarun.MaxPrompt + 1 {
		if rec := post(t, srv, "", strings.Repeat("a", niwarun.MaxPrompt), "now"); rec.Code != 200 {
			t.Fatalf("send = %d %s", rec.Code, rec.Body.String())
		}
	}
}

// A held message whose task isn't listed keeps its state in held_elsewhere:
// a delivered one its declined calls, a returned one its sentence and text.
func TestHeldElsewhereCarriesTheState(t *testing.T) {
	d, err := appdata.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.MakeDir(held.Dir); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"gone1": `{"v":1,"session_id":"s1","target":"s1","workspace":"/ws","name":"old one","text":"heron","state":"delivered","declined":[{"tool":"Bash","label":"run tests"}],"created":"2026-12-01T10:00:00Z"}`,
		"gone2": `{"v":1,"session_id":"s2","target":"s2","workspace":"/ws","name":"old two","text":"kestrel","state":"returned","reason":"unknown-target","detail":"gone","declined":[],"created":"2026-12-01T10:00:00Z"}`,
		"gone3": `{"v":1,"session_id":"s3","target":"s3","workspace":"/ws","name":"old three","text":"plover","state":"waiting","declined":[],"created":"2026-12-01T10:00:00Z"}`,
	}
	for id, body := range files {
		if err := d.WriteFile(filepath.Join(held.Dir, id+".json"), []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	st, err := held.Load(d, func() ([]string, error) { return []string{"/ws"}, nil })
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{}
	s.SetHeld(st)
	var list pagedata.TaskList
	s.addHeld(&list)

	if len(list.HeldElsewhere) != 3 {
		t.Fatalf("held_elsewhere = %+v, want three", list.HeldElsewhere)
	}
	delivered, returned, waiting := list.HeldElsewhere[0], list.HeldElsewhere[1], list.HeldElsewhere[2]
	if delivered.Name != "old one" || delivered.Held.State != pagedata.HeldDelivered || len(delivered.Held.Declined) != 1 || delivered.Held.Declined[0].Tool != "Bash" {
		t.Errorf("delivered = %+v", delivered)
	}
	if returned.Held.State != pagedata.HeldReturned || returned.Held.Text != "kestrel" || returned.Held.Sentence != refusal.Sentence("unknown-target") || returned.Held.Detail != "gone" {
		t.Errorf("returned = %+v", returned)
	}
	if waiting.Held.State != pagedata.HeldWaiting || waiting.Held.Text != "plover" {
		t.Errorf("waiting = %+v", waiting)
	}
}

// A listed session read as gone keeps no held message on its own entry:
// its message goes in held_elsewhere, with its returned text and withdraw,
// since the session's page shows no message box.
func TestGoneSessionsHeldMessageIsHeldElsewhere(t *testing.T) {
	d, err := appdata.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.MakeDir(held.Dir); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"d1": `{"v":1,"session_id":"s1","target":"s1","workspace":"/ws","name":"retired","text":"heron","state":"returned","reason":"session-gone","declined":[],"created":"2026-12-01T10:00:00Z"}`,
		"d2": `{"v":1,"session_id":"s2","target":"s2","workspace":"/ws","name":"stopped","text":"kestrel","state":"waiting","declined":[],"created":"2026-12-01T10:00:00Z"}`,
	}
	for id, body := range files {
		if err := d.WriteFile(filepath.Join(held.Dir, id+".json"), []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	st, err := held.Load(d, func() ([]string, error) { return []string{"/ws"}, nil })
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{}
	s.SetHeld(st)
	list := pagedata.TaskList{Tasks: []pagedata.TaskEntry{
		{ID: "d1", Name: "retired", Mark: pagedata.MarkGone},
		{ID: "d2", Name: "stopped", Mark: pagedata.MarkNotRunning},
	}}
	s.addHeld(&list)

	if list.Tasks[0].Held != nil {
		t.Errorf("the gone session's entry lists a held message: %+v", list.Tasks[0].Held)
	}
	if list.Tasks[1].Held == nil || list.Tasks[1].Held.Text != "kestrel" {
		t.Errorf("the stopped session's entry = %+v, want its held message", list.Tasks[1].Held)
	}
	if len(list.HeldElsewhere) != 1 {
		t.Fatalf("held_elsewhere = %+v, want the gone session's message", list.HeldElsewhere)
	}
	got := list.HeldElsewhere[0]
	want := "This session was removed from Claude Code, so it can't be resumed or messaged."
	if got.ID != "d1" || got.Name != "retired" || got.Held.State != pagedata.HeldReturned || got.Held.Text != "heron" ||
		got.Held.Reason != refusal.SessionGone || got.Held.Sentence != want {
		t.Errorf("held_elsewhere[0] = %+v", got)
	}
}
