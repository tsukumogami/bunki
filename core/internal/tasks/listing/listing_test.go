package listing

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/spelling"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

func printing(stdout string, code int) Source {
	return Source{Run: func(context.Context) (niwarun.Result, error) {
		return niwarun.Result{Stdout: []byte(stdout), ExitCode: code}, nil
	}}
}

const oneSession = `{"schema":"niwa.session.list/v1",
"workspaces":[{"root":"/ws","names":["ws"],"state":"ok"},{"root":"/broken","names":["b"],"state":"sessions-unreadable"}],
"sessions":[{"session":{"dispatch_id":"d1","session_id":"s1","short_id":"s1a2","session_name":"fix the report",
"instance_name":"inst","instance_path":"/ws/inst","workspace_root":"/ws","agent":"claude"},
"exists":"yes","has_instance":true,"created":"2026-11-30T10:00:00Z"}]}`

// v045Output is what niwa v0.45.0 prints on stdout for `sessions --json`:
// nothing, since cobra writes the unknown-command error to stderr.
const v045Output = ""

func TestListingDocument(t *testing.T) {
	r := printing(oneSession, 0).Sessions(context.Background(), tasks.Roots{})
	if r.Mode != tasks.ModeListing {
		t.Fatalf("mode = %q", r.Mode)
	}
	if len(r.Sessions) != 1 {
		t.Fatalf("got %d sessions, want 1", len(r.Sessions))
	}
	s := r.Sessions[0]
	if s.DispatchID != "d1" || s.SessionID != "s1" || s.ShortID != "s1a2" || s.SessionName != "fix the report" ||
		s.InstancePath != "/ws/inst" || s.WorkspaceRoot != "/ws" || s.Agent != "claude" || s.Created == nil {
		t.Fatalf("session = %+v", s)
	}
	if len(r.Problems) != 1 || r.Problems[0].Subject != "/broken" || !r.Problems[0].Workspace ||
		!strings.Contains(r.Problems[0].Error, "unreadable") {
		t.Fatalf("problems = %+v, want one naming /broken as unreadable", r.Problems)
	}
	want := []tasks.Workspace{{Root: "/ws", State: tasks.WorkspaceOK}, {Root: "/broken", State: tasks.WorkspaceSessionsUnreadable}}
	if !slices.Equal(r.Workspaces, want) {
		t.Fatalf("workspaces = %+v, want %+v", r.Workspaces, want)
	}
}

// A workspace niwa couldn't read is a problem that names it, says what's wrong
// and, where niwa only couldn't get to its sessions, says they're still there.
// One it read, and one that's gone, are none.
func TestListingNamesEachWorkspaceItCouldntRead(t *testing.T) {
	for state, want := range map[string]string{
		"ok":                  "",
		"root-missing":        "",
		"not-a-workspace":     "",
		"root-unreadable":     "niwa can't open this workspace's folder, so its sessions aren't listed. They're still there.",
		"mid-refresh":         "niwa's refresh of this workspace stopped partway, so its sessions aren't listed. They're still there.",
		"sessions-unreadable": "this workspace's sessions are unreadable: niwa couldn't read its session records",
	} {
		out := strings.Replace(oneSession, `"state":"sessions-unreadable"`, `"state":"`+state+`"`, 1)
		r := printing(out, 0).Sessions(context.Background(), tasks.Roots{})
		var problems []tasks.Problem
		if want != "" {
			problems = []tasks.Problem{{Subject: "/broken", Error: want, Workspace: true}}
		}
		if !slices.Equal(r.Problems, problems) {
			t.Errorf("%s: problems = %+v, want %+v", state, r.Problems, problems)
		}
		if len(r.Sessions) != 1 || r.Unread {
			t.Errorf("%s: %d sessions and unread %v, want the other workspace's one session", state, len(r.Sessions), r.Unread)
		}
	}
}

