package niwarun

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestEnvKeepsOnlyAllowedVariablesAndUsesTheSearchPath(t *testing.T) {
	in := []string{
		"PATH=/bin:relative",
		"HOME=/home/dev",
		"USER=dev",
		"LOGNAME=dev",
		"TMPDIR=/t",
		"LANG=C.UTF-8",
		"LC_ALL=C",
		"XDG_CONFIG_HOME=/c",
		"XDG_RUNTIME_DIR=/r",
		"CLAUDE_CONFIG_DIR=/claude",
		"ANTHROPIC_API_KEY=secret",
		"PATHX=/nope",
		"broken",
	}
	got := Env(in, []string{"/opt/niwa/bin", "/usr/bin"})
	want := []string{
		"PATH=/opt/niwa/bin:/usr/bin",
		"HOME=/home/dev",
		"USER=dev",
		"LOGNAME=dev",
		"TMPDIR=/t",
		"LANG=C.UTF-8",
		"LC_ALL=C",
		"XDG_CONFIG_HOME=/c",
		"XDG_RUNTIME_DIR=/r",
		"CLAUDE_CONFIG_DIR=/claude",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Env = %q, want %q", got, want)
	}
}

// fakeNiwa writes a shell-script niwa to a new directory and returns it.
func fakeNiwa(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "niwa"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestSessionsReturnsOutputAndExitCode(t *testing.T) {
	r := Runner{SearchPath: []string{fakeNiwa(t, "printf '%s\\n' \"$*\"\nexit 3\n"), "/bin"}}
	res, err := r.Sessions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(res.Stdout)); got != "sessions --json" {
		t.Fatalf("niwa saw arguments %q, want %q", got, "sessions --json")
	}
	if res.ExitCode != 3 {
		t.Fatalf("exit code %d, want 3", res.ExitCode)
	}
}

func TestSessionsReportsAMissingNiwa(t *testing.T) {
	r := Runner{SearchPath: []string{t.TempDir()}}
	if _, err := r.Sessions(context.Background()); err == nil {
		t.Fatal("Sessions succeeded with no niwa on the search path")
	}
}

