package steps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// fakeLister answers the steps listing with steps and stepsErr and the
// plain one with res and err, and records the folders it was asked for and
// which listing each time ("steps" or "plain").
type fakeLister struct {
	steps    kotorun.Result
	stepsErr error
	res      kotorun.Result
	err      error
	asked    []string
	shapes   []string
}

func (f *fakeLister) List(_ context.Context, dir kotorun.Dir) (kotorun.Result, error) {
	f.asked = append(f.asked, dir.Arg())
	f.shapes = append(f.shapes, "plain")
	return f.res, f.err
}

func (f *fakeLister) ListSteps(_ context.Context, dir kotorun.Dir) (kotorun.Result, error) {
	f.asked = append(f.asked, dir.Arg())
	f.shapes = append(f.shapes, "steps")
	return f.steps, f.stepsErr
}

// refused is a koto without --steps answering it.
var refused = kotorun.Result{ExitCode: 2}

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
	koto := &fakeLister{steps: kotorun.Result{Stdout: []byte(oneRunning)}}
	doc := Read(context.Background(), koto, "t1", dir)
	want := pagedata.Steps{Schema: "bunki.steps/v1", TaskID: "t1", Status: "running",
		Runs: []pagedata.StepRun{{ID: "scope-x", State: "hop_prd", LastActivity: "2026-12-13T14:27:37.960Z"}}}
	if !reflect.DeepEqual(doc, want) {
		t.Fatalf("Read = %+v, want %+v", doc, want)
	}
	if !slices.Equal(koto.asked, []string{dir}) || !slices.Equal(koto.shapes, []string{"steps"}) {
		t.Fatalf("koto was asked for %q in shapes %q, want only %q with --steps", koto.asked, koto.shapes, dir)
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
		koto := &fakeLister{steps: kotorun.Result{Stdout: []byte(oneRunning)}, res: kotorun.Result{Stdout: []byte(oneRunning)}}
		doc := Read(context.Background(), koto, "t1", c.path)
		if doc.Status != c.status || doc.Runs != nil || len(koto.asked) != 0 {
			t.Errorf("%s: Read = %+v with koto asked %q, want %s and no koto run", c.name, doc, koto.asked, c.status)
		}
	}
}

func TestReadTurnsEveryFailureIntoUnreadable(t *testing.T) {
	dir := folder(t)
	answers := map[string]struct {
		res kotorun.Result
		err error
	}{
		"not found":        {err: kotorun.ErrNotFound},
		"timed out":        {err: errors.New("koto didn't finish")},
		"exit 3":           {res: kotorun.Result{Stdout: []byte(oneRunning), ExitCode: 3}},
		"not json":         {res: kotorun.Result{Stdout: []byte("not json")}},
		"no sessions":      {res: kotorun.Result{Stdout: []byte(`{"excluded_remote_only":0}`)}},
		"a kept row no id": {res: kotorun.Result{Stdout: []byte(`{"sessions":[{"state":"s","status":"running","parent_workflow":null,"finished_at":"2026-12-13T14:27:37.960Z"}]}`)}},
		"a root row unreadable": {res: kotorun.Result{Stdout: []byte(`{"sessions":[{"id":"a","state":"s","status":"running","parent_workflow":null,"finished_at":"2026-12-13T14:27:37.960Z"},` +
			`{"id":"b","status":"unreadable","parent_workflow":null}]}`)}},
		"a bidi state": {res: kotorun.Result{Stdout: []byte(`{"sessions":[{"id":"a","state":"s` + "\u202e" + `","status":"running","parent_workflow":null,"finished_at":"2026-12-13T14:27:37.960Z"}]}`)}},
	}
	for name, a := range answers {
		// The steps listing failing this way is the whole read's failure,
		// with no second run.
		koto := &fakeLister{steps: a.res, stepsErr: a.err, res: kotorun.Result{Stdout: []byte(oneRunning)}}
		doc := Read(context.Background(), koto, "t1", dir)
		if doc.Status != "unreadable" || doc.Runs != nil || !slices.Equal(koto.shapes, []string{"steps"}) {
			t.Errorf("steps listing %s: Read = %+v after %q, want unreadable with no runs after the steps listing alone", name, doc, koto.shapes)
		}
		// So is the plain listing failing this way after a refusal.
		koto = &fakeLister{steps: refused, res: a.res, err: a.err}
		doc = Read(context.Background(), koto, "t1", dir)
		if doc.Status != "unreadable" || doc.Runs != nil || !slices.Equal(koto.shapes, []string{"steps", "plain"}) {
			t.Errorf("plain listing %s: Read = %+v after %q, want unreadable with no runs after both listings", name, doc, koto.shapes)
		}
	}
}

