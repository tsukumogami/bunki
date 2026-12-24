package niwarun

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The scripts here loop over short sleeps rather than wait for their child: a
// shell may leave a signal that lands just before its wait untaken until the
// child ends.

// TestEndingNiwaBeforeItsChild: a niwa that ends on SIGTERM and leaves a
// child that ignores it, holding the output, isn't the end of the run: the
// child gets the rest of the grace, then SIGKILL.
func TestEndingNiwaBeforeItsChild(t *testing.T) {
	pids := filepath.Join(t.TempDir(), "pids")
	// The child is started with SIGTERM ignored, niwa then stops ignoring it.
	dir := fakeNiwa(t, "trap '' TERM\n/bin/sleep 60 &\ntrap 'echo term; exit 0' TERM\necho \"$$ $!\" > '"+pids+"'\necho '{}'\nwhile :; do /bin/sleep 0.05; done\n")
	name, f, repos := mustMake(t, "acme", filepath.Join(t.TempDir(), "acme"), "r")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	lines, wait := Runner{SearchPath: []string{dir, "/bin", "/usr/bin"}}.Make(ctx, testGrace, name, f, repos)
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

// TestEndingNiwaBeforeAQuietChild: a child that ignores SIGTERM and holds
// none of niwa's output ends too when niwa itself ends within the grace. The
// run doesn't wait for the rest of the grace, and niwa keeps the exit status
// it ended with, though the group gets SIGKILL just as niwa goes.
func TestEndingNiwaBeforeAQuietChild(t *testing.T) {
	for range 20 {
		pids := filepath.Join(t.TempDir(), "pids")
		dir := fakeNiwa(t, "trap '' TERM\n/bin/sleep 60 >/dev/null 2>&1 &\ntrap 'exit 7' TERM\necho \"$$ $!\" > '"+pids+"'\necho '{}'\nwhile :; do /bin/sleep 0.05; done\n")
		name, f, repos := mustMake(t, "acme", filepath.Join(t.TempDir(), "acme"), "r")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		lines, wait := Runner{SearchPath: []string{dir, "/bin", "/usr/bin"}}.Make(ctx, testGrace, name, f, repos)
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
		_, res := collect(lines, wait)
		if took := time.Since(began); took >= testGrace {
			t.Errorf("the run ended %s after its cancel, not before the grace of %s", took, testGrace)
		}
		if !res.Cancelled || res.ExitCode != 7 {
			t.Errorf("result %+v, want cancelled and exit 7", res)
		}
		waitEnded(t, ids, 5*time.Second)
	}
}

// TestNoSignalAfterNiwaEnded: once a run's niwa has ended by itself, its
// process id may be another's, so neither the end of the run nor a cancel
// that comes later signals the group, even with a child of niwa in it.
func TestNoSignalAfterNiwaEnded(t *testing.T) {
	pids := filepath.Join(t.TempDir(), "pids")
	dir := fakeNiwa(t, "/bin/sleep 60 &\necho \"$$ $!\" > '"+pids+"'\necho '{}'\nexit 0\n")
	name, f, repos := mustMake(t, "acme", filepath.Join(t.TempDir(), "acme"), "r")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	lines, wait := Runner{SearchPath: []string{dir, "/bin", "/usr/bin"}}.Make(ctx, testGrace, name, f, repos)
	if l := <-lines; string(l) != "{}" {
		t.Fatalf("first line %q", l)
	}
	ids := pidsOf(t, pids)
	defer func() { _ = syscall.Kill(ids[1], syscall.SIGKILL) }()
	// niwa's id is free once the run has reaped it.
	for deadline := time.Now().Add(testGrace); !errors.Is(syscall.Kill(ids[0], 0), syscall.ESRCH); time.Sleep(exitCheck) {
		if time.Now().After(deadline) {
			t.Fatal("niwa wasn't reaped")
		}
	}
	time.Sleep(5 * exitCheck) // Where the id of a niwa not yet reaped reads as free too.
	cancel()
	_, res := collect(lines, wait)
	if res.ExitCode != 0 || res.Err != nil {
		t.Errorf("result %+v, want exit 0 and no error", res)
	}
	if ended(ids[1]) {
		t.Error("the group was signalled after niwa had been reaped")
	}
}

// lateDone is a context that has ended, and whose Done takes long enough to
// answer for endGroup's next check on niwa to come due too: what a goroutine
// served late finds.
type lateDone struct{ context.Context }

func (c lateDone) Done() <-chan struct{} {
	time.Sleep(2 * exitCheck)
	return c.Context.Done()
}

// TestEndGroupCancelBeforeItsCheck: a niwa that ended by itself around the
// time of the cancel, before the run looked at either, isn't taken for a run
// that ended by itself: the child it left still gets the signals. The run
// would otherwise pick one at random, so it's tried 20 times.
func TestEndGroupCancelBeforeItsCheck(t *testing.T) {
	for range 20 {
		cmd := exec.Command("/bin/sh", "-c", "/bin/sleep 60 >/dev/null 2>&1 &\necho $!")
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		line, err := io.ReadAll(out) // It ends as the shell exits.
		if err != nil {
			t.Fatal(err)
		}
		child, err := strconv.Atoi(strings.TrimSpace(string(line)))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if !ended(child) {
				_ = syscall.Kill(child, syscall.SIGKILL)
			}
		})
		output := make(chan struct{})
		close(output)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		status, err := endGroup(lateDone{ctx}, cmd.Process.Pid, testGrace, output)
		if !errors.Is(err, context.Canceled) || !status.Exited() || status.ExitStatus() != 0 {
			t.Fatalf("status %v, error %v; want exit 0 and the context's error", status, err)
		}
		waitEnded(t, []int{child}, 5*time.Second)
	}
}
