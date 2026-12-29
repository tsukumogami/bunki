package watch

import (
	"time"

	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

const (
	// maxPlaced is how many conversations placed remembers the calls of, and
	// maxPlaces how many calls of all of them together. The biggest conversation
	// seen had 8,700. TestWhatPlacesCost holds what one costs in memory.
	maxPlaced = 32
	maxPlaces = 50_000
)

// placed is where the records have the calls of the conversations that were read
// through a route, by the page's id for the session: no words of a call, only its ids
// and its lines' places. A conversation is in it for lingers after the last such read
// of it or of one of its agents', open on the feed or not. Nothing is read because of
// it. The Loop's lock guards it.
type placed struct {
	by map[string]*placedTalk
	n  int // the calls of all of them
}

// placedTalk is one conversation's calls, by its agents' ids and with "" for its own,
// and then by the page's id for the call.
type placedTalk struct {
	task  tasks.Task
	read  time.Time
	calls map[string]map[string]transcript.CallPlace
	n     int
}

func (p *placedTalk) add(agent string, calls []transcript.CallPlace) {
	if p.calls[agent] == nil {
		p.calls[agent] = make(map[string]transcript.CallPlace, len(calls))
	}
	was := len(p.calls[agent])
	for _, c := range calls {
		p.calls[agent][c.ID] = c
	}
	p.n += len(p.calls[agent]) - was
}

// note takes in a read of task's conversation, or with agent set of that agent's, that
// found calls. One that found none takes no place of its own. Past a bound the
// conversation read longest ago goes first. One that's past it alone keeps what this
// read found, the newest calls of that.
func (p *placed) note(now time.Time, task tasks.Task, agent string, calls []transcript.CallPlace) {
	id := task.Entry.ID
	t := p.by[id]
	if t == nil && len(calls) == 0 {
		return
	}
	if t == nil || !sameRecord(t.task, task) {
		t = p.start(task)
	}
	t.read = now
	was := t.n
	t.add(agent, calls)
	p.n += t.n - was
	if t.n > maxPlaces {
		t = p.start(task)
		t.read = now
		t.add(agent, calls[max(0, len(calls)-maxPlaces):])
		p.n += t.n
	}
	for len(p.by) > maxPlaced || p.n > maxPlaces {
		oldest := ""
		for other, o := range p.by {
			if other != id && (oldest == "" || o.read.Before(p.by[oldest].read)) {
				oldest = other
			}
		}
		p.drop(oldest)
	}
}

// start has the conversation begin anew, with no calls.
func (p *placed) start(task tasks.Task) *placedTalk {
	p.drop(task.Entry.ID)
	if p.by == nil {
		p.by = map[string]*placedTalk{}
	}
	t := &placedTalk{task: task, calls: map[string]map[string]transcript.CallPlace{}}
	p.by[task.Entry.ID] = t
	return t
}

func (p *placed) drop(id string) {
	if t := p.by[id]; t != nil {
		p.n -= t.n
		delete(p.by, id)
	}
}

// forget drops the conversations whose last read is lingers ago. The clock may have
// been set back since a read, which then counts as over too.
func (p *placed) forget(now time.Time) {
	for id, t := range p.by {
		if since := now.Sub(t.read); since >= lingers || since < 0 {
			p.drop(id)
		}
	}
}

// NoteCalls notes that a route read task's conversation, or with agent set that
// agent's, and where the record has the calls it found. A conversation that's open or
// still kept has those of an earlier part or of an agent, which the Loop doesn't read,
// for as long as it is.
func (l *Loop) NoteCalls(task tasks.Task, agent string, calls []transcript.CallPlace) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.placed.forget(now)
	// An answer that took long can be of the harness session before the one niwa lists,
	// whose calls nobody can ask for. While niwa lists neither, what's known stays.
	of, listed := l.known.byID[task.Entry.ID]
	if p := l.placed.by[task.Entry.ID]; !listed && p != nil {
		of = p.task
	} else if !listed {
		of = task
	}
	if sameRecord(of, task) {
		l.placed.note(now, task, agent, calls)
	}
	if t := l.reading(task); t != nil {
		t.notes(agent, calls)
	}
}

// MovedCall notes that a call was found at place, elsewhere than where it was known to
// be. It's no read of the conversation, so it keeps nothing for longer.
func (l *Loop) MovedCall(task tasks.Task, agent string, place transcript.CallPlace) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t := l.placed.by[task.Entry.ID]; t != nil && sameRecord(t.task, task) {
		if _, known := t.calls[agent][place.ID]; known {
			t.calls[agent][place.ID] = place
		}
	}
	if t := l.reading(task); t != nil {
		t.notes(agent, []transcript.CallPlace{place})
	}
}

// reading is the talk of task's conversation while it's open or kept, else nil. The
// Loop's lock is held.
func (l *Loop) reading(task tasks.Task) *talk {
	if t := l.talks.by[task.Entry.ID]; t != nil && t.read() && sameRecord(t.task, task) {
		return t
	}
	return nil
}

// Call says where the record has a call of session id's conversation, or with agent
// set of that agent's, by the id the page has for it, and which task the session is,
// or was when niwa last listed it. The place is empty for a call that isn't known of.
// known is false when nothing is known of the conversation: no window has it open, it's
// no longer kept, and no route found a call in it in the last lingers, or niwa no
// longer lists it.
func (l *Loop) Call(id, agent, call string) (task tasks.Task, place transcript.CallPlace, known bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t := l.talks.by[id]; t != nil && t.read() {
		if place, known = t.calls[agent][call]; known {
			return t.task, place, true
		}
		task, known = t.task, true
	}
	l.placed.forget(l.now())
	p, listed := l.placed.by[id], l.known.byID[id]
	if p == nil || !sameRecord(p.task, listed) || known && !sameRecord(p.task, task) {
		return task, transcript.CallPlace{}, known
	}
	if !known {
		task = listed
	}
	return task, p.calls[agent][call], true
}
