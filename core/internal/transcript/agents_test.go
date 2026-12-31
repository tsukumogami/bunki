package transcript

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// agentsHome is a made-up session with agents.
type agentsHome struct {
	t      *testing.T
	task   tasks.Task
	record string
	dir    string
	r      *Agents
}

func newAgentsHome(t *testing.T) *agentsHome {
	t.Helper()
	src, task, record := setupBytes(t, []byte(jsonLine(t, sessionLine("user", 0, map[string]any{
		"origin": map[string]any{"kind": "human"}, "message": map[string]any{"content": "Tidy the report."},
	}))))
	h := &agentsHome{t: t, task: task, record: record, r: NewAgents(src)}
	h.dir = filepath.Join(strings.TrimSuffix(record, ".jsonl"), "subagents")
	if err := os.MkdirAll(h.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return h
}

// at is a time n seconds into the made-up session.
func at(n float64) string {
	start := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	return start.Add(time.Duration(n * float64(time.Second))).Format(time.RFC3339Nano)
}

func jsonLine(t *testing.T, l map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw) + "\n"
}

func sessionLine(typ string, n float64, more map[string]any) map[string]any {
	l := map[string]any{"type": typ, "sessionId": fixtureSession, "timestamp": at(n)}
	for k, v := range more {
		l[k] = v
	}
	return l
}

// agentLine is a line of agent id's own record.
func agentLine(id, typ string, n float64, more map[string]any) map[string]any {
	l := sessionLine(typ, n, more)
	l["agentId"], l["isSidechain"] = id, true
	if l["message"] == nil {
		l["message"] = map[string]any{"content": "Look at the module."}
	}
	return l
}

func (h *agentsHome) add(path string, lines ...map[string]any) {
	h.t.Helper()
	var out string
	for _, l := range lines {
		out += jsonLine(h.t, l)
	}
	if _, err := os.Lstat(path); err != nil {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			h.t.Fatal(err)
		}
	}
	appendTo(h.t, path, []byte(out))
}

// agent writes the record of an agent at work from second from to second to, and
// its small file, unless small is nil.
func (h *agentsHome) agent(id string, from, to float64, small map[string]any) {
	h.t.Helper()
	path := filepath.Join(h.dir, "agent-"+id+".jsonl")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		h.t.Fatal(err)
	}
	h.add(path, agentLine(id, "user", from, nil), agentLine(id, "assistant", to, nil))
	if small != nil {
		h.small(id, small)
	}
}

func (h *agentsHome) small(id string, small map[string]any) {
	h.t.Helper()
	raw, err := json.Marshal(small)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.dir, "agent-"+id+".meta.json"), raw, 0o600); err != nil {
		h.t.Fatal(err)
	}
}

func aboutAgent(id string) map[string]any {
	return map[string]any{"agentType": "helper", "description": "job of " + id, "toolUseId": "toolu_" + id}
}

func with(m map[string]any, k string, v any) map[string]any { m[k] = v; return m }

// notice is the harness's notice of agent id's end. One with no status has no
// line for it.
func notice(id, status string) string {
	if status != "" {
		status = "<status>" + status + "</status>\n"
	}
	return "<task-notification>\n<task-id>" + id + "</task-id>\n<tool-use-id>toolu_other</tool-use-id>\n" +
		"<output-file>/x</output-file>\n" + status + "<summary>done <status>failed</status></summary>\n</task-notification>"
}

// The four lines a notice can be on.
func queuedNotice(n float64, id, status string) map[string]any {
	return sessionLine("queue-operation", n, map[string]any{"operation": "enqueue", "content": notice(id, status)})
}

func userNotice(n float64, id, status string) map[string]any {
	return sessionLine("user", n, map[string]any{
		"origin": map[string]any{"kind": "task-notification"}, "message": map[string]any{"content": notice(id, status)},
	})
}

func attachedNotice(n float64, id, status string) map[string]any {
	return sessionLine("attachment", n, map[string]any{"attachment": map[string]any{
		"type": "queued_command", "commandMode": "task-notification", "prompt": notice(id, status),
	}})
}

func noticeToAgent(starter string, n float64, id, status string) map[string]any {
	return agentLine(starter, "user", n, map[string]any{
		"isMeta": true, "origin": map[string]any{"kind": "task-notification"},
		"message": map[string]any{"content": "[SYSTEM NOTIFICATION - NOT USER INPUT]\n" + notice(id, status)},
	})
}

// launch is the result of the call that started agent id.
func launch(n float64, id string, waited bool) map[string]any {
	result := map[string]any{"agentId": id, "status": "async_launched", "isAsync": true}
	if waited {
		result = map[string]any{"agentId": id, "status": "completed"}
	}
	return sessionLine("user", n, map[string]any{
		"toolUseResult": result,
		"message":       map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": "toolu_" + id, "content": "ok"}}},
	})
}

func (h *agentsHome) list(live bool) pagedata.Agents {
	h.t.Helper()
	return h.r.List(context.Background(), h.task, live)
}

// settled lists until the background read is done.
func (h *agentsHome) settled() pagedata.Agents {
	h.t.Helper()
	for {
		if doc := h.list(true); doc.Status != pagedata.AgentsReading {
			return doc
		}
		time.Sleep(time.Millisecond)
	}
}

func (h *agentsHome) want(live bool, want map[string]string) {
	h.t.Helper()
	doc := h.list(live)
	if doc.Status != pagedata.AgentsRead {
		h.t.Fatalf("the list's status is %q", doc.Status)
	}
	got := map[string]string{}
	for _, a := range doc.Agents {
		got[a.ID] = a.State
	}
	if len(got) != len(want) {
		h.t.Fatalf("listed %v, want %v", got, want)
	}
	for id, state := range want {
		if got[id] != state {
			h.t.Errorf("agent %s is %q, want %q", id, got[id], state)
		}
	}
}

