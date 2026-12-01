package tasks

import (
	"testing"
	"time"
)

func at(s string) *time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return &t
}

func TestShapeOneSession(t *testing.T) {
	r := SourceResult{
		Mode: ModeListing,
		Sessions: []Session{{
			DispatchID:    "d1",
			SessionID:     "s1",
			SessionName:   "fix the report",
			InstancePath:  "/ws/inst",
			WorkspaceRoot: "/ws",
			Agent:         "claude",
			Created:       at("2026-11-30T10:00:00Z"),
		}},
	}
	tasks, list := Shape(r)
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

func TestShapeKeysByDispatchIDAndKeepsTheNewest(t *testing.T) {
	r := SourceResult{Sessions: []Session{
		{DispatchID: "d1", SessionID: "old", InstancePath: "/i", Created: at("2026-11-30T10:00:00Z")},
		{DispatchID: "d1", SessionID: "new", InstancePath: "/i", Created: at("2026-11-30T11:00:00Z")},
		{SessionID: "solo", InstancePath: "/i"},
	}}
	tasks, list := Shape(r)
	if len(tasks) != 2 {
		t.Fatalf("got %d tasks, want 2", len(tasks))
	}
	if tasks[0].Entry.ID != "d1" || tasks[0].Session.SessionID != "new" {
		t.Fatalf("first task = %+v, want d1 pointing at the newer session", tasks[0])
	}
	if list.Tasks[1].ID != "solo" || list.Tasks[1].Created != nil {
		t.Fatalf("untimed task should be last and keyed by session id: %+v", list.Tasks[1])
	}
}

func TestShapeNamesFallBack(t *testing.T) {
	r := SourceResult{Sessions: []Session{
		{SessionID: "aaaaaaaa-1111", InstanceName: "inst-a", InstancePath: "/i"},
		{SessionID: "bbbbbbbb-2222", InstancePath: "/i"},
	}}
	_, list := Shape(r)
	if list.Tasks[0].Name != "inst-a" || list.Tasks[1].Name != "bbbbbbbb" {
		t.Fatalf("names = %q, %q", list.Tasks[0].Name, list.Tasks[1].Name)
	}
}

func TestShapeTurnsInvalidSessionsIntoProblems(t *testing.T) {
	r := SourceResult{
		Problems: []Problem{{Subject: "niwa", Error: "boom"}},
		Sessions: []Session{
			{SessionID: "../escape", InstancePath: "/i"},
			{SessionID: "a/b", InstancePath: "/i"},
			{SessionID: "ok", InstancePath: "relative/path"},
			{SessionID: "ok2", InstancePath: "/i", SessionName: "bad\nname"},
		},
	}
	_, list := Shape(r)
	if len(list.Tasks) != 0 {
		t.Fatalf("got tasks %+v, want none", list.Tasks)
	}
	if len(list.Problems) != 5 {
		t.Fatalf("got %d problems, want 5: %+v", len(list.Problems), list.Problems)
	}
	if list.Problems[0].Subject != "niwa" {
		t.Fatalf("source problems should come first: %+v", list.Problems)
	}
	if list.Problems[1].Subject != "a session" {
		t.Fatalf("an invalid id must not be repeated in the subject: %+v", list.Problems[1])
	}
}

func TestShapeEmptyListsAreNotNull(t *testing.T) {
	_, list := Shape(SourceResult{Mode: ModeListing})
	if list.Tasks == nil || list.Problems == nil {
		t.Fatal("empty task list must encode as [] not null")
	}
}
