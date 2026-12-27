package watch

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// fakeKoto answers wait and mode reads for a test. A read takes koto's answer
// as it begins, waits at its kind's gate when there's one, whatever its context
// says, and then gives it.
type fakeKoto struct {
	mu sync.Mutex

	// wait and mode are what koto answers about a session, by its id, told
	// which read of that session this is, from 1. Without one there's no wait,
	// and no mode on record. A wait that's read by koto's name for the session
	// is there by that name.
	wait, mode map[string]func(n int) string

	broken, tooOld bool
	nameless       bool // too old to read a wait by name
	waits, modes   map[string]int

	// gates hold up each kind of read once koto has begun it, and door a read
	// koto has yet to begin. held is how many reads wait at one of them.
	gates [kinds]*gate
	door  *gate
	held  int
}

// gate holds up reads until it's open. fakeKoto's lock guards its fields.
type gate struct {
	open    chan struct{}
	opened  bool
	waiting int
}

// pass waits at g, when there is one, until it's open.
func (k *fakeKoto) pass(g *gate) {
	if g == nil {
		return
	}
	k.set(func() {
		if !g.opened {
			g.waiting++
			k.held++
		}
	})
	<-g.open
}

// let opens g. The reads there count as held up no longer from here on, and not
// only once each has run again, or a test could take them for still held.
func (k *fakeKoto) let(g *gate) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !g.opened {
		g.opened = true
		k.held -= g.waiting
		close(g.open)
	}
}

func (k *fakeKoto) read(kind int, id string, counts map[string]int, answers map[string]func(int) string, none string) (kotorun.Result, error) {
	k.mu.Lock()
	door := k.door
	k.mu.Unlock()
	k.pass(door)
	k.mu.Lock()
	counts[id]++
	text := none
	if answer := answers[id]; answer != nil {
		text = answer(counts[id])
	}
	res := kotorun.Result{Stdout: []byte(text)}
	if k.broken {
		res = kotorun.Result{ExitCode: 1}
	}
	if k.tooOld {
		res = kotorun.Result{ExitCode: 2}
	}
	gate := k.gates[kind]
	k.mu.Unlock()
	k.pass(gate)
	return res, nil
}

func (k *fakeKoto) WaitByHarness(_ context.Context, h kotorun.HarnessID) (kotorun.Result, error) {
	return k.read(waitRead, h.Arg(), k.waits, k.wait, noWait)
}

func (k *fakeKoto) WaitByName(_ context.Context, n kotorun.SessionName) (kotorun.Result, error) {
	res, err := k.read(waitRead, n.Arg(), k.waits, k.wait, noWait)
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.nameless {
		res = kotorun.Result{ExitCode: 2}
	}
	return res, err
}

func (k *fakeKoto) Mode(_ context.Context, h kotorun.HarnessID) (kotorun.Result, error) {
	return k.read(modeRead, h.Arg(), k.modes, k.mode, noRecord)
}

func (k *fakeKoto) set(change func()) {
	k.mu.Lock()
	defer k.mu.Unlock()
	change()
}

// hold has every later read of a kind wait until the returned function is
// called, or another hold takes over for the ones after that.
func (k *fakeKoto) hold(kind int) (release func()) {
	g := &gate{open: make(chan struct{})}
	k.set(func() { k.gates[kind] = g })
	return func() {
		k.set(func() {
			if k.gates[kind] == g {
				k.gates[kind] = nil
			}
		})
		k.let(g)
	}
}

func (k *fakeKoto) counts(id string) (waits, modes int) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.waits[id], k.modes[id]
}

const (
	noWait   = `{"v":1,"session":null,"armed":false,"reason":"none-declared","wait":null,"needs":[]}`
	noRecord = `{"v":1,"interactive":true,"because":"no-record","record":null,"leases":[],"activity":null}`
	onRecord = `{"v":1,"interactive":false,"because":"record","record":{"mode":"auto"},"leases":[],"activity":null}`
)

// waiting are koto's answers about a session that waits for items: the n-th
// says that the wait was recorded at n.
func waiting(koto string, items ...string) func(int) string {
	return func(n int) string {
		return fmt.Sprintf(`{"v":1,"session":%q,"armed":true,"reason":"koto","wait":{"recorded_at":"%d","activity_hook":"seen","items":[%s],"ended_at":null},"needs":[]}`,
			koto, n, strings.Join(items, ","))
	}
}

// stopping is a marking whose Loop also asks koto. No session has a record yet.
type stopping struct {
	*marking
	koto *fakeKoto
	dir  string // koto's folder of sessions
}

func newStopping(t *testing.T, sessions ...string) *stopping {
	t.Helper()
	return asksKoto(t, newMarking(t, sessions...))
}

// asksKoto has the Loop of m also ask koto.
func asksKoto(t *testing.T, m *marking) *stopping {
	t.Helper()
	c := &stopping{marking: m, koto: &fakeKoto{
		wait: map[string]func(int) string{}, mode: map[string]func(int) string{}, waits: map[string]int{}, modes: map[string]int{},
	}}
	c.GlanceWait = patience // A slow machine isn't a folder that hangs.
	home := t.TempDir()
	c.dir = filepath.Join(home, ".koto", "sessions")
	folder(t, c.dir)
	c.kotoHeld = func() (n int) {
		c.koto.set(func() { n = c.koto.held })
		return n
	}
	c.SetKoto(Koto{Home: home, Waits: c.koto, Modes: c.koto, WaitSlots: make(chan struct{}, 4), ModeSlots: make(chan struct{}, 2)})
	return c
}

// shows has one window show each of these: a workspace, or the open session of
// that id.
func (c *stopping) shows(these ...string) {
	var in store.Interest
	for _, s := range these {
		if strings.HasPrefix(s, "/") {
			in.Windows = append(in.Windows, store.Window{Workspace: s})
		} else {
			in.Windows = append(in.Windows, store.Window{Open: s})
		}
	}
	c.SetFeed("f", in)
}

