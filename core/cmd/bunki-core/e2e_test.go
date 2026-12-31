package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/presence"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// TestEndToEnd runs a built bunki-core, named by BUNKI_CORE_BIN, against the
// fixture: a fake niwa first on PATH, a fake koto second, and a fixture
// harness home. With BUNKI_E2E_STRACE=1 (Linux) it records every program the
// core starts, with its arguments, and allows only niwa runs whose arguments
// have a shape in niwaShapes and koto runs with a shape in kotoShapes; it
// also records every connect, bind and listen, and fails any connect by the
// core's own threads and any bind or listen but the hook socket's and the
// page's on 127.0.0.1.
func TestEndToEnd(t *testing.T) {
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
	// niwa also lists a session it says no longer exists, with no live
	// process, which the task list marks gone.
	if err := fixture.ListGone(l); err != nil {
		t.Fatal(err)
	}

	env := []string{
		"HOME=" + l.Home,
		"CLAUDE_CONFIG_DIR=" + l.ClaudeHome,
		"PATH=" + l.Path(),
		"LANG=C.UTF-8",
		"LC_ALL=C.UTF-8",
		"XDG_CONFIG_HOME=" + filepath.Join(l.Home, ".config"),
		"XDG_RUNTIME_DIR=" + filepath.Join(l.Root, "runtime"),
		"BUNKI_E2E_CANARY=must-not-reach-niwa",
		"KOTO_SESSION_E2E_CANARY=must-not-reach-koto",
		"KOTO_SESSION_BACKEND=cloud",
	}
	// The data directory is outside every directory the fixture watches.
	argv := []string{bin, "--port", "0", "--data-dir", l.DataDir()}
	traceFile := filepath.Join(l.Root, "execve.trace")
	tracing := os.Getenv("BUNKI_E2E_STRACE") == "1"
	if tracing {
		strace, err := exec.LookPath("strace")
		if err != nil {
			t.Fatalf("BUNKI_E2E_STRACE=1 but strace isn't on PATH: %v", err)
		}
		argv = append([]string{strace, "-f", "-qq", "-v", "-s", "4096", "-e", traceCalls, "-o", traceFile}, argv...)
	}

	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = env
	ownSession(t, cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		// Signal the whole group, so strace and the core both stop.
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGINT)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-done
		}
	}
	t.Cleanup(stop)

	link := readLines(t, stdout, 1)[0]
	if !linkRe.MatchString(link) {
		t.Fatalf("bunki-core printed %q, want http://127.0.0.1:<port>/#<code>", link)
	}
	base, code, _ := strings.Cut(link, "#")
	t.Logf("bunki-core printed: %s#<code>", base)
	hostPort := strings.TrimSuffix(strings.TrimPrefix(base, "http://"), "/")
	origin := "http://" + hostPort
	_, port, err := net.SplitHostPort(hostPort)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("page", func(t *testing.T) {
		resp, body := fetch(t, "GET", base, nil)
		if resp.StatusCode != 200 || !strings.Contains(body, "<title>bunki</title>") {
			t.Fatalf("GET / = %d, body %q", resp.StatusCode, body)
		}
		checkSecurityHeaders(t, resp, false)
		var script string
		fonts := map[string]bool{}
		for _, m := range regexp.MustCompile(`(?:src|href)="(/assets/[^"]+)"`).FindAllStringSubmatch(body, -1) {
			asset, text := fetch(t, "GET", strings.TrimSuffix(base, "/")+m[1], nil)
			if asset.StatusCode != 200 {
				t.Errorf("GET %s = %d", m[1], asset.StatusCode)
			}
			if strings.HasSuffix(m[1], ".js") {
				script += text
			}
			// The stylesheet's fonts sit beside it and load only as font/woff2.
			for _, f := range regexp.MustCompile(`url\("?\./([^")]+\.woff2)"?\)`).FindAllStringSubmatch(text, -1) {
				font, _ := fetch(t, "GET", base+"assets/"+f[1], nil)
				if ct := font.Header.Get("Content-Type"); font.StatusCode != 200 || ct != "font/woff2" {
					t.Errorf("GET /assets/%s = %d with Content-Type %q, want 200 and font/woff2", f[1], font.StatusCode, ct)
				}
				checkSecurityHeaders(t, font, false)
				fonts[f[1]] = true
			}
		}
		// Four files, so a stylesheet that names its fonts another way fails
		// here instead of leaving the loop above with nothing to check.
		if len(fonts) != 4 {
			t.Errorf("the page's stylesheet names %d font files, want 4", len(fonts))
		}
		// The worker that reads the feed for every window is a file of its own,
		// under a name with its hash that the page's HTML carries. A browser
		// starts one only from a script type.
		named := regexp.MustCompile(`<meta name="bunki-feed-worker" content="(/assets/worker-[0-9A-Z]{8}\.js)">`).FindStringSubmatch(body)
		if named == nil {
			t.Fatalf("the page names no feed worker: %q", body)
		}
		worker, text := fetch(t, "GET", strings.TrimSuffix(base, "/")+named[1], nil)
		if ct := worker.Header.Get("Content-Type"); worker.StatusCode != 200 || !strings.HasPrefix(ct, "text/javascript") {
			t.Errorf("GET %s = %d with Content-Type %q, want 200 and text/javascript", named[1], worker.StatusCode, ct)
		}
		checkSecurityHeaders(t, worker, false)
		if !strings.Contains(text, "onconnect") {
			t.Errorf("GET %s isn't the worker's script", named[1])
		}
		// The served page reads the steps and has the Steps tab; what the tab
		// shows is checked by ui/test/steps.test.tsx, which renders the page,
		// since no browser runs here.
		for _, want := range []string{"/steps", "No workflow is running in this session.", "The workflow step can"} {
			if !strings.Contains(script, want) {
				t.Errorf("the served script doesn't hold %q", want)
			}
		}
	})

	var cred string
	t.Run("code exchange", func(t *testing.T) {
		status, body := do(t, "POST", base+"api/session", `{"code":"`+code+`"}`, map[string]string{"Origin": origin})
		var doc struct{ Credential string }
		if err := json.Unmarshal(body, &doc); status != 200 || err != nil || doc.Credential == "" {
			t.Fatalf("exchange = %d %s", status, body)
		}
		cred = doc.Credential
		status, _ = do(t, "POST", base+"api/session", `{"code":"`+code+`"}`, map[string]string{"Origin": origin})
		if status != 403 {
			t.Fatalf("the replayed code got %d, want 403", status)
		}
	})
	if cred == "" {
		t.FailNow()
	}
	authed := map[string]string{guard.CredentialHeader: cred}

	var taskID string
	t.Run("task list", func(t *testing.T) {
		resp, body := fetch(t, "GET", base+"api/tasks", authed)
		if resp.StatusCode != 200 {
			t.Fatalf("GET /api/tasks = %d: %s", resp.StatusCode, body)
		}
		checkSecurityHeaders(t, resp, true)
		var doc pagedata.TaskList
		if err := json.Unmarshal([]byte(body), &doc); err != nil {
			t.Fatal(err)
		}
		// The page's rail test renders the list from this document when
		// BUNKI_E2E_TASK_LIST names a file to keep it in.
		if path := os.Getenv("BUNKI_E2E_TASK_LIST"); path != "" {
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if doc.Schema != "bunki.task-list/v1" || doc.Mode != "listing" || len(doc.Tasks) != 2 {
			t.Fatalf("task list = %s", body)
		}
		byName := map[string]pagedata.TaskEntry{}
		for _, task := range doc.Tasks {
			byName[task.Name] = task
		}
		own, ok := byName[fixture.TaskName]
		if !ok {
			t.Fatalf("no task named %q in %s", fixture.TaskName, body)
		}
		// The fixture's process is idle and its transcript doesn't end
		// with a turn's end, so the first read marks it working.
		if own.Mark != pagedata.MarkWorking {
			t.Fatalf("task marked %q, want %q", own.Mark, pagedata.MarkWorking)
		}
		taskID = own.ID
		t.Logf("task name: %s, mark: %s", own.Name, own.Mark)
		// niwa says the other session no longer exists and no process of it
		// is live, so it's gone.
		gone, ok := byName[fixture.GoneTaskName]
		if !ok {
			t.Fatalf("no task named %q in %s", fixture.GoneTaskName, body)
		}
		if gone.Mark != pagedata.MarkGone {
			t.Fatalf("task %q marked %q, want %q", gone.Name, gone.Mark, pagedata.MarkGone)
		}
		t.Logf("gone session: task name: %s, mark: %s", gone.Name, gone.Mark)
	})
	if taskID == "" {
		t.FailNow()
	}

	t.Run("conversation", func(t *testing.T) {
		resp, body := fetch(t, "GET", base+"api/tasks/"+taskID+"/conversation", authed)
		if resp.StatusCode != 200 {
			t.Fatalf("conversation = %d: %s", resp.StatusCode, body)
		}
		checkSecurityHeaders(t, resp, true)
		var doc pagedata.Conversation
		if err := json.Unmarshal([]byte(body), &doc); err != nil {
			t.Fatal(err)
		}
		if doc.Schema != "bunki.conversation/v1" || doc.Status != "ok" || len(doc.Items) == 0 {
			t.Fatalf("conversation = %s", body)
		}
		first := doc.Items[0]
		if first.Kind != "prompt" || first.Request == nil || !*first.Request || first.Text != fixture.Request {
			t.Fatalf("first item = %+v, want the request %q", first, fixture.Request)
		}
		t.Logf("request text: %s", first.Text)

		resp, _ = fetch(t, "GET", base+"api/tasks/not-a-listed-task/conversation", authed)
		if resp.StatusCode != 404 {
			t.Fatalf("unknown task = %d, want 404", resp.StatusCode)
		}
	})

	// The task's workflow step: the fake koto lists one running root
	// workflow in the instance, beside rows bunki-core leaves out.
	t.Run("steps", func(t *testing.T) {
		resp, body := fetch(t, "GET", base+"api/tasks/"+taskID+"/steps", authed)
		if resp.StatusCode != 200 {
			t.Fatalf("steps = %d: %s", resp.StatusCode, body)
		}
		checkSecurityHeaders(t, resp, true)
		checkStepsSchema(t, []byte(body))
		var doc pagedata.Steps
		if err := json.Unmarshal([]byte(body), &doc); err != nil {
			t.Fatal(err)
		}
		want := pagedata.Steps{Schema: pagedata.StepsSchema, TaskID: taskID, Status: pagedata.StepsRunning,
			Runs: []pagedata.StepRun{{ID: fixture.StepRunID, State: fixture.StepRunState, LastActivity: fixture.StepLastActivity}}}
		if !reflect.DeepEqual(doc, want) {
			t.Fatalf("steps = %+v, want %+v", doc, want)
		}
		t.Logf("step: %s %s last activity %s", doc.Runs[0].ID, doc.Runs[0].State, doc.Runs[0].LastActivity)

		resp, _ = fetch(t, "GET", base+"api/tasks/not-a-listed-task/steps", authed)
		if resp.StatusCode != 404 {
			t.Fatalf("unknown task's steps = %d, want 404", resp.StatusCode)
		}
		resp, _ = fetch(t, "GET", base+"api/tasks/"+taskID+"/steps", nil)
		if resp.StatusCode != 403 {
			t.Fatalf("steps without the credential = %d, want 403", resp.StatusCode)
		}
	})

	// The open needs waiting on the person in the task's tree: the one the
	// fake koto lists, raised by the task's own anchor.
	t.Run("needs", func(t *testing.T) {
		resp, body := fetch(t, "GET", base+"api/tasks/"+taskID+"/needs", authed)
		if resp.StatusCode != 200 {
			t.Fatalf("needs = %d: %s", resp.StatusCode, body)
		}
		checkSecurityHeaders(t, resp, true)
		checkNeedsSchema(t, []byte(body))
		var doc pagedata.Needs
		if err := json.Unmarshal([]byte(body), &doc); err != nil {
			t.Fatal(err)
		}
		if got, want := fixture.WithoutContents(doc), fixture.WantNeeds(taskID); !reflect.DeepEqual(got, want) {
			t.Fatalf("needs = %+v, want %+v", got, want)
		}
		t.Logf("need: %s %q raised by %s", doc.Needs[0].Identity, doc.Needs[0].Text, doc.Needs[0].RaisedBy.Name)

		resp, _ = fetch(t, "GET", base+"api/tasks/not-a-listed-task/needs", authed)
		if resp.StatusCode != 404 {
			t.Fatalf("unknown task's needs = %d, want 404", resp.StatusCode)
		}
		resp, _ = fetch(t, "GET", base+"api/tasks/"+taskID+"/needs", nil)
		if resp.StatusCode != 403 {
			t.Fatalf("needs without the credential = %d, want 403", resp.StatusCode)
		}
	})

	// What the page offers before a start: niwa's workspaces and the ways
	// to run a task.
	t.Run("start choices", func(t *testing.T) {
		auth := map[string]string{guard.CredentialHeader: cred}
		status, body := do(t, "GET", base+"api/workspaces", "", auth)
		if status != 200 || !strings.Contains(string(body), `"state":"ready"`) {
			t.Fatalf("workspaces = %d %s", status, body)
		}
		status, body = do(t, "GET", base+"api/run-as", "", auth)
		if status != 200 || !strings.Contains(string(body), `"`+fixture.ScriptRunAs+`"`) {
			t.Fatalf("run-as = %d %s", status, body)
		}
	})

	// The scripted session the sentinel runs: a start, a message sent now,
	// one held and withdrawn, one held and delivered when the turn ends, the
	// permission requests (a card declined by Decline and send and a message
	// held behind a card among them), and a make that fails one repository
	// and a retry that clones it, so the strace check sees both shapes.
	t.Run("script", func(t *testing.T) {
		c := fixture.Client{Base: base, Origin: origin, Credential: cred}
		if err := fixture.RunScript(l, c, t.Logf); err != nil {
			t.Fatal(err)
		}
	})

	// The harness ends a hook it no longer waits on with SIGTERM: the hook
	// ends at once, exit 0, printing nothing, so the request stands in the
	// session, and bunki drops its card.
	t.Run("hook on SIGTERM", func(t *testing.T) {
		c := fixture.Client{Base: base, Origin: origin, Credential: cred}
		if err := checkHookPath(l.DataDir(), bin); err != nil {
			t.Fatal(err)
		}
		hook := exec.Command(bin, "hook")
		hook.Dir = l.DataDir()
		hook.Stdin = bytes.NewReader(fixture.HookInput(fixture.SessionID, fixture.AllowedCommand))
		var out bytes.Buffer
		hook.Stdout = &out
		if err := hook.Start(); err != nil {
			t.Fatal(err)
		}
		if _, err := c.WaitCard(taskID, ""); err != nil {
			_ = hook.Process.Kill()
			_ = hook.Wait()
			t.Fatal(err)
		}
		if err := hook.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- hook.Wait() }()
		select {
		case err := <-done:
			if err != nil || out.Len() != 0 {
				t.Fatalf("after SIGTERM the hook ended with %v, printing %q; want exit 0 and nothing", err, out.String())
			}
		case <-time.After(5 * time.Second):
			_ = hook.Process.Kill()
			t.Fatal("the hook was still running 5s after SIGTERM")
		}
		deadline := time.Now().Add(fixture.CardLimit)
		for {
			card, err := c.Card(taskID)
			if err != nil {
				t.Fatal(err)
			}
			if card == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the card %s was still shown %s after its hook ended", card.ID, fixture.CardLimit)
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Log("hook-path names the running bunki-core; a hook sent SIGTERM ended with exit 0 and no output, and its card went")
	})

	t.Run("interrupt", func(t *testing.T) {
		status, body := do(t, "POST", base+"api/tasks/"+taskID+"/messages", `{"text":"kestrel","mode":"interrupt"}`,
			map[string]string{"Origin": origin, guard.CredentialHeader: cred})
		var doc struct{ Result string }
		if err := json.Unmarshal(body, &doc); status != 200 || err != nil || doc.Result != "delivered" {
			t.Fatalf("interrupt = %d %s, want delivered", status, body)
		}
	})

	// The recorded make stream, which reports web cloned before api, and the
	// same stream with those two lines swapped: each ends with the workspace
	// finished, and the new-task box's listing has it ready, with no "Not
	// finished" mark, to be chosen.
	orders := []struct {
		name   string
		stream func() ([]byte, error)
	}{
		{"web before api", fixture.MakeStream},
		{"api before web", fixture.MakeStreamAPIFirst},
	}
	var orderFolders []string
	for i, o := range orders {
		folder := filepath.Join(l.Root, fmt.Sprintf("order-%d", i+1), fixture.MakeWorkspaceName)
		orderFolders = append(orderFolders, folder)
		t.Run("make "+o.name, func(t *testing.T) {
			stream, err := o.stream()
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(l.NiwaDir, "workspace.make.stdout.txt"), stream, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(l.NiwaDir, "workspace.make.exit.txt"), []byte("0\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(folder), 0o700); err != nil {
				t.Fatal(err)
			}
			acting := map[string]string{guard.CredentialHeader: cred, "Origin": origin}
			body, _ := json.Marshal(map[string]any{"name": fixture.MakeWorkspaceName, "folder": folder, "repos": []string{fixture.MakeLineAPI, fixture.MakeLineWeb}})
			status, data := do(t, "POST", base+"api/makes", string(body), acting)
			var res api.MakeResult
			if err := json.Unmarshal(data, &res); status != 200 || err != nil || res.Result != "started" {
				t.Fatalf("make = %d %s, want started", status, data)
			}
			c := fixture.Client{Base: base, Origin: origin, Credential: cred}
			doc, err := c.WaitMakeEnd()
			if err != nil {
				t.Fatal(err)
			}
			if doc.Last.Result != "finished" || doc.Last.ID != res.ID || doc.Last.Folder != folder || len(doc.Records) != 0 {
				t.Fatalf("the make ended %+v with records %+v, want finished at %s and no record", doc.Last, doc.Records, folder)
			}
			for _, r := range doc.Last.Repos {
				if r.State != "cloned" {
					t.Errorf("%s ended %s, want cloned", r.Name, r.State)
				}
			}

			// niwa now lists the workspace it made; the page chooses the row
			// at the make's folder, which carries no "Not finished" mark.
			if err := os.WriteFile(filepath.Join(l.NiwaDir, "workspace.stdout.txt"), []byte(fixture.WorkspaceListOf(map[string]string{
				fixture.WorkspaceName: l.Workspace, fixture.MakeWorkspaceName: folder,
			})+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			status, data = do(t, "GET", base+"api/workspaces", "", authed)
			type row struct {
				Root        string `json:"root"`
				NotFinished bool   `json:"not_finished"`
			}
			var ws struct {
				Workspaces []row `json:"workspaces"`
			}
			if err := json.Unmarshal(data, &ws); status != 200 || err != nil {
				t.Fatalf("workspaces = %d %s", status, data)
			}
			chosen := slices.IndexFunc(ws.Workspaces, func(w row) bool { return w.Root == folder })
			if chosen < 0 || ws.Workspaces[chosen].NotFinished {
				t.Fatalf("workspaces = %s, want %s listed without a Not finished mark", data, folder)
			}
			t.Logf("%s: the make finished and %s is listed to be chosen", o.name, folder)
		})
	}

	t.Run("guard", func(t *testing.T) {
		cases := []struct {
			name    string
			method  string
			path    string
			headers map[string]string
			want    int
		}{
			{"foreign host", "GET", "", map[string]string{"Host": "localhost:" + port}, 403},
			{"no credential", "GET", "api/tasks", nil, 403},
			{"foreign origin", "GET", "api/tasks", map[string]string{guard.CredentialHeader: cred, "Origin": "http://evil.example"}, 403},
			{"cross-site fetch", "GET", "api/tasks", map[string]string{guard.CredentialHeader: cred, "Sec-Fetch-Site": "cross-site"}, 403},
			{"own origin", "GET", "api/tasks", map[string]string{guard.CredentialHeader: cred, "Origin": origin}, 200},
			{"send with no origin", "POST", "api/tasks/" + taskID + "/messages", map[string]string{guard.CredentialHeader: cred}, 403},
			{"post page", "POST", "", nil, 405},
			{"delete api list", "DELETE", "api/tasks", map[string]string{guard.CredentialHeader: cred, "Origin": origin}, 405},
			{"start without origin", "POST", "api/tasks", map[string]string{guard.CredentialHeader: cred}, 403},
			{"make without origin", "POST", "api/makes", map[string]string{guard.CredentialHeader: cred}, 403},
			{"make without credential", "POST", "api/makes", map[string]string{"Origin": origin}, 403},
		}
		for _, c := range cases {
			resp, _ := fetch(t, c.method, base+c.path, c.headers)
			if resp.StatusCode != c.want {
				t.Errorf("%s: %d, want %d", c.name, resp.StatusCode, c.want)
			}
			checkSecurityHeaders(t, resp, strings.HasPrefix(c.path, "api/"))
		}
	})

	t.Run("loopback only", func(t *testing.T) {
		addrs, err := net.InterfaceAddrs()
		if err != nil {
			t.Fatal(err)
		}
		tried := 0
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok || ipnet.IP.IsLoopback() || ipnet.IP.To4() == nil {
				continue
			}
			tried++
			conn, err := net.DialTimeout("tcp", net.JoinHostPort(ipnet.IP.String(), port), 2*time.Second)
			if err == nil {
				conn.Close()
				t.Errorf("connected to %s on port %s", ipnet.IP, port)
			}
		}
		t.Logf("tried %d non-loopback addresses", tried)
	})

	t.Run("taken port", func(t *testing.T) {
		again := exec.Command(bin, "--port", port, "--data-dir", filepath.Join(l.Root, "data-2"))
		again.Env = env
		out, err := again.CombinedOutput()
		if err == nil {
			t.Fatalf("a second bunki-core on port %s started", port)
		}
		if !strings.Contains(string(out), port) {
			t.Fatalf("the error %q doesn't name port %s", out, port)
		}
	})

	stop()
	if t.Failed() {
		t.Logf("bunki-core stderr:\n%s", stderr.String())
	}
	// A press was answered above, so bunki-core has had these settings.
	for _, kv := range fixture.StoreEnv() {
		if name, value, _ := strings.Cut(kv, "="); name != "KOTO_SESSION_BACKEND" && strings.Contains(stderr.String(), value) {
			t.Errorf("bunki-core's standard error holds the value of %s", name)
		}
	}

	t.Run("niwa calls", func(t *testing.T) {
		data, err := os.ReadFile(l.CallsLog())
		if err != nil {
			t.Fatal(err)
		}
		var calls, retasks, interrupts, dispatches, makes, retries, lineages, beforeStart, cleanups int
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			var c fixture.Call
			if err := json.Unmarshal([]byte(line), &c); err != nil {
				t.Fatal(err)
			}
			calls++
			if slices.ContainsFunc([]string{fixture.ScriptNow, fixture.ScriptHeld, fixture.ScriptDecline, fixture.ScriptBehindCard}, func(text string) bool {
				return slices.Equal(c.Args, []string{"retask", "--json", "--", fixture.SessionID, text})
			}) {
				retasks++
				if !sameDir(t, c.Dir, l.Workspace) {
					t.Errorf("retask ran in %s, want %s", c.Dir, l.Workspace)
				}
			} else if slices.Equal(c.Args, []string{"retask", "--json", "--interrupt", "--", fixture.SessionID, "kestrel"}) {
				interrupts++
			} else if len(c.Args) > 0 && c.Args[0] == "dispatch" {
				dispatches++
				beforeStart = lineages
				if !sameDir(t, c.Dir, l.Workspace) {
					t.Errorf("dispatch ran in %s, want %s", c.Dir, l.Workspace)
				}
				if want, err := fixture.DispatchStdin(l); err != nil || c.Stdin != want {
					t.Errorf("dispatch read %q, want %q, the search path and the plugin", c.Stdin, want)
				}
			} else if i := slices.IndexFunc(append([]string{l.MadeFolder()}, orderFolders...), func(folder string) bool {
				return slices.Equal(c.Args, []string{"workspace", "make", "--json", "--repo", fixture.MakeLineAPI,
					"--repo", fixture.MakeLineWeb, fixture.MakeWorkspaceName, folder})
			}); i >= 0 {
				makes++
				if parent := filepath.Dir(c.Args[len(c.Args)-1]); !sameDir(t, c.Dir, parent) {
					t.Errorf("make %d ran in %s, want the folder's parent %s", i, c.Dir, parent)
				}
			} else if slices.Equal(c.Args, []string{"workspace", "retry", "--json", fixture.MakeWorkspaceName, "web"}) {
				retries++
				if !sameDir(t, c.Dir, l.MadeFolder()) {
					t.Errorf("the retry ran in %s, want the workspace's folder %s", c.Dir, l.MadeFolder())
				}
			} else if slices.Equal(c.Args, []string{"lineage", "list", "--json"}) {
				lineages++
				if !sameDir(t, c.Dir, l.Workspace) {
					t.Errorf("the lineage listing ran in %s, want the workspace's folder %s", c.Dir, l.Workspace)
				}
			} else if len(c.Args) > 0 && c.Args[0] == "cleanup" {
				cleanups++
				if err := fixture.CheckCleanupCall(l, c); err != nil {
					t.Error(err)
				}
			} else if slices.Equal(c.Args, []string{"--version"}) {
				if c.Dir != "/" {
					t.Errorf("the version probe ran in %s, want /", c.Dir)
				}
			} else if !slices.Equal(c.Args, []string{"sessions", "--json"}) && !slices.Equal(c.Args, []string{"workspace", "list", "--json"}) {
				t.Errorf("niwa called with %q", c.Args)
			}
			for _, kv := range c.Env {
				name, value, _ := strings.Cut(kv, "=")
				switch {
				case name == "PATH":
					if value != l.Path() {
						t.Errorf("niwa got PATH %q, want the search path %q", value, l.Path())
					}
				case strings.HasPrefix(name, "KOTO_SESSION_"):
					t.Errorf("niwa got %s, which only koto may get", name)
				case name == "HOME", name == "USER", name == "LOGNAME", name == "TMPDIR",
					name == "LANG", name == "CLAUDE_CONFIG_DIR",
					strings.HasPrefix(name, "LC_"), strings.HasPrefix(name, "XDG_"):
				default:
					t.Errorf("niwa got %s", name)
				}
			}
		}
		if calls < 4 || retasks != 4 || interrupts != 1 || dispatches != 1 || makes != 3 || retries != 1 {
			t.Fatalf("niwa was called %d times with %d retasks, %d interrupts, %d dispatches, %d makes and %d retries, want at least 4, 4 retasks, 3 makes and 1 of the others", calls, retasks, interrupts, dispatches, makes, retries)
		}
		if err := fixture.CheckLineages(beforeStart, lineages-beforeStart); err != nil {
			t.Fatal(err)
		}
		if cleanups != fixture.ScriptCleanups {
			t.Fatalf("niwa ran %d cleanups, want %d", cleanups, fixture.ScriptCleanups)
		}
		t.Logf("niwa listed the workspace's lineage %d times before the start and %d after, each from the workspace's folder", beforeStart, lineages-beforeStart)
		t.Logf("niwa was called %d times: the version probe, sessions --json, workspace list --json, retask four times (sent now, delivered when held, Decline and send on a card without --interrupt, and delivered from behind a card), retask --interrupt once, dispatch once, workspace make three times (the script's and one per line order), workspace retry once and cleanup twice (one session removed, one refused), each in the workspace's folder", calls)
		entries, err := os.ReadDir(l.DataDir())
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		if strings.Join(names, ",") != "held,hook-path,lock,makes,plugin" {
			t.Fatalf("the data directory holds %q, want only held, hook-path, lock, makes and plugin", names)
		}
	})

	// koto runs only to read the step and the needs. The steps subtest's
	// read and the script's are each `session list --steps --execution-dir
	// <instance>`, which the fake koto refuses as koto 0.51.0 does, and then
	// `session list --execution-dir <instance>`, both from the instance; a
	// plain listing comes only right after a steps listing of the same
	// folder. The needs subtest's read and the script's are each `decisions
	// open --person owner --at anchor-<session> --format v1`, from /, the
	// script's several times as the fake koto's answer changes. The script
	// also reads the session's wait (`wait show --harness-session <id>
	// --format v1`), its wait as a need's raiser (`wait show <name> --format
	// v1`, each after one more needs read) and its mode (`session mode get
	// <id>`), and takes and releases the session's presence lease (`session
	// mode lease ...`), each from /. It answers the open need once, which reads
	// what stands on it from / for the look and again for the press, and has koto
	// record the answer from the instance,
	// with the store settings of the instance's settings file in place of the local
	// backend. The feed it opens has bunki-core read the
	// wait and the mode by itself, once each, and the needs and the step for as
	// long as it's open. Every other call has niwa's environment and koto's local
	// backend: no KOTO_SESSION_ variable of bunki-core's own reaches it.
	t.Run("koto calls", func(t *testing.T) {
		calls, err := fixture.ReadCalls(l.KotoLog())
		if err != nil {
			t.Fatal(err)
		}
		// A content read runs in the background after the needs read that
		// first lists its need, so how many there are depends on which needs
		// went and came back meanwhile. Each is checked like any other call.
		contents := len(calls) - len(fixture.WithoutContentReads(calls))
		if contents == 0 {
			t.Error("koto's content read never ran")
		}
		needsWant := 1 + fixture.ScriptNeedsReads + fixture.ScriptWaitNeedsReads
		// The feed is the last thing that has koto run. Up to it the calls are
		// counted one by one.
		want := 4 + needsWant + fixture.ScriptWaitReads + fixture.ScriptRaiserReads + fixture.ScriptModeReads + 2 + 3
		if len(calls)-contents < want {
			t.Fatalf("koto was called %d times but for its content reads, want %d before the feed (the steps subtest's read and the script's, each refused and listed again, %d needs reads, the script's %d wait, %d raiser and %d mode reads, its one lease take and release, and its one answer with the reads of what stands on the question, one for the look and one before the press): %+v", len(calls)-contents, want, needsWant, fixture.ScriptWaitReads, fixture.ScriptRaiserReads, fixture.ScriptModeReads, calls)
		}
		stepsArgs := []string{"session", "list", "--steps", "--execution-dir", l.Instance}
		plainArgs := []string{"session", "list", "--execution-dir", l.Instance}
		needsArgs := fixture.NeedsArgs()
		answerArgs := fixture.AnswerArgs(fixture.NeedIdentity, fixture.ScriptAnswer)
		fromRoot := map[string][]string{
			"needs":   needsArgs,
			"wait":    fixture.WaitArgs(fixture.SessionID),
			"raiser":  fixture.RaiserWaitArgs("anchor-" + fixture.SessionID),
			"mode":    fixture.ModeArgs(fixture.SessionID),
			"lease":   fixture.LeaseArgs(l.Workspace),
			"release": fixture.ReleaseArgs(l.Workspace),

			"history":                    fixture.HistoryArgs(fixture.NeedIdentity),
			"content":                    fixture.ContentArgs(fixture.NeedIdentity),
			"content of the wait's need": fixture.ContentArgs(fixture.ScriptNeedIdentity),
		}
		rootReads, feedReads := map[string]int{}, map[string]int{}
		var before *fixture.Call // the last call but for the content reads, and but for the feed's from /
		n := 0                   // the calls but for the content reads
		for i, c := range calls {
			reads := rootReads
			feed := n >= want
			if feed {
				reads = feedReads
			}
			root := ""
			for kind, args := range fromRoot {
				if slices.Equal(c.Args, args) {
					root = kind
				}
			}
			switch {
			case root != "":
				if c.Dir != "/" {
					t.Errorf("koto's %s run ran in %s, want /", root, c.Dir)
				}
				reads[root]++
			case slices.Equal(c.Args, answerArgs):
				reads["answer"]++
			case slices.Equal(c.Args, stepsArgs):
				reads["steps"]++
			case slices.Equal(c.Args, plainArgs):
				if before == nil || !slices.Equal(before.Args, stepsArgs) || before.Dir != c.Dir {
					t.Errorf("koto call %d is the plain listing without a steps listing of %s right before it", i, c.Dir)
				}
			default:
				t.Errorf("koto called with %q, want a steps listing, a plain listing, a needs, content, wait or mode read, or the lease's take or release", c.Args)
			}
			if root == "" && !sameDir(t, c.Dir, l.Instance) {
				t.Errorf("koto ran in %s, want the instance %s", c.Dir, l.Instance)
			}
			if !strings.HasPrefix(root, "content") {
				n++
				// For the feed koto runs at once for reads of other kinds, which may
				// come between the two listings.
				if !feed || root == "" {
					before = &calls[i]
				}
			}
			local := false
			if slices.Equal(c.Args, answerArgs) {
				var store []string
				c.Env = slices.DeleteFunc(slices.Clone(c.Env), func(kv string) bool {
					ours := strings.HasPrefix(kv, "KOTO_SESSION_")
					if ours {
						store = append(store, kv)
					}
					return ours
				})
				slices.Sort(store)
				if want := fixture.StoreEnv(); !slices.Equal(store, want) {
					t.Errorf("koto's answer got the store settings %q, want the instance's %q", store, want)
				}
				local = true
			}
			for _, kv := range c.Env {
				name, value, _ := strings.Cut(kv, "=")
				switch {
				case name == "PATH":
					if value != l.Path() {
						t.Errorf("koto got PATH %q, want the search path %q", value, l.Path())
					}
				case name == "KOTO_SESSION_BACKEND":
					if value != "local" {
						t.Errorf("koto got KOTO_SESSION_BACKEND %q, want local", value)
					}
					local = true
				case name == "BUNKI_E2E_CANARY", name == "KOTO_SESSION_E2E_CANARY":
					t.Errorf("koto got %s, which neither program may get", name)
				case name == "HOME", name == "USER", name == "LOGNAME", name == "TMPDIR",
					name == "LANG", name == "CLAUDE_CONFIG_DIR",
					strings.HasPrefix(name, "LC_"), strings.HasPrefix(name, "XDG_"):
				default:
					t.Errorf("koto got %s", name)
				}
			}
			if !local {
				t.Error("koto didn't get KOTO_SESSION_BACKEND")
			}
		}
		for kind, want := range map[string]int{"steps": 2, "needs": needsWant, "wait": fixture.ScriptWaitReads, "raiser": fixture.ScriptRaiserReads, "mode": fixture.ScriptModeReads, "lease": 1, "release": 1, "history": 2, "answer": 1} {
			if rootReads[kind] != want {
				t.Errorf("koto's %s run ran %d times, want %d", kind, rootReads[kind], want)
			}
		}
		for kind, want := range map[string]int{"wait": fixture.ScriptFeedReads, "raiser": 0, "mode": fixture.ScriptFeedReads, "lease": 0, "release": 0, "history": 0, "answer": 0} {
			if feedReads[kind] != want {
				t.Errorf("for the feed, koto's %s run ran %d times, want %d", kind, feedReads[kind], want)
			}
		}
		for _, kind := range []string{"needs", "steps"} {
			if n := feedReads[kind]; n < 1 || n > fixture.ScriptFeedCycles {
				t.Errorf("for the feed, koto's %s run ran %d times, want 1 to %d", kind, n, fixture.ScriptFeedCycles)
			}
		}
		t.Logf("koto was called %d times: `session list --steps --execution-dir <instance>` then `session list --execution-dir <instance>` from the instance, and `decisions open ... --format v1`, `decisions content read -- <identity>`, `decisions history -- <identity>`, `wait show --harness-session <id> --format v1`, `wait show <name> --format v1`, `session mode get <id>` and `session mode lease ...` from /, and `decisions answer ...` from the instance", len(calls))
	})

	t.Run("programs started", func(t *testing.T) {
		if !tracing {
			t.Skip("set BUNKI_E2E_STRACE=1 on Linux to record the programs the core starts")
		}
		data, err := os.ReadFile(traceFile)
		if err != nil {
			t.Fatal(err)
		}
		niwa := filepath.Join(l.NiwaDir, "niwa")
		koto := filepath.Join(l.KotoDir, "koto")
		problems, shapes := traceProblems(string(data), traceRule{bin: bin, niwa: niwa, koto: koto, hookSock: filepath.Join(l.DataDir(), "hook.sock"), port: "0"})
		for _, p := range problems {
			t.Error(p)
		}
		// The run exercises every shape but those not yet called, so each
		// of them is seen under strace, and none of those is.
		for _, p := range shapesSeenProblems(shapes) {
			t.Error(p)
		}
		t.Logf("programs started: bunki-core, the fake niwa and the fake koto; shapes run: %q; the core connected nowhere and bound and listened only on the hook socket and 127.0.0.1", shapes)
	})
}

