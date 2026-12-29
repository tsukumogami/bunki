package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// agentHome is a session with a record and an agents' folder, and a bunki-core
// that lists it. data is bunki-core's own folder and logged what it logged.
type agentHome struct {
	convEnv
	record, dir, data string
	logged            *syncBuffer
	s                 started
	cred              string
	get               func(path string) (int, []byte)
}

func newAgentHome(t *testing.T, record []byte) agentHome {
	t.Helper()
	h := agentHome{convEnv: newConvEnv(t)}
	h.record = h.writeRecord(t, record)
	h.dir = filepath.Join(strings.TrimSuffix(h.record, ".jsonl"), "subagents")
	if err := os.MkdirAll(h.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	h.data, h.logged = filepath.Join(root, "data"), &syncBuffer{}
	logs := func(ctx context.Context, args []string, in io.Reader, out, errs io.Writer) int {
		return run(ctx, args, in, out, io.MultiWriter(errs, h.logged))
	}
	l := fixture.Layout{Home: filepath.Join(root, "home"), ClaudeHome: h.home}
	s, _ := startOwn(t, l, niwaDir(t, buildFake(t), sessionListing(t, h.convEnv), nil, 0), h.data, logs)
	h.s, h.cred = s, s.exchange(t)
	h.get = func(path string) (int, []byte) {
		t.Helper()
		return do(t, "GET", s.base+"api/tasks/"+convTaskID+path, "", map[string]string{guard.CredentialHeader: h.cred})
	}
	return h
}

func (h agentHome) write(t *testing.T, name string, data []byte) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(h.dir, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		t.Fatal(err)
	}
}

// fetch gets path, checks the answer against schema and decodes it into doc.
func (h agentHome) fetch(t *testing.T, path, schema string, doc any) []byte {
	t.Helper()
	code, body := h.get(path)
	if code != 200 {
		t.Fatalf("GET %s = %d: %s", path, code, body)
	}
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "schema", schema))
	if err != nil {
		t.Fatal(err)
	}
	var want, got map[string]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if err := validateSchema(want, got, "$"); err != nil {
		t.Fatalf("GET %s doesn't match %s: %v\n%s", path, schema, err, body)
	}
	delete(got, "status")
	if validateSchema(want, got, "$") == nil {
		t.Fatalf("%s accepts an answer with no status", schema)
	}
	if err := json.Unmarshal(body, doc); err != nil {
		t.Fatal(err)
	}
	return body
}

func (h agentHome) list(t *testing.T) (pagedata.Agents, string) {
	t.Helper()
	var doc pagedata.Agents
	body := h.fetch(t, "/agents", "bunki.agents.v1.json", &doc)
	return doc, string(body)
}

func (h agentHome) talk(t *testing.T, id string) (pagedata.AgentConversation, string) {
	t.Helper()
	var doc pagedata.AgentConversation
	body := h.fetch(t, "/agents/"+id+"/conversation", "bunki.agent.v1.json", &doc)
	return doc, string(body)
}

// of makes l a line of agent id's.
func of(id string, l map[string]any) map[string]any {
	l["isSidechain"], l["agentId"] = true, id
	return l
}

func endNotice(id, at, status string) map[string]any {
	return map[string]any{
		"type": "queue-operation", "operation": "enqueue", "sessionId": fixture.SessionID, "timestamp": at,
		"content": "<task-notification>\n<task-id>" + id + "</task-id>\n<status>" + status + "</status>\n<summary>PLANTED-summary</summary>\n<result>PLANTED-result</result>\n</task-notification>",
	}
}

