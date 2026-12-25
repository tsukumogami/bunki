package api

import (
	"encoding/json"
	"net/http"
	"path/filepath"
)

// maxPresenceBody bounds a presence word's body: a workspace root, a task
// id and a state.
const maxPresenceBody = 8 << 10

// The page's presence states.
const (
	presencePresent = "present"
	presenceAway    = "away"
	presenceLeft    = "left"
)

// Refusals of a presence word.
const (
	reasonNoTask            = "session-unknown"
	reasonWorkspacesUnread  = "workspaces-unreadable"
	reasonTasksUnread       = "sessions-unreadable"
	reasonPresenceUnhandled = "presence-unavailable"
)

// Presence records the page's word about the owner and answers the lease's
// last known outcome without waiting on koto. Holds reports whether the
// workspace's lease is held on task now. presence.Table is the real one.
type Presence interface {
	Record(workspace, task, state string) string
	Holds(workspace, task string) bool
}

// SetPresence has the server hand the page's presence words to p. Without
// it, every word is refused and no lease is taken.
func (s *Server) SetPresence(p Presence) {
	s.presence = p
}

// presenceWord takes the page's word on whether the owner is in a task:
// {"workspace": <root>, "task": <id or null>, "state": "present" | "away" |
// "left"}. A present names a task. The workspace must be one niwa lists
// and the task one the last task list, at most RecentList old, or a new one
// holds in that workspace; both
// are checked before the word is recorded, so nothing the page made up
// reaches koto. The one exception is a left or away naming the task the
// workspace's lease is held on: it is let through after the task has
// dropped off the listing, since all it can lead to is the release of a
// lease already held, and refusing it would leave that lease to lapse. The
// answer is {"lease": "held" | "pending" | "failed" | "none"}, the lease's
// last known outcome, at once.
//
// The holder of the requests of the sessions bunki runs (Hosted) hears every
// word that names a task: the conversation is open until the page says left,
// so a window that lost the focus still has it open. It hears it before the
// checks. They read niwa's listings, which can take longer than a request
// waits for its conversation to open, and a slow present could then land after
// the left that followed it. All a word can do there is keep a request on
// screen or let it run out; an answer has checks of its own.
func (s *Server) presenceWord(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Workspace string  `json:"workspace"`
		Task      *string `json:"task"`
		State     string  `json:"state"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPresenceBody)).Decode(&body); err != nil {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	switch {
	case body.State != presencePresent && body.State != presenceAway && body.State != presenceLeft,
		!filepath.IsAbs(body.Workspace),
		body.State == presencePresent && body.Task == nil,
		body.Task != nil && *body.Task == "":
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	if s.hosted != nil && body.Task != nil {
		s.hosted.Viewed(body.Workspace, *body.Task, body.State != presenceLeft)
	}
	if s.presence == nil || s.starting.Niwa == nil {
		writeStatus(w, http.StatusServiceUnavailable, map[string]string{"reason": reasonPresenceUnhandled})
		return
	}

	listed, err := s.starting.Niwa.Workspaces(r.Context())
	if err != nil {
		if r.Context().Err() == nil {
			writeStatus(w, http.StatusServiceUnavailable, map[string]string{"reason": reasonWorkspacesUnread})
		}
		return
	}
	known := false
	for _, ws := range listed {
		if ws.Root == body.Workspace {
			known = true
			break
		}
	}
	if !known {
		writeStatus(w, http.StatusNotFound, map[string]string{"reason": reasonNoWorkspace})
		return
	}

	task := ""
	if body.Task != nil {
		task = *body.Task
		if body.State != presencePresent && s.presence.Holds(body.Workspace, task) {
			writeJSON(w, map[string]string{"lease": s.presence.Record(body.Workspace, task, body.State)})
			return
		}
		found, _, unread, ok := s.listFrom(r.Context(), s.lookupRead(r.Context()))
		if !ok {
			// The request ended before the list was read.
			return
		}
		held := false
		for _, t := range found {
			if t.Entry.ID == task && t.Entry.WorkspaceRoot == body.Workspace {
				held = true
				break
			}
		}
		if !held {
			if unread {
				writeStatus(w, http.StatusServiceUnavailable, map[string]string{"reason": reasonTasksUnread})
				return
			}
			writeStatus(w, http.StatusNotFound, map[string]string{"reason": reasonNoTask})
			return
		}
	}
	writeJSON(w, map[string]string{"lease": s.presence.Record(body.Workspace, task, body.State)})
}
