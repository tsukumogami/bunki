package marks

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// These tests overlap two reads of one session. Read A lists the sessions
// folder and is held up, the session's record changes, read B starts later
// and sees the new record, and only then does A go on. A is held in one of
// two places: at the marker's clock, between the folder read and the table
// of idle processes, or in its read of the transcript.

type holdAt string

const (
	atClock      holdAt = "clock"
	atTranscript holdAt = "transcript"
)

// overlap is a marker whose next read can be held up.
type overlap struct {
	h *harness
	m *Marker

	mu      sync.Mutex
	t       time.Time
	hold    holdAt
	calls   int // clock calls since the hold was armed
	entered chan struct{}
	gate    chan struct{}
	seen    []Reading // in the order Observe got them
	next    Observe
}

func newOverlap(t *testing.T, start time.Time) *overlap {
	t.Helper()
	o := &overlap{h: newHarness(t), t: start}
	o.m = newMarker(o.h.home, nil, func(tasks.Task) (transcript.LineKind, error) {
		o.stop(atTranscript)
		return transcript.LineKind{}, transcript.ErrNoTurnLine
	}, func() time.Time {
		o.stop(atClock)
		o.mu.Lock()
		defer o.mu.Unlock()
		return o.t
	})
	o.m.SetObserve(func(rd Reading) {
		o.mu.Lock()
		o.seen = append(o.seen, rd)
		next := o.next
		o.mu.Unlock()
		if next != nil {
			next(rd)
		}
	})
	return o
}

// stop holds the caller up when a hold is armed for this place. The clock's
// first call comes before the folder read, so its second is the one held.
func (o *overlap) stop(place holdAt) {
	o.mu.Lock()
	if o.hold != place {
		o.mu.Unlock()
		return
	}
	o.calls++
	if place == atClock && o.calls < 2 {
		o.mu.Unlock()
		return
	}
	o.hold = ""
	entered, gate := o.entered, o.gate
	o.mu.Unlock()
	close(entered)
	<-gate
}

func (o *overlap) set(t time.Time) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.t = t
}

// record writes the session's status record; a zero since leaves its time out.
func (o *overlap) record(t *testing.T, status string, since time.Time) {
	t.Helper()
	extra := ""
	if status == statusWaiting {
		extra = `,"waitingFor":"permission prompt"`
	}
	if !since.IsZero() {
		extra += fmt.Sprintf(`,"statusUpdatedAt":%d`, since.UnixMilli())
	}
	o.h.write(t, "101.json", `{"sessionId":"s1","status":"`+status+`"`+extra+`}`)
}

func (o *overlap) read() string { return o.m.Marks([]tasks.Task{task("s1", "yes")})[0] }

