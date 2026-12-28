// Package sessions is bunki's session manager: it keeps the state of each
// session bunki holds itself, and the log of what only bunki knows about it.
//
// niwa's hold says a session exists, the log says how it got where it is, and
// a restart joins the two (Open). The manager starts no program: it hands a
// launch to Processes, and asks niwa for everything else through
// hostlib.Library. The permission requests of its sessions are held by
// permreq.Hosted, which it keeps in step with its list. Nothing uses it yet.
package sessions

import (
	"context"
	"errors"
	"time"

	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
)

// Manager is what the API drives. Every method is safe to call from several
// goroutines at once.
//
// An act that isn't allowed is a *hostlib.Refusal, with niwa's reason or one
// of the Reason words below. It may be joined with another error, so find it
// with errors.As. Any other error means the act failed, or that niwa's lock
// couldn't be released after it. An act refused before it began changed
// nothing.
//
// Start and Resume last as long as ctx does, the wait for the hooks included:
// when it ends, the start fails. A caller whose own request can be cut short,
// as a page's can, passes one that outlives it. The first message, once it's
// being sent, is not cut short by ctx: only the process's end stops it.
//
// Three of the library's calls aren't used yet: Remove, Authority and
// ServeHolder. Removing a session belongs here and not in a direct call to
// Remove, which asks its caller to end the process only the manager holds.
type Manager interface {
	// Start makes and starts a session. The process is started, niwa confirms
	// its hooks, which can take 30 seconds, and then the first message is
	// sent. The session is listed, and can be stopped, from the moment it has
	// a process. When Start fails after niwa registered the session, it
	// returns the session along with the error: stopped and resumable, or still
	// running when its process couldn't be ended. Before that it returns a zero
	// Session.
	Start(ctx context.Context, r StartRequest) (Session, error)

	// Message sends text to a running session. One sent in the middle of a
	// turn waits for the turn to end. Until niwa has confirmed a new process's
	// hooks and the first message has gone, a message and an interrupt are
	// refused with ReasonStarting. That lasts when the start failed and its
	// process couldn't be ended: only a stop or an end is left. It returns once
	// the process has taken the text, and waits for a DeclineAndSend that's at
	// work.
	Message(ctx context.Context, id hostlib.SessionID, text string) error

	// DeclineAndSend is Message for a person who won't answer what the session
	// has open: it ends every open request as declined, stops the turn that
	// waited on them, and sends text, in that order. A request the turn raised
	// before it stopped is declined too, and one of text's own turn isn't. With
	// nothing open it stops nothing and is Message, so text can wait for a turn
	// to end.
	//
	// It sends text too when the turn can't be stopped, or hasn't ended after
	// turnWait: Sent.Behind says so. A request that turn raises later is open like
	// any other, and text waits behind it. It can take turnWait and the time
	// Process.Interrupt has, and a Message sent meanwhile waits for it.
	//
	// The turn it stops is the newest one that an ended request came in, by its
	// number. When that turn has ended by itself, a message sent earlier may have
	// started another: that one goes on, its requests stay open, and text comes
	// after it.
	//
	// An error that is ErrDeclinedNotSent says the requests were ended but text
	// couldn't be sent. After any other error no request was declined.
	DeclineAndSend(ctx context.Context, id hostlib.SessionID, text string) (Sent, error)

	// InterruptAndSend is DeclineAndSend, but it stops the turn in flight with
	// nothing open too. With no turn in flight it does what DeclineAndSend does.
	InterruptAndSend(ctx context.Context, id hostlib.SessionID, text string) (Sent, error)

	// Interrupt stops the turn in flight, once the permission requests the
	// session has open are refused. The session keeps running.
	Interrupt(ctx context.Context, id hostlib.SessionID) error

	// Stop ends a running session's process, one still starting included, once
	// its open permission requests are refused. The session can be resumed.
	Stop(ctx context.Context, id hostlib.SessionID) error

	// Resume starts a stopped session's process again.
	Resume(ctx context.Context, id hostlib.SessionID) error

	// End finishes a session for good, ending its process as Stop does if it
	// has one.
	End(ctx context.Context, id hostlib.SessionID) error

	// Dismiss forgets a removed session and deletes its log.
	Dismiss(ctx context.Context, id hostlib.SessionID) error

	// List returns every session, oldest first. It waits for each one, so for
	// something done to a session use ByDispatch: a session whose log can't be
	// written just now must hold up only itself.
	List() []Session

	// ByDispatch returns the session with niwa's id, which is its id in the task
	// list, and false when there's none.
	ByDispatch(id hostlib.DispatchID) (Session, bool)

	// Has reports whether session id is one of the manager's, whatever state it's
	// in, one included whose log can't be read or lost niwa's id for it. It waits
	// for no session.
	Has(id hostlib.SessionID) bool

	// Quit refuses every open permission request, ends every process at once
	// and refuses every later act. It returns when they're gone or ctx ends.
	Quit(ctx context.Context) error
}

