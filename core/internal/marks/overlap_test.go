package marks

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// These tests overlap two reads as late_readings_test.go does: A is held up,
// the record changes, B reads it and finishes, and then A goes on.

// overlapPatience is how long B gets to finish while A is held up. B waits
// for nothing here, so it's long: a slow machine mustn't let A go first. Were
// B to wait for A, these tests would only be slow; TestReadHoldsNobodyUp is
// the one that fails.
const overlapPatience = 10 * time.Second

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
// a late A leaves the table of idle processes as B made it (bunki#329).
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
			b, _ := o.run(t, place, overlapPatience, func() { o.record(t, "busy", T.Add(s)); o.set(T.Add(s)) })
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
		t.Run(string(place)+"/A idle, B busy, idle again before the next look", func(t *testing.T) {
			o := newOverlap(t, T)
			o.record(t, "idle", T.Add(-s))
			o.run(t, place, overlapPatience, func() { o.record(t, "busy", T.Add(s)); o.set(T.Add(s)) })
			o.record(t, "idle", T.Add(10*s))
			settled(t, o)
		})
	}
	t.Run("clock/A idle, busy unseen, B idle at a later time", func(t *testing.T) {
		o := newOverlap(t, T)
		o.record(t, "idle", T.Add(-s))
		o.run(t, atClock, overlapPatience, func() { o.record(t, "idle", T.Add(10*s)); o.set(T.Add(10 * s)) })
		settled(t, o)
	})
	// A busy record reads no transcript, so A is held at the clock only.
	t.Run("clock/A busy, B idle, record with a time", func(t *testing.T) {
		o := newOverlap(t, T)
		o.record(t, "busy", T)
		o.run(t, atClock, overlapPatience, func() { o.record(t, "idle", T.Add(10*s)); o.set(T.Add(10 * s)) })
		settled(t, o)
	})
	t.Run("clock/A busy, B idle, record without a time", func(t *testing.T) {
		o := newOverlap(t, T)
		o.record(t, "busy", time.Time{})
		o.run(t, atClock, overlapPatience, func() { o.record(t, "idle", time.Time{}); o.set(T.Add(10 * s)) })
		settled(t, o)
	})
	t.Run("clock/idle before, A busy, B idle at a later time", func(t *testing.T) {
		o := newOverlap(t, T)
		o.record(t, "idle", T.Add(-s))
		o.read()
		o.record(t, "busy", T)
		b, _ := o.run(t, atClock, overlapPatience, func() { o.record(t, "idle", T.Add(10*s)); o.set(T.Add(11 * s)) })
		if b != pagedata.MarkWorking {
			t.Errorf("B says %s a second after it went idle again, want Working", b)
		}
		settled(t, o)
	})
}

