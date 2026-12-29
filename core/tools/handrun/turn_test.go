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
	b     *bench
	h     *hand
	mark  string
	items []pagedata.Item
	card  *pagedata.Card
	// notice stands in the conversation while a question is open.
	notice *pagedata.Notice
	// sent are the messages bunki was asked to send and those niwa was, by whom in
	// throughBunki and seen.
	sent         []string
	throughBunki int
	seen         int
	// take is what the session does with a message.
	take func(text string)
	// refusing, when set, says that niwa refuses every message.
	refusing bool
	// listing, when set, answers the next read of the list with the mark it
	// returns, in place of mark, and may move the session on.
	listing func() string
	// unread has the next read of the conversation fail.
	unread bool
	// missing, when set, says whether bunki doesn't list the session, which then
	// has no conversation either.
	missing func() bool
	// recent, when set, is how many items a read that asks for no number of its
	// own gets; most is the same for one that does.
	recent, most int
}

// begin starts a turn. bunki closes the last turn it reads, ended or not.
func (s *talk) begin(text string) {
	s.mark, s.notice = pagedata.MarkWorking, nil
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

// question stops the turn begun last on a question.
func (s *talk) question() {
	s.mark = pagedata.MarkWaiting
	s.notice = &pagedata.Notice{Kind: pagedata.WaitQuestion, Attach: "attach to it"}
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

// niwas has the session take each message the run gave the stand-in niwa itself
// since the last look.
func (s *talk) niwas() {
	calls := s.b.verbs("retask")
	for _, c := range calls[s.seen:] {
		s.seen++
		text := c.Args[len(c.Args)-1]
		s.sent = append(s.sent, text)
		if !s.refusing {
			s.take(text)
		}
	}
}

func (s *talk) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.niwas()
	var answer any
	switch path := r.URL.Path; {
	case s.missing != nil && s.missing():
		if path != "/api/tasks" {
			http.NotFound(w, r)
			return
		}
		answer = pagedata.TaskList{}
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
		doc := pagedata.Conversation{Status: pagedata.StatusOK, Items: s.items, Card: s.card, Notice: s.notice}
		most := s.recent
		if r.URL.Query().Get("limit") != "" {
			most = s.most
		}
		if over := len(doc.Items) - most; most > 0 && over > 0 {
			doc.Items, doc.Earlier = doc.Items[over:], true
		}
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
		s.throughBunki++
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

// lastLook reports whether a step that begins now has come to its last look.
func (s *talk) lastLook() func() bool {
	end := s.h.clock.Now().Add(s.h.lim.reply)
	return func() bool { return !s.h.clock.Now().Before(end) }
}

// newTalk is a run and the session it talks to, at the person's turn after a
// first prompt that ended with no question open.
func newTalk(t *testing.T) (*hand, *talk) {
	t.Helper()
	b := newBench(t)
	b.clock = newHandClock()
	h, err := newHand(b.tool)
	if err != nil {
		t.Fatal(err)
	}
	h.niwa = newNiwa(filepath.Join(b.l.NiwaDir, "niwa"), b.environ, []string{"/bin", "/usr/bin"}, "stand-in-key")
	s := &talk{b: b, h: h}
	s.begin("the first")
	s.end("REFUSED")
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

// TestQuestion takes the first turn to each of its ends, and then has the next
// step that sends something make its clean start: a question that is open by
// then is declined once, and nothing is sent otherwise.
func TestQuestion(t *testing.T) {
	const (
		none = "the session ended its first turn without a question open, so bunki had none to show"
		late = "within the time, bunki showed neither a question with its notice and attach command nor a confirmed end of the first turn"
	)
	listed := func(s *talk) {
		s.missing = nil
		s.end("REFUSED")
	}
	for _, c := range []struct {
		name  string
		set   func(s *talk) // the first turn, just begun
		want  fault
		whole bool          // the step takes all the time it has
		then  func(s *talk) // what comes before the next step that sends something
		sent  []string      // by that step's clean start
	}{
		{"a question that is open", (*talk).question, "", false, nil, []string{"NEXT"}},
		{"a question that opens while it's looked for", func(s *talk) {
			s.listing = func() string {
				s.question()
				return pagedata.MarkWorking
			}
		}, "", false, nil, []string{"NEXT"}},
		// Until the prompt is there, the session reads as at the person's turn.
		{"a first prompt that arrives late", func(s *talk) {
			items := s.items
			s.items, s.mark = nil, pagedata.MarkYourTurn
			s.listing = func() string {
				s.listing = func() string {
					s.items = items
					s.question()
					return pagedata.MarkYourTurn
				}
				return pagedata.MarkYourTurn
			}
		}, "", false, nil, []string{"NEXT"}},
		{"a turn that ends without one", func(s *talk) { s.end("REFUSED") }, none, false, nil, nil},
		{"a turn that doesn't end", func(*talk) {}, late, true, func(s *talk) { s.end("REFUSED") }, nil},
		{"a question that opens after the wait", func(*talk) {}, late, true, (*talk).question, []string{"NEXT"}},
		{"a question that opens as the clean start begins", func(*talk) {}, late, true, func(s *talk) {
			s.listing = func() string {
				s.question()
				return pagedata.MarkWorking
			}
		}, []string{"NEXT"}},
		{"a question with no attach command", func(s *talk) {
			s.question()
			s.notice.Attach = ""
		}, late, true, nil, []string{"NEXT"}},
		{"a question with no notice", func(s *talk) {
			s.question()
			s.notice = nil
		}, late, true, nil, []string{"NEXT"}},
		// No second look confirms this end, so the turn isn't said to have ended,
		// nor to be going on.
		{"a turn that ends at the last look", func(s *talk) {
			last := s.lastLook()
			var look func() string
			look = func() string {
				if last() {
					s.end("REFUSED")
				} else {
					s.listing = look
				}
				return s.mark
			}
			s.listing = look
		}, late, true, nil, nil},
		{"a session bunki doesn't list", func(s *talk) {
			s.missing = func() bool { return true }
		}, notListed, true, listed, nil},
		{"a session bunki lists no more at the last look", func(s *talk) {
			s.missing = s.lastLook()
		}, notListed, true, listed, nil},
		{"a session bunki lists only at the last look", func(s *talk) {
			last := s.lastLook()
			s.missing = func() bool { return !last() }
		}, late, true, listed, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, s := newTalk(t)
			s.items = nil
			s.begin("the first")
			c.set(s)
			s.take = func(text string) {
				s.begin(text)
				s.end("GOT " + text)
			}
			from := h.clock.Now()
			if f := h.question(context.Background()); f != c.want {
				t.Errorf("got %q, want %q", f, c.want)
			}
			if took := h.clock.Now().Sub(from); (took >= h.lim.reply) != c.whole {
				t.Errorf("it looked for %s, with %s to look in", took, h.lim.reply)
			}
			if len(s.sent) != 0 || len(h.notes) != 0 || h.over != "" {
				t.Errorf("it sent %q, noted %q and ended the run over %q, want none of these", s.sent, h.notes, h.over)
			}
			if c.then != nil {
				c.then(s)
			}
			if f := h.ready(context.Background()); f != "" {
				t.Errorf("the clean start got %q, want the session ready", f)
			}
			if !slices.Equal(s.sent, c.sent) || s.mark != pagedata.MarkYourTurn {
				t.Errorf("the clean start sent %q and left the mark at %q, want %q and the person's turn", s.sent, s.mark, c.sent)
			}
		})
	}
}

// TestNextArrivesOnce counts the message that ends a question, at the
// person's turn it leads to and at the last read before the removal. A step
// that sent it goes on whatever the count, which belongs to the question's step.
func TestNextArrivesOnce(t *testing.T) {
	// arrive is one delivery, answered as the first prompt asks.
	arrive := func(s *talk, text string) {
		s.begin(stoppedLine + "\n\n" + text)
		s.end("GOT " + next)
	}
	once := func(s *talk) { arrive(s, next) }
	twice := func(s *talk) {
		s.begin(stoppedLine + "\n\n" + next)
		arrive(s, next)
	}
	for _, c := range []struct {
		name  string
		takes []func(s *talk)        // what comes of each NEXT; one question opens for each
		late  func(h *hand, s *talk) // what comes between the last step and the removal
		early fault                  // known at the person's turn
		want  fault                  // at the end
	}{
		{"one question", []func(*talk){once}, nil, "", ""},
		{"two questions", []func(*talk){once, once}, nil, "", ""},
		{"no question", nil, func(h *hand, _ *talk) { h.results[questionStep] = notListed }, "", notListed},
		{"a question no later step came to", nil, nil, "", nextUnsent},
		{"twice at once", []func(*talk){twice}, nil, nextMore, nextMore},
		{"twice in one prompt", []func(*talk){func(s *talk) { arrive(s, next+"\n\n"+next) }}, nil, nextMore, nextMore},
		{"twice, for the second of two questions", []func(*talk){once, twice}, nil, nextMore, nextMore},
		{"twice, the second time late", []func(*talk){once}, func(_ *hand, s *talk) { arrive(s, next) }, "", nextMore},
		{"fewer than sent at the end", []func(*talk){once}, func(_ *hand, s *talk) { s.items = s.items[:2] }, "", nextFewer},
		{"a last read that fails", []func(*talk){once}, func(_ *hand, s *talk) { s.missing = func() bool { return true } }, "", nextUnread},
		{"a last read that fails once", []func(*talk){once}, func(_ *hand, s *talk) { s.unread = true }, "", ""},
		{"no bunki-core for the last read", []func(*talk){once}, func(h *hand, _ *talk) { h.core = nil }, "", nextUnread},
		{"a last read of only the end", []func(*talk){once}, func(_ *hand, s *talk) { s.most = 1 }, "", nextPart},
		// The page's own read no longer holds the first one by then.
		{"a conversation longer than the page's read", []func(*talk){once, once}, func(_ *hand, s *talk) { s.recent = 2 }, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, s := newTalk(t)
			s.take = func(string) { c.takes[len(s.sent)-1](s) }
			for range c.takes {
				s.begin("before the question")
				s.question()
				if f := h.ready(context.Background()); f != "" {
					t.Fatalf("got %q, want the session ready", f)
				}
			}
			if h.next.sent != len(c.takes) || h.next.fault != c.early {
				t.Errorf("it counts %d sent and says %q, want %d and %q", h.next.sent, h.next.fault, len(c.takes), c.early)
			}
			// Each went through niwa, to this run's session, and the record says so once.
			if s.throughBunki != 0 || s.seen != len(c.takes) {
				t.Errorf("%d went through bunki and %d through niwa, want none and %d", s.throughBunki, s.seen, len(c.takes))
			}
			s.b.onlyOurs()
			var notes []string
			if len(c.takes) > 0 {
				notes = []string{nextNote}
			}
			if !slices.Equal(h.notes, notes) {
				t.Errorf("the record's notes are %q, want %q", h.notes, notes)
			}
			if c.late != nil {
				c.late(h, s)
			}
			from := h.clock.Now()
			h.countNext(context.Background())
			if got := h.results[questionStep]; got != c.want {
				t.Errorf("the question's step got %q, want %q", got, c.want)
			}
			if took := h.clock.Now().Sub(from); took > h.lim.lookupIn {
				t.Errorf("the last read took %s, want %s at most", took, h.lim.lookupIn)
			}
		})
	}

	t.Run("beside another failure of the step", func(t *testing.T) {
		h, s := newTalk(t)
		s.take = func(string) { twice(s) }
		s.question()
		if f := h.ready(context.Background()); f != "" {
			t.Fatalf("got %q, want the session ready", f)
		}
		h.results[questionStep] = notListed
		h.countNext(context.Background())
		if got := h.results[questionStep]; got != notListed+"; "+nextMore {
			t.Errorf("the question's step got %q, want both failures", got)
		}
	})

	// The page's own read would show only the later of the two.
	t.Run("twice, with a conversation longer than the page's read", func(t *testing.T) {
		h, s := newTalk(t)
		s.recent = 2
		s.take = func(string) { twice(s) }
		s.question()
		if f := h.ready(context.Background()); f != "" || h.next.fault != nextMore {
			t.Errorf("got %q and %q, want the session ready and %q", f, h.next.fault, nextMore)
		}
	})

	// The total is right in the end, and yet neither arrived once.
	t.Run("the first twice and the second lost", func(t *testing.T) {
		h, s := newTalk(t)
		s.take = func(string) {
			if len(s.sent) == 1 {
				once(s)
			}
		}
		s.question()
		if f := h.ready(context.Background()); f != "" || h.next.fault != "" {
			t.Fatalf("got %q and %q, want the session ready", f, h.next.fault)
		}
		once(s)
		s.question()
		if f := h.ready(context.Background()); f != notReady {
			t.Errorf("got %q, want %q", f, notReady)
		}
		h.countNext(context.Background())
		if got := h.results[questionStep]; got != nextMore {
			t.Errorf("the question's step got %q, want %q", got, nextMore)
		}
	})

	// The question was there for its own step and gone at the next.
	t.Run("a question that closes by itself", func(t *testing.T) {
		h, s := newTalk(t)
		s.question()
		if f := h.question(context.Background()); f != "" {
			t.Fatalf("got %q, want the question seen", f)
		}
		s.end("Hello.")
		if f := h.ready(context.Background()); f != "" || len(s.sent) != 0 {
			t.Fatalf("got %q after sending %q, want the session ready and nothing sent", f, s.sent)
		}
		h.countNext(context.Background())
		if got := h.results[questionStep]; got != nextClosed {
			t.Errorf("the question's step got %q, want %q", got, nextClosed)
		}
	})

	// The step that sent it fails and ends the run, and the question's step
	// fails too, since it never saw the message arrive.
	t.Run("one niwa refuses", func(t *testing.T) {
		h, s := newTalk(t)
		s.refusing = true
		s.b.answer("retask.stdout.txt", `{"schema":"niwa.refusal/v1","reason":"session-unreadable","detail":"why it is so"}`)
		s.b.answer("retask.exit.txt", "1")
		s.question()
		if f := h.ready(context.Background()); f != nextRefused || h.over != nextRefused {
			t.Errorf("got %q and the run over with %q, want %q for both", f, h.over, nextRefused)
		}
		if tries := s.b.verbs("retask"); len(tries) != 1 {
			t.Errorf("niwa was asked %d times, want once", len(tries))
		}
		for _, want := range []string{"niwa retask said: why it is so\n", string(nextRefused) + ": session-unreadable\n"} {
			if out := s.b.out.String(); !strings.Contains(out, want) {
				t.Errorf("it printed:\n%s\nwant %q", out, want)
			}
		}
		h.countNext(context.Background())
		if got := h.results[questionStep]; got != nextRefused {
			t.Errorf("the question's step got %q, want %q", got, nextRefused)
		}
	})
}

// An answer that can't be read leaves open whether the message went, so the run ends
// there and never sends it again.
func TestNextWithNoAnswerEndsTheRun(t *testing.T) {
	h, s := newTalk(t)
	s.refusing = true
	s.b.answer("retask.stdout.txt", "not an answer")
	s.b.answer("retask.exit.txt", "1")
	s.question()
	if f := h.ready(context.Background()); f != nextUnsure || h.over != nextUnsure {
		t.Errorf("got %q and the run over with %q, want %q for both", f, h.over, nextUnsure)
	}
	if tries := s.b.verbs("retask"); len(tries) != 1 {
		t.Errorf("niwa was asked %d times, want once", len(tries))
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
		"the message that ends a question": func(s *talk) {
			s.items = nil
			s.begin("the first")
			s.question()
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
