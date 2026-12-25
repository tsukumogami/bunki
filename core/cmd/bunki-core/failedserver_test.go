package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// TestFailedServerSaysNiwaIsCleaningUp: a bunki-core whose server fails during
// a make prints api.CleaningLine while niwa cleans up, as one told to stop
// does, so the desktop app doesn't end it early. It lets niwa finish, and still
// exits 1 with the server's failure as its last error line (bunki#357).
func TestFailedServerSaysNiwaIsCleaningUp(t *testing.T) {
	t.Setenv(failServerEnv, "1")
	// Long enough that a loaded machine can't have niwa killed before the test
	// lets it finish.
	const grace = 2 * time.Minute
	t.Setenv(makeGraceEnv, grace.String())
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// niwa's clean-up ends only once the test has read the line.
	// The folder's removal ends it too, so a test that fails leaves none running.
	dir := t.TempDir()
	read := filepath.Join(dir, "read")
	niwa := slowCleanup(t, l, "0; while [ -d '"+dir+"' ] && [ ! -e '"+read+"' ]; do /bin/sleep 0.05; done")
	c := startProc(t, l, niwa)
	c.startMaking(t, niwa)
	if err := c.cmd.Process.Signal(syscall.SIGUSR1); err != nil {
		t.Fatal(err)
	}
	if line := c.stdout.waitLines(t, 2)[1]; line != api.CleaningLine {
		t.Errorf("bunki-core printed %q, want %q", line, api.CleaningLine)
	}
	c.checkRefused(t, cleaningWords)
	if err := os.WriteFile(read, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-c.exited:
		c.exited <- err
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			t.Errorf("bunki-core ended with %v, want exit status 1", err)
		}
	case <-time.After(grace):
		t.Fatalf("bunki-core is still running %s after niwa could finish: %s", grace, c.stderr.String())
	}
	if !exists(filepath.Join(niwa, "cleaned")) {
		t.Error("niwa was killed before it had cleaned up")
	}
	lines := strings.Split(strings.TrimSuffix(c.stderr.String(), "\n"), "\n")
	if last := lines[len(lines)-1]; !strings.Contains(last, "use of closed network connection") {
		t.Errorf("bunki-core's last error line is %q, want the server's failure", last)
	}
	if out := c.stdout.String(); strings.Count(out, "\n") != 2 {
		t.Errorf("bunki-core printed %q, want its address and one line", out)
	}
}
