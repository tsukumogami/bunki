package child

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/tools/offreal"
)

// scripted is the stand-in for claude, built once for every test.
var scripted Program

func TestMain(m *testing.M) {
	os.Exit(offreal.Run(func() int {
		dir, err := os.MkdirTemp("", "child")
		if err != nil {
			panic(err)
		}
		defer func() { _ = os.RemoveAll(dir) }()
		path := filepath.Join(dir, "claude")
		if out, err := exec.Command("go", "build", "-o", path, "github.com/tsukumogami/bunki/core/tools/fakeclaude").CombinedOutput(); err != nil {
			panic(string(out))
		}
		if scripted, err = NewProgram(path); err != nil {
			panic(err)
		}
		return m.Run()
	}))
}

// withProgram is the one way to replace the program Start runs.
func withProgram(p Program) Option { return func(o *options) { o.testProgram = &p } }

const testSession = "6f1c2a34-0000-4000-8000-000000000219"

func sessionID(t *testing.T) niwarun.SessionID {
	t.Helper()
	id, err := niwarun.NewSessionID(testSession)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func testOwn(t *testing.T) Own {
	t.Helper()
	return Own{Credential: "the-credential", PluginFolder: filepath.Join(t.TempDir(), "plugin")}
}

// testLaunch is a launch whose program doesn't exist, so only withProgram
// makes it start.
func testLaunch(t *testing.T, flags ...string) Launch {
	t.Helper()
	missing, err := NewProgram("/nonexistent/claude")
	if err != nil {
		t.Fatal(err)
	}
	return Launch{
		Folder:  t.TempDir(),
		Program: missing,
		Args:    append([]string{"--session-id", testSession}, flags...),
		Env:     []string{"HOME=/nonexistent", "PATH=/usr/bin:/bin"},
	}
}

func begin(t *testing.T, l Launch, answer Answerer) *process {
	t.Helper()
	c, err := Start(l, sessionID(t), testOwn(t), answer, withProgram(scripted))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_ = c.End(ctx)
	})
	return c.(*process)
}

// letEnd lets the scripted program of l end on a message it was sent.
func letEnd(t *testing.T, l Launch) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(l.Folder, "may-end"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// wait returns the next event of a kind, and fails on none in time.
func wait(t *testing.T, c Child, kind Kind) Event {
	t.Helper()
	timeout := time.After(20 * time.Second)
	for {
		select {
		case ev, ok := <-c.Events():
			if !ok {
				t.Fatalf("the events ended before one of kind %d", kind)
			}
			if ev.Kind == kind {
				return ev
			}
		case <-timeout:
			t.Fatalf("no event of kind %d", kind)
		}
	}
}

func send(t *testing.T, c Child, msgs ...string) {
	t.Helper()
	for _, m := range msgs {
		if err := c.Send(m); err != nil {
			t.Fatal(err)
		}
	}
}

// gone fails unless nothing is left of a process and its group.
func gone(t *testing.T, p *process) {
	t.Helper()
	if err := syscall.Kill(-p.command.pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("signalling the group answers %v, so something is left in it", err)
	}
}

// readLog returns how the scripted program was started and each line it was
// sent.
func readLog(t *testing.T, path string) (start struct {
	Args, Env []string
	Dir       string
}, lines []map[string]any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for i := 0; sc.Scan(); i++ {
		if i == 0 {
			if err := json.Unmarshal(sc.Bytes(), &start); err != nil {
				t.Fatal(err)
			}
			continue
		}
		var l map[string]any
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, l)
	}
	return start, lines
}

func TestStartPassesTheLaunchOn(t *testing.T) {
	t.Parallel()
	log := filepath.Join(t.TempDir(), "log")
	l := testLaunch(t, "--model", "opus", "--fake-log", log)
	const message = "  first,\nas it is "
	c := begin(t, l, nil)
	send(t, c, message)
	if ev := wait(t, c, TurnStarted); ev.Message != message {
		t.Errorf("the turn started for %q", ev.Message)
	}
	if ev := wait(t, c, TurnEnded); ev.Outcome != Finished || ev.Reason != "" {
		t.Errorf("the turn ended as %+v", ev)
	}
	start, lines := readLog(t, log)
	if want := append([]string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--permission-prompt-tool", "stdio"}, l.Args...); !slices.Equal(start.Args, want) {
		t.Errorf("started with %q, want %q", start.Args, want)
	}
	// macOS adds a variable of its own to some processes.
	env := slices.DeleteFunc(start.Env, func(e string) bool { return strings.HasPrefix(e, "__CF") || strings.HasPrefix(e, "PWD=") })
	if !slices.Equal(env, l.Env) {
		// Only names: a value here could be one of the environment the tests
		// run in.
		names := func(env []string) (names []string) {
			for _, e := range env {
				name, _, _ := strings.Cut(e, "=")
				names = append(names, name)
			}
			return names
		}
		t.Errorf("started with the variables %q, want %q with the launch's values", names(env), names(l.Env))
	}
	if dir, _ := filepath.EvalSymlinks(l.Folder); start.Dir != dir && start.Dir != l.Folder {
		t.Errorf("started in %s, want %s", start.Dir, l.Folder)
	}
	if len(lines) != 1 || lines[0]["message"].(map[string]any)["content"] != message {
		t.Errorf("sent %v", lines)
	}
}

