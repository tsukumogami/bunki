package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// The sessions of the lineage tests: A started B in the fixture's workspace,
// and C started D in a second one.
var (
	lineageA = markSession{id: "aaaaaaaa-1111-4222-8333-000000000001", name: "lineage-a"}
	lineageB = markSession{id: "bbbbbbbb-1111-4222-8333-000000000002", name: "lineage-b"}
	lineageC = markSession{id: "cccccccc-1111-4222-8333-000000000003", name: "lineage-c"}
	lineageD = markSession{id: "dddddddd-1111-4222-8333-000000000004", name: "lineage-d"}
)

// sessionIn lays s out in the workspace at root and returns its listing row.
func sessionIn(t *testing.T, l fixture.Layout, root string, s markSession) fixture.Listed {
	t.Helper()
	in := l
	in.Workspace = root
	listed := writeMarkSession(t, in, s)
	listed.WorkspaceRoot = root
	return listed
}

// setLineage makes the fake niwa answer a lineage listing run in root.
func setLineage(t *testing.T, l fixture.Layout, root string, a fixture.LineageAnswer) {
	t.Helper()
	if err := fixture.SetLineage(l.NiwaDir, root, a); err != nil {
		t.Fatal(err)
	}
	signLineage(t, root)
}

// signLineage writes a file into root's lineage folder, as niwa does when it
// records who started whom.
func signLineage(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, ".niwa-lineage")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.CreateTemp(dir, "sign-")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
}

// twoWorkspaces lists A and B in the fixture's workspace and C and D in a
// second one, with each workspace's lineage naming the first as the
// second's parent, and returns the second workspace's root.
func twoWorkspaces(t *testing.T, l fixture.Layout) string {
	t.Helper()
	second := filepath.Join(l.Root, "second")
	if err := os.MkdirAll(second, 0o700); err != nil {
		t.Fatal(err)
	}
	listSessions(t, l, []fixture.Listed{
		sessionIn(t, l, l.Workspace, lineageA),
		sessionIn(t, l, l.Workspace, lineageB),
		sessionIn(t, l, second, lineageC),
		sessionIn(t, l, second, lineageD),
	})
	setLineage(t, l, l.Workspace, fixture.LineageAnswer{Stdout: fixture.LineageList(fixture.LineageEntry{Session: lineageB.id, Parent: lineageA.id})})
	setLineage(t, l, second, fixture.LineageAnswer{Stdout: fixture.LineageList(fixture.LineageEntry{Session: lineageD.id, Parent: lineageC.id})})
	return second
}

// lineage asks for root's lineage as the page does and returns the status
// and body.
func (s started) lineage(t *testing.T, cred, root string) (int, []byte) {
	t.Helper()
	return do(t, "GET", s.base+"api/lineage?root="+url.QueryEscape(root), "", map[string]string{guard.CredentialHeader: cred})
}

// wantLineage asks for root's lineage and fails unless the answer is a 200
// that matches the committed schema and says status with exactly links.
func (s started) wantLineage(t *testing.T, cred, root, status string, links ...pagedata.LineageLink) {
	t.Helper()
	if links == nil {
		links = []pagedata.LineageLink{}
	}
	want := pagedata.Lineage{Schema: pagedata.LineageSchema, WorkspaceRoot: root, Status: status, Links: links}
	// niwa runs again once bunki-core has seen its folder move.
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		code, body := s.lineage(t, cred, root)
		if code != 200 {
			t.Fatalf("the lineage of %s = %d %s, want 200", root, code, body)
		}
		var doc pagedata.Lineage
		if err := json.Unmarshal(body, &doc); err != nil {
			t.Fatal(err)
		}
		if reflect.DeepEqual(doc, want) {
			checkLineageSchema(t, body)
			return
		}
		if time.Now().After(end) {
			t.Fatalf("the lineage of %s is %s, want %+v", root, body, want)
		}
	}
}

// checkLineageSchema validates a response against
// schema/bunki.lineage.v1.json, and checks the schema refuses the same
// response with a field taken out, with a field added and with a status it
// doesn't name.
func checkLineageSchema(t *testing.T, body []byte) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "schema", "bunki.lineage.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	read := func() map[string]any {
		var doc map[string]any
		if err := json.Unmarshal(body, &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	if err := validateSchema(schema, read(), "$"); err != nil {
		t.Fatalf("the response doesn't match the schema: %v\n%s", err, body)
	}
	for what, change := range map[string]func(map[string]any){
		"no status":         func(doc map[string]any) { delete(doc, "status") },
		"no links":          func(doc map[string]any) { delete(doc, "links") },
		"a status of stale": func(doc map[string]any) { doc["status"] = "stale" },
		"a field of niwa's": func(doc map[string]any) { doc["entries"] = []any{} },
		"a link with source": func(doc map[string]any) {
			doc["links"] = []any{map[string]any{"id": "a", "parent": "b", "source": "observed"}}
		},
		"a link with no id": func(doc map[string]any) { doc["links"] = []any{map[string]any{"parent": "b"}} },
	} {
		doc := read()
		change(doc)
		if validateSchema(schema, doc, "$") == nil {
			t.Fatalf("the schema accepted a response with %s", what)
		}
	}
}

