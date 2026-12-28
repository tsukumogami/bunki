package niwarun

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
)

// The argument words of niwa workspace make and niwa workspace retry,
// beyond the shared ones.
const (
	subMake  = "make"
	subRetry = "retry"
	flagRepo = "--repo"
)

// MaxLine is the longest line a streaming run reads, newline excluded. A
// longer line ends the read as cut.
const MaxLine = 64 << 10

// MaxRepoLines is the most repository lines one make takes.
const MaxRepoLines = 20

// stderrTail is how much of niwa's standard error a streaming run keeps.
// git's own output goes there; it's drained so a chatty clone can't fill the
// pipe and stall niwa, and none of it is shown.
const stderrTail = 4 << 10

// WorkspaceName is the name a person gives a new workspace, as niwa takes
// it: letters, digits, '.', '_' and '-', starting with a letter or digit, at
// most 128 bytes, and not ".git" or ".niwa". NewWorkspaceName is the only way
// to make one that isn't empty.
type WorkspaceName struct{ s string }

var workspaceNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// NewWorkspaceName validates s as a workspace name.
func NewWorkspaceName(s string) (WorkspaceName, error) {
	if !workspaceNameRe.MatchString(s) {
		return WorkspaceName{}, errors.New("a workspace name holds letters, digits, '.', '_' and '-', starts with a letter or digit, and is at most 128 characters")
	}
	return WorkspaceName{s}, nil
}

// Arg is the name as niwa's argument.
func (n WorkspaceName) Arg() string { return n.s }

// RepoName is the name of one repository of a workspace, as niwa names it:
// the same rule as a workspace name. NewRepoName is the only way to make one
// that isn't empty.
type RepoName struct{ s string }

// NewRepoName validates s as a repository name.
func NewRepoName(s string) (RepoName, error) {
	if !workspaceNameRe.MatchString(s) {
		return RepoName{}, errors.New("a repository name holds letters, digits, '.', '_' and '-', starts with a letter or digit, and is at most 128 characters")
	}
	return RepoName{s}, nil
}

// Arg is the name as niwa's argument.
func (n RepoName) Arg() string { return n.s }

// Folder is the absolute folder a workspace is made in: cleaned, not the
// file-system root, and holding no control character. NewFolder is the only
// way to make one that isn't empty.
type Folder struct{ s string }

// NewFolder validates s as a workspace folder and cleans it.
func NewFolder(s string) (Folder, error) {
	if !filepath.IsAbs(s) || hasControl(s) {
		return Folder{}, errors.New("a folder is an absolute path with no control characters")
	}
	clean := filepath.Clean(s)
	if filepath.Dir(clean) == clean {
		return Folder{}, errors.New("a folder can't be the root of the file system")
	}
	return Folder{clean}, nil
}

// Arg is the folder as niwa's argument.
func (f Folder) Arg() string { return f.s }

// Parent is the folder that holds f, where the make runs from.
func (f Folder) Parent() string { return filepath.Dir(f.s) }

// RepoLine is one repository a make clones, as the person typed it: a URL or
// niwa's name=<n>,group=<g>,url=<url> form. It's non-empty, at most 2048
// bytes, doesn't start with '-' and holds no control character or
// surrounding space, so niwa can't read it as a flag. NewRepoLine is the only
// way to make one that isn't empty, but for from, which adds https:// to a
// valid one: that keeps every rule but the length, which it can pass by 8.
type RepoLine struct{ s string }

// NewRepoLine validates s as a repository line.
func NewRepoLine(s string) (RepoLine, error) {
	if s == "" || len(s) > 2048 || strings.HasPrefix(s, "-") || hasControl(s) || strings.TrimSpace(s) != s {
		return RepoLine{}, errors.New("a repository line is a URL or name=<n>,group=<g>,url=<url>, at most 2048 characters, not starting with '-'")
	}
	return RepoLine{s}, nil
}

// Arg is the line as niwa's argument.
func (l RepoLine) Arg() string { return l.s }

// hostPathRe matches a repository line whose address is host/owner/repo with
// no scheme: a host name with a dot in it, then at least two path segments.
// The groups are what comes before the address (nothing, or niwa's keys up to
// url=), the address, and its host. An address with a colon or an '@' ahead of
// the path, or one that starts with '.', '/' or '~', doesn't match: git reads
// those already.
var hostPathRe = regexp.MustCompile(`^((?:(?:name|group)=[^,]*,)*url=)?` +
	`(((?:[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?\.)+[A-Za-z](?:[A-Za-z0-9-]*[A-Za-z0-9])?)` +
	`(?:/[A-Za-z0-9._~-]+){2,}/?)$`)

