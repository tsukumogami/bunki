package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/makes"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// makePauses is how the fake niwa paces the recorded make stream: a long
// pause before the first line, as niwa v0.49.0 prints nothing until its fill
// of the host mirror ends, then gaps longer than the 2-second bound, so each
// line's state can be told apart from the next.
const makePauses = "4s 2500ms"

// makeStates is the state the page should be shown after each line of the
// recorded stream, written out by hand: the steps, then the repositories.
// The last line is niwa's answer, after which no make is current.
var makeStates = []string{
	"config=running |",
	"config=done |",
	"config=done register=running |",
	"config=done register=done |",
	"config=done register=done clone=running |",
	"config=done register=done clone=running | api=waiting web=waiting",
	"config=done register=done clone=running | api=cloning web=waiting",
	"config=done register=done clone=running | api=cloning web=cloning",
	"config=done register=done clone=running | api=cloning web=cloned",
	"config=done register=done clone=running | api=cloned web=cloned",
	"config=done register=done clone=done | api=cloned web=cloned",
	"config=done register=done clone=done content=running | api=cloned web=cloned",
	"config=done register=done clone=done content=done | api=cloned web=cloned",
	"ended",
}

// summary is a make document's state in makeStates' form, or "starting"
// before niwa's first line.
func summary(doc api.Makes) string {
	if doc.Current == nil {
		return "ended"
	}
	if len(doc.Current.Steps) == 0 && len(doc.Current.Repos) == 0 {
		return "starting"
	}
	var steps, repos []string
	for _, s := range doc.Current.Steps {
		steps = append(steps, s.Name+"="+s.State)
	}
	for _, r := range doc.Current.Repos {
		repos = append(repos, r.Name+"="+r.State)
	}
	return strings.TrimSpace(strings.Join(steps, " ") + " | " + strings.Join(repos, " "))
}

// poll is one read of GET /api/makes and when its answer arrived.
type poll struct {
	at  time.Time
	doc api.Makes
}

func (s started) makes(t *testing.T, cred string) api.Makes {
	t.Helper()
	status, body := do(t, "GET", s.base+"api/makes", "", map[string]string{guard.CredentialHeader: cred})
	var doc api.Makes
	if err := json.Unmarshal(body, &doc); status != 200 || err != nil || doc.Schema != "bunki.makes/v1" {
		t.Fatalf("makes = %d %s", status, body)
	}
	return doc
}

func (s started) postMake(t *testing.T, headers map[string]string, body string) (int, api.MakeResult, []byte) {
	t.Helper()
	status, data := do(t, "POST", s.base+"api/makes", body, headers)
	var res api.MakeResult
	_ = json.Unmarshal(data, &res)
	return status, res, data
}

// makeCalls returns the logged niwa workspace make runs.
func makeCalls(t *testing.T, l fixture.Layout) []fixture.Call {
	t.Helper()
	var out []fixture.Call
	for _, c := range retaskCalls(t, l) {
		if len(c.Args) > 1 && c.Args[0] == "workspace" && c.Args[1] == "make" {
			out = append(out, c)
		}
	}
	return out
}

// makeRecords reads the make records in data's makes/ directory, leaving out
// a temporary file a write in progress holds.
func makeRecords(t *testing.T, data string) map[string]os.FileInfo {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(data, makes.Dir))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]os.FileInfo{}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), appdata.TmpSuffix) || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out[filepath.Join(data, makes.Dir, e.Name())] = info
	}
	return out
}

