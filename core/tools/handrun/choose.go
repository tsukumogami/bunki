package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// The options of the question this run answers on bunki's card. The second is
// the one it picks: a session that takes the first one by itself, or goes on
// without the answer, then doesn't pass for one that got it.
const (
	otherOption  = "FIRST"
	pickedOption = "SECOND"
)

const (
	neverBegan fault = "the session's first turn never showed, so no question came, as when Claude Code doesn't trust the folder the session was started in"
	notBegun   fault = "the session didn't ask to run the command that comes before its question, so there was none to answer on bunki's card"
	noStart    fault = "bunki didn't show where the conversation starts, so it couldn't be read as the page reads an open one"

	noQuestion    fault = "the session ended its first turn without asking its question"
	noneInTime    fault = "within the time, bunki showed no question on its card and no confirmed end of the first turn"
	leftThere     fault = "bunki left the question to the session's terminal, though the conversation was open"
	otherQuestion fault = "the question on bunki's card wasn't the one the session was told to ask"
	goneEarly     fault = "the question went from bunki's card before the run answered it"
	endedFirst    fault = "the run ended before it answered the question"

	answerEnded   fault = "bunki refused the answer: it had the question as ended"
	answerLost    fault = "bunki took the answer and couldn't hand it to the session"
	answerRefused fault = "bunki refused the answer to the question"
	answerUnsaid  fault = "bunki didn't say that it took the answer, so whether the session got it isn't known"

	wentElse  fault = "after the answer, the session went on with something other than the picked option"
	stopped   fault = "after the answer, the session ended its turn without going on with the picked option"
	notGoneOn fault = "after the answer, the session wasn't shown going on with the picked option within the time"
)

// choose answers a question on bunki's card. bunki holds one for the page only
// while a page that draws questions has the conversation open, so the session
// first runs a command this run holds. Meanwhile the run reads the conversation
// as the page does, and only then lets the session go on to its question. It
// leaves the question on the card for a while, as a person who reads it does,
// since a question that bunki closes too soon would pass if it were answered at
// once.
//
// Each option goes with a command of its own, so the one the session asks for
// says which option it was given. That command stays held: question lets go of
// it.
func (h *hand) choose(ctx context.Context) fault {
	h.asked = append(h.asked, beforeCard, notPicked, picked)
	card, f := h.firstCommand(ctx)
	if f != "" {
		return f
	}
	if f := h.letRun(ctx, card, beforeCard); f != "" {
		return f
	}
	from, f := h.open(ctx)
	if f != "" {
		return f
	}
	h.release(beforeCard)
	id, option, f := h.onCard(ctx, from)
	if f != "" {
		return f
	}
	if f := h.standing(ctx, from, id); f != "" {
		return f
	}
	if f := h.pick(ctx, id, option); f != "" {
		return f
	}
	return h.wentOn(ctx)
}

// firstCommand waits for the request of the command that comes before the
// question.
func (h *hand) firstCommand(ctx context.Context) (*pagedata.Card, fault) {
	var card *pagedata.Card
	f := h.turn(ctx, "", 0, notBegun, func(over func([]pagedata.Item) bool) (bool, fault) {
		if h.ran(beforeCard) {
			return false, unasked
		}
		doc, err := h.conversation(ctx)
		if err != nil {
			return false, ""
		}
		if doc.Card != nil {
			if !onlyAsks(doc.Card, h.command(beforeCard)) {
				h.answer(ctx, doc.Card.ID, "deny")
				return false, strange
			}
			card = doc.Card
			return true, ""
		}
		if over(doc.Items) {
			return false, notBegun
		}
		return false, ""
	})
	// bunki can't read a conversation that never began, so that isn't told
	// apart from one it fails to read.
	if (f == notBegun || f == talkUnread) && h.prompt == "" {
		return nil, neverBegan
	}
	return card, f
}

// open reads the conversation as the page does when a person opens it, and
// returns the read that has bunki count it as open. That read names where the
// conversation starts, which a session that has just begun can't give yet, so
// plain reads come first. It's made twice, as a page that stays open would.
func (h *hand) open(ctx context.Context) (string, fault) {
	from, reads := "", 0
	f := h.until(ctx, h.lim.reply, noStart, func() (bool, fault) {
		if from == "" {
			doc, err := h.conversation(ctx)
			if err == nil && doc.Start != "" {
				from = "/conversation?from=" + url.QueryEscape(doc.Start) + "&questions=1"
			}
			return false, ""
		}
		if _, err := h.view(ctx, from); err == nil {
			reads++
		}
		return reads == 2, ""
	})
	return from, f
}