// from is the line as a make run from dir hands it to niwa. git reads
// host/owner/repo as a local path, so such an address gets https:// ahead of
// it. It's left alone when dir holds anything named like the host, or that
// can't be told: the line may then mean a local folder. Only that first name
// is looked at, so a local path under it stays local even when the rest is
// mistyped, while one whose first name isn't there reads as a web address.
func (l RepoLine) from(dir string) RepoLine {
	m := hostPathRe.FindStringSubmatch(l.s)
	if m == nil {
		return l
	}
	before, address, host := m[1], m[2], m[3]
	for _, segment := range strings.Split(address, "/") {
		if segment == "." || segment == ".." {
			return l
		}
	}
	if _, err := fsread.Lstat(filepath.Join(dir, host)); !errors.Is(err, fs.ErrNotExist) {
		return l
	}
	return RepoLine{before + "https://" + address}
}

// RepoLines is the list of repositories one make clones: one to
// MaxRepoLines lines. NewRepoLines is the only way to make one that isn't
// empty.
type RepoLines struct{ lines []RepoLine }

// NewRepoLines validates each line and the count.
func NewRepoLines(lines []string) (RepoLines, error) {
	if len(lines) == 0 || len(lines) > MaxRepoLines {
		return RepoLines{}, errors.New("a make takes 1 to 20 repository lines")
	}
	out := make([]RepoLine, 0, len(lines))
	for _, s := range lines {
		l, err := NewRepoLine(s)
		if err != nil {
			return RepoLines{}, err
		}
		out = append(out, l)
	}
	return RepoLines{out}, nil
}

// Args is the lines as niwa's arguments: one "--repo <line>" pair per line.
// It's built only from flagRepo and RepoLine.Arg, which is why readonlycheck
// trusts a spread of it the way it trusts Arg.
func (r RepoLines) Args() []string {
	args := make([]string, 0, 2*len(r.lines))
	for _, l := range r.lines {
		args = append(args, flagRepo, l.Arg())
	}
	return args
}

// from is the lines as a make run from dir hands them to niwa.
func (r RepoLines) from(dir string) RepoLines {
	out := make([]RepoLine, 0, len(r.lines))
	for _, l := range r.lines {
		out = append(out, l.from(dir))
	}
	return RepoLines{out}
}

// Lines is the lines as the person typed them.
func (r RepoLines) Lines() []string {
	out := make([]string, 0, len(r.lines))
	for _, l := range r.lines {
		out = append(out, l.s)
	}
	return out
}

// Line is one complete line niwa printed, without its newline.
type Line []byte

// StreamResult is how a streaming run ended: niwa's exit code, whether its
// output was cut (a line over MaxLine, or a last line with no newline),
// whether its context had ended by the time the run was over, and the error
// that kept niwa from starting or being waited for, or the context's when it
// ended a niwa that exited 0. A niwa that fails has an exit code and no error.
type StreamResult struct {
	ExitCode  int
	Cut       bool
	Cancelled bool
	Err       error
}

// Make runs `niwa workspace make --json --repo <r1> [--repo <r2> ...] <name>
// <folder>` from the folder's parent, a host/owner/repo line with https://
// ahead of it (see RepoLine.from). It returns niwa's lines as they're
// printed, and a wait function to call once the channel is closed. Ending ctx
// ends niwa's whole process group: SIGTERM, then SIGKILL grace later, or once
// niwa's output ends if that's sooner. No validated value starts with '-', so
// no "--" is needed before the operands.
func (r Runner) Make(ctx context.Context, grace time.Duration, name WorkspaceName, folder Folder, repos RepoLines) (<-chan Line, func() StreamResult) {
	if name.s == "" || folder.s == "" || len(repos.lines) == 0 {
		return failedStream(errors.New("a make needs a name, a folder and at least one repository"))
	}
	return r.stream(ctx, invocation{
		dir:   folder.Parent(),
		args:  append(append([]string{subWorkspace, subMake, flagJSON}, repos.from(folder.Parent()).Args()...), name.Arg(), folder.Arg()),
		grace: grace,
	})
}

