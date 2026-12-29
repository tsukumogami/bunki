package watch

import (
	"context"
	"fmt"
	"reflect"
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
	// by the clock the test moves.
	tells map[string]string
	takes map[string]time.Duration

	// set is how much later the time of day is than it would be had nobody set
	// it (sets). Reads and rests go by the clock that runs on.
	set time.Duration

	// runs are the reads so far, kept each session's last slow one, told again
	// until koto has rested, and asked how often the Loop asked.
	runs  []*needsRun
	kept  map[string]*needsRun
	asked int
}

// needsRun is one read. By the clock that runs on, starts is when it began, until
// when it ends and rested when koto may be run for the tree again, zero unless it
// was slow.
type needsRun struct {
	session               string
	number                int
	began                 time.Time
	starts, until, rested time.Time
	gate                  *gate
	answer                Read[needs.Answer]
}

// A read of slowRead or more is followed by a rest, as in core/internal/api.
const (
	slowRead = 3 * time.Second
	rest     = 8 * time.Second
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
	c := &needing{stopping: newStopping(t, sessions...), tells: map[string]string{}, takes: map[string]time.Duration{}, kept: map[string]*needsRun{}}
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
	text, starts := noNeeds, c.runsOn()
	run.starts = starts
	var again *needsRun
	c.koto.set(func() {
		c.asked++
		if kept := c.kept[run.session]; kept != nil && starts.Before(kept.rested) {
			again = kept
			return
		}
		if tells, there := c.tells[run.session]; there {
			text = tells
		}
		if takes := c.takes[run.session]; takes > 0 {
			run.gate, run.until = &gate{open: make(chan struct{})}, starts.Add(takes)
		}
		c.runs = append(c.runs, run)
		run.number = len(c.runs)
	})
	if again != nil {
		r := again.answer
		r.Ago, r.Rest = starts.Sub(again.starts), again.rested.Sub(starts)
		go told(r)
		return func() bool { return false }
	}
	go func() {
		c.koto.pass(run.gate)
		r := Read[needs.Answer]{Number: run.number, Began: run.began, Ended: c.now(), Answer: needs.Run(ctx, needsText(text), a)}
		ends := c.runsOn()
		r.Ago = ends.Sub(starts)
		if r.Ago >= slowRead {
			c.koto.set(func() { run.answer, run.rested, c.kept[run.session] = r, ends.Add(rest), run })
			r.Rest = rest
		}
		told(r)
	}()
	return func() bool { return false }
}

// runsOn is the time by the clock nobody sets.
func (c *needing) runsOn() (at time.Time) {
	c.koto.set(func() { at = c.now().Add(-c.set) })
	return at
}

// sets sets the time of day on by d, or back when it's below 0. It looks the same
// when a machine has slept for d: the clock that runs on stood still.
func (c *needing) sets(d time.Duration) {
	c.koto.set(func() {
		c.set += d
		c.jump(d)
	})
}

// asksMade is how often the Loop has asked for needs, answers told again included.
func (c *needing) asksMade() (n int) {
	c.koto.set(func() { n = c.asked })
	return n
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
		c.ends(func(run *needsRun) bool { return !run.until.After(c.runsOn()) })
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

// commits is how many commits have changed something in the store so far.
func (c *needing) commits() uint64 {
	seq, _ := c.store.Commit(nil, nil)
	return seq
}

// shownIn has time go by until a need with this text is the one in top's entry,
// and says how long that took, or fails the test after most.
func (c *needing) shownIn(top, text string, most time.Duration) (took time.Duration) {
	c.t.Helper()
	for ; ; took += Tick {
		if e, _ := c.needsOf(top); len(e.Needs) == 1 && e.Needs[0].Text == text {
			return took
		}
		if took >= most {
			c.t.Fatalf("%s isn't in the entry of %s within %s", text, top, most)
		}
		c.goes(Tick)
	}
}

// A need koto lists is in the store within 10 seconds of being raised, at
// whatever moment that is, while koto answers in under 3. It's put there in one
// commit that touches nothing else.
func TestNeedIsPutInOneCommit(t *testing.T) {
	for _, takes := range []time.Duration{0, time.Second, slowRead - Tick} {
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
				before := c.commits()
				c.tell("s-a", asks(need("report-check", n, text, 0)))
				c.shownIn("d-a", text, 10*time.Second)
				if keys := change(t, r); !slices.Equal(keys, []store.Key{store.NeedsKey("d-a")}) {
					t.Fatalf("need %d changed %q, want the tree's needs alone", n, keys)
				}
				if made := c.commits() - before; made != 1 {
					t.Fatalf("need %d took %d commits, want 1", n, made)
				}
			}
			if _, ok := c.needsOf("d-b"); ok {
				t.Error("a session under another has needs of its own")
			}
		})
	}
}

