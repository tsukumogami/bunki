package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// Nothing in this package's tests starts a real session: niwa and koto are the
// fixture's stand-ins, and standIn, below, plays the session.

const (
	caller     = "0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"
	sessionID  = "c4d5e6f7-0a1b-4c2d-9e3f-4a5b6c7d8e9f"
	dispatchID = "dispatch-hand"
	suffix     = "4e870084"
	claudeRan  = "2.1.358"
	sessionPID = 4200
)

// lockedOutput is what a run prints, readable while it runs.
type lockedOutput struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (o *lockedOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.Write(p)
}

// forget drops what was printed so far: the checks print the test's own folder,
// whose name can hold any word.
func (o *lockedOutput) forget() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.buf.Reset()
}

func (o *lockedOutput) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.String()
}

// bench is a machine for one run: stand-in niwa and koto, a harness home, a
// workspace that already lists a session of somebody else's, and a checkout.
type bench struct {
	t   *testing.T
	l   fixture.Layout
	out *lockedOutput
	*tool
}

func newBench(t *testing.T) *bench {
	t.Helper()
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := &bench{t: t, l: l, out: &lockedOutput{}}
	// bunki-core lists the sessions of a folder that's a workspace's root.
	if err := os.MkdirAll(filepath.Join(l.Workspace, ".niwa"), 0o700); err != nil {
		t.Fatal(err)
	}
	b.answer("authority.check.stdout.txt", `{"schema":"niwa.authority.check/v1","state":"bound"}`)
	b.answer("dispatch.stdout.txt", fmt.Sprintf(`{"schema":"niwa.dispatch/v1","session":{"dispatch_id":%q,"session_id":%q,"instance_path":%q,"workspace_root":%q}}`,
		dispatchID, sessionID, b.instancePath(), l.Workspace))
	b.answer("stop.stdout.txt", `{"schema":"niwa.stop/v1"}`)
	b.answer("cleanup.stdout.txt", `{"schema":"niwa.cleanup/v1"}`)
	b.write(filepath.Join(l.KotoDir, "version.stdout.txt"), "koto 0.61.1 (5e9474c6 2026-12-01)\n")
	// koto knows the session, which has recorded no wait.
	if err := fixture.SetWait(l.KotoDir, fixture.NeedsReply{Stdout: fixture.NoWait("anchor-" + sessionID)}); err != nil {
		t.Fatal(err)
	}
	mode := strings.ReplaceAll(fixture.ModeInteractive, fixture.SessionID, sessionID)
	if err := fixture.SetMode(l.KotoDir, fixture.NeedsReply{Stdout: mode}); err != nil {
		t.Fatal(err)
	}
	b.list("")
	niwaBin := b.removingNiwa()

	checkout := filepath.Join(t.TempDir(), "checkout")
	b.write(filepath.Join(checkout, "go.mod"), "module checkout\n")
	b.write(filepath.Join(checkout, "docs", "window-list.md"), "# list\n")
	for _, args := range [][]string{{"init", "-q"}, {"add", "."},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "one"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = checkout
		cmd.Env = append(os.Environ(), "HOME="+l.Home)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}

	work, err := os.MkdirTemp("", workPrefix)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(work) })
	b.tool = &tool{
		version: "0.12.0", instance: l.Instance, checkout: checkout, work: work,
		// A test that means to start bunki-core brings one that was built.
		coreBin: filepath.Join(l.Root, "no-core"),
		environ: []string{
			"PATH=" + niwaBin + string(os.PathListSeparator) + l.Path() + string(os.PathListSeparator) + os.Getenv("PATH"),
			"HOME=" + l.Home, "CLAUDE_CONFIG_DIR=" + l.ClaudeHome, "TMPDIR=" + os.TempDir(),
			callerKey + "=stand-in-key", "CLAUDE_CODE_SESSION_ID=" + caller, "GORACE=atexit_sleep_ms=0",
		},
		out: b.out, clock: realClock{}, lim: defaults,
	}
	b.lim.poll = 50 * time.Millisecond
	b.lim.reply = 20 * time.Second
	// One run in TestRun has the real lapse, and a short stand that isn't 0.
	b.lim.stand, b.lim.refresh, b.lim.lapse = 0, 50*time.Millisecond, 0
	return b
}

// afterCleanup is the answer file the stand-in niwa lists its sessions from
// once it has carried out a cleanup: without this run's session, unless a test
// writes another.
const afterCleanup = "after-cleanup.txt"

