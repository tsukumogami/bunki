package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/sessions"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// fakeManager has one session, and records what it's asked.
type fakeManager struct {
	mu    sync.Mutex
	own   sessions.Session
	sent  sessions.Sent
	err   error
	calls []string
	// block, when set, holds up every send until it's closed.
	block chan struct{}
	// look, when set, is run by every look for a session, before it's answered.
	look func()
}

func (m *fakeManager) ByDispatch(id hostlib.DispatchID) (sessions.Session, bool) {
	if m.look != nil {
		m.look()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if id != m.own.DispatchID {
		return sessions.Session{}, false
	}
	return m.own, true
}

func (m *fakeManager) Has(id hostlib.SessionID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return id == m.own.ID
}

func (m *fakeManager) call(act string, id hostlib.SessionID, text string) (sessions.Sent, error) {
	m.mu.Lock()
	m.calls = append(m.calls, act+" "+string(id)+" "+text)
	sent, err, block := m.sent, m.err, m.block
	m.mu.Unlock()
	if block != nil {
		<-block
	}
	return sent, err
}

func (m *fakeManager) Message(_ context.Context, id hostlib.SessionID, text string) error {
	_, err := m.call("message", id, text)
	return err
}

func (m *fakeManager) DeclineAndSend(_ context.Context, id hostlib.SessionID, text string) (sessions.Sent, error) {
	return m.call("decline", id, text)
}

func (m *fakeManager) InterruptAndSend(_ context.Context, id hostlib.SessionID, text string) (sessions.Sent, error) {
	return m.call("interrupt", id, text)
}

func (m *fakeManager) asked() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.calls)
}

func (m *fakeManager) turnEnds() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.own.Working = false
}

// ownStage is a hostedStage whose d1 the manager has, idle, with a held store.
// Nothing of it may reach niwa.
type ownStage struct {
	*hostedStage
	m    *fakeManager
	st   *held.Store
	niwa *messenger
}

func newOwnStage(t *testing.T) *ownStage {
	t.Helper()
	// The store first: the last server made has the credential.
	_, st := storeServer(t, openData(t), nil)
	s := &ownStage{
		hostedStage: newHostedStage(t), st: st,
		niwa: &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}},
		m:    &fakeManager{own: sessions.Session{ID: "s1", DispatchID: "d1", Workspace: "/ws", State: sessions.Running}},
	}
	s.srv.messenger = s.niwa
	s.srv.SetHeld(st)
	s.srv.SetManager(s.m)
	t.Cleanup(func() {
		if len(s.niwa.calls) != 0 {
			t.Errorf("niwa was given %q", s.niwa.calls)
		}
	})
	return s
}

// request has d1 ask a person something, and gives the card's id.
func (s *ownStage) request(t *testing.T) string {
	t.Helper()
	s.hosted.Viewed(permreq.View{Workspace: "/ws", Task: "d1", Window: "w", Word: 1, Open: true})
	s.ask(bash("make"))
	eventually(t, "the card", func() bool { return s.hosted.Card("d1") != nil })
	return s.hosted.Card("d1").ID
}

// post sends text to d1 as the page does.
func (s *ownStage) post(t *testing.T, mode, text string) ActResult {
	t.Helper()
	rec := send(t, s.h, "POST", "/api/tasks/d1/messages", fmt.Sprintf(`{"text":%q,"mode":%q}`, text, mode), acting)
	var got ActResult
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got.Declined == nil {
		t.Errorf("%s: %d %s", mode, rec.Code, rec.Body.String())
	}
	return got
}

