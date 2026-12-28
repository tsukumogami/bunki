package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// makePauses is how the fake niwa paces the recorded make stream, a pause
// before each line. The first is long, as niwa v0.49.0 prints nothing until its
// fill of the host mirror ends. Three more are longer than the 2-second bound:
// after the first line, after a repository's line and before niwa's answer. A
// state shown only once the next line comes misses the bound there, and in a
// short gap it wouldn't. That each line gives exactly its own state is checked in
// core/internal/makes (TestEachRecordedLineShowsBeforeTheNext), without a wait.
const makePauses = "4s 2500ms" +
	" 500ms 500ms 500ms 500ms 500ms 2500ms" +
	" 500ms 500ms 500ms 500ms 500ms 2500ms"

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
// folder's parent, each line niwa prints shows in a poll within 2 seconds, in
// its own state or a later line's, the record is there, owner-only and running
// while niwa runs and gone once both repositories are cloned, and the new
// workspace takes a task.
func TestMakeWorkspace(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	niwaFile(t, l, "workspace.make.pauses.txt", makePauses)
	tmp := resolvedTemp(t)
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
			var path string
			var info os.FileInfo
			var b []byte
			var err error
			for path, info = range recs {
				b, err = os.ReadFile(path)
			}
			// niwa may print a line, or end, between the state's answer and the
			// record's read. bunki-core changes both under one lock, so the state
			// asked for again, now that the record is read, says what the record
			// had to be: there while a make is still current, and without lines
			// while that make has no steps.
			again := s.makes(t, cred)
			gone := len(recs) == 0 || errors.Is(err, os.ErrNotExist)
			switch {
			case gone && again.Current == nil:
				// The make ended in between and took its record with it.
			case len(recs) != 1:
				t.Fatalf("while the make runs, %s holds %d records, want 1", filepath.Join(data, makes.Dir), len(recs))
			default:
				if info.Mode().Perm() != 0o600 {
					t.Errorf("record %s has mode %o, want 600", path, info.Mode().Perm())
				}
				var rec makes.Record
				if err != nil || json.Unmarshal(b, &rec) != nil {
					t.Fatalf("record %s doesn't read: %v %s", path, err, b)
				}
				if rec.Running != "make" || rec.ID != res.ID || rec.Folder != folder || rec.Name != fixture.MakeWorkspaceName {
					t.Errorf("record = %+v, want running make for this make", rec)
				}
				if len(doc.Current.Steps) > 0 {
					sawRecordAfter = true
				} else if again.Current != nil && len(again.Current.Steps) == 0 {
					sawRecordBefore = true
					if len(rec.Lines) != 0 {
						t.Errorf("before niwa's first line the record holds lines %q, want none", rec.Lines)
					}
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

	// Each line's state, or a later line's, shows in a poll within 2 seconds of
	// its printing.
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

// retryCalls returns the logged niwa workspace retry runs.
func retryCalls(t *testing.T, l fixture.Layout) []fixture.Call {
	t.Helper()
	var out []fixture.Call
	for _, c := range retaskCalls(t, l) {
		if len(c.Args) > 1 && c.Args[0] == "workspace" && c.Args[1] == "retry" {
			out = append(out, c)
		}
	}
	return out
}

// niwaStream writes one of the fake niwa's files byte for byte: a stream's
// last newline is its own, with no blank line after it.
func niwaStream(t *testing.T, l fixture.Layout, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(l.NiwaDir, name), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// waitMakeEnd polls GET /api/makes until no run is current and returns the
// last ended run's answer. each, when set, sees every poll while a run is
// current.
func (s started) waitMakeEnd(t *testing.T, cred string, each func(api.Makes)) api.Makes {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		doc := s.makes(t, cred)
		if doc.Current == nil && doc.Last != nil {
			return doc
		}
		if each != nil && doc.Current != nil {
			each(doc)
		}
		if time.Now().After(deadline) {
			t.Fatalf("the run didn't end within 30 seconds; last poll %+v", doc)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (s started) postRetry(t *testing.T, cred, id, body string) (int, api.MakeResult, []byte) {
	t.Helper()
	status, data := do(t, "POST", s.base+"api/makes/"+id+"/retry", body, map[string]string{guard.CredentialHeader: cred, "Origin": s.origin})
	var res api.MakeResult
	_ = json.Unmarshal(data, &res)
	return status, res, data
}

func (s started) dismiss(t *testing.T, cred, id string) (int, api.MakeResult, []byte) {
	t.Helper()
	status, data := do(t, "DELETE", s.base+"api/makes/"+id, "", map[string]string{guard.CredentialHeader: cred, "Origin": s.origin})
	var res api.MakeResult
	_ = json.Unmarshal(data, &res)
	return status, res, data
}

// readMakeRecord reads the record id in data's makes/ directory.
func readMakeRecord(t *testing.T, data, id string) (makes.Record, bool) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(data, makes.Dir, id+".json"))
	if os.IsNotExist(err) {
		return makes.Record{}, false
	}
	var rec makes.Record
	if err != nil || json.Unmarshal(b, &rec) != nil {
		t.Fatalf("record %s doesn't read: %v %s", id, err, b)
	}
	return rec, true
}

func repoOf(repos []makes.Repo, name string) makes.Repo {
	for _, r := range repos {
		if r.Name == name {
			return r
		}
	}
	return makes.Repo{}
}

// makeNotFinished starts bunki-core on a fixture whose make, the recorded
// niwa v0.49.0 stream, fails web with reason network and exit 7, makes acme
// in <temp>/acme and waits for the make to end not finished. It returns the
// record id.
func makeNotFinished(t *testing.T, l fixture.Layout, s started, cred, folder string) string {
	t.Helper()
	failed, err := fixture.MakeFailedStream()
	if err != nil {
		t.Fatal(err)
	}
	niwaStream(t, l, "workspace.make.stdout.txt", failed)
	niwaStream(t, l, "workspace.make.exit.txt", []byte("7\n"))
	body, err := json.Marshal(map[string]any{"name": fixture.MakeWorkspaceName, "folder": folder, "repos": []string{"https://example.test/api.git", "https://example.test/web.git"}})
	if err != nil {
		t.Fatal(err)
	}
	status, res, raw := s.postMake(t, map[string]string{guard.CredentialHeader: cred, "Origin": s.origin}, string(body))
	if status != 200 || res.Result != "started" {
		t.Fatalf("make = %d %s, want started", status, raw)
	}
	doc := s.waitMakeEnd(t, cred, nil)
	if doc.Last.Result != makes.NotFinished || doc.Last.ID != res.ID {
		t.Fatalf("the make ended %+v, want not-finished", doc.Last)
	}
	return res.ID
}

// TestRetryRepository is the step's check: a make that leaves web not
// cloned keeps its record with web failed and its clone sentence; a retry
// of web reaches niwa as exactly `workspace retry --json acme web` from the
// workspace's folder and, once web is cloned, the record is gone. A second
// run has niwa refuse the retry: repo-path-occupied keeps Retry, and
// instance-unknown ends it, across a restart of bunki-core, until the record
// is dismissed.
func TestRetryRepository(t *testing.T) {
	t.Run("retried and cloned", func(t *testing.T) {
		l, err := fixture.Create(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		tmp := resolvedTemp(t)
		folder := filepath.Join(tmp, fixture.MakeWorkspaceName)
		data := filepath.Join(t.TempDir(), "data")
		s, _ := startIn(t, l, l.NiwaDir, data)
		cred := s.exchange(t)
		id := makeNotFinished(t, l, s, cred, folder)

		doc := s.makes(t, cred)
		if len(doc.Records) != 1 || doc.Records[0].ID != id || doc.Records[0].Running != "" || doc.Records[0].NoRetry != "" {
			t.Fatalf("records = %+v, want the make's", doc.Records)
		}
		web, apiRepo := repoOf(doc.Records[0].Repos, "web"), repoOf(doc.Records[0].Repos, "api")
		if web.State != makes.RepoFailed || web.Reason != "network" || web.Sentence != refusal.CloneSentence("network") || !strings.Contains(web.Detail, "Could not resolve host") {
			t.Fatalf("web = %+v, want failed, network, with its sentence and niwa's detail", web)
		}
		if apiRepo.State != makes.RepoCloned {
			t.Fatalf("api = %+v, want cloned", apiRepo)
		}
		rec, ok := readMakeRecord(t, data, id)
		if !ok || rec.Running != "" || repoOf(rec.Repos, "web").State != makes.RepoFailed {
			t.Fatalf("record on disk = %+v, want web failed and nothing running", rec)
		}

		// Bad requests answer 400 and run nothing.
		for _, bad := range []string{"ABCDEF0123456789", "0123456789abcde", "0123456789abcdef0", "0123456789abcdeg"} {
			if status, _, raw := s.postRetry(t, cred, bad, `{"repo":"web"}`); status != 400 {
				t.Errorf("retry of %s = %d %s, want 400", bad, status, raw)
			}
			if status, _, raw := s.dismiss(t, cred, bad); status != 400 {
				t.Errorf("dismiss of %s = %d %s, want 400", bad, status, raw)
			}
		}
		if status, _, raw := s.postRetry(t, cred, id, `{"repo":"nope"}`); status != 400 {
			t.Errorf("retry of a repository the record doesn't list = %d %s, want 400", status, raw)
		}
		if calls := retryCalls(t, l); len(calls) != 0 {
			t.Fatalf("niwa ran retries %+v after bad requests, want none", calls)
		}

		// A record that can't be rewritten with running retry: the makes
		// folder is made read-only, since WriteFile's atomic rename would
		// replace a read-only file. Nothing is started.
		before, err := os.ReadFile(filepath.Join(data, makes.Dir, id+".json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(data, makes.Dir), 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(filepath.Join(data, makes.Dir), 0o700) })
		status, res, raw := s.postRetry(t, cred, id, `{"repo":"web"}`)
		if err := os.Chmod(filepath.Join(data, makes.Dir), 0o700); err != nil {
			t.Fatal(err)
		}
		if status != 200 || res.Result != "refused" || res.Reason != "record-unwritable" || res.Sentence != "bunki couldn't save its record of this workspace, so nothing was started." {
			t.Fatalf("retry with an unwritable record = %d %s", status, raw)
		}
		if after, err := os.ReadFile(filepath.Join(data, makes.Dir, id+".json")); err != nil || string(after) != string(before) {
			t.Fatalf("the record changed: %v\n%s\n%s", err, before, after)
		}
		if calls := retryCalls(t, l); len(calls) != 0 {
			t.Fatalf("niwa ran retries %+v with no record written, want none", calls)
		}

		// niwa made the workspace's folder; standing in for it, the test
		// does. The retry clones web.
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		retry, err := fixture.RetryStream()
		if err != nil {
			t.Fatal(err)
		}
		niwaStream(t, l, "workspace.retry.stdout.txt", retry)
		niwaStream(t, l, "workspace.retry.exit.txt", []byte("0\n"))
		niwaStream(t, l, "workspace.retry.pauses.txt", []byte("300ms\n"))
		status, res, raw = s.postRetry(t, cred, id, `{"repo":"web"}`)
		if status != 200 || res.Result != "started" || res.ID != id {
			t.Fatalf("retry = %d %s, want started", status, raw)
		}
		sawRunning, checkedDismiss := false, false
		end := s.waitMakeEnd(t, cred, func(doc api.Makes) {
			if doc.Current.Kind != makes.KindRetry || doc.Current.Repo != "web" || doc.Current.ID != id {
				t.Errorf("current = %+v, want the retry of web", doc.Current)
			}
			if rec, ok := readMakeRecord(t, data, id); ok && rec.Running == makes.KindRetry && rec.RetryRepo == "web" {
				sawRunning = true
			}
			if !checkedDismiss {
				checkedDismiss = true
				if status, res, raw := s.dismiss(t, cred, id); status != 200 || res.Result != "refused" || res.Reason != "already-making" {
					t.Errorf("dismiss during the retry = %d %s, want refused", status, raw)
				}
			}
		})
		if !sawRunning || !checkedDismiss {
			t.Errorf("saw the record running the retry %v, tried a dismiss %v; want both", sawRunning, checkedDismiss)
		}
		if end.Last.Result != makes.Finished || end.Last.Kind != makes.KindRetry || len(end.Records) != 0 {
			t.Fatalf("after the retry last = %+v, records %+v; want finished and none", end.Last, end.Records)
		}
		if _, ok := readMakeRecord(t, data, id); ok {
			t.Fatal("the record is still there after web cloned")
		}

		makesRun, retries := makeCalls(t, l), retryCalls(t, l)
		if len(makesRun) != 1 || len(retries) != 1 {
			t.Fatalf("niwa ran makes %+v and retries %+v, want one each", makesRun, retries)
		}
		if want := []string{"workspace", "retry", "--json", fixture.MakeWorkspaceName, "web"}; !slices.Equal(retries[0].Args, want) {
			t.Fatalf("the retry ran %q, want %q", retries[0].Args, want)
		}
		if !sameDir(t, retries[0].Dir, folder) {
			t.Fatalf("the retry ran in %s, want the workspace's folder %s", retries[0].Dir, folder)
		}
		all := retaskCalls(t, l)
		mi := slices.IndexFunc(all, func(c fixture.Call) bool { return len(c.Args) > 1 && c.Args[1] == "make" })
		ri := slices.IndexFunc(all, func(c fixture.Call) bool { return len(c.Args) > 1 && c.Args[1] == "retry" })
		if mi < 0 || ri < mi {
			t.Fatalf("the call log holds the make at %d and the retry at %d, want the make first", mi, ri)
		}
		t.Logf("niwa ran: %q in %s", retries[0].Args, retries[0].Dir)
	})

	t.Run("refused, across a restart", func(t *testing.T) {
		l, err := fixture.Create(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		tmp := resolvedTemp(t)
		folder := filepath.Join(tmp, fixture.MakeWorkspaceName)
		data := filepath.Join(t.TempDir(), "data")
		s, stop := startIn(t, l, l.NiwaDir, data)
		cred := s.exchange(t)
		id := makeNotFinished(t, l, s, cred, folder)
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		// niwa lists the workspace it made.
		niwaFile(t, l, "workspace.stdout.txt", fixture.WorkspaceListOf(map[string]string{
			fixture.WorkspaceName: l.Workspace, fixture.MakeWorkspaceName: folder,
		}))
		niwaStream(t, l, "workspace.retry.exit.txt", []byte("1\n"))

		// repo-path-occupied: kept, and Retry still offered.
		niwaStream(t, l, "workspace.retry.stdout.txt", []byte(fixture.RetryRefusal("repo-path-occupied", "web exists and isn't empty")))
		if status, res, raw := s.postRetry(t, cred, id, `{"repo":"web"}`); status != 200 || res.Result != "started" {
			t.Fatalf("retry = %d %s, want started", status, raw)
		}
		doc := s.waitMakeEnd(t, cred, nil)
		occupied := refusal.RetrySentence("repo-path-occupied")
		if doc.Last.Result != makes.Refused || doc.Last.Reason != "repo-path-occupied" || doc.Last.Sentence != occupied || doc.Last.Detail != "web exists and isn't empty" {
			t.Fatalf("last = %+v, want refused repo-path-occupied", doc.Last)
		}
		if len(doc.Records) != 1 || doc.Records[0].NoRetry != "" || doc.Records[0].Last.Reason != "repo-path-occupied" || doc.Records[0].Last.Sentence != occupied || doc.Records[0].Last.Repo != "web" {
			t.Fatalf("records = %+v, want the record kept, retry still offered", doc.Records)
		}

		// instance-unknown: no retry from here on.
		niwaStream(t, l, "workspace.retry.stdout.txt", []byte(fixture.RetryRefusal("instance-unknown", "no instance acme")))
		if status, res, raw := s.postRetry(t, cred, id, `{"repo":"web"}`); status != 200 || res.Result != "started" {
			t.Fatalf("retry = %d %s, want started", status, raw)
		}
		doc = s.waitMakeEnd(t, cred, nil)
		unknown := refusal.RetrySentence("instance-unknown")
		if doc.Last.Reason != "instance-unknown" || len(doc.Records) != 1 || doc.Records[0].NoRetry != "instance-unknown" || doc.Records[0].NoRetrySentence != unknown {
			t.Fatalf("last = %+v, records = %+v; want no_retry instance-unknown", doc.Last, doc.Records)
		}
		if rec, ok := readMakeRecord(t, data, id); !ok || rec.NoRetry != "instance-unknown" {
			t.Fatalf("record on disk = %+v, want no_retry instance-unknown", rec)
		}
		noRetry := func(s started, cred string) {
			t.Helper()
			before := len(retryCalls(t, l))
			status, res, raw := s.postRetry(t, cred, id, `{"repo":"web"}`)
			if status != 200 || res.Result != "refused" || res.Reason != "instance-unknown" || res.Sentence != unknown {
				t.Fatalf("retry after instance-unknown = %d %s, want refused with its sentence", status, raw)
			}
			if after := len(retryCalls(t, l)); after != before {
				t.Fatalf("niwa ran %d more retries, want none", after-before)
			}
		}
		noRetry(s, cred)
		if n := len(retryCalls(t, l)); n != 2 {
			t.Fatalf("niwa ran %d retries, want 2", n)
		}

		marked := func(s started, cred string) api.WorkspaceRow {
			t.Helper()
			ws := s.workspaces(t, cred)
			for _, row := range ws.Workspaces {
				if row.Name == fixture.MakeWorkspaceName {
					return row
				}
			}
			t.Fatalf("workspaces %+v don't list acme", ws)
			return api.WorkspaceRow{}
		}
		if row := marked(s, cred); !row.NotFinished || !slices.Equal(row.Missing, []string{"web"}) || row.MakeID != id || row.Root != folder {
			t.Fatalf("acme's row = %+v, want not finished, missing web", row)
		}

		// A restart on the same data directory: still no retry.
		stop()
		s, _ = startIn(t, l, l.NiwaDir, data)
		cred = s.exchange(t)
		doc = s.makes(t, cred)
		if len(doc.Records) != 1 || doc.Records[0].ID != id || doc.Records[0].NoRetry != "instance-unknown" {
			t.Fatalf("records after the restart = %+v", doc.Records)
		}
		noRetry(s, cred)

		// Dismissed, the record is gone and the row is like any other.
		if status, res, raw := s.dismiss(t, cred, id); status != 200 || res.Result != "dismissed" {
			t.Fatalf("dismiss = %d %s, want dismissed", status, raw)
		}
		if _, ok := readMakeRecord(t, data, id); ok {
			t.Fatal("the record is still there after the dismiss")
		}
		if doc := s.makes(t, cred); len(doc.Records) != 0 {
			t.Fatalf("records after the dismiss = %+v", doc.Records)
		}
		if row := marked(s, cred); row.NotFinished || row.Missing != nil || row.MakeID != "" {
			t.Fatalf("acme's row after the dismiss = %+v, want unmarked", row)
		}
	})
}

// plantRecord writes a make record into data's makes/ directory as a bunki
// that ended mid-run would have left it, and returns its file's path.
func plantRecord(t *testing.T, data, name string, body []byte) string {
	t.Helper()
	dir := filepath.Join(data, makes.Dir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func recordJSON(t *testing.T, rec makes.Record) []byte {
	t.Helper()
	b, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func keptOf(t *testing.T, doc api.Makes, id string) makes.Kept {
	t.Helper()
	for _, k := range doc.Records {
		if k.ID == id {
			return k
		}
	}
	t.Fatalf("GET /api/makes lists no record %s: %+v", id, doc.Records)
	return makes.Kept{}
}

// TestMakeAfterRestart is the step's check: records bunki left running when
// it ended read, once it starts again, as not finished. A make or retry cut
// off with the repositories listed has its waiting and cloning repositories
// unknown and Retry offered for them; one cut off before niwa listed them
// can't be retried; a record bunki can't read shows by its file name with
// dismiss only. Nothing runs niwa, the recovered records are on disk before
// the page is served, a second core on the same data directory stops before
// it touches them, and a make with makes/ read-only is refused.
func TestMakeAfterRestart(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	data := filepath.Join(t.TempDir(), "data")
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	lines := []string{"https://example.test/api.git", "https://example.test/web.git"}
	const (
		idMake      = "a000000000000001"
		idRetry     = "a000000000000002"
		idNotListed = "a000000000000003"
		idNoLines   = "a000000000000004"
		idGarbage   = "b000000000000001"
		idOversized = "b000000000000002"
		idMismatch  = "b000000000000003"
		idBadFolder = "b000000000000004"
	)
	acme := filepath.Join(tmp, fixture.MakeWorkspaceName)
	plantRecord(t, data, idMake+".json", recordJSON(t, makes.Record{V: 1, ID: idMake, Name: fixture.MakeWorkspaceName, Folder: acme, Lines: lines, Listed: true, Running: makes.KindMake,
		Repos: []makes.Repo{{Name: "api", State: makes.RepoCloned}, {Name: "web", State: makes.RepoCloning}}}))
	plantRecord(t, data, idRetry+".json", recordJSON(t, makes.Record{V: 1, ID: idRetry, Name: "beta", Folder: filepath.Join(tmp, "beta"), Lines: lines, Listed: true, Running: makes.KindRetry, RetryRepo: "web",
		Repos: []makes.Repo{{Name: "api", State: makes.RepoCloned}, {Name: "web", State: makes.RepoWaiting}, {Name: "docs", State: makes.RepoFailed, Reason: "network"}}}))
	plantRecord(t, data, idNotListed+".json", recordJSON(t, makes.Record{V: 1, ID: idNotListed, Name: "gamma", Folder: filepath.Join(tmp, "gamma"), Lines: lines, Running: makes.KindMake}))
	plantRecord(t, data, idNoLines+".json", recordJSON(t, makes.Record{V: 1, ID: idNoLines, Name: "delta", Folder: filepath.Join(tmp, "delta"), Running: makes.KindMake}))
	unreadable := map[string]string{
		idGarbage:   plantRecord(t, data, idGarbage+".json", []byte("\x00 not a record")),
		idOversized: plantRecord(t, data, idOversized+".json", recordJSON(t, makes.Record{V: 1, ID: idOversized, Name: "big", Folder: filepath.Join(tmp, "big"), Running: makes.KindMake, Lines: []string{strings.Repeat("x", 300<<10)}})),
		idMismatch:  plantRecord(t, data, idMismatch+".json", recordJSON(t, makes.Record{V: 1, ID: idGarbage, Name: "other", Folder: filepath.Join(tmp, "other"), Running: makes.KindMake})),
		idBadFolder: plantRecord(t, data, idBadFolder+".json", recordJSON(t, makes.Record{V: 1, ID: idBadFolder, Name: "rel", Folder: "relative/folder", Running: makes.KindMake})),
	}
	unreadBytes := map[string][]byte{}
	for id, path := range unreadable {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		unreadBytes[id] = b
	}

	s, stop := startIn(t, l, l.NiwaDir, data)
	cred := s.exchange(t)
	doc := s.makes(t, cred)

	// Cut off with the repositories listed: waiting and cloning are
	// unknown, nothing runs, and Retry is offered for the unknown ones.
	k := keptOf(t, doc, idMake)
	if k.Running != "" || repoOf(k.Repos, "web").State != makes.RepoUnknown || repoOf(k.Repos, "api").State != makes.RepoCloned || k.NoRetry != "" || k.Last.Sentence != makes.CutOffSentence {
		t.Fatalf("the running make reads %+v, want cut off with web unknown and Retry offered", k)
	}
	k = keptOf(t, doc, idRetry)
	if k.Running != "" || k.RetryRepo != "" || repoOf(k.Repos, "web").State != makes.RepoUnknown || repoOf(k.Repos, "api").State != makes.RepoCloned || repoOf(k.Repos, "docs").State != makes.RepoFailed || k.NoRetry != "" {
		t.Fatalf("the running retry reads %+v, want web unknown and the others as they were", k)
	}
	// Cut off before niwa's repos line: not listed, no Retry.
	notListed := refusal.NoRetrySentence(makes.NoRetryNotListed)
	for _, id := range []string{idNotListed, idNoLines} {
		k = keptOf(t, doc, id)
		if k.Running != "" || k.NoRetry != makes.NoRetryNotListed || k.NoRetrySentence != notListed || len(k.Repos) != 0 {
			t.Fatalf("%s reads %+v, want not-listed with its sentence", id, k)
		}
	}
	if k := keptOf(t, doc, idNotListed); !slices.Equal(k.Lines, lines) {
		t.Fatalf("the not-listed make serves lines %q, want %q", k.Lines, lines)
	}
	if k := keptOf(t, doc, idNoLines); len(k.Lines) != 0 {
		t.Fatalf("the make cut off before any line serves lines %q, want none", k.Lines)
	}
	// Unreadable: by file name, dismiss only.
	for id := range unreadable {
		k = keptOf(t, doc, id)
		if !k.Unreadable || k.File != id+".json" || k.NoRetry != makes.NoRetryUnreadable || k.NoRetrySentence != "bunki couldn't read its record of this workspace." || k.Name != "" || len(k.Repos) != 0 {
			t.Fatalf("%s reads %+v, want unreadable by its file name", id, k)
		}
	}

	// The recovered records were on disk before the page was served.
	for _, id := range []string{idMake, idRetry, idNotListed, idNoLines} {
		rec, ok := readMakeRecord(t, data, id)
		if !ok || rec.Running != "" || rec.RetryRepo != "" || rec.Last.Reason != makes.ReasonCutOff {
			t.Fatalf("record %s on disk = %+v, want recovered", id, rec)
		}
	}
	if rec, _ := readMakeRecord(t, data, idNotListed); rec.NoRetry != makes.NoRetryNotListed {
		t.Fatalf("the not-listed record on disk = %+v", rec)
	}
	for id, path := range unreadable {
		if b, err := os.ReadFile(path); err != nil || string(b) != string(unreadBytes[id]) {
			t.Fatalf("recovery changed the unreadable %s: %v", id, err)
		}
	}

	// The box marks the cut-off make not finished, missing web.
	ws := s.workspaces(t, cred)
	row := slices.IndexFunc(ws.Workspaces, func(w api.WorkspaceRow) bool { return w.MakeID == idMake })
	if row < 0 || !ws.Workspaces[row].NotFinished || !slices.Equal(ws.Workspaces[row].Missing, []string{"web"}) || ws.Workspaces[row].Root != acme {
		t.Fatalf("workspaces = %+v, want acme not finished, missing web", ws.Workspaces)
	}
	for _, w := range ws.Workspaces {
		if _, ok := unreadable[w.MakeID]; ok {
			t.Fatalf("an unreadable record names a workspace: %+v", w)
		}
	}

	// Retries of the not-listed and unreadable records are refused and run
	// no niwa.
	for _, id := range []string{idNotListed, idNoLines, idGarbage, idOversized, idMismatch, idBadFolder} {
		status, res, raw := s.postRetry(t, cred, id, `{"repo":"web"}`)
		if status != 200 || res.Result != "refused" || res.Sentence == "" {
			t.Errorf("retry of %s = %d %s, want refused", id, status, raw)
		}
	}
	if calls := retryCalls(t, l); len(calls) != 0 {
		t.Fatalf("niwa ran retries %+v, want none", calls)
	}

	// Dismiss removes an unreadable file.
	if status, res, raw := s.dismiss(t, cred, idGarbage); status != 200 || res.Result != "dismissed" {
		t.Fatalf("dismiss of the garbage record = %d %s", status, raw)
	}
	if _, err := os.Stat(unreadable[idGarbage]); !os.IsNotExist(err) {
		t.Fatalf("the dismissed file is still there: %v", err)
	}

	// A second core on the same data directory stops at the lock before it
	// serves or recovers anything.
	snapshot := func() map[string]string {
		got := map[string]string{}
		entries, err := os.ReadDir(filepath.Join(data, makes.Dir))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			b, err := os.ReadFile(filepath.Join(data, makes.Dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			got[e.Name()] = string(b)
		}
		return got
	}
	// A record the live core holds still running stands in for a make in
	// progress: the second core must not recover it.
	plantRecord(t, data, "c000000000000001.json", recordJSON(t, makes.Record{V: 1, ID: "c000000000000001", Name: "live", Folder: filepath.Join(tmp, "live"), Running: makes.KindMake}))
	before := snapshot()
	var out2, err2 syncBuffer
	done := make(chan int, 1)
	go func() { done <- run(t.Context(), []string{"--port", "0", "--data-dir", data}, nil, &out2, &err2) }()
	select {
	case code := <-done:
		if code == 0 || !strings.Contains(err2.String(), appdata.ErrLocked.Error()) || out2.String() != "" {
			t.Fatalf("a second core exited %d, printed %q and said %q; want it stopped at the lock", code, out2.String(), err2.String())
		}
	case <-time.After(30 * time.Second):
		t.Fatal("a second core on the same data directory didn't stop")
	}
	if after := snapshot(); !maps.Equal(before, after) {
		t.Fatalf("the second core changed the records:\n%v\n%v", before, after)
	}
	if err := os.Remove(filepath.Join(data, makes.Dir, "c000000000000001.json")); err != nil {
		t.Fatal(err)
	}

	// A restart: the not-listed record still offers no Retry.
	stop()
	s, _ = startIn(t, l, l.NiwaDir, data)
	cred = s.exchange(t)
	doc = s.makes(t, cred)
	if k := keptOf(t, doc, idNotListed); k.NoRetry != makes.NoRetryNotListed || k.Running != "" {
		t.Fatalf("the not-listed record after a second restart = %+v", k)
	}
	if status, res, raw := s.postRetry(t, cred, idNotListed, `{"repo":"web"}`); status != 200 || res.Result != "refused" || res.Reason != makes.NoRetryNotListed || res.Sentence != notListed {
		t.Fatalf("retry of the not-listed record after a restart = %d %s", status, raw)
	}

	// With makes/ read-only, a make is refused before niwa runs.
	if err := os.Chmod(filepath.Join(data, makes.Dir), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(data, makes.Dir), 0o700) })
	body, err := json.Marshal(map[string]any{"name": "fresh", "folder": filepath.Join(tmp, "fresh"), "repos": lines})
	if err != nil {
		t.Fatal(err)
	}
	status, res, raw := s.postMake(t, map[string]string{guard.CredentialHeader: cred, "Origin": s.origin}, string(body))
	if err := os.Chmod(filepath.Join(data, makes.Dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if status != 200 || res.Result != "refused" || res.Reason != "record-unwritable" || res.Sentence != makes.RecordSentence {
		t.Fatalf("make with makes/ read-only = %d %s, want refused record-unwritable", status, raw)
	}
	if calls := makeCalls(t, l); len(calls) != 0 || len(retryCalls(t, l)) != 0 {
		t.Fatalf("niwa ran makes %+v, want none", calls)
	}
}

// callCount is how many niwa runs the fake niwa has logged, reads included.
func callCount(t *testing.T, l fixture.Layout) int {
	t.Helper()
	return len(niwaCalls(t, l))
}

// waitStartReads waits until niwa has begun the last of the reads bunki-core
// makes by itself as it starts: the list of workspaces, a listing and, once that
// has named the fixture's one workspace, its lineage. After them bunki-core runs niwa only when asked or on
// a sign that something changed, so a test can count runs from here.
func waitStartReads(t *testing.T, l fixture.Layout) {
	t.Helper()
	waitFor(t, "the reads at start", time.Now(), 20*time.Second, func() bool {
		// A log that isn't there yet reads as no calls, so the wait goes on.
		var listed, lineage bool
		for _, c := range niwaCalls(t, l) {
			listed = listed || len(c.Args) > 1 && c.Args[0] == "workspace" && c.Args[1] == "list"
			lineage = lineage || len(c.Args) > 0 && c.Args[0] == "lineage"
		}
		return listed && lineage
	})
}

// TestMakeForm posts each case the form refuses and checks that the core
// answers the field and its sentence, makes no directory, and runs no niwa
// at all.
func TestMakeForm(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	plain := filepath.Join(tmp, "plain")
	if err := os.WriteFile(plain, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(tmp, fixture.MakeWorkspaceName)
	s, _ := startIn(t, l, l.NiwaDir, filepath.Join(t.TempDir(), "data"))
	cred := s.exchange(t)
	acting := map[string]string{guard.CredentialHeader: cred, "Origin": s.origin}
	repos := []string{"https://example.test/api.git"}
	many := slices.Repeat([]string{"https://example.test/r.git"}, 21)
	waitStartReads(t, l)
	before := callCount(t, l)

	for _, c := range []struct {
		what, name, folder string
		repos              []string
		field              string
		line               int
		sentence           string
	}{
		{"empty name", "", folder, repos, api.FieldName, -1, refusal.FieldNameEmpty},
		{"name breaking the rule", "my workspace", folder, repos, api.FieldName, -1, refusal.FieldNameRule},
		{"name .git", ".git", folder, repos, api.FieldName, -1, refusal.FieldNameRule},
		{"name .niwa", ".niwa", folder, repos, api.FieldName, -1, refusal.FieldNameRule},
		{"no repositories", "acme", folder, []string{}, api.FieldRepos, -1, refusal.FieldRepoCount},
		{"21 repositories", "acme", folder, many, api.FieldRepos, -1, refusal.FieldRepoCount},
		{"an empty line", "acme", folder, []string{repos[0], ""}, api.FieldRepos, 1, refusal.FieldRepoLine},
		{"a line starting with -", "acme", folder, []string{"-c", repos[0]}, api.FieldRepos, 0, refusal.FieldRepoLine},
		{"a line with a control character", "acme", folder, []string{"https://example.test/a\tb.git"}, api.FieldRepos, 0, refusal.FieldRepoLine},
		{"a relative folder", "acme", "acme", repos, api.FieldFolder, -1, refusal.FieldFolderAbs},
		{"a missing parent", "acme", filepath.Join(tmp, "missing", "acme"), repos, api.FieldFolder, -1, refusal.FieldFolderNoParent},
		{"a parent that's a file", "acme", filepath.Join(plain, "acme"), repos, api.FieldFolder, -1, refusal.FieldFolderNoParent},
	} {
		body, _ := json.Marshal(map[string]any{"name": c.name, "folder": c.folder, "repos": c.repos})
		status, data := do(t, "POST", s.base+"api/makes", string(body), acting)
		var got api.FieldRefusal
		if err := json.Unmarshal(data, &got); status != 400 || err != nil || got.Field != c.field || got.Sentence != c.sentence {
			t.Errorf("%s = %d %s, want 400 on %s with %q", c.what, status, data, c.field, c.sentence)
			continue
		}
		if c.line >= 0 && (got.Line == nil || *got.Line != c.line) || c.line < 0 && got.Line != nil {
			t.Errorf("%s = %s, want line %d", c.what, data, c.line)
		}
	}
	if n := callCount(t, l); n != before {
		t.Fatalf("niwa ran %d times for refused forms, want none", n-before)
	}
	if _, err := os.Stat(filepath.Join(tmp, "missing")); !os.IsNotExist(err) {
		t.Fatalf("bunki made the missing parent: %v", err)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatalf("bunki made the folder: %v", err)
	}
}

// TestDefaultParent serves fixture session listings and checks the folder a new
// workspace's folder goes in by default. The workspace list, which names
// another folder, has no say in it.
func TestDefaultParent(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	base := resolvedTemp(t)
	at := func(path string) string { return filepath.Join(base, path) }
	for _, dir := range []string{"src", "work", "zz", "aa"} {
		if err := os.Mkdir(at(dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	s, _ := startIn(t, l, l.NiwaDir, filepath.Join(t.TempDir(), "data"))
	cred := s.exchange(t)
	row := func(root, state string) map[string]any {
		return map[string]any{"root": at(root), "names": []string{filepath.Base(root)}, "state": state}
	}
	list := func(rows ...map[string]any) string {
		b, _ := json.Marshal(map[string]any{"schema": "niwa.session.list/v1", "workspaces": rows, "sessions": []any{}})
		return string(b)
	}
	for _, c := range []struct {
		what, listing, exit, want string
	}{
		{"a majority parent", list(row("src/a", "ok"), row("work/b", "ok"), row("work/c", "ok")), "0", at("work")},
		{"a tie", list(row("zz/a", "ok"), row("aa/b", "ok")), "0", at("aa")},
		{"only rows not ok", list(row("work/a", "root-missing"), row("work/b", "not-a-workspace")), "0", l.Home},
		{"not-ok rows don't count", list(row("src/a", "ok"), row("work/b", "root-missing"), row("work/c", "root-missing")), "0", at("src")},
		{"a parent that's gone", list(row("src/a", "ok"), row("gone/b", "ok"), row("gone/c", "ok")), "0", at("src")},
		{"a failing listing, after one that worked", "", "1", at("src")},
		{"an unreadable listing, after one that worked", "not json", "0", at("src")},
	} {
		niwaFile(t, l, "sessions.stdout.txt", c.listing)
		niwaFile(t, l, "sessions.exit.txt", c.exit)
		// The first may join a listing begun before the files were written; the
		// second can't.
		s.list(t, cred)
		s.list(t, cred)
		if got := s.makes(t, cred).DefaultParent; got != c.want {
			t.Errorf("%s: default_parent = %q, want %q", c.what, got, c.want)
		}
	}
}

// TestMakeRefusals replays a niwa refusal of the make for every reason word
// niwa v0.49.0 lists, and one it doesn't, and checks the sentence chosen by
// the word and niwa's detail, kept as text.
func TestMakeRefusals(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(t.TempDir(), fixture.MakeWorkspaceName)
	s, _ := startIn(t, l, l.NiwaDir, filepath.Join(t.TempDir(), "data"))
	cred := s.exchange(t)
	acting := map[string]string{guard.CredentialHeader: cred, "Origin": s.origin}
	body, _ := json.Marshal(map[string]any{"name": fixture.MakeWorkspaceName, "folder": folder, "repos": []string{"https://example.test/api.git"}})
	niwaStream(t, l, "workspace.make.exit.txt", []byte("1\n"))

	words := map[string]string{
		"repos-empty":            "List at least one repository.",
		"name-invalid":           "niwa can't use this workspace name.",
		"repo-name-invalid":      "niwa can't use a repository name you gave.",
		"derived-name-invalid":   "niwa can't make a name from one of these addresses. Give it one with `name=`.",
		"group-name-invalid":     "niwa can't use a group name you gave.",
		"repo-name-duplicate":    "Two repositories have the same name.",
		"derived-name-duplicate": "Two repositories end up with the same name. Give one a name with `name=`.",
		"url-empty":              "A repository line has no address.",
		"url-credentials":        "A repository address carries a password or token. Remove it and sign in to the host instead.",
		"url-invalid":            "niwa won't use one of these addresses.",
		"folder-invalid":         "niwa can't use this folder.",
		"folder-not-empty":       "This folder isn't empty. Choose an empty or new folder.",
		"folder-in-workspace":    "This folder is inside another workspace.",
		"folder-in-instance":     "This folder is inside a workspace's instance.",
		"name-registered":        "A workspace with this name already exists elsewhere. Choose another name.",
		"usage":                  "niwa didn't accept the make command bunki sent. This is a bug in bunki.",
		"failed":                 "niwa stopped partway and took back what it had made.",
		"something-new":          "niwa refused this request (reason: `something-new`).",
	}
	for _, word := range slices.Sorted(maps.Keys(words)) {
		detail := "<b>" + word + "</b> & more"
		niwaStream(t, l, "workspace.make.stdout.txt", []byte(fixture.MakeRefusal(word, detail)))
		if status, res, raw := s.postMake(t, acting, string(body)); status != 200 || res.Result != "started" {
			t.Fatalf("make refused as %s = %d %s, want started", word, status, raw)
		}
		doc := s.waitMakeEnd(t, cred, nil)
		if doc.Last.Result != makes.Refused || doc.Last.Reason != word || doc.Last.Sentence != words[word] || doc.Last.Detail != detail {
			t.Errorf("%s: last = %+v, want refused with %q and the detail as niwa gave it", word, doc.Last, words[word])
		}
		if len(doc.Records) != 0 {
			t.Errorf("%s: records = %+v, want none", word, doc.Records)
		}
	}
}
