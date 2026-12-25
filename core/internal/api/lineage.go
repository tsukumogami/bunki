package api

import (
	"context"
	"net/http"
	"path/filepath"

	"github.com/tsukumogami/bunki/core/internal/lineage"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// LineageReader runs niwa's lineage listing in a workspace's folder.
// niwarun.Runner is the real one.
type LineageReader interface {
	Lineage(ctx context.Context, dir string) (niwarun.Result, error)
}

// SetLineage has the server read lineage through r. Without it, every
// workspace's lineage answers unreadable and the list shows flat.
func (s *Server) SetLineage(r LineageReader) {
	s.watch.SetLineage(r.Lineage)
}

// lineageDoc answers which listed sessions of one workspace root were
// dispatched by which. The root must be, character for character, the
// workspace root of a session the list shows now: that is checked before
// anything runs, so the folder niwa is started in is always one niwa itself
// reported, never one a request made up. A root that only looks like a
// listed one (a trailing slash, a `..`, a second layer of percent-encoding)
// is not a listed one, and gets 404.
//
// That 404 is only for a session list that was read and doesn't hold the
// root. While the list itself can't be read, no root is known to be listed
// or not, so an absolute root gets the same 200 saying unreadable that a
// failed lineage read gives, and still nothing runs: a 404 there would tell
// the page the root is gone when the read only failed for now.
//
// Whatever goes wrong with niwa's side, a non-zero exit, output that isn't
// the document, no answer in time, is a 200 saying unreadable with no links,
// so one workspace's failure reads the same to the page however it failed
// and never touches another workspace's answer.
func (s *Server) lineageDoc(w http.ResponseWriter, r *http.Request) {
	root := r.URL.Query().Get("root")
	if root == "" || !filepath.IsAbs(root) {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	found, _, unread, ok := s.listFrom(r.Context(), s.lookupRead(r.Context()))
	if !ok {
		// The request ended before the list was read; nobody is there to
		// answer.
		return
	}
	doc := pagedata.Lineage{
		Schema:        pagedata.LineageSchema,
		WorkspaceRoot: root,
		Status:        pagedata.StatusUnreadable,
		Links:         []pagedata.LineageLink{},
	}
	listed := false
	for _, t := range found {
		if t.Entry.WorkspaceRoot == root {
			listed = true
			break
		}
	}
	if !listed {
		if unread {
			writeJSON(w, doc)
			return
		}
		http.Error(w, "no listed session has that workspace root", http.StatusNotFound)
		return
	}

	entries, read, ok := s.watch.Lineage(r.Context(), root)
	if !ok {
		return
	}
	if read {
		// Each request joins niwa's entries to the list it read itself, so
		// the ids it answers are ids of the list that request saw.
		doc.Status = pagedata.StatusOK
		doc.Links = lineage.Join(entries, found, root)
	}
	writeJSON(w, doc)
}
