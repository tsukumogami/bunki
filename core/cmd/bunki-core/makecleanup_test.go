package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// slowCleanup is the folder of a niwa whose make takes cleanup, a sleep's
// argument, to clean up once it gets SIGTERM, as niwa's own can
// (tsukumogami/niwa#1842). It writes making beside itself as the make starts,
// and cleaned once the clean-up is done, which a SIGKILL before then
// prevents. Everything but a make goes to l's fake niwa.
//
// The long sleep, standing in for git, starts before the handler is set: a
// child forked with one set loses a SIGTERM that lands before its exec, and
// would then hold niwa's output until the grace is up. The clean-up kills it
// first all the same, so one that ignores SIGTERM doesn't hold it either. The
// script then loops over short sleeps: in macOS's bash 3.2 a signal that lands
// around a wait can go untaken until the child ends, or crash the shell. A
// short sleep that misses the signal delays the handler by about its length.
// The loop is counted so a script nobody stops ends by itself, after a minute
// or so.
func slowCleanup(t *testing.T, l fixture.Layout, cleanup string) (dir string) {
	t.Helper()
	dir = t.TempDir()
	script := `#!/bin/sh
if [ "$1 $2" != "workspace make" ]; then exec '` + filepath.Join(l.NiwaDir, "niwa") + `' "$@"; fi
/bin/sleep 60 &
trap 'kill -KILL $! 2>/dev/null; /bin/sleep ` + cleanup + `; echo done > "` + dir + `/cleaned"; exit 1' TERM
echo $$ > '` + dir + `/making'
# Not a wait: a SIGTERM that lands around one can go untaken or crash the shell.
i=0; while [ $i -lt 1200 ]; do /bin/sleep 0.05; i=$((i+1)); done
`
	if err := os.WriteFile(filepath.Join(dir, "niwa"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// coreProc is bunki-core in its own process, as the desktop app runs it.
type coreProc struct {
	started
	cmd    *exec.Cmd
	exited chan error
	stdout *syncBuffer
	stderr *syncBuffer
	data   string
}

// startProc starts bunki-core on niwaDir's niwa and returns once it has
// printed its address.
func startProc(t *testing.T, l fixture.Layout, niwaDir string) coreProc {
	t.Helper()
	c := coreProc{exited: make(chan error, 1), stdout: &syncBuffer{}, stderr: &syncBuffer{}, data: filepath.Join(t.TempDir(), "data")}
	c.cmd = exec.Command(os.Args[0], "--port", "0", "--data-dir", c.data)
	c.cmd.Env = append(os.Environ(), coreEnv+"=1", "PATH="+niwaDir, "HOME="+l.Home, "CLAUDE_CONFIG_DIR="+l.ClaudeHome, "GORACE=atexit_sleep_ms=0")
	c.cmd.Stdout, c.cmd.Stderr = c.stdout, c.stderr
	ownSession(t, c.cmd)
	if err := c.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { c.exited <- c.cmd.Wait() }()
	t.Cleanup(func() {
		_ = c.cmd.Process.Kill()
		<-c.exited
	})
	base, code, _ := strings.Cut(c.stdout.waitLines(t, 1)[0], "#")
	c.started = started{l: l, base: base, origin: strings.TrimSuffix(base, "/"), code: code}
	return c
}

// startMaking asks c for a make and returns once niwaDir's niwa is making.
func (c coreProc) startMaking(t *testing.T, niwaDir string) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"name": fixture.MakeWorkspaceName, "folder": filepath.Join(t.TempDir(), fixture.MakeWorkspaceName), "repos": []string{"https://example.test/api.git"}})
	if err != nil {
		t.Fatal(err)
	}
	status, res, raw := c.postMake(t, map[string]string{guard.CredentialHeader: c.exchange(t), "Origin": c.origin}, string(body))
	if status != 200 || res.ID == "" {
		t.Fatalf("make = %d %s", status, raw)
	}
	deadline := time.Now().Add(20 * time.Second)
	for !exists(filepath.Join(niwaDir, "making")) {
		if time.Now().After(deadline) {
			t.Fatal("niwa didn't start the make")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// stop sends c SIGTERM.
func (c coreProc) stop(t *testing.T) {
	t.Helper()
	if err := c.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
}

// waitExit waits for c to exit 0 within limit and returns how long that took.
func (c coreProc) waitExit(t *testing.T, limit time.Duration) time.Duration {
	t.Helper()
	began := time.Now()
	select {
	case err := <-c.exited:
		c.exited <- err
		if err != nil {
			t.Errorf("bunki-core exited with %v: %s", err, c.stderr.String())
		}
	case <-time.After(limit):
		t.Fatalf("bunki-core is still running %s after it was told to stop: %s", limit, c.stderr.String())
	}
	return time.Since(began)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// TestQuitWaitsForNiwasCleanup: bunki-core told to stop during a make lets a
// niwa that needs 5 seconds to clean up finish (bunki#315).
func TestQuitWaitsForNiwasCleanup(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	niwa := slowCleanup(t, l, "5")
	c := startProc(t, l, niwa)
	c.startMaking(t, niwa)
	c.stop(t)
	took := c.waitExit(t, 20*time.Second)
	if !exists(filepath.Join(niwa, "cleaned")) {
		t.Fatalf("niwa gets %s to clean up before bunki kills it, and needed 5s", took.Round(100*time.Millisecond))
	}
	// Not the whole time niwa may take: bunki-core ends once niwa has.
	if took > 8*time.Second {
		t.Errorf("bunki-core exited %s after SIGTERM, long after niwa's 5s clean-up", took)
	}
	t.Logf("bunki-core exited %s after SIGTERM", took.Round(time.Millisecond))
}
