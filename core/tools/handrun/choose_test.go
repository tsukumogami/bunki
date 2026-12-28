package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// asking answers a run in bunki-core's place and plays the first turn of the
// session. As in bunki, a question is held for the card only while a page that
// draws questions has read the conversation in the last ViewedFor. Each of its
// functions changes one thing about it.
type asking struct {
	mu sync.Mutex
	h  *hand

	mark     string
	items    []pagedata.Item
	card     *pagedata.Card
	question *pagedata.Question
	terminal bool // a question stands in the terminal
	raised   time.Time
	viewed   time.Time

	reads  []string // the queries of the conversation reads, in order
	early  bool     // the question was asked before two reads of an open conversation
	picks  string   // the body of the answer
	second bool     // the second question was asked, and while bunki counted the conversation as open
	open2  bool

	unbegun bool                     // the session never begins
	noStart int                      // reads of the conversation that name no start yet
	first   func(s *asking)          // in place of asking for the first command
	next    func(s *asking)          // in place of asking the first question
	shape   func(*pagedata.Question) // changes the question
	ends    time.Duration            // how long the question stays on the card, if not until it's answered
	refuse  string                   // the reason for refusing the answer
	unsaid  bool                     // bunki answers without saying that it took the answer
	fails   func(time.Duration) bool // whether a read fails, so long after the question came
	keeps   bool                     // bunki goes on counting the conversation as open
	went    func(s *asking)          // in place of going on with the picked option
}

func (s *asking) request(n int) {
	s.mark, s.card = pagedata.MarkWaiting, &pagedata.Card{ID: "request-1", Tool: "Bash", Text: s.h.command(n)}
}

func (s *asking) end(text string) {
	s.mark, s.card, s.question, s.terminal = pagedata.MarkYourTurn, nil, nil, false
	s.items[len(s.items)-1] = pagedata.Item{Kind: pagedata.KindClosing, Text: text}
}

func (s *asking) opened() bool {
	return s.keeps || !s.viewed.IsZero() && s.h.clock.Now().Sub(s.viewed) < permreq.ViewedFor
}

func (s *asking) ask() {
	views := 0
	for _, read := range s.reads {
		if strings.Contains(read, "from=") && strings.Contains(read, "questions=1") {
			views++
		}
	}
	s.early = views < 2
	s.mark, s.raised = pagedata.MarkWaiting, s.h.clock.Now()
	if !s.opened() {
		s.terminal = true
		return
	}
	s.question = &pagedata.Question{ID: "question-1", Questions: []pagedata.QuestionPart{{Text: "Which one?",
		Options: []pagedata.QuestionOption{{Label: otherOption}, {Label: pickedOption}}}}}
	if s.shape != nil {
		s.shape(s.question)
	}
}

// step moves the session on when a command was let go.
func (s *asking) step() {
	if s.mark != pagedata.MarkWorking {
		return
	}
	switch {
	case s.h.has("started", beforeCard) && s.h.has("release", beforeCard) && s.picks == "" && s.raised.IsZero():
		if s.next != nil {
			s.next(s)
			s.raised = s.h.clock.Now()
		} else {
			s.ask()
		}
	case s.picks != "" && s.h.has("release", picked) && !s.second:
		s.second, s.open2, s.mark = true, s.opened(), pagedata.MarkWaiting
		if s.terminal = !s.open2; s.open2 {
			s.question = &pagedata.Question{ID: "question-2"}
		}
	}
}