// TestMakeWorkspace is the step's check: from the page's requests, a make of
// two repositories reaches niwa as one `workspace make --json` run from the
// folder's parent, each line niwa prints shows in a poll within 2 seconds,
// the record is there, owner-only and running while niwa runs and gone once
// both repositories are cloned, and the new workspace takes a task.
func TestMakeWorkspace(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	niwaFile(t, l, "workspace.make.pauses.txt", makePauses)
	tmp := t.TempDir()
	folder := filepath.Join(tmp, fixture.MakeWorkspaceName)
	data := filepath.Join(t.TempDir(), "data")
	s, _ := startIn(t, l, l.NiwaDir, data)
	cred := s.exchange(t)

	const api1, web1 = "https://example.test/api.git", "https://example.test/web.git"
	body, err := json.Marshal(map[string]any{"name": fixture.MakeWorkspaceName, "folder": folder, "repos": []string{api1, web1}})
	if err != nil {
		t.Fatal(err)
	}

	// The guard comes first: no credential, a wrong one, no Origin and a
	// sibling port's Origin are each refused, and niwa isn't run.
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(s.origin, "http://"))
	p, _ := strconv.Atoi(port)
	sibling := fmt.Sprintf("http://127.0.0.1:%d", p+1)
	for what, headers := range map[string]map[string]string{
		"no credential":    {"Origin": s.origin},
		"wrong credential": {guard.CredentialHeader: strings.Repeat("0", len(cred)), "Origin": s.origin},
		"no Origin":        {guard.CredentialHeader: cred},
		"sibling Origin":   {guard.CredentialHeader: cred, "Origin": sibling},
	} {
		if status, _, data := s.postMake(t, headers, string(body)); status != 403 {
			t.Errorf("make with %s = %d %s, want 403", what, status, data)
		}
	}
	if calls := makeCalls(t, l); len(calls) != 0 {
		t.Fatalf("niwa ran %d makes after refused requests, want none", len(calls))
	}

	acting := map[string]string{guard.CredentialHeader: cred, "Origin": s.origin}
	status, res, raw := s.postMake(t, acting, string(body))
	if status != 200 || res.Result != "started" || len(res.ID) != 16 {
		t.Fatalf("make = %d %s, want started with a 16-character id", status, raw)
	}

	var polls []poll
	sawRecordBefore, sawRecordAfter, checkedBusy := false, false, false
	deadline := time.Now().Add(90 * time.Second)
	for {
		doc := s.makes(t, cred)
		polls = append(polls, poll{time.Now(), doc})
		if doc.Current != nil {
			recs := makeRecords(t, data)
			if len(recs) != 1 {
				t.Fatalf("while the make runs, %s holds %d records, want 1", filepath.Join(data, makes.Dir), len(recs))
			}
			for path, info := range recs {
				if info.Mode().Perm() != 0o600 {
					t.Errorf("record %s has mode %o, want 600", path, info.Mode().Perm())
				}
				var rec makes.Record
				b, err := os.ReadFile(path)
				if err != nil || json.Unmarshal(b, &rec) != nil {
					t.Fatalf("record %s doesn't read: %v %s", path, err, b)
				}
				if rec.Running != "make" || rec.ID != res.ID || rec.Folder != folder || rec.Name != fixture.MakeWorkspaceName {
					t.Errorf("record = %+v, want running make for this make", rec)
				}
				if len(doc.Current.Steps) == 0 {
					sawRecordBefore = true
					if len(rec.Lines) != 0 {
						t.Errorf("before niwa's first line the record holds lines %q, want none", rec.Lines)
					}
				} else {
					sawRecordAfter = true
				}
			}
		}
		if doc.Current != nil && len(doc.Current.Steps) > 0 && !checkedBusy {
			checkedBusy = true
			// One make at a time, and the rest of the page keeps answering.
			status, again, raw := s.postMake(t, acting, string(body))
			if status != 200 || again.Result != "refused" || again.Sentence != makes.BusySentence {
				t.Errorf("a second make = %d %s, want %q", status, raw, makes.BusySentence)
			}
			if status, body := do(t, "GET", s.base+"api/tasks", "", map[string]string{guard.CredentialHeader: cred}); status != 200 {
				t.Errorf("task list during the make = %d %s", status, body)
			}
			if r := s.start(t, cred, startBody(t, l.Workspace, "plain", "check the build", "")); r.Result != "started" {
				t.Errorf("start during the make = %+v, want started", r)
			}
		}
		if doc.Current == nil && doc.Last != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the make didn't end within 90 seconds; last poll %+v", doc)
		}
		time.Sleep(time.Second)
	}
	if !sawRecordBefore || !sawRecordAfter {
		t.Errorf("record seen before niwa's first line %v, after it %v; want both", sawRecordBefore, sawRecordAfter)
	}
	if !checkedBusy {
		t.Error("no poll caught the make between its first line and its end")
	}

	printed, err := l.StreamLog()
	if err != nil {
		t.Fatal(err)
	}
	if len(printed) != len(makeStates) {
		t.Fatalf("the fake niwa printed %d lines, want %d", len(printed), len(makeStates))
	}
	logPolls := func() {
		for _, p := range polls {
			t.Logf("%s %s", p.at.Format("15:04:05.000"), summary(p.doc))
		}
		for _, p := range printed {
			t.Logf("line %d printed at %s", p.Line, p.At.Format("15:04:05.000"))
		}
	}

	// Before niwa's first line, the make is current with its name and folder
	// and no steps or repositories.
	starting := 0
	for _, p := range polls {
		if !p.at.Before(printed[0].At) {
			break
		}
		if summary(p.doc) != "starting" || p.doc.Current.Name != fixture.MakeWorkspaceName || p.doc.Current.Folder != folder {
			logPolls()
			t.Fatalf("a poll before niwa's first line = %+v, want the make starting", p.doc.Current)
		}
		starting++
	}
	if starting == 0 {
		logPolls()
		t.Fatal("no poll came before niwa's first line")
	}

	// Each line's state shows in a poll within 2 seconds of its printing.
	for i, p := range printed {
		ok := false
		for _, q := range polls {
			if q.at.Before(p.At) || q.at.After(p.At.Add(2*time.Second)) {
				continue
			}
			if slices.Contains(makeStates[i:], summary(q.doc)) {
				ok = true
				break
			}
		}
		if !ok {
			logPolls()
			t.Fatalf("line %d's state %q didn't show in a poll within 2 seconds", i, makeStates[i])
		}
	}

	calls := makeCalls(t, l)
	want := []string{"workspace", "make", "--json", "--repo", api1, "--repo", web1, fixture.MakeWorkspaceName, folder}
	if len(calls) != 1 || !slices.Equal(calls[0].Args, want) {
		t.Fatalf("niwa ran makes %+v, want exactly one with %q", calls, want)
	}
	if !sameDir(t, calls[0].Dir, tmp) {
		t.Fatalf("the make ran in %s, want the folder's parent %s", calls[0].Dir, tmp)
	}
	t.Logf("niwa ran: %q in %s", calls[0].Args, calls[0].Dir)

	last := polls[len(polls)-1].doc.Last
	if last.Result != makes.Finished || last.Folder != folder || last.Name != fixture.MakeWorkspaceName {
		t.Fatalf("last = %+v, want finished for %s", last, folder)
	}
	if recs := makeRecords(t, data); len(recs) != 0 {
		t.Fatalf("after the make, records %v are left, want none", recs)
	}

	// niwa made the workspace; standing in for it, the folder now exists and
	// the listing names it. A task sent there runs from it.
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	niwaFile(t, l, "workspace.stdout.txt", fixture.WorkspaceListOf(map[string]string{
		fixture.WorkspaceName: l.Workspace, fixture.MakeWorkspaceName: folder,
	}))
	before := len(dispatchCalls(t, l))
	if r := s.start(t, cred, startBody(t, folder, "plain", "add a readme", "")); r.Result != "started" {
		t.Fatalf("start in the new workspace = %+v, want started", r)
	}
	dispatches := dispatchCalls(t, l)
	if len(dispatches) != before+1 || !sameDir(t, dispatches[len(dispatches)-1].Dir, folder) {
		t.Fatalf("dispatches %+v, want one more run from %s", dispatches, folder)
	}
}
