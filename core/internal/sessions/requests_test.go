package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// asked is one permission request of a fake process.
type asked struct {
	slow  chan struct{} // when set, the reply isn't queued until it's closed
	reply chan child.Answer
}

// ask has the process raise a permission request, as child does: a reply that
// comes once the process has exited is dropped.
func (p *fakeProcess) ask(input string, slow chan struct{}) asked {
	return p.raise(child.Request{ID: "theirs", Turn: p.turn, Tool: "Bash", Input: json.RawMessage(input)}, slow)
}

func (p *fakeProcess) raise(req child.Request, slow chan struct{}) asked {
	a := asked{slow: slow, reply: make(chan child.Answer, 1)}
	ctx, end := context.WithCancelCause(context.Background())
	go func() {
		<-p.quit
		end(child.ErrExited)
	}()
	go func() {
		got := p.answer(ctx, req)
		if a.slow != nil {
			<-a.slow
		}
		p.mu.Lock()
		sent := !p.exited
		if sent {
			p.did = append(p.did, "reply")
		}
		p.mu.Unlock()
		got.Handed(sent)
		a.reply <- got
	}()
	return a
}

func (a asked) get(t *testing.T) child.Answer {
	t.Helper()
	select {
	case got := <-a.reply:
		return got
	case <-time.After(20 * time.Second):
		t.Fatal("no answer came")
		return child.Answer{}
	}
}

func (p *fakeProcess) order() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.did)
}

// says is the word of a window about a session, and later words are newer.
func (w *world) says(task, workspace string, open bool) {
	w.word++
	w.requests.Viewed(permreq.View{Workspace: workspace, Task: task, Window: "w", Word: w.word, Open: open})
}

// request has the latest process ask, and waits for the card.
func (w *world) request(s Session, input string) (asked, string) {
	w.t.Helper()
	task := string(s.DispatchID)
	w.says(task, "/work", true)
	a := w.procs.latest().ask(input, nil)
	var c *pagedata.Card
	eventually(w.t, "the card", func() bool { c = w.requests.Card(task); return c != nil })
	return a, c.ID
}

// ended are the outcomes and reasons the conversation shows.
func (w *world) ended(s Session) []string {
	var out []string
	for _, l := range w.requests.Lines(string(s.DispatchID)) {
		out = append(out, strings.TrimRight(l.Outcome+" "+l.Reason, " "))
	}
	return out
}

func (w *world) wantEnded(s Session, want ...string) {
	w.t.Helper()
	if got := w.ended(s); !slices.Equal(got, want) {
		w.t.Errorf("the requests ended %q, want %q", got, want)
	}
}

const ls = `{"command":"ls hunter2"}`

// Each act refuses what the session has open before it does anything to the
// process, says so in the log, and the line outlives the manager.
func TestAnActRefusesOpenRequests(t *testing.T) {
	for _, c := range []struct {
		name   string
		act    func(*manager, hostlib.SessionID) error
		reason permreq.Why
		told   string // part of what the session is told
		does   string // what the process is told after the reply
	}{
		{"interrupt", func(m *manager, id hostlib.SessionID) error { return m.Interrupt(context.Background(), id) }, permreq.WhyInterrupted, "interrupted", "Interrupt"},
		{"stop", func(m *manager, id hostlib.SessionID) error { return m.Stop(context.Background(), id) }, permreq.WhyStopped, "stopped", "End"},
		// A stop and an end share a reason: the session's state tells them apart.
		{"end", func(m *manager, id hostlib.SessionID) error { return m.End(context.Background(), id) }, permreq.WhyStopped, "ended", "End"},
		{"quit", func(m *manager, _ hostlib.SessionID) error { return m.Quit(context.Background()) }, permreq.WhyBunkiClosed, "stopped", "EndNow"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			m := w.open()
			s := w.start()
			p := w.procs.latest()
			a, _ := w.request(s, ls)
			b := p.ask(ls, nil)
			eventually(t, "the second request", func() bool { return w.requests.Changes() == 2 })
			acted := only(t, m).LastAct
			if err := c.act(m, s.ID); err != nil {
				t.Fatal(err)
			}
			for _, r := range []asked{a, b} {
				if got := r.get(t); got.Allow || got.ByPerson || !strings.Contains(got.Message, c.told) {
					t.Errorf("the session was told %+v", got)
				}
			}
			if got := p.order(); !slices.Equal(got, []string{"reply", "reply", c.does}) {
				t.Errorf("the process saw %q", got)
			}
			refused := "refused " + string(c.reason)
			w.wantEnded(s, refused, refused)
			if c.name == "quit" && !only(t, m).LastAct.Equal(acted) {
				t.Error("a refusal moved the person's last act")
			}

			// Two refusals at once may reach the log in either order.
			lines := func() []pagedata.Item {
				return slices.SortedFunc(slices.Values(w.requests.Lines(string(s.DispatchID))), func(a, b pagedata.Item) int { return strings.Compare(a.ID, b.ID) })
			}
			before := lines()
			w.restart()
			after := lines()
			if len(after) != 2 {
				t.Fatalf("a restart left %+v", after)
			}
			for i := range after {
				before[i].Text = "" // the log doesn't hold what was asked
				if !reflect.DeepEqual(after[i], before[i]) {
					t.Errorf("a restart made %+v of %+v", after[i], before[i])
				}
			}
			data, err := os.ReadFile(filepath.Join(w.path, logPath(s.ID)))
			if err != nil || strings.Contains(string(data), "hunter2") {
				t.Errorf("the log holds what was asked, or can't be read: %v", err)
			}
		})
	}
}

