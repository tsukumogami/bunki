package permreq

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/shown"
)

// Limits on the requests Hosted holds.
const (
	// MaxHosted is how many requests of one session may be held at once; one
	// more is refused. One whose reply was queued or dropped no longer counts,
	// though its line may still be on its way to the log. So a stuck log lets
	// more than this pile up, each a request that something ended.
	MaxHosted = 50
	// NotOpenWait is how long a request waits for its conversation to open.
	NotOpenWait = 3 * time.Second
	// LeftWait is how long requests stay answerable once the person has left
	// the conversation.
	LeftWait = time.Minute
	// WindowWait is how long a window counts after its last word. The page
	// repeats its word every 10 seconds, but a browser may slow a hidden page's
	// timers to one a minute.
	WindowWait = 3 * time.Minute
	// MaxWindows is how many windows are remembered, so that a page which makes
	// up a new id for each word can't fill the memory. It's far more than anyone
	// has open. One more takes the place of the one heard longest ago.
	MaxWindows = 100
	// AnswerWait is how long a request stays open in all.
	AnswerWait = 10 * time.Minute
	// HandWait is how long a click waits to hear whether its reply was queued
	// to the process, which takes no time unless something is stuck.
	HandWait = 5 * time.Second
	// clockCheck is how often a held request reads the time of day. A timer
	// stands still while the machine sleeps, so one set for a whole limit
	// would end the request that much too late.
	clockCheck = time.Second
	// maxLineTool bounds the tool's name on a line, which goes to a log.
	maxLineTool = 128
)

// Why is why bunki refused a request, one of pagedata.RefusalReasons.
type Why string

// The reasons the caller of Refuse gives.
const (
	WhyInterrupted Why = pagedata.RefusedInterrupted
	WhyStopped     Why = pagedata.RefusedStopped // stopped or ended
	WhyBunkiClosed Why = pagedata.RefusedBunkiClosed
)

// advice ends what a session is told of every refusal.
const advice = " Go on without this, or end the turn and say what you need."

// tooMany is what the session is told of a request past MaxHosted. Its line has
// the reason RefusedCannotShow, as any request no card was made for.
const tooMany = "bunki couldn't show this request to a person, since too many of this session's are waiting already." + advice

// DismissMessage is what the session is told of a question the person closed.
const DismissMessage = "The person closed this question in bunki without answering it."

// declinedMessage is what the session is told of a request that a message of
// the person's ended.
const declinedMessage = "The person sent a message instead of answering this. It comes next."

// refusals is what the session is told, by reason. A process that has exited is
// told nothing. To the session, bunki closing is a stop like any other; only
// its line says which it was.
var refusals = map[Why]string{
	pagedata.RefusedNotOpen:    "Nobody had this session's conversation open in bunki to answer this." + advice,
	pagedata.RefusedLeft:       "The person left this session's conversation in bunki before answering this." + advice,
	pagedata.RefusedNoAnswer:   "Nobody answered this in bunki in time." + advice,
	pagedata.RefusedCannotShow: "bunki couldn't show this request to a person." + advice,
	WhyInterrupted:             "The session was interrupted before anybody answered this." + advice,
	WhyStopped:                 "The session was stopped or ended before anybody answered this." + advice,
	WhyBunkiClosed:             "The session was stopped or ended before anybody answered this." + advice,
}

// Line is how one request ended, without any of its text, so it can be kept
// in a log.
type Line struct {
	ID      string // the id bunki gave the request
	Tool    string
	Outcome string // one of pagedata.Outcomes
	Reason  Why    // beside pagedata.OutcomeRefused only
	At      time.Time
}