// TestEndToEndWait runs a built bunki-core, named by BUNKI_CORE_BIN, against
// the fixture with the fake koto answering an armed checks wait, and reads
// the fixture session's wait: not_stopped without koto while its turn runs,
// then, once the turn ends, ok with koto's wait, from one `wait show
// --harness-session <id> --format v1` run from / on the local backend,
// whatever the core's own environment holds. It then reads a need's raiser
// the tree's needs answer named, by name, from one `wait show <name>
// --format v1` run from /. With BUNKI_E2E_STRACE=1 it also checks under
// strace that the reads are the sentinel's two wait shapes and that the
// core started nothing else it may not.
func TestEndToEndWait(t *testing.T) {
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
	if err := fixture.SetWait(l.KotoDir, fixture.NeedsReply{Stdout: fixture.WaitChecks}); err != nil {
		t.Fatal(err)
	}
	argv := []string{bin, "--port", "0", "--data-dir", l.DataDir()}
	traceFile := filepath.Join(l.Root, "execve.trace")
	tracing := os.Getenv("BUNKI_E2E_STRACE") == "1"
	if tracing {
		strace, err := exec.LookPath("strace")
		if err != nil {
			t.Fatalf("BUNKI_E2E_STRACE=1 but strace isn't on PATH: %v", err)
		}
		argv = append([]string{strace, "-f", "-qq", "-s", "4096", "-e", traceCalls, "-o", traceFile}, argv...)
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = []string{
		"HOME=" + l.Home,
		"CLAUDE_CONFIG_DIR=" + l.ClaudeHome,
		"PATH=" + l.Path(),
		"LANG=C.UTF-8",
		"XDG_CONFIG_HOME=" + filepath.Join(l.Home, ".config"),
		"XDG_RUNTIME_DIR=" + filepath.Join(l.Root, "runtime"),
		"KOTO_SESSION_E2E_CANARY=must-not-reach-koto",
		"KOTO_SESSION_BACKEND=cloud",
	}
	ownSession(t, cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGINT)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-done
		}
	}
	t.Cleanup(stop)

	link := readLines(t, stdout, 1)[0]
	if !linkRe.MatchString(link) {
		t.Fatalf("bunki-core printed %q, want http://127.0.0.1:<port>/#<code>", link)
	}
	base, code, _ := strings.Cut(link, "#")
	origin := "http://" + strings.TrimSuffix(strings.TrimPrefix(base, "http://"), "/")
	status, body := do(t, "POST", base+"api/session", `{"code":"`+code+`"}`, map[string]string{"Origin": origin})
	var exchanged struct{ Credential string }
	if err := json.Unmarshal(body, &exchanged); status != 200 || err != nil || exchanged.Credential == "" {
		t.Fatalf("exchange = %d %s", status, body)
	}
	authed := map[string]string{guard.CredentialHeader: exchanged.Credential}
	resp, listBody := fetch(t, "GET", base+"api/tasks", authed)
	var list pagedata.TaskList
	if err := json.Unmarshal([]byte(listBody), &list); resp.StatusCode != 200 || err != nil {
		t.Fatalf("GET /api/tasks = %d: %s", resp.StatusCode, listBody)
	}
	taskID := ""
	for _, e := range list.Tasks {
		if e.Name == fixture.TaskName {
			taskID = e.ID
		}
	}
	if taskID == "" {
		t.Fatalf("no task named %q in %s", fixture.TaskName, listBody)
	}
	kotoLines := func() int {
		calls, err := fixture.ReadCalls(l.KotoLog())
		if err != nil {
			t.Fatal(err)
		}
		return len(fixture.WithoutContentReads(calls))
	}

	// While the turn runs, the session isn't stopped: koto isn't asked, and
	// neither is it for a session that isn't listed or a request with no
	// credential.
	resp, waitBody := fetch(t, "GET", base+"api/tasks/"+taskID+"/wait", authed)
	if resp.StatusCode != 200 || waitBody != `{"status":"not_stopped"}`+"\n" {
		t.Fatalf("the working session's wait = %d %q, want not_stopped", resp.StatusCode, waitBody)
	}
	checkSecurityHeaders(t, resp, true)
	checkWaitSchema(t, []byte(waitBody))
	if resp, _ := fetch(t, "GET", base+"api/tasks/not-a-listed-task/wait", authed); resp.StatusCode != 404 {
		t.Fatalf("an unlisted session's wait = %d, want 404", resp.StatusCode)
	}
	if resp, _ := fetch(t, "GET", base+"api/tasks/"+taskID+"/wait", nil); resp.StatusCode != 403 {
		t.Fatalf("a wait read with no credential = %d, want 403", resp.StatusCode)
	}
	if n := kotoLines(); n != 0 {
		t.Fatalf("koto ran %d times before the turn ended, want none", n)
	}

	if err := fixture.EndTurn(l); err != nil {
		t.Fatal(err)
	}
	resp, waitBody = fetch(t, "GET", base+"api/tasks/"+taskID+"/wait", authed)
	if resp.StatusCode != 200 {
		t.Fatalf("wait = %d: %s", resp.StatusCode, waitBody)
	}
	checkWaitSchema(t, []byte(waitBody))
	var doc struct {
		Status  string `json:"status"`
		Armed   bool   `json:"armed"`
		Reason  string `json:"reason"`
		Session string `json:"session"`
		Wait    struct {
			Items []json.RawMessage `json:"items"`
		} `json:"wait"`
	}
	if err := json.Unmarshal([]byte(waitBody), &doc); err != nil {
		t.Fatal(err)
	}
	const checks = `{"kind":"checks","met":"unknown","checks":["build","lint"]}`
	if doc.Status != pagedata.WaitOK || !doc.Armed || doc.Reason != "koto" || doc.Session != "anchor-"+fixture.SessionID ||
		len(doc.Wait.Items) != 1 || string(doc.Wait.Items[0]) != checks {
		t.Fatalf("wait = %s, want ok, armed for koto, session anchor-%s and the checks item %s", waitBody, fixture.SessionID, checks)
	}
	t.Logf("wait: %s", waitBody)

	calls, err := fixture.ReadCalls(l.KotoLog())
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || !slices.Equal(calls[0].Args, fixture.WaitArgs(fixture.SessionID)) || calls[0].Dir != "/" {
		t.Fatalf("koto calls = %+v, want one %q from /", calls, fixture.WaitArgs(fixture.SessionID))
	}
	var sessionVars []string
	for _, kv := range calls[0].Env {
		if strings.HasPrefix(kv, "KOTO_SESSION_") {
			sessionVars = append(sessionVars, kv)
		}
	}
	if !slices.Equal(sessionVars, []string{"KOTO_SESSION_BACKEND=local"}) {
		t.Fatalf("koto got the session variables %q, want KOTO_SESSION_BACKEND=local alone", sessionVars)
	}

	// A need's raiser, named by the tree's needs answer, is read by its koto
	// name: one `wait show <name> --format v1` run from /, answered from the
	// raiser's own wait-at/<name> folder.
	const raiser = "anchor-e2e-raiser"
	if err := fixture.SetNeedsAt(l.KotoDir, "anchor-"+fixture.SessionID, fixture.NeedsReply{Stdout: fixture.NeedsRaisedBy("anchor-"+fixture.SessionID, raiser)}); err != nil {
		t.Fatal(err)
	}
	raiserWait := strings.Replace(fixture.WaitChecks, `"session":"anchor-`+fixture.SessionID+`"`, `"session":"`+raiser+`"`, 1)
	if err := fixture.SetRaiserWaitAt(l.KotoDir, raiser, fixture.NeedsReply{Stdout: raiserWait}); err != nil {
		t.Fatal(err)
	}
	if resp, body := fetch(t, "GET", base+"api/tasks/"+taskID+"/needs", authed); resp.StatusCode != 200 || !strings.Contains(body, `"status":"ok"`) {
		t.Fatalf("needs = %d %s, want ok", resp.StatusCode, body)
	}
	resp, waitBody = fetch(t, "GET", base+"api/tasks/"+taskID+"/raisers/"+raiser+"/wait", authed)
	if resp.StatusCode != 200 || !strings.Contains(waitBody, `"session":"`+raiser+`"`) {
		t.Fatalf("the raiser's wait = %d %s, want ok with its own answer", resp.StatusCode, waitBody)
	}
	checkWaitSchema(t, []byte(waitBody))
	calls, err = fixture.ReadCalls(l.KotoLog())
	if err != nil {
		t.Fatal(err)
	}
	calls = fixture.WithoutContentReads(calls)
	if len(calls) != 3 || !slices.Equal(calls[2].Args, fixture.RaiserWaitArgs(raiser)) || calls[2].Dir != "/" {
		t.Fatalf("koto calls = %+v, want the harness read, the needs read and one %q from /", calls, fixture.RaiserWaitArgs(raiser))
	}

	stop()
	if !tracing {
		t.Log("set BUNKI_E2E_STRACE=1 on Linux to check the wait reads' shapes under strace")
		return
	}
	data, err := os.ReadFile(traceFile)
	if err != nil {
		t.Fatal(err)
	}
	niwa := filepath.Join(l.NiwaDir, "niwa")
	koto := filepath.Join(l.KotoDir, "koto")
	problems, shapes := traceProblems(string(data), traceRule{bin: bin, niwa: niwa, koto: koto, hookSock: filepath.Join(l.DataDir(), "hook.sock"), port: "0"})
	for _, p := range problems {
		t.Error(p)
	}
	for _, want := range []string{waitShape, nameWaitShape} {
		if !slices.Contains(shapes, want) {
			t.Errorf("shapes run %q, want the wait read %q among them", shapes, want)
		}
	}
	t.Logf("shapes run under strace: %q", shapes)
}