// Sent is what came of a DeclineAndSend or an InterruptAndSend whose text went.
type Sent struct {
	// Declined is whether an open request was ended as declined. The session may
	// have taken it back, or exited, before it heard.
	Declined bool
	// Behind is whether a turn was in flight when the text went, so the text waits
	// for its end: the turn to stop, or one that a message sent earlier started.
	Behind bool
}

// ErrDeclinedNotSent is DeclineAndSend's when the open requests were ended and
// Process.Send then failed. It wraps that error. As after any error of Send's, the
// text may have arrived or not.
var ErrDeclinedNotSent = errors.New("the open requests were declined, but the message couldn't be sent")

// Unsent is what a session's process ended without getting, or may have.
type Unsent struct {
	ID         hostlib.SessionID
	DispatchID hostlib.DispatchID
	Workspace  string // Session.Workspace
	// Texts never reached it, oldest first.
	Texts []string
	// Unsure, when it isn't empty, is one older than Texts that it may have got
	// or not, so it mustn't be sent again unasked.
	Unsure string
}

// StartRequest is what a person asks for.
type StartRequest struct {
	// Workspace is the workspace's root folder, best written as the session list
	// writes it: until a listing has the session, the page's presence words count
	// only when they name it that way.
	Workspace string
	Message   string // the first message, never empty
	Name      string // optional
	Authority hostlib.AuthorityChoice
}

// State is where a session is.
type State string

const (
	// Running has a process.
	Running State = "running"
	// Stopped has none, and can be resumed.
	Stopped State = "stopped"
	// Finished was ended by a person. Only a removal is left.
	Finished State = "finished"
	// Removed is gone from niwa, and stays listed until it's dismissed.
	Removed State = "removed"
)

// Session is one session as it is now.
type Session struct {
	ID         hostlib.SessionID
	DispatchID hostlib.DispatchID // niwa's id for it
	// Workspace is its workspace's root as the start was given it, or the folder
	// its instance is in when the log that has that is lost.
	Workspace string
	// Instance is the session's folder, or empty when niwa no longer has it.
	Instance string
	State    State
	// Working is whether a turn is in flight or the process is still starting.
	// A running session that isn't working waits for the person.
	Working bool
	// Why says why a stopped session stopped.
	Why string
	// FirstMessageUnsure is whether the first message may not have arrived:
	// bunki or the send failed in the middle of it, or the log's line about it
	// may be damaged. bunki doesn't send it again, and the person's next message
	// settles it.
	FirstMessageUnsure bool
	// Registered is when the session was made, or zero when its log is lost.
	Registered time.Time
	// LastAct is when a person last acted on it.
	LastAct time.Time
	// Warnings are niwa's, from the last start.
	Warnings []string
}

// Why a session stopped, when bunki is the one to say. A process that exits
// by itself gives its own reason.
const (
	WhyAppEnded    = "app ended"
	WhyAppQuit     = "app quit"
	WhyStopped     = "stopped by you"
	WhyStartFailed = "couldn't start"
	WhyRemoved     = "removed"
	WhyNoLog       = "bunki has no log for this session"
	WhyUnreadable  = "bunki can't read this session's log"
	WhyDamaged     = "this session's log is damaged, so bunki can't tell where it stood"
	WhyUnconfirmed = "a process left running for this session couldn't be confirmed as its own"
	WhyUnknown     = "bunki quit while starting this session's process, which may still be running"
)

