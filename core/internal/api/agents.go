package api

import (
	"context"
	"net/http"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// agentReads is how many reads of an agent's conversation may run at once. They
// take none of the session conversations' places.
const agentReads = 2

// agentLists is how many lists of agents may be read at once. One reads up to a
// few MiB in the request, and two of the same session wait for each other.
const agentLists = 4

// noSuchAgent answers for an agent the session has no file of. It doesn't repeat
// the id it was asked for.
const noSuchAgent = "that session has no such agent"

// AgentReader reads what's known of the agents a session started.
// transcript.Agents is the real one.
//
// List lists them. live says the session is working or waiting on the person,
// and what it reads in the background ends with life. Conversation reads a window
// of the conversation of agent id and says where its calls are, and CallText the
// text of one of them, with where it is now. Both are false when the session has no
// such agent.
type AgentReader interface {
	List(life context.Context, t tasks.Task, live bool) pagedata.Agents
	Conversation(t tasks.Task, id string, w pagedata.ConversationWindow) (pagedata.AgentConversation, []transcript.CallPlace, bool)
	CallText(ctx context.Context, t tasks.Task, id string, p transcript.CallPlace) (pagedata.CallText, transcript.CallPlace, bool)
}

// SetAgents has the server read the sessions' agents through a.
func (s *Server) SetAgents(a AgentReader) {
	s.agents, s.agentSlots, s.listSlots = a, make(chan struct{}, agentReads), make(chan struct{}, agentLists)
}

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
	if !take(s.listSlots) {
		busy(w)
		return
	}
	doc := func() pagedata.Agents {
		defer release(s.listSlots)
		return s.agents.List(life, t, mark == pagedata.MarkWorking || mark == pagedata.MarkWaiting)
	}()
	writeJSON(w, doc)
}

// agentConversation answers a bunki.agent/v1 document: a window of the
// conversation of one agent of a listed session, picked as the session's own is.
func (s *Server) agentConversation(w http.ResponseWriter, r *http.Request) {
	window, ok := conversationWindow(r.URL.Query())
	if !ok {
		http.Error(w, "limit must be 1 to 500, and from or before, not both, a byte offset", http.StatusBadRequest)
		return
	}
	t, _, ok := s.findListed(w, r)
	if !ok {
		return
	}
	if s.agents == nil {
		http.Error(w, noSuchAgent, http.StatusNotFound)
		return
	}
	if !take(s.agentSlots) {
		busy(w)
		return
	}
	agent := r.PathValue("agent")
	doc, calls, ok := func() (pagedata.AgentConversation, []transcript.CallPlace, bool) {
		// The place is for the read, not for as long as the answer takes.
		defer release(s.agentSlots)
		return s.agents.Conversation(t, agent, window)
	}()
	if !ok {
		http.Error(w, noSuchAgent, http.StatusNotFound)
		return
	}
	s.watch.NoteCalls(t, agent, calls)
	writeJSON(w, doc)
}