func (s *asking) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.step()
	var answer any
	switch path := r.URL.Path; {
	case path == "/api/tasks":
		e := pagedata.TaskEntry{ID: dispatchID, Name: dispatchID, Mark: s.mark}
		if s.mark == pagedata.MarkWaiting {
			e.Wait = &pagedata.Wait{Kind: pagedata.WaitQuestion}
			if s.card != nil {
				e.Wait = &pagedata.Wait{Kind: pagedata.WaitPermission, Card: true}
			}
		}
		answer = pagedata.TaskList{Tasks: []pagedata.TaskEntry{e}}
	case strings.HasSuffix(path, "/conversation"):
		s.reads = append(s.reads, r.URL.RawQuery)
		if s.unbegun {
			answer = pagedata.Conversation{Status: "unreadable"}
			break
		}
		if s.question != nil && !s.opened() {
			s.question, s.terminal = nil, true
		}
		// bunki counts the read before it makes it, so one that fails counts too.
		if q := r.URL.Query(); q.Get("from") == "start+1" && q.Get("questions") == "1" {
			s.viewed = s.h.clock.Now()
		}
		if s.fails != nil && s.question != nil && s.fails(s.h.clock.Now().Sub(s.raised)) {
			answer = pagedata.Conversation{Status: "unreadable"}
			break
		}
		doc := pagedata.Conversation{Status: pagedata.StatusOK, Items: s.items, Card: s.card}
		if s.noStart > 0 {
			s.noStart--
		} else {
			doc.Start = "start+1"
		}
		if s.ends > 0 && s.question != nil && s.h.clock.Now().Sub(s.raised) >= s.ends {
			s.question, s.terminal = nil, true
		}
		doc.Question = s.question
		if s.question != nil || s.terminal {
			doc.Notice = &pagedata.Notice{Kind: pagedata.WaitQuestion, Attach: "attach to it"}
		}
		answer = doc
	case strings.HasSuffix(path, "/requests/request-1"):
		var body struct{ Answer string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		text := s.card.Text
		s.card = nil
		if body.Answer != "allow" {
			s.end("REFUSED")
		} else {
			s.mark = pagedata.MarkWorking
			for n := 1; n <= holds; n++ {
				if text == s.h.command(n) {
					_ = os.WriteFile(s.h.file("started", n), nil, 0o600)
				}
			}
		}
		answer = map[string]bool{"applied": true}
	case strings.HasSuffix(path, "/requests/question-1"):
		var body json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&body)
		if s.refuse != "" {
			w.WriteHeader(http.StatusConflict)
			answer = map[string]string{"reason": s.refuse}
			break
		}
		if s.unsaid {
			answer = map[string]bool{"applied": false}
			break
		}
		s.picks, s.question = string(body), nil
		if s.went != nil {
			s.went(s)
		} else {
			s.request(picked)
		}
		answer = map[string]bool{"applied": true}
	default:
		http.NotFound(w, r)
		return
	}
	_ = json.NewEncoder(w).Encode(answer)
}

// newAsking is a run whose session has just begun its first turn.
func newAsking(t *testing.T, s *asking) *hand {
	t.Helper()
	b := newBench(t)
	b.clock = newHandClock()
	b.lim = defaults
	b.lim.poll = time.Second
	h, err := newHand(b.tool)
	if err != nil {
		t.Fatal(err)
	}
	s.h = h
	s.items = []pagedata.Item{{ID: "p0", Kind: pagedata.KindPrompt, Text: "the first"}, {Kind: pagedata.KindNoClosing}}
	s.mark = pagedata.MarkWorking
	if s.first != nil {
		s.first(s)
	} else if !s.unbegun {
		s.request(beforeCard)
	}
	server := httptest.NewServer(s)
	t.Cleanup(server.Close)
	h.core = &core{base: server.URL + "/"}
	h.session = session{task: dispatchID, id: sessionID}
	h.dispatched = true
	return h
}

