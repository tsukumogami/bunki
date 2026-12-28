package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/hostlib/hostlibtest"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

const credential = "the-api-credential"

// began is when every fake process started.
const began = 1700000000000000

// fakeProcesses starts nothing: a process is an entry here, and in the fake
// library's list of live ones.
type fakeProcesses struct {
	lib *hostlibtest.Fake

	mu        sync.Mutex
	pid       int
	startErr  error
	orphanErr error
	sendErr   error
	sendStuck bool         // a send waits until the process has exited
	gone      map[int]bool // the process ids that have exited
	launches  []hostlib.Launch
	last      *fakeProcess
	orphans   []int // the process ids EndOrphan ended
}

type fakeProcess struct {
	f      *fakeProcesses
	pid    int
	id     hostlib.SessionID
	answer child.Answerer
	events chan Event
	quit   chan struct{} // closed once it has exited
	turn   int           // of the requests ask raises; 1 unless a test sets it

	mu     sync.Mutex
	exited bool
	stuck  error // what End answers, when it can't end the process
	hold   chan struct{}
	sent   []string
	ended  []string // End or EndNow, call by call
	did    []string // the interrupts, the endings and the replies, in order
	// interrupt, when set, is what an interrupt does and answers. It's called
	// without mu.
	interrupt func() error
	stopped   []int    // the turns the interrupts named
	running   int      // the turn in flight; 1 until a test sets another
	unsent    []string // what its exit says it never got
	unsure    string   // what its exit says it may not have got
}

func (f *fakeProcesses) Start(_ context.Context, l hostlib.Launch, id hostlib.SessionID, answer child.Answerer) (Process, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return nil, f.startErr
	}
	f.pid++
	f.launches = append(f.launches, l)
	f.last = &fakeProcess{f: f, pid: f.pid, id: id, answer: answer, events: make(chan Event, 16), turn: 1, running: 1, quit: make(chan struct{})}
	f.lib.SetLive(id, &hostlib.LiveProcess{PID: f.pid, Started: began})
	return f.last, nil
}

func (f *fakeProcesses) EndOrphan(_ context.Context, p hostlib.LiveProcess, id hostlib.SessionID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gone[p.PID] {
		return nil
	}
	if f.orphanErr != nil {
		return f.orphanErr
	}
	if p.Started != began {
		return errors.New("it started at another time")
	}
	f.gone[p.PID] = true
	f.orphans = append(f.orphans, p.PID)
	f.lib.SetLive(id, nil)
	return nil
}

func (f *fakeProcesses) latest() *fakeProcess {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.last
}

func (p *fakeProcess) exit(why string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.exited {
		return
	}
	p.exited = true
	close(p.quit)
	p.f.mu.Lock()
	p.f.gone[p.pid] = true
	p.f.mu.Unlock()
	p.f.lib.SetLive(p.id, nil)
	p.events <- Event{Kind: Exited, Why: why, Unsent: p.unsent, Unsure: p.unsure}
	close(p.events)
}

func (p *fakeProcess) end(how string) error {
	p.mu.Lock()
	p.ended = append(p.ended, how)
	p.did = append(p.did, how)
	stuck, hold := p.stuck, p.hold
	p.mu.Unlock()
	if hold != nil {
		<-hold
	}
	if stuck != nil {
		return stuck
	}
	p.exit("signal: terminated")
	return nil
}

// End and EndNow end nothing when ctx is already over, as a real one may.
func (p *fakeProcess) End(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return p.end("End")
}

func (p *fakeProcess) EndNow(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return p.end("EndNow")
}

func (p *fakeProcess) Events() <-chan Event { return p.events }
func (p *fakeProcess) Interrupt(turn int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.did = append(p.did, "Interrupt")
	p.stopped = append(p.stopped, turn)
	if do := p.interrupt; do != nil {
		p.mu.Unlock()
		defer p.mu.Lock()
		return do()
	}
	return nil
}
func (p *fakeProcess) Turn() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.running
}
func (p *fakeProcess) setRunning(turn int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.running = turn
}
func (p *fakeProcess) Live() hostlib.LiveProcess {
	return hostlib.LiveProcess{PID: p.pid, Started: began}
}

// Send begins the session's conversation, as a first message does.
func (p *fakeProcess) Send(text string) error {
	if p.f.sendStuck {
		<-p.quit
		return errors.New("the process has exited")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.f.sendErr != nil {
		return p.f.sendErr
	}
	p.sent = append(p.sent, text)
	p.f.lib.SetConversation(p.id)
	return nil
}

func (p *fakeProcess) messages() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.sent)
}

func (p *fakeProcess) endings() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.ended)
}

// world is one data directory and one niwa, which outlive the managers a test
// opens on them.
type world struct {
	t     *testing.T
	path  string
	lib   *hostlibtest.Fake
	procs *fakeProcesses
	env   []string
	tools error
	every time.Duration
	after func(string)
	late  func() <-chan time.Time
	own   ownLog // bunki-core's own log

	dir      *appdata.Dir
	requests *permreq.Hosted
	word     int64 // of the page's last presence word
	m        *manager
}

// ownLog is bunki-core's own log. Requests that end write to it at any time.
type ownLog struct {
	mu   sync.Mutex
	text strings.Builder
}

func (l *ownLog) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(b)
}

func (l *ownLog) Len() int { return len(l.String()) }

func (l *ownLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

func newWorld(t *testing.T) *world {
	lib := hostlibtest.New()
	return &world{
		t: t, path: filepath.Join(t.TempDir(), "bunki"), lib: lib,
		procs: &fakeProcesses{lib: lib, gone: map[int]bool{}},
		env:   []string{"PATH=/usr/bin", "SECRET=hunter2"},
		every: time.Hour,
		after: func(string) {},
		// A quit waits for its refusals however slow the machine is.
		late: func() <-chan time.Time { return nil },
	}
}

// open opens the data directory and a manager on it.
func (w *world) open() *manager {
	w.t.Helper()
	dir, err := appdata.Open(w.path)
	if err != nil {
		w.t.Fatal(err)
	}
	w.requests = permreq.NewHosted(nil)
	m, err := open(w.t.Context(), Config{
		Dir: dir, Library: w.lib, Processes: w.procs, Requests: w.requests, Log: &w.own,
		CheckTools: func(context.Context) error { return w.tools },
		Env:        w.env, Credential: credential,
		NiwaPath: "/usr/bin/niwa", Shell: "/bin/zsh",
	}, w.every, w.after)
	if err != nil {
		w.t.Fatal(err)
	}
	m.late = w.late
	w.dir, w.m = dir, m
	w.t.Cleanup(func() { m.cancel(); dir.Close() })
	return m
}

// unlisted has niwa refuse to list holds, as its first version does.
func (w *world) unlisted() {
	w.lib.Fail("OwnHolds", &hostlib.Refusal{Reason: hostlib.ReasonHoldsNotListed})
}

// kill leaves the manager as a killed bunki-core would: nothing it still does
// reaches the disk, and its processes live on.
func (w *world) kill() {
	w.m.cancel()
	w.dir.Close()
}

// restart kills the manager and opens another.
func (w *world) restart() *manager {
	w.t.Helper()
	w.kill()
	return w.open()
}

func (w *world) start() Session {
	w.t.Helper()
	s, err := w.m.Start(w.t.Context(), StartRequest{Workspace: "/work", Message: "fix the private thing"})
	if err != nil {
		w.t.Fatal(err)
	}
	return s
}

// log reads a session's events, each with its reason or act.
func (w *world) log(id hostlib.SessionID) []string {
	w.t.Helper()
	data, err := os.ReadFile(filepath.Join(w.path, logPath(id)))
	if err != nil {
		w.t.Fatal(err)
	}
	var out []string
	for line := range strings.Lines(string(data)) {
		var e entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, strings.TrimRight(e.Event+" "+e.Why+e.Act, " "))
	}
	return out
}

func (w *world) wantLog(id hostlib.SessionID, want ...string) {
	w.t.Helper()
	if got := w.log(id); !slices.Equal(got, want) {
		w.t.Errorf("the log holds %q, want %q", got, want)
	}
}