// TestEndToEndMode runs a built bunki-core, named by BUNKI_CORE_BIN, against
// the fixture with the fake koto answering that the session isn't
// interactive, and reads the fixture session's mode: not_asked without koto
// while its turn runs, then, once the turn ends, not_interactive from one
// `session mode get <id>` run from / on the local backend, whatever the
// core's own environment holds. With BUNKI_E2E_STRACE=1 it also checks
// under strace that the read is the sentinel's mode shape and that the core
// started nothing else it may not.
func TestEndToEndMode(t *testing.T) {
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
	if err := fixture.SetModeNotInteractive(l.KotoDir); err != nil {
		t.Fatal(err)
	}
	argv := []string{bin, "--port", "0", "--data-dir", l.DataDir()}
	traceFile := filepath.Join(l.Root, "execve.trace")
	tracing := os.Getenv("BUNKI_E2E_STRACE") == "1"
	if tracing {
		strace, err := exec.LookPath("strace")
		if err != nil {
			t.Fatalf("BUNKI_E2E_STRACE=1 but strace isn't on PATH: %v", err)
		}
		argv = append([]string{strace, "-f", "-qq", "-s", "4096", "-e", traceCalls, "-o", traceFile}, argv...)
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = []string{
		"HOME=" + l.Home,
		"CLAUDE_CONFIG_DIR=" + l.ClaudeHome,
		"PATH=" + l.Path(),
		"LANG=C.UTF-8",
		"XDG_CONFIG_HOME=" + filepath.Join(l.Home, ".config"),
		"XDG_RUNTIME_DIR=" + filepath.Join(l.Root, "runtime"),
		"KOTO_SESSION_E2E_CANARY=must-not-reach-koto",
		"KOTO_SESSION_BACKEND=cloud",
	}
	ownSession(t, cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGINT)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-done
		}
	}
	t.Cleanup(stop)

	link := readLines(t, stdout, 1)[0]
	if !linkRe.MatchString(link) {
		t.Fatalf("bunki-core printed %q, want http://127.0.0.1:<port>/#<code>", link)
	}
	base, code, _ := strings.Cut(link, "#")
	origin := "http://" + strings.TrimSuffix(strings.TrimPrefix(base, "http://"), "/")
	status, body := do(t, "POST", base+"api/session", `{"code":"`+code+`"}`, map[string]string{"Origin": origin})
	var exchanged struct{ Credential string }
	if err := json.Unmarshal(body, &exchanged); status != 200 || err != nil || exchanged.Credential == "" {
		t.Fatalf("exchange = %d %s", status, body)
	}
	authed := map[string]string{guard.CredentialHeader: exchanged.Credential}
	resp, listBody := fetch(t, "GET", base+"api/tasks", authed)
	var list pagedata.TaskList
	if err := json.Unmarshal([]byte(listBody), &list); resp.StatusCode != 200 || err != nil {
		t.Fatalf("GET /api/tasks = %d: %s", resp.StatusCode, listBody)
	}
	taskID := ""
	for _, e := range list.Tasks {
		if e.Name == fixture.TaskName {
			taskID = e.ID
		}
	}
	if taskID == "" {
		t.Fatalf("no task named %q in %s", fixture.TaskName, listBody)
	}

	resp, modeBody := fetch(t, "GET", base+"api/tasks/"+taskID+"/mode", authed)
	if resp.StatusCode != 200 || modeBody != `{"status":"not_asked"}`+"\n" {
		t.Fatalf("the working session's mode = %d %q, want not_asked", resp.StatusCode, modeBody)
	}
	checkSecurityHeaders(t, resp, true)
	checkModeSchema(t, []byte(modeBody))
	if calls, err := fixture.ReadCalls(l.KotoLog()); err != nil || len(calls) != 0 {
		t.Fatalf("koto ran %d times (%v) before the turn ended, want none", len(calls), err)
	}

	if err := fixture.EndTurn(l); err != nil {
		t.Fatal(err)
	}
	resp, modeBody = fetch(t, "GET", base+"api/tasks/"+taskID+"/mode", authed)
	if resp.StatusCode != 200 || modeBody != `{"status":"not_interactive"}`+"\n" {
		t.Fatalf("mode = %d %q, want not_interactive", resp.StatusCode, modeBody)
	}
	checkModeSchema(t, []byte(modeBody))
	calls, err := fixture.ReadCalls(l.KotoLog())
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || !slices.Equal(calls[0].Args, fixture.ModeArgs(fixture.SessionID)) || calls[0].Dir != "/" {
		t.Fatalf("koto calls = %+v, want one %q from /", calls, fixture.ModeArgs(fixture.SessionID))
	}
	var sessionVars []string
	for _, kv := range calls[0].Env {
		if strings.HasPrefix(kv, "KOTO_SESSION_") {
			sessionVars = append(sessionVars, kv)
		}
	}
	if !slices.Equal(sessionVars, []string{"KOTO_SESSION_BACKEND=local"}) {
		t.Fatalf("koto got the session variables %q, want KOTO_SESSION_BACKEND=local alone", sessionVars)
	}

	stop()
	if !tracing {
		t.Log("set BUNKI_E2E_STRACE=1 on Linux to check the mode read's shape under strace")
		return
	}
	data, err := os.ReadFile(traceFile)
	if err != nil {
		t.Fatal(err)
	}
	niwa := filepath.Join(l.NiwaDir, "niwa")
	koto := filepath.Join(l.KotoDir, "koto")
	problems, shapes := traceProblems(string(data), traceRule{bin: bin, niwa: niwa, koto: koto, hookSock: filepath.Join(l.DataDir(), "hook.sock"), port: "0"})
	for _, p := range problems {
		t.Error(p)
	}
	if !slices.Contains(shapes, modeShape) {
		t.Errorf("shapes run %q, want the mode read %q among them", shapes, modeShape)
	}
	t.Logf("shapes run under strace: %q", shapes)
}

