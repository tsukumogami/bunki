package api

import (
	"context"
	"net/http"

	"github.com/tsukumogami/bunki/core/internal/watch"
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

// TaskForSession is the id of the listed task whose harness session is
// sessionID. One bunki knows is found at once, without waiting for niwa; one it
// doesn't is looked up in a new listing. It returns false when no listed task
// has the session, or ctx ended first. It's the first look of AwaitSession by
// itself, for the tests of that look's rules.
func (s *Server) TaskForSession(ctx context.Context, sessionID string) (string, bool) {
	if sessionID == "" {
		return "", false
	}
	t, found := s.watch.BySession(ctx, sessionID)
	return t.Entry.ID, found == watch.Listed
}

// AwaitSession is the id of the listed task whose harness session is sessionID,
// which the permission hook's request names. niwa may be starting that session
// just now: it runs, and asks, before niwa has written the record its listing
// goes by. So one that TaskForSession wouldn't find is looked for again in each
// later listing until ctx ends. permreq ends it when the hook goes away, when the
// session asks again, and permreq.LookupLimit after the request came.
//
// The page's own lookups (findToAct) don't wait so. The page has a session's id
// only from a listing or from a start that ended, and then the record is there.
func (s *Server) AwaitSession(ctx context.Context, sessionID string) (string, bool) {
	if sessionID == "" {
		return "", false
	}
	t, found := s.watch.AwaitSession(ctx, sessionID)
	return t.Entry.ID, found == watch.Listed
}
