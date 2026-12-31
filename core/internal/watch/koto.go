package watch

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/lineage"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/steps"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/waits"
)

// openAge is how old a wait's answer has to be for a person who opens the
// session to have it read again.
const openAge = time.Minute

// turnAfter is how long an owed read waits behind others before it goes ahead of
// them.
const turnAfter = 10 * time.Second

// retries is how long after each failure in a row a read is tried again. The
// last of them goes for every failure after it too, until the read succeeds.
var retries = [...]time.Duration{5 * time.Second, 10 * time.Second, 30 * time.Second, time.Minute, 5 * time.Minute}

// Koto is how the Loop asks koto what a stopped session waits for and whether
// it's interactive.
type Koto struct {
	// Home is the home folder koto gets, empty when it isn't known, and Search
	// the folders koto is looked for in.
	Home   string
	Search []string

	Waits waits.Reader
	Modes waits.ModeReader

	// WaitSlots and ModeSlots hold one element for each read that runs koto.
	// The page's routes take from the same two.
	WaitSlots chan struct{}
	ModeSlots chan struct{}

	// Needs has a read of an anchor's needs run under life, or joins one that
	// does, and calls told once with the first that has a number over after. told
	// is given an older one again only while koto rests. It takes the Loop's lock,
	// which Needs is called with, so it needs a goroutine of its own, and whoever
	// ends the reads waits for it (WaitReads doesn't). back takes the ask back
	// while no read has started for it, and says whether it could: told isn't
	// called then. back is nil when nothing was asked. Without Needs, no needs are
	// read.
	Needs func(life context.Context, anchor kotorun.Anchor, after int, told func(Read[needs.Answer])) (back func() bool)

	// Content is what's held now of what the raiser of the need with this
	// identity wrote about it, and whether anything is held for it. It runs no
	// koto: whoever holds the contents reads them as the needs answers come, and
	// calls ContentChanged when one has been read. It's called with the Loop's
	// lock. Without it every content is unreadable.
	Content func(identity string) (content pagedata.NeedContent, held bool)

	// Steps does what Needs does, for the workflow steps in a folder. It's false
	// when no slot is free, and told isn't called then. It's called without the
	// Loop's lock. Without it, no steps are read.
	Steps func(life context.Context, dir kotorun.Dir, told func(Read[steps.Answer])) bool
}

// kotoPlace is the place that's koto's folder. Workspaces are absolute paths.
const kotoPlace = "koto"

// kotoState is what the Loop knows from and about koto. The Loop's lock guards
// it.
type kotoState struct {
	Koto

	// stops are the sessions some window shows, or did until just now, that
	// have stopped, by the page's id.
	stops map[string]*stop

	// said is what the harness's records said of each session at the last
	// look.
	said map[string]said

	// states are how each listed session was last found, by the harness's id, one
	// whose stop is held as stopped.
	// moves counts the times one changed, and moved is the count at each
	// one's last.
	states map[string]string
	moves  int
	moved  map[string]int

	// told are the states the entries show, in which a held stop isn't one yet, and
	// halted is the count of moves when one last came to be stopped there.
	told   map[string]string
	halted map[string]int

	// modes are what koto last answered of each session's mode, by the harness's
	// id.
	modes map[string]waits.Mode

	// filling is how many reads of each kind run that no sign asked for.
	filling [kinds]int

	// tooOld is set once koto answered that it's too old to say what a session
	// waits for, and oldProgram is the file that did.
	tooOld     bool
	oldProgram fs.FileInfo

	// program is the file the last look found while a read was failing, once
	// programmed is set. Another one there is a sign for the failed reads.
	program    fs.FileInfo
	programmed bool

	// leased is koto's last answer to a lease of bunki's on each session that
	// has one, by the harness's id.
	leased map[string]waits.Mode

	// ends are when bunki's leases on each session end, by the harness's id and
	// the holder, as koto last gave them. An end that has passed stays: it asks
	// for no read of a mode that was read after it.
	ends map[string]map[kotorun.Holder]time.Time

	needs   needsState
	raisers map[raiserOf]*raiser

	// steps are the open sessions whose steps are read, by the page's id.
	steps  map[string]*stepsOf
	folder stepsFolder

	// out is how many reads haven't come back, those of needs and steps
	// included. Only tests read it.
	out int

	// glances holds one element for each look at a mode file that a lease
	// renewal takes beside the regular ones.
	glances chan struct{}
}

