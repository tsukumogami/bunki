package sessions

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/hostlib/hostlibtest"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

const (
	first = "fix the private thing" // what world.start sends
	text  = "do this instead"
	told  = "The person sent a message instead of answering this. It comes next."
)

func wantMessages(t *testing.T, p *fakeProcess, want ...string) {
	t.Helper()
	if got := p.messages(); !slices.Equal(got, want) {
		t.Errorf("the process was sent %q, want %q", got, want)
	}
}

// nextIsOpen has the process ask again and holds the request to wait for a
// person.
func (w *world) nextIsOpen(s Session) {
	w.t.Helper()
	a, id := w.request(s, ls)
	if got := w.requests.ApplyAnswer(w.t.Context(), string(s.DispatchID), id, true, ""); got != "" {
		w.t.Errorf("the click gave %q", got)
	}
	if got := a.get(w.t); !got.Allow || !got.ByPerson {
		w.t.Errorf("the session was told %+v", got)
	}
}

// Every open request is declined, then the turn is stopped, and the text goes
// once the turn has ended. What the turn asks before that is declined too, and
// another message waits its turn. What the session asks next waits for a person.
func TestDeclineAndSend(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	p := w.procs.latest()
	a, _ := w.request(s, ls)
	b := p.ask(ls, nil)
	q := p.raise(child.Request{ID: "theirs", Tool: "AskUserQuestion", Question: true,
		Input: json.RawMessage(`{"questions":[{"question":"hunter2?","header":"h","options":[{"label":"yes"},{"label":"no"}]}]}`)}, nil)
	eventually(t, "the three requests", func() bool { return w.requests.Changes() == 3 })
	acted := only(t, m).LastAct

	other := make(chan error, 1)
	p.interrupt = func() error {
		// The turn goes on for a while after the interrupt was taken.
		go func() {
			late := p.ask(ls, nil)
			go func() { other <- m.Message(context.Background(), s.ID, "another") }()
			if got := (<-late.reply).Message; got != told {
				t.Errorf("a request from before the turn's end was told %q", got)
			}
			time.Sleep(50 * time.Millisecond) // for a message that wouldn't wait
			wantMessages(t, p, first)
			p.events <- Event{Kind: TurnEnded, Turn: 1}
		}()
		return nil
	}
	if _, err := m.DeclineAndSend(t.Context(), s.ID, text); err != nil {
		t.Fatal(err)
	}
	if err := <-other; err != nil {
		t.Fatal(err)
	}
	wantMessages(t, p, first, text, "another")
	for _, r := range []asked{a, b, q} {
		if got := r.get(t); got.Allow || got.ByPerson || got.Message != told {
			t.Errorf("the session was told %+v", got)
		}
	}
	if got := p.order(); !slices.Equal(got, []string{"reply", "reply", "reply", "Interrupt", "reply"}) {
		t.Errorf("the process saw %q", got)
	}
	if got := only(t, m); !got.LastAct.After(acted) || got.State != Running {
		t.Errorf("the session is %+v, want it running and acted on", got)
	}
	w.wantEnded(s, "declined", "declined", "declined", "declined")
	w.nextIsOpen(s)

	w.restart()
	w.wantEnded(s, "declined", "declined", "declined", "declined", "allowed")
}