// Hosted holds the permission requests and the questions of the sessions whose
// process bunki runs itself, where Table holds the permission requests of those
// niwa runs. child asks it through the Answerer of each process, and each
// request ends once: by a person's click (ApplyAnswer or AnswerQuestion), by the
// message they sent instead (Decline), by a refusal of bunki's own, or because the
// session no longer needs an answer. Only a click can allow a call or answer a
// question. Both kinds are held under the same limits, and a question has a
// Question where a permission request has a Card.
//
// A request is shown only while a person may see it: one whose conversation
// nobody has open waits NotOpenWait for it to open and is then refused. The
// limits go by the time of day, and whatever shows, answers or refuses a request
// checks them first, so one that passed while the machine slept can't be
// answered afterwards.
//
// The session manager keeps the lines in each session's log and the holder
// in step with its list, which is what three of the methods are for: Restore
// names a session's workspace and hands back its log's lines, Forget drops a
// session the person dismissed, and Owns tells the API whether a session is
// held here or in Table. Spelled is for the API, which knows how the session
// list writes the workspace.
type Hosted struct {
	now   func() time.Time
	check time.Duration // clockCheck; a test with a clock of its own looks more often
	wait  time.Duration // HandWait; a test's is shorter

	mu       sync.Mutex
	sessions map[string]*hostedSession // by task id
	windows  map[string]*hostedWindow  // by the id each page load gives itself
	dirs     []string
	changes  atomic.Uint64
}

// View is a window's word on whether it has a session's conversation open.
type View struct {
	Workspace, Task string
	Window          string // names one load of the page
	Word            int64  // counts up with each word of the window
	Open            bool
}

// hostedWindow is what a window said last.
type hostedWindow struct {
	task  string // the session whose conversation it has open, or ""
	word  int64
	heard time.Time
}

// hostedSession is a session the session manager has, running or not.
type hostedSession struct {
	process *hostedProcess
	// workspaces are the ways the root of the session's workspace was written,
	// the last one given last, and at most maxSpellings. One folder can be
	// reached by two paths, and the log and the session list may each have their
	// own. They all belong to this one session, so a word with any of them is
	// about it and can't be about another: the word names its task too. With
	// none, nobody knows the workspace and no word about the session counts.
	workspaces []string
	// requests are those whose end hasn't been written down yet, oldest first.
	requests []*hostedRequest
	lines    []hostedLine
	left     time.Time // when its conversation was last closed
	// silent is left when its last window was dropped without a left, and zero
	// when a word closed it.
	silent time.Time
}

// hostedProcess is one process of a session.
type hostedProcess struct {
	ended   func(Line)
	closing Why // once set, every request is refused for it
	// declining has every request declined as it comes, unless closing is set or
	// it's from a turn after declineTo.
	declining bool
	declineTo int
	late      bool       // a request was declined as it came
	held      int        // how many requests have come
	came      *sync.Cond // held went up; its lock is the holder's
}

type hostedRequest struct {
	id      string
	turn    int // child.Request's
	tool    string
	text    shown.Text
	touches bool
	asks    []question // what a question asks; nil for a permission request, and for a question refused before it's held
	raised  time.Time
	seen    bool // its conversation has been open since it came, so it is shown

	// claimed is closed by whichever end comes first, which sets the three
	// fields under it; nothing changes them after.
	claimed chan struct{}
	answer  child.Answer
	outcome string
	reason  Why

	// queued is closed once child has queued the answer to the process or
	// dropped it, which sent then says, and the conversation has the line.
	queued chan struct{}
	sent   bool
	// finished is closed once ended has returned: the line is in the session's
	// log, or couldn't be written.
	finished chan struct{}
}

// handedOn reports whether child has queued r's answer or dropped it.
func (r *hostedRequest) handedOn() bool {
	select {
	case <-r.queued:
		return true
	default:
		return false
	}
}

func (r *hostedRequest) isOpen() bool {
	select {
	case <-r.claimed:
		return false
	default:
		return true
	}
}

type hostedLine struct {
	Line
	text string // "" for one read back from a log
}

// NewHosted returns a holder with no sessions. now is the clock its limits go
// by, time.Now when nil.
func NewHosted(now func() time.Time) *Hosted {
	if now == nil {
		now = time.Now
	}
	return &Hosted{now: now, check: clockCheck, wait: HandWait, sessions: map[string]*hostedSession{}, windows: map[string]*hostedWindow{}}
}