// Where a message to a session bunki runs goes, by the mode, a request that's open,
// the turn, and a message held before it, which stays held whatever happens.
func TestAMessageToASessionBunkiRunsItself(t *testing.T) {
	for _, c := range []struct {
		mode                   string
		open, working, holding bool
		call                   string // "" when the text is held
	}{
		{mode: modeNow, call: "message"},
		{mode: modeDecline, call: "message"},
		{mode: modeInterrupt, call: "interrupt"},
		{mode: modeHold},
		{mode: modeNow, working: true},
		{mode: modeDecline, working: true},
		{mode: modeInterrupt, working: true, call: "interrupt"},
		{mode: modeNow, open: true, working: true, call: "decline"},
		{mode: modeDecline, open: true, working: true, call: "decline"},
		{mode: modeInterrupt, open: true, working: true},
		{mode: modeInterrupt, open: true},
		{mode: modeNow, open: true, call: "decline"},
		{mode: modeHold, open: true, working: true},
		{mode: modeNow, holding: true},
		{mode: modeDecline, holding: true, call: "message"},
		{mode: modeInterrupt, holding: true, working: true, call: "interrupt"},
		{mode: modeNow, open: true, holding: true, working: true, call: "decline"},
		{mode: modeDecline, open: true, holding: true, working: true, call: "decline"},
		{mode: modeInterrupt, open: true, holding: true, working: true},
		{mode: modeHold, open: true, holding: true, working: true},
	} {
		t.Run(fmt.Sprintf("%s, open %v, working %v, holding %v", c.mode, c.open, c.working, c.holding), func(t *testing.T) {
			s := newOwnStage(t)
			s.m.own.Working = c.working
			id := ""
			if c.open {
				id = s.request(t)
			}
			waiting := ""
			if c.holding {
				if got := s.post(t, modeHold, "earlier"); got.Result != resultHeld {
					t.Fatalf("%+v", got)
				}
				waiting = "earlier"
			}
			got, want := s.post(t, c.mode, "heron"), []string(nil)
			if c.call == "" {
				waiting = strings.TrimPrefix(waiting+"\n\nheron", "\n\n")
				if got.Result != resultHeld {
					t.Errorf("answer %+v, want held", got)
				}
			} else {
				want = []string{c.call + " s1 heron"}
				if got.Result != resultDelivered || got.Sentence != "" {
					t.Errorf("answer %+v, want delivered", got)
				}
			}
			if asked := s.m.asked(); !slices.Equal(asked, want) {
				t.Errorf("the manager was asked %q, want %q", asked, want)
			}
			if m := s.st.All()["d1"]; m.Text != waiting || waiting != "" && m.State != pagedata.HeldWaiting {
				t.Errorf("held %+v, want %q", m, waiting)
			}
			// The manager declines it, which this one doesn't.
			if card := s.hosted.Card("d1"); c.open && (card == nil || card.ID != id) {
				t.Errorf("the card is %+v, want the server to leave it", card)
			}
		})
	}

	t.Run("niwa doesn't list it", func(t *testing.T) {
		s := newOwnStage(t)
		s.list.sessions = nil
		if got := s.post(t, modeNow, "heron"); got.Result != resultDelivered || !slices.Equal(s.m.asked(), []string{"message s1 heron"}) {
			t.Errorf("answer %+v, and the manager was asked %q", got, s.m.asked())
		}
	})

	t.Run("it's marked as gone", func(t *testing.T) {
		s := newOwnStage(t)
		s.srv.SetMarks(markedAs(pagedata.MarkGone))
		if got := s.post(t, modeNow, "heron"); got.Result != resultDelivered || !slices.Equal(s.m.asked(), []string{"message s1 heron"}) {
			t.Errorf("answer %+v, and the manager was asked %q", got, s.m.asked())
		}
	})

	s := newHostedStage(t)
	niwa := &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
	s.srv.messenger = niwa
	if rec := send(t, s.h, "POST", "/api/tasks/d2/messages", `{"text":"heron","mode":"now"}`, acting); rec.Code != 200 || len(niwa.calls) != 1 {
		t.Errorf("a message to niwa's own session got %d %s and niwa ran %q", rec.Code, rec.Body.String(), niwa.calls)
	}
}