// The caller checks the session between Start and Send, so Start itself sends
// nothing.
func TestStartSendsNothing(t *testing.T) {
	t.Parallel()
	log := filepath.Join(t.TempDir(), "log")
	c := begin(t, testLaunch(t, "--fake-log", log), nil)
	// The scripted program reads its input to the end before it exits.
	if err := c.End(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, lines := readLog(t, log); len(lines) != 0 {
		t.Errorf("sent %v", lines)
	}
	for ev := range c.Events() {
		if ev.Kind != Exited || ev.Message != "" || !ev.Ended {
			t.Errorf("reported %+v", ev)
		}
	}
}

func TestEndNowWithoutAMessage(t *testing.T) {
	t.Parallel()
	c := begin(t, testLaunch(t, "--fake-ignore-close"), nil)
	began := time.Now()
	if err := c.EndNow(context.Background()); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took > Grace {
		t.Errorf("took %v", took)
	}
	if ev := wait(t, c, Exited); !ev.Ended {
		t.Errorf("exited as %+v", ev)
	}
	gone(t, c)
}

func TestSendWaitsBehindATurn(t *testing.T) {
	t.Parallel()
	c := begin(t, testLaunch(t), nil)
	// The scripted program exits when a message reaches it in mid-turn.
	send(t, c, "one", "two", "three")
	for _, want := range []string{"one", "two", "three"} {
		if ev := wait(t, c, TurnStarted); ev.Message != want {
			t.Fatalf("started %q, want %q", ev.Message, want)
		}
		if ev := wait(t, c, TurnEnded); ev.Outcome != Finished {
			t.Fatalf("%q ended as %+v", want, ev)
		}
	}
	if err := c.Send(""); err == nil {
		t.Error("an empty message was taken")
	}
}

func TestInterrupt(t *testing.T) {
	t.Parallel()
	c := begin(t, testLaunch(t), nil)
	if err := c.Interrupt(1); !errors.Is(err, ErrNoTurn) {
		t.Errorf("with no turn, Interrupt answers %v", err)
	}
	send(t, c, "long", "behind it")
	if ev := wait(t, c, TurnStarted); ev.Turn != 1 || c.Turn() != 1 {
		t.Errorf("the first turn started as %+v, and %d is in flight", ev, c.Turn())
	}
	for _, turn := range []int{0, 2} {
		if err := c.Interrupt(turn); !errors.Is(err, ErrNoTurn) {
			t.Errorf("Interrupt(%d) in turn 1 answers %v", turn, err)
		}
	}
	if err := c.Interrupt(1); err != nil {
		t.Fatal(err)
	}
	if ev := wait(t, c, TurnEnded); ev.Outcome != Interrupted || ev.Reason != "" || ev.Turn != 1 {
		t.Errorf("the interrupted turn ended as %+v", ev)
	}
	if ev := wait(t, c, TurnEnded); ev.Outcome != Finished || ev.Turn != 2 {
		t.Errorf("the message behind it ended as %+v", ev)
	}
	if turn := c.Turn(); turn != 0 {
		t.Errorf("turn %d is in flight after the last", turn)
	}
	send(t, c, "after")
	if ev := wait(t, c, TurnEnded); ev.Outcome != Finished {
		t.Errorf("the message after it ended as %+v", ev)
	}
}

func TestInterruptRefused(t *testing.T) {
	t.Parallel()
	c := begin(t, testLaunch(t, "--fake-refuse-interrupt"), nil)
	send(t, c, "long")
	if err := c.Interrupt(1); err == nil || !strings.Contains(err.Error(), "not now") {
		t.Errorf("a refused interrupt answers %v", err)
	}
	// The turn then fails by itself.
	if ev := wait(t, c, TurnEnded); ev.Outcome != Failed {
		t.Errorf("the turn ended as %+v", ev)
	}
}

func TestEndLadder(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		flags    []string
		message  string
		now      bool
		min, max time.Duration
		status   string
	}{
		{"exits when its input closes", nil, "hello", false, 0, Grace, "exit status 0"},
		{"in mid-turn", nil, "long", false, 0, Grace, "exit status 0"},
		{"ignores closed input", []string{"--fake-ignore-close"}, "hello", false, Grace, 2 * Grace, "signal: terminated"},
		{"ignores closed input and SIGTERM", []string{"--fake-ignore-close", "--fake-ignore-term"}, "hello", false, 2 * Grace, 3 * Grace, "signal: killed"},
		{"leaves a process that ignores SIGTERM", nil, "leave", false, Grace, 3 * Grace, "exit status 0"},
		{"now", []string{"--fake-ignore-close"}, "hello", true, 0, Grace, "signal: terminated"},
		{"now, ignoring SIGTERM", []string{"--fake-ignore-close", "--fake-ignore-term"}, "hello", true, Grace, 2 * Grace, "signal: killed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := begin(t, testLaunch(t, tc.flags...), nil)
			send(t, c, tc.message)
			wait(t, c, TurnStarted)
			if tc.message != "long" {
				wait(t, c, TurnEnded)
			}
			end := c.End
			if tc.now {
				end = c.EndNow
			}
			began := time.Now()
			if err := end(context.Background()); err != nil {
				t.Fatal(err)
			}
			if took := time.Since(began); took < tc.min || took > tc.max {
				t.Errorf("took %v, want %v to %v", took, tc.min, tc.max)
			}
			gone(t, c)
			ev := wait(t, c, Exited)
			if ev.Status != tc.status || ev.Reason != tc.status || !ev.Ended {
				t.Errorf("exited as %+v, want %s", ev, tc.status)
			}
			if _, ok := <-c.Events(); ok {
				t.Error("an event came after the exit")
			}
			if err := c.Send("late"); !errors.Is(err, ErrEnded) {
				t.Errorf("Send after the end answers %v", err)
			}
			if err := c.Interrupt(1); !errors.Is(err, ErrEnded) {
				t.Errorf("Interrupt after the end answers %v", err)
			}
			if err := c.End(context.Background()); err != nil {
				t.Errorf("a second End answers %v", err)
			}
		})
	}
}

