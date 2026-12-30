package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// page answers a run in bunki-core's place, so that a test can say what bunki
// couldn't read, and when. It plays the session too: at the person's turn
// until a RUN message, then waiting on a request, then at the turn's end.
type page struct {
	mu       sync.Mutex
	h        *hand
	unlisted bool // the session isn't in the list
	items    []pagedata.Item
	card     *pagedata.Card
	held     string // the message left for the session, sent by its id alone
	// Once the request is answered, or from the start with early, this many
	// reads of the list, and of the conversation, come back unread.
	noList, noTalk int
	early          bool
	answered       bool
	silent         bool // the answer doesn't say that the request was declined
}

// forever is more reads than a step makes.
const forever = 1 << 30

func (p *page) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	spoiled := func(left *int) bool {
		if !p.early && !p.answered || *left == 0 {
			return false
		}
		*left--
		return true
	}
	settle := func(reply string) {
		if p.card != nil {
			p.card, p.answered = nil, true
		}
		p.items = append(p.items, pagedata.Item{Kind: pagedata.KindClosing, Text: reply})
	}
	var answer any
	switch path := r.URL.Path; {
	case path == "/api/tasks":
		list := pagedata.TaskList{}
		switch {
		case spoiled(&p.noList):
			list.Problems = []pagedata.Problem{{Subject: "niwa", Error: "the list can't be read"}}
		case !p.unlisted:
			mark := pagedata.MarkYourTurn
			if p.card != nil {
				mark = pagedata.MarkWaiting
			}
			e := pagedata.TaskEntry{ID: dispatchID, Name: listedName(p.h), Mark: mark}
			if p.held != "" {
				e.Held = &pagedata.Held{ID: "message-1", State: pagedata.HeldWaiting, Text: p.held}
			}
			list.Tasks = []pagedata.TaskEntry{e}
		}
		answer = list
	case strings.HasSuffix(path, "/conversation"):
		doc := pagedata.Conversation{Status: pagedata.StatusOK, Items: p.items, Card: p.card}
		if spoiled(&p.noTalk) {
			doc = pagedata.Conversation{Status: "unreadable"}
		}
		answer = doc
	case strings.HasSuffix(path, "/messages"):
		var sent struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&sent)
		if p.card != nil {
			p.held = sent.Text
			answer = map[string]string{"result": held}
			break
		}
		p.items = append(p.items, pagedata.Item{Kind: pagedata.KindPrompt, Text: sent.Text})
		if n, ok := strings.CutPrefix(sent.Text, "RUN "); ok {
			p.card = &pagedata.Card{ID: "request-1", Tool: "Bash", Text: p.h.script + " " + n}
		} else {
			settle("GOT " + sent.Text)
		}
		answer = map[string]string{"result": delivered}
	case strings.HasSuffix(path, "/held/message-1/send"):
		var press struct {
			Mode    string `json:"mode"`
			Request string `json:"request"`
		}
		_ = json.NewDecoder(r.Body).Decode(&press)
		if p.held == "" || p.card == nil || press.Mode != "decline" || press.Request != p.card.ID {
			http.NotFound(w, r)
			return
		}
		p.items = append(p.items, pagedata.Item{Kind: pagedata.KindPrompt, Text: p.held})
		settle("GOT " + p.held)
		p.held = ""
		answer = map[string]any{"result": delivered, "request_declined": !p.silent}
	case strings.Contains(path, "/requests/"):
		settle("REFUSED")
		answer = map[string]bool{"applied": true}
	default:
		http.NotFound(w, r)
		return
	}
	_ = json.NewEncoder(w).Encode(answer)
}

// open has h talk to p in place of a bunki-core.
func (p *page) open(t *testing.T, h *hand) {
	t.Helper()
	p.h = h
	p.items = []pagedata.Item{{Kind: pagedata.KindPrompt, Text: "the first"}, {Kind: pagedata.KindClosing, Text: "REFUSED"}}
	server := httptest.NewServer(p)
	t.Cleanup(server.Close)
	h.core = &core{base: server.URL + "/"}
	h.session = session{task: dispatchID, id: sessionID}
	h.dispatched = true
	h.lim.poll = time.Second
}

