package fixture

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// The long conversation reads back as exactly the items it was written as,
// in order, each with its own text, and its latest window as its last
// items.
func TestWriteLongConversation(t *testing.T) {
	root := t.TempDir()
	l := Layout{ClaudeHome: filepath.Join(root, "claude-home"), Instance: filepath.Join(root, "workspace", "inst-1")}
	const n = 500
	if err := l.WriteLongConversation(n); err != nil {
		t.Fatal(err)
	}
	task := tasks.Task{
		Entry:   pagedata.TaskEntry{ID: "d1", Name: TaskName},
		Session: tasks.Session{SessionID: SessionID, InstancePath: l.Instance, Agent: "claude"},
	}
	// The whole record, read from its start: the page reaches it by loading
	// earlier messages until there are none.
	doc := transcript.Source{Home: l.ClaudeHome}.Conversation(t.Context(), task, pagedata.ConversationWindow{Mode: pagedata.WindowFrom, At: 0})
	if doc.Status != pagedata.StatusOK {
		t.Fatalf("status %q, error %q", doc.Status, doc.Error)
	}
	if len(doc.Items) != n {
		t.Fatalf("got %d items, want %d", len(doc.Items), n)
	}
	for i, item := range doc.Items {
		want := LongItemText(i+1, n)
		if item.Text != want {
			t.Fatalf("item %d reads %q, want %q", i+1, item.Text, want)
		}
		wantKind := pagedata.KindPrompt
		if i%2 == 1 {
			wantKind = pagedata.KindClosing
		}
		if item.Kind != wantKind {
			t.Fatalf("item %d is a %s, want %s", i+1, item.Kind, wantKind)
		}
	}
}

func TestLongConversationLatestWindow(t *testing.T) {
	root := t.TempDir()
	l := Layout{ClaudeHome: filepath.Join(root, "claude-home"), Instance: filepath.Join(root, "workspace", "inst-1")}
	const n = 500
	if err := l.WriteLongConversation(n); err != nil {
		t.Fatal(err)
	}
	task := tasks.Task{
		Entry:   pagedata.TaskEntry{ID: "d1", Name: TaskName},
		Session: tasks.Session{SessionID: SessionID, InstancePath: l.Instance, Agent: "claude"},
	}
	doc := transcript.Source{Home: l.ClaudeHome}.Conversation(t.Context(), task, pagedata.ConversationWindow{})
	if doc.Status != pagedata.StatusOK || !doc.Earlier || len(doc.Items) != pagedata.DefaultWindow {
		t.Fatalf("status %q, %d items, earlier %v; want ok, %d items and earlier", doc.Status, len(doc.Items), doc.Earlier, pagedata.DefaultWindow)
	}
	for i, item := range doc.Items {
		if want := LongItemText(n-pagedata.DefaultWindow+i+1, n); item.Text != want {
			t.Fatalf("window item %d reads %q, want %q", i, item.Text, want)
		}
	}
}

func TestWriteLongConversationRefusesAnOddCount(t *testing.T) {
	l := Layout{ClaudeHome: t.TempDir(), Instance: t.TempDir()}
	if err := l.WriteLongConversation(499); err == nil {
		t.Fatal("an odd item count was accepted")
	}
}

// A cleanup call passes only as exactly `cleanup --json -- <id>` for a
// session the fixture answers, from the workspace folder; planted calls with
// an extra flag, another id or another folder fail.
func TestCheckCleanupCall(t *testing.T) {
	root := t.TempDir()
	l := Layout{Workspace: filepath.Join(root, "workspace")}
	for _, id := range []string{RemovedSessionID, RefusedRemovalID} {
		if err := CheckCleanupCall(l, Call{Args: []string{"cleanup", "--json", "--", id}, Dir: l.Workspace}); err != nil {
			t.Errorf("the cleanup of %s failed: %v", id, err)
		}
	}
	for name, c := range map[string]Call{
		"an extra flag":       {Args: []string{"cleanup", "--json", "--discard-unpushed", "--", RemovedSessionID}, Dir: l.Workspace},
		"a trailing flag":     {Args: []string{"cleanup", "--json", "--", RemovedSessionID, "--force"}, Dir: l.Workspace},
		"no --json":           {Args: []string{"cleanup", "--", RemovedSessionID}, Dir: l.Workspace},
		"another id":          {Args: []string{"cleanup", "--json", "--", "other-session"}, Dir: l.Workspace},
		"two ids":             {Args: []string{"cleanup", "--json", "--", RemovedSessionID, RefusedRemovalID}, Dir: l.Workspace},
		"another folder":      {Args: []string{"cleanup", "--json", "--", RemovedSessionID}, Dir: root},
		"the instance folder": {Args: []string{"cleanup", "--json", "--", RemovedSessionID}, Dir: filepath.Join(l.Workspace, "inst-1")},
	} {
		err := CheckCleanupCall(l, c)
		if err == nil {
			t.Errorf("planted %s passed", name)
			continue
		}
		if !strings.Contains(err.Error(), "cleanup") {
			t.Errorf("planted %s: %v doesn't name the cleanup", name, err)
		}
		t.Logf("planted %s: %v", name, err)
	}
}

