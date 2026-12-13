package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// TestStepsRoute runs bunki-core in this process against the fixture, with
// the fake koto second on PATH, and reads the listed task's workflow step:
// the one running root workflow the fake lists, read by running koto once
// in the task's instance.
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
	if len(calls) != 1 || !reflect.DeepEqual(calls[0].Args, []string{"session", "list", "--execution-dir", l.Instance}) || !sameDir(t, calls[0].Dir, l.Instance) {
		t.Fatalf("koto calls = %+v, want one listing of %s from it", calls, l.Instance)
	}

	status, _ = do(t, "GET", s.base+"api/tasks/not-a-listed-task/steps", "", map[string]string{guard.CredentialHeader: cred})
	if status != 404 {
		t.Fatalf("an unknown task's steps = %d, want 404", status)
	}
}

// checkStepsSchema validates a response against schema/bunki.steps.v1.json,
// and checks the schema refuses the same response with its status taken
// out, and with a run's time taken out.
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
}
