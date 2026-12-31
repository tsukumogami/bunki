package watch

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// heldStops is a Loop that marks sessions, reads their closing messages and asks
// koto and niwa, each run of which can be made to take a while. Its first session
// is a, which works, in /ws, which a window shows.
type heldStops struct {
	*talking
	*stopping

	// takes is how long a read of each kind takes, and lists a listing.
	takes [kinds]time.Duration
	lists time.Duration

	runs []slowRun
	base time.Time // when a stopped
	seen []shot
}

// slowRun is what lets go of the reads that began in one tick.
type slowRun struct {
	ends    time.Time
	release func()
}

// shot is a's entry after a tick in which it changed, how long after the stop that
// was, and how many commits changed anything in that tick.
type shot struct {
	at      time.Duration
	commits uint64
	entry   store.Session
}

const turnOfA = "Built."

func (c *heldStops) marks() *marking { return c.talking.marking }

func newHeldStops(t *testing.T, sessions ...string) *heldStops {
	t.Helper()
	if len(sessions) == 0 {
		sessions = []string{"/ws:a", "/ws:b"}
	}
	talks := newTalking(t, sessions...)
	c := &heldStops{talking: talks, stopping: asksKoto(t, talks.marking)}
	for i := range c.marks().niwa.result.Sessions {
		s := &c.marks().niwa.result.Sessions[i]
		s.ShortID = "short-" + s.SessionName
	}
	c.koto.wait["s-a"] = waiting("report-check", `{"kind":"person","note":"which one","met":false}`)
	c.marks().writes("s-a", asked("s-a", "p1", "Build it.")+says("s-a", "m1", turnOfA))
	for i, s := range sessions {
		c.marks().says(i+1, "s-"+s[strings.Index(s, ":")+1:], busyRecord)
	}
	c.shows("/ws")
	return c
}

// stop has a's record say it's idle since now, or since the time before now that's
// given.
func (c *heldStops) stop(ago time.Duration) {
	c.base = c.marks().now()
	c.seen = nil
	c.idle(c.base.Add(-ago))
}

func (c *heldStops) idle(since time.Time) {
	c.marks().says(1, "s-a", fmt.Sprintf(`"status":"idle","statusUpdatedAt":%d`, since.UnixMilli()))
}

// ended writes the turn-end line.
func (c *heldStops) ended() {
	c.marks().writes("s-a", asked("s-a", "p1", "Build it.")+says("s-a", "m1", turnOfA)+turnEnd("s-a"))
}

// goes ticks until d has passed. Before the clock moves on everything has ended
// and been taken in, but for the runs that take longer.
func (c *heldStops) goes(d time.Duration) {
	m := c.marks()
	m.t.Helper()
	for ; d > 0; d -= Tick {
		now := m.now()
		// Before any run is let go of: its answer can be taken in at once.
		was, entry := c.commits(), c.a()
		var left []slowRun
		for _, r := range c.runs {
			if r.ends.After(now) {
				left = append(left, r)
			} else {
				r.release()
			}
		}
		c.runs = left
		for kind, takes := range c.takes {
			if takes > 0 {
				c.runs = append(c.runs, slowRun{now.Add(takes), c.koto.hold(kind)})
			}
		}
		if c.lists > 0 {
			c.runs = append(c.runs, slowRun{now.Add(c.lists), m.niwa.hold()})
		}
		m.tick()
		m.until("all but the slow runs to end", c.quiet)
		if n := c.commits() - was; n > 0 && entryText(c.a()) != entryText(entry) {
			c.seen = append(c.seen, shot{now.Sub(c.base), n, c.a()})
		}
		m.jump(Tick)
	}
}

// a is a's entry, empty while there's none.
func (c *heldStops) a() store.Session {
	v, _ := c.marks().store.Get(store.SessionKey("d-a"))
	e, _ := v.(store.Session)
	return e
}

// entryText is e as a window gets it.
func entryText(e store.Session) string {
	text, _ := json.Marshal(e)
	return string(text)
}

func (c *heldStops) commits() uint64 {
	seq, _ := c.marks().store.Commit(nil, nil)
	return seq
}

func (c *heldStops) quiet() bool {
	m := c.marks()
	m.Loop.mu.Lock()
	defer m.Loop.mu.Unlock()
	for _, p := range m.places {
		if p.busy {
			return false
		}
	}
	if m.koto.out != m.kotoHeld() || m.talks.round != nil {
		return false
	}
	for _, t := range m.talks.by {
		if t.out > 0 || t.looking {
			return false
		}
	}
	if m.list.running == nil {
		return true
	}
	m.niwa.mu.Lock()
	defer m.niwa.mu.Unlock()
	held := 0
	for _, n := range m.niwa.held {
		held += n
	}
	// One that has come back is no longer out shortly before it's taken in.
	return m.list.running.started && held > 0 && m.list.out == held
}

// eachPhase runs a test with a stop at each place between two slow looks.
func eachPhase(t *testing.T, test func(t *testing.T, c *heldStops)) {
	for phase := range lookEvery {
		t.Run(fmt.Sprintf("%d ticks after a look", phase), func(t *testing.T) {
			c := newHeldStops(t)
			c.goes(5*time.Second + time.Duration(phase)*Tick)
			test(t, c)
			for _, r := range c.runs {
				r.release()
			}
		})
	}
}

