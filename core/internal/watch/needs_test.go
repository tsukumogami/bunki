package watch

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
)

// needing is a stopping whose Loop also reads needs. fakeKoto's lock guards its
// fields.
type needing struct {
	*stopping

	// tells is what koto answers about the needs of a session's tree, by the
	// session's id, no needs without one, and takes how long it takes for that,
	// by the clock the test moves. rests is how long koto isn't run for a tree
	// after a read of slowRead or more.
	tells map[string]string
	takes map[string]time.Duration
	rests time.Duration

	// runs are the reads so far.
	runs []*needsRun
}

type needsRun struct {
	session      string
	began, until time.Time
	gate         *gate
}

const (
	slowRead = 3 * time.Second
	forever  = 1000 * time.Hour
	noNeeds  = `{"v":1,"items":[],"unread":[],"covered":["anchor"]}`
)

// asks is koto's answer of a tree with these needs, as need gives them.
func asks(needs ...string) string {
	return `{"v":1,"items":[` + strings.Join(needs, ",") + `],"unread":[],"covered":["anchor"]}`
}

// partly is asks, with a part of the tree koto couldn't read.
func partly(needs ...string) string {
	return strings.Replace(asks(needs...), `"unread":[]`, `"unread":["x"]`, 1)
}

// need is one of koto's needs, the n-th of raiser's.
func need(raiser string, n int, text string, age time.Duration) string {
	return fmt.Sprintf(`{"identity":"%s/%012d","question":%q,"need_kind":"ask","raised_by":%q,"waiting_on":"person:owner","kind":"open","age_seconds":%d}`,
		raiser, n, text, raiser, int(age.Seconds()))
}

// newNeeding has the first of the sessions top a tree of those in its workspace.
func newNeeding(t *testing.T, sessions ...string) *needing {
	t.Helper()
	c := &needing{stopping: newStopping(t, sessions...), tells: map[string]string{}, takes: map[string]time.Duration{}}
	k := c.Loop.koto.Koto
	k.Needs = c.ask
	c.SetKoto(k)
	c.SetLineage(c.niwa.lineage)
	root, top, _ := strings.Cut(sessions[0], ":")
	for _, s := range sessions[1:] {
		if at, id, _ := strings.Cut(s, ":"); at == root {
			c.niwa.links[root] = append(c.niwa.links[root], "s-"+id, "s-"+top)
		}
	}
	return c
}

type needsText string

func (n needsText) Needs(context.Context, kotorun.Anchor) (kotorun.Result, error) {
	if n == "" {
		return kotorun.Result{ExitCode: 3}, nil
	}
	return kotorun.Result{Stdout: []byte(n)}, nil
}

func (c *needing) ask(ctx context.Context, a kotorun.Anchor, _ int, told func(Read[needs.Answer])) func() bool {
	run := &needsRun{session: strings.TrimPrefix(a.Arg(), "anchor-"), began: c.now()}
	number, text := 0, noNeeds
	c.koto.set(func() {
		if tells, there := c.tells[run.session]; there {
			text = tells
		}
		if takes := c.takes[run.session]; takes > 0 {
			run.gate, run.until = &gate{open: make(chan struct{})}, run.began.Add(takes)
		}
		c.runs = append(c.runs, run)
		number = len(c.runs)
	})
	go func() {
		c.koto.pass(run.gate)
		r := Read[needs.Answer]{Number: number, Began: run.began, Ended: c.now(), Answer: needs.Run(ctx, needsText(text), a)}
		if r.Ended.Sub(r.Began) >= slowRead && c.rests > 0 {
			r.Rest = r.Ended.Add(c.rests)
		}
		told(r)
	}()
	return func() bool { return false }
}

// tell sets koto's answers of a session's tree from now on.
func (c *needing) tell(session, answer string) { c.koto.set(func() { c.tells[session] = answer }) }

// take sets how long koto's reads of a session's tree take from now on.
func (c *needing) take(session string, d time.Duration) {
	c.koto.set(func() { c.takes[session] = d })
}

