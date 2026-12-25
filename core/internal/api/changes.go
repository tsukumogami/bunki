package api

import (
	"context"
	"net/http"

	"github.com/tsukumogami/bunki/core/internal/watch"
)

// changesSchema names the document GET /api/changes answers.
const changesSchema = "bunki.changes/v1"

// Changes is the document GET /api/changes answers: how many times the set
// of permission requests bunki holds has changed since bunki-core started
// (permreq.Table.Changes), 0 without a hook socket. A held request marks
// its task Waiting whatever its status record says, so a change of the
// count means a mark the page drew may be out of date. The page reads it
// every second and, when it moved, reads the task list again from the
// recent read (GET /api/tasks?recent=1), so a session it doesn't have open
// is marked Waiting about a second after it asks rather than at the next
// 5-second refresh (bunki#121). Answering reads one counter: no niwa run,
// no file read.
type Changes struct {
	Schema string `json:"schema"`
	Seq    uint64 `json:"seq"`
}

func (s *Server) changes(w http.ResponseWriter, _ *http.Request) {
	var seq uint64
	if s.requests != nil {
		seq = s.requests.Changes()
	}
	writeJSON(w, Changes{Schema: changesSchema, Seq: seq})
}

// TaskForSession is the id of the listed task whose harness session is
// sessionID, which the permission hook's request names. One bunki knows is
// found at once, so a request is held without waiting for niwa; one it
// doesn't, a session started since the last listing, is looked up in a new
// one. It returns false when no listed task has the session, or ctx ended
// first.
func (s *Server) TaskForSession(ctx context.Context, sessionID string) (string, bool) {
	if sessionID == "" {
		return "", false
	}
	t, found := s.watch.BySession(ctx, sessionID)
	return t.Entry.ID, found == watch.Listed
}
