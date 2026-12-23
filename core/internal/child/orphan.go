package child

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"syscall"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// Leftover is a process an earlier bunki-core started and didn't live to end.
type Leftover struct {
	PID int
	// Started is when the process started, in the form niwa records it:
	// microseconds since 1970 on macOS, clock ticks since boot on Linux. It
	// tells the process from a later one with the same id. Child's Process
	// gives it.
	Started int64
	// Program is the claude bunki-core would start.
	Program Program
	// Session is the session the process runs.
	Session niwarun.SessionID
}

// ErrNotConfirmed is returned by EndOrphan for a process that isn't, or can't
// be shown to be, the one described. It has been left alone since.
var ErrNotConfirmed = errors.New("the process could not be confirmed as the session's own")

// errNoProcess is readProc's answer for an id no process has.
var errNoProcess = errors.New("no such process")

// procInfo is what the system says of a process. What it won't say is empty.
type procInfo struct {
	uid     int
	started int64    // as in Leftover, and never 0 or less for a real process
	program string   // the path of the executable
	argv    []string // with the program's name first
	dead    bool     // it has exited and only its entry is left
}

// EndOrphan ends a leftover process, and returns nil only once it's gone,
// which it may be already: a process with the same id and another start time
// is a later one, so the one described has gone, and nothing is signalled. A
// start time that is missing, there or in l, shows neither. It sends SIGTERM, waits, and sends SIGKILL; when
// ctx ends first it sends SIGKILL at once.
//
// Before each signal it reads the process again and signals it only when it
// belongs to the current user, runs l.Program, names l.Session in its
// arguments and started at l.Started. A claude that was replaced on disk since,
// or one that runs as a script under another program, isn't confirmed: a
// process that should have been ended and wasn't is better than the wrong one
// ended. A process read as it exits can come back unconfirmed as well, so a
// caller may ask once more. Whatever it started that outlives it is left alone
// too, since nothing is left to confirm that by.
func EndOrphan(ctx context.Context, l Leftover) error {
	return endOrphan(ctx, l, readProc, syscall.Kill)
}

func endOrphan(ctx context.Context, l Leftover, read func(int) (procInfo, error), kill func(int, syscall.Signal) error) error {
	// 0 and below name groups, and 1 is never a session.
	if l.PID <= 1 {
		return fmt.Errorf("%w: %d is no session's process id", ErrNotConfirmed, l.PID)
	}
	if l.Started <= 0 {
		return fmt.Errorf("%w: its start time isn't known", ErrNotConfirmed)
	}
	for _, step := range []struct {
		sig  syscall.Signal
		wait time.Duration
	}{{syscall.SIGTERM, Grace}, {syscall.SIGKILL, killWait}} {
		info, err := read(l.PID)
		if l.gone(info, err) {
			return nil
		}
		if err == nil {
			err = l.confirm(info)
		}
		if err != nil {
			return fmt.Errorf("%w: %w", ErrNotConfirmed, err)
		}
		// A session leads its own process group, so what it started gets the
		// signal too.
		target := l.PID
		if pgid, err := syscall.Getpgid(l.PID); err == nil && pgid == l.PID {
			target = -l.PID
		}
		// A group that has ended and isn't reaped yet refuses the signal on
		// macOS, so a refusal counts only while the process is there.
		if err := kill(target, step.sig); err != nil && !errors.Is(err, syscall.ESRCH) && !l.waitGone(read, pollEvery, nil) {
			return fmt.Errorf("signal process %d: %w", l.PID, err)
		}
		hurry := ctx.Done()
		if step.sig == syscall.SIGKILL {
			hurry = nil
		}
		if l.waitGone(read, step.wait, hurry) {
			return nil
		}
	}
	return fmt.Errorf("process %d is still there after SIGKILL", l.PID)
}

// gone reports whether what readProc answered shows that the process has gone.
func (l Leftover) gone(info procInfo, err error) bool {
	if err != nil {
		return errors.Is(err, errNoProcess)
	}
	return info.dead || info.started > 0 && info.started != l.Started
}

// confirm reports the first thing about a process that isn't as described.
func (l Leftover) confirm(info procInfo) error {
	program, err := l.Program.find()
	if err == nil {
		program, err = fsread.Resolve(program)
	}
	switch {
	case err != nil:
		return err
	case info.uid != os.Getuid():
		return errors.New("it belongs to another user")
	case info.started != l.Started:
		return errors.New("its start time can't be read")
	case info.program == "" || !samePath(info.program, program):
		return errors.New("it runs another program")
	case l.Session.Arg() == "" || len(info.argv) == 0 || !slices.Equal(sessionsNamed(info.argv[1:]), []string{l.Session.Arg()}):
		return errors.New("its arguments don't name the session")
	}
	return nil
}

// samePath reports whether path leads to resolved, a path with no symlink.
func samePath(path, resolved string) bool {
	real, err := fsread.Resolve(path)
	return err == nil && real == resolved
}

// waitGone waits for the process to go, for at most limit or until hurry.
func (l Leftover) waitGone(read func(int) (procInfo, error), limit time.Duration, hurry <-chan struct{}) bool {
	deadline := time.After(limit)
	for {
		if l.gone(read(l.PID)) {
			return true
		}
		select {
		case <-deadline:
			return false
		case <-hurry:
			return false
		case <-time.After(pollEvery):
		}
	}
}