// The manager's own refusals, beside the ones hostlib lists.
const (
	ReasonUnknown         hostlib.Reason = "session-unknown"
	ReasonNotRunning      hostlib.Reason = "not-running"
	ReasonRunning         hostlib.Reason = "already-running"
	ReasonFinished        hostlib.Reason = "finished"
	ReasonRemoved         hostlib.Reason = "removed"
	ReasonNotRemoved      hostlib.Reason = "not-removed"
	ReasonProcessAlive    hostlib.Reason = "process-alive"
	ReasonStarting        hostlib.Reason = "still-starting"
	ReasonPrivateVariable hostlib.Reason = "private-variable"
	ReasonQuitting        hostlib.Reason = "quitting"
	ReasonNoMessage       hostlib.Reason = "no-message"
	ReasonLogUnreadable   hostlib.Reason = "log-unreadable"
)

// Processes starts and ends the processes of sessions.
type Processes interface {
	// Start starts a session's process from launch, unchanged, and sends it
	// nothing: every message, the first one included, is the manager's to
	// send. answer replies to its permission requests, as child.Start says. ctx
	// bounds the start only. An error means no process is left.
	Start(ctx context.Context, launch hostlib.Launch, id hostlib.SessionID, answer child.Answerer) (Process, error)

	// EndOrphan ends a process an earlier bunki left behind, and returns nil
	// once it's gone. It may have been gone already: no process has its id, or
	// one that started at another time does. It signals nothing it can't
	// confirm is the session's own process, and returns an error instead. Like
	// EndNow it gives up on its own, whatever ctx says: opening the manager
	// waits for it.
	EndOrphan(ctx context.Context, p hostlib.LiveProcess, id hostlib.SessionID) error
}

// Process is one session's process. Its methods are safe to call from several
// goroutines at once, End and EndNow together included.
type Process interface {
	// Live is its id, when it started and its program, which let a later bunki
	// end it.
	Live() hostlib.LiveProcess
	// Send gives it text. With no turn running it returns nil only once the
	// whole text is written to the process, since the first message, which is
	// always sent then, never goes again. Text sent in the middle of a turn is
	// queued, and is written when the turn has ended: Send returns nil once
	// it's queued and doesn't wait for the turn's end, since DeclineAndSend,
	// which would end that turn, can't start before Send returns. The manager
	// keeps no queue of its own. After an error the text may have arrived or
	// not. It returns an error at once when the process exits or is being
	// ended, however far it got: nothing else ends a send that is stuck.
	Send(text string) error
	// Interrupt stops the turn with this number (Event.Turn) and leaves the
	// process running. When that turn isn't in flight it stops nothing, and the
	// error is child.ErrNoTurn.
	Interrupt(turn int) error
	// Turn is child.Child's: the number of the turn in flight now, or 0.
	Turn() int
	// Events reports what happens to it. The last event is Exited, and then
	// the channel closes.
	Events() <-chan Event
	// End closes its input, then signals it, and returns nil only once it
	// has exited.
	End(ctx context.Context) error
	// EndNow is End without the wait after closing its input. Both give up
	// with an error, whatever ctx says, on a process that won't exit: the
	// manager waits for them, and a session whose hold is gone has ten seconds
	// to read removed.
	EndNow(ctx context.Context) error
}

// Event is one thing that happened to a process.
type Event struct {
	Kind EventKind
	// Turn is child.Event's, for a turn that started or ended.
	Turn int
	// Why says why the process exited, as an exit status or a signal. It's
	// logged and shown, so it holds nothing the process printed.
	Why string
	// Raised is child.Event's, for a turn that ended. What makes these events has
	// to pass it on: without it DeclineAndSend can leave a request open that the
	// turn raised right before its end.
	Raised int
	// Unsent and Unsure are child.Event's, for an exit: the texts Send took that
	// the process never got, oldest first, and one it may not have got.
	Unsent []string
	Unsure string
}

// EventKind is what happened.
type EventKind int

// The events the manager reads.
const (
	TurnStarted EventKind = iota + 1
	TurnEnded
	Exited
)
