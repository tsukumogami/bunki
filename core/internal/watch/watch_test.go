package watch

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// niwa answers listings and lineage reads for a test. A read takes what niwa
// holds as it begins, waits at the gate when there's one, whatever its context
// says, and then answers.
type niwa struct {
	mu       sync.Mutex
	result   tasks.SourceResult
	links    map[string][]string // pairs of child and parent sessions, by root
	broken   map[string]bool     // the roots whose lineage can't be read
	gate     chan struct{}
	treeGate chan struct{}
	entered  chan struct{}
	lists    int
	trees    map[string]int

	// running is how many listings are under way, and most the most there
	// have been.
	running, most int

	// held is how many listings wait at each gate. One that hold's function has
	// opened counts no longer, though its listings have yet to run again.
	held map[chan struct{}]int
}

func (n *niwa) list(context.Context, tasks.Roots) tasks.SourceResult {
	n.mu.Lock()
	n.lists++
	n.running++
	n.most = max(n.most, n.running)
	gate, res := n.gate, n.result
	if gate != nil {
		n.held[gate]++
	}
	n.mu.Unlock()
	if gate != nil {
		n.entered <- struct{}{}
		<-gate
		n.set(func() {
			if n.held[gate] > 0 {
				n.held[gate]--
			}
		})
	}
	n.set(func() { n.running-- })
	return res
}

func (n *niwa) lineage(_ context.Context, root string) (niwarun.Result, error) {
	n.mu.Lock()
	n.trees[root]++
	gate := n.treeGate
	links, broken := n.links[root], n.broken[root]
	n.mu.Unlock()
	if gate != nil {
		n.entered <- struct{}{}
		<-gate
	}
	if broken {
		return niwarun.Result{ExitCode: 1}, nil
	}
	var entries []string
	for i := 0; i+1 < len(links); i += 2 {
		entries = append(entries, `{"session_id":"`+links[i]+`","written_at":"2026-01-02T03:04:05Z","parent_session":{"id":"`+links[i+1]+`"}}`)
	}
	return niwarun.Result{Stdout: []byte(`{"schema":"niwa.lineage.list/v1","entries":[` + strings.Join(entries, ",") + `]}`)}, nil
}

func (n *niwa) set(change func()) {
	n.mu.Lock()
	defer n.mu.Unlock()
	change()
}

func (n *niwa) counts(root string) (lists, trees int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.lists, n.trees[root]
}

// hold has every later listing wait until the returned function is called.
func (n *niwa) hold() func() {
	gate := make(chan struct{})
	n.set(func() { n.gate = gate })
	return sync.OnceFunc(func() {
		n.set(func() {
			n.gate = nil
			delete(n.held, gate)
		})
		close(gate)
	})
}

// listed is what niwa answers for these sessions, each written root:id, with
// every root's workspace named.
func listed(sessions ...string) tasks.SourceResult {
	res := tasks.SourceResult{Mode: tasks.ModeListing}
	for _, s := range sessions {
		root, id, _ := strings.Cut(s, ":")
		w := tasks.Workspace{Root: root, State: tasks.WorkspaceOK}
		if !slices.Contains(res.Workspaces, w) {
			res.Workspaces = append(res.Workspaces, w)
		}
		if id != "" {
			res.Sessions = append(res.Sessions, tasks.Session{
				DispatchID: "d-" + id, SessionID: "s-" + id, SessionName: id,
				InstancePath: filepath.Join(root, "inst"), WorkspaceRoot: root, Agent: "claude",
			})
		}
	}
	return res
}

func failing(why string) tasks.SourceResult {
	return tasks.SourceResult{Mode: tasks.ModeListing, Unread: true, Problems: []tasks.Problem{{Subject: "niwa", Error: why}}}
}

// clocked is a Loop on a clock the test moves.
type clocked struct {
	*Loop
	t     *testing.T
	niwa  *niwa
	store *store.Store
	mu    sync.Mutex
	at    time.Time

	// kotoHeld is how many of koto's reads the test holds up now. Without it
	// there are none.
	kotoHeld func() int
}

func newClocked(t *testing.T, res tasks.SourceResult, roots ...string) *clocked {
	t.Helper()
	c := &clocked{
		t:     t,
		store: store.New(),
		at:    time.Now(),
		niwa: &niwa{result: res, entered: make(chan struct{}, 100), links: map[string][]string{},
			broken: map[string]bool{}, trees: map[string]int{}, held: map[chan struct{}]int{}},
	}
	c.Loop = New(Config{Roots: roots, List: c.niwa.list, Store: c.store, Now: c.now})
	return c
}

