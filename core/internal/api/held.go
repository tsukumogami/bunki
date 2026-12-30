package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"

	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/watch"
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

// NoteSent is told that niwa took a held message, or may have: sessions are
// listed again, as after a message sent from the page.
func (s *Server) NoteSent() { s.watch.Sent() }

// Tasks is the task list for bunki-core's own loops, the held messages' and
// the presence leases', which look their tasks up as often as every second. It
// waits for niwa only until the first listing has ended, and is false when none
// has worked. A waiting message's session that isn't in it sets off
// one listing, and the ones that run anyway do after that.
func (s *Server) Tasks(ctx context.Context) ([]tasks.Task, bool) {
	found, ok := s.watch.Tasks(ctx)
	if s.held != nil {
		var ids []string
		for id, m := range s.held.All() {
			if m.State == pagedata.HeldWaiting {
				ids = append(ids, id)
			}
		}
		s.watch.Want(ids)
	}
	return found, ok
}

// PendingRequest is the id of the permission request held for the task with
// id taskID, "" when there's none or the server holds no requests. For a
// session bunki runs itself an open question counts too. Asking doesn't count
// as showing the request's card.
func (s *Server) PendingRequest(taskID string) string {
	if s.RunsItself(taskID) {
		if c := s.WaitsOnPerson(taskID); c != nil {
			return c.ID
		}
		return ""
	}
	if s.requests == nil {
		return ""
	}
	return s.requests.Pending(taskID)
}

// WaitsOnPerson is what marks the task with id taskID as waiting on a person, or
// nil: the request held for it, as Requests.Card gives it, which counts as
// showing the card. A session bunki runs itself has no other sign of it, so an
// open question of one counts too, as a card with the question's id alone.
func (s *Server) WaitsOnPerson(taskID string) *pagedata.Card {
	h, owned := s.holder(taskID)
	if h == nil {
		return nil
	}
	if c := h.Card(taskID); c != nil || !owned {
		return c
	}
	if q := h.Question(taskID); q != nil {
		return &pagedata.Card{ID: q.ID}
	}
	return nil
}

// holdFor holds text for a session that can't be sent to now, reason saying why:
// reasonBusy or refusal.Waiting. Where it can't be held, it's refused with that
// reason.
func (s *Server) holdFor(w http.ResponseWriter, r *http.Request, t held.Task, text, reason string) {
	refused := niwarun.Answer{Outcome: niwarun.Refused, Reason: reason}
	if s.held == nil {
		writeJSON(w, actResult(refused))
		return
	}
	s.hold(w, r, t, text, &refused)
}

// hold holds text for t. notNow is why a send is held instead, a refusal of a busy
// task or of one that waits on a person: if the message can't be held, that answer
// goes back as it is. Once bunki-core is stopping, the store's HoldStopping says
// where the text goes. A held answer names its reason only for a wait: the page knows
// by the mode it sent that any other send it finds held met a busy session.
func (s *Server) hold(w http.ResponseWriter, r *http.Request, t held.Task, text string, notNow *niwarun.Answer) {
	keep := s.held.Hold
	if s.runs.isStopping() || s.stopping() {
		keep = s.held.HoldStopping
	}
	_, err := keep(t, text)
	if err != nil && s.unread(r) {
		s.logLost(t.ID, err)
	}
	switch {
	case err == nil:
		res := ActResult{Result: resultHeld, Declined: []niwarun.Declined{}}
		if notNow != nil && notNow.Reason == refusal.Waiting {
			res.Reason = refusal.Waiting
		}
		writeJSON(w, res)
	case notNow != nil:
		writeJSON(w, actResult(*notNow))
	case errors.Is(err, held.ErrTooLong):
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request", "detail": err.Error()})
	case errors.Is(err, held.ErrUnreadable):
		writeJSON(w, ActResult{Result: resultRefused, Reason: reasonHeldUnreadable, Sentence: HeldUnreadableSentence, Declined: []niwarun.Declined{}})
	default:
		writeJSON(w, ActResult{Result: resultRefused, Reason: reasonHeldNotKept, Sentence: HeldNotKeptSentence, Declined: []niwarun.Declined{}})
	}
}