func (c *stopping) file(path string, text string) {
	c.t.Helper()
	file(c.t, filepath.Join(c.dir, path), text, c.now())
}

// entries are the sessions' entries in the store.
func (c *stopping) entries() map[string]store.Session {
	out := map[string]store.Session{}
	for _, id := range c.listEntry().Sessions {
		out[id] = c.entry(id)
	}
	return out
}

// wantWait checks which of koto's answers, as waiting numbers them, d-a's entry
// holds: "" for none, or else a status.
func (c *stopping) wantWait(when, want string) {
	c.t.Helper()
	got := ""
	if a := c.entry("d-a").WaitAnswer; a != nil {
		got = a.Status
		if a.Wait != nil {
			got = a.Wait.RecordedAt
		}
	}
	if got != want {
		c.t.Errorf("%s, the entry has the wait answer %q, want %q", when, got, want)
	}
}

func (c *stopping) wantMode(when, want string) {
	c.t.Helper()
	got := ""
	if a := c.entry("d-a").ModeAnswer; a != nil {
		got = a.Status
	}
	if got != want {
		c.t.Errorf("%s, the entry has the mode answer %q, want %q", when, got, want)
	}
}

func (c *stopping) wantReads(when string, waits, modes int) {
	c.t.Helper()
	if w, m := c.koto.counts("s-a"); w != waits || m != modes {
		c.t.Errorf("%s, a's wait was read %d times and its mode %d, want %d and %d", when, w, m, waits, modes)
	}
}

const (
	pointerOfA = "anchor-s-a/ctx/koto/wait/pointer"
	modeOfA    = "anchor-s-a/ctx/koto/anchor/mode"
	logOfA     = "report-check/koto-report-check.state.jsonl"
)

// Ten minutes in which nothing changes run no koto, once each stop was read.
func TestKotoIdle(t *testing.T) {
	c := newStopping(t, "/ws:a", "/ws:b", "/other:c")
	c.koto.wait["s-b"] = waiting("report-check", `{"kind":"session","sessions":["anchor-s-a"],"met":false}`)
	for i, s := range []string{"s-a", "s-b", "s-c"} {
		c.says(i+1, s, idleRecord)
	}
	c.file(pointerOfA, "w")
	c.file(modeOfA, "{}")
	c.file(logOfA, "{}")
	c.jump(time.Minute)
	c.shows("/ws", "/other", "d-a")
	c.step(20*time.Second, false)
	c.wantReads("at first", 1, 1)
	total := func() (n int) {
		c.koto.set(func() {
			for _, reads := range []map[string]int{c.koto.waits, c.koto.modes} {
				for _, r := range reads {
					n += r
				}
			}
		})
		return n
	}
	first := total()
	c.step(10*time.Minute, false)
	if n := total() - first; first != 5 || n != 0 {
		t.Errorf("the three stops took %d reads, want 5, and ten idle minutes %d more, want 0", first, n)
	}
}

// Each sign that a stopped session's wait may have changed has it read once,
// and the answer changes that session's entry alone.
func TestWaitSigns(t *testing.T) {
	const onB = `{"kind":"session","sessions":["anchor-s-b"],"met":false}`
	// b stays in a workspace no window shows, so that only a is read.
	const a, b = "/ws:a", "/other:b"
	settled := func(c *stopping) {
		c.shows("/ws")
		c.step(5*time.Second, false)
	}
	list := func(c *stopping, sessions ...string) {
		res := listed(sessions...)
		for i := range res.Sessions {
			res.Sessions[i].Exists, res.Sessions[i].ShortID = "yes", "short-"+res.Sessions[i].SessionName
		}
		c.niwa.set(func() { c.niwa.result = res })
	}
	jobState := func(c *stopping, state string) {
		file(c.t, filepath.Join(c.HarnessHome, "jobs", "short-a", "state.json"), `{"state":"`+state+`"}`, c.now())
	}
	for _, row := range []struct {
		name  string
		items string
		start func(c *stopping)
		sign  func(c *stopping)
		want  int
	}{
		{"the status record changes", "", settled, func(c *stopping) { c.says(1, "s-a", questionRecord+`,"updatedAt":2`) }, 1},
		{"a job state comes", "", settled, func(c *stopping) { jobState(c, "done") }, 1},
		{"the job state changes", "", func(c *stopping) {
			jobState(c, "working")
			settled(c)
		}, func(c *stopping) { jobState(c, "done") }, 1},
		{"a cold start", "", func(c *stopping) { c.shows("/ws") }, func(*stopping) {}, 1},
		{"a window comes to show the workspace", "", func(c *stopping) { c.step(5*time.Second, false) }, func(c *stopping) { c.shows("/ws") }, 1},
		{"a listing names a session already stopped", "", func(c *stopping) {
			list(c, b)
			settled(c)
		}, func(c *stopping) {
			list(c, a, b)
			c.List(context.Background())
		}, 1},
		{"a session it names stops", onB, settled, func(c *stopping) { c.says(2, "s-b", questionRecord) }, 1},
		{"a session it names starts", onB, func(c *stopping) {
			c.says(2, "s-b", questionRecord)
			settled(c)
		}, func(c *stopping) { c.says(2, "s-b", busyRecord) }, 1},
		{"a session it names ends", onB, settled, func(c *stopping) {
			list(c, a)
			c.List(context.Background())
		}, 1},
		{"a session it doesn't name stops", "", settled, func(c *stopping) { c.says(2, "s-b", questionRecord) }, 0},
		{"a time in it comes", "at", settled, func(*stopping) {}, 1},
		{"the wait pointer moves", "", settled, func(c *stopping) { c.file(pointerOfA, "another") }, 1},
		{"the log of the koto session named last moves", "", settled, func(c *stopping) { c.file(logOfA, "another") }, 1},
		{"a person opens it, over a minute later", "", func(c *stopping) {
			settled(c)
			c.step(61*time.Second, false)
		}, func(c *stopping) { c.shows("/ws", "d-a") }, 1},
		{"a person opens it, within a minute", "", func(c *stopping) {
			settled(c)
			c.step(50*time.Second, false)
		}, func(c *stopping) { c.shows("/ws", "d-a") }, 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := newStopping(t, a, b)
			list(c, a, b)
			c.koto.wait["s-a"] = waiting("report-check")
			c.file(pointerOfA, "one")
			c.file(logOfA, "one")
			c.says(1, "s-a", questionRecord)
			c.says(2, "s-b", busyRecord)
			c.jump(time.Minute)
			items := []string{}
			switch row.items {
			case "":
			case "at":
				items = append(items, `{"kind":"time","at":"`+c.now().Add(10*time.Second).Format(time.RFC3339)+`","met":false}`)
			default:
				items = append(items, row.items)
			}
			c.koto.wait["s-a"] = waiting("report-check", items...)
			row.start(c)
			before, _ := c.koto.counts("s-a")
			was := c.entries()
			row.sign(c)
			c.step(10*time.Second, false)
			after, _ := c.koto.counts("s-a")
			if after-before != row.want {
				t.Errorf("a's wait was read %d times, want %d", after-before, row.want)
			}
			for id, entry := range c.entries() {
				old, there := was[id]
				if id == "d-a" && row.want > 0 {
					c.wantWait("after the sign", fmt.Sprint(after))
					continue
				}
				if entry.Mark != old.Mark {
					// b's own record changed, and with it what tells of that.
					old.Mark, old.Wait, old.Question = entry.Mark, entry.Wait, entry.Question
				}
				if there && !reflect.DeepEqual(entry, old) {
					t.Errorf("%s's entry became %+v, want %+v", id, entry, old)
				}
			}
			if others, _ := c.koto.counts("s-b"); others != 0 {
				t.Errorf("b's wait was read %d times", others)
			}
		})
	}
}

