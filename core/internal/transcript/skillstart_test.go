package transcript

import (
	"context"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// TestSkillStartShowsTheSkillAndTheRequest reads a session started as a
// skill. The harness writes its first request as a person's line holding
// <command-message>, <command-name> and <command-args> tags; the page must
// show the command and the person's text, not the tags.
func TestSkillStartShowsTheSkillAndTheRequest(t *testing.T) {
	src, task, _ := setupRecord(t, "skill-start.jsonl")
	doc := src.Conversation(context.Background(), task, pagedata.ConversationWindow{})
	if doc.Status != "ok" {
		t.Fatalf("status = %q (%s), want ok", doc.Status, doc.Error)
	}
	var prompts []pagedata.Item
	for _, it := range doc.Items {
		if it.Kind == pagedata.KindPrompt {
			prompts = append(prompts, it)
		}
	}
	if len(prompts) != 2 {
		t.Fatalf("prompts = %+v, want the skill start and the later command", prompts)
	}
	for _, p := range prompts {
		if strings.Contains(p.Text, "<command-") {
			t.Errorf("prompt %s shows raw command tags: %q", p.ID, p.Text)
		}
	}
	first := prompts[0]
	if first.Text != "/shirabe:work-on fix the flaky report export" ||
		first.ID != "d0000000-0000-4000-8000-000000000001" ||
		first.Request == nil || !*first.Request {
		t.Errorf("first prompt = %+v (text %q), want the request /shirabe:work-on fix the flaky report export", first, first.Text)
	}
	if prompts[1].Text != "/shirabe:release" {
		t.Errorf("second prompt text = %q, want /shirabe:release for a command with no args", prompts[1].Text)
	}
}

// TestCommandTagsAreReadNarrowly keeps a person's text that only looks like
// a command invocation as the person wrote it.
func TestCommandTagsAreReadNarrowly(t *testing.T) {
	for _, c := range []struct {
		what, content, want string
	}{
		{"no command name", `"<command-message>x</command-message>"`, "<command-message>x</command-message>"},
		{"a name with spaces", `"<command-name>/a b</command-name>"`, "<command-name>/a b</command-name>"},
		{"tags inside other text", `"see <command-name>/x</command-name>"`, "see <command-name>/x</command-name>"},
	} {
		t.Run(c.what, func(t *testing.T) {
			items := shape(userLine("p1", c.content))
			if len(items) == 0 || items[0].Kind != pagedata.KindPrompt || items[0].Text != c.want {
				t.Fatalf("items = %+v, want a prompt reading %q", items, c.want)
			}
		})
	}
}
