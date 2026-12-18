// Package kotorun is the only package in bunki-core that starts koto, and it
// starts it in six shapes only: `koto session list --steps --execution-dir
// <folder>` and `koto session list --execution-dir <folder>`, each run with
// <folder> as its working folder, and `koto decisions open --person owner
// --at <anchor> --format v1`, `koto wait show --harness-session <id>
// --format v1`, `koto wait show <name> --format v1` and `koto session mode
// get <id>`, each run from RootDir. koto is looked up only on the
// absolute directories of the search path the appenv seam resolved, never in
// the working folder, which the task's agent can write to. Each argument
// list is built from constants and one validated value: a Dir, whose same
// Arg() is the working folder, or an Anchor, a HarnessID or a SessionName,
// whose run folder is RootDir
// (core/tools/readonlycheck holds this package to that). Each run gets
// niwa's environment plus KOTO_SESSION_BACKEND=local, a time limit, a cap on
// what it may print and its own process group.
package kotorun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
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

// MaxAnswer is the most standard output the core keeps from a folder
// listing. A run that prints more fails with ErrAnswerTooLarge.
const MaxAnswer = 1 << 20

// NeedsMaxAnswer is the most standard output the core keeps from a needs
// read. koto bounds a question at 16 KiB, so a tree's open needs fit well
// within it. A run that prints more fails with ErrAnswerTooLarge.
const NeedsMaxAnswer = 4 << 20

// RootDir is the folder a needs read runs from. The read names its anchor
// and never a folder, so it runs from one no session can write to. NewDir
// refuses /, so this is a constant of its own.
const RootDir = "/"

// ErrNotFound is returned when no directory of the search path holds koto.
var ErrNotFound = errors.New(`"koto" not found in any absolute directory of PATH`)

// ErrAnswerTooLarge is returned when koto prints more than the run's cap:
// MaxAnswer bytes for a listing, NeedsMaxAnswer for a needs read.
var ErrAnswerTooLarge = errors.New("koto printed more than its answer may hold")

