package niwarun

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

// TestEndingNiwaBeforeItsChild: a niwa that ends on SIGTERM and leaves a
// child that ignores it, holding the output, isn't the end of the run: the
// child gets the rest of the grace, then SIGKILL.
func TestEndingNiwaBeforeItsChild(t *testing.T) {
	pids := filepath.Join(t.TempDir(), "pids")
	// The child is started with SIGTERM ignored, niwa then stops ignoring it.
	dir := fakeNiwa(t, "trap '' TERM\n/bin/sleep 60 &\ntrap 'echo term; exit 0' TERM\necho \"$$ $!\" > '"+pids+"'\necho '{}'\nwait\n")
	name, f, repos := mustMake(t, "acme", filepath.Join(t.TempDir(), "acme"), "r")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	lines, wait := Runner{SearchPath: []string{"/bin", "/usr/bin", dir}}.Make(ctx, testGrace, name, f, repos)
	if l := <-lines; string(l) != "{}" {
		t.Fatalf("first line %q", l)
	}
	ids := pidsOf(t, pids)
	t.Cleanup(func() {
		if !ended(ids[1]) {
			_ = syscall.Kill(ids[1], syscall.SIGKILL)
		}
	})
	began := time.Now()
	cancel()
	got, res := collect(lines, wait)
	if took := time.Since(began); took < testGrace {
		t.Errorf("the run ended %s after its cancel, before the grace of %s", took, testGrace)
	}
	if len(got) != 1 || got[0] != "term" {
		t.Errorf("niwa printed %q after the cancel, want term", got)
	}
	if !res.Cancelled || res.ExitCode != 0 || !errors.Is(res.Err, context.Canceled) {
		t.Errorf("result %+v, want cancelled, exit 0 and the context's error", res)
	}
	waitEnded(t, ids, 5*time.Second)
}

// startGroup starts a shell script that leads its own process group and
// prints a line once it's ready.
func startGroup(t *testing.T, script string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := out.Read(make([]byte, 16)); err != nil {
		t.Fatal(err)
	}
	return cmd
}

// errHook runs hook the first time Err is asked for after the context ended.
type errHook struct {
	context.Context
	once sync.Once
	hook func()
}

func (c *errHook) Err() error {
	err := c.Context.Err()
	if err != nil {
		c.once.Do(c.hook)
	}
	return err
}

// TestEndGroupEverythingAtOnce: when niwa's exit, the end of its output and
// the end of the grace are all there before the run looks at any of them,
// the group still gets SIGKILL, whichever it takes first. The process here
// ignores SIGTERM and stands for a child left in the group; it's told of an
// exit that hasn't happened.
func TestEndGroupEverythingAtOnce(t *testing.T) {
	for range 25 {
		cmd := startGroup(t, "trap '' TERM; echo; exec /bin/sleep 60")
		exited, output := make(chan error, 1), make(chan struct{})
		parent, cancel := context.WithCancel(context.Background())
		cancel()
		ctx := &errHook{Context: parent, hook: func() {
			exited <- nil
			close(output)
		}}
		// No grace, so it's over as soon as it starts.
		if err := endGroup(ctx, cmd.Process.Pid, 0, exited, output, func() {}); !errors.Is(err, context.Canceled) {
			t.Errorf("endGroup returned %v, want the context's error", err)
		}
		stuck := time.AfterFunc(10*time.Second, func() { _ = cmd.Process.Kill() })
		_ = cmd.Wait()
		if !stuck.Stop() {
			t.Fatal("the group got no SIGKILL")
		}
	}
}

// TestEndGroupWhenTheExitCantBeSeen: if awaitExit fails, the run ends with
// its error at once. The group is killed while its number is surely niwa's,
// and gets no signal when niwa is no child of bunki's any more.
func TestEndGroupWhenTheExitCantBeSeen(t *testing.T) {
	for _, c := range []struct {
		err    syscall.Errno
		killed bool
	}{{syscall.EINVAL, true}, {syscall.ECHILD, false}} {
		cmd := startGroup(t, "echo; exec /bin/sleep 60")
		exited := make(chan error, 1)
		exited <- os.NewSyscallError("waitid", c.err)
		if err := endGroup(context.Background(), cmd.Process.Pid, testGrace, exited, make(chan struct{}), func() {}); !errors.Is(err, c.err) {
			t.Errorf("endGroup returned %v, want %v", err, c.err)
		}
		// SIGTERM ends a process that endGroup left alone. A SIGKILL sent
		// before it wins.
		_ = cmd.Process.Signal(syscall.SIGTERM)
		_ = cmd.Wait()
		if got := cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() == syscall.SIGKILL; got != c.killed {
			t.Errorf("%v: killed by endGroup: %v, want %v", c.err, got, c.killed)
		}
	}
}

// TestAwaitExit: awaitExit returns when a child has exited and not when
// it's stopped, and leaves it unreaped: its process id is still taken, and
// Wait still gets its exit code. It fails for a process that's no child.
func TestAwaitExit(t *testing.T) {
	cmd := startGroup(t, "trap 'exit 3' TERM; echo; while :; do /bin/sleep 0.05; done")
	pid := cmd.Process.Pid
	seen := make(chan error, 1)
	go func() { seen <- awaitExit(pid) }()
	if err := syscall.Kill(pid, syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-seen:
		t.Fatalf("awaitExit returned %v for a stopped child", err)
	case <-time.After(300 * time.Millisecond):
	}
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGCONT} {
		if err := syscall.Kill(pid, sig); err != nil {
			t.Fatal(err)
		}
	}
	if err := <-seen; err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(pid, 0); err != nil {
		t.Errorf("the process id is free after awaitExit: %v", err)
	}
	_ = cmd.Wait()
	if code := cmd.ProcessState.ExitCode(); code != 3 {
		t.Errorf("exit code %d after awaitExit, want 3", code)
	}
	if err := awaitExit(pid); !errors.Is(err, syscall.ECHILD) {
		t.Errorf("awaitExit of a reaped child returned %v, want ECHILD", err)
	}
}
