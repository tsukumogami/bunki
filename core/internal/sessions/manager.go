package sessions

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
)

// program is the name niwa records for whoever holds these sessions and their
// locks.
const program = "bunki"

// privatePrefix starts the name of every environment variable of bunki's own.
const privatePrefix = "BUNKI_"

// holdsEvery is how often the manager compares niwa's holds with its
// sessions. A process takes about two seconds to end from a signal, and a
// session whose hold is gone has ten to read removed.
const holdsEvery = 4 * time.Second

// Config is what a manager works with.
type Config struct {
	Dir       *appdata.Dir
	Library   hostlib.Library
	Processes Processes

	// CheckTools returns an error when an installed tool is missing or too
	// old to run a session. It's called before every start and resume.
	CheckTools func(context.Context) error

	// Env is bunki-core's own environment, with its private variables
	// already removed. A start is refused while one is still there: the
	// session, and every setup script niwa runs for it, would get it. It's
	// refused, not removed here, since finding one means the caller has a
	// bug that removing it would hide.
	Env hostlib.Hidden
	// Credential is the credential bunki's API asks for, so the manager can
	// tell when Env holds it.
	Credential string

	NiwaPath string // the niwa bunki runs, an absolute path
	Shell    string // the person's login shell, an absolute path
}

// Format keeps the credential out of anything printed.
func (Config) Format(w fmt.State, _ rune) { _, _ = io.WriteString(w, "sessions.Config") }

type manager struct {
	Config
	copyID string
	every  time.Duration
	// after is called as each step of a start is done, and as a resume's
	// process starts and is logged. Tests end a manager there.
	after func(step string)

	// ctx ends when Quit is called, and with it whatever a start or a resume
	// is waiting for.
	ctx    context.Context
	cancel context.CancelFunc

	mu       sync.Mutex // guards the fields below
	sessions map[hostlib.DispatchID]*session
	quitting bool
	acts     sync.WaitGroup // acts under way; none is added once quitting
}

// session is one session. The library's lock keeps stop, resume and end from
// overlapping; mu guards the fields and orders the log's lines, and is never
// held across a call to niwa or to a process. A few are read without mu: the
// instance and the session id don't change once the session is listed, and
// history.started changes only under the library's lock.
type session struct {
	id hostlib.DispatchID
	// unreadable is whether its log couldn't be read at open. It's set there
	// and never changes.
	unreadable bool

	mu       sync.Mutex
	history  history
	instance string
	warnings []string
	removed  bool
	proc     Process // nil when it has none
	working  bool
	// ending is why proc is being ended, when bunki is ending it. The first
	// reason stands.
	ending string
	// abandon is set while a resume is under way. It stops the resume, which
	// then marks the session removed itself: marked any earlier, it could be
	// dismissed with a process about to start. It's called with mu held.
	abandon func()
	// removing is whether removed is at work on it.
	removing bool
}

// Open reads the sessions of this data directory back and returns the manager.
//
// It joins niwa's holds with the logs, and ends every process an earlier
// bunki left behind before it returns: their pipes died with that bunki, so
// nothing could talk to them, and a resume is refused while one lives. It
// resumes nothing. A hold whose id isn't niwa's grammar is left out, since
// the id names a file.
func Open(ctx context.Context, c Config) (Manager, error) {
	return open(ctx, c, holdsEvery, func(string) {})
}

func open(ctx context.Context, c Config, every time.Duration, after func(string)) (*manager, error) {
	if c.Credential == "" {
		return nil, errors.New("the session manager needs the API's credential, to keep it out of sessions")
	}
	copyID, err := c.Dir.CopyID()
	if err != nil {
		return nil, err
	}
	m := &manager{Config: c, copyID: copyID, every: every, after: after, sessions: map[hostlib.DispatchID]*session{}}
	if err := m.load(ctx); err != nil {
		return nil, err
	}
	m.ctx, m.cancel = context.WithCancel(context.Background())
	go m.watch()
	return m, nil
}

