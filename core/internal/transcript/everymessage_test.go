package transcript

import (
	"reflect"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// toolResultLine is the user line the harness writes with a call's result.
func toolResultLine(id string) string {
	return `{"type":"user","uuid":"` + id + `","sessionId":"` + fixtureSession + `","message":{"content":[{"type":"tool_result","tool_use_id":"x","content":"ok"}]}}`
}

// notificationLine is a user line the harness writes when a background run
// or another session reaches this one: it opens a turn, but no person wrote
// it.
func notificationLine(id, text string) string {
	return `{"type":"user","uuid":"` + id + `","sessionId":"` + fixtureSession + `","origin":{"kind":"task-notification"},"message":{"content":"` + text + `"}}`
}

// TestEveryAgentTextShows reads a record in which the agent writes text
// before, between and after tool calls across several turns, some of them
// opened by notifications rather than by the person, as a long coordinator
// session's are. Every one of those texts must show, in the order written.
func TestEveryAgentTextShows(t *testing.T) {
	lines := []string{
		userLine("p1", `"start the work"`),
		assistantLine("a1", `[{"type":"text","text":"before the first call"}]`),
		assistantLine("a2", `[{"type":"tool_use","name":"Read"}]`),
		toolResultLine("r1"),
		assistantLine("a3", `[{"type":"text","text":"between two calls"}]`),
		assistantLine("a4", `[{"type":"tool_use","name":"Bash"}]`),
		toolResultLine("r2"),
		assistantLine("a5", `[{"type":"text","text":"after the last call"}]`),
		notificationLine("n1", "A background run finished."),
		assistantLine("a6", `[{"type":"text","text":"reply to the notification"},{"type":"tool_use","name":"Edit"}]`),
		toolResultLine("r3"),
		assistantLine("a7", `[{"type":"text","text":"edit done"}]`),
		notificationLine("n2", "Another session sent this message."),
		assistantLine("a8", `[{"type":"tool_use","name":"Grep"}]`),
		toolResultLine("r4"),
		assistantLine("a9", `[{"type":"text","text":"second reply"}]`),
		assistantLine("a10", `[{"type":"text","text":"and a follow-up"}]`),
		userLine("p2", `"keep going"`),
		assistantLine("b1", `[{"type":"text","text":"on it"}]`),
		assistantLine("b2", `[{"type":"tool_use","name":"Read"}]`),
		toolResultLine("r5"),
	}
	src, task, _ := setupBytes(t, []byte(strings.Join(lines, "\n")+"\n"))
	doc := src.Conversation(t.Context(), task, pagedata.ConversationWindow{})
	if doc.Status != pagedata.StatusOK {
		t.Fatalf("status=%q error=%q", doc.Status, doc.Error)
	}

	var got []string
	for _, it := range doc.Items {
		if it.Kind != pagedata.KindPrompt && it.Text != "" {
			got = append(got, it.Text)
		}
	}
	want := []string{
		"before the first call",
		"between two calls",
		"after the last call",
		"reply to the notification",
		"edit done",
		"second reply",
		"and a follow-up",
		"on it",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the conversation must show every message the agent writes, in order\n got: %q\nwant: %q\nitems:\n  %s",
			got, want, strings.Join(brief(doc.Items), "\n  "))
	}
}
