package marks

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	heldmsg "github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// TestIsWaiting asks of session s1, task d1, under each reading of its status
// record, with no permission request held for it and with one.
func TestIsWaiting(t *testing.T) {
	const busy = `{"sessionId":"s1","status":"busy"}`
	for _, c := range []struct {
		name  string
		files map[string]string
		agent string
		// want is the answer with no request held; with one it's always true.
		want bool
	}{
		{"a permission prompt", map[string]string{"1.json": `{"sessionId":"s1","status":"waiting","waitingFor":"permission prompt"}`}, "claude", true},
		{"a question", map[string]string{"1.json": `{"sessionId":"s1","status":"waiting","waitingFor":"input needed"}`}, "claude", true},
		{"another dialog", map[string]string{"1.json": `{"sessionId":"s1","status":"waiting"}`}, "claude", true},
		{"a session whose agent isn't given", map[string]string{"1.json": `{"sessionId":"s1","status":"waiting"}`}, "", true},
		{"busy", map[string]string{"1.json": busy}, "claude", false},
		{"busy beside a stale waitingFor", map[string]string{"1.json": `{"sessionId":"s1","status":"busy","waitingFor":"permission prompt"}`}, "claude", false},
		{"shell", map[string]string{"1.json": `{"sessionId":"s1","status":"shell"}`}, "claude", false},
		{"idle", map[string]string{"1.json": `{"sessionId":"s1","status":"idle"}`}, "claude", false},
		{"no record", nil, "claude", false},
		{"another session waiting", map[string]string{"1.json": busy, "2.json": `{"sessionId":"s2","status":"waiting"}`}, "claude", false},
		{"a record that isn't whole", map[string]string{"1.json": `{"sessionId":"s1","status":"wai`}, "claude", false},
		{"a waitingFor of no known shape", map[string]string{"1.json": `{"sessionId":"s1","status":"waiting","waitingFor":7}`}, "claude", false},
		{"two records, the second waiting", map[string]string{"1.json": busy, "2.json": `{"sessionId":"s1","status":"waiting"}`}, "claude", false},
		{"two records, the first waiting", map[string]string{"1.json": `{"sessionId":"s1","status":"waiting"}`, "2.json": busy}, "claude", false},
		{"another agent", map[string]string{"1.json": `{"sessionId":"s1","status":"waiting"}`}, "codex", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			for name, body := range c.files {
				h.write(t, name, body)
			}
			ts := listed("d1", "s1")
			ts.Session.Agent = c.agent
			// The mark says waiting in the same cases.
			marker := newMarker(h.home, nil, nil, time.Now)
			if got := marker.Marks([]tasks.Task{ts})[0]; (got == pagedata.MarkWaiting) != c.want {
				t.Errorf("the mark is %s, and a wait is %v", got, c.want)
			}
			m := lookless(t, h.home, nil)
			if got := m.IsWaiting(ts); got != c.want {
				t.Errorf("with no request table: %v, want %v", got, c.want)
			}
			request := ""
			m.SetPending(func(id string) string {
				if id != "d1" {
					t.Errorf("asked for the request of %q, want d1", id)
				}
				return request
			})
			if got := m.IsWaiting(ts); got != c.want {
				t.Errorf("with no request held: %v, want %v", got, c.want)
			}
			request = "r1"
			if !m.IsWaiting(ts) {
				t.Error("with a request held: false, want true")
			}
			if len(m.idleSince) != 1 {
				t.Errorf("the table of idle processes is %v, want it as it was", m.idleSince)
			}
		})
	}

	// The job state isn't asked: one that waits on a person doesn't make an
	// idle session's record a wait.
	t.Run("a job state that waits on a person", func(t *testing.T) {
		h := settled(t)
		h.writeJob(t, idleShort, `{"sessionId":"`+idleID+`","state":"blocked","tempo":"blocked","needs":"an answer"}`)
		if lookless(t, h.home, nil).IsWaiting(idleTask(idleShort)) {
			t.Error("with an idle record: true, want false")
		}
	})

	t.Run("a home that can't be read", func(t *testing.T) {
		m := lookless(t, "", os.ErrPermission)
		if m.IsWaiting(listed("d1", "s1")) {
			t.Error("with no request held: true, want false")
		}
		m.SetPending(func(string) string { return "r1" })
		if !m.IsWaiting(listed("d1", "s1")) {
			t.Error("with a request held: false, want true")
		}
	})
}

// TestMustHold: a message stays held while the session waits on a person, and
// while nothing tells whether it does.
func TestMustHold(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"waiting", map[string]string{"1.json": `{"sessionId":"s1","status":"waiting"}`}, true},
		{"busy", map[string]string{"1.json": `{"sessionId":"s1","status":"busy"}`}, false},
		{"idle", map[string]string{"1.json": `{"sessionId":"s1","status":"idle"}`}, false},
		{"no record", nil, false},
		{"a record that isn't whole", map[string]string{"1.json": `{"sessionId":"s1","status":"wai`}, true},
		{"a status of no known word", map[string]string{"1.json": `{"sessionId":"s1","status":"thinking"}`}, true},
		{"two records", map[string]string{"1.json": `{"sessionId":"s1","status":"busy"}`, "2.json": `{"sessionId":"s1","status":"idle"}`}, true},
		{"another session's record not whole", map[string]string{"1.json": `{"sessionId":"s1","status":"busy"}`, "2.json": `{"sessionId":"s2","sta`}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			for name, body := range c.files {
				h.write(t, name, body)
			}
			m := lookless(t, h.home, nil)
			if got := m.MustHold(listed("d1", "s1")); got != c.want {
				t.Errorf("MustHold = %v, want %v", got, c.want)
			}
			m.SetPending(func(string) string { return "r1" })
			if !m.MustHold(listed("d1", "s1")) {
				t.Error("with a request held: false, want true")
			}
			if len(m.idleSince) != 1 {
				t.Errorf("the table of idle processes is %v, want it as it was", m.idleSince)
			}
		})
	}
	if !lookless(t, "", os.ErrPermission).MustHold(listed("d1", "s1")) {
		t.Error("with a home that can't be read: false, want true")
	}
}