// load fills the sessions from the logs and the holds.
func (m *manager) load(ctx context.Context) error {
	if err := m.Dir.MakeDir(logDir); err != nil {
		return err
	}
	names, err := m.Dir.List(logDir)
	if err != nil {
		return err
	}
	holds, err := m.Library.OwnHolds(ctx, m.copyID)
	if err != nil {
		return fmt.Errorf("can't read the sessions niwa holds for bunki: %w", err)
	}

	for _, name := range names {
		base, ok := strings.CutSuffix(name, logSuffix)
		id := hostlib.DispatchID(base)
		if !ok || !id.Valid() {
			continue
		}
		s := &session{id: id, removed: true} // until a hold says otherwise
		if data, err := m.Dir.ReadFile(logPath(id), maxLog); err == nil {
			s.history = replay(data)
		} else {
			// It's there, so take it that the session has a conversation.
			s.unreadable = true
			s.history.started = true
			s.history.why = WhyUnreadable
		}
		m.sessions[id] = s
	}

	var wg sync.WaitGroup
	for _, h := range holds {
		if !h.DispatchID.Valid() {
			continue
		}
		s := m.sessions[h.DispatchID]
		if s == nil {
			s = &session{id: h.DispatchID}
			m.sessions[h.DispatchID] = s
		}
		s.removed = false
		s.instance = h.Instance
		s.history.sessionID = h.SessionID
		wg.Go(func() { m.settle(ctx, s, h.Live) })
	}
	wg.Wait()
	return nil
}

// settle brings a held session to rest after a restart: it ends a process
// still alive, and logs why the session stopped when the log doesn't say.
//
// The reason is that bunki ended, but for a process that couldn't be ended
// because it might not be the session's: a resume is refused while that one
// lives, and the reason has to say so. A log that can't be read comes before
// either.
//
// Having no log, or an unconfirmed process after a logged stop, isn't logged:
// the next open finds it again. With no log and a live process it is, since
// the start logged just before would read app ended at the next open.
func (m *manager) settle(ctx context.Context, s *session, live *hostlib.LiveProcess) {
	unconfirmed := live != nil && m.Processes.EndOrphan(ctx, *live, s.history.sessionID) != nil
	if s.unreadable {
		return // a line added to it couldn't be read either
	}
	last := s.history.last
	if live != nil && (last == eventRegistered || last == "") {
		// bunki was killed before it could log the start, or the log is lost.
		// A resume needs to know the session did start.
		_ = m.record(s, entry{Event: eventStarted})
	}
	switch {
	case last == eventEnded:
	case unconfirmed && last == eventStopped:
		s.history.why = WhyUnconfirmed
	case unconfirmed:
		_ = m.record(s, entry{Event: eventStopped, Why: WhyUnconfirmed})
	case last == "" && live != nil:
		_ = m.record(s, entry{Event: eventStopped, Why: WhyNoLog})
	case last == "":
		s.history.why = WhyNoLog
	case last != eventStopped:
		_ = m.record(s, entry{Event: eventStopped, Why: WhyAppEnded})
	}
}

// record logs e and applies it. When the log can't be written, a stop is
// applied all the same, since the process is gone whatever the disk says;
// nothing else is. A removed session's log takes no more lines, so none
// brings back one that was dismissed.
func (m *manager) record(s *session, e entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return m.recordLocked(s, e)
}

func (m *manager) recordLocked(s *session, e entry) error {
	if s.removed {
		return nil
	}
	e.Time = time.Now().UTC()
	e.Why = clip(e.Why)
	line, err := json.Marshal(e)
	if err == nil {
		err = m.Dir.AppendLine(logPath(s.id), line)
	}
	if err == nil || e.Event == eventStopped {
		s.history.apply(e)
	}
	if err != nil {
		return fmt.Errorf("can't write the session's log: %w", err)
	}
	return nil
}

// acted logs an act of the person's. The act goes ahead when that fails: a
// full disk mustn't keep a session from being stopped.
func (m *manager) acted(s *session, act string) {
	_ = m.record(s, entry{Event: eventActed, Act: act})
}

// state is where the session is. The caller holds s.mu.
func (s *session) state() State {
	switch {
	case s.removed:
		return Removed
	case s.proc != nil:
		return Running
	case s.history.finished:
		return Finished
	}
	return Stopped
}

func (s *session) view() Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := Session{
		ID:         s.id,
		SessionID:  s.history.sessionID,
		State:      s.state(),
		Working:    s.working,
		Registered: s.history.registered,
		LastAct:    s.history.lastAct,
		Warnings:   slices.Clone(s.warnings),
	}
	if v.State != Removed {
		v.Instance = s.instance
	}
	if v.State == Stopped {
		v.Why = s.history.why
	}
	return v
}

