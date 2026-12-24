package marks

import (
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// These tests overlap two reads as late_readings_test.go does: A is held up,
// the record changes, B reads it and finishes, and then A goes on.

// settles is how long after from the marker first says Your turn.
func (o *overlap) settles(from time.Time) time.Duration {
	for d := 100 * time.Millisecond; d < 20*time.Second; d += 100 * time.Millisecond {
		o.set(from.Add(d))
		if o.read() == pagedata.MarkYourTurn {
			return d
		}
	}
	return -1
}

// TestOverlapIdleTable checks what the next look says after A finishes, and
// that the session settles to Your turn IdleSettle after it last went idle:
// a late A leaves the table of idle processes as right as B made it. Not
// every overlap is here. The marker still gets some wrong, such as a session
// that goes idle again before the next look when A was held at the clock
// (bunki#329).
func TestOverlapIdleTable(t *testing.T) {
	const s = time.Second
	T := time.Unix(1_800_000_000, 0)
	settled := func(t *testing.T, o *overlap) {
		t.Helper()
		if got := o.settles(T.Add(10 * s)); got != IdleSettle {
			t.Errorf("settles %v after it last went idle, want %v", got, IdleSettle)
		}
	}
	for _, place := range []holdAt{atClock, atTranscript} {
		t.Run(string(place)+"/A idle, B busy, next look busy", func(t *testing.T) {
			o := newOverlap(t, T)
			o.record(t, "idle", T.Add(-s))
			b, _ := o.run(t, place, 500*time.Millisecond, func() { o.record(t, "busy", T.Add(s)); o.set(T.Add(s)) })
			if b != pagedata.MarkWorking {
				t.Errorf("B says %s, want Working", b)
			}
			o.set(T.Add(9 * s))
			if got := o.read(); got != pagedata.MarkWorking {
				t.Errorf("the next look says %s, want Working", got)
			}
			o.record(t, "idle", T.Add(10*s))
			settled(t, o)
		})
	}
	t.Run("transcript/A idle, B busy, idle again before the next look", func(t *testing.T) {
		o := newOverlap(t, T)
		o.record(t, "idle", T.Add(-s))
		o.run(t, atTranscript, 500*time.Millisecond, func() { o.record(t, "busy", T.Add(s)); o.set(T.Add(s)) })
		o.record(t, "idle", T.Add(10*s))
		settled(t, o)
	})
	t.Run("clock/A idle, busy unseen, B idle at a later time", func(t *testing.T) {
		o := newOverlap(t, T)
		o.record(t, "idle", T.Add(-s))
		o.run(t, atClock, 500*time.Millisecond, func() { o.record(t, "idle", T.Add(10*s)); o.set(T.Add(10 * s)) })
		settled(t, o)
	})
	// A busy record reads no transcript, so A is held at the clock only.
	t.Run("clock/A busy, B idle, record with a time", func(t *testing.T) {
		o := newOverlap(t, T)
		o.record(t, "busy", T)
		o.run(t, atClock, 500*time.Millisecond, func() { o.record(t, "idle", T.Add(10*s)); o.set(T.Add(10 * s)) })
		settled(t, o)
	})
}

// TestOverlapOrder has A read two sessions and be held up in the transcript
// read of one of them, so its reading of s1 can be handed over after B's
// newer one whichever transcript was slow. That order is allowed. What the
// late reading must not do is count toward closing s1's card, or forget why
// its request was handed back.
func TestOverlapOrder(t *testing.T) {
	for _, c := range []struct {
		name string
		list []tasks.Task // A's transcript read is held for the first
	}{
		{"held in its own transcript", []tasks.Task{task("s1", "yes"), task("s2", "yes")}},
		{"held in another session's transcript", []tasks.Task{task("s2", "yes"), task("s1", "yes")}},
	} {
		// overlapped is A and B, with s1's record going from idle to a
		// permission wait between them.
		overlapped := func(t *testing.T, o *overlap, between func()) {
			t.Helper()
			o.ts = c.list
			o.record(t, "idle", time.Time{})
			o.h.write(t, "102.json", `{"sessionId":"s2","status":"idle"}`)
			o.run(t, atTranscript, 500*time.Millisecond, func() {
				between()
				o.record(t, "waiting", time.Time{})
			})
			o.mu.Lock()
			defer o.mu.Unlock()
			var s1 []Reading
			for _, rd := range o.seen {
				if rd.Session == "s1" {
					s1 = append(s1, rd)
				}
			}
			if len(s1) != 2 || s1[0].Permission == s1[1].Permission {
				t.Fatalf("s1's readings are %+v, want A's out of waiting and B's permission wait", s1)
			}
			t.Logf("A's reading of s1 was handed over last: %v", s1[1].Out)
		}

		t.Run(c.name+"/closes no card", func(t *testing.T) {
			o := newOverlap(t, time.Now())
			tb, raise := o.requests(t)
			id := raise()
			from := time.Now()
			at := func(k int) time.Time { return from.Add(time.Duration(k)*2*permreq.ReadingGap + time.Millisecond) }
			o.set(at(1))
			overlapped(t, o, func() { o.set(at(2)) })
			o.record(t, "busy", time.Time{})
			o.set(at(3))
			o.read()
			if got := tb.Card("d1"); got == nil || got.ID != id {
				t.Fatal("the card closed at the first miss after B's permission wait")
			}
			o.set(at(4))
			o.read()
			if tb.Card("d1") != nil {
				t.Error("the card is still there after two misses in a row")
			}
		})

		t.Run(c.name+"/forgets no hand-off reason", func(t *testing.T) {
			o := newOverlap(t, time.Now())
			tb, raise := o.requests(t)
			overlapped(t, o, func() {
				if got := tb.ApplyAnswer("d1", raise(), true, ""); got != permreq.AnswerNotDelivered {
					t.Fatalf("ApplyAnswer = %q", got)
				}
				o.set(time.Now())
			})
			if got := tb.HandOff("s1"); got != permreq.HandOffNotDelivered {
				t.Errorf("the reason reads %q, want %q", got, permreq.HandOffNotDelivered)
			}
		})
	}
}