// TestEndToEndPresenceLease runs a built bunki-core, named by
// BUNKI_CORE_BIN, against the fixture, with the harness's session id, an
// anchor and a koto session id in its own environment. A presence word
// that names no task, or a workspace or task bunki-core doesn't list, is
// refused and runs no koto. Saying present with the fixture's task open
// takes the session's lease under the workspace's holder, from /, with
// none of those variables reaching koto, and bunki-core answers held;
// saying left releases it within 5 seconds and answers none.
func TestEndToEndPresenceLease(t *testing.T) {
	bin := os.Getenv("BUNKI_CORE_BIN")
	if bin == "" {
		t.Skip("set BUNKI_CORE_BIN to a built bunki-core to run the end-to-end test")
	}
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "--port", "0", "--data-dir", l.DataDir())
	cmd.Env = []string{
		"HOME=" + l.Home,
		"CLAUDE_CONFIG_DIR=" + l.ClaudeHome,
		"PATH=" + l.Path(),
		"CLAUDE_CODE_SESSION_ID=11111111-2222-4333-8444-555555555555",
		"KOTO_ANCHOR=anchor-11111111-2222-4333-8444-555555555555",
		"KOTO_SESSION_ID=some-other-session",
	}
	ownSession(t, cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGINT)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-done
		}
	})
	c, err := fixture.Connect(readLines(t, stdout, 1)[0])
	if err != nil {
		t.Fatal(err)
	}
	id, err := c.TaskID()
	if err != nil {
		t.Fatal(err)
	}
	headers := map[string]string{"Origin": c.Origin, "X-Bunki-Credential": c.Credential}
	leaseRuns := func() []fixture.Call {
		calls, err := fixture.ReadCalls(l.KotoLog())
		if err != nil {
			t.Fatal(err)
		}
		var out []fixture.Call
		for _, call := range calls {
			if len(call.Args) > 1 && call.Args[0] == "session" && call.Args[1] == "mode" {
				out = append(out, call)
			}
		}
		return out
	}

	for name, want := range map[string]struct {
		body   string
		status int
	}{
		"present with no task":      {`{"workspace":` + strconv.Quote(l.Workspace) + `,"task":null,"state":"present"}`, 400},
		"an unknown workspace":      {`{"workspace":"/nowhere","task":` + strconv.Quote(id) + `,"state":"present"}`, 404},
		"a task bunki doesn't list": {`{"workspace":` + strconv.Quote(l.Workspace) + `,"task":"no-such-task","state":"present"}`, 404},
	} {
		status, body := do(t, "POST", c.Base+"api/presence", want.body, headers)
		if status != want.status {
			t.Errorf("%s: answered %d %s, want %d", name, status, body, want.status)
		}
	}
	// Give a wrongly recorded word a tick to run koto before checking it
	// didn't.
	time.Sleep(1500 * time.Millisecond)
	if runs := leaseRuns(); len(runs) != 0 {
		t.Fatalf("refused presence words ran koto: %+v", runs)
	}

	said := time.Now()
	var answer string
	for {
		answer, err = c.Presence(l.Workspace, id, "present")
		if err != nil {
			t.Fatal(err)
		}
		if answer == "held" || time.Since(said) > fixture.LeaseLimit {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Logf("present answered {\"lease\":%q} after %s", answer, time.Since(said).Round(100*time.Millisecond))
	if answer != "held" {
		t.Fatalf("present answered the lease %q within %s, want held; stderr: %s", answer, fixture.LeaseLimit, stderr.String())
	}
	runs := leaseRuns()
	if len(runs) != 1 {
		t.Fatalf("koto ran %d session mode commands by the time the lease held, want 1: %+v", len(runs), runs)
	}
	take := runs[0]
	if want := fixture.LeaseArgs(l.Workspace); !slices.Equal(take.Args, want) {
		t.Errorf("the lease ran %q, want %q", take.Args, want)
	}
	holder := sha256.Sum256([]byte(filepath.Clean(l.Workspace)))
	if want := "bunki:" + hex.EncodeToString(holder[:8]); len(take.Args) < 6 || take.Args[5] != want {
		t.Errorf("the lease's holder is %q, want %q, from the workspace root %s", take.Args, want, l.Workspace)
	}
	if take.Dir != "/" {
		t.Errorf("the lease ran from %s, want /", take.Dir)
	}
	for _, kv := range take.Env {
		name, value, _ := strings.Cut(kv, "=")
		switch {
		case name == "KOTO_SESSION_BACKEND" && value == "local":
		case name == "CLAUDE_CODE_SESSION_ID", name == "KOTO_ANCHOR", strings.HasPrefix(name, "KOTO_"):
			t.Errorf("the lease ran with %s in its environment", kv)
		}
	}

	answer, err = c.Presence(l.Workspace, id, "left")
	if err != nil || answer != "none" {
		t.Fatalf("left answered the lease %q (%v), want none", answer, err)
	}
	left := time.Now()
	release := fixture.ReleaseArgs(l.Workspace)
	for {
		runs = leaseRuns()
		if len(runs) == 2 && slices.Equal(runs[1].Args, release) {
			break
		}
		if time.Since(left) > fixture.LeaseLimit {
			t.Fatalf("koto ran %+v within %s of saying left, want the take then %q", runs, fixture.LeaseLimit, release)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if runs[1].Dir != "/" {
		t.Errorf("the release ran from %s, want /", runs[1].Dir)
	}
	t.Logf("left answered {\"lease\":\"none\"}; koto ran %q from / %s later", release, time.Since(left).Round(100*time.Millisecond))

	// Present again until the lease is held, then interrupt bunki-core: it
	// releases the lease on its way out and still exits within its quit
	// limit.
	said = time.Now()
	for {
		answer, err = c.Presence(l.Workspace, id, "present")
		if err != nil {
			t.Fatal(err)
		}
		if answer == "held" || time.Since(said) > fixture.LeaseLimit {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if answer != "held" {
		t.Fatalf("present again answered the lease %q within %s, want held; stderr: %s", answer, fixture.LeaseLimit, stderr.String())
	}
	if runs = leaseRuns(); len(runs) != 3 || !slices.Equal(runs[2].Args, fixture.LeaseArgs(l.Workspace)) {
		t.Fatalf("koto ran %+v by the time the second lease held, want the take, the release and a second take", runs)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	interrupted := time.Now()
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-exited:
		if err != nil {
			t.Fatalf("bunki-core exited with %v after the interrupt: %s", err, stderr.String())
		}
	case <-time.After(api.ShutdownLimit):
		t.Fatalf("bunki-core still running %s after the interrupt with a lease held: %s", api.ShutdownLimit, stderr.String())
	}
	took := time.Since(interrupted)
	runs = leaseRuns()
	if len(runs) != 4 || !slices.Equal(runs[3].Args, release) {
		t.Fatalf("koto ran %+v by the time bunki-core exited, want the held lease's release %q last", runs, release)
	}
	if runs[3].Dir != "/" {
		t.Errorf("the shutdown release ran from %s, want /", runs[3].Dir)
	}
	for _, kv := range runs[3].Env {
		name, _, _ := strings.Cut(kv, "=")
		if name == "CLAUDE_CODE_SESSION_ID" || (strings.HasPrefix(name, "KOTO_") && kv != "KOTO_SESSION_BACKEND=local") {
			t.Errorf("the shutdown release ran with %s in its environment", kv)
		}
	}
	t.Logf("interrupted with the lease held: koto ran %q from / and bunki-core exited %s later", release, took.Round(time.Millisecond))
}

// TestEndToEndExitWithStdin runs a built bunki-core, named by
// BUNKI_CORE_BIN, with --exit-with-stdin and a fake niwa that hangs. Closing
// the core's standard input while niwa is running has to end both within 5
// seconds, the core with status 0.
func TestEndToEndExitWithStdin(t *testing.T) {
	bin := os.Getenv("BUNKI_CORE_BIN")
	if bin == "" {
		t.Skip("set BUNKI_CORE_BIN to a built bunki-core to run the end-to-end test")
	}
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(bin, "--port", "0", "--data-dir", filepath.Join(l.Root, "data"), "--exit-with-stdin")
	cmd.Env = []string{"HOME=" + l.Home, "CLAUDE_CONFIG_DIR=" + l.ClaudeHome, "PATH=" + l.NiwaDir}
	ownSession(t, cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		select {
		case <-exited:
		case <-time.After(5 * time.Second):
		}
	})
	link := readLines(t, stdout, 1)[0]
	base, code, _ := strings.Cut(link, "#")
	origin := strings.TrimSuffix(base, "/")
	status, body := do(t, "POST", base+"api/session", `{"code":"`+code+`"}`, map[string]string{"Origin": origin})
	var session struct{ Credential string }
	if err := json.Unmarshal(body, &session); status != 200 || err != nil || session.Credential == "" {
		t.Fatalf("exchange = %d %s", status, body)
	}

	// niwa hangs from here on, past the version probe and the reads the core
	// ran at start. Only a run logged after this point counts.
	waitStartReads(t, l)
	logged := func() []string {
		data, err := os.ReadFile(l.CallsLog())
		if err != nil {
			return nil
		}
		return strings.Split(strings.TrimSpace(string(data)), "\n")
	}
	before := len(logged())
	if err := l.Hang(60); err != nil {
		t.Fatal(err)
	}

	// The task list waits on the hanging niwa.
	go func() {
		req, err := http.NewRequest("GET", base+"api/tasks", nil)
		if err != nil {
			return
		}
		req.Header.Set(guard.CredentialHeader, session.Credential)
		client := &http.Client{Timeout: 30 * time.Second}
		if resp, err := client.Do(req); err == nil {
			_ = resp.Body.Close()
		}
	}()
	niwaPid := 0
	for deadline := time.Now().Add(10 * time.Second); niwaPid == 0 && time.Now().Before(deadline); {
		if lines := logged(); len(lines) > before {
			for _, line := range lines[before:] {
				var c fixture.Call
				if json.Unmarshal([]byte(line), &c) == nil && c.Pid > 0 {
					niwaPid = c.Pid
				}
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if niwaPid == 0 {
		t.Fatal("the fake niwa never started")
	}
	if err := syscall.Kill(niwaPid, 0); err != nil {
		t.Fatalf("the fake niwa (pid %d) isn't running before stdin closes: %v", niwaPid, err)
	}

	go func() { exited <- cmd.Wait() }()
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
	for {
		if err := syscall.Kill(niwaPid, 0); errors.Is(err, syscall.ESRCH) {
			break
		}
		if time.Since(closed) > api.ShutdownLimit {
			t.Fatalf("the fake niwa (pid %d) still running %v after stdin closed", niwaPid, api.ShutdownLimit)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Logf("bunki-core and the fake niwa it was running ended %s after stdin closed", time.Since(closed).Round(time.Millisecond))
}

// stopTimeout is the desktop app's STOP_TIMEOUT_MS in
// desktop/src/main/core.ts: how long it waits for bunki-core to exit before
// killing it.
const stopTimeout = 3500 * time.Millisecond

// TestQuitLimitsNest checks the quit path's limits fit inside each other:
// the runs' grace and kill wait inside bunki-core's shutdown limit, and that
// inside the app's wait before it kills bunki-core.
func TestQuitLimitsNest(t *testing.T) {
	if api.RunGrace+niwarun.KillWait >= api.ShutdownLimit {
		t.Errorf("RunGrace %v plus KillWait %v isn't below api.ShutdownLimit %v", api.RunGrace, niwarun.KillWait, api.ShutdownLimit)
	}
	if presence.ShutdownBound+niwarun.KillWait >= api.ShutdownLimit {
		t.Errorf("presence.ShutdownBound %v plus KillWait %v isn't below api.ShutdownLimit %v", presence.ShutdownBound, niwarun.KillWait, api.ShutdownLimit)
	}
	if api.ShutdownLimit >= stopTimeout {
		t.Errorf("api.ShutdownLimit %v isn't below the app's stop limit %v", api.ShutdownLimit, stopTimeout)
	}
}

// TestStopTimeoutMatchesDesktop keeps stopTimeout the same as the desktop
// app's STOP_TIMEOUT_MS, which it copies.
func TestStopTimeoutMatchesDesktop(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "desktop", "src", "main", "core.ts"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`export const STOP_TIMEOUT_MS = (\d+);`).FindSubmatch(src)
	if m == nil {
		t.Fatal("no STOP_TIMEOUT_MS in desktop/src/main/core.ts")
	}
	ms, err := strconv.Atoi(string(m[1]))
	if err != nil {
		t.Fatal(err)
	}
	if got := time.Duration(ms) * time.Millisecond; got != stopTimeout {
		t.Errorf("STOP_TIMEOUT_MS is %v, stopTimeout %v; change them together", got, stopTimeout)
	}
}

// checkHookPath checks that hook-path in dataDir names bin, the running
// bunki-core, by an absolute path. Both are resolved first: on macOS
// os.Executable, which hook-path comes from, keeps the symlinks in the path
// the program was started by, and on Linux it doesn't.
func checkHookPath(dataDir, bin string) error {
	pointer, err := os.ReadFile(filepath.Join(dataDir, "hook-path"))
	if err != nil {
		return err
	}
	want, err := filepath.EvalSymlinks(bin)
	if err != nil {
		return err
	}
	if want, err = filepath.Abs(want); err != nil {
		return err
	}
	if !filepath.IsAbs(string(pointer)) {
		return fmt.Errorf("hook-path names %q, want the absolute path of the running bunki-core %q", pointer, want)
	}
	got, err := filepath.EvalSymlinks(string(pointer))
	if err != nil {
		return fmt.Errorf("hook-path names %q, want the running bunki-core %q: %w", pointer, want, err)
	}
	if got != want {
		return fmt.Errorf("hook-path names %q, want the running bunki-core %q", pointer, want)
	}
	return nil
}

// startCore starts bin on l with --exit-with-stdin in a process group of its
// own, which the test's cleanup kills, and returns its stdin, a client
// holding its credential, the command and its standard error.
func startCore(t *testing.T, bin string, l fixture.Layout) (io.WriteCloser, fixture.Client, *exec.Cmd, *bytes.Buffer) {
	t.Helper()
	cmd := exec.Command(bin, "--port", "0", "--data-dir", filepath.Join(l.Root, "data"), "--exit-with-stdin")
	cmd.Env = []string{"HOME=" + l.Home, "CLAUDE_CONFIG_DIR=" + l.ClaudeHome, "PATH=" + l.NiwaDir}
	ownSession(t, cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
	c, err := fixture.Connect(readLines(t, stdout, 1)[0])
	if err != nil {
		t.Fatal(err)
	}
	return stdin, c, cmd, stderr
}

// A task start and a send still waiting on niwa when stdin closes get
// bunki-core's grace period and are then killed: bunki-core exits within the
// desktop app's stop timeout, leaves no niwa running, and on its next start
// shows the cut-off message as returned rather than losing it.
func TestEndToEndExitWithStdinEndsRunsInFlight(t *testing.T) {
	bin := os.Getenv("BUNKI_CORE_BIN")
	if bin == "" {
		t.Skip("set BUNKI_CORE_BIN to a built bunki-core to run the end-to-end test")
	}
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stdin, c, cmd, stderr := startCore(t, bin, l)
	var list pagedata.TaskList
	if err := c.Do("GET", "api/tasks", "", &list); err != nil || len(list.Tasks) != 1 {
		t.Fatalf("task list = %+v %v", list, err)
	}
	taskID := list.Tasks[0].ID

	// Only dispatch and retask hang; the listings they need answer at once.
	for _, sub := range []string{"dispatch", "retask"} {
		if err := l.HangOn(sub, 60); err != nil {
			t.Fatal(err)
		}
	}
	logged := func() []fixture.Call {
		data, _ := os.ReadFile(l.CallsLog())
		var calls []fixture.Call
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			var call fixture.Call
			if json.Unmarshal([]byte(line), &call) == nil && len(call.Args) > 0 {
				calls = append(calls, call)
			}
		}
		return calls
	}
	type answer struct {
		Result string `json:"result"`
		err    error
	}
	started, sent := make(chan answer, 1), make(chan answer, 1)
	go func() {
		body, _ := json.Marshal(map[string]string{"workspace": l.Workspace, "run_as": "plain", "text": "fix it"})
		var a answer
		a.err = c.Do("POST", "api/tasks", string(body), &a)
		started <- a
	}()
	go func() {
		var a answer
		a.err = c.Do("POST", "api/tasks/"+taskID+"/messages", `{"text":"plover","mode":"now"}`, &a)
		sent <- a
	}()

	pids := map[string]int{}
	for deadline := time.Now().Add(10 * time.Second); len(pids) < 2 && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		for _, call := range logged() {
			if call.Args[0] == "dispatch" || call.Args[0] == "retask" {
				pids[call.Args[0]] = call.Pid
			}
		}
	}
	if len(pids) != 2 {
		t.Fatalf("niwa runs seen: %v, want a dispatch and a retask", pids)
	}

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	closed := time.Now()
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-exited:
		if err != nil {
			t.Fatalf("bunki-core exited with %v after stdin closed, stderr %q", err, stderr.String())
		}
	case <-time.After(stopTimeout):
		t.Fatalf("bunki-core still running %v after stdin closed, stderr %q", stopTimeout, stderr.String())
	}
	took := time.Since(closed)
	t.Logf("bunki-core exited %s after stdin closed, with a dispatch and a retask in flight", took.Round(time.Millisecond))
	if took < api.RunGrace {
		t.Errorf("bunki-core exited %v after stdin closed, before the runs' grace of %v", took, api.RunGrace)
	}
	if took > api.ShutdownLimit {
		t.Errorf("bunki-core exited %v after stdin closed, past its shutdown limit of %v", took, api.ShutdownLimit)
	}
	for sub, pid := range pids {
		if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
			t.Errorf("the fake niwa's %s (pid %d) is still running after bunki-core exited", sub, pid)
		}
	}
	for what, ch := range map[string]chan answer{"start": started, "send": sent} {
		if a := <-ch; a.err != nil || a.Result != "unreadable" {
			t.Errorf("the %s cut off got %q %v, want unreadable", what, a.Result, a.err)
		}
	}
	t.Logf("bunki-core and the niwa runs it held ended %s after stdin closed", took.Round(time.Millisecond))

	// On the next start the message is shown as returned, not lost, and
	// isn't sent again.
	runs := len(logged())
	_, c, _, _ = startCore(t, bin, l)
	if err := c.Do("GET", "api/tasks", "", &list); err != nil || len(list.Tasks) != 1 {
		t.Fatalf("task list after the restart = %+v %v", list, err)
	}
	if h := list.Tasks[0].Held; h == nil || h.State != pagedata.HeldReturned || h.Reason != "unreadable" || h.Text != "plover" {
		t.Fatalf("held after the restart = %+v, want plover returned as unreadable", h)
	}
	for _, call := range logged()[runs:] {
		if call.Args[0] == "retask" {
			t.Errorf("the restarted core ran retask %q", call.Args)
		}
	}
}

// A retask the delivery loop runs for a held message gets the same grace on
// shutdown as a send from the page (bunki#22), whether the window closed
// (stdin) or the app sent SIGTERM: a retask that answers inside RunGrace
// delivers and bunki-core waits for it, and one that hangs is killed after
// RunGrace, inside ShutdownLimit, with its message handed back as returned.
func TestEndToEndHeldDeliveryGetsGrace(t *testing.T) {
	bin := os.Getenv("BUNKI_CORE_BIN")
	if bin == "" {
		t.Skip("set BUNKI_CORE_BIN to a built bunki-core to run the end-to-end test")
	}
	stops := []struct {
		name string
		stop func(stdin io.Closer, cmd *exec.Cmd) error
	}{
		{"window closed", func(stdin io.Closer, _ *exec.Cmd) error { return stdin.Close() }},
		{"SIGTERM", func(_ io.Closer, cmd *exec.Cmd) error { return cmd.Process.Signal(syscall.SIGTERM) }},
	}
	retasks := []struct {
		name      string
		secs      int
		delivered bool
	}{
		// One second is well inside RunGrace, so the retask answers.
		{"answers inside the grace", 1, true},
		{"hangs past the grace", 60, false},
	}
	for _, st := range stops {
		for _, rt := range retasks {
			t.Run(st.name+"/"+rt.name, func(t *testing.T) {
				heldDeliveryOnStop(t, bin, st.stop, rt.secs, rt.delivered)
			})
		}
	}
}

// heldDeliveryOnStop holds a message for the fixture's idle task, so the
// delivery loop sends it at once with a retask that takes secs seconds, stops
// bunki-core with stop while that retask runs, and checks what the next
// start shows: delivered when the retask answers inside the grace, else
// returned as unreadable.
func heldDeliveryOnStop(t *testing.T, bin string, stop func(io.Closer, *exec.Cmd) error, secs int, delivered bool) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stdin, c, cmd, stderr := startCore(t, bin, l)
	var list pagedata.TaskList
	if err := c.Do("GET", "api/tasks", "", &list); err != nil || len(list.Tasks) != 1 {
		t.Fatalf("task list = %+v %v", list, err)
	}
	taskID := list.Tasks[0].ID
	if err := l.HangOn("retask", secs); err != nil {
		t.Fatal(err)
	}
	logged := func() []fixture.Call {
		data, _ := os.ReadFile(l.CallsLog())
		var calls []fixture.Call
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			var call fixture.Call
			if json.Unmarshal([]byte(line), &call) == nil && len(call.Args) > 0 {
				calls = append(calls, call)
			}
		}
		return calls
	}
	var held struct {
		Result string `json:"result"`
	}
	if err := c.Do("POST", "api/tasks/"+taskID+"/messages", `{"text":"plover","mode":"hold"}`, &held); err != nil || held.Result != "held" {
		t.Fatalf("hold answered %q %v, want held", held.Result, err)
	}

	// The fixture's session is idle, so the loop sends the message on its
	// next tick.
	pid := 0
	for deadline := time.Now().Add(10 * time.Second); pid == 0 && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		for _, call := range logged() {
			if call.Args[0] == "retask" {
				pid = call.Pid
			}
		}
	}
	if pid == 0 {
		t.Fatal("the delivery loop never ran retask")
	}

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	stopped := time.Now()
	if err := stop(stdin, cmd); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-exited:
		if err != nil {
			t.Fatalf("bunki-core exited with %v after it was told to stop, stderr %q", err, stderr.String())
		}
	case <-time.After(stopTimeout):
		t.Fatalf("bunki-core still running %v after it was told to stop, stderr %q", stopTimeout, stderr.String())
	}
	took := time.Since(stopped)
	t.Logf("bunki-core exited %s after it was told to stop, with a held delivery's %ds retask in flight", took.Round(time.Millisecond), secs)
	if took > api.ShutdownLimit {
		t.Errorf("bunki-core exited %v after it was told to stop, past its shutdown limit of %v", took, api.ShutdownLimit)
	}
	if !delivered && took < api.RunGrace {
		t.Errorf("the held delivery's retask was killed at once with no grace: bunki-core exited %v after it was told to stop, before RunGrace %v", took, api.RunGrace)
	}
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("the fake niwa's retask (pid %d) is still running after bunki-core exited", pid)
	}

	// The next start shows what became of the message, and sends nothing.
	runs := len(logged())
	_, c, _, _ = startCore(t, bin, l)
	if err := c.Do("GET", "api/tasks", "", &list); err != nil || len(list.Tasks) != 1 {
		t.Fatalf("task list after the restart = %+v %v", list, err)
	}
	h := list.Tasks[0].Held
	switch {
	case delivered && (h == nil || h.State != pagedata.HeldDelivered || h.Text != "plover"):
		t.Errorf("the held delivery's retask was killed at once with no grace: after the restart the message is %+v, want plover delivered", h)
	case !delivered && (h == nil || h.State != pagedata.HeldReturned || h.Reason != "unreadable" || h.Text != "plover"):
		t.Errorf("after the restart the message is %+v, want plover returned as unreadable", h)
	}
	for _, call := range logged()[runs:] {
		if call.Args[0] == "retask" {
			t.Errorf("the restarted core ran retask %q", call.Args)
		}
	}
}