// The kinds of read, and how many of each may run at a time to fill in what
// windows newly show or to try a failed read again, so that slots are left for a
// new stop and for the page's routes.
const (
	waitRead = iota
	modeRead
	kinds
)

var maxFilling = [kinds]int{waitRead: 2, modeRead: 1}

// said is what the harness's records of a session hold, and when the last of
// them was written.
type said struct {
	text string
	at   time.Time
}

// stop is one stopped session. A session that works again and stops anew gets
// another, and so does an entry that niwa lists with another harness session.
type stop struct {
	task   tasks.Task
	id     kotorun.HarnessID
	named  bool // false when the session can't be named to koto
	fresh  bool // set when it was seen to stop, and wasn't stopped already
	record said
	job    job

	// mark is what the last look found it with, a held stop as one at its turn, and
	// since when the first did.
	mark  string
	since time.Time

	wait reading

	// answered is set once answer is there.
	answered bool
	answer   waits.Answer

	// mode is read only while the wait's answer leaves the stop's meaning to
	// it, which moded says. known is set once value is there, and shown is what
	// the entry says of it.
	mode  reading
	moded bool
	known bool
	value waits.Mode
	shown pagedata.ModeDoc

	// prompted is when the session's newest prompt was sent, as of the last read
	// of a mode niwa has a say in.
	prompted time.Time

	// What the last look at the session's koto files found: the wait pointer,
	// the log of the koto session logOf, and the mode on the newest anchor.
	// looked and filed are set once there was a look at the first and the last.
	looked, filed bool
	pointer       fs.FileInfo
	logOf         string
	log           fs.FileInfo
	anchor        int
	file          fs.FileInfo

	// renewing is how many renewals of bunki's lease run, and renewals how
	// many have ended.
	renewing, renewals int
}

// reading is what the Loop knows of the reads of one kind for one stopped
// session, or of a raiser's wait.
type reading struct {
	// due is set when a read is owed, and first when it goes before those that
	// only fill in.
	due, first bool

	// since is when it was first found owed and hadn't started, zero when it's not
	// waiting. Another sign meanwhile doesn't change it, and one that has a read let
	// go of brings back the time that read had.
	since time.Time

	// run is the read whose answer counts, nil when none is under way. thrown
	// is how many before it, in a row, were let go of for a sign.
	run    *kotoRun
	thrown int

	// began and ended are of the last read, and moves is the Loop's count of
	// moves as it began.
	began, ended time.Time
	moves        int

	// failed is set when the last read failed, tries counts the failures in a
	// row since the last sign, and next is when to try again, zero when that
	// isn't owed.
	failed bool
	tries  int
	next   time.Time
}

// kotoRun is one read under way.
type kotoRun struct {
	at     time.Time
	cancel context.CancelFunc

	// since is the time from which its reading had waited for it.
	since time.Time

	// again is set when a good answer isn't enough, since the run may have
	// begun before a change that counts as seen.
	again bool
}

// SetKoto has the Loop read waits, modes, needs and steps through k for what
// windows show. Call it before Run.
func (l *Loop) SetKoto(k Koto) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.koto = kotoState{
		Koto: k, stops: map[string]*stop{},
		states: map[string]string{}, moved: map[string]int{}, halted: map[string]int{}, modes: map[string]waits.Mode{}, leased: map[string]waits.Mode{},
		ends: map[string]map[kotorun.Holder]time.Time{}, glances: make(chan struct{}, 4),
		needs: needsState{placed: map[string][]lineage.Tree{}, trees: map[string]*needTree{}}, raisers: map[raiserOf]*raiser{},
		steps: map[string]*stepsOf{}, folder: steps.Folder,
	}
}

