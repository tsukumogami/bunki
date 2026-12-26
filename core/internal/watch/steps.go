package watch

import (
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/steps"
	"github.com/tsukumogami/bunki/core/internal/store"
)

// stepsCycle is how long after a read of a session's workflow steps began the
// next one does, as long as the page waits between two of its own.
const stepsCycle = 5 * time.Second

// stepsOf is one open session whose workflow steps are read. A session whose
// folder is another one is another.
type stepsOf struct {
	path  string
	shown bool

	// began is when the last read did, zero when one is owed. out is set while
	// it hasn't come back.
	began time.Time
	out   bool

	// answered is set once answer is there: the last read's, or that it can't
	// be read.
	answered bool
	answer   steps.Answer
}

// followSteps brings the sessions whose steps are read in line with what's
// listed and open. It starts no read. The Loop's lock is held.
func (l *Loop) followSteps() {
	k := &l.koto
	if k.Steps == nil {
		return
	}
	stands := map[string]bool{}
	for _, t := range l.known.tasks {
		id := t.Entry.ID
		open := l.opens.open[id]
		if open == nil {
			continue
		}
		stands[id] = true
		if s := k.steps[id]; s == nil || s.path != t.Session.InstancePath {
			k.steps[id] = &stepsOf{path: t.Session.InstancePath}
		}
		k.steps[id].shown = open.counts
	}
	for id := range k.steps {
		if !stands[id] {
			delete(k.steps, id)
		}
	}
}

// passSteps lets the turns go by that came while no window had a session open whose
// answer is kept, so that a feed that finds that answer sets off no read by coming:
// the next turn does. The Loop's lock is held.
func (l *Loop) passSteps(now time.Time) {
	for _, s := range l.koto.steps {
		if !s.shown && !s.out && s.answered {
			s.began = s.began.Add(now.Sub(s.began).Truncate(stepsCycle))
		}
	}
}

// askSteps starts the reads whose turn it is, and says whether one ran out of
// time. None starts for a session whose last one hasn't come back, so a folder
// that hangs holds up no more than one. The Loop's lock is held.
func (l *Loop) askSteps(now time.Time) (changed bool) {
	for _, s := range l.koto.steps {
		switch {
		case s.out && now.Sub(s.began) >= limit && s.answer.Status != pagedata.StepsUnreadable:
			s.answered, s.answer = true, steps.Answer{Status: pagedata.StepsUnreadable}
			changed = true
		case !s.out && s.shown && now.Sub(s.began) >= stepsCycle:
			l.readSteps(s, now)
		}
	}
	return changed
}

// readSteps has a read of s's steps run, or joins one that does. The folder is
// looked at first, apart from the Loop, since that can hang. The Loop's lock is
// held.
func (l *Loop) readSteps(s *stepsOf, now time.Time) {
	k := &l.koto
	koto, folder, life := k.Koto, k.folder, l.life
	s.began, s.out = now, true
	k.out++
	took := func(answer steps.Answer, read bool) {
		l.mu.Lock()
		defer l.mu.Unlock()
		k.out--
		s.out = false
		if !read {
			s.began = time.Time{} // No slot was free. The next tick tries again.
			return
		}
		s.answered, s.answer = true, answer
		l.publish()
	}
	go func() {
		dir, answer, run := folder(s.path)
		if !run {
			took(answer, true)
			return
		}
		if !koto.Steps(life, dir, func(r Read[steps.Answer]) { took(r.Answer, true) }) {
			took(steps.Answer{}, false)
		}
	}()
}

// putSteps puts an entry in put for each session whose steps were read. The
// Loop's lock is held.
func (l *Loop) putSteps(put map[store.Key]store.Value) {
	for id, s := range l.koto.steps {
		if s.answered {
			put[store.StepsKey(id)] = store.Steps{Status: s.answer.Status, Runs: s.answer.Runs}
		}
	}
}

// stepsJumped has the steps reads go by a clock that was set. The Loop's lock is
// held.
func (l *Loop) stepsJumped(now time.Time) {
	for _, s := range l.koto.steps {
		if s.out || s.began.After(now) {
			s.began = now
		}
	}
}

// stepsFolder is steps.Folder, or a test's.
type stepsFolder func(path string) (kotorun.Dir, steps.Answer, bool)
