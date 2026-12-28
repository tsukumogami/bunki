package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// dispatchHead is the fixed start of every dispatch bunki-core runs.
var dispatchHead = []string{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--permission-mode", "default", "--environment", "-"}

func (s started) workspaces(t *testing.T, cred string) api.Workspaces {
	t.Helper()
	status, body := do(t, "GET", s.base+"api/workspaces", "", map[string]string{guard.CredentialHeader: cred})
	var doc api.Workspaces
	if err := json.Unmarshal(body, &doc); status != 200 || err != nil || doc.Schema != "bunki.workspaces/v1" {
		t.Fatalf("workspaces = %d %s", status, body)
	}
	return doc
}

func (s started) start(t *testing.T, cred, body string) api.StartResult {
	t.Helper()
	status, data := do(t, "POST", s.base+"api/tasks", body, map[string]string{guard.CredentialHeader: cred, "Origin": s.origin})
	var res api.StartResult
	if err := json.Unmarshal(data, &res); status != 200 || err != nil {
		t.Fatalf("start = %d %s", status, data)
	}
	return res
}

// dispatchCalls returns the logged dispatch runs.
func dispatchCalls(t *testing.T, l fixture.Layout) []fixture.Call {
	t.Helper()
	var out []fixture.Call
	for _, c := range retaskCalls(t, l) {
		if len(c.Args) > 0 && c.Args[0] == "dispatch" {
			out = append(out, c)
		}
	}
	return out
}

func startBody(t *testing.T, workspace, runAs, text, name string) string {
	t.Helper()
	b, err := json.Marshal(map[string]string{"workspace": workspace, "run_as": runAs, "text": text, "name": name})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestStartTask is the step's check: from the page's requests, a skill run
// started in the fixture's workspace reaches niwa as one dispatch from that
// folder with the slash command first and the search path on standard input,
// and the new task shows in the list; an old niwa and a missing niwa each get
// their sentence.
func TestStartTask(t *testing.T) {
	// Every fixture is made before the first start sets PATH to the fake
	// niwa's directory, since making one runs the go command.
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	oldNiwa, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	noNiwa, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := start(t, l, l.NiwaDir)
	cred := s.exchange(t)

	ws := s.workspaces(t, cred)
	if ws.State != api.StateReady || len(ws.Workspaces) != 1 || ws.Workspaces[0].Root != l.Workspace || ws.Workspaces[0].Name != fixture.WorkspaceName {
		t.Fatalf("workspaces = %+v, want the fixture's workspace", ws)
	}

	status, body := do(t, "GET", s.base+"api/run-as", "", map[string]string{guard.CredentialHeader: cred})
	var runAs api.RunAsList
	if err := json.Unmarshal(body, &runAs); status != 200 || err != nil {
		t.Fatalf("run-as = %d %s", status, body)
	}
	var labels []string
	for _, o := range runAs.Options {
		if o.OpensPullRequest != (o.ID == "shirabe:work-on") {
			t.Fatalf("run-as %s says opensPullRequest %v", o.ID, o.OpensPullRequest)
		}
		labels = append(labels, o.Label)
	}
	if !slices.Equal(labels, []string{"Plain request", "shirabe:work-on"}) {
		t.Fatalf("run-as = %q, want Plain request then shirabe:work-on", labels)
	}

	res := s.start(t, cred, startBody(t, l.Workspace, "shirabe:work-on", "fix the login redirect", ""))
	if res.Result != "started" || res.ID != fixture.StartedID {
		t.Fatalf("start = %+v, want started with the new task's id", res)
	}
	calls := dispatchCalls(t, l)
	if len(calls) != 1 {
		t.Fatalf("niwa ran %d dispatches, want 1", len(calls))
	}
	want := append(slices.Clone(dispatchHead), "--skill", "shirabe:work-on", "--", "/shirabe:work-on fix the login redirect")
	if !slices.Equal(calls[0].Args, want) {
		t.Fatalf("dispatch args %q, want %q", calls[0].Args, want)
	}
	if !sameDir(t, calls[0].Dir, l.Workspace) {
		t.Fatalf("dispatch ran in %s, want the workspace folder %s", calls[0].Dir, l.Workspace)
	}
	var stdin struct {
		Path       []string `json:"path"`
		PluginDirs []string `json:"plugin_dirs"`
	}
	if err := json.Unmarshal([]byte(calls[0].Stdin), &stdin); err != nil || !slices.Equal(stdin.Path, []string{l.NiwaDir}) ||
		len(stdin.PluginDirs) != 1 || filepath.Base(stdin.PluginDirs[0]) != "plugin" {
		t.Fatalf("dispatch read %q on standard input, want the search path and the plugin", calls[0].Stdin)
	}
	t.Logf("niwa ran: %q in %s, stdin %s", calls[0].Args, calls[0].Dir, calls[0].Stdin)

	// niwa now lists the started task; the next read shows it.
	addStartedSession(t, l)
	deadline := time.Now().Add(5 * time.Second)
	for {
		status, body := do(t, "GET", s.base+"api/tasks", "", map[string]string{guard.CredentialHeader: cred})
		var list pagedata.TaskList
		if status == 200 && json.Unmarshal(body, &list) == nil && slices.ContainsFunc(list.Tasks, func(e pagedata.TaskEntry) bool { return e.ID == fixture.StartedID }) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the started task wasn't listed within 5 seconds: %s", body)
		}
		time.Sleep(100 * time.Millisecond)
	}

	t.Run("old niwa", func(t *testing.T) {
		l := oldNiwa
		if err := l.SetNiwaVersion(fixture.OldNiwaVersion); err != nil {
			t.Fatal(err)
		}
		s := start(t, l, l.NiwaDir)
		cred := s.exchange(t)
		if ws := s.workspaces(t, cred); ws.State != api.StateTooOld || ws.Sentence != "bunki needs niwa v0.71.0 or later. To install or update it, run this in a terminal: curl -fsSL https://raw.githubusercontent.com/tsukumogami/niwa/main/install.sh | sh" {
			t.Fatalf("workspaces = %+v, want the too-old sentence", ws)
		}
		res := s.start(t, cred, startBody(t, l.Workspace, "plain", "fix it", ""))
		if res.Result != "refused" || len(dispatchCalls(t, l)) != 0 {
			t.Fatalf("start with an old niwa = %+v, want refused with no dispatch", res)
		}
	})

	t.Run("no niwa", func(t *testing.T) {
		l := noNiwa
		s := start(t, l, t.TempDir())
		cred := s.exchange(t)
		if ws := s.workspaces(t, cred); ws.State != api.StateMissing || ws.Sentence != "bunki can't find niwa. To install or update it, run this in a terminal: curl -fsSL https://raw.githubusercontent.com/tsukumogami/niwa/main/install.sh | sh" {
			t.Fatalf("workspaces = %+v, want the missing sentence", ws)
		}
	})
}

// TestStartTaskShapes covers a plain request, a name, a multi-line skill run
// and a workspace niwa doesn't list.
func TestStartTaskShapes(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := start(t, l, l.NiwaDir)
	cred := s.exchange(t)

	cases := []struct {
		what, runAs, text, name string
		want                    []string
	}{
		{"plain", "plain", "fix the login redirect", "", []string{"--", "fix the login redirect"}},
		{"named", "plain", "fix it", "login fix", []string{"--name", "login fix", "--", "fix it"}},
		{"multi-line skill", "shirabe:work-on", "fix the login\nsee the report\n", "",
			[]string{"--skill", "shirabe:work-on", "--", "/shirabe:work-on fix the login\nsee the report\n"}},
	}
	for i, c := range cases {
		res := s.start(t, cred, startBody(t, l.Workspace, c.runAs, c.text, c.name))
		if res.Result != "started" {
			t.Fatalf("%s: start = %+v", c.what, res)
		}
		calls := dispatchCalls(t, l)
		if len(calls) != i+1 {
			t.Fatalf("%s: %d dispatches logged, want %d", c.what, len(calls), i+1)
		}
		if want := append(slices.Clone(dispatchHead), c.want...); !slices.Equal(calls[i].Args, want) {
			t.Errorf("%s: dispatch args %q, want %q", c.what, calls[i].Args, want)
		}
	}

	before := len(dispatchCalls(t, l))
	res := s.start(t, cred, startBody(t, filepath.Join(l.Root, "elsewhere"), "plain", "fix it", ""))
	if res.Result != "refused" || res.Sentence != api.WorkspaceGoneSentence {
		t.Fatalf("an unlisted workspace got %+v, want refused", res)
	}
	status, body := do(t, "POST", s.base+"api/tasks", startBody(t, l.Workspace, "shirabe:not-installed", "fix it", ""),
		map[string]string{guard.CredentialHeader: cred, "Origin": s.origin})
	if status != 400 {
		t.Fatalf("a skill not offered got %d %s, want 400", status, body)
	}
	if after := len(dispatchCalls(t, l)); after != before {
		t.Fatalf("refused starts ran %d dispatches", after-before)
	}

	// A refusal from niwa comes back with its sentence and detail.
	refusal := `{"schema":"niwa.refusal/v1","request":{},"reason":"disk-floor","detail":"1 GB free"}`
	if err := os.WriteFile(filepath.Join(l.NiwaDir, "dispatch.stdout.txt"), []byte(refusal+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.NiwaDir, "dispatch.exit.txt"), []byte("1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res = s.start(t, cred, startBody(t, l.Workspace, "plain", "fix it", ""))
	if res.Result != "refused" || res.Reason != "disk-floor" || res.Detail != "1 GB free" || !strings.Contains(res.Sentence, "disk space") {
		t.Fatalf("a disk-floor refusal came back as %+v", res)
	}
}

// addStartedSession has the fake niwa list the started task beside the
// fixture's session.
func addStartedSession(t *testing.T, l fixture.Layout) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(l.NiwaDir, "stdout.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	rows := doc["sessions"].([]any)
	row := map[string]any{}
	for k, v := range rows[0].(map[string]any) {
		row[k] = v
	}
	session := map[string]any{}
	for k, v := range row["session"].(map[string]any) {
		session[k] = v
	}
	session["dispatch_id"] = fixture.StartedID
	session["session_id"] = "c4d5e6f7-0a1b-4c2d-9e3f-4a5b6c7d8e9f"
	session["session_name"] = "login-redirect"
	row["session"] = session
	doc["sessions"] = append(rows, row)
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.NiwaDir, "sessions.stdout.txt"), append(out, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

// resolvedTemp is t.TempDir() with its links resolved, as bunki names a
// workspace in it once niwa lists it. On macOS the two differ.
func resolvedTemp(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// sameDir says whether a and b name the same folder once symlinks are
// resolved: a fake niwa records its working directory resolved, and on
// macOS t.TempDir() is under /var, a symlink to /private/var.
func sameDir(t *testing.T, a, b string) bool {
	t.Helper()
	ra, err := filepath.EvalSymlinks(a)
	if err != nil {
		return false
	}
	rb, err := filepath.EvalSymlinks(b)
	if err != nil {
		t.Fatal(err)
	}
	return ra == rb
}

// When the plugin can't be written or the hook socket can't be made,
// bunki-core still starts, the task list says requests stay in each task's
// terminal, and a task is dispatched without plugin_dirs. A listener that
// did open is still served, so a hook of a task started earlier still gets
// its card answered.
func TestHookUnavailableDispatchesWithoutPlugin(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, data string)
		// listening is whether the hook socket still opens.
		listening bool
	}{
		{"the plugin can't be written", func(t *testing.T, _ string) {
			saved := writePlugin
			writePlugin = func(*appdata.Dir) error { return errors.New("planted plugin failure") }
			t.Cleanup(func() { writePlugin = saved })
		}, true},
		{"the hook socket can't be made", func(t *testing.T, data string) {
			if err := os.Mkdir(data, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(data, appdata.HookSocket), []byte("not a socket\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l, err := fixture.Create(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			dir, err := os.MkdirTemp("", "bunki")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(dir) })
			data := filepath.Join(dir, "data")
			c.setup(t, data)
			s, _ := startIn(t, l, l.NiwaDir, data)
			cred := s.exchange(t)

			status, body := do(t, "GET", s.base+"api/tasks", "", map[string]string{guard.CredentialHeader: cred})
			var list pagedata.TaskList
			if err := json.Unmarshal(body, &list); status != 200 || err != nil || !list.RequestsInTerminal {
				t.Fatalf("task list = %d %s, want requests_in_terminal true", status, body)
			}
			res := s.start(t, cred, startBody(t, l.Workspace, "plain", "fix it", ""))
			if res.Result != "started" {
				t.Fatalf("start = %+v, want started", res)
			}
			calls := dispatchCalls(t, l)
			want, err := fixture.DispatchStdinWithoutPlugin(l)
			if err != nil {
				t.Fatal(err)
			}
			if len(calls) != 1 || calls[0].Stdin != want {
				t.Fatalf("dispatches %+v, want one reading %s", calls, want)
			}
			t.Logf("%s: requests_in_terminal is true and the dispatch read %s", c.name, calls[0].Stdin)

			// A hook still reaches a listener that opened.
			hook := exec.Command(os.Args[0], "hook")
			hook.Dir = data
			hook.Stdin = bytes.NewReader(fixture.HookInput(fixture.SessionID, fixture.AllowedCommand))
			var out bytes.Buffer
			hook.Stdout = &out
			if err := hook.Start(); err != nil {
				t.Fatal(err)
			}
			client := fixture.Client{Base: s.base, Origin: s.origin, Credential: cred}
			taskID := s.taskID(t, cred)
			if c.listening {
				card, err := client.WaitCard(taskID, "")
				if err != nil {
					_ = hook.Process.Kill()
					_ = hook.Wait()
					t.Fatal(err)
				}
				if status, body, err := client.Answer(taskID, card.ID, "allow"); err != nil || status != 200 {
					t.Fatalf("allow = %d %s %v", status, body, err)
				}
			}
			if err := hook.Wait(); err != nil {
				t.Fatalf("the hook ended with %v", err)
			}
			switch {
			case c.listening && out.String() != fixture.AllowLine+"\n":
				t.Fatalf("the hook printed %q, want the allow line", out.String())
			case !c.listening && out.Len() != 0:
				t.Fatalf("with no socket the hook printed %q, want nothing", out.String())
			}
		})
	}
}

// TestStartTaskWarnings follows niwa's standard error to the answer the page
// reads: niwa's own warning is in it, and a line git printed is only counted,
// with nothing of it anywhere in the answer or in bunki-core's data folder.
func TestStartTaskWarnings(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const own = "niwa dispatch: warning: the dispatch holds no authority, and its parent session is recorded as stripped: no caller"
	errText := "niwa dispatch: using a made-up default\n" +
		"warning: fatal: unable to access 'https://git.test/x.git?access_token=FAKESECRET/': no route\n" + own + "\n"
	if err := os.WriteFile(filepath.Join(l.NiwaDir, "dispatch.stderr.txt"), []byte(errText), 0o600); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(t.TempDir(), "data")
	s, _ := startIn(t, l, l.NiwaDir, data)
	cred := s.exchange(t)
	status, body := do(t, "POST", s.base+"api/tasks", startBody(t, l.Workspace, "plain", "fix it", ""), map[string]string{
		guard.CredentialHeader: cred, "Content-Type": "application/json", "Origin": strings.TrimSuffix(s.base, "/")})
	var res api.StartResult
	if err := json.Unmarshal(body, &res); status != 200 || err != nil || res.Result != "started" || res.ID != fixture.StartedID {
		t.Fatalf("start = %d %s, want started", status, body)
	}
	if !slices.Equal(res.Warnings, []string{own}) || res.WarningsLeftOut != 1 {
		t.Fatalf("start = %s, want niwa's own warning and one left out", body)
	}
	if strings.Contains(string(body), "FAKESECRET") || strings.Contains(string(body), "git.test") {
		t.Fatalf("the left-out line is in the answer: %s", body)
	}
	err = filepath.WalkDir(data, func(path string, d os.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		b, err := os.ReadFile(path)
		if strings.Contains(string(b), "FAKESECRET") {
			t.Errorf("the left-out line is in %s", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
