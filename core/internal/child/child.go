// Package child holds a Claude Code process for one session: it starts it,
// passes it a person's messages, interrupts it and ends it. It is the only
// package that starts claude, and End, EndNow, EndAll and EndOrphan are the
// only ways bunki-core ends one.
//
// It keeps nothing on disk, and it never keeps or passes on what a process
// writes to standard error. Texts in an Event come from Claude Code as they
// are; the caller escapes them before a page shows them.
package child

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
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
	// Send passes on a person's message. While a turn runs it waits its turn,
	// in order.
	Send(msg string) error
	// Interrupt stops the turn in flight and leaves the process running. It
	// returns once Claude Code has taken the interrupt; the turn's end comes
	// as an event. Messages waiting behind the turn are sent after it.
	Interrupt() error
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

	// Status is how the process ended, as "exit status 1" or "signal: killed".
	Status string
	// Ended is whether the process exited because bunki ended it.
	Ended bool
	// Unsent are the messages still waiting when the process exited.
	Unsent []string

	// Dropped is how many lines have been dropped so far, each too long or
	// not parseable.
	Dropped int
}

// Request is a permission request, or a question for the person.
type Request struct {
	ID       string
	Tool     string
	Question bool
	Input    json.RawMessage // the tool's input
}

// Answer is the reply to a Request.
type Answer struct {
	Allow bool
	// Message tells the agent why it was denied.
	Message string
	// Input replaces the tool's input when it's allowed; nil keeps it.
	Input json.RawMessage
}

// Answerer replies to a session's requests. Each call runs on its own; ctx
// ends when the request no longer needs an answer.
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
	ErrNoTurn = errors.New("no turn is running")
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
	uuid       string
	message    string
	interrupts int // sent and not refused; guarded by process.mu
	ended      chan struct{}
}

// interrupt is one that Claude Code hasn't answered.
type interrupt struct {
	turn     *turn
	answered chan error
}

// process is a Child.
type process struct {
	cmd     *exec.Cmd
	started int64 // in the form of Leftover's, or 0
	stdin   io.WriteCloser
	lines   *mailbox[any]   // to write to the process
	events  *mailbox[Event] // to hand to the caller
	answer  Answerer
	ctx     context.Context // ends with the process
	cancel  context.CancelFunc

	asks chan demand   // steps someone wants the ladder to be at
	done chan struct{} // closed once the process and its group are gone
	left error         // set before done closes, when some of it isn't

	mu         sync.Mutex
	ending     bool // no more messages are taken
	byUs       bool // End or EndNow was called before it exited
	open       *turn
	waiting    []string
	requests   map[string]context.CancelFunc
	interrupts map[string]interrupt
	failure    string    // the reason of the last result, when that was an error
	failedAt   time.Time // when it came
	exitedAt   time.Time // when the process was reaped
	dropped    int
}

// invocation is the one command this package runs.
type invocation struct {
	args []string
	dir  string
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
	args, err := NewArgs(l.Args, id)
	if err != nil {
		return nil, fmt.Errorf("start the session: %w", err)
	}
	p, err := start(l, args, answer)
	if err != nil {
		return nil, fmt.Errorf("start the session: %w", err)
	}
	return p, nil
}

func start(l Launch, args Args, answer Answerer) (*process, error) {
	inv := invocation{
		args: append([]string{flagPrint, flagInputFormat, formatStream, flagOutputFormat, formatStream, flagVerbose, flagPromptTool, promptToolStream}, args.Args()...),
		dir:  l.Folder,
	}
	path, err := l.Program.find()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command("claude", inv.args...)
	// exec looked "claude" up on bunki-core's own PATH; that answer is
	// discarded for the launch's.
	cmd.Path = path
	cmd.Err = nil
	cmd.Dir = inv.dir
	cmd.Env = l.Env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Standard error stays unset, which discards it.

	p := &process{
		cmd:        cmd,
		lines:      newMailbox[any](),
		events:     newMailbox[Event](),
		answer:     answer,
		asks:       make(chan demand),
		done:       make(chan struct{}),
		requests:   map[string]context.CancelFunc{},
		interrupts: map[string]interrupt{},
	}
	// exec copies the output to a writer itself and Wait returns after the
	// last of it, or DrainWait after the exit.
	out := &splitter{max: maxLine, line: p.line}
	cmd.Stdout = out
	cmd.WaitDelay = DrainWait
	if p.stdin, err = cmd.StdinPipe(); err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	// Before anything waits for the process, so its id can't be another's yet.
	if info, err := readProc(cmd.Process.Pid); err == nil {
		p.started = info.started
	}
	p.ctx, p.cancel = context.WithCancel(context.Background())

	for _, line := range openingLines() {
		p.lines.put(line)
	}
	go p.lines.run()
	go p.events.run()
	go p.write()
	reaped := make(chan struct{})
	go func() {
		_ = cmd.Wait() // how it ended is read from cmd.ProcessState
		out.flush()
		close(reaped)
	}()
	go p.supervise(reaped)
	return p, nil
}

