// Package niwarun is the only package in bunki-core that starts niwa, and
// niwa is the only program it starts; core/internal/kotorun starts koto, the
// one other program bunki-core runs. niwa is looked up only on the
// absolute directories of the search path the appenv seam resolved, never
// relative to bunki-core's working directory. Each command bunki-core may run
// is one typed function with a fixed argument shape, built from constants and
// validated values only (core/tools/readonlycheck checks this), and each run
// gets a fixed set of environment variables, a time limit and its own process
// group.
package niwarun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/spelling"
)

// KillWait is how long a run waits for niwa's process group to end after
// it's killed, how long it reads on once niwa has ended by itself with an
// output still open (a streaming run reads on for leftoverWait more), and how
// long a streaming run waits for the pipe its group holds once niwa, sent
// SIGKILL, has been waited for; RunGrace, ShutdownLimit and MakeShutdownLimit
// in core/internal/api/runs.go and STOP_TIMEOUT_MS and MAKE_STOP_TIMEOUT_MS in
// desktop/src/main/core.ts count on it.
const KillWait = 500 * time.Millisecond

// Time limits, per command. bunki-core runs the version probe, and the
// workspace listing when held messages are left over, before it prints its
// address, so the desktop app's START_TIMEOUT_MS in desktop/src/main/core.ts
// has to be longer than ProbeTimeout plus WorkspacesTimeout; change it with
// them.
const (
	SessionsTimeout   = 10 * time.Second
	WorkspacesTimeout = 10 * time.Second
	ProbeTimeout      = 10 * time.Second
	RetaskTimeout     = 2 * time.Minute
	DispatchTimeout   = 10 * time.Minute
	LineageTimeout    = 10 * time.Second
)

// MaxOutput is the most niwa standard output the core keeps. A run that
// prints more fails with ErrOutputTooLarge.
const MaxOutput = 32 << 20

// ErrOutputTooLarge is returned when niwa prints more than MaxOutput bytes.
var ErrOutputTooLarge = errors.New("niwa printed more than 32 MB")

// ErrNotFound is returned when no directory of the search path holds niwa.
var ErrNotFound = errors.New(`"niwa" not found in any absolute directory of PATH`)

// The argument words of the commands below.
const (
	subSessions  = "sessions"
	subRetask    = "retask"
	subWorkspace = "workspace"
	subList      = "list"
	subDispatch  = "dispatch"
	subLineage   = "lineage"
	flagJSON     = "--json"
	endOfOptions = "--"
)

// Result is what one niwa run printed and how it exited. CutShort says that
// niwa exited 0 by itself and bunki stopped waiting for the rest of its
// output KillWait later, so Stdout and the warnings may lack their end. They
// may also lack it after another exit code, which is never marked.
type Result struct {
	Stdout   []byte
	ExitCode int
	CutShort bool
}

// Runner runs niwa from its search path.
type Runner struct {
	// SearchPath holds the absolute directories niwa is looked up in, in
	// order. It's also the PATH niwa runs with.
	SearchPath []string

	// PluginDir is the absolute path of the plugin directory bunki-core
	// wrote, which every task it starts carries so its permission requests
	// reach bunki. Empty when the plugin couldn't be written; tasks are then
	// started without it.
	PluginDir string

	// Folders settles the spelling of the workspaces niwa lists. Every part of
	// bunki-core that names a workspace shares it.
	Folders *spelling.Settler
}

// invocation is one niwa run. args is always a []string literal of
// constants and validated values; readonlycheck holds this package to that.
type invocation struct {
	args    []string
	dir     string
	stdin   []byte
	timeout time.Duration
	max     int
	// warnings takes what niwa prints on standard error. With nil, run gives
	// niwa the null device instead of a pipe, so nothing niwa leaves running
	// can keep bunki waiting for the end of it.
	warnings *warningLines
	// keepCutShort asks for the Result of a run that was cut short. Without
	// it such a run is an error, and what it printed is dropped. A command
	// that sets it passes the answer it read through Result.ifWhole.
	keepCutShort bool
	// grace is, for a streaming run, the longest time between the SIGTERM
	// sent to niwa's process group when ctx ends and the SIGKILL that
	// follows, which goes sooner when niwa's output ends.
	grace time.Duration
}