// wantWhole checks that a's stop came in one commit that changed nothing else, with
// all that's told of it, between from and by after it, and that its wait was read
// once.
func (c *heldStops) wantWhole(from, by time.Duration) {
	t := c.marks().t
	t.Helper()
	if len(c.seen) != 1 {
		t.Fatalf("a's entry changed %d times, want once: %+v", len(c.seen), c.seen)
	}
	s := c.seen[0]
	if s.commits != 1 {
		t.Errorf("the tick had %d commits, want 1", s.commits)
	}
	if e := s.entry; e.Mark != pagedata.MarkYourTurn || e.WaitAnswer == nil || e.WaitAnswer.Status != pagedata.WaitOK || e.Closing == nil || e.Closing.Text != turnOfA {
		t.Errorf("the commit has the mark %q, the wait %+v and the closing message %+v", e.Mark, e.WaitAnswer, e.Closing)
	}
	if s.at < from || s.at > by {
		t.Errorf("it came after %v, want %v to %v", s.at, from, by)
	}
	if n, _ := c.koto.counts("s-a"); n != 1 {
		t.Errorf("the wait was read %d times, want once", n)
	}
}

// A turn-end line up to 1.5 seconds late shows the mark, the wait and the closing
// message in one commit within 2 seconds of the stop.
func TestLateTurnEndLineShowsMarkAndWaitTogether(t *testing.T) {
	for _, late := range []time.Duration{0, 500 * time.Millisecond, 1500 * time.Millisecond} {
		t.Run(late.String(), func(t *testing.T) {
			eachPhase(t, func(t *testing.T, c *heldStops) {
				r := c.reader()
				c.stop(0)
				c.goes(late)
				c.ended()
				c.goes(8 * time.Second)
				c.wantWhole(late, 2*time.Second)
				wantKeys(t, "after the stop", change(t, r), store.SessionKey("d-a"))
			})
		})
	}
}

// The status record and the job state go on being written for a moment as a turn
// ends. koto reads neither, so the stop's wait is still read once. A change that
// comes later is a sign again.
func TestAStopIsReadOnceAsItsFilesAreWritten(t *testing.T) {
	for _, row := range []struct {
		name     string
		line     bool
		takes    time.Duration
		from, by time.Duration
	}{
		{"with the turn-end line", true, 0, 250 * time.Millisecond, 2 * time.Second},
		{"with it, and a slow koto", true, time.Second, time.Second, 2 * time.Second},
		{"with no line", false, 0, 3 * time.Second, 5 * time.Second},
	} {
		t.Run(row.name, func(t *testing.T) {
			eachPhase(t, func(t *testing.T, c *heldStops) {
				m := c.marks()
				job := func(state string) {
					file(t, filepath.Join(m.HarnessHome, "jobs", "short-a", "state.json"), `{"sessionId":"s-a","name":"a","state":"`+state+`"}`, m.now())
				}
				again := func(more int) {
					m.says(1, "s-a", fmt.Sprintf(`"status":"idle","statusUpdatedAt":%d,"updatedAt":%d`, c.base.UnixMilli(), more))
				}
				job("working")
				c.goes(lookEvery * Tick)
				c.takes[waitRead] = row.takes
				c.stop(0)
				c.goes(Tick)
				if row.line {
					c.ended()
				}
				again(1)
				c.goes(2 * Tick)
				job("blocked")
				c.goes(3 * Tick)
				again(2)
				job("done")
				if !row.line {
					// The look that finds the stop settled finds this too.
					c.goes(6 * Tick)
					again(3)
				}
				c.goes(8 * time.Second)
				c.wantWhole(row.from, row.by)
				job("stopped")
				c.goes(5 * time.Second)
				if n, _ := c.koto.counts("s-a"); n != 2 {
					t.Errorf("after a change long after the stop, the wait was read %d times in all, want 2", n)
				}
			})
		})
	}
}

// koto can record a question while the stop is held or just after. Its own files tell
// of that, whatever the harness still writes, so the wait is read a second time. When
// that's the first read to name koto's session, the log gets its first look after it.
// A log written at most writeLag before the read began may be newer than its answer,
// and has it read a third time.
func TestAQuestionRecordedAsAStopIsHeld(t *testing.T) {
	const (
		unarmed = `{"v":1,"session":"report-check","armed":false,"reason":"none-declared","wait":null,"needs":[]}`
		wait    = `{"kind":"person","note":"which one","met":false}`
	)
	for _, row := range []struct {
		name  string
		first string // koto's answer to the first read
		line  bool
		takes time.Duration
		after time.Duration // when the question is recorded
		shown bool          // whether the stop shows by then
		names bool          // whether the second read is the first to name koto's session
	}{
		{"while it's held", unarmed, false, 0, time.Second, false, false},
		{"just after", unarmed, true, 0, 1500 * time.Millisecond, true, false},
		{"while the first read runs", unarmed, false, 1500 * time.Millisecond, 500 * time.Millisecond, false, true},
		{"in a session koto didn't know", noWait, false, 0, time.Second, false, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			eachPhase(t, func(t *testing.T, c *heldStops) {
				m := c.marks()
				var second time.Time
				c.koto.wait["s-a"] = func(n int) string {
					switch n {
					case 1:
						return row.first
					case 2:
						second = m.now()
					}
					return waiting("report-check", wait)(n)
				}
				if row.first != noWait {
					c.file(pointerOfA, "one")
					c.file(logOfA, "one")
				}
				c.goes(lookEvery * Tick)
				c.takes[waitRead] = row.takes
				c.stop(0)
				if row.line {
					c.ended()
				}
				c.goes(row.after)
				if e := c.a(); (e.Mark == pagedata.MarkYourTurn) != row.shown {
					t.Fatalf("as the question is recorded, the entry has the mark %q", e.Mark)
				}
				if n, _ := c.koto.counts("s-a"); n != 1 {
					t.Fatalf("by then the wait was read %d times, want once", n)
				}
				recorded := m.now()
				c.file(logOfA, "another")
				c.file(pointerOfA, "another")
				m.says(1, "s-a", fmt.Sprintf(`"status":"idle","statusUpdatedAt":%d,"updatedAt":1`, c.base.UnixMilli()))
				c.goes(8 * time.Second)
				if e := c.a(); e.Mark != pagedata.MarkYourTurn || e.WaitAnswer == nil || e.WaitAnswer.Wait == nil || len(e.WaitAnswer.Wait.Items) != 1 {
					t.Errorf("the entry has the mark %q and the wait %+v, want the question", e.Mark, e.WaitAnswer)
				}
				want := 2
				if row.names && second.Sub(recorded) <= writeLag {
					want = 3
				}
				if n, _ := c.koto.counts("s-a"); n != want {
					t.Errorf("the wait was read %d times, want %d", n, want)
				}
			})
		})
	}
}

