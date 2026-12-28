package tasks

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/spelling"
)

func at(s string) *time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return &t
}

// sess is a valid session in workspace /ws.
func sess(id string) Session {
	return Session{SessionID: id, InstancePath: "/ws/inst", WorkspaceRoot: "/ws", Agent: "claude"}
}

func ids(list []Task) []string {
	var out []string
	for _, t := range list {
		out = append(out, t.Entry.ID)
	}
	return out
}

func TestWorkspaceUnread(t *testing.T) {
	for state, want := range map[string]bool{
		"ok":                  false,
		"root-missing":        false,
		"not-a-workspace":     false,
		"root-unreadable":     true,
		"mid-refresh":         true,
		"sessions-unreadable": true,
	} {
		if got := (Workspace{Root: "/ws", State: state}).Unread(); got != want {
			t.Errorf("%s: Unread is %v, want %v", state, got, want)
		}
	}
}

func TestShapeOneSession(t *testing.T) {
	s := sess("s1")
	s.DispatchID = "d1"
	s.SessionName = "fix the report"
	s.Created = at("2026-11-30T10:00:00Z")
	tasks, list := Shape(SourceResult{Mode: ModeListing, Sessions: []Session{s}}, Roots{})
	if list.Schema != "bunki.task-list/v1" || list.Mode != "listing" {
		t.Fatalf("schema=%q mode=%q", list.Schema, list.Mode)
	}
	if len(list.Tasks) != 1 || len(tasks) != 1 {
		t.Fatalf("got %d entries, want 1", len(list.Tasks))
	}
	e := list.Tasks[0]
	if e.ID != "d1" || e.Name != "fix the report" || e.Agent != "claude" || e.WorkspaceRoot != "/ws" {
		t.Fatalf("entry = %+v", e)
	}
	if tasks[0].Session.SessionID != "s1" {
		t.Fatalf("task points at session %q, want s1", tasks[0].Session.SessionID)
	}
	if len(list.Problems) != 0 {
		t.Fatalf("problems = %+v, want none", list.Problems)
	}
}

func TestShapeOrdersNewestFirstTiesByIDUntimedLast(t *testing.T) {
	untimed := sess("aaaa")
	tieB := sess("cccc")
	tieB.Created = at("2026-11-30T12:00:00Z")
	tieA := sess("bbbb")
	tieA.Created = at("2026-11-30T12:00:00Z")
	older := sess("0000")
	older.Created = at("2026-11-30T09:00:00Z")
	tasks, _ := Shape(SourceResult{Sessions: []Session{untimed, tieB, older, tieA}}, Roots{})
	if got := strings.Join(ids(tasks), ","); got != "bbbb,cccc,0000,aaaa" {
		t.Fatalf("order = %s, want bbbb,cccc,0000,aaaa", got)
	}
}

func TestShapeKeysByDispatchIDAndKeepsTheNewest(t *testing.T) {
	old, nw, solo := sess("old"), sess("new"), sess("solo")
	old.DispatchID, nw.DispatchID = "d1", "d1"
	old.Created, nw.Created = at("2026-11-30T10:00:00Z"), at("2026-11-30T11:00:00Z")
	nw.SessionName = "resumed"
	tasks, list := Shape(SourceResult{Sessions: []Session{nw, old, solo}}, Roots{})
	if len(tasks) != 2 {
		t.Fatalf("got %d tasks, want 2", len(tasks))
	}
	if tasks[0].Entry.ID != "d1" || tasks[0].Session.SessionID != "new" || tasks[0].Entry.Name != "resumed" {
		t.Fatalf("first task = %+v, want d1 pointing at the newer session", tasks[0])
	}
	if list.Tasks[1].ID != "solo" || list.Tasks[1].Created != nil {
		t.Fatalf("untimed task should be last and keyed by session id: %+v", list.Tasks[1])
	}
}

func TestShapeKeepsTheTaskIDWhenTheSessionIDChanges(t *testing.T) {
	first := sess("s-before")
	first.DispatchID = "d1"
	first.Created = at("2026-11-30T10:00:00Z")
	second := sess("s-after")
	second.DispatchID = "d1"
	second.Created = at("2026-11-30T10:05:00Z")

	a, _ := Shape(SourceResult{Sessions: []Session{first}}, Roots{})
	b, _ := Shape(SourceResult{Sessions: []Session{first, second}}, Roots{})
	if len(a) != 1 || len(b) != 1 || a[0].Entry.ID != b[0].Entry.ID {
		t.Fatalf("task ids %v then %v, want one unchanged id", ids(a), ids(b))
	}
	if b[0].Session.SessionID != "s-after" {
		t.Fatalf("the task points at %q, want the resumed session", b[0].Session.SessionID)
	}
}