func TestEndKillsWhenItsTimeIsUp(t *testing.T) {
	t.Parallel()
	c := begin(t, testLaunch(t, "--fake-ignore-close", "--fake-ignore-term"), nil)
	send(t, c, "hello")
	wait(t, c, TurnEnded)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	began := time.Now()
	if err := c.End(ctx); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took > Grace {
		t.Errorf("took %v", took)
	}
	gone(t, c)
}

func TestExitByItself(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ message, reason, status string }{
		{"exit", "exit status 3", "exit status 3"},
		{"die", "signal: killed", "signal: killed"},
		{"fail and exit", "the model is overloaded", "exit status 1"},
	} {
		t.Run(tc.message, func(t *testing.T) {
			t.Parallel()
			l := testLaunch(t)
			c := begin(t, l, nil)
			send(t, c, tc.message, "never sent")
			letEnd(t, l)
			ev := wait(t, c, Exited)
			if ev.Reason != tc.reason || ev.Status != tc.status || ev.Ended {
				t.Errorf("exited as %+v", ev)
			}
			// After an error result the next message may already have gone.
			if tc.message == "fail and exit" {
				if back := append(slices.Clone(ev.Unsent), ev.Unsure); !slices.Contains(back, "never sent") {
					t.Errorf("the message behind it was lost: %+v", ev)
				}
			} else if ev.Unsure != tc.message || ev.Message != tc.message || !slices.Equal(ev.Unsent, []string{"never sent"}) { // it exits without a word
				t.Errorf("exited while answering %q, unsure of %q, with %q unsent", ev.Message, ev.Unsure, ev.Unsent)
			}
			gone(t, c)
		})
	}
}

// Once the process is reaped its id can be given out again, and a group of
// that id is then another's, never to be signalled.
func TestGroupLeft(t *testing.T) {
	t.Parallel()
	const pid = 1234
	for _, tc := range []struct {
		name           string
		process, group error // what signalling each answers
		want           bool
	}{
		{"nothing left", syscall.ESRCH, syscall.ESRCH, false},
		{"something left in the group", syscall.ESRCH, nil, true},
		{"something of another user's left in it", syscall.ESRCH, syscall.EPERM, true},
		{"the id reused, leading a group", nil, nil, false},
		{"the id reused by another user", syscall.EPERM, syscall.EPERM, false},
	} {
		got := groupLeft(pid, func(id int, sig syscall.Signal) error {
			if sig != 0 {
				t.Errorf("%s: sent %v", tc.name, sig)
			}
			if id == pid {
				return tc.process
			}
			return tc.group
		})
		if got != tc.want {
			t.Errorf("%s: answers %v", tc.name, got)
		}
	}
}

