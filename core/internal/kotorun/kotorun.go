// Package kotorun is the only package in bunki-core that starts koto, and it
// starts it in two shapes only, `koto session list --steps --execution-dir
// <folder>` and `koto session list --execution-dir <folder>`, each run with
// <folder> as its working folder. koto is looked up only on the
// absolute directories of the search path the appenv seam resolved, never in
// the working folder, which the task's agent can write to. The argument
// list is built from constants and one validated Dir, whose same Arg() is the
// working folder (core/tools/readonlycheck holds this package to that), and
// each run gets niwa's environment plus KOTO_SESSION_BACKEND=local, a time
// limit and its own process group.
package kotorun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// Timeout is the longest a koto run may take. A run still going then is
// killed with its whole process group.
const Timeout = 3 * time.Second

// MaxAnswer is the most koto standard output the core keeps. A run that
// prints more fails with ErrAnswerTooLarge.
const MaxAnswer = 1 << 20

// ErrNotFound is returned when no directory of the search path holds koto.
var ErrNotFound = errors.New(`"koto" not found in any absolute directory of PATH`)

// ErrAnswerTooLarge is returned when koto prints more than MaxAnswer bytes.
var ErrAnswerTooLarge = errors.New("koto printed more than 1 MiB")

// The argument words of the two commands.
const (
	subSession       = "session"
	subList          = "list"
	flagSteps        = "--steps"
	flagExecutionDir = "--execution-dir"
)

// localBackend has koto read its session store on this host and nothing
// else. Under the cloud backend koto 0.51.0 lists the whole bucket before a
// listing it hasn't made lately, which takes far longer than Timeout, and
// every row only the bucket holds is left out under --execution-dir anyway:
// the rows a folder listing prints come from the local store whichever
// backend runs. Set in the environment, it also wins over a backend chosen
// in a config file.
const localBackend = "KOTO_SESSION_BACKEND=local"

// Dir is a task's instance folder, safe to pass koto both as an argument
// and as its working folder: a clean absolute path other than /, holding no
// control character.
type Dir struct{ s string }

// NewDir accepts p only when it's a clean absolute path other than /, with
// no control character, so it can't read as a flag and names the folder it
// says.
func NewDir(p string) (Dir, error) {
	if !strings.HasPrefix(p, "/") || p == "/" || filepath.Clean(p) != p {
		return Dir{}, errors.New("the folder isn't a clean absolute path")
	}
	if strings.ContainsFunc(p, unicode.IsControl) {
		return Dir{}, errors.New("the folder holds a control character")
	}
	return Dir{p}, nil
}

// Arg is the folder as koto gets it.
func (d Dir) Arg() string { return d.s }

// Result is what one koto run printed and how it exited.
type Result struct {
	Stdout   []byte
	ExitCode int
}

// Runner runs koto from its search path.
type Runner struct {
	// SearchPath holds the absolute directories koto is looked up in, in
	// order. It's also the PATH koto runs with.
	SearchPath []string
}

// invocation is one koto run. args is always a []string literal of
// constants and dir's Arg(), and dir is that same Arg(); readonlycheck holds
// this package to that.
type invocation struct {
	args []string
	dir  string
}

// List runs `koto session list --execution-dir <dir>` from dir. A run that
// starts and exits, with any exit code, returns its output and exit code
// and a nil error; the caller decides what the output means. An error means
// koto couldn't be found or started, was killed at the time limit, or
// printed too much.
func (r Runner) List(ctx context.Context, dir Dir) (Result, error) {
	return r.run(ctx, invocation{args: []string{subSession, subList, flagExecutionDir, dir.Arg()}, dir: dir.Arg()})
}

// ListSteps runs `koto session list --steps --execution-dir <dir>` from
// dir: the same listing as List, each row also carrying the states its
// workflow entered. --steps comes before the folder, so the folder still
// ends the argument list. It returns what List does, the same way; a koto
// that doesn't accept --steps exits 2, which the caller reads.
func (r Runner) ListSteps(ctx context.Context, dir Dir) (Result, error) {
	return r.run(ctx, invocation{args: []string{subSession, subList, flagSteps, flagExecutionDir, dir.Arg()}, dir: dir.Arg()})
}

// run starts koto as inv says and waits for it.
func (r Runner) run(ctx context.Context, inv invocation) (Result, error) {
	path, err := r.find()
	if err != nil {
		return Result{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "koto", inv.args...)
	// exec looked "koto" up on bunki-core's own PATH; that answer is
	// discarded for the one found on the search path.
	cmd.Path = path
	cmd.Err = nil
	cmd.Dir = inv.dir
	cmd.Env = Env(syscall.Environ(), r.SearchPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		// Kill the whole group, so a child koto started can't outlive it.
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = niwarun.KillWait
	out := &cappedBuffer{max: MaxAnswer}
	cmd.Stdout = out
	cmd.Stderr = io.Discard
	cmd.Stdin = bytes.NewReader(nil)

	err = cmd.Run()
	if ctx.Err() != nil {
		return Result{}, fmt.Errorf("koto didn't finish within %s", Timeout)
	}
	if out.over {
		return Result{}, ErrAnswerTooLarge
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

// find returns the first executable regular file named koto in an absolute
// directory of the search path. Relative entries are skipped, so nothing
// resolves against the working folder.
func (r Runner) find() (string, error) {
	for _, dir := range r.SearchPath {
		if !filepath.IsAbs(dir) {
			continue
		}
		path := filepath.Join(dir, "koto")
		info, err := fsread.Stat(path)
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return path, nil
		}
	}
	return "", ErrNotFound
}

// Env is niwa's environment (niwarun.Env) plus KOTO_SESSION_BACKEND=local.
// No other KOTO_SESSION_ variable reaches koto: the cloud backend's
// settings, its credentials among them, are for a read koto doesn't make.
func Env(environ []string, searchPath []string) []string {
	return append(niwarun.Env(environ, searchPath), localBackend)
}

// cappedBuffer keeps at most max bytes and notes whether more arrived. It
// keeps accepting writes past the cap, so koto never blocks on a full pipe.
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
