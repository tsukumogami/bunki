package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// stepsEnv is one bunki-core serving the fixture with both fakes on PATH,
// and the fake niwa listing the fixture's task beside the tasks whose
// instance path is missing, gone or not clean.
type stepsEnv struct {
	l    fixture.Layout
	s    started
	cred string
	ids  map[string]string // task id by session name
}

// The sessions the steps fixtures list besides the fixture's own.
const (
	stepsGone      = "steps-gone"       // a clean path naming no folder
	stepsDotDot    = "steps-dotdot"     // /a/../b
	stepsDotDotDir = "steps-dotdot-dir" // an unclean path naming a folder that exists
	stepsNoPath    = "steps-no-path"    // no instance path at all
	stepsShared    = "steps-shared"     // the fixture task's own instance folder
	stepsOtherA    = "steps-other-a"    // a folder of its own
	stepsOtherB    = "steps-other-b"    // another folder of its own
)

func newStepsEnv(t *testing.T) stepsEnv {
	t.Helper()
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	unclean := filepath.Join(l.Workspace, "x") + "/../" + filepath.Base(l.Instance)
	if err := os.MkdirAll(filepath.Join(l.Workspace, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(unclean); err != nil {
		t.Fatalf("the unclean path %s should name a folder: %v", unclean, err)
	}
	otherA, otherB := filepath.Join(l.Workspace, "other-a"), filepath.Join(l.Workspace, "other-b")
	for _, d := range []string{otherA, otherB} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	listSessions(t, l, []fixture.Listed{
		{SessionID: fixture.SessionID, Name: fixture.TaskName, InstancePath: l.Instance, Exists: "yes"},
		{SessionID: "steps-0001-gone", Name: stepsGone, InstancePath: filepath.Join(l.Workspace, "gone"), Exists: "yes"},
		{SessionID: "steps-0002-dotdot", Name: stepsDotDot, InstancePath: "/a/../b", Exists: "yes"},
		{SessionID: "steps-0003-dotdot-dir", Name: stepsDotDotDir, InstancePath: unclean, Exists: "yes"},
		{SessionID: "steps-0004-no-path", Name: stepsNoPath, InstancePath: "", Exists: "yes"},
		{SessionID: "steps-0005-shared", Name: stepsShared, InstancePath: l.Instance, Exists: "yes"},
		{SessionID: "steps-0006-other-a", Name: stepsOtherA, InstancePath: otherA, Exists: "yes"},
		{SessionID: "steps-0007-other-b", Name: stepsOtherB, InstancePath: otherB, Exists: "yes"},
	})
	s := start(t, l, l.Path())
	cred := s.exchange(t)

	status, body := do(t, "GET", s.base+"api/tasks", "", map[string]string{guard.CredentialHeader: cred})
	var list pagedata.TaskList
	if err := json.Unmarshal(body, &list); status != 200 || err != nil {
		t.Fatalf("task list = %d %s", status, body)
	}
	ids := map[string]string{}
	for _, e := range list.Tasks {
		ids[e.Name] = e.ID
	}
	for _, name := range []string{fixture.TaskName, stepsGone, stepsDotDot, stepsDotDotDir, stepsShared, stepsOtherA, stepsOtherB} {
		if ids[name] == "" {
			t.Fatalf("%s isn't listed: %s", name, body)
		}
	}
	if ids[stepsNoPath] != "" {
		t.Fatalf("a session with no instance path is listed as a task: %s", body)
	}
	refused := false
	for _, p := range list.Problems {
		refused = refused || (strings.Contains(p.Subject, "steps-0004-no-path") && strings.Contains(p.Error, "instance path"))
	}
	if !refused {
		t.Fatalf("the session with no instance path isn't reported as a problem: %s", body)
	}
	return stepsEnv{l: l, s: s, cred: cred, ids: ids}
}

// koto has the fake koto answer both listings, with --steps and without,
// with stdout and exit code, and, when set, wait sleep seconds first and
// ignore SIGTERM. A read then runs koto once, with --steps, unless that run
// exits 2 or prints too much. The files go when the subtest ends, leaving
// the fixture's own answer, which refuses --steps.
func (e stepsEnv) koto(t *testing.T, stdout string, exit, sleep int, ignoreTerm bool) {
	t.Helper()
	e.plainKoto(t, stdout, exit, sleep, ignoreTerm)
	e.stepsKoto(t, stdout, exit, sleep, ignoreTerm)
}

// plainKoto has the fake koto answer the listing without --steps as koto
// does, leaving its answer to --steps as it was: the fixture's refusal,
// unless stepsKoto set one.
func (e stepsEnv) plainKoto(t *testing.T, stdout string, exit, sleep int, ignoreTerm bool) {
	t.Helper()
	e.kotoFiles(t, "", stdout, exit, sleep, ignoreTerm)
	stdoutPath := filepath.Join(e.l.KotoDir, "stdout.txt")
	t.Cleanup(func() { _ = os.WriteFile(stdoutPath, []byte(fixture.KotoList+"\n"), 0o600) })
}

// stepsKoto has the fake koto answer the listing with --steps as koto
// does, from its steps. files, which go when the subtest ends.
func (e stepsEnv) stepsKoto(t *testing.T, stdout string, exit, sleep int, ignoreTerm bool) {
	t.Helper()
	e.kotoFiles(t, "steps.", stdout, exit, sleep, ignoreTerm)
	stdoutPath := filepath.Join(e.l.KotoDir, "steps.stdout.txt")
	t.Cleanup(func() { _ = os.Remove(stdoutPath) })
}

// kotoFiles writes the fake koto's answer files named with prefix. Every
// file but stdout goes when the subtest ends; the callers put stdout back.
func (e stepsEnv) kotoFiles(t *testing.T, prefix, stdout string, exit, sleep int, ignoreTerm bool) {
	t.Helper()
	write := func(name, data string) {
		path := filepath.Join(e.l.KotoDir, prefix+name)
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Remove(path) })
	}
	if err := os.WriteFile(filepath.Join(e.l.KotoDir, prefix+"stdout.txt"), []byte(stdout), 0o600); err != nil {
		t.Fatal(err)
	}
	if exit != 0 {
		write("exit.txt", jsonInt(exit))
	}
	if sleep != 0 {
		write("sleep.txt", jsonInt(sleep))
	}
	if ignoreTerm {
		write("ignore-term.txt", "")
	}
}