func TestExitReasonForgetsAnOldFailure(t *testing.T) {
	t.Parallel()
	l := testLaunch(t)
	c := begin(t, l, nil)
	send(t, c, "fail", "fine", "exit")
	letEnd(t, l)
	if ev := wait(t, c, TurnEnded); ev.Outcome != Failed || ev.Reason != "the model is overloaded" {
		t.Errorf("the failed turn ended as %+v", ev)
	}
	if ev := wait(t, c, Exited); ev.Reason != "exit status 3" {
		t.Errorf("exited for %q", ev.Reason)
	}
}

// A failed turn isn't why a process ends that is killed, that worked on
// something else since or that was still there long after.
func TestExitReasonAfterAFailedTurn(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, reason string
		then         func(*testing.T, *process)
	}{
		{"killed in the next turn", "signal: killed", func(t *testing.T, c *process) { send(t, c, "die") }},
		{"killed while idle", "signal: killed", func(t *testing.T, c *process) {
			if err := syscall.Kill(c.command.pid, syscall.SIGKILL); err != nil {
				t.Fatal(err)
			}
		}},
		{"exited in the middle of the next answer", "exit status 3", func(t *testing.T, c *process) { send(t, c, "say and exit") }},
		{"exited much later", "exit status 3", func(t *testing.T, c *process) {
			time.Sleep(failureLasts + 100*time.Millisecond)
			send(t, c, "exit")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l := testLaunch(t)
			c := begin(t, l, nil)
			send(t, c, "fail")
			if ev := wait(t, c, TurnEnded); ev.Outcome != Failed {
				t.Fatalf("the turn ended as %+v", ev)
			}
			tc.then(t, c)
			letEnd(t, l)
			if ev := wait(t, c, Exited); ev.Reason != tc.reason {
				t.Errorf("exited for %q, want %q", ev.Reason, tc.reason)
			}
		})
	}
}

func TestExitLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	l := testLaunch(t)
	c := begin(t, l, nil)
	send(t, c, "leave", "exit")
	letEnd(t, l)
	if ev := wait(t, c, Exited); ev.Status != "exit status 3" || ev.Ended {
		t.Errorf("exited as %+v", ev)
	}
	gone(t, c)
}

// A process outside the group that holds the output open doesn't hold up the
// exit.
func TestExitWithOutputHeldOpen(t *testing.T) {
	t.Parallel()
	c := begin(t, testLaunch(t), nil)
	send(t, c, "escape")
	wait(t, c, TurnEnded)
	began := time.Now()
	if err := c.End(context.Background()); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took > DrainWait+time.Second {
		t.Errorf("took %v", took)
	}
}

func TestLinesDropped(t *testing.T) {
	t.Parallel()
	c := begin(t, testLaunch(t), nil)
	send(t, c, "garbage")
	if ev := wait(t, c, TurnEnded); ev.Outcome != Finished || ev.Dropped != 2 {
		t.Errorf("ended as %+v, want 2 lines dropped", ev)
	}
}

// answered runs one message that asks for something, and returns the request
// and the reply the scripted program got.
func answered(t *testing.T, message string, answer Answerer) (Request, map[string]any) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "log")
	c := begin(t, testLaunch(t, "--fake-log", log), answer)
	send(t, c, message)
	req := *wait(t, c, Requested).Request
	if ev := wait(t, c, TurnEnded); ev.Outcome != Finished {
		t.Fatalf("ended as %+v", ev)
	}
	_, lines := readLog(t, log)
	return req, lines[1]["response"].(map[string]any)["response"].(map[string]any)
}

// A turn's end says how many requests came before it, those of earlier turns too.
func TestTurnEndCountsTheRequests(t *testing.T) {
	t.Parallel()
	c := begin(t, testLaunch(t), nil)
	for _, turn := range []struct {
		message string
		raised  int
	}{{"permission", 1}, {"two", 3}} {
		send(t, c, turn.message)
		if ev := wait(t, c, TurnEnded); ev.Raised != turn.raised {
			t.Errorf("after %q the turn's end says %d requests, want %d", turn.message, ev.Raised, turn.raised)
		}
	}
}

