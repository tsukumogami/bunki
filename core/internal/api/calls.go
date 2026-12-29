package api

import (
	"context"
	"net/http"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// callTextLimit is how long a request for a call's text may take, the wait for its
// turn included. A record that can't be read by then is answered as unreadable.
const callTextLimit = 10 * time.Second

// callText answers with what one call of an open conversation was given and
// answered, read from the record now. Nothing of it is kept or logged. The request
// names the session and the call by bunki's own ids, and only the open
// conversation's table says where in the record a call is, so no request can say
// which file is read or what is looked for in it.
func (s *Server) callText(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("agent") {
		// The call would be looked for in the session's own record, and the answer
		// could be another call's.
		http.Error(w, "a call of an agent can't be read", http.StatusBadRequest)
		return
	}
	id, call := r.PathValue("id"), r.PathValue("call")
	if !transcript.IsCallID(call) {
		http.Error(w, "not the id of a call", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.callLimit)
	defer cancel()

	unreadable := pagedata.CallText{Schema: pagedata.CallTextSchema, Session: id, Call: call, Status: pagedata.CallTextUnreadable}
	t, place, open := s.watch.Call(id, call)
	if !open {
		read := s.lookupRead(ctx)
		if read == nil {
			writeCallText(w, r, unreadable)
			return
		}
		var listed bool
		found, _, _, _ := s.listFrom(read)
		for _, f := range found {
			if f.Entry.ID == id {
				t, listed = f, true
				break
			}
		}
		switch {
		case !listed && s.watch.MayLack(read, id):
			listUnread(w)
			return
		case !listed:
			http.Error(w, noSuchSession, http.StatusNotFound)
			return
		}
	}

	select {
	case s.callSlot <- struct{}{}:
	case <-ctx.Done():
		writeCallText(w, r, unreadable)
		return
	}
	// The read holds the slot until it has ended, which for a record on a disk that
	// doesn't answer can be long after the request has.
	answer := make(chan pagedata.CallText, 1)
	go func() {
		defer release(s.callSlot)
		answer <- s.readCall(ctx, t, place, unreadable)
	}()
	select {
	case doc := <-answer:
		doc.Call = call
		writeCallText(w, r, doc)
	case <-ctx.Done():
		writeCallText(w, r, unreadable)
	}
}

// readCall reads the text of the call at place, and notes where it was found. A
// panic here would stop bunki-core, and what it says could quote the record.
func (s *Server) readCall(ctx context.Context, t tasks.Task, place transcript.CallPlace, unreadable pagedata.CallText) (doc pagedata.CallText) {
	defer func() {
		if recover() != nil {
			doc = unreadable
		}
	}()
	doc, found := s.conversations.CallText(ctx, t, place)
	if doc.Input != nil {
		s.watch.NoteCalls(t, []transcript.CallPlace{found})
	}
	return doc
}

// writeCallText writes doc, unless the page has gone.
func writeCallText(w http.ResponseWriter, r *http.Request, doc pagedata.CallText) {
	if r.Context().Err() == nil {
		writeJSON(w, doc)
	}
}
