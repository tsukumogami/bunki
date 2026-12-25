package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// ownSession has cmd, a bunki-core the test hasn't started yet, lead a
// session of its own, and ends whatever still runs in that session when the
// test is over. Every test that keeps a bunki-core process running calls it;
// one that expects bunki-core to refuse and exit needn't.
//
// Ending bunki-core isn't enough: it gives niwa and koto process groups of
// their own, so one it was killed over runs on, and can make its log in the
// test's temporary directory while that is being removed (bunki#405). They
// stay in its session, also once it's gone.
//
// Leading a session, bunki-core leads its process group too, which the tests
// that signal its whole group rely on. Ctrl-C on go test doesn't reach it.
//
// Call it after making the test's temporary directories and before
// registering the clean-up that ends cmd: clean-ups run last to first, so
// this one then runs between ending cmd and removing them. A check that bunki-core
// ends its own children belongs in the test's body, which is over before
// any clean-up runs.
func ownSession(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	t.Cleanup(func() {
		if cmd.Process == nil {
			return // it never started.
		}
		found, err := endSession(cmd.Process.Pid)
		if len(found) > 0 {
			t.Logf("ended %v, still in bunki-core's session", found)
		}
		if err != nil {
			t.Errorf("ending what bunki-core left running: %v", err)
		}
	})
}

// endSession kills every process in session sid, returns once none runs, and
// says which it found. It refuses the test's own session, and ids no bunki-core can have.
func endSession(sid int) (found []int, err error) {
	own, err := sessionOf(os.Getpid())
	if err != nil {
		return found, err
	}
	if sid <= 1 || sid == own {
		return found, fmt.Errorf("session %d isn't one a test may end", sid)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		left, err := inSession(sid)
		if err != nil {
			return found, err
		}
		if len(left) == 0 {
			return found, nil
		}
		if time.Now().After(deadline) {
			return found, fmt.Errorf("processes %v of session %d still run after being killed", left, sid)
		}
		for _, pid := range left {
			if !slices.Contains(found, pid) {
				found = append(found, pid)
			}
			if err := killIn(sid, pid); err != nil {
				return found, err
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// killIn kills process pid if it's in session sid at this moment: since it
// was listed it may have ended, and its id may be another process's now.
func killIn(sid, pid int) error {
	got, err := sessionOf(pid)
	if errors.Is(err, syscall.ESRCH) || err == nil && got != sid {
		return nil
	}
	if err != nil {
		return err
	}
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("killing process %d: %w", pid, err)
	}
	return nil
}

// sessionOf returns the id of the session process pid is in. The system is
// asked, since macOS's ps can't print it.
func sessionOf(pid int) (int, error) {
	sid, _, errno := syscall.Syscall(syscall.SYS_GETSID, uintptr(pid), 0, 0)
	if errno != 0 {
		return 0, fmt.Errorf("the session of process %d: %w", pid, errno)
	}
	return int(sid), nil
}

// inSession returns the processes that run in session sid. One that has
// ended and only waits to be collected isn't among them. A listing it can't
// read, or that lacks this very process, is an error rather than nobody.
func inSession(sid int) ([]int, error) {
	// By its full path, since a test may have put its own folder on PATH.
	out, err := exec.Command("/bin/ps", "-A", "-o", "pid=", "-o", "stat=").Output()
	if err != nil {
		return nil, fmt.Errorf("listing processes: %w", err)
	}
	var pids []int
	seen := false
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			return nil, fmt.Errorf("listing processes: ps printed a line of %d fields, want 2", len(f))
		}
		pid, err := strconv.Atoi(f[0])
		if err != nil {
			return nil, fmt.Errorf("listing processes: %w", err)
		}
		seen = seen || pid == os.Getpid()
		if strings.HasPrefix(f[1], "Z") {
			continue
		}
		got, err := sessionOf(pid)
		if errors.Is(err, syscall.ESRCH) {
			continue // it ended since.
		}
		if err != nil {
			return nil, err
		}
		if got == sid {
			pids = append(pids, pid)
		}
	}
	if !seen {
		return nil, errors.New("listing processes: this test's own isn't there")
	}
	return pids, nil
}

// TestEndSessionKillsOnlyThatSession: the clean-up ends a session's
// processes and no others: not the test's own session, not id 0 or 1, not a
// process that is no longer in the session it was listed in, and nothing at
// all for a bunki-core that never started.
func TestEndSessionKillsOnlyThatSession(t *testing.T) {
	own, err := sessionOf(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	// sleeper starts a sleep, in a session of its own when apart is set, and
	// returns its id and a channel closed once it has ended.
	sleeper := func(apart bool) (int, <-chan struct{}) {
		cmd := exec.Command("/bin/sleep", "600")
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: apart}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		ended := make(chan struct{})
		go func() { _ = cmd.Wait(); close(ended) }()
		t.Cleanup(func() { _ = cmd.Process.Kill(); <-ended })
		return cmd.Process.Pid, ended
	}
	mine, mineEnded := sleeper(false)
	other, otherEnded := sleeper(true)
	target, targetEnded := sleeper(true)

	for _, sid := range []int{-1, 0, 1, own} {
		// It refuses before it looks for anything, so it has found nothing.
		if found, err := endSession(sid); err == nil || len(found) > 0 {
			t.Errorf("endSession(%d) = %v, %v, want a refusal", sid, found, err)
		}
	}
	if err := killIn(target, other); err != nil {
		t.Errorf("a process of another session: %v", err)
	}
	if left, err := inSession(target); err != nil || len(left) != 1 || left[0] != target {
		t.Errorf("inSession(%d) = %v, %v, want that process alone", target, left, err)
	}
	if found, err := endSession(target); err != nil || !slices.Equal(found, []int{target}) {
		t.Errorf("endSession(%d) = %v, %v, want that process alone", target, found, err)
	}
	select {
	case <-targetEnded:
	case <-time.After(10 * time.Second):
		t.Error("the session's process still runs")
	}
	t.Run("never started", func(t *testing.T) {
		ownSession(t, exec.Command(t.TempDir()+"/missing"))
	})
	for name, p := range map[string]struct {
		pid   int
		ended <-chan struct{}
	}{"the test's own session": {mine, mineEnded}, "another session": {other, otherEnded}} {
		select {
		case <-p.ended:
			t.Errorf("a process of %s was killed", name)
		default:
			if err := syscall.Kill(p.pid, 0); err != nil {
				t.Errorf("a process of %s: %v", name, err)
			}
		}
	}
}