// A koto that refuses --steps, or a steps answer over the cap, is read
// again without --steps, and every run shows with no history.
func TestReadFallsBackToThePlainListing(t *testing.T) {
	dir := folder(t)
	for name, koto := range map[string]*fakeLister{
		"refused":   {steps: refused, res: kotorun.Result{Stdout: []byte(oneRunning)}},
		"too large": {stepsErr: kotorun.ErrAnswerTooLarge, res: kotorun.Result{Stdout: []byte(oneRunning)}},
	} {
		doc := Read(context.Background(), koto, "t1", dir)
		want := []pagedata.StepRun{{ID: "scope-x", State: "hop_prd", LastActivity: "2026-12-13T14:27:37.960Z"}}
		if doc.Status != "running" || !reflect.DeepEqual(doc.Runs, want) {
			t.Errorf("%s: Read = %+v, want the plain listing's run with no history", name, doc)
		}
		if !slices.Equal(koto.shapes, []string{"steps", "plain"}) || !slices.Equal(koto.asked, []string{dir, dir}) {
			t.Errorf("%s: koto was asked %q for %q, want the steps listing then the plain one, both for %s", name, koto.shapes, koto.asked, dir)
		}
	}
	// The plain listing's own steps, were there any, aren't read.
	withSteps := withHistory("hop_prd", `{"complete":true,"reason":null,"entries":[{"state":"hop_prd","entered_at":"2026-12-13T14:00:00.000Z"}]}`)
	koto := &fakeLister{steps: refused, res: kotorun.Result{Stdout: []byte(withSteps)}}
	if doc := Read(context.Background(), koto, "t1", dir); doc.Status != "running" || len(doc.Runs) != 1 || doc.Runs[0].History != nil {
		t.Fatalf("after a refusal Read = %+v, want one run with no history", doc)
	}
}

// withHistory is a listing of one running root workflow on state whose
// steps are the JSON steps, or none when steps is empty.
func withHistory(state, steps string) string {
	field := ""
	if steps != "" {
		field = `,"steps":` + steps
	}
	return fmt.Sprintf(`{"sessions":[{"id":"scope-x","state":%q,"status":"running","kind":"workflow","parent_workflow":null,"finished_at":"2026-12-13T14:27:37.960Z"%s}],"excluded_remote_only":0}`, state, field)
}

// entries is a complete steps object holding the given state and time
// pairs.
func entries(pairs ...string) string {
	var es []string
	for i := 0; i+1 < len(pairs); i += 2 {
		es = append(es, fmt.Sprintf(`{"state":%q,"entered_at":%q}`, pairs[i], pairs[i+1]))
	}
	return `{"complete":true,"reason":null,"entries":[` + strings.Join(es, ",") + `]}`
}

func TestRunsReadsTheWholeHistory(t *testing.T) {
	steps := entries(
		"entry", "2026-12-16T22:46:48.956Z",
		"context_injection", "2026-12-16T22:46:58.968Z",
		"analysis", "2026-12-16T22:51:18.253Z",
		"context_injection", "2026-12-16T22:52:00Z",
		"analysis", "2026-12-16T23:51:18.253+01:00",
	)
	runs, ok := Runs([]byte(withHistory("analysis", steps)), true)
	want := []pagedata.StepEntry{
		{State: "entry", EnteredAt: "2026-12-16T22:46:48.956Z"},
		{State: "context_injection", EnteredAt: "2026-12-16T22:46:58.968Z"},
		{State: "analysis", EnteredAt: "2026-12-16T22:51:18.253Z"},
		{State: "context_injection", EnteredAt: "2026-12-16T22:52:00Z"},
		{State: "analysis", EnteredAt: "2026-12-16T23:51:18.253+01:00"},
	}
	if !ok || len(runs) != 1 || !reflect.DeepEqual(runs[0].History, want) {
		t.Fatalf("Runs = %+v, %v; want one run with history %+v", runs, ok, want)
	}
	if runs[0].State != "analysis" || runs[0].LastActivity != "2026-12-13T14:27:37.960Z" {
		t.Fatalf("the run's line changed: %+v", runs[0])
	}
	// Without history, the same answer gives the line alone.
	runs, ok = Runs([]byte(withHistory("analysis", steps)), false)
	if !ok || len(runs) != 1 || runs[0].History != nil {
		t.Fatalf("Runs without history = %+v, %v; want one run with no history", runs, ok)
	}
}