// write writes the lines to the process, one at a time. A process that has
// stopped reading holds up only this.
func (p *process) write() {
	for line := range p.lines.out {
		b, err := json.Marshal(line)
		if err == nil {
			_, err = p.stdin.Write(append(b, '\n'))
		}
		if err != nil {
			// A session that can't be spoken to is no use to anyone.
			p.ask(demand{to: closing})
		}
	}
}

func (p *process) Send(msg string) error {
	if msg == "" {
		return errors.New("the message is empty")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ending {
		return ErrEnded
	}
	p.waiting = append(p.waiting, msg)
	p.next()
	return nil
}

// next starts the next waiting message's turn when none is running. The caller
// holds mu.
func (p *process) next() {
	if p.ending || p.open != nil || len(p.waiting) == 0 {
		return
	}
	msg := p.waiting[0]
	p.waiting = p.waiting[1:]
	p.open = &turn{uuid: newUUID(), message: msg, ended: make(chan struct{})}
	p.lines.put(userLine(p.open.uuid, msg))
	p.events.put(Event{Kind: TurnStarted, Message: msg, Dropped: p.dropped})
}

func (p *process) Interrupt() error {
	p.mu.Lock()
	if p.ending {
		p.mu.Unlock()
		return ErrEnded
	}
	t := p.open
	if t == nil {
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

func (p *process) Process() (int, int64) { return p.cmd.Process.Pid, p.started }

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
		return fmt.Errorf("process %d is still there after SIGKILL", p.cmd.Process.Pid)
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
				p.left = fmt.Errorf("process group %d is still there after SIGKILL", p.cmd.Process.Pid)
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

// stop takes no more messages and closes the process's input.
func (p *process) stop() {
	p.mu.Lock()
	p.ending = true
	p.mu.Unlock()
	_ = p.stdin.Close()
}

// signal ignores the error: the group may have just gone, and groupGone is
// what decides whether it did.
func (p *process) signal(sig syscall.Signal) {
	if !p.groupGone() {
		_ = syscall.Kill(-p.cmd.Process.Pid, sig)
	}
}

// groupGone reports whether nothing of the session's is left in its group.
func (p *process) groupGone() bool {
	// exec reaps the process up to DrainWait before Wait returns, so this
	// asks the process and not the ladder.
	reaped := errors.Is(p.cmd.Process.Signal(syscall.Signal(0)), os.ErrProcessDone)
	return reaped && !groupLeft(p.cmd.Process.Pid, syscall.Kill)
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
	p.cancel()
	p.stop()
	p.mu.Lock()
	ev := Event{
		Kind:    Exited,
		Status:  p.cmd.ProcessState.String(),
		Ended:   p.byUs,
		Unsent:  p.waiting,
		Dropped: p.dropped,
	}
	if p.open != nil {
		ev.Message = p.open.message
	}
	// A failure is the reason only of an exit that follows it. A process
	// that something killed, or that went on after it, ended for another.
	ev.Reason = ev.Status
	if p.failure != "" && !p.byUs && p.cmd.ProcessState.Exited() && p.exitedAt.Sub(p.failedAt) < failureLasts {
		ev.Reason = p.failure
	}
	p.events.put(ev)
	p.mu.Unlock()
	p.events.close()
	p.lines.close()
	close(p.done)
}

// line takes one line of the process's output, or nil for one that was too
// long.
func (p *process) line(b []byte) {
	if b == nil || !p.read(b) {
		p.mu.Lock()
		p.dropped++
		p.mu.Unlock()
	}
}

// turnEnded takes a result. One that isn't the open turn's ends nothing, so
// it can't be taken for the next message's.
func (p *process) turnEnded(r resultLine) {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.open
	ev := Event{Kind: TurnEnded, Outcome: Finished, Dropped: p.dropped}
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
	p.open = nil
	maps.DeleteFunc(p.interrupts, func(_ string, i interrupt) bool { return i.turn == t })
	close(t.ended)
	p.events.put(ev)
	p.next()
}

// working notes that the process went on after its last failure, which then
// isn't what ends it.
func (p *process) working() {
	p.mu.Lock()
	p.failure = ""
	p.mu.Unlock()
}

// asked hands a request to the Answerer and writes its reply. A request stays
// open when its turn ends: Claude Code takes back one it no longer needs, and
// work it left running in the background may still wait on this one.
func (p *process) asked(req Request) {
	ctx, cancel := context.WithCancel(p.ctx)
	p.mu.Lock()
	if _, ok := p.requests[req.ID]; ok {
		p.mu.Unlock()
		cancel()
		return
	}
	p.requests[req.ID] = cancel
	p.events.put(Event{Kind: Requested, Request: &req, Dropped: p.dropped})
	p.mu.Unlock()
	go func() {
		a := p.answer(ctx, req)
		if p.takenBack(req.ID) {
			p.lines.put(answerLine(req, a))
		}
	}()
}

// takenBack forgets a request, and reports whether it was still open.
func (p *process) takenBack(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	cancel, ok := p.requests[id]
	if ok {
		delete(p.requests, id)
		cancel()
	}
	return ok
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
	i.answered <- fmt.Errorf("claude refused the interrupt: %s", detail)
}