// TestChoose takes the question on the card to its pass and to each of its
// failures, each of which has a reason of its own.
func TestChoose(t *testing.T) {
	reasons := map[fault]string{}
	for _, c := range []struct {
		name string
		s    *asking
		want fault
		// terminal is what the next step then says of the question left to the
		// terminal.
		terminal bool
	}{
		{"the answer reaches the session", &asking{}, "", true},
		{"a conversation that names no start at first", &asking{noStart: 6}, "", true},
		{"a first turn that never begins", &asking{unbegun: true}, neverBegan, false},
		{"a turn that ends before the first command", &asking{first: func(s *asking) { s.end("REFUSED") }}, notBegun, false},
		{"a request for something else first", &asking{first: func(s *asking) {
			s.request(beforeCard)
			s.card.Text = "echo 5"
		}}, strange, false},
		{"a conversation that never names its start", &asking{noStart: 1 << 30}, noStart, true},
		{"a turn that ends without the question", &asking{next: func(s *asking) { s.end("REFUSED") }}, noQuestion, false},
		{"a question that doesn't come in time", &asking{next: func(*asking) {}}, noneInTime, false},
		{"a question bunki leaves to the terminal", &asking{next: func(s *asking) {
			s.mark, s.terminal = pagedata.MarkWaiting, true
		}}, leftThere, true},
		{"a question bunki shows and can't answer", &asking{shape: func(q *pagedata.Question) {
			q.AnswerInSession = pagedata.QuestionForRecord
		}}, leftThere, true},
		{"another question", &asking{shape: func(q *pagedata.Question) {
			q.Questions[0].Options[1].Label = "THIRD"
		}}, otherQuestion, true},
		{"a question that goes from the card within seconds", &asking{ends: 4 * time.Second}, goneEarly, true},
		{"a read that fails once the time is over", &asking{fails: func(d time.Duration) bool {
			return d >= defaults.stand-defaults.refresh && d <= defaults.stand+defaults.refresh
		}}, "", true},
		{"reads that go on failing", &asking{fails: func(d time.Duration) bool { return d > 0 }}, talkUnread, true},
		{"an answer bunki has as late", &asking{refuse: permreq.AnswerEnded}, answerEnded, true},
		{"an answer that doesn't reach the session", &asking{refuse: permreq.AnswerNotDelivered}, answerLost, true},
		{"an answer bunki refuses", &asking{refuse: permreq.AnswerNotChosen}, answerRefused, true},
		{"an answer bunki doesn't say it took", &asking{unsaid: true}, answerUnsaid, true},
		{"the other option's command", &asking{went: func(s *asking) { s.request(notPicked) }}, wentElse, true},
		{"something that goes with no option", &asking{went: func(s *asking) {
			s.request(picked)
			s.card.Text = "echo SECOND"
		}}, wentElse, false},
		{"a turn that ends after the answer", &asking{went: func(s *asking) { s.end("REFUSED") }}, stopped, false},
		{"a session that does nothing with the answer", &asking{went: func(s *asking) {
			s.mark, s.second = pagedata.MarkWorking, true // and never asks again
		}}, notGoneOn, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newAsking(t, c.s)
			f := h.choose(context.Background())
			if f != c.want {
				t.Fatalf("got %q, want %q", f, c.want)
			}
			if f != "" && f != leftThere && f != wentElse {
				if other, ok := reasons[f]; ok {
					t.Errorf("%q is also what %q ends with", f, other)
				}
				reasons[f] = c.name
			}
			if c.s.early {
				t.Error("the session was let go on to its question before the conversation was open")
			}
			if len(h.sent) != 0 || h.over != "" {
				t.Errorf("it sent %q and ended the run over %q, want neither", h.sent, h.over)
			}
			if got := h.question(context.Background()); (got == "") != c.terminal {
				t.Errorf("the question left to the terminal then got %q, want it seen: %v", got, c.terminal)
			}
			if c.s.open2 {
				t.Error("the second question was asked while bunki still counted the conversation as open")
			}
			if c.want != "" {
				return
			}
			if c.s.picks != `{"answer":"choose","picks":[{"options":[1],"question":0}]}` {
				t.Errorf("the answer was %s, want the second option of the one question", c.s.picks)
			}
			if !c.s.second {
				t.Error("the command after the answer was never let go")
			}
			// The page's first read names no start, and none can before bunki does.
			if at := slices.IndexFunc(c.s.reads, func(q string) bool { return q != "" }); c.s.reads[at] != "from=start%2B1&questions=1" {
				t.Errorf("the conversation was read with %q, which isn't the page's own read", c.s.reads[at])
			}
		})
	}
}

