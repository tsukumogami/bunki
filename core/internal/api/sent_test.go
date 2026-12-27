package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// asked is a retask a slowNiwa was asked for. It ends with what's sent to
// answer.
type asked struct {
	text   string
	answer chan niwarun.Answer
}

// slowNiwa is a fake niwa that tells the test of each retask and answers when
// the test does, or as its context ends.
type slowNiwa chan asked

func (n slowNiwa) Retask(ctx context.Context, _ string, _ niwarun.Target, p niwarun.Prompt) niwarun.Answer {
	a := asked{text: p.Arg(), answer: make(chan niwarun.Answer, 1)}
	n <- a
	select {
	case got := <-a.answer:
		return got
	case <-ctx.Done():
		return niwarun.Answer{Outcome: niwarun.Unreadable}
	}
}

func (n slowNiwa) RetaskInterrupt(ctx context.Context, dir string, target niwarun.Target, p niwarun.Prompt) niwarun.Answer {
	return n.Retask(ctx, dir, target, p)
}

var (
	taken   = niwarun.Answer{Outcome: niwarun.Delivered}
	isBusy  = niwarun.Answer{Outcome: niwarun.Refused, Reason: reasonBusy}
	unclear = niwarun.Answer{Outcome: niwarun.Unreadable}
)

func idOf(n int) string { return fmt.Sprintf("%032x", n) }

// posts sends a message beside the test and gives its answer.
func posts(t *testing.T, srv *Server, id, text, mode string) <-chan *httptest.ResponseRecorder {
	out := make(chan *httptest.ResponseRecorder, 1)
	go func() { out <- post(t, srv, id, text, mode) }()
	return out
}

// keeps are the messages d1's conversation keeps, each as "text state".
func keeps(srv *Server) []string {
	var out []string
	if v, ok := srv.store.Get(store.TalkKey("d1")); ok {
		for _, m := range v.(store.Talk).Sent {
			out = append(out, m.Text+" "+m.State)
		}
	}
	return out
}

func wantKeeps(t *testing.T, when string, srv *Server, want ...string) {
	t.Helper()
	if got := keeps(srv); !slices.Equal(got, want) {
		t.Errorf("%s, the conversation keeps %q, want %q", when, got, want)
	}
}

func resultOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var res ActResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); rec.Code != 200 || err != nil {
		t.Fatalf("the send got %d %s", rec.Code, rec.Body.String())
	}
	return res.Result
}

// A message with an id is in the conversation while niwa is asked, and then says
// what niwa answered. One without an id is answered the same and isn't kept.
func TestASentMessageIsKept(t *testing.T) {
	refused := niwarun.Answer{Outcome: niwarun.Refused, Reason: "unknown-target"}
	unsure := niwarun.Answer{Outcome: niwarun.Refused, Reason: "copy-started"}
	for _, row := range []struct {
		name     string
		answer   niwarun.Answer
		state    string
		sentence string
	}{
		{"taken", taken, store.SentTaken, ""},
		{"refused", refused, store.SentRefused, refusal.Sentence("unknown-target")},
		{"unreadable", unclear, store.SentUnknown, UnreadableSentence},
		{"refused, but it may have arrived", unsure, store.SentUnknown, refusal.Sentence("copy-started")},
		{"busy", isBusy, "", ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			var bodies []string
			for _, id := range []string{"", idOf(1)} {
				niwa := make(slowNiwa)
				srv, st := storeServer(t, openData(t), niwa)
				rec := posts(t, srv, id, "heron", "now")
				ask := <-niwa
				if id != "" {
					wantKeeps(t, "before niwa answered", srv, "heron on_its_way")
				}
				ask.answer <- row.answer
				bodies = append(bodies, (<-rec).Body.String())
				if id == "" || row.state == "" {
					wantKeeps(t, "with id "+id, srv)
				} else {
					wantKeeps(t, "once niwa answered", srv, "heron "+row.state)
					v, _ := srv.store.Get(store.TalkKey("d1"))
					if m := v.(store.Talk).Sent[0]; m.ID != id || m.Sentence != row.sentence {
						t.Errorf("the message is %+v, want the sentence %q", m, row.sentence)
					}
				}
				if m := st.All()["d1"]; (m.Text == "heron") != (row.state == "") {
					t.Errorf("held after a %s answer = %+v", row.name, m)
				}
			}
			if bodies[0] != bodies[1] {
				t.Errorf("without an id the answer is %s, with one %s", bodies[0], bodies[1])
			}
		})
	}
}