func TestShapeNamesFallBack(t *testing.T) {
	a := sess("aaaaaaaa-1111")
	a.InstanceName = "inst-a"
	b := sess("bbbbbbbb-2222")
	c := sess("cccccccc-3333")
	c.SessionName = "named"
	c.InstanceName = "inst-c"
	_, list := Shape(SourceResult{Sessions: []Session{a, b, c}}, Roots{})
	got := []string{list.Tasks[0].Name, list.Tasks[1].Name, list.Tasks[2].Name}
	if strings.Join(got, ",") != "inst-a,bbbbbbbb,named" {
		t.Fatalf("names = %q", got)
	}
}

// A session renamed after dispatch is listed under the name niwa reports as
// current_name; the dispatch-time session name stays for one niwa leaves out.
func TestShapeNamesARenamedSessionByItsCurrentName(t *testing.T) {
	renamed := sess("aaaaaaaa-1111")
	renamed.SessionName = "report-export"
	renamed.CurrentName = "Report export – take 2"
	plain := sess("bbbbbbbb-2222")
	plain.SessionName = "flaky-retry"
	unnamed := sess("cccccccc-3333")
	unnamed.CurrentName = "only a current name"
	_, list := Shape(SourceResult{Sessions: []Session{renamed, plain, unnamed}}, Roots{})
	if len(list.Tasks) != 3 {
		t.Fatalf("tasks = %+v, want 3", list.Tasks)
	}
	want := []struct{ name, current string }{
		{"Report export – take 2", "Report export – take 2"},
		{"flaky-retry", ""},
		{"only a current name", "only a current name"},
	}
	for i, w := range want {
		if e := list.Tasks[i]; e.Name != w.name || e.CurrentName != w.current {
			t.Fatalf("task %d: name %q current_name %q, want %q and %q", i, e.Name, e.CurrentName, w.name, w.current)
		}
	}
}

// A task entry carries the role niwa reports as dispatch_role: the three
// roles as given, none for none and for any value bunki doesn't know, and no
// role at all when the source gives none. Nothing else about the session,
// its name included, sets it.
func TestShapeCarriesTheDispatchRole(t *testing.T) {
	role := func(r string) *string { return &r }
	cases := []struct {
		name  string
		given *string
		want  string
	}{
		{"director-looking-worker", role("worker"), "worker"},
		{"plain", role("director"), "director"},
		{"lane", role("manager"), "manager"},
		{"manager-by-name", role("none"), "none"},
		{"coordinator", role("coordinator"), "none"},
		{"empty", role(""), "none"},
		{"director-old-niwa", nil, ""},
	}
	var sessions []Session
	for i, c := range cases {
		s := sess(fmt.Sprintf("%08d-0000", i))
		s.SessionName = c.name
		s.DispatchRole = c.given
		sessions = append(sessions, s)
	}
	_, list := Shape(SourceResult{Sessions: sessions}, Roots{})
	if len(list.Tasks) != len(cases) {
		t.Fatalf("tasks = %+v, want %d", list.Tasks, len(cases))
	}
	got := map[string]string{}
	for _, e := range list.Tasks {
		got[e.Name] = e.DispatchRole
	}
	for _, c := range cases {
		if got[c.name] != c.want {
			t.Errorf("%s: dispatch_role %q, want %q", c.name, got[c.name], c.want)
		}
	}
}

// A current name bunki won't show is ignored, and the task keeps its
// dispatch name: the session itself is never dropped or made a problem.
func TestShapeIgnoresACurrentNameItWontShow(t *testing.T) {
	for _, bad := range []string{
		"   ",
		"tab\there",
		"line\nbreak",
		"evil\u202ename",
		"mark\u200fhere",
		"isolate\u2066x",
		string([]byte{'a', 0xff, 'b'}),
		strings.Repeat("x", 129),
	} {
		s := sess("aaaaaaaa-1111")
		s.SessionName = "report-export"
		s.CurrentName = bad
		_, list := Shape(SourceResult{Sessions: []Session{s}}, Roots{})
		if len(list.Problems) != 0 || len(list.Tasks) != 1 {
			t.Fatalf("current name %q: problems %+v, tasks %+v, want the task and no problem", bad, list.Problems, list.Tasks)
		}
		if e := list.Tasks[0]; e.Name != "report-export" || e.CurrentName != "" {
			t.Fatalf("current name %q: name %q current_name %q, want report-export and none", bad, e.Name, e.CurrentName)
		}
	}
	long := sess("aaaaaaaa-1111")
	long.SessionName = "report-export"
	long.CurrentName = strings.Repeat("é", 128)
	_, list := Shape(SourceResult{Sessions: []Session{long}}, Roots{})
	if list.Tasks[0].Name != long.CurrentName {
		t.Fatalf("a 128-character current name gave %q, want it shown", list.Tasks[0].Name)
	}
}

