package hostproc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/hostlib/hostlibtest"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/sessions"
	"github.com/tsukumogami/bunki/core/tools/offreal"
)

// claude is the scripted stand-in, a file of that name, built once.
var claude string

func TestMain(m *testing.M) {
	os.Exit(offreal.Run(func() int {
		dir, err := os.MkdirTemp("", "hostproc")
		if err != nil {
			panic(err)
		}
		defer func() { _ = os.RemoveAll(dir) }()
		claude = filepath.Join(dir, "claude")
		if out, err := exec.Command("go", "build", "-o", claude, "github.com/tsukumogami/bunki/core/tools/fakeclaude").CombinedOutput(); err != nil {
			panic(string(out))
		}
		return m.Run()
	}))
}

const (
	testSession = hostlib.SessionID("6f1c2a34-0000-4000-8000-000000000233")
	credential  = "the-made-up-credential"
)

func processes(t *testing.T) Processes {
	t.Helper()
	return Processes{Own: child.Own{Credential: credential, PluginFolder: filepath.Join(t.TempDir(), "plugin")}}
}

func testLaunch(t *testing.T, flags ...string) hostlib.Launch {
	t.Helper()
	return hostlib.Launch{
		Dir: t.TempDir(), Program: claude,
		Args: append(hostlib.Hidden{"--session-id", string(testSession)}, flags...),
		Env:  hostlib.Hidden{"HOME=/nonexistent", "PATH=/usr/bin:/bin"},
	}
}

func begin(t *testing.T, l hostlib.Launch) sessions.Process {
	t.Helper()
	p, err := processes(t).Start(t.Context(), l, testSession, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_ = p.EndNow(ctx)
	})
	return p
}

// next is the process's next event.
func next(t *testing.T, p sessions.Process) sessions.Event {
	t.Helper()
	select {
	case e, ok := <-p.Events():
		if !ok {
			t.Fatal("the events ended")
		}
		return e
	case <-time.After(20 * time.Second):
		t.Fatal("no event")
	}
	return sessions.Event{}
}

func TestEvents(t *testing.T) {
	t.Parallel()
	p := begin(t, testLaunch(t))
	for i, message := range []string{"hello", "permission"} { // the request is no event
		if err := p.Send(message); err != nil {
			t.Fatal(err)
		}
		for _, want := range []sessions.EventKind{sessions.TurnStarted, sessions.TurnEnded} {
			if e := next(t, p); e.Kind != want || e.Turn != i+1 {
				t.Fatalf("%q gave event %+v, want kind %d of turn %d", message, e, want, i+1)
			}
		}
	}
	if err := p.End(t.Context()); err != nil {
		t.Fatal(err)
	}
	if e := next(t, p); e.Kind != sessions.Exited || e.Why == "" {
		t.Errorf("the last event is %+v", e)
	}
	if _, more := <-p.Events(); more {
		t.Error("an event came after the exit")
	}
}

// The exit says which texts the process never got.
func TestUnsent(t *testing.T) {
	t.Parallel()
	p := begin(t, testLaunch(t))
	for _, message := range []string{"long", "one", "two"} {
		if err := p.Send(message); err != nil {
			t.Fatal(err)
		}
	}
	if e := next(t, p); e.Kind != sessions.TurnStarted {
		t.Fatalf("the first event is %+v", e)
	}
	go func() { _ = p.EndNow(context.Background()) }()
	if e := next(t, p); e.Kind != sessions.Exited || !slices.Equal(e.Unsent, []string{"one", "two"}) {
		t.Errorf("the exit is %+v, want the two texts behind the turn", e)
	}
}