func TestABadIDIsRefused(t *testing.T) {
	niwa := &messenger{answer: taken}
	srv, _ := storeServer(t, openData(t), niwa)
	for _, id := range []string{`""`, `"x"`, `7`, `"` + strings.Repeat("a", 31) + `"`, `"` + strings.Repeat("a", 33) + `"`, `"` + strings.Repeat("A", 32) + `"`, `"` + strings.Repeat("g", 32) + `"`} {
		if rec := send(t, srv.Handler(), "POST", "/api/tasks/d1/messages", `{"id":`+id+`,"text":"heron","mode":"now"}`, acting); rec.Code != 400 {
			t.Errorf("the id %s got %d %s", id, rec.Code, rec.Body.String())
		}
	}
	if len(niwa.calls) != 0 {
		t.Errorf("niwa was asked %q", niwa.calls)
	}
}

// Two requests with one id reach niwa once and get one answer, whatever niwa's
// is and whichever mode they have.
func TestAnIDReachesNiwaOnce(t *testing.T) {
	for _, answer := range []niwarun.Answer{taken, isBusy, unclear, {Outcome: niwarun.Refused, Reason: "unknown-target", Detail: "d"}} {
		niwa := make(slowNiwa, 2)
		srv, st := storeServer(t, openData(t), niwa)
		first := posts(t, srv, idOf(1), "heron", "now")
		ask := <-niwa
		second := posts(t, srv, idOf(1), "heron", "now")
		select {
		case rec := <-second:
			t.Errorf("the second was answered before niwa: %d %s", rec.Code, rec.Body.String())
		case <-time.After(50 * time.Millisecond):
		}
		ask.answer <- answer
		want := <-first
		for _, got := range []*httptest.ResponseRecorder{<-second, post(t, srv, idOf(1), "heron", "now")} {
			if got.Code != want.Code || got.Body.String() != want.Body.String() || got.Header().Get("Content-Type") != want.Header().Get("Content-Type") {
				t.Errorf("again got %d %s, want %d %s", got.Code, got.Body.String(), want.Code, want.Body.String())
			}
		}
		if len(niwa) != 0 {
			t.Error("niwa was asked twice")
		}
		if n := strings.Count(st.All()["d1"].Text, "heron"); n > 1 {
			t.Errorf("the message is held %d times", n)
		}
	}

	srv, st := storeServer(t, openData(t), nil)
	for range 2 {
		if got := resultOf(t, post(t, srv, idOf(1), "heron", "hold")); got != "held" {
			t.Errorf("holding answered %q", got)
		}
	}
	if m := st.All()["d1"]; m.Text != "heron" {
		t.Errorf("held after two requests with one id = %q", m.Text)
	}
	wantKeeps(t, "with a message to hold", srv)
}

