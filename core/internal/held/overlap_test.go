package held

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// These tests overlap two passes of the delivery loop. The older pass reads
// the held messages and is held up, a message is taken out, handed back or
// held, a newer pass finishes, and only then does the older one go on. It's
// held up at each place where it waits on something else: for the list of
// sessions, or once it has read the session's mark.

type olderPass struct{}

// heldUpAt is where the older pass is held up.
type heldUpAt string

const (
	atListing heldUpAt = "listing"
	atMark    heldUpAt = "mark"
)

// textsOnDisk names which of words task1's file holds, in the order words has
// them, and is empty when there's no file.
func textsOnDisk(t *testing.T, path string, words ...string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(path, Dir, "d1.json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, w := range words {
		if n := strings.Count(string(b), w); n > 1 {
			t.Errorf("the file holds %q %d times: %s", w, n, b)
		} else if n == 1 {
			out = append(out, w)
		}
	}
	return out
}

func TestOverlappingPassesLeaveHeldMessagesRight(t *testing.T) {
	must := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	takeOut := func(t *testing.T, s *Store) {
		_, err := s.Withdraw("d1")
		must(t, err)
	}
	hold := func(t *testing.T, s *Store, text string) {
		_, err := s.Hold(task1, text)
		must(t, err)
	}
	handBack := func(t *testing.T, s *Store, text string) {
		_, err := s.HandBack(task1, text)
		must(t, err)
	}
	busy := niwarun.Answer{Outcome: niwarun.Refused, Reason: "busy"}
	delivered := niwarun.Answer{Outcome: niwarun.Delivered}

	cases := []struct {
		name string
		// old and now are the session's mark as the older pass can read it
		// and as it is once the change is made.
		old, now string
		change   func(*testing.T, *Store)
		answer   niwarun.Answer
		// sent are the prompts niwa gets, kept the words the file holds at
		// the end, and state the state of the message held for the turn's
		// end, empty when it isn't looked at.
		sent, kept []string
		state      string
	}{
		{"taken out", pagedata.MarkYourTurn, pagedata.MarkYourTurn,
			func(t *testing.T, s *Store) { takeOut(t, s) },
			delivered, nil, nil, ""},
		{"handed back", pagedata.MarkYourTurn, pagedata.MarkYourTurn,
			func(t *testing.T, s *Store) { handBack(t, s, "egret") },
			delivered, nil, []string{"heron", "egret"}, ""},
		{"handed back, and another held", pagedata.MarkYourTurn, pagedata.MarkWaiting,
			func(t *testing.T, s *Store) { handBack(t, s, "egret"); hold(t, s, "plover") },
			delivered, nil, []string{"heron", "egret", "plover"}, pagedata.HeldWaiting},
		{"taken out, and another held at a question", pagedata.MarkYourTurn, pagedata.MarkWaiting,
			func(t *testing.T, s *Store) { takeOut(t, s); hold(t, s, "plover") },
			delivered, nil, []string{"plover"}, pagedata.HeldWaiting},
		{"taken out while read as gone, and another held", pagedata.MarkGone, pagedata.MarkWaiting,
			func(t *testing.T, s *Store) { takeOut(t, s); hold(t, s, "plover") },
			delivered, nil, []string{"plover"}, pagedata.HeldWaiting},
		{"sent by the newer pass", pagedata.MarkYourTurn, pagedata.MarkYourTurn,
			func(*testing.T, *Store) {},
			delivered, []string{"/ws s1 heron"}, []string{"heron"}, pagedata.HeldDelivered},
		{"refused as busy to the newer pass", pagedata.MarkYourTurn, pagedata.MarkYourTurn,
			func(*testing.T, *Store) {},
			busy, []string{"/ws s1 heron"}, []string{"heron"}, pagedata.HeldWaiting},
	}
	for _, place := range []heldUpAt{atListing, atMark} {
		for _, c := range cases {
			t.Run(string(place)+"/"+c.name, func(t *testing.T) {
				d, path := openDir(t)
				ck := &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
				s := newStore(t, d, ck)
				hold(t, s, "heron")

				entered, release := make(chan struct{}), make(chan struct{})
				var mark atomic.Value
				mark.Store(c.old)
				var marksRead atomic.Int32
				r := &retasker{answer: c.answer}
				dl := &Deliverer{
					Store: s, Niwa: r, now: ck.now,
					Tasks: func(ctx context.Context) ([]tasks.Task, bool) {
						if place == atListing && ctx.Value(olderPass{}) != nil {
							close(entered)
							<-release
						}
						return nil, true
					},
					Mark: func(tasks.Task) string {
						read := mark.Load().(string)
						// The first mark read is the older pass's: the
						// newer one starts once the older is held up.
						if marksRead.Add(1) == 1 && place == atMark {
							close(entered)
							<-release
						}
						return read
					},
				}

				older := make(chan struct{})
				go func() {
					defer close(older)
					dl.tick(context.WithValue(context.Background(), olderPass{}, true))
				}()
				<-entered
				c.change(t, s)
				mark.Store(c.now)
				dl.tick(context.Background())
				dl.wg.Wait()
				close(release)
				<-older
				dl.wg.Wait()

				if !slices.Equal(r.prompts, c.sent) {
					t.Errorf("niwa was asked to send %q, want %q", r.prompts, c.sent)
				}
				words := []string{"heron", "egret", "plover"}
				if got := textsOnDisk(t, path, words...); !slices.Equal(got, sorted(words, c.kept)) {
					t.Errorf("the file holds %q, want %q", got, c.kept)
				}
				if c.state != "" {
					if got := s.All()["d1"]; got.State != c.state {
						t.Errorf("the held message is %+v, want it %s", got, c.state)
					}
				}
				// The message All gives is the same after a restart; the
				// file above has the other's text when there are two.
				before := s.All()
				again := newStore(t, d, ck)
				if after := again.All(); len(after) != len(before) || after["d1"].Text != before["d1"].Text || after["d1"].State != before["d1"].State {
					t.Errorf("after a restart %+v, want %+v", after, before)
				}
			})
		}
	}
}

// sorted is the words of kept in the order all has them.
func sorted(all, kept []string) []string {
	var out []string
	for _, w := range all {
		if slices.Contains(kept, w) {
			out = append(out, w)
		}
	}
	return out
}