// The exit gives a message that may have arrived apart from those that never did.
func TestUnsure(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path, queued := filepath.Join(dir, "script"), filepath.Join(dir, "queued")
	// It takes the second message and exits without a word. The stand-in runs it:
	// a script that was just written can't always be started itself.
	script := "read -r first\nuntil [ -e '" + queued + "' ]; do sleep 0.05; done\n" +
		`echo '{"type":"result","subtype":"success"}'` + "\nread -r second\n"
	if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	p := begin(t, testLaunch(t, "--fake-script", path))
	for _, message := range []string{"first", "one", "two"} {
		if err := p.Send(message); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(queued, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for {
		e := next(t, p)
		if e.Kind != sessions.Exited {
			continue
		}
		if e.Unsure != "one" || !slices.Equal(e.Unsent, []string{"two"}) {
			t.Errorf("the exit is %+v, want to be unsure of one, with two unsent", e)
		}
		return
	}
}

// The reason of an exit is logged, so it holds nothing Claude Code printed.
func TestExitReason(t *testing.T) {
	t.Parallel()
	for message, want := range map[string]string{
		"fail and exit": "exit status 1",
		"no id":         child.ReasonUnreadable,
	} {
		t.Run(message, func(t *testing.T) {
			t.Parallel()
			l := testLaunch(t)
			p := begin(t, l)
			if err := p.Send(message); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(l.Dir, "may-end"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			e := next(t, p)
			for e.Kind != sessions.Exited {
				e = next(t, p)
			}
			if e.Why != want {
				t.Errorf("the reason is %q, want %q", e.Why, want)
			}
		})
	}
}

func TestStartRefuses(t *testing.T) {
	t.Parallel()
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	for name, c := range map[string]struct {
		ctx    context.Context
		id     hostlib.SessionID
		change func(*hostlib.Launch)
	}{
		"a start already cancelled": {ended, testSession, func(*hostlib.Launch) {}},
		"no session id":             {t.Context(), "", func(*hostlib.Launch) {}},
		"another program":           {t.Context(), testSession, func(l *hostlib.Launch) { l.Program = "/bin/sh" }},
		"another session":           {t.Context(), "6f1c2a34-0000-4000-8000-000000000999", func(*hostlib.Launch) {}},
		"the credential": {t.Context(), testSession, func(l *hostlib.Launch) {
			l.Env = append(l.Env, "X="+credential)
		}},
		"the session bunki-core was started from": {t.Context(), testSession, func(l *hostlib.Launch) {
			l.Env = append(l.Env, "CLAUDECODE=1")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := testLaunch(t)
			c.change(&l)
			p, err := processes(t).Start(c.ctx, l, c.id, nil)
			if err == nil {
				_ = p.EndNow(t.Context())
				t.Fatal("it started")
			}
			if strings.Contains(err.Error(), credential) {
				t.Error("the error holds the credential")
			}
		})
	}
}

// Whatever prints what bunki keeps from its sessions doesn't print the credential.
func TestTheCredentialIsNotPrinted(t *testing.T) {
	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		if got := fmt.Sprintf(verb, processes(t)); strings.Contains(got, credential) {
			t.Errorf("%s prints the credential", verb)
		}
	}
}

func TestEndOrphan(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		program, claude string
		refused         string // part of the refusal, or empty when the process is ended
	}{
		"its own program":            {claude, "", ""},
		"the one on the search path": {"", claude, ""},
		"no program known":           {"", "", "no program was given"},
		"another program":            {"/nonexistent/claude", claude, "no such file"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := begin(t, testLaunch(t))
			// Linux lets a start return before the new process's arguments can be
			// read, and EndOrphan goes by them. After a turn it's certainly up.
			if err := p.Send("hello"); err != nil {
				t.Fatal(err)
			}
			for next(t, p).Kind != sessions.TurnEnded {
			}
			go func() {
				for range p.Events() {
				}
			}()
			live := p.Live()
			if live.Program != claude {
				t.Errorf("the process's program is %q", live.Program)
			}
			live.Program = c.program
			ps := processes(t)
			ps.Claude = c.claude
			err := ps.EndOrphan(t.Context(), live, testSession)
			if c.refused == "" {
				if err != nil {
					t.Errorf("EndOrphan answers %v, want the process ended", err)
				}
				return
			}
			if !errors.Is(err, child.ErrNotConfirmed) || !strings.Contains(err.Error(), c.refused) {
				t.Errorf("EndOrphan answers %v, want it unconfirmed: %s", err, c.refused)
			}
			if syscall.Kill(live.PID, 0) != nil {
				t.Error("the process was ended")
			}
		})
	}
}

// library is niwa's fake with launches the scripted stand-in can start.
type library struct {
	*hostlibtest.Fake
	log string // the stand-in's
	dir string // for the sessions to start in, since the fake's instances are no folders
}

func (l library) real(launch hostlib.Launch, err error) (hostlib.Launch, error) {
	launch.Program, launch.Dir = claude, l.dir
	if n := len(launch.Args); n > 0 {
		launch.Args = hostlib.Hidden{"--resume", launch.Args[n-1], "--fake-log", l.log}
	}
	return launch, err
}

