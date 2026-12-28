package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/appenv"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// These tests run the task list end to end inside the test process: the real
// sources, a fake niwa found through PATH, and the fixture workspaces under
// testdata/niwa. Each case logs the entries it got, so a CI log shows them.

// fixtureAddr is the address the handler is built for; requests name it as
// their Host.
const fixtureAddr = "127.0.0.1:7471"

// The fixture's tasks across alpha, beta and gamma, in the order the list
// must show them.
var (
	allIDs = []string{
		"dispatch-alpha-report",
		"33333333-3333-4333-8333-333333333333",
		"dispatch-gamma-retry",
		"11111111-1111-4111-8111-111111111111",
	}
	allNames = []string{"fix-report-export", "beta-1", "retry-flaky-test resumed", "11111111"}
)

func TestTaskListFixtures(t *testing.T) {
	fake := buildFake(t)
	ws := copyWorkspaces(t)
	alpha, beta, gamma := ws["alpha"], ws["beta"], ws["gamma"]
	all := []niwaWorkspace{{Root: alpha}, {Root: beta}, {Root: gamma}}
	listing := niwaDir(t, fake, listingFor(t, all), nil, 0)
	v045 := scenario(t, fake, "v0.45.0")

	var fromListing []pagedata.TaskEntry

	t.Run("listing with no roots named shows every workspace", func(t *testing.T) {
		list := taskList(t, listing, nil)
		wantMode(t, list, "listing")
		wantProblems(t, list)
		wantTasks(t, list, allIDs, allNames)
		fromListing = list.Tasks
	})

	t.Run("listing filtered to one root", func(t *testing.T) {
		list := taskList(t, listing, []string{beta})
		wantProblems(t, list)
		wantTasks(t, list, allIDs[1:2], allNames[1:2])
	})

	t.Run("listing filtered to two roots", func(t *testing.T) {
		list := taskList(t, listing, []string{alpha, gamma})
		wantProblems(t, list)
		wantTasks(t, list, []string{allIDs[0], allIDs[2], allIDs[3]}, []string{allNames[0], allNames[2], allNames[3]})
	})

	t.Run("a nonexistent root is named as unreadable", func(t *testing.T) {
		missing := filepath.Join(filepath.Dir(alpha), "no-such-workspace")
		list := taskList(t, listing, []string{beta, missing})
		wantProblems(t, list, missing+" unreadable")
		wantTasks(t, list, allIDs[1:2], allNames[1:2])
	})

	t.Run("a shared dispatch id is one task using the newer session", func(t *testing.T) {
		list := taskList(t, listing, []string{gamma})
		wantTasks(t, list, []string{"dispatch-gamma-retry"}, []string{"retry-flaky-test resumed"})
		if c := list.Tasks[0].Created; c == nil || !c.Equal(time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)) {
			t.Fatalf("created = %v, want the newer session's 2026-11-29T09:00:00Z", c)
		}
	})

	t.Run("v0.45.0 with roots named reads the records", func(t *testing.T) {
		list := taskList(t, v045, []string{alpha, beta, gamma})
		wantMode(t, list, "records")
		wantProblems(t, list)
		wantTasks(t, list, allIDs, allNames)
		if !reflect.DeepEqual(mustJSON(t, list.Tasks), mustJSON(t, fromListing)) {
			t.Fatalf("records gave\n%s\nthe listing gave\n%s", mustJSON(t, list.Tasks), mustJSON(t, fromListing))
		}
	})

	t.Run("v0.45.0 with no roots names the option", func(t *testing.T) {
		list := taskList(t, v045, nil)
		wantMode(t, list, "records")
		wantProblems(t, list, "niwa --workspace-root")
		wantTasks(t, list, nil, nil)
	})

	t.Run("v0.45.0 with a nonexistent root names it", func(t *testing.T) {
		missing := filepath.Join(filepath.Dir(alpha), "no-such-workspace")
		list := taskList(t, v045, []string{missing, beta})
		wantProblems(t, list, missing+" unreadable")
		wantTasks(t, list, allIDs[1:2], allNames[1:2])
	})

	t.Run("absent niwa names the command and the error", func(t *testing.T) {
		list := taskList(t, t.TempDir(), nil)
		wantProblems(t, list, `niwa "niwa"`)
		if e := list.Problems[0].Error; !strings.Contains(e, "niwa sessions --json") || !strings.Contains(e, "not found") {
			t.Fatalf("error %q doesn't name the command and the error", e)
		}
		wantTasks(t, list, nil, nil)
	})

	t.Run("a refusal shows its message", func(t *testing.T) {
		list := taskList(t, scenario(t, fake, "refusal"), nil)
		wantProblems(t, list, "niwa the workspace registry is unreadable")
		wantTasks(t, list, nil, nil)
	})

	t.Run("listing with one of two workspaces unreadable shows the other", func(t *testing.T) {
		dir := niwaDir(t, fake, listingFor(t, []niwaWorkspace{{Root: alpha}, {Root: beta, Unreadable: true}}), nil, 0)
		list := taskList(t, dir, nil)
		wantProblems(t, list, beta+" unreadable")
		wantTasks(t, list, []string{allIDs[0], allIDs[3]}, []string{allNames[0], allNames[3]})
	})

	t.Run("listing with both workspaces unreadable names both", func(t *testing.T) {
		dir := niwaDir(t, fake, listingFor(t, []niwaWorkspace{{Root: alpha, Unreadable: true}, {Root: beta, Unreadable: true}}), nil, 0)
		list := taskList(t, dir, nil)
		wantProblems(t, list, alpha+" unreadable", beta+" unreadable")
		wantTasks(t, list, nil, nil)
	})

	t.Run("records with one of two workspaces unreadable shows the other", func(t *testing.T) {
		own := copyWorkspaces(t)
		lockSessions(t, own["beta"])
		list := taskList(t, v045, []string{own["alpha"], own["beta"]})
		wantProblems(t, list, own["beta"]+" unreadable")
		wantTasks(t, list, []string{allIDs[0], allIDs[3]}, []string{allNames[0], allNames[3]})
	})

	t.Run("records with both workspaces unreadable names both", func(t *testing.T) {
		own := copyWorkspaces(t)
		lockSessions(t, own["alpha"])
		lockSessions(t, own["beta"])
		list := taskList(t, v045, []string{own["alpha"], own["beta"]})
		wantProblems(t, list, own["alpha"]+" unreadable", own["beta"]+" unreadable")
		wantTasks(t, list, nil, nil)
	})

	t.Run("an empty listing has no tasks and no problems", func(t *testing.T) {
		dir := niwaDir(t, fake, listingFor(t, nil), nil, 0)
		list := taskList(t, dir, nil)
		wantMode(t, list, "listing")
		wantProblems(t, list)
		wantTasks(t, list, nil, nil)
	})

	t.Run("niwa v0.59.1 lists a renamed session under its current name", func(t *testing.T) {
		list := taskList(t, scenario(t, fake, "v0.59.1-current-name"), nil)
		wantMode(t, list, "listing")
		wantProblems(t, list)
		wantTasks(t, list,
			[]string{
				"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
				"bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
				"cccccccc-cccc-4ccc-8ccc-cccccccccccc",
				"dddddddd-dddd-4ddd-8ddd-dddddddddddd",
			},
			[]string{"Report export – take 2", "flaky-retry", "gone-task", "bidi-task"})
		current := []string{}
		for _, e := range list.Tasks {
			current = append(current, e.CurrentName)
		}
		if strings.Join(current, ",") != "Report export – take 2,flaky-retry,," {
			t.Fatalf("current names = %q", current)
		}
	})

	t.Run("niwa from main at f506ff840 gives each task its dispatch role", func(t *testing.T) {
		list := taskList(t, scenario(t, fake, "main-f506ff840-dispatch-role"), nil)
		wantMode(t, list, "listing")
		wantProblems(t, list)
		got := map[string]string{}
		for _, e := range list.Tasks {
			got[e.Name] = e.DispatchRole
		}
		want := map[string]string{
			"lead-director": "director", "stopped-director": "director",
			"lane-manager": "manager", "solo-manager": "manager", "stopped-manager": "manager",
			"lane-unit": "worker", "solo-manager-unit": "worker", "lone-worker": "worker", "stopped-worker": "worker",
			"no-role-dispatch": "none", "hook-session": "none",
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("dispatch roles = %v, want %v", got, want)
		}
	})

	t.Run("a listing from a niwa before dispatch_role gives no task a role", func(t *testing.T) {
		list := taskList(t, listing, nil)
		for _, e := range list.Tasks {
			if e.DispatchRole != "" {
				t.Fatalf("task %s has dispatch_role %q from a listing without the field", e.ID, e.DispatchRole)
			}
		}
	})

	t.Run("a listing from a niwa before current_name names tasks by session name", func(t *testing.T) {
		list := taskList(t, listing, nil)
		for _, e := range list.Tasks {
			if e.CurrentName != "" {
				t.Fatalf("task %s has current_name %q from a listing without the field", e.ID, e.CurrentName)
			}
		}
		wantTasks(t, list, allIDs, allNames)
	})

	t.Run("niwa output over 32 MB is a failed listing", func(t *testing.T) {
		big := append(bytes.Repeat([]byte(" "), 32<<20), listingFor(t, all)...)
		list := taskList(t, niwaDir(t, fake, big, nil, 0), nil)
		wantProblems(t, list, "niwa 32 MB")
		wantTasks(t, list, nil, nil)
	})
}