func TestShapeKeepsOnlyTheNamedRoots(t *testing.T) {
	inA, inB := sess("a1"), sess("b1")
	inA.WorkspaceRoot, inB.WorkspaceRoot = "/roots/a", "/roots/b"
	// niwa may report the resolved form of a root named through a symlink.
	inLinked := sess("c1")
	inLinked.WorkspaceRoot = "/real/c/"
	r := SourceResult{
		Mode:     ModeListing,
		Sessions: []Session{inA, inB, inLinked},
		Problems: []Problem{
			{Subject: "/roots/b", Error: "unreadable", Workspace: true},
			{Subject: "/real/c", Error: "unreadable", Workspace: true},
			{Subject: "niwa", Error: "a warning"},
		},
	}
	roots := Roots{Named: true, Usable: []Root{{Path: "/roots/a", Resolved: "/roots/a"}, {Path: "/links/c", Resolved: "/real/c"}}}
	tasks, list := Shape(r, roots)
	if got := strings.Join(ids(tasks), ","); got != "a1,c1" {
		t.Fatalf("tasks = %s, want a1,c1", got)
	}
	if len(list.Problems) != 2 || list.Problems[0].Subject != "/real/c" || list.Problems[1].Subject != "niwa" {
		t.Fatalf("problems = %+v, want the named root's and niwa's only", list.Problems)
	}

	_, all := Shape(r, Roots{})
	if len(all.Tasks) != 3 || len(all.Problems) != 3 {
		t.Fatalf("with no roots named every workspace shows: %+v", all)
	}
}

func TestShapeListsRootProblemsFirst(t *testing.T) {
	roots := Roots{Named: true, Problems: []Problem{{Subject: "/gone", Error: "this workspace root is unreadable", Workspace: true}}}
	r := SourceResult{Mode: ModeRecords, Sessions: []Session{sess("s1")}}
	tasks, list := Shape(r, roots)
	if len(tasks) != 0 {
		t.Fatalf("a session outside every usable root was listed: %v", ids(tasks))
	}
	if len(list.Problems) != 1 || list.Problems[0].Subject != "/gone" {
		t.Fatalf("problems = %+v", list.Problems)
	}
}

func TestShapeTurnsInvalidSessionsIntoProblems(t *testing.T) {
	badIDs := map[string]string{
		"dot-dot":   "a..b",
		"slash":     "a/b",
		"backslash": `a\b`,
		"space":     "a b",
		"semicolon": "a;b",
		"dollar":    "a$b",
		"newline":   "a\nb",
		"nul":       "a\x00b",
		"non-ascii": "café",
		"empty":     "",
	}
	var sessions []Session
	for _, id := range badIDs {
		sessions = append(sessions, sess(id))
		d := sess("valid-session")
		d.DispatchID = id
		if id == "" {
			continue // an empty dispatch id means "none" and is allowed
		}
		sessions = append(sessions, d)
	}
	for _, p := range []string{"relative/path", "./inst", ""} {
		s := sess("valid-path-" + filepath.Base(p))
		s.InstancePath = p
		sessions = append(sessions, s)
	}
	ws := sess("valid-root")
	ws.WorkspaceRoot = "ws"
	name := sess("valid-name")
	name.SessionName = "bad\nname"
	inst := sess("valid-instance")
	inst.InstanceName = "bad\x00instance"
	agent := sess("valid-agent")
	agent.Agent = "a b"
	sessions = append(sessions, ws, name, inst, agent, sess("the-good-one"))

	source := Problem{Subject: "niwa", Error: "boom"}
	tasks, list := Shape(SourceResult{Sessions: sessions, Problems: []Problem{source}}, Roots{})
	if got := strings.Join(ids(tasks), ","); got != "the-good-one" {
		t.Fatalf("tasks = %s, want only the valid session", got)
	}
	if want := len(sessions); len(list.Problems) != want {
		t.Fatalf("got %d problems, want %d: %+v", len(list.Problems), want, list.Problems)
	}
	if list.Problems[0] != (pagedata.Problem{Subject: source.Subject, Error: source.Error}) {
		t.Fatalf("source problems should come first: %+v", list.Problems)
	}
	rules := map[string]bool{
		ruleSessionID: true, ruleDispatchID: true, ruleInstancePath: true, ruleWorkspaceRoot: true,
		ruleSessionName: true, ruleInstanceName: true, ruleAgent: true,
	}
	byRule := map[string][]string{}
	for _, p := range list.Problems[1:] {
		if !strings.HasPrefix(p.Subject, "session ") && p.Subject != "a session with no id" {
			t.Errorf("problem %+v doesn't name the session", p)
		}
		if strings.ContainsAny(p.Subject, "\n\x00") || !isASCII(p.Subject) {
			t.Errorf("problem subject %q repeats a raw invalid id", p.Subject)
		}
		if !rules[p.Error] {
			t.Errorf("problem %+v doesn't state one of the rules", p)
		}
		byRule[p.Error] = append(byRule[p.Error], p.Subject)
	}
	for rule, subject := range map[string]string{
		ruleWorkspaceRoot: "session valid-root",
		ruleSessionName:   "session valid-name",
		ruleInstanceName:  "session valid-instance",
		ruleAgent:         "session valid-agent",
	} {
		if got := strings.Join(byRule[rule], ","); got != subject {
			t.Errorf("rule %q named %q, want %q", rule, got, subject)
		}
	}
}

