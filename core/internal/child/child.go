// Package child holds a Claude Code process for one session: it starts it,
// passes it a person's messages, interrupts it and ends it. It is the only
// package that starts claude, and End, EndNow, EndAll and EndOrphan are the
// only ways bunki-core ends one.
//
// It keeps nothing on disk, and it never keeps or passes on what a process
// writes to standard error. Texts in an Event, and in the error of a refused
// Interrupt, come from Claude Code as they are; the caller escapes them before a
// page shows them.
package child

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"sync"
	"syscall"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// Child is one running session.
type Child interface {
	// Process returns the process's id and when it started, for a Leftover
	// that finds it again after bunki-core has died. A start time of 0 is one
	// the system wouldn't give, and EndOrphan then ends nothing.
	Process() (pid int, started int64)
	// Send passes on a person's message. With no turn running it returns once
	// the whole message is written to the process, which doesn't say that
	// Claude Code has read it. While a turn runs the message is queued and
	// Send returns at once: each queued message is written, in order, when the
	// turn before it has ended. One still queued at the exit is in the Exited
	// event's Unsent.
	//
	// Send returns ErrEnded as soon as the process ends or is being ended. One
	// that was already waiting for its message to be written then can't say
	// whether the message arrived.
	Send(msg string) error
	// Interrupt stops the turn with this number (Event.Turn) and leaves the
	// process running. It returns once Claude Code has taken the interrupt; the
	// turn's end comes as an event. Messages waiting behind the turn are sent
	// after it. When that turn isn't the one in flight it stops nothing and
	// returns ErrNoTurn.
	Interrupt(turn int) error
	// Turn is the number of the turn in flight, or 0 when no message's turn is.
	// It can be ahead of what has been read from Events.
	Turn() int
	// Events carries what happens, in order. It ends with one Exited event
	// and is then closed. Read it until then.
	Events() <-chan Event
	// End ends the process and everything in its process group, and returns
	// nil only once all of it is gone: it closes the input, waits, sends
	// SIGTERM, waits, and sends SIGKILL. When ctx ends first it sends SIGKILL
	// at once; an error then means a process outlived even that.
	End(ctx context.Context) error
	// EndNow is End without the wait after closing the input: it starts from
	// SIGTERM.
	EndNow(ctx context.Context) error
}

// Kind is what an Event reports.
type Kind int

// The kinds of event.
const (
	TurnStarted Kind = iota + 1
	TurnEnded
	Requested
	Exited
)

// Outcome is how a turn ended.
type Outcome int

// The outcomes of a turn.
const (
	Finished    Outcome = iota + 1
	Interrupted         // a person stopped it
	Failed              // Reason says why
)

// Event is one thing that happened to a session.
type Event struct {
	Kind Kind

	// Turn is the number of the turn that started or ended. The turns of a
	// process count from 1, one for each message sent to it. A turn Claude Code
	// starts by itself has none, and no event.
	Turn int
	// Message is the message a started turn answers, or, for an exit, the
	// one whose turn was running. It may not have reached Claude Code.
	Message string
	// Outcome is how an ended turn ended.
	Outcome Outcome
	// Reason is why a turn failed or the process exited: Claude Code's own
	// error result when it gave one, else how the process ended.
	Reason string
	// Request is what was asked, already on its way to the Answerer.
	Request *Request
	// Raised is how many requests the process had raised when a turn ended.
	// Each is handed to the Answerer on its own, so one may still be on its way.
	Raised int

	// Status is how the process ended, as "exit status 1" or "signal: killed".
	Status string
	// Ended is whether the process exited because bunki ended it.
	Ended bool
	// Unsent are the messages Send queued behind a turn that were never written
	// to the process, oldest first.
	Unsent []string
	// Unsure is the message whose turn was open when the process exited, with
	// nothing heard since it was written, or since a part of it was. Whether
	// Claude Code got it can't be known. It's older than any in Unsent. One that
	// Send answered with an error isn't here, since that said it already.
	Unsure string

	// Dropped is how many lines have been dropped so far, each too long or
	// not parseable.
	Dropped int
}