// A request raised before the turn's end can reach the holder after it: it's
// declined too, and the text waits for it. That holds for a turn that ended by
// itself before the interrupt too, whether the manager has read its end or not.
func TestDeclineAndSendWithARequestOnItsWay(t *testing.T) {
	over := Event{Kind: TurnEnded, Turn: 1, Raised: 2}
	for _, c := range []struct {
		name      string
		interrupt func(*manager, *fakeProcess) error
	}{
		{"the interrupt ends it", func(_ *manager, p *fakeProcess) error { p.events <- over; return nil }},
		{"it ended before", func(m *manager, p *fakeProcess) error {
			p.events <- over
			eventually(t, "the turn's end", func() bool { return !only(t, m).Working })
			return child.ErrNoTurn
		}},
		{"its end is on its way", func(_ *manager, p *fakeProcess) error {
			time.AfterFunc(20*time.Millisecond, func() { p.events <- over })
			return child.ErrNoTurn
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			m := w.open()
			s := w.start()
			p := w.procs.latest()
			w.request(s, ls)
			late := make(chan asked, 1)
			p.interrupt = func() error {
				err := c.interrupt(m, p)
				go func() {
					time.Sleep(50 * time.Millisecond) // for a text that wouldn't wait
					wantMessages(t, p, first)
					late <- p.ask(ls, nil)
				}()
				return err
			}
			if _, err := m.DeclineAndSend(t.Context(), s.ID, text); err != nil {
				t.Fatal(err)
			}
			if got := (<-late).get(t); got.Message != told {
				t.Errorf("the late request was told %+v", got)
			}
			wantMessages(t, p, first, text)
			eventually(t, "both lines", func() bool { return len(w.requests.Lines(string(s.DispatchID))) == 2 })
			w.wantEnded(s, "declined", "declined")
			w.nextIsOpen(s)
		})
	}
}

// With no request open the text goes as any message does: the turn isn't
// stopped. An answer that came first stays the request's end.
func TestDeclineAndSendWithNothingOpen(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	p := w.procs.latest()
	w.nextIsOpen(s)
	if _, err := m.DeclineAndSend(t.Context(), s.ID, text); err != nil {
		t.Fatal(err)
	}
	wantMessages(t, p, first, text)
	if got := p.order(); !slices.Equal(got, []string{"reply"}) {
		t.Errorf("the process saw %q", got)
	}
	w.nextIsOpen(s)
	w.wantEnded(s, "allowed", "allowed")

	w.request(s, ls)
	_, err := m.DeclineAndSend(t.Context(), s.ID, "")
	wantRefusal(t, err, ReasonNoMessage)
	w.wantEnded(s, "allowed", "allowed") // an empty text ends nothing
}

// The text goes too when the turn can't be stopped or doesn't end, and the
// session's next request waits for a person.
func TestDeclineAndSendWhenTheTurnGoesOn(t *testing.T) {
	for name, answer := range map[string]error{"the interrupt fails": errors.New("not now"), "the turn doesn't end": nil} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			m := w.open()
			m.turnWait = time.Hour
			if answer == nil {
				m.turnWait = time.Millisecond
			}
			s := w.start()
			p := w.procs.latest()
			p.interrupt = func() error { return answer }
			w.request(s, ls)
			if _, err := m.DeclineAndSend(t.Context(), s.ID, text); err != nil {
				t.Fatal(err)
			}
			wantMessages(t, p, first, text)
			w.nextIsOpen(s)
			w.wantEnded(s, "declined", "allowed")
		})
	}
}

// Nothing is waited for that can't come: the end of a turn that was over before
// the act, or as many requests as a process before this one raised.
func TestDeclineAndSendAfterAnEarlierTurn(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	m.turnWait = time.Hour
	s := w.start()
	old := w.procs.latest()
	old.events <- Event{Kind: TurnEnded, Turn: 1, Raised: 9}
	eventually(t, "the turn's end", func() bool { return !only(t, m).Working })
	if err := errors.Join(m.Stop(t.Context(), s.ID), m.Resume(t.Context(), s.ID)); err != nil {
		t.Fatal(err)
	}
	p := w.procs.latest()
	p.interrupt = func() error { return errors.New("not now") }
	w.request(s, ls)
	if _, err := m.DeclineAndSend(t.Context(), s.ID, text); err != nil {
		t.Fatal(err)
	}

	p.events <- Event{Kind: TurnEnded, Turn: 1, Raised: 1}
	eventually(t, "the turn's end", func() bool { return !only(t, m).Working })
	p.interrupt = func() error { return child.ErrNoTurn } // waits for an end that never comes
	w.request(s, ls)                                      // from work it left running after its turn
	if _, err := m.DeclineAndSend(t.Context(), s.ID, "another"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.stopped, []int{1}) {
		t.Errorf("the interrupts named the turns %v, want only the first act's, 1", p.stopped)
	}
	wantMessages(t, p, text, "another")
	w.wantEnded(s, "declined", "declined")
}

