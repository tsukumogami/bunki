// Package watch notices what changes about the sessions niwa lists and puts it
// in the store. One Loop looks at files once a second and at the records of open
// conversations four times a second. It runs niwa when it's asked to, on a sign
// that it could answer differently, or to try again what couldn't be read. While
// nothing changes it runs no niwa. It runs koto for what the stopped sessions some
// window shows wait for, and for their modes: on a sign, and by the clock to try a
// failed read again and to read a mode once as a lease of bunki's ends (koto.go).
// While a window shows a workspace it asks for the needs of the trees there every
// five to seven seconds (needs.go). What those who raised one wait for it has koto
// read on a sign, and by the clock only to try a failed read again, as for a
// stopped session (raisers.go). While a window has a session open it asks for that
// session's workflow steps every five seconds (steps.go). It reads the
// conversations some window has open and the closing messages of the stopped
// sessions one shows (talk.go). What windows show it's told feed by feed (open.go).
//
// The Loop also answers bunki-core's own lookups of a session. ForAct and
// BySession find one the last listing had at once, so a niwa that hangs doesn't
// hold them up. AwaitSession goes on looking for one niwa hasn't listed yet.
// Everything that needs a listing, the page's requests included,
// gets it from the Loop's one runner.
//
// The Loop's lock is held for as long as it takes to compare and commit what's
// in memory, never while a file is looked at, niwa or koto runs or a session is
// marked.
// Only four locks are taken under it, and none of them takes another: the
// store's, the run counter's, that of the reads shared with the page's routes,
// which is taken to ask for a read of needs or steps and to take an ask back, and
// that of the reader of what asks say, which is taken to put a need's content in
// its entry. The shared reads and that reader tell the Loop of an answer with
// their own lock free.
package watch

