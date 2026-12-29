package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// agentAsks notes what the lister was asked.
type agentAsks struct {
	life  context.Context
	asked []string
	live  []bool
}

func (a *agentAsks) List(life context.Context, t tasks.Task, live bool) pagedata.Agents {
	a.life = life
	a.asked, a.live = append(a.asked, t.Entry.ID), append(a.live, live)
	return pagedata.Agents{Schema: pagedata.AgentsSchema, Status: pagedata.AgentsNone}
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
	stop()
	if asks.life.Err() == nil {
		t.Error("a read in the background goes on after the server stops")
	}
	asks.asked = nil
	if code, _ := get("unlisted"); code != http.StatusNotFound || len(asks.asked) != 0 {
		t.Errorf("a session that isn't listed got %d, and was asked about: %v", code, asks.asked)
	}
}