func TestNiwaIsNeverFoundRelativeToTheWorkingDirectory(t *testing.T) {
	work := t.TempDir()
	for _, d := range []string{work, filepath.Join(work, "bin")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "niwa"), []byte("#!/bin/sh\necho planted\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(work)
	r := Runner{SearchPath: []string{"bin", "", "."}}
	if _, err := r.Sessions(context.Background()); err != ErrNotFound {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	r.SearchPath = append(r.SearchPath, fakeNiwa(t, "echo real\n"))
	res, err := r.Sessions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(res.Stdout)); got != "real" {
		t.Fatalf("ran the niwa that printed %q, want the one on the absolute entry", got)
	}
}

func TestRetaskRunsFromTheWorkspaceWithTheFixedShape(t *testing.T) {
	// niwa runs in the workspace, so it leaves its notes there.
	dir := fakeNiwa(t, `pwd > cwd
for a in "$@"; do printf '%s\n' "$a"; done > args
echo '{"schema":"niwa.retask/v1","session":{},"stopped_first":false,"open_ask":false,"declined":[{"tool":"Bash","label":"waiting"}]}'
`)
	ws := t.TempDir()
	target, _ := NewTarget("sess-1")
	prompt, _ := NewPrompt("--interrupt heron")
	got := Runner{SearchPath: []string{dir}}.Retask(context.Background(), ws, target, prompt)
	if got.Outcome != Delivered || len(got.Declined) != 1 || got.Declined[0].Tool != "Bash" {
		t.Fatalf("answer = %+v", got)
	}
	args, _ := os.ReadFile(filepath.Join(ws, "args"))
	if want := "retask\n--json\n--\nsess-1\n--interrupt heron\n"; string(args) != want {
		t.Fatalf("args = %q, want %q", args, want)
	}
	cwd, _ := os.ReadFile(filepath.Join(ws, "cwd"))
	resolved, _ := filepath.EvalSymlinks(ws)
	if got := strings.TrimSpace(string(cwd)); got != ws && got != resolved {
		t.Fatalf("niwa ran in %q, want %q", got, ws)
	}
}

func TestRetaskInterruptAddsTheFlagBeforeTheTarget(t *testing.T) {
	dir := fakeNiwa(t, `for a in "$@"; do printf '%s\n' "$a"; done > args
echo '{"schema":"niwa.retask/v1","session":{},"stopped_first":true,"open_ask":false,"declined":[]}'
`)
	ws := t.TempDir()
	target, _ := NewTarget("sess-1")
	prompt, _ := NewPrompt("heron")
	got := Runner{SearchPath: []string{dir}}.RetaskInterrupt(context.Background(), ws, target, prompt)
	if got.Outcome != Delivered {
		t.Fatalf("answer = %+v", got)
	}
	args, _ := os.ReadFile(filepath.Join(ws, "args"))
	if want := "retask\n--json\n--interrupt\n--\nsess-1\nheron\n"; string(args) != want {
		t.Fatalf("args = %q, want %q", args, want)
	}
	if got := (Runner{SearchPath: []string{dir}}).RetaskInterrupt(context.Background(), "relative", target, prompt); got.Outcome != Unreadable {
		t.Fatalf("a relative directory = %+v, want unreadable", got)
	}
}

func TestReadRetask(t *testing.T) {
	cases := []struct {
		name string
		out  string
		exit int
		want Answer
	}{
		{"delivered", `{"schema":"niwa.retask/v1","stopped_first":true}`, 0, Answer{Outcome: Delivered}},
		{"refused", `{"schema":"niwa.refusal/v1","reason":"unknown-target","detail":"no worker <b>x</b>"}`, 1,
			Answer{Outcome: Refused, Reason: "unknown-target", Detail: "no worker <b>x</b>"}},
		{"refusal with a malformed reason", `{"schema":"niwa.refusal/v1","reason":"Not A Word"}`, 1, Answer{Outcome: Unreadable}},
		{"refusal with no reason", `{"schema":"niwa.refusal/v1"}`, 1, Answer{Outcome: Unreadable}},
		{"retask document on a failing exit", `{"schema":"niwa.retask/v1"}`, 1, Answer{Outcome: Unreadable}},
		{"other schema", `{"schema":"niwa.dispatch/v1"}`, 0, Answer{Outcome: Unreadable}},
		{"no document", ``, 0, Answer{Outcome: Unreadable}},
		{"text", `delivered`, 0, Answer{Outcome: Unreadable}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := readRetask(Result{Stdout: []byte(c.out), ExitCode: c.exit})
			if got.Outcome != c.want.Outcome || got.Reason != c.want.Reason || got.Detail != c.want.Detail {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestRetaskWithNoNiwaIsUnreadable(t *testing.T) {
	target, _ := NewTarget("s1")
	prompt, _ := NewPrompt("hi")
	if got := (Runner{}).Retask(context.Background(), "/", target, prompt); got.Outcome != Unreadable {
		t.Fatalf("got %+v", got)
	}
}

// Cancelling the caller's context, as bunki-core does to the runs left at
// the end of its shutdown grace, kills niwa's whole process group well
// before the retask's own time limit, and the answer is unreadable.
func TestCancelledRetaskKillsTheProcessGroup(t *testing.T) {
	ws := t.TempDir()
	// niwa starts a child that would outlive it, notes both pids, and
	// waits.
	dir := fakeNiwa(t, `sleep 60 &
echo $! > child.tmp && mv child.tmp child
echo $$ > niwa.tmp && mv niwa.tmp niwa
wait
`)
	target, _ := NewTarget("s1")
	prompt, _ := NewPrompt("hi")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	answered := make(chan Answer, 1)
	go func() { answered <- Runner{SearchPath: []string{dir, "/bin"}}.Retask(ctx, ws, target, prompt) }()

	pid := func(name string) int {
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			if b, err := os.ReadFile(filepath.Join(ws, name)); err == nil {
				if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
					return n
				}
			}
		}
		t.Fatalf("niwa didn't write %s", name)
		return 0
	}
	niwa, child := pid("niwa"), pid("child")
	cancelled := time.Now()
	cancel()
	select {
	case got := <-answered:
		if got.Outcome != Unreadable {
			t.Fatalf("a cancelled retask got %+v, want unreadable", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the retask didn't return within 5 seconds of being cancelled")
	}
	for _, p := range []int{niwa, child} {
		for syscall.Kill(p, 0) == nil {
			if time.Since(cancelled) > 5*time.Second {
				t.Fatalf("process %d still running 5 seconds after the cancel", p)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

func TestRetaskRefusesUnvalidatedValues(t *testing.T) {
	prompt, _ := NewPrompt("hi")
	marker := filepath.Join(t.TempDir(), "ran")
	r := Runner{SearchPath: []string{fakeNiwa(t, "touch '"+marker+"'\n")}}
	if got := r.Retask(context.Background(), "/", Target{}, prompt); got.Outcome != Unreadable {
		t.Fatalf("an empty target got %+v", got)
	}
	target, _ := NewTarget("s1")
	if got := r.Retask(context.Background(), "relative", target, prompt); got.Outcome != Unreadable {
		t.Fatalf("a relative directory got %+v", got)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("niwa ran")
	}
}

func TestNewTargetAndPrompt(t *testing.T) {
	for _, s := range []string{"", "a b", "../x", "a..b", "-rf", strings.Repeat("a", 129)} {
		if s == "-rf" {
			// A token may start with a dash: it always follows "--".
			continue
		}
		if _, err := NewTarget(s); err == nil {
			t.Errorf("NewTarget(%q) passed", s)
		}
	}
	for _, s := range []string{"", "   \n", "a\x00b", string([]byte{0xff}), strings.Repeat("a", MaxPrompt+1)} {
		if _, err := NewPrompt(s); err == nil {
			t.Errorf("NewPrompt(%q) passed", s)
		}
	}
	if _, err := NewPrompt("heron"); err != nil {
		t.Error(err)
	}
}

func TestClipKeepsRunesWhole(t *testing.T) {
	if got := clip("aé", 2); got != "a" {
		t.Fatalf("clip = %q", got)
	}
}

func TestCappedBufferNotesOverflow(t *testing.T) {
	b := &cappedBuffer{max: 4}
	if n, err := b.Write([]byte("abc")); n != 3 || err != nil {
		t.Fatalf("Write = %d, %v", n, err)
	}
	if b.over {
		t.Fatal("over set before the cap")
	}
	if n, err := b.Write([]byte("def")); n != 3 || err != nil {
		t.Fatalf("Write = %d, %v", n, err)
	}
	if !b.over || string(b.buf) != "abcd" {
		t.Fatalf("buf=%q over=%v, want %q and true", b.buf, b.over, "abcd")
	}
}

func mustRemoveArgs(t *testing.T, root, id string) (Folder, SessionID) {
	t.Helper()
	f, err := NewFolder(root)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSessionID(id)
	if err != nil {
		t.Fatal(err)
	}
	return f, s
}

// Remove runs exactly `cleanup --json -- <id>` from the workspace root, and
// reads niwa's removal document as removed.
func TestRemoveRunsFromTheWorkspaceRootWithTheFixedShape(t *testing.T) {
	dir := fakeNiwa(t, `pwd > cwd
for a in "$@"; do printf '%s\n' "$a"; done > args
echo '{"schema":"niwa.cleanup/v1","records":[{"outcome":"already-gone"}]}'
`)
	ws := t.TempDir()
	const id = "9d8c7b6a-5f4e-4d3c-8b2a-1f0e9d8c7b6a"
	root, sid := mustRemoveArgs(t, ws, id)
	got := Runner{SearchPath: []string{dir}}.Remove(context.Background(), root, sid)
	if got.Outcome != Removed {
		t.Fatalf("answer = %+v, want removed", got)
	}
	args, _ := os.ReadFile(filepath.Join(ws, "args"))
	if want := "cleanup\n--json\n--\n" + id + "\n"; string(args) != want {
		t.Fatalf("args = %q, want %q", args, want)
	}
	cwd, _ := os.ReadFile(filepath.Join(ws, "cwd"))
	resolved, _ := filepath.EvalSymlinks(ws)
	if got := strings.TrimSpace(string(cwd)); got != ws && got != resolved {
		t.Fatalf("niwa ran in %q, want %q", got, ws)
	}
}

func TestReadCleanup(t *testing.T) {
	long := strings.Repeat("x", maxDetail+100)
	cases := []struct {
		name string
		out  string
		exit int
		want Answer
	}{
		{"removed", `{"schema":"niwa.cleanup/v1"}`, 0, Answer{Outcome: Removed}},
		{"refused", `{"schema":"niwa.refusal/v1","reason":"session-running","detail":"the session is running"}`, 1,
			Answer{Outcome: Refused, Reason: "session-running", Detail: "the session is running"}},
		{"refused with a long detail", `{"schema":"niwa.refusal/v1","reason":"unpushed-work","detail":"` + long + `"}`, 1,
			Answer{Outcome: Refused, Reason: "unpushed-work", Detail: long[:maxDetail]}},
		{"refusal with a malformed reason", `{"schema":"niwa.refusal/v1","reason":"Not A Word"}`, 1, Answer{Outcome: Unreadable}},
		{"refusal with no reason", `{"schema":"niwa.refusal/v1"}`, 1, Answer{Outcome: Unreadable}},
		{"removal document on a failing exit", `{"schema":"niwa.cleanup/v1"}`, 1, Answer{Outcome: Unreadable}},
		{"a retask document", `{"schema":"niwa.retask/v1"}`, 0, Answer{Outcome: Unreadable}},
		{"no document", ``, 0, Answer{Outcome: Unreadable}},
		{"text", `removed`, 0, Answer{Outcome: Unreadable}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := readCleanup(Result{Stdout: []byte(c.out), ExitCode: c.exit})
			if got.Outcome != c.want.Outcome || got.Reason != c.want.Reason || got.Detail != c.want.Detail {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

// A refusal niwa prints on its own exit reaches the caller as refused, with
// the reason word and the detail.
func TestRemoveReadsARefusal(t *testing.T) {
	dir := fakeNiwa(t, `echo '{"schema":"niwa.refusal/v1","request":{},"reason":"instance-shared","detail":"another session uses this instance"}'
exit 1
`)
	root, sid := mustRemoveArgs(t, t.TempDir(), "s1")
	got := Runner{SearchPath: []string{dir}}.Remove(context.Background(), root, sid)
	if got.Outcome != Refused || got.Reason != "instance-shared" || got.Detail != "another session uses this instance" {
		t.Fatalf("answer = %+v", got)
	}
}

func TestRemoveWithNoNiwaIsUnreadable(t *testing.T) {
	root, sid := mustRemoveArgs(t, t.TempDir(), "s1")
	if got := (Runner{}).Remove(context.Background(), root, sid); got.Outcome != Unreadable {
		t.Fatalf("got %+v", got)
	}
}

// A run that outlives its context, by the time limit or a cancel, is
// unreadable: niwa may or may not have removed the session.
func TestRemoveCutShortIsUnreadable(t *testing.T) {
	dir := fakeNiwa(t, "sleep 60\n")
	root, sid := mustRemoveArgs(t, t.TempDir(), "s1")
	r := Runner{SearchPath: []string{dir, "/bin"}}

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if got := r.Remove(ctx, root, sid); got.Outcome != Unreadable {
		t.Fatalf("a timed-out removal got %+v, want unreadable", got)
	}

	ctx, cancel = context.WithCancel(context.Background())
	answered := make(chan Answer, 1)
	go func() { answered <- r.Remove(ctx, root, sid) }()
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case got := <-answered:
		if got.Outcome != Unreadable {
			t.Fatalf("a cancelled removal got %+v, want unreadable", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the removal didn't return within 5 seconds of being cancelled")
	}
}

func TestRemoveRefusesZeroValues(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	r := Runner{SearchPath: []string{fakeNiwa(t, "touch '"+marker+"'\n")}}
	root, sid := mustRemoveArgs(t, t.TempDir(), "s1")
	if got := r.Remove(context.Background(), Folder{}, sid); got.Outcome != Unreadable {
		t.Fatalf("a zero folder got %+v", got)
	}
	if got := r.Remove(context.Background(), root, SessionID{}); got.Outcome != Unreadable {
		t.Fatalf("a zero session id got %+v", got)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("niwa ran")
	}
}

func TestNewSessionID(t *testing.T) {
	for _, s := range []string{"9d8c7b6a-5f4e-4d3c-8b2a-1f0e9d8c7b6a", "s1", "A.b_c-d", strings.Repeat("a", 128)} {
		if _, err := NewSessionID(s); err != nil {
			t.Errorf("NewSessionID(%q) refused: %v", s, err)
		}
	}
	for _, s := range []string{"", "-rf", "--force", ".hidden", "_x", "a+b", "a b", "a..b", "a/b", strings.Repeat("a", 129)} {
		if _, err := NewSessionID(s); err == nil {
			t.Errorf("NewSessionID(%q) passed", s)
		}
	}
}
