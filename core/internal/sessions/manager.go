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
	"sync/atomic"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/spelling"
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

// quitRefuses is how long a quit waits for a session's requests to be refused
// before it ends the process all the same. The replies are queued in far less;
// the lines, each synced to the disk, may take longer, and bunki-core's whole
// shutdown has only a few hundred milliseconds beside the process's own time to
// end. A request whose reply is later than that never got it, and its line says
// the process exited.
const quitRefuses = 100 * time.Millisecond

// turnWait is how long DeclineAndSend waits for a turn it stopped to end. The end
// follows the interrupt's answer at once unless something is stuck, and then the
// text is better queued than kept back.
const turnWait = 5 * time.Second

// stuckAfter is how long the line of an ended request may take to be written
// before bunki-core's own log says that it hasn't been.
const stuckAfter = 5 * time.Second

// Config is what a manager works with.
type Config struct {
	Dir       *appdata.Dir
	Library   hostlib.Library
	Processes Processes
	// Requests holds the sessions' permission requests, each session's under
	// the id niwa dispatched it with, which is its id in the task list too.
	Requests *permreq.Hosted
	// Folders settles the spelling of a workspace that's known only by the folder
	// an instance is in, so that it's the one niwa's answers are given in.
	Folders *spelling.Settler

	// Unsent, when set, takes the texts a session's process ended without
	// getting, or may have. bunki told the person they were sent, so they can't
	// be dropped: an error it returns goes to Log, and quotes none of them.
	//
	// It's called once for a process, with no lock held, before the session reads
	// as stopped and before the Stop, End or Quit that ended the process returns. A
	// Quit whose ctx ends first doesn't wait for it. It must not call the manager,
	// which may be waiting for it, and it must return soon: a stop waits for it with
	// the session's lock in niwa held.
	Unsent func(Unsent) error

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

	// Log is bunki-core's own log. A line there names a session and quotes
	// nothing of that session's log. Several sessions write to it at once, each
	// line in one call.
	Log io.Writer

	NiwaPath string // the niwa bunki runs, an absolute path
	Shell    string // the person's login shell, an absolute path
}

// Format keeps the credential out of anything printed.
func (Config) Format(w fmt.State, _ rune) { _, _ = io.WriteString(w, "sessions.Config") }

type manager struct {
	Config
	copyID string
	every  time.Duration
	// after is called as each step of a start or a resume is done. Tests end
	// a manager there.
	after func(step string)
	// late starts a quit's quitRefuses and gives what says it's over. Tests
	// decide when that is.
	late func() <-chan time.Time
	// turnWait is how long DeclineAndSend waits for the turn it stopped to end.
	turnWait time.Duration
	// stuck is stuckAfter; a test's is shorter.
	stuck time.Duration

	// ctx ends when Quit is called, and with it whatever a start or a resume
	// is waiting for.
	ctx    context.Context
	cancel context.CancelFunc

	mu       sync.Mutex // guards the fields below
	sessions map[hostlib.SessionID]*session
	// ids finds a session by niwa's id without its lock, which a log that can't
	// be written just now holds. own fills it.
	ids      map[hostlib.DispatchID]hostlib.SessionID
	quitting bool
	acts     sync.WaitGroup // acts under way; none is added once quitting
}

// session is one session. The library's lock keeps stop, resume and end from
// overlapping; mu guards the fields and orders the log's lines, and is never
// held across a call to niwa or to a process. Three are read without mu: the
// workspace and the instance, which don't change once the session is listed, and
// the dispatch id, which only the start or the resume that reads it can still
// set. A look by anyone else goes by manager.ids.
type session struct {
	id hostlib.SessionID
	// unreadable is whether its log couldn't be read at open. It's set there
	// and never changes.
	unreadable bool

	mu       sync.Mutex
	history  history
	warnings []string
	// removed is whether it reads removed: its hold is gone and so, as far as
	// its log can tell, is its process. history.removed is only the log's word
	// for it, which a hold found at open overrules.
	removed bool
	proc    Process // nil when it has none
	// handed is closed once proc has exited and Unsent has its texts.
	handed chan struct{}
	// confirm ends the wait for proc's hooks. It stays set until they're
	// confirmed and the first message, if one was due, has gone. Until then
	// no other message is let through, and a stop needn't wait for a resume
	// whose send is stuck. It's called with mu held.
	confirm func()
	working bool
	// ending is why proc is being ended, when bunki is ending it. The first
	// reason stands.
	ending reason
	// abandon is set while a resume is under way. It stops the resume, which
	// then marks the session removed itself: marked any earlier, it could be
	// dismissed with a process about to start. It's called with mu held.
	abandon func()
	// removing is whether removed is at work on it.
	removing bool

	// answering is held while the requests of proc are refused or declined and
	// while the holder is readied for another process, so what's meant for one
	// process can't reach the next one's requests. It's taken before mu, and never by
	// what the holder calls.
	answering sync.Mutex

	// sending is held while a message goes, so no other message's turn can start
	// while DeclineAndSend has the turn's late requests declined. It's taken
	// before answering and mu.
	sending sync.Mutex
	// turnOver, while DeclineAndSend waits, is closed when the turn numbered
	// turnToEnd or the process ends. turnEnded is the number of proc's last turn
	// to end, as far as its events have been read, and raised is that end's
	// Event.Raised. mu guards them.
	turnOver  chan struct{}
	turnToEnd int
	turnEnded int
	raised    int
}

