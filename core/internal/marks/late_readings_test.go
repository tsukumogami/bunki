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
	ts      []tasks.Task // what each read marks
}

func newOverlap(t *testing.T, start time.Time) *overlap {
	t.Helper()
	o := &overlap{h: newHarness(t), t: start, ts: []tasks.Task{task("s1", "yes")}}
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

func (o *overlap) read() string { return o.m.Marks(o.ts)[0] }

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
