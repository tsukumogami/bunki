package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/refusal"
)

// maxRemoveBody is the most a removal's body may hold, in bytes: it carries
// nothing, so an empty body or `{}` with a little white space is all it needs.
const maxRemoveBody = 64

// Remover removes one session through niwa. niwarun.Runner is the real one;
// its Remove runs `niwa cleanup --json -- <session-id>` from root and never
// anything wider.
type Remover interface {
	Remove(ctx context.Context, root niwarun.Folder, id niwarun.SessionID) niwarun.Answer
}

// SetRemover has the server remove sessions through r. Without it, every
// removal answers unreadable and niwa isn't run.
func (s *Server) SetRemover(r Remover) {
	s.remover = r
}

// remove removes a listed session through niwa cleanup, run from the
// session's workspace root, and answers removed, refused with niwa's reason
// and bunki's sentence for it, or unreadable. The session id and root come
// only from the listed task, never from the request. One removal runs per
// session at a time; a second is refused as removal-running without running
// niwa. The run is counted in runs like a send, so shutdown gives it
// RunGrace and then cancels it, which answers unreadable; niwarun stops it
// after RemoveTimeout, which answers unreadable too.
func (s *Server) remove(w http.ResponseWriter, r *http.Request) {
	if !emptyBody(w, r) {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	task, ok := s.findTask(w, r)
	if !ok {
		return
	}
	unreadable := ActResult{Result: resultUnreadable, Sentence: UnreadableSentence, Declined: []niwarun.Declined{}}
	id, errID := niwarun.NewSessionID(task.Session.SessionID)
	root, errRoot := niwarun.NewFolder(task.Session.WorkspaceRoot)
	if errID != nil || errRoot != nil || s.remover == nil {
		writeJSON(w, unreadable)
		return
	}

	key := task.Entry.ID
	if !s.claimRemoval(key) {
		writeJSON(w, ActResult{Result: resultRefused, Reason: refusal.RemovalRunning,
			Sentence: refusal.RemoveSentence(refusal.RemovalRunning), Declined: []niwarun.Declined{}})
		return
	}
	// Once niwa is removing, it finishes whether or not the page waits,
	// unless bunki-core stops first (see StopRuns).
	ctx, done, ok := s.runs.begin()
	if !ok {
		s.endRemoval(key, niwarun.Answer{Outcome: niwarun.Unreadable})
		writeJSON(w, unreadable)
		return
	}
	answer := s.remover.Remove(ctx, root, id)
	done()
	s.endRemoval(key, answer)
	writeJSON(w, removeResult(answer))
}

// emptyBody reads the request's body and reports whether it's empty or a
// JSON object with no members, white space aside, within maxRemoveBody.
func emptyBody(w http.ResponseWriter, r *http.Request) bool {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRemoveBody))
	if err != nil {
		return false
	}
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return true
	}
	// null decodes to a nil map without an error, so it's refused here.
	var members map[string]json.RawMessage
	return json.Unmarshal(data, &members) == nil && members != nil && len(members) == 0
}

// claimRemoval marks a removal of task id as running, or reports false when
// one already is.
func (s *Server) claimRemoval(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.removing[id] {
		return false
	}
	if s.removing == nil {
		s.removing = map[string]bool{}
	}
	s.removing[id] = true
	return true
}

// endRemoval settles a removal of task id once niwa has answered, before the
// answer is written: the id is released whatever the outcome, the task-list
// read in flight is detached, so the next list request starts a read of its
// own rather than joining one that began before the removal ended, and on
// removed the memory-only gone entry for the id is dropped. A message held
// for the id is left alone: once the session isn't listed, addHeld shows it
// under held_elsewhere.
func (s *Server) endRemoval(id string, answer niwarun.Answer) {
	s.mu.Lock()
	delete(s.removing, id)
	// Any read in flight now started before the removal ended. It still
	// answers the requests already waiting on it; sharedRead clears only
	// its own read, so this one finishing can't clear a newer one.
	s.reading = nil
	s.recent = nil
	s.mu.Unlock()
	if answer.Outcome == niwarun.Removed {
		s.goneMu.Lock()
		delete(s.gone, id)
		s.goneMu.Unlock()
	}
}

// removeResult is the page's answer to a removal niwa answered.
func removeResult(a niwarun.Answer) ActResult {
	switch a.Outcome {
	case niwarun.Removed:
		return ActResult{Result: resultRemoved, Declined: []niwarun.Declined{}}
	case niwarun.Refused:
		return ActResult{Result: resultRefused, Reason: a.Reason, Sentence: refusal.RemoveSentence(a.Reason),
			Detail: a.Detail, Declined: []niwarun.Declined{}}
	default:
		return ActResult{Result: resultUnreadable, Sentence: UnreadableSentence, Declined: []niwarun.Declined{}}
	}
}
