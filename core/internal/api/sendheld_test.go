package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/sessions"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// slowNiwa takes each retask and says so on entered. It answers the first once let is
// closed or the retask's context ends, and any later one at once: a test that lets the
// first go only after the other presses have ended would wait without end for a second
// send, instead of counting it.
type slowNiwa struct {
	answer  niwarun.Answer
	entered chan struct{}
	let     chan struct{}
	mu      sync.Mutex
	calls   []string
}

func newSlowNiwa(answer niwarun.Answer) *slowNiwa {
	return &slowNiwa{answer: answer, entered: make(chan struct{}, 8), let: make(chan struct{})}
}

func (n *slowNiwa) take(ctx context.Context, call string) niwarun.Answer {
	n.mu.Lock()
	n.calls = append(n.calls, call)
	first := len(n.calls) == 1
	n.mu.Unlock()
	n.entered <- struct{}{}
	if !first {
		return n.answer
	}
	select {
	case <-n.let:
		return n.answer
	case <-ctx.Done():
		return niwarun.Answer{Outcome: niwarun.Unreadable}
	}
}

func (n *slowNiwa) Retask(ctx context.Context, _ string, _ niwarun.Target, prompt niwarun.Prompt) niwarun.Answer {
	return n.take(ctx, prompt.Arg())
}

func (n *slowNiwa) RetaskInterrupt(ctx context.Context, _ string, _ niwarun.Target, prompt niwarun.Prompt) niwarun.Answer {
	return n.take(ctx, "interrupt "+prompt.Arg())
}

func (n *slowNiwa) asked() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.calls)
}

// sentOnce fails with how many sends niwa got, when that isn't call alone.
func (n *slowNiwa) sentOnce(t *testing.T, call, when string) {
	t.Helper()
	if got := n.asked(); !slices.Equal(got, []string{call}) {
		t.Errorf("%s: %d sends where one was expected: %q, want %q", when, len(got), got, call)
	}
}

// press asks for message of session id to be sent now.
func press(t *testing.T, srv *Server, id, message, mode, request string) *httptest.ResponseRecorder {
	t.Helper()
	return send(t, srv.Handler(), "POST", "/api/tasks/"+id+"/held/"+message+"/send",
		fmt.Sprintf(`{"mode":%q,"request":%q}`, mode, request), acting)
}

