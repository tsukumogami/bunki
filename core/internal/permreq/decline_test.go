package permreq

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

const askOne = `{"questions":[{"question":"Which?","header":"h","options":[{"label":"a"},{"label":"b"}]}]}`

// wantDeclined takes a request's answer and holds it to be a message's.
func wantDeclined(t *testing.T, a child.Answer) {
	t.Helper()
	if a.Allow || a.ByPerson || a.Answers != nil || a.Message != "The person sent a message instead of answering this. It comes next." {
		t.Errorf("answered %+v, want that a message came instead", a)
	}
}

func wantOutcomes(t *testing.T, h *Hosted, want ...string) {
	t.Helper()
	lines := h.Lines("d1")
	var got []string
	for _, l := range lines {
		got = append(got, l.Outcome+l.Reason)
	}
	if len(got) != len(want) {
		t.Fatalf("the lines say %q, want %q", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("the lines say %q, want %q", got, want)
		}
	}
}

// A message ends every open request, a question and one nobody has seen among
// them, and those the process raises until done is called. A later one is open.
func TestHostedDecline(t *testing.T) {
	t.Parallel()
	h, _ := hosted()
	answer := h.Answerer("d1", nil)
	unseen := ask(t, h, "d1", answer, "Bash", ls)
	says(h, "w", "d1", true)
	second := ask(t, h, "d1", answer, "Bash", ls)
	question := asking{answer: make(chan child.Answer, 1)}
	go func() {
		a := answer(context.Background(), child.Request{ID: "theirs", Tool: "AskUserQuestion", Question: true, Input: json.RawMessage(askOne)})
		a.Handed(true)
		question.answer <- a
	}()
	until(t, "the question", func() bool { return len(openIDs(h, "d1")) == 3 })
	other := ask(t, h, "d2", h.Answerer("d2", nil), "Bash", ls)

	declined, _, done := h.Decline("d1", 0)
	if !declined {
		t.Error("Decline says it ended nothing")
	}
	wantOutcomes(t, h, "declined", "declined", "declined") // shown before Decline returns
	for _, a := range []asking{unseen, second, question} {
		wantDeclined(t, a.get(t))
	}
	// The fourth was raised before the turn's end and comes after it.
	over := make(chan struct{})
	go func() { done(4); close(over) }()
	select {
	case <-over:
		t.Error("done didn't wait for a request on its way")
	case <-time.After(50 * time.Millisecond):
	}
	late := answer(context.Background(), child.Request{Tool: "Bash", Input: json.RawMessage(ls)})
	late.Handed(true)
	wantDeclined(t, late)
	wantOutcomes(t, h, "declined", "declined", "declined", "declined")
	<-over
	done(0)
	next := ask(t, h, "d1", answer, "Bash", ls)
	if got := h.ApplyAnswer(t.Context(), "d1", h.Card("d1").ID, true, ""); got != "" {
		t.Errorf("the click gave %q", got)
	}
	if a := next.get(t); !a.Allow || !a.ByPerson {
		t.Errorf("answered %+v, want the person's allow", a)
	}
	if len(openIDs(h, "d2")) != 1 {
		t.Error("another session's request was ended")
	}
	h.Refuse("d2", WhyStopped, true)
	other.get(t)
}

// An answer that came first keeps its line, and Decline doesn't return before
// that answer has gone: the turn's stop would overtake it.
func TestHostedDeclineAfterAnAnswer(t *testing.T) {
	t.Parallel()
	h, _ := hosted()
	answer := h.Answerer("d1", nil)
	says(h, "w", "d1", true)
	first := make(chan child.Answer, 1)
	go func() { first <- answer(context.Background(), child.Request{Tool: "Bash", Input: json.RawMessage(ls)}) }()
	until(t, "the request", func() bool { return h.Card("d1") != nil })
	go h.ApplyAnswer(t.Context(), "d1", h.Card("d1").ID, true, "") // returns once the answer has gone
	a := <-first
	other := ask(t, h, "d1", answer, "Bash", ls)

	over := make(chan bool)
	go func() {
		declined, _, done := h.Decline("d1", 0)
		done(2)
		over <- declined
	}()
	wantDeclined(t, other.get(t))
	select {
	case <-over:
		t.Error("Decline didn't wait for the answer")
	case <-time.After(50 * time.Millisecond):
	}
	a.Handed(true)
	if !<-over {
		t.Error("Decline says it ended nothing")
	}
	if !a.Allow || !a.ByPerson {
		t.Errorf("answered %+v, want the person's allow", a)
	}
	wantOutcomes(t, h, "declined", "allowed")
}