func only(t *testing.T, m *manager) Session {
	t.Helper()
	l := m.List()
	if len(l) != 1 {
		t.Fatalf("%d sessions are listed, want 1", len(l))
	}
	return l[0]
}

func wantState(t *testing.T, s Session, state State, why string) {
	t.Helper()
	if s.State != state || s.Why != why {
		t.Errorf("the session is %s, %q, want %s, %q", s.State, s.Why, state, why)
	}
}

func wantRefusal(t *testing.T, err error, reason hostlib.Reason) hostlib.Refusal {
	t.Helper()
	var r *hostlib.Refusal
	if !errors.As(err, &r) || r.Reason != reason {
		t.Fatalf("err = %v, want a refusal with %s", err, reason)
	}
	return *r
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%s didn't happen", what)
		}
	}
}

func TestStart(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	wantState(t, s, Running, "")
	if !s.Working || s.Instance == "" || s.Registered.IsZero() || !s.ID.Valid() {
		t.Errorf("session = %+v", s)
	}
	want := []string{"OwnHolds", "Admission", "Prepare", "Register", "ComposeLaunch", "ConfirmHooks"}
	if got := w.lib.Calls(); !slices.Equal(got, want) {
		t.Errorf("calls = %q, want %q", got, want)
	}
	w.wantLog(s.ID, "prepared", "registered", "starting", "started", "sending", "sent")
	_, err := m.Start(t.Context(), StartRequest{Workspace: "/work"})
	wantRefusal(t, err, ReasonNoMessage)
	l := w.procs.launches[0]
	if l.DispatchID != s.DispatchID || l.FirstMessage != "fix the private thing" || !slices.Equal(l.Args, []string{"--session-id", string(s.ID)}) {
		t.Errorf("launch = %+v", l)
	}
	if got := only(t, m); got.ID != s.ID {
		t.Errorf("listed %+v", got)
	}

	p := w.procs.latest()
	if got := p.messages(); !slices.Equal(got, []string{"fix the private thing"}) {
		t.Errorf("sent %q", got)
	}
	p.events <- Event{Kind: TurnEnded}
	eventually(t, "the turn's end", func() bool { return !only(t, m).Working })
	if err := errors.Join(m.Message(t.Context(), s.ID, "more"), m.Interrupt(t.Context(), s.ID)); err != nil {
		t.Fatal(err)
	}
	p.events <- Event{Kind: TurnStarted}
	eventually(t, "the turn's start", func() bool { return only(t, m).Working })
	w.wantLog(s.ID, "prepared", "registered", "starting", "started", "sending", "sent", "acted message", "acted interrupt")
	if only(t, m).LastAct.Equal(s.LastAct) {
		t.Error("the last act didn't move")
	}
}

// A start that's refused before niwa registers it leaves nothing behind.
func TestStartRefusedBeforeRegistering(t *testing.T) {
	low := &hostlib.Refusal{Reason: hostlib.ReasonLowDisk}
	for _, c := range []struct {
		name   string
		set    func(*world)
		choice hostlib.AuthorityChoice
		want   hostlib.Reason
		calls  []string
	}{
		{"tools", func(w *world) { w.tools = &hostlib.Refusal{Reason: "tools"} }, hostlib.AuthorityChoice{}, "tools", nil},
		{"admission", func(w *world) { w.lib.SetAdmission(hostlib.Admission{Act: "admit it"}) }, hostlib.AuthorityChoice{}, hostlib.ReasonNotAdmitted, []string{"Admission"}},
		{"disk", func(w *world) { w.lib.Fail("Prepare", low) }, hostlib.AuthorityChoice{}, hostlib.ReasonLowDisk, []string{"Admission", "Prepare"}},
		{"authority", func(*world) {}, hostlib.AuthorityChoice{Level: "autonomous"}, hostlib.ReasonAuthorityUnsupported, []string{"Admission", "Prepare"}},
		{"register", func(w *world) { w.lib.Fail("Register", low) }, hostlib.AuthorityChoice{}, hostlib.ReasonLowDisk, []string{"Admission", "Prepare", "Register"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			m := w.open()
			c.set(w)
			s, err := m.Start(t.Context(), StartRequest{Workspace: "/work", Message: "hello", Authority: c.choice})
			wantRefusal(t, err, c.want)
			if s.ID != "" || len(m.List()) != 0 {
				t.Errorf("a refused start left %+v", s)
			}
			if got := w.lib.Calls()[1:]; !slices.Equal(got, c.calls) {
				t.Errorf("calls = %q, want %q", got, c.calls)
			}
			if names, err := w.dir.List(logDir); err != nil || len(names) != 0 {
				t.Errorf("logs = %q, %v", names, err)
			}
		})
	}
}

func TestPrivateVariablesAreRefused(t *testing.T) {
	for _, c := range []struct{ name, variable, detail string }{
		{"bunki's own", "BUNKI_CORE_BIN=/secret/path", "BUNKI_CORE_BIN"},
		{"the credential", "OTHER=x" + credential, "a variable holds bunki's API credential"},
		{"the credential in bunki's own", "BUNKI_X=" + credential, "a variable holds bunki's API credential"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			clean := w.env
			w.env = append(slices.Clone(clean), c.variable)
			m := w.open()
			_, err := m.Start(t.Context(), StartRequest{Workspace: "/work", Message: "hello"})
			if r := wantRefusal(t, err, ReasonPrivateVariable); r.Detail != c.detail {
				t.Errorf("detail = %q, want %q", r.Detail, c.detail)
			}
			if n := len(w.lib.Prepares()); n != 0 {
				t.Errorf("Prepare was called %d times", n)
			}

			// A resume hands niwa the environment too.
			w.env = clean
			w.restart()
			s := w.start()
			w.env = append(slices.Clone(clean), c.variable)
			m = w.restart()
			wantRefusal(t, m.Resume(t.Context(), s.ID), ReasonPrivateVariable)
			if n := len(w.lib.Resumes()); n != 0 {
				t.Errorf("ComposeResume was called %d times", n)
			}
			for _, p := range w.lib.Prepares() {
				if !slices.Equal(p.Env, clean) {
					t.Error("Prepare was handed another environment")
				}
			}
		})
	}
}

// killAt starts a session and kills bunki right after the step named.
func (w *world) killAt(step string) {
	w.t.Helper()
	reached := false
	w.after = func(s string) {
		if s == step {
			reached = true
			w.kill()
			runtime.Goexit()
		}
	}
	m := w.open()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_, _ = m.Start(context.Background(), StartRequest{Workspace: "/work", Message: "hello"})
	}()
	<-ended
	if !reached {
		w.t.Fatalf("the start never got to %q", step)
	}
	w.after = func(string) {}
}

