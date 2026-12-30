package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// started is a bunki-core run in this process against the fixture.
type started struct {
	l      fixture.Layout
	base   string // http://127.0.0.1:<port>/
	origin string // http://127.0.0.1:<port>
	code   string
}

// start runs bunki-core in this process with path as PATH and a new data
// directory, and returns once it has printed its link. It stops when the
// test ends.
func start(t *testing.T, l fixture.Layout, path string) started {
	t.Helper()
	s, _ := startIn(t, l, path, filepath.Join(t.TempDir(), "data"))
	return s
}

// startIn runs bunki-core in this process with path as PATH and data as its
// data directory, and returns once it has printed its link. stop ends it and
// waits for it to exit; it also stops when the test ends. options are added to
// its command line.
func startIn(t *testing.T, l fixture.Layout, path, data string, options ...string) (s started, stop func()) {
	t.Helper()
	return startOwn(t, l, path, data, run, options...)
}

// startOwn is startIn with run as given, so a test can pass runWith a library.
func startOwn(t *testing.T, l fixture.Layout, path, data string,
	run func(context.Context, []string, io.Reader, io.Writer, io.Writer) int, options ...string) (s started, stop func()) {
	t.Helper()
	t.Setenv("PATH", path)
	t.Setenv("HOME", l.Home)
	t.Setenv("CLAUDE_CONFIG_DIR", l.ClaudeHome)
	ctx, cancel := context.WithCancel(context.Background())
	var stdout, stderr syncBuffer
	done := make(chan int, 1)
	args := append([]string{"--port", "0", "--data-dir", data}, options...)
	go func() { done <- run(ctx, args, nil, &stdout, &stderr) }()
	var once sync.Once
	stop = func() {
		once.Do(func() {
			cancel()
			if code := <-done; code != 0 {
				t.Errorf("bunki-core exited %d: %s", code, stderr.String())
			}
		})
	}
	t.Cleanup(stop)

	link := stdout.waitLines(t, 1)[0]
	if !linkRe.MatchString(link) {
		t.Fatalf("bunki-core printed %q, want http://127.0.0.1:<port>/#<code>", link)
	}
	base, code, _ := strings.Cut(link, "#")
	return started{l: l, base: base, origin: strings.TrimSuffix(base, "/"), code: code}, stop
}

// do sends one request the way the page does and returns the status and
// body.
func do(t *testing.T, method, url, body string, headers map[string]string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	sent := time.Now()
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	noteRequest(req.URL, time.Since(sent))
	return resp.StatusCode, data
}

// exchange spends s's start code and returns the credential.
func (s started) exchange(t *testing.T) string {
	t.Helper()
	status, body := do(t, "POST", s.base+"api/session", `{"code":"`+s.code+`"}`, map[string]string{"Origin": s.origin})
	var doc struct{ Credential string }
	if err := json.Unmarshal(body, &doc); status != 200 || err != nil || doc.Credential == "" {
		t.Fatalf("exchange = %d %s", status, body)
	}
	return doc.Credential
}

// taskID reads the task list with cred and returns the one task's id.
func (s started) taskID(t *testing.T, cred string) string {
	t.Helper()
	status, body := do(t, "GET", s.base+"api/tasks", "", map[string]string{guard.CredentialHeader: cred})
	var list pagedata.TaskList
	if err := json.Unmarshal(body, &list); status != 200 || err != nil || len(list.Tasks) != 1 {
		t.Fatalf("task list = %d %s", status, body)
	}
	return list.Tasks[0].ID
}

// retaskCalls returns the logged niwa calls other than the reads: the
// listing, the version probe and the workspace list.
func retaskCalls(t *testing.T, l fixture.Layout) []fixture.Call {
	t.Helper()
	// ReadCalls takes a missing log for no calls. Here bunki-core has run niwa
	// before, so a missing one means the test is looking in the wrong place.
	if _, err := os.Stat(l.CallsLog()); err != nil {
		t.Fatal(err)
	}
	all, err := fixture.ReadCalls(l.CallsLog())
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(all, func(c fixture.Call) bool { return isRead(c.Args) })
}

// isRead reports whether args are one of the niwa reads bunki-core runs.
func isRead(args []string) bool {
	return slices.Equal(args, []string{"sessions", "--json"}) ||
		slices.Equal(args, []string{"--version"}) ||
		slices.Equal(args, []string{"workspace", "list", "--json"}) ||
		slices.Equal(args, []string{"lineage", "list", "--json"})
}

func wantReason(t *testing.T, what string, status int, body []byte, reason string) {
	t.Helper()
	var doc struct{ Reason string }
	if err := json.Unmarshal(body, &doc); status != 403 || err != nil || doc.Reason != reason {
		t.Errorf("%s = %d %s, want 403 %s", what, status, body, reason)
	}
}

// TestSendMessage is the step's check: the page's requests, from the printed
// link through a send of "heron", against a fake niwa listing one task.
func TestSendMessage(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := start(t, l, l.NiwaDir)
	cred := s.exchange(t)
	id := s.taskID(t, cred)
	messages := s.base + "api/tasks/" + id + "/messages"
	heron := `{"text":"heron","mode":"now"}`

	status, body := do(t, "POST", messages, heron, map[string]string{"Origin": s.origin, guard.CredentialHeader: cred})
	var answer struct {
		Result   string
		Declined []any
	}
	if err := json.Unmarshal(body, &answer); status != 200 || err != nil || answer.Result != "delivered" {
		t.Fatalf("send = %d %s, want delivered", status, body)
	}
	t.Logf("send answered %s", strings.TrimSpace(string(body)))

	calls := retaskCalls(t, l)
	want := []string{"retask", "--json", "--", fixture.SessionID, "heron"}
	if len(calls) != 1 || !slices.Equal(calls[0].Args, want) {
		t.Fatalf("niwa calls %+v, want exactly %q", calls, want)
	}
	if !sameDir(t, calls[0].Dir, l.Workspace) {
		t.Fatalf("retask ran in %s, want the workspace root %s", calls[0].Dir, l.Workspace)
	}
	t.Logf("niwa got %q in %s", calls[0].Args, calls[0].Dir)

	status, body = do(t, "GET", s.base+"api/tasks", "", nil)
	wantReason(t, "the task list with no credential", status, body, guard.ReasonCredential)
	status, body = do(t, "GET", s.base+"api/tasks", "", map[string]string{guard.CredentialHeader: cred + "x"})
	wantReason(t, "the task list with a wrong credential", status, body, guard.ReasonCredential)
	if status, _ := do(t, "GET", s.base+"api/tasks", "", map[string]string{guard.CredentialHeader: cred}); status != 200 {
		t.Errorf("the task list with the credential and no Origin = %d, want 200", status)
	}

	sibling := "http://127.0.0.1:1"
	for _, h := range []map[string]string{
		{guard.CredentialHeader: cred},
		{guard.CredentialHeader: cred, "Origin": sibling},
		{guard.CredentialHeader: cred, "Origin": "null"},
		{guard.CredentialHeader: cred, "Origin": s.origin, "Sec-Fetch-Site": "same-site"},
	} {
		status, body := do(t, "POST", messages, heron, h)
		wantReason(t, "a send with "+h["Origin"]+h["Sec-Fetch-Site"], status, body, guard.ReasonOrigin)
	}
	if n := len(retaskCalls(t, l)); n != 1 {
		t.Fatalf("refused sends reached niwa: %d calls", n)
	}

	status, body = do(t, "POST", s.base+"api/session", `{"code":"`+s.code+`"}`, map[string]string{"Origin": s.origin})
	wantReason(t, "the replayed code", status, body, guard.ReasonLinkUsed)
	status, body = do(t, "POST", s.base+"api/session", `{"code":"unknown"}`, map[string]string{"Origin": s.origin})
	wantReason(t, "an unknown code", status, body, guard.ReasonLinkUsed)
}