// The argument lists of koto's two listings of a folder.
func stepsArgs(folder string) []string {
	return []string{"session", "list", "--steps", "--execution-dir", folder}
}

func plainArgs(folder string) []string {
	return []string{"session", "list", "--execution-dir", folder}
}

// refusedThenPlain fails unless calls are the steps listing of folder and
// then the plain one, both run from it.
func refusedThenPlain(t *testing.T, calls []fixture.Call, folder string) {
	t.Helper()
	if len(calls) != 2 || !reflect.DeepEqual(calls[0].Args, stepsArgs(folder)) || !reflect.DeepEqual(calls[1].Args, plainArgs(folder)) ||
		!sameDir(t, calls[0].Dir, folder) || !sameDir(t, calls[1].Dir, folder) {
		t.Fatalf("koto calls = %+v, want the steps listing of %s and then the plain one, both from it", calls, folder)
	}
}

func jsonInt(n int) string {
	b, _ := json.Marshal(n)
	return string(b) + "\n"
}

// steps reads the task's steps, checks the answer against the schema and
// returns it with the koto calls the read made.
func (e stepsEnv) steps(t *testing.T, name string) (pagedata.Steps, []fixture.Call) {
	t.Helper()
	before := e.kotoCalls(t)
	status, body := do(t, "GET", e.s.base+"api/tasks/"+e.ids[name]+"/steps", "", map[string]string{guard.CredentialHeader: e.cred})
	if status != 200 {
		t.Fatalf("steps = %d: %s", status, body)
	}
	checkStepsSchema(t, body)
	var doc pagedata.Steps
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Schema != pagedata.StepsSchema || doc.TaskID != e.ids[name] {
		t.Fatalf("steps = %s, want the %s document of task %s", body, pagedata.StepsSchema, e.ids[name])
	}
	return doc, e.kotoCalls(t)[len(before):]
}

func (e stepsEnv) kotoCalls(t *testing.T) []fixture.Call {
	t.Helper()
	calls, err := fixture.ReadCalls(e.l.KotoLog())
	if err != nil {
		t.Fatal(err)
	}
	return fixture.WithoutContentReads(calls)
}

// root is a koto listing row with no parent workflow.
func root(id, state, status, kind, finished string) string {
	return `{"id":"` + id + `","state":"` + state + `","status":"` + status + `","kind":"` + kind + `","parent_workflow":null,"finished_at":"` + finished + `"}`
}

func sessions(rows ...string) string {
	return `{"sessions":[` + strings.Join(rows, ",") + `],"excluded_remote_only":0}` + "\n"
}

// Rows the fixtures combine. scopeX is the one running root workflow the
// filter keeps; the others are each a reason a row is left out.
var (
	scopeX    = root("scope-x", "hop_prd", "running", "workflow", "2026-12-13T14:27:37.960Z")
	anchorRow = root("anchor-1", "held", "running", "anchor", "2026-12-13T14:29:00Z")
	childRow  = `{"id":"scope-x.prd","state":"draft","status":"running","kind":"workflow","parent_workflow":"scope-x","finished_at":"2026-12-13T14:28:00Z"}`
	doneRow   = root("older-run", "done", "terminal", "workflow", "2026-12-13T14:30:00Z")
	cancelRow = root("dropped-run", "hop_design", "cancelled", "workflow", "2026-12-13T14:31:00Z")
	openRow   = root("skill-store", "open", "running", "workflow", "2026-12-13T14:32:00Z")
)

var scopeXRun = pagedata.StepRun{ID: "scope-x", State: "hop_prd", LastActivity: "2026-12-13T14:27:37.960Z"}