// view is the page's read of an open conversation.
func (h *hand) view(ctx context.Context, from string) (pagedata.Conversation, error) {
	doc, err := h.talk(ctx, from)
	h.viewed = h.clock.Now() // even when it failed: bunki may have counted it
	return doc, err
}

// onCard waits for the question and returns its id and which of its options is
// the one to pick.
func (h *hand) onCard(ctx context.Context, from string) (id string, option int, f fault) {
	f = h.turn(ctx, "", 0, noneInTime, func(over func([]pagedata.Item) bool) (bool, fault) {
		doc, err := h.view(ctx, from)
		if err != nil {
			return false, ""
		}
		if doc.Card != nil {
			h.answer(ctx, doc.Card.ID, "deny")
			return false, strange
		}
		if q := doc.Question; q != nil {
			id, option = q.ID, optionOf(q)
			if option < 0 {
				return false, otherQuestion
			}
			return true, ""
		}
		if over(doc.Items) {
			return false, noQuestion
		}
		// A question can show in the list a moment before it's on the card, so
		// only the last look says that it was left to the terminal.
		if e, err := h.entry(ctx); err == nil && e != nil && e.Mark == pagedata.MarkWaiting &&
			e.Wait != nil && e.Wait.Kind == pagedata.WaitQuestion {
			h.unread = leftThere
		}
		return false, ""
	})
	return id, option, f
}

// optionOf is which option of q to pick, or -1 when q isn't the one question
// with the two options the session was told to ask.
func optionOf(q *pagedata.Question) int {
	if len(q.Questions) != 1 || len(q.Questions[0].Options) != 2 {
		return -1
	}
	options := q.Questions[0].Options
	if strings.TrimSpace(options[0].Label) != otherOption || strings.TrimSpace(options[1].Label) != pickedOption {
		return -1
	}
	return 1
}

// standing leaves the question on the card for as long as a person may take to
// read it, and reads it as often as the page does. It has to be there still, and
// open to an answer, at every read and at the last one. A read that fails is made
// again, since the question can still be there and be answered.
func (h *hand) standing(ctx context.Context, from, id string) fault {
	for end := h.clock.Now().Add(h.lim.stand); ; {
		doc, err := h.view(ctx, from)
		over := !h.clock.Now().Before(end)
		switch {
		case err != nil && !h.clock.Now().Before(end.Add(h.lim.reply)):
			return talkUnread
		case err != nil:
		case doc.Question == nil || doc.Question.ID != id:
			return goneEarly
		case doc.Question.AnswerInSession != "":
			return leftThere
		case over:
			return ""
		}
		if h.clock.Sleep(ctx, h.lim.refresh) != nil {
			return endedFirst
		}
	}
}

// pick answers the question with one of its options, through the route the
// card's own button uses.
func (h *hand) pick(ctx context.Context, id string, option int) fault {
	body := map[string]any{"answer": "choose", "picks": []map[string]any{{"question": 0, "options": []int{option}}}}
	var answer struct {
		Applied bool `json:"applied"`
	}
	err := h.task(ctx, http.MethodPost, "/requests/"+url.PathEscape(id), body, &answer)
	var status *statusError
	switch {
	case err == nil && answer.Applied:
		return ""
	case errors.As(err, &status) && status.reason == permreq.AnswerEnded:
		return answerEnded
	case errors.As(err, &status) && status.reason == permreq.AnswerNotDelivered:
		return answerLost
	case status != nil:
		return answerRefused
	}
	return answerUnsaid
}

// wentOn waits for the command that goes with the picked option, and has it
// start. The other option's command is let run too, though the step fails over
// it, so that the first turn still comes to its second question.
func (h *hand) wentOn(ctx context.Context) fault {
	return h.turn(ctx, "", 0, notGoneOn, func(over func([]pagedata.Item) bool) (bool, fault) {
		if h.ran(picked) || h.ran(notPicked) {
			return false, unasked
		}
		doc, err := h.conversation(ctx)
		switch {
		case err != nil:
			return false, ""
		case doc.Card == nil && over(doc.Items):
			return false, stopped
		case doc.Card == nil:
			return false, ""
		case onlyAsks(doc.Card, h.command(picked)):
			return true, h.letRun(ctx, doc.Card, picked)
		case onlyAsks(doc.Card, h.command(notPicked)):
			h.letRun(ctx, doc.Card, notPicked)
		default:
			h.answer(ctx, doc.Card.ID, "deny")
		}
		return false, wentElse
	})
}
