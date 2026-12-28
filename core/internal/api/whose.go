package api

import (
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/refusal"
)

// whose says who runs a session.
type whose int

const (
	// niwas is a session niwa runs, or one nobody knows.
	niwas whose = iota
	// bunkis is one bunki runs itself, which Hosted owns under niwa's id for it.
	bunkis
	// lost is one bunki runs itself whose log lost niwa's id for it. niwa lists it,
	// but nothing can be done to it here.
	lost
	// unplaced is any session while bunki couldn't open its own.
	unplaced
)

// whoseIs is the one place that decides whose session taskID is. Every route that
// acts on a session, and the held messages' loop, goes by it, through RunsItself or
// KeptFromNiwa: whose_test.go goes through them all.
//
// sessionIDs are the session ids known for it, from niwa's listing or a held
// message. They find a session bunki runs whose log lost niwa's id, since the
// session's id is the name of its log. They come on top of taskID and never in its
// place: a /clear gives the session a new id in Claude Code, the log keeps the old
// one, and niwa's listing may carry either.
func (s *Server) whoseIs(taskID string, sessionIDs ...string) whose {
	if s.hosted != nil && s.hosted.Owns(taskID) {
		return bunkis
	}
	if s.ownUnread {
		return unplaced
	}
	if s.manager != nil {
		for _, id := range sessionIDs {
			if s.manager.Has(hostlib.SessionID(id)) {
				return lost
			}
		}
	}
	return niwas
}

// RunsItself reports whether bunki holds task taskID's process itself, and can act
// on the session. No message to such a session may go to niwa. A false answer
// doesn't say that niwa runs it: only KeptFromNiwa does.
func (s *Server) RunsItself(taskID string) bool {
	return s.whoseIs(taskID) == bunkis
}

// KeptFromNiwa is why niwa may be asked to do nothing to task taskID, whose session
// ids are sessionIDs, as a reason word of refusal's, or "" when it's niwa's.
func (s *Server) KeptFromNiwa(taskID string, sessionIDs ...string) string {
	switch s.whoseIs(taskID, sessionIDs...) {
	case niwas:
		return ""
	case unplaced:
		return refusal.OwnUnplaced
	}
	return refusal.OwnSession
}

// SetOwnUnread has the server refuse every message and removal, since bunki
// couldn't open the sessions it runs itself and so can't tell which those are. The
// task list says it. Set it before the server is shared.
//
// Answers to permission requests go on. One reaches the request table through the
// hook of bunki's plugin, and child.Launch lets no session of bunki's own start with
// that plugin, so every request there is of a session niwa runs.
func (s *Server) SetOwnUnread() {
	s.ownUnread = true
}
