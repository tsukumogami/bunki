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
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/hostlib/hostlibtest"
)

const credential = "the-api-credential"

// fakeProcesses starts nothing: a process is an entry here, and in the fake
// library's list of live ones.
type fakeProcesses struct {
	lib *hostlibtest.Fake

	mu        sync.Mutex
	pid       int
	startErr  error
	orphanErr error
	launches  []hostlib.Launch
	last      *fakeProcess
	orphans   []int // the process ids EndOrphan ended
}

type fakeProcess struct {
	f      *fakeProcesses
	id     hostlib.SessionID
	events chan Event

	mu     sync.Mutex
	exited bool
	stuck  error // what End answers, when it can't end the process
	hold   chan struct{}
	sent   []string
	ended  []string // End or EndNow, call by call
}

func (f *fakeProcesses) Start(_ context.Context, l hostlib.Launch, id hostlib.SessionID) (Process, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return nil, f.startErr
	}
	f.pid++
	f.launches = append(f.launches, l)
	f.last = &fakeProcess{f: f, id: id, events: make(chan Event, 16)}
	f.lib.SetLive(id, &hostlib.LiveProcess{PID: f.pid})
	return f.last, nil
}

func (f *fakeProcesses) EndOrphan(_ context.Context, p hostlib.LiveProcess, id hostlib.SessionID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.orphanErr != nil {
		return f.orphanErr
	}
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
	p.f.lib.SetLive(p.id, nil)
	p.events <- Event{Kind: Exited, Why: why}
	close(p.events)
}