// Declining a request of a turn that Claude Code started by itself, which has no
// number, stops nothing.
func TestDeclineAndSendWithARequestOfNoTurn(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	p := w.procs.latest()
	p.setRunning(0)
	p.events <- Event{Kind: TurnEnded, Turn: 1}
	w.says(string(s.DispatchID), "/work", true)
	a := p.raise(child.Request{ID: "theirs", Tool: "Bash", Input: json.RawMessage(ls)}, nil)
	eventually(t, "the card", func() bool { return w.requests.Card(string(s.DispatchID)) != nil })
	sent, err := m.DeclineAndSend(t.Context(), s.ID, text)
	if err != nil || sent != (Sent{Declined: true}) || len(p.stopped) != 0 {
		t.Errorf("sent %+v, %v, stopping the turns %v; want a decline and no stop", sent, err, p.stopped)
	}
	if got := a.get(t); got.Allow || got.ByPerson {
		t.Errorf("the session was told %+v", got)
	}
	wantMessages(t, p, first, text)
}

// A process that ends, or is stopped, between the declines and the text: the
// error says that the requests were ended and the text didn't go.
func TestDeclineAndSendWhenTheProcessEnds(t *testing.T) {
	for _, c := range []struct {
		name string
		end  func(*manager, *fakeProcess, hostlib.SessionID) error
	}{
		{"it exits", func(_ *manager, p *fakeProcess, _ hostlib.SessionID) error { p.exit("exit status 1"); return nil }},
		{"it's stopped", func(m *manager, _ *fakeProcess, id hostlib.SessionID) error { return m.Stop(context.Background(), id) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			m := w.open()
			m.turnWait = time.Hour // the process's end is what ends the wait
			s := w.start()
			p := w.procs.latest()
			w.procs.sendErr = child.ErrEnded // from here on
			p.interrupt = func() error { return c.end(m, p, s.ID) }
			w.request(s, ls)
			_, err := m.DeclineAndSend(t.Context(), s.ID, text)
			if !errors.Is(err, ErrDeclinedNotSent) || !errors.Is(err, child.ErrEnded) {
				t.Errorf("err = %v", err)
			}
			wantMessages(t, p, first)
			w.wantEnded(s, "declined")
			eventually(t, "the end", func() bool { return only(t, m).State == Stopped })
		})
	}
}

