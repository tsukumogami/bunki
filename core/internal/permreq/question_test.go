package permreq

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

const (
	whichDatabase = "Which database should this use?"
	whichChecks   = "Which checks should run?"
)

// question waits for the session's question.
func (s *stage) question(t *testing.T) *pagedata.Question {
	t.Helper()
	var q *pagedata.Question
	until(t, "a question", func() bool { q = s.h.Question("d1"); return q != nil })
	return q
}

// chose is what the scripted child read back as chosen, or nil when it was
// given no answer. Call it once the process has ended.
func (s *stage) chose(t *testing.T) map[string]string {
	t.Helper()
	b, err := os.ReadFile(s.log)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	for l := range bytes.Lines(b) {
		var c struct{ Chosen map[string]string }
		if json.Unmarshal(l, &c) == nil && c.Chosen != nil {
			if got != nil {
				t.Error("the session read two answers")
			}
			got = c.Chosen
		}
	}
	return got
}

// Every way a question can end, with the scripted child as the session: what it
// reads back as chosen, whose word the reply says it is, and what the line says.
func TestHostedQuestionEndings(t *testing.T) {
	t.Parallel()
	answer := func(picks ...Pick) func(*testing.T, *stage) {
		return func(t *testing.T, s *stage) {
			if got := s.h.AnswerQuestion(t.Context(), "d1", s.question(t).ID, picks); got != "" {
				t.Errorf("the click gave %q", got)
			}
		}
	}
	for _, tc := range []struct {
		name, message string
		act           func(*testing.T, *stage)
		chosen        map[string]string // nil when no answer may reach the session
		outcome       string
		reason        Why
		label         string // of the reply; "" for no reply
		told          string // part of a deny's message
	}{
		{"an option", "question", answer(Pick{Options: []int{1}}),
			map[string]string{whichDatabase: "Postgres"}, "answered", "", "user_temporary", ""},
		{"a text", "question", answer(Pick{Text: "DuckDB, if it's there"}),
			map[string]string{whichDatabase: "DuckDB, if it's there"}, "answered", "", "user_temporary", ""},
		{"two questions", "questions", answer(Pick{Question: 1, Options: []int{2, 0}, Text: "and the docs"}, Pick{Options: []int{0}}),
			map[string]string{whichDatabase: "SQLite", whichChecks: "Lint, Race, and the docs"}, "answered", "", "user_temporary", ""},
		{"one of two", "questions", answer(Pick{Question: 1, Options: []int{1}}),
			map[string]string{whichChecks: "Unit"}, "answered", "", "user_temporary", ""},
		{"closed", "question", func(t *testing.T, s *stage) {
			if got := s.h.ApplyAnswer(t.Context(), "d1", s.question(t).ID, false, ""); got != "" {
				t.Errorf("the click gave %q", got)
			}
		}, nil, "dismissed", "", "user_reject", DismissMessage},
		{"not open", "question", func(t *testing.T, s *stage) {
			s.h.Viewed("w", "d1", false)
			until(t, "the question", func() bool { return len(openIDs(s.h, "d1")) == 1 })
			if s.h.Question("d1") != nil {
				t.Error("a question nobody could see is shown")
			}
			s.clock.advance(NotOpenWait)
		}, nil, "refused", "not_open", "config", "Nobody had"},
		{"left", "question", func(t *testing.T, s *stage) {
			s.question(t)
			s.h.Viewed("w", "d1", false)
			s.clock.advance(LeftWait)
		}, nil, "refused", "left", "config", "The person left"},
		{"nobody answers", "question", func(t *testing.T, s *stage) {
			s.question(t)
			s.clock.advance(AnswerWait)
		}, nil, "refused", "no_answer", "config", "Nobody answered"},
		{"stopped", "question", func(t *testing.T, s *stage) {
			s.question(t)
			s.h.Refuse("d1", WhyStopped, true)
		}, nil, "refused", "stopped", "config", "stopped or ended"},
		{"not in the documented shape", "bad question", func(*testing.T, *stage) {},
			nil, "refused", "cannot_show", "config", "couldn't show"},
		{"the process is gone", "question", func(t *testing.T, s *stage) {
			s.question(t)
			if err := s.c.EndNow(context.Background()); err != nil {
				t.Fatal(err)
			}
		}, nil, "refused", "exited", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t)
			if tc.name != "not open" {
				s.h.Viewed("w", "d1", true)
			}
			s.send(t, tc.message)
			tc.act(t, s)
			if l := s.line(t); l.Outcome != tc.outcome || l.Reason != tc.reason || l.Tool != "AskUserQuestion" {
				t.Errorf("the line is %+v, want %s %s", l, tc.outcome, tc.reason)
			}
			asked := map[string]string{"question": whichDatabase, "questions": whichDatabase + "\n" + whichChecks}[tc.message]
			if items := s.h.Lines("d1"); len(items) != 1 || items[0].Text != asked || items[0].Outcome != tc.outcome {
				t.Errorf("the conversation says %+v, want the text %q", items, asked)
			}
			if s.h.Question("d1") != nil {
				t.Error("the question is still shown")
			}
			replies := s.replies(t)
			if got := s.chose(t); !reflect.DeepEqual(got, tc.chosen) {
				t.Errorf("the session read %q as chosen, want %q", got, tc.chosen)
			}
			if tc.label == "" {
				if len(replies) != 0 {
					t.Errorf("the session read %v", replies)
				}
				return
			}
			if len(replies) != 1 {
				t.Fatalf("the session read %v, want one reply", replies)
			}
			for _, r := range replies {
				told, _ := r["message"].(string)
				if (r["behavior"] == "allow") != (tc.chosen != nil) || r["decisionClassification"] != tc.label || !strings.Contains(told, tc.told) {
					t.Errorf("the session read %v", r)
				}
				if _, input := r["updatedInput"]; input != (tc.chosen != nil) {
					t.Errorf("a reply with no answer holds an input: %v", r)
				}
			}
		})
	}
}