func listedIDs(doc pagedata.Agents) (out []string) {
	for _, a := range doc.Agents {
		out = append(out, a.ID)
	}
	return out
}

func TestAgentsStates(t *testing.T) {
	h := newAgentsHome(t)
	for _, id := range []string{"queued", "user", "attached", "failed", "stopped", "killed", "waited", "working", "nostatus"} {
		h.agent(id, 1, 9, aboutAgent(id))
	}
	h.agent("bare", 1, 9, nil)
	h.agent("marked", 1, 9, with(aboutAgent("marked"), "finished", true))
	h.agent("byhand", 1, 9, with(aboutAgent("byhand"), "stoppedByUser", true))
	h.agent("errored", 1, 9, aboutAgent("errored"))
	errored := launch(10, "errored", false)
	delete(errored, "toolUseResult")
	errored["toolUseResult"] = "Error"
	errored["message"].(map[string]any)["content"].([]any)[0].(map[string]any)["is_error"] = true
	// Started 1 second before its last line, so an end there would count.
	h.add(h.record, launch(8, "working", false), queuedNotice(10, "queued", "completed"), userNotice(10, "user", "completed"),
		attachedNotice(10, "attached", "completed"), queuedNotice(10, "failed", "failed"), queuedNotice(10, "stopped", "stopped"),
		queuedNotice(10, "killed", "killed"), launch(10, "waited", true), errored, queuedNotice(10, "nostatus", ""))

	want := map[string]string{
		"queued": "finished", "user": "finished", "attached": "finished", "failed": "failed", "stopped": "stopped",
		"killed": "stopped", "waited": "finished", "working": "working", "nostatus": "working", "bare": "working",
		"marked": "finished", "byhand": "stopped", "errored": "unknown",
	}
	h.want(true, want)
	for id, state := range want {
		if state == "working" {
			want[id] = "unknown"
		}
	}
	h.want(false, want)

	for _, a := range h.list(true).Agents {
		if a.ID == "bare" {
			if a.Name != "bare" || a.Kind != "" || a.Call != "" {
				t.Errorf("an agent with no small file is %+v", a)
			}
			continue
		}
		if a.Name != "job of "+a.ID || a.Kind != "helper" || a.Call != callID("toolu_"+a.ID, "") || a.At != at(1) || a.Parent != "" {
			t.Errorf("listed %+v", a)
		}
		if a.ID == "failed" && a.EndedAt != at(10) || a.ID == "working" && a.EndedAt != "" {
			t.Errorf("agent %s ended at %q", a.ID, a.EndedAt)
		}
	}
}

// named is the small file of an agent started under a name, as a member of a team.
// It has the name, which isn't the agent's id, and no call.
func named(id string) map[string]any {
	return map[string]any{"agentType": id, "description": "job of " + id, "name": "name-of-" + id, "teamName": "a team"}
}

// spawn is the result of call use, which started agent id under a name.
func spawn(n float64, id, use string) map[string]any {
	l := launch(n, id, false)
	l["toolUseResult"] = map[string]any{"agentId": id, "name": "name-of-" + id, "status": "teammate_spawned"}
	l["message"] = map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": use, "content": "ok"}}}
	return l
}

func (h *agentsHome) wantCall(id, use string) {
	h.t.Helper()
	want := ""
	if use != "" {
		want = callID(use, "")
	}
	h.settled()
	for _, live := range []bool{true, false} {
		doc := h.list(live)
		i := slices.IndexFunc(doc.Agents, func(a pagedata.AgentFact) bool { return a.ID == id })
		if i < 0 {
			h.t.Errorf("agent %s isn't in %+v", id, doc)
		} else if got := doc.Agents[i].Call; got != want {
			h.t.Errorf("agent %s is listed with the call %q, want %q (%s)", id, got, want, use)
		}
	}
}

// An agent started under a name has a small file that names no call. The result of
// the call names the agent.
func TestAgentsNamedAreListedWithTheirCall(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 9, named("one"))
	h.agent("two", 1, 9, named("two"))
	h.agent("bare", 1, 9, nil)
	h.agent("quiet", 1, 9, named("quiet"))
	h.agent("sent", 1, 9, nil)
	h.agent("waited", 1, 9, nil)
	h.add(h.record, spawn(1, "one", "toolu_1"), spawn(1.1, "two", "toolu_2"), spawn(1.2, "bare", "toolu_3"),
		launch(1.3, "sent", false), launch(10, "waited", true))
	h.wantCall("sent", "toolu_sent")
	h.wantCall("waited", "toolu_waited")
	h.wantCall("one", "toolu_1")
	h.wantCall("two", "toolu_2")
	h.wantCall("bare", "toolu_3")
	h.wantCall("quiet", "")
	h.want(true, map[string]string{"one": "working", "two": "working", "bare": "working", "quiet": "working", "sent": "working", "waited": "finished"})
	h.want(false, map[string]string{"one": "unknown", "two": "unknown", "bare": "unknown", "quiet": "unknown", "sent": "unknown", "waited": "finished"})
}

func TestAgentsSmallFileDecidesTheCall(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 9, with(named("one"), "toolUseId", "toolu_own"))
	h.add(h.record, spawn(1, "one", "toolu_other"))
	h.wantCall("one", "toolu_own")
	h.small("one", named("one"))
	h.wantCall("one", "toolu_other")
}

// The first call that named an agent started it, in whichever order they're read.
func TestAgentsFirstCallStartedIt(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("top", 1, 9, aboutAgent("top"))
	h.agent("inner", 2, 9, with(named("inner"), "parentAgentId", "top"))
	h.agent("one", 1, 9, named("one"))
	fromTop := spawn(2, "inner", "toolu_first")
	fromTop["agentId"], fromTop["isSidechain"] = "top", true
	h.add(h.record, spawn(1, "one", "toolu_1"), spawn(5, "one", "toolu_2"), spawn(6, "inner", "toolu_later"))
	h.add(filepath.Join(h.dir, "agent-top.jsonl"), fromTop)
	h.wantCall("one", "toolu_1")
	h.wantCall("inner", "toolu_first")
	h.add(h.record, spawn(7, "one", "toolu_3"))
	h.wantCall("one", "toolu_1")
}