// Request is a permission request, or a question for the person.
type Request struct {
	ID string
	// Turn is the number of the turn in flight when the request came, or 0 when
	// no message's turn was: work a turn left running can ask later, and so can a
	// turn Claude Code started by itself.
	Turn     int
	Tool     string
	Question bool
	Input    json.RawMessage // the tool's input
}

// Answer is the reply to a Request.
type Answer struct {
	Allow bool
	// ByPerson says a person gave this answer by clicking. An Allow without it
	// is sent as a deny. readonlycheck lets only permreq's Hosted.ApplyAnswer
	// and Hosted.AnswerQuestion set it, and no JSON can.
	ByPerson bool `json:"-"`
	// Message tells the agent why it was denied.
	Message string
	// Answers are what the person chose, by the text of each question they
	// answered. An allowed question needs at least one, and each has to be to a
	// question the request asks; nothing else may have any. An Allow that breaks
	// this is sent as a deny.
	Answers map[string]string
	// Input is a changed input for the tool; nil keeps the request's own. No
	// allow may change it, so an Allow that sets it is sent as a deny: a
	// question's answers go in Answers.
	Input json.RawMessage
	// Handed is called once, after the reply was queued or dropped, and says
	// whether the request was still open then. It may be nil.
	Handed func(sent bool) `json:"-"`
}

// Why a request's context ended without an answer, as context.Cause gives it.
var (
	// ErrWithdrawn: Claude Code took the request back.
	ErrWithdrawn = errors.New("the request was withdrawn")
	// ErrExited: the process exited, or its input is closing, so no reply can
	// reach it.
	ErrExited = errors.New("the session's process exited")
)

// Answerer replies to a session's requests. Each call runs on its own; ctx
// ends when the request no longer needs an answer, with ErrWithdrawn or
// ErrExited as its cause.
type Answerer func(ctx context.Context, req Request) Answer

// Deny is the Answerer used when Start is given none.
func Deny(_ context.Context, req Request) Answer {
	if req.Question {
		return Answer{Message: "A session started from bunki can't ask the person a question yet. A session started with niwa can. Go on without an answer, or end the turn and say what you need."}
	}
	return Answer{Message: "A session started from bunki can't ask for permission yet. A session started with niwa can. Go on without this, or end the turn and say what you need."}
}

// Option changes how Start works. Only this package's test files define one:
// readonlycheck fails any other file that sets testProgram.
type Option func(*options)

type options struct {
	testProgram *Program // runs in place of the launch's
}

// The times of the end ladder. EndNow starts from SIGTERM, so it takes at most
// Grace and DrainWait and a moment for the kill, which must fit in the core's
// own shutdown (RunGrace and ShutdownLimit in core/internal/api/runs.go); a
// test holds that.
const (
	// Grace is how long each step before SIGKILL gets.
	Grace = 2 * time.Second
	// DrainWait is how long the last output may take to arrive once the
	// process has exited. A process that left the group can hold the output
	// open for good.
	DrainWait = 500 * time.Millisecond
	// killWait is how long a killed process may take to go before it is
	// reported as still there.
	killWait = 5 * time.Second
	// pollEvery is how often the group is looked at once its leader is gone.
	pollEvery = 10 * time.Millisecond
)

// ReasonUnreadable is why a process exited that asked for something bunki
// couldn't read, and so was ended.
const ReasonUnreadable = "a request couldn't be read"

// failureLasts is how soon after an error result the process has to exit for
// the error to be the reason.
const failureLasts = 2 * time.Second

// interruptWait is how long Interrupt waits for an answer.
const interruptWait = 5 * time.Second

// maxLine is the longest line read, in bytes. A tool's result can hold a whole
// file or an image.
const maxLine = 16 << 20

// Errors a Child's methods return.
var (
	ErrEnded  = errors.New("the session's process has ended or is ending")
	ErrNoTurn = errors.New("that turn isn't running")
)

// rung is a step of the end ladder.
type rung int

const (
	running rung = iota
	closing
	terminating
	killing
)

// signals are what the steps after closing send.
var signals = map[rung]syscall.Signal{terminating: syscall.SIGTERM, killing: syscall.SIGKILL}

// demand asks for the ladder to be at a step.
type demand struct {
	to     rung
	caller bool // End or EndNow asked, not this package for itself
}

