package conversation

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// A run of calls split by a permission request gives each side its own calls,
// in order, with none lost or listed twice, and each side has its own limit.
func TestPartsListTheirOwnCalls(t *testing.T) {
	const session = "0f8fad5b-d9cb-469f-a165-70867728950e"
	at := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	line := func(typ, id, content string) string {
		return fmt.Sprintf(`{"type":%q,"uuid":%q,"sessionId":%q,"timestamp":%q,"message":{"content":%s}}`+"\n", typ, id, session, at.Format(time.RFC3339), content)
	}
	var record strings.Builder
	record.WriteString(line("user", "p1", `"Go."`))
	for i := range 208 {
		record.WriteString(line("assistant", fmt.Sprintf("l%d", i), fmt.Sprintf(`[{"type":"tool_use","id":"c%d","name":"Bash","input":{"command":"x","description":"call %d"}}]`, i, i)))
	}
	record.WriteString(line("user", "r1", `[{"type":"tool_result","tool_use_id":"c1","is_error":true,"content":"no"}]`))
	cut := record.Len()
	record.WriteString(line("assistant", "t1", `[{"type":"text","text":"More."}]`))
	record.WriteString(line("user", "r2", `[{"type":"tool_result","tool_use_id":"c2","content":"yes"}]`))

	home, instance := t.TempDir(), filepath.Join(t.TempDir(), "inst")
	path := transcript.RecordPath(home, instance, session)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(record.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	src := transcript.Source{Home: home}
	task := tasks.Task{Session: tasks.Session{SessionID: session, InstancePath: instance, Agent: "claude"}}
	request := pagedata.Item{ID: "l", Kind: pagedata.KindPermission, Tool: "Bash", Time: at.Format(time.RFC3339Nano)}

	for name, w := range map[string]pagedata.ConversationWindow{
		"the latest part":  {},
		"an earlier part":  {Mode: pagedata.WindowBefore, At: int64(cut)},
		"the whole record": {Mode: pagedata.WindowFrom},
	} {
		t.Run(name, func(t *testing.T) {
			doc, calls := src.ConversationWithCalls(t.Context(), task, w)
			if len(doc.Items) < 2 || doc.Items[1].Calls != 208 || doc.Items[1].More != 8 {
				t.Fatalf("the items are %+v", doc.Items)
			}
			// The request was for the fourth call, the only one of its input.
			calls[3].Input = "asked"
			asked := map[string]permreq.Asked{"l": {At: at, Input: "asked"}}
			got := placeLines(doc.Items, []pagedata.Item{request}, calls, asked)
			first, second := got[1], got[3]
			if got[2].ID != "l" || first.Calls != 4 || first.More != 0 || second.Calls != 204 || second.More != 4 {
				t.Fatalf("the parts count %d and %d calls, with %d and %d more", first.Calls, second.Calls, first.More, second.More)
			}
			var words, want []string
			for i, c := range append(first.List, second.List...) {
				words = append(words, c.About)
				if i >= 4 {
					i += 4
				}
				want = append(want, fmt.Sprintf("call %d", i))
			}
			if len(words) != 204 || !reflect.DeepEqual(words, want) {
				t.Errorf("the parts list %d calls: %q", len(words), words)
			}
			if a, b, c := first.List[0].State, first.List[1].State, first.List[2].State; a != "running" || b != "failed" || c != "done" {
				t.Errorf("the first calls are %s, %s and %s", a, b, c)
			}
		})
	}
}