// TestStepsFixtures is step 2's check: each way the koto read can go, read
// through the route against the fake koto. Only running root workflows are
// shown, latest first; no running workflow or no folder is none, and every
// way the read can fail is unreadable, with no run in the answer.
func TestStepsFixtures(t *testing.T) {
	e := newStepsEnv(t)
	task := fixture.TaskName

	running := func(t *testing.T, stdout string, want ...pagedata.StepRun) {
		t.Helper()
		e.koto(t, stdout, 0, 0, false)
		doc, calls := e.steps(t, task)
		if doc.Status != pagedata.StepsRunning || !reflect.DeepEqual(doc.Runs, want) {
			t.Fatalf("steps = %+v, want running with %+v", doc, want)
		}
		if len(calls) != 1 || !reflect.DeepEqual(calls[0].Args, stepsArgs(e.l.Instance)) {
			t.Fatalf("koto calls = %+v, want one steps listing of %s", calls, e.l.Instance)
		}
	}
	unreadable := func(t *testing.T, doc pagedata.Steps) {
		t.Helper()
		if doc.Status != pagedata.StepsUnreadable || doc.Runs != nil {
			t.Fatalf("steps = %+v, want unreadable with no runs", doc)
		}
	}

	t.Run("filter keeps only the running root workflow", func(t *testing.T) {
		running(t, sessions(anchorRow, childRow, doneRow, cancelRow, scopeX, openRow), scopeXRun)
	})
	t.Run("order puts the later activity first", func(t *testing.T) {
		running(t, sessions(
			root("earlier", "hop_brief", "running", "workflow", "2026-12-13T09:00:00Z"),
			root("later", "hop_plan", "running", "workflow", "2026-12-13T11:00:00.5Z"),
		),
			pagedata.StepRun{ID: "later", State: "hop_plan", LastActivity: "2026-12-13T11:00:00.5Z"},
			pagedata.StepRun{ID: "earlier", State: "hop_brief", LastActivity: "2026-12-13T09:00:00Z"})
	})
	t.Run("order breaks a tie by id", func(t *testing.T) {
		running(t, sessions(
			root("b-run", "s2", "running", "workflow", "2026-12-13T10:00:00Z"),
			root("a-run", "s1", "running", "workflow", "2026-12-13T10:00:00Z"),
		),
			pagedata.StepRun{ID: "a-run", State: "s1", LastActivity: "2026-12-13T10:00:00Z"},
			pagedata.StepRun{ID: "b-run", State: "s2", LastActivity: "2026-12-13T10:00:00Z"})
	})
	t.Run("an unreadable child row doesn't stop the read", func(t *testing.T) {
		running(t, sessions(scopeX, `{"id":"scope-x.bad","status":"unreadable","parent_workflow":"scope-x"}`), scopeXRun)
	})
	t.Run("an unreadable anchor row doesn't stop the read", func(t *testing.T) {
		running(t, sessions(scopeX, `{"id":"anchor-bad","status":"unreadable","kind":"anchor","parent_workflow":null}`), scopeXRun)
	})

	for _, c := range []struct{ name, stdout string }{
		{"none when koto lists no session", sessions()},
		{"none when every row is left out", sessions(anchorRow, childRow, doneRow, cancelRow, openRow)},
	} {
		t.Run(c.name, func(t *testing.T) {
			e.koto(t, c.stdout, 0, 0, false)
			doc, calls := e.steps(t, task)
			if doc.Status != pagedata.StepsNone || doc.Runs != nil || len(calls) != 1 {
				t.Fatalf("steps = %+v after %d koto calls, want none with no runs after one", doc, len(calls))
			}
		})
	}

	// koto 0.51.0's own answers, as it prints them. Under the cloud backend a
	// listing it hasn't made lately lists the whole bucket first, for far
	// longer than kotorun.Timeout; the fake koto stands in for that with
	// cloud.sleep.txt. The read runs koto on its local backend, which lists
	// the same rows: under --execution-dir koto leaves out every row that
	// exists only in the bucket, which excluded_remote_only counts.
	koto051 := func(t *testing.T, stdout string) (pagedata.Steps, []fixture.Call) {
		t.Helper()
		// The host's own session settings stay out, so only these reach
		// bunki-core; t.Setenv puts each back when the subtest ends.
		for _, kv := range os.Environ() {
			if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "KOTO_SESSION_") {
				t.Setenv(name, "")
				_ = os.Unsetenv(name)
			}
		}
		t.Setenv("KOTO_SESSION_BACKEND", "cloud")
		t.Setenv("KOTO_SESSION_CLOUD_SECRET_KEY", "must-not-reach-koto")
		path := filepath.Join(e.l.KotoDir, "cloud.sleep.txt")
		if err := os.WriteFile(path, []byte(jsonInt(5)), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Remove(path) })
		// koto 0.51.0 has no --steps: only the plain answer is written, so
		// the fake refuses the steps listing as koto 0.51.0 does.
		e.plainKoto(t, stdout, 0, 0, false)
		doc, calls := e.steps(t, task)
		refusedThenPlain(t, calls, e.l.Instance)
		for _, c := range calls {
			// Names only in the message: a setting's value can be a credential.
			var names []string
			local := false
			for _, kv := range c.Env {
				if name, value, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "KOTO_SESSION_") {
					names = append(names, name)
					local = local || (name == "KOTO_SESSION_BACKEND" && value == "local")
				}
			}
			if len(names) != 1 || !local {
				t.Errorf("koto %q got the session settings %q, want only KOTO_SESSION_BACKEND, set to local", c.Args, names)
			}
		}
		return doc, calls
	}
	t.Run("koto 0.51.0 listing no session under the cloud backend is none", func(t *testing.T) {
		stdout := "{\n  \"excluded_remote_only\": 3,\n  \"sessions\": []\n}\n"
		doc, _ := koto051(t, stdout)
		if doc.Status != pagedata.StepsNone || doc.Runs != nil {
			t.Fatalf("steps = %+v for koto 0.51.0's answer %q, want none with no runs", doc, stdout)
		}
	})
	t.Run("koto 0.51.0 listing a running workflow under the cloud backend", func(t *testing.T) {
		stdout := `{
  "excluded_remote_only": 3,
  "sessions": [
    {
      "created_at": "2026-12-15T19:14:46.270Z",
      "execution_dir": "` + e.l.Instance + `",
      "failure": false,
      "finished_at": "2026-12-15T19:25:00.224Z",
      "id": "issue_84",
      "parent_workflow": null,
      "session_id": "00000000-0000-4000-8000-000000000084",
      "state": "reproduce",
      "status": "running",
      "template_hash": "0000000000000000000000000000000000000000000000000000000000000084",
      "template_source_status": {
        "exists": true,
        "machine_id": "00000000000000000000000000000084",
        "path": "/opt/templates"
      }
    }
  ]
}
`
		doc, _ := koto051(t, stdout)
		want := []pagedata.StepRun{{ID: "issue_84", State: "reproduce", LastActivity: "2026-12-15T19:25:00.224Z"}}
		if doc.Status != pagedata.StepsRunning || !reflect.DeepEqual(doc.Runs, want) {
			t.Fatalf("steps = %+v for koto 0.51.0's answer %q, want running with %+v", doc, stdout, want)
		}
	})

	for _, c := range []struct{ name, task, status string }{
		{"none for a folder that doesn't exist", stepsGone, pagedata.StepsNone},
		{"unreadable for /a/../b", stepsDotDot, pagedata.StepsUnreadable},
		{"unreadable for an unclean path to a folder that exists", stepsDotDotDir, pagedata.StepsUnreadable},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc, calls := e.steps(t, c.task)
			if doc.Status != c.status || doc.Runs != nil {
				t.Fatalf("steps = %+v, want %s with no runs", doc, c.status)
			}
			if len(calls) != 0 {
				t.Fatalf("koto ran for %s: %+v", c.task, calls)
			}
		})
	}
	t.Run("no step read for a session with no instance path", func(t *testing.T) {
		before := len(e.kotoCalls(t))
		status, body := do(t, "GET", e.s.base+"api/tasks/steps-0004-no-path/steps", "", map[string]string{guard.CredentialHeader: e.cred})
		if status != 404 {
			t.Fatalf("steps of a session the task list refuses = %d %s, want 404", status, body)
		}
		if n := len(e.kotoCalls(t)); n != before {
			t.Fatalf("koto ran %d times for a session with no instance path", n-before)
		}
	})

	t.Run("unreadable with no koto on the search path", func(t *testing.T) {
		bin := filepath.Join(e.l.KotoDir, "koto")
		aside := filepath.Join(e.l.Root, "koto-aside")
		if err := os.Rename(bin, aside); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Rename(aside, bin); err != nil {
				t.Fatal(err)
			}
		})
		doc, calls := e.steps(t, task)
		unreadable(t, doc)
		if len(calls) != 0 {
			t.Fatalf("koto calls = %+v with no koto", calls)
		}
	})
	big := strings.TrimSuffix(sessions(scopeX), "\n")
	big += strings.Repeat(" ", 2<<20-len(big)) + "\n"
	for _, c := range []struct {
		name, stdout string
		exit         int
		// fallsBack is set where the steps listing's answer has the read
		// run the plain listing, which then fails the same way.
		fallsBack bool
	}{
		{"exit 3", sessions(scopeX), 3, false},
		{"exit 2", sessions(scopeX), 2, true},
		{"not json", "not json\n", 0, false},
		{"an object without a sessions array", `{"excluded_remote_only":0}` + "\n", 0, false},
		{"2 MiB", big, 0, true},
		{"a kept row without id", sessions(`{"state":"hop_prd","status":"running","kind":"workflow","parent_workflow":null,"finished_at":"2026-12-13T14:27:37.960Z"}`), 0, false},
		{"a kept row without state", sessions(`{"id":"scope-y","status":"running","kind":"workflow","parent_workflow":null,"finished_at":"2026-12-13T14:27:37.960Z"}`), 0, false},
		{"a kept row without finished_at", sessions(`{"id":"scope-y","state":"hop_prd","status":"running","kind":"workflow","parent_workflow":null}`), 0, false},
		{"an unreadable root row", sessions(scopeX, `{"id":"scope-bad","status":"unreadable","kind":"workflow","parent_workflow":null}`), 0, false},
	} {
		t.Run("unreadable for "+c.name, func(t *testing.T) {
			e.koto(t, c.stdout, c.exit, 0, false)
			doc, calls := e.steps(t, task)
			unreadable(t, doc)
			if c.fallsBack {
				refusedThenPlain(t, calls, e.l.Instance)
			} else if len(calls) != 1 || !reflect.DeepEqual(calls[0].Args, stepsArgs(e.l.Instance)) {
				t.Fatalf("koto calls = %+v, want the steps listing alone", calls)
			}
		})
	}

	// The history each run carries, from koto 0.53.0's steps listing.
	withSteps := func(row, steps string) string {
		return strings.TrimSuffix(row, "}") + `,"steps":` + steps + "}"
	}
	entry := func(state, at string) string { return `{"state":"` + state + `","entered_at":"` + at + `"}` }
	complete := func(entries ...string) string {
		return `{"complete":true,"reason":null,"entries":[` + strings.Join(entries, ",") + `]}`
	}
	history := []pagedata.StepEntry{
		{State: "entry", EnteredAt: "2026-12-13T14:00:00.100Z"},
		{State: "hop_brief", EnteredAt: "2026-12-13T14:05:00.200Z"},
		{State: "hop_prd", EnteredAt: "2026-12-13T14:10:00.300Z"},
		{State: "hop_brief", EnteredAt: "2026-12-13T14:15:00.400Z"},
		{State: "hop_prd", EnteredAt: "2026-12-13T14:20:00Z"},
	}
	var whole []string
	for _, h := range history {
		whole = append(whole, entry(h.State, h.EnteredAt))
	}
	withHistory := scopeXRun
	withHistory.History = history
	t.Run("history: the whole history, repeats kept, in koto's order", func(t *testing.T) {
		running(t, sessions(withSteps(scopeX, complete(whole...)), anchorRow), withHistory)
	})
	t.Run("history: a run on its first state has one entry", func(t *testing.T) {
		first := scopeXRun
		first.History = []pagedata.StepEntry{{State: "hop_prd", EnteredAt: "2026-12-13T14:27:37.960Z"}}
		running(t, sessions(withSteps(scopeX, complete(entry("hop_prd", "2026-12-13T14:27:37.960Z")))), first)
	})
	t.Run("history: each run's history stands on its own", func(t *testing.T) {
		other := root("other-run", "s2", "running", "workflow", "2026-12-13T14:00:00Z")
		running(t, sessions(withSteps(scopeX, complete(whole...)),
			withSteps(other, `{"complete":false,"reason":"truncated_tail","entries":[`+entry("s1", "2026-12-13T13:00:00Z")+`]}`)),
			withHistory, pagedata.StepRun{ID: "other-run", State: "s2", LastActivity: "2026-12-13T14:00:00Z"})
	})
	var many []string
	for i := 0; i < 1001; i++ {
		many = append(many, entry("hop_prd", "2026-12-13T14:27:37.960Z"))
	}
	for _, c := range []struct{ name, row string }{
		{"no steps", scopeX},
		{"truncated_tail", withSteps(scopeX, `{"complete":false,"reason":"truncated_tail","entries":[`+entry("hop_prd", "2026-12-13T14:27:37.960Z")+`]}`)},
		{"empty entries", withSteps(scopeX, complete())},
		{"over 1000 entries", withSteps(scopeX, complete(many...))},
		{"a last entry that isn't the run's state", withSteps(scopeX, complete(entry("hop_prd", "2026-12-13T14:00:00Z"), entry("hop_design", "2026-12-13T14:27:37.960Z")))},
		{"a bad time", withSteps(scopeX, complete(entry("hop_prd", "13 December 2026")))},
		{"an overlong time", withSteps(scopeX, complete(entry("hop_prd", "2026-12-13T14:27:37.96000000000000000000Z")))},
		{"a bad name", withSteps(scopeX, complete(entry("hop"+"\u202e"+"prd", "2026-12-13T14:00:00Z"), entry("hop_prd", "2026-12-13T14:27:37.960Z")))},
	} {
		t.Run("history: none for "+c.name+", the run still shown", func(t *testing.T) {
			running(t, sessions(c.row), scopeXRun)
		})
	}

	// koto refusing --steps, or a steps answer over the cap, has the read
	// list again without --steps, inside the same 3 seconds.
	t.Run("a refusal, then the plain listing", func(t *testing.T) {
		e.plainKoto(t, sessions(scopeX, anchorRow), 0, 0, false)
		doc, calls := e.steps(t, task)
		if doc.Status != pagedata.StepsRunning || !reflect.DeepEqual(doc.Runs, []pagedata.StepRun{scopeXRun}) {
			t.Fatalf("steps = %+v, want running with %+v and no history", doc, scopeXRun)
		}
		refusedThenPlain(t, calls, e.l.Instance)
	})
	t.Run("a refusal, then a plain listing past the deadline, unreadable within 4 seconds", func(t *testing.T) {
		e.plainKoto(t, sessions(scopeX), 0, 10, false)
		began := time.Now()
		doc, calls := e.steps(t, task)
		took := time.Since(began)
		unreadable(t, doc)
		refusedThenPlain(t, calls, e.l.Instance)
		if took > 4*time.Second {
			t.Fatalf("the read took %s, want at most 4s", took)
		}
	})
	t.Run("a steps answer over the cap, then a plain listing that fits", func(t *testing.T) {
		e.plainKoto(t, sessions(scopeX), 0, 0, false)
		e.stepsKoto(t, big, 0, 0, false)
		doc, calls := e.steps(t, task)
		if doc.Status != pagedata.StepsRunning || !reflect.DeepEqual(doc.Runs, []pagedata.StepRun{scopeXRun}) {
			t.Fatalf("steps = %+v, want running with %+v and no history", doc, scopeXRun)
		}
		refusedThenPlain(t, calls, e.l.Instance)
	})
	t.Run("a refusal, then koto failing", func(t *testing.T) {
		e.plainKoto(t, sessions(scopeX), 3, 0, false)
		doc, calls := e.steps(t, task)
		unreadable(t, doc)
		refusedThenPlain(t, calls, e.l.Instance)
	})
	t.Run("a steps listing failing otherwise isn't read again", func(t *testing.T) {
		e.plainKoto(t, sessions(scopeX), 0, 0, false)
		e.stepsKoto(t, sessions(scopeX), 1, 0, false)
		doc, calls := e.steps(t, task)
		unreadable(t, doc)
		if len(calls) != 1 || !reflect.DeepEqual(calls[0].Args, stepsArgs(e.l.Instance)) {
			t.Fatalf("koto calls = %+v, want the steps listing alone", calls)
		}
	})

	t.Run("unreadable within 4 seconds for a koto that sleeps 10", func(t *testing.T) {
		e.koto(t, sessions(scopeX), 0, 10, false)
		began := time.Now()
		doc, _ := e.steps(t, task)
		took := time.Since(began)
		unreadable(t, doc)
		if took > 4*time.Second {
			t.Fatalf("the read took %s, want at most 4s", took)
		}
		t.Logf("answered unreadable after %s", took.Round(time.Millisecond))
	})
	t.Run("no process left of a koto that ignores SIGTERM", func(t *testing.T) {
		e.koto(t, sessions(scopeX), 0, 10, true)
		began := time.Now()
		doc, calls := e.steps(t, task)
		unreadable(t, doc)
		if len(calls) != 1 || calls[0].Pid <= 0 {
			t.Fatalf("koto calls = %+v, want one with its pid", calls)
		}
		time.Sleep(time.Until(began.Add(4 * time.Second)))
		if err := syscall.Kill(-calls[0].Pid, 0); !errors.Is(err, syscall.ESRCH) {
			t.Fatalf("koto's process group %d is still there 4s after the read began (kill -0: %v)", calls[0].Pid, err)
		}
	})
}