// A call in an earlier part of an agent's conversation is known once a page has read
// that part, with no window on the conversation.
func TestACallInAnEarlierPartOfAnAgents(t *testing.T) {
	h := newAgentHome(t, recordLines(t, personLine("p1", "2026-11-30T10:00:00Z", "Look into it.")))
	lines := []map[string]any{
		of("one", recordLine("user", "a1", "2026-11-30T10:01:00Z", "Go on.")),
		of("one", toolLine("a2", "2026-11-30T10:02:00Z", "Bash", map[string]any{"command": "make"})),
		of("one", resultLine("a2", "2026-11-30T10:03:00Z", "made")),
	}
	for i := range 60 {
		lines = append(lines, of("one", recordLine("user", fmt.Sprint("b", i), "2026-11-30T10:04:00Z", "Go on.")))
	}
	h.write(t, "agent-one.jsonl", recordLines(t, lines...))

	read := func(query string) (doc pagedata.AgentConversation, calls []string) {
		t.Helper()
		h.fetch(t, "/agents/one/conversation"+query, "bunki.agent.v1.json", &doc)
		for _, item := range doc.Items {
			for _, c := range item.List {
				calls = append(calls, c.ID)
			}
		}
		return doc, calls
	}
	latest, calls := read("")
	if len(calls) != 0 || !latest.Earlier {
		t.Fatalf("the latest part has the calls %q, with earlier ones %v", calls, latest.Earlier)
	}
	_, calls = read("?limit=500&before=" + latest.Start)
	if len(calls) != 1 {
		t.Fatalf("the earlier part has the calls %q, want one", calls)
	}
	doc, body := h.call(t, calls[0], "?agent=one")
	if doc.Status != pagedata.CallTextOK || doc.Agent != "one" || doc.Result == nil || doc.Result.Head != "made" {
		t.Errorf("the call is %s", body)
	}
	if doc, _ := h.call(t, calls[0], ""); doc.Status != pagedata.CallTextNotInRecord {
		t.Errorf("the call asked for as the session's is %q", doc.Status)
	}
}