const twoQuestions = `{"questions":[
	{"question":"One?","header":"1","options":[{"label":"a"},{"label":"b"}]},
	{"question":"Two?","header":"2","multiSelect":true,"options":[{"label":"a"},{"label":"b"},{"label":"c"}]}]}`

// askQuestion puts a question to an Answerer as child does and returns once
// it's held.
func askQuestion(t *testing.T, h *Hosted, answer child.Answerer, input string) asking {
	t.Helper()
	return ask(t, h, "d1", func(ctx context.Context, req child.Request) child.Answer {
		req.Question = true
		return answer(ctx, req)
	}, "AskUserQuestion", input)
}

// A question and a permission request open together: each has its own place on
// the page, and neither takes the other's click.
func TestHostedQuestionBesideCard(t *testing.T) {
	t.Parallel()
	h, clock := hosted()
	h.Viewed("w", "d1", true)
	answer := h.Answerer("d1", nil)
	q := askQuestion(t, h, answer, twoQuestions)
	c := ask(t, h, "d1", answer, "Bash", ls)
	question, card := h.Question("d1"), h.Card("d1")
	if question == nil || card == nil || question.ID == card.ID || card.Tool != "Bash" || h.Changes() != 2 {
		t.Fatalf("the question is %+v and the card %+v", question, card)
	}
	if got := h.ApplyAnswer(t.Context(), "d1", question.ID, true, ""); got != AnswerNotChosen {
		t.Errorf("allowing a question gave %q", got)
	}
	if got := h.AnswerQuestion(t.Context(), "d1", card.ID, []Pick{{Options: []int{0}}}); got != AnswerNotChosen {
		t.Errorf("answering a permission request gave %q", got)
	}
	if got := h.AnswerQuestion(t.Context(), "d1", question.ID, nil); got != AnswerNotChosen {
		t.Errorf("answering with nothing gave %q", got)
	}
	if len(openIDs(h, "d1")) != 2 || len(h.Lines("d1")) != 0 || h.Changes() != 2 {
		t.Fatal("a click that answered nothing ended one")
	}
	if got := h.AnswerQuestion(t.Context(), "d1", question.ID, []Pick{{Options: []int{0}}}); got != "" {
		t.Errorf("the answer gave %q", got)
	}
	if a := q.get(t); !a.Allow || !a.ByPerson || a.Input != nil || !reflect.DeepEqual(a.Answers, map[string]string{"One?": "a"}) {
		t.Errorf("answered %+v", a)
	}
	if got := h.AnswerQuestion(t.Context(), "d1", question.ID, []Pick{{Options: []int{1}}}); got != AnswerEnded {
		t.Errorf("a second answer gave %q", got)
	}
	if got := h.ApplyAnswer(t.Context(), "d1", card.ID, true, ""); got != "" {
		t.Errorf("the allow gave %q", got)
	}
	if a := c.get(t); !a.Allow || a.Answers != nil {
		t.Errorf("answered %+v", a)
	}

	// Nothing looked at the clock before the click, as after a sleep.
	h.check = AnswerWait * 10
	late := askQuestion(t, h, answer, twoQuestions)
	id := h.Question("d1").ID
	clock.advance(AnswerWait)
	if got := h.AnswerQuestion(t.Context(), "d1", id, []Pick{{Options: []int{0}}}); got != AnswerEnded {
		t.Errorf("an answer after the limit gave %q", got)
	}
	if a := late.get(t); a.Allow || a.ByPerson || a.Answers != nil {
		t.Errorf("answered %+v", a)
	}
	if got := h.AnswerQuestion(t.Context(), "nobody", id, nil); got != AnswerEnded {
		t.Errorf("an answer for no session gave %q", got)
	}
}

