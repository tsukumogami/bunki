// Package hostlib is what bunki needs from niwa's Go library to hold a
// session itself, written in bunki's own terms.
//
// Library is an interface only: niwa doesn't offer these calls yet, so there
// is no implementation of it here, and hostlibtest holds an in-memory one for
// tests. When the library lands, its mapping goes in this package.
//
// Three things aren't settled in the library: the order of Register and
// ComposeLaunch, which of them returns the dispatch id, and whether bunki
// reports a started process to niwa, which no call here does yet. The session
// manager keeps the first two in one function, register, and starts every
// process in another, startProcess, so that a change to any stays there.
//
// niwa stays the only writer of its own records. Every hold, launch record
// and removal below is niwa's to write; bunki asks.
package hostlib

import (
	"context"
	"fmt"
	"regexp"
	"time"
)

// DispatchID is niwa's id for a session.
type DispatchID string

// uuid is a lowercase version-4 UUID, the only form Claude Code takes.
var uuid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// SessionID is Claude Code's id for a session. bunki picks a new one for every
// session it starts, and every resume uses the same one. It names the
// session's log file, so check it with Valid before using it in a path.
type SessionID string

// Valid reports whether id is a lowercase version-4 UUID.
func (id SessionID) Valid() bool { return uuid.MatchString(string(id)) }

// Hidden is a list that can hold secrets, an environment or a program's
// arguments. Printing it, or a struct holding it, with any fmt verb shows only
// how long it is.
type Hidden []string

// Format implements fmt.Formatter, which every verb goes through.
func (h Hidden) Format(w fmt.State, _ rune) {
	_, _ = fmt.Fprintf(w, "[%d hidden]", len(h))
}

// Library is what the session manager asks of niwa.
//
// An answer of no is a *Refusal. Any other error means the library couldn't
// answer. No method waits for another program to let go of something.
type Library interface {
	// Lock takes the instance's lock, the one niwa's commands take before
	// they resume or remove. It never waits: a lock that's held is a refusal
	// with ReasonLockHeld naming its holder, and so is a second take from
	// this process. holder is the name others are told, 1 to 64 printable
	// ASCII characters that don't start with "niwa". The caller releases it.
	Lock(ctx context.Context, instance, holder string) (Lock, error)

	// Authority reads the grant niwa records for a session.
	Authority(ctx context.Context, instance string, id SessionID) (Authority, error)

	// Admission reads whether a person has admitted this program. It
	// prepares nothing and admits nothing.
	Admission(ctx context.Context) (Admission, error)

	// Prepare makes an instance for a launch and starts nothing. An instance
	// that is never registered is niwa's to remove, so a caller that stops
	// here cleans nothing up.
	Prepare(ctx context.Context, o PrepareOptions) (Prepared, error)

	// Register writes the hold and the launch records, before any process
	// exists. From here on niwa keeps the instance until it's removed. An
	// error means there is no hold: the caller learns of no session.
	Register(ctx context.Context, p Prepared, r Registration) (Registered, error)

	// ComposeLaunch returns a registered session's first start.
	ComposeLaunch(ctx context.Context, r Registered) (Launch, error)

	// ComposeResume returns every later start, one after a restart included.
	// A resume that says NotStarted is refused with ReasonSessionStarted when
	// the session has a conversation, which a process that was sent nothing can
	// leave behind too: it doesn't mean the first message arrived. One that
	// doesn't say it is to work with no conversation too, since a process can
	// take its first message and die before it leaves one. It doesn't
	// look for a live process: that no other process runs the session is the
	// caller's to make sure of.
	ComposeResume(ctx context.Context, r Resume) (Launch, error)

	// ConfirmHooks returns once niwa's own start hook has run in the process
	// started from l. The caller asks after every start, before it sends the
	// process anything. It can take 30 seconds, and ends when ctx does. A
	// process whose hook didn't run is refused with ReasonHooksNotConfirmed,
	// and is the caller's to end.
	ConfirmHooks(ctx context.Context, l Launch) error

	// OwnHolds lists the holds registered under copyID, each with any
	// process of the session that is still alive, one whose start hook hasn't
	// run included: a caller that crashed right after starting it may not know
	// it. It answers or fails within a few seconds, whatever ctx says, since
	// the caller asks on a timer. The list is whole, or it's
	// an error: a caller takes a hold that isn't listed as removed, and ends
	// that session's process. A library that can't list them at all refuses
	// with ReasonHoldsNotListed.
	OwnHolds(ctx context.Context, copyID string) ([]Hold, error)

	// Remove asks niwa to judge and remove a session. niwa calls end when it
	// needs the session's process gone; end returns once it is. Only an
	// Answer of Removed means the session was removed.
	Remove(ctx context.Context, r Removal, end func(context.Context) error) (RemovalResult, error)

	// ServeHolder answers niwa's questions about held sessions with h until
	// ctx ends.
	ServeHolder(ctx context.Context, h Holder) error
}

// Lock is a lock that was taken.
type Lock interface {
	Release() error
}

// Reason is the one word a refusal carries. The words stand for what niwa
// refuses; the library will choose its own names, and its mapping turns them
// into these.
type Reason string

// The refusals known so far. A caller passes on one it doesn't know.
const (
	ReasonLockHeld             Reason = "lock-held"
	ReasonLowDisk              Reason = "low-disk"
	ReasonNoConfiguration      Reason = "no-niwa-configuration"
	ReasonNotAdmitted          Reason = "not-admitted"
	ReasonAuthorityUnsupported Reason = "authority-not-supported"
	ReasonSessionStarted       Reason = "session-started"
	ReasonHoldsNotListed       Reason = "holds-not-listed"
	ReasonHooksNotConfirmed    Reason = "hooks-not-confirmed"
)