// TestListingWithCurrentName parses what niwa v0.59.1 printed for a workspace
// holding a session renamed after dispatch, one never renamed, one whose job
// entry is gone and one whose new name niwa left out (testdata/niwa's
// v0.59.1-current-name, whose README says how it was made).
func TestListingWithCurrentName(t *testing.T) {
	out, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "testdata", "niwa", "v0.59.1-current-name", "stdout.txt"))
	if err != nil {
		t.Fatal(err)
	}
	r := printing(string(out), 0).Sessions(context.Background(), tasks.Roots{})
	if r.Unread || len(r.Problems) != 0 {
		t.Fatalf("unread %v, problems %+v", r.Unread, r.Problems)
	}
	want := []struct{ session, current string }{
		{"report-export", "Report export – take 2"},
		{"flaky-retry", "flaky-retry"},
		{"gone-task", ""},
		{"bidi-task", ""},
	}
	if len(r.Sessions) != len(want) {
		t.Fatalf("got %d sessions, want %d", len(r.Sessions), len(want))
	}
	for i, w := range want {
		if s := r.Sessions[i]; s.SessionName != w.session || s.CurrentName != w.current {
			t.Fatalf("session %d: session_name %q current_name %q, want %q and %q", i, s.SessionName, s.CurrentName, w.session, w.current)
		}
	}
	_, list := tasks.Shape(r, tasks.Roots{})
	names := []string{}
	for _, e := range list.Tasks {
		names = append(names, e.Name)
	}
	if strings.Join(names, ",") != "Report export – take 2,flaky-retry,gone-task,bidi-task" {
		t.Fatalf("task names = %q", names)
	}
}

// A niwa that predates current_name (before v0.57.0) leaves the field out,
// and the session reads with none.
func TestListingWithoutCurrentName(t *testing.T) {
	r := printing(oneSession, 0).Sessions(context.Background(), tasks.Roots{})
	if s := r.Sessions[0]; s.CurrentName != "" {
		t.Fatalf("current name = %q, want none", s.CurrentName)
	}
}

// TestListingWithDispatchRole parses what a niwa built from main at
// f506ff840 (niwa#1173, the first niwa with dispatch_role) printed for a
// workspace holding a session of each role, one dispatched without a role
// and one a hook wrote (testdata/niwa's main-f506ff840-dispatch-role, whose
// README says how it was made). Each task entry carries the role niwa gave.
func TestListingWithDispatchRole(t *testing.T) {
	out, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "testdata", "niwa", "main-f506ff840-dispatch-role", "stdout.txt"))
	if err != nil {
		t.Fatal(err)
	}
	r := printing(string(out), 0).Sessions(context.Background(), tasks.Roots{})
	if r.Unread || len(r.Problems) != 0 {
		t.Fatalf("unread %v, problems %+v", r.Unread, r.Problems)
	}
	want := map[string]string{
		"lead-director":     "director",
		"stopped-director":  "director",
		"lane-manager":      "manager",
		"solo-manager":      "manager",
		"stopped-manager":   "manager",
		"lane-unit":         "worker",
		"solo-manager-unit": "worker",
		"lone-worker":       "worker",
		"stopped-worker":    "worker",
		"no-role-dispatch":  "none",
		"hook-session":      "none",
	}
	if len(r.Sessions) != len(want) {
		t.Fatalf("got %d sessions, want %d", len(r.Sessions), len(want))
	}
	_, list := tasks.Shape(r, tasks.Roots{})
	if len(list.Tasks) != len(want) {
		t.Fatalf("got %d tasks, want %d", len(list.Tasks), len(want))
	}
	for _, e := range list.Tasks {
		if w, ok := want[e.Name]; !ok || e.DispatchRole != w {
			t.Errorf("task %q: dispatch_role %q, want %q", e.Name, e.DispatchRole, w)
		}
	}
}

// A niwa that predates dispatch_role leaves the key out, and the task entry
// carries no role, so the page keeps the tree it drew before.
func TestListingWithoutDispatchRole(t *testing.T) {
	r := printing(oneSession, 0).Sessions(context.Background(), tasks.Roots{})
	if s := r.Sessions[0]; s.DispatchRole != nil {
		t.Fatalf("dispatch role = %q, want none given", *s.DispatchRole)
	}
	_, list := tasks.Shape(r, tasks.Roots{})
	if e := list.Tasks[0]; e.DispatchRole != "" {
		t.Fatalf("task dispatch_role = %q, want it left out", e.DispatchRole)
	}
}