func TestRequestsDeniedByDefault(t *testing.T) {
	t.Parallel()
	for message, want := range map[string]Request{
		"permission": {Tool: "Bash"},
		"question":   {Tool: "AskUserQuestion", Question: true},
	} {
		req, reply := answered(t, message, nil)
		if req.Tool != want.Tool || req.Question != want.Question || req.ID == "" {
			t.Errorf("%s asked %+v", message, req)
		}
		if text, _ := reply["message"].(string); reply["behavior"] != "deny" || !strings.Contains(text, "niwa can") || reply["decisionClassification"] != "config" {
			t.Errorf("%s was answered %v", message, reply)
		}
	}
}

func TestRequestAllowed(t *testing.T) {
	t.Parallel()
	_, reply := answered(t, "permission", func(_ context.Context, req Request) Answer { return Answer{Allow: true, ByPerson: true} })
	if input, _ := reply["updatedInput"].(map[string]any); reply["behavior"] != "allow" || input["command"] != "ls" {
		t.Errorf("answered %v", reply)
	}
}

// The label says who decided, and only a person's allow of the call as it is
// allows.
func TestReplies(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		answer          Answer
		behavior, label string
	}{
		"a person's allow":              {Answer{Allow: true, ByPerson: true}, "allow", "user_temporary"},
		"a person's deny":               {Answer{ByPerson: true, Message: "no"}, "deny", "user_reject"},
		"bunki's refusal":               {Answer{Message: "no"}, "deny", "config"},
		"an allow no person gave":       {Answer{Allow: true}, "deny", "config"},
		"an allow of a changed input":   {Answer{Allow: true, ByPerson: true, Input: json.RawMessage(`{"command":"rm"}`)}, "deny", "config"},
		"the same, that no person gave": {Answer{Allow: true, Input: json.RawMessage(`{"command":"rm"}`)}, "deny", "config"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			handed := make(chan bool, 2)
			tc.answer.Handed = func(sent bool) { handed <- sent }
			_, reply := answered(t, "permission", func(context.Context, Request) Answer { return tc.answer })
			if reply["behavior"] != tc.behavior || reply["decisionClassification"] != tc.label {
				t.Errorf("answered %v", reply)
			}
			input, _ := reply["updatedInput"].(map[string]any)
			if text, _ := reply["message"].(string); tc.behavior == "allow" && (len(reply) != 3 || input["command"] != "ls") || tc.behavior == "deny" && (len(reply) != 3 || text == "") {
				t.Errorf("answered %v", reply)
			}
			if !<-handed || len(handed) != 0 {
				t.Error("Handed wasn't called once, with the reply sent")
			}
		})
	}
	var a Answer
	if err := json.Unmarshal([]byte(`{"Allow":true,"ByPerson":true,"byperson":true}`), &a); err != nil || a.ByPerson {
		t.Errorf("JSON gave %+v, %v", a, err)
	}
}

// A question is answered only by a person's allow with an answer to something it
// asks. Its own input goes back with that answer in it, and nothing the agent
// wrote in the answer's place.
func TestQuestionReplies(t *testing.T) {
	t.Parallel()
	const asked = `{"questions":[{"question":"One?","options":[{"label":"a"}]},{"question":"Two?"}],"metadata":{"source":"x"}}`
	const forged = `{"questions":[{"question":"One?"}],"answers":{"One?":"mine"},"annotations":{"One?":{"notes":"mine"}},"response":"mine"}`
	one := map[string]string{"One?": "a"}
	for name, tc := range map[string]struct {
		tool, input string
		answer      Answer
		want        string // the input that goes back, or "" for a refusal
	}{
		"an answer":                      {questionTool, asked, Answer{Allow: true, ByPerson: true, Answers: one}, `{"questions":[{"question":"One?","options":[{"label":"a"}]},{"question":"Two?"}],"metadata":{"source":"x"},"answers":{"One?":"a"}}`},
		"an answer the agent wrote":      {questionTool, forged, Answer{Allow: true, ByPerson: true, Answers: one}, `{"questions":[{"question":"One?"}],"answers":{"One?":"a"}}`},
		"no answer":                      {questionTool, asked, Answer{Allow: true, ByPerson: true}, ""},
		"only the agent's own":           {questionTool, forged, Answer{Allow: true, ByPerson: true}, ""},
		"one no person gave":             {questionTool, asked, Answer{Allow: true, Answers: one}, ""},
		"one with a changed input":       {questionTool, asked, Answer{Allow: true, ByPerson: true, Answers: one, Input: json.RawMessage(asked)}, ""},
		"one to nothing that was asked":  {questionTool, asked, Answer{Allow: true, ByPerson: true, Answers: map[string]string{"One?": "a", "Three?": "b"}}, ""},
		"an input with no questions":     {questionTool, `{}`, Answer{Allow: true, ByPerson: true, Answers: one}, ""},
		"no input":                       {questionTool, ``, Answer{Allow: true, ByPerson: true, Answers: one}, ""},
		"an answer to a command":         {"Bash", `{"command":"ls"}`, Answer{Allow: true, ByPerson: true, Answers: one}, ""},
		"the same, asking like question": {"Bash", asked, Answer{Allow: true, ByPerson: true, Answers: one}, ""},
	} {
		line, err := json.Marshal(answerLine(Request{ID: "r", Tool: tc.tool, Question: tc.tool == questionTool, Input: json.RawMessage(tc.input)}, tc.answer))
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			Response struct{ Response map[string]any }
		}
		if err := json.Unmarshal(line, &got); err != nil {
			t.Fatal(err)
		}
		want := map[string]any{"behavior": "deny", "message": notAllowed, "decisionClassification": "config"}
		if tc.want != "" {
			var input any
			if err := json.Unmarshal([]byte(tc.want), &input); err != nil {
				t.Fatal(err)
			}
			want = map[string]any{"behavior": "allow", "updatedInput": input, "decisionClassification": "user_temporary"}
		}
		if !reflect.DeepEqual(got.Response.Response, want) {
			t.Errorf("%s: answered %v, want %v", name, got.Response.Response, want)
		}
	}
}