// Refusal is an answer of no.
type Refusal struct {
	Reason Reason
	// Detail says more in a sentence, when there is more to say.
	Detail string
	// LockHolder names who holds the lock, with ReasonLockHeld.
	LockHolder string
}

func (r *Refusal) Error() string {
	s := string(r.Reason)
	if r.LockHolder != "" {
		s += " by " + r.LockHolder
	}
	if r.Detail != "" {
		s += ": " + r.Detail
	}
	return s
}

// AuthorityChoice is what a person may choose for a new session. The zero
// value takes the workspace's defaults, and is all the library accepts today:
// anything else is refused with ReasonAuthorityUnsupported.
type AuthorityChoice struct {
	Grants []string
	Reason string
	Level  string
	PassOn bool
}

// Default reports whether nothing was chosen.
func (c AuthorityChoice) Default() bool {
	return len(c.Grants) == 0 && c.Reason == "" && c.Level == "" && !c.PassOn
}

// Authority is the grant niwa records for a session.
type Authority struct {
	Level  string
	Grants []string
	// PendingNotice is set when niwa has a change to tell the session about.
	PendingNotice string
}

// Admission is whether a person has admitted this program.
type Admission struct {
	Admitted bool
	// Act is what the person does to admit it, in niwa's words. bunki shows
	// it and never does it.
	Act string
}

// PrepareOptions is what an instance is made for.
type PrepareOptions struct {
	// Workspace is the workspace's root folder.
	Workspace string
	// Message is the session's first message.
	Message string
	// Name is the session's name, or empty for niwa's choice.
	Name string
	// NiwaPath is the absolute path of the niwa bunki runs.
	NiwaPath string
	// Env is this process's own environment. The library takes one with
	// variables removed, and none added or changed.
	Env Hidden
	// Shell is the person's login shell, an absolute path.
	Shell     string
	Authority AuthorityChoice
}

// Prepared is an instance made for a launch and not yet registered.
type Prepared struct {
	Instance string // the instance's folder, an absolute path
	Name     string
	Warnings []string
}

// Registration says whose session it is.
type Registration struct {
	SessionID SessionID
	// Program is the holding program's name, as niwa shows it.
	Program string
	// CopyID tells one installation of the program from another. It stays
	// the same across restarts.
	CopyID string
}

// Registered is a session niwa holds for this program.
type Registered struct {
	Prepared
	SessionID  SessionID
	DispatchID DispatchID
}

// Resume is what a later start is composed from.
type Resume struct {
	Instance  string
	SessionID SessionID
	Env       Hidden
	Shell     string
	// NotStarted says the session was registered and has no conversation to
	// continue.
	NotStarted bool
	// Message is the first message, which niwa keeps nowhere. It's required
	// with NotStarted, and an error without it.
	Message string
}

// Launch is everything a start needs. niwa composed it, and the process gets
// it unchanged: the settings, permission mode and model are in Args, and the
// attribute naming the holding program is already in Env. It's good for one
// start: compose another for the next.
type Launch struct {
	StartID string // names this one start, new at every compose
	Dir     string // the folder the process runs in
	Program string // an absolute path
	Args    Hidden // every argument, the program's name left out
	Env     Hidden // the whole environment
	// FirstMessage is for the caller to send as it is, once ConfirmHooks has
	// answered. It's empty when there is a conversation to continue.
	FirstMessage string
	PluginDirs   []string
	DispatchID   DispatchID
	Warnings     []string
}

// Hold is one of this copy's holds.
type Hold struct {
	DispatchID DispatchID
	SessionID  SessionID
	Instance   string
	// Live is the session's process, when one is alive.
	Live *LiveProcess
}

// LiveProcess is a process niwa reports for a session.
type LiveProcess struct {
	PID int
	// Started is when it started, as the system counts it: microseconds since
	// 1970 on macOS, clock ticks since boot on Linux. It only tells the
	// process from a later one with the same id. Zero means nobody knows.
	Started int64
	// Program is the absolute path of the program it was started as, or empty
	// when nobody knows.
	Program string
}

// Removal names a session to remove.
type Removal struct {
	Instance  string
	SessionID SessionID
	Force     bool
}

// RemovalAnswer is how a removal came out.
type RemovalAnswer string

// Removed is the one answer that means the session was removed. Any other,
// an empty one included, means it may still be there.
const Removed RemovalAnswer = "removed"

// RemovalResult is niwa's answer to a removal.
type RemovalResult struct {
	Answer RemovalAnswer
	// Reasons is what niwa found. An empty list doesn't mean a removal is
	// safe.
	Reasons []RemovalReason
}

// RemovalReason is one of niwa's findings.
type RemovalReason struct {
	Check    string // what niwa looked at
	Answer   string // what it found
	Evidence string
	// ForceOverrides says whether a forced removal goes ahead in spite of
	// it, or is nil when niwa doesn't say.
	ForceOverrides *bool
}

// Holder answers niwa's questions about the sessions this program holds. The
// answers are this program's reports, not proof.
type Holder interface {
	Held(ctx context.Context, id DispatchID) (HeldStatus, error)
}

// HeldStatus is what a holder knows of a session.
type HeldStatus struct {
	Running bool
	// Ended says why the last turn or process ended.
	Ended string
	// LimitResets is when a usage limit ends, or zero.
	LimitResets time.Time
	// LastAct is when a person last acted on the session.
	LastAct time.Time
}
