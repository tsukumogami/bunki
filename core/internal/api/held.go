package api

import (
	"context"
	"errors"
	"net/http"
	"sort"

	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// reasonBusy is niwa's reason word for a session still in its turn.
const reasonBusy = "busy"

// Sentences about held messages.
const (
	// HeldReturnedUnreadable is shown for a held message bunki handed back
	// because it can't tell whether niwa delivered it.
	HeldReturnedUnreadable = "bunki couldn't tell whether niwa got this held message, so it gave it back. Check the conversation before sending it again."
	// HeldUnreadableSentence is shown for a task whose held file bunki
	// couldn't read.
	HeldUnreadableSentence = "bunki couldn't read its held messages."
	// HeldNotKeptSentence is shown when bunki couldn't write a held
	// message.
	HeldNotKeptSentence = "bunki couldn't keep this message to send later."
)

// Reason words bunki gives for a message it couldn't hold.
const (
	reasonHeldUnreadable = "held-unreadable"
	reasonHeldNotKept    = "held-not-kept"
)

// SetHeld has the server hold messages in st.
func (s *Server) SetHeld(st *held.Store) {
	s.held = st
}

// NoteSent is told that niwa took a held message, or may have: the next
// lookup lists sessions again, as after a message sent from the page.
func (s *Server) NoteSent() { s.markStale() }

// Tasks is the task list for bunki-core's own loops, the held messages' and
// the presence leases', which look their tasks up as often as every second:
// the read a lookup uses (lookupRead), so neither adds listings of its own
// while a page is refreshing. It returns false when ctx ended first.
func (s *Server) Tasks(ctx context.Context) ([]tasks.Task, bool) {
	found, _, _, ok := s.listFrom(ctx, s.lookupRead(ctx))
	return found, ok
}

// hold holds text for t. busy is niwa's answer when a send met a busy task:
// if the message can't be held, that answer goes back as it is. Once
// bunki-core is stopping, a returned message isn't replaced but joined, since
// it may be a send just cut short that no page has shown.
func (s *Server) hold(w http.ResponseWriter, t tasks.Task, text string, busy *niwarun.Answer) {
	keep := s.held.Hold
	if s.runs.isStopping() {
		keep = s.held.HoldStopping
	}
	_, err := keep(heldTask(t), text)
	switch {
	case err == nil:
		writeJSON(w, ActResult{Result: resultHeld, Declined: []niwarun.Declined{}})
	case busy != nil:
		writeJSON(w, actResult(*busy))
	case errors.Is(err, held.ErrTooLong):
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request", "detail": err.Error()})
	case errors.Is(err, held.ErrUnreadable):
		writeJSON(w, ActResult{Result: resultRefused, Reason: reasonHeldUnreadable, Sentence: HeldUnreadableSentence, Declined: []niwarun.Declined{}})
	default:
		writeJSON(w, ActResult{Result: resultRefused, Reason: reasonHeldNotKept, Sentence: HeldNotKeptSentence, Declined: []niwarun.Declined{}})
	}
}

// heldTask is what the held store keeps of listed task t.
func heldTask(t tasks.Task) held.Task {
	return held.Task{
		ID:        t.Entry.ID,
		SessionID: t.Session.SessionID,
		Target:    t.Session.SessionID,
		Workspace: t.Session.WorkspaceRoot,
		Name:      t.Entry.Name,
	}
}

// handBack keeps text, a message to t whose retask bunki-core cut short as
// it stopped, as a held message handed back as unreadable, so the page
// shows it after the next start and never sends it again on its own.
// Without a held store there's nowhere to keep it.
func (s *Server) handBack(t tasks.Task, text string) {
	if s.held == nil {
		return
	}
	_, _ = s.held.HandBack(heldTask(t), text)
}

// withdraw removes a task's held message: a waiting one is withdrawn and a
// returned one taken back, answering its text; a delivered one's notice is
// cleared. The task needn't be listed. No niwa command runs.
func (s *Server) withdraw(w http.ResponseWriter, r *http.Request) {
	if s.held == nil {
		http.Error(w, "no message is held for this session", http.StatusNotFound)
		return
	}
	text, err := s.held.Withdraw(r.PathValue("id"))
	switch {
	case err == nil:
		writeJSON(w, map[string]string{"text": text})
	case errors.Is(err, held.ErrNone):
		http.Error(w, "no message is held for this session", http.StatusNotFound)
	case errors.Is(err, held.ErrSending):
		writeStatus(w, http.StatusConflict, map[string]string{"reason": "sending"})
	case errors.Is(err, held.ErrUnreadable):
		writeStatus(w, http.StatusConflict, map[string]string{"reason": reasonHeldUnreadable})
	default:
		writeStatus(w, http.StatusInternalServerError, map[string]string{"reason": reasonHeldNotKept})
	}
}

// addHeld adds each task's held message to the list. A held message whose
// task isn't listed, or is listed as gone, goes in HeldElsewhere, under the
// task's last known name, in whatever state it's in: the page shows that
// state and offers the same withdraw a listed task's message has. A gone
// session's page shows no message box, so its held message would otherwise
// be shown nowhere the person could take it back.
func (s *Server) addHeld(list *pagedata.TaskList) {
	if s.held == nil {
		return
	}
	all := s.held.All()
	for i := range list.Tasks {
		if list.Tasks[i].Mark == pagedata.MarkGone {
			continue
		}
		if m, ok := all[list.Tasks[i].ID]; ok {
			h := heldEntry(m)
			list.Tasks[i].Held = &h
			delete(all, list.Tasks[i].ID)
		}
	}
	for id, m := range all {
		name := m.Name
		if name == "" {
			name = id
		}
		list.HeldElsewhere = append(list.HeldElsewhere, pagedata.HeldTask{ID: id, Name: name, Held: heldEntry(m)})
	}
	sort.Slice(list.HeldElsewhere, func(i, j int) bool { return list.HeldElsewhere[i].ID < list.HeldElsewhere[j].ID })
	list.HeldUnreadable = s.held.Unreadable()
}

// heldEntry is a held file as the page shows it.
func heldEntry(m held.Message) pagedata.Held {
	h := pagedata.Held{
		State:       m.State,
		Text:        m.Text,
		Declined:    []pagedata.Declined{},
		Created:     m.Created,
		LastAttempt: m.LastAttempt,
	}
	if m.Pending != "" {
		h.Text = m.Text + "\n\n" + m.Pending
	}
	switch m.State {
	case pagedata.HeldDelivered:
		for _, d := range m.Declined {
			if d.Tool == "" {
				d.Tool = unnamedTool
			}
			h.Declined = append(h.Declined, pagedata.Declined{Tool: d.Tool, Label: d.Label})
		}
	case pagedata.HeldReturned:
		h.Reason, h.Detail = m.Reason, m.Detail
		if m.Reason == held.ReasonUnreadable {
			h.Sentence = HeldReturnedUnreadable
		} else {
			h.Sentence = refusal.Sentence(m.Reason)
		}
	}
	return h
}
