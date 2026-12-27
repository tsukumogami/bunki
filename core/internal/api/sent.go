package api

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"regexp"
	"time"

	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/watch"
)

// sentID is a sent message's id, as the page makes it.
var sentID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Reason words for a sent message that can't be taken out.
const (
	reasonOnItsWay = "on-its-way"
	reasonTaken    = "taken"
)

// sending is a message sent with an id, and the answer to the request that sends
// it, which it notes as it's written: another request with the id gets the same.
// A nil one is a message without an id, and does nothing.
type sending struct {
	http.ResponseWriter
	watch   *watch.Loop
	message *watch.Message
	ctx     context.Context // the request's

	status int
	body   bytes.Buffer

	// tried is set once something is done with the message. Until then the id
	// isn't remembered, so the message can be sent again under it.
	tried bool
}

func (m *sending) WriteHeader(status int) {
	if m.status == 0 {
		m.status = status
	}
	m.ResponseWriter.WriteHeader(status)
}

func (m *sending) Write(b []byte) (int, error) {
	m.body.Write(b)
	return m.ResponseWriter.Write(b)
}

// claimSend is the message with id that r sends, whose caller ends it. When id
// is no message's, or another request sent the message, it answers and returns
// nil. When that request broke off before anything was done with the message, one
// of those that waited for it sends the message.
func (s *Server) claimSend(w http.ResponseWriter, r *http.Request, id string) *sending {
	if !sentID.MatchString(id) {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request", "detail": "a message's id is 32 hexadecimal digits, in lower case"})
		return nil
	}
	for {
		m, first := s.watch.ClaimSend(r.PathValue("id"), id)
		if first {
			return &sending{ResponseWriter: w, watch: s.watch, message: m, ctx: r.Context()}
		}
		reply, ok := m.Wait(r.Context())
		if !ok {
			return nil
		}
		if reply.Status != 0 {
			w.Header().Set("Content-Type", reply.Type)
			w.WriteHeader(reply.Status)
			_, _ = w.Write(reply.Body)
			return nil
		}
	}
}

// end gives the answer to the other requests with the id.
func (m *sending) end() {
	if !m.tried && m.ctx.Err() != nil {
		// Its answer may say no more than that its connection ended.
		m.watch.LeaveSend(m.message)
		return
	}
	// It changes only a message nothing was said about.
	m.settle(niwarun.Answer{Outcome: niwarun.Unreadable})
	if m.status == 0 {
		// The request broke off without an answer.
		writeJSON(m, ActResult{Result: resultUnreadable, Sentence: UnreadableSentence, Declined: []niwarun.Declined{}})
	}
	m.watch.EndSend(m.message, watch.Reply{Status: m.status, Type: m.Header().Get("Content-Type"), Body: m.body.Bytes()}, m.tried)
}

// try notes that something is done with the message now.
func (m *sending) try() {
	if m != nil {
		m.tried = true
	}
}

// keep puts the message in its session's conversation, on its way. It returns
// false, with w answered, when bunki keeps too much for the session already.
func (m *sending) keep(w http.ResponseWriter, t tasks.Task, text string) bool {
	if m == nil {
		return true
	}
	if err := m.watch.KeepSend(m.message, t, text); err != nil {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request", "detail": err.Error()})
		return false
	}
	m.try()
	return true
}

// turnAway answers a message bunki itself refuses for reason, so niwa isn't asked.
// One with an id is kept as refused. With no room for it the answer is the same,
// and the id can be sent again. The session needn't be listed.
func (m *sending) turnAway(w http.ResponseWriter, text, reason string) {
	sentence := refusal.Sentence(reason)
	if m != nil && m.watch.RefuseSend(m.message, text, sentence) == nil {
		m.try()
	}
	writeJSON(w, ActResult{Result: resultRefused, Reason: reason, Sentence: sentence, Declined: []niwarun.Declined{}})
}

// settle has the conversation say what niwa answered. It changes nothing for a
// message bunki holds by now.
func (m *sending) settle(a niwarun.Answer) {
	if m == nil {
		return
	}
	switch {
	case a.Outcome == niwarun.Delivered:
		m.watch.SettleSend(m.message, store.SentTaken, "")
	case a.Outcome == niwarun.Refused && !refusal.Unsure(a.Reason):
		m.watch.SettleSend(m.message, store.SentRefused, refusal.Sentence(a.Reason))
	case a.Outcome == niwarun.Refused:
		// niwa woke the session with it, so the record may yet hold it.
		m.watch.SettleSend(m.message, store.SentUnknown, refusal.Sentence(a.Reason))
	default:
		m.watch.SettleSend(m.message, store.SentUnknown, UnreadableSentence)
	}
}

// moved is the message as the ones that are held now, none for a nil one.
func (m *sending) moved() []*watch.Message {
	if m == nil {
		return nil
	}
	return []*watch.Message{m.message}
}

// cutSend is a send bunki-core cut short as it stopped.
type cutSend struct {
	send *sending
	text string
}

// handBack keeps text, a message to t whose retask bunki-core cut short as it
// stopped, as a held message handed back as unreadable, so the page shows it
// after the next start and never sends it again on its own. A stop cuts every
// send short at once, and each write of the session's file takes long, so one
// write keeps all that wait for it. Without a held store there's nowhere to keep
// it.
func (s *Server) handBack(t tasks.Task, send *sending, text string) {
	if s.held == nil {
		return
	}
	id := t.Entry.ID
	s.cutMu.Lock()
	if s.cut == nil {
		s.cut = map[string][]cutSend{}
	}
	s.cut[id] = append(s.cut[id], cutSend{send, text})
	s.cutMu.Unlock()
	s.watch.MoveHeld(id, func() []*watch.Message {
		s.cutMu.Lock()
		cut := s.cut[id]
		delete(s.cut, id)
		s.cutMu.Unlock()
		if len(cut) == 0 {
			return nil // Another one's write kept it.
		}
		var texts []string
		var moved []*watch.Message
		for _, c := range cut {
			texts = append(texts, c.text)
			moved = append(moved, c.send.moved()...)
		}
		if _, err := s.held.HandBackAll(heldTask(t), texts); err != nil {
			return nil
		}
		return moved
	})
}

// TakeHeld is told that niwa took the message m bunki held for a session, and
// calls record to have the held store say so. The message is a sent one from
// there on, in the same commit, unless record is false.
func (s *Server) TakeHeld(id string, m held.Message, record func() bool) {
	began, err := time.Parse(time.RFC3339Nano, m.LastAttempt)
	if err != nil {
		began = s.now()
	}
	s.watch.TakeHeld(id, m.ID, m.Text, began, record)
}

// dismiss takes out a sent message that was refused or that bunki can't tell
// about, and answers its text. The session needn't be listed, and no niwa
// command runs.
func (s *Server) dismiss(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("message")
	if !sentID.MatchString(id) {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	text, err := s.watch.DismissSend(r.PathValue("id"), id)
	switch {
	case err == nil:
		writeJSON(w, map[string]string{"text": text})
	case errors.Is(err, watch.ErrOnItsWay):
		writeStatus(w, http.StatusConflict, map[string]string{"reason": reasonOnItsWay})
	case errors.Is(err, watch.ErrTaken):
		writeStatus(w, http.StatusConflict, map[string]string{"reason": reasonTaken})
	default:
		http.Error(w, err.Error(), http.StatusNotFound)
	}
}
