package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// terminalPrompt is what the person types after `niwa dispatch` in their
// terminal.
const terminalPrompt = "Tidy the changelog's headings."

// terminalReply is the session's closing message for that prompt.
const terminalReply = "The changelog's headings are tidy."

// TestEndToEndTerminalSession checks that bunki serves a session it didn't
// start and that the session outlives bunki-core. It runs a built
// bunki-core, named by BUNKI_CORE_BIN, against the fixture's fake niwa and
// koto, and plays the person's terminal itself:
//
//  1. With no bunki-core running, it runs `niwa dispatch --detach --json`
//     from the workspace folder with the terminal's environment, the
//     toolkit found on PATH and no bunki flag (no --environment, so no
//     bunki plugin). The fake niwa answers as niwa does, but it starts no
//     harness, so the test stands in for what niwa and Claude Code leave
//     behind for the session that answer names: a live process in a
//     session of its own with the harness's per-process record, the
//     instance folder, the conversation record, and niwa's listing row.
//  2. It starts bunki-core as the desktop app does, with
//     --exit-with-stdin and the other end of that pipe held here, and
//     checks that the session is listed at its turn, that its
//     conversation and its workflow step are served, and that a message
//     sent through bunki's message endpoint goes to niwa retask for that
//     session and answers delivered. bunki-core runs no dispatch of its
//     own.
//  3. It closes bunki-core's standard input, as the app's quit does, and
//     checks that bunki-core exits 0 within its shutdown limit, that the
//     session's process is still running and its record, conversation
//     and instance are as they were, and that `niwa retask` run from the
//     terminal answers for the session.
//
// A real harness session can't run in CI, so the parts only it can show (a
// real dispatch starting Claude Code, the reply to a message, the session
// answering a retask after bunki-core stops) are the recorded walk in
// docs/walks/WALK-terminal-sessions.md.
func TestEndToEndTerminalSession(t *testing.T) {
	bin := os.Getenv("BUNKI_CORE_BIN")
	if bin == "" {
		t.Skip("set BUNKI_CORE_BIN to a built bunki-core to run the end-to-end test")
	}
	bin, err := filepath.Abs(bin)
	if err != nil {
		t.Fatal(err)
	}
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	terminal := []string{
		"HOME=" + l.Home,
		"CLAUDE_CONFIG_DIR=" + l.ClaudeHome,
		"PATH=" + l.Path(),
		"LANG=C.UTF-8",
		"LC_ALL=C.UTF-8",
	}

	// 1. The person starts a session from their terminal.
	dispatch := exec.Command(filepath.Join(l.NiwaDir, "niwa"), "dispatch", "--detach", "--json", "--name", "tidy-changelog", "--", terminalPrompt)
	dispatch.Dir = l.Workspace
	dispatch.Env = terminal
	out, err := dispatch.Output()
	if err != nil {
		t.Fatalf("niwa dispatch from the terminal: %v", err)
	}
	var dispatched struct {
		Schema  string `json:"schema"`
		Session struct {
			DispatchID    string `json:"dispatch_id"`
			SessionID     string `json:"session_id"`
			InstanceName  string `json:"instance_name"`
			InstancePath  string `json:"instance_path"`
			WorkspaceRoot string `json:"workspace_root"`
		} `json:"session"`
	}
	if err := json.Unmarshal(out, &dispatched); err != nil || dispatched.Schema != "niwa.dispatch/v1" || dispatched.Session.SessionID == "" {
		t.Fatalf("niwa dispatch printed %s", out)
	}
	sess := dispatched.Session
	t.Logf("niwa dispatch from the terminal started session %s in %s", sess.SessionID, sess.InstancePath)

	proc := exec.Command("sleep", "600")
	proc.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := proc.Start(); err != nil {
		t.Fatal(err)
	}
	pid := proc.Process.Pid
	t.Cleanup(func() {
		_ = proc.Process.Kill()
		_ = proc.Wait()
	})
	if err := os.MkdirAll(sess.InstancePath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := fixture.ProcessRecord(l.ClaudeHome, pid, sess.SessionID, "idle", nil); err != nil {
		t.Fatal(err)
	}
	recordPath := filepath.Join(l.ClaudeHome, "sessions", strconv.Itoa(pid)+".json")
	convPath := transcript.RecordPath(l.ClaudeHome, sess.InstancePath, sess.SessionID)
	if err := os.MkdirAll(filepath.Dir(convPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(convPath, terminalConversation(sess.SessionID), 0o600); err != nil {
		t.Fatal(err)
	}
	listing, err := json.Marshal(map[string]any{
		"schema":     "niwa.session.list/v1",
		"workspaces": []map[string]any{{"root": l.Workspace, "names": []string{fixture.WorkspaceName}, "state": "ok"}},
		"sessions": []map[string]any{{
			"session": map[string]any{
				"dispatch_id":    sess.DispatchID,
				"session_id":     sess.SessionID,
				"short_id":       sess.SessionID[:8],
				"session_name":   "tidy-changelog",
				"instance_name":  sess.InstanceName,
				"instance_path":  sess.InstancePath,
				"workspace_root": sess.WorkspaceRoot,
				"agent":          "claude",
			},
			"exists":       "yes",
			"has_instance": true,
			"created":      "2026-12-21T05:00:00Z",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.NiwaDir, "sessions.stdout.txt"), append(listing, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	delivered := `{"schema":"niwa.retask/v1","session":{"id":"` + sess.SessionID + `"},"stopped_first":false,"open_ask":false,"declined":[],"names_lost":false}`
	if err := os.WriteFile(filepath.Join(l.NiwaDir, "retask.stdout.txt"), []byte(delivered+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := map[string][]byte{}
	for _, path := range []string{recordPath, convPath} {
		if before[path], err = os.ReadFile(path); err != nil {
			t.Fatal(err)
		}
	}

	// 2. bunki-core, started as the desktop app starts it.
	cmd := exec.Command(bin, "--port", "0", "--data-dir", l.DataDir(), "--exit-with-stdin")
	cmd.Env = append(slices.Clone(terminal),
		"XDG_CONFIG_HOME="+filepath.Join(l.Home, ".config"),
		"XDG_RUNTIME_DIR="+filepath.Join(l.Root, "runtime"))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// exited holds Wait's answer. Whoever takes it puts it back, so the
	// shutdown check below and this cleanup can each read it once.
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		exited <- <-exited
	})
	link := readLines(t, stdout, 1)[0]
	if !linkRe.MatchString(link) {
		t.Fatalf("bunki-core printed %q, want http://127.0.0.1:<port>/#<code>", link)
	}
	base, code, _ := strings.Cut(link, "#")
	core := coreRun{base: base, origin: strings.TrimSuffix(base, "/"), code: code}
	cred := core.s().exchange(t)
	auth := map[string]string{guard.CredentialHeader: cred}

	var entry pagedata.TaskEntry
	t.Run("listed", func(t *testing.T) {
		list := core.s().list(t, cred)
		for _, task := range list.Tasks {
			if task.ID == sess.DispatchID {
				entry = task
			}
		}
		if entry.ID == "" {
			t.Fatalf("the terminal's session isn't in the task list: %+v", list.Tasks)
		}
		if entry.Name != "tidy-changelog" || entry.WorkspaceRoot != l.Workspace || entry.Mark != pagedata.MarkYourTurn {
			t.Fatalf("task entry = %+v, want tidy-changelog in %s marked %s", entry, l.Workspace, pagedata.MarkYourTurn)
		}
		t.Logf("listed: %s, mark %s", entry.Name, entry.Mark)
	})
	if entry.ID == "" {
		t.FailNow()
	}

	t.Run("conversation", func(t *testing.T) {
		conv := core.s().conversationDoc(t, cred, entry.ID)
		if conv.Status != "ok" || len(conv.Items) != 2 {
			t.Fatalf("conversation = %+v, want the prompt and the reply", conv)
		}
		first, last := conv.Items[0], conv.Items[1]
		if first.Kind != "prompt" || first.Text != terminalPrompt || first.Request == nil || !*first.Request {
			t.Errorf("first item = %+v, want the terminal's request %q", first, terminalPrompt)
		}
		if last.Kind != "closing" || last.Text != terminalReply {
			t.Errorf("last item = %+v, want the closing reply %q", last, terminalReply)
		}
	})

	t.Run("step", func(t *testing.T) {
		status, body := do(t, "GET", base+"api/tasks/"+entry.ID+"/steps", "", auth)
		if status != 200 {
			t.Fatalf("steps = %d %s", status, body)
		}
		var doc pagedata.Steps
		if err := json.Unmarshal(body, &doc); err != nil {
			t.Fatal(err)
		}
		want := pagedata.Steps{Schema: pagedata.StepsSchema, TaskID: entry.ID, Status: pagedata.StepsRunning,
			Runs: []pagedata.StepRun{{ID: fixture.StepRunID, State: fixture.StepRunState, LastActivity: fixture.StepLastActivity}}}
		if !reflect.DeepEqual(doc, want) {
			t.Fatalf("steps = %+v, want %+v", doc, want)
		}
		calls, err := fixture.ReadCalls(l.KotoLog())
		if err != nil {
			t.Fatal(err)
		}
		read := false
		for _, c := range calls {
			if len(c.Args) > 1 && c.Args[0] == "session" && c.Args[1] == "list" && c.Args[len(c.Args)-1] == sess.InstancePath {
				read = true
			}
		}
		if !read {
			t.Fatalf("koto never listed the session's instance %s: %+v", sess.InstancePath, calls)
		}
	})

	t.Run("message", func(t *testing.T) {
		doc := core.s().message(t, cred, entry.ID, "Use sentence case.", "now")
		if doc["result"] != "delivered" {
			t.Fatalf("send = %v, want delivered", doc)
		}
		want := []string{"retask", "--json", "--", sess.SessionID, "Use sentence case."}
		if !slices.ContainsFunc(niwaCalls(t, l), func(c fixture.Call) bool { return slices.Equal(c.Args, want) }) {
			t.Fatalf("bunki-core never ran niwa %q", want)
		}
	})

	// bunki-core started nothing: the one dispatch is the terminal's.
	dispatches := 0
	for _, c := range niwaCalls(t, l) {
		if len(c.Args) > 0 && c.Args[0] == "dispatch" {
			dispatches++
			if slices.Contains(c.Args, "--environment") {
				t.Errorf("a dispatch ran with bunki's --environment: %q", c.Args)
			}
		}
	}
	if dispatches != 1 {
		t.Errorf("niwa ran %d dispatches, want only the terminal's", dispatches)
	}

	// 3. The window closes: the app closes bunki-core's standard input.
	closed := time.Now()
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-exited:
		exited <- err
		if err != nil {
			t.Fatalf("bunki-core exited with %v after stdin closed, stderr %q", err, stderr.String())
		}
	case <-time.After(api.ShutdownLimit):
		t.Fatalf("bunki-core still running %v after stdin closed, stderr %q", api.ShutdownLimit, stderr.String())
	}
	stopped := time.Now()
	t.Logf("bunki-core exited %s after stdin closed", stopped.Sub(closed).Round(time.Millisecond))

	t.Run("outlives bunki-core", func(t *testing.T) {
		if err := syscall.Kill(pid, 0); err != nil {
			t.Fatalf("the session's process (pid %d) isn't running after bunki-core stopped: %v", pid, err)
		}
		for path, was := range before {
			now, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(now, was) {
				t.Errorf("%s changed or went after bunki-core stopped: %v", path, err)
			}
		}
		if info, err := os.Stat(sess.InstancePath); err != nil || !info.IsDir() {
			t.Errorf("the session's instance %s went after bunki-core stopped: %v", sess.InstancePath, err)
		}

		retask := exec.Command(filepath.Join(l.NiwaDir, "niwa"), "retask", "--json", "--", sess.SessionID, "Thanks, that's all.")
		retask.Dir = l.Workspace
		retask.Env = terminal
		out, err := retask.Output()
		if err != nil {
			t.Fatalf("niwa retask from the terminal: %v", err)
		}
		var answer struct {
			Schema  string `json:"schema"`
			Session struct {
				ID string `json:"id"`
			} `json:"session"`
		}
		if err := json.Unmarshal(out, &answer); err != nil || answer.Schema != "niwa.retask/v1" || answer.Session.ID != sess.SessionID {
			t.Fatalf("niwa retask from the terminal printed %s", out)
		}
		// Since bunki-core stopped, niwa ran only the terminal's retask.
		for _, c := range niwaCalls(t, l) {
			if c.At.After(stopped) && (len(c.Args) == 0 || c.Args[0] != "retask") {
				t.Errorf("niwa ran %q after bunki-core stopped", c.Args)
			}
		}
	})
}

// coreRun is a bunki-core run as its own process: its link's parts.
type coreRun struct{ base, origin, code string }

// s gives the shared request helpers, which take a started.
func (c coreRun) s() started { return started{base: c.base, origin: c.origin, code: c.code} }

// niwaCalls reads the fake niwa's log.
func niwaCalls(t *testing.T, l fixture.Layout) []fixture.Call {
	t.Helper()
	calls, err := fixture.ReadCalls(l.CallsLog())
	if err != nil {
		t.Fatal(err)
	}
	return calls
}

// terminalConversation is the session's conversation record: the
// terminal's prompt, the agent's reply and the harness's turn end.
func terminalConversation(sessionID string) []byte {
	lines := []map[string]any{
		{"type": "user", "uuid": "b0000000-0000-4000-8000-000000000001", "parentUuid": nil, "sessionId": sessionID,
			"timestamp": "2026-12-21T05:00:05.000Z", "isSidechain": false, "origin": map[string]any{"kind": "human"},
			"message": map[string]any{"role": "user", "content": terminalPrompt}},
		{"type": "assistant", "uuid": "b0000000-0000-4000-8000-000000000002", "parentUuid": "b0000000-0000-4000-8000-000000000001", "sessionId": sessionID,
			"timestamp": "2026-12-21T05:00:09.000Z", "isSidechain": false,
			"message": map[string]any{"role": "assistant", "content": []map[string]any{{"type": "text", "text": terminalReply}}}},
		{"type": "system", "subtype": "turn_duration", "sessionId": sessionID, "durationMs": 4000},
	}
	var b bytes.Buffer
	for _, line := range lines {
		data, _ := json.Marshal(line)
		b.Write(data)
		b.WriteByte('\n')
	}
	return b.Bytes()
}