// Decline doesn't wait for the log either, whether the line that's stuck is a
// declined request's or that of one just answered.
func TestHostedDeclineWhileTheLogIsStuck(t *testing.T) {
	t.Parallel()
	h, _ := hosted()
	stuck, logged := make(chan struct{}), make(chan Line, 2)
	answer := h.Answerer("d1", func(l Line) { <-stuck; logged <- l })
	raise := func() chan child.Answer {
		got := make(chan child.Answer, 1)
		go func() {
			a := answer(context.Background(), child.Request{Tool: "Bash", Input: json.RawMessage(ls)})
			go a.Handed(true) // returns only when its line is logged
			got <- a
		}()
		return got
	}
	says(h, "w", "d1", true)
	first := raise()
	until(t, "the request", func() bool { return h.Card("d1") != nil })
	if got := h.ApplyAnswer(t.Context(), "d1", h.Card("d1").ID, true, ""); got != "" {
		t.Fatalf("the click gave %q", got)
	}
	if a := <-first; !a.Allow || !a.ByPerson {
		t.Errorf("answered %+v, want the person's allow", a)
	}
	second := raise()
	until(t, "the second request", func() bool { return h.Card("d1") != nil })

	over := make(chan bool, 1)
	go func() {
		declined, _, done := h.Decline("d1", 0)
		done(2)
		over <- declined
	}()
	select {
	case declined := <-over:
		if !declined {
			t.Error("Decline says it ended nothing")
		}
	case <-time.After(20 * time.Second):
		t.Error("Decline waits for the log")
	}
	wantDeclined(t, <-second)
	wantOutcomes(t, h, "allowed", "declined")
	close(stuck)
	if a, b := (<-logged).Outcome, (<-logged).Outcome; a == b {
		t.Errorf("the log says %q twice", a)
	}
}

// Nothing is declined, and nothing later is, when no request is open or none can
// be told: one the person answered, one that ran out, one whose process is gone.
func TestHostedDeclineOfNothing(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		end  func(*testing.T, *Hosted, *testClock, asking)
		want string
	}{
		{"answered", func(t *testing.T, h *Hosted, _ *testClock, a asking) {
			h.ApplyAnswer(t.Context(), "d1", h.Card("d1").ID, false, "")
			a.get(t)
		}, "denied"},
		{"ran out", func(_ *testing.T, _ *Hosted, c *testClock, _ asking) {
			c.advance(AnswerWait)
		}, "refusedno_answer"},
		{"its process is gone", func(_ *testing.T, _ *Hosted, _ *testClock, a asking) { a.end(child.ErrExited) }, "refusedexited"},
		{"taken back", func(_ *testing.T, _ *Hosted, _ *testClock, a asking) { a.end(child.ErrWithdrawn) }, "withdrawn"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h, clock := hosted()
			answer := h.Answerer("d1", nil)
			says(h, "w", "d1", true)
			a := ask(t, h, "d1", answer, "Bash", ls)
			c.end(t, h, clock, a)
			declined, _, done := h.Decline("d1", 0)
			if declined {
				t.Error("Decline says a request was ended")
			}
			until(t, "the line", func() bool { return len(h.Lines("d1")) == 1 })
			wantOutcomes(t, h, c.want)
			says(h, "w", "d1", true) // the window was silent while the clock ran on
			b := ask(t, h, "d1", answer, "Bash", ls)
			if h.Card("d1") == nil {
				t.Error("the next request has no card")
			}
			done(9)
			h.Refuse("d1", WhyStopped, true)
			b.get(t)
		})
	}
	h, _ := hosted()
	if declined, _, done := h.Decline("nobody", 0); declined || done == nil {
		t.Error("a session the holder doesn't have had a request")
	}
	h.Restore("d3", "/w", nil) // it has no process
	if declined, _, _ := h.Decline("d3", 0); declined {
		t.Error("a session with no process had a request")
	}
}