func acted(t *testing.T, rec *httptest.ResponseRecorder) ActResult {
	t.Helper()
	var got ActResult
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 200 || got.Declined == nil {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	return got
}

func holdText(t *testing.T, st *held.Store, text string) string {
	t.Helper()
	m, err := st.Hold(heldTask1, text)
	if err != nil {
		t.Fatal(err)
	}
	return m.ID
}

func TestSendHeldNow(t *testing.T) {
	delivered := niwarun.Answer{Outcome: niwarun.Delivered}
	for _, c := range []struct {
		name          string
		mode, request string
		mark          string
		card, asks    string // the ids of an open request and question
		answer        niwarun.Answer
		call          string // "" when niwa isn't asked
		result        string
		reason        string
		left          string // the held message's state, or HeldReturned
		declined      bool
	}{
		{name: "interrupts a turn", mode: modeInterrupt, mark: pagedata.MarkWorking, answer: delivered,
			call: "interrupt /ws s1 heron", result: resultDelivered, left: pagedata.HeldDelivered},
		{name: "declines the request it names", mode: modeDecline, request: "r1", mark: pagedata.MarkWaiting, card: "r1", answer: delivered,
			call: "/ws s1 heron", result: resultDelivered, left: pagedata.HeldDelivered, declined: true},
		{name: "declines the question it names", mode: modeDecline, request: "q1", mark: pagedata.MarkWaiting, asks: "q1", answer: delivered,
			call: "/ws s1 heron", result: resultDelivered, left: pagedata.HeldDelivered},
		{name: "a decline that names nothing meets a wait in the terminal", mode: modeDecline, mark: pagedata.MarkWaiting, answer: delivered,
			result: resultHeld, reason: refusal.Waiting, left: pagedata.HeldWaiting},
		{name: "the request it names has ended, and nothing waits", mode: modeDecline, request: "r1", mark: pagedata.MarkYourTurn, answer: delivered,
			call: "/ws s1 heron", result: resultDelivered, left: pagedata.HeldDelivered},

		{name: "an interrupt meets a request", mode: modeInterrupt, mark: pagedata.MarkWorking, card: "r1", answer: delivered,
			result: resultHeld, reason: refusal.Waiting, left: pagedata.HeldWaiting},
		{name: "an interrupt meets a question", mode: modeInterrupt, mark: pagedata.MarkWorking, asks: "q1", answer: delivered,
			result: resultHeld, reason: refusal.Waiting, left: pagedata.HeldWaiting},
		{name: "an interrupt meets a wait in the terminal", mode: modeInterrupt, mark: pagedata.MarkWaiting, answer: delivered,
			result: resultHeld, reason: refusal.Waiting, left: pagedata.HeldWaiting},
		{name: "another request is open by now", mode: modeDecline, request: "r1", mark: pagedata.MarkWaiting, card: "r2", answer: delivered,
			result: resultHeld, reason: refusal.Waiting, left: pagedata.HeldWaiting},
		{name: "another question is open by now", mode: modeDecline, request: "r1", mark: pagedata.MarkWaiting, asks: "q1", answer: delivered,
			result: resultHeld, reason: refusal.Waiting, left: pagedata.HeldWaiting},
		{name: "a decline that names nothing meets a question", mode: modeDecline, mark: pagedata.MarkWaiting, asks: "q1", answer: delivered,
			result: resultHeld, reason: refusal.Waiting, left: pagedata.HeldWaiting},
		{name: "a decline that names nothing meets a request", mode: modeDecline, mark: pagedata.MarkWaiting, card: "r1", answer: delivered,
			result: resultHeld, reason: refusal.Waiting, left: pagedata.HeldWaiting},
		{name: "a wait in the terminal follows the request it names", mode: modeDecline, request: "r1", mark: pagedata.MarkWaiting, answer: delivered,
			result: resultHeld, reason: refusal.Waiting, left: pagedata.HeldWaiting},

		{name: "the session is busy", mode: modeDecline, request: "r1", mark: pagedata.MarkWaiting, card: "r1",
			answer: niwarun.Answer{Outcome: niwarun.Refused, Reason: "busy"},
			call:   "/ws s1 heron", result: resultHeld, left: pagedata.HeldWaiting},
		{name: "another command has the session's lock", mode: modeInterrupt, mark: pagedata.MarkWorking,
			answer: niwarun.Answer{Outcome: niwarun.Refused, Reason: "concurrency"},
			call:   "interrupt /ws s1 heron", result: resultHeld, left: pagedata.HeldWaiting},
		{name: "niwa refuses it", mode: modeInterrupt, mark: pagedata.MarkWorking,
			answer: niwarun.Answer{Outcome: niwarun.Refused, Reason: "transcript-gone"},
			call:   "interrupt /ws s1 heron", result: resultRefused, reason: "transcript-gone", left: pagedata.HeldReturned},
		{name: "niwa refuses the decline", mode: modeDecline, request: "r1", mark: pagedata.MarkWaiting, card: "r1",
			answer: niwarun.Answer{Outcome: niwarun.Refused, Reason: "transcript-gone"},
			call:   "/ws s1 heron", result: resultRefused, reason: "transcript-gone", left: pagedata.HeldReturned},
		{name: "niwa's answer can't be read", mode: modeDecline, request: "r1", mark: pagedata.MarkWaiting, card: "r1",
			answer: niwarun.Answer{Outcome: niwarun.Unreadable},
			call:   "/ws s1 heron", result: resultUnreadable, left: pagedata.HeldReturned},
		{name: "the session is gone", mode: modeInterrupt, mark: pagedata.MarkGone, answer: delivered,
			result: resultRefused, reason: refusal.SessionGone, left: pagedata.HeldReturned},
	} {
		t.Run(c.name, func(t *testing.T) {
			niwa := &messenger{answer: c.answer}
			srv, st := storeServer(t, openData(t), niwa)
			srv.SetMarks(markedAs(c.mark))
			reqs := &requests{}
			if c.card != "" {
				reqs.card = &pagedata.Card{ID: c.card, Tool: "Bash", Text: "make release"}
			}
			if c.asks != "" {
				reqs.question = &pagedata.Question{ID: c.asks}
			}
			srv.SetRequests(reqs)
			var log strings.Builder
			srv.SetLog(&log)
			id := holdText(t, st, "heron")

			rec := press(t, srv, "d1", id, c.mode, c.request)
			got := acted(t, rec)
			if got.Result != c.result || got.Reason != c.reason || got.RequestDeclined != c.declined {
				t.Errorf("answer %s, want %s %q with request_declined %v", rec.Body.String(), c.result, c.reason, c.declined)
			}
			var want []string
			if c.call != "" {
				want = []string{c.call}
			}
			if !slices.Equal(niwa.calls, want) {
				t.Errorf("retask calls %q, want %q", niwa.calls, want)
			}
			if c.declined != (len(reqs.declined) == 1) {
				t.Errorf("declined %q", reqs.declined)
			}
			m := st.All()["d1"]
			if m.State != c.left || m.Text != "heron" {
				t.Errorf("it left %+v, want %s", m, c.left)
			}
			if c.left != pagedata.HeldReturned && m.ID != id {
				t.Errorf("the message's id is %s now, want %s", m.ID, id)
			}
			if strings.Contains(rec.Body.String()+log.String(), "heron") {
				t.Errorf("the text is in the answer %s or the log %q", rec.Body.String(), log.String())
			}
		})
	}
}

// opensWhileRead marks the session, and has request r2 open during the last read a
// send makes. The first tells whether the session is gone.
type opensWhileRead struct {
	markedAs
	reqs  *requests
	reads int
}

func (m *opensWhileRead) Read(ts []tasks.Task) []marks.Mark {
	if m.reads++; m.reads == 2 {
		m.reqs.card = &pagedata.Card{ID: "r2", Tool: "Bash", Text: "make release"}
	}
	return m.markedAs.Read(ts)
}

// A request that opens while bunki-core reads the session's mark isn't declined by a
// press that was for something else.
func TestSendHeldMeetsARequestThatOpensMeanwhile(t *testing.T) {
	for _, c := range []struct{ mode, request, mark string }{
		{modeDecline, "r1", pagedata.MarkWaiting},
		{modeDecline, "", pagedata.MarkWaiting},
		{modeInterrupt, "", pagedata.MarkWorking},
	} {
		t.Run(c.mode+" "+c.request, func(t *testing.T) {
			niwa := &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
			srv, st := storeServer(t, openData(t), niwa)
			reqs := &requests{}
			if c.request != "" {
				reqs.card = &pagedata.Card{ID: c.request, Tool: "Bash", Text: "make test"}
			}
			srv.SetRequests(reqs)
			opens := &opensWhileRead{markedAs: markedAs(c.mark), reqs: reqs}
			srv.SetMarks(opens)
			got := acted(t, press(t, srv, "d1", holdText(t, st, "heron"), c.mode, c.request))
			if got.Result != resultHeld || got.Reason != refusal.Waiting {
				t.Errorf("answer %+v, want held", got)
			}
			if opens.reads != 2 {
				t.Errorf("the mark was read %d times, want 2", opens.reads)
			}
			if m := st.All()["d1"]; m.State != pagedata.HeldWaiting || len(niwa.calls) != 0 || len(reqs.declined) != 0 {
				t.Errorf("the message is %+v, with retask calls %q and declined %q", m, niwa.calls, reqs.declined)
			}
		})
	}
}

// A message whose file can't be marked as being sent isn't sent, and waits on.
func TestSendHeldNotKeptSendsNothing(t *testing.T) {
	niwa := &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
	root := filepath.Join(t.TempDir(), "data")
	dir, err := appdata.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dir.Close() })
	srv, st := storeServer(t, dir, niwa)
	var log strings.Builder
	srv.SetLog(&log)
	id := holdText(t, st, "heron")
	folder := filepath.Join(root, "held")
	if err := os.Chmod(folder, 0o500); err != nil { //nolint:gosec // a folder
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(folder, 0o700) }() //nolint:gosec // a folder
	rec := press(t, srv, "d1", id, modeInterrupt, "")
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), reasonHeldNotKept) {
		t.Errorf("answer %d %s, want 500 and %s", rec.Code, rec.Body.String(), reasonHeldNotKept)
	}
	if strings.Contains(rec.Body.String()+log.String(), "heron") {
		t.Errorf("the text is in the answer %s or the log %q", rec.Body.String(), log.String())
	}
	if m := st.All()["d1"]; m.ID != id || m.State != pagedata.HeldWaiting || len(niwa.calls) != 0 {
		t.Errorf("the message is %+v, with retask calls %q", m, niwa.calls)
	}
}