// SetDataDir names bunki's data directory as Table's does. Set it before any
// session starts.
func (h *Hosted) SetDataDir(spellings ...string) { h.dirs = spelled(spellings) }

// Changes counts every change to what the holder shows: a request that is
// shown and one that ends.
func (h *Hosted) Changes() uint64 { return h.changes.Load() }

// time is the time of day. Without its monotonic part, which stands still
// while the machine sleeps, two of them differ by the sleep too.
func (h *Hosted) time() time.Time { return h.now().Round(0) }

// session is taskID's, made when there's none. Call it with h.mu held.
func (h *Hosted) session(taskID string) *hostedSession {
	s := h.sessions[taskID]
	if s == nil {
		s = &hostedSession{}
		h.sessions[taskID] = s
	}
	return s
}

// Owns reports whether taskID is a session the session manager has, running or
// not.
func (h *Hosted) Owns(taskID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.sessions[taskID] != nil
}

// Answerer readies the holder for a new process of the session and returns
// what answers its requests. ended is called with each request's line, never
// with the holder's lock held; it may be nil. Refuse and Forget wait for it, so
// call neither holding a lock that ended takes. ApplyAnswer, AnswerQuestion and
// Decline don't, so a log that can't be written holds up none of the three.
func (h *Hosted) Answerer(taskID string, ended func(Line)) child.Answerer {
	p := &hostedProcess{ended: ended, came: sync.NewCond(&h.mu)}
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.session(taskID)
	if s.process != nil && s.process.closing == "" {
		s.process.closing = WhyStopped
	}
	s.process = p
	return func(ctx context.Context, req child.Request) child.Answer { return h.hold(ctx, taskID, s, p, req) }
}

// hold keeps a request until something ends it, and returns the answer.
func (h *Hosted) hold(ctx context.Context, taskID string, s *hostedSession, p *hostedProcess, req child.Request) child.Answer {
	r := &hostedRequest{turn: req.Turn, tool: req.Tool, claimed: make(chan struct{}), queued: make(chan struct{}), finished: make(chan struct{})}
	id, err := newID()
	r.id = id
	can := err == nil && canShow(req)
	switch {
	case !can:
	case req.Question:
		if r.asks, can = readQuestions(req.Input); can {
			r.text = questionsText(r.asks)
		}
	default:
		r.text, r.touches = cardFor(req.Tool, req.Input, h.dirs)
	}

	h.mu.Lock()
	r.raised = h.time()
	h.expire(taskID, s)
	held := 0
	for _, o := range s.requests {
		if !o.handedOn() {
			held++
		}
	}
	full := held >= MaxHosted
	s.requests = append(s.requests, r)
	p.held++
	p.came.Broadcast()
	switch {
	case p.closing != "":
		r.refuse(p.closing)
	case p.declining && r.turn <= p.declineTo:
		p.late = true
		r.decline()
	case !can:
		r.refuse(pagedata.RefusedCannotShow)
	case full:
		r.claim(child.Answer{Message: tooMany}, pagedata.OutcomeRefused, pagedata.RefusedCannotShow)
	case h.isOpen(taskID):
		r.seen = true
		h.changes.Add(1)
	}
	h.mu.Unlock()

	for r.isOpen() {
		h.mu.Lock()
		h.expire(taskID, s)
		limit, _ := h.limit(taskID, s, r)
		wait := min(h.check, max(limit.Sub(h.time()), time.Millisecond))
		h.mu.Unlock()
		select {
		case <-r.claimed:
		case <-time.After(wait):
		case <-ctx.Done():
			// child drops this answer, and finish says why the request ended.
			h.mu.Lock()
			r.claim(child.Answer{}, "", "")
			h.mu.Unlock()
		}
	}
	a := r.answer
	a.Handed = func(sent bool) { h.finish(ctx, s, p, r, sent) }
	return a
}

// claim ends r with an answer, unless something already has, and reports
// whether it did. Call it with the holder's lock held.
func (r *hostedRequest) claim(a child.Answer, outcome string, reason Why) bool {
	if !r.isOpen() {
		return false
	}
	r.answer, r.outcome, r.reason = a, outcome, reason
	close(r.claimed)
	return true
}