// The page gets every text whole, with its invisible characters escaped, and
// the answer goes back in the agent's own characters.
func TestQuestionShown(t *testing.T) {
	t.Parallel()
	h, _ := hosted()
	h.Viewed("w", "d1", true)
	long := strings.Repeat("z", 3000)
	a := askQuestion(t, h, h.Answerer("d1", nil),
		`{"questions":[{"question":"Which\u202e?","header":"H\u200b","multiSelect":true,"options":[{"label":"a\u00a0b","description":"`+long+`","preview":"p\u202e"}]}],"metadata":{"source":"x"}}`)
	got := h.Question("d1")
	want := &pagedata.Question{ID: got.ID, RaisedAt: "2026-01-02T03:04:05Z", Questions: []pagedata.QuestionPart{{
		Header: `H\u200b`, Text: `Which\u202e?`, Multiple: true,
		Options: []pagedata.QuestionOption{{Label: `a\u00a0b`, Description: long, Preview: `p\u202e`}},
	}}}
	if got.ID == "" || !reflect.DeepEqual(got, want) {
		t.Errorf("the page gets %+v, want %+v", got, want)
	}
	h.AnswerQuestion(t.Context(), "d1", got.ID, []Pick{{Options: []int{0}}})
	if got := a.get(t).Answers; !reflect.DeepEqual(got, map[string]string{"Which\u202e?": "a\u00a0b"}) {
		t.Errorf("answered %q", got)
	}
}