// With a koto that takes 3 seconds or more, a need raised at whatever moment shows
// with the first read after the rest: the read under way may miss it, koto rests,
// and the next one has it.
func TestSlowReadsShowANeedAfterTheRest(t *testing.T) {
	for _, takes := range []time.Duration{slowRead, 10 * time.Second} {
		t.Run(takes.String(), func(t *testing.T) {
			c := newNeeding(t, "/ws:a")
			c.take("s-a", takes)
			c.working("/ws", "s-a")
			c.goes(20 * time.Second)
			longest := time.Duration(0)
			for n := range 50 {
				c.goes(time.Duration(n+1) * Tick)
				text, before := fmt.Sprintf("need%d", n), c.count("s-a")
				c.tell("s-a", asks(need("report-check", n, text, 0)))
				longest = max(longest, c.shownIn("d-a", text, takes+rest+takes+Tick))
				if more := c.count("s-a") - before; more != 1 {
					t.Fatalf("need %d showed after %d more reads, want 1", n, more)
				}
			}
			if longest < takes+rest {
				t.Errorf("no need took over %s, so none was raised as a read began", longest)
			}
		})
	}
}

// With 20 trees, 1,000 sessions and reads of half a second, two at a time, a need
// in any tree still shows within 10 seconds, at whatever moment it's raised.
func TestNeedsOfTwentyTreesShowInTime(t *testing.T) {
	const trees, each = 20, 50
	var sessions, links []string
	for i := range trees {
		for j := range each {
			sessions = append(sessions, fmt.Sprintf("/ws:t%d-%d", i, j))
			if j > 0 {
				links = append(links, fmt.Sprintf("s-t%d-%d", i, j), fmt.Sprintf("s-t%d-0", i))
			}
		}
	}
	c := newNeeding(t, sessions...)
	c.niwa.links["/ws"] = links
	for i := range trees {
		c.take(fmt.Sprintf("s-t%d-0", i), 500*time.Millisecond)
	}
	c.jump(time.Minute)
	c.goes(2 * time.Second)
	c.shows("/ws")
	c.goes(10 * time.Second)
	for n := range 8 {
		c.goes(time.Duration(n+1) * Tick)
		text := fmt.Sprintf("need%d", n)
		for i := range trees {
			c.tell(fmt.Sprintf("s-t%d-0", i), asks(need("report-check", n, text, 0)))
		}
		var took time.Duration
		for i := range trees {
			took += c.shownIn(fmt.Sprintf("d-t%d-0", i), text, 10*time.Second-took)
		}
	}
	if n := c.count("s-t0-1"); n != 0 {
		t.Errorf("a session under another was read %d times", n)
	}
}

