package api

import (
	"context"
	"net/http"

	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// changesSchema names the document GET /api/changes answers.
const changesSchema = "bunki.changes/v1"

// Changes is the document GET /api/changes answers: how many times the set
// of permission requests and questions bunki holds has changed since
// bunki-core started (permreq.Table.Changes and permreq.Hosted.Changes,
// added up). A request permreq.Table holds marks its task Waiting whatever
// its status record says, so a change of the count means a mark the page
// drew may be out of date; one permreq.Hosted holds will too, once the
// marker is set to ask that holder. The page reads the count every second
// and, when it moved, reads the task list again from the recent read (GET
// /api/tasks?recent=1), so a session it doesn't have open is marked Waiting
// about a second after it asks rather than at the next 5-second refresh
// (bunki#121). Answering reads two counters: no niwa run, no file read.
type Changes struct {
	Schema string `json:"schema"`
	Seq    uint64 `json:"seq"`
}

func (s *Server) changes(w http.ResponseWriter, _ *http.Request) {
	var seq uint64
	if s.requests != nil {
		seq = s.requests.Changes()
	}
	if s.hosted != nil {
		seq += s.hosted.Changes()
	}
	writeJSON(w, Changes{Schema: changesSchema, Seq: seq})
}

// RecentTasks is the task list for a caller that only needs a session's
// listed task: the last read that gave a list, while it's at most RecentList
// old, else the read in flight or a new one (recentRead). Tasks takes the
// read in flight first, and no list from before a start or a message
// (markStale); this one goes on using that list. It returns false when ctx
// ended first.
func (s *Server) RecentTasks(ctx context.Context) ([]tasks.Task, bool) {
	found, _, _, ok := s.listFrom(ctx, s.recentRead(ctx))
	return found, ok
}

// TaskForSession is the id of the listed task whose harness session is
// sessionID, which the permission hook's request names. It looks in the
// recent read first, so a request is held without waiting for a whole niwa
// listing; a session that isn't there, one started since that read, is
// looked up in one fresh read (the read in flight or a new one). It returns
// false when no listed task has the session, or ctx ended first.
func (s *Server) TaskForSession(ctx context.Context, sessionID string) (string, bool) {
	if sessionID == "" {
		return "", false
	}
	if found, ok := s.RecentTasks(ctx); ok {
		if id, ok := taskWithSession(found, sessionID); ok {
			return id, true
		}
	}
	found, ok := s.freshTasks(ctx)
	if !ok {
		return "", false
	}
	return taskWithSession(found, sessionID)
}

// freshTasks is the task list from the read in flight or a new one, never
// the recent read: the lookup the hook made before TaskForSession looked in
// the recent read first.
func (s *Server) freshTasks(ctx context.Context) ([]tasks.Task, bool) {
	found, _, _, ok := s.listFrom(ctx, s.sharedRead(ctx))
	return found, ok
}

func taskWithSession(found []tasks.Task, sessionID string) (string, bool) {
	for _, t := range found {
		if t.Session.SessionID == sessionID {
			return t.Entry.ID, true
		}
	}
	return "", false
}