// readLines reads n lines from r, failing after 20 seconds.
func readLines(t *testing.T, r io.Reader, n int) []string {
	t.Helper()
	got := make(chan []string, 1)
	go func() {
		var lines []string
		s := bufio.NewScanner(r)
		for len(lines) < n && s.Scan() {
			lines = append(lines, s.Text())
		}
		got <- lines
		_, _ = io.Copy(io.Discard, r)
	}()
	select {
	case lines := <-got:
		if len(lines) < n {
			t.Fatalf("bunki-core printed %q and stopped", lines)
		}
		return lines
	case <-time.After(20 * time.Second):
		t.Fatal("bunki-core didn't print its address within 20s")
		return nil
	}
}

func fetch(t *testing.T, method, url string, headers map[string]string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		if k == "Host" {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(body)
}

func checkSecurityHeaders(t *testing.T, resp *http.Response, api bool) {
	t.Helper()
	h := resp.Header
	want := map[string]string{
		"Content-Security-Policy": "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'",
		"X-Content-Type-Options":  "nosniff",
		"Referrer-Policy":         "no-referrer",
	}
	if api {
		want["Cache-Control"] = "no-store"
	}
	for k, v := range want {
		if got := h.Get(k); got != v {
			t.Errorf("%s %s: %s = %q, want %q", resp.Request.Method, resp.Request.URL.Path, k, got, v)
		}
	}
	for k := range h {
		if k == "Set-Cookie" || strings.HasPrefix(k, "Access-Control-") {
			t.Errorf("%s %s sets %s", resp.Request.Method, resp.Request.URL.Path, k)
		}
	}
}

// execveRe matches a successful execve line from strace -s 4096 and splits
// it into its pid, if any, and its arguments, which parseExecve reads.
var execveRe = regexp.MustCompile(`^(?:\d+\s+)?execve\((.*)\)\s+= 0$`)

// parseExecve returns the program path and its arguments after argv[0] from
// one strace line, or false when the line isn't a successful execve.
func parseExecve(line string) (string, []string, bool) {
	path, argv, _, ok := parseExecveEnv(line)
	return path, argv, ok
}

// parseExecveEnv returns the program path, its arguments after argv[0] and
// its environment from one strace line, or false when the line isn't a
// successful execve. The environment is there only when strace ran with -v,
// which prints envp as an array; without it strace prints a pointer and a
// count, and env is nil.
func parseExecveEnv(line string) (path string, argv, env []string, ok bool) {
	m := execveRe.FindStringSubmatch(line)
	if m == nil {
		return "", nil, nil, false
	}
	rest := m[1]
	path, rest, ok = straceString(rest)
	if !ok {
		return "", nil, nil, false
	}
	rest, ok = strings.CutPrefix(rest, ", ")
	if !ok {
		return "", nil, nil, false
	}
	argv, rest, ok = straceArray(rest)
	if !ok {
		return "", nil, nil, false
	}
	if len(argv) > 0 {
		argv = argv[1:]
	}
	rest, ok = strings.CutPrefix(rest, ", ")
	if !ok {
		return "", nil, nil, false
	}
	if strings.HasPrefix(rest, "[") {
		env, _, ok = straceArray(rest)
		if !ok {
			return "", nil, nil, false
		}
		if env == nil {
			env = []string{}
		}
	}
	return filepath.Clean(path), argv, env, true
}

// straceString reads one quoted strace string from the start of s, with any
// "..." strace adds after a string it cut, and returns it unquoted and what
// follows it.
func straceString(s string) (string, string, bool) {
	if !strings.HasPrefix(s, `"`) {
		return "", s, false
	}
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			raw := s[:i+1]
			v, err := strconv.Unquote(raw)
			if err != nil {
				v = raw[1 : len(raw)-1]
			}
			return v, strings.TrimPrefix(s[i+1:], "..."), true
		}
	}
	return "", s, false
}