// A session needn't have finished a turn to take a message: one with no live
// process, and one whose state bunki can't read, get it from niwa at once.
func TestSendToASessionNotRunningOrUnknown(t *testing.T) {
	for _, c := range []struct {
		mark string
		set  func(l fixture.Layout) error
	}{
		{pagedata.MarkNotRunning, func(l fixture.Layout) error { return os.RemoveAll(filepath.Join(l.ClaudeHome, "sessions")) }},
		{pagedata.MarkUnknown, func(l fixture.Layout) error {
			return fixture.ProcessRecord(l.ClaudeHome, fixture.FixturePID, fixture.SessionID, "a-word-bunki-does-not-know", nil)
		}},
	} {
		t.Run(c.mark, func(t *testing.T) {
			l, err := fixture.Create(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if err := c.set(l); err != nil {
				t.Fatal(err)
			}
			s := start(t, l, l.NiwaDir)
			cred := s.exchange(t)
			id := s.taskID(t, cred)
			if got := s.marksByName(t, cred)[fixture.TaskName]; got != c.mark {
				t.Fatalf("the session is marked %q, want %q", got, c.mark)
			}
			if got := s.message(t, cred, id, "heron", "now"); got["result"] != "delivered" {
				t.Fatalf("the send answered %v, want delivered", got)
			}
			want := []string{"retask", "--json", "--", fixture.SessionID, "heron"}
			if calls := retaskCalls(t, l); len(calls) != 1 || !slices.Equal(calls[0].Args, want) {
				t.Fatalf("niwa calls %+v, want exactly %q", calls, want)
			}
		})
	}
}

// A refusal comes back as the sentence for its reason word, with niwa's
// detail as it was; a word the table doesn't know gets the fallback.
func TestSendMessageRefused(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := start(t, l, l.NiwaDir)
	cred := s.exchange(t)
	id := s.taskID(t, cred)
	if err := os.WriteFile(filepath.Join(l.NiwaDir, "retask.exit.txt"), []byte("1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ reason, sentence string }{
		{"unknown-target", "niwa no longer knows this session, so it can't take messages."},
		{"brand-new", "niwa refused this request (reason: `brand-new`)."},
	} {
		doc := `{"schema":"niwa.refusal/v1","command":"retask","reason":"` + c.reason + `","detail":"no session <i>x</i>"}`
		if err := os.WriteFile(filepath.Join(l.NiwaDir, "retask.stdout.txt"), []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
		status, body := do(t, "POST", s.base+"api/tasks/"+id+"/messages", `{"text":"heron","mode":"now"}`,
			map[string]string{"Origin": s.origin, guard.CredentialHeader: cred})
		var answer struct{ Result, Reason, Sentence, Detail string }
		if err := json.Unmarshal(body, &answer); status != 200 || err != nil {
			t.Fatalf("send = %d %s", status, body)
		}
		if answer.Result != "refused" || answer.Reason != c.reason || answer.Sentence != c.sentence || answer.Detail != "no session <i>x</i>" {
			t.Fatalf("send answered %s", body)
		}
	}
}

// niwa is found only on an absolute entry of PATH: a relative entry and an
// empty one, which would both resolve against the working directory, are
// skipped, and the niwa planted there never runs.
func TestNiwaIsNeverRunFromTheWorkingDirectory(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	marker := filepath.Join(t.TempDir(), "planted-niwa-ran")
	for _, dir := range []string{work, filepath.Join(work, "bin")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		script := "#!/bin/sh\ntouch '" + marker + "'\nexit 1\n"
		if err := os.WriteFile(filepath.Join(dir, "niwa"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(work)

	s := start(t, l, "bin::"+l.NiwaDir)
	cred := s.exchange(t)
	s.taskID(t, cred)
	if _, err := os.Lstat(marker); err == nil {
		t.Fatal("a niwa in the working directory ran")
	}
	if _, err := os.Lstat(l.CallsLog()); err != nil {
		t.Fatalf("the fake niwa on the absolute entry never ran: %v", err)
	}
}

// The strace check's allow-list accepts the shapes bunki-core runs and fails
// any other niwa subcommand or flag, its parser reads argv as strace prints
// it, and the check over a whole trace fails a planted extra argument and a
// planted program: the check's self-test.
func TestStraceAllowList(t *testing.T) {
	for _, args := range [][]string{
		{"sessions", "--json"},
		{"--version"},
		{"workspace", "list", "--json"},
		{"retask", "--json", "--", "s1", "heron"},
		{"retask", "--json", "--", "s1", "two words, \"quoted\""},
		{"retask", "--json", "--interrupt", "--", "s1", "heron"},
		{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--", "fix it"},
		{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--name", "n", "--", "fix it"},
		{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--skill", "shirabe:work-on", "--", "/shirabe:work-on fix it"},
		{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--name", "n", "--skill", "shirabe:work-on", "--", "/shirabe:work-on fix it"},
		// The auto dispatch: the same four, without --interactive.
		{"dispatch", "--detach", "--json", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--", "fix it"},
		{"dispatch", "--detach", "--json", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--name", "n", "--", "fix it"},
		{"dispatch", "--detach", "--json", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--skill", "shirabe:work-on", "--", "/shirabe:work-on fix it"},
		{"dispatch", "--detach", "--json", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--name", "n", "--skill", "shirabe:work-on", "--", "/shirabe:work-on fix it"},
		{"workspace", "make", "--json", "--repo", "https://example.test/api.git", "acme", "/w/acme"},
		{"workspace", "make", "--json", "--repo", "https://example.test/api.git", "--repo", "https://example.test/web.git", "acme", "/w/acme"},
		{"workspace", "make", "--json", "--repo", "name=api,group=g,url=https://example.test/api.git", "acme", "/w/acme"},
		{"workspace", "retry", "--json", "acme", "web"},
		{"lineage", "list", "--json"},
		{"cleanup", "--json", "--", "9d8c7b6a-5f4e-4d3c-8b2a-1f0e9d8c7b6a"},
		// The allow-list guards the shape, not the type: one value that
		// doesn't start with "-" passes, "+" included.
		{"cleanup", "--json", "--", "inst+1"},
	} {
		if !niwaShapeAllowed(args) {
			t.Errorf("%q refused", args)
		}
	}
	for _, args := range [][]string{
		{"dispatch", "--json", "--", "x"},
		{"dispatch", "--detach", "--json", "--interactive", "--environment", "-", "--", "x"},
		{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--environment", "-", "--", "x"},
		{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--permission-mode", "bypassPermissions", "--environment", "-", "--", "x"},
		{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--skill", "s", "--name", "n", "--", "x"},
		{"dispatch", "--detach", "--json", "--keep-alive=false", "--dangerously-skip-permissions", "--permission-mode", "default", "--environment", "-", "--", "x"},
		{"dispatch", "--detach", "--json", "--permission-mode", "default", "--keep-alive=false", "--environment", "-", "--", "x"},
		{"dispatch", "--detach", "--interactive", "--json", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--", "x"},
		{"dispatch", "--detach", "--json", "--permission-mode", "default", "--environment", "-", "--", "x"},
		{"dispatch", "--detach", "--json", "--keep-alive=false", "--permission-mode", "bypassPermissions", "--environment", "-", "--", "x"},
		{"dispatch", "--detach", "--json", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--skill", "s", "--name", "n", "--", "x"},
		{"dispatch", "--detach", "--json", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--", "x", "--extra"},
		{"sessions", "--json", "some-session"},
		{"--version", "extra"},
		{"version"},
		{"workspace", "list"},
		{"retask", "--interrupt", "--json", "--", "s1", "heron"},
		{"retask", "--json", "s1", "heron"},
		{"retask", "--json", "--", "s1"},
		{"retask", "--json", "--", "s1", "heron", "--extra"},
		{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--name", "--", "x"},
		{"sessions"},
		{"worktree", "add"},
		{"workspace", "make", "--json", "acme", "/w/acme"},
		{"workspace", "make", "--json", "--repo", "acme", "/w/acme"},
		{"workspace", "make", "--json", "--repo", "r", "acme", "/w/acme", "extra"},
		{"workspace", "make", "--repo", "r", "acme", "/w/acme"},
		{"workspace", "destroy", "--json"},
		{"workspace", "retry", "acme", "web"},
		{"workspace", "retry", "--json", "acme"},
		{"workspace", "retry", "--json", "acme", "web", "extra"},
		{"workspace", "retry", "--json", "--workspace", "/w", "acme", "web"},
		{"lineage", "show", "--json"},
		{"lineage", "show", "--json", "s1"},
		{"lineage", "list"},
		{"lineage", "--json"},
		{"lineage", "list", "--json", "/w"},
		{"lineage", "list", "--json", "--workspace", "/w"},
		{"cleanup", "--json", "--discard-unpushed", "--", "s1"},
		{"cleanup", "--json", "--", "s1", "--discard-unpushed"},
		{"cleanup", "--discard-unpushed", "--json", "--", "s1"},
		{"cleanup", "--json", "--force", "--", "s1"},
		{"cleanup", "--json", "--", "s1", "--force"},
		{"cleanup", "--json", "--keep-session", "--", "s1"},
		{"cleanup", "--json", "--", "s1", "--keep-session"},
		{"cleanup", "--json", "--", "-s1"},
		{"cleanup", "--json", "--", "--force"},
		{"cleanup", "--json", "--"},
		{"cleanup", "--json", "--", "s1", "s2"},
		{"cleanup", "--", "s1"},
		{"cleanup", "--json", "s1"},
		{"cleanup", "--json", "-w", "/w", "--", "s1"},
		{"cleanup", "-w", "/w", "--json", "--", "s1"},
		{"workspace", "destroy", "--json"},
		{},
	} {
		if niwaShapeAllowed(args) {
			t.Errorf("%q allowed", args)
		}
	}

	line := `4242  execve("/tmp/bin/niwa", ["niwa", "retask", "--json", "--", "s1", "say \"hi\"\n"], 0xc000 /* 5 vars */) = 0`
	path, args, ok := parseExecve(line)
	if !ok || path != "/tmp/bin/niwa" || !slices.Equal(args, []string{"retask", "--json", "--", "s1", "say \"hi\"\n"}) {
		t.Fatalf("parsed %q %q %v", path, args, ok)
	}
	if _, _, ok := parseExecve(`4242  execve("/tmp/bin/niwa", ["niwa"], 0xc000 /* 5 vars */) = -1 ENOENT (No such file or directory)`); ok {
		t.Fatal("a failed execve parsed")
	}
	// Under -v strace prints the environment as an array, which is read
	// apart from argv, a "]" or ", " inside a string included.
	vline := `4242  execve("/tmp/koto-bin/koto", ["koto", "session", "a], [b"], ["HOME=/h", "X=a\", \"b"]) = 0`
	path, args, env, ok := parseExecveEnv(vline)
	if !ok || path != "/tmp/koto-bin/koto" || !slices.Equal(args, []string{"session", "a], [b"}) || !slices.Equal(env, []string{"HOME=/h", `X=a", "b`}) {
		t.Fatalf("parsed -v line as %q %q %q %v", path, args, env, ok)
	}
	if _, _, env, ok := parseExecveEnv(line); !ok || env != nil {
		t.Fatalf("a line without -v gave the environment %q, %v", env, ok)
	}

	for _, args := range [][]string{
		{"session", "list", "--execution-dir", "/w/inst-1"},
		{"session", "list", "--steps", "--execution-dir", "/w/inst-1"},
		{"decisions", "open", "--person", "owner", "--at", "anchor-7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b", "--format", "v1"},
		{"decisions", "content", "read", "--", "anchor-7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b/000000000001"},
		{"decisions", "content", "read", "--", "-s1/000000000001"},
		{"wait", "show", "--harness-session", "7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b", "--format", "v1"},
		{"wait", "show", "--harness-session", "s1_x", "--format", "v1"},
		{"session", "mode", "get", "7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b"},
		{"session", "mode", "get", "s1_x"},
		{"wait", "show", "s1", "--format", "v1"},
		{"wait", "show", "anchor-7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b", "--format", "v1"},
		{"wait", "show", "anchor-7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b-s2", "--format", "v1"},
		{"wait", "show", "a.b~c_d-e", "--format", "v1"},
		{"wait", "show", "a" + strings.Repeat("b", 255), "--format", "v1"},
		{"session", "mode", "lease", "7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b", "--holder", "bunki:225ddb44308fcb62", "--for", "120"},
		{"session", "mode", "lease", "7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b", "--holder", "bunki:225ddb44308fcb62", "--release"},
		{"session", "mode", "launch", "7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b", "--mode", "auto", "--by", "person", "--at", "2026-12-17T20:00:00.123Z", "--label", "dispatch"},
	} {
		if kotoShape(args) == "" {
			t.Errorf("koto %q refused", args)
		}
	}
	for _, args := range [][]string{
		{"next", "s1"},
		{"session", "list"},
		{"session", "list", "--execution-dir"},
		{"session", "list", "--execution-dir", "/w/inst-1", "--steps"},
		{"session", "list", "--steps=all", "--execution-dir", "/w/inst-1"},
		{"session", "list", "--steps", "--json", "--execution-dir", "/w/inst-1"},
		{"session", "list", "--steps", "--execution-dir", "/w/inst-1", "--steps"},
		{"session", "list", "--steps", "--steps", "--execution-dir", "/w/inst-1"},
		{"session", "list", "--steps"},
		{"session", "delete", "s1"},
		{"session", "list", "--execution-dir", "/w/inst-1", "--execution-dir", "/w/other"},
		{"decisions", "open", "--person", "owner", "--at", "anchor-s1", "--format", "v1", "--all"},
		{"decisions", "open", "--all", "--person", "owner", "--at", "anchor-s1", "--format", "v1"},
		{"decisions", "open", "--person", "other", "--at", "anchor-s1", "--format", "v1"},
		{"decisions", "open", "--person", "owner", "--at", "anchor-s1", "--format", "v2"},
		{"decisions", "open", "--person", "owner", "--at", "anchor-s1"},
		{"decisions", "open", "--person", "owner", "--at", "--all", "--format", "v1"},
		{"decisions", "open", "--person", "owner", "--at", "s1", "--format", "v1"},
		{"decisions", "open", "--person", "owner", "--at", "anchor-", "--format", "v1"},
		{"decisions", "open", "--person", "owner", "--at", "anchor-.x", "--format", "v1"},
		{"decisions", "open", "--person", "owner", "--at", "anchor-s1/x", "--format", "v1"},
		{"decisions", "open", "--person", "owner", "--at", "/w/inst-1", "--format", "v1"},
		{"decisions", "open", "--person", "owner", "--format", "v1"},
		{"decisions", "content", "read", "anchor-s1/000000000001"},
		{"decisions", "content", "read", "--"},
		{"decisions", "content", "read", "--", "anchor-s1"},
		{"decisions", "content", "read", "--", "--all"},
		{"decisions", "content", "read", "--", "anchor-s1/1"},
		{"decisions", "content", "read", "--", "anchor-s1/000000000001", "anchor-s1/000000000002"},
		{"decisions", "content", "read", "--all", "--", "anchor-s1/000000000001"},
		{"decisions", "content", "write", "--", "anchor-s1/000000000001"},
		{"decisions", "content", "--", "anchor-s1/000000000001"},
		{"decisions", "settle", "--person", "owner", "--at", "anchor-s1", "--format", "v1"},
		{"wait", "show", "--harness-session", "-s1", "--format", "v1"},
		{"wait", "show", "--harness-session", "_s1", "--format", "v1"},
		{"wait", "show", "--harness-session", "s1.x", "--format", "v1"},
		{"wait", "show", "--harness-session", "s1", "--format", "v1", "--dialog-text", "x"},
		{"wait", "show", "--harness-session", "s1", "--dialog-text", "x", "--format", "v1"},
		{"wait", "show", "--harness-session", "s1"},
		{"wait", "show", "--harness-session", "s1", "--format", "v2"},
		{"wait", "list", "--harness-session", "s1", "--format", "v1"},
		{"wait", "show", "-s1", "--format", "v1"},
		{"wait", "show", "1s", "--format", "v1"},
		{"wait", "show", ".s1", "--format", "v1"},
		{"wait", "show", "_s1", "--format", "v1"},
		{"wait", "show", "s1/x", "--format", "v1"},
		{"wait", "show", "s1:x", "--format", "v1"},
		{"wait", "show", "s1 x", "--format", "v1"},
		{"wait", "show", "", "--format", "v1"},
		{"wait", "show", "a" + strings.Repeat("b", 256), "--format", "v1"},
		{"wait", "show", "s1"},
		{"wait", "show", "s1", "--format"},
		{"wait", "show", "s1", "--format", "v2"},
		{"wait", "show", "s1", "--format", "v1", "--dialog-text", "x"},
		{"wait", "show", "s1", "--dialog-text", "x", "--format", "v1"},
		{"wait", "show", "--dialog-text", "x", "s1", "--format", "v1"},
		{"wait", "show", "--format", "v1"},
		{"wait", "show", "s1", "s2", "--format", "v1"},
		{"wait", "show", "s1", "--format", "v1", "s2"},
		{"wait", "list", "s1", "--format", "v1"},
		{"wait", "show", "--harness-session", "a" + strings.Repeat("b", 128), "--format", "v1"},
		{"session", "mode", "get", "-s1"},
		{"session", "mode", "get", "s1", "--caller-mode", "x"},
		{"session", "mode", "get", "s1", "--window", "w"},
		{"session", "mode", "get", "--caller-mode", "x", "s1"},
		{"session", "mode", "get", "s1.x"},
		{"session", "mode", "set", "s1"},
		{"session", "mode", "get"},
		{"session", "mode", "lease", "s1", "--holder", "bunki:225ddb44308fcb62", "--for", "60"},
		{"session", "mode", "lease", "s1", "--holder", "bunki:225ddb44308fcb62"},
		{"session", "mode", "lease", "s1", "--holder", "bunki:225ddb44308fcb62", "--for", "120", "--release"},
		{"session", "mode", "lease", "s1", "--holder", "bunki:225ddb44308fcb62", "--release", "--for", "120"},
		{"session", "mode", "lease", "s1", "--holder", "bunki:225ddb44308fcb62", "--for", "120", "--mode", "interactive"},
		{"session", "mode", "lease", "s1", "--holder", "someone", "--for", "120"},
		{"session", "mode", "lease", "s1", "--holder", "bunki:225DDB44308FCB62", "--for", "120"},
		{"session", "mode", "lease", "s1", "--holder", "bunki:225ddb44", "--for", "120"},
		{"session", "mode", "lease", "--release", "--holder", "bunki:225ddb44308fcb62", "--for", "120"},
		{"session", "mode", "lease", "-s1", "--holder", "bunki:225ddb44308fcb62", "--for", "120"},
		{"session", "mode", "lease", "s1", "--for", "120"},
		{"session", "mode", "set", "s1", "--mode", "interactive"},
		{"session", "mode", "activity", "s1"},
		{"session", "mode", "launch", "s1", "--by", "agent"},
		{"session", "mode", "launch", "s1", "--mode", "auto", "--by", "person", "--at", "2026-12-17T20:00:00.123Z", "--label", "dispatch", "--force"},
		{"session", "mode", "launch", "--force", "s1", "--mode", "auto", "--by", "person", "--at", "2026-12-17T20:00:00.123Z", "--label", "dispatch"},
		{"session", "mode", "launch", "s1", "--mode", "interactive", "--by", "person", "--at", "2026-12-17T20:00:00.123Z", "--label", "dispatch"},
		{"session", "mode", "launch", "s1", "--mode", "auto", "--by", "agent", "--at", "2026-12-17T20:00:00.123Z", "--label", "dispatch"},
		{"session", "mode", "launch", "s1", "--mode", "auto", "--by", "person", "--at", "2026-12-17T20:00:00.123Z", "--label", "resume"},
		{"session", "mode", "launch", "s1", "--mode", "auto", "--by", "person", "--label", "dispatch"},
		{"session", "mode", "launch", "s1", "--mode", "auto", "--by", "person", "--at", "now", "--label", "dispatch"},
		{"session", "mode", "launch", "s1", "--mode", "auto", "--by", "person", "--at", "2026-12-17T20:00:00Z", "--label", "dispatch"},
		{"session", "mode", "launch", "s1", "--mode", "auto", "--by", "person", "--at", "2026-12-17T15:00:00.123-05:00", "--label", "dispatch"},
		{"session", "mode", "launch", "-s1", "--mode", "auto", "--by", "person", "--at", "2026-12-17T20:00:00.123Z", "--label", "dispatch"},
		{"session", "mode", "launch", "s1", "--by", "person", "--mode", "auto", "--at", "2026-12-17T20:00:00.123Z", "--label", "dispatch"},
		{"sessions", "--json"},
		{},
	} {
		if kotoShape(args) != "" {
			t.Errorf("koto %q allowed", args)
		}
	}

	const bin, niwa, koto = "/tmp/bin/bunki-core", "/tmp/bin/niwa", "/tmp/koto-bin/koto"
	rule := traceRule{bin: bin, niwa: niwa, koto: koto, hookSock: "/tmp/data/hook.sock", port: "0"}
	clean := strings.Join([]string{
		`100   execve("/tmp/bin/bunki-core", ["bunki-core", "--port", "0"], 0xc000 /* 5 vars */) = 0`,
		`101   execve("/tmp/bin/niwa", ["niwa", "--version"], 0xc000 /* 5 vars */) = 0`,
		`102   execve("/tmp/bin/niwa", ["niwa", "sessions", "--json"], 0xc000 /* 5 vars */) = 0`,
		`103   execve("/tmp/bin/niwa", ["niwa", "workspace", "list", "--json"], 0xc000 /* 5 vars */) = 0`,
		`104   execve("/tmp/bin/niwa", ["niwa", "dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--", "fix it"], 0xc000 /* 5 vars */) = 0`,
		`105   execve("/tmp/bin/niwa", ["niwa", "retask", "--json", "--interrupt", "--", "s1", "heron"], 0xc000 /* 5 vars */) = 0`,
		`106   execve("/tmp/bin/niwa", ["niwa", "workspace", "make", "--json", "--repo", "https://example.test/api.git", "acme", "/w/acme"], 0xc000 /* 5 vars */) = 0`,
		`107   execve("/tmp/bin/niwa", ["niwa", "workspace", "retry", "--json", "acme", "web"], 0xc000 /* 5 vars */) = 0`,
		`108   execve("/tmp/koto-bin/koto", ["koto", "session", "list", "--execution-dir", "/w/inst-1"], 0xc000 /* 5 vars */) = 0`,
		`109   execve("/tmp/koto-bin/koto", ["koto", "session", "list", "--steps", "--execution-dir", "/w/inst-1"], 0xc000 /* 5 vars */) = 0`,
		`113   execve("/tmp/koto-bin/koto", ["koto", "decisions", "open", "--person", "owner", "--at", "anchor-s1", "--format", "v1"], 0xc000 /* 5 vars */) = 0`,
		`120   execve("/tmp/koto-bin/koto", ["koto", "decisions", "content", "read", "--", "anchor-s1/000000000001"], 0xc000 /* 5 vars */) = 0`,
		`114   execve("/tmp/koto-bin/koto", ["koto", "session", "mode", "lease", "s1", "--holder", "bunki:225ddb44308fcb62", "--for", "120"], ["HOME=/h", "PATH=/tmp/koto-bin", "KOTO_SESSION_BACKEND=local"]) = 0`,
		`115   execve("/tmp/koto-bin/koto", ["koto", "session", "mode", "lease", "s1", "--holder", "bunki:225ddb44308fcb62", "--release"], ["HOME=/h", "PATH=/tmp/koto-bin", "KOTO_SESSION_BACKEND=local"]) = 0`,
		`117   execve("/tmp/koto-bin/koto", ["koto", "wait", "show", "--harness-session", "s1", "--format", "v1"], 0xc000 /* 5 vars */) = 0`,
		`118   execve("/tmp/koto-bin/koto", ["koto", "wait", "show", "anchor-s1", "--format", "v1"], 0xc000 /* 5 vars */) = 0`,
		`119   execve("/tmp/koto-bin/koto", ["koto", "session", "mode", "get", "s1"], 0xc000 /* 5 vars */) = 0`,
		`121   execve("/tmp/koto-bin/koto", ["koto", "decisions", "history", "--", "anchor-s1/000000000001"], ["HOME=/h", "KOTO_SESSION_BACKEND=local"]) = 0`,
		`122   execve("/tmp/koto-bin/koto", ["koto", "decisions", "answer", "--program", "bunki", "--by", "person:owner", "--option=Yes", "--", "anchor-s1", "000000000001"], ["HOME=/h", "KOTO_SESSION_BACKEND=cloud", "KOTO_SESSION_CLOUD_BUCKET=b"]) = 0`,
		`111   execve("/tmp/bin/niwa", ["niwa", "lineage", "list", "--json"], 0xc000 /* 5 vars */) = 0`,
		`112   execve("/tmp/bin/niwa", ["niwa", "cleanup", "--json", "--", "9d8c7b6a-5f4e-4d3c-8b2a-1f0e9d8c7b6a"], 0xc000 /* 5 vars */) = 0`,
	}, "\n")
	problems, cleanShapes := traceProblems(clean, rule)
	if len(problems) != 0 || len(cleanShapes) != 20 {
		t.Fatalf("a clean trace gave %q, shapes %q, want no problems and the nine niwa shapes and koto's eleven", problems, cleanShapes)
	}
	// The every-shape-seen rule: the clean trace runs every shape but the
	// two not yet called, which passes; a trace that also runs either of
	// those, or leaves out another shape, fails.
	if p := shapesSeenProblems(cleanShapes); len(p) != 0 {
		t.Fatalf("the clean trace's shapes gave %q, want no problems", p)
	}
	if !slices.Equal(notYetCalled, []string{autoDispatchShape, launchShape}) {
		t.Fatalf("the shapes not yet called are %q, want the auto dispatch and the auto launch", notYetCalled)
	}
	launchLine := `116   execve("/tmp/koto-bin/koto", ["koto", "session", "mode", "launch", "s1", "--mode", "auto", "--by", "person", "--at", "2026-12-17T20:00:00.123Z", "--label", "dispatch"], ["HOME=/h", "PATH=/tmp/koto-bin", "KOTO_SESSION_BACKEND=local"]) = 0`
	autoDispatchLine := `116   execve("/tmp/bin/niwa", ["niwa", "dispatch", "--detach", "--json", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--", "fix it"], 0xc000 /* 5 vars */) = 0`
	for name, extra := range map[string]string{"the auto launch": launchLine, "the auto dispatch": autoDispatchLine} {
		problems, shapes := traceProblems(clean+"\n"+extra, rule)
		if len(problems) != 0 {
			t.Errorf("%s is refused by the allow-list: %q", name, problems)
		}
		if p := shapesSeenProblems(shapes); len(p) != 1 {
			t.Errorf("a run of %s gave %q from the every-shape-seen rule, want one problem", name, p)
		} else {
			t.Logf("ran %s: %s", name, p[0])
		}
	}
	for _, drop := range []string{"cleanup --json -- <session-id>", leaseShape, needsShape, contentShape, historyShape, answerShape, waitShape, nameWaitShape, modeShape} {
		kept := slices.DeleteFunc(slices.Clone(cleanShapes), func(s string) bool { return s == drop })
		if p := shapesSeenProblems(kept); len(p) != 1 {
			t.Errorf("a run without %q gave %q from the every-shape-seen rule, want one problem", drop, p)
		}
	}
	// A call strace split around another thread's call is read whole: the
	// make passes, and a split start of another program is still caught.
	split := strings.Join([]string{
		clean,
		`107   execve("/tmp/bin/niwa", ["niwa", "workspace", "make", "--json", "--repo", "r", "acme", "/w/acme"], 0xc000 /* 5 vars */ <unfinished ...>`,
		`108   execve("/tmp/bin/niwa", ["niwa", "sessions", "--json"], 0xc000 /* 5 vars */) = 0`,
		`107   <... execve resumed>)            = 0`,
	}, "\n")
	if problems, shapes := traceProblems(split, rule); len(problems) != 0 || len(shapes) != 20 {
		t.Fatalf("a trace with a split execve gave %q, shapes %q", problems, shapes)
	}
	if problems, _ := traceProblems(clean+"\n"+`109   execve("/bin/sh", ["sh"], 0xc000 /* 5 vars */ <unfinished ...>`+"\n"+`109   <... execve resumed>) = 0`, rule); len(problems) == 0 {
		t.Fatal("a split start of /bin/sh went uncaught")
	}
	for name, planted := range map[string]string{
		"an extra argument":                      `106   execve("/tmp/bin/niwa", ["niwa", "retask", "--json", "--", "s1", "heron", "--extra"], 0xc000 /* 5 vars */) = 0`,
		"another program":                        `106   execve("/bin/sh", ["sh", "-c", "niwa"], 0xc000 /* 5 vars */) = 0`,
		"lineage show":                           `108   execve("/tmp/bin/niwa", ["niwa", "lineage", "show", "--json", "s1"], 0xc000 /* 5 vars */) = 0`,
		"a lineage list without --json":          `108   execve("/tmp/bin/niwa", ["niwa", "lineage", "list"], 0xc000 /* 5 vars */) = 0`,
		"workspace destroy":                      `108   execve("/tmp/bin/niwa", ["niwa", "workspace", "destroy", "--json", "acme"], 0xc000 /* 5 vars */) = 0`,
		"a cleanup that discards unpushed work":  `108   execve("/tmp/bin/niwa", ["niwa", "cleanup", "--json", "--discard-unpushed", "--", "s1"], 0xc000 /* 5 vars */) = 0`,
		"a cleanup of a dash-led value":          `108   execve("/tmp/bin/niwa", ["niwa", "cleanup", "--json", "--", "-s1"], 0xc000 /* 5 vars */) = 0`,
		"a make with an extra argument":          `108   execve("/tmp/bin/niwa", ["niwa", "workspace", "make", "--json", "--repo", "https://example.test/api.git", "acme", "/w/acme", "--force"], 0xc000 /* 5 vars */) = 0`,
		"koto next":                              `109   execve("/tmp/koto-bin/koto", ["koto", "next", "s1"], 0xc000 /* 5 vars */) = 0`,
		"koto's listing with an extra argument":  `109   execve("/tmp/koto-bin/koto", ["koto", "session", "list", "--execution-dir", "/w/inst-1", "--steps"], 0xc000 /* 5 vars */) = 0`,
		"koto's steps listing given a value":     `109   execve("/tmp/koto-bin/koto", ["koto", "session", "list", "--steps=all", "--execution-dir", "/w/inst-1"], 0xc000 /* 5 vars */) = 0`,
		"koto's steps listing with a flag more":  `109   execve("/tmp/koto-bin/koto", ["koto", "session", "list", "--steps", "--json", "--execution-dir", "/w/inst-1"], 0xc000 /* 5 vars */) = 0`,
		"koto's needs read with a flag more":     `109   execve("/tmp/koto-bin/koto", ["koto", "decisions", "open", "--person", "owner", "--at", "anchor-s1", "--format", "v1", "--all"], 0xc000 /* 5 vars */) = 0`,
		"koto's needs read for another person":   `109   execve("/tmp/koto-bin/koto", ["koto", "decisions", "open", "--person", "other", "--at", "anchor-s1", "--format", "v1"], 0xc000 /* 5 vars */) = 0`,
		"koto's needs read at a flag":            `109   execve("/tmp/koto-bin/koto", ["koto", "decisions", "open", "--person", "owner", "--at", "--all", "--format", "v1"], 0xc000 /* 5 vars */) = 0`,
		"koto's needs read at a non-anchor":      `109   execve("/tmp/koto-bin/koto", ["koto", "decisions", "open", "--person", "owner", "--at", "s1", "--format", "v1"], 0xc000 /* 5 vars */) = 0`,
		"koto's content read of a non-need":      `109   execve("/tmp/koto-bin/koto", ["koto", "decisions", "content", "read", "--", "anchor-s1"], 0xc000 /* 5 vars */) = 0`,
		"koto's content written":                 `109   execve("/tmp/koto-bin/koto", ["koto", "decisions", "content", "write", "--", "anchor-s1/000000000001"], 0xc000 /* 5 vars */) = 0`,
		"koto's shape under niwa's name":         `109   execve("/tmp/bin/niwa", ["niwa", "session", "list", "--execution-dir", "/w/inst-1"], 0xc000 /* 5 vars */) = 0`,
		"niwa's shape under koto's name":         `109   execve("/tmp/koto-bin/koto", ["koto", "sessions", "--json"], 0xc000 /* 5 vars */) = 0`,
		"koto from another folder":               `109   execve("/tmp/inst/koto", ["koto", "session", "list", "--execution-dir", "/w/inst-1"], 0xc000 /* 5 vars */) = 0`,
		"koto session mode set":                  `109   execve("/tmp/koto-bin/koto", ["koto", "session", "mode", "set", "s1", "--mode", "interactive"], 0xc000 /* 5 vars */) = 0`,
		"koto session mode activity":             `109   execve("/tmp/koto-bin/koto", ["koto", "session", "mode", "activity", "s1"], 0xc000 /* 5 vars */) = 0`,
		"a lease for 60 seconds":                 `109   execve("/tmp/koto-bin/koto", ["koto", "session", "mode", "lease", "s1", "--holder", "bunki:225ddb44308fcb62", "--for", "60"], 0xc000 /* 5 vars */) = 0`,
		"a lease under another holder":           `109   execve("/tmp/koto-bin/koto", ["koto", "session", "mode", "lease", "s1", "--holder", "someone", "--for", "120"], 0xc000 /* 5 vars */) = 0`,
		"a lease with the harness's session id":  `109   execve("/tmp/koto-bin/koto", ["koto", "session", "mode", "lease", "s1", "--holder", "bunki:225ddb44308fcb62", "--for", "120"], ["HOME=/h", "CLAUDE_CODE_SESSION_ID=abc", "KOTO_SESSION_BACKEND=local"]) = 0`,
		"a launch with the harness's session id": `109   execve("/tmp/koto-bin/koto", ["koto", "session", "mode", "launch", "s1", "--mode", "auto", "--by", "person", "--at", "2026-12-17T20:00:00.123Z", "--label", "dispatch"], ["HOME=/h", "CLAUDE_CODE_SESSION_ID=abc", "KOTO_SESSION_BACKEND=local"]) = 0`,
		"a launch by the agent":                  `109   execve("/tmp/koto-bin/koto", ["koto", "session", "mode", "launch", "s1", "--mode", "auto", "--by", "agent", "--at", "2026-12-17T20:00:00.123Z", "--label", "dispatch"], ["HOME=/h", "KOTO_SESSION_BACKEND=local"]) = 0`,
		"an auto dispatch in bypass mode":        `108   execve("/tmp/bin/niwa", ["niwa", "dispatch", "--detach", "--json", "--keep-alive=false", "--permission-mode", "bypassPermissions", "--environment", "-", "--", "x"], 0xc000 /* 5 vars */) = 0`,
		"a release under an anchor":              `109   execve("/tmp/koto-bin/koto", ["koto", "session", "mode", "lease", "s1", "--holder", "bunki:225ddb44308fcb62", "--release"], ["HOME=/h", "KOTO_ANCHOR=anchor-x", "KOTO_SESSION_BACKEND=local"]) = 0`,
		"a listing with a session id":            `109   execve("/tmp/koto-bin/koto", ["koto", "session", "list", "--execution-dir", "/w/inst-1"], ["HOME=/h", "KOTO_SESSION_ID=s2", "KOTO_SESSION_BACKEND=local"]) = 0`,
		"a history read with store settings":     `109   execve("/tmp/koto-bin/koto", ["koto", "decisions", "history", "--", "anchor-s1/000000000001"], ["HOME=/h", "KOTO_SESSION_BACKEND=cloud"]) = 0`,
		"a history read with a flag more":        `109   execve("/tmp/koto-bin/koto", ["koto", "decisions", "history", "--all", "--", "anchor-s1/000000000001"], 0xc000 /* 5 vars */) = 0`,
		"an answer on the local backend":         `109   execve("/tmp/koto-bin/koto", ["koto", "decisions", "answer", "--program", "bunki", "--by", "person:owner", "--option=Yes", "--", "anchor-s1", "000000000001"], ["HOME=/h", "KOTO_SESSION_BACKEND=local"]) = 0`,
		"an answer with another session setting": `109   execve("/tmp/koto-bin/koto", ["koto", "decisions", "answer", "--program", "bunki", "--by", "person:owner", "--option=Yes", "--", "anchor-s1", "000000000001"], ["HOME=/h", "KOTO_SESSION_BACKEND=cloud", "KOTO_SESSION_CLOUD_BUCKET=b", "KOTO_SESSION_ID=s2"]) = 0`,
		"an answer under an anchor":              `109   execve("/tmp/koto-bin/koto", ["koto", "decisions", "answer", "--program", "bunki", "--by", "person:owner", "--option=Yes", "--", "anchor-s1", "000000000001"], ["HOME=/h", "KOTO_SESSION_BACKEND=cloud", "KOTO_SESSION_CLOUD_BUCKET=b", "KOTO_ANCHOR=anchor-x"]) = 0`,
		"an answer of the person's own words":    `109   execve("/tmp/koto-bin/koto", ["koto", "decisions", "answer", "--program", "bunki", "--by", "person:owner", "--text=Yes", "--", "anchor-s1", "000000000001"], 0xc000 /* 5 vars */) = 0`,
		"an answer with its option apart":        `109   execve("/tmp/koto-bin/koto", ["koto", "decisions", "answer", "--program", "bunki", "--by", "person:owner", "--option", "Yes", "--", "anchor-s1", "000000000001"], 0xc000 /* 5 vars */) = 0`,
		"an answer as another program":           `109   execve("/tmp/koto-bin/koto", ["koto", "decisions", "answer", "--program", "other", "--by", "person:owner", "--option=Yes", "--", "anchor-s1", "000000000001"], 0xc000 /* 5 vars */) = 0`,
		"an answer by another":                   `109   execve("/tmp/koto-bin/koto", ["koto", "decisions", "answer", "--program", "bunki", "--by", "agent", "--option=Yes", "--", "anchor-s1", "000000000001"], 0xc000 /* 5 vars */) = 0`,
		"koto on the cloud backend":              `109   execve("/tmp/koto-bin/koto", ["koto", "session", "list", "--execution-dir", "/w/inst-1"], ["HOME=/h", "KOTO_SESSION_BACKEND=cloud"]) = 0`,
	} {
		problems, _ := traceProblems(clean+"\n"+planted, rule)
		if len(problems) != 1 {
			t.Errorf("planted %s: the check reported %q, want one problem", name, problems)
			continue
		}
		t.Logf("planted %s: %s", name, problems[0])
	}

	// The network rule. A run's own threads: the hook socket's bind and
	// listen, the page's on 127.0.0.1, Go's IPv6 probes, a thread the core
	// made, and niwa, started from a vfork the core made, with a thread of
	// its own, which may connect, bind and listen as it likes.
	network := strings.Join([]string{
		clean,
		`100   clone(child_stack=0x1, flags=CLONE_VM|CLONE_FS|CLONE_FILES|CLONE_SIGHAND|CLONE_THREAD|CLONE_SYSVSEM|CLONE_SETTLS, tls=0x2) = 110`,
		`110   socket(AF_UNIX, SOCK_STREAM|SOCK_CLOEXEC|SOCK_NONBLOCK, 0) = 7`,
		`110   bind(7, {sa_family=AF_UNIX, sun_path="/tmp/data/hook.sock"}, 21) = 0`,
		`110   listen(7, 4096)                 = 0`,
		`110   socket(AF_INET6, SOCK_STREAM|SOCK_CLOEXEC|SOCK_NONBLOCK, IPPROTO_TCP) = 8`,
		`110   bind(8, {sa_family=AF_INET6, sin6_port=htons(0), sin6_flowinfo=htonl(0), inet_pton(AF_INET6, "::1", &sin6_addr), sin6_scope_id=0}, 28) = 0`,
		`110   socket(AF_INET6, SOCK_STREAM|SOCK_CLOEXEC|SOCK_NONBLOCK, IPPROTO_TCP) = 9`,
		`110   bind(9, {sa_family=AF_INET6, sin6_port=htons(0), sin6_flowinfo=htonl(0), inet_pton(AF_INET6, "::ffff:127.0.0.1", &sin6_addr), sin6_scope_id=0}, 28) = 0`,
		`110   socket(AF_INET, SOCK_STREAM|SOCK_CLOEXEC|SOCK_NONBLOCK, IPPROTO_IP) = 8`,
		`110   bind(8, {sa_family=AF_INET, sin_port=htons(0), sin_addr=inet_addr("127.0.0.1")}, 16) = 0`,
		`110   listen(8, 4096 <unfinished ...>`,
		`100   clone(child_stack=NULL, flags=CLONE_VM|CLONE_VFORK|SIGCHLD <unfinished ...>`,
		`120   execve("/tmp/bin/niwa", ["niwa", "sessions", "--json"], 0xc000 /* 5 vars */) = 0`,
		`110   <... listen resumed>)           = 0`,
		`100   <... clone resumed>)            = 120`,
		`120   clone(child_stack=0x3, flags=CLONE_VM|CLONE_FS|CLONE_FILES|CLONE_SIGHAND|CLONE_THREAD|CLONE_SYSVSEM|CLONE_SETTLS, tls=0x4) = 121`,
		`121   connect(3, {sa_family=AF_INET, sin_port=htons(443), sin_addr=inet_addr("93.184.216.34")}, 16) = 0`,
		`120   bind(4, {sa_family=AF_INET, sin_port=htons(0), sin_addr=inet_addr("0.0.0.0")}, 16) = 0`,
		`120   listen(4, 128)                  = 0`,
	}, "\n")
	if problems, shapes := traceProblems(network, rule); len(problems) != 0 || len(shapes) != 20 {
		t.Fatalf("a run's own binds and listens, and niwa's connects, gave %q, shapes %q, want no problems", problems, shapes)
	}
	for name, planted := range map[string]string{
		"a connect to an outside address": `110   connect(11, {sa_family=AF_INET, sin_port=htons(443), sin_addr=inet_addr("93.184.216.34")}, 16) = 0`,
		"a connect in progress":           `100   connect(11, {sa_family=AF_INET6, sin6_port=htons(443), sin6_flowinfo=htonl(0), inet_pton(AF_INET6, "2606:2800::1", &sin6_addr), sin6_scope_id=0}, 28) = -1 EINPROGRESS (Operation now in progress)`,
		"a connect to the hook socket":    `100   connect(11, {sa_family=AF_UNIX, sun_path="/tmp/data/hook.sock"}, 21) = 0`,
		"a connect split around another thread's call": "110   connect(11, {sa_family=AF_INET, sin_port=htons(80), sin_addr=inet_addr(\"10.0.0.1\")}, 16 <unfinished ...>\n" +
			`120   execve("/tmp/bin/niwa", ["niwa", "sessions", "--json"], 0xc000 /* 5 vars */) = 0` + "\n" +
			`110   <... connect resumed>)          = 0`,
		"a bind to another unix socket":  `110   bind(11, {sa_family=AF_UNIX, sun_path="/tmp/other.sock"}, 17) = 0`,
		"a bind to every address":        `110   bind(11, {sa_family=AF_INET, sin_port=htons(0), sin_addr=inet_addr("0.0.0.0")}, 16) = 0`,
		"a listen on an fd never bound":  "110   socket(AF_INET, SOCK_STREAM, IPPROTO_IP) = 12\n110   listen(12, 128) = 0",
		"a listen on Go's probe address": "110   socket(AF_INET6, SOCK_STREAM, IPPROTO_TCP) = 13\n" + `110   bind(13, {sa_family=AF_INET6, sin6_port=htons(0), sin6_flowinfo=htonl(0), inet_pton(AF_INET6, "::1", &sin6_addr), sin6_scope_id=0}, 28) = 0` + "\n110   listen(13, 128) = 0",
		"a listen on a reused fd":        "110   socket(AF_INET, SOCK_STREAM, IPPROTO_IP) = 8\n110   listen(8, 128) = 0",
		"a connect by a vfork child before it runs niwa": `100   clone(child_stack=NULL, flags=CLONE_VM|CLONE_VFORK|SIGCHLD) = 130` + "\n" +
			`130   connect(5, {sa_family=AF_INET, sin_port=htons(53), sin_addr=inet_addr("8.8.8.8")}, 16) = 0`,
	} {
		problems, _ := traceProblems(network+"\n"+planted, rule)
		if len(problems) != 1 {
			t.Errorf("planted %s: the check reported %q, want one problem", name, problems)
			continue
		}
		t.Logf("planted %s: %s", name, problems[0])
	}
}