// Only a message this session holds, and only while it waits. Each other id gets a
// 404, and nothing changes.
func TestSendHeldTakesOnlyTheSessionsOwnWaitingMessage(t *testing.T) {
	niwa := &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
	srv, st := storeServer(t, openData(t), niwa)
	var log strings.Builder
	srv.SetLog(&log)
	other := heldTask1
	other.ID, other.SessionID, other.Target = "d2", "s2", "s2"
	theirs, err := st.Hold(other, "plover")
	if err != nil {
		t.Fatal(err)
	}
	back, err := st.HandBack(heldTask1, "egret")
	if err != nil {
		t.Fatal(err)
	}
	withdrawn := holdText(t, st, "avocet")
	if _, err := st.WithdrawMessage("d1", withdrawn); err != nil {
		t.Fatal(err)
	}
	holdText(t, st, "heron")
	before := st.Both()

	for name, message := range map[string]string{
		"nobody's":            strings.Repeat("0", 32),
		"another session's":   theirs.ID,
		"one handed back":     back.ID,
		"one taken back":      withdrawn,
		"no message's at all": "x",
	} {
		for _, mode := range []string{modeInterrupt, modeDecline} {
			rec := press(t, srv, "d1", message, mode, "")
			if rec.Code != 404 {
				t.Errorf("%s, %s: %d %s, want 404", name, mode, rec.Code, rec.Body.String())
			}
			for _, text := range []string{"heron", "plover", "egret", "avocet"} {
				if strings.Contains(rec.Body.String()+log.String(), text) {
					t.Errorf("%s: %q is in the answer or the log", name, text)
				}
			}
		}
	}
	if len(niwa.calls) != 0 {
		t.Errorf("retask calls %q, want none", niwa.calls)
	}
	if after := st.Both(); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Errorf("the messages are %+v, want %+v", after, before)
	}
}