// What the page is told of what came of a send. Only a refusal says nothing was
// sent.
func TestWhatAnOwnSessionsSendAnswers(t *testing.T) {
	no := func(r hostlib.Reason) error { return &hostlib.Refusal{Reason: r} }
	for _, c := range []struct {
		name     string
		sent     sessions.Sent
		err      error
		result   string
		reason   string
		sentence string
		declined bool
	}{
		{"declined", sessions.Sent{Declined: true}, nil, resultDelivered, "", "", true},
		{"declined, the turn goes on", sessions.Sent{Declined: true, Behind: true}, nil, resultDelivered, "",
			"The request was declined, but the turn hasn't stopped yet. Your message comes after it.", true},
		{"the turn goes on", sessions.Sent{Behind: true}, nil, resultDelivered, "",
			"The turn hasn't stopped yet. Your message comes after it.", false},
		{"declined and not sent", sessions.Sent{}, fmt.Errorf("%w: %w", sessions.ErrDeclinedNotSent, errors.New("pipe")), resultUnreadable, "",
			"The request was declined, but bunki can't tell whether your message arrived. Check the conversation before you send it again.", true},
		{"it fails", sessions.Sent{}, errors.New("pipe"), resultUnreadable, "",
			"bunki can't tell whether your message arrived. Check the conversation before you send it again.", false},
		{"it stopped", sessions.Sent{}, no(sessions.ReasonNotRunning), resultRefused, "own-stopped",
			"This session isn't running, so it can't take messages. Nothing was sent.", false},
		{"it ended", sessions.Sent{}, no(sessions.ReasonFinished), resultRefused, "own-finished",
			"This session has ended, so it can't take messages. Nothing was sent.", false},
		{"it was removed", sessions.Sent{}, no(sessions.ReasonRemoved), resultRefused, "own-removed",
			"This session was removed, so it can't take messages. Nothing was sent.", false},
		{"another refusal", sessions.Sent{}, no(sessions.ReasonUnknown), resultRefused, "own-session",
			"bunki can't reach this session. Nothing was sent.", false},
		{"it still starts", sessions.Sent{}, no(sessions.ReasonStarting), resultHeld, "", "", false},
		{"bunki is quitting", sessions.Sent{}, no(sessions.ReasonQuitting), resultHeld, "", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newOwnStage(t)
			s.m.sent, s.m.err = c.sent, c.err
			got := s.post(t, modeInterrupt, "heron")
			if got.Result != c.result || got.Reason != c.reason || got.Sentence != c.sentence || got.RequestDeclined != c.declined {
				t.Errorf("answer %+v", got)
			}
			if n := len(s.st.All()); (n == 1) != (c.result == resultHeld) {
				t.Errorf("%d messages are held", n)
			}
		})
	}
}

// A text that opens with a command is refused in every mode, with nothing held and
// nothing declined.
func TestAnOwnSessionTakesNoCommand(t *testing.T) {
	s := newOwnStage(t)
	card := s.request(t)
	for _, mode := range []string{modeNow, modeDecline, modeInterrupt, modeHold} {
		for _, text := range []string{"/clear", "/compact", " \n\t/clear now", "/compact\nkeep the plan"} {
			if got := s.post(t, mode, text); got.Result != resultRefused || got.Reason != refusal.OwnCommand || got.RequestDeclined {
				t.Errorf("%s %q: %+v", mode, text, got)
			}
		}
	}
	if len(s.m.calls) != 0 || len(s.st.All()) != 0 {
		t.Errorf("the session was given %q, and %v is held", s.m.calls, s.st.All())
	}
	if now := s.hosted.Card("d1"); now == nil || now.ID != card {
		t.Errorf("the open request became %+v", now)
	}
	// niwa lets these through, so bunki does too.
	for _, text := range []string{"/Clear", "/cleared", "/clear,", "say /clear"} {
		if got := s.post(t, modeHold, text); got.Result != resultHeld {
			t.Errorf("%q: %+v", text, got)
		}
	}
}

// A session with no process takes no message, in any mode.
func TestAMessageToAnOwnSessionWithNoProcess(t *testing.T) {
	for state, reason := range map[sessions.State]string{
		sessions.Stopped: "own-stopped", sessions.Finished: "own-finished", sessions.Removed: "own-removed",
	} {
		for _, mode := range []string{modeNow, modeInterrupt, modeDecline, modeHold} {
			s := newOwnStage(t)
			s.m.own.State = state
			if got := s.post(t, mode, "heron"); got.Result != resultRefused || got.Reason != reason || !strings.HasSuffix(got.Sentence, " Nothing was sent.") {
				t.Errorf("%v, %s: %+v", state, mode, got)
			}
			if len(s.m.asked()) != 0 || len(s.st.All()) != 0 {
				t.Errorf("%v, %s: asked %q, held %+v", state, mode, s.m.asked(), s.st.All())
			}
		}
	}
	s := newOwnStage(t)
	s.srv.manager = nil
	if got := s.post(t, modeHold, "heron"); got.Result != resultRefused || got.Reason != "own-session" {
		t.Errorf("with no manager: %+v", got)
	}
}