// refuse claims r for bunki. Call it with the holder's lock held.
func (r *hostedRequest) refuse(why Why) {
	r.claim(child.Answer{Message: refusals[why]}, pagedata.OutcomeRefused, why)
}

// decline claims r for a message of the person's, and reports whether it did. Call
// it with the holder's lock held.
func (r *hostedRequest) decline() bool {
	return r.claim(child.Answer{Message: declinedMessage}, pagedata.OutcomeDeclined, "")
}

// finish shows r's line, lets a click waiting on r go, and then has the line
// logged, which can take long. r stays among the session's requests until that's
// done, so Refuse waits for it. An answer child dropped isn't how r ended: its
// context says what came first.
func (h *Hosted) finish(ctx context.Context, s *hostedSession, p *hostedProcess, r *hostedRequest, sent bool) {
	l := Line{ID: r.id, Tool: cut(r.tool, maxLineTool), Outcome: r.outcome, Reason: r.reason, At: h.time().UTC()}
	if !sent {
		l.Outcome, l.Reason = pagedata.OutcomeRefused, pagedata.RefusedExited
		if errors.Is(context.Cause(ctx), child.ErrWithdrawn) {
			l.Outcome, l.Reason = pagedata.OutcomeWithdrawn, ""
		}
	}
	h.mu.Lock()
	s.lines = lastLines(append(s.lines, hostedLine{l, r.text.Text}))
	h.changes.Add(1)
	h.mu.Unlock()
	r.sent = sent
	close(r.queued)
	if p.ended != nil {
		p.ended(l)
	}
	h.mu.Lock()
	s.requests = slices.DeleteFunc(s.requests, func(o *hostedRequest) bool { return o == r })
	h.mu.Unlock()
	close(r.finished)
}

// isOpen reports whether some window has taskID's conversation open. Call
// it with h.mu held.
func (h *Hosted) isOpen(taskID string) bool {
	for _, w := range h.windows {
		if w.task == taskID {
			return true
		}
	}
	return false
}

// limit is when r runs out as things stand, and the reason it's then refused
// for. Call it with h.mu held.
func (h *Hosted) limit(taskID string, s *hostedSession, r *hostedRequest) (time.Time, Why) {
	if !r.seen {
		end := r.raised.Add(NotOpenWait)
		// A window that fell silent may be about to speak again, as after the
		// machine slept, so this waits for it as long as an earlier request does.
		if back := s.silent.Add(LeftWait); !s.silent.IsZero() && back.After(end) {
			end = back
		}
		return end, pagedata.RefusedNotOpen
	}
	end := r.raised.Add(AnswerWait)
	if left := s.left.Add(LeftWait); !h.isOpen(taskID) && left.Before(end) {
		return left, pagedata.RefusedLeft
	}
	return end, pagedata.RefusedNoAnswer
}

// expire refuses every request of a session that has run out. Call it with
// h.mu held, before anything that reads or changes what limit goes by.
func (h *Hosted) expire(taskID string, s *hostedSession) {
	h.lapse()
	now := h.time()
	for _, r := range s.requests {
		if limit, why := h.limit(taskID, s, r); !now.Before(limit) {
			r.refuse(why)
		}
	}
}

// lapse forgets the windows not heard from for WindowWait. A session none has
// open any more counts as left from now rather than from the window's last
// word, so a page that comes back, as after the machine slept, still has
// LeftWait to say so. Call it with h.mu held.
func (h *Hosted) lapse() {
	now := h.time()
	for id, w := range h.windows {
		if now.Sub(w.heard) >= WindowWait {
			h.drop(id, now)
		}
	}
}

// drop forgets a window that said nothing of leaving. Call it with h.mu held.
func (h *Hosted) drop(id string, now time.Time) {
	was := h.windows[id].task
	delete(h.windows, id)
	if s := h.sessions[was]; s != nil && !h.isOpen(was) {
		s.left, s.silent = now, now
	}
}