// Retry runs `niwa workspace retry --json <instance> <repo>` from the
// workspace's folder, where niwa finds the workspace; the instance is named
// by the workspace's name. It streams like Make.
func (r Runner) Retry(ctx context.Context, grace time.Duration, folder Folder, instance WorkspaceName, repo RepoName) (<-chan Line, func() StreamResult) {
	if folder.s == "" || instance.s == "" || repo.s == "" {
		return failedStream(errors.New("a retry needs a folder, a workspace name and a repository"))
	}
	return r.stream(ctx, invocation{
		dir:   folder.Arg(),
		args:  []string{subWorkspace, subRetry, flagJSON, instance.Arg(), repo.Arg()},
		grace: grace,
	})
}

// failedStream is a stream that never started.
func failedStream(err error) (<-chan Line, func() StreamResult) {
	ch := make(chan Line)
	close(ch)
	return ch, func() StreamResult { return StreamResult{Err: err} }
}

// EndSignals are the signals that end bunki-core: an interrupt, and the
// termination signal the desktop app sends. Ending bunki ends a streaming
// run, so they're named here beside the run they end.
var EndSignals = []os.Signal{os.Interrupt, syscall.SIGTERM}

// BrokenPipe is the signal that ends a Go program writing to a standard
// output nobody reads any more, unless it asked to be told of it. That would
// cut a streaming run's clean-up short too.
var BrokenPipe os.Signal = syscall.SIGPIPE

// exitCheck is how often a streaming run asks whether niwa has exited. It
// asks rather than waits: a wait would reap niwa, and free its process id,
// while a cancel is about to signal that id's group.
const exitCheck = 20 * time.Millisecond

// leftoverWait is how much longer than KillWait a streaming run reads on once
// niwa has ended by itself and a process it left behind holds its output.
// niwa has nothing left to clean up then, so it isn't the run's grace.
const leftoverWait = 2 * time.Second

