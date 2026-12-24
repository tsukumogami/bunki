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
// then SIGKILL inv.grace later if niwa hasn't ended, so a child left behind
// (git) ends too; KillWait after that the run stops waiting. niwa is started
// from a goroutine that holds its operating-system thread until niwa exits,
// because a parent-death signal (set where the platform has one, see
// setParentDeath) fires when the starting thread ends, not the process.
func (r Runner) stream(ctx context.Context, inv invocation) (<-chan Line, func() StreamResult) {
	path, err := r.find()
	if err != nil {
		return failedStream(err)
	}
	cmd := exec.CommandContext(ctx, "niwa", inv.args...)
	cmd.Path = path
	cmd.Err = nil
	cmd.Dir = inv.dir
	cmd.Env = Env(syscall.Environ(), r.SearchPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	setParentDeath(cmd.SysProcAttr)
	// exited is closed once Wait has returned: niwa has exited and been
	// reaped, so its pid is no longer niwa's to signal.
	exited := make(chan struct{})
	cmd.Cancel = func() error {
		pgid := cmd.Process.Pid
		err := syscall.Kill(-pgid, syscall.SIGTERM)
		go func() {
			t := time.NewTimer(inv.grace)
			defer t.Stop()
			select {
			case <-exited:
			case <-t.C:
				_ = syscall.Kill(-pgid, syscall.SIGKILL)
			}
		}()
		return err
	}
	// Past the grace and the wait, exec stops waiting for niwa's pipes. The
	// same bound holds after a niwa that ended on its own left a child
	// holding its output open.
	cmd.WaitDelay = inv.grace + KillWait
	tail := &tailBuffer{max: stderrTail}
	cmd.Stderr = tail
	// niwa's output reaches the reader through an in-memory pipe, so Wait
	// can run as soon as niwa starts, on the thread that started it.
	pr, pw := io.Pipe()
	cmd.Stdout = pw

	started := make(chan error, 1)
	var waitErr error
	go func() {
		defer close(exited)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := cmd.Start(); err != nil {
			started <- err
			return
		}
		started <- nil
		waitErr = cmd.Wait()
		_ = pw.Close()
	}()
	if err := <-started; err != nil {
		<-exited
		return failedStream(err)
	}

	lines := make(chan Line, 64)
	var cut bool
	read := make(chan struct{})
	go func() {
		defer close(read)
		defer close(lines)
		cut = readLines(pr, lines)
		// Drain what's left so niwa never blocks on a full pipe after a cut.
		_, _ = io.Copy(io.Discard, pr)
	}()

	var once sync.Once
	var res StreamResult
	wait := func() StreamResult {
		once.Do(func() {
			<-read
			<-exited
			res.Cut = cut
			res.Cancelled = ctx.Err() != nil
			var exitErr *exec.ExitError
			switch {
			case errors.As(waitErr, &exitErr):
				res.ExitCode = exitErr.ExitCode()
			case waitErr != nil && !errors.Is(waitErr, exec.ErrWaitDelay):
				res.Err = waitErr
			}
		})
		return res
	}
	return lines, wait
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