func TestRunsReadsAFirstStateHistory(t *testing.T) {
	runs, ok := Runs([]byte(withHistory("entry", entries("entry", "2026-12-16T22:46:48.956Z"))), true)
	want := []pagedata.StepEntry{{State: "entry", EnteredAt: "2026-12-16T22:46:48.956Z"}}
	if !ok || len(runs) != 1 || !reflect.DeepEqual(runs[0].History, want) {
		t.Fatalf("Runs = %+v, %v; want one run with history %+v", runs, ok, want)
	}
}

// Each history bunki can't vouch for is left out, and the run still shows.
func TestRunsLeavesOutAHistoryThatDoesntHoldTogether(t *testing.T) {
	var many []string
	for i := 0; i < maxHistory+1; i++ {
		many = append(many, "s", "2026-12-16T22:46:48.956Z")
	}
	var atCap []string
	for i := 0; i < maxHistory; i++ {
		atCap = append(atCap, "s", "2026-12-16T22:46:48.956Z")
	}
	if runs, ok := Runs([]byte(withHistory("s", entries(atCap...))), true); !ok || len(runs) != 1 || len(runs[0].History) != maxHistory {
		t.Fatalf("a history of exactly %d entries was left out: %v", maxHistory, ok)
	}
	longest := "2026-12-16T22:46:48.9560000000000000000Z"
	if runs, ok := Runs([]byte(withHistory("s", entries("s", longest))), true); len(longest) != maxTime || !ok || len(runs) != 1 || len(runs[0].History) != 1 {
		t.Fatalf("a time of exactly %d bytes was left out: %v", maxTime, ok)
	}
	for name, c := range map[string]struct{ state, steps string }{
		"no steps":                       {"s", ""},
		"null steps":                     {"s", "null"},
		"truncated tail":                 {"s", `{"complete":false,"reason":"truncated_tail","entries":[{"state":"s","entered_at":"2026-12-16T22:46:48.956Z"}]}`},
		"no complete":                    {"s", `{"reason":null,"entries":[{"state":"s","entered_at":"2026-12-16T22:46:48.956Z"}]}`},
		"complete a string":              {"s", `{"complete":"true","reason":null,"entries":[{"state":"s","entered_at":"2026-12-16T22:46:48.956Z"}]}`},
		"steps a list":                   {"s", `[]`},
		"empty entries":                  {"s", `{"complete":true,"reason":null,"entries":[]}`},
		"no entries":                     {"s", `{"complete":true,"reason":null}`},
		"entries null":                   {"s", `{"complete":true,"reason":null,"entries":null}`},
		"an entry not an object":         {"s", `{"complete":true,"reason":null,"entries":["s"]}`},
		"over the cap":                   {"s", entries(many...)},
		"last entry not the row's state": {"analysis", entries("entry", "2026-12-16T22:46:48.956Z", "context_injection", "2026-12-16T22:46:58.968Z")},
		"the row's state only earlier":   {"entry", entries("entry", "2026-12-16T22:46:48.956Z", "context_injection", "2026-12-16T22:46:58.968Z")},
		"no time":                        {"s", `{"complete":true,"reason":null,"entries":[{"state":"s"}]}`},
		"no state":                       {"s", `{"complete":true,"reason":null,"entries":[{"entered_at":"2026-12-16T22:46:48.956Z"}]}`},
		"a time not a string":            {"s", `{"complete":true,"reason":null,"entries":[{"state":"s","entered_at":1765925208}]}`},
		"a bad time":                     {"s", entries("s", "yesterday")},
		"a date alone":                   {"s", entries("s", "2026-12-16")},
		"an overlong time":               {"s", entries("s", "2026-12-16T22:46:48.95600000000000000000Z")},
		"an empty state":                 {"s", entries("", "2026-12-16T22:46:48.956Z", "s", "2026-12-16T22:46:48.956Z")},
		"a bidi state":                   {"s", entries("a\u202e", "2026-12-16T22:46:48.956Z", "s", "2026-12-16T22:46:48.956Z")},
		"a control state":                {"s", entries("a\nb", "2026-12-16T22:46:48.956Z", "s", "2026-12-16T22:46:48.956Z")},
		"an overlong state":              {"s", entries(strings.Repeat("x", maxName+1), "2026-12-16T22:46:48.956Z", "s", "2026-12-16T22:46:48.956Z")},
	} {
		runs, ok := Runs([]byte(withHistory(c.state, c.steps)), true)
		if !ok || len(runs) != 1 || runs[0].ID != "scope-x" || runs[0].State != c.state {
			t.Errorf("%s: Runs = %+v, %v; want the run itself kept", name, runs, ok)
			continue
		}
		if runs[0].History != nil {
			t.Errorf("%s: the history %+v was kept", name, runs[0].History)
		}
	}
}

