package permreq

import (
	"context"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// clicks are the four ways a person ends a request, with what each has the
// scripted child ask and the outcome its line then has.
var clicks = []struct {
	name, message, outcome string
	click                  func(ctx context.Context, h *Hosted, id string) string
}{
	{"allow", "permission", pagedata.OutcomeAllowed, func(ctx context.Context, h *Hosted, id string) string {
		return h.ApplyAnswer(ctx, "d1", id, true, "")
	}},
	{"deny", "permission", pagedata.OutcomeDenied, func(ctx context.Context, h *Hosted, id string) string {
		return h.ApplyAnswer(ctx, "d1", id, false, "")
	}},
	{"answer a question", "question", pagedata.OutcomeAnswered, func(ctx context.Context, h *Hosted, id string) string {
		return h.AnswerQuestion(ctx, "d1", id, []Pick{{Options: []int{0}}})
	}},
	{"close a question", "question", pagedata.OutcomeDismissed, func(ctx context.Context, h *Hosted, id string) string {
		return h.ApplyAnswer(ctx, "d1", id, false, "")
	}},
}

// shown is the id of the request the session has on the page, or "".
func (s *stage) shown() string {
	if c := s.h.Card("d1"); c != nil {
		return c.ID
	}
	if q := s.h.Question("d1"); q != nil {
		return q.ID
	}
	return ""
}

// asks has the scripted child ask, and gives the id of what the page shows.
func (s *stage) asks(t *testing.T, message string) string {
	t.Helper()
	s.h.Viewed("w", "d1", true)
	s.send(t, message)
	var id string
	until(t, "the request", func() bool { id = s.shown(); return id != "" })
	return id
}

func clicked(t *testing.T, got <-chan string) string {
	t.Helper()
	select {
	case s := <-got:
		return s
	case <-time.After(20 * time.Second):
		t.Fatal("the click never returned")
		return ""
	}
}

// A log that can't be written holds up no click: the reply is queued by then,
// and the click and the conversation say so. Refuse still waits for the line,
// since its caller ends the process next.
func TestAClickDoesNotWaitForTheLog(t *testing.T) {
	t.Parallel()
	for _, c := range clicks {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t)
			stuck := make(chan struct{})
			s.h.mu.Lock()
			s.h.sessions["d1"].process.ended = func(l Line) { <-stuck; s.lines <- l }
			s.h.mu.Unlock()
			id := s.asks(t, c.message)

			got := make(chan string, 1)
			go func() { got <- c.click(context.Background(), s.h, id) }()
			if g := clicked(t, got); g != "" {
				t.Errorf("the click gave %q", g)
			}
			if ls := s.h.Lines("d1"); len(ls) != 1 || ls[0].Outcome != c.outcome {
				t.Errorf("the conversation says %+v", ls)
			}
			refused := make(chan struct{})
			go func() { s.h.Refuse("d1", WhyStopped, true); close(refused) }()
			select {
			case <-refused:
				t.Error("Refuse returned before the line was written")
			case <-time.After(50 * time.Millisecond):
			}

			close(stuck)
			<-refused
			if l := s.line(t); l.Outcome != c.outcome {
				t.Errorf("the log says %+v", l)
			}
			// replies fails the test on a second reply to the same request.
			if n := len(s.replies(t)); n != 1 {
				t.Errorf("the session read %d replies, want 1", n)
			}
		})
	}
}

// A click whose reply is stuck on its way to the process gives up, at its limit
// or as the page's request ends, and says that nothing is known yet. The request
// stays closed meanwhile. The answer still counts, so the reply goes once when
// it can, and the conversation says how it ended, whichever way that was.
func TestAClickThatCanNotTell(t *testing.T) {
	t.Parallel()
	for _, c := range clicks {
		for _, cancelled := range []bool{false, true} {
			for _, exits := range []bool{false, true} {
				name := c.name + ", the limit"
				if cancelled {
					name = c.name + ", the request ends"
				}
				if exits {
					name += ", then the process exits"
				}
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					s := newStage(t)
					stuck := make(chan struct{})
					s.mu.Lock()
					s.stuck = stuck
					s.mu.Unlock()
					ctx, cancel := context.WithCancel(context.Background())
					defer cancel()
					s.h.wait = 20 * time.Millisecond
					if cancelled {
						s.h.wait = time.Hour
					}
					id := s.asks(t, c.message)

					got := make(chan string, 1)
					go func() { got <- c.click(ctx, s.h, id) }()
					until(t, "the claim", func() bool { return s.shown() == "" })
					if cancelled {
						cancel()
					}
					if g := clicked(t, got); g != AnswerNotKnown {
						t.Errorf("the click gave %q, want %q", g, AnswerNotKnown)
					}
					if id := s.shown(); id != "" {
						t.Errorf("the page shows %s again", id)
					}
					if ls := s.h.Lines("d1"); len(ls) != 0 {
						t.Errorf("the conversation says %+v before anything is known", ls)
					}
					if g := c.click(context.Background(), s.h, id); g != AnswerEnded {
						t.Errorf("a second click gave %q", g)
					}

					want, reason := c.outcome, ""
					if exits {
						want, reason = pagedata.OutcomeRefused, pagedata.RefusedExited
						if err := s.c.EndNow(context.Background()); err != nil {
							t.Fatal(err)
						}
					}
					changes := s.h.Changes()
					close(stuck)
					s.line(t)
					if ls := s.h.Lines("d1"); len(ls) != 1 || ls[0].ID != "request-"+id || ls[0].Outcome != want || ls[0].Reason != reason {
						t.Errorf("the conversation says %+v, want %s %s", ls, want, reason)
					}
					if s.h.Changes() == changes {
						t.Error("the page isn't told to read the conversation again")
					}
					if exits {
						if n := len(readReplies(t, s.log)); n != 0 {
							t.Errorf("a process that exited read %d replies", n)
						}
					} else if n := len(s.replies(t)); n != 1 {
						t.Errorf("the session read %d replies, want 1", n)
					}
				})
			}
		}
	}
}

// What is known is said, though the page's request ended at the same moment.
func TestAClickSaysWhatIsKnown(t *testing.T) {
	h, _ := hosted()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for sent, want := range map[bool]string{true: "", false: AnswerEnded} {
		r := &hostedRequest{queued: make(chan struct{}), sent: sent}
		close(r.queued)
		for range 100 {
			if got := h.handed(ctx, r); got != want {
				t.Fatalf("with sent %t the click gave %q, want %q", sent, got, want)
			}
		}
	}
}

// The limit the notes state is the one a click has.
func TestAClickWaitsAtMostHandWait(t *testing.T) {
	if h := NewHosted(nil); h.wait != HandWait || HandWait != 5*time.Second {
		t.Errorf("a click waits up to %s, and HandWait is %s", h.wait, HandWait)
	}
}

// Requests that ended while the log is stuck take no room from a new one.
func TestEndedRequestsLeaveRoom(t *testing.T) {
	t.Parallel()
	s := newStage(t)
	s.h.mu.Lock()
	for range MaxHosted {
		r := &hostedRequest{raised: s.h.time(), claimed: make(chan struct{}), queued: make(chan struct{})}
		close(r.claimed)
		close(r.queued)
		s.h.sessions["d1"].requests = append(s.h.sessions["d1"].requests, r)
	}
	s.h.mu.Unlock()
	id := s.asks(t, "permission")
	if got := s.h.ApplyAnswer(t.Context(), "d1", id, true, ""); got != "" {
		t.Errorf("the click gave %q", got)
	}
}