// The closing message a stop shows with is the turn's last, though the record had
// an earlier one when it was first read.
func TestAStopShowsWithTheTurnsLastMessage(t *testing.T) {
	const early = "I'll look."
	for _, row := range []struct {
		name     string
		after    time.Duration
		end      string
		from, by time.Duration
	}{
		{"with the turn-end line", 750 * time.Millisecond, turnEnd("s-a"), 750 * time.Millisecond, 2 * time.Second},
		{"with none", 2750 * time.Millisecond, "", 3 * time.Second, 5 * time.Second},
	} {
		t.Run(row.name, func(t *testing.T) {
			eachPhase(t, func(t *testing.T, c *heldStops) {
				text := asked("s-a", "p1", "Build it.") + says("s-a", "m0", early)
				c.marks().writes("s-a", text)
				c.goes(lookEvery * Tick)
				c.stop(0)
				c.goes(row.after)
				c.marks().writes("s-a", text+says("s-a", "m1", turnOfA)+row.end)
				c.goes(8 * time.Second)
				c.wantWhole(row.from, row.by)
			})
		})
	}
}

// A turn's last lines can come just after the look at the conversation and before
// the look that finds the turn over. The stop still shows with them.
func TestAStopShowsWithLinesALookMissed(t *testing.T) {
	eachPhase(t, func(t *testing.T, c *heldStops) {
		m := c.marks()
		text := asked("s-a", "p1", "Build it.") + says("s-a", "m0", "I'll look.")
		m.writes("s-a", text)
		c.goes(lookEvery * Tick)
		c.stop(0)
		c.goes(500 * time.Millisecond)
		var once sync.Once
		record := transcript.RecordPath(m.HarnessHome, m.known.byID["d-a"].Session.InstancePath, "s-a")
		m.Loop.mu.Lock()
		look := m.look
		m.look = func(path string) (fs.FileInfo, error) {
			info, err := look(path)
			if path == record {
				once.Do(func() { m.writes("s-a", text+says("s-a", "m1", turnOfA)+turnEnd("s-a")) })
			}
			return info, err
		}
		m.Loop.mu.Unlock()
		c.goes(8 * time.Second)
		c.wantWhole(500*time.Millisecond, 2*time.Second)
	})
}

// With no turn-end line the stop is settled by the clock, and shows whole then.
func TestMissingTurnEndLineSettlesAfterThreeSeconds(t *testing.T) {
	eachPhase(t, func(t *testing.T, c *heldStops) {
		c.stop(0)
		c.goes(10 * time.Second)
		c.wantWhole(3*time.Second, 5*time.Second)
	})
}

// A reply written after the stop was shown changes the closing message alone, and
// runs neither koto nor niwa. After the turn-end line the record is left alone.
func TestLateReplyPutsClosingMessageRight(t *testing.T) {
	eachPhase(t, func(t *testing.T, c *heldStops) {
		m := c.marks()
		c.stop(0)
		c.goes(4 * time.Second)
		c.wantWhole(3*time.Second, 5*time.Second)
		lists, _ := m.niwa.counts("/ws")
		waits, modes := c.koto.counts("s-a")

		before := c.a()
		text := asked("s-a", "p1", "Build it.") + says("s-a", "m1", turnOfA) + says("s-a", "m2", "And tested.")
		m.writes("s-a", text)
		c.goes(2 * time.Second)
		if len(c.seen) != 2 || c.seen[1].commits != 1 {
			t.Fatalf("the late reply gave %+v, want one more commit", c.seen[1:])
		}
		after := c.a()
		if after.Closing == nil || after.Closing.Text != "And tested." {
			t.Errorf("the closing message is %+v", after.Closing)
		}
		after.Closing = before.Closing
		if entryText(after) != entryText(before) {
			t.Errorf("the late reply changed more than the closing message:\n%s\n%s", entryText(before), entryText(after))
		}

		m.writes("s-a", text+turnEnd("s-a"))
		c.goes(2 * time.Second)
		looks := c.looksAt("s-a")
		c.goes(10 * time.Second)
		if n := c.looksAt("s-a") - looks; n != 0 {
			t.Errorf("the record was looked at %d times after the turn-end line", n)
		}
		if len(c.seen) != 2 {
			t.Errorf("the turn-end line changed the entry: %+v", c.seen[2:])
		}
		if now, _ := m.niwa.counts("/ws"); now != lists {
			t.Errorf("niwa ran %d times for it", now-lists)
		}
		if w, n := c.koto.counts("s-a"); w != waits || n != modes {
			t.Errorf("koto ran %d times for it", w-waits+n-modes)
		}
	})
}

// wantMarkAlone checks that a's mark came alone between from and by after the stop,
// and its wait in one commit after that.
func (c *heldStops) wantMarkAlone(from, by time.Duration, mode bool) {
	t := c.marks().t
	t.Helper()
	if len(c.seen) != 2 {
		t.Fatalf("a's entry changed %d times, want twice: %+v", len(c.seen), c.seen)
	}
	first, then := c.seen[0], c.seen[1]
	if e := first.entry; e.Mark != pagedata.MarkYourTurn || e.WaitAnswer != nil || e.ModeAnswer != nil {
		t.Errorf("the first commit has the mark %q, the wait %+v and the mode %+v", e.Mark, e.WaitAnswer, e.ModeAnswer)
	}
	if first.at < from || first.at > by {
		t.Errorf("the mark came after %v, want %v to %v", first.at, from, by)
	}
	if e := then.entry; then.commits != 1 || e.Mark != pagedata.MarkYourTurn || e.WaitAnswer == nil || mode && e.ModeAnswer == nil {
		t.Errorf("%d commits then left the mark %q, the wait %+v and the mode %+v", then.commits, e.Mark, e.WaitAnswer, e.ModeAnswer)
	}
}