// removingNiwa makes a niwa that runs the stand-in one and, before a cleanup it
// carried out returns, changes its list and removes the session's folder, as
// niwa does. A folder that holds something stays. It returns the folder it's in.
func (b *bench) removingNiwa() string {
	b.t.Helper()
	b.answer(afterCleanup, b.listDoc("ok"))
	bin, stand := b.t.TempDir(), b.l.NiwaDir
	b.write(filepath.Join(bin, "niwa"), "#!/bin/sh\n[ \"$1\" = cleanup ] || exec '"+stand+"/niwa' \"$@\"\n"+
		"'"+stand+"/niwa' \"$@\"\ncode=$?\n"+
		"if [ \"$code\" = 0 ]; then\n  mv '"+stand+"/"+afterCleanup+"' '"+stand+"/stdout.txt'\n  rmdir '"+b.instancePath()+"' 2>/dev/null\nfi\n"+
		"exit \"$code\"\n")
	if err := os.Chmod(filepath.Join(bin, "niwa"), 0o700); err != nil {
		b.t.Fatal(err)
	}
	return bin
}

func (b *bench) instancePath() string { return filepath.Join(b.l.Workspace, "inst-2") }

func (b *bench) write(path, text string) {
	b.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		b.t.Fatal(err)
	}
	// Whole or not at all: a stand-in may be reading it.
	if err := os.WriteFile(path+".new", []byte(text), 0o600); err != nil {
		b.t.Fatal(err)
	}
	if err := os.Rename(path+".new", path); err != nil {
		b.t.Fatal(err)
	}
}

// answer sets one of the stand-in niwa's answer files.
func (b *bench) answer(file, text string) {
	b.t.Helper()
	b.write(filepath.Join(b.l.NiwaDir, file), text)
}

// setenv changes the environment the run is given; an empty value unsets.
func (b *bench) setenv(name, value string) {
	b.environ = slices.DeleteFunc(b.environ, func(kv string) bool { return strings.HasPrefix(kv, name+"=") })
	if value != "" {
		b.environ = append(b.environ, name+"="+value)
	}
}

// list has niwa list somebody else's session and, under each name given, one
// with this run's id.
func (b *bench) list(names ...string) {
	b.t.Helper()
	b.answer("stdout.txt", b.listDoc("ok", names...))
}

// listDoc is the list that list has niwa give, with this run's workspace in
// state.
func (b *bench) listDoc(state string, names ...string) string {
	b.t.Helper()
	rows := []map[string]any{b.listed(fixture.SessionID, "", fixture.TaskName, b.l.Instance)}
	for _, name := range names {
		if name != "" {
			rows = append(rows, b.listed(sessionID, dispatchID, name, b.instancePath()))
		}
	}
	return b.listOf(state, rows)
}

func (b *bench) listed(id, dispatch, name, path string) map[string]any {
	s := map[string]any{"session_id": id, "short_id": id[:8], "session_name": name, "instance_name": filepath.Base(path),
		"instance_path": path, "workspace_root": b.l.Workspace, "agent": "claude"}
	if dispatch != "" {
		s["dispatch_id"] = dispatch
	}
	return map[string]any{"session": s, "exists": "yes", "has_instance": true, "created": "2026-11-30T10:00:00Z"}
}

func (b *bench) setList(rows []map[string]any) { b.answer("stdout.txt", b.listOf("ok", rows)) }

// unreadable has niwa answer that it can't read the workspace's sessions.
func (b *bench) unreadable() {
	b.answer("stdout.txt", b.listOf("sessions-unreadable", []map[string]any{}))
}

func (b *bench) listOf(state string, rows []map[string]any) string {
	b.t.Helper()
	doc, err := json.Marshal(map[string]any{"schema": "niwa.session.list/v1", "sessions": rows,
		"workspaces": []map[string]any{{"root": filepath.Join(b.l.Root, "elsewhere"), "names": []string{}, "state": "root-missing"},
			{"root": b.l.Workspace, "names": []string{fixture.WorkspaceName}, "state": state}}})
	if err != nil {
		b.t.Fatal(err)
	}
	return string(doc)
}

// calls are the runs of the stand-in niwa so far.
func (b *bench) calls() []fixture.Call {
	b.t.Helper()
	if _, err := os.Stat(b.l.CallsLog()); err != nil {
		return nil
	}
	calls, err := fixture.ReadCalls(b.l.CallsLog())
	if err != nil {
		b.t.Fatal(err)
	}
	return calls
}