// straceArray reads one strace array of quoted strings, [] included, from
// the start of s, and returns its strings and what follows its ]. An array
// strace cut short ends in "...", which ends the array too.
func straceArray(s string) ([]string, string, bool) {
	rest, ok := strings.CutPrefix(s, "[")
	if !ok {
		return nil, s, false
	}
	var out []string
	for {
		if r, ok := strings.CutPrefix(rest, "]"); ok {
			return out, r, true
		}
		if r, ok := strings.CutPrefix(rest, "...]"); ok {
			return out, r, true
		}
		v, r, ok := straceString(rest)
		if !ok {
			return nil, s, false
		}
		out = append(out, v)
		rest = strings.TrimPrefix(r, ", ")
	}
}

// niwaShapes are the niwa command shapes bunki-core may run, the designs'
// nine and the auto dispatch: the version probe, the session listing, the
// workspace list, the dispatch with its optional
// name and skill, the same without --interactive for the auto launch,
// retask with its optional --interrupt, workspace make with one or more
// repositories, workspace retry of one repository of one workspace, the
// lineage listing, which takes no argument after --json, and the cleanup of
// one session. "<target>", "<text>", "<name>", "<repo>" and "<skill>" stand
// for one argument each, "(session)" for one argument that doesn't start
// with "-", "[...]" words are optional together, and every other word must
// match exactly.
var niwaShapes = []struct {
	name  string
	words []string
}{
	{"--version", []string{"--version"}},
	{"sessions --json", []string{"sessions", "--json"}},
	{"workspace list --json", []string{"workspace", "list", "--json"}},
	{"dispatch", []string{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "[--name]", "[<name>]", "[--skill]", "[<skill>]", "--", "<text>"}},
	{autoDispatchShape, []string{"dispatch", "--detach", "--json", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "[--name]", "[<name>]", "[--skill]", "[<skill>]", "--", "<text>"}},
	{"retask --json [--interrupt] -- <target> <prompt>", []string{"retask", "--json", "[--interrupt]", "--", "<target>", "<text>"}},
	{"workspace make --json", []string{"workspace", "make", "--json", "{--repo <line>}+", "<name>", "<folder>"}},
	{"workspace retry --json", []string{"workspace", "retry", "--json", "<name>", "<repo>"}},
	{"lineage list --json", []string{"lineage", "list", "--json"}},
	{cleanupShape, []string{"cleanup", "--json", "--", "(session)"}},
}