// stream starts niwa as inv says and hands its standard output back line by
// line. inv.timeout, inv.max, inv.warnings and inv.keepCutShort aren't used: a
// streaming run ends with its context, its output is bounded per line, what
// niwa prints on standard error is drained and shown nowhere, and the lines
// read before a cut are handed on in any case. inv.grace is the longest
// time between SIGTERM and SIGKILL; bunki-core passes api.MakeGrace.
//
// niwa runs in its own process group. Ending ctx sends SIGTERM to the group,
// then SIGKILL inv.grace later, or once niwa's output ends if that's sooner,
// so a child left behind in the group ends too. One that niwa started in a
// session of its own isn't reached. KillWait after that the run stops
// reading. One goroutine starts niwa, sends both signals and reaps niwa (see
// endGroup). It holds its operating-system thread until niwa exits, because
// a parent-death signal (set where the platform has one, see setParentDeath)
// fires when the starting thread ends, not the process.
func (r Runner) stream(ctx context.Context, inv invocation) (<-chan Line, func() StreamResult) {
	path, err := r.find()
	if err != nil {
		return failedStream(err)
	}
	if err := ctx.Err(); err != nil {
		return failedStream(err)
	}
	// No context on cmd, and no cmd.Wait: exec's Wait reaps niwa as soon as
	// it exits, whatever a cancel is doing at that moment, and the kill exec
	// sends by itself reaches niwa alone, not the group.
	cmd := exec.Command("niwa", inv.args...)
	cmd.Path = path
	cmd.Err = nil
	cmd.Dir = inv.dir
	cmd.Env = Env(syscall.Environ(), r.SearchPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	setParentDeath(cmd.SysProcAttr)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return failedStream(err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		_ = stdout.Close()
		return failedStream(err)
	}

	output := make(chan struct{}) // closed once niwa's output is over
	ended := make(chan struct{})  // closed once the run is over
	started := make(chan error, 1)
	var status syscall.WaitStatus
	var waitErr error
	go func() {
		defer close(ended)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := cmd.Start(); err != nil { // Start has closed the pipes.
			started <- err
			return
		}
		started <- nil
		status, waitErr = endGroup(ctx, cmd.Process.Pid, inv.grace, output)
		_ = cmd.Process.Release() // It's reaped; this drops what os keeps for it.
		// A process niwa left behind may still hold the output.
		limit := KillWait
		if waitErr == nil { // niwa ended by itself, so nothing has waited yet.
			limit += leftoverWait
		}
		select {
		case <-output:
		case <-time.After(limit):
		}
		_, _ = stdout.Close(), stderr.Close()
		<-output
	}()
	if err := <-started; err != nil {
		return failedStream(err)
	}

	lines := make(chan Line, 64)
	var cut bool
	var reads sync.WaitGroup
	reads.Go(func() {
		defer close(lines)
		cut = readLines(stdout, lines)
		// Drain what's left so niwa never blocks on a full pipe after a cut.
		_, _ = io.Copy(io.Discard, stdout)
	})
	reads.Go(func() { _, _ = io.Copy(&tailBuffer{max: stderrTail}, stderr) })
	go func() {
		reads.Wait()
		close(output)
	}()

	var once sync.Once
	var res StreamResult
	wait := func() StreamResult {
		once.Do(func() {
			<-ended
			res.Cut = cut
			res.Cancelled = ctx.Err() != nil
			if status != 0 {
				res.ExitCode = status.ExitStatus()
			} else {
				res.Err = waitErr
			}
		})
		return res
	}
	return lines, wait
}

// endGroup waits for niwa to exit and reaps it, or, once ctx ends, ends
// niwa's whole process group first: SIGTERM, then SIGKILL grace later or once
// output, niwa's output, is over. The error is ctx's when it ended the run.
//
// The end of the output cuts the grace short because a niwa that has gone
// may leave a child that ignored SIGTERM and holds no output, which nothing
// would end later. The cost: such a child that was still cleaning up loses
// the rest of its grace, and so does a niwa that closed its output and went
// on. A niwa whose output ends because it exited keeps its exit status.
//
// pid is niwa's process id and its group's. A process id stays taken until
// its process is reaped, and nothing but this function signals or reaps
// niwa, one step after another. So no signal can reach a group that took the
// number over, and no delay can skip the SIGKILL once ctx has ended. A ctx
// that ends as niwa is being reaped, or later, ends nothing: that niwa ended
// by itself.
func endGroup(ctx context.Context, pid int, grace time.Duration, output <-chan struct{}) (syscall.WaitStatus, error) {
	tick := time.NewTicker(exitCheck)
	defer tick.Stop()
	for running := true; running; {
		select {
		case <-ctx.Done():
			running = false
		case <-tick.C:
			// Both may be ready when this goroutine is served late, and a
			// reaped niwa's group can't be signalled any more: ctx goes first.
			select {
			case <-ctx.Done():
				running = false
				continue
			default:
			}
			if status, reaped, err := reap(pid, syscall.WNOHANG); reaped || err != nil {
				return status, err
			}
		}
	}
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	cause := ctx.Err()
	select {
	case <-output:
	case <-time.After(grace):
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	status, _, err := reap(pid, 0)
	if err != nil {
		return status, err
	}
	return status, cause
}

// reap collects the exit status of the child process pid, if it has exited.
// options is 0 to wait for that, or WNOHANG not to.
func reap(pid, options int) (status syscall.WaitStatus, reaped bool, err error) {
	for {
		got, err := syscall.Wait4(pid, &status, options, nil)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		return status, got == pid, os.NewSyscallError("wait4", err)
	}
}

// readLines sends each complete line of r to out and reports whether the
// output was cut: a line over MaxLine, or a last line with no newline.
func readLines(r io.Reader, out chan<- Line) (cut bool) {
	br := bufio.NewReaderSize(r, 4096)
	var buf []byte
	for {
		chunk, err := br.ReadSlice('\n')
		buf = append(buf, chunk...)
		if errors.Is(err, bufio.ErrBufferFull) {
			if len(buf) > MaxLine {
				return true
			}
			continue
		}
		if err != nil {
			// EOF or a read error: anything held is a line with no newline.
			return len(buf) > 0
		}
		line := bytes.TrimSuffix(buf, []byte("\n"))
		if len(line) > MaxLine {
			return true
		}
		out <- Line(bytes.Clone(line))
		buf = buf[:0]
	}
}

// tailBuffer keeps the last max bytes written to it.
type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if over := len(b.buf) - b.max; over > 0 {
		b.buf = append(b.buf[:0], b.buf[over:]...)
	}
	return len(p), nil
}