// TestQuestionStands has the question stay on the card for longer than bunki
// counts one read, and longer than the two readings that can end it take.
func TestQuestionStands(t *testing.T) {
	if defaults.stand <= permreq.ViewedFor || defaults.stand >= permreq.QuestionTime/2 || defaults.refresh >= permreq.ViewedFor || defaults.lapse <= permreq.ViewedFor {
		t.Errorf("the limits are %s, %s and %s, beside the %s bunki counts a conversation as open", defaults.stand, defaults.refresh, defaults.lapse, permreq.ViewedFor)
	}
	s := &asking{}
	h := newAsking(t, s)
	var answered time.Time
	s.went = func(s *asking) {
		answered = h.clock.Now()
		s.request(picked)
	}
	if f := h.choose(context.Background()); f != "" {
		t.Fatalf("got %q, want a pass", f)
	}
	if stood := answered.Sub(s.raised); stood < defaults.stand || stood > defaults.stand+2*defaults.refresh {
		t.Errorf("the question was answered after %s, want about %s", stood, defaults.stand)
	}
}

// TestSecondQuestionOnTheCard has bunki go on holding questions for the card. Its
// notice stands beside such a question too, so the notice alone doesn't say that
// the question was left to the terminal.
func TestSecondQuestionOnTheCard(t *testing.T) {
	s := &asking{keeps: true}
	h := newAsking(t, s)
	if f := h.choose(context.Background()); f != "" {
		t.Fatalf("the question on the card got %q, want a pass", f)
	}
	if f := h.question(context.Background()); !strings.Contains(string(f), "held the question for its card") {
		t.Errorf("the second question got %q, want that bunki held it for its card", f)
	}
	if !s.open2 {
		t.Error("the second question was never asked")
	}
}

// TestRunEndsBeforeTheAnswer ends the run while the question is on the card.
func TestRunEndsBeforeTheAnswer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &asking{fails: func(d time.Duration) bool {
		if d > 5*time.Second {
			cancel()
		}
		return false
	}}
	if f := newAsking(t, s).choose(ctx); f != endedFirst || s.picks != "" {
		t.Errorf("got %q and the answer %s, want %q and none", f, s.picks, endedFirst)
	}
}

// TestFirstPromptAsksInOrder holds the first prompt to the commands and options
// the steps look for, and to none of the messages later steps count.
func TestFirstPromptAsksInOrder(t *testing.T) {
	h, _ := newTalk(t)
	prompt, at := h.firstPrompt(), 0
	// A person who finds the session reads its first line, if anything.
	opening, _, _ := strings.Cut(prompt, "\n")
	for _, part := range []string{"throwaway session", "automated check of a desktop app", "answers every permission request and question", "nobody else should approve or answer"} {
		if !strings.Contains(opening, part) {
			t.Errorf("the prompt opens with %q, want %q in it", opening, part)
		}
	}
	for _, part := range []string{h.command(beforeCard) + "\n", otherOption + " and " + pickedOption, h.command(notPicked) + "\n", h.command(picked) + "\n", "one more question"} {
		i := strings.Index(prompt[at:], part)
		if i < 0 {
			t.Fatalf("%q isn't in the prompt after what comes before it:\n%s", part, prompt)
		}
		at += i
	}
	for _, text := range []string{next, "PING", "PONG", "RUN 1", "RUN 2", "RUN 3", "RUN 4"} {
		if strings.Contains(prompt, text) {
			t.Errorf("the prompt holds %q, which a step counts", text)
		}
	}
}
