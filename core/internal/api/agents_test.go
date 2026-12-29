package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// agentAsks notes what the lister was asked.
type agentAsks struct {
	opened []string
	texts  []string
	window pagedata.ConversationWindow
	during func()
	listed func()
	life   context.Context
	asked  []string
	live   []bool
}

func (a *agentAsks) List(life context.Context, t tasks.Task, live bool) pagedata.Agents {
	a.life = life
	a.asked, a.live = append(a.asked, t.Entry.ID), append(a.live, live)
	if a.listed != nil {
		a.listed()
	}
	return pagedata.Agents{Schema: pagedata.AgentsSchema, Status: pagedata.AgentsNone}
}

func (a *agentAsks) Conversation(t tasks.Task, id string, w pagedata.ConversationWindow) (pagedata.AgentConversation, []transcript.CallPlace, bool) {
	a.opened, a.window = append(a.opened, t.Entry.ID+" "+id), w
	if a.during != nil {
		a.during()
	}
	return pagedata.AgentConversation{Schema: pagedata.AgentConversationSchema, Agent: id}, nil, id == "one"
}

func (a *agentAsks) CallText(_ context.Context, t tasks.Task, id string, p transcript.CallPlace) (pagedata.CallText, transcript.CallPlace, bool) {
	a.texts = append(a.texts, t.Entry.ID+" "+id)
	return pagedata.CallText{Schema: pagedata.CallTextSchema, Session: t.Entry.ID, Agent: id, Status: pagedata.CallTextNotInRecord}, p, id == "one"
}

func TestAgentConversationRoute(t *testing.T) {
	srv, h, _ := stepsServer(map[string]string{"a": "/ws/a"}, newHeldKoto())
	get := func(path string) (int, string) {
		t.Helper()
		rec := <-serve(context.Background(), h, "/api/tasks/"+path)
		return rec.Code, rec.Body.String()
	}
	if code, _ := get("a/agents/one/conversation"); code != http.StatusNotFound {
		t.Errorf("with nothing to read them the answer is %d", code)
	}
	asks := &agentAsks{}
	srv.SetAgents(asks)
	code, body := get("a/agents/one/conversation?before=70&limit=3")
	if code != http.StatusOK || !strings.Contains(body, `"agent":"one"`) || !slices.Equal(asks.opened, []string{"a one"}) ||
		asks.window != (pagedata.ConversationWindow{Limit: 3, Mode: pagedata.WindowBefore, At: 70}) {
		t.Errorf("the answer is %d %s, asked for %v %+v", code, body, asks.opened, asks.window)
	}
	// An id can hold anything once it's decoded. The reader refuses it, and the
	// answer doesn't repeat it.
	if code, body := get("a/agents/..%2Fplanted/conversation"); code != http.StatusNotFound || strings.Contains(body, "planted") {
		t.Errorf("an id with a slash gives %d %s", code, body)
	}
	asks.opened = nil
	// Nothing but these routes looks at an agent.
	get("a/conversation")
	<-serve(context.Background(), h, "/api/tasks")
	if code, _ := get("a/agents/one/conversation?limit=0"); code != http.StatusBadRequest {
		t.Errorf("a limit of 0 gives %d", code)
	}
	if code, _ := get("unlisted/agents/one/conversation"); code != http.StatusNotFound {
		t.Errorf("a session that isn't listed gives %d", code)
	}
	if len(asks.opened) != 0 || len(asks.asked) != 0 {
		t.Errorf("read %v and listed %v", asks.opened, asks.asked)
	}

	// It takes its own places, and gives each back.
	asks.during = func() {
		if len(srv.agentSlots) != 1 || len(srv.convSlots) != 0 {
			t.Errorf("a read holds %d of its places and %d of the conversations'", len(srv.agentSlots), len(srv.convSlots))
		}
	}
	get("a/agents/one/conversation")
	get("a/agents/two/conversation")
	for range agentReads {
		if !take(srv.agentSlots) {
			t.Fatal("a place wasn't given back")
		}
	}
	if code, _ := get("a/agents/one/conversation"); code != http.StatusServiceUnavailable {
		t.Errorf("with its places taken a read gives %d", code)
	}
}

