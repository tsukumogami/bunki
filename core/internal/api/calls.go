package api

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// callTextLimit is how long a request for a call's text may take, the wait for its
// turn included. A record that can't be read by then is answered as unreadable.
const callTextLimit = 10 * time.Second

// callText answers with what one call of a conversation that's open, or that a route
// read a moment ago, was given and answered, read from the record now: of the
// session's own, or with agent in the query of that agent's. Nothing of it is kept or
// logged. The request names the session and the call by bunki's own ids, and only the
// watch loop's tables say where in the record a call is, so no request can say what is
// looked for in it. An agent's id is one of the session's agents', or no file is
// opened.
func (s *Server) callText(w http.ResponseWriter, r *http.Request) {
	id, call := r.PathValue("id"), r.PathValue("call")
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		// What couldn't be read may have named an agent.
		http.Error(w, "not a query", http.StatusBadRequest)
		return
	}
	agent, ofAgent := query.Get("agent"), query.Has("agent")
	if ofAgent && (agent == "" || s.agents == nil) {
		// Read as the session's own, the answer could be another call's.
		http.Error(w, noSuchAgent, http.StatusNotFound)
		return
	}
	if !transcript.IsCallID(call) {
		http.Error(w, "not the id of a call", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.callLimit)
	defer cancel()

	unreadable := pagedata.CallText{Schema: pagedata.CallTextSchema, Session: id, Agent: agent, Call: call, Status: pagedata.CallTextUnreadable}
	t, place, known := s.watch.Call(id, agent, call)
	if !known {
		// No call of it can be found now. The session is looked up, and its record looked
		// for below but not read, only to say which it is: no such session, no record or
		// no such call.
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
	type answered struct {
		doc   pagedata.CallText
		known bool
	}
	answer := make(chan answered, 1)
	go func() {
		defer release(s.callSlot)
		doc, known := s.readCall(ctx, t, agent, place, unreadable)
		answer <- answered{doc, known}
	}()
	select {
	case got := <-answer:
		if !got.known {
			http.Error(w, noSuchAgent, http.StatusNotFound)
			return
		}
		got.doc.Call = call
		writeCallText(w, r, got.doc)
	case <-ctx.Done():
		writeCallText(w, r, unreadable)
	}
}

// readCall reads the text of the call at place, of the session's own or with agent set
// of that agent's, and notes where it was found. known is false when the session has
// no such agent. A panic here would stop bunki-core, and what it says could quote the
// record.
func (s *Server) readCall(ctx context.Context, t tasks.Task, agent string, place transcript.CallPlace, unreadable pagedata.CallText) (doc pagedata.CallText, known bool) {
	defer func() {
		if recover() != nil {
			doc, known = unreadable, true
		}
	}()
	var found transcript.CallPlace
	if known = true; agent == "" {
		doc, found = s.conversations.CallText(ctx, t, place)
	} else {
		doc, found, known = s.agents.CallText(ctx, t, agent, place)
	}
	if doc.Input != nil {
		s.watch.MovedCall(t, agent, found)
	}
	return doc, known
}

// writeCallText writes doc, unless the page has gone.
func writeCallText(w http.ResponseWriter, r *http.Request, doc pagedata.CallText) {
	if r.Context().Err() == nil {
		writeJSON(w, doc)
	}
}
