package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/sessions"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// sendHeld sends the waiting message the path names now, before its turn's end,
// with the mode the person picked: interrupt, which stops a working turn, or decline,
// which turns down what the session waits on. `request` is the request or question
// decline was offered for. A decline that names none declines nothing: bunki can't
// tell one wait it shows neither of from the next.
//
// The message goes once. It's marked sending in its file before the session can have
// it, so a second press, from this window or another, sends nothing and gets a 409,
// and a bunki-core that ends in the middle hands it back at its next start. One that
// was delivered, handed back or taken back gets a 404, and so does any id this
// session doesn't hold.
//
// It's left waiting, with a held answer, when the session waits on a person and that
// isn't what the press was for (see meetsAnother), when the session is busy or locked,
// and when bunki-core is stopping. After any other refusal it's handed back with the
// reason. No answer or log line has its text.
func (s *Server) sendHeld(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode    string `json:"mode"`
		Request string `json:"request"`
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxExchangeBody)).Decode(&body)
	if err != nil || (body.Mode != modeInterrupt && body.Mode != modeDecline) {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	if s.held == nil {
		http.Error(w, held.ErrNoSuch.Error(), http.StatusNotFound)
		return
	}
	id := r.PathValue("id")
	m, err := s.held.Waiting(id, r.PathValue("message"))
	if err != nil {
		writeHeldError(w, err)
		return
	}
	if s.RunsItself(id) {
		s.sendHeldOwn(w, r, id, m.ID, body.Mode, body.Request)
		return
	}
	task, ok := s.findToAct(w, r)
	if !ok {
		return
	}
	s.sendHeldNiwa(w, task, m, body.Mode, body.Request)
}

// openFor is the id of the request or the question open for session id, or "". It
// doesn't count as showing a request's card. A question of one of niwa's
// sessions counts as shown once it's found.
func (s *Server) openFor(id string) string {
	if open := s.PendingRequest(id); open != "" {
		return open
	}
	if h, _ := s.holder(id); h != nil {
		if q := h.Question(id); q != nil {
			return q.ID
		}
	}
	return ""
}

// meetsAnother reports whether a send with mode, offered for request, meets a session
// that waits on a person for something it wasn't offered for, so that it would turn
// down what the person hasn't seen. An interrupt is offered for none, and neither is
// a decline that names none. open is what openFor gives, and waiting says that the
// session is marked Waiting.
func meetsAnother(mode, request, open string, waiting bool) bool {
	if open == "" {
		return waiting
	}
	return mode == modeInterrupt || open != request
}

// sendHeldNiwa is sendHeld for a session of niwa's.
func (s *Server) sendHeldNiwa(w http.ResponseWriter, task tasks.Task, m held.Message, mode, request string) {
	id := task.Entry.ID
	switch why := s.KeptFromNiwa(id, task.Session.SessionID, m.SessionID, m.Target); {
	case why == refusal.OwnUnplaced:
		writeHeldOn(w, "")
		return
	case why != "":
		s.giveHeldBack(w, id, m.ID, why)
		return
	case s.markOf(task) == pagedata.MarkGone:
		s.giveHeldBack(w, id, m.ID, refusal.SessionGone)
		return
	}
	ctx, done, ok := s.runs.begin()
	if !ok {
		writeHeldOn(w, "")
		return
	}
	defer done()
	// What's open is read once, after the mark, which takes longer: a request that opens
	// while the mark is read is seen, and only the one compared here is declined.
	waiting := s.waiting(task)
	open := s.openFor(id)
	if meetsAnother(mode, request, open, waiting) {
		writeHeldOn(w, refusal.Waiting)
		return
	}
	// Text that joined the message since it was looked up goes with it.
	m, err := s.held.BeginMessage(id, m.ID)
	if err != nil {
		writeHeldError(w, err)
		return
	}
	answer := s.retaskHeld(ctx, task, m, mode)
	waits, _ := s.held.EndMessage(id, m.ID, answer)
	if answer.Outcome == niwarun.Refused {
		s.noteRefusal(id, task.Session.SessionID, answer.Reason)
	}
	if answer.Outcome != niwarun.Refused || refusal.Unsure(answer.Reason) {
		s.watch.Sent()
	}
	if waits {
		writeHeldOn(w, "")
		return
	}
	res := actResult(answer)
	if answer.Outcome == niwarun.Delivered && open != "" && s.requests != nil {
		res.RequestDeclined = s.requests.Decline(id, open)
	}
	writeJSON(w, res)
}