// A read is run again when a sign comes while it runs, and its own answer never
// counts, whether it comes back before the newer one or after it.
func TestSignDuringARead(t *testing.T) {
	for kind, name := range []string{"wait", "mode"} {
		for _, order := range []string{"the older first", "the newer first"} {
			t.Run(name+", "+order, func(t *testing.T) {
				c := newStopping(t, "/ws:a")
				path := pointerOfA
				if kind == waitRead {
					c.koto.wait["s-a"] = waiting("report-check")
				} else {
					path = modeOfA
					c.koto.mode["s-a"] = func(n int) string { return []string{onRecord, noRecord}[min(n, 2)-1] }
				}
				c.file(path, "one")
				c.says(1, "s-a", idleRecord)
				c.jump(time.Minute)
				c.step(5*time.Second, false)
				older := c.koto.hold(kind)
				c.shows("/ws")
				reads := func() int {
					w, m := c.koto.counts("s-a")
					return [kinds]int{w, m}[kind]
				}
				c.stepWith("koto", 3*time.Second)
				if n := reads(); n != 1 {
					t.Fatalf("%d reads began at first, want 1", n)
				}
				newer := c.koto.hold(kind)
				c.file(path, "two")
				c.stepWith("koto", 2*time.Second)
				if n := reads(); n != 2 {
					t.Fatalf("%d reads began by the sign, want 2", n)
				}
				check := func(when string, back bool) {
					t.Helper()
					if kind == waitRead {
						c.wantWait(when, map[bool]string{true: "2"}[back])
					} else {
						c.wantMode(when, map[bool]string{true: pagedata.ModeInteractive}[back])
					}
				}
				ends := func(release func(), left int) {
					release()
					c.until("a read to end", func() bool {
						c.Loop.mu.Lock()
						defer c.Loop.mu.Unlock()
						return c.Loop.koto.out == left
					})
				}
				if order == "the older first" {
					ends(older, 1)
					check("with the older read's answer in", false)
					ends(newer, 0)
				} else {
					ends(newer, 1)
					check("with the newer read's answer in", true)
					ends(older, 0)
				}
				check("with both in", true)
				c.step(5*time.Second, false)
				check("later", true)
				if n := reads(); n != 2 {
					t.Errorf("%d reads ran in all, want 2", n)
				}
			})
		}
	}
}

// No sign is lost around a read's beginning, whichever of the two is held up
// there: the read, before koto has begun it, or the look that finds the sign.
func TestSignAsAReadBegins(t *testing.T) {
	for _, held := range []string{"the first read", "the second read", "a look from before the sign", "a look from after it"} {
		t.Run(held, func(t *testing.T) {
			c := newStopping(t, "/ws:a")
			c.koto.wait["s-a"] = waiting("report-check")
			c.file(pointerOfA, "one")
			c.says(1, "s-a", questionRecord)
			c.jump(time.Minute)
			c.step(5*time.Second, false)
			look, door := make(chan struct{}), &gate{open: make(chan struct{})}
			pass := sync.OnceFunc(func() { close(look); c.koto.let(door) })
			defer pass()
			release := c.koto.hold(waitRead)
			defer release()
			started := func(want int) {
				t.Helper()
				c.Loop.mu.Lock()
				defer c.Loop.mu.Unlock()
				if c.Loop.koto.out != want {
					t.Fatalf("the Loop has %d reads out, want %d", c.Loop.koto.out, want)
				}
			}
			holdNext := func() { c.koto.set(func() { c.koto.door = door }) }
			hung := "koto"
			switch held {
			case "the first read":
				holdNext()
			case "a look from before the sign", "a look from after it":
				hung = "koto's folder"
				c.look = func(path string) (fs.FileInfo, error) {
					if path != filepath.Join(c.dir, pointerOfA) {
						return fsread.Lstat(path)
					}
					if held == "a look from after it" {
						<-look
						return fsread.Lstat(path)
					}
					info, err := fsread.Lstat(path)
					<-look
					return info, err
				}
			}
			c.shows("/ws")
			c.stepWith(hung, 2*time.Second)
			started(1)
			if held == "the second read" {
				holdNext()
			}
			c.file(pointerOfA, "two")
			c.stepWith(hung, 2*time.Second)
			if held == "the second read" {
				// The sign was found, and koto has yet to begin the read.
				started(2)
				c.wantReads("with the second read held up", 1, 0)
			}
			pass()
			c.stepWith("koto", 3*time.Second)
			started(2)
			c.wantReads("once nothing but koto is held up", 2, 0)
			release()
			c.settle()
			c.step(5*time.Second, false)
			c.wantReads("in all", 2, 0)
			if e := c.entry("d-a").WaitAnswer; e == nil || e.Status != pagedata.WaitOK {
				t.Errorf("the entry has the wait answer %+v", e)
			}
		})
	}
}