func (c *clocked) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *clocked) jump(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

// settle waits until every niwa read and look has come back, or for as long
// as the test holds one up.
func (c *clocked) settle() {
	c.t.Helper()
	c.until("the reads and looks to end", func() bool {
		c.Loop.mu.Lock()
		defer c.Loop.mu.Unlock()
		if c.list.running != nil || c.koto.out > 0 {
			return false
		}
		for _, t := range c.trees {
			if t.run.running != nil {
				return false
			}
		}
		for _, p := range c.places {
			if p.busy {
				return false
			}
		}
		return true
	})
}

// patience is how long a test waits, on the machine's own clock, for something
// that has to happen.
const patience = 10 * time.Second

func (c *clocked) until(what string, ok func() bool) {
	c.t.Helper()
	for deadline := time.Now().Add(patience); !ok(); time.Sleep(50 * time.Microsecond) {
		if time.Now().After(deadline) {
			c.t.Fatalf("waited over %v for %s", patience, what)
		}
	}
}

// step ticks, a tick at a time, until d has passed. Each tick's reads and looks
// end before the next, but for the listing when the test holds that up.
func (c *clocked) step(d time.Duration, held bool) {
	c.t.Helper()
	if held {
		c.stepWith("niwa", d)
		return
	}
	for ; d > 0; d -= Tick {
		c.tick()
		c.settle()
		c.jump(Tick)
	}
}

// stepWith is step while niwa's listing, the harness, koto or koto's folder
// hangs. Before the clock moves on, each tick's reads have ended and been taken
// in, but for those the test holds up, and those are held up already. So are its
// looks, but for the one that hangs. A test that went on earlier would be about
// how fast the machine is: what a read's answer leads to might not have begun,
// and the clock could make late what only had yet to run.
func (c *clocked) stepWith(hung string, d time.Duration) {
	c.t.Helper()
	for ; d > 0; d -= Tick {
		c.tick()
		c.until("everything but "+hung, func() bool {
			c.Loop.mu.Lock()
			defer c.Loop.mu.Unlock()
			for root, p := range c.places {
				if p.busy && (root != harness || hung != "the harness") && (root != kotoPlace || hung != "koto's folder") {
					return false
				}
			}
			for _, t := range c.trees {
				if t.run.running != nil {
					return false
				}
			}
			// With the Loop's lock held no read starts, so as many held up as
			// are out means that every one is.
			held := 0
			if c.kotoHeld != nil {
				held = c.kotoHeld()
			}
			if c.koto.out != held {
				return false
			}
			if c.list.running == nil {
				return true
			}
			c.niwa.mu.Lock()
			defer c.niwa.mu.Unlock()
			listings := 0
			for _, n := range c.niwa.held {
				listings += n
			}
			return hung == "niwa" && c.list.running.started && c.list.out == listings
		})
		c.jump(Tick)
	}
}

func (c *clocked) listEntry() store.List {
	c.t.Helper()
	v, ok := c.store.Get(store.ListKey)
	if !ok {
		c.t.Fatal("the store holds no list")
	}
	return v.(store.List)
}

func (c *clocked) wantSessions(when string, ids ...string) {
	c.t.Helper()
	got := slices.Clone(c.listEntry().Sessions)
	slices.Sort(got)
	if !slices.Equal(got, ids) {
		c.t.Errorf("%s, the store lists %q, want %q", when, got, ids)
	}
	for _, id := range ids {
		if _, ok := c.store.Get(store.SessionKey(id)); !ok {
			c.t.Errorf("%s, the store has no entry for %s", when, id)
		}
	}
}

// While nothing changes niwa isn't run: an idle hour has the start's listing and
// lineage read, and no other.
func TestIdle(t *testing.T) {
	root := workspace(t)
	c := newClocked(t, listed(root+":a"))
	c.SetLineage(c.niwa.lineage)
	c.step(time.Hour, false)
	if lists, trees := c.niwa.counts(root); lists != 1 || trees != 1 {
		t.Errorf("an idle hour ran %d listings and %d lineage reads, want 1 of each", lists, trees)
	}
}

// A clock set, or a machine that slept, has the sessions listed at once.
func TestClockJump(t *testing.T) {
	for _, by := range []time.Duration{time.Hour, 6 * time.Second, -6 * time.Second, -time.Hour} {
		root := workspace(t)
		c := newClocked(t, listed(root+":a"))
		c.SetLineage(c.niwa.lineage)
		c.step(10*time.Second, false)
		c.jump(by)
		c.tick()
		c.settle()
		if lists, trees := c.niwa.counts(root); lists != 2 || trees != 2 {
			t.Errorf("after a jump of %s, %d listings and %d lineage reads ran in all, want 2 of each", by, lists, trees)
		}
	}
}

// A workspace made has the sessions listed at once, once for each make.
func TestMakeEnds(t *testing.T) {
	made := ""
	c := newClocked(t, listed("/ws:a"))
	c.cfg.Made = func() string { return made }
	for i, m := range []string{"one finished", "", "two finished"} {
		c.step(10*time.Second, false)
		made = m
		c.step(10*time.Second, false)
		want := []int{2, 2, 3}[i]
		if lists, _ := c.niwa.counts(""); lists != want {
			t.Errorf("after the last make reads %q, %d listings ran, want %d", m, lists, want)
		}
	}
}

// Ending the Loop's life ends its reads, and WaitReads waits for them.
func TestLifeEnds(t *testing.T) {
	c := newClocked(t, listed("/ws:a"))
	began, ended := make(chan struct{}), make(chan struct{})
	c.cfg.List = func(ctx context.Context, _ tasks.Roots) tasks.SourceResult {
		close(began)
		<-ctx.Done()
		time.Sleep(50 * time.Millisecond)
		close(ended)
		return failing("niwa was stopped")
	}
	life, end := context.WithCancel(context.Background())
	c.SetLife(life)
	c.tick()
	<-began
	end()
	if !c.WaitReads(context.Background()) {
		t.Fatal("WaitReads gave up")
	}
	select {
	case <-ended:
	default:
		t.Fatal("WaitReads returned while a read was under way")
	}
}

// A read that doesn't end can't hold the shutdown past the wait's own context,
// and one counted in while a wait is under way is waited for too.
func TestWaitStopsAtItsLimit(t *testing.T) {
	var r counter
	r.begin()
	waited := make(chan bool, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	go func() { waited <- r.wait(ctx) }()
	time.Sleep(50 * time.Millisecond)
	r.begin()
	r.end()
	select {
	case ok := <-waited:
		if ok {
			t.Fatal("the wait said every read ended while one was still in flight")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the wait ran past its context")
	}
	r.end()
	if !r.wait(context.Background()) {
		t.Fatal("the wait gave up with nothing in flight")
	}
}