func TestSendHeldRefusesBadRequests(t *testing.T) {
	niwa := &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
	srv, st := storeServer(t, openData(t), niwa)
	path := "/api/tasks/d1/held/" + holdText(t, st, "heron") + "/send"
	for _, body := range []string{"", "{}", `{"mode":"now"}`, `{"mode":"hold"}`, `{"mode":"decline","request":7}`} {
		if rec := send(t, srv.Handler(), "POST", path, body, acting); rec.Code != 400 {
			t.Errorf("%q: %d, want 400", body, rec.Code)
		}
	}
	if rec := send(t, srv.Handler(), "POST", path, `{"mode":"interrupt"}`, nil); rec.Code != 403 {
		t.Errorf("without the credential: %d, want 403", rec.Code)
	}
	if m := st.All()["d1"]; len(niwa.calls) != 0 || m.State != pagedata.HeldWaiting {
		t.Errorf("retask calls %q, and the message is %+v", niwa.calls, m)
	}
	none := testServer(nil, &source{}, &conversations{}, niwa)
	if rec := send(t, none.Handler(), "POST", path, `{"mode":"interrupt"}`, acting); rec.Code != 404 {
		t.Errorf("with nothing held: %d, want 404", rec.Code)
	}
}

// A second press for a message, while the first is on its way and after it, sends
// nothing. By the time niwa has the message its file says it's being sent, so a
// bunki-core that ends there hands it back at the next start.
func TestSendHeldTwiceSendsOnce(t *testing.T) {
	niwa := newSlowNiwa(niwarun.Answer{Outcome: niwarun.Delivered})
	dir := openData(t)
	srv, st := storeServer(t, dir, niwa)
	id := holdText(t, st, "heron")
	first := make(chan *httptest.ResponseRecorder, 1)
	go func() { first <- press(t, srv, "d1", id, modeInterrupt, "") }()
	<-niwa.entered

	if rec := press(t, srv, "d1", id, modeInterrupt, ""); rec.Code != 409 || !strings.Contains(rec.Body.String(), `"sending"`) {
		t.Errorf("while it's being sent: %d %s, want 409 and sending", rec.Code, rec.Body.String())
	}
	niwa.sentOnce(t, "interrupt heron", "a second press while the first is on its way")
	data, err := dir.ReadFile("held/d1.json", 1<<20)
	if err != nil || !strings.Contains(string(data), `"state":"sending"`) {
		t.Errorf("its file while niwa has it: %s, %v", data, err)
	}
	close(niwa.let)
	if got := acted(t, <-first); got.Result != resultDelivered {
		t.Errorf("the first press answers %+v", got)
	}
	if rec := press(t, srv, "d1", id, modeInterrupt, ""); rec.Code != 404 {
		t.Errorf("once it was delivered: %d %s, want 404", rec.Code, rec.Body.String())
	}
	niwa.sentOnce(t, "interrupt heron", "a press after the delivery")
}

