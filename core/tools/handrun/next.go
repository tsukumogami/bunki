package main

import (
	"context"
	"strings"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// next is the message that declines a question. Only ready sends it, through
// bunki, while a question is open, and it has to reach the session once each
// time.
const next = "NEXT"

// nextCount is how often next was sent, and what came of counting it.
type nextCount struct {
	before  int // how often the conversation held it before the first
	sent    int
	refused int // of those sent, the ones that weren't delivered as they were sent
	fault   fault
}

const (
	nextMore   fault = "the message that declines a question reached the session more often than it was sent"
	nextFewer  fault = "at the last read before the removal, bunki showed the message that declines a question fewer times than it was sent"
	nextUnread fault = "the conversation couldn't be read at the last read before the removal, so how often the message that declines a question reached the session isn't known"
	nextPart   fault = "bunki showed only the end of the conversation at the last read before the removal, so how often the message that declines a question reached the session isn't known"
)

// arrivals counts how often text reached the session. niwa can put a line ahead
// of a message, and two that wait can be joined into one prompt, so each place
// a prompt holds text counts.
func arrivals(items []pagedata.Item, text string) int {
	n := 0
	for _, item := range items {
		if item.Kind == pagedata.KindPrompt {
			n += strings.Count(item.Text, text)
		}
	}
	return n
}

// tooMany keeps the fault of a conversation that holds next more often than it
// was sent. It ends no step: the question's own step gets it, from countNext.
func (h *hand) tooMany(items []pagedata.Item) {
	if h.next.sent > 0 && arrivals(items, next)-h.next.before > h.next.sent {
		h.next.fault = nextMore
	}
}

// countNext counts next once more, right before the session is stopped, since a
// second delivery can come long after the first. What is wrong goes to the step
// the question belongs to, after whatever that step already failed over. With
// next never sent there's nothing to count.
func (h *hand) countNext(ctx context.Context) {
	if h.next.sent == 0 {
		return
	}
	if h.next.fault == "" {
		h.next.fault = h.lastCount(ctx)
	}
	switch step := h.results[questionStep]; {
	case h.next.fault == "":
	case step == "":
		h.results[questionStep] = h.next.fault
	default:
		h.results[questionStep] = step + "; " + h.next.fault
	}
}

// lastCount reads the conversation for countNext, again for a while when it
// can't be read or doesn't hold every next yet: the steps can have been cut
// short right after one was sent.
func (h *hand) lastCount(ctx context.Context) fault {
	if h.core == nil {
		return nextUnread
	}
	ctx, cancel := h.clock.WithDeadline(ctx, h.clock.Now().Add(h.lim.lookupIn))
	defer cancel()
	f := h.until(ctx, h.lim.lookupIn, nextFewer, func() (bool, fault) {
		doc, err := h.whole(ctx)
		if err != nil {
			return false, ""
		}
		if doc.Earlier {
			return false, nextPart
		}
		h.tooMany(doc.Items)
		return arrivals(doc.Items, next)-h.next.before >= h.next.sent-h.next.refused, h.next.fault
	})
	if f == talkUnread {
		return nextUnread
	}
	return f
}