// goes has d go by, a tick at a time, in which each needs read ends in its time.
func (c *needing) goes(d time.Duration) {
	c.t.Helper()
	for ; d > 0; d -= Tick {
		c.ends(func(run *needsRun) bool { return !run.until.After(c.now()) })
		c.stepWith("koto", Tick)
	}
}

// ends has koto answer the reads that which picks.
func (c *needing) ends(which func(*needsRun) bool) {
	c.t.Helper()
	for _, run := range c.sofar() {
		if run.gate != nil && which(run) {
			c.koto.let(run.gate)
		}
	}
	c.until("the reads koto ended to be taken in", func() bool {
		c.Loop.mu.Lock()
		defer c.Loop.mu.Unlock()
		return c.Loop.koto.out == c.kotoHeld()
	})
}

func (c *needing) sofar() (runs []*needsRun) {
	c.koto.set(func() { runs = slices.Clone(c.runs) })
	return runs
}

// count is how many reads of a session's needs there were.
func (c *needing) count(session string) (n int) {
	for _, run := range c.sofar() {
		if run.session == session {
			n++
		}
	}
	return n
}

func (c *needing) needsOf(top string) (store.Needs, bool) {
	v, ok := c.store.Get(store.NeedsKey(top))
	if !ok {
		return store.Needs{}, false
	}
	return v.(store.Needs), true
}

// wantNeeds checks what the store says of a top's needs: "none" without an
// entry, or else its status and flags, and the text of each need.
func (c *needing) wantNeeds(when, top, want string) {
	c.t.Helper()
	got := "none"
	if e, ok := c.needsOf(top); ok {
		got = e.Status
		for _, flag := range []struct {
			name string
			set  bool
		}{{"unread", e.Unread}, {"read failed", e.ReadFailed}, {"slow", e.Slow}} {
			if flag.set {
				got += ", " + flag.name
			}
		}
		got += ":"
		for _, n := range e.Needs {
			got += " " + n.Text
		}
	}
	if got != want {
		c.t.Errorf("%s, the needs of %s are %q, want %q", when, top, got, want)
	}
}

// working has every session of c work, and the window show root.
func (c *needing) working(root string, sessions ...string) {
	c.t.Helper()
	for i, s := range sessions {
		c.says(i+1, s, busyRecord)
	}
	c.jump(time.Minute)
	c.goes(2 * time.Second) // Each has had a look at its record by then.
	c.shows(root)
}

// A need koto lists is in the store within 10 seconds of being raised, at
// whatever moment that is, while koto answers within 3. It's put there in one
// commit that touches nothing else.
func TestNeedIsPutInOneCommit(t *testing.T) {
	for _, takes := range []time.Duration{0, time.Second, slowRead} {
		t.Run(takes.String(), func(t *testing.T) {
			c := newNeeding(t, "/ws:a", "/ws:b")
			c.take("s-a", takes)
			c.working("/ws", "s-a", "s-b")
			c.goes(20 * time.Second)
			c.wantNeeds("before any", "d-a", "ok:")
			// The raiser's wait has an entry of its own, put before the first of
			// the needs that count.
			c.tell("s-a", asks(need("report-check", 100, "an older one", 0)))
			c.goes(20 * time.Second)
			r := c.store.Reader(store.Interest{Windows: []store.Window{{Workspace: "/ws"}}})
			change(t, r)
			for n := range 29 {
				c.goes(time.Duration(n+1) * Tick)
				if keys := change(t, r); len(keys) != 0 {
					t.Fatalf("with nothing raised, %q changed", keys)
				}
				text := fmt.Sprintf("need%d", n)
				c.tell("s-a", asks(need("report-check", n, text, 0)))
				var took time.Duration
				for ; ; took += Tick {
					if took > 10*time.Second {
						t.Fatalf("need %d isn't in the store within 10 seconds", n)
					}
					if e, _ := c.needsOf("d-a"); len(e.Needs) == 1 && e.Needs[0].Text == text {
						break
					}
					c.goes(Tick)
				}
				if keys := change(t, r); !slices.Equal(keys, []store.Key{store.NeedsKey("d-a")}) {
					t.Fatalf("need %d changed %q, want the tree's needs alone", n, keys)
				}
			}
			if _, ok := c.needsOf("d-b"); ok {
				t.Error("a session under another has needs of its own")
			}
		})
	}
}