// lookless is a marker that fails the test when it reads a transcript, asks
// for a card or hands over a Reading. Its table holds one idle process of
// another session, which a look of any other kind would forget.
func lookless(t *testing.T, home string, homeErr error) *Marker {
	t.Helper()
	m := newMarker(home, homeErr, func(tasks.Task) (transcript.LineKind, error) {
		t.Error("a transcript was read")
		return transcript.LineKind{}, transcript.ErrNoTurnLine
	}, time.Now)
	m.SetHeld(func(string) *pagedata.Card {
		t.Error("a card was asked for")
		return nil
	})
	m.SetObserve(func(rd Reading) { t.Errorf("a reading was handed over: %+v", rd) })
	m.idleSince[process{session: "s9", file: "9.json"}] = idleEntry{since: time.Unix(1_800_000_000, 0)}
	return m
}

// TestIsWaitingIsNoLook: a card with one miss stays open however often the
// last check is made, and closes at the next look that shows no wait.
func TestIsWaitingIsNoLook(t *testing.T) {
	o := newOverlap(t, time.Now())
	o.ts = []tasks.Task{listed("d1", "s1")}
	tb, raise := o.requests(t)
	o.m.SetHeld(tb.Card)
	o.m.SetPending(tb.Pending)
	o.record(t, "busy", time.Time{})
	id := raise()
	from := time.Now()
	at := func(k int) time.Time { return from.Add(time.Duration(k)*2*permreq.ReadingGap + time.Millisecond) }

	o.set(at(1))
	o.read()
	if tb.Pending("d1") != id {
		t.Fatal("the card closed at its first miss")
	}
	for k := 2; k < 7; k++ {
		o.set(at(k))
		if !o.m.IsWaiting(o.ts[0]) {
			t.Fatal("a session with a held request isn't waiting")
		}
	}
	if tb.Pending("d1") != id {
		t.Error("the card closed, so a last check counted as a look")
	}
	o.set(at(7))
	o.read()
	if got := tb.Pending("d1"); got != "" {
		t.Errorf("request %q is still held after its second miss", got)
	}
}

// sends is a niwa that takes every message and counts them.
type sends int

func (n *sends) Retask(context.Context, string, niwarun.Target, niwarun.Prompt) niwarun.Answer {
	*n++
	return niwarun.Answer{Outcome: niwarun.Delivered}
}

// TestWaitStartsDuringTheTranscriptRead runs the delivery loop over a message
// for a session that went idle just now, so its transcript is read. While
// that read is under way the session starts waiting on a person, by its
// status record or by a permission request. The mark still says Your turn, and
// the message must stay held. The last case is a session that doesn't start
// waiting.
func TestWaitStartsDuringTheTranscriptRead(t *testing.T) {
	for _, c := range []struct {
		name            string
		record, request bool
	}{
		{"its record reads waiting", true, false},
		{"bunki holds a permission request", false, true},
		{"it isn't waiting", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			start := time.Now()
			o := newOverlap(t, start)
			o.ts = []tasks.Task{listed("d1", "s1")}
			tb, raise := o.requests(t)
			o.m.SetHeld(tb.Card)
			o.m.SetPending(tb.Pending)
			o.record(t, "idle", start)
			transcripts := 0
			o.m.lastLine = func(tasks.Task) (transcript.LineKind, error) {
				transcripts++
				if c.record {
					o.record(t, "waiting", start)
				}
				if c.request {
					raise()
				}
				return turnEnd, nil
			}

			dir, err := appdata.Open(filepath.Join(t.TempDir(), "data"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = dir.Close() })
			store, err := heldmsg.Load(dir, func() ([]string, error) { return []string{"/ws"}, nil })
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.Hold(heldmsg.Task{ID: "d1", SessionID: "s1", Target: "s1", Workspace: "/ws", Name: "report"}, "heron"); err != nil {
				t.Fatal(err)
			}
			// The loop ends after its first pass, so everything but the
			// send, which Run waits for, runs on this goroutine.
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var sent sends
			passes := 0
			loop := &heldmsg.Deliverer{
				Store: store,
				Niwa:  &sent,
				Tasks: func(context.Context) ([]tasks.Task, bool) { return o.ts, true },
				Mark: func(tasks.Task) string {
					if passes++; passes > 1 {
						return pagedata.MarkWaiting
					}
					defer cancel()
					mark := o.read()
					if mark != pagedata.MarkYourTurn {
						t.Errorf("the mark is %q, want %q", mark, pagedata.MarkYourTurn)
					}
					return mark
				},
				Waiting: o.m.IsWaiting,
			}
			loop.Run(ctx)

			if transcripts != 1 {
				t.Errorf("the transcript was read %d times, want once, for the mark alone", transcripts)
			}
			want, state := sends(1), pagedata.HeldDelivered
			if c.record || c.request {
				want, state = 0, pagedata.HeldWaiting
			}
			if got := store.All()["d1"]; sent != want || got.State != state {
				t.Errorf("%d sends and the message is %+v, want %d and it %s", sent, got, want, state)
			}
		})
	}
}
