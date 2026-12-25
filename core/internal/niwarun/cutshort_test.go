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

// waitsPrinted has niwa note that its answer is printed, and then go on.
const waitsPrinted = ": > \"$here/printed\"\nsleep 60\n"

const diskRefusal = `{"schema":"niwa.refusal/v1","reason":"disk-floor"}`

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

// stopOncePrinted runs command under a context it ends once the niwa in bin,
// which has to end with waitsPrinted, has printed its answer.
func stopOncePrinted[T any](t *testing.T, bin string, command func(context.Context) T) T {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	answered := make(chan T, 1)
	go func() { answered <- command(ctx) }()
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
	return <-answered
}

// A niwa that printed its whole answer and exited 0 has started a session,
// though one of its outputs is still held open when bunki stops waiting for
// it. The session counts as started, with the warnings that were read whole,
// and nothing is started again. The warnings say that the run was cut short
// only when it was.
func TestDispatchKeepsACutShortAnswer(t *testing.T) {
	const whole, last = "niwa: warning: one", "niwa: warning: two"
	for _, c := range []struct {
		what, errText, end string
		lines              []string
		cutShort           bool
	}{
		{"read to the end", whole + "\n" + last, "", []string{whole, last}, false},
		{"standard error held open", "", holdsStderr, nil, true},
		{"standard output held open", "", holdsStdout, nil, true},
		{"after a whole warning", whole + "\n", holdsStderr, []string{whole}, true},
		{"standard error, after a warning that may be half read", whole + "\n" + last, holdsStderr, []string{whole}, true},
		{"standard output, after a warning that may be half read", whole + "\n" + last, holdsStdout, []string{whole}, true},
	} {
		t.Run(c.what, func(t *testing.T) {
			bin := endingNiwa(t, started, c.errText, c.end+"exit 0\n")
			r := Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}}
			a := r.Dispatch(context.Background(), t.TempDir(), DispatchRequest{Prompt: mustPrompt(t, "x")})
			if a.Outcome != Started || a.ID != "5b0e7f9c-1d2e-4f3a-8b4c-5d6e7f8a9b0c" {
				t.Fatalf("Dispatch answered %q with id %q, want %q with the dispatch id", a.Outcome, a.ID, Started)
			}
			if !slices.Equal(a.Warnings.Lines, c.lines) || a.Warnings.LeftOut != 0 || a.Warnings.CutShort != c.cutShort {
				t.Fatalf("warnings = %+v; want none left out, cut short %t and lines %q", a.Warnings, c.cutShort, c.lines)
			}
			calledOnce(t, bin)
		})
	}
}

// A whole answer that names no session bunki can use started one all the
// same, as it does when it's read to its end: the id is missing from what niwa
// printed, not from what bunki read.
func TestDispatchKeepsACutShortAnswerWithoutAnID(t *testing.T) {
	for what, out := range map[string]string{
		"no id":           `{"schema":"niwa.dispatch/v1","session":{}}`,
		"not a usable id": `{"schema":"niwa.dispatch/v1","session":{"dispatch_id":"a b"}}`,
	} {
		t.Run(what, func(t *testing.T) {
			bin := endingNiwa(t, out, "", holdsStderr+"exit 0\n")
			r := Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}}
			a := r.Dispatch(context.Background(), t.TempDir(), DispatchRequest{Prompt: mustPrompt(t, "x")})
			if a.Outcome != Started || a.ID != "" || !a.Warnings.CutShort {
				t.Fatalf("Dispatch = %+v, want %q with no id, cut short", a, Started)
			}
			calledOnce(t, bin)
		})
	}
}