// turn is one message Claude Code is working on.
type turn struct {
	number     int // as Event.Turn has it
	uuid       string
	message    string
	interrupts int           // sent and not refused; guarded by process.mu
	queued     bool          // it waited behind another turn, so Send answered before it was written
	begun      bool          // its message is being written, or has been; guarded by process.mu
	heard      bool          // Claude Code went to work after begun; guarded by process.mu
	written    chan struct{} // closed once the message is written
	sent       *bool         // see wasSent; guarded by process.mu
	ended      chan struct{}
}

// interrupt is one that Claude Code hasn't answered.
type interrupt struct {
	turn     *turn
	answered chan error
}

// process is a Child.
type process struct {
	command *command
	started int64 // in the form of Leftover's, or 0
	stdin   io.WriteCloser
	lines   *mailbox[any]   // to write to the process
	events  *mailbox[Event] // to hand to the caller
	answer  Answerer

	asks     chan demand   // steps someone wants the ladder to be at
	stopping chan struct{} // closed when ending is set
	done     chan struct{} // closed once the process and its group are gone
	left     error         // set before done closes, when some of it isn't

	mu         sync.Mutex
	ending     bool // no more messages or answers are taken
	byUs       bool // End or EndNow was called before it exited
	open       *turn
	turns      int // how many turns have started
	waiting    []string
	unreadable bool // it asked for something that couldn't be read
	raised     int  // how many requests were handed to the Answerer
	requests   map[string]context.CancelCauseFunc
	interrupts map[string]interrupt
	failure    string    // the reason of the last result, when that was an error
	failedAt   time.Time // when it came
	exitedAt   time.Time // when the process was reaped
	dropped    int
}

// Start starts the session l describes and sends it no message: the caller
// checks the session first and then calls Send. id is the session l's
// arguments start or resume, and own is what the session must not be given. A
// nil answer denies every request.
func Start(l Launch, id niwarun.SessionID, own Own, answer Answerer, opts ...Option) (Child, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	if o.testProgram != nil {
		l.Program = *o.testProgram
	}
	if answer == nil {
		answer = Deny
	}
	if err := l.check(own); err != nil {
		return nil, fmt.Errorf("start the session: %w", err)
	}
	p, err := start(l, id, answer)
	if err != nil {
		return nil, fmt.Errorf("start the session: %w", err)
	}
	return p, nil
}

func start(l Launch, id niwarun.SessionID, answer Answerer) (*process, error) {
	p := &process{
		lines:      newMailbox[any](),
		events:     newMailbox[Event](),
		answer:     answer,
		asks:       make(chan demand),
		stopping:   make(chan struct{}),
		done:       make(chan struct{}),
		requests:   map[string]context.CancelCauseFunc{},
		interrupts: map[string]interrupt{},
	}
	// exec copies the output to a writer itself and wait returns after the
	// last of it, or DrainWait after the exit.
	out := &splitter{max: maxLine, mark: requestMark, line: p.line}
	var err error
	p.command, p.stdin, err = startCommand(l.Program, l.Args, id, place{folder: l.Folder, env: l.Env, out: out, drain: DrainWait})
	if err != nil {
		return nil, err
	}
	// Before anything waits for the process, so its id can't be another's yet.
	if info, err := readProc(p.command.pid); err == nil {
		p.started = info.started
	}

	for _, line := range openingLines() {
		p.lines.put(line)
	}
	go p.lines.run()
	go p.events.run()
	go p.write()
	reaped := make(chan struct{})
	go func() {
		p.command.wait()
		out.flush()
		close(reaped)
	}()
	go p.supervise(reaped)
	return p, nil
}

// closeInput, among the lines to write, closes the process's input once every
// line before it is written.
type closeInput struct{}

// messageLine, among the lines to write, is the message that starts a turn.
type messageLine struct{ turn *turn }