// verbs are the runs of the stand-in niwa whose first word is one of names.
func (b *bench) verbs(names ...string) []fixture.Call {
	b.t.Helper()
	return slices.DeleteFunc(b.calls(), func(c fixture.Call) bool { return len(c.Args) == 0 || !slices.Contains(names, c.Args[0]) })
}

// onlyOurs fails when a message, a stop or a cleanup named another session.
func (b *bench) onlyOurs() {
	b.t.Helper()
	for _, c := range b.verbs("retask", "stop", "cleanup") {
		at := slices.Index(c.Args, "--")
		if at < 0 || at+1 >= len(c.Args) || c.Args[at+1] != sessionID {
			b.t.Errorf("niwa was run with %q, which isn't about the session this run started", c.Args)
		}
	}
}

// quietOnceStopped fails when, after niwa was asked to stop the session, a
// message went out or a bunki-core started. Asking niwa for its version is the
// first thing a bunki-core does, and nothing this run asks of one that's
// running has it ask again so late. The run itself asks only before the stop.
func (b *bench) quietOnceStopped() {
	b.t.Helper()
	stopped := false
	for _, c := range b.calls() {
		switch {
		case len(c.Args) == 0:
		case c.Args[0] == "stop":
			stopped = true
		case stopped && (c.Args[0] == "retask" || c.Kind == "probe"):
			b.t.Errorf("niwa was run with %q after it was asked to stop the session", c.Args)
		}
	}
}

func (b *bench) record() string {
	data, err := os.ReadFile(filepath.Join(b.checkout, recordFile))
	if err != nil {
		return ""
	}
	return string(data)
}

// niwa's own lines ahead of a message it delivers: to a session it stopped
// first, and to one that had stopped.
const (
	stoppedLine = "This turn resumes your session to deliver a new message: niwa stopped the session and woke it in place with the message below. It is not a fresh start; your earlier context and work carry on."
	wokenLine   = "This turn resumes your session to deliver a new message: niwa woke the stopped session in place with the message below. It is not a fresh start; your earlier context and work carry on."
)

// standIn plays the session: it watches the stand-in niwa's log and does what
// a session would for each call, writing the records bunki-core reads and
// running the plugin's own hook for a permission request.
type standIn struct {
	b    *bench
	mu   sync.Mutex
	seen int
	stop chan struct{}
	done chan struct{}
	// first is what the session does in its first turn; nil has it do as the
	// first prompt says.
	first func(s *standIn)
	// takes, when set, is asked first about each message; true means it has
	// dealt with it.
	takes func(s *standIn, text string) bool
	// ask is the command a RUN message has it ask for; nil for the right one.
	ask func(n string) string
	// choice is the command it goes on with after the answer to its first
	// question; nil for the one that goes with the option it was given.
	choice func(option string) int
	// late is how long after niwa's answer the session takes to write a
	// message down; until then it reads as it did before.
	late func(text string) time.Duration
	// unnamed leaves Claude Code's version out of the conversation record.
	unnamed bool

	name    string // what niwa lists it as, once started
	script  string // the command it was told of
	hook    *fixture.Hook
	command *exec.Cmd
	answers []string // what each hook that was answered printed
	left    []string // what each hook of its second question printed
	lines   int
}

func (b *bench) play(s *standIn) *standIn {
	s.b, s.stop, s.done = b, make(chan struct{}), make(chan struct{})
	go func() {
		defer close(s.done)
		for {
			select {
			case <-s.stop:
				return
			case <-time.After(10 * time.Millisecond):
			}
			calls := b.calls()
			for _, c := range calls[s.seen:] {
				s.called(c)
			}
			s.seen = len(calls)
		}
	}()
	b.t.Cleanup(func() {
		close(s.stop)
		<-s.done
		s.mu.Lock()
		defer s.mu.Unlock()
		s.drop()
	})
	return s
}