// A result can come before the agent's record, and be read again when another
// file takes the place of the session's.
func TestAgentsCallReadBeforeTheAgent(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("other", 1, 9, aboutAgent("other"))
	h.add(h.record, spawn(1, "one", "toolu_1"))
	before := h.list(true)
	if got := listedIDs(before); !slices.Equal(got, []string{"other"}) {
		t.Fatalf("listed %v, want only the agent with a record", got)
	}
	if a := before.Agents[0]; a.Call != callID("toolu_other", "") || a.State != "working" {
		t.Errorf("a result naming an agent with no record made the other one %+v", a)
	}
	h.agent("one", 1, 9, named("one"))
	h.wantCall("one", "toolu_1")

	raw, err := os.ReadFile(h.record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.record+".new", raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(h.record+".new", h.record); err != nil {
		t.Fatal(err)
	}
	h.wantCall("one", "toolu_1")
	h.want(true, map[string]string{"one": "working", "other": "working"})
}

// A line that isn't the session's own, or has the results of two calls, names no
// agent's call.
func TestAgentsCallOnlyFromItsOwnResult(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 9, named("one"))
	foreign, inside, both, typed := spawn(1, "one", "toolu_1"), spawn(1, "one", "toolu_2"), spawn(1, "one", "toolu_3"), spawn(1, "one", "toolu_4")
	foreign["sessionId"] = "another"
	inside["isSidechain"] = true
	content := both["message"].(map[string]any)["content"].([]any)
	both["message"] = map[string]any{"content": append(content, map[string]any{"type": "tool_result", "tool_use_id": "toolu_5", "content": "ok"})}
	typed["message"] = map[string]any{"content": []any{map[string]any{"type": "text", "tool_use_id": "toolu_4"}}}
	h.add(h.record, foreign, inside, both, typed)
	h.wantCall("one", "")
}

// answered is a line of agent id's record: an answer's text, which stopped for reason
// stop.
func answered(id string, n float64, stop string) map[string]any {
	return agentLine(id, "assistant", n, map[string]any{"message": map[string]any{
		"stop_reason": stop, "content": []any{map[string]any{"type": "text", "text": "Done."}}}})
}

func (h *agentsHome) own(id string, lines ...map[string]any) {
	h.t.Helper()
	h.add(filepath.Join(h.dir, "agent-"+id+".jsonl"), lines...)
}

// step checks how agent id stands, and when it ended, for the reader that has read
// all along and for a new one.
func (h *agentsHome) step(what, id, state, ended string) {
	h.t.Helper()
	for _, r := range []*Agents{h.r, NewAgents(h.r.src)} {
		var got pagedata.AgentFact
		for doc := r.List(context.Background(), h.task, true); ; doc = r.List(context.Background(), h.task, true) {
			if doc.Status != pagedata.AgentsReading {
				for _, a := range doc.Agents {
					if a.ID == id {
						got = a
					}
				}
				break
			}
			time.Sleep(time.Millisecond)
		}
		if got.State != state || got.EndedAt != ended {
			h.t.Errorf("%s: %s is %q and ended at %q, want %q at %q", what, id, got.State, got.EndedAt, state, ended)
		}
	}
}

// An agent started under a name works on after its call ended. The last line of its
// own record says when its turn ended, and that it goes on.
func TestAgentsNamedRestsAndWorksAgain(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 9, named("one"))
	h.add(h.record, spawn(1, "one", "toolu_1"))
	h.step("after its call", "one", "working", "")
	h.own("one", answered("one", 20, "end_turn"))
	h.step("at rest", "one", "finished", at(20))
	h.wantCall("one", "toolu_1")

	// The harness's words behind the answer are no talk.
	h.own("one", agentLine("one", "attachment", 20.5, map[string]any{"attachment": map[string]any{"type": "hook_success"}}),
		agentLine("one", "system", 28, map[string]any{"subtype": "compact_boundary"}))
	h.step("after a hook", "one", "finished", at(20))

	h.own("one", agentLine("one", "user", 100, nil))
	h.step("given more", "one", "working", "")
	h.own("one", answered("one", 101, "tool_use"))
	h.step("at work again", "one", "working", "")
	h.own("one", answered("one", 110, "end_turn"))
	h.step("at rest again", "one", "finished", at(110))
	h.want(false, map[string]string{"one": "finished"})
	h.own("one", agentLine("one", "user", 120, nil))
	h.want(false, map[string]string{"one": "unknown"})
}

// The next line puts it back to work at the next read, however soon it was written.
// There's no time of grace as with a notice.
func TestAgentsNamedWorksAgainAtOnce(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 9, named("one"))
	for n := 20.0; n < 23; n++ {
		h.own("one", answered("one", n, "end_turn"))
		h.step("at rest", "one", "finished", at(n))
		h.own("one", agentLine("one", "user", n+0.002, nil))
		h.step("a moment later", "one", "working", "")
	}
}