// A history checked out on one run doesn't depend on another's.
func TestRunsKeepsEachRunsHistoryApart(t *testing.T) {
	answer := `{"sessions":[
		{"id":"good","state":"b","status":"running","parent_workflow":null,"finished_at":"2026-12-13T15:00:00.000Z",
		 "steps":{"complete":true,"reason":null,"entries":[{"state":"a","entered_at":"2026-12-13T14:00:00.000Z"},{"state":"b","entered_at":"2026-12-13T14:30:00.000Z"}]}},
		{"id":"cut","state":"b","status":"running","parent_workflow":null,"finished_at":"2026-12-13T14:00:00.000Z",
		 "steps":{"complete":false,"reason":"truncated_tail","entries":[{"state":"a","entered_at":"2026-12-13T13:00:00.000Z"}]}},
		{"id":"anchor-1","kind":"anchor","status":"running","parent_workflow":null}
	]}`
	runs, ok := Runs([]byte(answer), true)
	if !ok || len(runs) != 2 {
		t.Fatalf("Runs = %+v, %v; want two runs", runs, ok)
	}
	if len(runs[0].History) != 2 || runs[1].History != nil {
		t.Fatalf("histories %+v and %+v, want two entries for good and none for cut", runs[0].History, runs[1].History)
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
	runs, ok := Runs([]byte(answer), false)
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
	koto := &fakeLister{steps: kotorun.Result{Stdout: []byte(oneRunning)}}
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

// A kept row's id or state holding any character Show would escape makes
// the read unreadable, since names are shown as they are; one planted
// character per class.
func TestNamesMustBePlain(t *testing.T) {
	dir := folder(t)
	for class, r := range map[string]string{
		"a control":                     "\u0007",
		"a bidirectional override":      "\u202e",
		"a zero-width space":            "\u200b",
		"a line separator":              "\u2028",
		"the replacement character":     "\ufffd",
		"a variation selector":          "\ufe0f",
		"a Hangul choseong filler":      "\u115f",
		"a Hangul jungseong filler":     "\u1160",
		"the Hangul filler":             "\u3164",
		"the halfwidth Hangul filler":   "\uffa0",
		"the combining grapheme joiner": "\u034f",
		"the braille blank":             "\u2800",
	} {
		for _, field := range []string{"id", "state"} {
			row := map[string]any{"id": "a", "state": "s", "status": "running", "parent_workflow": nil, "finished_at": "2026-12-13T14:27:37.960Z"}
			row[field] = row[field].(string) + r
			out, err := json.Marshal(map[string]any{"sessions": []any{row}})
			if err != nil {
				t.Fatal(err)
			}
			koto := &fakeLister{steps: kotorun.Result{Stdout: out}}
			if doc := Read(context.Background(), koto, "t1", dir); doc.Status != "unreadable" || doc.Runs != nil {
				t.Errorf("%s with %s: Read = %+v, want unreadable", field, class, doc)
			}
		}
	}
}
