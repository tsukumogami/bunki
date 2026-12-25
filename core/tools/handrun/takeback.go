package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// takeBack withdraws what bunki still holds for this run's session, before the
// session is stopped: bunki-core sends a waiting message again by itself, and
// niwa would wake the stopped session for it. It asks bunki the way the page
// does, with the id bunki's list has just given, and only for a message this
// run sent. With nothing held it asks for nothing. A message that can't be
// taken back is said, and noted in the record; the removal goes on either way.
func (h *hand) takeBack(ctx context.Context) {
	if h.core == nil || len(h.sent) == 0 {
		return // nothing running could send one
	}
	ctx, cancel := h.clock.WithDeadline(ctx, h.clock.Now().Add(h.lim.takeBack))
	defer cancel()
	failed := func(why string) {
		h.say("a message bunki may hold for the session wasn't taken back: %s", why)
		h.notes = append(h.notes, "A message bunki may have held for the session couldn't be taken back before the removal.")
	}
	why := "it was still there when the wait for it ended"
	for {
		var list pagedata.TaskList
		if h.core.do(ctx, http.MethodGet, "api/tasks", nil, &list) != nil {
			failed("bunki's list of sessions couldn't be read")
			return
		}
		if list.HeldUnreadable {
			failed("bunki couldn't read its held messages")
			return
		}
		m := h.stillHeld(list)
		if m == nil {
			return
		}
		sending := m.State == pagedata.HeldSending
		if !sending {
			h.say("taking back a message bunki still holds for the session")
			var answer struct {
				Text string `json:"text"`
			}
			err := h.task(ctx, http.MethodDelete, "/held?message="+url.QueryEscape(m.ID), nil, &answer)
			var status *statusError
			switch {
			case err == nil:
			case errors.As(err, &status) && status.code == http.StatusNotFound:
				// It's gone already.
			case errors.As(err, &status) && status.code == http.StatusConflict && status.reason == "sending":
				sending = true
			default:
				failed(err.Error())
				return
			}
		}
		if sending {
			// niwa has it now, and its answer decides whether it's held still.
			why = "bunki was still sending it when the wait for it ended"
		}
		// Looked at again, since a session can have two.
		if h.clock.Sleep(ctx, h.lim.poll) != nil {
			failed(why)
			return
		}
	}
}

// stillHeld is a message list shows as held for this run's session, or handed
// back, that this run sent; nil when there's none. bunki shows a session's
// messages in three places. A delivered one is only a notice.
func (h *hand) stillHeld(list pagedata.TaskList) *pagedata.Held {
	var own []pagedata.Held
	for _, t := range list.Tasks {
		if t.ID == h.session.task && t.Held != nil {
			own = append(own, *t.Held)
		}
	}
	for _, t := range slices.Concat(list.HeldBeside, list.HeldElsewhere) {
		if t.ID == h.session.task {
			own = append(own, t.Held)
		}
	}
	for _, m := range own {
		if m.State == pagedata.HeldDelivered {
			continue
		}
		if h.wrote(m.Text) {
			return &m
		}
		h.say("bunki holds a message for the session that this run didn't send, so it's left alone")
	}
	return nil
}

// wrote reports whether text is one this run had bunki send, or several of
// them: bunki joins messages held for one session with an empty line.
func (h *hand) wrote(text string) bool {
	for _, part := range strings.Split(text, "\n\n") {
		if !slices.Contains(h.sent, part) {
			return false
		}
	}
	return true
}