// cleanupShape names the removal of one session, which the script runs
// twice.
const cleanupShape = "cleanup --json -- <session-id>"

// autoDispatchShape names the dispatch of a session the person starts in
// auto mode: the dispatch shape without --interactive.
const autoDispatchShape = "dispatch without --interactive"

// notYetCalled are the shapes bunki-core may run but doesn't call yet, so
// the scripted session can't run them: the auto dispatch and the auto
// launch. The every-shape-seen rule leaves out exactly these, and fails if
// either runs. The auto launch removes them from this list once it calls
// them.
var notYetCalled = []string{autoDispatchShape, launchShape}

// shapesSeenProblems checks the shapes a traced run saw against niwaShapes
// and kotoShapes: every shape must be seen but those in notYetCalled, and
// none of those may be.
func shapesSeenProblems(seen []string) []string {
	var problems []string
	for _, group := range [][]struct {
		name  string
		words []string
	}{niwaShapes, kotoShapes} {
		for _, shape := range group {
			ran := slices.Contains(seen, shape.name)
			switch held := slices.Contains(notYetCalled, shape.name); {
			case held && ran:
				problems = append(problems, fmt.Sprintf("the run ran %q, which bunki-core doesn't call yet", shape.name))
			case !held && !ran:
				problems = append(problems, fmt.Sprintf("the run never ran %q", shape.name))
			}
		}
	}
	return problems
}