// A bunki-core killed while niwa has the message finds it so at the next start.
func TestSendHeldCutOffIsHandedBackAtTheNextStart(t *testing.T) {
	niwa := newSlowNiwa(niwarun.Answer{Outcome: niwarun.Delivered})
	dir := openData(t)
	srv, st := storeServer(t, dir, niwa)
	id := holdText(t, st, "heron")
	ended := make(chan struct{})
	go func() { defer close(ended); press(t, srv, "d1", id, modeInterrupt, "") }()
	<-niwa.entered

	_, next := storeServer(t, dir, niwa)
	if m := next.All()["d1"]; m.State != pagedata.HeldReturned || m.Reason != held.ReasonUnreadable || m.Text != "heron" {
		t.Errorf("the next start has %+v, want it handed back", m)
	}
	close(niwa.let)
	<-ended
}

// Many windows press at once. One message goes.
func TestSendHeldFromManyWindowsAtOnce(t *testing.T) {
	niwa := newSlowNiwa(niwarun.Answer{Outcome: niwarun.Delivered})
	srv, st := storeServer(t, openData(t), niwa)
	id := holdText(t, st, "heron")
	const windows = 8
	codes := make(chan int, windows)
	start := make(chan struct{})
	for range windows {
		go func() {
			<-start
			codes <- press(t, srv, "d1", id, modeInterrupt, "").Code
		}()
	}
	close(start)
	<-niwa.entered
	for range windows - 1 {
		if code := <-codes; code != 409 {
			t.Errorf("a press beside the first gets %d, want 409", code)
		}
	}
	close(niwa.let)
	if code := <-codes; code != 200 {
		t.Errorf("the first press gets %d, want 200", code)
	}
	niwa.sentOnce(t, "interrupt heron", "presses from many windows at once")
}