// A koto or a niwa that takes 2.5 seconds holds the mark back for 2 at most, and
// what it says then comes in one commit.
func TestASlowAnswerLeavesTheMarkAlone(t *testing.T) {
	const slow = 2500 * time.Millisecond
	t.Run("koto", func(t *testing.T) {
		eachPhase(t, func(t *testing.T, c *heldStops) {
			c.takes[waitRead] = slow
			c.stop(0)
			c.ended()
			c.goes(10 * time.Second)
			c.wantMarkAlone(0, 2*time.Second, false)
		})
	})
	t.Run("niwa", func(t *testing.T) {
		eachPhase(t, func(t *testing.T, c *heldStops) {
			// The listing knows nothing of a prompt sent just before the stop.
			delete(c.koto.wait, "s-a")
			c.auto()
			c.lists = slow
			c.stop(0)
			c.marks().writes("s-a", promptAt(c.base)+turnEnd("s-a"))
			c.goes(10 * time.Second)
			c.wantMarkAlone(0, 2*time.Second, true)
		})
	})
	t.Run("koto twice, with no turn-end line", func(t *testing.T) {
		eachPhase(t, func(t *testing.T, c *heldStops) {
			delete(c.koto.wait, "s-a")
			c.takes = [kinds]time.Duration{waitRead: slow, modeRead: slow}
			c.stop(0)
			c.goes(12 * time.Second)
			c.wantMarkAlone(3*time.Second, 5*time.Second, true)
		})
	})
}

// auto has niwa's listing give a the mode auto, and a listing run that says so.
func (c *heldStops) auto() {
	m := c.marks()
	m.niwa.set(func() {
		res := m.niwa.result
		res.Sessions = append([]tasks.Session(nil), res.Sessions...)
		res.Sessions[0].NiwaMode, res.Sessions[0].Activity.Known = niwaAuto, true
		m.niwa.result = res
	})
	m.Loop.mu.Lock()
	m.list.signed = true
	m.Loop.mu.Unlock()
	c.goes(4 * time.Second)
}

func promptAt(at time.Time) string {
	return strings.Replace(asked("s-a", "p1", "Build it."), "2026-01-02T03:04:05Z", at.UTC().Format(time.RFC3339Nano), 1) + says("s-a", "m1", turnOfA)
}

// A stop whose mode turns on niwa's facts goes by a listing begun after the newest
// prompt and after the session last left a request, a question or a dialog.
func TestAStopGoesByARecentListing(t *testing.T) {
	const asksHere = "asks here"
	for _, row := range []struct {
		name string
		mode string // koto's answer, "" for no record
		// before runs with a at work and its listing just taken, and the prompt is
		// written with the time it returns.
		before func(c *heldStops) time.Time
		runs   int // the listings the stop itself sets off
	}{
		{"begun after both", "", func(c *heldStops) time.Time { return c.marks().now().Add(-time.Minute) }, 0},
		{"begun before the prompt", "", func(c *heldStops) time.Time { return c.marks().now() }, 1},
		{"a mode koto knows", onRecord, func(c *heldStops) time.Time { return c.marks().now() }, 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := newHeldStops(t)
			delete(c.koto.wait, "s-a")
			if row.mode != "" {
				c.koto.mode["s-a"] = func(int) string { return row.mode }
			}
			c.goes(3 * time.Second)
			c.auto()
			c.goes(5 * time.Second)
			lists, _ := c.marks().niwa.counts("/ws")
			prompted := row.before(c)
			c.stop(0)
			c.marks().writes("s-a", promptAt(prompted)+turnEnd("s-a"))
			c.goes(10 * time.Second)
			if n, _ := c.marks().niwa.counts("/ws"); n-lists != row.runs {
				t.Errorf("the stop ran %d listings, want %d", n-lists, row.runs)
			}
			if len(c.seen) != 1 || c.seen[0].commits != 1 || c.a().ModeAnswer == nil || c.a().ModeAnswer.Status != pagedata.ModeNotInteractive {
				t.Errorf("the stop came as %+v", c.seen)
			}
			if e := c.a(); e.Mark != pagedata.MarkYourTurn || e.WaitAnswer == nil || e.Closing == nil {
				t.Errorf("it left the mark %q, the wait %+v and the closing message %+v", e.Mark, e.WaitAnswer, e.Closing)
			}
		})
	}

	// The turn's start sets one off, and so does the question's end. The stop finds
	// that one. A mode koto knows needs none.
	for _, known := range []bool{false, true} {
		t.Run(fmt.Sprintf("%s, known %v", asksHere, known), func(t *testing.T) {
			c := newHeldStops(t)
			m := c.marks()
			delete(c.koto.wait, "s-a")
			if known {
				c.koto.mode["s-a"] = func(int) string { return onRecord }
			}
			c.goes(3 * time.Second)
			c.auto()
			c.stop(0)
			c.ended()
			c.goes(5 * time.Second)
			lists, _ := m.niwa.counts("/ws")
			want := func(when string, runs int) {
				t.Helper()
				if known {
					runs = 0
				}
				if n, _ := m.niwa.counts("/ws"); n-lists != runs {
					t.Fatalf("%s, %d listings ran, want %d", when, n-lists, runs)
				}
			}
			m.writes("s-a", promptAt(m.now()))
			m.says(1, "s-a", busyRecord)
			c.goes(5 * time.Second)
			want("after the turn began", 1)
			m.says(1, "s-a", questionRecord)
			c.goes(5 * time.Second)
			want("at the question", 1)
			file(t, filepath.Join(m.HarnessHome, "sessions", "1.json"), `{"pid":`, m.now())
			c.goes(5 * time.Second)
			want("while its record is half written", 1)
			m.says(1, "s-a", busyRecord)
			c.goes(5 * time.Second)
			want("after the question", 2)
			c.stop(0)
			c.goes(6 * time.Second)
			want("after the stop", 2)
			if len(c.seen) != 1 || c.seen[0].entry.ModeAnswer == nil {
				t.Errorf("the stop came as %+v", c.seen)
			}
		})
	}

	t.Run("a session niwa gives no mode for", func(t *testing.T) {
		// Its mode doesn't turn on niwa's facts, so neither the turn's start, nor the
		// question's end, nor the stop needs a newer listing.
		c := newHeldStops(t)
		m := c.marks()
		delete(c.koto.wait, "s-a")
		c.goes(3 * time.Second)
		c.stop(0)
		c.ended()
		c.goes(5 * time.Second)
		lists, _ := m.niwa.counts("/ws")
		want := func(when string) {
			t.Helper()
			if n, _ := m.niwa.counts("/ws"); n != lists {
				t.Errorf("%s, %d listings ran, want none", when, n-lists)
			}
		}
		prompt := promptAt(m.now())
		m.writes("s-a", prompt)
		m.says(1, "s-a", busyRecord)
		c.goes(5 * time.Second)
		want("after the turn began")
		m.says(1, "s-a", questionRecord)
		c.goes(5 * time.Second)
		m.says(1, "s-a", busyRecord)
		c.goes(5 * time.Second)
		want("after the question")
		c.stop(0)
		m.writes("s-a", prompt+turnEnd("s-a"))
		c.goes(10 * time.Second)
		want("after the stop")
		if len(c.seen) != 1 || c.a().Mark != pagedata.MarkYourTurn || c.a().ModeAnswer == nil {
			t.Errorf("the stop came as %+v", c.seen)
		}
	})

	t.Run("begun before it left a question", func(t *testing.T) {
		// Its window comes only after the question, so that nothing set one off.
		c := newHeldStops(t)
		m := c.marks()
		delete(c.koto.wait, "s-a")
		c.shows("/other")
		c.goes(3 * time.Second)
		c.auto()
		m.says(1, "s-a", questionRecord)
		c.goes(5 * time.Second)
		m.says(1, "s-a", busyRecord)
		c.goes(5 * time.Second)
		lists, _ := m.niwa.counts("/ws")
		c.shows("/ws")
		c.stop(0)
		c.ended()
		c.goes(6 * time.Second)
		if n, _ := m.niwa.counts("/ws"); n-lists != 1 {
			t.Errorf("the stop ran %d listings, want 1", n-lists)
		}
	})
}