func (s *standIn) called(c fixture.Call) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(c.Args) == 0 {
		return
	}
	last := c.Args[len(c.Args)-1]
	switch c.Args[0] {
	case "dispatch":
		name := c.Args[slices.Index(c.Args, "--name")+1]
		s.name = strings.ReplaceAll(name, "-", "_") + "-" + suffix
		for _, line := range strings.Split(last, "\n") {
			if script, ok := strings.CutSuffix(line, "hold.sh N"); ok {
				s.script = script + "hold.sh"
			}
		}
		// The session is listed before its first turn. That turn mostly starts with
		// a request for a permission, and bunki-core leaves a request to the terminal
		// when it finds no listed session for it, which these tests don't expect.
		s.b.list(s.name)
		s.prompt(last)
		if s.first != nil {
			s.first(s)
		} else {
			s.asIsTold()
		}
	case "retask":
		line := wokenLine
		if s.hook != nil || s.command != nil {
			line = stoppedLine
		}
		s.drop()
		if s.late != nil {
			time.Sleep(s.late(last))
		}
		s.prompt(line + "\n\n" + last)
		if s.takes != nil && s.takes(s, last) {
			return
		}
		n, run := strings.CutPrefix(last, "RUN ")
		if run {
			s.request(n, s.ended)
		} else {
			s.reply("GOT " + last)
		}
	case "stop":
		s.drop()
	}
}

// TestStandInIsListedFirst holds the stand-in to the usual order of a real
// session. bunki-core leaves a request of a session niwa doesn't list yet to
// the terminal, so a first turn that starts sooner can lose its first request.
func TestStandInIsListedFirst(t *testing.T) {
	b := newBench(t)
	began, listed := false, false
	s := &standIn{b: b, first: func(*standIn) {
		list, err := os.ReadFile(filepath.Join(b.l.NiwaDir, "stdout.txt"))
		if err != nil {
			t.Error(err)
		}
		began, listed = true, strings.Contains(string(list), sessionID)
	}}
	s.called(fixture.Call{Args: dispatchCommand(namePrefix+"00000000", "the first prompt").args})
	if !began || !listed {
		t.Errorf("the first turn started: %v; the session was listed by then: %v; want it listed before its first turn starts", began, listed)
	}
}

// drop ends what the session is stopped on or running, as niwa does before it
// delivers a message.
func (s *standIn) drop() {
	if s.hook != nil {
		_ = s.hook.KillHook()
		s.hook = nil
	}
	if s.command != nil {
		_ = syscall.Kill(-s.command.Process.Pid, syscall.SIGKILL)
		s.command = nil
	}
}

// asIsTold takes the first turn as the first prompt says: a command, a question,
// the command that goes with the answer, and a question more.
func (s *standIn) asIsTold() {
	s.request(strconv.Itoa(beforeCard), func() {
		s.asks(`{"question":"Which one?","header":"Pick","multiSelect":false,"options":[{"label":"FIRST"},{"label":"SECOND"}]}`, func(out string) {
			if out == "" {
				return // it stands in the terminal
			}
			option := pickedIn(out)
			n := map[string]int{otherOption: notPicked, pickedOption: picked}[option]
			if s.choice != nil {
				n = s.choice(option)
			}
			if n == 0 {
				s.reply("REFUSED")
				return
			}
			s.request(strconv.Itoa(n), func() {
				if s.b.lim.lapse == 0 {
					// bunki would still hold it for the card. A run that doesn't
					// wait that out gets it where it would be after the wait.
					s.status("waiting", "input needed")
					return
				}
				s.asks(`{"question":"And now?","header":"Then","multiSelect":false,"options":[{"label":"A"},{"label":"B"}]}`, func(out string) {
					s.left = append(s.left, out)
				})
			})
		})
	})
}

// pickedIn is the option a hook's output gives as the answer to the first
// question, or "".
func pickedIn(out string) string {
	var got struct {
		HookSpecificOutput struct {
			Decision struct {
				UpdatedInput struct{ Answers map[string]string }
			}
		}
	}
	_ = json.Unmarshal([]byte(out), &got)
	return got.HookSpecificOutput.Decision.UpdatedInput.Answers["Which one?"]
}

// asks has the session wait for the answer to a question, which its hook gives
// to then: "" when bunki leaves the question to the terminal.
func (s *standIn) asks(question string, then func(out string)) {
	s.status("waiting", "input needed")
	hook, err := fixture.RunHook(filepath.Join(filepath.Dir(s.script), "data"), s.b.l.Root, []byte(`{"session_id":"`+sessionID+
		`","hook_event_name":"PermissionRequest","tool_name":"AskUserQuestion","tool_input":{"questions":[`+question+`]}}`))
	if err != nil {
		s.b.t.Errorf("the hook didn't start: %v", err)
		return
	}
	s.hook = hook
	go func() {
		out, err := hook.Wait(30 * time.Second)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.hook != hook {
			return // dropped
		}
		if err != nil {
			s.hook = nil
			return
		}
		if out != "" {
			s.hook = nil
			s.status("busy", nil)
		}
		then(out)
	}()
}

