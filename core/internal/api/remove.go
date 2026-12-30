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
// removal answers unreadable and niwa isn't run. A removal also reads niwa's
// version, which comes from SetStarting: without that one, every removal is
// refused as if niwa were missing.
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
//
// niwa's version is read again before each removal, and only a niwa known to
// be new enough removes anything: an older one can take a folder a koto
// session still needs. That reading is part of the running removal, so a second
// one is refused without waiting for it.
//
// A session bunki runs itself, or may, is refused before any of that: niwa's
// cleanup knows nothing of its process.
func (s *Server) remove(w http.ResponseWriter, r *http.Request) {
	if !emptyBody(w, r) {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	task, ok := s.findToAct(w, r)
	if !ok {
		return
	}
	if why := s.KeptFromNiwa(task.Entry.ID, task.Session.SessionID); why != "" {
		sentence := OwnNotRemovedSentence
		if why == refusal.OwnUnplaced {
			sentence = OwnUnplacedNotRemovedSentence
		}
		writeJSON(w, refused(why, sentence).ActResult)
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
	if reason, sentence := s.cannotRemove(); reason != "" {
		s.releaseRemoval(key)
		writeJSON(w, refused(reason, sentence).ActResult)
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

// cannotRemove returns the reason and sentence that keep niwa from removing a
// session, or "" when niwa is new enough. The version is read after the
// request came, never taken from an earlier reading, since niwa can have
// changed in between.
func (s *Server) cannotRemove() (string, string) {
	if s.starting.Version == nil {
		return StateMissing, RemoveNiwaMissingSentence
	}
	switch s.starting.Version.ReadFresh() {
	case niwarun.VersionReady:
		return "", ""
	case niwarun.VersionMissing:
		return StateMissing, RemoveNiwaMissingSentence
	case niwarun.VersionTooOld:
		return StateTooOld, RemoveNiwaTooOldSentence
	case niwarun.VersionUnread:
		return StateUnreadable, RemoveNiwaNoAnswer
	}
	return reasonNiwaUnknown, RemoveNiwaUnknownSentence
}

// Sentences for a removal niwa isn't asked for. Three of them name niwa, which
// no other refused removal does: the person has to install or update it.
const (
	// RemoveNiwaMissingSentence is shown when there's no niwa.
	RemoveNiwaMissingSentence = "The session wasn't removed: bunki can't find niwa. " + niwaUpdate
	// RemoveNiwaTooOldSentence is shown for a niwa older than bunki needs.
	RemoveNiwaTooOldSentence = "The session wasn't removed: bunki needs niwa v" + niwarun.MinimumVersion + " or later. " + niwaUpdate
	// RemoveNiwaUnknownSentence is shown for a niwa whose version bunki can't
	// read, which may be one that removes too much.
	RemoveNiwaUnknownSentence = "The session wasn't removed: bunki can't read this niwa's version. bunki needs niwa v" + niwarun.MinimumVersion + " or later. " + niwaUpdate
	// RemoveNiwaNoAnswer is shown when niwa didn't give its version in time.
	RemoveNiwaNoAnswer = "The session wasn't removed: a check before it took too long. Try again in a moment."
	// OwnNotRemovedSentence is shown for a session bunki runs itself.
	OwnNotRemovedSentence = "bunki runs this session itself and can't remove it yet. Nothing was removed."
	// OwnUnplacedNotRemovedSentence is shown while bunki couldn't open its own.
	OwnUnplacedNotRemovedSentence = "bunki couldn't open the sessions it runs itself, and this may be one of them. Nothing was removed."
)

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
// answer is written: the watch loop is told, so that no listing begun before
// the removal ended says what's there now and a removed session is gone from
// every lookup, the id is released whatever the outcome, and on removed the
// memory-only gone entry for the id is dropped. A message held
// for the id is left alone: once the session isn't listed, addHeld shows it
// under held_elsewhere.
func (s *Server) endRemoval(id string, answer niwarun.Answer) {
	s.watch.RemovalEnded(id, answer.Outcome)
	s.releaseRemoval(id)
	if answer.Outcome == niwarun.Removed {
		s.goneMu.Lock()
		delete(s.gone, id)
		s.goneMu.Unlock()
	}
}

// releaseRemoval lets task id be removed again.
func (s *Server) releaseRemoval(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.removing, id)
}

// removeResult is the page's answer to a removal niwa answered.
func removeResult(a niwarun.Answer) ActResult {
	switch a.Outcome {
	case niwarun.Removed:
		return ActResult{Result: resultRemoved, Declined: []niwarun.Declined{}}
	case niwarun.Refused:
		return ActResult{Result: resultRefused, Reason: a.Reason, Sentence: refusal.RemoveBlockedSentence(a.Reason, a.Blockers, a.GateTimedOut),
			Detail: a.Detail, Declined: []niwarun.Declined{}}
	default:
		return ActResult{Result: resultUnreadable, Sentence: UnreadableSentence, Declined: []niwarun.Declined{}}
	}
}