// run holds A up at place, runs between, reads B, and lets A finish. waited
// is whether B couldn't finish until A was let go; b is B's mark.
func (o *overlap) run(t *testing.T, place holdAt, patience time.Duration, between func()) (b string, waited bool) {
	t.Helper()
	o.mu.Lock()
	o.hold, o.calls = place, 0
	o.entered, o.gate = make(chan struct{}), make(chan struct{})
	entered, gate := o.entered, o.gate
	o.mu.Unlock()
	aDone, bDone := make(chan struct{}), make(chan string, 1)
	go func() { defer close(aDone); o.read() }()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("A never reached the place it's held at")
	}
	between()
	go func() { bDone <- o.read() }()
	select {
	case b = <-bDone:
	case <-time.After(patience):
		waited = true
	}
	close(gate)
	<-aDone
	if waited {
		b = <-bDone
	}
	return b, waited
}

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
// when a session settles to Your turn: IdleSettle after it last went idle.
func TestOverlapIdleTable(t *testing.T) {
	const s = time.Second
	T := time.Unix(1_800_000_000, 0)
	none := time.Time{}
	for _, place := range []holdAt{atClock, atTranscript} {
		t.Run(string(place)+"/A idle, B busy, next look busy", func(t *testing.T) {
			o := newOverlap(t, T)
			o.record(t, "idle", T.Add(-s))
			o.run(t, place, 500*time.Millisecond, func() { o.record(t, "busy", T.Add(s)); o.set(T.Add(s)) })
			o.set(T.Add(9 * s))
			if got := o.read(); got != pagedata.MarkWorking {
				t.Errorf("next look says %s, want Working", got)
			}
			o.record(t, "idle", T.Add(10*s))
			if got := o.settles(T.Add(10 * s)); got != IdleSettle {
				t.Errorf("settles %v after the second idle, want %v", got, IdleSettle)
			}
		})
		t.Run(string(place)+"/A idle, B busy, idle again before the next look", func(t *testing.T) {
			o := newOverlap(t, T)
			o.record(t, "idle", T.Add(-s))
			o.run(t, place, 500*time.Millisecond, func() { o.record(t, "busy", T.Add(s)); o.set(T.Add(s)) })
			o.record(t, "idle", T.Add(10*s))
			if got := o.settles(T.Add(10 * s)); got != IdleSettle {
				t.Errorf("settles %v after the second idle, want %v", got, IdleSettle)
			}
		})
		t.Run(string(place)+"/A idle, busy unseen, B idle at a later time", func(t *testing.T) {
			o := newOverlap(t, T)
			o.record(t, "idle", T.Add(-s))
			o.run(t, place, 500*time.Millisecond, func() { o.record(t, "idle", T.Add(10*s)); o.set(T.Add(10 * s)) })
			if got := o.settles(T.Add(10 * s)); got != IdleSettle {
				t.Errorf("settles %v after the second idle, want %v", got, IdleSettle)
			}
		})
	}
	// A busy record reads no transcript, so A is held at the clock only.
	t.Run("clock/A busy, B idle, record with a time", func(t *testing.T) {
		o := newOverlap(t, T)
		o.record(t, "busy", T)
		o.run(t, atClock, 500*time.Millisecond, func() { o.record(t, "idle", T.Add(10*s)); o.set(T.Add(10 * s)) })
		if got := o.settles(T.Add(10 * s)); got != IdleSettle {
			t.Errorf("settles %v after the idle, want %v", got, IdleSettle)
		}
	})
	t.Run("clock/A busy, B idle, record without a time", func(t *testing.T) {
		o := newOverlap(t, T)
		o.record(t, "busy", none)
		o.run(t, atClock, 500*time.Millisecond, func() { o.record(t, "idle", none); o.set(T.Add(10 * s)) })
		// B saw it idle at 10s; the next look comes 2s later.
		o.set(T.Add(12 * s))
		o.read()
		if got := o.settles(T.Add(12*s)) + 2*s; got != IdleSettle {
			t.Errorf("settles %v after B saw it idle, want %v", got, IdleSettle)
		}
	})
	t.Run("clock/idle seen earlier, A busy, B idle at a later time", func(t *testing.T) {
		o := newOverlap(t, T)
		o.record(t, "idle", T.Add(-s))
		o.read()
		o.record(t, "busy", T.Add(s))
		b, _ := o.run(t, atClock, 500*time.Millisecond, func() { o.record(t, "idle", T.Add(10*s)); o.set(T.Add(10 * s)) })
		if b != pagedata.MarkWorking {
			t.Errorf("B itself says %s just after the second idle, want Working", b)
		}
		if got := o.settles(T.Add(10 * s)); got != IdleSettle {
			t.Errorf("the next looks settle %v after the second idle, want %v", got, IdleSettle)
		}
	})
}

// brokenConn fails every write, so an answer never reaches the hook.
type brokenConn struct{ net.Conn }

func (brokenConn) Write([]byte) (int, error) { return 0, os.ErrDeadlineExceeded }

type brokenListener struct{ net.Listener }

func (l brokenListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return brokenConn{c}, nil
}

// requests is a real request table fed by o's readings, and a function that
// raises a request for s1 and hands its card out.
func (o *overlap) requests(t *testing.T) (*permreq.Table, func() string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "overlap")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "hook.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	tb := permreq.New(func(_ context.Context, session string) (string, bool) { return "d1", session == "s1" }, 0)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); tb.Serve(ctx, brokenListener{ln}) }()
	t.Cleanup(func() { cancel(); <-done })
	o.next = func(rd Reading) { tb.Observe(rd.Session, rd.At, rd.Permission, rd.Out) }
	return tb, func() string {
		conn, err := net.Dial("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		if _, err := conn.Write([]byte(`{"v":1,"session_id":"s1","tool_name":"Bash","tool_input":{"command":"ls"}}` + "\n")); err != nil {
			t.Fatal(err)
		}
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			if c := tb.Card("d1"); c != nil {
				return c.ID
			}
		}
		t.Fatal("no card")
		return ""
	}
}

