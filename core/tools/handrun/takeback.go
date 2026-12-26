package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	bunkiheld "github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// takeBack withdraws what bunki still holds for this run's session, before the
// session is stopped: bunki-core sends a waiting message again by itself, and
// niwa would wake the stopped session for it. It asks bunki the way the page
// does, with the id bunki's list has just given, and only for a message this
// run sent. With nothing held it withdraws nothing.
//
// It reports whether bunki-core surely has nothing left to send the session:
// its list was read and shows no undelivered message for it, this run's or
// another's, and every message this run sent was answered. One that wasn't may
// still be with niwa, and becomes a held one when niwa answers busy. Whatever
// keeps it from being sure is said.
func (h *hand) takeBack(ctx context.Context) (sure bool) {
	if h.core == nil {
		return true // nothing running could send one
	}
	ctx, cancel := h.clock.WithDeadline(ctx, h.clock.Now().Add(h.lim.takeBack))
	defer cancel()
	failed := func(why string) bool {
		h.say("a message bunki may hold for the session wasn't taken back: %s", why)
		return false
	}
	why := "it was still there when the wait for it ended"
	for {
		// The held messages are in the list whether or not bunki could read
		// niwa's sessions for it.
		var list pagedata.TaskList
		if h.core.do(ctx, http.MethodGet, "api/tasks", nil, &list) != nil {
			return failed("bunki's list of sessions couldn't be read")
		}
		if list.HeldUnreadable {
			return failed("bunki couldn't read its held messages")
		}
		kept := h.kept(list)
		at := slices.IndexFunc(kept, func(m pagedata.Held) bool { return h.wrote(m.Text) })
		if at < 0 {
			if len(kept) > 0 {
				h.say("bunki holds a message for the session that this run didn't send, so it's left alone")
				return false
			}
			if h.unanswered {
				h.say("bunki never answered one of this run's messages to the session, so it may still be on its way")
				return false
			}
			return true
		}
		m := kept[at]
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
				return failed(err.Error())
			}
		}
		if sending {
			// niwa has it now, and its answer decides whether it's held still.
			why = "bunki was still sending it when the wait for it ended"
		}
		// Looked at again, since a session can have two.
		if h.clock.Sleep(ctx, h.lim.poll) != nil {
			return failed(why)
		}
	}
}

// kept is the messages list shows for this run's session that weren't
// delivered: held, being sent, or handed back. bunki shows a session's
// messages in three places. A delivered one is only a notice.
func (h *hand) kept(list pagedata.TaskList) []pagedata.Held {
	var kept []pagedata.Held
	for _, t := range list.Tasks {
		if t.ID == h.session.task && t.Held != nil {
			kept = append(kept, *t.Held)
		}
	}
	for _, t := range slices.Concat(list.HeldBeside, list.HeldElsewhere) {
		if t.ID == h.session.task {
			kept = append(kept, t.Held)
		}
	}
	return slices.DeleteFunc(kept, func(m pagedata.Held) bool { return m.State == pagedata.HeldDelivered })
}

// parts are the messages a held text is made of: bunki joins those held for
// one session with an empty line.
func parts(text string) []string { return strings.Split(text, "\n\n") }

// wrote reports whether text is one this run had bunki send, or several of
// them.
func (h *hand) wrote(text string) bool {
	return !slices.ContainsFunc(parts(text), func(part string) bool { return !slices.Contains(h.sent, part) })
}

const answerUnread fault = "niwa's answer to a held message couldn't be read"

// handedBack ends the run when bunki has handed text back instead of
// delivering it: niwa refused it, or bunki can't tell what niwa answered. It
// gives no fault while text is held, or when the list can't be read.
func (h *hand) handedBack(ctx context.Context, text string) fault {
	var list pagedata.TaskList
	if h.core.do(ctx, http.MethodGet, "api/tasks", nil, &list) != nil {
		return ""
	}
	for _, m := range h.kept(list) {
		switch {
		case m.State != pagedata.HeldReturned || !slices.Contains(parts(m.Text), text):
		case m.Reason == bunkiheld.ReasonUnreadable:
			h.over = answerUnread
			return answerUnread
		default:
			return h.refuse(messageRefused, refusal{Reason: m.Reason})
		}
	}
	return ""
}