// runFake runs the fake at path from dir with args and stdin, and returns
// what it printed and the last call it logged to log, its end line folded
// in as ReadCalls folds it.
func runFake(t *testing.T, path, dir, stdin, log string, args ...string) (string, Call) {
	t.Helper()
	cmd := exec.Command(path, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s %q: %v", filepath.Base(path), args, err)
	}
	calls, err := ReadCalls(log)
	if err != nil || len(calls) == 0 {
		t.Fatalf("reading %s: %d calls, %v", log, len(calls), err)
	}
	return string(out), calls[len(calls)-1]
}

// The fake koto answers the auto launch with an answer object of its own,
// apart from the lease's, and the fake niwa answers a dispatch without
// --interactive as it answers one with it.
func TestFakesAnswerTheAutoLaunch(t *testing.T) {
	l, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	koto := filepath.Join(l.KotoDir, "koto")
	launch := []string{"session", "mode", "launch", SessionID, "--mode", "auto", "--by", "person", "--at", "2026-12-17T20:00:00.123Z", "--label", "dispatch"}
	out, c := runFake(t, koto, "/", "", l.KotoLog(), launch...)
	if strings.TrimSpace(out) != LaunchAnswer {
		t.Errorf("the fake koto answered the launch %q, want %q", out, LaunchAnswer)
	}
	if !slices.Equal(c.Args, launch) || c.Dir != "/" {
		t.Errorf("the fake koto logged %q from %s, want the launch from /", c.Args, c.Dir)
	}
	if out, _ := runFake(t, koto, "/", "", l.KotoLog(), LeaseArgs(l.Workspace)...); strings.TrimSpace(out) != LeaseAnswer {
		t.Errorf("the fake koto answered the lease %q beside the launch's answer, want %q", out, LeaseAnswer)
	}

	niwa := filepath.Join(l.NiwaDir, "niwa")
	stdin := `{"path":["/bin"]}`
	interactive := []string{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--", "fix it"}
	auto := slices.DeleteFunc(slices.Clone(interactive), func(a string) bool { return a == "--interactive" })
	want, _ := runFake(t, niwa, l.Workspace, stdin, l.CallsLog(), interactive...)
	out, c = runFake(t, niwa, l.Workspace, stdin, l.CallsLog(), auto...)
	if out != want || strings.TrimSpace(out) != DispatchStarted(l) {
		t.Errorf("the fake niwa answered the auto dispatch %q, want %q, as with --interactive", out, want)
	}
	if !slices.Equal(c.Args, auto) || c.Stdin != stdin {
		t.Errorf("the fake niwa logged %q reading %q, want the auto dispatch reading %q", c.Args, c.Stdin, stdin)
	}
}

// The koto call check admits the steps listing, the plain one only right
// after a steps one from the same folder, and the fixture session's needs
// read and its wait, raiser and mode reads from /, and wants a plain
// listing, at least the script's count of each read and one take and one
// release of the lease, from /.
func TestKotoCallsProblem(t *testing.T) {
	const inst, ws = "/w/inst-1", "/w"
	lease := Call{Args: LeaseArgs(ws), Dir: "/"}
	release := Call{Args: ReleaseArgs(ws), Dir: "/"}
	leaseInInstance := lease
	leaseInInstance.Dir = inst
	otherHolder := Call{Args: LeaseArgs("/elsewhere"), Dir: "/"}
	leaseFor60 := Call{Args: append(slices.Clone(LeaseArgs(ws)[:6]), "--for", "60"), Dir: "/"}
	modeSet := Call{Args: []string{"session", "mode", "set", SessionID, "--mode", "interactive"}, Dir: "/"}
	steps := Call{Args: []string{"session", "list", "--steps", "--execution-dir", inst}, Dir: inst, At: time.Now()}
	plain := Call{Args: []string{"session", "list", "--execution-dir", inst}, Dir: inst, At: time.Now()}
	needs := Call{Args: NeedsArgs(), Dir: "/", At: time.Now()}
	other := plain
	other.Dir = "/w/inst-2"
	stepsElsewhere := steps
	stepsElsewhere.Dir = "/w/inst-2"
	stepsAfter := Call{Args: []string{"session", "list", "--execution-dir", inst, "--steps"}, Dir: inst}
	needsInInstance := needs
	needsInInstance.Dir = inst
	otherAnchor := Call{Args: []string{"decisions", "open", "--person", "owner", "--at", "anchor-other", "--format", "v1"}, Dir: "/"}
	needsMore := Call{Args: append(NeedsArgs(), "--all"), Dir: "/"}
	wait := Call{Args: WaitArgs(SessionID), Dir: "/"}
	raiser := Call{Args: RaiserWaitArgs("anchor-" + SessionID), Dir: "/"}
	mode := Call{Args: ModeArgs(SessionID), Dir: "/"}
	content := Call{Args: ContentArgs(NeedIdentity), Dir: "/"}
	contentInInstance := content
	contentInInstance.Dir = inst
	otherContent := Call{Args: ContentArgs("anchor-other/000000000001"), Dir: "/"}
	contentMore := Call{Args: append(ContentArgs(NeedIdentity), "--all"), Dir: "/"}
	waitInInstance := wait
	waitInInstance.Dir = inst
	otherWait := Call{Args: WaitArgs("b2000000-0000-4000-8000-000000000001"), Dir: "/"}
	// waitReads are the script's wait, raiser and mode reads, less one of
	// the kind skip names.
	waitReads := func(skip string) []Call {
		var calls []Call
		for _, k := range []struct {
			name string
			c    Call
			n    int
		}{{"wait", wait, ScriptWaitReads}, {"raiser", raiser, ScriptRaiserReads}, {"mode", mode, ScriptModeReads}} {
			n := k.n
			if k.name == skip {
				n--
			}
			for range n {
				calls = append(calls, k.c)
			}
		}
		return calls
	}
	// needsOnly are the given calls and the script's needs, content and wait
	// reads, with no lease.
	needsOnly := func(calls ...Call) []Call {
		calls = append(calls, content)
		for range ScriptNeedsReads {
			calls = append(calls, needs)
		}
		return append(calls, waitReads("")...)
	}
	// reads are the script's needs and wait reads and its lease round trip,
	// after the given calls.
	reads := func(calls ...Call) []Call {
		return append(needsOnly(calls...), lease, release)
	}
	// short are a listing, the script's reads with one of the kind skip
	// names too few, and the lease round trip.
	short := func(skip string) []Call {
		calls := []Call{steps, plain}
		if skip != "content" {
			calls = append(calls, content)
		}
		n := ScriptNeedsReads
		if skip == "needs" {
			n--
		}
		for range n {
			calls = append(calls, needs)
		}
		return append(append(calls, waitReads(skip)...), lease, release)
	}
	// noNeeds is every read of the script but the needs reads, so nothing else
	// is wrong with it.
	noNeeds := slices.DeleteFunc(reads(steps, plain), func(c Call) bool { return slices.Equal(c.Args, needs.Args) })
	for name, calls := range map[string][]Call{
		"one steps read":                      reads(steps, plain),
		"the needs reads first":               append(reads(), steps, plain),
		"two steps reads":                     reads(steps, plain, steps, plain),
		"a steps read kept":                   reads(steps, steps, plain),
		"a needs read between":                append(reads(steps, plain), needs),
		"a content read between the listings": reads(steps, content, plain),
	} {
		if err := kotoCallsProblem(calls, inst, ws); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, calls := range map[string][]Call{
		"no call":                          nil,
		"no plain listing":                 reads(steps),
		"no needs read":                    noNeeds,
		"one needs read too few":           short("needs"),
		"no content read":                  short("content"),
		"a content read from the instance": append(reads(steps, plain), contentInInstance),
		"a content read of another need":   append(reads(steps, plain), otherContent),
		"a content read with a flag more":  append(reads(steps, plain), contentMore),
		"one wait read too few":            short("wait"),
		"one raiser read too few":          short("raiser"),
		"one mode read too few":            short("mode"),
		"a wait read from the instance":    append(reads(steps, plain), waitInInstance),
		"a wait read of another session":   append(reads(steps, plain), otherWait),
		"a plain listing alone":            reads(plain),
		"a plain listing first":            reads(plain, steps),
		"a plain listing after the needs":  append(reads(steps), plain),
		"two plain listings in a row":      reads(steps, plain, plain),
		"a plain listing from elsewhere":   reads(steps, other),
		"a steps listing from elsewhere":   reads(stepsElsewhere, plain),
		"--steps after the folder":         reads(stepsAfter, plain),
		"a needs read from the instance":   append(reads(steps, plain), needsInInstance),
		"a needs read of another anchor":   append(reads(steps, plain), otherAnchor),
		"a needs read with a flag more":    append(reads(steps, plain), needsMore),
		"no lease":                         needsOnly(steps, plain),
		"a lease never released":           append(needsOnly(steps, plain), lease),
		"a release before the lease":       append(needsOnly(steps, plain), release, lease),
		"two leases":                       append(reads(steps, plain), lease),
		"a lease from the instance":        append(needsOnly(steps, plain), leaseInInstance, release),
		"a lease under another holder":     append(reads(steps, plain), otherHolder),
		"a lease for 60 seconds":           append(reads(steps, plain), leaseFor60),
		"a session mode set":               append(reads(steps, plain), modeSet),
	} {
		if err := kotoCallsProblem(calls, inst, ws); err == nil {
			t.Errorf("%s: no problem reported", name)
		}
	}
}

// ReadCalls leaves a last line without its newline for the next read while the
// fake that writes it still holds its lock on the log, and reads it once it's
// whole. Once nothing holds the lock, such a line is an error, as a fake that
// died while writing leaves it, and a broken line that isn't the last is one
// whether or not a fake is writing.
func TestReadCallsUnfinishedLine(t *testing.T) {
	const first, second = `{"args":["sessions","--json"],"pid":1}` + "\n", `{"args":["--version"],"pid":2}` + "\n"
	path := filepath.Join(t.TempDir(), "calls.log")
	writer, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	if err := syscall.Flock(int(writer.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	write := func(text string) {
		t.Helper()
		if _, err := writer.WriteString(text); err != nil {
			t.Fatal(err)
		}
	}
	wantPids := func(when string, want ...int) {
		t.Helper()
		calls, err := ReadCalls(path)
		var pids []int
		for _, c := range calls {
			pids = append(pids, c.Pid)
		}
		if err != nil || !slices.Equal(pids, want) {
			t.Errorf("%s: read the runs of %v (%v), want %v", when, pids, err, want)
		}
	}
	wantError := func(when string) {
		t.Helper()
		if calls, err := ReadCalls(path); err == nil {
			t.Errorf("%s: read %+v, want an error", when, calls)
		}
	}

	write(first[:20])
	wantPids("the first line half written")
	write(first[20:])
	wantPids("the first line whole", 1)
	for _, cut := range []int{1, 20, len(second) - 1} {
		if err := os.WriteFile(path, []byte(first+second[:cut]), 0o600); err != nil {
			t.Fatal(err)
		}
		wantPids(fmt.Sprintf("%d bytes of the second line written", cut), 1)
	}
	write("\n")
	wantPids("both lines whole", 1, 2)

	write(first[:20])
	if err := syscall.Flock(int(writer.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	wantError("a last line cut short and nothing writing it")
	write(second)
	wantError("a broken line before the last, nothing writing")
	if err := syscall.Flock(int(writer.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	wantError("a broken line before the last, a fake writing")
}

// checkScriptCalls reads the log as ReadCalls does: it leaves out a last line a
// fake is still writing, and one that nothing is writing any more is an error.
// A missing log, which ReadCalls takes for no calls, is an error here too.
func TestScriptCallsUnfinishedLine(t *testing.T) {
	l, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := checkScriptCalls(l); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("no log: %v, want it missing", err)
	}
	writer, err := os.OpenFile(l.CallsLog(), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	if err := syscall.Flock(int(writer.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.WriteString(`{"args":["sessions","--json"],"env":["PA`); err != nil {
		t.Fatal(err)
	}
	if err := checkScriptCalls(l); err == nil || !strings.Contains(err.Error(), "niwa ran 0 dispatches") {
		t.Errorf("a line half written: %v, want only the missing dispatch reported", err)
	}
	if err := syscall.Flock(int(writer.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if err := checkScriptCalls(l); err == nil || !strings.Contains(err.Error(), "nothing is writing any more") {
		t.Errorf("a half line and nothing writing it: %v, want it reported", err)
	}
}

// A fake waits for the lock on its log before it writes a line, and has let go
// of it by the time it ends. ReadCalls tells by that lock whether an
// unfinished last line is still being written.
func TestFakeLocksItsLog(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("reads who waits for a lock from /proc/locks")
	}
	l, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	log, err := os.OpenFile(l.CallsLog(), os.O_RDONLY|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	if err := syscall.Flock(int(log.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(filepath.Join(l.NiwaDir, "niwa"), "--version")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	waiting := regexp.MustCompile(fmt.Sprintf(`-> FLOCK +ADVISORY +WRITE +%d `, cmd.Process.Pid))
	for deadline := time.Now().Add(30 * time.Second); ; {
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			t.Fatal("the fake neither ended nor waited for the lock on its log within 30 seconds")
		}
		locks, err := os.ReadFile("/proc/locks")
		if err != nil {
			t.Fatal(err)
		}
		if waiting.Match(locks) {
			break
		}
		select {
		case err := <-ended:
			t.Fatalf("the fake ended (%v) without waiting for the lock on its log", err)
		default:
		}
	}
	if info, err := log.Stat(); err != nil {
		t.Error(err)
	} else if info.Size() != 0 {
		t.Errorf("the log holds %d bytes before its fake has the lock, want none", info.Size())
	}
	if err := syscall.Flock(int(log.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if err := <-ended; err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(log.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Errorf("the log is still locked after its fake ended: %v", err)
	}
	if calls, err := ReadCalls(l.CallsLog()); err != nil || len(calls) != 1 {
		t.Errorf("read %+v (%v) after the fake ended, want its one run", calls, err)
	}
}

// ReadCalls folds each fake koto end line into the call of its process: a
// call that ended has its end, one killed first, or still running, has
// none, and an end line is never read as a call of its own.
func TestReadCallsFoldsEnds(t *testing.T) {
	at := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	line := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b) + "\n"
	}
	start := func(pid int, ms int) string {
		return line(map[string]any{"args": []string{"wait", "show"}, "pid": pid, "at": at.Add(time.Duration(ms) * time.Millisecond)})
	}
	end := func(pid int, ms int) string {
		return line(map[string]any{"pid": pid, "end": at.Add(time.Duration(ms) * time.Millisecond)})
	}
	// 10 ends after 500 ms, 11 is killed, 12 ends before 10 does, and pid 10
	// is used again later by a run still going.
	log := start(10, 0) + start(11, 100) + start(12, 200) + end(12, 600) + end(10, 700) + start(10, 900)
	path := filepath.Join(t.TempDir(), "koto-calls.log")
	if err := os.WriteFile(path, []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	calls, err := ReadCalls(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		pid   int
		took  time.Duration
		ended bool
	}{{10, 700 * time.Millisecond, true}, {11, 0, false}, {12, 400 * time.Millisecond, true}, {10, 0, false}}
	if len(calls) != len(want) {
		t.Fatalf("read %d calls, want %d: %+v", len(calls), len(want), calls)
	}
	for i, w := range want {
		took, ended := calls[i].Ended()
		if calls[i].Pid != w.pid || ended != w.ended || took != w.took {
			t.Errorf("call %d: pid %d, ended %t after %s; want pid %d, ended %t after %s", i, calls[i].Pid, ended, took, w.pid, w.ended, w.took)
		}
	}
}
