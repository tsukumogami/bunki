package api

import (
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// A word that names a workspace niwa doesn't list says nothing of who looks at
// a session bunki runs: once the person has left, its request runs out as if
// the word had never come.
func TestAWordForAnUnlistedWorkspace(t *testing.T) {
	s := newHostedStage(t)
	s.says(t, "present", "d1")
	answer := s.ask(bash("make"))
	s.card(t)
	s.says(t, "left", "d1")

	const word = `{"workspace":"/nowhere","task":"d1","state":"present","window":"other","word":1}`
	if rec := postPresence(t, s.srv, word); rec.Code != 404 {
		t.Fatalf("the word gave %d %s, want 404", rec.Code, rec.Body.String())
	}
	s.advance(permreq.LeftWait)
	select {
	case a := <-answer:
		if a.Allow {
			t.Error("the request was allowed")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a word for an unlisted workspace can keep a request answerable")
	}
	doc := s.until(t, "line", func(d pagedata.Conversation) bool { return d.Card == nil && len(d.Items) > 0 })
	if l := doc.Items[len(doc.Items)-1]; l.Reason != pagedata.RefusedLeft {
		t.Errorf("the request ended as %q, want %q", l.Reason, pagedata.RefusedLeft)
	}
}