// Text held while the message is on its way waits on as a message of its own after a
// delivery, and comes back with it after a refusal.
func TestTextHeldDuringASendIsKept(t *testing.T) {
	for _, c := range []struct {
		answer      niwarun.Answer
		state, text string
	}{
		{niwarun.Answer{Outcome: niwarun.Delivered}, pagedata.HeldWaiting, "egret"},
		{niwarun.Answer{Outcome: niwarun.Refused, Reason: "busy"}, pagedata.HeldWaiting, "heron\n\negret"},
		{niwarun.Answer{Outcome: niwarun.Refused, Reason: "transcript-gone"}, pagedata.HeldReturned, "heron\n\negret"},
	} {
		t.Run(string(c.answer.Outcome)+" "+c.answer.Reason, func(t *testing.T) {
			niwa := newSlowNiwa(c.answer)
			srv, st := storeServer(t, openData(t), niwa)
			id := holdText(t, st, "heron")
			ended := make(chan struct{})
			go func() { defer close(ended); press(t, srv, "d1", id, modeInterrupt, "") }()
			<-niwa.entered
			holdText(t, st, "egret")
			close(niwa.let)
			<-ended
			if m := st.All()["d1"]; m.State != c.state || m.Text != c.text || m.Pending != "" {
				t.Errorf("it left %+v, want %q, %s", m, c.text, c.state)
			}
		})
	}
}

// A stop of bunki-core that cuts the send short hands the message back, and one that
// came first leaves it waiting for the next start.
func TestSendHeldWhileBunkiStops(t *testing.T) {
	niwa := newSlowNiwa(niwarun.Answer{Outcome: niwarun.Delivered})
	srv, st := storeServer(t, openData(t), niwa)
	id := holdText(t, st, "heron")
	ended := make(chan ActResult, 1)
	go func() { ended <- acted(t, press(t, srv, "d1", id, modeInterrupt, "")) }()
	<-niwa.entered
	srv.StopRuns(time.Millisecond)
	if got := <-ended; got.Result != resultUnreadable {
		t.Errorf("answer %+v", got)
	}
	if m := st.All()["d1"]; m.State != pagedata.HeldReturned || m.Reason != held.ReasonUnreadable || m.Text != "heron" {
		t.Errorf("it left %+v, want it handed back", m)
	}

	id = holdText(t, st, "egret")
	if got := acted(t, press(t, srv, "d1", id, modeInterrupt, "")); got.Result != resultHeld {
		t.Errorf("after the stop: %+v, want held", got)
	}
	if m := st.Both()["d1"].Held; m.State != pagedata.HeldWaiting || m.Text != "egret" || len(niwa.asked()) != 1 {
		t.Errorf("after the stop it's %+v, with retask calls %q", m, niwa.asked())
	}
}