// reason is why bunki ends a process, or is zero when it doesn't.
type reason struct {
	log    string      // what the stopped line says
	refuse permreq.Why // what its open requests are refused for
}

// Open reads the sessions of this data directory back and returns the manager.
//
// It joins niwa's holds with the logs, and ends every process an earlier
// bunki left behind before it returns: their pipes died with that bunki, so
// nothing could talk to them, and a resume is refused while one lives. With a
// library that can't list holds, the logs alone say what there is, and only a
// session whose log ends with its removal reads so. It resumes nothing. A hold
// whose session id isn't one bunki could have made is left out, since the id
// names a file.
func Open(ctx context.Context, c Config) (Manager, error) {
	return open(ctx, c, holdsEvery, func(string) {})
}

func open(ctx context.Context, c Config, every time.Duration, after func(string)) (*manager, error) {
	if c.Credential == "" {
		return nil, errors.New("the session manager needs the API's credential, to keep it out of sessions")
	}
	if c.Requests == nil {
		return nil, errors.New("the session manager needs a holder for its sessions' permission requests")
	}
	if c.Log == nil {
		return nil, errors.New("the session manager needs bunki-core's own log")
	}
	copyID, err := c.Dir.CopyID()
	if err != nil {
		return nil, err
	}
	m := &manager{Config: c, copyID: copyID, every: every, after: after, turnWait: turnWait, stuck: stuckAfter, sessions: map[hostlib.SessionID]*session{}, ids: map[hostlib.DispatchID]hostlib.SessionID{}}
	m.late = func() <-chan time.Time { return time.After(quitRefuses) }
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
	listed := !unlisted(err)
	if err != nil && listed {
		return fmt.Errorf("can't read the sessions niwa holds for bunki: %w", err)
	}

	var wg sync.WaitGroup
	requests := map[hostlib.SessionID][]permreq.Line{}
	skipped := map[hostlib.SessionID]bool{} // the logs with a line skipped
	for _, name := range names {
		base, ok := strings.CutSuffix(name, logSuffix)
		id := hostlib.SessionID(base)
		if !ok || !id.Valid() {
			continue
		}
		s := &session{id: id}
		if r, err := readLog(m.Dir, id); err == nil {
			if !r.begun {
				// The log is empty, or holds the start of a first line, as when
				// bunki was killed writing it: niwa was never asked for this
				// session.
				m.dropLog(id)
				continue
			}
			s.history, requests[id] = r.history, r.requests
			if r.skipped > 0 {
				skipped[id] = true
				fmt.Fprintf(m.Log, "bunki-core: session %s: damaged lines skipped in its log: %d\n", id, r.skipped)
			}
		} else {
			s.unreadable = true
			s.history.unknown = true
			s.history.why = WhyUnreadable
		}
		s.removed = listed || s.history.removed // until a hold says otherwise
		m.sessions[id] = s
		if !s.removed {
			wg.Go(func() { m.settle(s, m.endLeft(ctx, s)) })
		}
	}

	for _, h := range holds {
		if !h.SessionID.Valid() {
			fmt.Fprintf(m.Log, "bunki-core: niwa holds a session under an id that isn't one, for %s; it's left alone\n", h.DispatchID)
			continue
		}
		s := m.sessions[h.SessionID]
		if s == nil {
			s = &session{id: h.SessionID}
			m.sessions[h.SessionID] = s
		}
		s.removed = false
		s.history.instance, s.history.dispatchID = h.Instance, h.DispatchID
		wg.Go(func() {
			// The log's is ended too when niwa doesn't name it, or names
			// another one.
			left := withLive(s.history.left, h.Live)
			unended := ""
			if !m.endOrphans(ctx, s.id, left) {
				unended = WhyUnconfirmed
				s.history.left = left // tried again before a resume, or if the hold goes
			}
			m.settle(s, unended)
			// A log that was lost or damaged may not say the workspace, and the
			// session can still be resumed from niwa's hold. It's then the folder
			// the instance is in, which is where niwa makes one.
			if s.history.workspace == "" && filepath.IsAbs(h.Instance) {
				s.history.workspace = m.Folders.One(filepath.Dir(h.Instance)).Folder
			}
		})
	}
	for _, s := range m.sessions {
		if !s.removed || len(s.history.left) == 0 {
			continue
		}
		// Its hold went while bunki wasn't running, and its process may not
		// have. It reads removed only once that's gone. A process that only a
		// damaged line named can't be looked for, and doesn't keep it from that.
		wg.Go(func() {
			unended := m.endLeft(ctx, s)
			s.removed = false // or its log would take no line
			if unended != "" && unended != WhyDamaged {
				m.settle(s, unended)
				return
			}
			_ = m.record(s, entry{Event: eventRemoved})
			s.removed = true
		})
	}
	wg.Wait()

	// bunki was killed before niwa registered these, so there's no session. A log
	// with a line skipped may have lost the one that says there was.
	for id, s := range m.sessions {
		if listed && s.removed && s.history.last == eventPrepared && !skipped[id] {
			m.dropLog(id)
			delete(m.sessions, id)
			continue
		}
		m.own(s, requests[id])
	}
	return nil
}