// lineageCalls returns the fake niwa's logged lineage runs.
func lineageCalls(t *testing.T, l fixture.Layout) []fixture.Call {
	t.Helper()
	data, err := os.ReadFile(l.CallsLog())
	if err != nil {
		t.Fatal(err)
	}
	var calls []fixture.Call
	for _, line := range splitLines(data) {
		var c fixture.Call
		if err := json.Unmarshal(line, &c); err != nil {
			t.Fatal(err)
		}
		if len(c.Args) > 0 && c.Args[0] == "lineage" {
			calls = append(calls, c)
		}
	}
	return calls
}

func splitLines(data []byte) [][]byte {
	var out [][]byte
	for len(data) > 0 {
		i := slices.Index(data, '\n')
		if i < 0 {
			i = len(data) - 1
		}
		if i > 0 {
			out = append(out, data[:i])
		}
		data = data[i+1:]
	}
	return out
}

// askLineage asks for root's lineage without failing the test, so it can
// run beside the test's own requests: it reports the status code and the
// document's status, or an error.
func (s started) askLineage(cred, root string) (int, string, error) {
	req, err := http.NewRequest("GET", s.base+"api/lineage?root="+url.QueryEscape(root), nil)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set(guard.CredentialHeader, cred)
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, "", err
	}
	var doc pagedata.Lineage
	if err := json.Unmarshal(body, &doc); err != nil {
		return resp.StatusCode, "", err
	}
	return resp.StatusCode, doc.Status, nil
}

