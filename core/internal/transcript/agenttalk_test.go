package transcript

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

func (h *agentsHome) talk(id string, w pagedata.ConversationWindow) pagedata.AgentConversation {
	h.t.Helper()
	doc, _, ok := h.r.Conversation(h.task, id, w)
	if !ok {
		h.t.Fatalf("the session has no agent %q", id)
	}
	return doc
}

func (h *agentsHome) agentPath(id string) string { return filepath.Join(h.dir, "agent-"+id+".jsonl") }

// said is an agent's own text, and ran a call it made.
func said(id string, n float64, text string) map[string]any {
	return agentLine(id, "assistant", n, map[string]any{"uuid": fmt.Sprintf("s%v", n),
		"message": map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}}})
}

func ran(id string, n float64, use string) map[string]any {
	return agentLine(id, "assistant", n, map[string]any{"uuid": "r-" + use, "message": map[string]any{"content": []any{
		map[string]any{"type": "tool_use", "id": use, "name": "Bash", "input": map[string]any{"command": "make " + use, "description": "Build " + use}},
	}}})
}

func got(id string, n float64, use string, beside map[string]any) map[string]any {
	l := agentLine(id, "user", n, map[string]any{"message": map[string]any{"content": []any{
		map[string]any{"type": "tool_result", "tool_use_id": use, "content": "output"},
	}}})
	if beside != nil {
		l["toolUseResult"] = beside
	}
	return l
}

// asked is a later prompt as a user line, and queued one as an attachment.
func asked(id string, n float64, kind, text, body string) map[string]any {
	from := map[string]any{"kind": kind}
	if body != "" {
		from["body"] = body
	}
	return agentLine(id, "user", n, map[string]any{"isMeta": true, "origin": from, "message": map[string]any{"content": text}})
}

func queued(id string, n float64, kind, text, body string) map[string]any {
	from := map[string]any{"kind": kind}
	if body != "" {
		from["body"] = body
	}
	l := agentLine(id, "attachment", n, map[string]any{"attachment": map[string]any{
		"type": "queued_command", "commandMode": "prompt", "isMeta": true, "origin": from, "prompt": text,
	}})
	delete(l, "message")
	return l
}

func itemWords(doc pagedata.AgentConversation) (out []string) {
	for _, it := range doc.Items {
		words := it.Kind + " " + it.Text
		if it.Kind == pagedata.KindBurst {
			words = fmt.Sprint(it.Kind, " ", it.Calls)
		}
		out = append(out, strings.TrimSpace(words))
	}
	return out
}

func TestAgentTalkShowsEveryPromptAndOnlyItsOwnLines(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 2, nil)
	h.agent("two", 1, 2, nil)
	if err := os.Truncate(h.agentPath("one"), 0); err != nil {
		t.Fatal(err)
	}
	wrapped := "The coordinator sent a message while you were working:\nAlso the docs.\nBoth of them.\n\nAddress this before completing your work."
	mine := sessionLine("user", 6, map[string]any{"message": map[string]any{"content": "the session's own"}})
	h.add(h.agentPath("one"),
		agentLine("one", "user", 1, nil),
		ran("one", 2, "a"), got("one", 3, "a", nil),
		asked("one", 4, "coordinator", wrapped, ""),
		mine, said("two", 6, "another agent's"),
		ran("one", 7, "b"),
		queued("one", 8, "coordinator", "And the tests.", ""),
		said("one", 9, "Done so far."),
		queued("one", 10, "peer", "A message came: Which branch?", "Which branch?"),
		asked("one", 11, "peer", "A message came: Which head?", "Which head?"),
		asked("one", 12, "harness", "a reminder", ""),
		said("one", 13, "Main."))
	doc := h.talk("one", pagedata.ConversationWindow{})
	want := []string{"asked Look at the module.", "burst 1", "asked Also the docs.\nBoth of them.", "burst 1", "asked And the tests.",
		"closing Done so far.", "asked Which branch?", "asked Which head?", "closing Main."}
	if got := itemWords(doc); !slices.Equal(got, want) {
		t.Errorf("the conversation is\n%q, want\n%q", got, want)
	}
	for _, it := range doc.Items {
		if it.Request != nil {
			t.Errorf("item %+v says whether it's the person's request", it)
		}
	}
	if doc.Agent != "one" || doc.Status != pagedata.StatusOK || doc.Start != "0" || doc.Earlier {
		t.Errorf("the document is %+v", doc)
	}

	// The session's own conversation has none of it.
	session := h.r.src.Conversation(t.Context(), h.task, pagedata.ConversationWindow{})
	if len(session.Items) != 2 || session.Items[0].Kind != pagedata.KindPrompt {
		t.Errorf("the session's conversation is %+v", session.Items)
	}

	// An agent that ended with no word says so, at its end only.
	h.add(h.agentPath("two"), ran("two", 3, "c"))
	if got := itemWords(h.talk("two", pagedata.ConversationWindow{})); !slices.Equal(got, []string{"asked Look at the module.", "message Look at the module.", "burst 1", "no_closing"}) {
		t.Errorf("an agent with no closing words has %q", got)
	}
}