// A session that worked between two looks, and is idle again, has been idle since
// the later time in its record. An older time read after that leaves it as it is,
// and so does a clock that catches up with a time that was ahead of it.
func TestIdleAgainBetweenTwoLooks(t *testing.T) {
	const s = time.Second
	T := time.Unix(1_800_000_000, 0)
	t.Run("a later time", func(t *testing.T) {
		o := newOverlap(t, T)
		o.record(t, "idle", T.Add(-s))
		o.read()
		o.record(t, "idle", T.Add(s))
		if got := o.settles(T.Add(s)); got != IdleSettle {
			t.Errorf("settles %v after the second idle began, want %v", got, IdleSettle)
		}
	})
	t.Run("then an earlier one", func(t *testing.T) {
		o := newOverlap(t, T)
		o.record(t, "idle", T.Add(-s))
		o.read()
		o.record(t, "idle", T.Add(s))
		o.set(T.Add(2 * s))
		o.read()
		o.record(t, "idle", T.Add(-s))
		if got := o.settles(T.Add(s)); got != IdleSettle {
			t.Errorf("settles %v after the second idle began, want %v", got, IdleSettle)
		}
	})
	t.Run("an earlier time after none", func(t *testing.T) {
		o := newOverlap(t, T)
		o.record(t, "idle", time.Time{})
		o.read()
		o.record(t, "idle", T.Add(-10*s))
		if got := o.settles(T); got != IdleSettle {
			t.Errorf("settles %v after it was first seen idle, want %v", got, IdleSettle)
		}
	})
	t.Run("a later time only a late look read", func(t *testing.T) {
		m := lookless(t, "", nil)
		p := process{session: "s1", file: "101.json"}
		m.idleSince[p] = idleEntry{since: T, told: T.UnixMilli()}
		later := T.Add(10 * s)
		r := reading{bySession: map[string][]live{"s1": {{file: p.file, known: true, status: statusIdle, since: later.UnixMilli()}}}}
		_, since := m.status(task("s1", "yes"), r, later.Add(s), true)
		if since == nil || !since.Equal(later) {
			t.Errorf("the late look counts from %v, want %v", since, later)
		}
		if got := m.idleSince[p].since; !got.Equal(T) {
			t.Errorf("the late look moved the table to %v", got)
		}
	})
	t.Run("a time ahead of the clock", func(t *testing.T) {
		o := newOverlap(t, T)
		o.record(t, "idle", T.Add(20*s))
		o.read()
		o.set(T.Add(5 * s))
		if got := o.read(); got != pagedata.MarkYourTurn {
			t.Fatalf("5 seconds on, the mark is %s", got)
		}
		o.set(T.Add(20*s + 100*time.Millisecond))
		if got := o.read(); got != pagedata.MarkYourTurn {
			t.Errorf("as the clock catches up, the mark is %s, want Your turn", got)
		}
	})
}

// TestOverlapWithRecords has A be a look that hands its records over: it has
// read them, or has made the first of its two calls, when the record changes and
// B, a whole look of the other kind, starts and ends. A's calls after that leave
// the idle time and the request table as B made them, and a third look goes by
// B's. Between them the session goes from idle to waiting, and idle again.
func TestOverlapWithRecords(t *testing.T) {
	for _, before := range []int{0, 1} {
		t.Run(fmt.Sprintf("%d of A's calls made before B", before), func(t *testing.T) {
			start := time.Now()
			o := newOverlap(t, start)
			tb, raise := o.requests(t)
			id := raise()
			at := func(k int) time.Time { return start.Add(time.Duration(k) * 5 * time.Second) }
			records := func(k int) Records {
				data, err := os.ReadFile(filepath.Join(o.h.home, "sessions", "101.json"))
				if err != nil {
					t.Fatal(err)
				}
				return Records{At: at(k), Status: []StatusRecord{{Name: "101.json", Data: data}}}
			}

			o.record(t, "idle", at(0))
			a := records(1)
			for range before {
				o.m.MarkRecords(o.ts, a, at(1))
			}
			o.record(t, "waiting", at(2))
			o.set(at(2))
			if got := o.read(); got != pagedata.MarkWaiting {
				t.Fatalf("B says %s, want waiting", got)
			}
			for range 2 - before {
				o.m.MarkRecords(o.ts, a, at(2))
			}
			if c := tb.Card("d1"); c == nil || c.ID != id {
				t.Fatal("the card closed, though the newer look saw the wait")
			}
			// One miss since the wait: with A's counted, it would be two.
			o.record(t, "idle", at(3))
			c := records(3)
			got := o.m.MarkRecords(o.ts, c, at(3).Add(time.Second))[0]
			if got.Mark.Mark != pagedata.MarkWorking || got.Idle == nil || !got.Idle.Since.Equal(time.UnixMilli(at(3).UnixMilli())) {
				t.Errorf("the next look says %s, idle %+v, want working and idle since %v", got.Mark.Mark, got.Idle, at(3))
			}
			// The second call of the same look isn't another miss.
			o.m.MarkRecords(o.ts, c, at(3).Add(time.Second))
			if c := tb.Card("d1"); c == nil || c.ID != id {
				t.Error("the card closed after one miss since the wait")
			}
		})
	}
}