// A log that keeps moving doesn't keep an answer from coming: after two reads let
// go of, the third stands. A fourth always follows it, so once the log stops the
// entry ends on what koto says then.
func TestALogThatKeepsMoving(t *testing.T) {
	c := newStopping(t, "/ws:a")
	c.koto.wait["s-a"] = waiting("report-check")
	c.file(logOfA, "at first")
	c.says(1, "s-a", questionRecord)
	c.jump(time.Minute)
	c.shows("/ws")
	c.step(5*time.Second, false)
	c.wantReads("before the log moves", 1, 0) // It names the log to look at.
	c.wantWait("before the log moves", "1")

	release := c.koto.hold(waitRead)
	for i := range 6 {
		c.file(logOfA, fmt.Sprint(i))
		c.stepWith("koto", time.Second)
	}
	c.stepWith("koto", time.Second)
	c.wantReads("with the log moving each second", 1+3, 0)
	c.wantWait("with the log moving each second", "1")

	// The log has stopped, and the three come back.
	release()
	c.settle()
	c.wantWait("as the third comes back", "4")
	c.step(10*time.Second, false)
	c.wantReads("with the log still", 1+4, 0)
	c.wantWait("with the log still", "5")

	// Now that an answer was kept, two are let go of again before one stands.
	release = c.koto.hold(waitRead)
	for i := range 6 {
		c.file(logOfA, fmt.Sprint("again", i))
		c.stepWith("koto", time.Second)
	}
	c.stepWith("koto", time.Second)
	c.wantReads("with the log moving again", 1+4+3, 0)
	release()
	c.step(10*time.Second, false)
	c.wantReads("with the log still again", 1+4+4, 0)
	c.wantWait("with the log still again", "9")
}

// A person last in a session 15 minutes ago is there no longer at that moment,
// with no program run for it, and using the session again moves the moment.
func TestModeTurns(t *testing.T) {
	t.Run("by koto's record of it", func(t *testing.T) {
		c := newStopping(t, "/ws:a")
		used := c.now().Add(-13*time.Minute - 30*time.Second)
		c.koto.mode["s-a"] = func(int) string {
			return fmt.Sprintf(`{"v":1,"interactive":true,"because":"activity","record":{"mode":"auto"},"leases":[],"activity":{"at":%q}}`, used.Format(time.RFC3339Nano))
		}
		c.says(1, "s-a", idleRecord)
		c.file(modeOfA, "one")
		c.shows("/ws")
		turnsAt(c, used.Add(15*time.Minute), 1)

		// Before the next moment comes, the person is back.
		c.koto.set(func() { used = c.now() })
		c.file(modeOfA, "two")
		c.step(10*time.Second, false)
		c.wantMode("used again", pagedata.ModeInteractive)
		again := used.Add(5 * time.Minute)
		c.step(5*time.Minute, false)
		c.koto.set(func() { used = again })
		c.file(modeOfA, "three")
		turnsAt(c, again.Add(15*time.Minute), 3)
	})
	t.Run("by niwa's", func(t *testing.T) {
		c := newStopping(t, "/ws:a")
		used := c.now().Add(-13*time.Minute - 30*time.Second)
		active := func(at time.Time) {
			c.niwa.set(func() {
				c.niwa.result.Sessions = slices.Clone(c.niwa.result.Sessions)
				c.niwa.result.Sessions[0].NiwaMode = "auto"
				c.niwa.result.Sessions[0].Activity = tasks.Activity{Known: true, At: &at}
			})
		}
		active(used)
		c.says(1, "s-a", idleRecord)
		c.shows("/ws")
		c.step(10*time.Second, false)
		c.wantMode("at first", pagedata.ModeInteractive)
		moved := used.Add(2*time.Minute + 10*time.Second)
		active(moved)
		c.Sent() // Has the sessions listed again.
		c.step(70*time.Second, false)
		turnsAt(c, moved.Add(15*time.Minute), 1)
	})
}

// turnsAt steps to the moment at, and checks that a's mode turns then, with no
// koto and no niwa run at that tick, after so many mode reads in all.
func turnsAt(c *stopping, at time.Time, modes int) {
	c.t.Helper()
	for c.now().Before(at) {
		c.step(Tick, false)
	}
	c.wantMode("just before the moment", pagedata.ModeInteractive)
	lists, _ := c.niwa.counts("")
	c.wantReads("just before the moment", 1, modes)
	c.step(Tick, false)
	c.wantMode("at the moment", pagedata.ModeNotInteractive)
	c.wantReads("at the moment", 1, modes)
	if now, _ := c.niwa.counts(""); now != lists {
		c.t.Errorf("niwa ran %d times at the moment, want none", now-lists)
	}
}

// leasing is koto's side of a lease on a's mode: it writes the mode file and
// answers as koto does.
type leasing struct {
	c      *stopping
	others string // what else the file holds, a member of the answer
	until  time.Time
	hand   bool   // set once a person set the mode to auto by hand
	silent bool   // set when koto writes the lease and then gives no answer in time
	then   func() // what happens as koto has answered
}