// dropLog deletes a log that doesn't say its session was made, at open, and says
// so in bunki-core's own log. One that's still there is found again at the next
// open.
func (m *manager) dropLog(id hostlib.SessionID) {
	did := "is deleted"
	if m.Dir.Remove(logPath(id)) != nil {
		did = "couldn't be deleted for certain"
	}
	fmt.Fprintf(m.Log, "bunki-core: session %s: its log %s; it doesn't say that the session was made\n", id, did)
}

// own has the session found by niwa's id for it, and tells the holder of requests
// that it's one of the manager's, with its workspace and the lines its log holds.
// The page's words about a session count only with its workspace. One whose
// dispatch id nobody knows yet has had no process, so no request either, and
// waits for the resume that learns it. One that lost it to a damaged line is known
// by its own id alone until then (Has), and shows its past requests again at the
// open after that resume.
func (m *manager) own(s *session, lines []permreq.Line) {
	if s.history.dispatchID != "" {
		m.mu.Lock()
		m.ids[s.history.dispatchID] = s.id
		m.mu.Unlock()
		m.Requests.Restore(string(s.history.dispatchID), s.history.workspace, lines)
	}
}

// unlisted reports whether err is a library's answer that it can't list holds.
func unlisted(err error) bool {
	var r *hostlib.Refusal
	return errors.As(err, &r) && r.Reason == hostlib.ReasonHoldsNotListed
}

// endLeft ends what an earlier bunki left running of a session, and returns
// why something may still be alive, or nothing. niwa composes a resume whether
// or not a process lives, so where it lists no holds this is all that keeps
// two processes off one conversation.
func (m *manager) endLeft(ctx context.Context, s *session) string {
	s.mu.Lock()
	left, unknown, damaged := s.history.left, s.history.unknown, s.history.damaged
	s.mu.Unlock()
	// First, since niwa may have named one that the log couldn't.
	ended := m.endOrphans(ctx, s.id, left)
	switch {
	case damaged && ended:
		// A line that was skipped may have named another. This comes before
		// unknown: an end is let past it, and nothing more will be learned.
		return WhyDamaged
	case unknown:
		return WhyUnknown
	case !ended:
		return WhyUnconfirmed
	}
	return ""
}

// endOrphans ends a session's processes at once and reports whether all of
// them are gone.
func (m *manager) endOrphans(ctx context.Context, id hostlib.SessionID, left []hostlib.LiveProcess) bool {
	var alive atomic.Bool
	var wg sync.WaitGroup
	for _, p := range left {
		wg.Go(func() {
			if m.Processes.EndOrphan(ctx, p, id) != nil {
				alive.Store(true)
			}
		})
	}
	wg.Wait()
	return !alive.Load()
}

// settle brings a session to rest after a restart: it logs why the session
// stopped when the log doesn't say.
//
// The reason is that bunki ended, but for a process that may be alive, which
// unended says: a resume is refused because of it, and the reason has to say
// so. A log that can't be read comes before either.
//
// Having no log, or such a process with no log or after a logged stop, isn't
// logged: the next open finds it again. Nor is anything about a damaged log, since
// a stop would hide that where the session stood is lost.
func (m *manager) settle(s *session, unended string) {
	if s.unreadable {
		return // a line added to it couldn't be read either
	}
	if s.history.damaged {
		s.history.why = cmp.Or(unended, WhyDamaged)
		return
	}
	last := s.history.last
	switch {
	case last == eventEnded:
	case unended != "" && (last == eventStopped || last == ""):
		s.history.why = unended
	case unended != "":
		_ = m.record(s, entry{Event: eventStopped, Why: unended, Unended: true})
	case last == "":
		s.history.why = WhyNoLog
	case last != eventStopped || len(s.history.left) > 0 || s.history.unknown:
		_ = m.record(s, entry{Event: eventStopped, Why: WhyAppEnded})
	}
}

// record logs e and applies it. When the log can't be written, a stop and a
// sent message are applied all the same, since they happened whatever the disk
// says; nothing else is. A removed session's log takes no more lines, so none
// brings back one that was dismissed, and a line after a removed one says that
// the session went on (history.removed).
func (m *manager) record(s *session, e entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return m.recordLocked(s, e)
}

