package child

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

// deaf launches a process that never reads its input, so a message longer than a
// pipe holds is never written whole.
func deaf(t *testing.T) Launch {
	t.Helper()
	return shell(t, "exec sleep 600")
}

// shell launches the scripted program as a shell script. The script is a plain
// file, not the program that's started: the program's description says why.
func shell(t *testing.T, script string) Launch {
	t.Helper()
	path := filepath.Join(t.TempDir(), "script")
	if err := os.WriteFile(path, []byte(script+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return testLaunch(t, "--fake-script", path)
}

// A script that isn't there ends the scripted program with a status of its own
// and a sentence, so a mistyped name doesn't look like a process with nothing to say.
func TestAMissingScriptIsRefused(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	flags := []string{flagPrint, flagInputFormat, formatStream, flagOutputFormat, formatStream, flagVerbose, flagPromptTool, promptToolStream, "--fake-script"}
	for _, tc := range []struct {
		script []string
		says   string
	}{
		{[]string{filepath.Join(folder, "mistyped")}, "no such file"},
		{[]string{folder}, "isn't a file"},
		{nil, "names no file"},
	} {
		out, err := exec.Command(filepath.Join(scripted.folder, "claude"), slices.Concat(flags, tc.script)...).CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 6 || !strings.Contains(string(out), "--fake-script") || !strings.Contains(string(out), tc.says) {
			t.Errorf("with the script %q it ended with %v and said %q, want status 6 and %q", tc.script, err, out, tc.says)
		}
	}
}

// With no turn running, Send returns only once the message is written, and with
// an error as soon as the process is being ended.
func TestSendWaitsForTheWrite(t *testing.T) {
	t.Parallel()
	c, err := Start(deaf(t), sessionID(t), testOwn(t), nil, withProgram(scripted))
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
	send(t, c, "hello") // the end waits only so long, so the process has to be up
	wait(t, c, TurnEnded)
	send(t, c, "heron")
	if err := c.End(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, lines := readLog(t, log)
	if !slices.ContainsFunc(lines, func(l map[string]any) bool {
		message, _ := l["message"].(map[string]any)
		return l["type"] == "user" && message["content"] == "heron"
	}) {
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

// A message that waited behind a turn and has just had its own started isn't lost
// when the process exits. Its exit says whether it was never written, or may have
// arrived.
func TestExitRightAfterAWaitingMessagesStart(t *testing.T) {
	t.Parallel()
	const (
		working = `echo '{"type":"assistant"}'` + "\n"
		asks    = `echo '{"type":"control_request","request_id":"r","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{}}}'`
		takes   = "read -r line\n"
	)
	for _, tc := range []struct {
		name, first, then string
		reached           func(p *process, second *turn) bool // before the exit; called with mu held
		unsure            string
		unsent            []string
	}{
		{"its write not begun", strings.Repeat("x", 4<<20), "", func(_ *process, second *turn) bool { return !second.begun }, "", []string{"one", "two"}},
		{"its write not begun, with Claude Code at work", strings.Repeat("x", 4<<20), working + asks,
			func(p *process, second *turn) bool { return !second.begun && p.raised > 0 }, "", []string{"one", "two"}},
		{"written, nothing heard", "first", "", func(_ *process, second *turn) bool {
			select {
			case <-second.written:
				return true
			default:
				return false
			}
		}, "one", []string{"two"}},
		{"Claude Code at work on it", "first", takes + takes + working, func(_ *process, second *turn) bool { return second.heard }, "", []string{"two"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			queued := filepath.Join(t.TempDir(), "queued")
			// It reads nothing, so a first message longer than a pipe holds keeps
			// the next one's write from beginning.
			l := shell(t, "until [ -e '"+queued+"' ]; do sleep 0.05; done\n"+
				`echo '{"type":"result","subtype":"success"}'`+"\n"+tc.then+"\nexec sleep 600")
			c, err := Start(l, sessionID(t), testOwn(t), nil, withProgram(scripted))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = c.EndNow(context.Background()) }()
			go func() { _ = c.Send(tc.first) }()
			wait(t, c, TurnStarted)
			send(t, c, "one", "two")
			if err := os.WriteFile(queued, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			if ev := wait(t, c, TurnStarted); ev.Turn != 2 {
				t.Fatalf("the next turn started as %+v", ev)
			}
			p := c.(*process)
			for until := time.Now().Add(20 * time.Second); ; time.Sleep(time.Millisecond) {
				p.mu.Lock()
				reached := tc.reached(p, p.open)
				p.mu.Unlock()
				if reached {
					break
				}
				if time.Now().After(until) {
					t.Fatal("the message's turn never got that far")
				}
			}
			if err := c.EndNow(context.Background()); err != nil {
				t.Fatal(err)
			}
			if ev := wait(t, c, Exited); ev.Unsure != tc.unsure || !slices.Equal(ev.Unsent, tc.unsent) {
				t.Errorf("unsure of %q, with %q unsent; want %q and %q", ev.Unsure, ev.Unsent, tc.unsure, tc.unsent)
			}
		})
	}
}

// A message sent while no turn ran may have arrived or not when the process exits
// without a word after it, and Send had answered by then.
func TestExitRightAfterASentMessage(t *testing.T) {
	t.Parallel()
	const long = 4 << 20 // more than a pipe holds
	// The process can otherwise be gone before Send knows that its write is done.
	const waits = `until [ -e answered ]; do sleep 0.01; done` + "\n"
	for _, tc := range []struct{ name, script, message, unsure string }{
		{"nothing heard", "read -r line\n" + waits, "hello", "hello"},
		{"it went to work", "read -r line\n" + waits + `echo '{"type":"assistant"}'`, "hello", ""},
		{"Send failed", "read -r line </dev/null", strings.Repeat("x", long), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l := shell(t, tc.script)
			answered := filepath.Join(l.Folder, "answered")
			c, err := Start(l, sessionID(t), testOwn(t), nil, withProgram(scripted))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = c.EndNow(context.Background()) }()
			if err := c.Send(tc.message); (err != nil) != (len(tc.message) == long) {
				t.Fatalf("the send gave %v", err)
			}
			if err := os.WriteFile(answered, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			if ev := wait(t, c, Exited); ev.Unsure != tc.unsure || len(ev.Unsent) != 0 {
				t.Errorf("unsure of %.20q, with %d unsent; want %q and none", ev.Unsure, len(ev.Unsent), tc.unsure)
			}
		})
	}
}

// Send and the exit say the same of a message whose write ends just as the process
// does, whichever of them looks first.
func TestSendAndTheExitAgree(t *testing.T) {
	late := &turn{written: make(chan struct{})}
	first := late.wasSent()
	close(late.written)
	if first || late.wasSent() {
		t.Errorf("a message not written at the first look was %v, then %v", first, late.wasSent())
	}
	if !(&turn{written: late.written}).wasSent() || !(&turn{queued: true, written: make(chan struct{})}).wasSent() {
		t.Error("a written or a queued message doesn't count as sent")
	}
}