// A clock set back an hour leaves what a listing has to be newer than an hour
// ahead. The stop still shows its mark and its mode, and niwa isn't run again and
// again until the clock is there.
func TestAStopAfterTheClockWasSetBack(t *testing.T) {
	stops := func(c *heldStops) {
		c.stop(0)
		c.marks().writes("s-a", promptAt(c.base.Add(-time.Minute))+turnEnd("s-a"))
	}
	for name, row := range map[string]func(c *heldStops, back func()){
		"since it left a question": func(c *heldStops, back func()) {
			c.marks().says(1, "s-a", questionRecord)
			c.goes(5 * time.Second)
			c.marks().says(1, "s-a", busyRecord)
			c.goes(5 * time.Second)
			back()
			stops(c)
		},
		"since a prompt read later": func(c *heldStops, back func()) {
			prompt := promptAt(c.marks().now())
			c.marks().writes("s-a", prompt)
			c.goes(time.Second)
			back()
			c.stop(0)
			c.marks().writes("s-a", prompt+turnEnd("s-a"))
		},
		"since a prompt read already": func(c *heldStops, back func()) {
			prompt := promptAt(c.marks().now())
			c.stop(0)
			c.marks().writes("s-a", prompt+turnEnd("s-a"))
			c.goes(5 * time.Second)
			back()
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := newHeldStops(t)
			delete(c.koto.wait, "s-a")
			c.goes(3 * time.Second)
			c.auto()
			c.goes(5 * time.Second)
			row(c, func() {
				c.marks().jump(-time.Hour)
				c.goes(Tick)
			})
			c.goes(10 * time.Second)
			if e := c.a(); e.Mark != pagedata.MarkYourTurn || e.ModeAnswer == nil || e.ModeAnswer.Status != pagedata.ModeNotInteractive {
				t.Errorf("the entry has the mark %q and the mode %+v", e.Mark, e.ModeAnswer)
			}
			lists, _ := c.marks().niwa.counts("/ws")
			c.goes(20 * time.Second)
			if n, _ := c.marks().niwa.counts("/ws"); n != lists {
				t.Errorf("niwa ran %d times in 20 seconds in which nothing changed", n-lists)
			}
		})
	}
}

// A question, a dialog and a permission request show with the look that finds
// them, in one commit.
func TestWhatAPersonIsAskedShowsAtOnce(t *testing.T) {
	for kind, says := range map[string]string{
		pagedata.WaitQuestion: "input needed", pagedata.WaitPermission: "permission prompt", pagedata.WaitDialog: "dialog open",
	} {
		t.Run(kind, func(t *testing.T) {
			eachPhase(t, func(t *testing.T, c *heldStops) {
				r := c.reader()
				c.takes[waitRead] = 2500 * time.Millisecond // koto isn't waited for.
				c.stop(0)
				c.marks().says(1, "s-a", `"status":"waiting","waitingFor":"`+says+`"`)
				c.goes(time.Second)
				if len(c.seen) != 1 || c.seen[0].commits != 1 || c.seen[0].at > Tick {
					t.Fatalf("it came as %+v, want one commit with the next tick", c.seen)
				}
				if e := c.a(); e.Mark != pagedata.MarkWaiting || e.Wait == nil || e.Wait.Kind != kind {
					t.Errorf("the entry has the mark %q and the wait %+v", e.Mark, e.Wait)
				}
				wantKeys(t, "after it", change(t, r), store.SessionKey("d-a"))
				c.goes(5 * time.Second)
				if n, _ := c.koto.counts("s-a"); n != 1 {
					t.Errorf("the wait was read %d times, want once", n)
				}
			})
		})
	}
}