// The argument words of the commands.
const (
	subSession       = "session"
	subList          = "list"
	flagSteps        = "--steps"
	flagExecutionDir = "--execution-dir"
	subDecisions     = "decisions"
	subOpen          = "open"
	flagPerson       = "--person"
	personOwner      = "owner"
	flagAt           = "--at"
	flagFormat       = "--format"
	formatV1         = "v1"
	subWait          = "wait"
	subShow          = "show"
	flagHarness      = "--harness-session"
	subMode          = "mode"
	subGet           = "get"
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

// NewDir is the only way to make a Dir that isn't empty
// (core/tools/readonlycheck refuses a Dir literal with a value anywhere
// else). It accepts p only when it's a clean absolute path other than /, with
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

// anchorPrefix starts the name koto gives a top session's anchor.
const anchorPrefix = "anchor-"

// Anchor is the koto anchor of one harness session: "anchor-" and a session
// id that passed niwarun.SessionID's check, so it starts with a letter and
// can't read as a flag. AnchorFor is the only way to make one that isn't
// empty (core/tools/readonlycheck refuses an Anchor literal with a value
// anywhere else), and Needs refuses an empty one.
type Anchor struct{ s string }

// AnchorFor is the anchor of the session id, or an empty Anchor when the id
// is the zero SessionID.
func AnchorFor(id niwarun.SessionID) Anchor {
	if id.Arg() == "" {
		return Anchor{}
	}
	return Anchor{anchorPrefix + id.Arg()}
}

// Arg is the anchor as koto gets it.
func (a Anchor) Arg() string { return a.s }

// laterAnchor matches what follows anchorPrefix in the name koto gives a
// later anchor of a family: <id>-s<n>, with n a number of 2 or more written
// without a leading zero.
var laterAnchor = regexp.MustCompile(`^(.+)-s([2-9]|[1-9][0-9]+)$`)

// AnchorSessions reads a session name koto gave back, such as a need's
// raiser, as AnchorFor names anchors: for anchor-<id>, the session id <id>
// first, then, when the name also reads as a later anchor of the same
// family, anchor-<id>-s<n>, that family's <id>. The whole rest comes first
// because a session id may itself end in -s<n>. A name that isn't an
// anchor gives none. The ids are unchecked; the caller matches them only
// against session ids it already holds.
func AnchorSessions(name string) []string {
	rest, ok := strings.CutPrefix(name, anchorPrefix)
	if !ok || rest == "" {
		return nil
	}
	ids := []string{rest}
	if m := laterAnchor.FindStringSubmatch(rest); m != nil {
		ids = append(ids, m[1])
	}
	return ids
}

// ErrNoAnchor is returned by Needs for an empty Anchor, without running
// koto.
var ErrNoAnchor = errors.New("no anchor to read")

// HarnessID is a harness session id koto may be given as a value: a session
// id that passed niwarun.SessionID's check and also koto's own token rule,
// letters, digits, '_' and '-', at most 128 of them, starting with a letter
// or digit so it can't read as a flag. koto names the anchor of a harness
// session after this id. HarnessIDFor is the only way to make one that
// isn't empty (core/tools/readonlycheck refuses a HarnessID literal with a
// value anywhere else), and WaitByHarness refuses an empty one.
type HarnessID struct{ s string }

// harnessToken is koto's token rule for a harness session id, narrowed to
// start with a letter or digit.
var harnessToken = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

// HarnessIDFor is the harness id of the session id, or an empty HarnessID
// when the id is the zero SessionID or doesn't pass koto's token rule: a
// niwa session id may hold a '.', which koto refuses.
func HarnessIDFor(id niwarun.SessionID) HarnessID {
	if !harnessToken.MatchString(id.Arg()) {
		return HarnessID{}
	}
	return HarnessID{id.Arg()}
}

// Arg is the harness id as koto gets it.
func (h HarnessID) Arg() string { return h.s }

// ErrNoHarness is returned by WaitByHarness and Mode for an empty
// HarnessID, without running koto.
var ErrNoHarness = errors.New("no harness session to read")

// SessionName is a koto session name koto may be given as the by-name wait
// read's value: a need's raiser, as koto itself wrote it in a needs answer's
// raised_by. It holds koto's session-name grammar, a letter then letters,
// digits, '.', '_', '~' and '-', at most MaxSessionName bytes, so it starts
// with a letter and can't read as a flag, and holds no '/' or ':' (the
// page's raiser key splits at its last ':'). NewSessionName is the only way
// to make one that isn't empty (core/tools/readonlycheck refuses a
// SessionName literal with a value anywhere else, and refuses a call of
// NewSessionName outside core/internal/needs, so every name koto is asked
// about by name is one koto gave back in a needs answer, never one a page
// or a session chose), and WaitByName refuses an empty one.
type SessionName struct{ s string }

// MaxSessionName is the longest session name kept, in bytes. koto writes
// none longer; a raiser named longer gets no SessionName, so its needs carry
// no stop mark rather than a wrong one.
const MaxSessionName = 256

// sessionName is koto's session-name grammar.
var sessionName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9._~-]*$`)

// NewSessionName is s as a SessionName, or an error when it's empty, longer
// than MaxSessionName bytes or outside koto's session-name grammar. Only the
// needs parse calls it, on koto's own raised_by.
func NewSessionName(s string) (SessionName, error) {
	if s == "" {
		return SessionName{}, errors.New("the session name is empty")
	}
	if len(s) > MaxSessionName {
		return SessionName{}, fmt.Errorf("the session name is over %d bytes", MaxSessionName)
	}
	if !sessionName.MatchString(s) {
		return SessionName{}, errors.New("the session name isn't in koto's session-name form")
	}
	return SessionName{s}, nil
}

// Arg is the session name as koto gets it.
func (n SessionName) Arg() string { return n.s }

// ErrNoSessionName is returned by WaitByName for an empty SessionName,
// without running koto.
var ErrNoSessionName = errors.New("no session name to read")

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
// constants and one validated value's Arg(): for a listing, a Dir's, with
// dir that same Arg(); for a needs read, an Anchor's, for a harness wait or
// mode read a HarnessID's, and for a by-name wait read a SessionName's,
// each with dir RootDir.
// readonlycheck holds this package to that. max is the most standard output
// the run may print.
type invocation struct {
	args []string
	dir  string
	max  int
}

// List runs `koto session list --execution-dir <dir>` from dir. A run that
// starts and exits, with any exit code, returns its output and exit code
// and a nil error; the caller decides what the output means. An error means
// koto couldn't be found or started, was killed at the time limit, or
// printed too much.
func (r Runner) List(ctx context.Context, dir Dir) (Result, error) {
	return r.run(ctx, invocation{args: []string{subSession, subList, flagExecutionDir, dir.Arg()}, dir: dir.Arg(), max: MaxAnswer})
}

// ListSteps runs `koto session list --steps --execution-dir <dir>` from
// dir: the same listing as List, each row also carrying the states its
// workflow entered. --steps comes before the folder, so the folder still
// ends the argument list. It returns what List does, the same way; a koto
// that doesn't accept --steps exits 2, which the caller reads.
func (r Runner) ListSteps(ctx context.Context, dir Dir) (Result, error) {
	return r.run(ctx, invocation{args: []string{subSession, subList, flagSteps, flagExecutionDir, dir.Arg()}, dir: dir.Arg(), max: MaxAnswer})
}

// Needs runs `koto decisions open --person owner --at <a> --format v1` from
// RootDir: the open questions waiting on the person anywhere in the tree
// under the anchor a, its later anchors included. It returns what List
// does, the same way, with the answer capped at NeedsMaxAnswer; the caller
// reads koto's exit code and answer. An empty a returns ErrNoAnchor and
// starts nothing.
func (r Runner) Needs(ctx context.Context, a Anchor) (Result, error) {
	if a.Arg() == "" {
		return Result{}, ErrNoAnchor
	}
	return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagPerson, personOwner, flagAt, a.Arg(), flagFormat, formatV1}, dir: RootDir, max: NeedsMaxAnswer})
}

// WaitByHarness runs `koto wait show --harness-session <h> --format v1`
// from RootDir: the wait the session recorded in harness session h, if any,
// whether it's armed, and the typed needs it raised. --format v1 is koto's
// default, and is passed so a later default can't change what bunki reads.
// It returns what List does, the same way, with the answer capped at
// MaxAnswer; the caller reads koto's exit code and answer. An empty h
// returns ErrNoHarness and starts nothing.
func (r Runner) WaitByHarness(ctx context.Context, h HarnessID) (Result, error) {
	if h.Arg() == "" {
		return Result{}, ErrNoHarness
	}
	return r.run(ctx, invocation{args: []string{subWait, subShow, flagHarness, h.Arg(), flagFormat, formatV1}, dir: RootDir, max: MaxAnswer})
}

// WaitByName runs `koto wait show <n> --format v1` from RootDir: the wait
// koto holds for session n, a need's raiser, which may be a session no
// listed task is, so it has no harness id to read by. It returns what List
// does, the same way, with the answer capped at MaxAnswer; the caller reads
// koto's exit code and answer. An empty n returns ErrNoSessionName and
// starts nothing.
func (r Runner) WaitByName(ctx context.Context, n SessionName) (Result, error) {
	if n.Arg() == "" {
		return Result{}, ErrNoSessionName
	}
	return r.run(ctx, invocation{args: []string{subWait, subShow, n.Arg(), flagFormat, formatV1}, dir: RootDir, max: MaxAnswer})
}

// Mode runs `koto session mode get <h>` from RootDir: whether koto counts
// harness session h as interactive, and why. With no --caller-* flag the
// read writes nothing, so none is ever passed. It returns what List does,
// the same way, with the answer capped at MaxAnswer; the caller reads
// koto's exit code and answer. An empty h returns ErrNoHarness and starts
// nothing.
func (r Runner) Mode(ctx context.Context, h HarnessID) (Result, error) {
	if h.Arg() == "" {
		return Result{}, ErrNoHarness
	}
	return r.run(ctx, invocation{args: []string{subSession, subMode, subGet, h.Arg()}, dir: RootDir, max: MaxAnswer})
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
	out := &cappedBuffer{max: inv.max}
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