func (k *leasing) answer() string {
	if k.hand {
		return fmt.Sprintf(`{"v":1,"interactive":false,"because":"hand","record":{"mode":"auto","origin":"hand"},"leases":[{"holder":%q,"kind":"program","expires_at":%q}],"activity":null}`,
			kotorun.HolderFor("/ws").Arg(), k.until.Format(time.RFC3339Nano))
	}
	who, because := "[]", "record"
	if !k.until.IsZero() {
		who = fmt.Sprintf(`[{"holder":%q,"kind":"program","expires_at":%q}]`, kotorun.HolderFor("/ws").Arg(), k.until.Format(time.RFC3339Nano))
		because = "lease"
	}
	return fmt.Sprintf(`{"v":1,"read_at":%q,"interactive":%v,"because":%q,"record":{"mode":"auto"%s},"leases":%s,"activity":null}`,
		k.c.now().Format(time.RFC3339Nano), !k.until.IsZero(), because, k.others, who)
}

func (k *leasing) write(until time.Time) (kotorun.Result, error) {
	k.c.koto.set(func() { k.until = until })
	k.c.file(modeOfA, k.answer())
	res := kotorun.Result{Stdout: []byte(k.answer())}
	if k.then != nil {
		k.then()
	}
	if k.silent {
		return kotorun.Result{}, context.DeadlineExceeded
	}
	return res, nil
}

func (k *leasing) Lease(context.Context, niwarun.SessionID, kotorun.Holder) (kotorun.Result, error) {
	return k.write(k.c.now().Add(2 * time.Minute))
}

func (k *leasing) Release(context.Context, niwarun.SessionID, kotorun.Holder) (kotorun.Result, error) {
	return k.write(time.Time{})
}

// bunki's renewal of its own lease has no mode read. Its first take has, and
// its release, and a renewal that finds the file changed in any other way.
func TestLeaseRenewals(t *testing.T) {
	c := newStopping(t, "/ws:a")
	koto := &leasing{c: c}
	c.koto.mode["s-a"] = func(int) string { return koto.answer() }
	id, err := niwarun.NewSessionID("s-a")
	if err != nil {
		t.Fatal(err)
	}
	k, holder, ctx := c.Leases(koto), kotorun.HolderFor("/ws"), context.Background()
	c.file(modeOfA, "{}")
	c.says(1, "s-a", idleRecord)
	c.jump(time.Minute)
	c.shows("/ws")
	c.step(10*time.Second, false)
	c.wantReads("with no lease", 1, 1)
	c.wantMode("with no lease", pagedata.ModeNotInteractive)

	lease := func(call func(context.Context, niwarun.SessionID, kotorun.Holder) (kotorun.Result, error)) {
		t.Helper()
		res, err := call(ctx, id, holder)
		if err != nil || !strings.Contains(string(res.Stdout), `"v":1`) {
			t.Fatalf("koto's answer came as %q, %v", res.Stdout, err)
		}
		c.step(40*time.Second, false)
	}
	lease(k.Lease)
	c.wantReads("after the first take", 1, 2)
	for range 15 {
		lease(k.Lease)
		c.wantMode("after a renewal", pagedata.ModeInteractive)
	}
	c.wantReads("after ten minutes of renewals", 1, 2)

	c.koto.set(func() { koto.others = `,"origin":"launch"` })
	lease(k.Lease)
	c.wantReads("after a renewal that found another record", 1, 3)

	// Someone else writes the file, and the renewal comes before a look does.
	c.koto.set(func() { koto.others = `,"origin":"other"` })
	c.file(modeOfA, "written by another")
	lease(k.Lease)
	c.wantReads("after a renewal over a write no look had seen", 1, 4)

	lease(k.Lease)
	c.wantReads("after one more renewal", 1, 4)
	lease(k.Release)
	c.wantReads("after the release", 1, 5)
	c.wantMode("after the release", pagedata.ModeNotInteractive)
	lease(k.Lease)
	c.wantReads("after a new take", 1, 6)

	// Someone else writes the file between koto's answer and the look after it.
	koto.then = func() {
		c.koto.set(func() { koto.others = `,"origin":"a third"` })
		file(t, filepath.Join(c.dir, modeOfA), koto.answer(), c.now().Add(time.Millisecond))
	}
	lease(k.Lease)
	c.wantReads("after a write right behind a renewal", 1, 7)
}

// A renewal goes on without its look at the mode file when that hangs. The next
// look then finds the file moved, and the mode is read.
func TestLeaseRenewalWithTheLookHanging(t *testing.T) {
	c := newStopping(t, "/ws:a")
	koto := &leasing{c: c}
	c.koto.mode["s-a"] = func(int) string { return koto.answer() }
	id, err := niwarun.NewSessionID("s-a")
	if err != nil {
		t.Fatal(err)
	}
	k, holder := c.Leases(koto), kotorun.HolderFor("/ws")
	renew := func() {
		if _, err := k.Lease(context.Background(), id, holder); err != nil {
			t.Error(err)
		}
	}
	c.file(modeOfA, "{}")
	c.says(1, "s-a", idleRecord)
	c.jump(time.Minute)
	c.shows("/ws")
	c.step(10*time.Second, false)
	renew()
	c.step(40*time.Second, false)
	c.wantReads("after the first take", 1, 2)

	c.GlanceWait = time.Millisecond
	release := sync.OnceFunc(hangAt(c.clocked, c.dir))
	defer release()
	done := make(chan struct{})
	go func() { defer close(done); renew() }()
	select {
	case <-done:
	case <-time.After(patience):
		t.Fatal("the look that hangs held up the renewal")
	}
	release()
	c.step(5*time.Second, false)
	c.wantReads("after a renewal whose look hung", 1, 3)
	c.wantMode("after a renewal whose look hung", pagedata.ModeInteractive)
}