// Only an end that's known counts. With any other last line the agent is working.
func TestAgentsNamedSaysHowItEnded(t *testing.T) {
	said := func(typ, stop string, more map[string]any, blocks ...any) map[string]any {
		l := agentLine("one", typ, 20, map[string]any{"message": map[string]any{"stop_reason": stop, "content": blocks}})
		for k, v := range more {
			l[k] = v
		}
		return l
	}
	text := func(s string) any { return map[string]any{"type": "text", "text": s} }
	thinking := map[string]any{"type": "thinking", "thinking": "Hm."}
	failed := map[string]any{"isApiErrorMessage": true}
	for _, c := range []struct {
		what string
		last map[string]any
		want string
	}{
		{"an answer", said("assistant", "end_turn", nil, text("Done.")), "finished"},
		{"thinking and an answer", said("assistant", "end_turn", nil, thinking, text("Done.")), "finished"},
		{"an answer whose text is still to come", said("assistant", "end_turn", nil, thinking), "working"},
		{"an answer that isn't text to its end", said("assistant", "end_turn", nil, text("Done."), thinking), "working"},
		{"an answer that ends in a block nobody knows", said("assistant", "end_turn", nil, map[string]any{"type": "a_new_one", "text": "Done."}), "working"},
		{"an answer with nothing in it", said("assistant", "end_turn", nil), "working"},
		{"a tool's use", said("assistant", "tool_use", nil, text("Let me look.")), "working"},
		{"a pause", said("assistant", "pause_turn", nil, text("Wait.")), "working"},
		{"a refusal", said("assistant", "refusal", nil, text("No.")), "working"},
		{"an answer that's too long", said("assistant", "max_tokens", nil, text("And")), "working"},
		{"a stop at a sequence", said("assistant", "stop_sequence", nil, text("Done.")), "working"},
		{"a reason nobody knows", said("assistant", "a_new_one", nil, text("Done.")), "working"},
		{"no reason", said("assistant", "", nil, text("Done.")), "working"},
		{"an error", said("assistant", "stop_sequence", failed, text("API Error")), "failed"},
		{"an error with another reason", said("assistant", "refusal", failed, text("API Error")), "working"},
		{"an error that calls itself an answer", said("assistant", "end_turn", failed, text("API Error")), "working"},
		{"an interruption", said("user", "", nil, text("[Request interrupted by user]")), "stopped"},
		{"an interrupted tool", said("user", "", nil, text("[Request interrupted by user for tool use]")), "stopped"},
		{"a text that quotes an interruption", said("user", "", nil, text("[Request interrupted by user] is what it said")), "working"},
		{"an interruption with a space after it", said("user", "", nil, text("[Request interrupted by user] ")), "working"},
		{"an interruption beside another text", said("user", "", nil, text("Look:"), text("[Request interrupted by user]")), "working"},
		{"an answer that quotes an interruption", said("assistant", "tool_use", nil, text("[Request interrupted by user]")), "working"},
		{"a user's line with an answer's reason", said("user", "end_turn", nil, text("Go on.")), "working"},
		{"a user's line marked as an error", said("user", "stop_sequence", failed, text("Go on.")), "working"},
	} {
		h := newAgentsHome(t)
		h.agent("one", 1, 9, named("one"))
		h.own("one", c.last)
		ended := at(20)
		if c.want == "working" {
			ended = ""
		}
		h.step(c.what, "one", c.want, ended)
	}
}

func TestAgentsNamedWithATornLine(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 9, named("one"))
	path := filepath.Join(h.dir, "agent-one.jsonl")
	line := jsonLine(t, answered("one", 20, "end_turn"))
	appendTo(t, path, []byte(line[:len(line)-9]))
	h.step("half a line", "one", "working", "")
	appendTo(t, path, []byte(line[len(line)-9:]))
	h.step("the whole line", "one", "finished", at(20))
}

// The newest end decides, whichever way it was told.
func TestAgentsNamedWithANotice(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 9, named("one"))
	h.own("one", answered("one", 20, "end_turn"))
	h.add(h.record, queuedNotice(18, "one", "killed"))
	h.step("a turn's end after a notice", "one", "finished", at(20))
	h.add(h.record, queuedNotice(30, "one", "stopped"))
	h.step("a notice after a turn's end", "one", "stopped", at(30))
	h.own("one", answered("one", 30.002, "tool_use"))
	h.step("a line a moment after the notice", "one", "working", "")

	h.agent("two", 1, 9, with(named("two"), "toolUseId", "toolu_own"))
	h.add(h.record, queuedNotice(30, "two", "stopped"))
	h.own("two", answered("two", 30.002, "tool_use"))
	h.step("the same with a call in the small file", "two", "working", "")
}

// The name alone says that an agent was started under one, whatever else is in its
// small file. A last line that ended its turn then comes before the marks there, and
// with any other the marks count. The page is never told the name.
func TestAgentsNamedByTheirSmallFile(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("name", 1, 9, map[string]any{"name": "a name"})
	h.agent("call", 1, 9, with(named("call"), "toolUseId", "toolu_own"))
	h.agent("byhand", 1, 9, with(named("byhand"), "stoppedByUser", true))
	h.agent("marked", 1, 9, with(named("marked"), "finished", true))
	h.agent("cut", 1, 9, with(named("cut"), "stoppedByUser", true))
	h.agent("bare", 1, 9, nil)
	for _, id := range []string{"name", "call", "byhand", "bare"} {
		h.own(id, answered(id, 20, "end_turn"))
	}
	h.own("marked", with(answered("marked", 20, "stop_sequence"), "isApiErrorMessage", true))
	h.want(true, map[string]string{"name": "finished", "call": "finished", "byhand": "finished", "marked": "failed", "cut": "stopped", "bare": "working"})
	h.step("a turn's end beside the mark", "byhand", "finished", at(20))
	for _, a := range h.list(true).Agents {
		name, kind := "job of "+a.ID, a.ID
		if a.ID == "name" || a.ID == "bare" {
			name, kind = a.ID, ""
		}
		if a.Name != name || a.Kind != kind {
			t.Errorf("agent %s is told as %q, a %q, want %q, a %q", a.ID, a.Name, a.Kind, name, kind)
		}
	}
}