// koto's age of a need grows from answer to answer. The store says when it was
// raised, worked out once, so an answer with another age alone is no change.
func TestAgeAloneCommitsNothing(t *testing.T) {
	c := newNeeding(t, "/ws:a")
	c.working("/ws", "s-a")
	c.goes(Tick)
	raised := c.now().Add(-90 * time.Second)
	older := func() {
		// koto counts whole seconds, so the time worked out from each answer
		// would be another every so often.
		c.tell("s-a", asks(need("report-check", 1, "go on?", c.now().Sub(raised)*21/20)))
	}
	older()
	c.goes(10 * time.Second)
	e, _ := c.needsOf("d-a")
	at := ""
	if len(e.Needs) == 1 {
		at = e.Needs[0].RaisedAt
	}
	if got, err := time.Parse(time.RFC3339, at); err != nil || got.Sub(raised).Abs() > 10*time.Second {
		t.Fatalf("the need was raised at %q, want about %s", at, stamped(raised))
	}
	r := c.store.Reader(store.Interest{Windows: []store.Window{{Workspace: "/ws"}}})
	change(t, r)
	before := c.count("s-a")
	for range 12 {
		older()
		c.goes(5 * time.Second)
	}
	if n := c.count("s-a") - before; n < 8 {
		t.Fatalf("a minute had %d reads", n)
	}
	if keys := change(t, r); len(keys) != 0 {
		t.Errorf("an age alone changed %q", keys)
	}
	c.tell("s-a", "")
	c.goes(10 * time.Second)
	older()
	c.goes(10 * time.Second)
	if e, _ := c.needsOf("d-a"); len(e.Needs) != 1 || e.Needs[0].RaisedAt != at {
		t.Errorf("after a failed read the entry is %+v, want the need raised at %s", e, at)
	}
}

// A tree whose needs changed has the wait of each of its stopped sessions read
// once, and no other. The same needs, a failed read and the first good answer
// have none read.
func TestChangedNeedsReadEachStopOnce(t *testing.T) {
	one, two := need("report-check", 1, "one", 0), need("report-check", 2, "two", 0)
	for _, row := range []struct {
		name  string
		first []string // the answers before
		then  string
		want  int
	}{
		{"one comes", []string{asks(one)}, asks(one, two), 1},
		{"one goes", []string{asks(one, two)}, asks(two), 1},
		{"one says something else", []string{asks(one)}, asks(need("report-check", 1, "another", 0)), 1},
		{"the same", []string{asks(one)}, asks(one), 0},
		{"another age", []string{asks(one)}, asks(need("report-check", 1, "one", time.Hour)), 0},
		{"another order", []string{asks(one, two)}, asks(two, one), 0},
		{"none, twice", []string{noNeeds}, noNeeds, 0},
		{"a failure", []string{asks(one)}, "", 0},
		{"the same after a failure", []string{asks(one), ""}, asks(one), 0},
		{"another after a failure", []string{asks(one), ""}, asks(two), 1},
		{"the first good answer, after a failure", []string{""}, asks(one), 0},
		{"the same, partly read", []string{asks(one)}, partly(one), 0},
		{"fewer, partly read", []string{asks(one, two)}, partly(one), 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := newNeeding(t, "/ws:a", "/ws:b", "/ws:c", "/other:d")
			for i, s := range []string{"s-a", "s-b", "s-d"} {
				c.says(i+1, s, questionRecord)
			}
			c.says(4, "s-c", busyRecord)
			c.jump(time.Minute)
			for i, answer := range row.first {
				c.tell("s-a", answer)
				if i == 0 {
					c.shows("/ws", "/other")
				}
				c.goes(10 * time.Second)
			}
			waits := func() (n []int) {
				for _, s := range []string{"s-a", "s-b", "s-c", "s-d"} {
					n = append(n, c.reads(waitRead, s))
				}
				return n
			}
			if n := waits(); !slices.Equal(n, []int{1, 1, 0, 1}) {
				t.Fatalf("at first the waits were read %d times, want 1 for each stop", n)
			}
			c.tell("s-a", row.then)
			c.goes(20 * time.Second)
			if n := waits(); !slices.Equal(n, []int{1 + row.want, 1 + row.want, 0, 1}) {
				t.Errorf("the waits were read %d times, want %d more for a and b", n, row.want)
			}
		})
	}
}

