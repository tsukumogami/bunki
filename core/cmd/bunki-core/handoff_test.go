package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// handOffCore is a test-built bunki-core running in a process of its own.
type handOffCore struct {
	s      started
	cmd    *exec.Cmd
	exited chan error
	stderr *syncBuffer
}

// startTestCore runs this test binary as bunki-core on l with data as its
// data directory and standing, when set, as BUNKI_TEST_STANDING_SECONDS.
// hook-path then names this binary, whose TestMain runs the hook.
func startTestCore(t *testing.T, l fixture.Layout, data, standing string) *handOffCore {
	t.Helper()
	cmd := exec.Command(os.Args[0], "--port", "0", "--data-dir", data)
	cmd.Env = append(os.Environ(), coreEnv+"=1", "PATH="+l.NiwaDir, "HOME="+l.Home, "CLAUDE_CONFIG_DIR="+l.ClaudeHome, "GORACE=atexit_sleep_ms=0")
	if standing != "" {
		cmd.Env = append(cmd.Env, standingEnv+"="+standing)
	}
	var stdout syncBuffer
	c := &handOffCore{cmd: cmd, exited: make(chan error, 1), stderr: &syncBuffer{}}
	cmd.Stdout, cmd.Stderr = &stdout, c.stderr
	ownSession(t, cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { c.exited <- cmd.Wait() }()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		err := <-c.exited
		c.exited <- err
	})
	link := stdout.waitLines(t, 1)[0]
	if !linkRe.MatchString(link) {
		t.Fatalf("bunki-core printed %q", link)
	}
	base, code, _ := strings.Cut(link, "#")
	c.s = started{l: l, base: base, origin: strings.TrimSuffix(base, "/"), code: code}
	return c
}

// quit sends bunki-core SIGTERM, as the desktop app does, and waits for it
// to exit 0.
func (c *handOffCore) quit(t *testing.T) {
	t.Helper()
	if err := c.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-c.exited:
		c.exited <- err
		if err != nil {
			t.Fatalf("bunki-core exited with %v: %s", err, c.stderr.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("bunki-core was still running 10s after SIGTERM: %s", c.stderr.String())
	}
}

// handOffDir makes a short data directory path, so its socket's path fits.
func handOffDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "bunki")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Errorf("removing %s: %v", dir, err)
		}
	})
	return filepath.Join(dir, "data")
}

