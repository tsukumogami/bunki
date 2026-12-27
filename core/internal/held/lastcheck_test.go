package held

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// These tests cover the loop's last question before a send: whether the
// session is waiting on a person now, whatever its mark said.

// The 10-second retry is due under a mark that doesn't say Waiting, and the
// session has started waiting. Nothing is sent and no try is counted, for as
// long as it waits, and the message goes out on the first pass after.
func TestRetryDueWhileTheSessionWaits(t *testing.T) {
	for _, tried := range []bool{false, true} {
		name := "never tried"
		if tried {
			name = "tried before"
		}
		t.Run(name, func(t *testing.T) {
			dl, s, c, r, m := busyLoop(t)
			*m = pagedata.MarkWorking
			waiting := false
			dl.Waiting = func(tasks.Task) bool { return waiting }
			if tried {
				// Refused as busy ten seconds in.
				run(dl, c, Retry+time.Second)
				if r.count() != 1 {
					t.Fatalf("%d tries in the first 11 seconds, want 1", r.count())
				}
			}
			before, sent := s.All()["d1"], r.count()

			waiting = true
			run(dl, c, 3*Retry)
			if n := r.count() - sent; n != 0 {
				t.Errorf("%d sends while the session waits on a person, want none", n)
			}
			got := s.All()["d1"]
			if got.State != pagedata.HeldWaiting || got.Text != "heron" {
				t.Errorf("the message is %+v, want it still held", got)
			}
			if got.LastAttempt != before.LastAttempt || got.BusySince != before.BusySince {
				t.Errorf("the check counted as a try: last attempt %q and busy since %q, want %q and %q",
					got.LastAttempt, got.BusySince, before.LastAttempt, before.BusySince)
			}

			waiting = false
			sent = r.count()
			dl.tick(context.Background())
			dl.wg.Wait()
			if n := r.count() - sent; n != 1 {
				t.Errorf("%d sends on the first pass after the wait, want 1", n)
			}
		})
	}
}

// A message for a session that isn't waiting goes out in the same second
// with the last check as without it.
func TestNotWaitingGoesOutAsBefore(t *testing.T) {
	for _, c := range []struct {
		mark string
		// want are the seconds at which niwa, which refuses each as busy, is
		// asked in half a minute.
		want []int
	}{
		{pagedata.MarkYourTurn, []int{0, 5, 10, 15, 20, 25}},
		{pagedata.MarkNotRunning, []int{0, 5, 10, 15, 20, 25}},
		{pagedata.MarkWorking, []int{10, 20}},
		{pagedata.MarkUnknown, nil},
	} {
		for _, checked := range []bool{false, true} {
			name := c.mark + "/without the check"
			if checked {
				name = c.mark + "/with the check"
			}
			t.Run(name, func(t *testing.T) {
				dl, _, ck, r, m := busyLoop(t)
				*m = c.mark
				if checked {
					dl.Waiting = func(tasks.Task) bool { return false }
				}
				var got []int
				for sec := range 30 {
					n := r.count()
					run(dl, ck, time.Second)
					if r.count() > n {
						got = append(got, sec)
					}
				}
				if !slices.Equal(got, c.want) {
					t.Errorf("sent at seconds %v, want %v", got, c.want)
				}
			})
		}
	}
}

// While a session's status can't be read its message stays held, with no try
// counted. Once it can be, the message goes by the usual rules.
func TestNothingGoesOutWhileTheStatusCantBeRead(t *testing.T) {
	for _, c := range []struct {
		mark string
		want int // sends in the second after
	}{
		{pagedata.MarkYourTurn, 1},
		{pagedata.MarkNotRunning, 1},
		{pagedata.MarkWorking, 1}, // Its 10 seconds have long passed.
		{pagedata.MarkWaiting, 0},
	} {
		t.Run("then "+c.mark, func(t *testing.T) {
			dl, s, ck, r, m := busyLoop(t)
			*m = pagedata.MarkUnknown
			run(dl, ck, time.Hour)
			if got := s.All()["d1"]; r.count() != 0 || got.State != pagedata.HeldWaiting || got.LastAttempt != "" {
				t.Fatalf("after an hour: %d sends, and the message is %+v, want none and it untried", r.count(), got)
			}
			*m = c.mark
			run(dl, ck, time.Second)
			if r.count() != c.want {
				t.Errorf("%d sends once the mark is %s, want %d", r.count(), c.mark, c.want)
			}
		})
	}
}