// TestLineageEndToEnd runs bunki-core against a fake niwa listing two
// workspaces. B's row belongs under A and D's under C. However the second
// workspace's lineage listing fails, its answer is unreadable with no links
// and the first workspace's is still ok with its link.
func TestLineageEndToEnd(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	second := twoWorkspaces(t, l)
	s := start(t, l, l.NiwaDir)
	cred := s.exchange(t)

	// The list shows both sessions by their session ids, having no dispatch
	// id, and the links name them the same way.
	bUnderA := pagedata.LineageLink{ID: lineageB.id, Parent: lineageA.id}
	dUnderC := pagedata.LineageLink{ID: lineageD.id, Parent: lineageC.id}
	if list := s.list(t, cred); len(list.Tasks) != 4 {
		t.Fatalf("%d tasks listed, want 4", len(list.Tasks))
	}
	s.wantLineage(t, cred, l.Workspace, pagedata.StatusOK, bUnderA)
	s.wantLineage(t, cred, second, pagedata.StatusOK, dUnderC)

	good := fixture.LineageAnswer{Stdout: fixture.LineageList(fixture.LineageEntry{Session: lineageD.id, Parent: lineageC.id})}
	for _, c := range []struct {
		name string
		set  func()
	}{
		{"exit 1", func() { setLineage(t, l, second, fixture.LineageAnswer{Stdout: good.Stdout, Exit: 1}) }},
		{"exit 2", func() { setLineage(t, l, second, fixture.LineageAnswer{Exit: 2}) }},
		{"a niwa without the command", func() {
			if err := fixture.ClearLineage(l.NiwaDir, second); err != nil {
				t.Fatal(err)
			}
			signLineage(t, second)
		}},
		{"not a lineage document", func() { setLineage(t, l, second, fixture.LineageAnswer{Stdout: "lineage: 1 entry"}) }},
		{"another schema name", func() {
			setLineage(t, l, second, fixture.LineageAnswer{Stdout: `{"schema":"niwa.lineage.list/v2","entries":[]}`})
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.set()
			s.wantLineage(t, cred, second, pagedata.StatusUnreadable)
			s.wantLineage(t, cred, l.Workspace, pagedata.StatusOK, bUnderA)
		})
	}

	t.Run("ok again once a read succeeds", func(t *testing.T) {
		setLineage(t, l, second, good)
		s.wantLineage(t, cred, second, pagedata.StatusOK, dUnderC)
	})

	t.Run("no entries", func(t *testing.T) {
		setLineage(t, l, second, fixture.LineageAnswer{Stdout: fixture.LineageList()})
		s.wantLineage(t, cred, second, pagedata.StatusOK)
		setLineage(t, l, second, good)
	})

	t.Run("no answer in 10 seconds", func(t *testing.T) {
		setLineage(t, l, second, fixture.LineageAnswer{Stdout: good.Stdout, Sleep: 60})
		before := len(lineageCalls(t, l))
		type answer struct {
			code   int
			status string
			err    error
			took   time.Duration
		}
		slow := make(chan answer, 1)
		// Once niwa is running for the second workspace, which its folder's
		// moving has it do, the first still answers and so does the task list.
		asked := time.Now()
		waitFor(t, "the hanging lineage listing started", asked, 5*time.Second, func() bool {
			return len(lineageCalls(t, l)) > before
		})
		asked = time.Now()
		go func() {
			code, status, err := s.askLineage(cred, second)
			slow <- answer{code, status, err, time.Since(asked)}
		}()
		s.wantLineage(t, cred, l.Workspace, pagedata.StatusOK, bUnderA)
		listed := time.Now()
		if list := s.list(t, cred); len(list.Tasks) != 4 {
			t.Fatalf("%d tasks listed beside a hanging lineage read, want 4", len(list.Tasks))
		}
		if took := time.Since(listed); took > 5*time.Second {
			t.Fatalf("the task list took %s beside a hanging lineage read, want under 5s", took)
		}
		a := <-slow
		if a.err != nil || a.code != 200 || a.status != pagedata.StatusUnreadable {
			t.Fatalf("the hanging root answered %d %q %v, want 200 unreadable", a.code, a.status, a.err)
		}
		if a.took < niwarun.LineageTimeout-time.Second || a.took > niwarun.LineageTimeout+3*time.Second {
			t.Fatalf("the hanging root answered after %s, want about %s", a.took, niwarun.LineageTimeout)
		}
		t.Logf("a lineage listing that doesn't answer: unreadable after %s", a.took.Round(10*time.Millisecond))
		// The run bunki-core gave up on is ended, not left behind. It's the
		// last one in the second workspace: the first has been read since.
		var hung fixture.Call
		for _, c := range lineageCalls(t, l) {
			if sameDir(t, c.Dir, second) {
				hung = c
			}
		}
		waitFor(t, "the abandoned lineage listing ended", time.Now(), 5*time.Second, func() bool {
			return errors.Is(syscall.Kill(hung.Pid, 0), syscall.ESRCH)
		})
		setLineage(t, l, second, good)
		s.wantLineage(t, cred, second, pagedata.StatusOK, dUnderC)
	})

	t.Run("niwa calls", func(t *testing.T) {
		calls := lineageCalls(t, l)
		if len(calls) == 0 {
			t.Fatal("niwa never listed a lineage")
		}
		for _, c := range calls {
			if !slices.Equal(c.Args, []string{"lineage", "list", "--json"}) {
				t.Errorf("niwa ran %q, want only lineage list --json", c.Args)
			}
			if !sameDir(t, c.Dir, l.Workspace) && !sameDir(t, c.Dir, second) {
				t.Errorf("a lineage listing ran in %s, want one of the two workspaces", c.Dir)
			}
		}
	})

	t.Run("roots that aren't listed", func(t *testing.T) {
		before := len(lineageCalls(t, l))
		for root, want := range map[string]int{
			"":                              400,
			"second":                        400,
			url.QueryEscape(second):         400,
			second + "/":                    404,
			l.Workspace + "/../second":      404,
			filepath.Join(l.Root, "third"):  404,
			filepath.Dir(l.Workspace) + "/": 404,
		} {
			if code, body := s.lineage(t, cred, root); code != want {
				t.Errorf("the lineage of %q = %d %s, want %d", root, code, body, want)
			}
		}
		if after := len(lineageCalls(t, l)); after != before {
			t.Errorf("niwa listed a lineage %d times for roots that aren't listed", after-before)
		}
	})

	t.Run("a session list niwa refuses to give", func(t *testing.T) {
		// With no list read, bunki-core can't say a root isn't listed: it
		// answers unreadable, not 404, and runs no lineage listing.
		stdout := filepath.Join(l.NiwaDir, "sessions.stdout.txt")
		exit := filepath.Join(l.NiwaDir, "sessions.exit.txt")
		listing, err := os.ReadFile(stdout)
		if err != nil {
			t.Fatal(err)
		}
		refusal := `{"schema":"niwa.refusal/v1","command":"sessions","request":{},"reason":"failed","detail":"registry unreadable"}` + "\n"
		if err := os.WriteFile(stdout, []byte(refusal), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(exit, []byte("1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if list := s.list(t, cred); len(list.Tasks) != 0 || len(list.Problems) == 0 {
			t.Fatalf("the list holds %d tasks and %d problems while niwa refuses it, want none and a problem", len(list.Tasks), len(list.Problems))
		}
		before := len(lineageCalls(t, l))
		s.wantLineage(t, cred, l.Workspace, pagedata.StatusUnreadable)
		s.wantLineage(t, cred, second, pagedata.StatusUnreadable)
		if code, body := s.lineage(t, cred, "second"); code != 400 {
			t.Errorf("a relative root = %d %s while niwa refuses the list, want 400", code, body)
		}
		if after := len(lineageCalls(t, l)); after != before {
			t.Errorf("niwa listed a lineage %d times with no session list read", after-before)
		}

		if err := os.WriteFile(stdout, listing, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(exit); err != nil {
			t.Fatal(err)
		}
		s.wantLineage(t, cred, l.Workspace, pagedata.StatusOK, bUnderA)
	})
}

// TestLineageHangingReadAtShutdown interrupts bunki-core while a lineage
// listing hangs: it exits within its shutdown limit and the niwa run ends
// with it.
func TestLineageHangingReadAtShutdown(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	second := twoWorkspaces(t, l)
	setLineage(t, l, second, fixture.LineageAnswer{Sleep: 60})
	s, stop := startIn(t, l, l.NiwaDir, filepath.Join(t.TempDir(), "data"))
	cred := s.exchange(t)
	if list := s.list(t, cred); len(list.Tasks) != 4 {
		t.Fatalf("%d tasks listed, want 4", len(list.Tasks))
	}

	asked := time.Now()
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		_, _, _ = s.askLineage(cred, second)
	}()
	// bunki-core reads the first workspace's lineage by itself too, and that
	// read doesn't hang.
	var hung fixture.Call
	waitFor(t, "the hanging lineage listing started", asked, 5*time.Second, func() bool {
		for _, c := range lineageCalls(t, l) {
			if sameDir(t, c.Dir, second) {
				hung = c
				return true
			}
		}
		return false
	})
	if err := syscall.Kill(hung.Pid, 0); err != nil {
		t.Fatalf("the lineage listing meant to hang had ended before the interrupt: %v", err)
	}

	interrupted := time.Now()
	stop()
	took := time.Since(interrupted)
	if took > api.ShutdownLimit {
		t.Fatalf("bunki-core exited %s after it was interrupted with a lineage listing hanging, past its shutdown limit of %s", took, api.ShutdownLimit)
	}
	t.Logf("bunki-core exited %s after it was interrupted with a lineage listing hanging (limit %s)", took.Round(time.Millisecond), api.ShutdownLimit)
	waitFor(t, "the hanging lineage listing ended", interrupted, api.ShutdownLimit, func() bool {
		return errors.Is(syscall.Kill(hung.Pid, 0), syscall.ESRCH)
	})
	select {
	case <-answered:
	case <-time.After(5 * time.Second):
		t.Fatal("the lineage request was still open 5 seconds after bunki-core exited")
	}
}

// TestLineageWithANiwaThatHasNone runs bunki-core against a niwa whose
// lineage listing exits 2 in every workspace, as one older than the command
// does: every root reads unreadable, the list still shows every session,
// and starting a task and sending a message work as before.
func TestLineageWithANiwaThatHasNone(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	second := twoWorkspaces(t, l)
	for _, root := range []string{l.Workspace, second} {
		if err := fixture.ClearLineage(l.NiwaDir, root); err != nil {
			t.Fatal(err)
		}
	}
	s := start(t, l, l.NiwaDir)
	cred := s.exchange(t)

	list := s.list(t, cred)
	if len(list.Tasks) != 4 {
		t.Fatalf("%d tasks listed, want 4", len(list.Tasks))
	}
	for _, root := range []string{l.Workspace, second} {
		s.wantLineage(t, cred, root, pagedata.StatusUnreadable)
	}
	if list := s.list(t, cred); len(list.Tasks) != 4 {
		t.Fatalf("%d tasks listed after the lineage reads, want 4", len(list.Tasks))
	}

	if res := s.start(t, cred, startBody(t, l.Workspace, "shirabe:work-on", "fix the login redirect", "login-fix")); res.Result != "started" {
		t.Fatalf("start = %+v, want started", res)
	}
	if got := s.message(t, cred, lineageA.id, "heron", "now"); got["result"] != "delivered" {
		t.Fatalf("send answered %v, want delivered", got)
	}
	for _, c := range lineageCalls(t, l) {
		if !slices.Equal(c.Args, []string{"lineage", "list", "--json"}) {
			t.Errorf("niwa ran %q, want only lineage list --json", c.Args)
		}
	}
}