// A stop already under way ends the requests with its own reason, and the error
// doesn't say that they were declined.
func TestDeclineAndSendDuringAStop(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	p := w.procs.latest()
	a, _ := w.request(s, ls)
	w.procs.sendErr = child.ErrEnded
	// As a stop has it before its refusals.
	in := m.sessions[s.ID]
	in.mu.Lock()
	in.ending = reason{WhyAppQuit, permreq.WhyStopped}
	in.mu.Unlock()
	if _, err := m.DeclineAndSend(t.Context(), s.ID, text); err == nil || errors.Is(err, ErrDeclinedNotSent) {
		t.Errorf("err = %v", err)
	}
	if err := m.Stop(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	a.get(t)
	w.wantEnded(s, "refused stopped")
	if got := p.order(); !slices.Equal(got, []string{"reply", "End"}) {
		t.Errorf("the process saw %q", got)
	}
}

// scriptedChild is a session's process as child runs it, with the stand-in for
// Claude Code as the program. No test here starts a real one.
type scriptedChild struct{ child.Child }

func (c scriptedChild) Live() hostlib.LiveProcess {
	pid, started := c.Process()
	return hostlib.LiveProcess{PID: pid, Started: started}
}

func (c scriptedChild) Events() <-chan Event {
	out := make(chan Event)
	go func() {
		defer close(out)
		for e := range c.Child.Events() {
			if kind, ok := map[child.Kind]EventKind{child.TurnStarted: TurnStarted, child.TurnEnded: TurnEnded, child.Exited: Exited}[e.Kind]; ok {
				out <- Event{Kind: kind, Turn: e.Turn, Why: e.Status, Raised: e.Raised}
			}
		}
	}()
	return out
}

type scriptedProcesses struct {
	program child.Program
	folder  string
	log     string
}

func (s scriptedProcesses) Start(_ context.Context, _ hostlib.Launch, id hostlib.SessionID, answer child.Answerer) (Process, error) {
	session, err := niwarun.NewSessionID(string(id))
	if err != nil {
		return nil, err
	}
	c, err := child.Start(child.Launch{
		Folder:  s.folder,
		Program: s.program,
		Args:    []string{"--session-id", string(id), "--fake-log", s.log},
		Env:     []string{"HOME=/nonexistent", "PATH=/usr/bin:/bin"},
	}, session, child.Own{Credential: credential, PluginFolder: filepath.Join(s.folder, "plugin")}, answer)
	return scriptedChild{c}, err
}

func (scriptedProcesses) EndOrphan(context.Context, hostlib.LiveProcess, hostlib.SessionID) error {
	return errors.New("no test here leaves one")
}

// With a real process: a turn that asks again after every answer until it's
// stopped has each of its requests declined, and reads the text only then. The
// request of the text's own turn waits for a person.
func TestDeclineAndSendToTheScriptedChild(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, "claude")
	if out, err := exec.Command("go", "build", "-o", path, "github.com/tsukumogami/bunki/core/tools/fakeclaude").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	program, err := child.NewProgram(path)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := appdata.Open(filepath.Join(t.TempDir(), "bunki"))
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	procs := scriptedProcesses{program: program, folder: folder, log: filepath.Join(folder, "log")}
	requests := permreq.NewHosted(nil)
	m, err := open(t.Context(), Config{
		Dir: dir, Library: hostlibtest.New(), Processes: procs, Requests: requests, Log: &bytes.Buffer{},
		CheckTools: func(context.Context) error { return nil },
		Env:        []string{"PATH=/usr/bin"}, Credential: credential, NiwaPath: "/usr/bin/niwa", Shell: "/bin/zsh",
	}, time.Hour, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = m.Quit(context.Background()) }()

	s, err := m.Start(t.Context(), StartRequest{Workspace: "/work", Message: "again"})
	if err != nil {
		t.Fatal(err)
	}
	task := string(s.DispatchID)
	requests.Viewed(permreq.View{Workspace: "/work", Task: task, Window: "w", Word: 1, Open: true})
	eventually(t, "the first request", func() bool { return requests.Card(task) != nil })
	if _, err := m.DeclineAndSend(t.Context(), s.ID, "permission"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the text's request", func() bool { return requests.Card(task) != nil })
	lines := requests.Lines(task)
	for _, l := range lines {
		if l.Outcome != "declined" {
			t.Errorf("a line says %s %s, want declined", l.Outcome, l.Reason)
		}
	}
	if len(lines) == 0 {
		t.Error("no request was declined")
	}
	if got := requests.ApplyAnswer(t.Context(), task, requests.Card(task).ID, true, ""); got != "" {
		t.Errorf("the click gave %q", got)
	}
	// The session can look idle before the manager has seen the second turn start.
	eventually(t, "the process reading the click", func() bool {
		data, err := os.ReadFile(procs.log)
		return err == nil && bytes.Contains(data, []byte(`"allow"`))
	})
	eventually(t, "the turn's end", func() bool { return !only(t, m).Working })

	data, err := os.ReadFile(procs.log)
	if err != nil {
		t.Fatal(err)
	}
	var read []string // what the process read, without repeats
	in := bufio.NewScanner(bytes.NewReader(data))
	for in.Scan() {
		var l struct {
			Type     string
			Message  struct{ Content string }
			Request  struct{ Subtype string }
			Response struct {
				Response struct{ Behavior, Message string }
			}
		}
		if err := json.Unmarshal(in.Bytes(), &l); err != nil {
			t.Fatal(err)
		}
		r := l.Response.Response
		if what := strings.TrimSpace(l.Message.Content + l.Request.Subtype + r.Behavior + " " + r.Message); what != "" && !slices.Contains(read, what) {
			read = append(read, what)
		}
	}
	if want := []string{"again", "deny " + told, "interrupt", "permission", "allow"}; !slices.Equal(read, want) {
		t.Errorf("the process read %q, want %q", read, want)
	}
}

// An interrupt with nothing open stops the turn in flight, by its number, and
// declines what that turn still asks. With no turn in flight it's a message.
func TestInterruptAndSend(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	p := w.procs.latest()
	p.turn = 3
	p.setRunning(3) // whose start the manager hasn't read
	late := make(chan asked, 1)
	p.interrupt = func() error {
		late <- p.ask(ls, nil)
		p.setRunning(0)
		p.events <- Event{Kind: TurnEnded, Turn: 3, Raised: 1}
		return nil
	}
	sent, err := m.InterruptAndSend(t.Context(), s.ID, text)
	if err != nil || sent != (Sent{Declined: true}) { // the late request
		t.Fatalf("sent = %+v, err = %v", sent, err)
	}
	if got := (<-late).get(t); got.Message != told {
		t.Errorf("the turn's request was told %+v", got)
	}
	if !slices.Equal(p.stopped, []int{3}) {
		t.Errorf("the interrupts named the turns %v, want 3", p.stopped)
	}
	w.nextIsOpen(s)

	if sent, err := m.InterruptAndSend(t.Context(), s.ID, "another"); err != nil || sent != (Sent{}) {
		t.Errorf("with no turn in flight: sent = %+v, err = %v", sent, err)
	}
	wantMessages(t, p, first, text, "another")
	if len(p.stopped) != 1 {
		t.Errorf("the interrupts named the turns %v, want one", p.stopped)
	}
}

// The answer says when the text waits behind a turn that hasn't ended.
func TestSentBehindATurn(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	m.turnWait = time.Millisecond
	s := w.start()
	w.request(s, ls)
	if sent, err := m.DeclineAndSend(t.Context(), s.ID, text); err != nil || sent != (Sent{Declined: true, Behind: true}) {
		t.Errorf("sent = %+v, err = %v", sent, err)
	}
}

// A message that was already waiting has its turn left alone when the turn of
// the declined request ended by itself: its request stays open, and nothing
// interrupts it.
func TestDeclineAndSendLeavesAWaitingMessagesTurn(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	m.turnWait = time.Hour
	s := w.start()
	p := w.procs.latest()
	a, _ := w.request(s, ls)
	theirs := make(chan asked, 1)
	p.interrupt = func() error { // of turn 1, which has just ended
		p.turn = 2
		theirs <- p.ask(ls, nil)
		time.Sleep(20 * time.Millisecond) // for a request that would be declined
		p.setRunning(2)
		p.events <- Event{Kind: TurnEnded, Turn: 1, Raised: 1}
		p.events <- Event{Kind: TurnStarted, Turn: 2}
		return child.ErrNoTurn
	}
	sent, err := m.DeclineAndSend(t.Context(), s.ID, text)
	if err != nil || sent != (Sent{Declined: true, Behind: true}) {
		t.Fatalf("sent = %+v, err = %v", sent, err)
	}
	if got := a.get(t); got.Message != told {
		t.Errorf("the open request was told %+v", got)
	}
	if !slices.Equal(p.stopped, []int{1}) {
		t.Errorf("the interrupts named the turns %v, want 1", p.stopped)
	}
	eventually(t, "the waiting message's request", func() bool { return w.requests.Card(string(s.DispatchID)) != nil })
	if got := w.requests.ApplyAnswer(t.Context(), string(s.DispatchID), w.requests.Card(string(s.DispatchID)).ID, true, ""); got != "" {
		t.Errorf("the click gave %q", got)
	}
	if got := (<-theirs).get(t); !got.Allow {
		t.Errorf("the waiting message's request was told %+v", got)
	}
}

// The end of an earlier turn, read only now, isn't taken for the end of the one
// being stopped: a request of that one still on its way is declined too.
func TestDeclineAndSendAfterAnUnreadEnd(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	m.turnWait = time.Hour
	s := w.start()
	p := w.procs.latest()
	p.turn = 2
	w.request(s, ls)
	late := make(chan asked, 1)
	p.interrupt = func() error {
		p.events <- Event{Kind: TurnEnded, Turn: 1}
		go func() {
			time.Sleep(50 * time.Millisecond) // for a text that wouldn't wait
			wantMessages(t, p, first)
			late <- p.ask(ls, nil)
			p.setRunning(0)
			p.events <- Event{Kind: TurnEnded, Turn: 2, Raised: 2}
		}()
		return nil
	}
	if sent, err := m.DeclineAndSend(t.Context(), s.ID, text); err != nil || sent.Behind {
		t.Fatalf("sent = %+v, err = %v", sent, err)
	}
	if got := (<-late).get(t); got.Message != told {
		t.Errorf("the late request was told %+v", got)
	}
}

// The texts a process ends without getting are handed on, once, before the
// session reads as stopped and before the act that ended it returns.
func TestUnsentTexts(t *testing.T) {
	for name, end := range map[string]func(*manager, *fakeProcess) error{
		"it exits": func(m *manager, p *fakeProcess) error {
			p.exit("exit status 1")
			return m.Quit(context.Background())
		},
		"a stop ends it": func(m *manager, _ *fakeProcess) error {
			return m.Stop(context.Background(), m.List()[0].ID)
		},
		"a quit ends it": func(m *manager, _ *fakeProcess) error { return m.Quit(context.Background()) },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			m := w.open()
			var got []string // only the act's wait orders it before the read below
			var s Session
			var log strings.Builder
			m.Log = &log
			m.Unsent = func(u Unsent) error {
				time.Sleep(20 * time.Millisecond)
				if _, err := m.sessions[s.ID].running(); err != nil {
					t.Errorf("the session reads as stopped first: %v", err)
				}
				if u.ID != s.ID || u.Workspace != s.Workspace {
					t.Errorf("handed on for session %q in %q, want %q in %q", u.ID, u.Workspace, s.ID, s.Workspace)
				}
				got = append(append(got, string(u.DispatchID), u.Unsure), u.Texts...)
				return errors.New("the disk is full")
			}
			s = w.start()
			if one, ok := m.ByDispatch(s.DispatchID); !ok || one.ID != s.ID || one.Workspace == "" {
				t.Errorf("the session by niwa's id is %+v, %v", one, ok)
			}
			if one, ok := m.ByDispatch("none"); ok {
				t.Errorf("an id of no session gives %+v", one)
			}
			p := w.procs.latest()
			p.unsure, p.unsent = "perhaps", []string{"one", "two"}
			if err := end(m, p); err != nil {
				t.Fatal(err)
			}
			if want := []string{string(s.DispatchID), "perhaps", "one", "two"}; !slices.Equal(got, want) {
				t.Errorf("handed on %q, want %q", got, want)
			}
			if said := log.String(); !strings.Contains(said, string(s.ID)) || !strings.Contains(said, "the disk is full") || strings.Contains(said, "perhaps") {
				t.Errorf("bunki-core's log says %q", said)
			}
		})
	}
}

// Interrupt names the turn in flight, which the manager may not have read of.
func TestInterruptNamesTheTurn(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	p := w.procs.latest()
	p.setRunning(4)
	if err := m.Interrupt(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.stopped, []int{4}) {
		t.Errorf("the interrupts named the turns %v, want 4", p.stopped)
	}
}