// A send that hangs when bunki-core stops is answered as one nobody can tell of,
// and its text is kept for the next start as handed back.
func TestAnOwnSessionsSendCutShort(t *testing.T) {
	s := newOwnStage(t)
	s.m.block = make(chan struct{})
	defer close(s.m.block)
	got := make(chan ActResult, 1)
	go func() { got <- s.post(t, modeNow, "heron") }()
	eventually(t, "the send", func() bool { return len(s.m.asked()) == 1 })
	s.srv.StopRuns(time.Millisecond)
	if r := <-got; r.Result != resultUnreadable || r.Sentence != OwnUnsureSentence {
		t.Errorf("answer %+v", r)
	}
	m := s.st.All()["d1"]
	if m.State != pagedata.HeldReturned || m.Reason != held.ReasonUnreadable || m.Text != "heron" {
		t.Errorf("kept %+v", m)
	}
	if got := s.srv.heldEntry("d1", m); got.Sentence != OwnUnsureSentence {
		t.Errorf("the page reads %q", got.Sentence)
	}
	if got := s.srv.heldEntry("d2", m); got.Sentence != HeldReturnedUnreadable {
		t.Errorf("of niwa's session it reads %q", got.Sentence)
	}
}

// The loop delivers a held message to the session's process once its turn has
// ended and it asks nothing.
func TestAHeldMessageReachesAnOwnSession(t *testing.T) {
	s := newOwnStage(t)
	s.m.own.Working = true
	s.request(t)
	s.post(t, modeHold, "heron")
	loop := &held.Deliverer{
		Store: s.st, Niwa: s.niwa, RunsItself: s.srv.RunsItself, Own: s.srv, Begin: s.srv.BeginRun,
		Tasks: func(context.Context) ([]tasks.Task, bool) { return nil, true },
	}
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() { loop.Run(ctx); close(ended) }()
	defer func() { cancel(); <-ended }()

	ready := func(want bool) {
		t.Helper()
		if ok, refused := s.srv.OwnReady(ctx, "d1"); ok != want || refused != "" {
			t.Errorf("ready is %v %q, want %v", ok, refused, want)
		}
	}
	ready(false)
	s.m.turnEnds()
	ready(false) // the request is still open
	if got := s.m.asked(); len(got) != 0 {
		t.Errorf("the manager was asked %q too early", got)
	}
	s.hosted.Refuse("d1", permreq.WhyInterrupted, false)
	ready(true)
	eventually(t, "the delivery", func() bool { return s.st.All()["d1"].State == pagedata.HeldDelivered })
	if got := s.m.asked(); !slices.Equal(got, []string{"message s1 heron"}) {
		t.Errorf("the manager was asked %q", got)
	}
}

// What a held message's send gives the loop.
func TestSendOwn(t *testing.T) {
	for _, c := range []struct {
		err  error
		want niwarun.Answer
	}{
		{nil, niwarun.Answer{Outcome: niwarun.Delivered}},
		{errors.New("pipe"), niwarun.Answer{Outcome: niwarun.Unreadable}},
		{&hostlib.Refusal{Reason: sessions.ReasonStarting}, niwarun.Answer{Outcome: niwarun.Refused, Reason: "busy"}},
		{&hostlib.Refusal{Reason: sessions.ReasonQuitting}, niwarun.Answer{Outcome: niwarun.Refused, Reason: "busy"}},
		{&hostlib.Refusal{Reason: sessions.ReasonNotRunning}, niwarun.Answer{Outcome: niwarun.Refused, Reason: refusal.OwnStopped}},
	} {
		s := newOwnStage(t)
		s.m.err = c.err
		if got := s.srv.SendOwn(t.Context(), "d1", "heron"); got.Outcome != c.want.Outcome || got.Reason != c.want.Reason {
			t.Errorf("%v: %+v, want %+v", c.err, got, c.want)
		}
	}
}