// A session that stops right after it waited on a person, with no look seeing it
// work between, goes on showing what it waited on until the stop shows.
func TestAStopRightAfterAWait(t *testing.T) {
	for _, line := range []bool{true, false} {
		t.Run(fmt.Sprintf("with a turn-end line %v", line), func(t *testing.T) {
			eachPhase(t, func(t *testing.T, c *heldStops) {
				m := c.marks()
				notice := func(n *pagedata.Notice) {
					m.set(func() { m.facts.Sessions = map[string]Fact{"d-a": {Notice: n}} })
				}
				notice(&pagedata.Notice{Kind: pagedata.WaitQuestion})
				m.says(1, "s-a", questionRecord)
				c.goes(5 * time.Second)
				if e := c.a(); e.Mark != pagedata.MarkWaiting || e.Wait == nil || e.WaitAnswer == nil || e.Notice == nil {
					t.Fatalf("at the question the entry is %+v", e)
				}
				notice(nil) // It goes with the wait.
				waits, _ := c.koto.counts("s-a")
				c.takes[waitRead] = time.Second
				c.stop(0)
				if line {
					c.ended()
				} else {
					c.goes(time.Second)
					c.idle(c.marks().now()) // Another stop, while the first is held.
				}
				c.goes(8 * time.Second)
				if len(c.seen) != 1 {
					t.Fatalf("the entry changed %d times, want once, as the stop shows: %+v", len(c.seen), c.seen)
				}
				if e := c.seen[0].entry; e.Mark != pagedata.MarkYourTurn || e.Wait != nil || e.Notice != nil || e.WaitAnswer == nil {
					t.Errorf("the stop came with the mark %q, the wait %+v and koto's answer %+v", e.Mark, e.Wait, e.WaitAnswer)
				}
				if n, _ := c.koto.counts("s-a"); n == waits {
					t.Error("koto wasn't asked about the stop")
				}
				if line {
					return // It would settle the next stop at once.
				}
				c.marks().says(1, "s-a", busyRecord)
				c.goes(2 * time.Second)
				c.stop(0)
				c.goes(2 * time.Second)
				if e := c.a(); e.Mark != pagedata.MarkWorking {
					t.Errorf("a stop after work is held as %q", e.Mark)
				}
			})
		})
	}
}

// Background work that ends while its session is idle opens a stop.
func TestBackgroundWorkThatEndsIsAStop(t *testing.T) {
	c := newHeldStops(t)
	m := c.marks()
	job := filepath.Join(m.HarnessHome, "jobs", "short-a", "state.json")
	file(t, job, `{"sessionId":"s-a","name":"a","inFlight":{"tasks":1,"kinds":["local_agent"]}}`, m.now())
	c.goes(5 * time.Second)
	c.stop(0)
	c.ended()
	c.goes(20*time.Second + Tick)
	if n, _ := c.koto.counts("s-a"); len(c.seen) != 0 || n != 0 {
		t.Fatalf("with work running, koto ran %d times and the entry changed: %+v", n, c.seen)
	}
	c.base = m.now()
	file(t, job, `{"sessionId":"s-a","name":"a"}`, m.now())
	c.goes(5 * time.Second)
	c.wantWhole(0, 2*time.Second)
}

// A session found idle at the first look has stopped before. One idle for less
// than 3 seconds, with no turn-end line, may yet work on.
func TestIdleAtTheFirstLook(t *testing.T) {
	t.Run("for long", func(t *testing.T) {
		c := newHeldStops(t)
		c.takes[waitRead] = 2500 * time.Millisecond
		c.stop(10 * time.Second)
		c.goes(time.Second + Tick) // niwa lists it, and then a look finds it.
		if e := c.a(); e.Mark != pagedata.MarkYourTurn {
			t.Errorf("at the first look it's marked %q", e.Mark)
		}
		c.goes(5 * time.Second)
		if c.a().WaitAnswer == nil {
			t.Error("its wait was never told")
		}
	})
	t.Run("for a second", func(t *testing.T) {
		c := newHeldStops(t)
		c.stop(time.Second)
		c.goes(time.Second + Tick) // niwa lists it, and then a look finds it.
		if e := c.a(); e.Mark != pagedata.MarkWorking {
			t.Errorf("at the first look it's marked %q", e.Mark)
		}
		c.seen = nil
		c.goes(6 * time.Second)
		c.wantWhole(2*time.Second, 2*time.Second+Tick)
	})
}

// A session that works again before its stop was shown never shows it. The stop
// after it counts from its own time, also when no look saw the work between.
func TestAStopThatEndsUnseen(t *testing.T) {
	eachPhase(t, func(t *testing.T, c *heldStops) {
		m := c.marks()
		c.takes[waitRead] = 1250 * time.Millisecond
		c.stop(0)
		c.goes(500 * time.Millisecond)
		c.ended() // It's settled now, and only koto is waited for.
		c.goes(500 * time.Millisecond)
		m.says(1, "s-a", busyRecord)
		c.goes(6 * time.Second)
		if len(c.seen) != 0 {
			t.Fatalf("the stop showed: %+v", c.seen)
		}
		c.takes[waitRead] = 0
		m.writes("s-a", asked("s-a", "p1", "Build it.")+says("s-a", "m1", turnOfA))
		c.stop(0)
		c.goes(2 * time.Second)
		again := m.now()
		c.idle(again)
		c.goes(8 * time.Second)
		if len(c.seen) != 1 || c.seen[0].at < 5*time.Second || c.seen[0].at > 5*time.Second+Tick {
			t.Errorf("the second stop came as %+v, want one commit 3 seconds after it", c.seen)
		}
	})
}

