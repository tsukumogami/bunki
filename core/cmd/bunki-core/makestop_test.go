package main

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/makes"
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
// A bunki-core started meanwhile on the same port and data folder is refused,
// saying that an earlier one still waits for niwa.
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
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	again := exec.CommandContext(ctx, os.Args[0], "--port", strings.TrimPrefix(c.origin, "http://127.0.0.1:"), "--data-dir", c.data)
	again.Env = c.cmd.Env
	out, err := again.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "an earlier bunki-core is still waiting for niwa to clean up; start bunki-core again in a few seconds") {
		t.Errorf("a second bunki-core started while the first waited for niwa ended with %v: %s", err, out)
	}
	took := c.waitExit(t, api.ShutdownLimit)
	if !exists(filepath.Join(niwa, "cleaned")) {
		t.Error("niwa was killed before it had cleaned up")
	}
	t.Logf("bunki-core exited %s later", took.Round(time.Millisecond))
	if out := c.stdout.String(); strings.Count(out, "\n") != 2 {
		t.Errorf("bunki-core printed %q, want its address and one line", out)
	}
}

// startOn is startProc for a test that brings its own data folder or standard
// output. The caller reads the address, and sets started from it with linked.
func startOn(t *testing.T, l fixture.Layout, niwaDir, data string, stdout io.Writer) coreProc {
	t.Helper()
	c := coreProc{exited: make(chan error, 1), stderr: &syncBuffer{}, data: data}
	c.cmd = exec.Command(os.Args[0], "--port", "0", "--data-dir", data)
	c.cmd.Env = append(os.Environ(), coreEnv+"=1", "PATH="+niwaDir, "HOME="+l.Home, "CLAUDE_CONFIG_DIR="+l.ClaudeHome, "GORACE=atexit_sleep_ms=0")
	c.cmd.Stdout, c.cmd.Stderr = stdout, c.stderr
	ownSession(t, c.cmd)
	if err := c.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { c.exited <- c.cmd.Wait() }()
	t.Cleanup(func() {
		_ = c.cmd.Process.Kill()
		<-c.exited
	})
	return c
}

// linked is the bunki-core that printed link as its address.
func linked(l fixture.Layout, link string) started {
	base, code, _ := strings.Cut(strings.TrimSpace(link), "#")
	return started{l: l, base: base, origin: strings.TrimSuffix(base, "/"), code: code}
}

// TestQuitWithItsOutputGone: a desktop app that died has closed bunki-core's
// output too, and failing to print there doesn't cut niwa's clean-up short.
func TestQuitWithItsOutputGone(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	niwa := slowCleanup(t, l, "1")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	c := startOn(t, l, niwa, filepath.Join(t.TempDir(), "data"), w)
	_ = w.Close()
	link, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	c.started = linked(l, link)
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

// TestQuitDuringARetry: a stop with a retry in flight prints api.CleaningLine
// and lets niwa finish a clean-up longer than api.RunGrace, as for a make.
func TestQuitDuringARetry(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	niwa := t.TempDir()
	// Its order, its kill and its loop have the reasons slowCleanup gives.
	script := `#!/bin/sh
if [ "$1 $2" != "workspace retry" ]; then exec '` + filepath.Join(l.NiwaDir, "niwa") + `' "$@"; fi
/bin/sleep 60 &
trap 'kill -KILL $! 2>/dev/null; /bin/sleep 3; echo done > "` + niwa + `/cleaned"; exit 1' TERM
echo $$ > '` + niwa + `/retrying'
# Not a wait: a SIGTERM that lands around one can go untaken or crash the shell.
i=0; while [ $i -lt 1200 ]; do /bin/sleep 0.05; i=$((i+1)); done
`
	if err := os.WriteFile(filepath.Join(niwa, "niwa"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(t.TempDir(), "acme")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	const id = "aaaaaaaaaaaaaaa1"
	data := filepath.Join(t.TempDir(), "data")
	plantRecord(t, data, id+".json", recordJSON(t, makes.Record{V: 1, ID: id, Name: "acme", Folder: folder, Lines: []string{"https://example.test/web.git"}, Listed: true,
		Repos: []makes.Repo{{Name: "web", State: makes.RepoFailed, Reason: "clone-failed"}}, Steps: []makes.Step{}, Last: makes.RecordLast{Result: makes.NotFinished, Reason: makes.ReasonNotCloned}}))
	stdout := &syncBuffer{}
	c := startOn(t, l, niwa, data, stdout)
	c.stdout = stdout
	c.started = linked(l, stdout.waitLines(t, 1)[0])
	if status, _, raw := c.postRetry(t, c.exchange(t), id, `{"repo":"web"}`); status != 200 {
		t.Fatalf("retry = %d %s", status, raw)
	}
	deadline := time.Now().Add(20 * time.Second)
	for !exists(filepath.Join(niwa, "retrying")) {
		if time.Now().After(deadline) {
			t.Fatal("niwa didn't start the retry")
		}
		time.Sleep(20 * time.Millisecond)
	}
	c.stop(t)
	if line := c.stdout.waitLines(t, 2)[1]; line != api.CleaningLine {
		t.Errorf("bunki-core printed %q, want %q", line, api.CleaningLine)
	}
	took := c.waitExit(t, api.MakeGrace)
	if !exists(filepath.Join(niwa, "cleaned")) {
		t.Error("niwa was killed before it had cleaned up")
	}
	t.Logf("bunki-core exited %s later", took.Round(time.Millisecond))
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