// koto starts a new anchor for a session now and then, and goes by the newest.
func TestNewAnchor(t *testing.T) {
	c := newStopping(t, "/ws:a")
	c.file(modeOfA, "one")
	c.says(1, "s-a", idleRecord)
	c.jump(time.Minute)
	c.shows("/ws")
	c.step(10*time.Second, false)
	c.wantReads("at first", 1, 1)
	for _, s := range []struct {
		what, path string
		want       int
	}{
		{"a second anchor", "anchor-s-a-s2/ctx/koto/anchor/mode", 2},
		{"a move of the first's mode", modeOfA, 2},
		{"a move of the second's", "anchor-s-a-s2/ctx/koto/anchor/mode", 3},
		{"a third anchor", "anchor-s-a-s3/ctx/koto/anchor/mode", 4},
		{"a move of the second's, with a third there", "anchor-s-a-s2/ctx/koto/anchor/mode", 4},
	} {
		c.file(s.path, s.what)
		c.step(5*time.Second, false)
		c.wantReads("after "+s.what, 1, s.want)
	}
}

// A koto too old for waits isn't asked again until another one is there.
func TestKotoTooOld(t *testing.T) {
	c := newStopping(t, "/ws:a")
	bin := t.TempDir()
	c.Loop.koto.Search = []string{bin}
	install := func(text string) {
		file(t, filepath.Join(bin, "koto"), text, c.now())
		if err := os.Chmod(filepath.Join(bin, "koto"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	install("old")
	c.koto.wait["s-a"] = waiting("report-check")
	c.koto.set(func() { c.koto.tooOld = true })
	c.says(1, "s-a", questionRecord)
	c.shows("/ws")
	c.step(5*time.Second, false)
	c.file(pointerOfA, "one")
	c.step(10*time.Minute, false)
	c.wantReads("with the old one", 1, 0)
	c.wantWait("with the old one", pagedata.WaitUpdateKoto)
	c.koto.set(func() { c.koto.tooOld = false })
	install("newer")
	c.step(5*time.Second, false)
	c.wantReads("with a newer one", 2, 0)
	c.wantWait("with a newer one", "2")
}

// What koto names a session is part of a path only when it has koto's form for
// a name.
func TestNamesOffForm(t *testing.T) {
	for _, name := range []string{"report-check", "../report-check", "a/b", "/etc", "..", ".hidden", "-x", "", "a b", "a\nb", "9a", strings.Repeat("a", 257)} {
		t.Run(name, func(t *testing.T) {
			c := newStopping(t, "/ws:a")
			var mu sync.Mutex
			looked := map[string]bool{}
			c.look = func(path string) (fs.FileInfo, error) {
				mu.Lock()
				looked[path] = true
				mu.Unlock()
				return fsread.Lstat(path)
			}
			c.koto.wait["s-a"] = waiting(name)
			c.says(1, "s-a", questionRecord)
			c.shows("/ws")
			c.step(5*time.Second, false)
			c.wantWait("whatever the name", "1")
			mu.Lock()
			defer mu.Unlock()
			for path := range looked {
				// The root is looked at because there's no /ws in it.
				if path == "/" || strings.HasPrefix(path, c.HarnessHome) || strings.HasPrefix(path, "/ws") || strings.HasPrefix(path, filepath.Join(c.dir, "anchor-s-a")) {
					delete(looked, path)
				}
			}
			var want []string
			if name == "report-check" {
				want = []string{filepath.Join(c.dir, logOfA)}
			}
			if got := slices.Collect(maps.Keys(looked)); !slices.Equal(got, want) {
				t.Errorf("a wait of the koto session %q had %q looked at, want %q", name, got, want)
			}
		})
	}
}

// koto's files are looked at, never opened, and its folder isn't listed: with
// none of it readable, each sign is still found.
func TestKotoFilesAreNeverOpened(t *testing.T) {
	c := newStopping(t, "/ws:a")
	c.koto.wait["s-a"] = func(int) string { return strings.Replace(noWait, "null", `"report-check"`, 1) }
	paths := []string{pointerOfA, logOfA, modeOfA}
	write := func(text string) {
		for _, path := range paths {
			c.file(path, text)
		}
	}
	write("one")
	c.says(1, "s-a", idleRecord)
	c.jump(time.Minute)
	c.shows("/ws")
	c.step(10*time.Second, false)
	c.wantReads("at first", 1, 1)
	write("and two")
	for _, path := range paths {
		if err := os.Chmod(filepath.Join(c.dir, path), 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(c.dir, 0o100); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(c.dir, 0o700) })
	c.step(5*time.Second, false)
	c.wantReads("after a write to each file", 2, 2)

	opens := regexp.MustCompile(`\b(os|fsread|filepath|ioutil)\.[A-Z]\w*`)
	for _, name := range []string{"koto.go", "leases.go", "needs.go", "raisers.go", "steps.go"} {
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, call := range opens.FindAllString(string(text), -1) {
			if !slices.Contains([]string{"fsread.Stat", "filepath.Join", "filepath.IsAbs"}, call) {
				t.Errorf("%s calls %s", name, call)
			}
		}
	}
}

// Nothing is asked of koto, or looked at in its folder, for a session no window
// shows.
func TestNoInterest(t *testing.T) {
	c := newStopping(t, "/ws:a", "/other:b")
	release := hangAt(c.clocked, c.dir)
	defer release()
	c.says(1, "s-a", idleRecord)
	c.says(2, "s-b", busyRecord)
	c.step(2*time.Minute, false)
	c.shows("/other", "d-b")
	c.step(2*time.Minute, false)
	c.wantReads("with no window showing it", 0, 0)
	c.wantWait("with no window showing it", "")
}

// What a window showed is kept for a while after it's gone, so that a reload
// asks nothing, and is asked about no more meanwhile.
func TestAWindowLeaves(t *testing.T) {
	c := newStopping(t, "/ws:a")
	c.koto.wait["s-a"] = waiting("report-check")
	c.says(1, "s-a", questionRecord)
	c.shows("/ws")
	c.step(5*time.Second, false)
	c.shows()
	c.step(20*time.Second, false)
	c.shows("/ws")
	c.step(5*time.Second, false)
	c.wantReads("after a reload", 1, 0)
	c.wantWait("after a reload", "1")
	c.shows()
	c.file(pointerOfA, "one")
	c.step(20*time.Second, false)
	c.wantReads("with the window gone", 1, 0)
	c.step(15*time.Second, false)
	c.wantWait("half a minute later", "")
	c.shows("/ws")
	c.step(5*time.Second, false)
	c.wantReads("with a window back", 2, 0)
}

// While koto's folder doesn't answer a look, waits and modes can't be read, and
// everything else goes on. The answers stand again once it does.
func TestKotoFolderHangs(t *testing.T) {
	c := newStopping(t, "/ws:a", "/ws:b")
	c.koto.wait["s-a"] = func(int) string { return strings.Replace(noWait, `"none-declared"`, `"owner"`, 1) }
	c.says(1, "s-a", idleRecord)
	c.says(2, "s-b", busyRecord)
	c.shows("/ws")
	c.step(10*time.Second, false)
	c.wantWait("at first", pagedata.WaitOK)
	c.wantMode("at first", pagedata.ModeInteractive)

	release := hangAt(c.clocked, c.dir)
	c.stepWith("koto's folder", 8*time.Second)
	c.wantWait("inside 10 seconds", pagedata.WaitOK)
	c.stepWith("koto's folder", 5*time.Second)
	c.wantWait("after 10 seconds", pagedata.WaitUnreadable)
	c.wantMode("after 10 seconds", pagedata.ModeUnreadable)

	c.says(2, "s-b", questionRecord)
	c.stepWith("koto's folder", time.Second)
	c.wantMark("with koto's folder hanging", "d-b", pagedata.MarkWaiting)
	res := listed("/ws:a", "/ws:b", "/ws:c")
	c.niwa.set(func() { c.niwa.result = res })
	c.List(context.Background())
	c.wantSessions("with koto's folder hanging", "d-a", "d-b", "d-c")
	if n, _ := c.koto.counts("s-b"); n != 0 {
		t.Errorf("with koto's folder hanging, b's wait was read %d times", n)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if !c.WaitReads(ctx) {
		t.Error("the look that hangs held up the stop")
	}

	release()
	c.settle()
	c.wantWait("as the look comes back", pagedata.WaitOK)
	c.wantMode("as the look comes back", pagedata.ModeInteractive)
	c.step(5*time.Second, false)
	c.wantReads("after it", 1, 1)
	if n, _ := c.koto.counts("s-b"); n != 1 {
		t.Errorf("after it, b's wait was read %d times, want 1", n)
	}
}

// The Loop ends when it's told to, and leaves nothing to wait for, with a look
// at koto's folder still out.
func TestStopsWithKotosFolderHanging(t *testing.T) {
	c := newStopping(t, "/ws:a")
	c.says(1, "s-a", idleRecord)
	c.shows("/ws")
	c.step(5*time.Second, false)
	out, gate := make(chan struct{}), make(chan struct{})
	defer close(gate)
	began := sync.OnceFunc(func() { close(out) })
	c.look = func(path string) (fs.FileInfo, error) {
		if strings.HasPrefix(path, c.dir+string(filepath.Separator)) {
			began()
			<-gate
		}
		return fsread.Lstat(path)
	}
	life, end := context.WithCancel(context.Background())
	defer end()
	ended := make(chan struct{})
	go func() {
		c.Run(life)
		close(ended)
	}()
	for _, s := range []struct {
		what string
		come <-chan struct{}
	}{{"a look at koto's folder", out}, {"the Loop to end with that look out", ended}} {
		select {
		case <-s.come:
		case <-time.After(patience):
			t.Fatalf("waited over %v for %s", patience, s.what)
		}
		end()
	}
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	if !c.WaitReads(ctx) {
		t.Error("the look that hangs held up the stop")
	}
}

// obedient is a fakeKoto whose reads of one kind end only when they're told to,
// a moment after that.
type obedient struct {
	*fakeKoto
	kind  int
	ended []error // why each read ended
}

func (k *obedient) obey(ctx context.Context) (kotorun.Result, error) {
	k.set(func() { k.held++ })
	<-ctx.Done()
	time.Sleep(50 * time.Millisecond)
	k.set(func() {
		k.held--
		k.ended = append(k.ended, ctx.Err())
	})
	return kotorun.Result{}, ctx.Err()
}

func (k *obedient) WaitByHarness(ctx context.Context, h kotorun.HarnessID) (kotorun.Result, error) {
	if k.kind == waitRead {
		return k.obey(ctx)
	}
	return k.fakeKoto.WaitByHarness(ctx, h)
}

func (k *obedient) Mode(ctx context.Context, h kotorun.HarnessID) (kotorun.Result, error) {
	if k.kind == modeRead {
		return k.obey(ctx)
	}
	return k.fakeKoto.Mode(ctx, h)
}

// A read of koto's is told to end when a sign lets go of it and when the Loop's
// life ends, and WaitReads waits for it, so that no koto outlives bunki-core.
func TestKotoReadsAreToldToEnd(t *testing.T) {
	for _, row := range []struct {
		name string
		kind int
		read func(s *stop) *reading
	}{
		{"a wait", waitRead, func(s *stop) *reading { return &s.wait }},
		{"a mode", modeRead, func(s *stop) *reading { return &s.mode }},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := newStopping(t, "/ws:a")
			// So that on a slow machine too, only being told ends a read.
			c.kotoTimeout = 6 * patience
			k := &obedient{fakeKoto: c.koto, kind: row.kind}
			c.SetKoto(Koto{Home: filepath.Dir(filepath.Dir(c.dir)), Waits: k, Modes: k, WaitSlots: make(chan struct{}, 4), ModeSlots: make(chan struct{}, 2)})
			life, end := context.WithCancel(context.Background())
			defer end()
			c.SetLife(life)
			ends := func() (why []error) {
				k.set(func() { why = slices.Clone(k.ended) })
				return why
			}
			out := func(when string) {
				t.Helper()
				if n := c.kotoHeld(); n != 1 {
					t.Fatalf("%s, %d reads are out, want 1", when, n)
				}
			}
			c.says(1, "s-a", idleRecord)
			c.shows("/ws")
			c.stepWith("koto", 5*time.Second)
			out("at first")

			func() {
				c.Loop.mu.Lock()
				defer c.Loop.mu.Unlock()
				for _, s := range c.Loop.koto.stops {
					row.read(s).sign()
				}
			}()
			c.until("the read let go of to end", func() bool { return len(ends()) == 1 })
			c.stepWith("koto", 2*time.Second)
			out("after the sign")

			end()
			ctx, cancel := context.WithTimeout(context.Background(), patience)
			defer cancel()
			if !c.WaitReads(ctx) {
				t.Fatal("WaitReads gave up")
			}
			// A read that ran into its own time limit wasn't told to end.
			if got, want := ends(), []error{context.Canceled, context.Canceled}; !slices.Equal(got, want) {
				t.Errorf("once WaitReads returned the reads had ended with %v, want %v", got, want)
			}
		})
	}
}

// A koto that never answers fails its read after the limit, and keeps its slot
// until it does. Retries take two of the four slots at most.
func TestKotoHangs(t *testing.T) {
	c := newStopping(t, "/ws:a")
	c.koto.wait["s-a"] = waiting("report-check")
	c.says(1, "s-a", questionRecord)
	release := c.koto.hold(waitRead)
	c.shows("/ws")
	c.stepWith("koto", 5*time.Second)
	c.wantWait("inside the limit", "")
	c.stepWith("koto", limit)
	c.wantWait("past the limit", pagedata.WaitUnreadable)
	c.stepWith("koto", 5*time.Minute)
	if n := len(c.Loop.koto.WaitSlots); n != 2 {
		t.Errorf("%d slots are held, want 2", n)
	}
	c.wantReads("with every read hanging", 2, 0)
	release()
	c.settle()
	c.step(5*time.Second, false)
	c.wantWait("once koto answers", "3")
	if n := len(c.Loop.koto.WaitSlots); n != 0 {
		t.Errorf("%d slots are held with nothing running", n)
	}
}

// A session that works again, or leaves the list, while koto is asked about it
// gets nothing from that read, nor does its next stop.
func TestReadOfASessionThatWentOn(t *testing.T) {
	for kind, name := range []string{"wait", "mode"} {
		for _, went := range []string{"works again", "leaves the list"} {
			t.Run(name+", "+went, func(t *testing.T) {
				c := newStopping(t, "/ws:a", "/ws:b")
				if kind == waitRead {
					c.koto.wait["s-a"] = waiting("report-check")
				}
				c.koto.mode["s-a"] = func(n int) string { return []string{onRecord, noRecord}[min(n, 2)-1] }
				c.says(1, "s-a", idleRecord)
				c.says(2, "s-b", busyRecord)
				c.step(5*time.Second, false)
				release := c.koto.hold(kind)
				c.shows("/ws")
				c.stepWith("koto", 2*time.Second)
				c.wantReads("as it's asked", 1, kind)

				both := c.niwa.result
				if went == "works again" {
					c.says(1, "s-a", busyRecord)
				} else {
					c.niwa.set(func() { c.niwa.result = listed("/ws:b") })
					c.List(context.Background())
				}
				c.stepWith("koto", 2*time.Second)
				release()
				c.settle()
				if went == "works again" {
					c.wantMark("having gone on", "d-a", pagedata.MarkWorking)
					c.wantWait("having gone on", "")
					c.wantMode("having gone on", "")
				} else {
					c.wantSessions("having gone on", "d-b")
				}

				c.niwa.set(func() { c.niwa.result = both })
				c.List(context.Background())
				c.says(1, "s-a", idleRecord)
				c.step(10*time.Second, false)
				if kind == waitRead {
					c.wantWait("stopped anew", "2")
				} else {
					c.wantMode("stopped anew", pagedata.ModeInteractive)
				}
			})
		}
	}
}

// Two entries of one harness session with different marks are no sign after
// sign.
func TestTwoEntriesOfOneSession(t *testing.T) {
	c := newStopping(t, "/ws:a", "/ws:b", "/ws:c")
	c.niwa.set(func() { c.niwa.result.Sessions[2].SessionID = "s-b" })
	c.koto.wait["s-a"] = waiting("report-check", `{"kind":"session","sessions":["anchor-s-b"],"met":false}`)
	c.says(1, "s-a", questionRecord)
	c.says(2, "s-b", busyRecord)
	c.shows("/ws")
	c.step(5*time.Second, false)
	c.Loop.mu.Lock()
	other := c.statuses["d-c"]
	other.mark.Mark = pagedata.MarkWaiting
	c.statuses["d-c"] = other
	for range 5 {
		c.publish()
	}
	c.Loop.mu.Unlock()
	c.stepWith("koto", Tick)
	c.wantReads("with two marks for one session", 1, 0)
}

// A message sent to a stopped session has its wait read once more, and no
// other session's.
func TestAMessageHasTheWaitRead(t *testing.T) {
	c, k := both(t)
	c.open()
	c.run(5 * time.Second)
	k.wantReads("before the message", 1, 0)
	m := c.keeps("d-a", "m1", "heron")
	c.run(3 * time.Second)
	k.wantReads("on its way", 1, 0)
	c.answers(m, store.SentTaken)
	c.Sent()
	c.Messaged("d-a")
	c.Messaged("d-none")
	c.run(20 * time.Second)
	k.wantReads("after the message", 2, 0)
	c.TakeHeld("d-a", "h1", "egret", c.now(), func() bool { return true })
	c.run(20 * time.Second)
	k.wantReads("after a held one", 3, 0)
}