// showKoto takes in what windows show now. The sessions that covers, and no
// others, have their waits and modes read. opened are the ones a person just
// opened. The Loop's lock is held.
func (l *Loop) showKoto(now time.Time, opened []string) {
	k := &l.koto
	if k.stops == nil {
		return
	}
	l.publish()
	for _, id := range opened {
		s := k.stops[id]
		if s == nil {
			continue
		}
		// What's owed already no longer goes behind what only fills in.
		for _, r := range []*reading{&s.wait, &s.mode} {
			r.first = r.due || !r.next.IsZero()
		}
		// A read that failed keeps its times: a page that comes back again and
		// again would have it tried each time. Refresh is there for that.
		if s.wait.due || s.wait.run != nil || s.wait.failed || s.wait.ended.IsZero() {
			continue
		}
		if age := now.Sub(s.wait.ended); age > openAge || age < 0 {
			s.wait.sign()
		}
	}
}

// sayings are what the records in read say of each session.
func sayings(read map[string]readFile) map[string]said {
	paths := make([]string, 0, len(read))
	for path := range read {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	out := map[string]said{}
	for _, path := range paths {
		f := read[path]
		if f.field == "" || f.info == nil {
			continue
		}
		s := out[f.field]
		s.text += path + "\n" + string(f.data) + "\n"
		if at := f.info.ModTime(); at.After(s.at) {
			s.at = at
		}
		out[f.field] = s
	}
	return out
}

// sign has a read run that knows of what just moved. One under way began too
// early, so it's let go of, unless that was done maxThrown times in a row: then
// it stands, and another follows it. Otherwise a log that moves every second
// would keep a slow koto from ever giving an answer. The next read goes on waiting
// from when the one let go of did, or its session would start at the back again.
func (r *reading) sign() {
	if r.run != nil && r.thrown < maxThrown {
		r.since = r.run.since
		r.drop()
		r.thrown++
	}
	r.due, r.first = true, true
	r.tries, r.next = 0, time.Time{}
}

// refresh has a read run for a person who asked, or for another koto. Unlike a
// sign it says nothing changed, so a read under way answers it, and however
// often it's called no second one starts beside that. Either way the tries of a
// read that fails start over.
func (r *reading) refresh() {
	r.tries = 0
	if r.run == nil {
		r.due, r.first, r.next = true, true, time.Time{}
	}
}

// drop lets go of the read under way: it's told to end, and its answer counts
// for nothing.
func (r *reading) drop() {
	if r.run != nil {
		r.run.cancel()
		r.run = nil
	}
}

// owed says whether a read should start.
func (r *reading) owed(now time.Time) bool {
	return r.run == nil && (r.due || !r.next.IsZero() && !now.Before(r.next))
}

// news says whether a file found by the first look at it could have been
// written too late for the last read to know of it.
func (r *reading) news(info fs.FileInfo) bool {
	return info != nil && !r.began.IsZero() && !info.ModTime().Before(r.began.Add(-writeLag))
}

// follow brings the stops in line with what's listed, marked and shown, and
// finds the signs in that. The Loop's lock is held.
func (l *Loop) follow() {
	k := &l.koto
	if k.stops == nil {
		return
	}
	var jobs map[string]job
	if p := l.places[harness]; p != nil {
		jobs = p.jobs
	}
	stood := map[string]bool{}
	states := map[string]string{}
	for _, t := range l.known.tasks {
		id, session := t.Entry.ID, t.Session.SessionID
		mark := pagedata.MarkUnknown
		if st, ok := l.statuses[id]; ok && st.session == session {
			mark = st.mark.Mark
		}
		unknown := mark == pagedata.MarkUnknown
		mark, stopped := l.shownStop(id, mark)
		before := k.states[session]
		state := before
		if !unknown {
			state = mark
			if stopped {
				state = "stopped"
			}
		}
		// Two entries can name one session. The first speaks for it, or two
		// marks that differ would be a move each time.
		if _, twice := states[session]; !twice {
			if state != before {
				k.moves++
				k.moved[session] = k.moves
			}
			states[session] = state
		}
		if _, kept := l.shows(t.Entry.WorkspaceRoot, id); !kept {
			continue
		}
		if s := k.stops[id]; unknown && s != nil && s.task.Session.SessionID == session {
			// A look that failed says nothing of the session, so what koto
			// answered stands, until a look that says it works again.
			stood[id], s.task = true, t
			continue
		}
		if !stopped {
			continue
		}
		stood[id] = true
		record, j := k.said[session], jobs[session]
		s := k.stops[id]
		if s == nil || s.task.Session.SessionID != session {
			s.end()
			s = &stop{anchor: 1, record: record, job: j, mark: mark, since: l.now()}
			s.id, s.named = waits.HarnessOf(t)
			s.fresh = l.held(id) != nil || before != "" && before != state
			s.wait.due, s.wait.first = true, s.fresh
			k.stops[id] = s
		} else if (s.record.text != record.text || s.job.there != j.there || string(s.job.data) != string(j.data)) && !l.stopping(s, mark) {
			s.wait.sign()
		}
		s.task, s.record, s.job, s.mark = t, record, j, mark
		moded := k.Modes != nil && mark == pagedata.MarkYourTurn && s.answered && s.answer.Unarmed()
		if moded != s.moded {
			s.mode.drop()
			s.mode = reading{due: moded, first: s.fresh || l.isOpen(id)}
			s.moded, s.known = moded, false
		}
	}
	for session := range k.states {
		if _, listed := states[session]; !listed {
			k.moves++
			k.moved[session] = k.moves
		}
	}
	k.states = states
	for id, s := range k.stops {
		if !stood[id] {
			s.end()
			delete(k.stops, id)
		}
	}
	if len(k.stops)+len(k.raisers) == 0 {
		clear(k.moved)
	}
}

// stopping says whether what the harness writes of s is still the end of the turn
// it stopped with: it goes on writing the status record and the job state for a
// moment. koto reads neither, so they give its wait no other answer, and what koto
// itself writes has signs of its own. The Loop's lock is held.
func (l *Loop) stopping(s *stop, mark string) bool {
	return s.fresh && s.mark == mark && (l.held(s.task.Entry.ID) != nil || l.now().Sub(s.since) < marks.IdleSettle)
}

// end lets go of a stop's reads.
func (s *stop) end() {
	if s != nil {
		s.wait.drop()
		s.mode.drop()
	}
}

// describeKoto adds to a stopped session's entry what koto answered. The Loop's
// lock is held.
func (l *Loop) describeKoto(e *store.Session, t tasks.Task) {
	k := &l.koto
	s := k.stops[e.ID]
	if s == nil {
		return
	}
	late := l.kotoLate()
	switch {
	case !s.named || late:
		e.WaitAnswer = &pagedata.WaitDoc{Status: pagedata.WaitUnreadable}
	case k.tooOld:
		// This goes before a failure from earlier, which isn't tried again
		// until koto is another file.
		e.WaitAnswer = &pagedata.WaitDoc{Status: pagedata.WaitUpdateKoto}
	case s.wait.failed:
		e.WaitAnswer = &pagedata.WaitDoc{Status: pagedata.WaitUnreadable}
	case s.answered:
		doc := s.answer.Doc(l.known.tasks)
		e.WaitAnswer = &doc
	}
	if s.known {
		s.shown = s.value.At(niwaFacts(t), l.now())
	}
	if l.holds[e.ID] != nil {
		e.WaitAnswer = nil // Until all of it can be told.
		return
	}
	switch {
	case !s.moded:
	case late || s.mode.failed:
		e.ModeAnswer = &pagedata.ModeDoc{Status: pagedata.ModeUnreadable}
	case s.known:
		doc := s.shown
		e.ModeAnswer = &doc
	}
}

// niwaFacts are what niwa's listing says about t's mode.
func niwaFacts(t tasks.Task) waits.NiwaFacts {
	return waits.NiwaFacts{Mode: t.Session.NiwaMode, Activity: t.Session.Activity}
}

// kotoLate says whether koto's folder doesn't answer a look. The Loop's lock is
// held.
func (l *Loop) kotoLate() bool {
	p := l.places[kotoPlace]
	return p != nil && p.late
}

// kotoJumped has the koto reads go by a clock that was set. What was under way
// hasn't been for all that time, and what failed is tried again at once. The
// Loop's lock is held.
func (l *Loop) kotoJumped(now time.Time) {
	k := &l.koto
	for _, s := range k.stops {
		if s.since.After(now) {
			s.since = now
		}
		s.wait.jumped(now)
		s.mode.jumped(now)
	}
	for _, r := range k.raisers {
		r.wait.jumped(now)
	}
	l.needsJumped(now)
	l.stepsJumped(now)
}

func (r *reading) jumped(now time.Time) {
	if r.run != nil {
		r.run.at = now
		if r.run.since.After(now) {
			r.run.since = now
		}
	}
	if !r.next.IsZero() {
		r.next = now
	}
	if r.since.After(now) {
		r.since = now
	}
	if r.began.After(now) {
		r.began = now
	}
}

// askKoto finds the signs that come with time, and starts the reads that are
// owed. The Loop's lock is held.
func (l *Loop) askKoto(now time.Time) {
	k := &l.koto
	if k.stops == nil {
		return
	}
	changed := false
	for _, s := range k.stops {
		for _, r := range []*reading{&s.wait, &s.mode} {
			if r.run != nil && now.Sub(r.run.at) >= limit {
				r.drop()
				r.took(now, false)
				changed = true
			}
		}
		if s.answered && s.wait.moved(s.answer, k, now) {
			s.wait.sign()
		}
		if s.moded && s.lapsed(k, now) {
			s.mode.sign()
		}
		if s.moded && s.known && s.shown != s.value.At(niwaFacts(s.task), now) {
			changed = true
		}
	}
	changed = l.askRaisers(now) || changed
	changed = l.askSteps(now) || changed
	if changed {
		l.publish()
	}
	if !l.kotoLate() {
		l.startReads(now)
	}
	l.askNeeds(now)
}

// moved says whether, since the last read of a wait began, a session its answer
// names stopped, started or ended, or a time it waits for came.
func (r *reading) moved(answer waits.Answer, k *kotoState, now time.Time) bool {
	for _, name := range answer.Names() {
		for _, session := range kotorun.AnchorSessions(name) {
			if k.moved[session] > r.moves {
				return true
			}
		}
	}
	return slices.ContainsFunc(answer.Due(), func(at time.Time) bool {
		return at.After(r.began) && !at.After(now)
	})
}

// owed is a read that's owed, and what starts it.
type owed struct {
	*reading
	start  func()
	urgent bool
}

// startReads starts the reads that are owed for what a window shows, as far as
// there are slots: the stopped sessions' and then the raisers', each in its own
// order. An urgent one goes before all others. After those comes one that has
// waited for turnAfter, the longest wait first, or sessions whose logs keep moving
// would have every slot of a slow koto. The Loop's lock is held.
func (l *Loop) startReads(now time.Time) {
	order := append(l.owedStops(now), l.owedRaisers(now)...)
	late := func(r owed) bool { return now.Sub(r.since) >= turnAfter }
	slices.SortStableFunc(order, func(a, b owed) int {
		switch {
		case a.urgent != b.urgent:
			if a.urgent {
				return -1
			}
			return 1
		case late(a) && late(b):
			return a.since.Compare(b.since)
		case late(a):
			return -1
		case late(b):
			return 1
		}
		return 0
	})
	for _, o := range order {
		o.start()
	}
}

// waits says whether the read is owed, given that it's wanted at all, and keeps
// since when.
func (r *reading) waits(now time.Time, wanted bool) bool {
	if !wanted || !r.owed(now) {
		r.since = time.Time{}
		return false
	}
	if r.since.IsZero() {
		r.since = now
	}
	return true
}

// owedStops are the reads owed to stopped sessions: first what a sign or a
// person who opened the session asks for, then what a window newly shows, each
// with the newest stops first, and last the failed reads to try again. Those go
// in the order they fell due, or with very many of them the same few would have
// every turn. The Loop's lock is held.
func (l *Loop) owedStops(now time.Time) []owed {
	k := &l.koto
	type of struct {
		owed
		stop *stop
	}
	var order []of
	for _, s := range k.stops {
		shown, _ := l.shows(s.task.Entry.WorkspaceRoot, s.task.Entry.ID)
		shown = shown && s.named
		if s.wait.waits(now, shown && !k.tooOld) {
			order = append(order, of{owed{&s.wait, func() { l.readWait(s) }, l.urgent(s, &s.wait)}, s})
		}
		if s.mode.waits(now, shown && s.moded && (s.mode.due || !k.tooOld)) {
			order = append(order, of{owed{&s.mode, func() { l.readMode(s) }, l.urgent(s, &s.mode)}, s})
		}
	}
	slices.SortFunc(order, func(a, b of) int {
		if c := cmp.Compare(a.rank(), b.rank()); c != 0 {
			return c
		}
		if a.rank() == rankRetry {
			if c := a.next.Compare(b.next); c != 0 {
				return c
			}
		}
		if c := b.stop.record.at.Compare(a.stop.record.at); c != 0 {
			return c
		}
		return strings.Compare(a.stop.task.Entry.ID, b.stop.task.Entry.ID)
	})
	out := make([]owed, len(order))
	for i, o := range order {
		out[i] = o.owed
	}
	return out
}

// The ranks of the reads that are owed: the lowest go first.
const (
	rankFirst = iota
	rankFill
	rankRetry
)

func (r *reading) rank() int {
	switch {
	case r.first:
		return rankFirst
	case r.due:
		return rankFill
	default:
		return rankRetry
	}
}

func (l *Loop) readWait(s *stop) {
	koto, id := l.koto.Koto, s.id
	l.startRead(&s.wait, waitRead, koto.WaitSlots, func(ctx context.Context) func() bool {
		program := koto.program()
		answer := waits.Run(ctx, koto.Waits, id)
		return func() bool {
			switch answer.Status() {
			case pagedata.WaitUnreadable:
				return false
			case pagedata.WaitUpdateKoto:
				l.koto.tooOld, l.koto.oldProgram = true, program
				s.wait.due = true // For when koto is another file.
				return true
			}
			s.answered, s.answer = true, answer
			if name := answer.Session(); name != s.logOf {
				s.logOf, s.log = name, nil
			}
			return true
		}
	})
}

func (l *Loop) readMode(s *stop) {
	koto, id, t := l.koto.Koto, s.id, s.task
	l.startRead(&s.mode, modeRead, koto.ModeSlots, func(ctx context.Context) func() bool {
		began := l.now()
		value, ok := waits.RunMode(ctx, koto.Modes, id)
		var prompted time.Time
		if ok && t.Session.NiwaMode == niwaAuto && l.Status != nil && l.Status.LastPrompt != nil {
			var err error
			if prompted, err = l.Status.LastPrompt(t); err != nil {
				prompted = began // It may have come at any time until now.
			}
		}
		return func() bool {
			if ok {
				// The clock may have been set back since the prompt.
				if now := l.now(); prompted.After(now) {
					prompted = now
				}
				s.known, s.value, s.prompted = true, value, prompted
				l.koto.modes[id.Arg()] = value
				l.koto.leaseEnds(id.Arg(), value)
			}
			return ok
		}
	})
}

// startRead has read run koto in one of slots, unless none is free: then the
// read stays owed. What read returns is called with the Loop's lock held if the
// answer still counts, and says whether there was one. The Loop's lock is held.
func (l *Loop) startRead(r *reading, kind int, slots chan struct{}, read func(ctx context.Context) (keep func() bool)) {
	k := &l.koto
	filling := !r.first
	if filling && k.filling[kind] >= maxFilling[kind] {
		return
	}
	select {
	case slots <- struct{}{}:
	default:
		return
	}
	ctx, cancel := context.WithTimeout(l.life, l.kotoTimeout)
	run := &kotoRun{at: l.now(), cancel: cancel, since: r.since}
	r.run, r.began, r.moves = run, run.at, k.moves
	r.due, r.first, r.next, r.since = false, false, time.Time{}, time.Time{}
	if filling {
		k.filling[kind]++
	}
	k.out++
	l.reads.begin()
	go func() {
		defer l.reads.end()
		keep := func() bool { return false }
		defer func() {
			// A panic here would stop bunki-core. It's a failed read instead.
			_ = recover()
			cancel()
			<-slots
			l.mu.Lock()
			defer l.mu.Unlock()
			k.out--
			if filling {
				k.filling[kind]--
			}
			if r.run != run {
				return
			}
			r.run = nil
			good := keep()
			r.took(l.now(), good)
			if good && run.again {
				r.due = true
			}
			l.publish()
			if len(l.holds) > 0 && !l.kotoLate() {
				l.startReads(l.now()) // A held stop's next read doesn't wait for a tick.
			}
		}()
		keep = read(ctx)
	}()
}

// took takes in how a read ended that still counted. When a failed one is tried
// again goes by its own failures alone: another read that ends well says nothing
// sure about koto, since it may have begun before koto broke.
func (r *reading) took(now time.Time, good bool) {
	r.ended, r.thrown = now, 0
	r.failed, r.next = !good, time.Time{}
	if good || r.due {
		r.tries = 0 // After a sign the read it asked for is the first.
		return
	}
	r.next = now.Add(retries[min(r.tries, len(retries)-1)])
	r.tries++
}

// program is the file kotorun starts: the first koto on the search path that
// can be run.
func (k Koto) program() fs.FileInfo {
	for _, dir := range k.Search {
		if !filepath.IsAbs(dir) {
			continue
		}
		if info, err := fsread.Stat(filepath.Join(dir, "koto")); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return info
		}
	}
	return nil
}

