package fixture

import (
	"path/filepath"
	"slices"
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
// after a steps one from the same folder, and the fixture session's needs
// read from /, and wants a plain listing, the needs reads and one take and
// one release of the lease, from /.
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
	// reads are the script's needs reads and its lease round trip, after
	// the given calls.
	reads := func(calls ...Call) []Call {
		for range ScriptNeedsReads {
			calls = append(calls, needs)
		}
		return append(calls, lease, release)
	}
	// needsOnly are the given calls and the script's needs reads, with no
	// lease.
	needsOnly := func(calls ...Call) []Call {
		for range ScriptNeedsReads {
			calls = append(calls, needs)
		}
		return calls
	}
	for name, calls := range map[string][]Call{
		"one steps read":        reads(steps, plain),
		"the needs reads first": append(reads(), steps, plain),
		"two steps reads":       reads(steps, plain, steps, plain),
		"a steps read kept":     reads(steps, steps, plain),
		"a needs read between":  append(reads(steps, plain), needs),
	} {
		if err := kotoCallsProblem(calls, inst, ws); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, calls := range map[string][]Call{
		"no call":                         nil,
		"no plain listing":                reads(steps),
		"no needs read":                   {steps, plain},
		"one needs read too few":          reads(steps, plain)[:2+ScriptNeedsReads-1],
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
		"no lease":                        needsOnly(steps, plain),
		"a lease never released":          append(needsOnly(steps, plain), lease),
		"a release before the lease":      append(needsOnly(steps, plain), release, lease),
		"two leases":                      append(reads(steps, plain), lease),
		"a lease from the instance":       append(needsOnly(steps, plain), leaseInInstance, release),
		"a lease under another holder":    append(reads(steps, plain), otherHolder),
		"a lease for 60 seconds":          append(reads(steps, plain), leaseFor60),
		"a session mode set":              append(reads(steps, plain), modeSet),
	} {
		if err := kotoCallsProblem(calls, inst, ws); err == nil {
			t.Errorf("%s: no problem reported", name)
		}
	}
}
