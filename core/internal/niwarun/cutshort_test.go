package niwarun

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// What a niwa leaves running when it ends, holding one of its outputs open
// for longer than KillWait, so a run that waits for the end of it is cut
// short.
const (
	holdsStderr = "sleep 5 </dev/null >/dev/null &\n"
	holdsStdout = "sleep 5 </dev/null 2>/dev/null &\n"
)

// endingNiwa writes a niwa that notes each call as a line in calls, beside
// it, prints errText on standard error and out on standard output, and then
// runs the shell lines in end.
func endingNiwa(t *testing.T, out, errText, end string) string {
	t.Helper()
	bin := t.TempDir()
	for name, data := range map[string]string{"out": out, "err": errText} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	script := `#!/bin/sh
here=${0%/*}
echo call >> "$here/calls"
cat > /dev/null
cat "$here/err" >&2
cat "$here/out"
` + end
	if err := os.WriteFile(filepath.Join(bin, "niwa"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

// calledOnce fails unless the niwa in bin was run exactly once.
func calledOnce(t *testing.T, bin string) {
	t.Helper()
	if calls := readBeside(t, bin, "calls"); calls != "call\n" {
		t.Fatalf("niwa was run %d times, want once", strings.Count(calls, "\n"))
	}
}

// A niwa that printed its whole answer and exited 0 has started a session,
// though one of its outputs is still held open when bunki stops waiting for
// it. The session counts as started, with the warnings that were read whole,
// and nothing is started again.
func TestDispatchKeepsACutShortAnswer(t *testing.T) {
	const whole = "niwa: warning: one"
	for _, c := range []struct {
		what, errText, end string
		lines              []string
	}{
		{"standard error held open", "", holdsStderr, nil},
		{"standard output held open", "", holdsStdout, nil},
		{"after a whole warning", whole + "\n", holdsStderr, []string{whole}},
		{"after a warning that may be half read", whole + "\nniwa: warning: tw", holdsStderr, []string{whole}},
	} {
		t.Run(c.what, func(t *testing.T) {
			bin := endingNiwa(t, started, c.errText, c.end+"exit 0\n")
			r := Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}}
			a := r.Dispatch(context.Background(), t.TempDir(), DispatchRequest{Prompt: mustPrompt(t, "x")})
			if a.Outcome != Started || a.ID != "5b0e7f9c-1d2e-4f3a-8b4c-5d6e7f8a9b0c" {
				t.Fatalf("Dispatch answered %q with id %q, want %q with the dispatch id", a.Outcome, a.ID, Started)
			}
			if !slices.Equal(a.Warnings.Lines, c.lines) || a.Warnings.LeftOut != 0 {
				t.Fatalf("warnings = %d left out, lines %q; want none left out and %q", a.Warnings.LeftOut, a.Warnings.Lines, c.lines)
			}
			calledOnce(t, bin)
		})
	}
}

// Only a whole answer that names its session, from a niwa that exited 0 by
// itself, is kept when a run is cut short. A niwa that exited with another
// code or was ended from outside answers as it does when its output ends with
// it, since its exit is known.
func TestDispatchKeepsNoOtherCutShortAnswer(t *testing.T) {
	const refusal = `{"schema":"niwa.refusal/v1","reason":"disk-floor"}`
	for _, c := range []struct {
		what, out, end string
		want           Outcome
	}{
		{"a broken answer", started[:len(started)-10], "exit 0\n", Unreadable},
		{"no answer", "", "exit 0\n", Unreadable},
		{"text after the answer", started + "\nmore\n", "exit 0\n", Unreadable},
		{"an answer that names no session", `{"schema":"niwa.dispatch/v1","session":{}}`, "exit 0\n", Unreadable},
		{"a refusal that exited 0", refusal, "exit 0\n", Unreadable},
		{"a refusal", refusal, "exit 1\n", Refused},
		{"started, then another exit code", started, "exit 1\n", Unreadable},
		{"started, then ended from outside", started, "kill -TERM $$\n", Unreadable},
		{"started, then killed from outside", started, "kill -KILL $$\n", Unreadable},
	} {
		t.Run(c.what, func(t *testing.T) {
			bin := endingNiwa(t, c.out, "", holdsStderr+c.end)
			r := Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}}
			a := r.Dispatch(context.Background(), t.TempDir(), DispatchRequest{Prompt: mustPrompt(t, "x")})
			if a.Outcome != c.want || a.ID != "" {
				t.Fatalf("Dispatch answered %q with id %q, want %q with none", a.Outcome, a.ID, c.want)
			}
			calledOnce(t, bin)
		})
	}
}