// Viewed takes a window's word that it has a session's conversation open, in
// place of any other, or no longer has. The session counts as left once no
// window has it open.
//
// The word counts only when the session is one of the holder's and v names its
// workspace, character for character in one of the ways the holder was given:
// nothing has checked v before. It must also be newer than the window's last one, since two of the page's requests can
// overtake each other. A left for a session the window doesn't have open closes
// nothing.
func (h *Hosted) Viewed(v View) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.sessions[v.Task]
	if s == nil || !slices.Contains(s.workspaces, v.Workspace) {
		return
	}
	h.expire(v.Task, s)
	now := h.time()
	w := h.windows[v.Window]
	if w == nil {
		if len(h.windows) >= MaxWindows {
			h.dropOldest(now)
		}
		w = &hostedWindow{}
		h.windows[v.Window] = w
	}
	if v.Word <= w.word {
		return
	}
	w.word, w.heard = v.Word, now
	was := w.task
	if v.Open == (was == v.Task) {
		return
	}
	if o := h.sessions[was]; o != nil && was != v.Task {
		h.expire(was, o)
	}
	if v.Open {
		w.task = v.Task
		for _, r := range s.requests {
			if r.isOpen() && !r.seen {
				r.seen = true
				h.changes.Add(1)
			}
		}
	} else {
		w.task = ""
	}
	if o := h.sessions[was]; o != nil && !h.isOpen(was) {
		o.left, o.silent = now, time.Time{}
	}
}

// dropOldest makes room for one more window. Call it with h.mu held.
func (h *Hosted) dropOldest(now time.Time) {
	oldest := ""
	for id, w := range h.windows {
		if oldest == "" || w.heard.Before(h.windows[oldest].heard) {
			oldest = id
		}
	}
	h.drop(oldest, now)
}

// Refuse refuses every open request of the session, and returns once each has
// its reply queued, or was found gone, and its line written; so does a request
// a click has just answered. With closing it goes on refusing new ones until
// Answerer is called for the next process.
func (h *Hosted) Refuse(taskID string, why Why, closing bool) {
	h.mu.Lock()
	s := h.sessions[taskID]
	if s == nil {
		h.mu.Unlock()
		return
	}
	if closing && s.process != nil {
		s.process.closing = why
	}
	h.expire(taskID, s)
	waiting := slices.Clone(s.requests)
	for _, r := range waiting {
		r.refuse(why)
	}
	h.mu.Unlock()
	for _, r := range waiting {
		<-r.finished
	}
}

// Decline ends every open request of the session as declined, for a message the
// person sends instead of answering, and reports whether the session was told so of
// any. It returns once each has its reply queued, or was found gone, one that
// something else has just ended included. That one keeps its end. It doesn't wait
// for their lines to be logged. The wait has no limit as a click's has (HandWait):
// the turn's stop mustn't overtake a reply.
//
// turn is a turn to decline later requests of whatever is open, or 0 when there's
// none: then they're declined only when Decline reports true. last is the newest
// turn that covers, turn itself or one an ended request came in, and so the one to
// stop.
//
// Each request of last or of an earlier turn that comes from then on is declined
// too, until the caller calls done. One of a later turn isn't: a message that was
// already waiting may have started it. done first waits until raised of the
// process's requests have come, counted from its start: one raised before the
// turn's end can still be on its way here after it. A refusal for a stop or an end
// wins over it. It reports whether a request was declined as it came. done may be
// called more than once, and must be called whatever Decline reports.
func (h *Hosted) Decline(taskID string, turn int) (declined bool, last int, done func(raised int) (late bool)) {
	last = turn
	h.mu.Lock()
	s := h.sessions[taskID]
	if s == nil || s.process == nil {
		h.mu.Unlock()
		return false, 0, func(int) bool { return false }
	}
	h.expire(taskID, s)
	waiting, mine := slices.Clone(s.requests), map[*hostedRequest]bool{}
	for _, r := range waiting {
		if r.decline() {
			mine[r] = true
			last = max(last, r.turn)
		}
	}
	p := s.process
	p.declining, p.declineTo, p.late = len(mine) > 0 || turn > 0, last, false
	h.mu.Unlock()
	for _, r := range waiting {
		<-r.queued
		declined = declined || mine[r] && r.sent
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	declined = declined || p.late
	if !declined && turn == 0 {
		p.declining = false
		return false, 0, func(int) bool { return false }
	}
	return declined, last, func(raised int) bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		for p.held < raised {
			p.came.Wait()
		}
		p.declining = false
		return p.late
	}
}