// TestListingWithMode reads a row's mode and activity: a row without them,
// each activity niwa writes, a mode it couldn't read, and an activity bunki
// doesn't know. Only a time, none and beyond-read say when a person was there;
// everything else is can't tell.
func TestListingWithMode(t *testing.T) {
	at := time.Date(2026, 12, 20, 2, 33, 29, 0, time.UTC)
	for _, c := range []struct {
		facts string
		mode  string
		known bool
		at    *time.Time
	}{
		{``, "", false, nil},
		{`"mode":{"value":"auto","set_by":"dispatch"},`, "auto", false, nil},
		{`"mode":{"value":"interactive","set_by":"dispatch"},`, "interactive", false, nil},
		{`"mode":{"unreadable":true},`, "", false, nil},
		{`"mode":{"value":"auto","unreadable":true},`, "", false, nil},
		{`"activity":{"state":"at","at":"2026-12-20T02:33:29Z"},`, "", true, &at},
		{`"activity":{"state":"none"},`, "", true, nil},
		{`"activity":{"state":"unknown","reason":"beyond-read"},`, "", true, nil},
		{`"activity":{"state":"unknown","reason":"ambiguous-claim"},`, "", false, nil},
		{`"activity":{"state":"unknown","reason":"no-transcript"},`, "", false, nil},
		{`"activity":{"state":"unknown","reason":"agent-unsupported"},`, "", false, nil},
		{`"activity":{"state":"unknown","reason":"later"},`, "", false, nil},
		{`"activity":{"state":"unknown"},`, "", false, nil},
		{`"activity":{"state":"later"},`, "", false, nil},
		{`"activity":{"state":"at","at":"yesterday"},`, "", false, nil},
	} {
		out := strings.Replace(oneSession, `"exists":"yes"`, c.facts+`"exists":"yes"`, 1)
		r := printing(out, 0).Sessions(context.Background(), tasks.Roots{})
		if r.Unread || len(r.Sessions) != 1 {
			t.Fatalf("%s: unread %v with %d sessions, want one", c.facts, r.Unread, len(r.Sessions))
		}
		s := r.Sessions[0]
		a := s.Activity
		if s.NiwaMode != c.mode || a.Known != c.known || (a.At == nil) != (c.at == nil) || (c.at != nil && !a.At.Equal(*c.at)) {
			t.Errorf("%s: mode %q, known %v at %v, want %q, %v at %v", c.facts, s.NiwaMode, a.Known, a.At, c.mode, c.known, c.at)
		}
	}
}

func TestRefusal(t *testing.T) {
	r := printing(`{"schema":"niwa.refusal/v1","command":"sessions","request":{},"reason":"failed","detail":"registry unreadable"}`, 1).
		Sessions(context.Background(), tasks.Roots{})
	if len(r.Sessions) != 0 || len(r.Problems) != 1 {
		t.Fatalf("got %+v", r)
	}
	if !strings.Contains(r.Problems[0].Error, "registry unreadable") {
		t.Fatalf("problem = %+v, want the refusal's detail", r.Problems[0])
	}
}

func TestStartFailureNamesNiwa(t *testing.T) {
	src := Source{Run: func(context.Context) (niwarun.Result, error) {
		return niwarun.Result{}, errors.New(`exec: "niwa": executable file not found in $PATH`)
	}}
	r := src.Sessions(context.Background(), tasks.Roots{})
	if len(r.Problems) != 1 || r.Problems[0].Subject != "niwa" ||
		!strings.Contains(r.Problems[0].Error, "executable file not found") {
		t.Fatalf("problems = %+v", r.Problems)
	}
}

func TestOversizedOutputIsAFailedListing(t *testing.T) {
	fallback := &recorder{}
	src := Source{
		Run: func(context.Context) (niwarun.Result, error) {
			return niwarun.Result{}, niwarun.ErrOutputTooLarge
		},
		Fallback: fallback,
	}
	r := src.Sessions(context.Background(), tasks.Roots{})
	if len(r.Problems) != 1 || !strings.Contains(r.Problems[0].Error, "32 MB") {
		t.Fatalf("problems = %+v, want a failure naming the 32 MB cap", r.Problems)
	}
	if fallback.called {
		t.Fatal("oversized output went to the fallback")
	}
}

func TestOtherOutputWithoutFallbackFails(t *testing.T) {
	r := printing(v045Output, 1).Sessions(context.Background(), tasks.Roots{})
	if len(r.Sessions) != 0 || len(r.Problems) != 1 {
		t.Fatalf("got %+v", r)
	}
}

// TestUnreadMarksOnlyAListingNiwaDidNotGive shows Unread is set for every way
// the listing can fail, and not for a listing niwa printed, whatever it
// holds: a caller tells "not listed" from "not read" by it.
func TestUnreadMarksOnlyAListingNiwaDidNotGive(t *testing.T) {
	notStarted := Source{Run: func(context.Context) (niwarun.Result, error) {
		return niwarun.Result{}, errors.New("no niwa")
	}}
	unread := map[string]Source{
		"niwa didn't start":          notStarted,
		"a refusal":                  printing(`{"schema":"niwa.refusal/v1","reason":"failed"}`, 1),
		"a listing that won't parse": printing(`{"schema":"niwa.session.list/v1","sessions":3}`, 0),
		"no listing, no fallback":    printing(v045Output, 1),
	}
	for name, src := range unread {
		if r := src.Sessions(context.Background(), tasks.Roots{}); !r.Unread {
			t.Errorf("%s: Unread is false, want true (%+v)", name, r)
		}
	}
	read := map[string]string{
		"a listing with a session and an unreadable workspace": oneSession,
		"a listing with nothing in it":                         `{"schema":"niwa.session.list/v1","workspaces":[],"sessions":[]}`,
	}
	for name, out := range read {
		if r := printing(out, 0).Sessions(context.Background(), tasks.Roots{}); r.Unread {
			t.Errorf("%s: Unread is true, want false (%+v)", name, r)
		}
	}
}