// A stop that takes another's place while that one was held is held for as long as
// any, and leaves koto as much time.
func TestAStopAfterAHeldOne(t *testing.T) {
	eachPhase(t, func(t *testing.T, c *heldStops) {
		c.takes[waitRead] = time.Second
		c.stop(0)
		c.goes(2 * time.Second)
		c.stop(0) // No look saw it work between.
		c.ended()
		c.goes(5 * time.Second)
		if len(c.seen) != 1 || c.seen[0].at > 2*time.Second || c.a().WaitAnswer == nil {
			t.Errorf("the second stop came as %+v, want one commit within 2 seconds; the entry is %s", c.seen, entryText(c.a()))
		}
	})
}

// What a person is asked while a stop is held takes its place at once, and once the
// session works koto isn't asked about the stop any more.
func TestAHeldStopThatGoesOn(t *testing.T) {
	c := newHeldStops(t)
	c.goes(5 * time.Second)
	c.takes[waitRead] = time.Second
	c.stop(0)
	c.goes(500 * time.Millisecond)
	c.marks().says(1, "s-a", questionRecord)
	c.goes(Tick)
	if e := c.a(); e.Mark != pagedata.MarkWaiting || e.Wait == nil {
		t.Errorf("at the question it's marked %q", e.Mark)
	}
	c.marks().says(1, "s-a", busyRecord)
	c.goes(5 * time.Second)
	c.stop(0)
	c.goes(500 * time.Millisecond)
	c.marks().says(1, "s-a", busyRecord)
	c.goes(5 * time.Second)
	n, _ := c.koto.counts("s-a")
	c.marks().says(1, "s-a", busyRecord+`,"more":1`)
	c.goes(5 * time.Second)
	if again, _ := c.koto.counts("s-a"); again != n {
		t.Errorf("koto was asked %d times what the working session waits for", again-n)
	}
}

// A stop that no window shows asks koto nothing. When the last window goes during
// a hold, the mark waits for nothing but the stop to be settled.
func TestAStopNoWindowShows(t *testing.T) {
	t.Run("from the start", func(t *testing.T) {
		c := newHeldStops(t)
		c.shows("/other")
		c.goes(5 * time.Second)
		c.stop(0)
		c.ended()
		c.goes(5 * time.Second)
		if len(c.seen) != 1 || c.seen[0].at > time.Second || c.a().Mark != pagedata.MarkYourTurn {
			t.Errorf("the stop came as %+v", c.seen)
		}
		if n, _ := c.koto.counts("s-a"); n != 0 {
			t.Errorf("koto ran %d times", n)
		}
	})
	t.Run("the last one goes", func(t *testing.T) {
		c := newHeldStops(t)
		c.goes(5 * time.Second)
		c.takes[waitRead] = 2500 * time.Millisecond
		c.stop(0)
		c.goes(500 * time.Millisecond)
		c.ended()
		c.goes(Tick)
		if len(c.seen) != 0 {
			t.Fatalf("the stop showed before koto answered: %+v", c.seen)
		}
		before := c.commits()
		c.shows()
		if e := c.a(); e.Mark != pagedata.MarkYourTurn || c.commits() != before+1 {
			t.Errorf("as the window went the mark is %q, after %d commits", e.Mark, c.commits()-before)
		}
		c.goes(5 * time.Second)
	})
	t.Run("the last one goes before it's settled", func(t *testing.T) {
		c := newHeldStops(t)
		c.goes(5 * time.Second)
		c.takes[waitRead] = 10 * time.Second
		c.stop(0)
		c.goes(500 * time.Millisecond)
		c.shows()
		c.ended()
		c.goes(7 * time.Second)
		if len(c.seen) != 1 || c.seen[0].commits != 1 || c.a().Mark != pagedata.MarkYourTurn {
			t.Fatalf("the stop came as %+v, want one commit", c.seen)
		}
		// The next slow look sees the turn-end line. The mark doesn't wait for koto
		// as long as it would with a window.
		if at := c.seen[0].at; at > answerWait-2*Tick {
			t.Errorf("it came after %v, want it at the slow look a second after the stop", at)
		}
		for _, r := range c.runs {
			r.release()
		}
	})
}

// Two entries can name one session, and only one of them can show what it's asked:
// a request stands with the entry it was made for. The other's stop stays shown.
func TestASessionListedTwice(t *testing.T) {
	c := newHeldStops(t)
	m := c.marks()
	m.niwa.result.Sessions[1].SessionID = "s-a"
	asks, mark := false, m.Status.Mark
	m.Status.Mark = func(ts []tasks.Task, recs marks.Records, now time.Time) []marks.Marked {
		out := mark(ts, recs, now)
		m.set(func() {
			for i, t := range ts {
				if asks && t.Entry.ID == "d-b" {
					out[i] = marks.Marked{Mark: marks.Mark{Mark: pagedata.MarkWaiting, Wait: &pagedata.Wait{Kind: pagedata.WaitPermission}}}
				}
			}
		})
		return out
	}
	c.goes(5 * time.Second)
	c.stop(0)
	c.ended()
	c.goes(5 * time.Second)
	m.wantMark("once it stopped", "d-a", pagedata.MarkYourTurn)
	waits, _ := c.koto.counts("s-a")
	c.seen = nil
	m.set(func() { asks = true })
	c.goes(6 * time.Second)
	m.wantMark("with a request", "d-b", pagedata.MarkWaiting)
	m.set(func() { asks = false })
	c.goes(6 * time.Second)
	if len(c.seen) != 0 {
		t.Errorf("the entry with no request changed: %+v", c.seen)
	}
	if n, _ := c.koto.counts("s-a"); n > waits+2 {
		t.Errorf("the wait was read %d times more, want one for each move at most", n-waits)
	}
}

