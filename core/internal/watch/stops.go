package watch

import (
	"path/filepath"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/waits"
)

// answerWait is how long after a stop was seen its mark can be kept back for
// koto's answers and the closing message. Past it the mark shows alone as soon as
// the stop is settled, and the answers follow in a commit of their own.
const answerWait = 1500 * time.Millisecond

// niwaAuto is the only mode of niwa's that koto's answer can turn on.
const niwaAuto = "auto"

// hold is one stop that isn't shown yet, or not whole. It begins with the look
// that finds the session idle with no work running, and the session's entry goes
// on saying what it did, Working or what the session waited on. The stop is settled
// once the marker says it's the person's turn: with the turn-end line, or
// marks.IdleSettle after the session went idle. It's answered once every read asked
// for it is back or has failed. When it's both, the mark, the wait, the mode and
// the closing message go into one commit. A session that works again first never
// shows the stop.
//
// A question, a dialog and a permission request aren't held: the record that
// tells of one is all its line needs.
type hold struct {
	// session is the harness session that stopped, and since when it went idle.
	// A later time is another stop.
	session string
	since   time.Time

	// opened is when a look first found it.
	opened time.Time

	// lined is set once the turn-end line was seen.
	lined bool

	// marked is set once the mark shows without koto's answers.
	marked bool

	// before is the entry whose mark, and what goes with it, is told until then:
	// the last one, with what the session waited on, when no look saw it work
	// since, and otherwise one that only says it works.
	before store.Session
}

// phase is how a look last found the session of an entry, one that couldn't tell
// left out.
type phase struct {
	session string
	mark    string
	busy    bool // Working, and not merely idle for too short a time or with work running
}

// followStops opens and drops holds by the statuses just worked out, and finds the
// signs for a listing in how the sessions moved. publish comes after it, and
// startHeld after that. The Loop's lock is held.
func (l *Loop) followStops() {
	now := l.now()
	phases, listed := map[string]phase{}, map[string]bool{}
	for _, t := range l.known.tasks {
		id, session := t.Entry.ID, t.Session.SessionID
		listed[session] = true
		h := l.holds[id]
		if h != nil && h.session != session {
			delete(l.holds, id)
			h = nil
		}
		before := l.phases[id]
		if before.session != session {
			before = phase{session: session}
		}
		st, ok := l.statuses[id]
		if !ok || st.session != session || st.mark.Mark == pagedata.MarkUnknown {
			phases[id] = before
			continue
		}
		mark, idle := st.mark.Mark, st.idle
		is := phase{session: session, mark: mark, busy: mark == pagedata.MarkWorking && idle == nil}
		phases[id] = is
		left := before.mark == pagedata.MarkWaiting && mark != pagedata.MarkWaiting
		if left {
			l.left[session] = now
		}
		if begins := before.mark != "" && is.busy && !before.busy; begins || left {
			l.signTurn(t, now)
		}
		later := h == nil || idle != nil && idle.Since.After(h.since)
		switch {
		case mark == pagedata.MarkWorking && idle != nil && !idle.WorkRunning:
			if later {
				l.hold(t, st, now)
			}
		case mark == pagedata.MarkYourTurn:
			// One that's already at its turn at the first look didn't stop just now.
			stopped := before.mark == pagedata.MarkWorking || before.mark == pagedata.MarkWaiting
			if h == nil && stopped || h != nil && later {
				l.hold(t, st, now)
			}
		default:
			delete(l.holds, id)
		}
	}
	l.phases = phases
	for id := range l.holds {
		if _, listed := l.known.byID[id]; !listed {
			delete(l.holds, id)
		}
	}
	for session := range l.left {
		if !listed[session] {
			delete(l.left, session)
		}
	}
	for session := range l.koto.modes {
		if !listed[session] {
			delete(l.koto.modes, session)
		}
	}
}