// Why a request needs no answer any more, and that its reply is then dropped.
func TestRequestEndCauses(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		message string
		end     bool
		want    error
	}{{"take back", false, ErrWithdrawn}, {"permission", true, ErrExited}} {
		cause, handed := make(chan error, 1), make(chan bool, 1)
		c := begin(t, testLaunch(t), func(ctx context.Context, _ Request) Answer {
			<-ctx.Done()
			cause <- context.Cause(ctx)
			return Answer{Allow: true, ByPerson: true, Handed: func(sent bool) { handed <- sent }}
		})
		send(t, c, tc.message)
		wait(t, c, Requested)
		if tc.end {
			if err := c.EndNow(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
		if got := <-cause; !errors.Is(got, tc.want) {
			t.Errorf("%s ended for %v", tc.message, got)
		}
		if <-handed {
			t.Errorf("%s: the reply to a request that's over was sent", tc.message)
		}
	}
}

// Replies already given are read before the input closes.
func TestEndSendsWhatIsQueued(t *testing.T) {
	t.Parallel()
	log := filepath.Join(t.TempDir(), "log")
	refuse, handed := make(chan struct{}), make(chan bool, 2)
	c := begin(t, testLaunch(t, "--fake-log", log), func(context.Context, Request) Answer {
		<-refuse
		return Answer{Message: "no", Handed: func(sent bool) { handed <- sent }}
	})
	send(t, c, "two")
	wait(t, c, Requested)
	wait(t, c, Requested)
	close(refuse)
	for range 2 {
		if !<-handed {
			t.Fatal("a refusal wasn't queued")
		}
	}
	began := time.Now()
	if err := c.End(context.Background()); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took > Grace {
		t.Errorf("took %v", took)
	}
	if _, lines := readLog(t, log); len(lines) != 3 || lines[1]["type"] != "control_response" || lines[2]["type"] != "control_response" {
		t.Errorf("the process read %v", lines)
	}
}

// A process that has stopped reading, with a reply half written, is ended as
// soon as one that ignores its input closing.
func TestEndWhenNothingIsRead(t *testing.T) {
	t.Parallel()
	for _, now := range []bool{false, true} {
		handed := make(chan bool, 1)
		c := begin(t, testLaunch(t), func(context.Context, Request) Answer {
			return Answer{Allow: true, ByPerson: true, Handed: func(sent bool) { handed <- sent }}
		})
		send(t, c, "stop reading")
		if !<-handed {
			t.Fatal("the reply wasn't queued")
		}
		end, most := c.End, 2*Grace
		if now {
			end, most = c.EndNow, Grace
		}
		began := time.Now()
		if err := end(context.Background()); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(began); took > most {
			t.Errorf("took %v, want at most %v", took, most)
		}
		gone(t, c)
	}
}

// A request nobody can read would never be answered, so it ends the session.
func TestUnreadableRequestEndsTheSession(t *testing.T) {
	t.Parallel()
	for _, message := range []string{"no id", "stray", "joined", "long request"} {
		t.Run(message, func(t *testing.T) {
			t.Parallel()
			l := testLaunch(t)
			c := begin(t, l, func(context.Context, Request) Answer {
				t.Error("it was asked about")
				return Answer{}
			})
			send(t, c, message)
			letEnd(t, l)
			if ev := wait(t, c, Exited); ev.Reason != ReasonUnreadable || ev.Dropped != 1 {
				t.Errorf("exited as %+v", ev)
			}
			gone(t, c)
		})
	}
	// A line that can be read may say the word.
	c := begin(t, testLaunch(t), nil)
	send(t, c, requestMark)
	if ev := wait(t, c, TurnEnded); ev.Outcome != Finished || ev.Dropped != 0 {
		t.Errorf("ended as %+v", ev)
	}
}

// A request taken back ends its Answerer's context and gets no reply, which
// would end the scripted program.
func TestRequestTakenBack(t *testing.T) {
	t.Parallel()
	ended := make(chan struct{})
	c := begin(t, testLaunch(t), func(ctx context.Context, _ Request) Answer {
		<-ctx.Done()
		close(ended)
		return Answer{}
	})
	send(t, c, "take back", "after")
	for range 2 {
		if ev := wait(t, c, TurnEnded); ev.Outcome != Finished {
			t.Errorf("ended as %+v", ev)
		}
	}
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Error("the Answerer's context didn't end")
	}
}