// A question the agent asked is refused as a permission request is, and what it
// asked stays out of the log.
func TestAnActRefusesAnOpenQuestion(t *testing.T) {
	for _, c := range []struct {
		name string
		act  func(*manager, context.Context, hostlib.SessionID) error
		want string
	}{
		{"interrupt", (*manager).Interrupt, "refused interrupted"},
		{"stop", (*manager).Stop, "refused stopped"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			m := w.open()
			s := w.start()
			task := string(s.DispatchID)
			w.says(task, "/work", true)
			q := w.procs.latest().raise(child.Request{ID: "theirs", Tool: "AskUserQuestion", Question: true,
				Input: json.RawMessage(`{"questions":[{"question":"hunter2?","header":"h","options":[{"label":"yes"},{"label":"no"}]}]}`)}, nil)
			eventually(t, "the question", func() bool { return w.requests.Question(task) != nil })
			if err := c.act(m, t.Context(), s.ID); err != nil {
				t.Fatal(err)
			}
			if got := q.get(t); got.Allow || got.ByPerson || got.Answers != nil {
				t.Errorf("the session was told %+v", got)
			}
			w.wantEnded(s, c.want)
			w.restart()
			w.wantEnded(s, c.want)
			data, err := os.ReadFile(filepath.Join(w.path, logPath(s.ID)))
			if err != nil || strings.Contains(string(data), "hunter2") {
				t.Errorf("the log holds what was asked, or can't be read: %v", err)
			}
		})
	}
}