// The step passes only when bunki says that the request ended as declined.
func TestDeclineHearsThatTheRequestWasDeclined(t *testing.T) {
	for silent, want := range map[bool]fault{false: "", true: "bunki sent the message but didn't say that the request was declined"} {
		b := newBench(t)
		b.clock = newHandClock()
		h, err := newHand(b.tool)
		if err != nil {
			t.Fatal(err)
		}
		p := &page{silent: silent}
		p.open(t, h)
		if f := h.decline(context.Background()); f != want {
			t.Errorf("silent %v: got %q, want %q", silent, f, want)
		}
	}
}

// TestUnreadIsNotGone takes each look that ends because something is no longer
// there through a bunki that can't read its source. bunki answers all the
// same, with nothing in the answer, which must not pass for the thing being
// gone: it's looked at again, and at the limit the step says what couldn't be
// read.
func TestUnreadIsNotGone(t *testing.T) {
	steps := map[string]func(*hand, context.Context) fault{
		"the denied request":            (*hand).deny,
		"the declined request":          (*hand).decline,
		"any request, before a message": (*hand).ready,
	}
	for name, do := range steps {
		early := strings.HasPrefix(name, "any")
		for _, c := range []struct {
			name           string
			noList, noTalk int
			want           fault
		}{
			{"with the list unreadable", forever, 0, listUnread},
			{"with the conversation unreadable", 0, forever, talkUnread},
			{"with the list unreadable for a while", 3, 0, ""},
			{"with the conversation unreadable for a while", 0, 3, ""},
		} {
			t.Run(name+" "+c.name, func(t *testing.T) {
				b := newBench(t)
				b.clock = newHandClock()
				h, err := newHand(b.tool)
				if err != nil {
					t.Fatal(err)
				}
				p := &page{noList: c.noList, noTalk: c.noTalk, early: early}
				p.open(t, h)
				if f := do(h, context.Background()); f != c.want {
					t.Errorf("got %q, want %q", f, c.want)
				}
			})
		}
	}

	// Unread, the first turn is neither said to have ended nor to be going on.
	// Only a list that was read can say that the session isn't in it.
	for name, c := range map[string]struct {
		noList, noTalk int
		unlisted       bool
		want           fault
	}{
		"with the list unreadable":                              {forever, 0, false, listUnread},
		"with the conversation unreadable":                      {0, forever, false, talkUnread},
		"with both unreadable":                                  {forever, forever, false, listUnread},
		"with the session not listed":                           {0, 0, true, notListed},
		"with the session not listed and no conversation":       {0, forever, true, notListed},
		"with the session not listed and the list unreadable":   {forever, 0, true, listUnread},
		"with the session not listed once the list can be read": {3, 0, true, notListed},
	} {
		t.Run("the question "+name, func(t *testing.T) {
			b := newBench(t)
			b.clock = newHandClock()
			h, err := newHand(b.tool)
			if err != nil {
				t.Fatal(err)
			}
			p := &page{noList: c.noList, noTalk: c.noTalk, unlisted: c.unlisted, early: true}
			p.open(t, h)
			if f := h.question(context.Background()); f != c.want {
				t.Errorf("got %q, want %q", f, c.want)
			}
		})
	}

	for _, c := range []struct {
		name   string
		noList int
		want   fault
	}{
		{"with the list unreadable", forever, listUnread},
		{"with the list unreadable for a while", 3, ""},
	} {
		t.Run("the removed session "+c.name, func(t *testing.T) {
			b := newBench(t)
			b.clock = newHandClock()
			if err := b.check(context.Background()); err != nil {
				t.Fatal(err)
			}
			h, err := newHand(b.tool)
			if err != nil {
				t.Fatal(err)
			}
			b.list(listedName(h))
			p := &page{unlisted: true, noList: c.noList, early: true}
			p.open(t, h)
			h.session.path = b.instancePath()
			if r := removeRecorded(context.Background(), t, h); !r.clean || r.fault != c.want {
				t.Errorf("got %+v, want the session removed and %q", r, c.want)
			}
			b.onlyOurs()
		})
	}
}