// pageCycles is how many cycles the page begins in d while its reads take that
// long together, by the rule in ui/src/needsPoll.ts.
func pageCycles(d, busy time.Duration) int {
	return 1 + int(d/min(7*time.Second, max(5*time.Second, 4*busy)))
}

// However many windows show a workspace, its trees are read as often as one page
// reads them, and those of a workspace no window shows not at all.
func TestNeedsNoMoreOftenThanThePage(t *testing.T) {
	const long = 10 * time.Minute
	for _, takes := range []time.Duration{0, 1500 * time.Millisecond, 2 * time.Second} {
		t.Run(takes.String(), func(t *testing.T) {
			c := newNeeding(t, "/ws:a", "/ws:b", "/other:c")
			c.take("s-a", takes)
			c.working("/ws", "s-a", "s-b", "s-c")
			c.shows("/ws", "/ws", "d-b")
			c.goes(long)
			want := pageCycles(long, takes)
			if n := c.count("s-a"); n > want || n < want-want/20 {
				t.Errorf("the tree was read %d times in %s, want the page's %d", n, long, want)
			}
			if n := c.count("s-b") + c.count("s-c"); n != 0 {
				t.Errorf("%d reads of a session that tops no tree, or that no window shows", n)
			}
		})
	}
}

// A session that stops brings the next read of its tree forward, and adds none:
// over many cycles there's at most one read more than the page has.
func TestStopsBringTheNextReadForward(t *testing.T) {
	const long = 10 * time.Minute
	stop := func(c *needing, pid int, s string) {
		c.says(pid, s, busyRecord)
		c.goes(time.Second)
		c.says(pid, s, questionRecord)
	}
	for _, takes := range []time.Duration{0, time.Second, 2 * time.Second} {
		for _, every := range []time.Duration{2 * time.Second, 3 * time.Second, 8 * time.Second, 31 * time.Second} {
			t.Run(fmt.Sprintf("a stop every %s, reads of %s", every, takes), func(t *testing.T) {
				c := newNeeding(t, "/ws:a", "/ws:b", "/ws:c")
				c.take("s-a", takes)
				c.working("/ws", "s-a", "s-b", "s-c")
				start := c.now()
				var stops []time.Time
				for c.now().Sub(start) < long {
					stop(c, 2+len(stops)%2, []string{"s-b", "s-c"}[len(stops)%2])
					stops = append(stops, c.now())
					c.goes(every - time.Second)
				}
				if n, most := c.count("s-a"), pageCycles(c.now().Sub(start), takes)+1; n > most {
					t.Errorf("the tree was read %d times, want %d at most", n, most)
				}
				// A look finds the stop within a second. With stops so rare that
				// a cycle goes without a read in between, the next one follows the
				// read under way. Reads that make every cycle the longest leave
				// none to go without, so there a stop waits for the next cycle.
				within := needsCycleMax + time.Second
				if every > 2*needsCycleMax && needsWork*takes < needsCycleMax {
					within = time.Second + Tick + takes
				}
				runs := c.sofar()
				for _, at := range stops[:len(stops)-3] {
					// The record was there before the tick at that time.
					i := slices.IndexFunc(runs, func(r *needsRun) bool { return !r.began.Before(at) })
					if i < 0 || runs[i].began.Sub(at) > within {
						t.Fatalf("no read began within %s of the stop at %s", within, at.Sub(start))
					}
				}
			})
		}
	}

	t.Run("a burst", func(t *testing.T) {
		c := newNeeding(t, "/ws:a", "/ws:b", "/ws:c", "/ws:d")
		c.working("/ws", "s-a", "s-b", "s-c", "s-d")
		c.goes(6 * time.Second)
		before := c.count("s-a")
		for i, s := range []string{"s-a", "s-b", "s-c", "s-d"} {
			c.says(i+1, s, questionRecord)
		}
		c.goes(1500 * time.Millisecond)
		if n := c.count("s-a") - before; n != 1 {
			t.Errorf("four sessions that stopped at once had %d reads brought forward, want 1", n)
		}
	})

	t.Run("during a read", func(t *testing.T) {
		c := newNeeding(t, "/ws:a", "/ws:b")
		c.working("/ws", "s-a", "s-b")
		c.goes(4 * time.Second)
		c.take("s-a", 2500*time.Millisecond)
		before := c.count("s-a")
		for c.count("s-a") == before {
			c.goes(Tick)
		}
		c.says(2, "s-b", questionRecord)
		c.goes(1500 * time.Millisecond)
		if n := c.count("s-a") - before; n != 1 {
			t.Fatalf("%d reads ran at once", n)
		}
		c.goes(1500 * time.Millisecond)
		if n := c.count("s-a") - before; n != 2 {
			t.Errorf("%d reads had begun soon after the one the session stopped in had ended, want 2", n)
		}
	})

	t.Run("during a rest", func(t *testing.T) {
		c := newNeeding(t, "/ws:a", "/ws:b")
		c.rests = 8 * time.Second
		c.working("/ws", "s-a", "s-b")
		c.take("s-a", 4*time.Second)
		c.goes(5 * time.Second)
		ended := c.sofar()[0].until
		c.says(2, "s-b", questionRecord)
		c.goes(15 * time.Second)
		if runs := c.sofar(); len(runs) != 2 || runs[1].began.Before(ended.Add(c.rests)) || runs[1].began.Sub(ended.Add(c.rests)) > 2*Tick {
			t.Errorf("%d reads, want the second as the rest ends", len(runs))
		}
	})
}