import (
	"context"
	"io/fs"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/spelling"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// The Loop's times.
const (
	// Tick is how often the Loop compares what it knows, the last make
	// included, and looks at the records of open conversations and for stops.
	// It looks at all other files every lookEvery ticks.
	Tick      = 250 * time.Millisecond
	lookEvery = 4

	// signGap is the least time between the end of a niwa read and the start
	// of the next one that only a sign asks for.
	signGap = 2 * time.Second

	// retryGap is how long after a listing failed it's tried again.
	retryGap = 5 * time.Second

	// idleGap is how long after a listing ended it's run again with no sign
	// while a change could go unseen (unsighted). It's also how long after a
	// lineage read, a conversation's or a closing message's failed it's tried
	// again.
	idleGap = time.Minute

	// limit is how long a listing or a look may take before what it was for
	// is said to be out of date. The reason tick gives names it in words. A
	// koto read still out after it has failed: koto has a shorter time limit of
	// its own, so that's one that outlived it. A conversation's read still out
	// after it gives its slot back.
	limit = 10 * time.Second

	// jump is the least difference between two ticks that means the clock was
	// set, or the machine slept.
	jump = 5 * time.Second
)

// maxThrown is how many runs in a row may be thrown away for beginning too
// early. The next one stands, or a steady run of sends would keep the list from
// ever being read; what bunki did since then still holds over it, and another
// run follows. koto's reads go by it too, for a log that moves all the time.
const maxThrown = 2

// maxStuck is how many listings, lineage reads of one workspace, or reads of one
// session's record may be under way with the Loop no longer waiting for them.
// Past it no other of that kind is run, so a volume that doesn't answer for a
// night can't use up the machine's processes and threads, a retry at a time.
const maxStuck = 4

// Config is what a Loop is made from.
type Config struct {
	// Roots are the workspaces the Loop is held to; with none, it takes in
	// every workspace niwa lists.
	Roots []string

	// List asks niwa which sessions there are.
	List func(ctx context.Context, roots tasks.Roots) tasks.SourceResult

	// Store takes what the Loop finds.
	Store *store.Store

	// Now is the time of day. Made is what tells one ended workspace make
	// from the next, empty for none.
	Now  func() time.Time
	Made func() string
}

// Loop keeps the store's list, sessions and lineage right.
type Loop struct {
	// HarnessHome is the harness's folder, empty when it isn't known. It's set
	// before Run, and only the ticks read it.
	HarnessHome string

	// NiwaConfig is niwa's own configuration file, empty when its place isn't
	// known. It's set before Run, and only the ticks read it.
	NiwaConfig string

	// Folders settles the spelling of Config.Roots. It's set before Run; nil
	// remembers nowhere a root led before.
	Folders *spelling.Settler

	// Status is how the Loop marks sessions, nil for one that doesn't. It's
	// set before Run.
	Status *Status

	// Talks is how the Loop reads conversations, nil for one that doesn't.
	// It's set before Run and SetFeed.
	Talks *Talks

	// Only tests set these, before a read they bear on. LineageLimit is how
	// long a lineage read may take, the constant of that name unless a test
	// shortens it, and GlanceWait how long a lease renewal waits for a look,
	// glanceWait unless a test sets it. kotoTimeout is how long a koto run may take,
	// kotorun.Timeout unless a test sets it. Joined and LineageJoined are called each
	// time someone joins a read under way.
	LineageLimit  time.Duration
	GlanceWait    time.Duration
	kotoTimeout   time.Duration
	Joined        func()
	LineageJoined func()

	cfg  Config
	look func(path string) (fs.FileInfo, error)

	// life is what niwa and koto run under, and open conversations are read
	// under. A closing message's read isn't told when it ends.
	// reads counts the runs of niwa, and koto's for waits and modes, under way.
	// The reads of needs and steps aren't counted: the page's routes share them,
	// and whoever made them waits for them (Koto.Needs).
	life  context.Context
	reads counter

	readLineage func(ctx context.Context, root string) (niwarun.Result, error)
	slots       chan struct{}

	// gathering is held while marks and bunki's own facts are worked out and
	// published, so that older ones never replace newer. It's taken before mu.
	gathering sync.Mutex

	// mu guards everything below, the runners' fields included.
	mu    sync.Mutex
	ticks int
	last  time.Time // of the last tick
	made  string

	list  *runner[Listing]
	known known
	trees map[string]*tree

	places map[string]*place

	// records are the harness sessions its status records name, with when the
	// record was written that first did, and foreign the ones of them that
	// have had their listing and aren't niwa's. missed are the ids a loop
	// looked for and missed.
	records map[string]time.Time
	foreign map[string]bool
	missed  map[string]bool

	// waiters are the lookups of AwaitSession under way. stood is closed, and
	// another put in its place, when a listing that worked stands.
	waiters map[*waiter]struct{}
	stood   chan struct{}

	// lastLook is the last look at the harness's records that came back, and
	// statuses, by the page's id, and own are what was last worked out from
	// one. They're kept here and not only in the entries, so an entry a
	// listing writes again has them too.
	lastLook harnessLook
	statuses map[string]status
	own      Own

	// phases are how each entry's session was last found, by the page's id: two
	// entries can name one session, and their marks can differ. left is when a
	// harness session last left a request, a question or a dialog. holds are the
	// stops that aren't shown whole, by the page's id, and opened is set when one
	// was just found.
	phases map[string]phase
	left   map[string]time.Time
	holds  map[string]*hold
	opened bool

	// ran are the harness sessions a process had a status record for at the last
	// look that could read them. doubted are the listed entries, by id, with an
	// answer of niwa's that didn't go with their job state at that look, and which
	// have had a listing for that answer.
	ran     map[string]bool
	doubted map[string]string

	opens  opens
	koto   kotoState
	talks  talks
	placed placed

	// put are the keys the Loop has in the store.
	put map[store.Key]bool
}

// New makes a Loop, and tells the store it waits for niwa.
func New(cfg Config) *Loop {
	l := &Loop{
		LineageLimit: LineageLimit,
		GlanceWait:   glanceWait,
		kotoTimeout:  kotorun.Timeout,
		cfg:          cfg,
		look:         fsread.Lstat,
		life:         context.Background(),
		slots:        make(chan struct{}, LineageSlots),
		trees:        map[string]*tree{},
		places:       map[string]*place{},
		foreign:      map[string]bool{},
		missed:       map[string]bool{},
		waiters:      map[*waiter]struct{}{},
		stood:        make(chan struct{}),
		put:          map[store.Key]bool{},
		left:         map[string]time.Time{},
		holds:        map[string]*hold{},
	}
	l.list = &runner[Listing]{l: l, read: l.readList, failed: unread, took: l.tookList, retry: retryGap, joined: func() {
		if l.Joined != nil {
			l.Joined()
		}
	}}
	l.known.clear()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.publish()
	return l
}

// SetLife has every niwa and koto read end when ctx does, and tells the reads of
// open conversations to. A closing message's read isn't told, and WaitReads
// waits for neither.
func (l *Loop) SetLife(ctx context.Context) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.life = ctx
}