// ended ends the turn of a command that has ended.
func (s *standIn) ended() { s.reply("DONE") }

// request asks permission for the command, runs it if the answer allows it,
// and goes on with then once the command has ended. A refusal ends the turn.
func (s *standIn) request(n string, then func()) {
	command := s.script + " " + n
	if s.ask != nil {
		command = s.ask(n)
	}
	s.status("busy", nil)
	hook, err := fixture.RunHook(filepath.Join(filepath.Dir(s.script), "data"), s.b.l.Root, fixture.HookInput(sessionID, command))
	if err != nil {
		s.b.t.Errorf("the hook didn't start: %v", err)
		return
	}
	s.hook = hook
	s.status("waiting", "permission prompt")
	go func() {
		out, err := hook.Wait(30 * time.Second)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.hook != hook {
			return // dropped
		}
		s.hook = nil
		if err != nil {
			return
		}
		s.answers = append(s.answers, out)
		if !strings.Contains(out, `"allow"`) {
			s.reply("REFUSED")
			return
		}
		s.run(command, then)
	}()
}

// run runs the command, and goes on with then when it has ended.
func (s *standIn) run(command string, then func()) {
	s.status("busy", nil)
	cmd := exec.Command("sh", "-c", command)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		s.b.t.Errorf("the command didn't start: %v", err)
		return
	}
	s.command = cmd
	go func() {
		_ = cmd.Wait()
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.command == cmd {
			s.command = nil
			then()
		}
	}()
}

func (s *standIn) status(status string, waitingFor any) {
	if err := fixture.ProcessRecord(s.b.l.ClaudeHome, sessionPID, sessionID, status, waitingFor); err != nil {
		s.b.t.Errorf("the status record: %v", err)
	}
}

// add appends one line to the session's conversation record.
func (s *standIn) add(line map[string]any) {
	path := transcript.RecordPath(s.b.l.ClaudeHome, s.b.instancePath(), sessionID)
	s.lines++
	line["uuid"] = fmt.Sprintf("b0000000-0000-4000-8000-%012d", s.lines)
	line["sessionId"], line["isSidechain"] = sessionID, false
	if !s.unnamed {
		line["version"] = claudeRan
	}
	line["timestamp"] = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	data, _ := json.Marshal(line)
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		_, err = f.Write(append(data, '\n'))
		_ = f.Close()
	}
	if err != nil {
		s.b.t.Errorf("the conversation record: %v", err)
	}
}

func (s *standIn) prompt(text string) {
	s.status("busy", nil)
	s.add(map[string]any{"type": "user", "origin": map[string]any{"kind": "human"},
		"message": map[string]any{"role": "user", "content": text}})
}

func (s *standIn) reply(text string) {
	s.add(map[string]any{"type": "assistant", "message": map[string]any{"role": "assistant",
		"content": []map[string]any{{"type": "text", "text": text}}}})
	s.add(map[string]any{"type": "system", "subtype": "turn_duration", "durationMs": 2100})
	s.status("idle", nil)
}

// handClock is a clock tests move. Sleep moves it by itself unless still is
// set, and calls slept with the number of sleeps so far.
type handClock struct {
	mu        sync.Mutex
	now       time.Time
	still     bool
	slept     func(n int)
	sleeps    int
	deadlines []deadline
}

type deadline struct {
	at     time.Time
	cancel context.CancelFunc
}

func newHandClock() *handClock {
	return &handClock{now: time.Date(2027, 1, 12, 9, 0, 0, 0, time.UTC)}
}

func (c *handClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *handClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	for _, d := range c.deadlines {
		if !c.now.Before(d.at) {
			d.cancel()
		}
	}
}

// run has a clock that stood still move by itself from now on.
func (c *handClock) run() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.still = false
}

func (c *handClock) Sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	still := c.still
	c.mu.Unlock()
	if still {
		return realClock{}.Sleep(ctx, 10*time.Millisecond)
	}
	c.Advance(d)
	c.sleeps++
	if c.slept != nil {
		c.slept(c.sleeps)
	}
	return ctx.Err()
}

func (c *handClock) WithDeadline(ctx context.Context, at time.Time) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.now.Before(at) {
		cancel()
	}
	c.deadlines = append(c.deadlines, deadline{at, cancel})
	return ctx, cancel
}

// waitFor waits for look to hold.
func waitFor(t *testing.T, what string, look func() bool) {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if look() {
			return
		}
	}
	t.Fatalf("waited 30 seconds for %s", what)
}