// A stop that comes while late requests are declined wins over it.
func TestHostedDeclineThenStop(t *testing.T) {
	t.Parallel()
	h, _ := hosted()
	answer := h.Answerer("d1", nil)
	a := ask(t, h, "d1", answer, "Bash", ls)
	_, _, done := h.Decline("d1", 0)
	wantDeclined(t, a.get(t))
	h.Refuse("d1", WhyStopped, true)
	late := answer(context.Background(), child.Request{Tool: "Bash", Input: json.RawMessage(ls)})
	late.Handed(true)
	if late.Message != refusals[WhyStopped] {
		t.Errorf("answered %+v, want the stop's refusal", late)
	}
	done(2)
	wantOutcomes(t, h, pagedata.OutcomeDeclined, "refusedstopped")
}

// A late request that was declined counts, though the one Decline found was
// taken back before it was told.
func TestHostedDeclineOfALateOneAlone(t *testing.T) {
	t.Parallel()
	h, _ := hosted()
	answer := h.Answerer("d1", nil)
	ctx, end := context.WithCancelCause(context.Background())
	first := make(chan child.Answer, 1)
	go func() { first <- answer(ctx, child.Request{Tool: "Bash", Input: json.RawMessage(ls)}) }()
	until(t, "the request", func() bool { return len(openIDs(h, "d1")) == 1 })
	go func() {
		a := <-first // claimed by Decline, which now waits to hear whether its reply went
		late := answer(context.Background(), child.Request{Tool: "Bash", Input: json.RawMessage(ls)})
		late.Handed(true)
		end(child.ErrWithdrawn)
		a.Handed(false)
	}()
	declined, _, done := h.Decline("d1", 0)
	if !declined {
		t.Error("Decline says it ended nothing")
	}
	done(2)
	wantOutcomes(t, h, "declined", "withdrawn")
}

// A request of a later turn isn't declined: a message that was waiting started
// that turn. One of the turn itself is, with nothing open at first too.
func TestHostedDeclineByTurn(t *testing.T) {
	t.Parallel()
	h, _ := hosted()
	answer := h.Answerer("d1", nil)
	raise := func(turn int) chan child.Answer {
		got := make(chan child.Answer, 1)
		go func() {
			a := answer(context.Background(), child.Request{Turn: turn, Tool: "Bash", Input: json.RawMessage(ls)})
			a.Handed(true)
			got <- a
		}()
		return got
	}
	open := raise(2)
	until(t, "the request", func() bool { return len(openIDs(h, "d1")) == 1 })
	declined, last, done := h.Decline("d1", 0)
	if !declined || last != 2 {
		t.Errorf("Decline says %v and turn %d, want turn 2", declined, last)
	}
	wantDeclined(t, <-open)
	wantDeclined(t, <-raise(2))
	raise(3)
	until(t, "the later turn's request", func() bool { return len(openIDs(h, "d1")) == 1 })
	done(3)
	h.Refuse("d1", WhyInterrupted, false)

	declined, last, done = h.Decline("d1", 4)
	if declined || last != 4 {
		t.Errorf("with nothing open Decline says %v and turn %d, want turn 4", declined, last)
	}
	wantDeclined(t, <-raise(4))
	done(4)
	raise(4)
	until(t, "a request after done", func() bool { return len(openIDs(h, "d1")) == 1 })
	h.Refuse("d1", WhyStopped, true)
}