// An agent started under a name keeps no end from before once its record has grown
// and can't be read.
func TestAgentsNamedWithAnUnreadableRecord(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	h := newAgentsHome(t)
	h.agent("one", 1, 9, named("one"))
	h.own("one", answered("one", 20, "end_turn"))
	h.step("at rest", "one", "finished", at(20))
	h.own("one", agentLine("one", "user", 30, nil))
	if err := os.Chmod(filepath.Join(h.dir, "agent-one.jsonl"), 0); err != nil {
		t.Fatal(err)
	}
	h.step("it went on and can't be read", "one", "working", "")
}

// A line can have the results of two calls. One that came as an error started no
// agent that's known.
func TestAgentsRefusedBesideAnotherResult(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 9, aboutAgent("one"))
	h.add(h.record, sessionLine("user", 10, map[string]any{"toolUseResult": "Error", "message": map[string]any{"content": []any{
		map[string]any{"type": "tool_result", "tool_use_id": "toolu_other", "content": "ok"},
		map[string]any{"type": "tool_result", "tool_use_id": "toolu_one", "content": "no", "is_error": true},
	}}}))
	h.want(true, map[string]string{"one": "unknown"})
}

// The harness's message that an agent rests isn't read, nor is a text that looks like
// it. So it can't end an agent that's at work by its own record, and it isn't needed
// to end one: it can come late or never.
func TestAgentsNamedAreEndedByTheirOwnRecordAlone(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 9, named("one"))
	h.own("one", answered("one", 20, "tool_use"))
	text := "Another session sent a message:\n<teammate-message teammate_id=\"name-of-one\" color=\"blue\">\n" +
		`{"type":"idle_notification","from":"name-of-one","timestamp":"` + at(20.1) + `","idleReason":"available"}` + "\n</teammate-message>"
	message := func() map[string]any {
		return sessionLine("user", 21, map[string]any{"message": map[string]any{"content": text}})
	}
	h.add(h.record, message(), with(message(), "origin", map[string]any{"kind": "human"}), with(message(), "toolUseResult", map[string]any{"stdout": text}))
	h.step("after the messages", "one", "working", "")
	h.own("one", answered("one", 22, "end_turn"))
	h.step("its turn's end", "one", "finished", at(22))
}

// Each agent goes by its own record, also when two have one name or another agent
// started it. One with no name gets a notice, and ends with that.
func TestAgentsNamedAreToldApart(t *testing.T) {
	h := newAgentsHome(t)
	for _, id := range []string{"done", "busy"} {
		h.agent(id, 1, 9, with(named(id), "name", "same"))
	}
	h.agent("top", 1, 9, aboutAgent("top"))
	h.agent("inner", 2, 9, with(named("inner"), "parentAgentId", "top"))
	for _, id := range []string{"done", "top", "inner"} {
		h.own(id, answered(id, 20, "end_turn"))
	}
	h.want(true, map[string]string{"done": "finished", "busy": "working", "top": "working", "inner": "finished"})
}

// While a long record is read in the background, neither the call nor a state is
// told from what was read so far.
func TestAgentsNamedWhileReading(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 9, named("one"))
	h.own("one", answered("one", 20, "end_turn"))
	filler := sessionLine("assistant", 2, map[string]any{"message": map[string]any{"content": strings.Repeat("x", 1<<20)}})
	h.add(h.record, spawn(1, "one", "toolu_1"), filler, filler, filler, filler, filler)
	h.r.place <- struct{}{} // another session's read
	h.list(true)
	m := h.r.marksOf(mustResolve(t, h.record))
	m.ends.calls["one"] = agentCall{use: "toolu_half"}
	if a := h.list(true).Agents[0]; a.Call != "" || a.State != "" {
		t.Errorf("while it reads it's listed as %+v", a)
	}
	delete(m.ends.calls, "one")
	<-h.r.place
	h.step("after the read", "one", "finished", at(20))
	h.wantCall("one", "toolu_1")
}

func TestAgentsOddSmallFile(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 9, map[string]any{"description": strings.Repeat("\u00e9", 201), "parentAgentId": "../one"})
	a := h.list(true).Agents[0]
	if a.Name != strings.Repeat("\u00e9", 199)+"\u2026" || a.Parent != "" {
		t.Errorf("listed %+v", a)
	}
}

func TestAgentsTheNoticeDecides(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 9, with(aboutAgent("one"), "finished", true))
	h.add(h.record, queuedNotice(10, "one", "failed"))
	h.want(true, map[string]string{"one": "failed"})
}

func TestAgentsWorkAgain(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("late", 1, 16, aboutAgent("late"))
	h.agent("soon", 1, 15, aboutAgent("soon"))
	h.agent("again", 1, 30, aboutAgent("again"))
	// The second copy, as the notice is delivered, isn't another end.
	h.add(h.record, queuedNotice(10, "late", "completed"), queuedNotice(10, "soon", "completed"), userNotice(20, "late", "completed"),
		queuedNotice(10, "again", "failed"), sessionLine("queue-operation", 31, map[string]any{
			"operation": "enqueue", "content": strings.Replace(notice("again", "completed"), "done", "done again", 1)}))
	want := map[string]string{"late": "working", "soon": "finished", "again": "finished"}
	h.want(true, want)
	h.r = NewAgents(h.r.src)
	h.want(true, want)

	h.add(filepath.Join(h.dir, "agent-soon.jsonl"), agentLine("soon", "assistant", 40, nil))
	want["soon"] = "working"
	h.want(true, want)
	want["soon"], want["late"] = "unknown", "unknown"
	h.want(false, want)
}

