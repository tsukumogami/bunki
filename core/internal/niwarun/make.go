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
	"unsafe"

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
// whether its context ended it, and the error from starting niwa, if any.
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
// ends niwa's whole process group: SIGTERM, then SIGKILL grace later. No
// validated value starts with '-', so no "--" is needed before the operands.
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

// stream starts niwa as inv says and hands its standard output back line by
// line. inv.timeout and inv.max aren't used: a streaming run ends with its
// context, and its output is bounded per line. inv.grace is the time between
// SIGTERM and SIGKILL; bunki-core passes api.RunGrace.
//
// niwa runs in its own process group. Ending ctx sends SIGTERM to the group,
// then SIGKILL inv.grace later if the run isn't over, so a child left behind
// (git) ends too; KillWait after that the run stops reading. One goroutine
// sends both signals and only then reaps niwa (see endGroup), so neither a
// late timer nor niwa's own exit can skip the SIGKILL. niwa is started
// from a goroutine that holds its operating-system thread until niwa exits,
// because a parent-death signal (set where the platform has one, see
// setParentDeath) fires when the starting thread ends, not the process.
func (r Runner) stream(ctx context.Context, inv invocation) (<-chan Line, func() StreamResult) {
	path, err := r.find()
	if err != nil {
		return failedStream(err)
	}
	if err := ctx.Err(); err != nil {
		return failedStream(err)
	}
	// The run owns both pipes, so it sees niwa's output end apart from
	// niwa's exit, and cmd.Wait does nothing but reap niwa.
	stdout, stdoutW, err := os.Pipe()
	if err != nil {
		return failedStream(err)
	}
	stderr, stderrW, err := os.Pipe()
	if err != nil {
		_, _ = stdout.Close(), stdoutW.Close()
		return failedStream(err)
	}
	closeOutput := func() { _, _ = stdout.Close(), stderr.Close() }
	// No context on cmd: exec would kill niwa alone and reap it, on a timer
	// of its own.
	cmd := exec.Command("niwa", inv.args...)
	cmd.Path = path
	cmd.Err = nil
	cmd.Dir = inv.dir
	cmd.Env = Env(syscall.Environ(), r.SearchPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	setParentDeath(cmd.SysProcAttr)
	cmd.Stdout, cmd.Stderr = stdoutW, stderrW

	started := make(chan error, 1)
	// exited gets awaitExit's answer once niwa has exited, not yet reaped.
	exited := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		err := cmd.Start()
		_, _ = stdoutW.Close(), stderrW.Close()
		started <- err
		if err == nil {
			exited <- awaitExit(cmd.Process.Pid)
		}
	}()
	if err := <-started; err != nil {
		closeOutput()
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
	output := make(chan struct{})
	go func() {
		reads.Wait()
		close(output)
	}()

	ended := make(chan struct{})
	var waitErr error
	go func() {
		defer close(ended)
		cause := endGroup(ctx, cmd.Process.Pid, inv.grace, exited, output, closeOutput)
		waitErr = cmd.Wait()
		if waitErr == nil {
			waitErr = cause
		}
		closeOutput()
		<-output
	}()

	var once sync.Once
	var res StreamResult
	wait := func() StreamResult {
		once.Do(func() {
			<-ended
			res.Cut = cut
			res.Cancelled = ctx.Err() != nil
			var exitErr *exec.ExitError
			if errors.As(waitErr, &exitErr) {
				res.ExitCode = exitErr.ExitCode()
			} else {
				res.Err = waitErr
			}
		})
		return res
	}
	return lines, wait
}

// endGroup returns once niwa has exited and its output is over, which exited
// and output tell it. Until then, ctx ending sends niwa's process group
// SIGTERM, and SIGKILL grace later. closeOutput ends the reading when a
// process still holds the output: KillWait after the SIGKILL, or, with no
// cancel, grace and KillWait after niwa exited. The error is ctx's if it
// ended before niwa had exited, or awaitExit's if that failed.
//
// pgid is niwa's process id, and niwa leads the group. The caller reaps niwa
// only after endGroup returns: a process id stays taken until its process is
// reaped, so no signal sent here can reach a group that took the number
// over, even when everything in niwa's group has ended.
func endGroup(ctx context.Context, pgid int, grace time.Duration, exited <-chan error, output <-chan struct{}, closeOutput func()) error {
	var (
		cancelled   = ctx.Done()
		cause       error
		due         time.Time // when the SIGKILL is due; zero with no cancel
		kill, limit <-chan time.Time
	)
	for exited != nil || output != nil {
		select {
		case <-cancelled:
			cancelled = nil
			_ = syscall.Kill(-pgid, syscall.SIGTERM)
			if exited != nil {
				cause = ctx.Err()
			}
			due = time.Now().Add(grace)
			kill, limit = time.After(grace), nil
		case <-kill:
			kill = nil
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
			limit = time.After(KillWait)
		case <-limit:
			limit = nil
			closeOutput()
		case err := <-exited:
			exited = nil
			if err != nil {
				// Nothing will say when niwa exits, so the run can't go on.
				// ECHILD means niwa isn't there to be reaped, so the number
				// may be another group's; otherwise it's still niwa's.
				if !errors.Is(err, syscall.ECHILD) {
					_ = syscall.Kill(-pgid, syscall.SIGKILL)
				}
				return err
			}
			if due.IsZero() {
				limit = time.After(grace + KillWait)
			}
		case <-output:
			output = nil
		}
	}
	// A select with several cases ready picks any of them, so on a busy
	// machine the loop can end with the grace over and the kill not sent.
	if kill != nil && !time.Now().Before(due) {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
	}
	return cause
}

// awaitExit returns nil once the child process pid has exited, and leaves it
// for cmd.Wait to reap. Go has no call for that, so this makes the system
// call itself; Linux and macOS give it the same arguments, and the same
// first three fields in what it fills in.
func awaitExit(pid int) error {
	const (
		pPID      = 1 // P_PID: wait for the one process
		cldExited = 1 // CLD_EXITED; 2 is killed
		cldDumped = 3 // CLD_DUMPED; 4 and up are still there
	)
	// siginfo_t: 128 bytes on Linux, 104 on macOS.
	var info struct {
		signo, errno, code, _ int32
		_                     [14]uint64
	}
	for {
		_, _, errno := syscall.Syscall6(syscall.SYS_WAITID, pPID, uintptr(pid),
			uintptr(unsafe.Pointer(&info)), syscall.WEXITED|syscall.WNOWAIT, 0, 0)
		switch {
		case errno == syscall.EINTR:
		case errno != 0:
			return os.NewSyscallError("waitid", errno)
		case info.code >= cldExited && info.code <= cldDumped:
			return nil
		default:
			// macOS has answered for a stopped child too (golang/go#19314).
			time.Sleep(50 * time.Millisecond)
		}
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