// kotoShapes are the koto command shapes bunki-core may run: the two
// session listings of a task's folder, with each row's steps and without,
// the read of the open needs waiting on the person under one anchor, the
// read of one need's content by its identity, the read of what stands on it and
// the person's answer to it, the
// read of a stopped session's wait by its harness session id, the read of a
// need's raiser's wait by its koto name, the read of whether a stopped
// session is interactive, the presence lease's take and release on one
// session under one holder, and the auto launch of one session. "<folder>"
// stands for one argument, "(anchor)" for one argument that reads as an
// anchor name, anchor- and a session id (anchorArg), "(need)" for one that
// reads as a need's identity (needArg), "(harness)" for one
// that passes koto's token rule for a harness id (harnessArg), "(name)" for
// one in koto's session-name form (nameArg), "(session-id)" for one that
// reads as a session id (sessionIDArg), "(holder)" for one that reads as a
// holder (holderArg) and "(launch-time)" for one that reads as a launch
// time (launchTimeArg).
var kotoShapes = []struct {
	name  string
	words []string
}{
	{"koto session list --steps --execution-dir <folder>", []string{"session", "list", "--steps", "--execution-dir", "<folder>"}},
	{"koto session list --execution-dir <folder>", []string{"session", "list", "--execution-dir", "<folder>"}},
	{needsShape, []string{"decisions", "open", "--person", "owner", "--at", "(anchor)", "--format", "v1"}},
	{contentShape, []string{"decisions", "content", "read", "--", "(need)"}},
	{historyShape, []string{"decisions", "history", "--", "(need)"}},
	{answerShape, []string{"decisions", "answer", "--program", "bunki", "--by", "person:owner", "(option)", "--", "(name)", "(decision)"}},
	{waitShape, []string{"wait", "show", "--harness-session", "(harness)", "--format", "v1"}},
	{nameWaitShape, []string{"wait", "show", "(name)", "--format", "v1"}},
	{modeShape, []string{"session", "mode", "get", "(harness)"}},
	{leaseShape, []string{"session", "mode", "lease", "(session-id)", "--holder", "(holder)", "--for", "120"}},
	{releaseShape, []string{"session", "mode", "lease", "(session-id)", "--holder", "(holder)", "--release"}},
	{launchShape, []string{"session", "mode", "launch", "(session-id)", "--mode", "auto", "--by", "person", "--at", "(launch-time)", "--label", "dispatch"}},
}

// harnessArg is the one form "(harness)" stands for: koto's token rule for
// a harness session id, starting with a letter or digit, so it can't read
// as a flag and holds no '.'.
var harnessArg = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

// waitShape names the wait read of one harness session, which the
// scripted session and TestEndToEndWait run.
const waitShape = "koto wait show --harness-session <id> --format v1"

// nameArg is the one form "(name)" stands for: koto's session-name form, a
// letter then letters, digits, '.', '_', '~' and '-', at most 256 bytes in
// all (kotorun.NewSessionName), so it can't read as a flag or a path.
var nameArg = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9._~-]{0,255}$`)

// nameWaitShape names the by-name wait read of a need's raiser, which the
// scripted session and TestEndToEndWait run.
const nameWaitShape = "koto wait show <name> --format v1"

// modeShape names the mode read of one harness session, which the
// scripted session and TestEndToEndMode run.
const modeShape = "koto session mode get <id>"

// launchTimeArg is the one form "(launch-time)" stands for: a UTC time to
// the millisecond, as kotorun.LaunchTimeOf writes it.
var launchTimeArg = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}Z$`)

// launchShape names the auto launch of one session.
const launchShape = "koto session mode launch <session-id> --mode auto --by person --at <time> --label dispatch"

// anchorArg is the one form "(anchor)" stands for: anchor- and a session
// id, which starts with a letter or digit.
var anchorArg = regexp.MustCompile(`^anchor-[A-Za-z0-9][A-Za-z0-9._-]*$`)

// sessionIDArg is the one form "(session-id)" stands for, the session id
// niwarun.SessionID checks: it starts with a letter or digit.
var sessionIDArg = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// holderArg is the one form "(holder)" stands for: bunki: and the 16
// lower-case hex digits kotorun.HolderFor makes.
var holderArg = regexp.MustCompile(`^bunki:[0-9a-f]{16}$`)

// The names of the lease's take and release on one session.
const (
	leaseShape   = "koto session mode lease <session-id> --holder <holder> --for 120"
	releaseShape = "koto session mode lease <session-id> --holder <holder> --release"
)

// needArg is the one form "(need)" stands for: koto's grammar for a need's
// identity, a session name, a slash and 12 digits. It may start with '-',
// which the "--" before it keeps from reading as a flag.
var needArg = regexp.MustCompile(`^[A-Za-z0-9_~-][A-Za-z0-9._~-]{0,127}/[0-9]{12}$`)

// optionArg and decisionArg are the one form "(option)" and "(decision)" stand
// for: --option= and the label in one argument, and the 12 digits that end a
// need's identity.
var (
	optionArg   = regexp.MustCompile(`(?s)^--option=.+$`)
	decisionArg = regexp.MustCompile(`^[0-9]{12}$`)
)

// historyShape and answerShape name the read of what stands on one need and the
// person's answer to it.
const (
	historyShape = "koto decisions history -- <identity>"
	answerShape  = "koto decisions answer --program bunki --by person:owner --option=<label> -- <name> <digits>"
)

// contentShape names the content read of one need.
const contentShape = "koto decisions content read -- <identity>"

// needsShape names the needs read of one anchor.
const needsShape = "koto decisions open --person owner --at <anchor> --format v1"

// kotoShape names the koto shape args have, or "" when they have none.
func kotoShape(args []string) string {
	for _, shape := range kotoShapes {
		if matchShape(shape.words, args) {
			return shape.name
		}
	}
	return ""
}

// niwaShapeAllowed reports whether args have one of niwaShapes.
func niwaShapeAllowed(args []string) bool { return niwaShape(args) != "" }

// niwaShape names the shape args have, or "" when they have none.
func niwaShape(args []string) string {
	for _, shape := range niwaShapes {
		if matchShape(shape.words, args) {
			return shape.name
		}
	}
	return ""
}

// matchShape reports whether args match words. An optional word, in
// brackets, may be left out; "--name <name>" and "--skill <skill>" are
// each left out or given as a pair. A group in braces followed by "+",
// "{--repo <line>}+", is its words given one or more times. A word in angle
// brackets is any one argument; a word in parentheses is any one argument
// that doesn't start with "-".
func matchShape(words, args []string) bool {
	if len(words) == 0 {
		return len(args) == 0
	}
	w := words[0]
	if strings.HasPrefix(w, "{") && strings.HasSuffix(w, "}+") {
		inner := strings.Fields(strings.TrimSuffix(strings.TrimPrefix(w, "{"), "}+"))
		if len(args) < len(inner) || !matchShape(inner, args[:len(inner)]) {
			return false
		}
		rest := args[len(inner):]
		// One more repetition, or the group ends here.
		return matchShape(words, rest) || matchShape(words[1:], rest)
	}
	if strings.HasPrefix(w, "[") {
		inner := strings.Trim(w, "[]")
		// A flag that takes a value is optional with its value.
		if len(words) > 1 && strings.HasPrefix(words[1], "[<") {
			value := strings.Trim(words[1], "[]")
			if len(args) >= 2 && args[0] == inner && matchShape(append([]string{value}, words[2:]...), args[1:]) {
				return true
			}
			return matchShape(words[2:], args)
		}
		if len(args) > 0 && matchShape(append([]string{inner}, words[1:]...), args) {
			return true
		}
		return matchShape(words[1:], args)
	}
	if len(args) == 0 {
		return false
	}
	switch {
	case strings.HasPrefix(w, "<"):
	case w == "(anchor)":
		if !anchorArg.MatchString(args[0]) {
			return false
		}
	case w == "(need)":
		if !needArg.MatchString(args[0]) {
			return false
		}
	case w == "(harness)":
		if !harnessArg.MatchString(args[0]) {
			return false
		}
	case w == "(option)":
		if !optionArg.MatchString(args[0]) {
			return false
		}
	case w == "(decision)":
		if !decisionArg.MatchString(args[0]) {
			return false
		}
	case w == "(name)":
		if !nameArg.MatchString(args[0]) {
			return false
		}
	case w == "(holder)":
		if !holderArg.MatchString(args[0]) {
			return false
		}
	case w == "(session-id)":
		if !sessionIDArg.MatchString(args[0]) {
			return false
		}
	case w == "(launch-time)":
		if !launchTimeArg.MatchString(args[0]) {
			return false
		}
	case strings.HasPrefix(w, "("):
		if strings.HasPrefix(args[0], "-") {
			return false
		}
	case args[0] != w:
		return false
	}
	return matchShape(words[1:], args[1:])
}