// Sessions runs `niwa sessions --json`. A run that starts and exits, with any
// exit code, returns its output and exit code and a nil error; the caller
// decides what the output means. An error means niwa couldn't be found or
// started, was killed at the time limit, printed too much, or was cut short.
func (r Runner) Sessions(ctx context.Context) (Result, error) {
	return r.run(ctx, invocation{
		args:    []string{subSessions, flagJSON},
		timeout: SessionsTimeout,
		max:     MaxOutput,
	})
}

// run starts niwa as inv says and waits for it.
func (r Runner) run(ctx context.Context, inv invocation) (Result, error) {
	path, err := r.find()
	if err != nil {
		return Result{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, inv.timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "niwa", inv.args...)
	// exec looked "niwa" up on bunki-core's own PATH; that answer is
	// discarded for the one found on the search path.
	cmd.Path = path
	cmd.Err = nil
	cmd.Dir = inv.dir
	cmd.Env = Env(syscall.Environ(), r.SearchPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		// Kill the whole group, so a child niwa started can't outlive it.
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = KillWait
	out := &cappedBuffer{max: inv.max}
	cmd.Stdout = out
	// Left unset without a reader: any writer, io.Discard too, would get a
	// pipe that exec waits for. A nil *warningLines set here isn't unset.
	if inv.warnings != nil {
		cmd.Stderr = inv.warnings
	}
	if inv.stdin != nil {
		cmd.Stdin = bytes.NewReader(inv.stdin)
	}

	err = cmd.Run()
	if ctx.Err() != nil {
		return Result{}, fmt.Errorf("niwa didn't finish within %s", inv.timeout)
	}
	if out.over {
		return Result{}, ErrOutputTooLarge
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return Result{Stdout: out.buf, ExitCode: exitErr.ExitCode()}, nil
	}
	// exec reports ErrWaitDelay only for a niwa that exited 0, and only once
	// its own reads have ended, so nothing writes to out or the warnings now.
	if inv.keepCutShort && errors.Is(err, exec.ErrWaitDelay) {
		return Result{Stdout: out.buf, CutShort: true}, nil
	}
	if err != nil {
		return Result{}, err
	}
	return Result{Stdout: out.buf}, nil
}

// ifWhole is a, the answer read from res, unless the run was cut short: then
// only success counts, and any other answer is unreadable. An answer reads as
// success only when its whole document is there, so the document lacks
// nothing. Called unreadable, it would hide that the thing was done, and invite
// the person to start or send the same thing twice.
func (res Result) ifWhole(a Answer, success Outcome) Answer {
	if res.CutShort && a.Outcome != success {
		return Answer{Outcome: Unreadable}
	}
	return a
}

// find returns the first executable regular file named niwa in an absolute
// directory of the search path. Relative entries are skipped even if the
// search path wasn't cleaned, so nothing resolves against the working
// directory.
func (r Runner) find() (string, error) {
	for _, dir := range r.SearchPath {
		if !filepath.IsAbs(dir) {
			continue
		}
		path := filepath.Join(dir, "niwa")
		info, err := fsread.Stat(path)
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return path, nil
		}
	}
	return "", ErrNotFound
}

// Env keeps only the variables niwa needs from environ: HOME, USER, LOGNAME,
// TMPDIR, LANG, the LC_* and XDG_* variables and CLAUDE_CONFIG_DIR, so the
// tasks niwa wakes use the person's harness home. PATH is replaced by the
// search path. The desktop app checks the sign-in with the same names
// (sessionEnv in desktop/src/main/setup.ts): change the two together.
func Env(environ []string, searchPath []string) []string {
	kept := []string{"PATH=" + strings.Join(searchPath, string(filepath.ListSeparator))}
	for _, kv := range environ {
		name, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		switch {
		case name == "HOME", name == "USER", name == "LOGNAME", name == "TMPDIR",
			name == "LANG", name == "CLAUDE_CONFIG_DIR",
			strings.HasPrefix(name, "LC_"), strings.HasPrefix(name, "XDG_"):
			kept = append(kept, kv)
		}
	}
	return kept
}

// cappedBuffer keeps at most max bytes and notes whether more arrived. It
// keeps accepting writes past the cap, so niwa never blocks on a full pipe.
type cappedBuffer struct {
	buf  []byte
	max  int
	over bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if room := b.max - len(b.buf); room > 0 {
		if len(p) > room {
			b.buf = append(b.buf, p[:room]...)
			b.over = true
		} else {
			b.buf = append(b.buf, p...)
		}
	} else if len(p) > 0 {
		b.over = true
	}
	return len(p), nil
}