// Only a whole answer that says a session started, from a niwa that exited 0
// by itself, is kept when a run is cut short. A niwa that exited with another
// code or was ended from outside answers as it does when its output ends with
// it, since its exit is known.
func TestDispatchKeepsNoOtherCutShortAnswer(t *testing.T) {
	for _, c := range []struct {
		what, out, end string
		want           Outcome
	}{
		{"a broken answer", started[:len(started)-10], "exit 0\n", Unreadable},
		{"no answer", "", "exit 0\n", Unreadable},
		{"text after the answer", started + "\nmore\n", "exit 0\n", Unreadable},
		{"a refusal that exited 0", diskRefusal, "exit 0\n", Unreadable},
		{"a refusal", diskRefusal, "exit 1\n", Refused},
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

// bunki's own stop wins over an answer niwa has already printed whole. A
// refusal counts whatever niwa's exit code is, so it's the one that would get
// through if bunki didn't look at its own stop.
func TestDispatchStoppedAfterItsAnswerIsUnreadable(t *testing.T) {
	for what, out := range map[string]string{"started": started, "a refusal": diskRefusal} {
		t.Run(what, func(t *testing.T) {
			bin := endingNiwa(t, out, "", waitsPrinted)
			r := Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}}
			ws, prompt := t.TempDir(), mustPrompt(t, "x")
			a := stopOncePrinted(t, bin, func(ctx context.Context) StartAnswer {
				return r.Dispatch(ctx, ws, DispatchRequest{Prompt: prompt})
			})
			if a.Outcome != Unreadable {
				t.Fatalf("Dispatch answered %q, want %q", a.Outcome, Unreadable)
			}
			calledOnce(t, bin)
		})
	}
}

// A niwa that printed its whole answer and exited 0 has delivered the message
// or removed the session, though something it left running holds one of its
// outputs open. Called unreadable, a message would be sent again and reach the
// session twice. Everything else answers as it does without a held output.
func TestSendsAndRemovalKeepACutShortAnswer(t *testing.T) {
	target, err := NewTarget("s1")
	if err != nil {
		t.Fatal(err)
	}
	prompt := mustPrompt(t, "x")
	root, sid := mustRemoveArgs(t, t.TempDir(), "s1")
	for _, command := range []struct {
		name, whole string
		done        Outcome
		run         func(context.Context, Runner) Answer
	}{
		{"retask", `{"schema":"niwa.retask/v1","declined":[]}`, Delivered, func(ctx context.Context, r Runner) Answer {
			return r.Retask(ctx, "/", target, prompt)
		}},
		{"retask --interrupt", `{"schema":"niwa.retask/v1","declined":[]}`, Delivered, func(ctx context.Context, r Runner) Answer {
			return r.RetaskInterrupt(ctx, "/", target, prompt)
		}},
		{"remove", `{"schema":"niwa.cleanup/v1"}`, Removed, func(ctx context.Context, r Runner) Answer {
			return r.Remove(ctx, root, sid)
		}},
	} {
		for _, c := range []struct {
			what, out, end string
			want           Outcome
		}{
			{"standard error held open", command.whole, holdsStderr + "exit 0\n", command.done},
			{"standard output held open", command.whole, holdsStdout + "exit 0\n", command.done},
			{"a broken answer", command.whole[:len(command.whole)-1], holdsStdout + "exit 0\n", Unreadable},
			{"no answer", "", holdsStdout + "exit 0\n", Unreadable},
			{"text after the answer", command.whole + "\nmore\n", holdsStdout + "exit 0\n", Unreadable},
			{"a refusal that exited 0", diskRefusal, holdsStdout + "exit 0\n", Unreadable},
			{"a refusal", diskRefusal, holdsStdout + "exit 1\n", Refused},
			{"done, then another exit code", command.whole, holdsStdout + "exit 1\n", Unreadable},
			{"done, then killed from outside", command.whole, holdsStdout + "kill -KILL $$\n", Unreadable},
		} {
			t.Run(command.name+", "+c.what, func(t *testing.T) {
				bin := endingNiwa(t, c.out, "", c.end)
				a := command.run(context.Background(), Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}})
				if a.Outcome != c.want {
					t.Fatalf("%s answered %q, want %q", command.name, a.Outcome, c.want)
				}
				calledOnce(t, bin)
			})
		}
		for what, out := range map[string]string{"done": command.whole, "a refusal": diskRefusal} {
			t.Run(command.name+", "+what+", then stopped by bunki", func(t *testing.T) {
				bin := endingNiwa(t, out, "", waitsPrinted)
				r := Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}}
				a := stopOncePrinted(t, bin, func(ctx context.Context) Answer { return command.run(ctx, r) })
				if a.Outcome != Unreadable {
					t.Fatalf("%s answered %q, want %q", command.name, a.Outcome, Unreadable)
				}
				calledOnce(t, bin)
			})
		}
	}
}