// The two ways in feed one request table without counting double: with the
// record out of waiting, a read inside the second after a look that handed its
// records over isn't another miss, nor is a look from before it that ends late.
// A read a second after it is.
func TestTwoWaysInCountOnce(t *testing.T) {
	start := time.Now()
	o := newOverlap(t, start)
	tb, raise := o.requests(t)
	id := raise()
	o.record(t, "busy", time.Time{})
	data, err := os.ReadFile(filepath.Join(o.h.home, "sessions", "101.json"))
	if err != nil {
		t.Fatal(err)
	}
	look := func(at time.Time) {
		o.m.MarkRecords(o.ts, Records{At: at, Status: []StatusRecord{{Name: "101.json", Data: data}}}, at)
	}
	first := start.Add(10 * time.Second)
	look(first)
	o.set(first.Add(permreq.ReadingGap / 2))
	o.read()
	look(first.Add(-2 * permreq.ReadingGap))
	if c := tb.Card("d1"); c == nil || c.ID != id {
		t.Fatal("the card closed after one miss that counts")
	}
	o.set(first.Add(permreq.ReadingGap))
	o.read()
	if tb.Card("d1") != nil {
		t.Error("the card is still there after two misses a second apart")
	}
}

// TestOverlapOrder has A read two sessions and be held up in the transcript
// read of one of them, while s1's record changes and B reads it. A's reading
// of s1 is handed over before B's all the same, so no card closes early or
// stays too long, and no hand-off reason is forgotten.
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
			o.run(t, atTranscript, overlapPatience, func() {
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
			if len(s1) != 2 || !s1[0].Out || !s1[1].Permission {
				t.Fatalf("s1's readings are %+v, want A's out of waiting and then B's permission wait", s1)
			}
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

	// A sees the wait that lies between two misses. Its reading has to reach
	// the table before the second miss does, though s2's transcript is slow.
	t.Run("the older reading is the permission wait", func(t *testing.T) {
		o := newOverlap(t, time.Now())
		o.ts = []tasks.Task{task("s2", "yes"), task("s1", "yes")}
		tb, raise := o.requests(t)
		id := raise()
		from := time.Now()
		at := func(k int) time.Time { return from.Add(time.Duration(k)*2*permreq.ReadingGap + time.Millisecond) }
		o.h.write(t, "102.json", `{"sessionId":"s2","status":"busy"}`)
		o.record(t, "busy", time.Time{})
		o.set(at(1))
		o.read()
		o.h.write(t, "102.json", `{"sessionId":"s2","status":"idle"}`)
		o.record(t, "waiting", time.Time{})
		o.set(at(2))
		o.run(t, atTranscript, overlapPatience, func() {
			o.record(t, "busy", time.Time{})
			o.set(at(3))
		})
		if got := tb.Card("d1"); got == nil || got.ID != id {
			t.Fatal("the card closed, though a permission wait came between the two misses")
		}
		o.set(at(4))
		o.read()
		if tb.Card("d1") != nil {
			t.Error("the card is still there after two misses in a row")
		}
	})

	// Neither look sees a wait, so the two close the card between them. A's
	// miss would count for nothing if it came after B's.
	t.Run("both readings are misses", func(t *testing.T) {
		o := newOverlap(t, time.Now())
		tb, raise := o.requests(t)
		raise()
		from := time.Now()
		o.set(from.Add(2 * permreq.ReadingGap))
		o.record(t, "idle", time.Time{})
		o.run(t, atTranscript, overlapPatience, func() {
			o.record(t, "busy", time.Time{})
			o.set(from.Add(4 * permreq.ReadingGap))
		})
		if tb.Card("d1") != nil {
			t.Error("the card is still there after two misses in a row")
		}
	})
}
