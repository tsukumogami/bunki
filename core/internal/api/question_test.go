package api

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// The document carries the question beside the hand-off notice. Only a read that
// says the page draws questions counts as an open conversation, with or without a
// window the page holds, and never one of earlier messages.
func TestConversationQuestion(t *testing.T) {
	reqs := &requests{}
	srv := testServer(nil, &source{}, &conversations{}, nil)
	srv.SetRequests(reqs)
	srv.SetMarks(waitingMarker{})
	read := func(query string) pagedata.Conversation {
		t.Helper()
		rec := get(t, srv.Handler(), "GET", "/api/tasks/d1/conversation"+query, nil)
		var doc pagedata.Conversation
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	if doc := read(""); doc.Question != nil || doc.Notice == nil {
		t.Fatalf("with none: question %+v, notice %+v", doc.Question, doc.Notice)
	}
	reqs.question = &pagedata.Question{ID: "q1"}
	if doc := read(""); doc.Question == nil || doc.Question.ID != "q1" || doc.Notice == nil {
		t.Fatalf("held: question %+v, notice %+v", doc.Question, doc.Notice)
	}
	reqs.question = &pagedata.Question{ID: "q1", AnswerInSession: pagedata.QuestionForRecord}
	if doc := read(""); doc.Question == nil || doc.Question.AnswerInSession != pagedata.QuestionForRecord || doc.Notice == nil {
		t.Fatalf("for a record: question %+v, notice %+v", doc.Question, doc.Notice)
	}
	read("?before=10&questions=1")
	if len(reqs.viewed) != 0 {
		t.Fatalf("viewed %v by a read of earlier messages", reqs.viewed)
	}
	for _, query := range []string{"", "?questions=", "?questions=0", "?questions=true", "?from=0", "?from=0&questions=", "?from=0&questions=0", "?from=0&questions=true"} {
		read(query)
		if len(reqs.viewed) != 0 {
			t.Fatalf("%s: a question is held whenever any bunki page reads the conversation, though this one can't draw it", query)
		}
	}
	for _, query := range []string{"?questions=1", "?from=0&questions=1"} {
		reqs.viewed = nil
		read(query)
		if !reflect.DeepEqual(reqs.viewed, []string{"d1 s1"}) {
			t.Fatalf("%s: viewed %v, want d1 s1 once", query, reqs.viewed)
		}
	}
}

func TestAnswerQuestionRoute(t *testing.T) {
	long := strings.Repeat("é", maxTyped)
	for _, c := range []struct {
		name, body, outcome string
		code                int
		want                string
		picks               []permreq.Pick
	}{
		{"picks", `{"answer":"choose","picks":[{"question":0,"options":[1]},{"question":1,"options":[],"text":"mine"}]}`, "", 200, `{"applied":true}`,
			[]permreq.Pick{{Question: 0, Options: []int{1}}, {Question: 1, Text: "mine"}}},
		{"the longest text", `{"answer":"choose","picks":[{"question":0,"text":"` + long + `"}]}`, "", 200, `{"applied":true}`, []permreq.Pick{{Text: long}}},
		{"a longer text", `{"answer":"choose","picks":[{"question":0,"text":"` + long + `x"}]}`, "", 400, "", nil},
		{"a pick naming no question", `{"answer":"choose","picks":[{"options":[1]}]}`, "", 400, "", nil},
		{"a pick with a null question", `{"answer":"choose","picks":[{"question":null,"options":[1]}]}`, "", 400, "", nil},
		{"a pick with a null option", `{"answer":"choose","picks":[{"question":0,"options":[null]}]}`, "", 400, "", nil},
		{"a body past the limit", `{"answer":"choose","picks":[],"x":"` + strings.Repeat("x", maxChooseBody) + `"}`, "", 400, "", nil},
		{"picks that aren't an answer", `{"answer":"choose"}`, permreq.AnswerNotChosen, 409, `{"applied":false,"reason":"not_chosen"}`, nil},
		{"one that ended", `{"answer":"choose","picks":[{"question":0,"options":[0]}]}`, permreq.AnswerEnded, 409, `{"applied":false,"reason":"ended"}`,
			[]permreq.Pick{{Options: []int{0}}}},
		{"an allow with picks", `{"answer":"allow","picks":[{"question":0,"options":[0]}]}`, "", 400, "", nil},
		{"a long allow", `{"answer":"allow","x":"` + strings.Repeat("x", maxAnswerBody) + `"}`, "", 400, "", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			reqs := &requests{outcome: c.outcome}
			srv := testServer(nil, &source{}, &conversations{}, nil)
			srv.SetRequests(reqs)
			rec := send(t, srv.Handler(), "POST", "/api/tasks/d1/requests/q1", c.body, acting)
			if rec.Code != c.code || c.want != "" && strings.TrimSpace(rec.Body.String()) != c.want {
				t.Fatalf("= %d %s, want %d %s", rec.Code, rec.Body.String(), c.code, c.want)
			}
			if c.code == 400 {
				if len(reqs.picks) != 0 || len(reqs.applied) != 0 {
					t.Fatalf("a refused body reached the table: %v %v", reqs.picks, reqs.applied)
				}
				return
			}
			if len(reqs.picks) != 1 || !reflect.DeepEqual(reqs.picks[0], c.picks) {
				t.Fatalf("the table got %+v, want %+v", reqs.picks, c.picks)
			}
		})
	}
}
