package api

import (
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/refusal"
)

// onSessions are the routes that act on a session, with a body for each way they
// do, and elsewhere those that change something else. A new route goes in one of
// the two.
var (
	onSessions = map[string][]string{
		"POST /api/tasks/{id}/messages": {
			`{"text":"heron","mode":"now"}`, `{"text":"heron","mode":"interrupt"}`,
			`{"text":"heron","mode":"decline"}`, `{"text":"heron","mode":"hold"}`,
		},
		"POST /api/tasks/{id}/remove":              {""},
		"DELETE /api/tasks/{id}/held":              {""},
		"POST /api/tasks/{id}/held/{message}/send": {`{"mode":"interrupt"}`, `{"mode":"decline"}`},
		"POST /api/tasks/{id}/requests/{request}":  {`{"answer":"allow"}`, `{"answer":"deny"}`},
	}
	elsewhere = []string{
		"POST /api/session", "POST /api/tasks", "POST /api/makes", "POST /api/makes/{id}/retry",
		"DELETE /api/makes/{id}", "POST /api/presence",
		// koto records this one, and niwa isn't asked.
		"POST /api/tasks/{id}/needs/{session}/{decision}/answer",
		// These only have sessions read.
		"POST /api/feed", "PUT /api/feed/{feed}/interest", "POST /api/refresh",
	}
)

// Every route is a GET or in one of the two lists, and each list names only routes
// there are.
func TestEveryRouteThatActsIsListed(t *testing.T) {
	src, err := os.ReadFile("api.go")
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for route := range onSessions {
		listed[route] = true
	}
	for _, route := range elsewhere {
		listed[route] = true
	}
	routes := regexp.MustCompile(`mux\.Handle(?:Func)?\("([A-Z]+ [^"]+)"`).FindAllStringSubmatch(string(src), -1)
	if all := strings.Count(string(src), "mux.Handle"); len(routes) != all {
		t.Errorf("read %d of %d routes", len(routes), all)
	}
	for _, r := range routes {
		if !listed[r[1]] && !strings.HasPrefix(r[1], "GET ") {
			t.Errorf("%s is in neither list: does it act on a session?", r[1])
		}
		delete(listed, r[1])
	}
	for route := range listed {
		t.Errorf("%s is listed and isn't a route", route)
	}
}

// Nothing a person does to a session that is bunki's own, or may be, reaches niwa.
func TestNothingForAnOwnSessionReachesNiwa(t *testing.T) {
	const task = "d2" // which niwa lists with session id s2, and Hosted doesn't own
	for _, c := range []struct {
		name string
		set  func(*ownStage)
		task string
		why  string // of a message, "" when it's bunki's to send
		said string // of a removal
	}{
		{"its own", func(*ownStage) {}, "d1", "", OwnNotRemovedSentence},
		{"its log lost niwa's id", func(s *ownStage) { s.m.own.ID, s.m.own.DispatchID = "s2", "" }, task, refusal.OwnSession, OwnNotRemovedSentence},
		{"its own couldn't be opened", func(s *ownStage) { s.srv.SetOwnUnread() }, task, refusal.OwnUnplaced, OwnUnplacedNotRemovedSentence},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newOwnStage(t) // it fails when niwa is given a message
			gone := &remover{answer: niwarun.Answer{Outcome: niwarun.Removed}}
			s.srv.SetRemover(gone)
			c.set(s)
			for route, bodies := range onSessions {
				method, path, _ := strings.Cut(route, " ")
				for _, body := range bodies {
					m, err := s.st.Hold(held.Task{ID: c.task, SessionID: "s2", Target: "s2", Workspace: "/ws"}, "heron")
					if err != nil {
						t.Fatal(err)
					}
					path := strings.NewReplacer("{id}", c.task, "{request}", "r1", "{message}", m.ID).Replace(path)
					rec := send(t, s.h, method, path, body, acting)
					var got ActResult
					_ = json.Unmarshal(rec.Body.Bytes(), &got)
					switch {
					case strings.HasSuffix(route, "/remove"):
						if rec.Code != http.StatusOK || got.Result != resultRefused || got.Sentence != c.said {
							t.Errorf("%s: %d %s", route, rec.Code, rec.Body)
						}
					case strings.HasSuffix(route, "/messages") && c.why != "":
						if rec.Code != http.StatusOK || got.Result != resultRefused || got.Reason != c.why || got.Sentence != refusal.Sentence(c.why) {
							t.Errorf("%s %s: %d %s", route, body, rec.Code, rec.Body)
						}
					case strings.HasSuffix(route, "/send") && c.why != "":
						// While bunki can't tell whose the session is, the message waits.
						want, why := resultRefused, c.why
						if why == refusal.OwnUnplaced {
							want, why = resultHeld, ""
						}
						if rec.Code != http.StatusOK || got.Result != want || got.Reason != why {
							t.Errorf("%s %s: %d %s", route, body, rec.Code, rec.Body)
						}
					}
				}
			}
			if calls := gone.ran(); len(calls) != 0 {
				t.Errorf("niwa was asked to remove %q", calls)
			}
			// The held messages' loop asks the same.
			if s.srv.KeptFromNiwa(c.task, "s2") == "" {
				t.Error("the held messages' loop would send to niwa")
			}
		})
	}
	s := newOwnStage(t)
	if why := s.srv.KeptFromNiwa("d3", "s3"); why != "" {
		t.Errorf("niwa's own session is kept from it: %s", why)
	}
}
