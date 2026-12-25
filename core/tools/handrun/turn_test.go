package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// talk answers a run in bunki-core's place and plays the session, which moves
// on only as the run asks for something. A test can so have it move between
// two of the run's reads.
type talk struct {
	mu    sync.Mutex
	h     *hand
	mark  string
	items []pagedata.Item
	card  *pagedata.Card
	sent  []string
	// take is what the session does with a message.
	take func(text string)
	// listing, when set, answers the next read of the list with the mark it
	// returns, in place of mark, and may move the session on.
	listing func() string
	// unread has the next read of the conversation fail.
	unread bool
}

// begin starts a turn. bunki closes the last turn it reads, ended or not.
func (s *talk) begin(text string) {
	s.mark = pagedata.MarkWorking
	s.items = append(s.items, pagedata.Item{ID: fmt.Sprintf("p%d", len(s.items)), Kind: pagedata.KindPrompt, Text: text},
		pagedata.Item{Kind: pagedata.KindNoClosing})
}

// end ends the turn begun last with reply.
func (s *talk) end(reply string) {
	s.mark, s.card = pagedata.MarkYourTurn, nil
	s.items[len(s.items)-1] = pagedata.Item{Kind: pagedata.KindClosing, Text: reply}
}

// request stops the turn begun last on a request for the n-th command.
func (s *talk) request(n string) {
	s.mark = pagedata.MarkWaiting
	s.card = &pagedata.Card{ID: "request-1", Tool: "Bash", Text: s.h.script + " " + n}
}

// arrive has the next read of the list say the person's turn, as before a
// prompt that arrives right after it. The turn has ended by the read after.
func (s *talk) arrive(text string) {
	s.listing = func() string {
		s.begin(text)
		s.listing = func() string {
			s.end("DONE")
			return s.mark
		}
		return pagedata.MarkYourTurn
	}
}

func (s *talk) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var answer any
	switch path := r.URL.Path; {
	case path == "/api/tasks":
		mark := s.mark
		if next := s.listing; next != nil {
			s.listing = nil
			mark = next()
		}
		e := pagedata.TaskEntry{ID: dispatchID, Name: dispatchID, Mark: mark}
		if mark == pagedata.MarkWaiting {
			e.Wait = &pagedata.Wait{Kind: pagedata.WaitQuestion}
		}
		answer = pagedata.TaskList{Tasks: []pagedata.TaskEntry{e}}
	case strings.HasSuffix(path, "/conversation"):
		doc := pagedata.Conversation{Status: pagedata.StatusOK, Items: s.items, Card: s.card}
		if s.unread {
			s.unread, doc = false, pagedata.Conversation{Status: "unreadable"}
		}
		answer = doc
	case strings.HasSuffix(path, "/messages"):
		var body struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.sent = append(s.sent, body.Text)
		s.take(body.Text)
		answer = map[string]string{"result": delivered}
	case strings.Contains(path, "/requests/"):
		s.end("REFUSED")
		answer = map[string]bool{"applied": true}
	default:
		http.NotFound(w, r)
		return
	}
	_ = json.NewEncoder(w).Encode(answer)
}

// newTalk is a run and the session it talks to, at the person's turn after the
// first prompt.
func newTalk(t *testing.T) (*hand, *talk) {
	t.Helper()
	b := newBench(t)
	b.clock = newHandClock()
	h, err := newHand(b.tool)
	if err != nil {
		t.Fatal(err)
	}
	s := &talk{h: h}
	s.begin("the first")
	s.end("READY")
	server := httptest.NewServer(s)
	t.Cleanup(server.Close)
	h.core = &core{base: server.URL + "/"}
	h.session = session{task: dispatchID, id: sessionID}
	h.dispatched = true
	h.lim.poll = time.Second
	return h, s
}