// Restore gives a session its workspace and the lines its log holds, oldest
// first, which is none for one just registered. They have no text.
func (h *Hosted) Restore(taskID, workspace string, lines []Line) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.session(taskID)
	s.spelled(workspace)
	s.lines = nil
	for _, l := range lines {
		s.lines = append(s.lines, hostedLine{Line: l})
	}
	s.lines = lastLines(s.lines)
}

// maxSpellings is how many ways to write a session's workspace are kept. The log
// has one and the session list another, which can change when a link is moved.
const maxSpellings = 4

// Spelled adds the way the session list writes the root of a session's
// workspace: the page's words come from there. A word with an earlier one still
// counts, so a request that's open when it changes stays with its conversation.
// It says nothing about a session the holder doesn't have.
func (h *Hosted) Spelled(taskID, workspace string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.sessions[taskID]; s != nil {
		s.spelled(workspace)
	}
}

// spelled puts workspace last, unless it's "", and drops the first when there
// are too many. Call it with the holder's lock held.
func (s *hostedSession) spelled(workspace string) {
	if workspace == "" {
		return
	}
	s.workspaces = slices.DeleteFunc(s.workspaces, func(w string) bool { return w == workspace })
	s.workspaces = append(s.workspaces, workspace)
	if n := len(s.workspaces) - maxSpellings; n > 0 {
		s.workspaces = slices.Delete(s.workspaces, 0, n)
	}
}

// Forget drops a session the person dismissed. A request it still has is
// refused first.
func (h *Hosted) Forget(taskID string) {
	h.Refuse(taskID, WhyStopped, true)
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.sessions, taskID)
}

// Card is the session's oldest open permission request, as the page shows it,
// or nil when there's none.
func (h *Hosted) Card(taskID string) *pagedata.Card {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.pending(taskID, func(r *hostedRequest) bool { return r.asks == nil })
	if r == nil {
		return nil
	}
	return card(r.id, r.tool, r.text, r.touches, r.raised)
}

// Question is the session's oldest open question, as the page shows it, or nil
// when there's none.
func (h *Hosted) Question(taskID string) *pagedata.Question {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.pending(taskID, func(r *hostedRequest) bool { return r.asks != nil })
	if r == nil {
		return nil
	}
	return shownQuestion(r.id, r.asks, r.raised)
}

// pending is the session's oldest request that fits and that a person can
// answer now, or nil. Call it with h.mu held.
func (h *Hosted) pending(taskID string, fits func(*hostedRequest) bool) *hostedRequest {
	s := h.sessions[taskID]
	if s == nil {
		return nil
	}
	h.expire(taskID, s)
	for _, r := range s.requests {
		if r.isOpen() && r.seen && fits(r) {
			return r
		}
	}
	return nil
}

// Lines are the lines of the session's ended requests, oldest first, as
// conversation items of kind permission.
func (h *Hosted) Lines(taskID string) []pagedata.Item {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := []pagedata.Item{}
	if s := h.sessions[taskID]; s != nil {
		for _, l := range s.lines {
			out = append(out, pagedata.Item{
				ID:      "request-" + l.ID,
				Kind:    pagedata.KindPermission,
				Time:    l.At.UTC().Truncate(time.Millisecond).Format(time.RFC3339Nano),
				Tool:    l.Tool,
				Text:    l.text,
				Outcome: l.Outcome,
				Reason:  string(l.Reason),
			})
		}
	}
	return out
}