// The same for a session bunki runs itself.
func TestSendHeldToAnOwnSession(t *testing.T) {
	no := func(r hostlib.Reason) error { return &hostlib.Refusal{Reason: r} }
	for _, c := range []struct {
		name    string
		mode    string
		open    string // "request" or "question"
		another bool   // the press names another one than is open
		unnamed bool   // the press names none
		working bool
		state   sessions.State
		err     error
		call    string
		result  string
		reason  string
		left    string
	}{
		{name: "interrupts a turn", mode: modeInterrupt, working: true, call: "interrupt", result: resultDelivered, left: pagedata.HeldDelivered},
		{name: "declines the request it names", mode: modeDecline, open: "request", working: true, call: "decline", result: resultDelivered, left: pagedata.HeldDelivered},
		{name: "declines the question it names", mode: modeDecline, open: "question", working: true, call: "decline", result: resultDelivered, left: pagedata.HeldDelivered},
		{name: "nothing is open any more, and the turn has ended", mode: modeDecline, another: true, call: "message", result: resultDelivered, left: pagedata.HeldDelivered},
		{name: "nothing is open any more, and it works", mode: modeDecline, another: true, working: true, result: resultHeld, left: pagedata.HeldWaiting},
		{name: "an interrupt meets a request", mode: modeInterrupt, open: "request", working: true, result: resultHeld, reason: refusal.Waiting, left: pagedata.HeldWaiting},
		{name: "an interrupt meets a question", mode: modeInterrupt, open: "question", working: true, result: resultHeld, reason: refusal.Waiting, left: pagedata.HeldWaiting},
		{name: "another request is open", mode: modeDecline, open: "request", another: true, working: true, result: resultHeld, reason: refusal.Waiting, left: pagedata.HeldWaiting},
		{name: "another question is open", mode: modeDecline, open: "question", another: true, working: true, result: resultHeld, reason: refusal.Waiting, left: pagedata.HeldWaiting},
		{name: "a decline that names nothing meets a request", mode: modeDecline, open: "request", unnamed: true, working: true, result: resultHeld, reason: refusal.Waiting, left: pagedata.HeldWaiting},
		{name: "a decline that names nothing meets a question", mode: modeDecline, open: "question", unnamed: true, working: true, result: resultHeld, reason: refusal.Waiting, left: pagedata.HeldWaiting},
		{name: "its process is starting", mode: modeInterrupt, err: no(sessions.ReasonStarting), call: "interrupt", result: resultHeld, left: pagedata.HeldWaiting},
		{name: "it has finished", mode: modeInterrupt, state: sessions.Finished, result: resultRefused, reason: refusal.OwnFinished, left: pagedata.HeldReturned},
		{name: "it finished just now", mode: modeInterrupt, err: no(sessions.ReasonFinished), call: "interrupt", result: resultRefused, reason: refusal.OwnFinished, left: pagedata.HeldReturned},
		{name: "the send fails", mode: modeInterrupt, err: errors.New("pipe"), call: "interrupt", result: resultUnreadable, left: pagedata.HeldReturned},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newOwnStage(t)
			var log strings.Builder
			s.srv.SetLog(&log)
			id := holdText(t, s.st, "heron")
			request := ""
			switch c.open {
			case "request":
				request = s.request(t)
			case "question":
				s.hosted.Viewed(permreq.View{Workspace: "/ws", Task: "d1", Window: "w", Word: 1, Open: true})
				s.ask(child.Request{ID: "theirs", Tool: "AskUserQuestion", Question: true, Input: json.RawMessage(
					`{"questions":[{"question":"Which?","header":"Pick","options":[{"label":"A","description":"a"},{"label":"B","description":"b"}],"multiSelect":false}]}`)})
				eventually(t, "the question", func() bool { return s.hosted.Question("d1") != nil })
				request = s.hosted.Question("d1").ID
			}
			if c.another {
				request = "another"
			}
			if c.unnamed {
				request = ""
			}
			s.m.own.Working, s.m.err = c.working, c.err
			if c.state != "" {
				s.m.own.State = c.state
			}
			rec := press(t, s.srv, "d1", id, c.mode, request)
			got := acted(t, rec)
			if got.Result != c.result || got.Reason != c.reason {
				t.Errorf("answer %s, want %s %q", rec.Body.String(), c.result, c.reason)
			}
			var want []string
			if c.call != "" {
				want = []string{c.call + " s1 heron"}
			}
			if asked := s.m.asked(); !slices.Equal(asked, want) {
				t.Errorf("the manager was asked %q, want %q", asked, want)
			}
			if m := s.st.All()["d1"]; m.State != c.left || m.Text != "heron" {
				t.Errorf("it left %+v, want %s", m, c.left)
			}
			if strings.Contains(rec.Body.String()+log.String(), "heron") {
				t.Errorf("the text is in the answer %s or the log %q", rec.Body.String(), log.String())
			}
		})
	}
}