// Once niwa lists another harness session for an entry, a stop held for the one
// before says nothing of it, and its entry doesn't go on saying Working.
func TestAHeldStopOfAnotherSession(t *testing.T) {
	c := newHeldStops(t)
	c.goes(5 * time.Second)
	c.stop(0)
	c.goes(time.Second)
	l := c.marks().Loop
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.held("d-a") == nil || c.a().Mark != pagedata.MarkWorking {
		t.Fatalf("the stop isn't held: the entry is marked %q", c.a().Mark)
	}
	// As a listing taken in just before the next look leaves it.
	result := l.known.result
	result.Sessions = append([]tasks.Session(nil), result.Sessions...)
	for i := range result.Sessions {
		if result.Sessions[i].SessionID == "s-a" {
			result.Sessions[i].SessionID = "s-new"
		}
	}
	l.known.set(l.known.within, result)
	if got := l.known.byID["d-a"].Session.SessionID; got != "s-new" {
		t.Fatalf("d-a's harness session is %q", got)
	}
	if l.held("d-a") != nil {
		t.Error("the stop is held for the new session")
	}
	l.publish()
	if e := c.a(); e.ID != "d-a" || e.Mark != pagedata.MarkUnknown {
		t.Errorf("before a look at the new session, the entry %q is marked %q", e.ID, e.Mark)
	}
}

// The needs of a stop's tree are read as its mark shows, ahead of the cycle, so
// that one the turn raised comes in the next commit.
func TestANeedShowsAfterItsStop(t *testing.T) {
	c := newNeeding(t, "/ws:a")
	c.shows("/ws")
	c.says(1, "s-a", busyRecord)
	c.goes(20 * time.Second)
	asked := func() (n int) {
		c.koto.set(func() { n = c.asked })
		return n
	}
	for n := asked(); asked() == n; {
		c.goes(Tick)
	}
	// The cycle's next read is most of 5 seconds away.
	c.says(1, "s-a", idleRecord)
	c.tell("s-a", asks(need("report-check", 1, "which one", 0)))
	c.goes(3 * time.Second)
	c.wantMark("before the stop is settled", "d-a", pagedata.MarkWorking)
	c.wantNeeds("before the stop is settled", "d-a", "ok:")
	for range 6 {
		before, mark := c.commits(), c.entry("d-a").Mark
		c.goes(Tick)
		if mark == pagedata.MarkYourTurn && c.commits() != before {
			if n := c.commits() - before; n > 2 { // The raiser's wait has one of its own.
				t.Errorf("after the stop came %d commits", n)
			}
			c.shownIn("d-a", "which one", Tick)
			return
		}
	}
	t.Errorf("the need didn't come with the stop, which is marked %q", c.entry("d-a").Mark)
}

// A look for stops that's still out each time a slow look is due keeps nothing
// from being seen: the slow look is made as that one comes back.
func TestASlowLookForStopsHoldsUpNoOther(t *testing.T) {
	c := newHeldStops(t)
	m := c.marks()
	m.says(2, "s-b", idleRecord)
	c.goes(8 * time.Second)
	record := filepath.Join(m.HarnessHome, "sessions", "1.json")
	next := func() int {
		m.Loop.mu.Lock()
		defer m.Loop.mu.Unlock()
		return m.ticks % lookEvery
	}
	out := func() bool {
		m.Loop.mu.Lock()
		defer m.Loop.mu.Unlock()
		return m.places[harness].busy
	}
	for next() != lookEvery-1 {
		c.goes(Tick)
	}
	m.says(2, "s-b", questionRecord) // Only a slow look finds it, since b doesn't work.
	for range 3 {
		gate := make(chan struct{})
		m.Loop.mu.Lock()
		look := m.look
		m.look = func(path string) (fs.FileInfo, error) {
			if path == record {
				<-gate
			}
			return look(path)
		}
		m.Loop.mu.Unlock()
		m.tick()
		if !out() {
			t.Fatal("no look for stops is out")
		}
		m.jump(Tick)
		m.tick() // The slow look is due here.
		if !out() {
			t.Fatal("the look for stops came back early")
		}
		close(gate)
		m.until("the looks to end", c.quiet)
		m.Loop.mu.Lock()
		m.look = look
		m.Loop.mu.Unlock()
		m.jump(Tick)
		c.goes((lookEvery - 2) * Tick)
	}
	v, _ := m.store.Get(store.SessionKey("d-b"))
	if e, _ := v.(store.Session); e.Mark != pagedata.MarkWaiting {
		t.Errorf("after 3 slow looks were due, b is marked %q", e.Mark)
	}
}

// A new stop's wait goes before one that has waited longest.
func TestAStopIsReadBeforeAllElse(t *testing.T) {
	c := newHeldStops(t, "/ws:a", "/ws:b", "/ws:c")
	c.goes(3 * time.Second)
	c.marks().says(2, "s-b", questionRecord)
	c.goes(3 * time.Second)
	l := c.marks().Loop
	l.mu.Lock()
	for range cap(l.koto.WaitSlots) {
		l.koto.WaitSlots <- struct{}{}
	}
	b := &l.koto.stops["d-b"].wait
	b.due, b.first, b.since = true, true, l.now().Add(-turnAfter-time.Minute)
	l.mu.Unlock()
	c.stop(0)
	c.goes(Tick)
	<-l.koto.WaitSlots
	l.mu.Lock()
	l.startReads(l.now())
	first := l.koto.stops["d-a"].wait.run != nil && b.run == nil
	l.mu.Unlock()
	if !first {
		t.Error("the stop's wait didn't get the free slot")
	}
	for range cap(l.koto.WaitSlots) - 1 {
		<-l.koto.WaitSlots
	}
	c.goes(time.Second)
}