// fetched is one steps read made from a goroutine of its own.
type fetched struct {
	status int
	doc    pagedata.Steps
	err    error
	took   time.Duration
}

// fetchSteps reads task id's steps under ctx without failing the test, so
// it can run beside other reads; the answer arrives on the channel.
func (e stepsEnv) fetchSteps(ctx context.Context, id string) chan fetched {
	out := make(chan fetched, 1)
	go func() {
		began := time.Now()
		req, err := http.NewRequestWithContext(ctx, "GET", e.s.base+"api/tasks/"+id+"/steps", nil)
		if err != nil {
			out <- fetched{err: err}
			return
		}
		req.Header.Set(guard.CredentialHeader, e.cred)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			out <- fetched{err: err, took: time.Since(began)}
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		f := fetched{status: resp.StatusCode, err: err, took: time.Since(began)}
		if err == nil && resp.StatusCode == 200 {
			f.err = json.Unmarshal(body, &f.doc)
		}
		out <- f
	}()
	return out
}

// waitKotoCalls waits up to 5 seconds for the fake koto's log to hold n
// calls, and returns them.
func (e stepsEnv) waitKotoCalls(t *testing.T, n int) []fixture.Call {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; {
		calls := e.kotoCalls(t)
		if len(calls) >= n {
			return calls
		}
		if time.Now().After(deadline) {
			t.Fatalf("koto ran %d times, want %d", len(calls), n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// running checks a fetched read answered task id's document with the
// fixture's one running workflow.
func (e stepsEnv) running(t *testing.T, f fetched, name string) {
	t.Helper()
	if f.err != nil || f.status != 200 {
		t.Fatalf("steps of %s = %d (%v), want 200", name, f.status, f.err)
	}
	want := pagedata.Steps{Schema: pagedata.StepsSchema, TaskID: e.ids[name], Status: pagedata.StepsRunning, Runs: []pagedata.StepRun{scopeXRun}}
	if !reflect.DeepEqual(f.doc, want) {
		t.Fatalf("steps of %s = %+v, want %+v", name, f.doc, want)
	}
}

// noOverlap fails when two koto calls ran at once: every call sleeps sleep,
// so the next call can't start sooner than that after one before it.
func noOverlap(t *testing.T, calls []fixture.Call, sleep time.Duration) {
	t.Helper()
	for i := 1; i < len(calls); i++ {
		if gap := calls[i].At.Sub(calls[i-1].At); gap < sleep-10*time.Millisecond {
			t.Fatalf("koto calls %d and %d started %s apart while each takes %s: they overlapped", i-1, i, gap, sleep)
		}
	}
}

// TestStepsRouteSharesReads is step 4's check through bunki-core and the
// fake koto: requests for one folder made while its koto read runs share
// it, only reads that start koto count against the two slots, a third
// folder gets 503 at once while both are taken, and a waiter that goes away
// leaves the read running for the others.
func TestStepsRouteSharesReads(t *testing.T) {
	e := newStepsEnv(t)
	bg := context.Background()
	slow := func(t *testing.T, secs int) {
		e.koto(t, sessions(scopeX), 0, secs, false)
	}

	t.Run("two requests for one task share one koto call", func(t *testing.T) {
		slow(t, 1)
		before := len(e.kotoCalls(t))
		a := e.fetchSteps(bg, e.ids[fixture.TaskName])
		e.waitKotoCalls(t, before+1)
		b := e.fetchSteps(bg, e.ids[fixture.TaskName])
		e.running(t, <-a, fixture.TaskName)
		e.running(t, <-b, fixture.TaskName)
		if calls := e.kotoCalls(t)[before:]; len(calls) != 1 {
			t.Fatalf("koto calls = %d, want one", len(calls))
		}
	})

	t.Run("two tasks in one folder share one koto call, each with its own task_id", func(t *testing.T) {
		slow(t, 1)
		before := len(e.kotoCalls(t))
		a := e.fetchSteps(bg, e.ids[fixture.TaskName])
		b := e.fetchSteps(bg, e.ids[stepsShared])
		e.running(t, <-a, fixture.TaskName)
		e.running(t, <-b, stepsShared)
		calls := e.kotoCalls(t)[before:]
		if len(calls) != 1 || !sameDir(t, calls[0].Dir, e.l.Instance) {
			t.Fatalf("koto calls = %+v, want one listing of %s", calls, e.l.Instance)
		}
	})

	t.Run("a third folder gets 503 at once while two reads hold the slots", func(t *testing.T) {
		slow(t, 2)
		before := len(e.kotoCalls(t))
		a := e.fetchSteps(bg, e.ids[stepsOtherA])
		b := e.fetchSteps(bg, e.ids[stepsOtherB])
		e.waitKotoCalls(t, before+2)

		third := <-e.fetchSteps(bg, e.ids[fixture.TaskName])
		if third.err != nil || third.status != 503 || third.took > 500*time.Millisecond {
			t.Fatalf("the third folder's read = %d (%v) after %s, want 503 at once", third.status, third.err, third.took)
		}
		for _, c := range []struct{ name, status string }{
			{stepsGone, pagedata.StepsNone},
			{stepsDotDot, pagedata.StepsUnreadable},
			{stepsDotDotDir, pagedata.StepsUnreadable},
		} {
			f := <-e.fetchSteps(bg, e.ids[c.name])
			if f.err != nil || f.status != 200 || f.doc.Status != c.status || f.doc.TaskID != e.ids[c.name] {
				t.Fatalf("%s with both slots held = %d %+v (%v), want %s", c.name, f.status, f.doc, f.err, c.status)
			}
		}
		if n := len(e.kotoCalls(t)) - before; n != 2 {
			t.Fatalf("koto ran %d times while the slots were held, want only the two holding them", n)
		}

		e.running(t, <-a, stepsOtherA)
		e.running(t, <-b, stepsOtherB)
		// The fake koto still sleeps 2 seconds, so every call this test
		// makes takes at least a second, which noOverlapPerFolder counts on.
		e.running(t, <-e.fetchSteps(bg, e.ids[fixture.TaskName]), fixture.TaskName)
		calls := e.kotoCalls(t)[before:]
		if len(calls) != 3 || !sameDir(t, calls[2].Dir, e.l.Instance) {
			t.Fatalf("koto calls = %+v, want the refused folder read once a slot freed", calls)
		}
	})

	for _, starter := range []bool{true, false} {
		name := "a joiner that goes away leaves the read running"
		if starter {
			name = "a starter that goes away leaves the read running"
		}
		t.Run(name, func(t *testing.T) {
			slow(t, 1)
			before := len(e.kotoCalls(t))
			ctx, cancel := context.WithCancel(bg)
			defer cancel()
			startCtx, joinCtx := bg, ctx
			if starter {
				startCtx, joinCtx = ctx, bg
			}
			first := e.fetchSteps(startCtx, e.ids[fixture.TaskName])
			e.waitKotoCalls(t, before+1)
			second := e.fetchSteps(joinCtx, e.ids[stepsShared])
			time.Sleep(200 * time.Millisecond)
			cancel()

			gone, stays, staysName := second, first, fixture.TaskName
			if starter {
				gone, stays, staysName = first, second, stepsShared
			}
			if f := <-gone; f.err == nil {
				t.Fatalf("the cancelled request got %d, want it cut off", f.status)
			}
			e.running(t, <-stays, staysName)
			if n := len(e.kotoCalls(t)) - before; n != 1 {
				t.Fatalf("koto ran %d times, want once", n)
			}
		})
	}

	noOverlapPerFolder(t, e.kotoCalls(t))
}

// noOverlapPerFolder fails when two koto calls for one folder ran at once
// in TestStepsRouteSharesReads, where the fake koto sleeps at least a
// second on every call: no two calls for a folder may start less than that
// apart.
func noOverlapPerFolder(t *testing.T, calls []fixture.Call) {
	t.Helper()
	byDir := map[string][]fixture.Call{}
	for _, c := range calls {
		byDir[c.Dir] = append(byDir[c.Dir], c)
	}
	for _, cs := range byDir {
		noOverlap(t, cs, time.Second)
	}
}

// TestStepsRouteQuitEndsTheRead stops bunki-core while a steps read waits
// on a koto that ignores SIGTERM: bunki-core exits within ShutdownLimit and
// koto's process group is gone.
func TestStepsRouteQuitEndsTheRead(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, stop := startIn(t, l, l.Path(), filepath.Join(t.TempDir(), "data"))
	e := stepsEnv{l: l, s: s, cred: s.exchange(t)}
	e.ids = map[string]string{fixture.TaskName: s.taskID(t, e.cred)}
	e.koto(t, sessions(scopeX), 0, 10, true)
	read := e.fetchSteps(context.Background(), e.ids[fixture.TaskName])
	calls := e.waitKotoCalls(t, 1)

	began := time.Now()
	stop()
	took := time.Since(began)
	if took > api.ShutdownLimit {
		t.Fatalf("bunki-core took %s to stop with a steps read in flight, want at most %s", took, api.ShutdownLimit)
	}
	if err := syscall.Kill(-calls[0].Pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("koto's process group %d is still there after bunki-core stopped (kill -0: %v)", calls[0].Pid, err)
	}
	<-read
	t.Logf("stopped after %s", took.Round(time.Millisecond))
}

// TestStepsRouteUnderLoad lists 20 tasks, each in its own folder, selects
// one and has two pages poll it four times as the page does: a read on
// selection, then the task list and the step every 5 seconds, never a
// second step read while one is in flight. The fake koto takes a second
// per listing. Its log then holds calls only for the selected task's
// folder, never two at once, and fewer than one per poll per page plus one per
// selection: that many would mean the pages never shared a koto run.
func TestStepsRouteUnderLoad(t *testing.T) {
	const (
		tasks    = 20
		pages    = 2
		poll     = 5 * time.Second
		duration = 22 * time.Second // four polls, and the last one's reads
	)
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	listed := []fixture.Listed{{SessionID: fixture.SessionID, Name: fixture.TaskName, InstancePath: l.Instance, Exists: "yes"}}
	for i := 1; i < tasks; i++ {
		dir := filepath.Join(l.Workspace, fmt.Sprintf("load-%02d", i))
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		listed = append(listed, fixture.Listed{SessionID: fmt.Sprintf("load-%04d", i), Name: fmt.Sprintf("load-%02d", i), InstancePath: dir, Exists: "yes"})
	}
	listSessions(t, l, listed)
	s := start(t, l, l.Path())
	e := stepsEnv{l: l, s: s, cred: s.exchange(t)}
	status, body := do(t, "GET", s.base+"api/tasks", "", map[string]string{guard.CredentialHeader: e.cred})
	var list pagedata.TaskList
	if err := json.Unmarshal(body, &list); status != 200 || err != nil || len(list.Tasks) != tasks {
		t.Fatalf("task list = %d with %d tasks, want %d: %s", status, len(list.Tasks), tasks, body)
	}
	e.ids = map[string]string{}
	for _, entry := range list.Tasks {
		e.ids[entry.Name] = entry.ID
	}
	e.koto(t, sessions(scopeX), 0, 1, false)

	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()
	var wg sync.WaitGroup
	failures := make(chan string, 1000)
	for p := 0; p < pages; p++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var inFlight atomic.Bool
			read := func() {
				if !inFlight.CompareAndSwap(false, true) {
					return
				}
				go func() {
					defer inFlight.Store(false)
					f := <-e.fetchSteps(context.Background(), e.ids[fixture.TaskName])
					if f.err != nil || (f.status == 200 && f.doc.Status != pagedata.StepsRunning) || (f.status != 200 && f.status != 503) {
						failures <- fmt.Sprintf("a step read got %d %+v (%v)", f.status, f.doc, f.err)
					}
				}()
			}
			read() // the selection
			tick := time.NewTicker(poll)
			defer tick.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
					go func() { <-e.fetchList(context.Background()) }()
					read()
				}
			}
		}()
	}
	wg.Wait()
	time.Sleep(2 * time.Second) // the last reads answer
	close(failures)
	for f := range failures {
		t.Error(f)
	}

	calls := e.kotoCalls(t)
	for _, c := range calls {
		if !sameDir(t, c.Dir, l.Instance) {
			t.Fatalf("koto ran for %s, want only the selected task's folder %s", c.Dir, l.Instance)
		}
	}
	noOverlap(t, calls, time.Second)
	if asked := pages * (int(duration/poll) + 1); len(calls) == 0 || len(calls) >= asked {
		t.Fatalf("koto ran %d times in %s, want at least once and fewer than the %d times the two pages asked", len(calls), duration, asked)
	}
	t.Logf("koto ran %d times for two pages polling every %s for %s", len(calls), poll, duration)
}

// fetchList reads the task list as a page's poll does, without failing the
// test from its goroutine.
func (e stepsEnv) fetchList(ctx context.Context) chan error {
	out := make(chan error, 1)
	go func() {
		req, err := http.NewRequestWithContext(ctx, "GET", e.s.base+"api/tasks", nil)
		if err != nil {
			out <- err
			return
		}
		req.Header.Set(guard.CredentialHeader, e.cred)
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
		out <- err
	}()
	return out
}
