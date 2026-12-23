// Package sessions is bunki's session manager: it keeps the state of each
// session bunki holds itself, and the log of what only bunki knows about it.
//
// niwa's hold says a session exists, the log says how it got where it is, and
// a restart joins the two (Open). The manager starts no program: it hands a
// launch to Processes, and asks niwa for everything else through
// hostlib.Library. Nothing uses it yet.
package sessions

import (
	"context"
	"time"

	"github.com/tsukumogami/bunki/core/internal/hostlib"
)

// Manager is what the API drives. Every method is safe to call from several
// goroutines at once.
//
// An act that isn't allowed is a *hostlib.Refusal, with niwa's reason or one
// of the Reason words below. Any other error means the act failed, or that
// niwa's lock couldn't be released after it. An act refused before it began
// changed nothing.
//
// Removing a session isn't here yet. It belongs here and not in a direct call
// to the library's Remove, which asks its caller to end the process only the
// manager holds.
type Manager interface {
	// Start makes and starts a session. When it fails after niwa registered
	// the session, it returns the session, stopped and resumable, along with
	// the error. Before that it returns a zero Session.
	Start(ctx context.Context, r StartRequest) (Session, error)

	// Message sends text to a running session. One sent in the middle of a
	// turn waits for the turn to end.
	Message(ctx context.Context, id hostlib.DispatchID, text string) error

	// Interrupt stops the turn in flight. The session keeps running.
	Interrupt(ctx context.Context, id hostlib.DispatchID) error

	// Stop ends a running session's process. The session can be resumed.
	Stop(ctx context.Context, id hostlib.DispatchID) error

	// Resume starts a stopped session's process again.
	Resume(ctx context.Context, id hostlib.DispatchID) error

	// End finishes a session for good, ending its process if it has one.
	End(ctx context.Context, id hostlib.DispatchID) error

	// Dismiss forgets a removed session and deletes its log.
	Dismiss(ctx context.Context, id hostlib.DispatchID) error

	// List returns every session, oldest first.
	List() []Session

	// Quit ends every process at once and refuses every later act. It
	// returns when they're gone or ctx ends.
	Quit(ctx context.Context) error
}

// StartRequest is what a person asks for.
type StartRequest struct {
	Workspace string // the workspace's root folder
	Message   string // the first message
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
	ID        hostlib.DispatchID
	SessionID hostlib.SessionID
	// Instance is the session's folder, or empty when niwa no longer has it.
	Instance string
	State    State
	// Working is whether a turn is in flight. A running session that isn't
	// working waits for the person.
	Working bool
	// Why says why a stopped session stopped.
	Why string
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
	WhyUnconfirmed = "a process niwa reports for this session couldn't be confirmed as its own"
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
	ReasonPrivateVariable hostlib.Reason = "private-variable"
	ReasonQuitting        hostlib.Reason = "quitting"
)

// Processes starts and ends the processes of sessions.
type Processes interface {
	// Start starts a session's process from launch, unchanged, and sends it
	// the first message when there is one. ctx bounds the start only. An
	// error means no process is left.
	Start(ctx context.Context, launch hostlib.Launch, id hostlib.SessionID) (Process, error)

	// EndOrphan ends a process an earlier bunki left behind, and returns
	// once it has exited. It signals nothing it can't confirm is the
	// session's own process, and returns an error instead.
	EndOrphan(ctx context.Context, p hostlib.LiveProcess, id hostlib.SessionID) error
}

// Process is one session's process. Its methods are safe to call from several
// goroutines at once, End and EndNow together included.
type Process interface {
	// Send gives it text. Text sent in the middle of a turn waits for the
	// turn to end; the manager keeps no queue of its own.
	Send(text string) error
	// Interrupt stops the turn in flight and leaves the process running.
	Interrupt() error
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
	// Why says why the process exited, as an exit status or a signal. It's
	// logged and shown, so it holds nothing the process printed.
	Why string
}

// EventKind is what happened.
type EventKind int

// The events the manager reads.
const (
	TurnStarted EventKind = iota + 1
	TurnEnded
	Exited
)