// write writes the lines to the process, one at a time. A process that has
// stopped reading holds up only this.
func (p *process) write() {
	broken := false // a write failed, so nothing more can arrive
	for line := range p.lines.out {
		if _, ok := line.(closeInput); ok {
			_ = p.stdin.Close()
			continue
		}
		if broken {
			continue
		}
		message, isMessage := line.(messageLine)
		if isMessage {
			line = userLine(message.turn.uuid, message.turn.message)
			p.mu.Lock()
			message.turn.begun = true
			p.mu.Unlock()
		}
		n := 0
		b, err := json.Marshal(line)
		if err == nil {
			n, err = p.stdin.Write(append(b, '\n'))
		}
		if err != nil {
			broken = true
			if isMessage && n == 0 {
				p.mu.Lock()
				message.turn.begun = false
				p.mu.Unlock()
			}
			// A session that can't be spoken to is no use to anyone.
			p.ask(demand{to: closing})
		} else if isMessage {
			close(message.turn.written)
		}
	}
}

func (p *process) Send(msg string) error {
	if msg == "" {
		return errors.New("the message is empty")
	}
	p.mu.Lock()
	if p.ending {
		p.mu.Unlock()
		return ErrEnded
	}
	behind := p.open != nil
	p.waiting = append(p.waiting, msg)
	p.next(false)
	t := p.open
	p.mu.Unlock()
	if behind {
		return nil
	}

	select {
	case <-t.written:
	case <-p.stopping:
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !t.wasSent() {
		return ErrEnded
	}
	return nil
}

// wasSent is what Send answers of t's message, and so whether an exit has to
// report it. Whoever asks first settles it, Send or exited, so that one of them
// speaks of the message and never both. The caller holds process.mu.
func (t *turn) wasSent() bool {
	if t.sent == nil {
		sent := t.queued
		select {
		case <-t.written: // both may have come at once, and a written message is a sent one
			sent = true
		default:
		}
		t.sent = &sent
	}
	return *t.sent
}

// next starts the next waiting message's turn when none is running. queued is
// whether the message waited behind another turn. The caller holds mu.
func (p *process) next(queued bool) {
	if p.ending || p.open != nil || len(p.waiting) == 0 {
		return
	}
	msg := p.waiting[0]
	p.waiting = p.waiting[1:]
	p.turns++
	p.open = &turn{number: p.turns, uuid: newUUID(), message: msg, queued: queued, written: make(chan struct{}), ended: make(chan struct{})}
	p.lines.put(messageLine{p.open})
	p.events.put(Event{Kind: TurnStarted, Turn: p.turns, Message: msg, Dropped: p.dropped})
}

func (p *process) Interrupt(turn int) error {
	p.mu.Lock()
	if p.ending {
		p.mu.Unlock()
		return ErrEnded
	}
	t := p.open
	if t == nil || t.number != turn {
		p.mu.Unlock()
		return ErrNoTurn
	}
	t.interrupts++
	id, answered := newUUID(), make(chan error, 1)
	p.interrupts[id] = interrupt{t, answered}
	p.lines.put(interruptLine(id))
	p.mu.Unlock()

	select {
	case err := <-answered:
		return err
	case <-t.ended:
		// The answer comes before the end when there is one.
		select {
		case err := <-answered:
			return err
		default:
			return nil
		}
	case <-p.done:
		return ErrEnded
	case <-time.After(interruptWait):
		return errors.New("claude didn't answer the interrupt")
	}
}

func (p *process) Turn() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.open == nil {
		return 0
	}
	return p.open.number
}

func (p *process) Process() (int, int64) { return p.command.pid, p.started }

func (p *process) Events() <-chan Event { return p.events.out }

func (p *process) End(ctx context.Context) error { return p.end(ctx, closing) }

func (p *process) EndNow(ctx context.Context) error { return p.end(ctx, terminating) }