// session is a koto session's folder. name has koto's form for one.
func (k Koto) session(name string) string {
	return filepath.Join(k.Home, ".koto", "sessions", name)
}

// anchored is the folder of the n-th anchor koto keeps for a harness session.
func (k Koto) anchored(id kotorun.HarnessID, n int) string {
	name := "anchor-" + id.Arg()
	if n > 1 {
		name += fmt.Sprintf("-s%d", n)
	}
	return k.session(name)
}

func (k Koto) modeFile(id kotorun.HarnessID, n int) string {
	return filepath.Join(k.anchored(id, n), "ctx", "koto", "anchor", "mode")
}

// kotoLook is what to look at for one stop, and then what was found.
type kotoLook struct {
	stop     *stop
	id       kotorun.HarnessID
	logOf    string
	anchor   int
	renewals int // -1 while a renewal runs

	pointer, log, file fs.FileInfo
}

// kotoLooks are the looks to take at koto's files: none, without anything to
// look for. The Loop's lock is held.
func (l *Loop) kotoLooks() []kotoLook {
	k := &l.koto
	var out []kotoLook
	for _, s := range k.stops {
		if !s.named || k.Home == "" {
			continue
		}
		look := kotoLook{stop: s, id: s.id, logOf: s.logOf, anchor: s.anchor, renewals: s.renewals}
		if s.renewing > 0 {
			look.renewals = -1
		}
		out = append(out, look)
	}
	return out
}