// hold opens a hold for t's stop. What was read for a stop before it says nothing
// of this one. The Loop's lock is held.
func (l *Loop) hold(t tasks.Task, st status, now time.Time) {
	id := t.Entry.ID
	h := &hold{session: st.session, opened: now, before: store.Session{Mark: pagedata.MarkWorking}}
	if was := l.holds[id]; was != nil && !was.marked {
		h.before = was.before
	} else if was := l.phases[id]; was.session == st.session && was.mark == pagedata.MarkWaiting {
		v, _ := l.cfg.Store.Get(store.SessionKey(id))
		if e, _ := v.(store.Session); e.Mark == pagedata.MarkWaiting {
			h.before = e
		}
	}
	if st.idle != nil {
		h.since = st.idle.Since
	}
	l.holds[id], l.opened = h, true
	l.koto.stops[id].end()
	delete(l.koto.stops, id)
	if talk := l.talks.by[id]; talk != nil {
		talk.finish = nil
	}
}

// signTurn has the sessions listed as t's session begins a turn or leaves a
// request, a question or a dialog, when its next stop may turn on what niwa says
// of its mode. That stop then finds a recent listing. The Loop's lock is held.
func (l *Loop) signTurn(t tasks.Task, now time.Time) {
	if l.koto.stops == nil || l.koto.Modes == nil || t.Session.NiwaMode != niwaAuto {
		return
	}
	if shown, _ := l.shows(t.Entry.WorkspaceRoot, t.Entry.ID); !shown {
		return
	}
	if mode, asked := l.koto.modes[t.Session.SessionID]; !asked || mode.ByNiwa(now) {
		l.list.signed = true
	}
}

// held is the hold of the session's stop, nil when its entry shows all there is.
// While the session's record can't be read, or once niwa lists another harness
// session there, the entry says that. The Loop's lock is held.
func (l *Loop) held(id string) *hold {
	h := l.holds[id]
	if h == nil || l.known.byID[id].Session.SessionID != h.session || l.statuses[id].session != h.session || l.statuses[id].mark.Mark == pagedata.MarkUnknown {
		return nil
	}
	return h
}

// settled says whether the marker says the held stop is one. The Loop's lock is
// held.
func (l *Loop) settled(id string) bool {
	return l.statuses[id].mark.Mark == pagedata.MarkYourTurn
}

// past says whether h's mark has been kept back for as long as it can be. The Loop
// goes by its ticks, so it takes the one nearest to that time.
func (h *hold) past(now time.Time) bool { return now.Sub(h.opened)+Tick/2 >= answerWait }

// letStops ends the holds of the stops that can be shown whole, and has those that
// have waited too long show their mark. It also asks for a listing where a mode
// needs a newer one. publish calls it between follow and the entries. The Loop's
// lock is held.
func (l *Loop) letStops() {
	now := l.now()
	for _, s := range l.koto.stops {
		if shown, _ := l.shows(s.task.Entry.WorkspaceRoot, s.task.Entry.ID); !shown {
			continue
		}
		if need, turns := l.turnsOnNiwa(s, now); turns && !l.list.covers(need) {
			l.list.signed = true
		}
	}
	for id := range l.holds {
		h, t := l.held(id), l.known.byID[id]
		if h == nil {
			continue
		}
		if idle := l.statuses[id].idle; idle != nil && idle.TurnEnded && !h.lined {
			h.lined = true
			l.closeAgain(id)
		}
		if !l.settled(id) {
			continue
		}
		shown, _ := l.shows(t.Entry.WorkspaceRoot, id)
		heard := !shown || l.heard(id, h, now)
		switch {
		case heard && (!shown || h.past(now) || l.closed(id)):
			delete(l.holds, id)
		case h.past(now):
			h.marked = true
		}
	}
}