func (p *fakeProcess) end(how string) error {
	p.mu.Lock()
	p.ended = append(p.ended, how)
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

func (p *fakeProcess) End(context.Context) error    { return p.end("End") }
func (p *fakeProcess) EndNow(context.Context) error { return p.end("EndNow") }
func (p *fakeProcess) Events() <-chan Event         { return p.events }
func (p *fakeProcess) Interrupt() error             { return nil }
func (p *fakeProcess) Send(text string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sent = append(p.sent, text)
	return nil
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

	dir *appdata.Dir
	m   *manager
}

func newWorld(t *testing.T) *world {
	lib := hostlibtest.New()
	return &world{
		t: t, path: filepath.Join(t.TempDir(), "bunki"), lib: lib,
		procs: &fakeProcesses{lib: lib},
		env:   []string{"PATH=/usr/bin", "SECRET=hunter2"},
		every: time.Hour,
		after: func(string) {},
	}
}

// open opens the data directory and a manager on it.
func (w *world) open() *manager {
	w.t.Helper()
	dir, err := appdata.Open(w.path)
	if err != nil {
		w.t.Fatal(err)
	}
	m, err := open(w.t.Context(), Config{
		Dir: dir, Library: w.lib, Processes: w.procs,
		CheckTools: func(context.Context) error { return w.tools },
		Env:        w.env, Credential: credential,
		NiwaPath: "/usr/bin/niwa", Shell: "/bin/zsh",
	}, w.every, w.after)
	if err != nil {
		w.t.Fatal(err)
	}
	w.dir, w.m = dir, m
	w.t.Cleanup(func() { m.cancel(); dir.Close() })
	return m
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
func (w *world) log(id hostlib.DispatchID) []string {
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

func (w *world) wantLog(id hostlib.DispatchID, want ...string) {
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

func wantRefusal(t *testing.T, err error, reason hostlib.Reason) *hostlib.Refusal {
	t.Helper()
	var r *hostlib.Refusal
	if !errors.As(err, &r) || r.Reason != reason {
		t.Fatalf("err = %v, want a refusal with %s", err, reason)
	}
	return r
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
	want := []string{"OwnHolds", "Admission", "Prepare", "Register", "ComposeLaunch"}
	if got := w.lib.Calls(); !slices.Equal(got, want) {
		t.Errorf("calls = %q, want %q", got, want)
	}
	w.wantLog(s.ID, "registered", "started")
	l := w.procs.launches[0]
	if l.DispatchID != s.ID || l.FirstMessage != "fix the private thing" || !slices.Equal(l.Args, []string{"--session-id", string(s.SessionID)}) {
		t.Errorf("launch = %+v", l)
	}
	if got := only(t, m); got.ID != s.ID {
		t.Errorf("listed %+v", got)
	}

	p := w.procs.latest()
	p.events <- Event{Kind: TurnEnded}
	eventually(t, "the turn's end", func() bool { return !only(t, m).Working })
	if err := errors.Join(m.Message(t.Context(), s.ID, "more"), m.Interrupt(t.Context(), s.ID)); err != nil {
		t.Fatal(err)
	}
	p.events <- Event{Kind: TurnStarted}
	eventually(t, "the turn's start", func() bool { return only(t, m).Working })
	w.wantLog(s.ID, "registered", "started", "acted message", "acted interrupt")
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
			s, err := m.Start(t.Context(), StartRequest{Workspace: "/work", Authority: c.choice})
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
			_, err := m.Start(t.Context(), StartRequest{Workspace: "/work"})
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

// Every step of a start, with bunki killed right after it.
func TestKilledAfterEachStep(t *testing.T) {
	for _, c := range []struct {
		step       string
		why        string // empty when no session is left
		notStarted bool   // what the next resume says
		orphan     bool   // a process is left to end
	}{
		{step: stepPrepared},
		// niwa holds the session and bunki logged nothing.
		{step: stepRegistered, why: WhyNoLog, notStarted: true},
		{step: stepComposed, why: WhyNoLog, notStarted: true},
		{step: stepLogged, why: WhyAppEnded, notStarted: true},
		{step: stepProcess, why: WhyAppEnded, orphan: true},
		{step: stepStarted, why: WhyAppEnded, orphan: true},
	} {
		t.Run(c.step, func(t *testing.T) {
			w := newWorld(t)
			reached := false
			w.after = func(step string) {
				if step == c.step {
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
				t.Fatal("the start never got there")
			}

			w.after = func(string) {}
			m = w.open()
			if got := len(w.procs.orphans) == 1; got != c.orphan {
				t.Errorf("ended processes %v, want one: %v", w.procs.orphans, c.orphan)
			}
			if c.why == "" {
				if l := m.List(); len(l) != 0 {
					t.Fatalf("listed %+v", l)
				}
				return
			}
			s := only(t, m)
			wantState(t, s, Stopped, c.why)
			m = w.restart()
			wantState(t, only(t, m), Stopped, c.why)

			if err := m.Resume(t.Context(), s.ID); err != nil {
				t.Fatal(err)
			}
			wantState(t, only(t, m), Running, "")
			r := w.lib.Resumes()[0]
			if r.NotStarted != c.notStarted || r.SessionID != s.SessionID || r.Instance != s.Instance || r.Shell != "/bin/zsh" {
				t.Errorf("resume = %+v, want not started %v", r, c.notStarted)
			}
		})
	}
}

func TestStartFailsAfterRegistering(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(*world)
		why  string
	}{
		{"composing", func(w *world) { w.lib.Fail("ComposeLaunch", &hostlib.Refusal{Reason: hostlib.ReasonLowDisk}) }, WhyStartFailed + ": low-disk"},
		{"the process", func(w *world) { w.procs.startErr = errors.New("exec: SECRET=hunter2") }, WhyStartFailed},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			m := w.open()
			c.set(w)
			s, err := m.Start(t.Context(), StartRequest{Workspace: "/work"})
			if err == nil {
				t.Fatal("the start didn't fail")
			}
			wantState(t, s, Stopped, c.why)
			w.wantLog(s.ID, "registered", "stopped "+c.why)
			m = w.restart()
			wantState(t, only(t, m), Stopped, c.why)
			w.lib.Fail("ComposeLaunch", nil)
			w.procs.startErr = nil
			if err := m.Resume(t.Context(), s.ID); err != nil {
				t.Fatal(err)
			}
			if !w.lib.Resumes()[0].NotStarted {
				t.Error("the resume says the session had started")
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
			s, err := m.Start(t.Context(), StartRequest{Workspace: "/work"})
			if err == nil {
				t.Fatal("the start didn't fail")
			}
			wantState(t, s, Stopped, WhyStartFailed)
			if p := w.procs.latest(); (p != nil) != (step == stepProcess) || p != nil && !p.exited {
				t.Errorf("process = %v, want none left", p)
			}
			// A resume continues what a process began, logged or not.
			_ = m.Resume(t.Context(), s.ID)
			if r := w.lib.Resumes(); len(r) != 1 || r[0].NotStarted != (step == stepComposed) {
				t.Errorf("resumed with %+v", r)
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
	if r := w.lib.Resumes()[0]; r.NotStarted || r.SessionID != s.SessionID {
		t.Errorf("resume = %+v", r)
	}
	if got := only(t, m); got.State != Running || got.Working {
		t.Errorf("after the resume: %+v", got)
	}
	if err := m.End(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	w.wantLog(s.ID, "registered", "started", "acted stop", "stopped "+WhyStopped, "acted resume", "resumed", "acted end", "stopped "+WhyStopped, "ended")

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
	for name, act := range map[string]func(context.Context, hostlib.DispatchID) error{"stop": m.Stop, "end": m.End} {
		if r := wantRefusal(t, act(ctx, s.ID), hostlib.ReasonLockHeld); r.LockHolder != "a removal" {
			t.Errorf("%s names %q", name, r.LockHolder)
		}
	}
	wantState(t, only(t, m), Running, "")
	w.procs.latest().exit("exit status 1")
	eventually(t, "the exit", func() bool { return only(t, m).State == Stopped })
	wantRefusal(t, m.Resume(ctx, s.ID), hostlib.ReasonLockHeld)
	w.wantLog(s.ID, "registered", "started", "stopped exit status 1")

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

	w.lib.SetLive(s.SessionID, nil)
	if err := m.Resume(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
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
		if got.Instance != "" || got.SessionID != s.SessionID {
			t.Errorf("session = %+v", got)
		}
	}
	for _, act := range []func(context.Context, hostlib.DispatchID) error{m.Stop, m.Resume, m.End, m.Interrupt} {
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

func TestOddHoldsAndFiles(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	id, good := m.copyID, hostlib.DispatchID("1f0c9a52-7b1e-4c3d-9a10-0123456789ab")
	w.lib.AddHold(id, hostlib.Hold{DispatchID: "../../escape", SessionID: "a", Instance: "/work/a"})
	w.lib.AddHold("another copy", hostlib.Hold{DispatchID: good, SessionID: "b", Instance: "/work/b"})
	if err := os.WriteFile(filepath.Join(w.path, logDir, "notes.jsonl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if l := w.restart().List(); len(l) != 0 {
		t.Fatalf("listed %+v", l)
	}
	w.lib.AddHold(id, hostlib.Hold{DispatchID: good, SessionID: "c", Instance: "/work/c"})
	m = w.restart()
	wantState(t, only(t, m), Stopped, WhyNoLog)
	if err := m.End(t.Context(), good); err != nil {
		t.Fatal(err)
	}
	wantState(t, only(t, w.restart()), Finished, "")
}

// A process shows its session started, whatever became of the log.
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
	if w.lib.Resumes()[0].NotStarted {
		t.Error("the resume says the session never started")
	}
}

func TestAnUnreadableLog(t *testing.T) {
	w := newWorld(t)
	w.open()
	s := w.start()
	path := filepath.Join(w.path, logPath(s.ID))
	if err := os.WriteFile(path, make([]byte, maxLog+1), 0o600); err != nil {
		t.Fatal(err)
	}
	m := w.restart()
	wantState(t, only(t, m), Stopped, WhyUnreadable)
	if len(w.procs.orphans) != 1 {
		t.Error("the process wasn't ended")
	}

	// No restart would see it end, so it can't be, whatever it does next.
	refused := func(state State, why string) {
		t.Helper()
		if m.End(t.Context(), s.ID) == nil {
			t.Errorf("it was ended while %s", state)
		}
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
	c := Config{Dir: dir, Library: w.lib, Processes: w.procs, Credential: credential}
	if _, err := Open(t.Context(), c); err == nil {
		t.Error("it opened without the holds")
	}
	c.Credential = ""
	if _, err := Open(t.Context(), c); err == nil {
		t.Error("it opened without a credential to look for")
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
	w.wantLog(s.ID, "registered", "started", "stopped "+got.Why)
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
	w.wantLog(s.ID, "registered", "started", "acted stop", "acted end")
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
		w.wantLog(s.ID, "registered", "started", "stopped "+WhyAppQuit)
	}
	if got := pa.endings(); !slices.Equal(got, []string{"EndNow"}) {
		t.Errorf("the process was ended by %q", got)
	}
	_, err := m.Start(t.Context(), StartRequest{Workspace: "/work"})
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
			_, _ = m.Start(t.Context(), StartRequest{Workspace: "/work"})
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
	state := func(id hostlib.DispatchID) State {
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
	w.wantLog(s.ID, "registered", "started", "stopped removed", "removed")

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

// Nothing a session is given, and none of bunki's secrets, reaches the data
// directory.
func TestTheDataDirectoryHoldsNoSecrets(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s := w.start()
	if err := errors.Join(m.Message(t.Context(), s.ID, "a private message"), m.Stop(t.Context(), s.ID)); err != nil {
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
		for _, secret := range []string{"hunter2", "SECRET", "PATH", "private", "--session-id", "--resume", "/work", credential} {
			if strings.Contains(string(data), secret) {
				t.Errorf("%s holds %q", path, secret)
			}
		}
		return err
	})
	if err != nil || files != 3 { // lock, copy-id and the log
		t.Fatalf("read %d files, %v", files, err)
	}
}

func TestReplayPassesOverALineCutShort(t *testing.T) {
	h := replay([]byte(`{"event":"registered","session_id":"s"}` + "\n" + `{"event":"sta` + "\n" + `{"event":"stopped","why":"x"}` + "\n" + `{"event":"acted","act":"message"}` + "\n" + `{"event":"later"}`))
	if h.last != eventStopped || h.why != "x" || h.sessionID != "s" || h.started {
		t.Errorf("history = %+v", h)
	}
}

func TestNewSessionID(t *testing.T) {
	a, err := newSessionID()
	b, err2 := newSessionID()
	if err != nil || err2 != nil || a == b || !hostlib.DispatchID(a).Valid() {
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

// oddID is a library that registers sessions under an id no log can be named
// after.
type oddID struct{ hostlib.Library }

func (l oddID) Register(ctx context.Context, p hostlib.Prepared, r hostlib.Registration) (hostlib.Registered, error) {
	reg, err := l.Library.Register(ctx, p, r)
	reg.DispatchID = "../../elsewhere"
	return reg, err
}

func TestADispatchIDThatCantNameALog(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	m.Library = oddID{w.lib}
	s, err := m.Start(t.Context(), StartRequest{Workspace: "/work"})
	if err == nil || s.ID != "" || len(m.List()) != 0 || len(w.procs.launches) != 0 {
		t.Errorf("it started %+v, %v", s, err)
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