// TestSentOnceMore sends a prompt again only when its turn has ended without
// what should follow, and not when that comes between the run's read of the
// conversation and its read of the mark, or right after the mark.
func TestSentOnceMore(t *testing.T) {
	message := func(h *hand) fault { return h.message(context.Background()) }
	ask := func(h *hand) fault {
		card, f := h.ask(context.Background(), 1)
		if f == "" && card == nil {
			return "no fault and no request"
		}
		return f
	}
	reply := func(s *talk) { s.end("GOT PING2") }
	request := func(s *talk) { s.request("1") }
	for _, c := range []struct {
		name   string
		do     func(*hand) fault
		text   string
		first  func(s *talk) // once the first one's turn has begun
		follow func(s *talk) // what should follow, and does at once the second time
		again  bool
	}{
		{"a reply between the two reads", message, "PING2", func(s *talk) {
			s.listing = func() string {
				reply(s)
				return s.mark
			}
		}, reply, false},
		// The look that fails is between two that find the turn ended.
		{"a reply after a look that fails", message, "PING2", func(s *talk) {
			s.listing = func() string {
				s.unread = true
				s.listing = func() string {
					reply(s)
					return s.mark
				}
				return pagedata.MarkYourTurn
			}
		}, reply, false},
		{"a request right after the mark", ask, "RUN 1", func(s *talk) {
			s.listing = func() string {
				request(s)
				return pagedata.MarkYourTurn
			}
		}, request, false},
		{"a turn that ends without the reply", message, "PING2", func(s *talk) { s.end("Hello.") }, reply, true},
		{"a turn that ends without the request", ask, "RUN 1", func(s *talk) { s.end("Hello.") }, request, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, s := newTalk(t)
			s.take = func(text string) {
				s.begin(text)
				if len(s.sent) == 1 {
					c.first(s)
				} else {
					if h.has("release", 1) {
						t.Error("the command asked for again was let go before it ran")
					}
					c.follow(s)
				}
			}
			if f := c.do(h); f != "" {
				t.Errorf("got %q, want a pass", f)
			}
			sent, notes := []string{c.text}, []string(nil)
			if c.again {
				sent = append(sent, c.text)
				notes = []string{"The session didn't follow " + c.text + " in time, so it was sent once more."}
			}
			if !slices.Equal(s.sent, sent) || !slices.Equal(h.notes, notes) {
				t.Errorf("the messages were %q and the notes %q, want %q and %q", s.sent, h.notes, sent, notes)
			}
		})
	}
}

// TestNotAskedAgainOnceFree has the file that lets a command end stay where it
// is: the command would end as soon as it ran, so it isn't asked for again.
func TestNotAskedAgainOnceFree(t *testing.T) {
	h, s := newTalk(t)
	// A folder that holds something can't be removed as a file is.
	if err := os.MkdirAll(filepath.Join(h.file("release", 1), "stays"), 0o700); err != nil {
		t.Fatal(err)
	}
	s.take = func(text string) {
		s.begin(text)
		s.end("Hello.")
	}
	if card, f := h.ask(context.Background(), 1); card != nil || f != stillFree {
		t.Errorf("got %+v and %q, want no request and %q", card, f, stillFree)
	}
	if !slices.Equal(s.sent, []string{"RUN 1"}) || len(h.notes) != 0 {
		t.Errorf("the messages were %q and the notes %q, want RUN 1 once and no note", s.sent, h.notes)
	}
}

// TestReadyWaitsForTheTurn has a prompt arrive right after a mark that still
// says the person's turn: the session isn't ready until that turn has ended.
func TestReadyWaitsForTheTurn(t *testing.T) {
	for name, set := range map[string]func(s *talk){
		"the first prompt": func(s *talk) {
			s.items = nil
			s.arrive("the first")
		},
		"the message that declines a question": func(s *talk) {
			s.begin("QUESTION")
			s.mark = pagedata.MarkWaiting
			s.take = func(text string) {
				s.mark = pagedata.MarkYourTurn
				s.arrive(text)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, s := newTalk(t)
			set(s)
			if f := h.ready(context.Background()); f != "" {
				t.Errorf("got %q, want the session ready", f)
			}
			if s.mark != pagedata.MarkYourTurn || !strings.Contains(s.items[len(s.items)-1].Text, "DONE") {
				t.Errorf("the session was called ready with its mark at %q and its items %+v", s.mark, s.items)
			}
		})
	}
}