func TestStartRefuses(t *testing.T) {
	t.Parallel()
	own := testOwn(t)
	if err := os.MkdirAll(filepath.Join(own.PluginFolder, "hooks"), 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(own.PluginFolder, link); err != nil {
		t.Fatal(err)
	}
	with := func(args ...string) func(*Launch) {
		return func(l *Launch) { l.Args = append(l.Args, args...) }
	}
	only := func(args ...string) func(*Launch) { return func(l *Launch) { l.Args = args } }
	for name, change := range map[string]func(*Launch){
		"no session id":              only("--model", "opus"),
		"another session id":         only("--session-id", "other"),
		"two session ids":            with("--resume", testSession),
		"a session flag at the end":  only("--resume"),
		"another session, joined":    with("-rother"),
		"short flags together":       with("-cp"),
		"-p":                         with("-p"),
		"an output format":           with("--output-format=json"),
		"a permission prompt tool":   with("--permission-prompt-tool", "x"),
		"skipped permissions":        with("--dangerously-skip-permissions"),
		"a forked session":           with("--fork-session"),
		"no environment":             func(l *Launch) { l.Env = nil },
		"the credential's value":     func(l *Launch) { l.Env = append(l.Env, "ANYTHING=x"+own.Credential) },
		"the credential as argument": with("--settings", own.Credential),
		"the plugin folder":          with("--plugin-dir", own.PluginFolder),
		"the plugin folder, joined":  with("--plugin-dir=" + own.PluginFolder + "/"),
		"the plugin folder's inside": with("--plugin-dir", own.PluginFolder+"/hooks"),
		"a link to the plugin":       with("--plugin-dir", link),
		"a relative plugin folder": func(l *Launch) {
			l.Folder = filepath.Dir(own.PluginFolder)
			l.Args = append(l.Args, "--plugin-dir", "x/../plugin")
		},
		"a relative folder": func(l *Launch) { l.Folder = "here" },
	} {
		l := testLaunch(t)
		change(&l)
		c, err := Start(l, sessionID(t), own, nil, withProgram(scripted))
		if err == nil {
			_ = c.EndNow(context.Background())
			t.Errorf("%s was started", name)
		} else if strings.Contains(err.Error(), own.Credential) {
			t.Errorf("%s: the error holds the credential", name)
		}
	}
	for name, o := range map[string]Own{"no credential": {PluginFolder: own.PluginFolder}, "no plugin folder": {Credential: "x"}} {
		if _, err := Start(testLaunch(t), sessionID(t), o, nil, withProgram(scripted)); err == nil {
			t.Errorf("started with %s to compare", name)
		}
	}
	if _, err := Start(testLaunch(t), sessionID(t), own, nil); err == nil {
		t.Error("a missing program was started")
	}
	for _, path := range []string{"claude", "/usr/bin/node", ""} {
		if _, err := NewProgram(path); err == nil {
			t.Errorf("NewProgram took %q", path)
		}
	}
	for _, args := range [][]string{{"--resume", testSession}, {"--resume=" + testSession}, {"-r", testSession}, {"--plugin-dir", "/elsewhere", "--session-id", testSession}} {
		if _, err := NewArgs(args, sessionID(t)); err != nil {
			t.Errorf("%q: %v", args, err)
		}
	}
}

func TestSplitter(t *testing.T) {
	t.Parallel()
	var got []string
	s := splitter{max: 5, line: func(b []byte, _ bool) {
		if b == nil {
			got = append(got, "too long")
			return
		}
		got = append(got, string(b))
	}}
	for _, part := range []string{"ab", "c\n\n12345\n123", "456\nx\r\n1234567\nla", "st"} {
		if n, err := s.Write([]byte(part)); n != len(part) || err != nil {
			t.Fatal(n, err)
		}
	}
	s.flush()
	if want := []string{"abc", "12345", "too long", "x", "too long", "last"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The mark is found wherever the line is cut into writes, and past the limit.
func TestSplitterFindsTheMark(t *testing.T) {
	t.Parallel()
	const all = "no\nxxMARKyy\nMAR\nK\nMMARMARK\nMARMAR K\nlongerthantenMARK\nlongerthantenM\nARK\n"
	want := []bool{false, true, false, false, true, false, true, false, false}
	for size := 1; size <= len(all); size++ {
		var got []bool
		s := splitter{max: 10, mark: "MARK", line: func(_ []byte, marked bool) { got = append(got, marked) }}
		for rest := []byte(all); len(rest) > 0; {
			n := min(size, len(rest))
			if _, err := s.Write(rest[:n]); err != nil {
				t.Fatal(err)
			}
			rest = rest[n:]
		}
		if !slices.Equal(got, want) {
			t.Errorf("in writes of %d: %v, want %v", size, got, want)
		}
	}
}

func TestResultLines(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		line        string
		interrupted bool
		reason      string
	}{
		{`{"subtype":"error_during_execution","is_error":true}`, true, "error_during_execution"},
		{`{"subtype":"error_during_execution","terminal_reason":"model_error","result":" why "}`, false, "why"},
		{`{"subtype":"success","is_error":true,"terminal_reason":"aborted_tools","errors":["a","b"]}`, true, "a; b"},
		{`{"errors":"not a list","result":{"not":"text"}}`, false, "the turn ended in an error"},
		{`{"result":"` + strings.Repeat("é", maxReason) + `"}`, false, strings.Repeat("é", maxReason/2)},
	} {
		var r resultLine
		if err := json.Unmarshal([]byte(tc.line), &r); err != nil {
			t.Fatal(err)
		}
		if got := r.interrupted(true); got != tc.interrupted {
			t.Errorf("%.60s: interrupted is %v", tc.line, got)
		}
		if got := r.reason(); got != tc.reason {
			t.Errorf("%.60s: the reason is %.60q", tc.line, got)
		}
	}
	r := resultLine{UserMessageUUIDs: []string{"a", "b"}}
	if !r.answers("b") || r.answers("c") || !(resultLine{}).answers("c") {
		t.Error("a result is matched to the wrong message")
	}
}

// exec reads an empty environment as the caller's own.
func TestStartCommandNeedsAnEnvironment(t *testing.T) {
	c, _, err := startCommand(Program{}, []string{"--session-id", testSession}, sessionID(t), place{folder: "/"})
	if c != nil || err == nil || err.Error() != "no environment was given" {
		t.Errorf("a start with no environment gave %v", err)
	}
}

// A request that comes in with no message's turn running, as from a turn Claude
// Code started by itself, has no turn's number, and no interrupt can name it.
func TestARequestOfNoMessagesTurn(t *testing.T) {
	t.Parallel()
	l := shell(t,
		`echo '{"type":"control_request","request_id":"r","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":"ls"}}}'
exec sleep 600`)
	c, err := Start(l, sessionID(t), testOwn(t), nil, withProgram(scripted))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.EndNow(context.Background()) }()
	if ev := wait(t, c, Requested); ev.Request.Turn != 0 || c.Turn() != 0 {
		t.Errorf("the request says turn %d, and the process %d, want 0 of both", ev.Request.Turn, c.Turn())
	}
	if err := c.Interrupt(0); !errors.Is(err, ErrNoTurn) {
		t.Errorf("an interrupt of turn 0 gave %v", err)
	}
}

// Each request has the number of the turn it came in.
func TestRequestsHaveTheirTurn(t *testing.T) {
	t.Parallel()
	c := begin(t, testLaunch(t), nil)
	for turn := 1; turn <= 2; turn++ {
		send(t, c, "permission")
		if ev := wait(t, c, Requested); ev.Request.Turn != turn {
			t.Errorf("the request of turn %d says %d", turn, ev.Request.Turn)
		}
		wait(t, c, TurnEnded)
	}
}
