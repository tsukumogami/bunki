package steps

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// fakeLister answers every listing with res and err, and records the
// folders it was asked for.
type fakeLister struct {
	res   kotorun.Result
	err   error
	asked []string
}

func (f *fakeLister) List(_ context.Context, dir kotorun.Dir) (kotorun.Result, error) {
	f.asked = append(f.asked, dir.Arg())
	return f.res, f.err
}

const oneRunning = `{"sessions":[{"id":"scope-x","state":"hop_prd","status":"running","kind":"workflow","parent_workflow":null,"finished_at":"2026-12-13T14:27:37.960Z"}],"excluded_remote_only":0}`

func folder(t *testing.T) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReadShowsTheRunningRootWorkflow(t *testing.T) {
	dir := folder(t)
	koto := &fakeLister{res: kotorun.Result{Stdout: []byte(oneRunning)}}
	doc := Read(context.Background(), koto, "t1", dir)
	want := pagedata.Steps{Schema: "bunki.steps/v1", TaskID: "t1", Status: "running",
		Runs: []pagedata.StepRun{{ID: "scope-x", State: "hop_prd", LastActivity: "2026-12-13T14:27:37.960Z"}}}
	if doc.Schema != want.Schema || doc.TaskID != want.TaskID || doc.Status != want.Status || !slices.Equal(doc.Runs, want.Runs) {
		t.Fatalf("Read = %+v, want %+v", doc, want)
	}
	if !slices.Equal(koto.asked, []string{dir}) {
		t.Fatalf("koto was asked for %q, want only %q", koto.asked, dir)
	}
}

func TestReadWithoutAFolderRunsNoKoto(t *testing.T) {
	for _, c := range []struct {
		name, path, status string
	}{
		{"no path", "", "none"},
		{"no such folder", "/no/such/folder/for/bunki", "none"},
		{"a path that isn't clean", "/a/../b", "unreadable"},
		{"a relative path", "inst-1", "unreadable"},
	} {
		koto := &fakeLister{res: kotorun.Result{Stdout: []byte(oneRunning)}}
		doc := Read(context.Background(), koto, "t1", c.path)
		if doc.Status != c.status || doc.Runs != nil || len(koto.asked) != 0 {
			t.Errorf("%s: Read = %+v with koto asked %q, want %s and no koto run", c.name, doc, koto.asked, c.status)
		}
	}
}

func TestReadTurnsEveryFailureIntoUnreadable(t *testing.T) {
	dir := folder(t)
	for name, koto := range map[string]*fakeLister{
		"not found":        {err: kotorun.ErrNotFound},
		"timed out":        {err: errors.New("koto didn't finish")},
		"exit 2":           {res: kotorun.Result{Stdout: []byte(oneRunning), ExitCode: 2}},
		"not json":         {res: kotorun.Result{Stdout: []byte("not json")}},
		"no sessions":      {res: kotorun.Result{Stdout: []byte(`{"excluded_remote_only":0}`)}},
		"a kept row no id": {res: kotorun.Result{Stdout: []byte(`{"sessions":[{"state":"s","status":"running","parent_workflow":null,"finished_at":"2026-12-13T14:27:37.960Z"}]}`)}},
		"a root row unreadable": {res: kotorun.Result{Stdout: []byte(`{"sessions":[{"id":"a","state":"s","status":"running","parent_workflow":null,"finished_at":"2026-12-13T14:27:37.960Z"},` +
			`{"id":"b","status":"unreadable","parent_workflow":null}]}`)}},
		"a bidi state": {res: kotorun.Result{Stdout: []byte(`{"sessions":[{"id":"a","state":"s` + "\u202e" + `","status":"running","parent_workflow":null,"finished_at":"2026-12-13T14:27:37.960Z"}]}`)}},
	} {
		doc := Read(context.Background(), koto, "t1", dir)
		if doc.Status != "unreadable" || doc.Runs != nil {
			t.Errorf("%s: Read = %+v, want unreadable with no runs", name, doc)
		}
	}
}

func TestRunsFiltersAndOrders(t *testing.T) {
	answer := `{"sessions":[
		{"id":"anchor-1","kind":"anchor","status":"running","parent_workflow":null},
		{"id":"child","state":"x","status":"running","parent_workflow":"scope-x","finished_at":"2026-12-13T15:00:00.000Z"},
		{"id":"done","state":"x","status":"terminal","parent_workflow":null,"finished_at":"2026-12-13T15:00:00.000Z"},
		{"id":"store","state":"open","status":"running","parent_workflow":null,"finished_at":"2026-12-13T15:00:00.000Z"},
		{"id":"child-bad","status":"unreadable","parent_workflow":"p"},
		{"id":"b-run","state":"s2","status":"running","parent_workflow":null,"finished_at":"2026-12-13T14:00:00.000Z"},
		{"id":"a-run","state":"s1","status":"running","parent_workflow":null,"finished_at":"2026-12-13T14:00:00.000Z"},
		{"id":"later","state":"s3","status":"running","parent_workflow":null,"finished_at":"2026-12-13T14:30:00.000Z"}
	]}`
	runs, ok := Runs([]byte(answer))
	if !ok {
		t.Fatal("the answer was unreadable")
	}
	var ids []string
	for _, r := range runs {
		ids = append(ids, r.ID)
	}
	if want := []string{"later", "a-run", "b-run"}; !slices.Equal(ids, want) {
		t.Fatalf("kept %q, want %q", ids, want)
	}
}

// Folder answers on its own, and says koto mustn't run, for every path Read
// answers without koto; for an existing clean folder it hands back that
// folder for List.
func TestFolderDecidesWithoutKoto(t *testing.T) {
	for _, c := range []struct {
		name, path, status string
	}{
		{"no path", "", "none"},
		{"no such folder", "/no/such/folder/for/bunki", "none"},
		{"a path that isn't clean", "/a/../b", "unreadable"},
		{"a relative path", "inst-1", "unreadable"},
	} {
		_, a, run := Folder(c.path)
		if run || a.Status != c.status || a.Runs != nil {
			t.Errorf("%s: Folder = %+v (run koto: %v), want %s without koto", c.name, a, run, c.status)
		}
	}
	dir := folder(t)
	got, _, run := Folder(dir)
	if !run || got.Arg() != dir {
		t.Fatalf("Folder(%s) = %q (run koto: %v), want the folder and a koto run", dir, got.Arg(), run)
	}
}

// One List answer gives each task its own document.
func TestAnswerDocCarriesEachTaskID(t *testing.T) {
	koto := &fakeLister{res: kotorun.Result{Stdout: []byte(oneRunning)}}
	dir, _, _ := Folder(folder(t))
	a := List(context.Background(), koto, dir)
	for _, id := range []string{"t1", "t2"} {
		doc := a.Doc(id)
		if doc.TaskID != id || doc.Schema != pagedata.StepsSchema || doc.Status != pagedata.StepsRunning || len(doc.Runs) != 1 {
			t.Fatalf("Doc(%s) = %+v", id, doc)
		}
	}
	if len(koto.asked) != 1 {
		t.Fatalf("koto was asked %d times, want once", len(koto.asked))
	}
}