// reserve counts in text, about to be sent straight to task id, and returns
// the function that counts it out. It returns false, with w answered, when
// the task's text already handed back or on its way leaves no room for it.
// Without a held store nothing is kept of a send, so nothing is counted.
func (s *Server) reserve(w http.ResponseWriter, r *http.Request, id, text string) (func(), bool) {
	if s.held == nil {
		return func() {}, true
	}
	release, err := s.held.Reserve(id, len(text))
	if err != nil {
		if s.unread(r) {
			s.logLost(id, err)
		}
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request", "detail": err.Error()})
		return nil, false
	}
	return release, true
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
func (s *Server) handBack(t held.Task, text string) {
	if s.held == nil {
		return
	}
	if _, err := s.held.HandBack(t, text); err != nil {
		s.logLost(t.ID, err)
	}
}

// logLost says in the log, without the text, that a message to session id couldn't
// be kept, or not beyond bunki-core's end, when no page may be left to be told.
func (s *Server) logLost(id string, err error) {
	if s.log != nil {
		fmt.Fprintf(s.log, "bunki-core: a message to session %s couldn't be saved: %v\n", id, err)
	}
}

// withdraw removes one of a task's held messages: a waiting one is withdrawn
// and a returned one taken back, answering its text; a delivered one's notice
// is cleared. `?message=<id>` names the message, as the page does with the
// one it shows, and one that names neither changes nothing. With no query at
// all, as a page from before messages had ids asks, it's the returned one,
// or the held one when none is returned. Any other query is refused, so a
// mistyped one never takes out a message its sender didn't name. The task
// needn't be listed. No niwa command runs.
func (s *Server) withdraw(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	named := r.URL.RawQuery != ""
	if err != nil || (named && (len(query) != 1 || len(query["message"]) != 1 || query.Get("message") == "")) {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	if s.held == nil {
		http.Error(w, held.ErrNone.Error(), http.StatusNotFound)
		return
	}
	var text string
	if named {
		text, err = s.held.WithdrawMessage(r.PathValue("id"), query.Get("message"))
	} else {
		text, err = s.held.Withdraw(r.PathValue("id"))
	}
	switch {
	case err == nil:
		writeJSON(w, map[string]string{"text": text})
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

// addHeld adds each task's held message to the list. A held message whose
// task isn't listed, or is listed as gone, goes in HeldElsewhere, under the
// task's last known name, in whatever state it's in: the page shows that
// state and offers the same withdraw a listed task's message has. A gone
// session's page shows no message box, so its held message would otherwise
// be shown nowhere the person could take it back. The page reads one message
// for each task: of a task with two it's the returned one, and the one held
// for the turn's end goes in HeldBeside.
func (s *Server) addHeld(list *pagedata.TaskList) {
	if s.held == nil {
		return
	}
	shown, beside := s.heldShown()
	for id, m := range beside {
		list.HeldBeside = append(list.HeldBeside, s.heldTaskEntry(id, m))
	}
	for i := range list.Tasks {
		if list.Tasks[i].Mark == pagedata.MarkGone {
			continue
		}
		if m, ok := shown[list.Tasks[i].ID]; ok {
			h := s.heldEntry(list.Tasks[i].ID, m)
			list.Tasks[i].Held = &h
			delete(shown, list.Tasks[i].ID)
		}
	}
	for id, m := range shown {
		list.HeldElsewhere = append(list.HeldElsewhere, s.heldTaskEntry(id, m))
	}
	for _, hs := range [][]pagedata.HeldTask{list.HeldElsewhere, list.HeldBeside} {
		sort.Slice(hs, func(i, j int) bool { return hs[i].ID < hs[j].ID })
	}
	list.HeldUnreadable = s.held.Unreadable()
}

// heldShown are the messages held for each task, by its id: the one shown for
// it, and beside it the one held for the turn's end when that isn't the one
// shown. The server has a held store.
func (s *Server) heldShown() (shown, beside map[string]held.Message) {
	shown, beside = map[string]held.Message{}, map[string]held.Message{}
	for id, k := range s.held.Both() {
		if !k.Returned.There() {
			shown[id] = k.Held
			continue
		}
		shown[id] = k.Returned
		if k.Held.There() {
			beside[id] = k.Held
		}
	}
	return shown, beside
}

// own is what the watch loop puts in the store of what bunki itself knows of
// the sessions ts, marked read. The page's list and conversation answer the
// same for the same state, by the same functions.
func (s *Server) own(ts []tasks.Task, read []marks.Mark) watch.Own {
	s.spelled(ts)
	out := watch.Own{
		Sessions:           make(map[string]watch.Fact, len(ts)),
		Held:               map[string]store.HeldSession{},
		RequestsInTerminal: s.requestsInTerminal,
		OwnUnread:          s.ownUnread,
	}
	for i, t := range ts {
		var f watch.Fact
		if f.MessageReason = s.goneReason(t); f.MessageReason != "" {
			f.MessageSentence = refusal.Sentence(f.MessageReason)
		}
		// The loop never says that a conversation is open (Viewed), so a
		// question no window shows is let go as soon as without it.
		h, owned := s.holder(t.Entry.ID)
		if h != nil {
			f.Card, f.Question = h.Card(t.Entry.ID), h.Question(t.Entry.ID)
		}
		marked := read[i].Wait != nil && read[i].Wait.Card
		if marked && f.Card != nil && read[i].Wait.Tool != f.Card.Tool {
			// Another request took the place of the one the mark names.
			out.Changed = true
		}
		if !owned {
			out.Changed = out.Changed || marked != (f.Card != nil)
			if f.Card == nil {
				f.Notice = marks.NoticeFor(t, read[i], s.handOff())
			}
		}
		out.Sessions[t.Entry.ID] = f
	}
	if s.held == nil {
		return out
	}
	shown, beside := s.heldShown()
	for id, m := range shown {
		e := s.heldTaskEntry(id, m)
		h := store.HeldSession{ID: id, Name: e.Name, Held: &e.Held}
		if m, ok := beside[id]; ok {
			b := s.heldEntry(id, m)
			h.HeldBeside = &b
		}
		out.Held[id] = h
	}
	out.HeldUnreadable = s.held.Unreadable()
	return out
}

// heldTaskEntry is m, held for task id, with the task's last known name.
func (s *Server) heldTaskEntry(id string, m held.Message) pagedata.HeldTask {
	name := m.Name
	if name == "" {
		name = id
	}
	return pagedata.HeldTask{ID: id, Name: name, Held: s.heldEntry(id, m)}
}

// heldEntry is m, held for task id, as the page shows it.
func (s *Server) heldEntry(id string, m held.Message) pagedata.Held {
	h := pagedata.Held{
		ID:          m.ID,
		State:       m.State,
		Text:        m.Text,
		Declined:    []pagedata.Declined{},
		Created:     m.Created,
		LastAttempt: m.LastAttempt,
		Unsaved:     m.Unsaved,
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
		h.Reason, h.Detail = m.Reason, refusal.Detail(m.Reason, m.Detail)
		h.MayHaveArrived = m.Reason == held.ReasonUnreadable || refusal.Unsure(m.Reason)
		switch {
		case m.Reason != held.ReasonUnreadable:
			h.Sentence = refusal.Sentence(m.Reason)
		case s.RunsItself(id):
			h.Sentence = OwnUnsureSentence
		default:
			h.Sentence = HeldReturnedUnreadable
		}
	}
	return h
}