// ApplyAnswer answers request id of the session with the person's click, and
// gives "" when the reply is queued to the session's process, AnswerEnded when the
// request isn't open and shown, or ended before the reply could go, and
// AnswerNotShown as Table's does. It gives AnswerNotKnown when ctx ends, or
// HandWait passes, before either is known. The answer counts all the same: it
// still goes, once, if the session can take it, and the request stays closed. For a
// question, a deny closes it, and an allow, which holds no answer, gives
// AnswerNotChosen. Only this and AnswerQuestion say an answer is a person's, which
// readonlycheck holds to.
func (h *Hosted) ApplyAnswer(ctx context.Context, taskID, id string, allow bool, shown string) string {
	h.mu.Lock()
	r := h.pending(taskID, func(r *hostedRequest) bool { return r.id == id })
	switch {
	case r == nil:
		h.mu.Unlock()
		return AnswerEnded
	case allow && r.asks != nil:
		h.mu.Unlock()
		return AnswerNotChosen
	case allow && r.text.Shortened && shown != ShownDigest(r.text.Full):
		h.mu.Unlock()
		return AnswerNotShown
	case allow:
		r.claim(child.Answer{Allow: true, ByPerson: true}, pagedata.OutcomeAllowed, "")
	case r.asks != nil:
		r.claim(child.Answer{ByPerson: true, Message: DismissMessage}, pagedata.OutcomeDismissed, "")
	default:
		r.claim(child.Answer{ByPerson: true, Message: DenyMessage}, pagedata.OutcomeDenied, "")
	}
	h.mu.Unlock()
	return h.handed(ctx, r)
}

// AnswerQuestion answers question id of the session with what the person
// picked, and gives "", AnswerEnded and AnswerNotKnown as ApplyAnswer does. It gives
// AnswerNotChosen, and the question stays open, when the picks aren't an answer
// to it. A permission request takes no picks, so it gives that too.
func (h *Hosted) AnswerQuestion(ctx context.Context, taskID, id string, picks []Pick) string {
	h.mu.Lock()
	r := h.pending(taskID, func(r *hostedRequest) bool { return r.id == id })
	if r == nil {
		h.mu.Unlock()
		return AnswerEnded
	}
	answers := chosen(r.asks, picks)
	if answers == nil {
		h.mu.Unlock()
		return AnswerNotChosen
	}
	r.claim(child.Answer{Allow: true, ByPerson: true, Answers: answers}, pagedata.OutcomeAnswered, "")
	h.mu.Unlock()
	return h.handed(ctx, r)
}

// handed waits until a request a click claimed has its reply queued or dropped,
// and gives what the click is told.
func (h *Hosted) handed(ctx context.Context, r *hostedRequest) string {
	limit := time.NewTimer(h.wait)
	defer limit.Stop()
	select {
	case <-r.queued:
	case <-ctx.Done():
	case <-limit.C:
	}
	select {
	case <-r.queued: // also when it came together with one of the others
	default:
		return AnswerNotKnown
	}
	if !r.sent {
		return AnswerEnded
	}
	return ""
}

// lastLines keeps the newest maxLines of a session's lines.
func lastLines(ls []hostedLine) []hostedLine {
	return ls[max(0, len(ls)-maxLines):]
}

// cut is the first n bytes of s, without the part of a character.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}

// canShow reports whether a card can say what a call does: it names its tool,
// and its input is an object with no two keys that differ only in case. Go
// reads either of those as the same field where Claude Code reads one, so the
// card could show another command than the one that runs.
func canShow(req child.Request) bool {
	if req.Tool == "" {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(req.Input))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for d.More() {
		t, err := d.Token()
		key, ok := t.(string)
		if err != nil || !ok || seen[fold(key)] {
			return false
		}
		seen[fold(key)] = true
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return false
		}
	}
	_, err := d.Token()
	return err == nil
}

// fold is the same for two strings exactly when strings.EqualFold says they're
// equal.
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		least := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			least = min(least, f)
		}
		return least
	}, s)
}