func TestAgentTalkGoesBackToItsStart(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 2, nil)
	path := h.agentPath("one")
	if err := os.Truncate(path, 0); err != nil {
		t.Fatal(err)
	}
	h.add(path, agentLine("one", "user", 0, nil))
	for i := range 60 {
		n := float64(10 * (i + 1))
		use := fmt.Sprint("u", i)
		h.add(path, ran("one", n, use), said("one", n+1, fmt.Sprint("Part ", i)), got("one", n+2, use, nil))
		if i%7 == 2 {
			h.add(path, queued("one", n+3, "coordinator", fmt.Sprint("More ", i), ""))
		}
		if i%7 == 4 { // asked while it worked, so it ended no turn
			h.add(path, ran("one", n+3, use+"b"), got("one", n+4, use+"b", nil), asked("one", n+5, "peer", "x", fmt.Sprint("And ", i)))
		}
	}
	whole := h.talk("one", pagedata.ConversationWindow{Limit: pagedata.MaxWindow})
	if whole.Earlier || len(whole.Items) < 120 {
		t.Fatalf("the whole conversation has %d items", len(whole.Items))
	}
	if slices.ContainsFunc(whole.Items, func(it pagedata.Item) bool { return it.Kind == pagedata.KindNoClosing }) {
		t.Error("a prompt given while the agent worked reads as a turn with no closing words")
	}
	for limit := 1; limit <= 7; limit++ {
		h.backFrom(limit, whole)
	}
	for _, it := range whole.Items {
		if it.Kind == pagedata.KindBurst && (len(it.List) != 1 || it.List[0].State != pagedata.CallDone || it.List[0].About == "" || it.List[0].Size != 6) {
			t.Errorf("a call's facts are %+v", it.List)
		}
	}

	// The window that's open reads on.
	latest := h.talk("one", pagedata.ConversationWindow{Limit: 5})
	var from int64
	if _, err := fmt.Sscan(latest.Start, &from); err != nil {
		t.Fatal(err)
	}
	open := pagedata.ConversationWindow{Mode: pagedata.WindowFrom, At: from}
	h.talk("one", open)
	h.add(path, asked("one", 900, "peer", "x", "One more?"), said("one", 901, "Yes."))
	items := h.talk("one", open).Items
	if len(items) != len(latest.Items)+2 || items[len(items)-2].Kind != pagedata.KindAsked || items[len(items)-1].Text != "Yes." {
		t.Errorf("after it grew the open window has %q", itemWords(pagedata.AgentConversation{Items: items}))
	}
}

// backFrom reads agent one's conversation from its newest part to its start,
// limit items at a time, and holds the parts together to whole's items.
func (h *agentsHome) backFrom(limit int, whole pagedata.AgentConversation) {
	t := h.t
	t.Helper()
	doc := h.talk("one", pagedata.ConversationWindow{Limit: limit})
	if last := doc.Items[len(doc.Items)-1]; last.Text != "Part 59" || !doc.Earlier {
		t.Fatalf("it opens at %+v", last)
	}
	parts := 0
	all := doc.Items
	for doc.Earlier {
		var before int64
		if _, err := fmt.Sscan(doc.Start, &before); err != nil {
			t.Fatal(err)
		}
		doc = h.talk("one", pagedata.ConversationWindow{Limit: limit, Mode: pagedata.WindowBefore, At: before})
		all = append(slices.Clone(doc.Items), all...)
		if parts++; parts > 300 {
			t.Fatal("going back doesn't end")
		}
	}
	if !reflect.DeepEqual(all, whole.Items) {
		t.Errorf("read %d at a time in %d parts the conversation has %d items, and at once %d, or they differ", limit, parts+1, len(all), len(whole.Items))
	}
}

func TestAgentTalkCallSentToTheBackground(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 2, nil)
	h.add(h.agentPath("one"), ran("one", 3, "bg"), got("one", 4, "bg", map[string]any{"backgroundTaskId": "x"}))
	state := func() pagedata.CallFact {
		t.Helper()
		for _, it := range h.talk("one", pagedata.ConversationWindow{}).Items {
			if it.Kind == pagedata.KindBurst {
				return it.List[0]
			}
		}
		t.Fatal("no call")
		return pagedata.CallFact{}
	}
	if f := state(); f.State != pagedata.CallBackground {
		t.Errorf("the call is %+v", f)
	}
	end := noticeToAgent("one", 9, "x", "failed")
	end["message"] = map[string]any{"content": strings.Replace(end["message"].(map[string]any)["content"].(string), "toolu_other", "bg", 1)}
	h.add(h.agentPath("one"), end)
	if f := state(); f.State != pagedata.CallFailed || f.EndedAt != at(9) {
		t.Errorf("after its notice the call is %+v", f)
	}
}