// A listing is asked for again anyway, so one whose standard output is cut
// short is an error with none of it. Nobody reads its error output, so that
// being held open costs it nothing.
func TestListingsKeepNoCutShortAnswer(t *testing.T) {
	const noWorkspaces = `{"schema":"niwa.workspace.list/v1","workspaces":[]}`
	dir := t.TempDir()
	for _, listing := range []struct {
		name, out string
		cut       error // what it answers when it's cut short
		run       func(Runner) (string, error)
	}{
		{"sessions", `{"schema":"niwa.session.list/v1","sessions":[]}`, exec.ErrWaitDelay, func(r Runner) (string, error) {
			res, err := r.Sessions(context.Background())
			return string(res.Stdout), err
		}},
		{"lineage", `{"schema":"niwa.lineage.list/v1"}`, exec.ErrWaitDelay, func(r Runner) (string, error) {
			res, err := r.Lineage(context.Background(), dir)
			return string(res.Stdout), err
		}},
		{"workspaces", noWorkspaces, ErrUnreadable, func(r Runner) (string, error) {
			// Workspaces hands back rows, not niwa's output.
			if got, err := r.Workspaces(context.Background()); err != nil || len(got) != 0 {
				return "", err
			}
			return noWorkspaces, nil
		}},
	} {
		run := func(t *testing.T, held string) (string, error) {
			bin := endingNiwa(t, listing.out, "", held+"exit 0\n")
			return listing.run(Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}})
		}
		t.Run(listing.name+", standard output held open", func(t *testing.T) {
			if out, err := run(t, holdsStdout); !errors.Is(err, listing.cut) || out != "" {
				t.Fatalf("%s = %q, %v; want no output and %v", listing.name, out, err, listing.cut)
			}
		})
		t.Run(listing.name+", standard error held open", func(t *testing.T) {
			if out, err := run(t, holdsStderr); err != nil || out != listing.out {
				t.Fatalf("%s = %q, %v; want its answer %q", listing.name, out, err, listing.out)
			}
		})
	}
}

// What niwa leaves running with its error output changes nothing the version
// probe finds: an older niwa's refusal is still seen, and any other whole
// answer is still a niwa that's ready.
func TestProbeWithErrorOutputHeldOpen(t *testing.T) {
	for _, c := range []struct {
		what, out, exit string
		want            Version
	}{
		{"an older niwa's refusal", `{"schema":"niwa.refusal/v1","reason":"usage","detail":"unknown argument"}`, "exit 2\n", VersionTooOld},
		{"the refusal of a name no session has", `{"schema":"niwa.refusal/v1","reason":"unknown-target"}`, "exit 1\n", VersionReady},
		{"a whole listing", `{"schema":"niwa.session.list/v1","sessions":[]}`, "exit 0\n", VersionReady},
	} {
		t.Run(c.what, func(t *testing.T) {
			bin := endingNiwa(t, c.out, "", holdsStderr+c.exit)
			if v := (Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}}).Probe(context.Background()); v != c.want {
				t.Fatalf("the probe found %s, want %s", v, c.want)
			}
			calledOnce(t, bin)
		})
	}
}