// A stop ends the sessions' processes while messages may still be on their way. One
// that finds its session stopped by that waits for the next start, and isn't given
// back as one the session can't take.
func TestAMessageWhileBunkiStops(t *testing.T) {
	s := newOwnStage(t)
	ctx, stop := context.WithCancel(context.Background())
	s.srv.HTTPServer(ctx)
	s.m.own.State = sessions.Stopped
	if ready, refused := s.srv.OwnReady(context.Background(), "d1"); ready || refused != refusal.OwnStopped {
		t.Errorf("before the stop: ready %v, refused %q", ready, refused)
	}
	stop()
	if ready, refused := s.srv.OwnReady(context.Background(), "d1"); ready || refused != "" {
		t.Errorf("the loop is told ready %v, refused %q", ready, refused)
	}
	if got := s.srv.SendOwn(context.Background(), "d1", "heron"); got.Outcome != niwarun.Refused || got.Reason != reasonBusy {
		t.Errorf("the held message's send gave %+v", got)
	}
	if got := s.post(t, modeNow, "heron"); got.Result != resultHeld {
		t.Errorf("the page is told %+v", got)
	}
	if m := s.st.All()["d1"]; m.State != pagedata.HeldWaiting || m.Text != "heron" {
		t.Errorf("held %+v", m)
	}
	s.m.own.State = sessions.Finished
	if _, refused := s.srv.OwnReady(context.Background(), "d1"); refused != refusal.OwnFinished {
		t.Errorf("an ended session's message is refused with %q", refused)
	}
}

// served has s answer over a connection, as bunki-core does, until stop is called:
// then the context of every request under way has ended.
func (s *ownStage) served(t *testing.T) (post func(ctx context.Context, text string) <-chan string, stop func()) {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	life, stop := context.WithCancel(context.Background())
	srv := s.srv.HTTPServer(life)
	ended := make(chan struct{})
	go func() { _ = srv.Serve(ln); close(ended) }()
	t.Cleanup(func() {
		stop()
		if err := srv.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
		<-ended
	})
	return func(ctx context.Context, text string) <-chan string {
		got := make(chan string, 1)
		req, err := http.NewRequestWithContext(ctx, "POST", "http://"+ln.Addr().String()+"/api/tasks/d1/messages",
			strings.NewReader(fmt.Sprintf(`{"text":%q,"mode":"now"}`, text)))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = addr
		req.Header.Set("Origin", "http://"+addr)
		req.Header.Set(guard.CredentialHeader, cred)
		go func() {
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				got <- err.Error()
				return
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			got <- string(body)
		}()
		return got
	}, stop
}

// A stop ends the context of the request that brings a message. While its session is
// still being looked for, the text is kept all the same, also when that look never
// ends.
func TestAMessageStillLookingForItsSessionWhenBunkiStops(t *testing.T) {
	for _, hangs := range []bool{false, true} {
		t.Run(fmt.Sprintf("the look hangs %v", hangs), func(t *testing.T) {
			s := newOwnStage(t)
			s.srv.Tasks(context.Background()) // niwa lists it
			looking, look := make(chan struct{}, 9), make(chan struct{})
			found := sync.OnceFunc(func() { close(look) })
			defer found()
			s.m.look = func() { looking <- struct{}{}; <-look }
			post, stop := s.served(t)
			answer := post(t.Context(), "heron")
			<-looking
			stop()
			select {
			case <-looking: // again, since the request's own time is over
			case got := <-answer:
				t.Fatalf("the look ended with the request, and the page is told %q", got)
			}
			if !hangs {
				s.m.mu.Lock()
				s.m.own.State = sessions.Stopped // as the quit leaves it
				s.m.mu.Unlock()
				found()
			}
			if got := <-answer; !strings.Contains(got, `"held"`) {
				t.Errorf("the page is told %q", got)
			}
			if m := s.st.All()["d1"]; m.State != pagedata.HeldWaiting || m.Text != "heron" || m.SessionID != "s1" || m.Workspace != "/ws" {
				t.Errorf("held %+v", m)
			}
		})
	}
}