// dataTree lists every path under data, relative to it.
func dataTree(t *testing.T, data string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(data, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(data, p)
		if err != nil {
			return err
		}
		out = append(out, rel)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

// checkHandedOff checks that task id is listed Waiting on a permission
// request with no card, and that its conversation holds no card and a
// notice with reason and the claude attach command.
func checkHandedOff(t *testing.T, c fixture.Client, id, reason string) {
	t.Helper()
	notice, err := c.WaitNotice(id, reason)
	if err != nil {
		t.Fatal(err)
	}
	if notice.Kind != "permission" || !strings.HasPrefix(notice.Attach, "claude attach ") {
		t.Fatalf("the notice reads %+v, want kind permission and a claude attach command", notice)
	}
	w, err := c.Wait(id)
	if err != nil {
		t.Fatal(err)
	}
	if w.Mark != "waiting" || w.Wait == nil || w.Wait.Kind != "permission" || w.Wait.Card {
		t.Fatalf("the task is listed %+v, want waiting on a permission request with no card", w)
	}
}

// waitHook waits for hook to end and fails unless it exited 0 with no
// output.
func waitHook(t *testing.T, hook *fixture.Hook, limit time.Duration, what string) time.Duration {
	t.Helper()
	began := time.Now()
	out, err := hook.Wait(limit)
	if err != nil || out != "" {
		t.Fatalf("%s: the hook ended with %v, printing %q; want exit 0 and nothing", what, err, out)
	}
	return time.Since(began)
}

// TestEndToEndHandOff runs the test-built bunki-core in its own process
// through each way a permission request is left to the session: held past
// the standing time (shortened to 2 seconds through
// BUNKI_TEST_STANDING_SECONDS), a hook killed mid-hold, bunki-core quitting
// mid-hold, and no bunki-core running. Each time the hook exits 0 with no
// output, and the task is listed Waiting on a permission request with no
// card and a hand-off notice in its conversation.
func TestEndToEndHandOff(t *testing.T) {
	t.Run("stood too long", func(t *testing.T) {
		l, err := fixture.Create(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		data := handOffDir(t)
		core := startTestCore(t, l, data, "2")
		cred := core.s.exchange(t)
		c := fixture.Client{Base: core.s.base, Origin: core.s.origin, Credential: cred}
		id := core.s.taskID(t, cred)
		before := dataTree(t, data)

		if err := fixture.SetPermissionPrompt(l); err != nil {
			t.Fatal(err)
		}
		hook, err := fixture.RunHook(data, l.Root, fixture.HookInput(fixture.SessionID, fixture.DeniedCommand))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.WaitCard(id, ""); err != nil {
			t.Fatal(err)
		}
		if w, err := c.Wait(id); err != nil || w.Wait == nil || !w.Wait.Card {
			t.Fatalf("while held the task is listed %+v (%v), want a card", w, err)
		}
		took := waitHook(t, hook, fixture.CardLimit, "held past the standing time")
		checkHandedOff(t, c, id, "stood_too_long")
		t.Logf("a request held past the 2s standing time: the hook ended %s later with exit 0 and no output, and the card became a stood_too_long notice", took.Round(100*time.Millisecond))

		if after := dataTree(t, data); strings.Join(after, "\n") != strings.Join(before, "\n") {
			t.Fatalf("the data directory holds %q, want only what it held before, %q", after, before)
		}

		// A new request for the session is held: its card replaces the
		// notice, and once it too stands too long the notice is back.
		hook, err = fixture.RunHook(data, l.Root, fixture.HookInput(fixture.SessionID, fixture.AllowedCommand))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.WaitCard(id, ""); err != nil {
			t.Fatal(err)
		}
		if _, notice, err := c.Notice(id); err != nil || notice != nil {
			t.Fatalf("with a new request held the notice is %+v (%v), want none", notice, err)
		}
		waitHook(t, hook, fixture.CardLimit, "the second request held past the standing time")
		checkHandedOff(t, c, id, "stood_too_long")

		// The session's record leaves waiting: bunki forgets, and a later
		// permission wait it never held reads not_held.
		if err := fixture.SetIdle(l); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(fixture.CardLimit)
		for {
			w, err := c.Wait(id)
			if err != nil {
				t.Fatal(err)
			}
			if w.Mark != "waiting" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the task is still listed %+v after its record went idle", w)
			}
			time.Sleep(100 * time.Millisecond)
		}
		if err := fixture.SetPermissionPrompt(l); err != nil {
			t.Fatal(err)
		}
		checkHandedOff(t, c, id, "not_held")
		t.Log("a new request's card replaced the notice; once the record left waiting, the next permission wait read not_held")
	})

	t.Run("killed, quit and no server", func(t *testing.T) {
		l, err := fixture.Create(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		data := handOffDir(t)
		core := startTestCore(t, l, data, "")
		cred := core.s.exchange(t)
		c := fixture.Client{Base: core.s.base, Origin: core.s.origin, Credential: cred}
		id := core.s.taskID(t, cred)
		if err := fixture.SetPermissionPrompt(l); err != nil {
			t.Fatal(err)
		}

		// The hook bunki-core holds is killed.
		hook, err := fixture.RunHook(data, l.Root, fixture.HookInput(fixture.SessionID, fixture.DeniedCommand))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.WaitCard(id, ""); err != nil {
			t.Fatal(err)
		}
		if err := hook.KillHook(); err != nil {
			t.Fatal(err)
		}
		waitHook(t, hook, fixture.CardLimit, "killed mid-hold")
		checkHandedOff(t, c, id, "not_held")
		t.Log("a hook killed mid-hold: the hook command exited 0 with no output, and the card became a not_held notice")

		// bunki-core quits holding a request.
		hook, err = fixture.RunHook(data, l.Root, fixture.HookInput(fixture.SessionID, fixture.AllowedCommand))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.WaitCard(id, ""); err != nil {
			t.Fatal(err)
		}
		began := time.Now()
		core.quit(t)
		waitHook(t, hook, api.ShutdownLimit, "bunki-core quit mid-hold")
		t.Logf("bunki-core quit holding a request: the hook ended %s after SIGTERM with exit 0 and no output", time.Since(began).Round(10*time.Millisecond))

		// No bunki-core runs.
		hook, err = fixture.RunHook(data, l.Root, fixture.HookInput(fixture.SessionID, fixture.DeniedCommand))
		if err != nil {
			t.Fatal(err)
		}
		waitHook(t, hook, fixture.CardLimit, "no bunki-core running")

		// The next bunki-core never held the standing request.
		next := startTestCore(t, l, data, "")
		cred = next.s.exchange(t)
		c = fixture.Client{Base: next.s.base, Origin: next.s.origin, Credential: cred}
		checkHandedOff(t, c, next.s.taskID(t, cred), "not_held")
		t.Log("with no bunki-core running the hook exited 0 with no output, and the next start shows a not_held notice")
	})
}