// EndAll calls EndNow on every child at once, for a quit, so all of them are
// gone soon after Grace.
func EndAll(ctx context.Context, children ...Child) error {
	errs := make([]error, len(children))
	var wg sync.WaitGroup
	for i, c := range children {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = c.EndNow(ctx)
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}

// end takes the ladder to at least from, and waits for the process to be gone.
func (p *process) end(ctx context.Context, from rung) error {
	p.ask(demand{to: from, caller: true})
	select {
	case <-p.done:
		return p.left
	case <-ctx.Done():
	}
	p.ask(demand{to: killing, caller: true})
	select {
	case <-p.done:
		return p.left
	case <-time.After(killWait):
		return fmt.Errorf("process %d is still there after SIGKILL", p.command.pid)
	}
}

// ask has the ladder go to a step, unless it's there or past it.
func (p *process) ask(d demand) {
	select {
	case p.asks <- d:
	case <-p.done:
	}
}

// supervise runs the end ladder, from the first step anyone asks for or from
// the process's own exit, until the process and its group are gone. It alone
// signals the process.
func (p *process) supervise(reaped <-chan struct{}) {
	var (
		at     = running
		gone   bool // the process itself has been reaped
		after  <-chan time.Time
		poll   <-chan time.Time
		ticker *time.Ticker
	)
	climb := func(to rung) {
		if to <= at {
			return
		}
		at = to
		p.stop()
		if to >= terminating {
			_ = p.stdin.Close()
			p.signal(signals[to])
		}
		wait := Grace
		if to == killing {
			wait = killWait
		}
		after = time.After(wait)
	}
	for !gone || !p.groupGone() {
		select {
		case d := <-p.asks:
			if d.caller && !gone {
				p.mu.Lock()
				p.byUs = true
				p.mu.Unlock()
			}
			climb(d.to)
		case <-after:
			if at < killing {
				climb(at + 1)
				break
			}
			if gone {
				p.left = fmt.Errorf("process group %d is still there after SIGKILL", p.command.pid)
			}
			after = nil
		case <-reaped:
			gone, reaped = true, nil
			p.mu.Lock()
			p.exitedAt = time.Now()
			p.mu.Unlock()
			ticker = time.NewTicker(pollEvery)
			defer ticker.Stop()
			poll = ticker.C
			// What the process started and left behind. A signal sent as it
			// was reaped may have been held back, so the step's is sent again.
			switch {
			case p.groupGone():
			case at < terminating:
				climb(terminating)
			default:
				p.signal(signals[at])
				if after == nil {
					after = time.After(killWait)
				}
			}
		case <-poll:
		}
		if p.left != nil {
			break
		}
	}
	p.exited()
}

// stop takes no more messages and has the input closed behind what's queued,
// so the replies already given are read. It doesn't wait for that: a process
// that has stopped reading would hold it up, and the ladder's next step closes
// the input at once. A request still open is over, since a reply to it would
// be queued behind the close.
func (p *process) stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ending {
		return
	}
	p.ending = true
	close(p.stopping)
	for id, end := range p.requests {
		delete(p.requests, id)
		end(ErrExited)
	}
	p.lines.put(closeInput{})
}

// signal ignores the error: the group may have just gone, and groupGone is
// what decides whether it did. An id is reused only after the whole group is
// gone. What's left open is the instant between that check and the kill, and
// one case groupLeft can't tell: within DrainWait of the exit the group empties,
// the id goes to a process that leads a group of its own, and that one exits
// too and leaves others in it.
func (p *process) signal(sig syscall.Signal) {
	if !p.groupGone() {
		_ = syscall.Kill(-p.command.pid, sig)
	}
}

// groupGone reports whether nothing of the session's is left in its group.
func (p *process) groupGone() bool {
	// exec reaps the process up to DrainWait before Wait returns, so this
	// asks the process and not the ladder.
	return p.command.reaped() && !groupLeft(p.command.pid, syscall.Kill)
}

// groupLeft reports whether a session's group outlives its leader, pid, which
// has been reaped. The system gives no process an id that a group still has,
// so a process with this one means the group emptied and the id was given out
// again: the group it may lead now is someone else's.
func groupLeft(pid int, kill func(int, syscall.Signal) error) bool {
	return errors.Is(kill(pid, 0), syscall.ESRCH) && !errors.Is(kill(-pid, 0), syscall.ESRCH)
}