// With no window's word of what it shows, no needs are read, however much goes
// on. With the last window gone none is any more, and the answers stay for as
// long as the waits do.
func TestNothingReadAfterLastWindow(t *testing.T) {
	c := newNeeding(t, "/ws:a", "/ws:b")
	c.tell("s-a", asks(need("report-check", 1, "one", 0)))
	c.says(1, "s-a", busyRecord)
	c.goes(time.Minute)
	c.wantNeeds("with no window", "d-a", "none")
	if n := len(c.sofar()); n != 0 {
		t.Fatalf("%d reads with no window", n)
	}
	c.shows("/ws")
	c.goes(10 * time.Second)
	c.shows()
	before := c.count("s-a")
	c.says(2, "s-b", idleRecord)
	c.goes(29 * time.Second)
	c.wantNeeds("29 seconds after the window left", "d-a", "ok: one")
	c.goes(2 * time.Second)
	c.wantNeeds("31 seconds after the window left", "d-a", "none")
	c.goes(time.Minute)
	if n := c.count("s-a") - before; n != 0 {
		t.Errorf("%d reads after the window left", n)
	}
	c.shows("/ws")
	c.wantNeeds("as a window comes back", "d-a", "reading:")
	c.goes(time.Second)
	c.wantNeeds("with a window back", "d-a", "ok: one")
}

// The window that leaves has the asks still in line taken back, and one that's
// back soon has them made again at once.
func TestTheLastWindowTakesItsAsksBack(t *testing.T) {
	c := newNeeding(t, "/ws:a")
	var asks, backs int
	c.Loop.koto.Needs = func(context.Context, kotorun.Anchor, int, func(Read[needs.Answer])) func() bool {
		asks++
		return func() bool { backs++; return true }
	}
	c.kotoHeld = func() int { return c.Loop.koto.out }
	c.working("/ws", "s-a")
	c.stepWith("koto", 3*time.Second)
	c.shows()
	if asks != 1 || backs != 1 || c.Loop.koto.out != 0 {
		t.Fatalf("%d asks and %d taken back, with %d out", asks, backs, c.Loop.koto.out)
	}
	c.shows("/ws")
	c.stepWith("koto", 2*Tick)
	if asks != 2 {
		t.Errorf("%d asks with the window back, want 2", asks)
	}
}

