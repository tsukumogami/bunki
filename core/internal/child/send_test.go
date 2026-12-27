package child

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// deaf is a program that never reads its input, so a message longer than a pipe
// holds is never written whole.
func deaf(t *testing.T) Program {
	t.Helper()
	path := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexec sleep 600\n"), 0o700); err != nil { //nolint:gosec // a program has to be executable
		t.Fatal(err)
	}
	p, err := NewProgram(path)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// With no turn running, Send returns only once the message is written, and with
// an error as soon as the process is being ended.
func TestSendWaitsForTheWrite(t *testing.T) {
	t.Parallel()
	c, err := Start(testLaunch(t), sessionID(t), testOwn(t), nil, withProgram(deaf(t)))
	if err != nil {
		t.Fatal(err)
	}
	// The whole ladder, so a failure here leaves no process.
	defer func() { _ = c.EndNow(context.Background()) }()
	sent := make(chan error, 1)
	go func() { sent <- c.Send(strings.Repeat("x", 4<<20)) }()
	wait(t, c, TurnStarted)

	// Behind it, a message is only queued.
	if err := c.Send("behind it"); err != nil {
		t.Errorf("a message behind a turn: %v", err)
	}
	select {
	case err := <-sent:
		t.Fatalf("Send answers %v for a message that isn't written", err)
	case <-time.After(300 * time.Millisecond):
	}

	ended := make(chan error, 1)
	go func() { ended <- c.End(context.Background()) }()
	select {
	case err := <-sent:
		if !errors.Is(err, ErrEnded) {
			t.Errorf("Send answers %v once the process is being ended", err)
		}
	case <-time.After(Grace):
		t.Error("Send waits on although the process is being ended")
	}
	if err := <-ended; err != nil {
		t.Fatal(err)
	}
	if ev := wait(t, c, Exited); !slices.Equal(ev.Unsent, []string{"behind it"}) {
		t.Errorf("%q came back unsent", ev.Unsent)
	}
	if err := c.Send("late"); !errors.Is(err, ErrEnded) {
		t.Errorf("Send answers %v after the exit", err)
	}
}

// A message that Send answered for is in the process's hands, so an end right
// after it still finds it read.
func TestASentMessageIsWritten(t *testing.T) {
	t.Parallel()
	log := filepath.Join(t.TempDir(), "log")
	c := begin(t, testLaunch(t, "--fake-log", log), nil)
	send(t, c, "hello")
	if err := c.End(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, lines := readLog(t, log)
	if !slices.ContainsFunc(lines, func(l map[string]any) bool { return l["type"] == "user" }) {
		t.Errorf("the process read %v", lines)
	}
}

// Nothing that says a session was started from another one gets to it, whoever
// put it back.
func TestStartRefusesAnotherSessionsVariables(t *testing.T) {
	t.Parallel()
	for _, entry := range []string{"CLAUDECODE=1", "CLAUDECODE=", "CLAUDE_CODE_ENTRYPOINT=made-up"} {
		l := testLaunch(t)
		l.Env = append(l.Env, entry)
		c, err := Start(l, sessionID(t), testOwn(t), nil, withProgram(scripted))
		if err == nil {
			_ = c.EndNow(context.Background())
			t.Errorf("a session was started with %s", entry)
		} else if name, value, _ := strings.Cut(entry, "="); !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "made-up") {
			t.Errorf("with %s=%s the error is %q", name, value, err)
		}
	}
	// A person's setting isn't one, however alike its name.
	l := testLaunch(t)
	l.Env = append(l.Env, "CLAUDE_CONFIG_DIR=/config", "CLAUDECODE_X=1")
	c, err := Start(l, sessionID(t), testOwn(t), nil, withProgram(scripted))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.End(context.Background()); err != nil {
		t.Error(err)
	}
}