// Each planted word is in the answers it belongs in and no other, and none is in
// the log or a file bunki-core wrote, also when each file can't be read.
func TestAgentsWordsStayWhereTheyBelong(t *testing.T) {
	h := newAgentHome(t, recordLines(t, personLine("p1", "2026-11-30T10:00:00Z", "PLANTED-request"),
		endNotice("one", "2026-11-30T10:05:00Z", "failed")))
	h.write(t, "agent-one.jsonl", recordLines(t,
		of("one", recordLine("user", "a1", "2026-11-30T10:01:00Z", "PLANTED-prompt")),
		of("one", toolLine("a2", "2026-11-30T10:02:00Z", "Bash", map[string]any{"command": "make PLANTED-command", "input": "PLANTED-input"})),
		of("one", resultLine("a2", "2026-11-30T10:03:00Z", "PLANTED-output")),
		of("one", textLine("a4", "2026-11-30T10:04:00Z", "PLANTED-answer"))))
	h.write(t, "agent-one.meta.json", mustJSON(t, map[string]any{
		"description": "PLANTED-name", "agentType": "helper", "toolUseId": "PLANTED-call", "model": "PLANTED-model",
	}))

	planted := regexp.MustCompile("PLANTED-[a-z]+")
	words := func(body string) []string {
		found := planted.FindAllString(body, -1)
		slices.Sort(found)
		return slices.Compact(found)
	}
	only := func(where, body string, want ...string) {
		t.Helper()
		if got := words(body); !slices.Equal(got, want) {
			t.Errorf("%s has %v, want %v", where, got, want)
		}
	}
	list, body := h.list(t)
	only("the list", body, "PLANTED-name")
	if list.Status != pagedata.AgentsRead || len(list.Agents) != 1 || list.Task.ID != convTaskID {
		t.Fatalf("the list is %s", body)
	}
	a := list.Agents[0]
	if a.Call == "" {
		t.Error("the call that started it isn't named")
	}
	a.Call = ""
	want := pagedata.AgentFact{ID: "one", Name: "PLANTED-name", Kind: "helper", State: pagedata.AgentFailed,
		At: "2026-11-30T10:01:00Z", EndedAt: "2026-11-30T10:05:00Z"}
	if a != want {
		t.Errorf("the agent is %+v, want %+v", a, want)
	}
	talk, body := h.talk(t, "one")
	only("the agent's conversation", body, "PLANTED-answer", "PLANTED-prompt")
	if len(talk.Items) != 3 || len(talk.Items[1].List) != 1 || talk.Items[1].List[0].About != "Ran make" {
		t.Errorf("the agent's conversation is %s", body)
	}
	_, conv := h.get("/conversation")
	only("the session's conversation", string(conv), "PLANTED-request")
	// The agent's calls are known of while a window has the conversation open, and for
	// a while after a route read them.
	feed := h.open(t)
	h.talk(t, "one")
	call := talk.Items[1].List[0].ID
	given, body := h.call(t, call, "?agent=one")
	only("the text of the agent's call", body, "PLANTED-command", "PLANTED-input", "PLANTED-output")
	if given.Status != pagedata.CallTextOK || given.Agent != "one" {
		t.Errorf("the agent's call is %s", body)
	}
	own, body := h.call(t, call, "")
	only("the same call asked for as the session's", body)
	if own.Status != pagedata.CallTextNotInRecord {
		t.Errorf("the agent's call asked for as the session's is %q", own.Status)
	}

	// Errors at each read: a small file that isn't JSON, then files that can't be
	// opened, then the folder.
	if err := os.WriteFile(filepath.Join(h.dir, "agent-one.meta.json"), []byte(`{"description": "PLANTED-name`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, body = h.list(t)
	only("the list with a torn small file", body)
	if os.Getuid() != 0 {
		for _, path := range []string{filepath.Join(h.dir, "agent-one.meta.json"), filepath.Join(h.dir, "agent-one.jsonl"), h.record, h.dir} {
			// What was read of a file that hasn't changed is kept, so it changes.
			if path != h.dir {
				f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
				if err != nil {
					t.Fatal(err)
				}
				_, err = f.WriteString("\n")
				if err := errors.Join(err, f.Close()); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Chmod(path, 0); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = os.Chmod(path, 0o700) }()
			doc, answer := h.list(t)
			only("the list without "+filepath.Base(path), answer)
			if unread := path == h.record || path == h.dir; unread != (doc.Status == pagedata.AgentsUnreadable) {
				t.Errorf("the list without %s is %q", filepath.Base(path), doc.Status)
			}
			// The agent's own record can be read until the second of these.
			_, talk := h.get("/agents/one/conversation")
			answer = string(talk)
			if path == filepath.Join(h.dir, "agent-one.meta.json") {
				only("the agent's conversation without its small file", answer, "PLANTED-answer", "PLANTED-prompt")
			} else {
				only("the agent's conversation without "+filepath.Base(path), answer)
				unread, answer := h.call(t, call, "?agent=one")
				only("the text of the agent's call without "+filepath.Base(path), answer)
				if unread.Status != pagedata.CallTextUnreadable {
					t.Errorf("the agent's call without %s is %q", filepath.Base(path), unread.Status)
				}
			}
		}
	}
	only("the log", h.logged.String())
	// The lines since the calls were read, and what a new window is given.
	for len(feed.lines) > 0 {
		if found := words(string(mustJSON(t, feed.next("a line that's there")))); len(found) > 0 && !slices.Equal(found, []string{"PLANTED-request"}) {
			t.Errorf("a line of the stream has %v", found)
		}
	}
	whole := h.s.feed(t, h.cred, window("", convTaskID)).until("the conversation's entry", func(l feedLineOf) bool { return l.Whole })
	if found := words(string(mustJSON(t, whole))); len(found) > 0 && !slices.Equal(found, []string{"PLANTED-request"}) {
		t.Errorf("a new window's stream has %v", found)
	}

	files := 0
	err := filepath.WalkDir(h.data, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		data, err := os.ReadFile(path)
		only(path, string(data))
		files++
		return err
	})
	if err != nil || files == 0 {
		t.Errorf("looked at %d files bunki-core wrote: %v", files, err)
	}
}

// Nothing but the three routes looks at an agent's file: the folder is named in the
// reader alone, the server's routes alone call that, and nothing else is given one.
func TestOnlyTheRoutesReadAgents(t *testing.T) {
	want := map[string][]string{
		`"subagents"`:                           {"core/internal/transcript/agents.go"},
		"agentsFolder(":                         {"core/internal/transcript/agents.go", "core/internal/transcript/agenttalk.go"},
		"NewAgents(":                            {"core/cmd/bunki-core/main.go", "core/internal/transcript/agents.go"},
		"NewAgents(conv)":                       {"core/cmd/bunki-core/main.go"},
		"SetAgents(transcript.NewAgents(conv))": {"core/cmd/bunki-core/main.go"},
		"s.agents.":                             {"core/internal/api/agents.go", "core/internal/api/calls.go"},
	}
	got := map[string][]string{}
	root := repoRoot(t)
	err := filepath.WalkDir(filepath.Join(root, "core"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		rel, _ := filepath.Rel(root, path)
		for word := range want {
			if strings.Contains(string(src), word) {
				got[word] = append(got[word], filepath.ToSlash(rel))
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for word, files := range want {
		if !slices.Equal(got[word], files) {
			t.Errorf("%s is in %v, want %v", word, got[word], files)
		}
	}
}

// A new agent, an agent's end and an item in its conversation are in the next
// answer within 2 seconds of their lines, and the session's conversation doesn't
// wait for the read of a 256 MiB record that the list needs.
func TestConversationSpeedWithAgents(t *testing.T) {
	if raceDetector {
		t.Skip("timed only without the race detector")
	}
	chunk, _ := bigRecord(t, 8<<20)
	h := newAgentHome(t, chunk)
	f, err := os.OpenFile(h.record, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tell := func(b []byte) {
		t.Helper()
		if _, err := f.Write(b); err != nil {
			t.Fatal(err)
		}
	}
	for size := len(chunk); size < 256<<20; size += len(chunk) {
		tell(chunk)
	}
	within := func(what string, began time.Time) {
		t.Helper()
		took := time.Since(began)
		t.Logf("%s after %s", what, took)
		if took >= 2*time.Second {
			t.Errorf("%s took %s, want under 2s", what, took)
		}
	}
	h.write(t, "agent-one.jsonl", recordLines(t, of("one", recordLine("user", "a1", "2026-11-30T10:01:00Z", "Look."))))

	began := time.Now()
	first, _ := h.list(t)
	within("the first list", began)
	if first.Status != pagedata.AgentsReading || len(first.Agents) != 1 || first.Agents[0].State != "" {
		t.Fatalf("before the record is read through the list is %+v", first)
	}
	began = time.Now()
	if code, _ := h.get("/conversation"); code != 200 {
		t.Fatalf("GET conversation = %d", code)
	}
	within("the conversation", began)
	// The test's own time limit ends this when the read never does.
	for {
		if doc, _ := h.list(t); doc.Status == pagedata.AgentsRead {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	began = time.Now()
	h.write(t, "agent-two.jsonl", recordLines(t, of("two", recordLine("user", "b1", "2026-11-30T10:02:00Z", "Look too."))))
	doc, _ := h.list(t)
	within("a new agent", began)
	if len(doc.Agents) != 2 {
		t.Errorf("after a second agent started the list is %+v", doc)
	}
	began = time.Now()
	tell(recordLines(t, endNotice("one", "2026-11-30T10:05:00Z", "failed")))
	doc, _ = h.list(t)
	within("an agent's end", began)
	if !slices.ContainsFunc(doc.Agents, func(a pagedata.AgentFact) bool { return a.ID == "one" && a.State == pagedata.AgentFailed }) {
		t.Errorf("after its notice the list is %+v", doc)
	}
	began = time.Now()
	h.write(t, "agent-two.jsonl", recordLines(t, of("two", textLine("b2", "2026-11-30T10:06:00Z", "Found it."))))
	talk, _ := h.talk(t, "two")
	within("an item", began)
	if last := talk.Items[len(talk.Items)-1]; last.Text != "Found it." {
		t.Errorf("the agent's conversation ends with %+v", last)
	}
}
