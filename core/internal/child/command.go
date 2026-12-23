package child

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// This file alone decides which program the package starts and with which
// arguments. readonlycheck holds it to its exact source, by a digest, and
// refuses os/exec and runCommand in the package's other files, so a change to
// what may be started is a change to that digest too.
//
// For that to hold, nothing here may rest on what another file can change: it
// uses no package variable and nothing the other files declare, startCommand
// checks what it's given, whoever made it, and no exec.Cmd leaves this file.

// The flags this package adds, the whole of what it puts on a command line.
// protocol.go's header lists the ones no real Claude Code has confirmed.
const (
	flagPrint        = "-p"
	flagInputFormat  = "--input-format"
	flagOutputFormat = "--output-format"
	formatStream     = "stream-json"
	flagVerbose      = "--verbose" // stream output needs it
	flagPromptTool   = "--permission-prompt-tool"
	promptToolStream = "stdio"
)

// refusedFlag reports whether a launch's arguments may not hold a flag: the
// ones above, those that change what the stream carries, those that would make
// the process another session's, and the two that skip permissions beside the
// permission mode. The mode is the caller's to choose, and a session that is
// to ask for nothing has to say so there.
func refusedFlag(name string) bool {
	switch name {
	case flagPrint, "--print", flagInputFormat, flagOutputFormat, flagVerbose, flagPromptTool,
		"--include-partial-messages", "--replay-user-messages",
		"-c", "--continue", "--fork-session", "--",
		"--dangerously-skip-permissions", "--allow-dangerously-skip-permissions":
		return true
	}
	return false
}

// sessionFlag reports whether a flag names the session a process is.
func sessionFlag(name string) bool {
	switch name {
	case "--session-id", "--resume", "-r":
		return true
	}
	return false
}

// Program is where a claude is installed. NewProgram is the only way to make
// one that isn't empty.
type Program struct{ folder string }

// NewProgram takes the absolute path of a program named claude.
func NewProgram(path string) (Program, error) {
	if !filepath.IsAbs(path) || filepath.Base(path) != "claude" {
		return Program{}, errors.New("the program must be the absolute path of claude")
	}
	return Program{filepath.Dir(path)}, nil
}

// find returns the program's path once it is an executable file.
func (p Program) find() (string, error) {
	if !filepath.IsAbs(p.folder) {
		return "", errors.New("no program was given")
	}
	path := filepath.Join(p.folder, "claude")
	info, err := fsread.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return "", fmt.Errorf("%s isn't an executable file", path)
	}
	return path, nil
}

// Args are a launch's arguments once checked. NewArgs is the only way to make
// one that isn't empty.
type Args struct{ list []string }

// Args returns the arguments for the command line.
func (a Args) Args() []string { return slices.Clone(a.list) }

// NewArgs checks a launch's arguments: they name session id once, to start it
// or resume it, and hold no flag that belongs to this package or would make
// the process another session's.
func NewArgs(args []string, id niwarun.SessionID) (Args, error) {
	if id.Arg() == "" {
		return Args{}, errors.New("no session id was given")
	}
	args = slices.Clone(args)
	for _, arg := range args {
		if name, _, _ := strings.Cut(arg, "="); refusedFlag(name) {
			return Args{}, fmt.Errorf("the arguments already hold %s", name)
		}
		// Claude Code may read -rID as -r ID, and -cp as -c -p.
		if len(arg) > 2 && slices.Contains([]string{"-r", "-c", flagPrint}, arg[:2]) {
			return Args{}, fmt.Errorf("the arguments join something to %s, which has to stand alone", arg[:2])
		}
	}
	if named := sessionsNamed(args); len(named) != 1 || named[0] != id.Arg() {
		return Args{}, errors.New("the arguments must name the session once, with --session-id or --resume")
	}
	return Args{args}, nil
}

// sessionsNamed returns the value of every flag in args that names a session.
func sessionsNamed(args []string) []string {
	var ids []string
	for i, arg := range args {
		name, value, joined := strings.Cut(arg, "=")
		if !sessionFlag(name) {
			continue
		}
		if !joined && i+1 < len(args) {
			value = args[i+1]
		}
		ids = append(ids, value)
	}
	return ids
}

// invocation is the one command this package runs.
type invocation struct {
	args []string
	dir  string
}

// place is where a command runs and what it's connected to.
type place struct {
	folder string
	env    []string
	out    io.Writer     // its standard output; exec copies to it
	drain  time.Duration // how long after the exit the copy may go on
}

// command is a claude that was started. It holds functions and not the
// exec.Cmd, which nothing outside this file can then reach, by reflection
// either.
type command struct {
	pid int
	// wait returns once the process is reaped and its output copied, or drain
	// after the exit. How it ended is state's to say.
	wait func()
	// reaped reports whether the process is reaped, which may be up to drain
	// before wait returns.
	reaped func() bool
	// state is how the process ended, once wait has returned.
	state func() *os.ProcessState
}

// startCommand starts program for session id with a launch's arguments, in a
// process group of its own, and returns its standard input. The arguments are
// checked here, so no caller can start one with others.
func startCommand(program Program, list []string, id niwarun.SessionID, at place) (*command, io.WriteCloser, error) {
	args, err := NewArgs(list, id)
	if err != nil {
		return nil, nil, err
	}
	if len(at.env) == 0 {
		// exec would hand over bunki-core's own.
		return nil, nil, errors.New("no environment was given")
	}
	return runCommand(program, args, at)
}

// runCommand trusts args, so only startCommand may call it; readonlycheck
// refuses the name in every other file.
func runCommand(program Program, args Args, at place) (*command, io.WriteCloser, error) {
	inv := invocation{
		args: append([]string{flagPrint, flagInputFormat, formatStream, flagOutputFormat, formatStream, flagVerbose, flagPromptTool, promptToolStream}, args.Args()...),
		dir:  at.folder,
	}
	path, err := program.find()
	if err != nil {
		return nil, nil, err
	}
	cmd := exec.Command("claude", inv.args...)
	// exec looked "claude" up on bunki-core's own PATH; that answer is
	// discarded for the launch's.
	cmd.Path = path
	cmd.Err = nil
	cmd.Dir = inv.dir
	cmd.Env = at.env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Standard error stays unset, which discards it.
	cmd.Stdout = at.out
	cmd.WaitDelay = at.drain
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	return &command{
		pid:    cmd.Process.Pid,
		wait:   func() { _ = cmd.Wait() },
		reaped: func() bool { return errors.Is(cmd.Process.Signal(syscall.Signal(0)), os.ErrProcessDone) },
		state:  func() *os.ProcessState { return cmd.ProcessState },
	}, stdin, nil
}
