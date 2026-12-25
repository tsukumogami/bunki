package api

import (
	"context"
	"net/http"

	"github.com/tsukumogami/bunki/core/internal/store"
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
// (bunki#121). Answering reads counters: no niwa run, no file read.
//
// Reads is the same for what koto is asked: how many times koto's change signal
// touched a needs, wait or mode answer. When it moved the page asks for those
// again at once; the ones the change didn't touch are answered as they stand.
// ReadsOutOfDate says the signal was followed and can't be any more, so those
// parts may be old.
type Changes struct {
	Schema         string           `json:"schema"`
	Seq            uint64           `json:"seq"`
	Reads          uint64           `json:"reads"`
	ReadsOutOfDate *store.OutOfDate `json:"reads_out_of_date,omitempty"`
}

func (s *Server) changes(w http.ResponseWriter, _ *http.Request) {
	var seq uint64
	if s.requests != nil {
		seq = s.requests.Changes()
	}
	if s.hosted != nil {
		seq += s.hosted.Changes()
	}
	writeJSON(w, Changes{Schema: changesSchema, Seq: seq, Reads: s.touched.Load(), ReadsOutOfDate: s.readsOutOfDate()})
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