func TestReadQuestions(t *testing.T) {
	t.Parallel()
	one := func(q string) string { return `{"questions":[` + q + `]}` }
	const ab = `"options":[{"label":"a"},{"label":"b"}]`
	for _, tc := range []struct {
		name, input string
		want        bool
	}{
		{"two questions", twoQuestions, true},
		{"fields it doesn't know", `{"metadata":{"x":[1,null,"y"]},"questions":[{"question":"Q?","new":1,` + ab + `}]}`, true},
		{"nothing", ``, false},
		{"no object", `[]`, false},
		{"null", `null`, false},
		{"no questions", `{}`, false},
		{"an empty list", `{"questions":[]}`, false},
		{"questions that aren't objects", one(`"Which one?"`), false},
		{"a null question", one(`null`), false},
		{"no text", one(`{` + ab + `}`), false},
		{"a blank text", one(`{"question":" ",` + ab + `}`), false},
		{"a text that isn't one", one(`{"question":1,` + ab + `}`), false},
		{"half a character", one(`{"question":"Q\ud800?",` + ab + `}`), false},
		{"no options", one(`{"question":"Q?"}`), false},
		{"an empty list of options", one(`{"question":"Q?","options":[]}`), false},
		{"options that aren't objects", one(`{"question":"Q?","options":["a","b"]}`), false},
		{"an option with no label", one(`{"question":"Q?","options":[{"description":"a"}]}`), false},
		{"a multiSelect that isn't a boolean", one(`{"question":"Q?","multiSelect":"yes",` + ab + `}`), false},
		{"the same text twice", one(`{"question":"Q?",` + ab + `},{"question":"Q?",` + ab + `}`), false},
		{"the same label twice", one(`{"question":"Q?","options":[{"label":"a","description":"1"},{"label":"a","description":"2"}]}`), false},
		{"labels that differ in the space inside", one(`{"question":"Q?","options":[{"label":"a b"},{"label":"a \n b"}]}`), false},
		{"labels that share their letters", one(`{"question":"Q?","options":[{"label":"a b"},{"label":"ab"}]}`), true},
		{"labels a space apart", one(`{"question":"Q?","options":[{"label":"a"},{"label":"a "}]}`), false},
		{"a label that spells out another's escape", one(`{"question":"Q?","options":[{"label":"a\u200b"},{"label":"a\\u200b"}]}`), false},
		{"two spellings of a key", `{"questions":[{"question":"Q?",` + ab + `}],"Questions":[]}`, false},
		{"the same in a question", one(`{"question":"Q?","Question":"R?",` + ab + `}`), false},
		{"the same in an option", one(`{"question":"Q?","options":[{"label":"a","LABEL":"b"}]}`), false},
		{"another spelling alone", one(`{"Question":"Q?",` + ab + `}`), false},
		{"64 KiB", one(`{"question":"Q?",`+ab+`}`) + strings.Repeat(" ", maxQuestionInput-len(one(`{"question":"Q?",`+ab+`}`))), true},
		{"a byte more", one(`{"question":"Q?",`+ab+`}`) + strings.Repeat(" ", maxQuestionInput+1-len(one(`{"question":"Q?",`+ab+`}`))), false},
	} {
		if qs, got := readQuestions(json.RawMessage(tc.input)); got != tc.want || got != (qs != nil) {
			t.Errorf("%s: %v with %+v, want %v", tc.name, got, qs, tc.want)
		}
	}
}

func TestChosen(t *testing.T) {
	t.Parallel()
	qs, ok := readQuestions(json.RawMessage(twoQuestions))
	if !ok {
		t.Fatal("the questions can't be read")
	}
	for _, tc := range []struct {
		name  string
		picks []Pick
		want  map[string]string
	}{
		{"an option", []Pick{{Options: []int{1}}}, map[string]string{"One?": "b"}},
		{"an option and a blank text", []Pick{{Options: []int{1}, Text: " \n"}}, map[string]string{"One?": "b"}},
		{"a text as it was typed", []Pick{{Text: " c "}}, map[string]string{"One?": " c "}},
		{"several, in the agent's order", []Pick{{Question: 1, Options: []int{2, 0}}}, map[string]string{"Two?": "a, c"}},
		{"both", []Pick{{Question: 1, Text: "d"}, {Options: []int{0}}}, map[string]string{"One?": "a", "Two?": "d"}},
		{"nothing", nil, nil},
		{"no option and no text", []Pick{{}}, nil},
		{"only a blank text", []Pick{{Text: " \n"}}, nil},
		{"only invisible characters", []Pick{{Text: "\u200b \u2060"}}, nil},
		{"a text with an invisible character", []Pick{{Text: "c\u200b"}}, map[string]string{"One?": "c\u200b"}},
		{"an answer beside an empty one", []Pick{{Options: []int{0}}, {Question: 1}}, nil},
		{"two options for a single choice", []Pick{{Options: []int{0, 1}}}, nil},
		{"an option and a text for a single choice", []Pick{{Options: []int{0}, Text: "c"}}, nil},
		{"the same option twice", []Pick{{Question: 1, Options: []int{0, 0}}}, nil},
		{"an option that isn't there", []Pick{{Options: []int{2}}}, nil},
		{"an option before the first", []Pick{{Options: []int{-1}}}, nil},
		{"one there and one not", []Pick{{Question: 1, Options: []int{0, 3}}}, nil},
		{"a question that isn't there", []Pick{{Question: 2, Options: []int{0}}}, nil},
		{"a question before the first", []Pick{{Question: -1, Options: []int{0}}}, nil},
		{"the same question twice", []Pick{{Options: []int{0}}, {Options: []int{1}}}, nil},
	} {
		if got := chosen(qs, tc.picks); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s gave %q, want %q", tc.name, got, tc.want)
		}
	}
	if got := chosen(nil, []Pick{{Options: []int{0}}}); got != nil {
		t.Errorf("a pick for a permission request gave %q", got)
	}
}