// tellStops notes which sessions the entries come to show as stopped, by which the
// needs of their trees are read next. The Loop's lock is held.
func (l *Loop) tellStops() {
	k := &l.koto
	if k.stops == nil {
		return
	}
	told := map[string]string{}
	for _, t := range l.known.tasks {
		session := t.Session.SessionID
		if _, twice := told[session]; twice {
			continue
		}
		state := k.states[session]
		if h := l.holds[t.Entry.ID]; h != nil && !h.marked {
			state = "held"
		}
		if told[session] = state; state == "stopped" && k.told[session] != state {
			k.moves++
			k.halted[session] = k.moves
		}
	}
	k.told = told
	for session := range k.halted {
		if _, listed := told[session]; !listed {
			delete(k.halted, session)
		}
	}
}

// closeAgain has the closing message of the session's stop read once more, since
// the last read may have begun before the turn's last lines were written. The
// Loop's lock is held.
func (l *Loop) closeAgain(id string) {
	t := l.talks.by[id]
	if t == nil || t.finish == nil || t.finish.got.Ended {
		return
	}
	t.finish.read, t.finish.stood = false, t.finish.count
}

// heard says whether every read of koto's and niwa's that h's stop asked for is
// back or has failed. Once the mark shows, the first answer will do: with a log
// that moves all the time another read is always owed. The Loop's lock is held.
func (l *Loop) heard(id string, h *hold, now time.Time) bool {
	k := &l.koto
	s := k.stops[id]
	switch {
	case s == nil || !s.named || k.tooOld || l.kotoLate() || s.wait.failed:
		return true
	case !s.answered || !h.marked && (s.wait.due || s.wait.run != nil):
		return false
	case !s.moded || s.mode.failed:
		return true
	case !s.known:
		return false
	}
	need, turns := l.turnsOnNiwa(s, now)
	return !turns || l.list.last != nil && l.list.last.knows(need)
}

// turnsOnNiwa says whether what koto answered of s's mode leaves it to niwa's
// facts, and since when a listing has to be to tell them: a person may have used
// the session up to its newest prompt, and up to when it last left a request, a
// question or a dialog. The Loop's lock is held.
func (l *Loop) turnsOnNiwa(s *stop, now time.Time) (need time.Time, turns bool) {
	if !s.moded || !s.known || s.task.Session.NiwaMode != niwaAuto || !s.value.ByNiwa(now) {
		return time.Time{}, false
	}
	need = s.prompted
	if left := l.left[s.task.Session.SessionID]; left.After(need) {
		need = left
	}
	return need, true
}

// closed says whether the closing message of the session's stop is read, as far as
// its record goes by now. The Loop's lock is held.
func (l *Loop) closed(id string) bool {
	if l.Talks == nil {
		return true
	}
	t := l.talks.by[id]
	if t == nil || t.finish == nil {
		return false
	}
	s := t.finish
	return !s.failed.IsZero() || s.read && (s.got.Ended || !s.moved)
}

// startHeld starts what the stops just found need at once, and not with the next
// tick. The Loop's lock is held.
func (l *Loop) startHeld() {
	if !l.opened {
		return
	}
	l.opened = false
	now := l.now()
	if l.koto.stops != nil && !l.kotoLate() {
		l.startReads(now)
	}
	if l.Talks != nil {
		l.startTalks(now)
	}
}

// showLate publishes once a settled stop's mark has been kept back for long enough.
// The Loop's lock is held.
func (l *Loop) showLate(now time.Time) {
	for id := range l.holds {
		if h := l.held(id); h != nil && !h.marked && l.settled(id) && h.past(now) {
			l.publish()
			return
		}
	}
}

// holdsJumped has the holds go by a clock that was set, and what a listing has to be
// newer than: with a time that's yet to come no listing would do, and one would run
// after another until then. The Loop's lock is held.
func (l *Loop) holdsJumped(now time.Time) {
	for _, h := range l.holds {
		h.opened = now
	}
	for session, left := range l.left {
		if left.After(now) {
			l.left[session] = now
		}
	}
	for _, s := range l.koto.stops {
		if s.prompted.After(now) {
			s.prompted = now
		}
	}
}