// TestOverlapCardMisses: A saw idle, B saw the permission wait, and one more
// reading sees no wait. The wait lies between the two misses, so the card
// must stay. "in order" is the same three readings with no overlap.
func TestOverlapCardMisses(t *testing.T) {
	for _, place := range []holdAt{"in order", atClock, atTranscript} {
		t.Run(string(place), func(t *testing.T) {
			o := newOverlap(t, time.Now())
			tb, raise := o.requests(t)
			id := raise()
			from := time.Now()
			at := func(k int) time.Time { return from.Add(time.Duration(k)*2*permreq.ReadingGap + time.Millisecond) }
			o.set(at(1))
			o.record(t, "idle", time.Time{})
			toWaiting := func() { o.record(t, "waiting", time.Time{}); o.set(at(2)) }
			var waited bool
			if place == "in order" {
				o.read()
				toWaiting()
				o.read()
			} else {
				_, waited = o.run(t, place, 500*time.Millisecond, toWaiting)
			}
			o.mu.Lock()
			t.Logf("B had to wait for A: %v; A's reading was handed over last: %v", waited, !o.seen[len(o.seen)-1].Permission)
			o.mu.Unlock()
			if c := tb.Card("d1"); c == nil || c.ID != id {
				t.Fatal("the card is gone before the third reading")
			}
			o.record(t, "busy", time.Time{})
			o.set(at(3))
			o.read()
			if tb.Card("d1") == nil {
				t.Errorf("the card closed, though a permission wait came between the two misses")
			}
		})
	}
}

// TestOverlapOrder counts how often A's older reading is handed over after
// B's newer one, with A held in its transcript read.
func TestOverlapOrder(t *testing.T) {
	const runs = 200
	late, waits := 0, 0
	for i := 0; i < runs; i++ {
		o := newOverlap(t, time.Unix(1_800_000_000, 0))
		o.record(t, "idle", time.Time{})
		_, waited := o.run(t, atTranscript, 50*time.Millisecond, func() { o.record(t, "waiting", time.Time{}) })
		if waited {
			waits++
		}
		if !o.seen[len(o.seen)-1].Permission {
			late++
		}
	}
	t.Logf("B waited for A in %d of %d runs", waits, runs)
	if late > 0 {
		t.Errorf("A's older reading came after B's in %d of %d runs", late, runs)
	}
}

// TestOverlapHandOff: A saw idle and is held up; then a request is raised,
// its answer doesn't reach the session, and B sees the wait still standing.
// A's reading is older than the hand-off, so it must not forget the reason.
// "A alone" has no B.
func TestOverlapHandOff(t *testing.T) {
	for _, withB := range []bool{true, false} {
		for _, place := range []holdAt{atClock, atTranscript} {
			t.Run(fmt.Sprintf("%s/B reads %v", place, withB), func(t *testing.T) {
				o := newOverlap(t, time.Now())
				tb, raise := o.requests(t)
				o.record(t, "idle", time.Time{})
				handOff := func() {
					id := raise()
					if got := tb.ApplyAnswer("d1", id, true, ""); got != permreq.AnswerNotDelivered {
						t.Fatalf("ApplyAnswer = %q", got)
					}
					o.record(t, "waiting", time.Time{})
					o.set(time.Now())
				}
				if withB {
					o.run(t, place, 500*time.Millisecond, handOff)
				} else {
					o.alone(t, place, handOff)
				}
				if got := tb.HandOff("s1"); got != permreq.HandOffNotDelivered {
					t.Errorf("the reason reads %q, want %q", got, permreq.HandOffNotDelivered)
				}
			})
		}
	}
}

// alone is run without B.
func (o *overlap) alone(t *testing.T, place holdAt, between func()) {
	t.Helper()
	o.mu.Lock()
	o.hold, o.calls = place, 0
	o.entered, o.gate = make(chan struct{}), make(chan struct{})
	entered, gate := o.entered, o.gate
	o.mu.Unlock()
	done := make(chan struct{})
	go func() { defer close(done); o.read() }()
	<-entered
	between()
	close(gate)
	<-done
}