// only refuses unless the session is in one of the states given.
func (s *session) only(states ...State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.state()
	if slices.Contains(states, now) {
		return nil
	}
	return &hostlib.Refusal{Reason: map[State]hostlib.Reason{
		Running:  ReasonRunning,
		Stopped:  ReasonNotRunning,
		Finished: ReasonFinished,
		Removed:  ReasonRemoved,
	}[now]}
}

// running returns the session's process, or refuses.
func (s *session) running() (Process, error) {
	if err := s.only(Running); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.proc == nil { // it exited just now
		return nil, &hostlib.Refusal{Reason: ReasonNotRunning}
	}
	return s.proc, nil
}

// begin counts an act in, or refuses it once bunki is quitting.
func (m *manager) begin() (done func(), err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.quitting {
		return nil, &hostlib.Refusal{Reason: ReasonQuitting}
	}
	m.acts.Add(1)
	return m.acts.Done, nil
}

func (m *manager) find(id hostlib.DispatchID) (*session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.sessions[id]; s != nil {
		return s, nil
	}
	return nil, &hostlib.Refusal{Reason: ReasonUnknown}
}

func (m *manager) all() []*session {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*session, 0, len(m.sessions))
	for _, s := range m.sessions {
		out = append(out, s)
	}
	return out
}

// until returns ctx, ended by Quit too.
func (m *manager) until(ctx context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(m.ctx, cancel)
	return ctx, func() { stop(); cancel() }
}