// An interrupted session goes on, so its next request gets a card. One that is
// being ended gets no more.
func TestRequestsAfterAnAct(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	a, _ := w.request(s, ls)
	if err := m.Interrupt(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	a.get(t)
	b, id := w.request(s, ls)
	if got := w.requests.ApplyAnswer(t.Context(), string(s.DispatchID), id, true, ""); got != "" {
		t.Errorf("the click gave %q", got)
	}
	if got := b.get(t); !got.Allow || !got.ByPerson {
		t.Errorf("the session was told %+v", got)
	}

	p := w.procs.latest()
	p.hold = make(chan struct{})
	stopped := make(chan error, 1)
	go func() { stopped <- m.Stop(context.Background(), s.ID) }()
	eventually(t, "the ending", func() bool { return len(p.endings()) == 1 })
	if got := p.ask(ls, nil).get(t); got.Allow {
		t.Errorf("the session was told %+v", got)
	}
	close(p.hold)
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	w.wantEnded(s, "refused interrupted", "allowed", "refused stopped")

	// The next process's requests are open again.
	if err := m.Resume(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	w.request(s, ls)
	w.wantEnded(s, "refused interrupted", "allowed", "refused stopped")
}

// A person's answer that comes as the session is stopped: one of the two ends
// the request, and the reply, the click's result, the conversation and the log
// all say the same one.
func TestAnAnswerDuringAStop(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	task := string(s.DispatchID)
	wins := map[bool]int{}
	for i := range 40 {
		a, id := w.request(s, ls)
		var click string
		var err error
		var wg sync.WaitGroup
		wg.Go(func() {
			// A stop logs the act, which syncs the disk, before it refuses.
			time.Sleep(time.Duration(i) * 250 * time.Microsecond)
			click = w.requests.ApplyAnswer(t.Context(), task, id, true, "")
		})
		wg.Go(func() { err = m.Stop(context.Background(), s.ID) })
		wg.Wait()
		if err != nil {
			t.Fatal(err)
		}
		got, person := a.get(t), click == ""
		wins[person]++
		want := "refused stopped"
		if person {
			want = "allowed"
		}
		ended := w.ended(s)
		if got.Allow != person || got.ByPerson != person || len(ended) != i+1 || ended[i] != want {
			t.Fatalf("the click gave %q, the session was told %+v, and the conversation says %q", click, got, ended[max(0, len(ended)-2):])
		}
		data, err := os.ReadFile(filepath.Join(w.path, logPath(s.ID)))
		if err != nil {
			t.Fatal(err)
		}
		_, lines := replay(data)
		if len(lines) != i+1 || lines[i].ID != id || strings.TrimRight(lines[i].Outcome+" "+string(lines[i].Reason), " ") != want {
			t.Fatalf("the log says %+v, want %s", lines[max(0, len(lines)-2):], want)
		}
		if err := m.Resume(t.Context(), s.ID); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("the person won %d times and the stop %d", wins[true], wins[false])
}

// Both orders, one after the other: whoever comes second changes nothing.
func TestAnAnswerBeforeOrAfterAStop(t *testing.T) {
	for _, first := range []string{"answer", "stop"} {
		t.Run(first, func(t *testing.T) {
			w := newWorld(t)
			m := w.open()
			s := w.start()
			p := w.procs.latest()
			task := string(s.DispatchID)
			w.says(task, "/work", true)
			slow := make(chan struct{}) // the reply is held up, so the second comes while the first ends it
			a := p.ask(ls, slow)
			eventually(t, "the card", func() bool { return w.requests.Card(task) != nil })
			id := w.requests.Card(task).ID

			click, stop := make(chan string, 1), make(chan error, 1)
			answer := func() { click <- w.requests.ApplyAnswer(t.Context(), task, id, true, "") }
			halt := func() { stop <- m.Stop(context.Background(), s.ID) }
			want, gave := "allowed", ""
			if first == "stop" {
				answer, halt = halt, answer
				want, gave = "refused stopped", permreq.AnswerEnded
			}
			go answer()
			eventually(t, "the first", func() bool { return w.requests.Card(task) == nil })
			go halt()
			if first == "stop" {
				if got := <-click; got != gave {
					t.Errorf("the click gave %q, want %q", got, gave)
				}
			}
			if got := p.endings(); len(got) != 0 {
				t.Errorf("the process was ended by %q before the reply went", got)
			}
			close(slow)
			if err := <-stop; err != nil {
				t.Fatal(err)
			}
			if first == "answer" {
				if got := <-click; got != gave {
					t.Errorf("the click gave %q, want %q", got, gave)
				}
			}
			if got := a.get(t); got.ByPerson != (first == "answer") {
				t.Errorf("the session was told %+v", got)
			}
			w.wantEnded(s, want)
			w.restart()
			w.wantEnded(s, want)
		})
	}
}

// A quit has little time, so a reply that is held up doesn't keep it from
// ending the process.
func TestAQuitDoesntWaitForASlowReply(t *testing.T) {
	w := newWorld(t)
	late := make(chan time.Time)
	w.late = func() <-chan time.Time { return late }
	m := w.open()
	s := w.start()
	p := w.procs.latest()
	w.says(string(s.DispatchID), "/work", true)
	p.ask(ls, p.quit)
	eventually(t, "the card", func() bool { return w.requests.Card(string(s.DispatchID)) != nil })
	quit := make(chan error, 1)
	go func() { quit <- m.Quit(context.Background()) }()
	eventually(t, "the refusal", func() bool { return w.requests.Card(string(s.DispatchID)) == nil })
	if got := p.endings(); len(got) != 0 {
		t.Errorf("the process was ended by %q while there was time for the reply", got)
	}
	select {
	case late <- time.Time{}:
	case <-time.After(20 * time.Second):
		t.Fatal("the quit isn't waiting for its limit")
	}
	if err := <-quit; err != nil {
		t.Fatal(err)
	}
	if got := p.endings(); !slices.Equal(got, []string{"EndNow"}) {
		t.Errorf("the process was ended by %q", got)
	}
	// The reply never went, and the line was written before Quit returned.
	w.wantEnded(s, "refused exited")
	w.restart()
	w.wantEnded(s, "refused exited")
}

// A quit that cuts a start off refuses what the session asked meanwhile, for
// the quit and not for the start that failed.
func TestAQuitDuringAStart(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	w.lib.HangHooks(true)
	started := make(chan error, 1)
	go func() {
		_, err := m.Start(context.Background(), StartRequest{Workspace: "/work", Message: "hello"})
		started <- err
	}()
	eventually(t, "the process", func() bool { l := m.List(); return len(l) == 1 && l[0].State == Running })
	s := only(t, m)
	a, _ := w.request(s, ls)
	if err := m.Quit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-started; err == nil {
		t.Error("the start didn't fail")
	}
	a.get(t)
	w.wantEnded(s, "refused bunki_closed")
}

// An end meant for a process that has gone leaves the next one's requests open.
func TestALateEndOfAnOldProcess(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	old := w.procs.latest()
	if err := errors.Join(m.Stop(t.Context(), s.ID), m.Resume(t.Context(), s.ID)); err != nil {
		t.Fatal(err)
	}
	w.request(s, ls)
	if err := m.end(t.Context(), m.sessions[s.ID], old, reason{WhyStopped, permreq.WhyStopped}, old.EndNow); err != nil {
		t.Fatal(err)
	}
	if w.requests.Card(string(s.DispatchID)) == nil {
		t.Error("the new process's request was refused")
	}
}

// The holder knows the sessions the manager lists, and forgets a dismissed one.
func TestTheHolderFollowsTheList(t *testing.T) {
	w := newWorld(t)
	w.every = time.Millisecond
	m := w.open()
	w.procs.startErr = errors.New("no process")
	s, err := m.Start(t.Context(), StartRequest{Workspace: "/work", Message: "hello"})
	if err == nil {
		t.Fatal("the start didn't fail")
	}
	for range 2 {
		if !w.requests.Owns(string(s.DispatchID)) {
			t.Error("the holder doesn't know the session")
		}
		m = w.restart()
	}
	w.lib.DropHold(s.ID)
	eventually(t, "the removal", func() bool { return only(t, m).State == Removed })
	if !w.requests.Owns(string(s.DispatchID)) {
		t.Error("the holder forgot a session that is still listed")
	}
	if err := m.Dismiss(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	if w.requests.Owns(string(s.DispatchID)) {
		t.Error("the holder still has a dismissed session")
	}
}

func TestOpenNeedsAHolder(t *testing.T) {
	if _, err := Open(t.Context(), Config{Credential: credential}); err == nil {
		t.Error("it opened with nothing to hold requests")
	}
}

// Reading a log back never holds more than twice the ended requests it keeps,
// however many there are, and always holds the newest.
func TestReplayedRequestsAreBounded(t *testing.T) {
	var r replayed
	for i := range 5*maxRequests + 1 {
		id := fmt.Sprintf("r%d", i)
		line, err := json.Marshal(entry{Event: eventRequest, Request: id})
		if err != nil {
			t.Fatal(err)
		}
		r.add(append(line, '\n'))
		if n := len(r.requests); n > 2*maxRequests || n < min(i+1, maxRequests) || r.requests[n-1].ID != id {
			t.Fatalf("after %s, %d requests are held, the last %s", id, n, r.requests[n-1].ID)
		}
	}
}