// The last check is asked only for a message about to be sent.
func TestLastCheckOnlyWhenDue(t *testing.T) {
	for _, c := range []struct {
		mark string
		d    time.Duration
		want int
	}{
		{pagedata.MarkWorking, Retry - time.Second, 0},
		{pagedata.MarkUnknown, 3 * Retry, 0},
		{pagedata.MarkWaiting, 3 * Retry, 0},
		{pagedata.MarkGone, 3 * Retry, 0},
		{pagedata.MarkYourTurn, time.Second, 1},
	} {
		t.Run(c.mark, func(t *testing.T) {
			dl, _, ck, r, m := busyLoop(t)
			*m = c.mark
			asked := 0
			dl.Waiting = func(got tasks.Task) bool {
				asked++
				if got.Entry.ID != "d1" || got.Session.Exists != "yes" {
					t.Errorf("asked of %+v, want the listed task", got)
				}
				return true
			}
			run(dl, ck, c.d)
			if asked != c.want || r.count() != 0 {
				t.Errorf("asked %d times with %d sends, want %d and none", asked, r.count(), c.want)
			}
		})
	}
}

// Two passes overlap while the older one is held up in its last check. A
// newer pass finishes meanwhile, and only then does the older one go on.
func TestOverlappingPassesInTheLastCheck(t *testing.T) {
	for _, c := range []struct {
		name string
		// older and newer are what each pass's check says.
		older, newer bool
		// replace takes the message out and holds another between them.
		replace bool
		sent    []string
		kept    string
		state   string
	}{
		{"neither sees a wait", false, false, false, []string{"/ws s1 heron"}, "heron", pagedata.HeldDelivered},
		{"the older saw a wait that's over", true, false, false, []string{"/ws s1 heron"}, "heron", pagedata.HeldDelivered},
		{"the newer sees a wait, and another message is held", false, true, true, nil, "plover", pagedata.HeldWaiting},
		{"both see a wait", true, true, false, nil, "heron", pagedata.HeldWaiting},
	} {
		t.Run(c.name, func(t *testing.T) {
			dl, s, _, r, _ := busyLoop(t)
			r.answer = niwarun.Answer{Outcome: niwarun.Delivered}
			entered, release := make(chan struct{}), make(chan struct{})
			var asked atomic.Int32
			dl.Waiting = func(tasks.Task) bool {
				// The first to ask is the older pass: the newer one starts
				// once the older is held up.
				if asked.Add(1) > 1 {
					return c.newer
				}
				close(entered)
				<-release
				return c.older
			}

			older := make(chan struct{})
			go func() {
				defer close(older)
				dl.tick(context.Background())
			}()
			select {
			case <-entered:
			case <-older:
				t.Fatal("the older pass ended without its last check")
			}
			if c.replace {
				if _, err := s.Withdraw("d1"); err != nil {
					t.Error(err)
				}
				if _, err := s.Hold(task1, "plover"); err != nil {
					t.Error(err)
				}
			}
			dl.tick(context.Background())
			dl.wg.Wait()
			close(release)
			<-older
			dl.wg.Wait()

			if !slices.Equal(r.prompts, c.sent) {
				t.Errorf("niwa was asked to send %q, want %q", r.prompts, c.sent)
			}
			if got := s.All()["d1"]; got.Text != c.kept || got.State != c.state {
				t.Errorf("the held message is %+v, want %q %s", got, c.kept, c.state)
			}
		})
	}
}
