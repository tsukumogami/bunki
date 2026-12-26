package api

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"sync"

	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/watch"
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
// "left"}. A present names a task. The workspace must be, character for
// character, the root of one niwa's last listing vouches for
// (watch.Loop.Workspaces), and the task one bunki knows in that workspace; both
// are checked before the word is recorded, so nothing the page made up
// reaches koto. Neither check runs niwa, but for a task bunki doesn't know,
// which gets a fresh listing. Before the first listing no workspace is known,
// and the word is refused as unreadable; the page says it again. While niwa
// fails, both checks go by its last listing, however old: a word can only take
// or release a lease of 120 seconds. The one
// exception is a left or away naming the task the workspace's lease is held
// on: it is let through after the task has dropped off the listing, since all
// it can lead to is the release of a lease already held, and refusing it would
// leave that lease to lapse. The answer is {"lease": "held" | "pending" |
// "failed" | "none"}, the lease's last known outcome, at once.
//
// The holder of the requests of the sessions bunki runs (Hosted) hears every
// word that names a task: the conversation is open until the page says left,
// so a window that lost the focus still has it open. It hears it before the
// checks. They refuse every word until niwa has answered once, and a task bunki
// doesn't know waits for a listing, which can take longer than a request
// waits for its conversation to open; a slow present could then land after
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

	// Both checks go by one lookup, so a word has niwa list once at most.
	look := sync.OnceValues(func() (tasks.Task, watch.Found) {
		return s.watch.ForAct(r.Context(), *body.Task)
	})
	roots, ok := s.watch.Workspaces()
	if ok && body.Task != nil && !slices.Contains(roots, body.Workspace) {
		// A session just started in a workspace just made is in no listing yet.
		// Looking for it has niwa list both; one bunki knows runs nothing.
		_, found := look()
		if found == watch.NotYet {
			return
		}
		roots, ok = s.watch.Workspaces()
		// While niwa fails, or can't read a workspace, nobody can say whether
		// there's such a workspace.
		ok = ok && found != watch.ListingFailed && found != watch.WorkspaceUnread
	}
	if !ok {
		writeStatus(w, http.StatusServiceUnavailable, map[string]string{"reason": reasonWorkspacesUnread})
		return
	}
	if !slices.Contains(roots, body.Workspace) {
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
		t, found := look()
		switch {
		case found == watch.NotYet:
			// The request ended before niwa answered.
			return
		case found == watch.ListingFailed, found == watch.WorkspaceUnread:
			writeStatus(w, http.StatusServiceUnavailable, map[string]string{"reason": reasonTasksUnread})
			return
		case found != watch.Listed || t.Entry.WorkspaceRoot != body.Workspace:
			writeStatus(w, http.StatusNotFound, map[string]string{"reason": reasonNoTask})
			return
		}
	}
	writeJSON(w, map[string]string{"lease": s.presence.Record(body.Workspace, task, body.State)})
}