// A failed read keeps the needs and says that they're from before it, one koto
// left a part of the tree out of keeps those of the last whole one, and the next
// good answer clears both. No other entry changes, but for the raiser's.
func TestFailedNeedsKeepTheLast(t *testing.T) {
	c := newNeeding(t, "/ws:a", "/ws:b")
	one, two := need("report-check", 1, "one", 0), need("report-check", 2, "two", 0)
	c.working("/ws", "s-a", "s-b")
	r := c.store.Reader(store.Interest{Windows: []store.Window{{Workspace: "/ws"}}})
	for _, row := range []struct{ tells, want string }{
		{"", "unreadable:"},
		{partly(two), "ok, unread: two"},
		{"", "unreadable, unread, read failed: two"},
		{asks(one, two), "ok: one two"},
		{"", "unreadable, read failed: one two"},
		{asks(one), "ok: one"},
		{partly(two), "ok, unread: one"},
		{"", "unreadable, read failed: one"},
		{asks(two), "ok: two"},
		{noNeeds, "ok:"},
		{"", "unreadable, read failed:"},
		{noNeeds, "ok:"},
	} {
		c.tell("s-a", row.tells)
		c.goes(2 * time.Second)
		change(t, r)
		c.goes(6 * time.Second)
		c.wantNeeds(fmt.Sprintf("after %q", row.tells), "d-a", row.want)
		if keys := change(t, r); slices.ContainsFunc(keys, func(k store.Key) bool {
			return k != store.NeedsKey("d-a") && k != store.RaiserKey("d-a", "report-check")
		}) {
			t.Errorf("after %q %q changed", row.tells, keys)
		}
	}
}

// The first read, while it runs, is told from one that failed and from a tree
// without needs.
func TestFirstReadIsReading(t *testing.T) {
	c := newNeeding(t, "/ws:a")
	c.take("s-a", 10*time.Second)
	c.working("/ws", "s-a")
	c.goes(9 * time.Second)
	c.wantNeeds("while the first read runs", "d-a", "reading:")
	c.goes(2 * time.Second)
	c.wantNeeds("once it answered", "d-a", "ok:")
}

// An answer that's 20 seconds old, with the next one late, is said to be, until
// that one comes.
func TestOldAnswerIsSlow(t *testing.T) {
	c := newNeeding(t, "/ws:a")
	c.tell("s-a", asks(need("report-check", 1, "one", 0)))
	c.working("/ws", "s-a")
	c.goes(time.Second)
	c.take("s-a", 25*time.Second)
	c.goes(19 * time.Second)
	c.wantNeeds("with an answer 19 seconds old", "d-a", "ok: one")
	c.goes(5 * time.Second)
	c.wantNeeds("with an answer 24 seconds old", "d-a", "ok, slow: one")
	c.goes(10 * time.Second)
	c.wantNeeds("with the next answer in", "d-a", "ok: one")
}

// While one tree's needs read hangs, the ticks go on, as do another tree's reads
// and the waits and modes, in the same workspace too.
func TestHeldReadHoldsNoTick(t *testing.T) {
	c := newNeeding(t, "/ws:a", "/ws:b", "/other:c")
	c.take("s-a", forever)
	c.koto.wait["s-b"] = waiting("report-check")
	c.says(1, "s-a", busyRecord)
	c.says(2, "s-b", busyRecord)
	c.jump(time.Minute)
	c.shows("/ws", "/other")
	c.goes(10 * time.Second)
	if n := c.count("s-c"); n < 2 {
		t.Errorf("the other tree was read %d times in 10 seconds", n)
	}
	c.says(2, "s-b", idleRecord)
	c.tell("s-c", asks(need("report-check", 1, "one", 0)))
	c.goes(8 * time.Second)
	c.wantNeeds("with a's read hanging", "d-c", "ok: one")
	c.wantNeeds("with its own read hanging", "d-a", "reading:")
	if e := c.entry("d-b"); e.Mark != pagedata.MarkYourTurn || e.WaitAnswer == nil {
		t.Errorf("with a's needs read hanging, b's entry is %+v", e)
	}
	if n := c.count("s-a"); n != 1 {
		t.Errorf("%d reads of the tree whose read hangs", n)
	}
	c.ends(func(*needsRun) bool { return true })
	c.wantNeeds("once it answered", "d-a", "ok:")
}

