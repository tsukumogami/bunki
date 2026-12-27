package watch

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/tsukumogami/bunki/core/internal/store"
)

// The times and the number that say what counts as open.
const (
	// silentFor is how long after its last answer a window still counts, so that
	// one that crashed doesn't go on being read for.
	silentFor = 30 * time.Second

	// endedFor is how long the conversations an ended feed's windows had open
	// still count as open, so that a broken connection isn't taken for a person
	// leaving.
	endedFor = 15 * time.Second

	// lingers is how long after the last window stopped showing something what
	// was read for it is kept.
	lingers = 30 * time.Second

	// maxOpen is how many different conversations are read for at a time, over
	// all feeds.
	maxOpen = 32
)

// tooManyOpen is the error of a conversation that's open without one of the
// maxOpen places.
const tooManyOpen = "too many conversations are open; this one is read when another is closed"

// opens is what the windows of all feeds show. The Loop's lock guards it.
type opens struct {
	// feeds are the open ones and those that ended less than endedFor ago, by
	// their ids.
	feeds map[string]*feedShows

	// windows are the ones that count, over all feeds: those that answer, those
	// that have been silent for less than silentFor, and those of a feed that
	// ended less than endedFor ago, which name no workspace. Nothing here tells
	// them apart, so whoever needs only the ones that answer goes by feeds.
	windows []store.Window

	// spaces are the workspaces they show, and open the sessions whose
	// conversation they have open, by the page's id. Both keep what no window
	// shows any more for lingers.
	spaces, open map[string]*showing

	// came counts the conversations opened so far.
	came uint64
}

// feedShows is what one feed's windows show.
type feedShows struct {
	windows []answering

	// ended is when the feed ended, zero while it's open.
	ended time.Time
}

// answering is a window, and when it last answered: zero while it does. over is
// set once it no longer counts.
type answering struct {
	store.Window
	last time.Time
	over bool
}

// showing is something windows show, or did until just now.
type showing struct {
	// counts is set while a window that counts shows it, and came is the number
	// of the opening that set it.
	counts bool
	came   uint64

	// went is since when no window of an open feed has shown it, zero while one
	// does. It's before counts is cleared for what an ended feed had open.
	went time.Time
}

// SetFeed is told what the windows of a feed show, in place of what it was told
// of that feed before. Together with the other feeds' it says which
// conversations and closing messages the Loop reads, whose waits and modes, which
// trees' needs with the waits of who raised them, and which sessions' steps.
// Whoever calls it calls EndFeed when the feed ends, and not SetFeed after that.
func (l *Loop) SetFeed(id string, in store.Interest) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	o := &l.opens
	f := &feedShows{}
	for _, w := range in.Windows {
		a := answering{Window: w}
		if w.Silent > 0 {
			// More than silentFor is as good as that, and can't overflow.
			a.last = now.Add(-min(time.Duration(w.Silent), silentFor/time.Second) * time.Second)
			a.over = now.Sub(a.last) >= silentFor
		}
		f.windows = append(f.windows, a)
	}
	before := o.feeds[id]
	if o.feeds == nil {
		o.feeds = map[string]*feedShows{}
	}
	o.feeds[id] = f

	// A person opened what this feed has open in more windows than it had. A
	// feed that's new names what the one before it had too, so there it's only
	// what nothing is kept for.
	var opened []string
	had := before.openIn()
	for session, n := range f.openIn() {
		if before == nil && o.open[session] == nil || before != nil && n > had[session] {
			opened = append(opened, session)
		}
	}
	if before == nil {
		l.passNeeds(now)
		l.passSteps(now)
	}
	l.showAll(now, opened)
}

// EndFeed is told that a feed ended. What its windows had open counts as open
// for endedFor more, and the workspaces they showed no longer.
func (l *Loop) EndFeed(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := l.opens.feeds[id]
	if f == nil || !f.ended.IsZero() {
		return
	}
	f.ended = l.now()
	l.showAll(f.ended, nil)
}

// Refresh is told that a person pressed Refresh in a window that shows workspace
// and has the session open open, empty for none. niwa is asked at once which
// sessions there are and who started whom, and koto what the open session waits
// for. Each wait and mode of the sessions that window shows, and each wait of who
// raised a need there, that couldn't be read is tried again. A run or a read
// already under way answers a press too, so that many of them start no more.
// What's found comes as commits.
func (l *Loop) Refresh(workspace, open string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.list.running == nil {
		l.list.start(false)
	}
	// niwa is run in the workspace's folder, so only in one it listed itself.
	if l.readLineage != nil && l.known.roots[workspace] {
		if t := l.tree(workspace); t.run.running == nil {
			t.run.start(false)
		}
	}
	for id, s := range l.koto.stops {
		if id != open && s.task.Entry.WorkspaceRoot != workspace {
			continue
		}
		if id == open || s.wait.failed {
			s.wait.refresh()
		}
		if s.mode.failed {
			s.mode.refresh()
		}
	}
	tops := map[string]bool{}
	for _, tree := range l.koto.needs.placed[workspace] {
		tops[tree.Top] = true
	}
	for of, r := range l.koto.raisers {
		if tops[of.top] && r.wait.failed {
			r.refresh()
		}
	}
}

// openIn is in how many of f's windows that count each session is open.
func (f *feedShows) openIn() map[string]int {
	out := map[string]int{}
	if f == nil {
		return out
	}
	for _, w := range f.windows {
		if w.Open != "" && !w.over {
			out[w.Open]++
		}
	}
	return out
}