// An agent can end twice in the same words. The harness also queues a notice twice
// in a second, which is one end.
func TestAgentsEndTwiceInTheSameWords(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("twice", 1, 30, aboutAgent("twice"))
	h.agent("still", 1, 50, aboutAgent("still"))
	h.agent("doubled", 1, 15.5, aboutAgent("doubled"))
	h.add(h.record,
		queuedNotice(10, "twice", "killed"), userNotice(11, "twice", "killed"),
		queuedNotice(31, "twice", "killed"), userNotice(32, "twice", "killed"),
		queuedNotice(10, "still", "killed"), queuedNotice(31, "still", "killed"), userNotice(47, "still", "killed"),
		attachedNotice(10, "doubled", "killed"), queuedNotice(10.4, "doubled", "killed"), queuedNotice(11, "doubled", "killed"))
	h.want(true, map[string]string{"twice": "stopped", "still": "working", "doubled": "working"})
	for _, a := range h.list(true).Agents {
		if a.ID == "twice" && a.EndedAt != at(31) {
			t.Errorf("it ended at %q, want its second end", a.EndedAt)
		}
	}
}

func TestAgentsOfAgents(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("top", 1, 9, aboutAgent("top"))
	h.agent("inner", 2, 5, with(aboutAgent("inner"), "parentAgentId", "top"))
	h.agent("viasession", 3, 5, with(aboutAgent("viasession"), "parentAgentId", "top"))
	h.agent("other", 4, 9, aboutAgent("other"))
	h.add(filepath.Join(h.dir, "agent-top.jsonl"), noticeToAgent("top", 6, "inner", "failed"),
		noticeToAgent("another", 7, "other", "failed"))
	h.add(h.record, queuedNotice(6, "viasession", "completed"), queuedNotice(10, "top", "completed"))
	h.want(true, map[string]string{"top": "finished", "inner": "failed", "viasession": "finished", "other": "working"})
	doc := h.list(true)
	if got := listedIDs(doc); !slices.Equal(got, []string{"other", "top", "viasession", "inner"}) {
		t.Errorf("listed in the order %v", got)
	}
	if doc.Agents[3].Parent != "top" {
		t.Errorf("the inner agent's starter is %q", doc.Agents[3].Parent)
	}
}

func TestAgentsTakeOnlyWhatTheHarnessSays(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 9, aboutAgent("one"))
	typed := userNotice(10, "one", "failed")
	typed["origin"] = map[string]any{"kind": "human"}
	elsewhere := queuedNotice(10, "one", "failed")
	elsewhere["sessionId"] = "another"
	taken := queuedNotice(10, "one", "failed")
	taken["operation"] = "remove"
	quoted := sessionLine("assistant", 10, map[string]any{"message": map[string]any{"content": notice("one", "failed")}})
	h.add(h.record, typed, elsewhere, taken, quoted)
	h.want(true, map[string]string{"one": "working"})
}

func TestAgentsAreCutAtTheLimit(t *testing.T) {
	var all []pagedata.AgentFact
	add := func(id, parent, state string, n int) {
		all = append(all, pagedata.AgentFact{ID: id, Parent: parent, State: state, At: at(float64(n))})
	}
	add("holder", "", "finished", 0)
	add("deep", "holder", "working", 1)
	add("early", "", "working", 2)
	for i := range 202 {
		add(fmt.Sprintf("done%03d", i), "early", "finished", 10+i)
	}
	got, more := arrange(all)
	if len(got) != 200 || more != 5 {
		t.Fatalf("listed %d and %d more, want 200 and 5", len(got), more)
	}
	order := listedIDs(pagedata.Agents{Agents: got})
	want := []string{"early", "done201", "done200"}
	if !slices.Equal(order[:3], want) || !slices.Equal(order[198:], []string{"holder", "deep"}) {
		t.Errorf("listed %v ... %v", order[:3], order[198:])
	}
	if slices.Contains(order, "done004") || !slices.Contains(order, "done005") {
		t.Error("the ones left out aren't those started first")
	}

	h := newAgentsHome(t)
	for i := range 205 {
		h.agent(fmt.Sprintf("n%03d", i), float64(i), 300, nil)
	}
	if doc := h.list(true); len(doc.Agents) != 200 || doc.More != 5 {
		t.Errorf("the list has %d and %d more, want 200 and 5", len(doc.Agents), doc.More)
	}

	// Two that name each other as starters are listed, once each.
	got, more = arrange([]pagedata.AgentFact{{ID: "a", Parent: "b", State: "working"}, {ID: "b", Parent: "a"}})
	if len(got) != 2 || more != 0 {
		t.Errorf("listed %v", got)
	}
}

