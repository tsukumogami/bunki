// Package niwarun is the only package in bunki-core that starts a process,
// and the only program it starts is niwa, found through PATH, with a fixed
// argument list, a fixed set of environment variables, a time limit and its
// own process group.
package niwarun

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Timeout is how long one niwa run may take before it's killed.
const Timeout = 10 * time.Second

// MaxOutput is the most niwa standard output the core keeps. A run that
// prints more fails with ErrOutputTooLarge.
const MaxOutput = 32 << 20

// ErrOutputTooLarge is returned when niwa prints more than MaxOutput bytes.
var ErrOutputTooLarge = errors.New("niwa printed more than 32 MB")

// Result is what one niwa run printed and how it exited.
type Result struct {
	Stdout   []byte
	ExitCode int
}

// Sessions runs `niwa sessions --json`. A run that starts and exits, with any
// exit code, returns its output and exit code and a nil error; the caller
// decides what the output means. An error means niwa couldn't be started,
// was killed at the time limit, or printed too much.
func Sessions(ctx context.Context) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "niwa", "sessions", "--json")
	cmd.Env = Env(os.Environ())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		// Kill the whole group, so a child niwa started can't outlive it.
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = time.Second
	out := &cappedBuffer{max: MaxOutput}
	cmd.Stdout = out
	cmd.Stderr = io.Discard

	err := cmd.Run()
	if ctx.Err() != nil {
		return Result{}, fmt.Errorf("niwa didn't finish within %s", Timeout)
	}
	if out.over {
		return Result{}, ErrOutputTooLarge
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return Result{Stdout: out.buf, ExitCode: exitErr.ExitCode()}, nil
	}
	if err != nil {
		return Result{}, err
	}
	return Result{Stdout: out.buf}, nil
}

// Env keeps only the variables niwa needs from environ: PATH, HOME, LANG,
// the LC_* variables, XDG_CONFIG_HOME, XDG_STATE_HOME and XDG_DATA_HOME.
func Env(environ []string) []string {
	var kept []string
	for _, kv := range environ {
		name, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		switch {
		case name == "PATH", name == "HOME", name == "LANG",
			name == "XDG_CONFIG_HOME", name == "XDG_STATE_HOME", name == "XDG_DATA_HOME",
			strings.HasPrefix(name, "LC_"):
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