// describeHeld has the entry of a held stop say what it did until its mark can show.
// A card or a question bunki holds isn't kept, since a person could still answer it.
// The Loop's lock is held.
func (l *Loop) describeHeld(e *store.Session) {
	if h := l.held(e.ID); h != nil && !h.marked {
		b := h.before
		e.Mark, e.Wait, e.DialogNeeds, e.Notice, e.WaitAnswer = b.Mark, b.Wait, b.DialogNeeds, b.Notice, b.WaitAnswer
	}
}

// urgent says whether a read of s's wait, or of its mode, goes before every other
// that's owed: one for a stop that's held, and the first for any that was seen to
// stop. The Loop's lock is held.
func (l *Loop) urgent(s *stop, r *reading) bool {
	return l.held(s.task.Entry.ID) != nil || r == &s.wait && s.fresh && s.wait.began.IsZero()
}

// lookStops looks for stops between the slow looks, for the sessions a window
// shows. While a stop waits to be settled it takes a whole look at the harness's
// records. Otherwise it only asks whether the files a stop would show in have
// changed: the status records of the sessions that work or whose stop is held, and
// the job states of the ones idle with work running. The Loop's lock is held.
func (l *Loop) lookStops(now time.Time) {
	p := l.places[harness]
	if l.Status == nil || p == nil || p.busy || !p.looked {
		return
	}
	whole := false
	sessions, idle := map[string]bool{}, map[string]bool{}
	for _, t := range l.known.tasks {
		id, session := t.Entry.ID, t.Session.SessionID
		st := l.statuses[id]
		h := l.held(id)
		if st.session != session || h == nil && st.mark.Mark != pagedata.MarkWorking {
			continue
		}
		if shown, _ := l.shows(t.Entry.WorkspaceRoot, id); !shown {
			continue
		}
		whole = whole || h != nil && !l.settled(id)
		sessions[session] = true
		if st.idle != nil && st.idle.WorkRunning {
			idle[session] = true
		}
	}
	if len(sessions) == 0 {
		return
	}
	jobs := l.jobLooks()
	p.busy, p.out, p.skipped = true, now, false
	ts := l.known.tasks
	go func() {
		if whole || l.moved(p, sessions, idle, jobs) {
			l.lookHarness(p, ts, jobs)
			return
		}
		if ts, jobs, skipped := l.backFromStops(p); skipped {
			l.lookHarness(p, ts, jobs)
		}
	}()
}

// backFromStops notes that a look for stops found nothing. When it kept a slow look
// from being made, that one takes its place at once, over the sessions and the jobs
// it returns: with a folder that answers slowly, there may be a look for stops out
// each time a slow look is due.
func (l *Loop) backFromStops(p *place) (ts []tasks.Task, jobs []jobLook, skipped bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, late := l.back(p); late {
		l.publish()
	}
	if !p.skipped {
		return nil, nil, false
	}
	p.busy, p.out, p.skipped = true, l.now(), false
	return l.known.tasks, l.jobLooks(), true
}

// moved says whether a status record of sessions, or a job state of idle, isn't as
// the last look at it found it. Only the look under way calls it, without the
// Loop's lock.
func (l *Loop) moved(p *place, sessions, idle map[string]bool, jobs []jobLook) bool {
	changed := func(path string) bool {
		info, err := l.look(path)
		return err != nil || !same(p.read[path].info, info)
	}
	dir := filepath.Join(l.HarnessHome, "sessions")
	for path, f := range p.read {
		if sessions[f.field] && filepath.Dir(path) == dir && changed(path) {
			return true
		}
	}
	for _, j := range jobs {
		if idle[j.session] && changed(j.path) {
			return true
		}
	}
	return false
}

// shownStop is the mark a stop's reads go by: a held stop is one at its turn. The
// Loop's lock is held.
func (l *Loop) shownStop(id, mark string) (at string, stopped bool) {
	if l.held(id) != nil {
		mark = pagedata.MarkYourTurn
	}
	return mark, waits.Stopped(mark)
}