func (m *manager) List() []Session {
	var out []Session
	for _, s := range m.all() {
		out = append(out, s.view())
	}
	slices.SortFunc(out, func(a, b Session) int {
		return cmp.Or(a.Registered.Compare(b.Registered), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// ready checks what every start and resume needs before it asks niwa to
// prepare or compose anything.
func (m *manager) ready(ctx context.Context) error {
	if err := m.CheckTools(ctx); err != nil {
		return err
	}
	a, err := m.Library.Admission(ctx)
	if err != nil {
		return err
	}
	if !a.Admitted {
		return &hostlib.Refusal{Reason: hostlib.ReasonNotAdmitted, Detail: a.Act}
	}
	for _, v := range m.Env {
		if strings.Contains(v, m.Credential) {
			return &hostlib.Refusal{Reason: ReasonPrivateVariable, Detail: "a variable holds bunki's API credential"}
		}
		if strings.HasPrefix(v, privatePrefix) {
			name, _, _ := strings.Cut(v, "=")
			return &hostlib.Refusal{Reason: ReasonPrivateVariable, Detail: name}
		}
	}
	return nil
}

// The steps of a start, as after is told them. A resume tells it the last two.
const (
	stepPrepared   = "prepared"
	stepRegistered = "registered"
	stepComposed   = "composed"
	stepLogged     = "logged registered"
	stepProcess    = "process started"
	stepStarted    = "logged started"
)

// register makes, registers and composes a new session, in the one place that
// knows the order and which answer carries the dispatch id. niwa puts that id
// in the launch, so composing comes after registering.
//
// The Registered it returns has a dispatch id once niwa holds the session,
// even when composing then failed.
func (m *manager) register(ctx context.Context, id hostlib.SessionID, r StartRequest) (hostlib.Registered, hostlib.Launch, error) {
	p, err := m.Library.Prepare(ctx, hostlib.PrepareOptions{
		Workspace: r.Workspace,
		Message:   r.Message,
		Name:      r.Name,
		NiwaPath:  m.NiwaPath,
		Env:       slices.Clone(m.Env),
		Shell:     m.Shell,
		Authority: r.Authority,
	})
	if err != nil {
		return hostlib.Registered{}, hostlib.Launch{}, err
	}
	m.after(stepPrepared)
	reg, err := m.Library.Register(ctx, p, hostlib.Registration{SessionID: id, Program: program, CopyID: m.copyID})
	if err != nil {
		return hostlib.Registered{}, hostlib.Launch{}, err
	}
	if !reg.DispatchID.Valid() {
		return hostlib.Registered{}, hostlib.Launch{}, errors.New("niwa registered the session under an id bunki can't use")
	}
	m.after(stepRegistered)
	l, err := m.Library.ComposeLaunch(ctx, reg)
	if err == nil {
		m.after(stepComposed)
	}
	return reg, l, err
}

func (m *manager) Start(ctx context.Context, r StartRequest) (Session, error) {
	done, err := m.begin()
	if err != nil {
		return Session{}, err
	}
	defer done()
	ctx, cancel := m.until(ctx)
	defer cancel()

	if err := m.ready(ctx); err != nil {
		return Session{}, err
	}
	id, err := newSessionID()
	if err != nil {
		return Session{}, err
	}
	reg, launch, composeErr := m.register(ctx, id, r)
	if reg.DispatchID == "" {
		return Session{}, composeErr
	}

	s := &session{id: reg.DispatchID, instance: reg.Instance, warnings: slices.Clone(reg.Warnings)}
	s.history.sessionID = id
	err = m.record(s, entry{Event: eventRegistered, DispatchID: s.id, SessionID: id})
	if err == nil {
		m.after(stepLogged)
		err = composeErr
	}
	if err == nil {
		err = m.run(ctx, s, launch, eventStarted)
	} else {
		m.failed(s, err)
	}

	// Listed only now, so nothing can act on it while it starts.
	m.mu.Lock()
	m.sessions[s.id] = s
	m.mu.Unlock()
	return s.view(), err
}

// failed logs a start that didn't happen. It logs a refusal's one word and no
// other error's text, which could quote what the launch held.
func (m *manager) failed(s *session, err error) {
	why := WhyStartFailed
	var r *hostlib.Refusal
	if m.ctx.Err() != nil {
		why = WhyAppQuit
	} else if errors.As(err, &r) {
		why += ": " + string(r.Reason)
	}
	_ = m.record(s, entry{Event: eventStopped, Why: why})
}

// run starts a session's process and logs event. A session whose start can't
// be logged isn't kept running: a restart would take it for one that never
// started.
func (m *manager) run(ctx context.Context, s *session, l hostlib.Launch, event string) error {
	err := checkLaunch(s.id, l)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		m.failed(s, err)
		return err
	}
	p, err := m.Processes.Start(ctx, l, s.history.sessionID)
	if err != nil {
		m.failed(s, err)
		return err
	}
	m.after(stepProcess)

	s.mu.Lock()
	s.proc = p
	// Whether or not the line below is written, a later resume continues what
	// this process began.
	s.history.started = true
	s.ending = ""
	s.working = l.FirstMessage != ""
	s.warnings = append(s.warnings, l.Warnings...)
	err = m.recordLocked(s, entry{Event: event})
	s.mu.Unlock()
	go m.follow(s, p)
	if err != nil {
		return errors.Join(err, m.end(ctx, s, p, WhyStartFailed, p.EndNow))
	}
	m.after(stepStarted)
	return nil
}

// checkLaunch refuses a launch that isn't this session's or that would
// resolve a path against bunki's own folder.
func checkLaunch(id hostlib.DispatchID, l hostlib.Launch) error {
	switch {
	case l.DispatchID != id:
		return errors.New("niwa's launch doesn't name this session")
	case !filepath.IsAbs(l.Dir) || !filepath.IsAbs(l.Program):
		return errors.New("niwa's launch has a path that isn't absolute")
	}
	return nil
}

// follow reads a process's events until it has exited.
func (m *manager) follow(s *session, p Process) {
	why := ""
	for e := range p.Events() {
		switch e.Kind {
		case TurnStarted, TurnEnded:
			s.mu.Lock()
			s.working = s.proc == p && e.Kind == TurnStarted
			s.mu.Unlock()
		case Exited:
			why = e.Why
		}
	}
	m.gone(s, p, cmp.Or(why, "the process exited"))
}

// gone logs that p has exited, once: follow and whoever ended p both call it.
func (m *manager) gone(s *session, p Process, why string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.proc != p {
		return
	}
	why = cmp.Or(s.ending, why)
	s.proc, s.ending, s.working = nil, "", false
	_ = m.recordLocked(s, entry{Event: eventStopped, Why: why})
}

// end ends p with one of its own two ways to end, and logs why. It goes on
// when ctx is cancelled, so a page that closes doesn't leave a process half
// ended. When it fails, the process may be alive, and the session still reads
// running.
func (m *manager) end(ctx context.Context, s *session, p Process, why string, how func(context.Context) error) error {
	s.mu.Lock()
	first := s.proc == p && s.ending == ""
	if first {
		s.ending = why
	}
	s.mu.Unlock()
	if err := how(context.WithoutCancel(ctx)); err != nil {
		s.mu.Lock()
		if first && s.proc == p {
			s.ending = ""
		}
		s.mu.Unlock()
		return fmt.Errorf("the session's process couldn't be ended: %w", err)
	}
	m.gone(s, p, why)
	return nil
}

func (m *manager) Message(_ context.Context, id hostlib.DispatchID, text string) error {
	return m.tell(id, "message", func(p Process) error { return p.Send(text) })
}

func (m *manager) Interrupt(_ context.Context, id hostlib.DispatchID) error {
	return m.tell(id, "interrupt", Process.Interrupt)
}

// tell passes one act on to a running session's process.
func (m *manager) tell(id hostlib.DispatchID, act string, do func(Process) error) error {
	done, err := m.begin()
	if err != nil {
		return err
	}
	defer done()
	s, err := m.find(id)
	if err != nil {
		return err
	}
	p, err := s.running()
	if err != nil {
		return err
	}
	if err := do(p); err != nil {
		return err
	}
	m.acted(s, act)
	return nil
}

// locked runs do on a session in one of the states given, holding its
// instance's lock. It checks the state before the lock, since a removed
// session has no instance to lock, and again under it.
func (m *manager) locked(ctx context.Context, id hostlib.DispatchID, states []State, do func(context.Context, *session) error) error {
	done, err := m.begin()
	if err != nil {
		return err
	}
	defer done()
	ctx, cancel := m.until(ctx)
	defer cancel()
	s, err := m.find(id)
	if err != nil {
		return err
	}
	if err := s.only(states...); err != nil {
		return err
	}
	l, err := m.Library.Lock(ctx, s.instance, program)
	if err != nil {
		return err
	}
	if err := s.only(states...); err != nil {
		return errors.Join(err, l.Release())
	}
	return errors.Join(do(ctx, s), l.Release())
}

func (m *manager) Stop(ctx context.Context, id hostlib.DispatchID) error {
	return m.locked(ctx, id, []State{Running}, func(ctx context.Context, s *session) error {
		p, err := s.running()
		if err != nil {
			return err
		}
		m.acted(s, "stop")
		return m.end(ctx, s, p, WhyStopped, p.End)
	})
}

func (m *manager) End(ctx context.Context, id hostlib.DispatchID) error {
	return m.locked(ctx, id, []State{Running, Stopped}, func(ctx context.Context, s *session) error {
		if s.unreadable {
			// The ended line would go where no restart can read it.
			return errors.New(WhyUnreadable)
		}
		p, err := s.running()
		if err != nil {
			// A session whose process may be alive isn't finished.
			if err := m.idle(ctx, s); err != nil {
				return err
			}
		}
		m.acted(s, "end")
		if p != nil {
			if err := m.end(ctx, s, p, WhyStopped, p.End); err != nil {
				return err
			}
		}
		return m.record(s, entry{Event: eventEnded})
	})
}

// idle refuses unless niwa still holds the session and reports no live process
// for it.
func (m *manager) idle(ctx context.Context, s *session) error {
	holds, err := m.Library.OwnHolds(ctx, m.copyID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(holds, func(h hostlib.Hold) bool { return h.DispatchID == s.id })
	if i < 0 {
		return &hostlib.Refusal{Reason: ReasonRemoved}
	}
	if live := holds[i].Live; live != nil {
		return &hostlib.Refusal{Reason: ReasonProcessAlive, Detail: fmt.Sprintf("process %d", live.PID)}
	}
	return nil
}

func (m *manager) Resume(ctx context.Context, id hostlib.DispatchID) error {
	return m.locked(ctx, id, []State{Stopped}, func(ctx context.Context, s *session) error {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		lost := false
		s.mu.Lock()
		s.abandon = func() { lost = true; cancel() }
		s.mu.Unlock()

		err := m.resume(ctx, s)

		s.mu.Lock()
		s.abandon = nil
		gone := lost
		s.mu.Unlock()
		if gone {
			m.removed(s)
			return &hostlib.Refusal{Reason: ReasonRemoved}
		}
		return err
	})
}

func (m *manager) resume(ctx context.Context, s *session) error {
	if err := m.ready(ctx); err != nil {
		return err
	}
	if err := m.idle(ctx, s); err != nil {
		return err
	}
	l, err := m.Library.ComposeResume(ctx, hostlib.Resume{
		Instance:   s.instance,
		SessionID:  s.history.sessionID,
		Env:        slices.Clone(m.Env),
		Shell:      m.Shell,
		NotStarted: !s.history.started,
	})
	if err != nil {
		return err
	}
	m.acted(s, "resume")
	s.mu.Lock()
	s.warnings = nil
	s.mu.Unlock()
	return m.run(ctx, s, l, eventResumed)
}

func (m *manager) Dismiss(_ context.Context, id hostlib.DispatchID) error {
	done, err := m.begin()
	if err != nil {
		return err
	}
	defer done()
	s, err := m.find(id)
	if err != nil {
		return err
	}
	if s.only(Removed) != nil {
		return &hostlib.Refusal{Reason: ReasonNotRemoved}
	}
	if err := m.Dir.Remove(logPath(id)); err != nil {
		return fmt.Errorf("can't delete the session's log: %w", err)
	}
	m.mu.Lock()
	delete(m.sessions, id)
	m.mu.Unlock()
	return nil
}

// watch looks for holds that are gone until Quit.
func (m *manager) watch() {
	t := time.NewTicker(m.every)
	defer t.Stop()
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-t.C:
			m.sweep()
		}
	}
}

// sweep has every session whose hold is gone marked as removed. It doesn't
// wait for them, so a process slow to end holds up no other session.
func (m *manager) sweep() {
	// Taken before the holds are read: a session registered in between would
	// have no hold in the answer.
	known := m.all()
	holds, err := m.Library.OwnHolds(m.ctx, m.copyID)
	if err != nil {
		return
	}
	held := map[hostlib.DispatchID]bool{}
	for _, h := range holds {
		held[h.DispatchID] = true
	}
	for _, s := range known {
		if held[s.id] {
			continue
		}
		done, err := m.begin()
		if err != nil {
			return
		}
		go func() {
			defer done()
			m.removed(s)
		}()
	}
}

// removed ends the process of a session niwa no longer holds, then marks it.
// One whose process can't be ended is tried again at the next sweep.
func (m *manager) removed(s *session) {
	s.mu.Lock()
	if s.abandon != nil {
		s.abandon()
	}
	if s.abandon != nil || s.removing || s.removed {
		s.mu.Unlock()
		return
	}
	s.removing = true
	p := s.proc
	s.mu.Unlock()

	if p != nil {
		_ = m.end(m.ctx, s, p, WhyRemoved, p.EndNow)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.removing = false
	if s.proc == nil && s.abandon == nil {
		_ = m.recordLocked(s, entry{Event: eventRemoved})
		s.removed = true
	}
}

func (m *manager) Quit(ctx context.Context) error {
	m.mu.Lock()
	m.quitting = true
	m.mu.Unlock()
	m.cancel()

	// Every process is told at once. An act under way may still be starting
	// one, so what's left is ended again once the acts are done.
	first := make(chan error, 1)
	go func() { first <- m.endAll() }()
	acts := make(chan struct{})
	go func() { m.acts.Wait(); close(acts) }()
	last := make(chan error, 1)
	go func() {
		<-first
		<-acts
		last <- m.endAll()
	}()
	select {
	case err := <-last:
		return err
	case <-ctx.Done():
		return fmt.Errorf("bunki quit before every session's process was seen to exit: %w", ctx.Err())
	}
}

// endAll ends every process at once.
func (m *manager) endAll() error {
	all := m.all()
	errs := make([]error, len(all))
	var wg sync.WaitGroup
	for i, s := range all {
		if p, err := s.running(); err == nil {
			wg.Go(func() { errs[i] = m.end(m.ctx, s, p, WhyAppQuit, p.EndNow) })
		}
	}
	wg.Wait()
	return errors.Join(errs...)
}

// newSessionID returns a random version-4 UUID, the only form Claude Code
// takes.
func newSessionID() (hostlib.SessionID, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return hostlib.SessionID(fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])), nil
}
