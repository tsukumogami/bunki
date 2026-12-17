package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// TestStepsRoute runs bunki-core in this process against the fixture, with
// the fake koto second on PATH, and reads the listed task's workflow step:
// the one running root workflow the fake lists. The fixture's koto has no
// steps answer, so it refuses --steps as koto 0.51.0 does and the read runs
// the plain listing next, both in the task's instance; the run then has no
// history.
func TestStepsRoute(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := start(t, l, l.Path())
	cred := s.exchange(t)
	id := s.taskID(t, cred)

	status, body := do(t, "GET", s.base+"api/tasks/"+id+"/steps", "", map[string]string{guard.CredentialHeader: cred})
	if status != 200 {
		t.Fatalf("steps = %d: %s", status, body)
	}
	checkStepsSchema(t, body)
	var doc pagedata.Steps
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	want := pagedata.Steps{Schema: pagedata.StepsSchema, TaskID: id, Status: pagedata.StepsRunning,
		Runs: []pagedata.StepRun{{ID: fixture.StepRunID, State: fixture.StepRunState, LastActivity: fixture.StepLastActivity}}}
	if !reflect.DeepEqual(doc, want) {
		t.Fatalf("steps = %+v, want %+v", doc, want)
	}

	calls, err := fixture.ReadCalls(l.KotoLog())
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 ||
		!reflect.DeepEqual(calls[0].Args, []string{"session", "list", "--steps", "--execution-dir", l.Instance}) ||
		!reflect.DeepEqual(calls[1].Args, []string{"session", "list", "--execution-dir", l.Instance}) ||
		!sameDir(t, calls[0].Dir, l.Instance) || !sameDir(t, calls[1].Dir, l.Instance) {
		t.Fatalf("koto calls = %+v, want the steps listing of %s and then the plain one, both from it", calls, l.Instance)
	}

	status, _ = do(t, "GET", s.base+"api/tasks/not-a-listed-task/steps", "", map[string]string{guard.CredentialHeader: cred})
	if status != 404 {
		t.Fatalf("an unknown task's steps = %d, want 404", status)
	}
}

// checkStepsSchema validates a response against schema/bunki.steps.v1.json,
// and checks the schema refuses the same response with its status taken
// out, with a run's time taken out and, for a run with a history, with that
// history emptied, grown past 1,000 entries, or holding an entry with no
// time or a time that isn't one.
func checkStepsSchema(t *testing.T, body []byte) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "schema", "bunki.steps.v1.json"))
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

	delete(doc, "status")
	if validateSchema(schema, doc, "$") == nil {
		t.Fatal("the schema accepted a response with no status")
	}
	var again map[string]any
	if err := json.Unmarshal(body, &again); err != nil {
		t.Fatal(err)
	}
	if runs, _ := again["runs"].([]any); len(runs) > 0 {
		delete(runs[0].(map[string]any), "last_activity")
		if validateSchema(schema, again, "$") == nil {
			t.Fatal("the schema accepted a run with no last_activity")
		}
	}
	runs, _ := doc["runs"].([]any)
	for i, r := range runs {
		history, ok := r.(map[string]any)["history"].([]any)
		if !ok {
			continue
		}
		entry := history[len(history)-1].(map[string]any)
		for name, changed := range map[string]any{
			"an empty history":              []any{},
			"a history of 1,001 entries":    slices.Repeat([]any{entry}, 1001),
			"an entry with no time":         []any{map[string]any{"state": entry["state"]}},
			"an entry whose time isn't one": []any{map[string]any{"state": entry["state"], "entered_at": "yesterday"}},
			"an entry with another field":   []any{map[string]any{"state": entry["state"], "entered_at": entry["entered_at"], "reason": nil}},
		} {
			var again map[string]any
			if err := json.Unmarshal(body, &again); err != nil {
				t.Fatal(err)
			}
			again["runs"].([]any)[i].(map[string]any)["history"] = changed
			if validateSchema(schema, again, "$") == nil {
				t.Fatalf("the schema accepted %s", name)
			}
		}
	}
}