// TestShapeAcceptsNiwaInstanceNames lists sessions whose instance names are
// the ones niwa makes: a dispatched instance is <config>+<slug>-<id>, or
// <config>+-<id> with no slug, and a created one is <config> or <config>-<n>.
func TestShapeAcceptsNiwaInstanceNames(t *testing.T) {
	for _, n := range []string{
		"fv4v+fv4_beta_count-8a97da33",
		"tsuku+bunki_plus_instance_names-8c9282ef",
		"demo+-8a97da33",
		"my.config_1+a-0123abcd",
		"demo",
		"demo-2",
		strings.Repeat("a", 118) + "+-01234567",
	} {
		s := sess("s1")
		s.InstanceName = n
		tasks, list := Shape(SourceResult{Sessions: []Session{s}}, Roots{})
		if len(list.Problems) != 0 {
			t.Errorf("instance name %q refused: %s", n, list.Problems[0].Error)
			continue
		}
		if len(tasks) != 1 || list.Tasks[0].Name != n {
			t.Errorf("instance name %q: tasks = %+v, want one named by it", n, list.Tasks)
		}
	}
}

// TestShapeRefusesInstanceNamesOutsideNiwasSet keeps refusing an instance
// name niwa never makes, above all one that could name a path: a separator,
// '.' or '..'. An empty name means the source reported none and is allowed.
func TestShapeRefusesInstanceNamesOutsideNiwasSet(t *testing.T) {
	for _, n := range []string{
		"a/b",
		"../escape",
		`a\b`,
		".",
		"..",
		"a..b",
		"a b",
		"a:b",
		"a;b",
		"café",
		"a\nb",
		strings.Repeat("a", 129),
	} {
		s := sess("s1")
		s.InstanceName = n
		tasks, list := Shape(SourceResult{Sessions: []Session{s}}, Roots{})
		if len(tasks) != 0 || len(list.Problems) != 1 || list.Problems[0].Error != ruleInstanceName {
			t.Errorf("instance name %q: tasks = %+v, problems = %+v, want it refused", n, list.Tasks, list.Problems)
		}
	}
	s := sess("s1")
	if tasks, list := Shape(SourceResult{Sessions: []Session{s}}, Roots{}); len(tasks) != 1 || len(list.Problems) != 0 {
		t.Errorf("an empty instance name: tasks = %+v, problems = %+v, want it listed", list.Tasks, list.Problems)
	}
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

func TestShapeEmptyListsAreNotNull(t *testing.T) {
	_, list := Shape(SourceResult{Mode: ModeListing}, Roots{})
	if list.Tasks == nil || list.Problems == nil {
		t.Fatal("empty task list must encode as [] not null")
	}
}

func TestResolveRoots(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good")
	plain := filepath.Join(dir, "plain")
	for _, d := range []string{filepath.Join(good, ".niwa"), plain} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(good, link); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing")

	rs := ResolveRoots([]string{good + "/", link, missing, plain, "relative"}, nil)
	if !rs.Named {
		t.Fatal("Named is false with roots named")
	}
	if len(rs.Usable) != 1 || rs.Usable[0].Path != good {
		t.Fatalf("usable = %+v, want the good root once (the link resolves to it)", rs.Usable)
	}
	resolved, err := filepath.EvalSymlinks(good)
	if err != nil {
		t.Fatal(err)
	}
	if rs.Usable[0].Resolved != resolved {
		t.Fatalf("resolved = %q, want %q", rs.Usable[0].Resolved, resolved)
	}
	if len(rs.Problems) != 3 {
		t.Fatalf("problems = %+v, want missing, plain and relative", rs.Problems)
	}
	if rs.Problems[0].Subject != missing || !strings.Contains(rs.Problems[0].Error, "unreadable") {
		t.Fatalf("missing root problem = %+v", rs.Problems[0])
	}
	if !strings.Contains(rs.Problems[1].Error, ".niwa") {
		t.Fatalf("plain root problem = %+v", rs.Problems[1])
	}
	for _, p := range rs.Problems {
		if !p.Workspace {
			t.Fatalf("root problem %+v isn't marked as a workspace problem", p)
		}
	}

	if none := ResolveRoots(nil, nil); none.Named || len(none.Usable) != 0 || len(none.Problems) != 0 {
		t.Fatalf("no roots named = %+v", none)
	}
}

// A root whose link can't be followed any more still counts as the folder it
// led to, and is a problem under that folder's name.
func TestResolveRootsGoesOnByWhereALinkLed(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can search any folder")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder, above := filepath.Join(dir, "ws"), filepath.Join(dir, "above")
	for _, d := range []string{filepath.Join(folder, ".niwa"), above} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(above, "link")
	if err := os.Symlink(folder, link); err != nil {
		t.Fatal(err)
	}
	f := spelling.New()
	if rs := ResolveRoots([]string{link}, f); len(rs.Problems) != 0 || !rs.Includes(folder) {
		t.Fatalf("before, the roots are %+v", rs)
	}
	if err := os.Chmod(above, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(above, 0o700) })

	rs := ResolveRoots([]string{link}, f)
	if !rs.Includes(folder) || len(rs.Usable) != 1 || rs.Usable[0].Unread == "" {
		t.Errorf("with the link out of reach the roots are %+v, want the folder among them, unread", rs)
	}
	if len(rs.Problems) != 1 || rs.Problems[0].Subject != folder || !rs.Problems[0].Workspace {
		t.Errorf("problems = %+v, want one naming %s", rs.Problems, folder)
	}
	unread := rs.Counting([]Workspace{{Root: folder, State: WorkspaceRootUnreadable}})
	if len(unread.Problems) != 0 || !unread.Includes(folder) {
		t.Errorf("with niwa's own word for it the roots are %+v, want bunki's problem gone", unread)
	}

	for _, named := range [][]string{{link, folder}, {folder, link}} {
		rs = ResolveRoots(named, f)
		if len(rs.Usable) != 1 || rs.Usable[0].Unread != "" || len(rs.Problems) != 0 {
			t.Errorf("named by the folder too, the roots are %+v, want it once and read", rs)
		}
	}
	if rs = ResolveRoots([]string{link}, spelling.New()); rs.Includes(folder) || len(rs.Problems) != 1 {
		t.Errorf("a link never followed gives %+v, want only a problem", rs)
	}

	// A folder that's gone isn't one that can't be read, unless niwa says so.
	if err := os.Chmod(above, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(folder, folder+"-away"); err != nil {
		t.Fatal(err)
	}
	rs = ResolveRoots([]string{link}, f)
	if rs.Includes(folder) || len(rs.Problems) != 1 || rs.Problems[0].Subject != link {
		t.Errorf("with the folder gone the roots are %+v, want only a problem naming the link", rs)
	}
	if rs = rs.Counting([]Workspace{{Root: folder, State: WorkspaceMidRefresh}}); !rs.Includes(folder) || len(rs.Problems) != 0 {
		t.Errorf("with the folder set aside in a refresh the roots are %+v, want it among them", rs)
	}
	rs = ResolveRoots([]string{link, folder}, f).Counting([]Workspace{{Root: folder, State: WorkspaceMidRefresh}})
	if len(rs.Usable) != 1 || len(rs.Problems) != 0 {
		t.Errorf("named by both spellings in a refresh the roots are %+v, want the folder once", rs)
	}
}