// wantsProgram says whether another koto on the search path would be a sign:
// while the one there is too old, and while a read is failing, which a newer one
// may answer. The Loop's lock is held.
func (l *Loop) wantsProgram() bool {
	k := &l.koto
	for _, s := range k.stops {
		if s.wait.failed || s.mode.failed {
			return true
		}
	}
	for _, r := range k.raisers {
		if r.wait.failed {
			return true
		}
	}
	return k.tooOld
}

// tookProgram takes in which koto a look found on the search path. The Loop's
// lock is held.
func (l *Loop) tookProgram(looked bool, program fs.FileInfo) {
	k := &l.koto
	if looked && !same(program, k.oldProgram) {
		k.tooOld = false
	}
	if looked && k.programmed && !same(program, k.program) {
		for _, s := range k.stops {
			for _, r := range []*reading{&s.wait, &s.mode} {
				if r.failed {
					r.refresh()
				}
			}
		}
		for _, r := range k.raisers {
			if r.wait.failed {
				r.refresh()
			}
		}
	}
	k.program, k.programmed = program, looked
}

// lookKoto looks at what looks name in koto's folder, and at the koto on the
// search path when that's wanted. No file is opened, and the folder isn't
// listed.
func (l *Loop) lookKoto(p *place, looks []kotoLook, raisers []raiserLook, koto Koto, wanted bool) {
	for i := range looks {
		look := &looks[i]
		look.pointer = l.regular(filepath.Join(koto.anchored(look.id, 1), "ctx", "koto", "wait", "pointer"))
		if look.logOf != "" {
			look.log = l.regular(koto.logFile(look.logOf))
		}
		for look.anchor > 1 && l.gone(koto.anchored(look.id, look.anchor)) {
			look.anchor--
		}
		for l.isFolder(koto.anchored(look.id, look.anchor+1)) {
			look.anchor++
		}
		look.file = l.regular(koto.modeFile(look.id, look.anchor))
	}
	l.lookRaisers(raisers, koto)
	var program fs.FileInfo
	if wanted {
		program = koto.program()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, late := l.back(p)
	l.tookProgram(wanted, program)
	for _, look := range looks {
		look.stop.found(look)
	}
	for _, look := range raisers {
		look.raiser.found(look)
	}
	if late {
		l.publish()
	}
}

// regular is the file at path, nil when there's none or it's of another kind.
func (l *Loop) regular(path string) fs.FileInfo {
	if info, err := l.look(path); err == nil && info.Mode().IsRegular() {
		return info
	}
	return nil
}

// gone says whether a look found nothing at path. A look that failed says nothing.
func (l *Loop) gone(path string) bool {
	_, err := l.look(path)
	return errors.Is(err, fs.ErrNotExist)
}

func (l *Loop) isFolder(path string) bool {
	info, err := l.look(path)
	return err == nil && info.IsDir()
}

// found takes in a look at the stop's koto files. A file seen before is a sign
// once it differs. At the first look only one written since the last read began
// is.
func (s *stop) found(look kotoLook) {
	if s.looked && !same(s.pointer, look.pointer) || !s.looked && s.wait.news(look.pointer) {
		s.wait.sign()
	}
	s.pointer = look.pointer
	if look.logOf == s.logOf && look.logOf != "" {
		if s.log != nil && !same(s.log, look.log) || s.log == nil && s.wait.news(look.log) {
			s.wait.sign()
		}
		s.log = look.log
	}
	// A look taken around a renewal of bunki's lease may or may not have seen
	// it, so the next one tells.
	if look.renewals == s.renewals && s.renewing == 0 {
		moved := look.anchor != s.anchor || !same(s.file, look.file)
		if !s.filed {
			moved = s.mode.news(look.file)
		}
		if moved && s.moded {
			s.mode.sign()
		}
		s.filed, s.anchor, s.file = true, look.anchor, look.file
	}
	s.looked = true
}