// Every step of a start, with bunki killed right after it, and what a restart
// makes of it with a niwa that lists holds and one that doesn't.
func TestKilledAfterEachStep(t *testing.T) {
	for _, c := range []struct {
		step      string
		held      bool // whether niwa holds the session
		orphan    bool // a process is left to end
		unknown   bool // the log can't say which
		unsure    bool // nobody can tell whether the first message arrived
		delivered bool // the log says it did
	}{
		{step: stepPrepared},
		{step: stepWritten},
		{step: stepRegistered, held: true},
		{step: stepComposed, held: true},
		{step: stepLogged, held: true},
		{step: stepStarting, held: true, unknown: true},
		{step: stepProcess, held: true, orphan: true, unknown: true},
		{step: stepStarted, held: true, orphan: true},
		{step: stepConfirmed, held: true, orphan: true},
		{step: stepSending, held: true, orphan: true, unsure: true},
		{step: stepDelivered, held: true, orphan: true, unsure: true},
		{step: stepSent, held: true, orphan: true, delivered: true},
	} {
		for _, listed := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, listed %v", c.step, listed), func(t *testing.T) {
				w := newWorld(t)
				if !listed {
					w.unlisted()
				}
				w.killAt(c.step)
				m := w.open()

				if c.step == stepPrepared || listed && !c.held {
					names, err := w.dir.List(logDir)
					if l := m.List(); len(l) != 0 || len(names) != 0 || err != nil {
						t.Fatalf("listed %+v, with the logs %q, %v", l, names, err)
					}
					return
				}
				s := only(t, m)
				if s.Instance != "/work/instance-1" || s.Registered.IsZero() {
					t.Errorf("session = %+v", s)
				}
				if !listed && c.unknown {
					// It could be running, so nothing starts another.
					for range 2 {
						wantState(t, only(t, m), Stopped, WhyUnknown)
						for _, act := range []func(context.Context, hostlib.SessionID) error{m.Resume, m.End} {
							if r := wantRefusal(t, act(t.Context(), s.ID), ReasonProcessAlive); r.Detail != WhyUnknown {
								t.Errorf("detail = %q", r.Detail)
							}
						}
						m = w.restart()
					}
					if len(w.procs.orphans) != 0 {
						t.Errorf("ended %v", w.procs.orphans)
					}
					return
				}
				if got := len(w.procs.orphans) == 1; got != c.orphan {
					t.Errorf("ended processes %v, want one: %v", w.procs.orphans, c.orphan)
				}
				wantState(t, s, Stopped, WhyAppEnded)
				m = w.restart()
				wantState(t, only(t, m), Stopped, WhyAppEnded)

				if !c.held {
					// niwa never registered it, and says so.
					if m.Resume(t.Context(), s.ID) == nil {
						t.Error("it resumed a session niwa doesn't have")
					}
					return
				}
				if err := m.Resume(t.Context(), s.ID); err != nil {
					t.Fatal(err)
				}
				s = only(t, m)
				wantState(t, s, Running, "")
				resend := !c.unsure && !c.delivered
				if s.DispatchID == "" || s.Working != resend || s.FirstMessageUnsure != c.unsure {
					t.Errorf("session = %+v", s)
				}
				r := w.lib.Resumes()
				if (r[0].Message == "hello") == c.delivered || r[0].NotStarted == c.delivered || r[0].SessionID != s.ID || r[0].Instance != s.Instance || r[0].Shell != "/bin/zsh" {
					t.Errorf("resume = %+v", r[0])
				}
				// It's sent only when the log says it never was.
				var want []string
				if resend {
					want = []string{"hello"}
				}
				if got := w.procs.latest().messages(); !slices.Equal(got, want) {
					t.Errorf("the resume sent %q, want %q", got, want)
				}
				// A session that turned out to have a conversation is asked for again.
				again := c.step == stepDelivered
				if again != (len(r) == 2) || again && (r[1].NotStarted || r[1].Message != "") {
					t.Errorf("resumes = %+v", r)
				}
			})
		}
	}
}

// Once the first message has been sent, it isn't needed again.
func TestASentFirstMessageIsNeverSentAgain(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	for range 2 {
		if err := errors.Join(m.Stop(t.Context(), s.ID), m.Resume(t.Context(), s.ID)); err != nil {
			t.Fatal(err)
		}
		if got := w.procs.latest().messages(); len(got) != 0 {
			t.Errorf("the resume sent %q", got)
		}
		m = w.restart()
		if err := m.Resume(t.Context(), s.ID); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range w.lib.Resumes() {
		if r.NotStarted || r.Message != "" {
			t.Errorf("resume = %+v", r)
		}
	}
}

// A process whose hooks aren't confirmed can leave a conversation behind. The
// first message still goes, once, when a resume works.
func TestAHookFailureLeavesTheMessageToSend(t *testing.T) {
	for _, conversation := range []bool{false, true} {
		w := newWorld(t)
		m := w.open()
		w.lib.Fail("ConfirmHooks", &hostlib.Refusal{Reason: hostlib.ReasonHooksNotConfirmed})
		s, err := m.Start(t.Context(), StartRequest{Workspace: "/work", Message: "hello"})
		wantRefusal(t, err, hostlib.ReasonHooksNotConfirmed)
		if conversation {
			w.lib.SetConversation(s.ID)
		}
		var sent []string
		for i := range 3 { // the hooks fail again, and then don't
			if i == 1 {
				w.lib.Fail("ConfirmHooks", nil)
			}
			if err := m.Resume(t.Context(), s.ID); (err != nil) != (i == 0) {
				t.Fatalf("resume %d: %v", i, err)
			}
			if s := only(t, m); s.FirstMessageUnsure || s.Working != (i == 1) {
				t.Errorf("resume %d: %+v", i, s)
			}
			sent = append(sent, w.procs.latest().messages()...)
			m = w.restart()
		}
		if !slices.Equal(sent, []string{"hello"}) {
			t.Errorf("with a conversation %v, sent %q", conversation, sent)
		}
	}
}

// A send that failed may have arrived, so the person decides.
func TestAFirstMessageThatMayNotHaveArrived(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	w.procs.sendErr = errors.New("write: hunter2")
	s, err := m.Start(t.Context(), StartRequest{Workspace: "/work", Message: "hello"})
	if err == nil || !s.FirstMessageUnsure {
		t.Fatalf("session = %+v, %v", s, err)
	}
	w.wantLog(s.ID, "prepared", "registered", "starting", "started", "sending", "stopped "+WhyStartFailed)
	w.procs.sendErr = nil
	for range 2 {
		m = w.restart()
		if err := m.Resume(t.Context(), s.ID); err != nil {
			t.Fatal(err)
		}
		if got := w.procs.latest().messages(); len(got) != 0 {
			t.Errorf("the resume sent %q", got)
		}
		if s := only(t, m); !s.FirstMessageUnsure || s.Working {
			t.Errorf("session = %+v", s)
		}
	}
	if err := m.Message(t.Context(), s.ID, "hello"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if only(t, m).FirstMessageUnsure {
			t.Error("it's still unsure after the person's message")
		}
		m = w.restart()
	}
}

// A stop ends the wait at once, however long the process takes to exit.
func TestAStopDuringTheWaitDoesntWaitForTheExit(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	w.lib.HangHooks(true)
	hold := make(chan struct{})
	w.after = func(step string) {
		if step == stepStarted {
			p := w.procs.latest()
			p.mu.Lock()
			p.hold = hold
			p.mu.Unlock()
		}
	}
	m.after = w.after
	started, stopped := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := m.Start(context.Background(), StartRequest{Workspace: "/work", Message: "hello"})
		started <- err
	}()
	eventually(t, "the wait", func() bool { return slices.Contains(w.lib.Calls(), "ConfirmHooks") })
	go func() { stopped <- m.Stop(context.Background(), only(t, m).ID) }()
	// The start gives up its wait and ends the process too.
	eventually(t, "the end of the wait", func() bool { return len(w.procs.latest().endings()) == 2 })
	close(hold)
	if err := <-stopped; err != nil {
		t.Error(err)
	}
	wantRefusal(t, <-started, ReasonNotRunning)
	wantState(t, only(t, m), Stopped, WhyStopped)
}