// WaitReads waits until no niwa read, and no koto read of a wait or a mode, is
// under way, true, or ctx ends, false. It doesn't wait for the reads of needs and
// steps, which are for whoever made them to end (Koto.Needs).
func (l *Loop) WaitReads(ctx context.Context) bool { return l.reads.wait(ctx) }

// Run ticks until ctx ends. A look that hangs doesn't hold up its return; the
// niwa reads it leaves, and koto's of waits and modes, are WaitReads's to wait for.
func (l *Loop) Run(ctx context.Context) {
	t := time.NewTicker(Tick)
	defer t.Stop()
	for {
		l.tick()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// now is the time of day, without the reading that stands still while the
// machine sleeps.
func (l *Loop) now() time.Time { return l.cfg.Now().Round(0) }

// tick starts what's due.
func (l *Loop) tick() {
	made := ""
	if l.cfg.Made != nil {
		made = l.cfg.Made()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	looks := l.ticks%lookEvery == 0
	if l.ticks > 0 {
		if since := now.Sub(l.last); since > jump || since < -jump {
			l.list.signed = true
			for _, t := range l.trees {
				t.run.signed = true
			}
			looks = true
			// What was under way hasn't been for all that time. The run
			// looks as if it began now, so what was written since it did
			// begin would pass for known: signed, set above, has another
			// run follow it.
			if cur := l.list.running; cur != nil {
				cur.at = now
			}
			for _, p := range l.places {
				p.out = now
			}
			l.opensJumped(now)
			l.holdsJumped(now)
			l.kotoJumped(now)
			l.talksJumped(now)
		}
		if made != "" && made != l.made {
			l.list.overtake()
		}
	}
	l.ticks++
	l.last, l.made = now, made
	l.placed.forget(now)

	if cur := l.list.running; cur != nil && now.Sub(cur.at) >= limit {
		l.list.giveUp("niwa didn't answer in 10 seconds")
	}
	l.askForWaiters(now)
	if l.list.due(now) || l.list.idle(now) && l.unsighted() {
		l.list.start(false)
	}
	if l.readLineage != nil {
		for root := range l.known.roots {
			if t := l.tree(root); t.run.due(now) {
				t.run.start(false)
			}
		}
	}
	if looks {
		l.lookAll(now)
	} else {
		l.lookStops(now)
	}
	l.expireOpens(now)
	l.askKoto(now)
	l.lookTalks(now, looks)
	l.showLate(now)
}

// runner runs one kind of niwa read, at most one at a time, for whoever asks.
// The Loop's lock guards its fields.
type runner[T any] struct {
	l *Loop

	// read runs niwa, and says why when there's no answer. failed is what a
	// run that never came back gives those who wait for it. took is told of
	// each run that stands, with the Loop's lock held.
	read   func(ctx context.Context) (answer T, reason string)
	failed func(reason string) T
	took   func(*run[T])
	joined func()

	// retry is how soon after a failure to run again. A sign doesn't wait for
	// it when signsFirst is set. The listing leaves that unset: its retry is a
	// few seconds, and a niwa that keeps failing isn't asked more often for signs.
	retry      time.Duration
	signsFirst bool

	// acts counts what bunki did that a run begun before can't know of.
	acts int

	// signed is set when something moved since the last run began.
	signed bool

	// count numbers the runs, and thrown is how many of the last ones in a
	// row were thrown away.
	count  int
	thrown int

	// running is the run under way, last the last one that stood, and ended
	// when. leaving is the last run told to end before it had, and out is how
	// many reads haven't come back.
	running *run[T]
	last    *run[T]
	ended   time.Time
	leaving *run[T]
	out     int
}

// run is one niwa read. The Loop's lock guards its fields until done is closed,
// and nothing changes after.
type run[T any] struct {
	n int

	// began is the runner's acts, and at the time, when niwa was started.
	// Until then started is false, and an act takes nothing from the run.
	began   int
	at      time.Time
	started bool

	// miss is set when someone who missed a session asked for the run.
	miss bool

	// thrown is set when bunki did something the run can't know of. Nobody
	// goes by its answer.
	thrown bool

	cancel context.CancelFunc

	// told is when the run was told to end, on the machine's own clock.
	told time.Time

	// done is closed when those who wait may go on, and returned when niwa is
	// gone.
	over     bool
	done     chan struct{}
	returned chan struct{}

	answer T
	reason string
}

// stopGrace is how long a run waits for the one before it, told to end, to be
// gone. niwarun kills niwa and waits KillWait at most, so this passes only for a
// niwa that can't be killed, as one stuck on a volume that doesn't answer, or a
// read that doesn't heed its context.
const stopGrace = niwarun.KillWait + 500*time.Millisecond

// start begins a run. The Loop's lock is held and no run is under way.
func (r *runner[T]) start(miss bool) *run[T] {
	ctx, cancel := context.WithCancel(r.l.life)
	r.count++
	cur := &run[T]{n: r.count, began: r.acts, at: r.l.now(), miss: miss, cancel: cancel,
		done: make(chan struct{}), returned: make(chan struct{})}
	before := r.leaving
	r.leaving = nil
	r.running = cur
	r.signed = false
	r.l.reads.begin()
	go r.do(ctx, cur, before)
	return cur
}

func (r *runner[T]) do(ctx context.Context, cur, before *run[T]) {
	defer r.l.reads.end()
	answer, reason := r.failed(failedUnexpectedly), failedUnexpectedly
	defer func() {
		// A panic here would stop bunki-core. Those who wait get a failed
		// read instead.
		_ = recover()
		cur.cancel()
		r.l.mu.Lock()
		defer r.l.mu.Unlock()
		close(cur.returned)
		if !cur.over {
			cur.answer, cur.reason = answer, reason
			r.settle(cur)
		}
	}()
	before.leave(ctx)
	r.l.mu.Lock()
	// Whatever bunki did while the run waited to begin, niwa hasn't been asked
	// yet, so its answer will know of it.
	cur.began, cur.at, cur.started = r.acts, r.l.now(), true
	full := r.out >= maxStuck
	if !full {
		r.out++
	}
	r.l.mu.Unlock()
	if full {
		answer, reason = r.failed(stuck), stuck
		return
	}
	defer func() {
		r.l.mu.Lock()
		defer r.l.mu.Unlock()
		r.out--
	}()
	if ctx.Err() != nil {
		answer, reason = r.failed(stopped), stopped
		return
	}
	answer, reason = r.read(ctx)
}

// Why a run gave no answer, when niwa has no say in it.
const (
	failedUnexpectedly = "reading the session list failed unexpectedly"
	stopped            = "bunki stopped the read"
	stuck              = "earlier runs of niwa haven't ended"
)

// leave waits for a run that was told to end, for stopGrace at most.
func (cur *run[T]) leave(ctx context.Context) {
	if cur == nil {
		return
	}
	t := time.NewTimer(stopGrace - time.Since(cur.told))
	defer t.Stop()
	select {
	case <-cur.returned:
	case <-t.C:
	case <-ctx.Done():
	}
}

// settle lets go of those who wait for cur and, unless it was thrown away, has
// it stand. The Loop's lock is held.
func (r *runner[T]) settle(cur *run[T]) {
	cur.over = true
	if !cur.thrown {
		r.running = nil
		r.last = cur
		r.ended = r.l.now()
		r.thrown = 0
		r.took(cur)
	}
	close(cur.done)
}

// overtake is told that bunki did something no run begun before can know of.
// The one under way is thrown away, and the next tick starts another. Whoever
// waits for it goes on to the next once its niwa is gone. The Loop's lock is
// held.
func (r *runner[T]) overtake() {
	r.acts++
	cur := r.running
	if cur == nil || !cur.started || r.thrown == maxThrown {
		return
	}
	r.thrown++
	cur.thrown = true
	r.end(cur)
	r.running = nil
}

// giveUp has the run under way stand as failed, though it hasn't come back.
// The Loop's lock is held.
func (r *runner[T]) giveUp(reason string) {
	cur := r.running
	r.end(cur)
	cur.answer, cur.reason = r.failed(reason), reason
	r.settle(cur)
}

// end tells cur to end. The Loop's lock is held.
func (r *runner[T]) end(cur *run[T]) {
	cur.told = time.Now()
	cur.cancel()
	r.leaving = cur
}

// due says whether the tick should start a run. The Loop's lock is held.
func (r *runner[T]) due(now time.Time) bool {
	if r.running != nil {
		return false
	}
	if r.last == nil || r.last.began < r.acts {
		return true
	}
	since := now.Sub(r.ended)
	switch {
	case since < -jump:
		return true
	case r.signed && (r.last.reason == "" || r.signsFirst):
		return since >= signGap
	}
	return r.last.reason != "" && since >= r.retry
}

// idle says whether no run is under way and the last one ended over idleGap
// ago. The Loop's lock is held.
func (r *runner[T]) idle(now time.Time) bool {
	return r.running == nil && now.Sub(r.ended) > idleGap
}

// unsighted says whether something that would tell of a change can't be looked
// at, by bunki or by niwa. What changes there meanwhile gives no sign, and
// neither may its being readable again, as when a permission is given back.
//
// So it is with a list from the session records, given in place of an answer from
// niwa that's no listing: a niwa put right moves nothing bunki looks at. And so it
// is with a workspace named with --workspace-root that isn't there, since the Loop
// looks only at the ones that are. The Loop's lock is held.
func (l *Loop) unsighted() bool {
	if p := l.places[niwaPlace]; p != nil && p.late {
		return true
	}
	k := &l.known
	if k.result.Mode == tasks.ModeRecords || len(l.staleWorkspaces()) > 0 {
		return true
	}
	// A root that's no absolute path never becomes one.
	return slices.ContainsFunc(k.within.Problems, func(p tasks.Problem) bool { return filepath.IsAbs(p.Subject) })
}

// clockLag is how far a file's time may be behind bunki-core's own clock when
// it's written: Linux dates files by a clock that moves in steps of up to 10
// milliseconds. It's kept short, since a file written that shortly before a run
// can cost one more.
const clockLag = 50 * time.Millisecond

// writeLag is clockLag for koto's files. It's longer, since the mode file is
// behind by more than the clock: koto writes it under another name, which dates
// it, and only then puts it in place. The wait pointer and the log are written
// in place, and go by the same margin. It can afford to be longer: only the
// first look at a file goes by it, so it costs one more read for each file at
// most, while clockLag counts each time a folder or a record changes.
const writeLag = Tick

// knows says whether cur, by the time written of a file, began after that file
// was written. One whose time is at most clockLag before cur began may have been
// written after.
func (cur *run[T]) knows(written time.Time) bool {
	return written.Before(cur.at.Add(-clockLag))
}

// covers says whether something written at the given time is known to the last
// run that began. With none, the first one will know it. The Loop's lock is
// held.
func (r *runner[T]) covers(written time.Time) bool {
	switch {
	case r.running != nil:
		return r.running.knows(written)
	case r.last != nil:
		return r.last.knows(written)
	}
	return true
}

// get waits for the run under way, or one it starts, and returns the one that
// stands. Its answer knows everything bunki did before get was called. It
// returns nil when ctx ends first; the run goes on for the others.
func (r *runner[T]) get(ctx context.Context, miss bool) *run[T] {
	mu := &r.l.mu
	mu.Lock()
	acts := r.acts
	for {
		cur := r.running
		join := cur != nil
		if !join {
			cur = r.start(miss)
		}
		mu.Unlock()
		if join {
			r.joined()
		}
		select {
		case <-cur.done:
		case <-ctx.Done():
			return nil
		}
		mu.Lock()
		if cur.thrown && r.last != nil && r.last.n > cur.n {
			// Another run stood while this one was ending.
			cur = r.last
		}
		if !cur.thrown && cur.began >= acts {
			mu.Unlock()
			return cur
		}
	}
}

// counter counts the niwa reads, and koto's of waits and modes, under way. Each
// runs under the Loop's own context, apart from whoever asked for it, so the
// server ending cancels it and its program's process group is killed. That kill
// is sent from os/exec's own goroutine, though, and with no request open to hold
// the shutdown, bunki-core could exit before it went out and leave niwa running
// (bunki#59). WaitReads lets the shutdown wait for each read to end, its program
// killed and reaped.
//
// Unlike a sync.WaitGroup it may be added to while a wait is under way: a read
// started after the context ended runs no program and ends at once.
type counter struct {
	mu   sync.Mutex
	n    int
	idle chan struct{}
}

// begin counts a read in; end counts it out.
func (c *counter) begin() {
	c.mu.Lock()
	c.n++
	c.mu.Unlock()
}

func (c *counter) end() {
	c.mu.Lock()
	c.n--
	if c.n == 0 && c.idle != nil {
		close(c.idle)
		c.idle = nil
	}
	c.mu.Unlock()
}

// wait returns once no read is under way, true, or when ctx ends first, false.
func (c *counter) wait(ctx context.Context) bool {
	c.mu.Lock()
	if c.n == 0 {
		c.mu.Unlock()
		return true
	}
	if c.idle == nil {
		c.idle = make(chan struct{})
	}
	idle := c.idle
	c.mu.Unlock()
	select {
	case <-idle:
		return true
	case <-ctx.Done():
		return false
	}
}
