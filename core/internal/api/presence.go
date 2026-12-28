package api

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"sync"

	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/watch"
)

// maxPresenceBody bounds a presence word's body: a workspace root, a task
// id, a state, and a window's id and its word's number.
const maxPresenceBody = 8 << 10

// maxWindowID bounds the id a page gives its window.
const maxWindowID = 64

// The page's presence states.
const (
	presencePresent = "present"
	presenceAway    = "away"
	presenceLeft    = "left"
	presenceOpen    = "open"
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
// "left" | "open", "window": <id>, "word": <number>}. A present names a task.
// The workspace must be, character for character, the root of one niwa's last
// listing vouches for (watch.Loop.Workspaces), and the task one bunki knows in
// that workspace; both are checked before the word is recorded, so nothing the
// page made up reaches koto. Neither check runs niwa, but for a task bunki doesn't know,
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
// The holder of the requests of the sessions bunki runs (Hosted) is handed
// every word that names a task, a window and the word's number. The last two may
// be missing from a word that's for the lease alone. The conversation
// is open until the page says left, so a window that lost the focus still has it
// open. It gets the word before the checks here, which refuse every word until
// niwa has answered once, and wait for a listing over a task bunki doesn't know,
// longer than a request waits for its conversation to open. It checks the word
// itself, against the sessions bunki runs and their workspaces, which it knows
// without niwa. So a word for a session in a workspace niwa has stopped listing
// still counts there, though it's answered 404 here.
//
// open is for that holder alone. The page repeats it while the window is away,
// so that one which crashed can be told from one that's behind another. An away
// repeated instead would let go of the lease of a window in front, since the
// presence table keeps one state for a workspace. The page also says it, away or
// not, as it goes from one session to the next while the first one's left has no
// answer yet: the present or away for the next waits for that. Its answer is 204
// whatever it names, and promises nothing about the session.
func (s *Server) presenceWord(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Workspace string  `json:"workspace"`
		Task      *string `json:"task"`
		State     string  `json:"state"`
		Window    string  `json:"window"`
		Word      int64   `json:"word"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPresenceBody)).Decode(&body); err != nil {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	named := body.Task != nil && body.Window != "" && body.Word > 0
	switch {
	case !slices.Contains([]string{presencePresent, presenceAway, presenceLeft, presenceOpen}, body.State),
		!filepath.IsAbs(body.Workspace),
		len(body.Window) > maxWindowID, body.Word < 0,
		body.State == presenceOpen && !named,
		body.State == presencePresent && body.Task == nil,
		body.Task != nil && *body.Task == "":
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	if s.hosted != nil && named {
		s.hosted.Viewed(permreq.View{Workspace: body.Workspace, Task: *body.Task,
			Window: body.Window, Word: body.Word, Open: body.State != presenceLeft})
	}
	if body.State == presenceOpen {
		w.WriteHeader(http.StatusNoContent)
		return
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