// Two answers told in the wrong order leave the newer one, and an answer about a
// harness session the entry is no longer of counts for nothing.
func TestOlderAnswerNeverReplaces(t *testing.T) {
	c := newNeeding(t, "/ws:a")
	c.working("/ws", "s-a")
	c.goes(time.Second)
	c.Loop.mu.Lock()
	tree := c.Loop.koto.needs.trees["d-a"]
	c.Loop.mu.Unlock()
	tell := func(number int, text string) {
		c.Loop.mu.Lock()
		defer c.Loop.mu.Unlock()
		c.Loop.koto.needs.out++
		c.Loop.koto.out++
		answer := needs.Run(context.Background(), needsText(asks(need("report-check", number, text, 0))), tree.anchor)
		c.tookNeeds(tree, Read[needs.Answer]{Number: number, Began: c.now(), Ended: c.now(), Answer: answer})
	}
	tell(12, "newer")
	tell(11, "older")
	c.wantNeeds("with the older answer told last", "d-a", "ok: newer")

	c.take("s-a", forever)
	c.goes(8 * time.Second)
	c.niwa.set(func() { c.niwa.result.Sessions[0].SessionID = "s-again" })
	c.List(context.Background())
	c.settleHeld()
	c.wantNeeds("with another harness session in the entry", "d-a", "reading:")
	tell(13, "of the one before")
	c.wantNeeds("told of the harness session before", "d-a", "reading:")
}

// settleHeld waits for all but the needs reads held up.
func (c *needing) settleHeld() {
	c.t.Helper()
	c.ends(func(*needsRun) bool { return false })
}

// When a tree gets another top, the old top's entry goes in the commit that
// brings the new one's, which says that it's being read: the needs never vanish
// and pass for none.
func TestATreeGetsAnotherTop(t *testing.T) {
	c := newNeeding(t, "/ws:a", "/ws:b")
	c.tell("s-a", asks(need("report-check", 1, "one", 0)))
	c.tell("s-b", asks(need("report-check", 1, "one", 0)))
	c.working("/ws", "s-a", "s-b")
	c.goes(5 * time.Second)
	c.wantNeeds("at first", "d-a", "ok: one")
	c.wantNeeds("at first", "d-b", "none")
	r := c.store.Reader(store.Interest{Windows: []store.Window{{Workspace: "/ws"}}})
	change(t, r)
	c.take("s-b", 2*time.Second)
	res := listed("/ws:b")
	res.Sessions[0].Exists = "yes"
	c.niwa.set(func() { c.niwa.result = res })
	c.List(context.Background())
	c.settleHeld()
	c.wantNeeds("with a gone", "d-a", "none")
	c.wantNeeds("with a gone", "d-b", "reading:")
	keys := change(t, r)
	for _, key := range []store.Key{store.NeedsKey("d-a"), store.NeedsKey("d-b")} {
		if !slices.Contains(keys, key) {
			t.Errorf("%q changed together, want %s among them", keys, key)
		}
	}
	c.goes(5 * time.Second)
	c.wantNeeds("later", "d-b", "ok: one")
}

// No tree is read until it's told who started whom, and which sessions are gone.
// A record of that which can't be read leaves the last one, and without one each
// session tops a tree of its own.
func TestTreesArePlacedFirst(t *testing.T) {
	c := newNeeding(t, "/ws:a", "/ws:b")
	tops := func(when, want string) {
		t.Helper()
		var got []string
		for _, id := range []string{"d-a", "d-b"} {
			if _, ok := c.needsOf(id); ok {
				got = append(got, id)
			}
		}
		if fmt.Sprint(got) != want {
			t.Errorf("%s, %s have needs, want %s", when, got, want)
		}
	}
	gate := make(chan struct{})
	c.niwa.set(func() { c.niwa.treeGate = gate })
	c.says(1, "s-a", busyRecord)
	c.says(2, "s-b", busyRecord)
	c.shows("/ws")
	c.List(context.Background())
	c.tick()
	<-c.niwa.entered
	tops("with the lineage not read", "[]")
	c.niwa.set(func() { c.niwa.treeGate = nil })
	close(gate)
	c.settle()
	c.goes(2 * time.Second)
	tops("with the lineage read", "[d-a]")
	c.niwa.set(func() { c.niwa.broken["/ws"] = true })
	c.goes(2 * time.Minute)
	c.wantLineage("with it broken", "/ws", store.LineageFailed)
	tops("with the lineage broken since", "[d-a]")

	c = newNeeding(t, "/ws:a", "/ws:b")
	c.niwa.broken["/ws"] = true
	c.working("/ws", "s-a", "s-b")
	c.goes(5 * time.Second)
	tops("with the lineage never read", "[d-a d-b]")

	c = newNeeding(t, "/ws:a", "/ws:b")
	release := hangAt(c.clocked, c.HarnessHome)
	defer release()
	c.shows("/ws")
	c.stepWith("the harness", 5*time.Second)
	tops("with no look at the harness's records yet", "[]")
	c.stepWith("the harness", 6*time.Second)
	tops("with that look late", "[d-a]")
}