// TestTaskListRejectsInvalidSessions runs the validation table through both
// sources: each invalid session becomes a problem naming the session and the
// rule, and only the valid one is listed.
func TestTaskListRejectsInvalidSessions(t *testing.T) {
	type bad struct {
		record  map[string]string
		subject string
		rule    string
	}
	var table []bad
	ids := []string{"a..b", "a/b", `a\b`, "a b", "a;b", "a$b", "a\nb", "a\x00b", "café", ""}
	for i, id := range ids {
		subject := "session " + strconv.QuoteToASCII(id)
		if id == "" {
			subject = "a session with no id"
		}
		table = append(table, bad{
			record:  map[string]string{"session_id": id, "instance_path": "/srv/i"},
			subject: subject,
			rule:    "the session id isn't a plain token",
		})
		if id == "" {
			continue // an empty dispatch id means there is none
		}
		sid := fmt.Sprintf("bad-dispatch-%02d", i)
		table = append(table, bad{
			record:  map[string]string{"session_id": sid, "dispatch_id": id, "instance_path": "/srv/i"},
			subject: "session " + sid,
			rule:    "the dispatch id isn't a plain token",
		})
	}
	for i, p := range []string{"relative/path", "./inst", ".", ""} {
		sid := fmt.Sprintf("bad-path-%02d", i)
		table = append(table, bad{
			record:  map[string]string{"session_id": sid, "instance_path": p},
			subject: "session " + sid,
			rule:    "the instance path isn't absolute",
		})
	}

	root := filepath.Join(t.TempDir(), "invalid")
	dir := filepath.Join(root, ".niwa", "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name string, rec map[string]string) {
		if err := os.WriteFile(filepath.Join(dir, name), mustJSON(t, rec), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for i, b := range table {
		write(fmt.Sprintf("bad-%02d.json", i), b.record)
	}
	write("good.json", map[string]string{"session_id": "the-good-one", "instance_name": "good-1", "instance_path": "/srv/good", "created": "2026-11-30T10:00:00Z"})

	fake := buildFake(t)
	sources := map[string]string{
		"listing": niwaDir(t, fake, listingFor(t, []niwaWorkspace{{Root: root}}), nil, 0),
		"records": scenario(t, fake, "v0.45.0"),
	}
	for _, mode := range []string{"listing", "records"} {
		t.Run(mode, func(t *testing.T) {
			list := taskList(t, sources[mode], []string{root})
			wantMode(t, list, mode)
			wantTasks(t, list, []string{"the-good-one"}, []string{"good-1"})
			if len(list.Problems) != len(table) {
				t.Fatalf("got %d problems, want %d", len(list.Problems), len(table))
			}
			for _, b := range table {
				found := false
				for _, p := range list.Problems {
					if p.Subject == b.subject && strings.HasPrefix(p.Error, b.rule) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("no problem names %s with %q", b.subject, b.rule)
				}
			}
		})
	}
}

// TestTaskListSpeed times 100 sessions through each source, 50 of them with a
// session file in the Claude folder, and prints the median of five runs. A busy
// machine has about that many files, most of them smaller than these 4 KB. A
// session with a file reads as working, so the marks say how many files were
// read.
func TestTaskListSpeed(t *testing.T) {
	const sessions, live, fileSize = 100, 50, 4 << 10
	claudeHome := t.TempDir()
	if err := os.Mkdir(filepath.Join(claudeHome, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "busy")
	dir := filepath.Join(root, ".niwa", "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for i := range sessions {
		id := fmt.Sprintf("%08d-0000-4000-8000-000000000000", i)
		rec := map[string]any{
			"session_id":    id,
			"instance_name": fmt.Sprintf("busy-%d", i),
			"instance_path": fmt.Sprintf("/srv/busy/busy-%d", i),
			"created":       start.Add(time.Duration(i) * time.Minute).Format(time.RFC3339Nano),
			"dispatch_id":   fmt.Sprintf("dispatch-%03d", i),
			"agent":         "claude",
		}
		if err := os.WriteFile(filepath.Join(dir, id+".json"), mustJSON(t, rec), 0o600); err != nil {
			t.Fatal(err)
		}
		if i >= live {
			continue
		}
		file := map[string]any{
			"pid":             10000 + i,
			"sessionId":       id,
			"status":          "busy",
			"statusUpdatedAt": start.UnixMilli(),
		}
		file["padding"] = strings.Repeat("x", fileSize-len(mustJSON(t, file)))
		if err := os.WriteFile(filepath.Join(claudeHome, "sessions", fmt.Sprintf("%d.json", 10000+i)), mustJSON(t, file), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fake := buildFake(t)
	sources := map[string]string{
		"listing": niwaDir(t, fake, listingFor(t, []niwaWorkspace{{Root: root}}), nil, 0),
		"records": scenario(t, fake, "v0.45.0"),
	}
	for _, mode := range []string{"listing", "records"} {
		t.Run(mode, func(t *testing.T) {
			var runs []time.Duration
			read := 0
			for range 5 {
				began := time.Now()
				list := taskListAt(t, claudeHome, sources[mode], []string{root})
				runs = append(runs, time.Since(began))
				if len(list.Tasks) != sessions || len(list.Problems) != 0 {
					t.Fatalf("got %d tasks and %d problems, want %d and none", len(list.Tasks), len(list.Problems), sessions)
				}
				read = 0
				for _, e := range list.Tasks {
					if e.Mark == pagedata.MarkWorking {
						read++
					}
				}
				if read != live {
					t.Fatalf("%d session files were read, want %d", read, live)
				}
			}
			sort.Slice(runs, func(i, j int) bool { return runs[i] < runs[j] })
			median := runs[len(runs)/2]
			t.Logf("%s: %d sessions, %d session files of about %d bytes read, median of 5 runs %s (runs %v)", mode, sessions, read, fileSize, median, runs)
			if median >= time.Second {
				t.Fatalf("median %s, want under 1s", median)
			}
		})
	}
}

// testHandler is the real handler for fixtureAddr with niwa looked up on
// path, which is read as PATH is. It spends the start code and returns the
// credential.
func testHandler(t *testing.T, path string, roots []string) (http.Handler, string) {
	t.Helper()
	srv, cred := handlerServer(t, path, roots)
	return srv.Handler(), cred
}

// handlerServer is the server testHandler's handler is of.
func handlerServer(t *testing.T, path string, roots []string) (*api.Server, string) {
	t.Helper()
	g, err := guard.New(fixtureAddr)
	if err != nil {
		t.Fatal(err)
	}
	_, code, _ := strings.Cut(g.Link(), "#")
	cred, ok := g.Exchange(code)
	if !ok {
		t.Fatal("the start code wasn't accepted")
	}
	env, err := appenv.Resolve(appenv.Options{DataDir: t.TempDir(), PATH: path})
	if err != nil {
		t.Fatal(err)
	}
	srv, _, _ := newServer(g, roots, niwarun.Runner{SearchPath: env.SearchPath}, niwarun.VersionReady, nil)
	return srv, cred
}

// buildFake builds the fake niwa once for a test and returns its path.
func buildFake(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "niwa")
	if err := fixture.BuildFakeNiwa(path); err != nil {
		t.Fatal(err)
	}
	return path
}

// niwaDir makes a directory holding a copy of the fake niwa that prints
// stdout and stderr and exits with exit. It's the PATH a case runs with.
func niwaDir(t *testing.T, fake string, stdout, stderr []byte, exit int) string {
	t.Helper()
	dir := t.TempDir()
	bin, err := os.ReadFile(fake)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		"stdout.txt": stdout,
		"stderr.txt": stderr,
		"exit.txt":   []byte(strconv.Itoa(exit) + "\n"),
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "niwa"), bin, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// scenario makes a niwa directory from testdata/niwa/<name>, whose
// stdout.txt, stderr.txt and exit.txt are each optional.
func scenario(t *testing.T, fake, name string) string {
	t.Helper()
	src := filepath.Join(repoRoot(t), "testdata", "niwa", name)
	read := func(file string) []byte {
		data, err := os.ReadFile(filepath.Join(src, file))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return data
	}
	exit := 0
	if e := strings.TrimSpace(string(read("exit.txt"))); e != "" {
		n, err := strconv.Atoi(e)
		if err != nil {
			t.Fatal(err)
		}
		exit = n
	}
	return niwaDir(t, fake, read("stdout.txt"), read("stderr.txt"), exit)
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := fixture.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// copyWorkspaces copies the fixture workspaces into a fresh directory, so a
// case can change them, and returns each one's root by name.
func copyWorkspaces(t *testing.T) map[string]string {
	t.Helper()
	src := filepath.Join(repoRoot(t), "testdata", "niwa", "workspaces")
	dst := resolvedTemp(t)
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, name := range []string{"alpha", "beta", "gamma"} {
		out[name] = filepath.Join(dst, name)
	}
	return out
}

// lockSessions makes a workspace's session records unreadable for the rest
// of the test.
func lockSessions(t *testing.T, root string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root reads a directory whatever its mode")
	}
	dir := filepath.Join(root, ".niwa", "sessions")
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
}

// niwaWorkspace is one workspace the generated listing reports.
type niwaWorkspace struct {
	Root       string
	Unreadable bool
}

// listingFor prints what `niwa sessions --json` prints for these workspaces:
// one row per session record niwa can parse, with the creation time in UTC to
// the second and left out when it's zero, and an absent agent read as
// claude. An unreadable workspace has state sessions-unreadable and no rows.
func listingFor(t *testing.T, workspaces []niwaWorkspace) []byte {
	t.Helper()
	type workspace struct {
		Root  string   `json:"root"`
		Names []string `json:"names"`
		State string   `json:"state"`
	}
	type session struct {
		DispatchID    string `json:"dispatch_id,omitempty"`
		SessionID     string `json:"session_id"`
		ShortID       string `json:"short_id"`
		SessionName   string `json:"session_name,omitempty"`
		InstanceName  string `json:"instance_name"`
		InstancePath  string `json:"instance_path"`
		WorkspaceRoot string `json:"workspace_root"`
		Agent         string `json:"agent"`
	}
	type row struct {
		Session     session `json:"session"`
		Exists      string  `json:"exists"`
		HasInstance bool    `json:"has_instance"`
		Created     string  `json:"created,omitempty"`
	}
	doc := struct {
		Schema     string      `json:"schema"`
		Workspaces []workspace `json:"workspaces"`
		Sessions   []row       `json:"sessions"`
	}{Schema: "niwa.session.list/v1", Workspaces: []workspace{}, Sessions: []row{}}

	for _, w := range workspaces {
		state := "ok"
		if w.Unreadable {
			state = "sessions-unreadable"
		}
		doc.Workspaces = append(doc.Workspaces, workspace{Root: w.Root, Names: []string{filepath.Base(w.Root)}, State: state})
		if w.Unreadable {
			continue
		}
		dir := filepath.Join(w.Root, ".niwa", "sessions")
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			var rec struct {
				SessionID    string    `json:"session_id"`
				DispatchID   string    `json:"dispatch_id"`
				SessionName  string    `json:"session_name"`
				InstanceName string    `json:"instance_name"`
				InstancePath string    `json:"instance_path"`
				Agent        string    `json:"agent"`
				Created      time.Time `json:"created"`
			}
			if json.Unmarshal(data, &rec) != nil {
				continue
			}
			short := rec.SessionID
			if len(short) > 8 {
				short = short[:8]
			}
			agent := rec.Agent
			if agent == "" {
				agent = "claude"
			}
			r := row{
				Session: session{
					DispatchID:    rec.DispatchID,
					SessionID:     rec.SessionID,
					ShortID:       short,
					SessionName:   rec.SessionName,
					InstanceName:  rec.InstanceName,
					InstancePath:  rec.InstancePath,
					WorkspaceRoot: w.Root,
					Agent:         agent,
				},
				Exists:      "unknown",
				HasInstance: false,
			}
			if !rec.Created.IsZero() {
				r.Created = rec.Created.UTC().Format(time.RFC3339)
			}
			doc.Sessions = append(doc.Sessions, r)
		}
	}
	return append(mustJSON(t, doc), '\n')
}

// taskList is taskListAt with an empty Claude folder, so no session has a
// status record.
func taskList(t *testing.T, niwaPath string, roots []string) pagedata.TaskList {
	t.Helper()
	return taskListAt(t, t.TempDir(), niwaPath, roots)
}

// taskListAt serves GET /api/tasks with the real sources, niwa found in
// niwaPath, the session files in claudeHome and roots named, checks the
// response against the committed schema, logs it, and returns it.
func taskListAt(t *testing.T, claudeHome, niwaPath string, roots []string) pagedata.TaskList {
	t.Helper()
	ownHome(t, claudeHome)
	h, cred := testHandler(t, niwaPath, roots)
	req := httptest.NewRequest("GET", "http://"+fixtureAddr+"/api/tasks", nil)
	req.Header.Set(guard.CredentialHeader, cred)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("GET /api/tasks = %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.Bytes()
	checkSchema(t, body)

	var list pagedata.TaskList
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatal(err)
	}
	t.Logf("mode %s, %d tasks, %d problems", list.Mode, len(list.Tasks), len(list.Problems))
	for _, e := range list.Tasks {
		created := "untimed"
		if e.Created != nil {
			created = e.Created.Format(time.RFC3339)
		}
		t.Logf("  task %s %q %s %s", e.ID, e.Name, created, e.WorkspaceRoot)
	}
	for _, p := range list.Problems {
		t.Logf("  problem %s: %s", p.Subject, p.Error)
	}
	return list
}

func wantMode(t *testing.T, list pagedata.TaskList, mode string) {
	t.Helper()
	if list.Mode != mode {
		t.Fatalf("mode = %q, want %q", list.Mode, mode)
	}
}

func wantTasks(t *testing.T, list pagedata.TaskList, ids, names []string) {
	t.Helper()
	var gotIDs, gotNames []string
	for _, e := range list.Tasks {
		gotIDs = append(gotIDs, e.ID)
		gotNames = append(gotNames, e.Name)
	}
	if !reflect.DeepEqual(gotIDs, ids) || !reflect.DeepEqual(gotNames, names) {
		t.Fatalf("tasks %q named %q, want %q named %q", gotIDs, gotNames, ids, names)
	}
}

// wantProblems checks the problems in order. Each want is the subject, a
// space, and a phrase the error must contain.
func wantProblems(t *testing.T, list pagedata.TaskList, want ...string) {
	t.Helper()
	if len(list.Problems) != len(want) {
		t.Fatalf("problems = %+v, want %d", list.Problems, len(want))
	}
	for i, w := range want {
		subject, phrase := splitWant(w)
		p := list.Problems[i]
		if p.Subject != subject || !strings.Contains(p.Error, phrase) {
			t.Fatalf("problem %d = %+v, want subject %q and an error containing %q", i, p, subject, phrase)
		}
	}
}

// splitWant splits a wantProblems entry at its first space: subjects are
// paths or "niwa", which hold no spaces in these tests.
func splitWant(w string) (string, string) {
	subject, phrase, _ := strings.Cut(w, " ")
	return subject, phrase
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// checkSchema validates a response against schema/bunki.task-list.v1.json,
// and checks the schema refuses the same response with a field taken out.
func checkSchema(t *testing.T, body []byte) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "schema", "bunki.task-list.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	if err := validateSchema(schema, doc, "$"); err != nil {
		t.Fatalf("the response doesn't match the schema: %v\n%s", err, body)
	}

	delete(doc, "mode")
	if validateSchema(schema, doc, "$") == nil {
		t.Fatal("the schema accepted a response with no mode")
	}
	if tasks, _ := doc["tasks"].([]any); len(tasks) > 0 {
		var again map[string]any
		if err := json.Unmarshal(body, &again); err != nil {
			t.Fatal(err)
		}
		delete(again["tasks"].([]any)[0].(map[string]any), "created")
		if validateSchema(schema, again, "$") == nil {
			t.Fatal("the schema accepted a task with no created field")
		}
	}
}

// validateSchema checks v against the parts of JSON Schema the committed
// schemas use: type (integer meaning a number with no fractional part),
// const, enum, pattern, minLength, minimum, format date-time, properties,
// patternProperties, required, additionalProperties false, items, minItems,
// maxItems and oneOf.
func validateSchema(s map[string]any, v any, at string) error {
	if kinds, ok := s["oneOf"].([]any); ok {
		var errs []error
		for _, kind := range kinds {
			if err := validateSchema(kind.(map[string]any), v, at); err != nil {
				errs = append(errs, err)
			}
		}
		if n := len(kinds) - len(errs); n != 1 {
			return fmt.Errorf("%s: matches %d of %d kinds, want one: %w", at, n, len(kinds), errors.Join(errs...))
		}
	}
	if pattern, ok := s["pattern"].(string); ok {
		if str, ok := v.(string); ok && !regexp.MustCompile(pattern).MatchString(str) {
			return fmt.Errorf("%s: %q doesn't match %s", at, str, pattern)
		}
	}
	if c, ok := s["const"]; ok && !reflect.DeepEqual(c, v) {
		return fmt.Errorf("%s: %v isn't %v", at, v, c)
	}
	if enum, ok := s["enum"].([]any); ok {
		found := false
		for _, e := range enum {
			if reflect.DeepEqual(e, v) {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("%s: %v isn't one of %v", at, v, enum)
		}
	}
	if typ, ok := s["type"]; ok {
		var types []any
		switch typ := typ.(type) {
		case string:
			types = []any{typ}
		case []any:
			types = typ
		}
		matched := false
		for _, name := range types {
			if jsonType(v) == name || name == "integer" && isWholeNumber(v) {
				matched = true
			}
		}
		if !matched {
			return fmt.Errorf("%s: a %s, want %v", at, jsonType(v), typ)
		}
	}
	if n, ok := s["minLength"].(float64); ok {
		if str, ok := v.(string); ok && float64(utf8.RuneCountInString(str)) < n {
			return fmt.Errorf("%s: %q is shorter than %v", at, str, n)
		}
	}
	if n, ok := s["minimum"].(float64); ok {
		if num, ok := v.(float64); ok && num < n {
			return fmt.Errorf("%s: %v is less than %v", at, num, n)
		}
	}
	if s["format"] == "date-time" {
		if str, ok := v.(string); ok {
			if _, err := time.Parse(time.RFC3339, str); err != nil {
				return fmt.Errorf("%s: %q isn't a date-time", at, str)
			}
		}
	}
	switch v := v.(type) {
	case map[string]any:
		props, _ := s["properties"].(map[string]any)
		patterns, _ := s["patternProperties"].(map[string]any)
		if req, ok := s["required"].([]any); ok {
			for _, name := range req {
				if _, ok := v[name.(string)]; !ok {
					return fmt.Errorf("%s: %s is missing", at, name)
				}
			}
		}
		for name, val := range v {
			sub, ok := props[name].(map[string]any)
			for pattern, under := range patterns {
				if !ok && regexp.MustCompile(pattern).MatchString(name) {
					sub, ok = under.(map[string]any)
				}
			}
			if !ok {
				if s["additionalProperties"] == false {
					return fmt.Errorf("%s: %s isn't allowed", at, name)
				}
				continue
			}
			if err := validateSchema(sub, val, at+"."+name); err != nil {
				return err
			}
		}
	case []any:
		if n, ok := s["minItems"].(float64); ok && float64(len(v)) < n {
			return fmt.Errorf("%s: %d items, fewer than %v", at, len(v), n)
		}
		if n, ok := s["maxItems"].(float64); ok && float64(len(v)) > n {
			return fmt.Errorf("%s: %d items, more than %v", at, len(v), n)
		}
		if items, ok := s["items"].(map[string]any); ok {
			for i, item := range v {
				if err := validateSchema(items, item, fmt.Sprintf("%s[%d]", at, i)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func jsonType(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case float64:
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return "unknown"
}

// isWholeNumber reports whether a decoded JSON value is a number with no
// fractional part, which is what the schema's "integer" type allows.
func isWholeNumber(v any) bool {
	f, ok := v.(float64)
	return ok && f == math.Trunc(f)
}