func (m *manager) recordLocked(s *session, e entry) error {
	if s.removed {
		return nil
	}
	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}
	e.Why = clip(e.Why)
	line, err := json.Marshal(e)
	if err == nil && len(line) >= maxLine {
		err = errors.New("the line is longer than bunki reads back")
	}
	if err == nil {
		err = m.Dir.AppendLine(logPath(s.id), line)
	}
	if err == nil || e.Event == eventStopped || e.Event == eventSent {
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
		DispatchID: s.history.dispatchID,
		Workspace:  s.history.workspace,
		State:      s.state(),
		Working:    s.working,
		Registered: s.history.registered,
		LastAct:    s.history.lastAct,

		FirstMessageUnsure: s.history.unsure,
		Warnings:           slices.Clone(s.warnings),
	}
	if v.State != Removed {
		v.Instance = s.history.instance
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

func (m *manager) find(id hostlib.SessionID) (*session, error) {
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

func (m *manager) ByDispatch(id hostlib.DispatchID) (Session, bool) {
	m.mu.Lock()
	s := m.sessions[m.ids[id]]
	m.mu.Unlock()
	if s == nil {
		return Session{}, false
	}
	return s.view(), true
}

func (m *manager) Has(id hostlib.SessionID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[id] != nil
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

// The steps of a start, as after is told them. A resume tells it the last
// seven, or fewer when it has nothing to send.
const (
	stepPrepared   = "prepared"
	stepWritten    = "logged prepared"
	stepRegistered = "registered"
	stepComposed   = "composed"
	stepLogged     = "logged registered"
	stepStarting   = "logged starting"
	stepProcess    = "process started"
	stepStarted    = "logged started"
	stepConfirmed  = "hooks confirmed"
	stepSending    = "logged sending"
	stepDelivered  = "first message sent"
	stepSent       = "logged sent"
)

// register makes, registers and composes a new session, in the one place that
// knows the order and which answer carries the dispatch id. niwa puts that id
// in the launch, so composing comes after registering.
//
// The log's first line comes before Register, so a restart can find a session
// that was registered just before a crash. The registered line waits for
// composing: a crash before it leaves a held session with no conversation, as
// one after it does. A restart takes the dispatch id from the hold, or, where
// holds aren't listed, a resume logs it. held is whether niwa holds the
// session, even when composing then failed. When it doesn't, no log is left.
func (m *manager) register(ctx context.Context, s *session, r StartRequest) (l hostlib.Launch, held bool, err error) {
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
		return l, false, err
	}
	m.after(stepPrepared)
	defer func() {
		if !held {
			_ = m.Dir.Remove(logPath(s.id)) // the next open does, if this can't
		}
	}()
	s.warnings = slices.Clone(p.Warnings)
	if err := m.record(s, entry{Event: eventPrepared, SessionID: s.id, Workspace: r.Workspace, Instance: p.Instance, Message: r.Message}); err != nil {
		return l, false, err
	}
	m.after(stepWritten)
	reg, err := m.Library.Register(ctx, p, hostlib.Registration{SessionID: s.id, Program: program, CopyID: m.copyID})
	if err != nil {
		return l, false, err
	}
	s.history.dispatchID = reg.DispatchID
	// niwa lists it from here on, and a word the page says of a session the
	// holder doesn't have is lost.
	m.own(s, nil)
	m.after(stepRegistered)
	l, err = m.Library.ComposeLaunch(ctx, reg)
	if err == nil {
		m.after(stepComposed)
	}
	return l, true, err
}

func (m *manager) Start(ctx context.Context, r StartRequest) (Session, error) {
	if r.Message == "" {
		return Session{}, &hostlib.Refusal{Reason: ReasonNoMessage}
	}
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
	s := &session{id: id}
	launch, held, composeErr := m.register(ctx, s, r)
	if !held {
		return Session{}, composeErr
	}
	err = m.record(s, entry{Event: eventRegistered, DispatchID: s.history.dispatchID})
	if err == nil {
		m.after(stepLogged)
		err = composeErr
	}
	if err == nil {
		err = m.run(ctx, s, launch, eventStarted)
	} else {
		m.failed(s, err)
	}

	// One that got a process is listed already, and may even be dismissed. Any
	// other is listed only now, so nothing can act on it while it starts.
	if s.view().State == Stopped {
		m.add(s)
	}
	return s.view(), err
}

// add lists a session.
func (m *manager) add(s *session) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[s.id] = s
}

// failed logs a start that got no process.
func (m *manager) failed(s *session, err error) {
	_ = m.record(s, entry{Event: eventStopped, Why: m.whyFailed(err)})
}

// ended logs how one of the session's permission requests ended. The holder
// calls it, and shows the line in the conversation whatever comes of this, so a
// line that isn't written is missing only once bunki-core has started again.
// bunki-core's own log says so when the write failed or was stuck for a while.
func (m *manager) ended(s *session, l permreq.Line) {
	stuck := time.AfterFunc(m.stuck, func() {
		fmt.Fprintf(m.Log, "bunki-core: session %s: how a request ended isn't in its log after %s; still trying\n", s.id, m.stuck)
	})
	defer stuck.Stop()
	if err := m.record(s, entry{Time: l.At, Event: eventRequest, Request: l.ID, Tool: l.Tool, Outcome: l.Outcome, Reason: l.Reason}); err != nil {
		fmt.Fprintf(m.Log, "bunki-core: session %s: how a request ended isn't in its log: %v\n", s.id, err)
	}
}

// refuse refuses the requests p has open, and with closing every later one too.
// It returns once the replies are on their way and the lines written; one the
// person has just answered keeps that answer. The caller holds no lock, and
// ends or interrupts p only afterwards, or the requests would be found gone.
func (m *manager) refuse(s *session, p Process, why permreq.Why, closing bool) {
	s.answering.Lock()
	defer s.answering.Unlock()
	s.mu.Lock()
	current := s.proc == p
	s.mu.Unlock()
	if current {
		m.Requests.Refuse(string(s.history.dispatchID), why, closing)
	}
}

// whyFailed says why a start failed. It gives a refusal's one word and no
// other error's text, which could quote what the launch held.
func (m *manager) whyFailed(err error) string {
	var r *hostlib.Refusal
	switch {
	case m.ctx.Err() != nil:
		return WhyAppQuit
	case errors.As(err, &r):
		return WhyStartFailed + ": " + string(r.Reason)
	}
	return WhyStartFailed
}

// run is every start: it starts a session's process and logs event, has niwa
// confirm the process's hooks, and only then sends the first message. A failure
// at any of them leaves no process, and the session can be resumed, unless the
// process can't be ended: then it still reads running.
func (m *manager) run(ctx context.Context, s *session, l hostlib.Launch, event string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	p, err := m.startProcess(ctx, s, l, event, cancel)
	if p == nil {
		m.failed(s, err)
		return err
	}
	if err == nil {
		m.after(stepStarted)
		err = m.Library.ConfirmHooks(ctx, l)
	}
	if err == nil {
		m.after(stepConfirmed)
		err = m.sendFirst(ctx, s, p, l.FirstMessage)
	}
	if err == nil {
		return nil
	}

	// A stop, or the process's own exit, ends the wait and has its reason.
	if s.leaving(p) {
		err = &hostlib.Refusal{Reason: ReasonNotRunning}
	}
	// bunki is stopping a process whose start failed. permreq has no closer
	// reason, and the stopped line says which failure it was.
	why := reason{m.whyFailed(err), permreq.WhyStopped}
	if m.ctx.Err() != nil {
		why.refuse = permreq.WhyBunkiClosed
	}
	return errors.Join(err, m.end(ctx, s, p, why, p.EndNow))
}

// startProcess starts a session's process, logs event and lists the session.
// It returns no process when none started, and one along with an error when the
// start couldn't be logged: nothing it did later could be either.
//
// The starting line comes first. A bunki killed before the process's id is
// logged leaves a process nobody can name, and a restart has to know that.
func (m *manager) startProcess(ctx context.Context, s *session, l hostlib.Launch, event string, cancel func()) (Process, error) {
	if err := cmp.Or(checkLaunch(s.history.dispatchID, l), ctx.Err()); err != nil {
		return nil, err
	}
	if err := m.record(s, entry{Event: eventStarting}); err != nil {
		return nil, err
	}
	m.after(stepStarting)
	s.answering.Lock()
	answer := m.Requests.Answerer(string(s.history.dispatchID), func(l permreq.Line) { m.ended(s, l) })
	s.answering.Unlock()
	p, err := m.Processes.Start(ctx, l, s.id, answer)
	if err != nil {
		return nil, err
	}
	m.after(stepProcess)

	live, handed := p.Live(), make(chan struct{})
	s.mu.Lock()
	s.handed = handed
	s.proc, s.confirm, s.ending, s.working = p, cancel, reason{}, true
	s.turnEnded, s.raised = 0, 0
	s.warnings = append(s.warnings, l.Warnings...)
	err = m.recordLocked(s, entry{Event: event, PID: live.PID, Began: live.Started, Program: live.Program})
	s.mu.Unlock()
	m.add(s)
	go m.follow(s, p, handed)
	return p, err
}

// sendFirst sends p, whose hooks are confirmed, the session's first message if
// the log says it never went, and then lets the person's messages through.
// composed is the message as niwa's launch gave it, which has none when the
// session has a conversation.
//
// A line before the send and one after it tell a later start whether the
// message went. When only the first is there nobody knows, and it isn't sent
// again.
//
// Nothing is sent once ctx is cancelled: a quit may have looked for processes
// to end before this one was there, and then waits for this start.
func (m *manager) sendFirst(ctx context.Context, s *session, p Process, composed string) error {
	s.mu.Lock()
	if s.proc != p || s.ending != (reason{}) {
		s.mu.Unlock()
		return &hostlib.Refusal{Reason: ReasonNotRunning}
	}
	if err := cmp.Or(m.ctx.Err(), ctx.Err()); err != nil { // ctx hears of a quit a little later
		s.mu.Unlock()
		return err
	}
	message := cmp.Or(composed, s.history.message)
	if s.history.message == "" || s.history.unsure {
		message = ""
	}
	var err error
	if message != "" {
		err = m.recordLocked(s, entry{Event: eventSending})
	}
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if message != "" {
		m.after(stepSending)
		if err := p.Send(message); err != nil {
			return err
		}
		m.after(stepDelivered)
		_ = m.record(s, entry{Event: eventSent})
		m.after(stepSent)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.proc == p {
		s.confirm = nil
		s.working = s.working && message != ""
	}
	return nil
}

// leaving reports whether p has exited or is being ended.
func (s *session) leaving(p Process) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.proc != p || s.ending != (reason{})
}

// checkLaunch refuses a launch that isn't this session's or that would
// resolve a path against bunki's own folder.
func checkLaunch(id hostlib.DispatchID, l hostlib.Launch) error {
	switch {
	case l.DispatchID == "" || l.DispatchID != id:
		return errors.New("niwa's launch doesn't name this session")
	case !filepath.IsAbs(l.Dir) || !filepath.IsAbs(l.Program):
		return errors.New("niwa's launch has a path that isn't absolute")
	}
	return nil
}

// follow reads a process's events until it has exited, and closes handed once
// Unsent has the texts it didn't get.
func (m *manager) follow(s *session, p Process, handed chan struct{}) {
	why := ""
	for e := range p.Events() {
		switch e.Kind {
		case TurnStarted, TurnEnded:
			s.mu.Lock()
			if s.proc == p { // a resume may have started another
				s.working = e.Kind == TurnStarted
				if e.Kind == TurnEnded {
					s.turnEnded, s.raised = e.Turn, e.Raised
					if e.Turn >= s.turnToEnd {
						s.endTurn()
					}
				}
			}
			s.mu.Unlock()
		case Exited:
			why = e.Why
			// Before gone, which a log that can't be written holds up.
			if (len(e.Unsent) > 0 || e.Unsure != "") && m.Unsent != nil {
				u := Unsent{ID: s.id, DispatchID: s.history.dispatchID, Workspace: s.history.workspace, Texts: e.Unsent, Unsure: e.Unsure}
				if err := m.Unsent(u); err != nil {
					fmt.Fprintf(m.Log, "bunki-core: session %s: its process ended without getting every message, and they couldn't be saved: %v\n", s.id, err)
				}
			}
		}
	}
	close(handed)
	m.gone(s, p, cmp.Or(why, "the process exited"))
}

// halt ends the wait for the process's hooks, if there is one. The caller holds
// s.mu.
func (s *session) halt() {
	if s.confirm != nil {
		s.confirm()
	}
}

// endTurn lets a DeclineAndSend that waits for the turn's end go on. The caller
// holds s.mu.
func (s *session) endTurn() {
	if s.turnOver != nil {
		close(s.turnOver)
		s.turnOver = nil
	}
}

// gone logs that p has exited, once: follow and whoever ended p both call it.
func (m *manager) gone(s *session, p Process, why string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.proc != p {
		return
	}
	why = cmp.Or(s.ending.log, why)
	s.halt()
	s.endTurn()
	s.proc, s.confirm, s.ending, s.working = nil, nil, reason{}, false
	_ = m.recordLocked(s, entry{Event: eventStopped, Why: why})
}

// end refuses the requests p has open, ends it with one of its own two ways to
// end, and logs why. It goes on when ctx is cancelled, so a page that closes
// doesn't leave a process half ended. When it fails, the process may be alive,
// and the session still reads running, with every later request refused.
func (m *manager) end(ctx context.Context, s *session, p Process, why reason, how func(context.Context) error) error {
	s.mu.Lock()
	first := s.proc == p && s.ending == (reason{})
	if first {
		s.ending = why
		s.halt()
	}
	standing := cmp.Or(s.ending, why)
	s.mu.Unlock()

	refused := make(chan struct{})
	go func() {
		defer close(refused)
		m.refuse(s, p, standing.refuse, true)
	}()
	var late <-chan time.Time // why, not standing: a quit has little time even behind a stop
	if why.refuse == permreq.WhyBunkiClosed {
		late = m.late()
	}
	select {
	case <-refused:
	case <-late:
	}
	defer func() { <-refused }()

	if err := how(context.WithoutCancel(ctx)); err != nil {
		s.mu.Lock()
		if first && s.proc == p {
			s.ending = reason{}
		}
		s.mu.Unlock()
		return fmt.Errorf("the session's process couldn't be ended: %w", err)
	}
	s.mu.Lock()
	handed := s.handed
	if s.proc != p { // it's gone, and handed may be another process's
		handed = nil
	}
	s.mu.Unlock()
	if handed != nil {
		<-handed
	}
	m.gone(s, p, why.log)
	return nil
}

func (m *manager) Message(_ context.Context, id hostlib.SessionID, text string) error {
	return m.tell(id, actMessage, func(s *session, p Process) error {
		s.sending.Lock()
		defer s.sending.Unlock()
		return p.Send(text)
	})
}

func (m *manager) DeclineAndSend(_ context.Context, id hostlib.SessionID, text string) (Sent, error) {
	return m.sendInstead(id, text, false)
}

func (m *manager) InterruptAndSend(_ context.Context, id hostlib.SessionID, text string) (Sent, error) {
	return m.sendInstead(id, text, true)
}

// sendInstead is DeclineAndSend, and with always InterruptAndSend.
func (m *manager) sendInstead(id hostlib.SessionID, text string, always bool) (sent Sent, err error) {
	if text == "" { // before a request is ended for it
		return Sent{}, &hostlib.Refusal{Reason: ReasonNoMessage}
	}
	err = m.tell(id, actMessage, func(s *session, p Process) error {
		s.sending.Lock()
		defer s.sending.Unlock()
		turn := 0
		if always {
			turn = p.Turn()
		}
		declined, turn, done := m.decline(s, p, turn)
		if declined || turn > 0 {
			late := done(m.stopTurn(s, p, turn))
			declined = declined || late
		}
		// Only a message starts a turn, and none goes while s.sending is held. One
		// that waits in the process may start the next, but with no gap between the
		// two, so p.Turn() is 0 only once none is left. A turn that ends right after
		// this look has Behind say that text waits when it no longer does.
		sent = Sent{Declined: declined, Behind: p.Turn() != 0}
		err := p.Send(text)
		if err != nil && declined {
			return fmt.Errorf("%w: %w", ErrDeclinedNotSent, err)
		}
		return err
	})
	if err != nil {
		return Sent{}, err
	}
	return sent, nil
}

// decline is permreq.Hosted.Decline for p's requests. It declines nothing once p
// has gone or is being ended, which refuses them with its own reason.
func (m *manager) decline(s *session, p Process, turn int) (declined bool, last int, done func(raised int) (late bool)) {
	s.answering.Lock()
	defer s.answering.Unlock()
	s.mu.Lock()
	current := s.proc == p && s.ending == (reason{})
	s.mu.Unlock()
	if !current {
		return false, 0, func(int) bool { return false }
	}
	return m.Requests.Decline(string(s.history.dispatchID), turn)
}

// stopTurn interrupts p's turn with this number and returns once it has ended, or
// p has, or turnWait has passed. An interrupt that fails leaves the turn to end on
// its own, and stopTurn doesn't wait for that, unless the turn had ended already
// and only the news of it is still to come. raised is how many requests p had
// raised when its last turn ended. The caller holds s.sending.
//
// Turn 0 is none: the requests came from work that no message's turn was waiting
// on, and there's nothing to stop.
func (m *manager) stopTurn(s *session, p Process, turn int) (raised int) {
	s.mu.Lock()
	if s.proc != p {
		s.mu.Unlock()
		return 0
	}
	if turn <= s.turnEnded {
		defer s.mu.Unlock()
		return s.raised
	}
	ended := make(chan struct{})
	s.turnOver, s.turnToEnd = ended, turn // before the interrupt, whose turn can end before it returns
	s.mu.Unlock()
	if err := p.Interrupt(turn); err == nil || errors.Is(err, child.ErrNoTurn) {
		limit := time.NewTimer(m.turnWait)
		defer limit.Stop()
		select {
		case <-ended:
		case <-limit.C:
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.turnOver == ended {
		s.turnOver = nil
	}
	if s.proc != p {
		return 0
	}
	return s.raised
}

func (m *manager) Interrupt(_ context.Context, id hostlib.SessionID) error {
	return m.tell(id, "interrupt", func(s *session, p Process) error {
		turn := p.Turn() // before the refusal, after which a turn can end and another start
		m.refuse(s, p, permreq.WhyInterrupted, false)
		return p.Interrupt(turn)
	})
}

// tell passes one act on to a running session's process.
func (m *manager) tell(id hostlib.SessionID, act string, do func(*session, Process) error) error {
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
	s.mu.Lock()
	starting := s.confirm != nil
	s.mu.Unlock()
	if starting {
		return &hostlib.Refusal{Reason: ReasonStarting}
	}
	if err := do(s, p); err != nil {
		return err
	}
	m.acted(s, act)
	return nil
}

// locked runs do on a session in one of the states given, holding its
// instance's lock. It checks the state before the lock, since a removed
// session has no instance to lock, and again under it.
func (m *manager) locked(ctx context.Context, id hostlib.SessionID, states []State, do func(context.Context, *session) error) error {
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
	if s.history.instance == "" {
		// The log had it, and niwa lists no holds.
		return &hostlib.Refusal{Reason: ReasonLogUnreadable}
	}
	l, err := m.Library.Lock(ctx, s.history.instance, program)
	if err != nil {
		return err
	}
	if err := s.only(states...); err != nil {
		return errors.Join(err, l.Release())
	}
	return errors.Join(do(ctx, s), l.Release())
}

func (m *manager) Stop(ctx context.Context, id hostlib.SessionID) error {
	stop := func(ctx context.Context, s *session) error {
		p, err := s.running()
		if err != nil {
			return err
		}
		m.acted(s, "stop")
		return m.end(ctx, s, p, reason{WhyStopped, permreq.WhyStopped}, p.End)
	}
	done, err := m.begin()
	if err != nil {
		return err
	}
	defer done()
	if s, err := m.find(id); err == nil && s.resuming() {
		return stop(ctx, s)
	}
	return m.locked(ctx, id, []State{Running}, stop)
}

// resuming reports whether a resume waits for its new process's hooks or for
// its first message to go. The resume holds the instance's lock, so a stop
// that asked for it would be refused until the wait was over.
func (s *session) resuming() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.abandon != nil && s.confirm != nil && s.proc != nil
}

func (m *manager) End(ctx context.Context, id hostlib.SessionID) error {
	states := []State{Running, Stopped}
	end := func(ctx context.Context, s *session) error {
		if s.unreadable {
			// The ended line would go where no restart can read it.
			return &hostlib.Refusal{Reason: ReasonLogUnreadable}
		}
		p, err := s.running()
		if err != nil {
			// A session whose process may be alive isn't finished.
			if err := m.idle(ctx, s, true); err != nil {
				return err
			}
		}
		m.acted(s, "end")
		if p != nil {
			// An end shares the stop's reason: the session's state tells them apart.
			if err := m.end(ctx, s, p, reason{WhyStopped, permreq.WhyStopped}, p.End); err != nil {
				return err
			}
		}
		return m.record(s, entry{Event: eventEnded})
	}
	done, err := m.begin()
	if err != nil {
		return err
	}
	defer done()
	if s, err := m.find(id); err == nil && s.nowhere() {
		if err := s.only(states...); err != nil {
			return err
		}
		ctx, cancel := m.until(ctx)
		defer cancel()
		return end(ctx, s)
	}
	return m.locked(ctx, id, states, end)
}

// nowhere reports whether neither the session's log nor a hold names its folder,
// as when the line that did is damaged. There's no instance to lock then. An end
// touches only the session's log and a process an earlier bunki left, a resume
// is refused, and a second end at the same time only logs the end twice.
func (s *session) nowhere() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.history.instance == ""
}

// idle refuses unless niwa still holds the session and it has no live process,
// after one more try at ending one an earlier bunki left. Where niwa lists no
// holds, only the process can be checked, and one whose id was never logged
// counts as alive. One that a damaged log may have lost counts only for a
// resume, which could put two on one conversation: such a session could
// otherwise never be ended.
func (m *manager) idle(ctx context.Context, s *session, ending bool) error {
	why := m.endLeft(ctx, s)
	holds, err := m.Library.OwnHolds(ctx, m.copyID)
	if unlisted(err) {
		if why != "" && (!ending || why != WhyDamaged) {
			return &hostlib.Refusal{Reason: ReasonProcessAlive, Detail: why}
		}
		return nil
	}
	if err != nil {
		return err
	}
	i := slices.IndexFunc(holds, func(h hostlib.Hold) bool { return h.SessionID == s.id })
	if i < 0 {
		return &hostlib.Refusal{Reason: ReasonRemoved}
	}
	if live := holds[i].Live; live != nil {
		return &hostlib.Refusal{Reason: ReasonProcessAlive, Detail: fmt.Sprintf("process %d", live.PID)}
	}
	// WhyUnknown and WhyDamaged don't count here: niwa has just said nothing is
	// alive.
	if why == WhyUnconfirmed {
		return &hostlib.Refusal{Reason: ReasonProcessAlive, Detail: why}
	}
	return nil
}

func (m *manager) Resume(ctx context.Context, id hostlib.SessionID) error {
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
	if err := m.idle(ctx, s, false); err != nil {
		return err
	}
	s.mu.Lock()
	first := s.history.message
	s.mu.Unlock()
	l, err := m.composeResume(ctx, s, first)
	var r *hostlib.Refusal
	if first != "" && errors.As(err, &r) && r.Reason == hostlib.ReasonSessionStarted {
		// An earlier process left a conversation. Whether the first message is
		// in it is the log's to say (sendFirst).
		l, err = m.composeResume(ctx, s, "")
	}
	if err != nil {
		return err
	}
	m.acted(s, "resume")
	if s.history.dispatchID == "" {
		// bunki was killed between registering it and logging that, and no
		// hold said the id at open.
		if err := m.record(s, entry{Event: eventRegistered, DispatchID: l.DispatchID}); err != nil {
			return err
		}
		m.own(s, nil)
	}
	s.mu.Lock()
	s.warnings = nil
	s.mu.Unlock()
	return m.run(ctx, s, l, eventResumed)
}

// composeResume asks niwa for a resume, of a session that may have no
// conversation when first, its first message, isn't empty.
func (m *manager) composeResume(ctx context.Context, s *session, first string) (hostlib.Launch, error) {
	return m.Library.ComposeResume(ctx, hostlib.Resume{
		Instance:   s.history.instance,
		SessionID:  s.id,
		Env:        slices.Clone(m.Env),
		Shell:      m.Shell,
		NotStarted: first != "",
		Message:    first,
	})
}

func (m *manager) Dismiss(_ context.Context, id hostlib.SessionID) error {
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
	m.Requests.Forget(string(s.history.dispatchID))
	m.mu.Lock()
	delete(m.sessions, id)
	delete(m.ids, s.history.dispatchID)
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
	held := map[hostlib.SessionID]bool{}
	for _, h := range holds {
		held[h.SessionID] = true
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

// removed ends the process of a session niwa no longer holds, one an earlier
// bunki left included, then marks it. One whose process can't be ended is
// tried again at the next sweep.
func (m *manager) removed(s *session) {
	s.mu.Lock()
	if s.removing || s.removed {
		s.mu.Unlock()
		return
	}
	p, left, resuming := s.proc, s.history.left, s.abandon != nil
	if resuming {
		s.abandon()
	} else {
		s.removing = true
	}
	s.mu.Unlock()

	ended := true
	switch {
	case p != nil:
		// A resume sending the first message wouldn't notice it was abandoned.
		// To the session's requests, a hold that's gone is a stop.
		ended = m.end(m.ctx, s, p, reason{WhyRemoved, permreq.WhyStopped}, p.EndNow) == nil
	case !resuming:
		ended = m.endOrphans(m.ctx, s.id, left)
	}
	if resuming {
		return // the resume marks it
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.removing = false
	if ended && s.proc == nil && s.abandon == nil {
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
			wg.Go(func() { errs[i] = m.end(m.ctx, s, p, reason{WhyAppQuit, permreq.WhyBunkiClosed}, p.EndNow) })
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