func (l library) ComposeLaunch(ctx context.Context, r hostlib.Registered) (hostlib.Launch, error) {
	return l.real(l.Fake.ComposeLaunch(ctx, r))
}

func (l library) ComposeResume(ctx context.Context, r hostlib.Resume) (hostlib.Launch, error) {
	return l.real(l.Fake.ComposeResume(ctx, r))
}

// A session goes the whole way through the manager with a real process: started,
// a request held, a person's answer given, a message sent, and ended.
func TestSessionThroughTheManager(t *testing.T) {
	t.Parallel()
	// Every variable a session may not have, with made-up values.
	environ := []string{"PATH=/usr/bin:/bin", "HOME=/nonexistent", "CLAUDE_CONFIG_DIR=/kept", "BUNKI_CREDENTIAL=" + credential, "OTHER=" + credential}
	for _, name := range leftOut {
		environ = append(environ, name+"=made-up")
	}
	env, err := Env(environ, credential)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := appdata.Open(filepath.Join(t.TempDir(), "bunki"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dir.Close() })
	lib := library{Fake: hostlibtest.New(), log: filepath.Join(t.TempDir(), "log"), dir: t.TempDir()}
	requests := permreq.NewHosted(nil)
	m, err := sessions.Open(t.Context(), sessions.Config{
		Dir: dir, Library: lib, Processes: processes(t), Requests: requests, Log: io.Discard,
		CheckTools: func(context.Context) error { return nil },
		Env:        env, Credential: credential, NiwaPath: "/usr/bin/niwa", Shell: "/bin/sh",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Quit(context.Background()) })

	const workspace = "/work"
	s, err := m.Start(t.Context(), sessions.StartRequest{Workspace: workspace, Message: "permission"})
	if err != nil {
		t.Fatal(err)
	}
	task := string(s.DispatchID)
	requests.Viewed(permreq.View{Workspace: workspace, Task: task, Window: "w", Word: 1, Open: true})
	until(t, "the request is shown", func() bool { return requests.Card(task) != nil })
	if why := requests.ApplyAnswer(t.Context(), task, requests.Card(task).ID, false, ""); why != "" {
		t.Fatalf("the answer gave %q", why)
	}
	idle := func() bool { l := m.List(); return len(l) == 1 && !l[0].Working }
	until(t, "the turn ended", idle)
	if err := m.Message(t.Context(), s.ID, "hello"); err != nil {
		t.Fatal(err)
	}
	if err := m.End(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	if got := m.List()[0].State; got != sessions.Finished {
		t.Errorf("the session is %s", got)
	}

	start, lines := readLog(t, lib.log)
	for _, entry := range start.Env {
		name, _, _ := strings.Cut(entry, "=")
		if slices.Contains(leftOut, name) || strings.HasPrefix(name, "BUNKI_") || strings.Contains(entry, credential) {
			t.Errorf("the session was given %s", name)
		}
	}
	if !slices.Contains(start.Env, "CLAUDE_CONFIG_DIR=/kept") {
		t.Error("the person's own setting is gone")
	}
	var got []string
	for _, l := range lines {
		switch l.Type {
		case "user":
			got = append(got, l.Message.Content)
		case "control_response":
			got = append(got, "answer "+l.Response.Response.Behavior)
		}
	}
	if want := []string{"permission", "answer deny", "hello"}; !slices.Equal(got, want) {
		t.Errorf("the process was sent %q, want %q", got, want)
	}
}

// until waits for something to hold, and fails when it doesn't in time.
func until(t *testing.T, what string, holds func() bool) {
	t.Helper()
	for limit := time.Now().Add(20 * time.Second); !holds(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatalf("never: %s", what)
		}
	}
}

type sent struct {
	Type    string
	Message struct{ Content string }
	// Response is an answer to a request.
	Response struct{ Response struct{ Behavior string } }
}

// readLog is how the stand-in was started, and the lines it was sent.
func readLog(t *testing.T, path string) (start struct{ Env []string }, lines []sent) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, 1<<20)
	for first := true; sc.Scan(); first = false {
		var l sent
		into := any(&l)
		if first {
			into = &start
		}
		if err := json.Unmarshal(sc.Bytes(), into); err != nil {
			t.Fatal(err)
		}
		if !first {
			lines = append(lines, l)
		}
	}
	return start, lines
}