func TestAgentsNoneOrUnreadable(t *testing.T) {
	h := newAgentsHome(t)
	status := func(want string) {
		t.Helper()
		if doc := h.list(true); doc.Status != want || len(doc.Agents) != 0 {
			t.Errorf("the list is %+v, want status %q and no agent", doc, want)
		}
	}
	status(pagedata.AgentsNone)
	if err := os.Remove(h.dir); err != nil {
		t.Fatal(err)
	}
	status(pagedata.AgentsNone)
	// The files of an agent it started are nowhere, or under another session.
	h.add(h.record, launch(1, "gone", false))
	status(pagedata.AgentsUnreadable)
	if err := os.Mkdir(h.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	status(pagedata.AgentsUnreadable)

	h.task.Session.Agent = "other"
	status(pagedata.AgentsNone)
	h.task.Session.Agent = "claude"
	if err := os.Remove(h.record); err != nil {
		t.Fatal(err)
	}
	status(pagedata.AgentsNone)
}

func TestAgentsFollowNoLink(t *testing.T) {
	outside := t.TempDir()
	secret := map[string]any{"description": "planted"}
	raw, _ := json.Marshal(secret)
	if err := os.WriteFile(filepath.Join(outside, "small"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	link := func(to, from string) {
		t.Helper()
		if err := os.Symlink(to, from); err != nil {
			t.Fatal(err)
		}
	}

	h := newAgentsHome(t)
	h.agent("one", 1, 9, nil)
	h.agent("two", 1, 9, aboutAgent("two"))
	link(filepath.Join(outside, "small"), filepath.Join(h.dir, "agent-one.meta.json"))
	link(filepath.Join(h.dir, "agent-two.jsonl"), filepath.Join(h.dir, "agent-linked.jsonl"))
	for _, name := range []string{"agent-a.b.jsonl", "agent-.jsonl", "agent-a_b.jsonl", "agent-..jsonl", "one.jsonl"} {
		if err := os.WriteFile(filepath.Join(h.dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	doc := h.list(true)
	if got := listedIDs(doc); !slices.Equal(got, []string{"one", "two"}) || doc.Agents[0].Name != "one" {
		t.Errorf("listed %+v", doc.Agents)
	}

	for _, folder := range []string{"subagents", ""} {
		h := newAgentsHome(t)
		h.agent("one", 1, 9, aboutAgent("one"))
		from := filepath.Join(strings.TrimSuffix(h.record, ".jsonl"), folder)
		to := filepath.Join(t.TempDir(), "moved")
		if err := os.Rename(from, to); err != nil {
			t.Fatal(err)
		}
		link(to, from)
		if doc := h.list(true); doc.Status != pagedata.AgentsUnreadable || len(doc.Agents) != 0 {
			t.Errorf("with a link at %q the list is %+v", folder, doc)
		}
	}
}

// Taking a file's permission away and giving it back leaves it looking the same.
func TestAgentsReadAFileThatCameBack(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads any file")
	}
	h := newAgentsHome(t)
	h.agent("one", 1, 30, aboutAgent("one"))
	h.add(h.record, queuedNotice(10, "one", "completed"))
	set := func(mode os.FileMode) {
		t.Helper()
		for _, name := range []string{"agent-one.jsonl", "agent-one.meta.json"} {
			if err := os.Chmod(filepath.Join(h.dir, name), mode); err != nil {
				t.Fatal(err)
			}
		}
	}
	set(0)
	if a := h.list(true).Agents[0]; a.Name != "one" || a.At != "" || a.State != "finished" {
		t.Errorf("with files that can't be read the agent is %+v", a)
	}
	set(0o600)
	if a := h.list(true).Agents[0]; a.Name != "job of one" || a.At != at(1) || a.State != "working" {
		t.Errorf("once they can be read it is %+v", a)
	}
}

// The first call that names an agent may stand in the record of the one that started
// it. While that can't be read, a later one isn't told as its call. That hides neither
// the end in the agent's own record nor the call of an agent the session started.
func TestAgentsCallWithoutTheStartersRecord(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	h := newAgentsHome(t)
	h.agent("top", 1, 9, aboutAgent("top"))
	h.agent("one", 2, 9, with(named("one"), "parentAgentId", "top"))
	h.agent("two", 1, 9, named("two"))
	h.agent("told", 2, 9, with(with(named("told"), "parentAgentId", "top"), "toolUseId", "toolu_own"))
	h.own("one", answered("one", 20, "end_turn"))
	h.add(h.record, spawn(5, "one", "toolu_later"), spawn(1, "two", "toolu_two"))
	h.wantCall("one", "toolu_later")
	if err := os.Chmod(filepath.Join(h.dir, "agent-top.jsonl"), 0); err != nil {
		t.Fatal(err)
	}
	h.r = NewAgents(h.r.src)
	h.wantCall("one", "")
	h.wantCall("two", "toolu_two")
	h.wantCall("told", "toolu_own")
	h.step("with its starter's record unreadable", "one", "finished", at(20))
}

func TestAgentsOneUnreadableFile(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("big", 1, 9, with(aboutAgent("big"), "more", strings.Repeat("x", smallLimit)))
	h.agent("torn", 1, 9, nil)
	if err := os.WriteFile(filepath.Join(h.dir, "agent-torn.meta.json"), []byte(`{"description":"to`), 0o600); err != nil {
		t.Fatal(err)
	}
	h.agent("fine", 1, 9, aboutAgent("fine"))
	h.agent("starter", 1, 9, aboutAgent("starter"))
	h.agent("under", 1, 9, with(aboutAgent("under"), "parentAgentId", "starter"))
	h.add(h.record, queuedNotice(10, "big", "completed"))
	if os.Getuid() != 0 {
		if err := os.Chmod(filepath.Join(h.dir, "agent-starter.jsonl"), 0); err != nil {
			t.Fatal(err)
		}
		// Its starter's record would say how it ended.
		h.want(true, map[string]string{"big": "finished", "torn": "working", "fine": "working", "starter": "working", "under": "unknown"})
	}
	if os.Getuid() != 0 {
		// Once it can be read it's read as any other: a long one in the background.
		path := filepath.Join(h.dir, "agent-starter.jsonl")
		if err := os.Chmod(path, 0o600); err != nil {
			t.Fatal(err)
		}
		filler := agentLine("starter", "assistant", 9, map[string]any{"message": map[string]any{"content": strings.Repeat("x", 1<<20)}})
		h.add(path, filler, filler, filler, filler, filler)
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if doc := h.list(true); doc.Status != pagedata.AgentsRead {
				t.Fatalf("with a long record that can't be read the list is %q", doc.Status)
			}
		}
		if err := os.Chmod(path, 0o600); err != nil {
			t.Fatal(err)
		}
		if doc := h.list(true); doc.Status != pagedata.AgentsReading {
			t.Errorf("a long record that can be read again gives %q", doc.Status)
		}
		h.settled()
	}
	for _, a := range h.list(true).Agents {
		if named := a.Name != a.ID; named != (a.ID != "big" && a.ID != "torn") {
			t.Errorf("agent %s is named %q", a.ID, a.Name)
		}
	}
}

func TestAgentsReadInTheBackground(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 9, aboutAgent("one"))
	filler := sessionLine("assistant", 2, map[string]any{"message": map[string]any{"content": strings.Repeat("x", 1<<20)}})
	h.add(h.record, filler, filler, filler, filler, filler, queuedNotice(10, "one", "failed"))

	h.r.place <- struct{}{} // another session's read
	for range 3 {
		// Neither conversation waits for it.
		if talk := h.r.src.Conversation(context.Background(), h.task, pagedata.ConversationWindow{Limit: 5}); talk.Status != pagedata.StatusOK {
			t.Fatalf("while it reads the session's conversation is %q", talk.Status)
		}
		if talk, _, ok := h.r.Conversation(h.task, "one", pagedata.ConversationWindow{Limit: 5}); !ok || talk.Status != pagedata.StatusOK {
			t.Fatalf("while it reads the agent's conversation is %q", talk.Status)
		}
		doc := h.list(true)
		if doc.Status != pagedata.AgentsReading || len(doc.Agents) != 1 || doc.Agents[0].State != "" || doc.Agents[0].Name != "job of one" {
			t.Fatalf("while it reads the list is %+v", doc)
		}
	}
	<-h.r.place
	if doc := h.settled(); doc.Status != pagedata.AgentsRead || doc.Agents[0].State != "failed" {
		t.Fatalf("after the read the list is %+v", doc)
	}

	// A read that's stopped, or that fails, says so once, and the next request
	// reads again.
	h.r = NewAgents(h.r.src)
	h.r.place <- struct{}{}
	life, stop := context.WithCancel(context.Background())
	if doc := h.r.List(life, h.task, true); doc.Status != pagedata.AgentsReading {
		t.Fatalf("the list is %+v", doc)
	}
	stop()
	if doc := h.settled(); doc.Status != pagedata.AgentsUnreadable || len(doc.Agents) != 0 {
		t.Fatalf("after a read that was stopped the list is %+v", doc)
	}
	<-h.r.place
	if doc := h.settled(); doc.Status != pagedata.AgentsRead || doc.Agents[0].State != "failed" {
		t.Fatalf("read again, the list is %+v", doc)
	}
}

// However many requests come while a session's records are read, one read runs.
func TestAgentsReadASessionOnceAtATime(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 9, aboutAgent("one"))
	filler := sessionLine("assistant", 2, map[string]any{"message": map[string]any{"content": strings.Repeat("x", 1<<20)}})
	h.add(h.record, filler, filler, filler, filler, filler)
	life := &countedLife{Context: context.Background()}
	h.r.place <- struct{}{} // another session's read
	for range 20 {
		h.r.List(life, h.task, true)
	}
	<-h.r.place
	h.settled()
	if n := life.reads.Load(); n != 1 {
		t.Errorf("%d reads of the session ran", n)
	}
}

// countedLife counts the background reads: each asks once when to stop.
type countedLife struct {
	context.Context
	reads atomic.Int32
}

func (l *countedLife) Done() <-chan struct{} {
	l.reads.Add(1)
	return l.Context.Done()
}

func TestAgentsStopInTheMiddleOfARead(t *testing.T) {
	h := newAgentsHome(t)
	h.add(h.record, queuedNotice(10, "one", "failed"))
	life, stop := context.WithCancel(context.Background())
	stop()
	e := newAgentEnds()
	if err := e.readAll(life, []starter{{path: h.record}}, fixtureSession); err == nil || e.read[""].info != nil {
		t.Error("a read went on after bunki-core was told to stop")
	}
}

func TestAgentsRecordLongerThanOneRead(t *testing.T) {
	was := agentCaps
	defer func() { agentCaps = was }()
	agentCaps = fsread.Caps{MaxBytes: 2 << 10, MaxLine: 1 << 20}
	h := newAgentsHome(t)
	h.agent("one", 1, 9, aboutAgent("one"))
	h.agent("two", 1, 9, aboutAgent("two"))
	long := sessionLine("assistant", 2, map[string]any{"message": map[string]any{"content": strings.Repeat("x", 9<<10)}})
	h.add(h.record, launch(2, "one", false), long, queuedNotice(10, "one", "completed"), long, queuedNotice(10, "two", "failed"))
	h.want(true, map[string]string{"one": "finished", "two": "failed"})
}

// What a record grew by is read, a line only once it's whole, and what was read
// before isn't read again.
func TestAgentsReadWhatWasAdded(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 9, aboutAgent("one"))
	h.want(true, map[string]string{"one": "working"})
	line := jsonLine(t, queuedNotice(10, "one", "completed"))
	appendTo(t, h.record, []byte(line[:len(line)/2]))
	h.want(true, map[string]string{"one": "working"})
	appendTo(t, h.record, []byte(line[len(line)/2:]))
	h.want(true, map[string]string{"one": "finished"})

	marks := h.r.marksOf(mustResolve(t, h.record))
	info, err := os.Stat(h.record)
	if err != nil {
		t.Fatal(err)
	}
	if r := marks.ends.read[""]; r.next != info.Size() || marks.ends.behind([]starter{{path: h.record}}) != 0 {
		t.Errorf("read to %d of %d", r.next, info.Size())
	}

	h.agent("new", 11, 12, aboutAgent("new"))
	h.small("one", with(aboutAgent("one"), "description", "another job"))
	doc := h.list(true)
	if got := listedIDs(doc); !slices.Equal(got, []string{"new", "one"}) || doc.Agents[1].Name != "another job" {
		t.Errorf("listed %+v", doc.Agents)
	}
}

func mustResolve(t *testing.T, path string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return real
}

func TestAgentsKeepsFewSessions(t *testing.T) {
	r := NewAgents(Source{})
	first := r.marksOf("0")
	for i := 1; i < maxMarks; i++ {
		r.marksOf(fmt.Sprint(i))
	}
	if r.marksOf("0") != first {
		t.Error("a session's marks went while there was room")
	}
	r.marksOf("more")
	if len(r.kept) != maxMarks || r.kept["1"] != nil || r.kept["0"] != first {
		t.Error("the session asked for longest ago isn't the one that went")
	}
}