// A message to a session that can't be messaged is kept as refused, with bunki's
// sentence. Its id is remembered, also once the message is taken out, and niwa is
// never asked.
func TestAMessageBunkiRefusesIsKept(t *testing.T) {
	for _, mode := range []string{"now", "interrupt", "decline", "hold"} {
		niwa := &messenger{answer: taken}
		srv, _ := storeServer(t, openData(t), niwa)
		srv.SetMarks(markedAs(pagedata.MarkGone))
		without := post(t, srv, "", "heron", mode)
		wantKeeps(t, "without an id", srv)
		first := post(t, srv, idOf(1), "heron", mode)
		if resultOf(t, first) != resultRefused || first.Body.String() != without.Body.String() {
			t.Errorf("%s got %s, want the answer without an id, %s", mode, first.Body.String(), without.Body.String())
		}
		wantKeeps(t, "refused", srv, "heron refused")
		if v, _ := srv.store.Get(store.TalkKey("d1")); v.(store.Talk).Sent[0].Sentence != refusal.Sentence(refusal.SessionGone) {
			t.Errorf("the message is %+v", v.(store.Talk).Sent[0])
		}
		srv.SetMarks(markedAs(pagedata.MarkWorking))
		if rec := send(t, srv.Handler(), "DELETE", "/api/tasks/d1/sent/"+idOf(1), "", acting); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"heron"`) {
			t.Errorf("taking it out got %d %s", rec.Code, rec.Body.String())
		}
		if again := post(t, srv, idOf(1), "heron", mode); again.Body.String() != first.Body.String() {
			t.Errorf("the same id got %s, want %s", again.Body.String(), first.Body.String())
		}
		wantKeeps(t, "at the end", srv)
		if len(niwa.calls) != 0 {
			t.Errorf("niwa was asked %q", niwa.calls)
		}
	}
}

// A message nothing was done with isn't kept, and its id can be sent again: one
// with bad text, one to a session that isn't there or can't be looked up, one
// that finds bunki-core stopping with nowhere to hold it, and a refused one the
// session has no room for.
func TestAMessageNothingWasDoneWithIsNotKept(t *testing.T) {
	const maxText = 1 << 20 // The most one session keeps.
	path := "/api/tasks/d1/messages"
	body := `{"id":"` + idOf(1) + `","text":"heron","mode":"now"}`
	niwa := &messenger{answer: taken}
	for _, row := range []struct {
		name, path, body string
		src              *source
		stops            bool
		code             int
	}{
		{"bad text", path, `{"id":"` + idOf(1) + `","text":" ","mode":"now"}`, &source{}, false, 400},
		{"no such session", "/api/tasks/d9/messages", body, &source{}, false, 404},
		{"no listing", path, body, &source{panics: true}, false, 503},
		{"stopping", path, body, &source{}, true, 200},
	} {
		srv := testServer(nil, row.src, &conversations{}, niwa)
		if row.stops {
			srv.StopRuns(0)
		}
		if rec := send(t, srv.Handler(), "POST", row.path, row.body, acting); rec.Code != row.code {
			t.Errorf("%s got %d %s, want %d", row.name, rec.Code, rec.Body.String(), row.code)
		}
		for _, session := range []string{"d1", "d9"} {
			if v, ok := srv.store.Get(store.TalkKey(session)); ok {
				t.Errorf("with %s, %+v is kept", row.name, v)
			}
			if _, first := srv.watch.ClaimSend(session, idOf(1)); !first {
				t.Errorf("with %s, the id is remembered", row.name)
			}
		}
	}
	if len(niwa.calls) != 0 {
		t.Errorf("niwa was asked %q", niwa.calls)
	}

	srv, _ := storeServer(t, openData(t), niwa)
	srv.SetMarks(markedAs(pagedata.MarkGone))
	const full = maxText / niwarun.MaxPrompt
	for i := range full {
		post(t, srv, idOf(i), strings.Repeat("x", niwarun.MaxPrompt), "now")
	}
	if got := resultOf(t, post(t, srv, idOf(full), "heron", "now")); got != resultRefused {
		t.Errorf("a refused message with no room for it got %q", got)
	}
	if got := keeps(srv); len(got) != full || slices.Contains(got, "heron refused") {
		t.Errorf("the conversation keeps %d messages, want %d", len(got), full)
	}
	if _, first := srv.watch.ClaimSend("d1", idOf(full)); !first {
		t.Error("the id of the one with no room is remembered")
	}
}

// When the request that's first breaks off before anything was done with the
// message, one of those that wait sends it, and the others get its answer.
func TestAWaitingRequestSendsTheMessage(t *testing.T) {
	src := &source{hold: make(chan struct{}), started: make(chan struct{}, 9)}
	niwa := make(slowNiwa, 9)
	srv := testServer(nil, src, &conversations{}, niwa)
	h := srv.Handler()
	asks := func() (<-chan *httptest.ResponseRecorder, context.CancelFunc) {
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		req := httptest.NewRequestWithContext(ctx, "POST", "http://"+addr+"/api/tasks/d1/messages", strings.NewReader(`{"id":"`+idOf(1)+`","text":"heron","mode":"now"}`))
		req.Header.Set(guard.CredentialHeader, cred)
		for k, v := range acting {
			req.Header.Set(k, v)
		}
		out := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			out <- rec
		}()
		return out, cancel
	}
	first, breaks := asks()
	<-src.started
	var waiting []<-chan *httptest.ResponseRecorder
	for range 4 {
		rec, _ := asks()
		waiting = append(waiting, rec)
	}
	time.Sleep(50 * time.Millisecond) // Until they wait.
	breaks()
	if rec := <-first; rec.Code != 503 {
		t.Errorf("the one that broke off got %d %s", rec.Code, rec.Body.String())
	}
	time.Sleep(50 * time.Millisecond)
	for i, rec := range waiting {
		if len(rec) != 0 {
			got := <-rec
			t.Fatalf("waiting request %d got %d %s", i, got.Code, got.Body.String())
		}
	}
	close(src.hold)
	(<-niwa).answer <- taken
	for _, rec := range waiting {
		if got := resultOf(t, <-rec); got != "delivered" {
			t.Errorf("a waiting request got %q", got)
		}
	}
	if len(niwa) != 0 {
		t.Error("niwa was asked twice")
	}
	wantKeeps(t, "after that", srv, "heron taken")
}

// The 51st message on its way or taken is refused without niwa.
func TestAFiftyFirstMessageIsRefused(t *testing.T) {
	niwa := &messenger{answer: taken}
	srv, _ := storeServer(t, openData(t), niwa)
	for i := range 50 {
		if got := resultOf(t, post(t, srv, idOf(i), "heron", "now")); got != "delivered" {
			t.Fatalf("message %d got %q", i, got)
		}
	}
	if rec := post(t, srv, idOf(50), "heron", "now"); rec.Code != 400 || !strings.Contains(rec.Body.String(), `"detail"`) || len(niwa.calls) != 50 {
		t.Errorf("one more got %d %s, and niwa was asked %d times", rec.Code, rec.Body.String(), len(niwa.calls))
	}
	if rec := post(t, srv, "", "heron", "now"); rec.Code != 200 {
		t.Errorf("one without an id got %d %s", rec.Code, rec.Body.String())
	}
	// One bunki refuses itself isn't on its way, so it's kept beside them.
	srv.SetMarks(markedAs(pagedata.MarkGone))
	if got := resultOf(t, post(t, srv, idOf(51), "egret", "now")); got != resultRefused {
		t.Errorf("one to a session that's gone got %q", got)
	}
	if got := keeps(srv); len(got) != 51 || got[50] != "egret refused" {
		t.Errorf("%d messages are kept, want the refused one after the 50", len(got))
	}
}

func TestDismissASentMessage(t *testing.T) {
	niwa := make(slowNiwa)
	srv, _ := storeServer(t, openData(t), niwa)
	for i, answer := range []niwarun.Answer{taken, unclear, {Outcome: niwarun.Refused, Reason: "unknown-target"}} {
		rec := posts(t, srv, idOf(i), fmt.Sprintf("heron %d", i), "now")
		(<-niwa).answer <- answer
		<-rec
	}
	under := posts(t, srv, idOf(3), "heron 3", "now")
	ask := <-niwa
	for _, row := range []struct {
		id   string
		code int
		body string
	}{
		{idOf(0), 409, `"taken"`}, {idOf(1), 200, `"heron 1"`}, {idOf(2), 200, `"heron 2"`}, {idOf(3), 409, `"on-its-way"`},
		{idOf(1), 404, ""}, {idOf(9), 404, ""}, {"x", 400, "bad-request"},
	} {
		if rec := send(t, srv.Handler(), "DELETE", "/api/tasks/d1/sent/"+row.id, "", acting); rec.Code != row.code || !strings.Contains(rec.Body.String(), row.body) {
			t.Errorf("taking out %s got %d %s, want %d %s", row.id, rec.Code, rec.Body.String(), row.code, row.body)
		}
	}
	if rec := send(t, srv.Handler(), "DELETE", "/api/tasks/d1/sent/"+idOf(0), "", nil); rec.Code != 403 {
		t.Errorf("without the page's headers it got %d, want 403", rec.Code)
	}
	wantKeeps(t, "after that", srv, "heron 0 taken", "heron 3 on_its_way")
	ask.answer <- taken
	<-under
}

// A held message niwa takes is in the conversation, taken. The page's list has it
// as before.
func TestAHeldMessageBecomesASentOne(t *testing.T) {
	srv, st := storeServer(t, openData(t), nil)
	if got := resultOf(t, post(t, srv, "", "heron", "hold")); got != "held" {
		t.Fatalf("holding answered %q", got)
	}
	if _, ok := srv.watch.Tasks(context.Background()); !ok {
		t.Fatal("no sessions are listed")
	}
	wantKeeps(t, "while it's held", srv)
	d := held.Deliverer{Store: st, Niwa: &messenger{answer: taken}, Sent: srv.NoteSent, Taken: srv.TakeHeld,
		Tasks: srv.Tasks, Mark: func(tasks.Task) string { return pagedata.MarkYourTurn }}
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() { defer close(ended); d.Run(ctx) }()
	for end := time.Now().Add(20 * time.Second); len(keeps(srv)) == 0 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
	}
	cancel()
	<-ended
	wantKeeps(t, "once niwa took it", srv, "heron taken")
	// The watch loop leaves the text out for the feed.
	if h := srv.own(nil, nil).Held["d1"].Held; h == nil || h.State != pagedata.HeldDelivered || h.Text != "heron" {
		t.Errorf("the loop is given the held message %+v, want a delivered one", h)
	}
	if shown, _ := heldOnList(t, srv); shown == nil || shown.Text != "heron" {
		t.Errorf("the page's held message is %+v", shown)
	}
}

// Fifty messages to one session, 1 MiB in all, that a stop cuts off are each
// kept once, inside the time a stop has.
func TestAStopKeepsFiftySends(t *testing.T) {
	const n = 50
	d := openData(t)
	niwa := make(slowNiwa, n)
	srv, _ := storeServer(t, d, niwa)
	var answers []<-chan *httptest.ResponseRecorder
	texts := map[string]bool{}
	for i := range n {
		text := fmt.Sprintf("<%02d>", i)
		text += strings.Repeat("&", (1<<20)/n-len(text))
		texts[text] = true
		answers = append(answers, posts(t, srv, idOf(i), text, "now"))
	}
	for range n {
		<-niwa
	}
	const grace = 10 * time.Millisecond
	took := stopRuns(srv, grace)
	for _, rec := range answers {
		if got := resultOf(t, <-rec); got != resultUnreadable {
			t.Errorf("a send cut off got %q", got)
		}
	}
	t.Logf("a stop kept 50 sends of 1 MiB in all in %s", (took - grace).Round(time.Millisecond))
	if limit := ShutdownLimit - RunGrace; took > limit {
		t.Errorf("the stop took %s, want at most the %s after the grace", took, limit)
	}
	wantKeeps(t, "after the stop", srv)
	srv, _ = storeServer(t, d, nil)
	shown, _ := heldOnList(t, srv)
	if shown == nil || shown.State != pagedata.HeldReturned {
		t.Fatalf("after the next start %+v is held", shown)
	}
	got := strings.Split(shown.Text, "\n\n")
	if len(got) != n {
		t.Errorf("%d texts are held, want %d", len(got), n)
	}
	for _, text := range got {
		if !texts[text] {
			t.Errorf("%.10q is held twice, or was never sent", text)
		}
		delete(texts, text)
	}
}
