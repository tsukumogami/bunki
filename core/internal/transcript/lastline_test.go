package transcript

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func lines(ls ...string) []byte { return []byte(strings.Join(ls, "\n") + "\n") }

const (
	userL      = `{"type":"user","sessionId":"` + fixtureSession + `","message":{"content":"secret prompt"}}`
	assistantL = `{"type":"assistant","sessionId":"` + fixtureSession + `","message":{"content":"secret reply"}}`
	stopHookL  = `{"type":"system","subtype":"stop_hook_summary","sessionId":"` + fixtureSession + `"}`
	turnEndL   = `{"type":"system","subtype":"turn_duration","sessionId":"` + fixtureSession + `","durationMs":1200}`
	sideL      = `{"type":"assistant","isSidechain":true,"sessionId":"` + fixtureSession + `","message":{"content":"x"}}`
	bookL      = `{"type":"data-flow-records","sessionId":"` + fixtureSession + `"}`
)

func TestLastTurnLine(t *testing.T) {
	cases := []struct {
		name   string
		record []byte
		want   LineKind
		ended  bool
	}{
		{"turn ended", lines(userL, assistantL, stopHookL, turnEndL, bookL, bookL), LineKind{Type: "system", Subtype: "turn_duration"}, true},
		{"mid turn", lines(userL, assistantL), LineKind{Type: "assistant"}, false},
		{"sidechain after the end", lines(userL, assistantL, turnEndL, sideL), LineKind{Type: "system", Subtype: "turn_duration"}, true},
		{"prompt after the end", lines(userL, turnEndL, userL), LineKind{Type: "user"}, false},
		{"last line still being written", append(lines(userL, assistantL), []byte(turnEndL)...), LineKind{Type: "assistant"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src, task, _ := setupBytes(t, c.record)
			got, err := src.LastTurnLine(task)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want || got.TurnEnded() != c.ended {
				t.Fatalf("LastTurnLine = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestLastTurnLineHasNothing(t *testing.T) {
	other := `{"type":"user","sessionId":"someone-else","message":{"content":"x"}}`
	for name, record := range map[string][]byte{
		"empty":           nil,
		"bookkeeping":     lines(bookL),
		"another session": lines(other, turnEndL),
	} {
		t.Run(name, func(t *testing.T) {
			src, task, _ := setupBytes(t, record)
			if _, err := src.LastTurnLine(task); !errors.Is(err, ErrNoTurnLine) {
				t.Fatalf("err = %v, want ErrNoTurnLine", err)
			}
		})
	}

	t.Run("missing", func(t *testing.T) {
		src, task, path := setupBytes(t, nil)
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if _, err := src.LastTurnLine(task); !errors.Is(err, ErrNoTurnLine) {
			t.Fatalf("err = %v, want ErrNoTurnLine", err)
		}
	})
}

func TestLastTurnLineRefusesWhatConversationRefuses(t *testing.T) {
	src, task, path := setupBytes(t, lines(turnEndL))
	outside := filepath.Join(t.TempDir(), "outside.jsonl")
	if err := os.WriteFile(outside, lines(turnEndL), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Fatal(err)
	}
	if _, err := src.LastTurnLine(task); err == nil || errors.Is(err, ErrNoTurnLine) {
		t.Fatalf("err = %v, want a refusal of the symlink", err)
	}

	task.Session.Agent = "codex"
	if _, err := src.LastTurnLine(task); err == nil {
		t.Fatal("another agent's task read a record")
	}
}
