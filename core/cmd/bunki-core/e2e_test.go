package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// TestEndToEnd runs a built bunki-core, named by BUNKI_CORE_BIN, against the
// fixture: a fake niwa first on PATH and a fixture harness home. With
// BUNKI_E2E_STRACE=1 (Linux) it records every program the core starts, with
// its arguments, and allows only niwa runs whose arguments have a shape in
// niwaShapes.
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

	env := []string{
		"HOME=" + l.Home,
		"CLAUDE_CONFIG_DIR=" + l.ClaudeHome,
		"PATH=" + l.NiwaDir,
		"LANG=C.UTF-8",
		"LC_ALL=C.UTF-8",
		"XDG_CONFIG_HOME=" + filepath.Join(l.Home, ".config"),
		"XDG_RUNTIME_DIR=" + filepath.Join(l.Root, "runtime"),
		"BUNKI_E2E_CANARY=must-not-reach-niwa",
	}
	// The data directory is outside every directory the fixture watches.
	argv := []string{bin, "--port", "0", "--data-dir", filepath.Join(l.Root, "data")}
	traceFile := filepath.Join(l.Root, "execve.trace")
	tracing := os.Getenv("BUNKI_E2E_STRACE") == "1"
	if tracing {
		strace, err := exec.LookPath("strace")
		if err != nil {
			t.Fatalf("BUNKI_E2E_STRACE=1 but strace isn't on PATH: %v", err)
		}
		argv = append([]string{strace, "-f", "-qq", "-s", "4096", "-e", "trace=execve", "-o", traceFile}, argv...)
	}

	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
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
		for _, m := range regexp.MustCompile(`(?:src|href)="(/assets/[^"]+)"`).FindAllStringSubmatch(body, -1) {
			asset, _ := fetch(t, "GET", strings.TrimSuffix(base, "/")+m[1], nil)
			if asset.StatusCode != 200 {
				t.Errorf("GET %s = %d", m[1], asset.StatusCode)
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
		if doc.Schema != "bunki.task-list/v1" || doc.Mode != "listing" || len(doc.Tasks) != 1 {
			t.Fatalf("task list = %s", body)
		}
		if doc.Tasks[0].Name != fixture.TaskName {
			t.Fatalf("task named %q, want %q", doc.Tasks[0].Name, fixture.TaskName)
		}
		// The fixture's process is idle and its transcript doesn't end
		// with a turn's end, so the first read marks it working.
		if doc.Tasks[0].Mark != pagedata.MarkWorking {
			t.Fatalf("task marked %q, want %q", doc.Tasks[0].Mark, pagedata.MarkWorking)
		}
		taskID = doc.Tasks[0].ID
		t.Logf("task name: %s, mark: %s", doc.Tasks[0].Name, doc.Tasks[0].Mark)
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
	// one held and withdrawn, one held and delivered when the turn ends.
	t.Run("script", func(t *testing.T) {
		c := fixture.Client{Base: base, Origin: origin, Credential: cred}
		if err := fixture.RunScript(l, c, t.Logf); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("interrupt", func(t *testing.T) {
		status, body := do(t, "POST", base+"api/tasks/"+taskID+"/messages", `{"text":"kestrel","mode":"interrupt"}`,
			map[string]string{"Origin": origin, guard.CredentialHeader: cred})
		var doc struct{ Result string }
		if err := json.Unmarshal(body, &doc); status != 200 || err != nil || doc.Result != "delivered" {
			t.Fatalf("interrupt = %d %s, want delivered", status, body)
		}
	})

	// A workspace make, followed until niwa's answer, then a retry of the
	// repository it didn't clone: the make stream, printed at once, fails
	// web and niwa exits 7; the retry stream clones it. Both run here so
	// the strace check sees both shapes.
	madeFolder := filepath.Join(l.Root, "made")
	t.Run("make", func(t *testing.T) {
		failed, err := fixture.MakeFailedStream()
		if err != nil {
			t.Fatal(err)
		}
		retry, err := fixture.RetryStream()
		if err != nil {
			t.Fatal(err)
		}
		for name, data := range map[string][]byte{
			"workspace.make.stdout.txt":  failed,
			"workspace.make.exit.txt":    []byte("7\n"),
			"workspace.retry.stdout.txt": retry,
			"workspace.retry.exit.txt":   []byte("0\n"),
		} {
			if err := os.WriteFile(filepath.Join(l.NiwaDir, name), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		acting := map[string]string{guard.CredentialHeader: cred, "Origin": origin}
		body := `{"name":"` + fixture.MakeWorkspaceName + `","folder":"` + madeFolder + `","repos":["https://example.test/api.git","https://example.test/web.git"]}`
		status, data := do(t, "POST", base+"api/makes", body, acting)
		var res api.MakeResult
		if err := json.Unmarshal(data, &res); status != 200 || err != nil || res.Result != "started" {
			t.Fatalf("make = %d %s, want started", status, data)
		}
		waitEnd := func(what, want string) {
			t.Helper()
			deadline := time.Now().Add(20 * time.Second)
			for {
				status, data := do(t, "GET", base+"api/makes", "", authed)
				var doc api.Makes
				if err := json.Unmarshal(data, &doc); status != 200 || err != nil {
					t.Fatalf("makes = %d %s", status, data)
				}
				if doc.Current == nil && doc.Last != nil {
					if doc.Last.Result != want {
						t.Fatalf("the %s ended %+v, want %s", what, doc.Last, want)
					}
					return
				}
				if time.Now().After(deadline) {
					t.Fatalf("the %s didn't end within 20 seconds: %s", what, data)
				}
				time.Sleep(200 * time.Millisecond)
			}
		}
		waitEnd("make", "not-finished")

		// niwa made the workspace's folder; standing in for it, the test
		// does, so the retry has somewhere to run.
		if err := os.MkdirAll(madeFolder, 0o700); err != nil {
			t.Fatal(err)
		}
		status, data = do(t, "POST", base+"api/makes/"+res.ID+"/retry", `{"repo":"web"}`, acting)
		if status != 200 || !strings.Contains(string(data), `"result":"started"`) {
			t.Fatalf("retry = %d %s, want started", status, data)
		}
		waitEnd("retry", "finished")
	})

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

	t.Run("niwa calls", func(t *testing.T) {
		data, err := os.ReadFile(l.CallsLog())
		if err != nil {
			t.Fatal(err)
		}
		var calls, retasks, interrupts, dispatches, makes, retries int
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			var c fixture.Call
			if err := json.Unmarshal([]byte(line), &c); err != nil {
				t.Fatal(err)
			}
			calls++
			if slices.Equal(c.Args, []string{"retask", "--json", "--", fixture.SessionID, fixture.ScriptNow}) ||
				slices.Equal(c.Args, []string{"retask", "--json", "--", fixture.SessionID, fixture.ScriptHeld}) {
				retasks++
				if !sameDir(t, c.Dir, l.Workspace) {
					t.Errorf("retask ran in %s, want %s", c.Dir, l.Workspace)
				}
			} else if slices.Equal(c.Args, []string{"retask", "--json", "--interrupt", "--", fixture.SessionID, "kestrel"}) {
				interrupts++
			} else if len(c.Args) > 0 && c.Args[0] == "dispatch" {
				dispatches++
				if !sameDir(t, c.Dir, l.Workspace) {
					t.Errorf("dispatch ran in %s, want %s", c.Dir, l.Workspace)
				}
				if c.Stdin != `{"path":["`+l.NiwaDir+`"]}` {
					t.Errorf("dispatch read %q, want the search path", c.Stdin)
				}
			} else if slices.Equal(c.Args, []string{"workspace", "make", "--json", "--repo", "https://example.test/api.git",
				"--repo", "https://example.test/web.git", fixture.MakeWorkspaceName, madeFolder}) {
				makes++
				if !sameDir(t, c.Dir, l.Root) {
					t.Errorf("the make ran in %s, want the folder's parent %s", c.Dir, l.Root)
				}
			} else if slices.Equal(c.Args, []string{"workspace", "retry", "--json", fixture.MakeWorkspaceName, "web"}) {
				retries++
				if !sameDir(t, c.Dir, madeFolder) {
					t.Errorf("the retry ran in %s, want the workspace's folder %s", c.Dir, madeFolder)
				}
			} else if slices.Equal(c.Args, []string{"sessions", "--json", "bunki-version-probe"}) {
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
					if value != l.NiwaDir {
						t.Errorf("niwa got PATH %q, want the search path %q", value, l.NiwaDir)
					}
				case name == "HOME", name == "LANG", name == "CLAUDE_CONFIG_DIR",
					strings.HasPrefix(name, "LC_"), strings.HasPrefix(name, "XDG_"):
				default:
					t.Errorf("niwa got %s", name)
				}
			}
		}
		if calls < 4 || retasks != 2 || interrupts != 1 || dispatches != 1 || makes != 1 || retries != 1 {
			t.Fatalf("niwa was called %d times with %d retasks, %d interrupts, %d dispatches, %d makes and %d retries, want at least 4, 2 retasks and 1 of the others", calls, retasks, interrupts, dispatches, makes, retries)
		}
		t.Logf("niwa was called %d times: the version probe, sessions --json, workspace list --json, retask twice (sent now and delivered when held), retask --interrupt once, dispatch once, workspace make once and workspace retry once", calls)
		entries, err := os.ReadDir(filepath.Join(l.Root, "data"))
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		if strings.Join(names, ",") != "held,lock,makes" {
			t.Fatalf("the data directory holds %q, want only held, lock and makes", names)
		}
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
		problems, shapes := traceProblems(string(data), bin, niwa)
		for _, p := range problems {
			t.Error(p)
		}
		// The run exercises every shape, so each is seen under strace.
		if len(shapes) != len(niwaShapes) {
			t.Errorf("niwa ran shapes %q, want all %d", shapes, len(niwaShapes))
		}
		t.Logf("programs started: bunki-core and the fake niwa; niwa shapes run: %q", shapes)
	})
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

// execveRe matches a successful execve line from strace -s 4096: the path,
// then the argument array.
var execveRe = regexp.MustCompile(`^(?:\d+\s+)?execve\("((?:[^"\\]|\\.)*)", \[(.*)\], .*\)\s+= 0$`)

// stringRe matches one quoted strace string.
var stringRe = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)

// parseExecve returns the program path and its arguments after argv[0] from
// one strace line, or false when the line isn't a successful execve.
func parseExecve(line string) (string, []string, bool) {
	m := execveRe.FindStringSubmatch(line)
	if m == nil {
		return "", nil, false
	}
	var argv []string
	for _, a := range stringRe.FindAllStringSubmatch(m[2], -1) {
		s, err := strconv.Unquote(`"` + a[1] + `"`)
		if err != nil {
			s = a[1]
		}
		argv = append(argv, s)
	}
	if len(argv) > 0 {
		argv = argv[1:]
	}
	return filepath.Clean(m[1]), argv, true
}

// niwaShapes are the niwa command shapes bunki-core may run, the designs'
// six: the session listing (with the version probe's one target), the
// workspace list, the one dispatch shape with its optional name and skill,
// retask with its optional --interrupt, workspace make with one or more
// repositories, and workspace retry of one repository of one workspace.
// "<target>", "<text>", "<name>", "<repo>"
// and "<skill>" stand for one argument each, "[...]" words are optional
// together, and every other word must match exactly.
var niwaShapes = []struct {
	name  string
	words []string
}{
	{"sessions --json [target]", []string{"sessions", "--json", "[bunki-version-probe]"}},
	{"workspace list --json", []string{"workspace", "list", "--json"}},
	{"dispatch", []string{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--environment", "-", "[--name]", "[<name>]", "[--skill]", "[<skill>]", "--", "<text>"}},
	{"retask --json [--interrupt] -- <target> <prompt>", []string{"retask", "--json", "[--interrupt]", "--", "<target>", "<text>"}},
	{"workspace make --json", []string{"workspace", "make", "--json", "{--repo <line>}+", "<name>", "<folder>"}},
	{"workspace retry --json", []string{"workspace", "retry", "--json", "<name>", "<repo>"}},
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
// brackets is any one argument.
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
	if !strings.HasPrefix(w, "<") && args[0] != w {
		return false
	}
	return matchShape(words[1:], args[1:])
}

// traceProblems reads an strace execve log and lists what breaks the rule:
// a program other than bin and niwa started, either one never started, or
// niwa run with arguments of no shape in niwaShapes. It also returns the
// shapes niwa ran, sorted.
// joinResumed splits an strace log into lines, putting back together each
// call strace -f split because another thread made a call meanwhile:
// "<pid> execve(... <unfinished ...>" and, later, "<pid> <... execve
// resumed>) = 0". Without it a split execve, of niwa or of any other
// program, would go unread.
func joinResumed(trace string) []string {
	const unfinished, resumed = " <unfinished ...>", "<... execve resumed>"
	pending := map[string]string{}
	var out []string
	for _, line := range strings.Split(trace, "\n") {
		pid, _, _ := strings.Cut(line, " ")
		switch {
		case strings.HasSuffix(line, unfinished) && strings.Contains(line, "execve("):
			pending[pid] = strings.TrimSuffix(line, unfinished)
		case strings.Contains(line, resumed):
			head, ok := pending[pid]
			if !ok {
				continue
			}
			delete(pending, pid)
			_, tail, _ := strings.Cut(line, resumed)
			out = append(out, head+tail)
		default:
			out = append(out, line)
		}
	}
	return out
}

func traceProblems(trace, bin, niwa string) (problems, shapes []string) {
	started := map[string]bool{}
	seen := map[string]bool{}
	for _, line := range joinResumed(trace) {
		path, args, ok := parseExecve(line)
		if !ok {
			continue
		}
		started[path] = true
		if path != niwa {
			continue
		}
		shape := niwaShape(args)
		if shape == "" {
			problems = append(problems, fmt.Sprintf("niwa was started with %q, a shape not on the allow-list", args))
			continue
		}
		seen[shape] = true
	}
	want := map[string]bool{bin: true, niwa: true}
	for path := range started {
		if !want[path] {
			problems = append(problems, "the core started "+path)
		}
	}
	for path := range want {
		if !started[path] {
			problems = append(problems, path+" never started")
		}
	}
	for s := range seen {
		shapes = append(shapes, s)
	}
	sort.Strings(problems)
	sort.Strings(shapes)
	return problems, shapes
}