// exited reports the exit and lets everything that waits go.
func (p *process) exited() {
	p.stop()
	_ = p.stdin.Close()
	p.mu.Lock()
	ev := Event{
		Kind:    Exited,
		Status:  p.command.state().String(),
		Ended:   p.byUs,
		Unsent:  p.waiting,
		Dropped: p.dropped,
	}
	if t := p.open; t != nil {
		ev.Message = t.message
		// The input is closed, so a message that isn't begun by now never is.
		switch {
		case !t.wasSent():
		case !t.begun:
			ev.Unsent = append([]string{t.message}, p.waiting...)
		case !t.heard:
			ev.Unsure = t.message
		}
	}
	// A failure is the reason only of an exit that follows it. A process
	// that something killed, or that went on after it, ended for another. One
	// that exits by itself soon after the next message, with nothing said
	// yet, looks the same as one the failure ended, and is given its reason.
	ev.Reason = ev.Status
	if p.failure != "" && !p.byUs && p.command.state().Exited() && p.exitedAt.Sub(p.failedAt) < failureLasts {
		ev.Reason = p.failure
	}
	if p.unreadable {
		ev.Reason = ReasonUnreadable
	}
	p.events.put(ev)
	p.mu.Unlock()
	p.events.close()
	p.lines.close()
	close(p.done)
}

// line takes one line of the process's output, or nil for one that was too
// long, and whether it has requestMark in it. One that can't be read is
// dropped, unless it may hold a request: nobody could answer that, and the
// process would wait for good, so it ends the session.
func (p *process) line(b []byte, marked bool) {
	if b != nil && p.read(b) {
		return
	}
	p.mu.Lock()
	p.dropped++
	if marked && !p.ending {
		p.unreadable = true
	}
	p.mu.Unlock()
	if marked {
		p.ask(demand{to: closing})
	}
}

// turnEnded takes a result. One that isn't the open turn's ends nothing, so
// it can't be taken for the next message's.
func (p *process) turnEnded(r resultLine) {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.open
	ev := Event{Kind: TurnEnded, Outcome: Finished, Raised: p.raised, Dropped: p.dropped}
	switch {
	case r.interrupted(t != nil && t.interrupts > 0):
		ev.Outcome = Interrupted
	case r.IsError:
		ev.Outcome, ev.Reason = Failed, r.reason()
	}
	p.failure, p.failedAt = ev.Reason, time.Now()
	if t == nil || !r.answers(t.uuid) {
		return
	}
	ev.Turn = t.number
	p.open = nil
	maps.DeleteFunc(p.interrupts, func(_ string, i interrupt) bool { return i.turn == t })
	close(t.ended)
	p.events.put(ev)
	p.next(true)
}

// working notes that the process went on after its last failure, which then
// isn't what ends it, and that it has the message of the turn in flight, once
// that has begun to be written.
func (p *process) working() {
	p.mu.Lock()
	p.failure = ""
	if p.open != nil && p.open.begun {
		p.open.heard = true
	}
	p.mu.Unlock()
}

// asked hands a request to the Answerer and writes its reply. A request stays
// open when its turn ends: Claude Code takes back one it no longer needs, and
// work it left running in the background may still wait on this one.
func (p *process) asked(req Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.requests[req.ID]; ok || p.ending {
		return
	}
	ctx, end := context.WithCancelCause(context.Background())
	p.requests[req.ID] = end
	p.raised++
	if p.open != nil {
		req.Turn = p.open.number
	}
	p.events.put(Event{Kind: Requested, Request: &req, Dropped: p.dropped})
	go func() {
		a := p.answer(ctx, req)
		sent := p.reply(ctx, req, a)
		if a.Handed != nil {
			a.Handed(sent)
		}
	}()
}

// reply queues the answer to a request, and reports whether the request was
// still open. ctx is the request's: an id can be used again once its request
// is over, so the id alone doesn't say which request is open.
func (p *process) reply(ctx context.Context, req Request, a Answer) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if ctx.Err() != nil {
		return false
	}
	p.requests[req.ID](nil)
	delete(p.requests, req.ID)
	p.lines.put(answerLine(req, a))
	return true
}

// takenBack ends a request that Claude Code no longer needs answered.
func (p *process) takenBack(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if end, ok := p.requests[id]; ok {
		delete(p.requests, id)
		end(ErrWithdrawn)
	}
}

// interruptAnswered hands Claude Code's answer to the Interrupt that waits.
func (p *process) interruptAnswered(id string, taken bool, detail string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	i, ok := p.interrupts[id]
	if !ok {
		return
	}
	delete(p.interrupts, id)
	if taken {
		i.answered <- nil
		return
	}
	i.turn.interrupts--
	i.answered <- fmt.Errorf("claude refused the interrupt: %s", shorten(detail))
}
