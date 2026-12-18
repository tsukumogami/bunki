package transcript

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// askLine is an assistant line of fixtureSession calling AskUserQuestion
// with one question of the text given, plus any options.
func askLine(t *testing.T, question string, options ...string) string {
	t.Helper()
	type option struct {
		Label       string `json:"label"`
		Description string `json:"description"`
	}
	opts := []option{}
	for _, o := range options {
		opts = append(opts, option{Label: o, Description: "about " + o})
	}
	input := map[string]any{"questions": []map[string]any{{
		"question": question, "header": "Pick", "options": opts, "multiSelect": false,
	}}}
	line := map[string]any{
		"type": "assistant", "sessionId": fixtureSession,
		"message": map[string]any{"content": []map[string]any{
			{"type": "tool_use", "id": "toolu_1", "name": "AskUserQuestion", "input": input},
		}},
	}
	b, err := json.Marshal(line)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const (
	needA = "8d1f-session_a.b~c/000000000007"
	needB = "worker-2/000000000012"
)

func TestDialogTags(t *testing.T) {
	var many []string
	for i := range 20 {
		many = append(many, fmt.Sprintf("[need s%d/%012d]", i, i))
	}
	var first16 []string
	for i := range 16 {
		first16 = append(first16, fmt.Sprintf("s%d/%012d", i, i))
	}
	huge := strings.Repeat("x", MaxDialogInput) + " [need " + needA + "]"

	cases := []struct {
		name   string
		record []string
		want   []string
	}{
		{"a tagged call", []string{userL, askLine(t, "Ship it? [need "+needA+"]")}, []string{needA}},
		{"tags in the header and choices too, each once", []string{userL, askLine(t, "Which? [need "+needA+"] [need "+needA+"]", "one [need "+needB+"]")}, []string{needA, needB}},
		{"an untagged call", []string{userL, askLine(t, "Ship it?", "yes", "no")}, nil},
		{"malformed tags", []string{userL, askLine(t,
			"[need x] [need /000000000001] [need .a/000000000001] [need a/12345] [need a/0000000000001] [need a b/000000000001] [need a/00000000000a] [needa/000000000001] [need  a/000000000001] [need a/000000000001",
		)}, nil},
		{"a malformed tag beside a good one", []string{userL, askLine(t, "[need bad] [need "+needB+"]")}, []string{needB}},
		{"an unclosed tag before a good one", []string{userL, askLine(t, "[need x [need "+needB+"]")}, []string{needB}},
		{"a session id past 128 characters", []string{userL, askLine(t, "[need "+strings.Repeat("a", 129)+"/000000000001]")}, nil},
		{"more than 16 tags", []string{userL, askLine(t, strings.Join(many, " "))}, first16},
		{"an input over 64 KiB", []string{userL, askLine(t, huge)}, nil},
		{"a last line that's another tool call", []string{askLine(t, "[need "+needA+"]"), `{"type":"assistant","sessionId":"` + fixtureSession + `","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"echo [need ` + needA + `]"}}]}}`}, nil},
		{"a last line that's text", []string{askLine(t, "[need "+needA+"]"), assistantL}, nil},
		{"sidechain and system lines after the call", []string{userL, askLine(t, "[need "+needA+"]"), sideL, stopHookL, userL, bookL}, []string{needA}},
		{"another session's assistant line", []string{askLine(t, "[need "+needA+"]"), strings.Replace(askLine(t, "[need "+needB+"]"), fixtureSession, "someone-else", 1)}, nil},
		{"no assistant line", []string{userL, turnEndL}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src, task, _ := setupBytes(t, lines(c.record...))
			got, err := src.DialogTags(task)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("DialogTags = %q, want %q", got, c.want)
			}
		})
	}
}

func TestDialogTagsInputAtTheCap(t *testing.T) {
	// The input is the question call's JSON object; pad its question until
	// the object is exactly MaxDialogInput bytes.
	tag := "[need " + needA + "] "
	size := func(q string) int {
		b, _ := json.Marshal(map[string]any{"questions": []map[string]any{{"question": q, "header": "Pick", "options": []any{}, "multiSelect": false}}})
		return len(b)
	}
	q := tag + strings.Repeat("x", MaxDialogInput-size(tag))
	if size(q) != MaxDialogInput {
		t.Fatalf("input is %d bytes, want %d", size(q), MaxDialogInput)
	}
	src, task, _ := setupBytes(t, lines(askLine(t, q)))
	if got, err := src.DialogTags(task); err != nil || !slices.Equal(got, []string{needA}) {
		t.Fatalf("at the cap: DialogTags = %q, %v; want %q", got, err, needA)
	}
	src, task, _ = setupBytes(t, lines(askLine(t, q+"x")))
	if got, err := src.DialogTags(task); err != nil || got != nil {
		t.Fatalf("one byte past the cap: DialogTags = %q, %v; want none", got, err)
	}
}

func TestDialogTagsNoRecord(t *testing.T) {
	src, task, path := setupBytes(t, nil)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if got, err := src.DialogTags(task); err != nil || got != nil {
		t.Fatalf("missing record: DialogTags = %q, %v; want none", got, err)
	}
	task.Session.Agent = "codex"
	if _, err := src.DialogTags(task); err == nil {
		t.Fatal("another agent's task: no error")
	}
}
