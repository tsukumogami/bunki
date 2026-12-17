package transcript

import (
	"context"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// unknownCommandRecord is what the harness writes when a session is started
// with a slash command it doesn't know, as a session started as a skill in a
// workspace that doesn't enable the skill's plugin is: two informational
// system lines and no prompt.
const unknownCommandRecord = `{"type":"permission-mode","permissionMode":"default","sessionId":"` + fixtureSession + `"}
{"parentUuid":null,"isSidechain":false,"type":"system","subtype":"informational","isMeta":false,"timestamp":"2026-12-12T13:54:41.541Z","uuid":"u-1","level":"warning","sessionId":"` + fixtureSession + `","content":"Unknown command: /shirabe:work-on"}
{"parentUuid":"u-1","isSidechain":false,"type":"system","subtype":"informational","isMeta":false,"timestamp":"2026-12-12T13:54:41.541Z","uuid":"u-2","level":"warning","sessionId":"` + fixtureSession + `","content":"Args from unknown skill: fix the export"}
`

func TestConversationShowsAnUnknownCommand(t *testing.T) {
	src, task, _ := setupBytes(t, []byte(unknownCommandRecord))
	doc := src.Conversation(context.Background(), task, pagedata.ConversationWindow{})
	if doc.Status != "ok" {
		t.Fatalf("status = %q (%s), want ok", doc.Status, doc.Error)
	}
	if len(doc.Items) != 1 || doc.Items[0].Kind != "unknown_command" || doc.Items[0].Text != "/shirabe:work-on" ||
		doc.Items[0].ID != "u-1" || doc.Items[0].Time != "2026-12-12T13:54:41.541Z" {
		t.Fatalf("items = %+v; the record's %q line must show as one unknown_command item, not an empty conversation",
			doc.Items, "Unknown command: /shirabe:work-on")
	}
}

func TestUnknownCommandLinesAreReadNarrowly(t *testing.T) {
	line := func(subtype, content string) string {
		return `{"type":"system","subtype":"` + subtype + `","uuid":"s","timestamp":"2026-12-12T13:54:41.541Z","sessionId":"` + fixtureSession + `","content":"` + content + `"}` + "\n"
	}
	for _, c := range []struct {
		what   string
		record string
	}{
		{"another subtype", line("local_command", "Unknown command: /shirabe:work-on")},
		{"other informational text", line("informational", "Args from unknown skill: x")},
		{"no command after the colon", line("informational", "Unknown command: ")},
		{"a command that isn't a slash command", line("informational", "Unknown command: shirabe:work-on")},
		{"a command with spaces", line("informational", "Unknown command: /a b")},
	} {
		t.Run(c.what, func(t *testing.T) {
			src, task, _ := setupBytes(t, []byte(c.record))
			doc := src.Conversation(context.Background(), task, pagedata.ConversationWindow{})
			if len(doc.Items) != 0 {
				t.Fatalf("items = %+v, want none", doc.Items)
			}
		})
	}
}

func TestAnUnknownCommandAfterAPromptClosesItsTurn(t *testing.T) {
	record := strings.Join([]string{
		userLine("p1", `"hello"`),
		assistantLine("a1", `[{"type":"text","text":"hi"}]`),
		`{"type":"system","subtype":"informational","uuid":"s1","timestamp":"2026-12-12T13:54:41.541Z","sessionId":"` + fixtureSession + `","content":"Unknown command: /shirabe:plan"}`,
	}, "\n") + "\n"
	src, task, _ := setupBytes(t, []byte(record))
	doc := src.Conversation(context.Background(), task, pagedata.ConversationWindow{})
	var kinds []string
	for _, it := range doc.Items {
		kinds = append(kinds, it.Kind+":"+it.ID)
	}
	if strings.Join(kinds, " ") != "prompt:p1 closing:a1 unknown_command:s1" {
		t.Fatalf("items = %v, want the prompt, its closing message, then the unknown command", kinds)
	}
}