// A niwa that lists no holds leaves the logs to say what there is.
func TestHoldsThatArentListed(t *testing.T) {
	w := newWorld(t)
	w.every = time.Millisecond
	w.unlisted()
	m := w.open()
	s := w.start()

	// Nothing is taken for removed, by a sweep or by a restart.
	calls := len(w.lib.Calls())
	eventually(t, "two sweeps", func() bool { return len(w.lib.Calls()) > calls+2 })
	wantState(t, only(t, m), Running, "")
	w.procs.orphanErr = errors.New("another program")
	for range 2 {
		m = w.restart()
		wantState(t, only(t, m), Stopped, WhyUnconfirmed)
		wantRefusal(t, m.Resume(t.Context(), s.ID), ReasonProcessAlive)
		wantRefusal(t, m.End(t.Context(), s.ID), ReasonProcessAlive)
	}
	// Once it can be confirmed, the resume ends it first.
	w.procs.orphanErr = nil
	if err := m.Resume(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w.procs.orphans, []int{1}) {
		t.Errorf("ended %v", w.procs.orphans)
	}
	// One that had exited is no reason to refuse.
	w.kill()
	w.procs.latest().exit("exit status 1")
	m = w.open()
	wantState(t, only(t, m), Stopped, WhyAppEnded)
	if err := m.End(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	wantState(t, only(t, w.restart()), Finished, "")

	// One already logged as removed, when holds were listed, stays so.
	if err := w.dir.AppendLine(logPath(s.ID), []byte(`{"event":"removed"}`)); err != nil {
		t.Fatal(err)
	}
	m = w.restart()
	wantState(t, only(t, m), Removed, "")

	// A log whose only line is lost can't say what's running, or where.
	if err := os.WriteFile(filepath.Join(w.path, logPath(s.ID)), make([]byte, maxLine+1), 0o600); err != nil {
		t.Fatal(err)
	}
	m = w.restart()
	wantState(t, only(t, m), Stopped, WhyDamaged)
	wantRefusal(t, m.Resume(t.Context(), s.ID), ReasonLogUnreadable)
}

// A first line cut short was written before niwa was asked for the session.
func TestAFirstLineCutShort(t *testing.T) {
	w := newWorld(t)
	w.unlisted()
	w.open()
	path := filepath.Join(w.path, logPath("1f0c9a52-7b1e-4c3d-9a10-0123456789ab"))
	if err := os.WriteFile(path, []byte(`{"event":"prep`), 0o600); err != nil {
		t.Fatal(err)
	}
	if l := w.restart().List(); len(l) != 0 {
		t.Errorf("listed %+v", l)
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the log is still there: %v", err)
	}
}

// While niwa confirms a process's hooks nothing is sent to it, and whatever
// ends it ends the wait.
func TestWaitingForTheHooks(t *testing.T) {
	for _, c := range []struct {
		name string
		end  func(*world, hostlib.SessionID) error
		why  string
	}{
		{"stop", func(w *world, id hostlib.SessionID) error { return w.m.Stop(context.Background(), id) }, WhyStopped},
		{"quit", func(w *world, _ hostlib.SessionID) error { return w.m.Quit(context.Background()) }, WhyAppQuit},
		{"exit", func(w *world, _ hostlib.SessionID) error { w.procs.latest().exit("exit status 1"); return nil }, "exit status 1"},
	} {
		for _, resumed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, resumed %v", c.name, resumed), func(t *testing.T) {
				w := newWorld(t)
				m := w.open()
				act := func() error {
					_, err := m.Start(context.Background(), StartRequest{Workspace: "/work", Message: "hello"})
					return err
				}
				if resumed {
					s := w.start()
					if err := m.Stop(t.Context(), s.ID); err != nil {
						t.Fatal(err)
					}
					act = func() error { return m.Resume(context.Background(), s.ID) }
				}
				before := w.procs.latest()
				w.lib.HangHooks(true)
				done := make(chan error, 1)
				go func() { done <- act() }()
				eventually(t, "the process", func() bool {
					l := m.List()
					return w.procs.latest() != before && len(l) == 1 && l[0].State == Running
				})
				s := only(t, m)
				if !s.Working {
					t.Error("it reads as waiting for the person")
				}
				wantRefusal(t, m.Message(t.Context(), s.ID, "x"), ReasonStarting)
				wantRefusal(t, m.Interrupt(t.Context(), s.ID), ReasonStarting)

				if err := c.end(w, s.ID); err != nil {
					t.Fatal(err)
				}
				select {
				case err := <-done:
					if err == nil {
						t.Error("the start didn't fail")
					}
				case <-time.After(5 * time.Second):
					t.Fatal("the wait went on")
				}
				wantState(t, only(t, m), Stopped, c.why)
				p := w.procs.latest()
				if got := p.messages(); len(got) != 0 || !p.exited {
					t.Errorf("exited %v, sent %q", p.exited, got)
				}
				if c.name == "quit" {
					return
				}
				w.lib.HangHooks(false)
				if err := m.Resume(t.Context(), s.ID); err != nil {
					t.Fatal(err)
				}
				if err := m.Message(t.Context(), s.ID, "more"); err != nil {
					t.Error(err)
				}
			})
		}
	}
}

func TestStartFailsAfterRegistering(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(*world)
		why  string
		log  []string
	}{
		{"composing", func(w *world) { w.lib.Fail("ComposeLaunch", &hostlib.Refusal{Reason: hostlib.ReasonLowDisk}) }, WhyStartFailed + ": low-disk", []string{"prepared", "registered"}},
		{"the process", func(w *world) { w.procs.startErr = errors.New("exec: SECRET=hunter2") }, WhyStartFailed, []string{"prepared", "registered", "starting"}},
		{"the hooks", func(w *world) {
			w.lib.Fail("ConfirmHooks", &hostlib.Refusal{Reason: hostlib.ReasonHooksNotConfirmed})
		}, WhyStartFailed + ": hooks-not-confirmed", []string{"prepared", "registered", "starting", "started"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			m := w.open()
			c.set(w)
			s, err := m.Start(t.Context(), StartRequest{Workspace: "/work", Message: "hello"})
			if err == nil {
				t.Fatal("the start didn't fail")
			}
			wantState(t, s, Stopped, c.why)
			if p := w.procs.latest(); p != nil && (!p.exited || len(p.messages()) != 0) {
				t.Errorf("a process is left, or was sent %q", p.messages())
			}
			w.wantLog(s.ID, append(c.log, "stopped "+c.why)...)
			m = w.restart()
			wantState(t, only(t, m), Stopped, c.why)
			w.lib.Fail("ComposeLaunch", nil)
			w.lib.Fail("ConfirmHooks", nil)
			w.procs.startErr = nil
			if err := m.Resume(t.Context(), s.ID); err != nil {
				t.Fatal(err)
			}
			if got := w.procs.latest().messages(); !slices.Equal(got, []string{"hello"}) {
				t.Errorf("the resume sent %q", got)
			}
		})
	}
}

// A session whose start can't be logged isn't left running.
func TestStartThatCantBeLogged(t *testing.T) {
	for _, step := range []string{stepComposed, stepProcess} {
		t.Run(step, func(t *testing.T) {
			w := newWorld(t)
			w.after = func(s string) {
				if s == step {
					w.dir.Close()
				}
			}
			m := w.open()
			s, err := m.Start(t.Context(), StartRequest{Workspace: "/work", Message: "hello"})
			if err == nil {
				t.Fatal("the start didn't fail")
			}
			wantState(t, s, Stopped, WhyStartFailed)
			if p := w.procs.latest(); (p != nil) != (step == stepProcess) || p != nil && !p.exited {
				t.Errorf("process = %v, want none left", p)
			}
			if p := w.procs.latest(); p != nil && len(p.messages()) != 0 {
				t.Errorf("it was sent %q", p.messages())
			}
		})
	}
}