// The entry has every field of koto's need, but for its age, the need's content
// and the keys of the options the page may answer with.
func TestNeedsEntry(t *testing.T) {
	c := newSaying(t, "/ws:a", "/ws:b")
	c.hold("anchor-s-b/000000000001", contentWith("Merge it"))
	// Long enough to be cut when it's shown, and under the 4,096 bytes koto takes
	// an option's label in, so the option still gets its key.
	long := strings.Repeat("a long text ", 200)
	c.tell("s-a", fmt.Sprintf(`{"v":1,"unread":["x"],"items":[{"identity":"anchor-s-b/000000000001","question":%q,"need_kind":"review",`+
		`"options":[{"label":%q,"meaning":%q},{"label":"Do it another way","meaning":"m"}],"raised_by":"anchor-s-b","waiting_on":"person:owner","kind":"open","age_seconds":90}]}`, long, long, long))
	c.working("/ws", "s-a", "s-b")
	c.goes(2 * time.Second)
	c.Loop.mu.Lock()
	tree := c.Loop.koto.needs.trees["d-a"]
	answer, raised := *tree.held, tree.raised
	c.Loop.mu.Unlock()
	if len(answer.Needs) != 1 {
		t.Fatalf("koto's answer has %d needs, want 1", len(answer.Needs))
	}
	of := answer.Needs[0]
	offered := of
	offered.Content = contentWith("Merge it")
	choices := needs.Offer(offered).Choices
	want := store.Needs{Status: pagedata.NeedsOK, Unread: true, FamilyUnread: true, Needs: []store.Need{{
		Identity: of.Identity, NeedKind: pagedata.NeedReview, Text: of.Text, Shortened: true, FullText: of.FullText, NotifyText: of.NotifyText,
		Choices: choices, RaisedBy: store.NeedRaiser{Name: "anchor-s-b", ID: "d-b"}, RaisedAt: raised[of.Identity],
		Content: contentWith("Merge it"),
	}}}
	got, _ := c.needsOf("d-a")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the entry is %+v, want %+v", got, want)
	}
	// A field that's empty here could be left out and never missed.
	if !choices[1].OwnWords || choices[1].Key != "" {
		t.Errorf("the option that needs the person's own words is %+v", choices[1])
	}
	choices[0].OwnWords = true
	for _, v := range []reflect.Value{reflect.ValueOf(want.Needs[0]), reflect.ValueOf(choices[0])} {
		for i := range v.NumField() {
			if v.Field(i).IsZero() {
				t.Errorf("the test's need has no %s", v.Type().Field(i).Name)
			}
		}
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

// The page's cycles go by a timer and the Loop's by its ticks, which don't fall on
// a cycle's end. No cycle is under 5 seconds, and one whose reads make it the
// longest ends no more than one tick before its 7.
func TestACycleEndsOneTickEarlyAtMost(t *testing.T) {
	for _, row := range []struct{ takes, least time.Duration }{{0, needsCycle}, {2 * time.Second, needsCycleMax - Tick}} {
		t.Run(row.takes.String(), func(t *testing.T) {
			c := newNeeding(t, "/ws:a")
			c.take("s-a", row.takes)
			c.working("/ws", "s-a")
			for i := range 4000 {
				c.goes(Tick)
				c.jump(-time.Duration(1+i*37%200) * time.Millisecond) // The next tick is that much sooner.
			}
			runs, least := c.sofar(), time.Duration(forever)
			if len(runs) < 50 {
				t.Fatalf("%d reads", len(runs))
			}
			for i, run := range runs[1:] {
				least = min(least, run.began.Sub(runs[i].began))
			}
			if least < row.least || least >= row.least+Tick {
				t.Errorf("the shortest cycle lasted %s, want %s or up to a tick more", least, row.least)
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

	// With the clock set back during that read the stop is answered no sooner, and
	// once it has been it takes nothing from the next one.
	for _, by := range []time.Duration{0, -8 * time.Second, -time.Hour} {
		t.Run(fmt.Sprintf("during a read, the clock set by %s", by), func(t *testing.T) {
			c := newNeeding(t, "/ws:a", "/ws:b")
			c.working("/ws", "s-a", "s-b")
			c.goes(4 * time.Second)
			c.take("s-a", 2500*time.Millisecond)
			begins := func() (before int) {
				for before = c.count("s-a"); c.count("s-a") == before; {
					c.goes(Tick)
				}
				return before
			}
			before := begins()
			c.says(2, "s-b", questionRecord)
			c.goes(1500 * time.Millisecond)
			if n := c.count("s-a") - before; n != 1 {
				t.Fatalf("%d reads ran at once", n)
			}
			c.sets(by)
			c.goes(1500 * time.Millisecond)
			if n := c.count("s-a") - before; n != 2 {
				t.Errorf("%d reads had begun soon after the one the session stopped in had ended, want 2", n)
			}
			c.take("s-a", 0)
			c.says(2, "s-b", busyRecord)
			c.goes(20 * time.Second)
			before = begins()
			c.says(2, "s-b", questionRecord)
			c.goes(1500 * time.Millisecond)
			if n := c.count("s-a") - before; n != 2 {
				t.Errorf("%d reads had begun soon after the session stopped again, want 2", n)
			}
		})
	}

	t.Run("during a rest", func(t *testing.T) {
		c := newNeeding(t, "/ws:a", "/ws:b")
		c.working("/ws", "s-a", "s-b")
		c.take("s-a", 4*time.Second)
		c.goes(5 * time.Second)
		ended := c.sofar()[0].until
		c.says(2, "s-b", questionRecord)
		c.goes(15 * time.Second)
		if runs := c.sofar(); len(runs) != 2 || runs[1].began.Before(ended.Add(rest)) || runs[1].began.Sub(ended.Add(rest)) > 2*Tick {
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
	c.kotoHeld = func() int { return asks - backs }
	c.working("/ws", "s-a")
	c.stepWith("koto", 3*time.Second)
	c.shows()
	c.Loop.mu.Lock()
	out, forNeeds := c.Loop.koto.out, c.Loop.koto.needs.out
	c.Loop.mu.Unlock()
	if asks != 1 || backs != 1 || out != 0 || forNeeds != 0 {
		t.Fatalf("%d asks and %d taken back, with %d out, %d of them for needs", asks, backs, out, forNeeds)
	}
	c.shows("/ws")
	c.stepWith("koto", 2*Tick)
	if asks != 2 {
		t.Errorf("%d asks with the window back, want 2", asks)
	}
}

// A tree that goes, or whose top is another harness session, has its ask taken
// back while it's still in line.
func TestATreeThatGoesTakesItsAskBack(t *testing.T) {
	for _, row := range []struct {
		name string
		then func(*needing)
	}{
		{"it's no longer listed", func(c *needing) { c.niwa.result = listed("/ws:b") }},
		{"another harness session", func(c *needing) { c.niwa.result.Sessions[0].SessionID = "s-again" }},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := newNeeding(t, "/ws:a", "/ws:b")
			c.niwa.links["/ws"] = nil
			var asks int
			var backs []string
			c.Loop.koto.Needs = func(_ context.Context, a kotorun.Anchor, _ int, _ func(Read[needs.Answer])) func() bool {
				asks++
				return func() bool { backs = append(backs, a.Arg()); return true }
			}
			c.kotoHeld = func() int { return asks - len(backs) }
			c.working("/ws", "s-a", "s-b")
			c.stepWith("koto", 3*time.Second)
			c.niwa.set(func() { row.then(c) })
			c.List(context.Background())
			c.stepWith("koto", Tick)
			c.Loop.mu.Lock()
			defer c.Loop.mu.Unlock()
			if !slices.Equal(backs, []string{"anchor-s-a"}) {
				t.Errorf("%q were taken back, want the ask for a", backs)
			}
		})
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

// A question that waits on another session is in the tree's entry beside the
// needs, with the id of the listed session it waits on. One that moves between
// the person and a session moves with the next answer, and an answer koto left a
// part of the tree out of moves the ones it names and keeps the ones it doesn't.
// One koto lists as settled goes from both, a partial answer's too.
func TestNeedsNameWhomAnotherQuestionWaitsOn(t *testing.T) {
	c := newNeeding(t, "/ws:a", "/ws:b")
	c.working("/ws", "s-a", "s-b")
	one, two := need("report-check", 1, "one", 0), need("report-check", 2, "two", 0)
	to := func(need, addressee string) string { return strings.Replace(need, "person:owner", addressee, 1) }
	settled := func(need string) string {
		return strings.Replace(need, `"kind":"open"`, `"kind":"settled-on-intent"`, 1)
	}
	for _, row := range []struct{ name, tells, want, elsewhere string }{
		{"one for the person and one for a session", asks(one, to(two, "session:anchor-s-b")), "ok: one", "2 session anchor-s-b d-b"},
		{"both for the person", asks(one, two), "ok: one two", ""},
		{"partly read, one named for a session", partly(to(one, "anchor:anchor-s-b")), "ok, unread: two", "1 session anchor-s-b d-b"},
		{"partly read, neither named", partly(), "ok, unread: two", "1 session anchor-s-b d-b"},
		{"a failure", "", "unreadable, read failed: two", "1 session anchor-s-b d-b"},
		{"back to the person", asks(one, two), "ok: one two", ""},
		{"partly read, one named as settled", partly(settled(one)), "ok, unread: two", "1 settled"},
		{"partly read, that one not named", partly(two), "ok, unread: two", "1 settled"},
		{"open again, for a session", partly(to(one, "session:anchor-s-b")), "ok, unread: two", "1 session anchor-s-b d-b"},
		{"for a session, then settled", partly(settled(to(one, "session:anchor-s-b"))), "ok, unread: two", "1 settled"},
		{"partly read, back to the person", partly(one), "ok, unread: two one", ""},
		{"partly read, settled again", partly(settled(one)), "ok, unread: two", "1 settled"},
		{"partly read, open for the person again", partly(one), "ok, unread: two one", ""},
		{"partly read, a need nobody named before", partly(need("report-check", 3, "three", 0)), "ok, unread: two one", ""},
		{"both for the person once more", asks(one, two), "ok: one two", ""},
		{"for a session that isn't listed", asks(one, to(two, "session:anchor-gone")), "ok: one", "2 session anchor-gone "},
		{"for another person", asks(one, to(two, "person:someone")), "ok: one", "2 person someone "},
		{"none", noNeeds, "ok:", ""},
	} {
		c.tell("s-a", row.tells)
		c.goes(8 * time.Second)
		c.wantNeeds(row.name, "d-a", row.want)
		e, _ := c.needsOf("d-a")
		var got []string
		for _, q := range e.Elsewhere {
			got = append(got, strings.Join([]string{q.Identity[len(q.Identity)-1:], q.WaitingOn.Kind, q.WaitingOn.Name, q.WaitingOn.ID}, " "))
		}
		for _, identity := range e.Settled {
			got = append(got, identity[len(identity)-1:]+" settled")
		}
		if s := strings.Join(got, ", "); s != row.elsewhere {
			t.Errorf("%s, the questions that aren't the person's are %q, want %q", row.name, s, row.elsewhere)
		}
	}
}

// Of needs taken over from a tree that joined another, one the new tree's
// partial answer names for a session goes, and one it leaves out stays.
func TestNeedsTakenOverMoveToASession(t *testing.T) {
	one, two := need("report-check", 1, "one", 0), need("report-check", 2, "two", 0)
	c, join := newJoining(t, "/ws:c")
	c.tell("s-b", asks(one, two))
	c.working("/ws", "s-a", "s-b", "s-c")
	c.goes(6 * time.Second)
	c.tell("s-a", partly(strings.Replace(one, "person:owner", "session:anchor-s-c", 1)))
	join()
	c.goes(8 * time.Second)
	forC := func(when, want string) {
		t.Helper()
		c.wantNeeds(when, "d-a", want)
		if e, _ := c.needsOf("d-a"); len(e.Elsewhere) != 1 || e.Elsewhere[0].WaitingOn.ID != "d-c" {
			t.Errorf("%s, the questions for somebody else are %+v, want the one for d-c", when, e.Elsewhere)
		}
	}
	forC("partly read", "ok, unread: two")
	c.tell("s-a", partly())
	c.goes(8 * time.Second)
	forC("partly read, neither named", "ok, unread: two")
	c.tell("s-a", partly(one))
	c.goes(8 * time.Second)
	c.wantNeeds("partly read, back to the person", "d-a", "ok, unread: one two")
	if e, _ := c.needsOf("d-a"); len(e.Elsewhere) != 0 {
		t.Errorf("back to the person, the questions for somebody else are %+v, want none", e.Elsewhere)
	}
}

// A tree that took over nothing but questions that aren't the person's still has
// an answer to keep when its own first read fails.
func TestFailedReadKeepsATakenOverQuestion(t *testing.T) {
	one := need("report-check", 1, "one", 0)
	for _, row := range []struct {
		name, tells        string
		elsewhere, settled int
	}{
		{"for a session", strings.Replace(one, "person:owner", "session:anchor-s-c", 1), 1, 0},
		{"settled", strings.Replace(one, `"kind":"open"`, `"kind":"settled-on-intent"`, 1), 0, 1},
	} {
		c, join := newJoining(t, "/ws:c")
		c.tell("s-b", asks(row.tells))
		c.working("/ws", "s-a", "s-b", "s-c")
		c.goes(6 * time.Second)
		c.tell("s-a", "")
		join()
		c.goes(8 * time.Second)
		e, _ := c.needsOf("d-a")
		if !e.ReadFailed || len(e.Elsewhere) != row.elsewhere || len(e.Settled) != row.settled {
			t.Errorf("%s, after a failed read, read_failed is %t, elsewhere %+v and settled %q, want the one kept", row.name, e.ReadFailed, e.Elsewhere, e.Settled)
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

	// A window that's back within the 30 seconds finds an answer that's old
	// already. It isn't slow until the read asked for then is late.
	c = newNeeding(t, "/ws:a")
	c.tell("s-a", asks(need("report-check", 1, "one", 0)))
	c.working("/ws", "s-a")
	c.goes(6 * time.Second)
	c.shows()
	c.goes(25 * time.Second)
	c.take("s-a", 10*time.Second)
	c.shows("/ws")
	c.goes(3*time.Second - Tick)
	c.wantNeeds("with an old answer and the next read just asked for", "d-a", "ok: one")
	c.goes(3 * Tick)
	c.wantNeeds("with that read late", "d-a", "ok, slow: one")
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
	// An answer told by hand has the reads that are due start, the new session's too.
	c.take("s-again", forever)
	c.tell("s-again", asks(need("report-check", 14, "its own", 0)))
	c.niwa.set(func() { c.niwa.result.Sessions[0].SessionID = "s-again" })
	c.List(context.Background())
	c.settleHeld()
	c.wantNeeds("with another harness session in the entry", "d-a", "reading:")
	tell(13, "of the one before")
	c.wantNeeds("told of the harness session before", "d-a", "reading:")
	c.settleHeld()
	c.ends(func(*needsRun) bool { return true })
	c.wantNeeds("once its own read answered", "d-a", "ok: its own")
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
	before := c.commits()
	c.List(context.Background())
	c.settleHeld()
	if made := c.commits() - before; made != 1 {
		t.Errorf("%d commits, want 1", made)
	}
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

// newJoining has a and b, sessions no window's word yet says anything of, each top
// a tree, as they do before niwa's word that a started b. join brings that. b has
// a need, and a's read finds it once b is under a.
func newJoining(t *testing.T, others ...string) (c *needing, join func()) {
	t.Helper()
	c = newNeeding(t, append([]string{"/ws:a", "/ws:b"}, others...)...)
	c.niwa.links["/ws"] = []string{"s-b", "s-a"}
	c.niwa.broken["/ws"] = true
	c.tell("s-b", asks(need("report-check", 1, "b's", 0)))
	return c, func() {
		c.niwa.set(func() { c.niwa.broken["/ws"] = false })
		if _, read, ok := c.Lineage(context.Background(), "/ws"); !read || !ok {
			t.Error("the lineage can't be read")
		}
	}
}

// When a tree joins another, its entry goes in the commit in which the other's
// says that it's being read, with the needs that has itself and those the entry
// that goes had. It says so until a read that began since has answered. A failed or
// a partial answer keeps the needs of both, and the first whole one has the last
// word.
func TestATreeJoinsAnother(t *testing.T) {
	mine, theirs := need("report-check", 2, "a's", 0), need("report-check", 1, "b's", 0)
	for _, row := range []struct {
		name                         string
		before                       []string // a's answers
		first, joined, after, atLast string
	}{
		{"it had none", []string{noNeeds}, "ok:", "reading: b's", asks(theirs), "ok: b's"},
		{"it had one", []string{asks(mine)}, "ok: a's", "reading: a's b's", asks(mine, theirs), "ok: a's b's"},
		{"it had the same one", []string{asks(theirs)}, "ok: b's", "reading: b's", partly(), "ok, unread: b's"},
		{"it had failed", []string{""}, "unreadable:", "reading: b's", asks(theirs), "ok: b's"},
		{"it had failed since", []string{asks(mine), ""}, "unreadable, read failed: a's", "reading, read failed: a's b's", asks(mine, theirs), "ok: a's b's"},
		{"it fails after", []string{asks(mine)}, "ok: a's", "reading: a's b's", "", "unreadable, read failed: a's b's"},
		{"it had failed and does after", []string{""}, "unreadable:", "reading: b's", "", "unreadable, read failed: b's"},
		{"partly read after, with the need", []string{noNeeds}, "ok:", "reading: b's", partly(theirs), "ok, unread: b's"},
		{"partly read after, without the need", []string{asks(mine)}, "ok: a's", "reading: a's b's", partly(mine), "ok, unread: a's b's"},
		{"partly read after it had failed", []string{""}, "unreadable:", "reading: b's", partly(mine), "ok, unread: a's b's"},
		{"the need has an answer by then", []string{asks(mine)}, "ok: a's", "reading: a's b's", asks(mine), "ok: a's"},
	} {
		t.Run(row.name, func(t *testing.T) {
			c, join := newJoining(t)
			c.tell("s-a", row.before[0])
			c.working("/ws", "s-a", "s-b")
			for _, tells := range row.before {
				c.tell("s-a", tells)
				c.goes(7 * time.Second)
			}
			c.wantNeeds("at first", "d-a", row.first)
			c.wantNeeds("at first", "d-b", "ok: b's")
			r := c.store.Reader(store.Interest{Windows: []store.Window{{Workspace: "/ws"}}})
			change(t, r)
			before, commits := c.count("s-a"), c.commits()
			c.tell("s-a", row.after)
			join()
			c.wantNeeds("with b under it", "d-a", row.joined)
			c.wantNeeds("with b under a", "d-b", "none")
			if made := c.commits() - commits; made != 1 {
				t.Errorf("%d commits, want 1", made)
			}
			if keys := change(t, r); !slices.Contains(keys, store.NeedsKey("d-a")) || !slices.Contains(keys, store.NeedsKey("d-b")) {
				t.Errorf("%q changed together, want both trees' needs among them", keys)
			}
			c.goes(2 * Tick)
			if n := c.count("s-a") - before; n != 1 {
				t.Errorf("a was read %d times right after, want once", n)
			}
			c.wantNeeds("once it was read again", "d-a", row.atLast)
			c.tell("s-a", noNeeds)
			c.goes(15 * time.Second)
			c.wantNeeds("after a whole answer without needs", "d-a", "ok:")
		})
	}
}

// A read of the tree that began before another joined it says nothing of that
// one's needs, whether it answers before a read that began since or after it, and
// with the clock set back meanwhile too.
func TestAReadFromBeforeATreeJoined(t *testing.T) {
	for _, by := range []time.Duration{0, -time.Hour} {
		t.Run(fmt.Sprintf("the older one answers first, the clock set by %s", by), func(t *testing.T) {
			c, join := newJoining(t)
			c.working("/ws", "s-a", "s-b")
			c.goes(4 * time.Second)
			c.take("s-a", 2*time.Second)
			before := c.count("s-a")
			for c.count("s-a") == before {
				c.goes(Tick)
			}
			c.sets(by)
			c.goes(Tick)
			c.tell("s-a", asks(need("report-check", 1, "b's", 0)))
			join()
			c.goes(2 * time.Second)
			if n := c.count("s-a") - before; n != 2 {
				t.Errorf("%d reads began, want one more once the older one answered", n-1)
			}
			c.wantNeeds("with the older one's answer", "d-a", "reading: b's")
			c.goes(2*time.Second + Tick)
			c.wantNeeds("with the newer one's", "d-a", "ok: b's")
		})
	}

	t.Run("the newer one answers first", func(t *testing.T) {
		c, join := newJoining(t)
		c.working("/ws", "s-a", "s-b")
		c.goes(4 * time.Second)
		began := c.now()
		c.jump(time.Millisecond)
		join()
		c.Loop.mu.Lock()
		tree := c.Loop.koto.needs.trees["d-a"]
		c.Loop.mu.Unlock()
		tell := func(number int, began time.Time, tells string) {
			c.Loop.mu.Lock()
			defer c.Loop.mu.Unlock()
			c.Loop.koto.needs.out++
			c.Loop.koto.out++
			c.tookNeeds(tree, Read[needs.Answer]{Number: number, Began: began, Ended: c.now(), Answer: needs.Run(context.Background(), needsText(tells), tree.anchor)})
		}
		c.jump(time.Millisecond)
		tell(102, c.now(), asks(need("report-check", 1, "b's", 0)))
		c.wantNeeds("with the newer one's answer", "d-a", "ok: b's")
		tell(101, began, noNeeds)
		c.wantNeeds("with the older one's after it", "d-a", "ok: b's")
	})
}

// The read of a tree that another joined comes before those of the trees in line,
// and adds none: however often trees join, there's at most one read more than the
// page has.
func TestAJoinBringsTheReadForward(t *testing.T) {
	var others, ids []string
	for i := range 9 {
		others = append(others, fmt.Sprintf("/ws:t%d", i))
		ids = append(ids, fmt.Sprintf("s-t%d", i))
	}
	c, join := newJoining(t, others...)
	for _, s := range append(ids, "s-a", "s-b") {
		c.take(s, 2*time.Second)
	}
	c.working("/ws", append([]string{"s-a", "s-b"}, ids...)...)
	for c.count("s-a") < 3 {
		c.goes(Tick)
	}
	c.goes(2 * time.Second) // Its read has ended, and eight others go before the next.
	before := c.count("s-a")
	c.tell("s-a", asks(need("report-check", 1, "b's", 0)))
	join()
	c.goes(4*time.Second + 2*Tick)
	c.wantNeeds("after two reads' time", "d-a", "ok: b's")
	if n := c.count("s-a") - before; n != 1 {
		t.Errorf("a was read %d times, want once", n)
	}

	const long = 10 * time.Minute
	c, join = newJoining(t)
	c.working("/ws", "s-a", "s-b")
	c.goes(time.Second)
	start, was := c.now(), c.count("s-a")
	for c.now().Sub(start) < long {
		c.niwa.set(func() { c.niwa.links["/ws"] = []string{"s-b", "s-a"} })
		join()
		c.goes(time.Second)
		c.niwa.set(func() { c.niwa.links["/ws"] = nil })
		join()
		c.goes(2 * time.Second)
	}
	if n, most := c.count("s-a")-was, pageCycles(c.now().Sub(start), 0)+1; n > most {
		t.Errorf("with a tree that joins it every 3 seconds it was read %d times, want %d at most", n, most)
	}
}

// An answer about a tree that no longer stands has no wait read, however much it
// changed.
func TestAnAnswerForATreeThatWentSetsNothingOff(t *testing.T) {
	c := newNeeding(t, "/ws:a", "/ws:b")
	c.says(1, "s-a", busyRecord)
	c.says(2, "s-b", questionRecord)
	c.jump(time.Minute)
	c.shows("/ws")
	c.goes(5 * time.Second)
	c.Loop.mu.Lock()
	tree := c.Loop.koto.needs.trees["d-a"]
	c.Loop.mu.Unlock()
	res := listed("/ws:b")
	res.Sessions[0].Exists = "yes"
	c.niwa.set(func() { c.niwa.result = res })
	c.List(context.Background())
	c.goes(3 * time.Second)
	before := c.reads(waitRead, "s-b")
	c.Loop.mu.Lock()
	c.Loop.koto.needs.out++
	c.Loop.koto.out++
	answer := needs.Run(context.Background(), needsText(asks(need("report-check", 1, "one", 0))), tree.anchor)
	c.tookNeeds(tree, Read[needs.Answer]{Number: 100, Began: c.now(), Ended: c.now(), Answer: answer})
	c.Loop.mu.Unlock()
	c.goes(3 * time.Second)
	if n := c.reads(waitRead, "s-b") - before; n != 0 {
		t.Errorf("b's wait was read %d times for it", n)
	}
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
	for range 8 {
		c.tick()
		c.until("the looks to end", func() bool {
			c.Loop.mu.Lock()
			defer c.Loop.mu.Unlock()
			for _, p := range c.places {
				if p.busy {
					return false
				}
			}
			return true
		})
	}
	c.Loop.mu.Lock()
	looked := len(c.lastLook.sessions)
	c.Loop.mu.Unlock()
	if looked != 2 {
		t.Fatalf("%d sessions were looked at, want both", looked)
	}
	tops("with the lineage not read", "[]")
	c.niwa.set(func() { c.niwa.treeGate = nil })
	close(gate)
	c.settle()
	c.goes(2 * time.Second)
	tops("with the lineage read", "[d-a]")
	c.niwa.set(func() { c.niwa.broken["/ws"] = true })
	c.Lineage(context.Background(), "/ws") // Has it read again.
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

// A clock that was set back or forward while koto rests, or a machine that slept
// then, neither keeps a tree from being read once the rest is over nor has it asked
// for again and again until then.
func TestNeedsWithTheClockSet(t *testing.T) {
	for _, by := range []time.Duration{-24 * time.Hour, 24 * time.Hour} {
		for _, stops := range []bool{false, true} {
			t.Run(fmt.Sprintf("by %s, a session stopped %v", by, stops), func(t *testing.T) {
				c := newNeeding(t, "/ws:a", "/ws:b", "/ws:c")
				c.take("s-a", 4*time.Second)
				c.working("/ws", "s-a", "s-b", "s-c")
				c.goes(time.Second)
				if stops {
					c.says(2, "s-b", questionRecord) // This has another read follow the slow one.
				}
				c.goes(4 * time.Second)
				rested := c.sofar()[0].until.Add(rest)
				c.take("s-a", 0)
				c.sets(by)
				c.tell("s-a", asks(need("report-check", 1, "one", 0)))
				before := c.asksMade()
				c.goes(rested.Sub(c.runsOn()) - Tick)
				if n := c.asksMade() - before; n > 1 {
					t.Errorf("%d asks while koto rested, want 1 at most", n)
				}
				if n := c.count("s-a"); n != 1 {
					t.Errorf("koto ran %d times by the end of its rest, want once", n)
				}
				c.goes(3 * Tick)
				c.wantNeeds("after the rest", "d-a", "ok: one")
			})
		}
	}

	// The ask that was told the old answer again wasn't a read, so it doesn't take
	// away the one that a stop brings forward.
	c := newNeeding(t, "/ws:a", "/ws:b", "/ws:c")
	c.take("s-a", 4*time.Second)
	c.working("/ws", "s-a", "s-b", "s-c")
	c.goes(time.Second)
	c.says(2, "s-b", questionRecord)
	c.goes(10 * time.Second)
	c.take("s-a", 0)
	c.sets(24 * time.Hour)
	for c.count("s-a") == 1 {
		c.goes(Tick)
	}
	c.says(3, "s-c", questionRecord)
	c.goes(time.Second + 2*Tick)
	if n := c.count("s-a"); n != 3 {
		t.Errorf("%d reads after a session stopped again, want 3", n)
	}
}
