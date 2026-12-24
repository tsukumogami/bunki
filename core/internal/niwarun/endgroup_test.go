package niwarun

import (
	"context"
	"errors"
	"path/filepath"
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

// TestEndingNiwaBeforeAQuietChild: a child that ignores SIGTERM and holds
// none of niwa's output ends too when niwa itself ends within the grace. The
// run doesn't wait for the rest of the grace, and niwa keeps the exit status
// it ended with, though the group gets SIGKILL just as niwa goes.
func TestEndingNiwaBeforeAQuietChild(t *testing.T) {
	for range 20 {
		pids := filepath.Join(t.TempDir(), "pids")
		dir := fakeNiwa(t, "trap '' TERM\n/bin/sleep 60 >/dev/null 2>&1 &\ntrap 'exit 7' TERM\necho \"$$ $!\" > '"+pids+"'\necho '{}'\nwait\n")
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
	lines, wait := Runner{SearchPath: []string{"/bin", "/usr/bin", dir}}.Make(ctx, testGrace, name, f, repos)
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
