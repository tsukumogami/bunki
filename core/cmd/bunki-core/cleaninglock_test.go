package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// TestQuitWithoutTheCleaningLockAndItsOutputGone: when the clean-up can't be
// recorded, bunki-core says so on its standard error. A desktop app that died
// has closed that too, and failing to print there doesn't cut niwa's clean-up
// short.
func TestQuitWithoutTheCleaningLockAndItsOutputGone(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	niwa := slowCleanup(t, l, "1")
	data := filepath.Join(t.TempDir(), "data")
	// A folder where the lock's file goes can't be opened for writing.
	if err := os.MkdirAll(filepath.Join(data, "cleaning"), 0o700); err != nil {
		t.Fatal(err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	// Both outputs are the one pipe itself: startOn's standard error is read
	// by the test for as long as bunki-core runs, so it never breaks.
	c := coreProc{exited: make(chan error, 1), stderr: &syncBuffer{}, data: data}
	c.cmd = exec.Command(os.Args[0], "--port", "0", "--data-dir", data)
	c.cmd.Env = append(os.Environ(), coreEnv+"=1", "PATH="+niwa, "HOME="+l.Home, "CLAUDE_CONFIG_DIR="+l.ClaudeHome, "GORACE=atexit_sleep_ms=0")
	c.cmd.Stdout, c.cmd.Stderr = w, w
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