func TestStopResumeAndEnd(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	ctx := t.Context()
	wantRefusal(t, m.Resume(ctx, s.ID), ReasonRunning)
	if err := m.Stop(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	wantState(t, only(t, m), Stopped, WhyStopped)
	if got := w.procs.latest().endings(); !slices.Equal(got, []string{"End"}) {
		t.Errorf("the process was ended by %q", got)
	}
	wantRefusal(t, m.Stop(ctx, s.ID), ReasonNotRunning)
	wantRefusal(t, m.Message(ctx, s.ID, "x"), ReasonNotRunning)

	if err := m.Resume(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	if r := w.lib.Resumes()[0]; r.NotStarted || r.SessionID != s.ID {
		t.Errorf("resume = %+v", r)
	}
	if got := only(t, m); got.State != Running || got.Working {
		t.Errorf("after the resume: %+v", got)
	}
	if err := m.End(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	w.wantLog(s.ID, "prepared", "registered", "starting", "started", "sending", "sent", "acted stop", "stopped "+WhyStopped, "acted resume", "starting", "resumed", "acted end", "stopped "+WhyStopped, "ended")

	for range 2 { // before a restart and after it
		wantState(t, only(t, m), Finished, "")
		wantRefusal(t, m.Message(ctx, s.ID, "x"), ReasonFinished)
		wantRefusal(t, m.Resume(ctx, s.ID), ReasonFinished)
		wantRefusal(t, m.End(ctx, s.ID), ReasonFinished)
		wantRefusal(t, m.Dismiss(ctx, s.ID), ReasonNotRemoved)
		m = w.restart()
	}
	wantRefusal(t, m.Stop(ctx, "nothing"), ReasonUnknown)
}

func TestEndAStoppedSession(t *testing.T) {
	w := newWorld(t)
	w.open()
	s := w.start()
	m := w.restart()
	if err := m.End(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	wantState(t, only(t, m), Finished, "")
}

func TestAHeldLockRefuses(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	ctx := t.Context()
	theirs, err := w.lib.Lock(ctx, s.Instance, "a removal")
	if err != nil {
		t.Fatal(err)
	}
	for name, act := range map[string]func(context.Context, hostlib.SessionID) error{"stop": m.Stop, "end": m.End} {
		if r := wantRefusal(t, act(ctx, s.ID), hostlib.ReasonLockHeld); r.LockHolder != "a removal" {
			t.Errorf("%s names %q", name, r.LockHolder)
		}
	}
	wantState(t, only(t, m), Running, "")
	w.procs.latest().exit("exit status 1")
	eventually(t, "the exit", func() bool { return only(t, m).State == Stopped })
	wantRefusal(t, m.Resume(ctx, s.ID), hostlib.ReasonLockHeld)
	w.wantLog(s.ID, "prepared", "registered", "starting", "started", "sending", "sent", "stopped exit status 1")

	if err := theirs.Release(); err != nil {
		t.Fatal(err)
	}
	// Each act gives the lock back, a refused one included.
	wantRefusal(t, m.Stop(ctx, s.ID), ReasonNotRunning)
	if err := errors.Join(m.Resume(ctx, s.ID), m.Stop(ctx, s.ID), m.End(ctx, s.ID)); err != nil {
		t.Fatal(err)
	}
}

func TestResumeRefusesWhileAProcessIsAlive(t *testing.T) {
	w := newWorld(t)
	w.open()
	s := w.start()
	w.procs.orphanErr = errors.New("another program")
	m := w.restart()
	wantState(t, only(t, m), Stopped, WhyUnconfirmed)
	wantRefusal(t, m.Resume(t.Context(), s.ID), ReasonProcessAlive)
	// Nor can it be called finished.
	wantRefusal(t, m.End(t.Context(), s.ID), ReasonProcessAlive)
	m = w.restart()
	wantState(t, only(t, m), Stopped, WhyUnconfirmed)

	// niwa seeing none isn't enough while the log's own can't be confirmed.
	w.lib.SetLive(s.ID, nil)
	wantRefusal(t, m.Resume(t.Context(), s.ID), ReasonProcessAlive)

	// The resume tries again to end it.
	w.procs.orphanErr = nil
	if err := m.Resume(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w.procs.orphans, []int{1}) {
		t.Errorf("ended %v", w.procs.orphans)
	}
}

// lockAfter is a library whose next Lock first waits for something else that
// holds it.
type lockAfter struct {
	hostlib.Library
	first func()
}

func (l *lockAfter) Lock(ctx context.Context, instance, holder string) (hostlib.Lock, error) {
	if f := l.first; f != nil {
		l.first = nil
		f()
	}
	return l.Library.Lock(ctx, instance, holder)
}

// The session may change between an act's first look and its lock.
func TestAnActLooksAgainUnderTheLock(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	if err := m.Stop(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	m.Library = &lockAfter{w.lib, func() {
		if err := m.End(t.Context(), s.ID); err != nil {
			t.Error(err)
		}
	}}
	if m.Resume(t.Context(), s.ID) == nil {
		t.Error("it resumed a finished session")
	}
	wantState(t, only(t, m), Finished, "")
	if n := len(w.lib.Resumes()); n != 0 {
		t.Errorf("composed %d resumes", n)
	}
}

// The first message goes only after its sending line is on disk, to a process
// that isn't being ended. Until then a later resume still has it to send.
func TestTheFirstMessageWaitsForItsLine(t *testing.T) {
	for name, interrupt := range map[string]func(*world, *manager){
		"the disk fails": func(w *world, _ *manager) { w.dir.Close() },
		"it's stopped": func(w *world, m *manager) {
			if err := m.Stop(context.Background(), m.List()[0].ID); err != nil {
				w.t.Error(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			var m *manager
			w.after = func(step string) {
				if step == stepConfirmed {
					w.after = func(string) {}
					interrupt(w, m)
				}
			}
			m = w.open()
			if _, err := m.Start(t.Context(), StartRequest{Workspace: "/work", Message: "go"}); err == nil {
				t.Fatal("the start didn't fail")
			}
			if got := w.procs.latest().messages(); len(got) != 0 {
				t.Fatalf("sent %q", got)
			}
			w.after = func(string) {}
			m = w.restart()
			s := only(t, m)
			if s.FirstMessageUnsure {
				t.Error("it can't tell whether the message went")
			}
			if err := m.Resume(t.Context(), s.ID); err != nil {
				t.Fatal(err)
			}
			if got := w.procs.latest().messages(); !slices.Equal(got, []string{"go"}) {
				t.Errorf("sent %q", got)
			}
		})
	}
}

// bunki left nothing running, but the session was resumed somewhere else since.
func TestResumeRefusesAProcessOnlyNiwaKnows(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	if err := m.Stop(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	w.lib.SetLive(s.ID, &hostlib.LiveProcess{PID: 99, Started: began})
	for _, act := range []func(context.Context, hostlib.SessionID) error{m.Resume, m.End} {
		err := act(t.Context(), s.ID)
		wantRefusal(t, err, ReasonProcessAlive)
		if !strings.Contains(err.Error(), "99") {
			t.Errorf("%q doesn't name the process", err)
		}
	}
	if len(w.lib.Resumes()) != 0 || len(w.procs.orphans) != 0 {
		t.Errorf("composed %v, ended %v", w.lib.Resumes(), w.procs.orphans)
	}
	wantState(t, only(t, m), Stopped, WhyStopped)
}

// niwa's word of a session's process and the log's needn't agree. Every process
// either names is ended before the session comes to rest.
func TestNiwaAndTheLogNameDifferentProcesses(t *testing.T) {
	for _, c := range []struct {
		name string
		live *hostlib.LiveProcess
		want []int
	}{
		// bunki was killed after logging it and before niwa saw it.
		{name: "none", want: []int{1}},
		{name: "the same with no start time", live: &hostlib.LiveProcess{PID: 1}, want: []int{1}},
		{name: "another", live: &hostlib.LiveProcess{PID: 7, Started: began}, want: []int{1, 7}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.open()
			s := w.start()
			w.lib.SetLive(s.ID, c.live)

			w.procs.orphanErr = errors.New("can't tell")
			m := w.restart()
			wantState(t, only(t, m), Stopped, WhyUnconfirmed)
			wantRefusal(t, m.Resume(t.Context(), s.ID), ReasonProcessAlive)

			w.procs.orphanErr = nil
			m = w.restart()
			wantState(t, only(t, m), Stopped, WhyAppEnded)
			slices.Sort(w.procs.orphans)
			if !slices.Equal(w.procs.orphans, c.want) {
				t.Errorf("ended %v, want %v", w.procs.orphans, c.want)
			}
			if err := m.Resume(t.Context(), s.ID); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A log that stops at starting, or has lost its lines, names no process. niwa may,
// and an act tries again to end that one, without another restart.
func TestAnActEndsAProcessOnlyNiwaNamed(t *testing.T) {
	for name, spoil := range map[string]func(*world, hostlib.SessionID) error{
		"starting": func(w *world, id hostlib.SessionID) error {
			return w.dir.AppendLine(logPath(id), []byte(`{"event":"starting"}`))
		},
		"damaged": func(w *world, id hostlib.SessionID) error {
			return os.WriteFile(filepath.Join(w.path, logPath(id)), make([]byte, maxLine+1), 0o600)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.open()
			s := w.start()
			if err := spoil(w, s.ID); err != nil {
				t.Fatal(err)
			}
			w.procs.orphanErr = errors.New("can't tell")
			m := w.restart()
			wantRefusal(t, m.Resume(t.Context(), s.ID), ReasonProcessAlive)

			w.procs.orphanErr = nil
			if err := m.Resume(t.Context(), s.ID); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(w.procs.orphans, []int{1}) {
				t.Errorf("ended %v", w.procs.orphans)
			}
		})
	}
}

func TestWithLive(t *testing.T) {
	for _, c := range []struct {
		name      string
		log, niwa hostlib.LiveProcess
		want      []hostlib.LiveProcess
	}{
		{"the same", hostlib.LiveProcess{PID: 1, Started: 5}, hostlib.LiveProcess{PID: 1, Started: 5}, []hostlib.LiveProcess{{PID: 1, Started: 5}}},
		{"no time from niwa", hostlib.LiveProcess{PID: 1, Started: 5}, hostlib.LiveProcess{PID: 1}, []hostlib.LiveProcess{{PID: 1, Started: 5}}},
		{"no time in the log", hostlib.LiveProcess{PID: 1}, hostlib.LiveProcess{PID: 1, Started: 5}, []hostlib.LiveProcess{{PID: 1, Started: 5}}},
		{"a reused id", hostlib.LiveProcess{PID: 1, Started: 5}, hostlib.LiveProcess{PID: 1, Started: 9}, []hostlib.LiveProcess{{PID: 1, Started: 5}, {PID: 1, Started: 9}}},
		{"another id", hostlib.LiveProcess{PID: 1, Started: 5}, hostlib.LiveProcess{PID: 2, Started: 5}, []hostlib.LiveProcess{{PID: 1, Started: 5}, {PID: 2, Started: 5}}},
	} {
		log := []hostlib.LiveProcess{c.log}
		if got := withLive(log, &c.niwa); !slices.Equal(got, c.want) || log[0] != c.log {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// An ended session has no process, whatever its log named before: another
// program with that process id by now doesn't keep it from reading removed.
func TestAnEndedSessionForgetsItsProcess(t *testing.T) {
	w := newWorld(t)
	w.open()
	s := w.start()
	w.procs.orphanErr = errors.New("another program")
	m := w.restart()
	wantState(t, only(t, m), Stopped, WhyUnconfirmed)
	w.procs.orphanErr = nil
	if err := m.End(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}

	w.procs.gone = map[int]bool{}
	w.procs.orphanErr = errors.New("another program")
	wantState(t, only(t, w.restart()), Finished, "")
	w.lib.DropHold(s.ID)
	wantState(t, only(t, w.restart()), Removed, "")
}

func TestRestartJoinsHoldsAndLogs(t *testing.T) {
	w := newWorld(t)
	w.open()
	s := w.start()
	m := w.restart()
	wantState(t, only(t, m), Stopped, WhyAppEnded)
	if err := m.Resume(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	if err := m.Message(t.Context(), s.ID, "x"); err != nil { // an act last
		t.Fatal(err)
	}
	m = w.restart()
	wantState(t, only(t, m), Stopped, WhyAppEnded)

	// A log with no hold, through a restart, until it's dismissed.
	w.lib.DropHold(s.ID)
	for range 2 {
		m = w.restart()
		got := only(t, m)
		wantState(t, got, Removed, "")
		if got.Instance != "" || got.ID != s.ID {
			t.Errorf("session = %+v", got)
		}
	}
	for _, act := range []func(context.Context, hostlib.SessionID) error{m.Stop, m.Resume, m.End, m.Interrupt} {
		wantRefusal(t, act(t.Context(), s.ID), ReasonRemoved)
	}
	if err := m.Dismiss(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(w.path, logPath(s.ID))); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the log is still there: %v", err)
	}
	if l := append(m.List(), w.restart().List()...); len(l) != 0 {
		t.Errorf("listed %+v", l)
	}
}

// A hold that went while bunki wasn't running, or while the process an earlier
// bunki left couldn't be confirmed, doesn't hide that process: the session
// reads removed only once it's gone.
func TestAVanishedHoldWithAProcessLeft(t *testing.T) {
	for _, c := range []struct {
		name      string
		confirmed bool // the process can be confirmed at open
		held      bool // the hold is still there at open
		noLog     bool
	}{
		{name: "gone at open", confirmed: true},
		{name: "gone at open, unconfirmed"},
		{name: "gone later", held: true},
		{name: "gone later, with no log", held: true, noLog: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.open()
			s := w.start()
			w.kill()
			if !c.held {
				w.lib.DropHold(s.ID)
			}
			if c.noLog {
				if err := os.Remove(filepath.Join(w.path, logPath(s.ID))); err != nil {
					t.Fatal(err)
				}
			}
			if !c.confirmed {
				w.procs.orphanErr = errors.New("another program")
			}
			m := w.restart()
			if !c.confirmed {
				wantState(t, only(t, m), Stopped, WhyUnconfirmed)
				w.lib.DropHold(s.ID)
				m.sweep()
				m.acts.Wait()
				wantState(t, only(t, m), Stopped, WhyUnconfirmed)
				wantRefusal(t, m.Resume(t.Context(), s.ID), ReasonRemoved)
				wantRefusal(t, m.Dismiss(t.Context(), s.ID), ReasonNotRemoved)

				w.procs.orphanErr = nil
				m.sweep()
				m.acts.Wait()
			}
			wantState(t, only(t, m), Removed, "")
			if !slices.Equal(w.procs.orphans, []int{1}) {
				t.Errorf("ended %v", w.procs.orphans)
			}
			// Another program may have the process id by the next open.
			w.procs.gone = map[int]bool{}
			w.procs.orphanErr = errors.New("another program")
			m = w.restart()
			wantState(t, only(t, m), Removed, "")
			if err := m.Dismiss(t.Context(), s.ID); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Having no log is said again once a process that couldn't be confirmed is
// gone.
func TestALostLogWithAnUnconfirmedProcess(t *testing.T) {
	w := newWorld(t)
	w.open()
	s := w.start()
	if err := os.Remove(filepath.Join(w.path, logPath(s.ID))); err != nil {
		t.Fatal(err)
	}
	w.procs.orphanErr = errors.New("another program")
	wantState(t, only(t, w.restart()), Stopped, WhyUnconfirmed)
	w.procs.orphanErr = nil
	wantState(t, only(t, w.restart()), Stopped, WhyNoLog)
}

func TestOddHoldsAndFiles(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	id, good := m.copyID, hostlib.SessionID("1f0c9a52-7b1e-4c3d-9a10-0123456789ab")
	w.lib.AddHold(id, hostlib.Hold{DispatchID: "a", SessionID: "../../escape", Instance: "/work/a"})
	w.lib.AddHold("another copy", hostlib.Hold{DispatchID: "b", SessionID: good, Instance: "/work/b"})
	notes := filepath.Join(w.path, logDir, "notes.jsonl")
	if err := os.WriteFile(notes, []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if l := w.restart().List(); len(l) != 0 {
		t.Fatalf("listed %+v", l)
	}
	if _, err := os.Stat(notes); err != nil {
		t.Error(err)
	}
	w.lib.AddHold(id, hostlib.Hold{DispatchID: "c", SessionID: good, Instance: "/work/c"})
	m = w.restart()
	wantState(t, only(t, m), Stopped, WhyNoLog)
	if err := m.End(t.Context(), good); err != nil {
		t.Fatal(err)
	}
	wantState(t, only(t, w.restart()), Finished, "")
}

// With no log bunki doesn't know the first message, so a resume passes none.
func TestALostLogWithALiveProcess(t *testing.T) {
	w := newWorld(t)
	w.open()
	s := w.start()
	if err := os.Remove(filepath.Join(w.path, logPath(s.ID))); err != nil {
		t.Fatal(err)
	}
	m := w.restart()
	if len(w.procs.orphans) != 1 {
		t.Error("the process wasn't ended")
	}
	wantState(t, only(t, m), Stopped, WhyNoLog)
	m = w.restart()
	wantState(t, only(t, m), Stopped, WhyNoLog)
	if err := m.Resume(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	if r := w.lib.Resumes()[0]; r.NotStarted || r.Message != "" {
		t.Errorf("resume = %+v", r)
	}
}

func TestAnUnreadableLog(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	w := newWorld(t)
	w.open()
	s := w.start()
	path := filepath.Join(w.path, logPath(s.ID))
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	m := w.restart()
	if err := os.Chmod(path, 0o600); err != nil { // so that it takes lines again
		t.Fatal(err)
	}
	wantState(t, only(t, m), Stopped, WhyUnreadable)
	if len(w.procs.orphans) != 1 {
		t.Error("the process wasn't ended")
	}

	// No restart would see it end, so it can't be, whatever it does next.
	refused := func(state State, why string) {
		t.Helper()
		wantRefusal(t, m.End(t.Context(), s.ID), ReasonLogUnreadable)
		wantState(t, only(t, m), state, why)
	}
	refused(Stopped, WhyUnreadable)
	if err := m.Resume(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	refused(Running, "")
	if err := m.Stop(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	refused(Stopped, WhyStopped)
}

func TestOpenFailsWhenTheHoldsCantBeRead(t *testing.T) {
	w := newWorld(t)
	w.lib.Fail("OwnHolds", errors.New("no"))
	dir, err := appdata.Open(w.path)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	c := Config{Dir: dir, Library: w.lib, Processes: w.procs, Requests: permreq.NewHosted(nil), Log: &w.own, Credential: credential}
	if _, err := Open(t.Context(), c); err == nil {
		t.Error("it opened without the holds")
	}
	c.Log = nil
	if _, err := Open(t.Context(), c); err == nil || !strings.Contains(err.Error(), "own log") {
		t.Errorf("err = %v, want it to ask for bunki-core's own log", err)
	}
	c.Log, c.Credential = &w.own, ""
	if _, err := Open(t.Context(), c); err == nil || !strings.Contains(err.Error(), "credential") {
		t.Errorf("err = %v, want it to ask for the credential to look for", err)
	}
}

func TestTheProcessExitsByItself(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	long := strings.Repeat("é", maxWhy)
	w.procs.latest().exit(long)
	eventually(t, "the exit", func() bool { return only(t, m).State == Stopped })
	got := only(t, m)
	if got.Why == "" || len(got.Why) > maxWhy || !strings.HasPrefix(long, got.Why) || got.Working {
		t.Errorf("session = %+v", got)
	}
	w.wantLog(s.ID, "prepared", "registered", "starting", "started", "sending", "sent", "stopped "+got.Why)
}

// The page's fonts don't draw U+FFFD, so the reason mustn't hold it.
func TestAReasonThatIsntUTF8(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	w.procs.latest().exit("exit \xff\xfe 1")
	eventually(t, "the exit", func() bool { return only(t, m).State == Stopped })
	wantState(t, only(t, m), Stopped, "exit ? 1")
	w.wantLog(s.ID, "prepared", "registered", "starting", "started", "sending", "sent", "stopped exit ? 1")
}

func TestAProcessThatCantBeEndedStillReadsRunning(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	p := w.procs.latest()
	p.stuck = errors.New("still there")
	if m.Stop(t.Context(), s.ID) == nil || m.End(t.Context(), s.ID) == nil {
		t.Fatal("it was said to have ended")
	}
	wantState(t, only(t, m), Running, "")
	w.wantLog(s.ID, "prepared", "registered", "starting", "started", "sending", "sent", "acted stop", "acted end")
	// The failed stop's reason isn't kept for a later exit.
	p.exit("exit status 1")
	eventually(t, "the exit", func() bool { return only(t, m).State == Stopped })
	wantState(t, only(t, m), Stopped, "exit status 1")
}

func TestQuit(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	a := w.start()
	pa := w.procs.latest()
	b := w.start()
	pb := w.procs.latest()
	// Neither ends until both are told to.
	hold := make(chan struct{})
	pa.hold, pb.hold = hold, hold
	quit := make(chan error, 1)
	go func() { quit <- m.Quit(context.Background()) }()
	eventually(t, "both endings", func() bool { return len(pa.endings()) == 1 && len(pb.endings()) == 1 })
	close(hold)
	if err := <-quit; err != nil {
		t.Fatal(err)
	}
	for _, s := range []Session{a, b} {
		w.wantLog(s.ID, "prepared", "registered", "starting", "started", "sending", "sent", "stopped "+WhyAppQuit)
	}
	if got := pa.endings(); !slices.Equal(got, []string{"EndNow"}) {
		t.Errorf("the process was ended by %q", got)
	}
	_, err := m.Start(t.Context(), StartRequest{Workspace: "/work", Message: "hello"})
	wantRefusal(t, err, ReasonQuitting)
	wantRefusal(t, m.Resume(t.Context(), a.ID), ReasonQuitting)
	for _, s := range w.restart().List() {
		wantState(t, s, Stopped, WhyAppQuit)
	}
}

// A quit during a start waits for it, and leaves no process.
func TestQuitDuringAStart(t *testing.T) {
	for _, step := range []string{stepRegistered, stepProcess} {
		t.Run(step, func(t *testing.T) {
			w := newWorld(t)
			quit := make(chan error, 1)
			w.after = func(s string) {
				if s == step {
					go func() { quit <- w.m.Quit(context.Background()) }()
					<-w.m.ctx.Done()
				}
			}
			m := w.open()
			_, _ = m.Start(t.Context(), StartRequest{Workspace: "/work", Message: "hello"})
			if err := <-quit; err != nil {
				t.Fatal(err)
			}
			wantState(t, only(t, m), Stopped, WhyAppQuit)
			if p := w.procs.latest(); p != nil && !p.exited {
				t.Error("a process is left")
			}
		})
	}
}

// A quit that looked for processes just before a start had one finds none to
// end, and waits for the start: it must send nothing, which could hold it up.
func TestNothingIsSentOnceBunkiQuits(t *testing.T) {
	w := newWorld(t)
	w.after = func(step string) {
		if step == stepConfirmed {
			w.m.cancel()
		}
	}
	m := w.open()
	_, err := m.Start(t.Context(), StartRequest{Workspace: "/work", Message: "hello"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
	s := only(t, m)
	wantState(t, s, Stopped, WhyAppQuit)
	w.wantLog(s.ID, "prepared", "registered", "starting", "started", "stopped "+WhyAppQuit)
	if got := w.procs.latest().messages(); len(got) != 0 {
		t.Errorf("sent %q", got)
	}
}

// An event an old process left unread says nothing about the one that a resume
// started since.
func TestALateEventOfAnOldProcess(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	id := w.start().ID
	old := w.procs.latest()
	if err := m.Stop(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if err := m.Resume(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	w.procs.latest().events <- Event{Kind: TurnStarted}
	eventually(t, "the turn's start", func() bool { return only(t, m).Working })
	late := &fakeProcess{f: w.procs, pid: old.pid, id: id, events: make(chan Event, 1)}
	late.events <- Event{Kind: TurnEnded}
	close(late.events)
	m.follow(m.sessions[id], late, make(chan struct{}))
	if got := only(t, m); got.State != Running || !got.Working {
		t.Errorf("session = %+v", got)
	}
}

func TestQuitGivesUpWithItsContext(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	w.start()
	hold := make(chan struct{})
	defer close(hold)
	w.procs.latest().hold = hold
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if err := m.Quit(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
}

func TestAVanishedHold(t *testing.T) {
	// Ending a process from a signal takes up to two seconds and the kill.
	if ending := 3 * time.Second; holdsEvery+ending > 10*time.Second {
		t.Errorf("sweeping every %s can take more than ten seconds", holdsEvery)
	}
	w := newWorld(t)
	w.every = 5 * time.Millisecond
	m := w.open()
	s := w.start()
	first := w.procs.latest()
	kept := w.start()
	hold := make(chan struct{})
	first.mu.Lock()
	first.hold = hold
	first.mu.Unlock()

	w.lib.DropHold(s.ID)
	eventually(t, "the ending", func() bool { return len(first.endings()) > 0 })
	state := func(id hostlib.SessionID) State {
		l := m.List()
		return l[slices.IndexFunc(l, func(s Session) bool { return s.ID == id })].State
	}
	if got := state(s.ID); got != Running {
		t.Errorf("it reads %s while its process is alive", got)
	}
	close(hold)
	eventually(t, "the removal", func() bool { return state(s.ID) == Removed })
	if got := first.endings(); !slices.Equal(got, []string{"EndNow"}) {
		t.Errorf("the process was ended by %q", got)
	}
	if got := state(kept.ID); got != Running {
		t.Errorf("the other session reads %s", got)
	}
	w.wantLog(s.ID, "prepared", "registered", "starting", "started", "sending", "sent", "stopped removed", "removed")

	// Not being able to read the holds removes nothing.
	w.lib.Fail("OwnHolds", errors.New("no"))
	calls := len(w.lib.Calls())
	eventually(t, "two more sweeps", func() bool { return len(w.lib.Calls()) > calls+2 })
	if got := state(kept.ID); got != Running {
		t.Errorf("the other session reads %s", got)
	}
}

// A hold that goes while its session is resumed takes the new process with it.
func TestAHoldVanishesDuringAResume(t *testing.T) {
	for _, stuck := range []bool{false, true} {
		w := newWorld(t)
		m := w.open()
		s := w.start()
		if err := m.Stop(t.Context(), s.ID); err != nil {
			t.Fatal(err)
		}
		w.after = func(step string) {
			if step != stepProcess {
				return
			}
			if stuck {
				w.procs.latest().stuck = errors.New("still there")
			}
			w.lib.DropHold(s.ID)
			m.removed(m.sessions[s.ID])
			wantRefusal(t, m.Dismiss(t.Context(), s.ID), ReasonNotRemoved)
		}
		m.after = w.after
		wantRefusal(t, m.Resume(t.Context(), s.ID), ReasonRemoved)
		p := w.procs.latest()
		if stuck {
			// It's still reachable, by the next sweep and by a quit.
			wantState(t, only(t, m), Running, "")
			p.mu.Lock()
			p.stuck = nil
			p.mu.Unlock()
			m.sweep()
			eventually(t, "the removal", func() bool { return only(t, m).State == Removed })
		}
		wantState(t, only(t, m), Removed, "")
		if !p.exited {
			t.Error("the process is left running")
		}
	}
}

// Nothing but the process's end stops a send that is stuck.
func TestAHoldVanishesDuringAStuckSend(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	w.lib.Fail("ConfirmHooks", errors.New("no hooks"))
	if _, err := m.Start(t.Context(), StartRequest{Workspace: "/work", Message: "x"}); err == nil {
		t.Fatal("it started without its hooks")
	}
	w.lib.Fail("ConfirmHooks", nil)
	s := only(t, m)
	w.procs.sendStuck = true
	sending := make(chan struct{})
	m.after = func(step string) {
		if step == stepSending {
			close(sending)
		}
	}
	resumed := make(chan error, 1)
	go func() { resumed <- m.Resume(t.Context(), s.ID) }()
	<-sending
	w.lib.DropHold(s.ID)
	m.sweep()
	wantRefusal(t, <-resumed, ReasonRemoved)
	wantState(t, only(t, m), Removed, "")
}

// Meanwhile no message gets past the first one, and a stop doesn't ask for the
// lock the resume holds.
func TestAStopDuringAStuckSend(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	w.lib.Fail("ConfirmHooks", errors.New("no hooks"))
	if _, err := m.Start(t.Context(), StartRequest{Workspace: "/work", Message: "x"}); err == nil {
		t.Fatal("it started without its hooks")
	}
	w.lib.Fail("ConfirmHooks", nil)
	s := only(t, m)
	w.procs.sendStuck = true
	sending := make(chan struct{})
	m.after = func(step string) {
		if step == stepSending {
			close(sending)
		}
	}
	resumed := make(chan error, 1)
	go func() { resumed <- m.Resume(t.Context(), s.ID) }()
	<-sending
	wantRefusal(t, m.Message(t.Context(), s.ID, "y"), ReasonStarting)
	if err := m.Stop(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	wantRefusal(t, <-resumed, ReasonNotRunning)
	wantState(t, only(t, m), Stopped, WhyStopped)
}

// A process that won't end holds up no other session's removal.
func TestAStuckEndingHoldsUpNoOther(t *testing.T) {
	w := newWorld(t)
	w.every = 5 * time.Millisecond
	m := w.open()
	a := w.start()
	hold := make(chan struct{})
	defer close(hold)
	p := w.procs.latest()
	p.mu.Lock()
	p.hold = hold
	p.mu.Unlock()
	b := w.start()
	w.lib.DropHold(a.ID)
	eventually(t, "the first ending", func() bool { return len(p.endings()) > 0 })
	w.lib.DropHold(b.ID)
	eventually(t, "the other's removal", func() bool {
		l := m.List()
		return l[slices.IndexFunc(l, func(s Session) bool { return s.ID == b.ID })].State == Removed
	})
	if n := len(p.endings()); n != 1 {
		t.Errorf("the stuck process was ended %d times at once", n)
	}
}

func TestConfigPrintsNoCredential(t *testing.T) {
	c := Config{Credential: credential}
	for _, v := range []any{c, &c, &manager{Config: c}} {
		if got := fmt.Sprintf("%+v", v); strings.Contains(got, credential) {
			t.Errorf("a %T prints as %s", v, got)
		}
	}
}

// Of what a session is given, only its first message and its folder reach the
// data directory, and none of bunki's secrets do.
func TestTheDataDirectoryHoldsNoSecrets(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	if err := errors.Join(m.Message(t.Context(), s.ID, "a later message"), m.Stop(t.Context(), s.ID)); err != nil {
		t.Fatal(err)
	}
	w.procs.startErr = errors.New("exec: SECRET=hunter2 --resume")
	if m.Resume(t.Context(), s.ID) == nil {
		t.Fatal("the resume didn't fail")
	}
	files := 0
	err := filepath.WalkDir(w.path, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files++
		data, err := os.ReadFile(path)
		for _, secret := range []string{"hunter2", "SECRET", "PATH", "a later message", "--session-id", "--resume", credential} {
			if strings.Contains(string(data), secret) {
				t.Errorf("%s holds %q", path, secret)
			}
		}
		if i, err := d.Info(); err != nil || i.Mode().Perm() != 0o600 {
			t.Errorf("%s can be read by others: %v, %v", path, i.Mode(), err)
		}
		return err
	})
	if err != nil || files != 3 { // lock, copy-id and the log
		t.Fatalf("read %d files, %v", files, err)
	}
}

func TestReplayPassesOverALineCutShort(t *testing.T) {
	h, _ := replay([]byte(`{"event":"registered","dispatch_id":"d"}` + "\n" + `{"event":"sta` + "\n" + `{"event":"stopped","why":"x"}` + "\n" + `{"event":"acted","act":"message"}` + "\n" + `{"event":"later"}`))
	if h.last != eventStopped || h.why != "x" || h.dispatchID != "d" || h.left != nil {
		t.Errorf("history = %+v", h)
	}
}

func TestNewSessionID(t *testing.T) {
	a, err := newSessionID()
	b, err2 := newSessionID()
	if err != nil || err2 != nil || a == b || !hostlib.SessionID(a).Valid() {
		t.Errorf("ids = %q, %q", a, b)
	}
}

// Acts that meet leave one stopped line per process and no process.
func TestActsAtOnce(t *testing.T) {
	w := newWorld(t)
	w.every = time.Millisecond
	m := w.open()
	s := w.start()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { _ = m.Stop(context.Background(), s.ID) })
		wg.Go(func() { _ = m.Resume(context.Background(), s.ID) })
		wg.Go(func() { _ = m.Message(context.Background(), s.ID, "x") })
		wg.Go(func() { w.procs.latest().exit("exit status 1") })
		wg.Go(func() { m.List() })
	}
	wg.Wait()
	if err := m.Quit(context.Background()); err != nil {
		t.Fatal(err)
	}
	running := false
	for _, e := range w.log(s.ID) {
		switch {
		case e == eventStarted || e == eventResumed:
			if running {
				t.Fatalf("two processes at once: %q", w.log(s.ID))
			}
			running = true
		case strings.HasPrefix(e, eventStopped):
			if !running {
				t.Fatalf("stopped twice: %q", w.log(s.ID))
			}
			running = false
		}
	}
	if running {
		t.Error("a process is left")
	}
}

func TestCheckLaunch(t *testing.T) {
	good := hostlib.Launch{DispatchID: "a", Dir: "/work/i", Program: "/bin/x"}
	if err := checkLaunch("a", good); err != nil {
		t.Error(err)
	}
	other, dir, program := good, good, good
	other.DispatchID, dir.Dir, program.Program = "b", "i", "x"
	for _, l := range []hostlib.Launch{other, dir, program} {
		if checkLaunch("a", l) == nil {
			t.Errorf("it took %+v", l)
		}
	}
}