// A send that ends unsure once nobody waits for its answer hands the text back:
// bunki-core stops, but StopRuns hasn't been called yet, or the page went away.
func TestAnUnsureSendNobodyWaitsFor(t *testing.T) {
	for _, stops := range []bool{true, false} {
		t.Run(fmt.Sprintf("bunki stops %v", stops), func(t *testing.T) {
			s := newOwnStage(t)
			s.m.err, s.m.block = errors.New("pipe"), make(chan struct{})
			post, stop := s.served(t)
			page, leave := context.WithCancel(t.Context())
			defer leave()
			answer := post(page, "heron")
			eventually(t, "the send", func() bool { return len(s.m.asked()) == 1 })
			if stops {
				stop()
			} else {
				leave()
				<-answer
				time.Sleep(100 * time.Millisecond) // the server notices by itself
			}
			close(s.m.block)
			eventually(t, "the text", func() bool { return s.st.Both()["d1"].Returned.There() })
			if m := s.st.Both()["d1"].Returned; m.Text != "heron" || m.Reason != held.ReasonUnreadable {
				t.Errorf("handed back %+v", m)
			}
		})
	}
}

// postLeft is post by a page that has gone by the time d1 is looked for.
func (s *ownStage) postLeft(t *testing.T, mode, text string) {
	t.Helper()
	page, leave := context.WithCancel(t.Context())
	defer leave()
	s.m.look = leave
	req := httptest.NewRequestWithContext(page, "POST", "/api/tasks/d1/messages", strings.NewReader(fmt.Sprintf(`{"text":%q,"mode":%q}`, text, mode)))
	req.Host = addr
	req.Header.Set("Origin", "http://"+addr)
	req.Header.Set(guard.CredentialHeader, cred)
	s.h.ServeHTTP(httptest.NewRecorder(), req)
}

// A refusal nobody may read hands the text back, whether the session's process was
// gone when it was looked up or went after that. One whose process bunki's stop ended
// waits for the next start. A page that's there keeps its text itself.
func TestARefusalNobodyReads(t *testing.T) {
	notRunning := &hostlib.Refusal{Reason: sessions.ReasonNotRunning}
	for _, c := range []struct {
		name        string
		state       sessions.State
		err         error
		stops, left bool
		want        held.Kept // by state and reason
	}{
		{name: "gone before, the page left", state: sessions.Stopped, left: true,
			want: held.Kept{Returned: held.Message{Reason: refusal.OwnStopped}}},
		{name: "ended before, the page left", state: sessions.Finished, left: true,
			want: held.Kept{Returned: held.Message{Reason: refusal.OwnFinished}}},
		{name: "ended before, bunki stops", state: sessions.Finished, stops: true,
			want: held.Kept{Returned: held.Message{Reason: refusal.OwnFinished}}},
		{name: "gone since, the page left", state: sessions.Running, err: notRunning, left: true,
			want: held.Kept{Returned: held.Message{Reason: refusal.OwnStopped}}},
		{name: "gone since, bunki stops", state: sessions.Running, err: notRunning, stops: true,
			want: held.Kept{Held: held.Message{State: pagedata.HeldWaiting}}},
		{name: "gone since, the page is there", state: sessions.Running, err: notRunning},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newOwnStage(t)
			life, stop := context.WithCancel(context.Background())
			defer stop()
			s.srv.HTTPServer(life)
			s.m.own.State, s.m.err = c.state, c.err
			if c.stops {
				stop()
			}
			if c.left {
				s.postLeft(t, modeNow, "heron")
			} else {
				s.post(t, modeNow, "heron")
			}
			got := s.st.Both()["d1"]
			if got.Held.State != c.want.Held.State || got.Returned.Reason != c.want.Returned.Reason {
				t.Errorf("kept %+v", got)
			}
			if text := got.Held.Text + got.Returned.Text; (got.Held.There() || got.Returned.There()) && text != "heron" {
				t.Errorf("the text is %q", text)
			}
		})
	}
}

