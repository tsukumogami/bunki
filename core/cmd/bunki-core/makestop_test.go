package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// TestMakeStopLimits: niwa gets longer than the 10 seconds it may take, and
// the limits around that fit inside each other, up to the desktop app's,
// which also knows the line bunki-core prints. The other stops keep theirs.
func TestMakeStopLimits(t *testing.T) {
	if makeGrace != api.MakeGrace || api.MakeGrace <= 10*time.Second || api.MakeGrace > 12*time.Second {
		t.Errorf("a make's grace is %s (api.MakeGrace %s), want a little over 10s", makeGrace, api.MakeGrace)
	}
	if api.MakeGrace+niwarun.KillWait >= api.MakeShutdownLimit {
		t.Errorf("MakeGrace %s plus KillWait %s isn't below MakeShutdownLimit %s", api.MakeGrace, niwarun.KillWait, api.MakeShutdownLimit)
	}
	if api.RunGrace != 2*time.Second || api.ShutdownLimit != 3*time.Second {
		t.Errorf("RunGrace %s and ShutdownLimit %s, want 2s and 3s", api.RunGrace, api.ShutdownLimit)
	}
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "desktop", "src", "main", "core.ts"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`export const MAKE_STOP_TIMEOUT_MS = (\d+);`).FindSubmatch(src)
	if m == nil {
		t.Fatal("no MAKE_STOP_TIMEOUT_MS in desktop/src/main/core.ts")
	}
	ms, err := strconv.Atoi(string(m[1]))
	if err != nil {
		t.Fatal(err)
	}
	if time.Duration(ms)*time.Millisecond <= api.MakeShutdownLimit {
		t.Errorf("the app waits %d ms, not past MakeShutdownLimit %s", ms, api.MakeShutdownLimit)
	}
	if !strings.Contains(string(src), `export const CLEANING_LINE = "`+api.CleaningLine+`";`) {
		t.Errorf("CLEANING_LINE in desktop/src/main/core.ts isn't %q", api.CleaningLine)
	}
}

// TestQuitSaysNiwaIsCleaningUp: a stop with a make in flight prints
// api.CleaningLine at once, and ends when niwa does rather than at the grace.
// A bunki-core started meanwhile on the same port and data folder is refused.
func TestQuitSaysNiwaIsCleaningUp(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	niwa := slowCleanup(t, l, "2")
	c := startProc(t, l, niwa)
	c.startMaking(t, niwa)
	c.stop(t)
	if line := c.stdout.waitLines(t, 2)[1]; line != api.CleaningLine {
		t.Errorf("bunki-core printed %q, want %q", line, api.CleaningLine)
	}
	if exists(filepath.Join(niwa, "cleaned")) {
		t.Error("the line came only after niwa had cleaned up")
	}
	again := exec.Command(os.Args[0], "--port", strings.TrimPrefix(c.origin, "http://127.0.0.1:"), "--data-dir", c.data)
	again.Env = c.cmd.Env
	out, err := again.CombinedOutput()
	if err == nil {
		t.Error("a second bunki-core started while the first waited for niwa")
	}
	t.Logf("one started meanwhile says: %s", out)
	took := c.waitExit(t, api.ShutdownLimit)
	if !exists(filepath.Join(niwa, "cleaned")) {
		t.Error("niwa was killed before it had cleaned up")
	}
	t.Logf("bunki-core exited %s later", took.Round(time.Millisecond))
	if out := c.stdout.String(); strings.Count(out, "\n") != 2 {
		t.Errorf("bunki-core printed %q, want its address and one line", out)
	}
}

// TestQuitWithItsOutputGone: a desktop app that died has closed bunki-core's
// output too, and failing to print there doesn't cut niwa's clean-up short.
func TestQuitWithItsOutputGone(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	niwa := slowCleanup(t, l, "1")
	c := coreProc{exited: make(chan error, 1), stderr: &syncBuffer{}}
	c.cmd = exec.Command(os.Args[0], "--port", "0", "--data-dir", filepath.Join(t.TempDir(), "data"))
	c.cmd.Env = append(os.Environ(), coreEnv+"=1", "PATH="+niwa, "HOME="+l.Home, "CLAUDE_CONFIG_DIR="+l.ClaudeHome, "GORACE=atexit_sleep_ms=0")
	c.cmd.Stderr = c.stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	c.cmd.Stdout = w
	if err := c.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { c.exited <- c.cmd.Wait() }()
	t.Cleanup(func() {
		_ = c.cmd.Process.Kill()
		<-c.exited
	})
	_ = w.Close()
	link, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	base, code, _ := strings.Cut(strings.TrimSpace(link), "#")
	c.started = started{l: l, base: base, origin: strings.TrimSuffix(base, "/"), code: code}
	c.startMaking(t, niwa)
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	c.stop(t)
	c.waitExit(t, api.ShutdownLimit)
	if !exists(filepath.Join(niwa, "cleaned")) {
		t.Error("bunki-core ended before niwa had cleaned up")
	}
}

// TestQuitWithoutAMakePrintsNoLine: only a make or a retry lengthens the
// desktop app's wait.
func TestQuitWithoutAMakePrintsNoLine(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := startProc(t, l, l.NiwaDir)
	c.stop(t)
	c.waitExit(t, api.ShutdownLimit)
	if out := c.stdout.String(); strings.Count(out, "\n") != 1 || strings.Contains(out, api.CleaningLine) {
		t.Errorf("bunki-core printed %q, want its address alone", out)
	}
}