// retaskHeld gives niwa m for task, or answers unreadable when the session's id or
// the text isn't one niwa can take.
func (s *Server) retaskHeld(ctx context.Context, task tasks.Task, m held.Message, mode string) niwarun.Answer {
	target, err := niwarun.NewTarget(task.Session.SessionID)
	if err != nil {
		return niwarun.Answer{Outcome: niwarun.Unreadable}
	}
	prompt, err := niwarun.NewPrompt(m.Text)
	if err != nil {
		return niwarun.Answer{Outcome: niwarun.Unreadable}
	}
	if mode == modeInterrupt {
		return s.messenger.RetaskInterrupt(ctx, task.Session.WorkspaceRoot, target, prompt)
	}
	return s.messenger.Retask(ctx, task.Session.WorkspaceRoot, target, prompt)
}

// sendHeldOwn is sendHeld for a session bunki runs itself. niwa has no part in it.
func (s *Server) sendHeldOwn(w http.ResponseWriter, r *http.Request, id, message, mode, request string) {
	own, refused, ok := s.lookUp(r, id)
	if !ok || s.stoppedByQuit(refused) {
		writeHeldOn(w, "")
		return
	}
	if refused != "" {
		s.giveHeldBack(w, id, message, refused)
		return
	}
	ctx, done, ok := s.runs.begin()
	if !ok {
		writeHeldOn(w, "")
		return
	}
	defer done()
	open := s.openFor(id)
	var send func(context.Context, hostlib.SessionID, string) (sessions.Sent, error)
	switch {
	// A session bunki runs itself waits on a person only for what openFor finds.
	case meetsAnother(mode, request, open, false):
		writeHeldOn(w, refusal.Waiting)
		return
	case open != "":
		send = s.manager.DeclineAndSend
	case mode == modeInterrupt:
		send = s.manager.InterruptAndSend
	case own.Working:
		writeHeldOn(w, "")
		return
	default:
		send = s.plain
	}
	m, err := s.held.BeginMessage(id, message)
	if err != nil {
		writeHeldError(w, err)
		return
	}
	sent, err, ok := s.tellOwn(ctx, own.ID, m.Text, send)
	answer := ownAnswer(err, ok)
	waits, _ := s.held.EndMessage(id, m.ID, answer)
	switch {
	case waits:
		writeHeldOn(w, "")
	case answer.Outcome == niwarun.Delivered:
		writeJSON(w, ownDelivered(sent))
	case answer.Outcome == niwarun.Refused:
		refuseOwn(w, answer.Reason)
	default:
		writeJSON(w, ownUnsure(err))
	}
}

// giveHeldBack hands back the waiting message of session id, which can't take one for
// reason, and answers with that refusal.
func (s *Server) giveHeldBack(w http.ResponseWriter, id, message, reason string) {
	if _, err := s.held.BeginMessage(id, message); err != nil {
		writeHeldError(w, err)
		return
	}
	answer := niwarun.Answer{Outcome: niwarun.Refused, Reason: reason}
	_, _ = s.held.EndMessage(id, message, answer)
	writeJSON(w, actResult(answer))
}

// writeHeldOn answers that a message waits on. reason is refusal.Waiting when it met
// a wait on a person, and otherwise "".
func writeHeldOn(w http.ResponseWriter, reason string) {
	writeJSON(w, ActResult{Result: resultHeld, Reason: reason, Declined: []niwarun.Declined{}})
}

// writeHeldError answers for a held message the store couldn't take out or send.
func writeHeldError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, held.ErrNone), errors.Is(err, held.ErrNoSuch):
		http.Error(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, held.ErrSending):
		writeStatus(w, http.StatusConflict, map[string]string{"reason": "sending"})
	case errors.Is(err, held.ErrUnreadable):
		writeStatus(w, http.StatusConflict, map[string]string{"reason": reasonHeldUnreadable})
	default:
		writeStatus(w, http.StatusInternalServerError, map[string]string{"reason": reasonHeldNotKept})
	}
}