// bunki's own stop wins over an answer niwa has already printed whole.
func TestDispatchStoppedAfterItsAnswerIsUnreadable(t *testing.T) {
	bin := endingNiwa(t, started, "", ": > \"$here/printed\"\nsleep 60\n")
	r := Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ws, prompt := t.TempDir(), mustPrompt(t, "x")
	answered := make(chan StartAnswer, 1)
	go func() { answered <- r.Dispatch(ctx, ws, DispatchRequest{Prompt: prompt}) }()
	printed := filepath.Join(bin, "printed")
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(printed); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("niwa didn't print its answer within 10 seconds")
		}
	}
	cancel()
	if a := <-answered; a.Outcome != Unreadable {
		t.Fatalf("Dispatch answered %q, want %q", a.Outcome, Unreadable)
	}
	calledOnce(t, bin)
}

// Only a dispatch keeps what a cut-short run printed. Every other command
// answers as it does for a run that failed.
func TestOtherCommandsKeepNoCutShortAnswer(t *testing.T) {
	runner := func(t *testing.T, out string) Runner {
		return Runner{SearchPath: []string{endingNiwa(t, out, "", holdsStderr+"exit 0\n"), "/bin", "/usr/bin"}}
	}
	t.Run("sessions", func(t *testing.T) {
		res, err := runner(t, `{"schema":"niwa.session.list/v1","sessions":[]}`).Sessions(context.Background())
		if !errors.Is(err, exec.ErrWaitDelay) || len(res.Stdout) != 0 {
			t.Fatalf("Sessions = %q, %v; want no output and %v", res.Stdout, err, exec.ErrWaitDelay)
		}
	})
	t.Run("lineage", func(t *testing.T) {
		res, err := runner(t, `{"schema":"niwa.lineage.list/v1"}`).Lineage(context.Background(), t.TempDir())
		if !errors.Is(err, exec.ErrWaitDelay) || len(res.Stdout) != 0 {
			t.Fatalf("Lineage = %q, %v; want no output and %v", res.Stdout, err, exec.ErrWaitDelay)
		}
	})
	t.Run("workspaces", func(t *testing.T) {
		if got, err := runner(t, `{"schema":"niwa.workspace.list/v1","workspaces":[]}`).Workspaces(context.Background()); err == nil {
			t.Fatalf("Workspaces = %+v, want an error", got)
		}
	})
	t.Run("retask", func(t *testing.T) {
		target, err := NewTarget("s1")
		if err != nil {
			t.Fatal(err)
		}
		r := runner(t, `{"schema":"niwa.retask/v1"}`)
		if a := r.Retask(context.Background(), "/", target, mustPrompt(t, "x")); a.Outcome != Unreadable {
			t.Fatalf("Retask answered %q, want %q", a.Outcome, Unreadable)
		}
	})
	t.Run("remove", func(t *testing.T) {
		root, sid := mustRemoveArgs(t, t.TempDir(), "s1")
		r := runner(t, `{"schema":"niwa.cleanup/v1"}`)
		if a := r.Remove(context.Background(), root, sid); a.Outcome != Unreadable {
			t.Fatalf("Remove answered %q, want %q", a.Outcome, Unreadable)
		}
	})
}
