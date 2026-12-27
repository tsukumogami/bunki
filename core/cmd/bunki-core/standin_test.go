package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// TestEndedCoreLeavesNoStandIn: a test that ends its bunki-core while a niwa
// it started is still busy leaves none running, so nothing writes into the
// test's temporary directory while that is being removed (bunki#405). The
// niwa here is slow on purpose: it goes on making files in its own folder,
// where the fake niwa would make its log, until it's killed.
func TestEndedCoreLeavesNoStandIn(t *testing.T) {
	t.Run("ended by its clean-up", func(t *testing.T) { endOverSlowNiwa(t, false) })
	t.Run("killed by the test", func(t *testing.T) { endOverSlowNiwa(t, true) })
}

// endOverSlowNiwa runs a test that ends its bunki-core over a slow niwa,
// itself when kill is set, and checks that niwa is gone once it's over.
func endOverSlowNiwa(t *testing.T, kill bool) {
	t.Helper()
	pidFile := filepath.Join(t.TempDir(), "pid")
	niwa := 0
	t.Cleanup(func() {
		if niwa > 1 {
			_ = syscall.Kill(-niwa, syscall.SIGKILL)
		}
	})
	t.Run("test", func(t *testing.T) {
		l, err := fixture.Create(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		real := filepath.Join(l.Home, "niwa")
		if err := os.Rename(filepath.Join(l.NiwaDir, "niwa"), real); err != nil {
			t.Fatal(err)
		}
		// Only the task list's listing is slow: bunki-core waits for the
		// version probe before it prints its address.
		// true, and not ":", after which a failed write would end the shell.
		script := `#!/bin/sh
if [ ! -e '` + pidFile + `.go' ]; then exec '` + real + `' "$@"; fi
echo $$ > '` + pidFile + `'
i=0; while :; do true > '` + l.NiwaDir + `'/late.$i; i=$(((i+1)%500)); done 2>/dev/null
`
		if err := os.WriteFile(filepath.Join(l.NiwaDir, "niwa"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		c := startTestCore(t, l, handOffDir(t), "")
		if err := os.WriteFile(pidFile+".go", nil, 0o600); err != nil {
			t.Fatal(err)
		}
		client, err := fixture.Connect(c.s.base + "#" + c.s.code)
		if err != nil {
			t.Fatal(err)
		}
		// A request can join a listing from before the niwa turned slow, so
		// it asks again until one hangs; that one fails as bunki-core ends.
		go func() {
			for err := error(nil); err == nil; time.Sleep(10 * time.Millisecond) {
				err = client.Do("GET", "api/tasks", "", new(any))
			}
		}()
		for deadline := time.Now().Add(20 * time.Second); niwa == 0; time.Sleep(10 * time.Millisecond) {
			if b, err := os.ReadFile(pidFile); err == nil {
				niwa, _ = strconv.Atoi(strings.TrimSpace(string(b)))
			}
			if time.Now().After(deadline) {
				t.Fatalf("bunki-core never ran the slow niwa; its stderr is %q", c.stderr.String())
			}
		}
		if kill {
			if err := c.cmd.Process.Kill(); err != nil {
				t.Fatal(err)
			}
			c.exited <- <-c.exited // startTestCore's clean-up reads it again.
		}
	})
	if niwa == 0 {
		return
	}
	// A killed process keeps its id until the system collects it.
	for deadline := time.Now().Add(5 * time.Second); !errors.Is(syscall.Kill(niwa, 0), syscall.ESRCH); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the slow niwa (pid %d) outlived the test that ended its bunki-core", niwa)
		}
	}
	niwa = 0 // it's gone, so there's nothing left for the clean-up to kill.
}