// The task list warns that a handed-back message of a session bunki runs itself may
// have arrived when any text in it may have, in whichever order they came back, and
// only then.
func TestAnOwnSessionsReturnedTextMayHaveArrived(t *testing.T) {
	unsure := func(s *ownStage, k held.Task) error { _, err := s.st.HandBack(k, "heron"); return err }
	refused := func(s *ownStage, k held.Task) error { return s.st.HandBackRefused(k, "egret", refusal.OwnStopped) }
	notGot := func(s *ownStage, k held.Task) error { return s.st.HandBackNotGot(k, []string{"stork"}, "") }
	type back = func(*ownStage, held.Task) error
	for _, c := range []struct {
		name     string
		back     []back
		want     bool
		sentence string
	}{
		{"unsure", []back{unsure}, true, OwnUnsureSentence},
		{"refused", []back{refused}, false, refusal.Sentence(refusal.OwnStopped)},
		{"never got", []back{notGot}, false, refusal.Sentence(refusal.OwnNotGot)},
		{"refused, then never got", []back{refused, notGot}, false, refusal.Sentence(refusal.OwnNotGot)},
		{"unsure, then refused", []back{unsure, refused}, true, OwnUnsureSentence},
		{"unsure, then never got", []back{unsure, notGot}, true, OwnUnsureSentence},
		{"never got, then unsure", []back{notGot, unsure}, true, OwnUnsureSentence},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newOwnStage(t)
			for _, back := range c.back {
				if err := back(s, s.srv.ownTask("d1", s.m.own.ID, s.m.own.Workspace)); err != nil {
					t.Fatal(err)
				}
			}
			got := s.srv.heldEntry("d1", s.st.Both()["d1"].Returned)
			if got.State != pagedata.HeldReturned || got.MayHaveArrived != c.want || got.Sentence != c.sentence {
				t.Errorf("the list has %+v", got)
			}
		})
	}
}

// A text that can't be kept when no page may be left is in the log, by its session
// and without its words.
func TestALostTextIsLogged(t *testing.T) {
	for name, lose := range map[string]func(*ownStage){
		"it can't be handed back": func(s *ownStage) { s.srv.handBack(held.Task{ID: "d1"}, "heron") },
		"it can't be held": func(s *ownStage) {
			s.list.sessions, s.m.own.Workspace = nil, "" // nobody knows its workspace
			s.postLeft(t, modeHold, "heron")
		},
		"it's refused, and can't be handed back": func(s *ownStage) {
			s.list.sessions = nil
			s.m.own.DispatchID = "d-other" // the manager doesn't have d1
			s.postLeft(t, modeHold, "heron")
		},
		"there's no room for it": func(s *ownStage) {
			release, err := s.st.Reserve("d1", held.MaxOnTheWay)
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			s.postLeft(t, modeNow, "heron")
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newOwnStage(t)
			var log strings.Builder
			s.srv.SetLog(&log)
			lose(s)
			if got := log.String(); !strings.Contains(got, "session d1 ") || strings.Contains(got, "heron") {
				t.Errorf("the log says %q", got)
			}
		})
	}
	t.Run("the page is there", func(t *testing.T) {
		s := newOwnStage(t)
		var log strings.Builder
		s.srv.SetLog(&log)
		s.list.sessions, s.m.own.Workspace = nil, ""
		if got := s.post(t, modeHold, "heron"); got.Result != resultRefused || log.Len() != 0 {
			t.Errorf("answer %+v, and the log says %q", got, log.String())
		}
	})
}

// What a process ended without getting is kept under the workspace as niwa's list
// writes it, which the next start reads it back by.
func TestHandBackUnsent(t *testing.T) {
	s := newOwnStage(t)
	s.srv.Tasks(context.Background())
	if err := s.srv.HandBackUnsent(sessions.Unsent{ID: "s1", DispatchID: "d1", Workspace: "/link/ws", Texts: []string{"heron"}}); err != nil {
		t.Error(err)
	}
	if m := s.st.All()["d1"]; m.Text != "heron" || m.Reason != refusal.OwnNotGot || m.Workspace != "/ws" || m.Name != "d1" {
		t.Errorf("kept %+v", m)
	}
	if err := s.srv.HandBackUnsent(sessions.Unsent{ID: "s2", DispatchID: "d-unlisted", Texts: []string{"heron"}}); err == nil {
		t.Error("a text that can't be kept went without a word")
	}
}

// An answer to a session bunki runs doesn't wait for niwa's listing.
func TestAnOwnSessionsAnswerNeedsNoListing(t *testing.T) {
	s := newOwnStage(t)
	id := s.request(t)
	s.list.sessions = nil
	s.answer(t, "d1", id, denyIt, 200, applied)
}
