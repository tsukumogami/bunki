package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// What a bunki-core refused its data folder says: the folder is in use, or an
// earlier bunki-core on it waits only for niwa to clean up.
const (
	inUseWords    = "another bunki-core is already using this data directory"
	cleaningWords = "an earlier bunki-core is still waiting for niwa to clean up; start bunki-core again in a few seconds"
)

// checkRefused starts another bunki-core on c's data folder and checks that it
// exits 1 with words on its last error line and nothing on standard output.
func (c coreProc) checkRefused(t *testing.T, words string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	again := exec.CommandContext(ctx, os.Args[0], "--port", "0", "--data-dir", c.data)
	again.Env = c.cmd.Env
	var stdout, stderr bytes.Buffer
	again.Stdout, again.Stderr = &stdout, &stderr
	if err := again.Start(); err != nil {
		t.Fatal(err)
	}
	err := again.Wait()
	if code := again.ProcessState.ExitCode(); code != 1 {
		t.Errorf("a second bunki-core ended with %v, want exit status 1", err)
	}
	lines := strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n")
	if got, want := lines[len(lines)-1], "bunki-core: "+c.data+": "+words; got != want {
		t.Errorf("a second bunki-core's last error line is %q, want %q", got, want)
	}
	for _, other := range []string{inUseWords, cleaningWords} {
		if other != words && strings.Contains(stderr.String(), other) {
			t.Errorf("a second bunki-core said %q: %s", other, stderr.String())
		}
	}
	if stdout.Len() != 0 {
		t.Errorf("a second bunki-core printed %q, want nothing", stdout.String())
	}
}

// startAfter starts a bunki-core on the data folder c has left and returns
// once it has printed its address.
func (c coreProc) startAfter(t *testing.T, niwaDir string) coreProc {
	t.Helper()
	stdout := &syncBuffer{}
	next := startOn(t, c.l, niwaDir, c.data, stdout)
	next.stdout = stdout
	next.started = linked(c.l, stdout.waitLines(t, 1)[0])
	return next
}

// TestStartDuringACleanupSaysSo: a bunki-core started while an earlier one
// waits for niwa to clean up says that, not that the data folder is in use,
// and one started after that works (bunki#354).
func TestStartDuringACleanupSaysSo(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	niwa := slowCleanup(t, l, "3")
	c := startProc(t, l, niwa)
	c.startMaking(t, niwa)
	c.stop(t)
	if line := c.stdout.waitLines(t, 2)[1]; line != api.CleaningLine {
		t.Errorf("bunki-core printed %q, want %q", line, api.CleaningLine)
	}
	c.checkRefused(t, cleaningWords)
	c.waitExit(t, api.MakeGrace)
	if !exists(filepath.Join(niwa, "cleaned")) {
		t.Error("niwa was killed before it had cleaned up")
	}
	c.startAfter(t, niwa)
}

// TestStartDuringAMakeSaysInUse: a make alone isn't a clean-up. Until the
// first bunki-core is told to stop, its data folder is in use.
func TestStartDuringAMakeSaysInUse(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	niwa := slowCleanup(t, l, "0")
	c := startProc(t, l, niwa)
	c.startMaking(t, niwa)
	c.checkRefused(t, inUseWords)
	// Stopped rather than killed, so no niwa is left running.
	c.stop(t)
	c.waitExit(t, api.MakeGrace)
}

// TestStartAfterAKillDuringACleanup: a bunki-core killed during niwa's
// clean-up leaves the cleaning file but not its lock, so the next one starts
// at once, and one beside that reads that the folder is in use.
func TestStartAfterAKillDuringACleanup(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	niwa := slowCleanup(t, l, "30")
	c := startProc(t, l, niwa)
	// Killing bunki-core leaves niwa's processes running: its sleep on every
	// system, and niwa itself where there's no parent-death signal. They're
	// one process group, which niwa leads.
	t.Cleanup(func() {
		b, err := os.ReadFile(filepath.Join(niwa, "making"))
		if err != nil {
			return // niwa never started the make.
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil || pid <= 1 {
			t.Errorf("niwa wrote %q, want its process id", b)
			return
		}
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	})
	c.startMaking(t, niwa)
	c.stop(t)
	if line := c.stdout.waitLines(t, 2)[1]; line != api.CleaningLine {
		t.Errorf("bunki-core printed %q, want %q", line, api.CleaningLine)
	}
	if err := c.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	c.exited <- <-c.exited // startProc's cleanup reads it again.

	next := c.startAfter(t, niwa)
	if exists(filepath.Join(niwa, "cleaned")) {
		t.Error("niwa had cleaned up, so bunki-core wasn't killed during the clean-up")
	}
	if !exists(filepath.Join(c.data, "cleaning")) {
		t.Error("the killed bunki-core left no cleaning file")
	}
	next.checkRefused(t, inUseWords)
}
