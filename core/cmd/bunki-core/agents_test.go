package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// What an agent was asked, said, ran and got back is in none of the list's
// answers, and neither is what its notice says of it. Its name is.
func TestAgentsListGivesAwayNoText(t *testing.T) {
	e := newConvEnv(t)
	of := func(l map[string]any) map[string]any {
		l["isSidechain"], l["agentId"] = true, "one"
		return l
	}
	queued := map[string]any{
		"type": "queue-operation", "operation": "enqueue", "sessionId": e.sessionID, "timestamp": "2026-11-30T10:05:00Z",
		"content": "<task-notification>\n<task-id>one</task-id>\n<status>failed</status>\n<summary>PLANTED summary</summary>\n<result>PLANTED result</result>\n</task-notification>",
	}
	record := e.writeRecord(t, recordLines(t, personLine("p1", "2026-11-30T10:00:00Z", "PLANTED request"), queued))
	dir := filepath.Join(strings.TrimSuffix(record, ".jsonl"), "subagents")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("agent-one.jsonl", recordLines(t,
		of(recordLine("user", "a1", "2026-11-30T10:01:00Z", "PLANTED prompt")),
		of(toolLine("a2", "2026-11-30T10:02:00Z", "Bash", map[string]any{"command": "PLANTED command"})),
		of(resultLine("a3", "2026-11-30T10:03:00Z", "PLANTED output")),
		of(textLine("a4", "2026-11-30T10:04:00Z", "PLANTED answer"))))
	write("agent-one.meta.json", mustJSON(t, map[string]any{
		"description": "Check the export", "agentType": "helper", "toolUseId": "PLANTED call", "model": "PLANTED model",
	}))

	t.Setenv("CLAUDE_CONFIG_DIR", e.home)
	srv, cred := handlerServer(t, niwaDir(t, buildFake(t), sessionListing(t, e), nil, 0), nil)
	get := func(path string) (int, []byte) {
		t.Helper()
		req := httptest.NewRequest("GET", "http://"+fixtureAddr+path, nil)
		req.Header.Set(guard.CredentialHeader, cred)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes()
	}
	code, body := get("/api/tasks/" + convTaskID + "/agents")
	if code != 200 {
		t.Fatalf("GET agents = %d: %s", code, body)
	}
	if strings.Contains(string(body), "PLANTED") {
		t.Errorf("the list gives away what a file holds: %s", body)
	}
	var doc pagedata.Agents
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Status != pagedata.AgentsRead || len(doc.Agents) != 1 || doc.Task.ID != convTaskID {
		t.Fatalf("the list is %s", body)
	}
	a := doc.Agents[0]
	if a.Call == "" {
		t.Error("the call that started it isn't named")
	}
	a.Call = ""
	want := pagedata.AgentFact{ID: "one", Name: "Check the export", Kind: "helper", State: pagedata.AgentFailed,
		At: "2026-11-30T10:01:00Z", EndedAt: "2026-11-30T10:05:00Z"}
	if a != want {
		t.Errorf("the agent is %+v, want %+v", a, want)
	}

	// The conversation holds nothing of the agent's.
	if _, body := get("/api/tasks/" + convTaskID + "/conversation"); strings.Contains(string(body), "PLANTED prompt") || strings.Contains(string(body), "PLANTED answer") {
		t.Errorf("the session's conversation has its agent's lines: %s", body)
	}
}
