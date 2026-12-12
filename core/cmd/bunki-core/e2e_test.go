package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// TestEndToEnd runs a built bunki-core, named by BUNKI_CORE_BIN, against the
// fixture: a fake niwa first on PATH and a fixture harness home. With
// BUNKI_E2E_STRACE=1 (Linux) it records every program the core starts.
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
	argv := []string{bin, "--port", "0"}
	traceFile := filepath.Join(l.Root, "execve.trace")
	tracing := os.Getenv("BUNKI_E2E_STRACE") == "1"
	if tracing {
		strace, err := exec.LookPath("strace")
		if err != nil {
			t.Fatalf("BUNKI_E2E_STRACE=1 but strace isn't on PATH: %v", err)
		}
		argv = append([]string{strace, "-f", "-qq", "-e", "trace=execve", "-o", traceFile}, argv...)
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

	lines := readLines(t, stdout, 2)
	base := lines[0]
	t.Logf("bunki-core printed: %s", base)
	if !regexp.MustCompile(`^http://127\.0\.0\.1:\d+/$`).MatchString(base) {
		t.Fatalf("first line %q isn't the address", base)
	}
	if !strings.Contains(lines[1], "Any local user") || !strings.Contains(lines[1], "shared machine") {
		t.Fatalf("second line %q isn't the shared-machine warning", lines[1])
	}
	hostPort := strings.TrimSuffix(strings.TrimPrefix(base, "http://"), "/")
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

	var taskID string
	t.Run("task list", func(t *testing.T) {
		resp, body := fetch(t, "GET", base+"api/tasks", nil)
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
		taskID = doc.Tasks[0].ID
		t.Logf("task name: %s", doc.Tasks[0].Name)
	})
	if taskID == "" {
		t.FailNow()
	}

	t.Run("conversation", func(t *testing.T) {
		resp, body := fetch(t, "GET", base+"api/tasks/"+taskID+"/conversation", nil)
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

		resp, _ = fetch(t, "GET", base+"api/tasks/not-a-listed-task/conversation", nil)
		if resp.StatusCode != 404 {
			t.Fatalf("unknown task = %d, want 404", resp.StatusCode)
		}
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
			{"foreign origin", "GET", "api/tasks", map[string]string{"Origin": "http://evil.example"}, 403},
			{"cross-site fetch", "GET", "api/tasks", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
			{"own origin", "GET", "api/tasks", map[string]string{"Origin": "http://" + hostPort}, 200},
			{"post page", "POST", "", nil, 405},
			{"post api", "POST", "api/tasks", nil, 405},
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
		again := exec.Command(bin, "--port", port)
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
		var calls int
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			var c fixture.Call
			if err := json.Unmarshal([]byte(line), &c); err != nil {
				t.Fatal(err)
			}
			calls++
			if !slices.Equal(c.Args, []string{"sessions", "--json"}) {
				t.Errorf("niwa called with %q", c.Args)
			}
			if kept := niwarun.Env(c.Env); len(kept) != len(c.Env) {
				t.Errorf("niwa got variables outside the allowed set: %q", c.Env)
			}
			for _, kv := range c.Env {
				if strings.HasPrefix(kv, "BUNKI_E2E_CANARY=") || strings.HasPrefix(kv, "CLAUDE_CONFIG_DIR=") ||
					strings.HasPrefix(kv, "XDG_RUNTIME_DIR=") {
					t.Errorf("niwa got %s", kv)
				}
			}
		}
		if calls < 2 {
			t.Fatalf("niwa was called %d times, want at least 2", calls)
		}
		t.Logf("niwa was called %d times, each with sessions --json", calls)
	})

	t.Run("programs started", func(t *testing.T) {
		if !tracing {
			t.Skip("set BUNKI_E2E_STRACE=1 on Linux to record the programs the core starts")
		}
		data, err := os.ReadFile(traceFile)
		if err != nil {
			t.Fatal(err)
		}
		execve := regexp.MustCompile(`execve\("([^"]+)".*\) = 0$`)
		started := map[string]bool{}
		for _, line := range strings.Split(string(data), "\n") {
			if m := execve.FindStringSubmatch(line); m != nil {
				started[filepath.Clean(m[1])] = true
			}
		}
		want := map[string]bool{bin: true, filepath.Join(l.NiwaDir, "niwa"): true}
		for path := range started {
			if !want[path] {
				t.Errorf("the core started %s", path)
			}
		}
		for path := range want {
			if !started[path] {
				t.Errorf("%s never started", path)
			}
		}
		t.Logf("programs started: %d (bunki-core and the fake niwa)", len(started))
	})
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
	if err := l.Hang(60); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(bin, "--port", "0", "--exit-with-stdin")
	cmd.Env = []string{"HOME=" + l.Home, "CLAUDE_CONFIG_DIR=" + l.ClaudeHome, "PATH=" + l.NiwaDir}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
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
	base := readLines(t, stdout, 1)[0]

	// The task list waits on the hanging niwa.
	go func() {
		client := &http.Client{Timeout: 30 * time.Second}
		if resp, err := client.Get(base + "api/tasks"); err == nil {
			_ = resp.Body.Close()
		}
	}()
	niwaPid := 0
	for deadline := time.Now().Add(10 * time.Second); niwaPid == 0 && time.Now().Before(deadline); {
		if data, err := os.ReadFile(l.CallsLog()); err == nil {
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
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
	case <-time.After(5 * time.Second):
		t.Fatalf("bunki-core still running 5 seconds after stdin closed, stderr %q", stderr.String())
	}
	for {
		if err := syscall.Kill(niwaPid, 0); errors.Is(err, syscall.ESRCH) {
			break
		}
		if time.Since(closed) > 5*time.Second {
			t.Fatalf("the fake niwa (pid %d) still running 5 seconds after stdin closed", niwaPid)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Logf("bunki-core and the fake niwa it was running ended %s after stdin closed", time.Since(closed).Round(time.Millisecond))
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
