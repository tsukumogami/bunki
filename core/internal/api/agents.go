package api

import (
	"context"
	"net/http"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// AgentLister lists the agents a session started. live says the session is
// working or waiting on the person, and what it reads in the background ends
// with life. transcript.Agents is the real one.
type AgentLister interface {
	List(life context.Context, t tasks.Task, live bool) pagedata.Agents
}

// SetAgents has the server list each session's agents through l.
func (s *Server) SetAgents(l AgentLister) { s.agents = l }

// taskAgents answers the bunki.agents/v1 document of a listed session: the
// agents it started. Nothing but this request reads the agents' files. When
// there's much to read it answers that it's still reading, and the read goes on
// after the request, until the server stops.
func (s *Server) taskAgents(w http.ResponseWriter, r *http.Request) {
	t, _, ok := s.findListed(w, r)
	if !ok {
		return
	}
	if s.agents == nil {
		writeJSON(w, pagedata.Agents{
			Schema: pagedata.AgentsSchema,
			Task:   pagedata.ConversationTask{ID: t.Entry.ID, Name: t.Entry.Name},
			Status: pagedata.AgentsUnreadable,
		})
		return
	}
	life := s.life
	if life == nil {
		life = context.Background()
	}
	mark := s.markOf(t)
	writeJSON(w, s.agents.List(life, t, mark == pagedata.MarkWorking || mark == pagedata.MarkWaiting))
}