// showAll works out what counts now over all feeds, and passes it on. opened are
// the sessions a person just opened. The Loop's lock is held.
func (l *Loop) showAll(now time.Time, opened []string) {
	o := &l.opens
	o.windows = nil
	spaces, open := map[string]time.Time{}, map[string]time.Time{}
	var order []string // of open, for the places
	note := func(in map[string]time.Time, key string, went time.Time) {
		// Zero, for a feed that's open, goes before any time, and a later end
		// before an earlier one.
		if before, there := in[key]; !there || !before.IsZero() && (went.IsZero() || went.After(before)) {
			in[key] = went
		}
	}
	for _, id := range slices.Sorted(maps.Keys(o.feeds)) {
		f := o.feeds[id]
		for _, a := range f.windows {
			w := a.Window
			if !f.ended.IsZero() {
				w.Workspace = ""
			}
			if a.over || w.Workspace == "" && w.Open == "" {
				continue
			}
			o.windows = append(o.windows, w)
			if w.Workspace != "" {
				note(spaces, w.Workspace, f.ended)
			}
			if w.Open != "" {
				note(open, w.Open, f.ended)
				order = append(order, w.Open)
			}
		}
	}
	if o.spaces == nil {
		o.spaces, o.open = map[string]*showing{}, map[string]*showing{}
	}
	take(o.spaces, spaces, now)
	for _, id := range order {
		if s := o.open[id]; s == nil || !s.counts {
			o.came++
			o.open[id] = &showing{counts: true, came: o.came}
		}
	}
	take(o.open, open, now)
	l.showTalks(opened)
	l.showKoto(now, opened)
}

// take brings was in line with what windows show now, each with since when only
// ended feeds' windows do, zero while an open one's does.
func take(was map[string]*showing, shown map[string]time.Time, now time.Time) {
	for key, s := range was {
		if _, there := shown[key]; there || !s.counts {
			continue
		}
		s.counts = false
		if s.went.IsZero() {
			s.went = now
		}
	}
	for key, went := range shown {
		s := was[key]
		if s == nil {
			s = &showing{}
			was[key] = s
		}
		s.counts, s.went = true, went
	}
}

// expireOpens drops what no longer counts because time passed, and forgets what
// no window has shown for lingers. The Loop's lock is held.
func (l *Loop) expireOpens(now time.Time) {
	o := &l.opens
	changed := false
	for id, f := range o.feeds {
		if !f.ended.IsZero() && now.Sub(f.ended) >= endedFor {
			delete(o.feeds, id)
			changed = true
			continue
		}
		for i := range f.windows {
			if w := &f.windows[i]; !w.over && !w.last.IsZero() && now.Sub(w.last) >= silentFor {
				w.over, changed = true, true
			}
		}
	}
	if changed {
		l.showAll(now, nil)
	}
	gone := false
	for _, was := range []map[string]*showing{o.spaces, o.open} {
		for key, s := range was {
			if !s.counts && now.Sub(s.went) >= lingers {
				delete(was, key)
				gone = true
			}
		}
	}
	if gone {
		l.publish()
	}
}

// opensJumped has every count of time here start over from a clock that was set.
// The Loop's lock is held.
func (l *Loop) opensJumped(now time.Time) {
	restart := func(at *time.Time) {
		if !at.IsZero() {
			*at = now
		}
	}
	for _, f := range l.opens.feeds {
		restart(&f.ended)
		for i := range f.windows {
			restart(&f.windows[i].last)
		}
	}
	for _, was := range []map[string]*showing{l.opens.spaces, l.opens.open} {
		for _, s := range was {
			restart(&s.went)
		}
	}
}

// isOpen says whether a window has the session's conversation open. The Loop's
// lock is held.
func (l *Loop) isOpen(id string) bool {
	s := l.opens.open[id]
	return s != nil && s.counts
}

// shows says whether a window shows the session id, of the workspace at root,
// now, and kept whether one does or did until just now. The Loop's lock is held.
func (l *Loop) shows(root, id string) (now, kept bool) {
	space, open := l.opens.spaces[root], l.opens.open[id]
	return space != nil && space.counts || open != nil && open.counts, space != nil || open != nil
}

// placeTalks says which of the conversations windows have open have one of the
// maxOpen places: the ones that had one keep it, and what's free goes to those
// that have been open longest. One niwa doesn't list and whose conversation
// isn't held takes none. The Loop's lock is held.
func (l *Loop) placeTalks() {
	taken := 0
	var waiting, kept []*talk
	for id, t := range l.talks.by {
		switch s := l.opens.open[id]; {
		case s == nil:
			l.letGo(t)
		case s.counts && t.open:
			taken++
		case s.counts:
			waiting = append(waiting, t)
		case t.open || t.kept:
			t.open, t.kept = false, true
			kept = append(kept, t)
		default:
			l.letGo(t)
		}
	}
	came := func(t *talk) uint64 { return l.opens.open[t.id].came }
	slices.SortFunc(waiting, func(a, b *talk) int { return cmp.Compare(came(a), came(b)) })
	for _, t := range waiting {
		if taken < maxOpen {
			taken++
			l.openTalk(t)
		} else {
			l.turnAway(t)
		}
	}
	// What's only kept takes no place, but there's never more in all.
	went := func(t *talk) time.Time { return l.opens.open[t.id].went }
	slices.SortFunc(kept, func(a, b *talk) int { return cmp.Or(went(a).Compare(went(b)), cmp.Compare(a.id, b.id)) })
	for i := 0; i < len(kept) && taken+len(kept)-i > maxOpen; i++ {
		l.letGo(kept[i])
	}
}
