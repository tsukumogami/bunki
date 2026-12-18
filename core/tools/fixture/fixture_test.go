package fixture

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

// The koto call check admits the steps listing, the plain one only right
// after a steps one from the same folder, and the fixture session's needs,
// wait, raiser and mode reads from /, and wants a plain listing and at least
// the script's count of each read.
func TestKotoCallsProblem(t *testing.T) {
	const inst = "/w/inst-1"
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
	// reads are the script's needs and wait reads, after the given calls.
	reads := func(calls ...Call) []Call {
		for range ScriptNeedsReads {
			calls = append(calls, needs)
		}
		return append(calls, waitReads("")...)
	}
	for name, calls := range map[string][]Call{
		"one steps read":        reads(steps, plain),
		"the needs reads first": append(reads(), steps, plain),
		"two steps reads":       reads(steps, plain, steps, plain),
		"a steps read kept":     reads(steps, steps, plain),
		"a needs read between":  append(reads(steps, plain), needs),
	} {
		if err := kotoCallsProblem(calls, inst); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, calls := range map[string][]Call{
		"no call":                         nil,
		"no plain listing":                reads(steps),
		"no needs read":                   {steps, plain},
		"one needs read too few":          append(append([]Call{steps, plain}, reads()[:ScriptNeedsReads-1]...), waitReads("")...),
		"one wait read too few":           append(append([]Call{steps, plain}, reads()[:ScriptNeedsReads]...), waitReads("wait")...),
		"one raiser read too few":         append(append([]Call{steps, plain}, reads()[:ScriptNeedsReads]...), waitReads("raiser")...),
		"one mode read too few":           append(append([]Call{steps, plain}, reads()[:ScriptNeedsReads]...), waitReads("mode")...),
		"a wait read from the instance":   append(reads(steps, plain), waitInInstance),
		"a wait read of another session":  append(reads(steps, plain), otherWait),
		"a plain listing alone":           reads(plain),
		"a plain listing first":           reads(plain, steps),
		"a plain listing after the needs": append(reads(steps), plain),
		"two plain listings in a row":     reads(steps, plain, plain),
		"a plain listing from elsewhere":  reads(steps, other),
		"a steps listing from elsewhere":  reads(stepsElsewhere, plain),
		"--steps after the folder":        reads(stepsAfter, plain),
		"a needs read from the instance":  append(reads(steps, plain), needsInInstance),
		"a needs read of another anchor":  append(reads(steps, plain), otherAnchor),
		"a needs read with a flag more":   append(reads(steps, plain), needsMore),
	} {
		if err := kotoCallsProblem(calls, inst); err == nil {
			t.Errorf("%s: no problem reported", name)
		}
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