// recorder is a fallback that notes it was asked and what roots it got.
type recorder struct {
	called bool
	roots  tasks.Roots
}

func (f *recorder) Sessions(_ context.Context, roots tasks.Roots) tasks.SourceResult {
	f.called = true
	f.roots = roots
	return tasks.SourceResult{Mode: tasks.ModeRecords}
}

func TestOtherOutputGoesToTheFallback(t *testing.T) {
	roots := tasks.Roots{Named: true, Usable: []tasks.Root{{Path: "/ws", Resolved: "/ws"}}}
	for _, out := range []string{v045Output, "Error: unknown command \"sessions\" for \"niwa\"\n", `{"schema":"niwa.other/v1"}`, "not json"} {
		fallback := &recorder{}
		src := printing(out, 1)
		src.Fallback = fallback
		r := src.Sessions(context.Background(), roots)
		if !fallback.called || r.Mode != tasks.ModeRecords {
			t.Fatalf("output %q: fallback called=%v mode=%q", out, fallback.called, r.Mode)
		}
		if len(fallback.roots.Usable) != 1 || fallback.roots.Usable[0].Path != "/ws" {
			t.Fatalf("fallback got roots %+v", fallback.roots)
		}
	}
}

func TestListingAndRefusalNeverReachTheFallback(t *testing.T) {
	for _, out := range []string{oneSession, `{"schema":"niwa.refusal/v1","reason":"failed"}`} {
		fallback := &recorder{}
		src := printing(out, 0)
		src.Fallback = fallback
		src.Sessions(context.Background(), tasks.Roots{})
		if fallback.called {
			t.Fatalf("output %q went to the fallback", out)
		}
	}
}

// niwa names a workspace it can't look into by the link it was registered
// through. The listing goes on naming it by the folder.
func TestAWorkspaceKeepsItsSpelling(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can search any folder")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder, above := filepath.Join(dir, "ws"), filepath.Join(dir, "above")
	for _, d := range []string{folder, above} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(above, "link")
	if err := os.Symlink(folder, link); err != nil {
		t.Fatal(err)
	}
	src := printing(`{"schema":"niwa.session.list/v1","workspaces":[{"root":"`+link+`","state":"root-unreadable"}],
		"sessions":[{"session":{"dispatch_id":"d1","session_id":"s1","workspace_root":"`+link+`"}},
		{"session":{"dispatch_id":"d2","session_id":"s2","workspace_root":"not absolute"}}]}`, 0)
	src.Folders = spelling.New()
	src.Folders.One(link)
	if err := os.Chmod(above, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(above, 0o700) })
	r := src.Sessions(context.Background(), tasks.Roots{})
	if len(r.Workspaces) != 1 || r.Workspaces[0].Root != folder || len(r.Problems) != 1 || r.Problems[0].Subject != folder {
		t.Errorf("the workspace is %+v with the problems %+v, want both to name %s", r.Workspaces, r.Problems, folder)
	}
	if len(r.Sessions) != 2 || r.Sessions[0].WorkspaceRoot != folder || r.Sessions[1].WorkspaceRoot != "not absolute" {
		t.Errorf("sessions = %+v, want the first in %s and the second as niwa printed it", r.Sessions, folder)
	}
}

// A workspace registered both as its folder and through a link is one
// workspace. While niwa can't follow the link it still reads the folder, so
// nothing is missing from the list.
func TestAWorkspaceReadUnderOneSpelling(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder, link := filepath.Join(dir, "folder"), filepath.Join(dir, "link")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(folder, link); err != nil {
		t.Fatal(err)
	}
	read, unread := `{"root":"`+folder+`","state":"ok"}`, `{"root":"`+link+`","state":"root-unreadable"}`
	for _, rows := range []string{read + "," + unread, unread + "," + read} {
		src := printing(`{"schema":"niwa.session.list/v1","workspaces":[`+rows+`],"sessions":[]}`, 0)
		src.Folders = spelling.New()
		r := src.Sessions(context.Background(), tasks.Roots{})
		if len(r.Workspaces) != 1 || r.Workspaces[0].Root != folder || r.Workspaces[0].Unread() || len(r.Problems) != 0 {
			t.Errorf("the workspaces are %+v with the problems %+v, want %s once, read", r.Workspaces, r.Problems, folder)
		}
	}
}