func TestAgentCallRoute(t *testing.T) {
	srv, h, _ := stepsServer(map[string]string{"a": "/ws/a"}, newHeldKoto())
	asks := &agentAsks{}
	srv.SetAgents(asks)
	get := func(path string) (int, string) {
		t.Helper()
		rec := <-serve(context.Background(), h, "/api/tasks/"+path)
		return rec.Code, rec.Body.String()
	}
	if code, body := get("a/calls/0123456789abcdef?agent=one"); code != http.StatusOK || !strings.Contains(body, `"agent":"one"`) || !strings.Contains(body, `"call":"0123456789abcdef"`) {
		t.Errorf("a call of the agent gives %d %s", code, body)
	}
	// The reader refuses an id the session hasn't got, and no answer repeats it.
	for _, id := range []string{"planted", "..%2Fplanted", "planted.jsonl"} {
		if code, body := get("a/calls/0123456789abcdef?agent=" + id); code != http.StatusNotFound || strings.Contains(body, "planted") {
			t.Errorf("a call of agent %s gives %d %s", id, code, body)
		}
	}
	asks.texts = nil
	for path, want := range map[string]int{
		"a/calls/0123456789abcdef?agent=":           http.StatusNotFound,
		"a/calls/0123456789abcdef?agent=%zz":        http.StatusBadRequest,
		"a/calls/0123456789abcdef?agent=one;two":    http.StatusBadRequest,
		"a/calls/planted?agent=one":                 http.StatusBadRequest,
		"unlisted/calls/0123456789abcdef?agent=one": http.StatusNotFound,
	} {
		if code, _ := get(path); code != want || len(asks.texts) != 0 {
			t.Errorf("%s gives %d and reads %v, want %d and nothing", path, code, asks.texts, want)
		}
	}
	// The session's own calls aren't an agent's.
	if get("a/calls/0123456789abcdef"); len(asks.texts) != 0 {
		t.Errorf("a call of the session's reads %v", asks.texts)
	}
}

func TestAgentsRoute(t *testing.T) {
	srv, h, _ := stepsServer(map[string]string{"a": "/ws/a"}, newHeldKoto())
	get := func(id string) (int, pagedata.Agents) {
		t.Helper()
		rec := <-serve(context.Background(), h, "/api/tasks/"+id+"/agents")
		var doc pagedata.Agents
		if rec.Code == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
				t.Fatal(err)
			}
		}
		return rec.Code, doc
	}

	if code, doc := get("a"); code != http.StatusOK || doc.Status != pagedata.AgentsUnreadable || doc.Task.ID != "a" {
		t.Errorf("with nothing to read them the answer is %d %+v", code, doc)
	}
	asks := &agentAsks{}
	srv.SetAgents(asks)
	if code, _ := get("a"); code != http.StatusOK || asks.life == nil {
		t.Errorf("a server with no life of its own gives %d", code)
	}
	life, stop := context.WithCancel(context.Background())
	srv.life = life
	for _, c := range []struct {
		mark string
		live bool
	}{
		{pagedata.MarkWorking, true}, {pagedata.MarkWaiting, true}, {pagedata.MarkYourTurn, false},
		{pagedata.MarkNotRunning, false}, {pagedata.MarkUnknown, false}, {pagedata.MarkGone, false},
	} {
		asks.live = nil
		srv.marker = markedAs(c.mark)
		if code, _ := get("a"); code != http.StatusOK || len(asks.live) != 1 || asks.live[0] != c.live {
			t.Errorf("a session marked %s was asked about as live %v", c.mark, asks.live)
		}
	}
	// While a list is read, the session's own conversation is answered.
	asks.asked = nil
	inside, on := make(chan struct{}), make(chan struct{})
	asks.listed = func() {
		if len(asks.asked) == 1 {
			close(inside)
			<-on
		}
	}
	first := serve(context.Background(), h, "/api/tasks/a/agents")
	<-inside
	if rec := <-serve(context.Background(), h, "/api/tasks/a/conversation"); rec.Code != http.StatusOK || len(asks.asked) != 1 {
		t.Errorf("while a list is read the conversation gives %d, and the lists asked for are %v", rec.Code, asks.asked)
	}
	if len(srv.listSlots) != 1 || len(srv.convSlots) != 0 || len(srv.agentSlots) != 0 {
		t.Error("a list holds another place than its own")
	}
	close(on)
	<-first
	asks.listed = nil
	for range agentLists {
		if !take(srv.listSlots) {
			t.Fatal("a list's place wasn't given back")
		}
	}
	if code, _ := get("a"); code != http.StatusServiceUnavailable {
		t.Errorf("with its places taken a list gives %d", code)
	}
	for range agentLists {
		release(srv.listSlots)
	}
	stop()
	if asks.life.Err() == nil {
		t.Error("a read in the background goes on after the server stops")
	}
	asks.asked = nil
	if code, _ := get("unlisted"); code != http.StatusNotFound || len(asks.asked) != 0 {
		t.Errorf("a session that isn't listed got %d, and was asked about: %v", code, asks.asked)
	}
}