// As bunki-core starts, a session that's gone never passes for the top of its
// tree, though its records are looked at only after it's listed.
func TestAGoneSessionIsNoTopAtTheStart(t *testing.T) {
	c := newNeeding(t, "/ws:a", "/ws:b")
	res := listed("/ws:a", "/ws:b")
	res.Sessions[0].Exists, res.Sessions[1].Exists = "no", "yes"
	c.niwa.set(func() { c.niwa.result = res })
	c.says(2, "s-b", busyRecord)
	c.shows("/ws")
	for range 40 {
		c.goes(Tick)
		if _, there := c.needsOf("d-a"); there {
			t.Fatal("the session that's gone has needs")
		}
	}
	c.wantNeeds("in the end", "d-b", "ok:")
	if n := c.count("s-a"); n != 0 {
		t.Errorf("koto was asked %d times about the session that's gone", n)
	}
}

// A top whose id can't be named to koto can't be read, and koto isn't run for it.
func TestTopsKotoIsntRunFor(t *testing.T) {
	c := newNeeding(t, "/ws:a")
	c.niwa.set(func() { c.niwa.result.Sessions[0].SessionID = "-x" })
	c.shows("/ws")
	c.goes(20 * time.Second)
	c.wantNeeds("with an id off form", "d-a", "unreadable:")
	if n := len(c.sofar()); n != 0 {
		t.Errorf("%d reads", n)
	}
}

// With more trees than a cycle can read, two are read at a time, and each has
// its turn before any has another.
func TestTreesTakeTurns(t *testing.T) {
	var sessions, ids []string
	for i := range 9 {
		sessions = append(sessions, fmt.Sprintf("/ws:t%d", i))
		ids = append(ids, fmt.Sprintf("s-t%d", i))
	}
	c := newNeeding(t, sessions...)
	c.niwa.links["/ws"] = nil
	for _, s := range ids {
		c.take(s, 2*time.Second)
	}
	c.working("/ws", ids...)
	c.goes(2 * time.Minute)
	runs := c.sofar()
	if len(runs) < 100 {
		t.Fatalf("%d reads in two minutes, want two at a time", len(runs))
	}
	for i := 0; i+9 <= len(runs); i += 9 {
		turn := map[string]bool{}
		for _, run := range runs[i : i+9] {
			turn[run.session] = true
		}
		if len(turn) != 9 {
			t.Fatalf("reads %d to %d were of %d trees, want 9", i+1, i+9, len(turn))
		}
	}
	for i, run := range runs[2:] {
		if run.began.Before(runs[i].until) {
			t.Fatalf("read %d began while two others ran", i+3)
		}
	}
}

// A clock that was set back or forward stops no tree from being read.
func TestNeedsWithTheClockSet(t *testing.T) {
	for _, by := range []time.Duration{-24 * time.Hour, 24 * time.Hour} {
		c := newNeeding(t, "/ws:a")
		c.rests = 8 * time.Second
		c.take("s-a", 4*time.Second)
		c.working("/ws", "s-a")
		c.goes(6 * time.Second)
		c.take("s-a", 0)
		c.jump(by)
		c.tell("s-a", asks(need("report-check", 1, "one", 0)))
		c.goes(10 * time.Second)
		c.wantNeeds(fmt.Sprintf("with the clock set by %s", by), "d-a", "ok: one")
	}
}