func TestAgentTalkOpensNothingElse(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 2, nil)
	outside := filepath.Join(t.TempDir(), "planted.jsonl")
	h.add(outside, said("linked", 1, "planted"))
	for from, to := range map[string]string{"agent-linked.jsonl": outside, "agent-gone.jsonl": filepath.Join(h.dir, "nothing")} {
		if err := os.Symlink(to, filepath.Join(h.dir, from)); err != nil {
			t.Fatal(err)
		}
	}
	h.add(filepath.Join(h.dir, "agent-a.b.jsonl"), said("a.b", 1, "planted"))
	h.add(filepath.Join(filepath.Dir(h.dir), "agent-up.jsonl"), said("up", 1, "planted"))
	for _, id := range []string{"", "two", "linked", "gone", "a.b", ".", "..", "../up", "../subagents/agent-one", "x/../one", `..\one`, "one.jsonl", "one\x00", strings.Repeat("a", 129)} {
		if doc, _, ok := h.r.Conversation(h.task, id, pagedata.ConversationWindow{}); ok || len(doc.Items) != 0 {
			t.Errorf("agent %q was opened: %+v", id, doc)
		}
	}
	if len(h.talk("one", pagedata.ConversationWindow{}).Items) == 0 {
		t.Error("the agent that's there wasn't opened")
	}
	for _, folder := range []string{"subagents", ""} {
		h := newAgentsHome(t)
		h.agent("one", 1, 2, nil)
		from := filepath.Join(strings.TrimSuffix(h.record, ".jsonl"), folder)
		to := filepath.Join(t.TempDir(), "moved")
		if err := os.Rename(from, to); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, from); err != nil {
			t.Fatal(err)
		}
		if _, _, ok := h.r.Conversation(h.task, "one", pagedata.ConversationWindow{}); ok {
			t.Errorf("an agent was opened through a link at %q", folder)
		}
	}
	h.task.Session.Agent = "other"
	if _, _, ok := h.r.Conversation(h.task, "one", pagedata.ConversationWindow{}); ok {
		t.Error("another harness's session has an agent")
	}
}

func TestAgentTalkUnreadable(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 2, nil)
	other := agentLine("one", "user", 1, nil)
	other["sessionId"] = "another"
	h.add(h.agentPath("two"), other)
	if doc := h.talk("two", pagedata.ConversationWindow{}); doc.Status != pagedata.StatusNothingRecorded || len(doc.Items) != 0 {
		t.Errorf("another session's record gives %+v", doc)
	}
	if os.Getuid() == 0 {
		t.Skip("root reads any file")
	}
	if err := os.Chmod(h.agentPath("one"), 0); err != nil {
		t.Fatal(err)
	}
	doc := h.talk("one", pagedata.ConversationWindow{})
	if doc.Status != pagedata.StatusUnreadable || doc.Error != "the agent's record can't be read" || len(doc.Items) != 0 {
		t.Errorf("a record that can't be read gives %+v", doc)
	}
}

// An agent that isn't there is one thing, and a look for it that failed another:
// only the first says that the session has no such agent.
func TestAgentTalkTellsNoAgentFromNoLook(t *testing.T) {
	h := newAgentsHome(t)
	h.agent("one", 1, 9, nil)
	says := func(what, want string) {
		t.Helper()
		doc, _, ok := h.r.Conversation(h.task, "one", pagedata.ConversationWindow{Limit: 5})
		if ok != (want != "") || ok && doc.Status != want {
			t.Errorf("%s: the answer is %v %q, want %q", what, ok, doc.Status, want)
		}
		if ok && want == pagedata.StatusUnreadable && (doc.Error != "the agent's record can't be read" || len(doc.Items) != 0) {
			t.Errorf("%s: the answer says %q", what, doc.Error)
		}
	}
	move := func(from, to string) {
		t.Helper()
		if err := os.Rename(from, to); err != nil {
			t.Fatal(err)
		}
	}
	says("at first", pagedata.StatusOK)

	src := h.r.src
	src.HomeErr = errors.New("no home")
	h.r = NewAgents(src)
	says("with no harness home", pagedata.StatusUnreadable)
	src.HomeErr = nil
	h.r = NewAgents(src)

	if os.Getuid() != 0 {
		if err := os.Chmod(h.dir, 0); err != nil {
			t.Fatal(err)
		}
		says("with a folder that can't be listed", pagedata.StatusUnreadable)
		if err := os.Chmod(h.dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	kept := h.record + ".kept"
	move(h.record, kept)
	says("with no record of the session", "")
	if err := os.Symlink(kept, h.record); err != nil {
		t.Fatal(err)
	}
	says("with a link as the session's record", pagedata.StatusUnreadable)
	move(kept, h.record)

	move(h.dir, h.dir+"-kept")
	says("with no agents' folder", "")
	if err := os.Symlink(h.dir+"-kept", h.dir); err != nil {
		t.Fatal(err)
	}
	says("with a link as the agents' folder", "")
}
