package watch

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// Talks is how the Loop reads conversations. Its functions are called with the
// Loop's lock released, Read and Closing each from a goroutine of its own.
type Talks struct {
	// Slots has room for as many conversations as are read at a time. The
	// conversation route takes its places from it too.
	Slots chan struct{}

	// Read reads window w of a session's conversation, permission lines
	// included, and says where the record has its calls.
	Read func(ctx context.Context, t tasks.Task, w pagedata.ConversationWindow) (pagedata.Conversation, []transcript.CallPlace)

	// Lines tells the permission lines Read would put in the conversation from
	// any others. It reads no file.
	Lines func(t tasks.Task) string

	// Closing reads how the session's last turn ended.
	Closing func(t tasks.Task) Ending
}

// Ending is how a record says its session's last turn ended.
type Ending struct {
	// Closing is the turn's closing message, nil when it has none.
	Closing *store.Closing

	// Ended is whether the record has the line the harness writes last in a
	// turn. Without it more of the turn may still come.
	Ended bool
}

// noAnswer is the error of a conversation that has been open for as long as limit
// says with nothing read of it.
const noAnswer = "the conversation couldn't be read in 10 seconds"

// readFailed is the error of a conversation whose read panicked.
const readFailed = "reading the conversation failed unexpectedly"

// talks is what the Loop knows of conversations. The Loop's lock guards it.
type talks struct {
	// by holds each session that's open or stopped, and each that was while
	// niwa still lists it, by the page's id.
	by map[string]*talk

	// base and named make the names of records. base is another one each time
	// bunki-core starts, which may have missed a record that changed.
	base  string
	named int

	// changed is when each session's status last changed, as the harness's
	// records have it, by the harness's session.
	changed map[string]string

	// closing is the read of a closing message under way, nil once it's given
	// up on.
	closing *closingRead

	// round is the looks of the last tick while they're taken one after
	// another, nil once they're done.
	round *talkRound
}

// talkRound is one tick's looks at conversations' records. left are the ones to
// look at yet.
type talkRound struct{ left []*talk }

// talk is one session's conversation. It's kept for as long as the session is
// listed or open, so that a record that got shorter while no window showed it is
// known to have, and while something is out for it, so that nothing is sent
// after one that hangs.
type talk struct {
	id     string
	task   tasks.Task // as last listed
	listed bool

	// open is set while a window has the conversation open and it has one of
	// the maxOpen places, kept for lingers after that, and turned while it's
	// open and turned away for want of a place. It's read while it's open or
	// kept.
	open, kept, turned bool

	// opening counts the times reading it began or ended. opened is when it
	// began last, or when the clock jumped since.
	opening int
	opened  time.Time

	// looking is set while a look at the record is out. lookedAt is when the
	// last look began, or when the conversation was opened or the clock jumped,
	// if that was later: startTalks holds closing messages back for the first
	// look at an opened one, for limit at most from then. looked is set once a
	// look has come back since the conversation was opened. found is what the
	// last one found, nil for no record, and lines the permission lines there
	// were then.
	looking  bool
	lookedAt time.Time
	looked   bool
	found    fs.FileInfo
	lines    string

	// record is the name of the record last seen, and seen what it was then.
	// Both are empty when there's no record.
	record string
	seen   fs.FileInfo

	// start is where the entry's items start, and asked the earliest start a
	// window had asked for when it was read, both nil for none. refused are
	// the starts the record has no window at. All are of this record.
	start   *int64
	asked   *int64
	refused map[int64]bool

	// want has the conversation read whatever the look finds. reading is the
	// read under way, nil once it's given up on.
	want    bool
	reading *talkRead

	// count numbers the reads, stood is the number of the newest one that
	// stands, and out how many haven't come back, closing messages' included.
	count, stood, out int

	// of is what the last read was of, ended when it ended, and failed set
	// when it was given up on.
	of     talkOf
	ended  time.Time
	failed bool

	// value is the entry, nil while there's none, and from the session its items
	// were read for.
	value *store.Talk
	from  tasks.Task

	// calls says where a record has the calls of a conversation, those of the
	// earlier parts a page read included, by the id the page has for a call: the
	// session's own under "", and those of each of its agents a page read under the
	// agent's id. It lasts as long as the conversation is read, whatever becomes of
	// the record.
	calls map[string]map[string]transcript.CallPlace

	// finish is the stop the session is in, nil while it isn't at its turn.
	finish *finish
}

// talkOf is what a read is of: the record as a look found it before the read
// began, and the permission lines. A look that finds another has the
// conversation read again. The two looks are compared with each other and never
// with a time: a line written just after a read began can carry a time from
// just before it.
type talkOf struct {
	info  fs.FileInfo
	lines string
}

// talkRead is one read of a conversation.
type talkRead struct {
	n       int
	opening int
	at      time.Time
	task    tasks.Task
	of      talkOf
	record  string

	// asks are the starts to try, the earliest first, and start is where the
	// entry starts now.
	asks  []int64
	start *int64

	// refused are the asks there's no window at.
	refused []int64
}

// finish is one time a session stopped, as its closing message is read for it,
// from when it's at its turn until it isn't or leaves the list. A stop is what
// koto is asked about.
type finish struct {
	// session is the harness session that stopped, and changed is the talks'
	// changed for it, empty while that isn't known. Another one is another
	// stop, also when no look came between the two.
	session, changed string

	// count and stood are a talk's, for the reads of the closing message.
	count, stood int

	// read is set once a read has come back. info is the record as it was
	// right before, and got what it said.
	read bool
	info fs.FileInfo
	got  Ending

	// moved is set when a look begun after that read found another record than
	// info.
	moved bool

	// failed is when a read was given up on, zero when the last one wasn't.
	failed time.Time
}

// closingRead is one read of the closing message of a stop.
type closingRead struct {
	t    *talk
	s    *finish
	n    int
	at   time.Time
	task tasks.Task
}

// showTalks takes in what windows show now. A conversation is read while a window
// has it open and for lingers after, and a stopped session's closing message
// while a window shows its workspace or has it open. opened are the sessions a
// person just opened: one that couldn't be read is tried again for them, and one
// that was only kept is read anew. What was kept may be older than the record by
// as much as a look and a read take. The Loop's lock is held.
func (l *Loop) showTalks(opened []string) {
	if l.Talks == nil {
		return
	}
	for _, id := range opened {
		if t := l.talks.by[id]; t != nil && t.kept {
			l.letGo(t)
		}
	}
	l.openTalks()
	for _, id := range opened {
		if t := l.talks.by[id]; t != nil && t.open && t.value != nil && t.value.Status != pagedata.StatusOK {
			t.want = true
		}
	}
}

// openTalks brings the conversations in line with what's listed and what the
// windows have open. The Loop's lock is held.
func (l *Loop) openTalks() {
	for id, s := range l.opens.open {
		// One niwa has never listed has no record to look for.
		if t, ok := l.known.byID[id]; ok && s.counts {
			l.talk(id, t)
		}
	}
	l.placeTalks()
	for id, t := range l.talks.by {
		task, listed := l.known.byID[id]
		if listed {
			t.lists(task)
		} else {
			t.finish = nil
		}
		if t.listed != listed {
			t.listed = listed
			l.commitTalk(t)
		}
		if !listed && !t.read() && !t.turned && !t.looking && t.out == 0 {
			delete(l.talks.by, id)
		}
	}
}

// read says whether the conversation is being read.
func (t *talk) read() bool { return t.open || t.kept }

// openTalk gives a conversation a window has open one of the places. One that
// was kept goes on as it was: a new feed names what an ended one had open. The
// Loop's lock is held.
func (l *Loop) openTalk(t *talk) {
	if !t.kept {
		// What a turned away one says stands until it's read.
		t.opening++
		t.value = nil
		t.looked, t.want = false, true
		t.opened = l.now()
		t.lookedAt = t.opened
	}
	t.open, t.kept, t.turned = true, false, false
}

// turnAway has the entry of a conversation a window has open say that there's no
// place for it. The Loop's lock is held.
func (l *Loop) turnAway(t *talk) {
	if t.turned {
		return
	}
	l.letGo(t)
	t.turned = true
	t.value = &store.Talk{Status: pagedata.StatusUnreadable, Error: tooManyOpen}
	l.commitTalk(t)
}

// letGo ends the reading of a conversation and drops its entry, if there's any.
// The Loop's lock is held.
func (l *Loop) letGo(t *talk) {
	if !t.read() && !t.turned {
		return
	}
	t.opening++
	t.open, t.kept, t.turned = false, false, false
	t.value, t.start, t.asked, t.refused, t.calls = nil, nil, nil, nil, nil
	l.cfg.Store.Commit(nil, []store.Key{store.TalkKey(t.id)})
}

// talk is the session's talk, made when there's none. The Loop's lock is held.
func (l *Loop) talk(id string, task tasks.Task) *talk {
	t := l.talks.by[id]
	if t == nil {
		t = &talk{id: id, task: task, listed: true}
		if l.talks.by == nil {
			l.talks.by = map[string]*talk{}
			l.talks.base = rand.Text()
		}
		l.talks.by[id] = t
	}
	return t
}

// lists notes how the session is listed now. The Loop's lock is held.
func (t *talk) lists(task tasks.Task) {
	if !sameRecord(task, t.task) {
		// Another harness session, with a record of its own.
		t.looked, t.want = false, true
		t.calls = nil
	}
	t.task = task
}

// sameRecord says whether a and b have their conversation in the same place.
func sameRecord(a, b tasks.Task) bool {
	return a.Session.SessionID == b.Session.SessionID && a.Session.InstancePath == b.Session.InstancePath
}

// commitTalk puts the conversation's entry in the store, when it has one. The
// Loop's lock is held.
func (l *Loop) commitTalk(t *talk) {
	if t.value == nil {
		return
	}
	v := *t.value
	v.Unlisted = !t.listed
	l.cfg.Store.Commit(map[store.Key]store.Value{store.TalkKey(t.id): v}, nil)
}

// lookTalks has the record of every open conversation looked at, and with the
// slow looks that of every stopped session whose turn may not be written yet.
// It gives up on reads that are late and starts the ones that are due. The
// Loop's lock is held.
func (l *Loop) lookTalks(now time.Time, slow bool) {
	if l.Talks == nil {
		return
	}
	l.openTalks()
	if c := l.talks.closing; c != nil && now.Sub(c.at) >= limit {
		l.talks.closing, c.s.failed = nil, now
		<-l.Talks.Slots
	}
	var left, looks []*talk
	late := l.talks.round != nil
	if late {
		// One of its looks hangs or is slow. Those it didn't get to are due.
		left, l.talks.round.left = l.talks.round.left, nil
	}
	for _, t := range l.talks.by {
		if r := t.reading; r != nil && now.Sub(r.at) >= limit {
			t.reading, t.of, t.failed, t.ended = nil, r.of, true, now
			<-l.Talks.Slots
		}
		open := t.read()
		if open && t.value == nil && now.Sub(t.opened) >= limit {
			// Its look or its read hangs, or it can't be read yet: as many
			// reads are out for it as may be, or others have the slots.
			t.value = &store.Talk{Status: pagedata.StatusUnreadable, Error: noAnswer}
			l.commitTalk(t)
		}
		if (open || slow || slices.Contains(left, t)) && l.wantsLook(t) {
			t.lookedAt = now
			looks = append(looks, t)
		}
	}
	l.lookRound(looks, late)
	l.startTalks(now)
}

// talksJumped has the conversation reads go by a clock that was set: what was
// under way hasn't been for all that time. The Loop's lock is held.
func (l *Loop) talksJumped(now time.Time) {
	if c := l.talks.closing; c != nil {
		c.at = now
	}
	for _, t := range l.talks.by {
		if t.reading != nil {
			t.reading.at = now
		}
		t.opened, t.lookedAt = now, now
	}
}

// recordOf is what's at the path of a session's record, nil for nothing that can
// be looked at.
func (l *Loop) recordOf(task tasks.Task) fs.FileInfo {
	if l.HarnessHome == "" {
		return nil
	}
	info, err := l.look(transcript.RecordPath(l.HarnessHome, task.Session.InstancePath, task.Session.SessionID))
	if err != nil {
		return nil
	}
	return info
}

// wantsLook says whether t's record is one to look at. While a look at it is out
// it isn't, so that looks that hang don't pile up. The Loop's lock is held.
func (l *Loop) wantsLook(t *talk) bool {
	s := t.finish
	return !t.looking && (t.read() || s != nil && s.read && !s.got.Ended && l.covered(t))
}

// lookRound looks at the records of looks. One goroutine takes them in turn,
// since with one for each nearly every look wakes a thread. late says that the
// round before isn't done yet. Then each gets a goroutine of its own, so looks
// that hang, however many, hold the others up until the next tick at most. The
// Loop's lock is held.
func (l *Loop) lookRound(looks []*talk, late bool) {
	l.talks.round = nil
	switch {
	case late:
		for _, t := range looks {
			t.looking = true // From now on, or the next tick could send another.
			go func() {
				l.mu.Lock()
				defer l.mu.Unlock()
				l.lookTalk(t)
			}()
		}
	case len(looks) > 0:
		l.talks.round = &talkRound{left: looks}
		go l.takeRound(l.talks.round)
	}
}

// takeRound takes the looks of r one after another. A tick that finds it late
// leaves it none.
func (l *Loop) takeRound(r *talkRound) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for len(r.left) > 0 {
		t := r.left[0]
		r.left = r.left[1:]
		// It may have been closed or dropped since the tick.
		if l.talks.by[t.id] == t && l.wantsLook(t) {
			l.lookTalk(t)
		}
	}
	if l.talks.round == r {
		l.talks.round = nil
	}
}

// lookTalk looks at t's record. The Loop's lock is held, but not during the look
// itself.
func (l *Loop) lookTalk(t *talk) {
	// The stop its session is in as the look begins, and the newest read of it
	// that stands then.
	s, stood := t.finish, 0
	if s != nil {
		stood = s.stood
	}
	task, opening, open := t.task, t.opening, t.read()
	t.looking = true
	l.mu.Unlock()
	info := l.recordOf(task)
	lines := ""
	if open {
		lines = l.Talks.Lines(task)
	}
	l.mu.Lock()
	t.looking = false
	if !sameRecord(task, t.task) {
		return
	}
	news := !same(t.found, info)
	t.found = info
	l.sees(t, info)
	if open && t.opening == opening {
		news = news || !t.looked || t.lines != lines
		t.looked, t.lines = true, lines
	}
	if s != nil && s.read && s.stood == stood {
		s.moved = !same(s.info, info)
	}
	if news { // A read that's due for anything else starts with the next tick.
		l.startTalks(l.now())
	}
}

// sees notes what's at the path of t's record, and gives the record another name
// when it isn't the one seen before, or is shorter. What's known by place in it
// is then forgotten. Only looks call it: they come back in the order they began.
// The Loop's lock is held.
func (l *Loop) sees(t *talk, info fs.FileInfo) {
	switch {
	case info == nil:
		t.record = ""
	case replaced(t.seen, info):
		l.rename(t)
	}
	t.seen = info
}

// rename gives t's record a name no record has had. The Loop's lock is held.
func (l *Loop) rename(t *talk) {
	l.talks.named++
	t.record = l.talks.base + "-" + strconv.Itoa(l.talks.named)
	t.start, t.asked, t.refused = nil, nil, nil
}

// asks are the starts windows ask for in t's record that are before the entry's
// and haven't been refused, the earliest first. The Loop's lock is held.
func (l *Loop) asks(t *talk) []int64 {
	var out []int64
	for _, w := range l.opens.windows {
		if w.Open != t.id || w.Start == nil || w.Record == "" || w.Record != t.record {
			continue
		}
		if at := *w.Start; (t.start == nil || at < *t.start) && !t.refused[at] {
			out = append(out, at)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// due says whether an open conversation should be read. The Loop's lock is held.
func (l *Loop) due(t *talk, now time.Time) bool {
	if !t.read() || !t.looked || t.reading != nil || t.out >= maxStuck {
		return false
	}
	if t.want || !same(t.of.info, t.found) || t.of.lines != t.lines {
		return true
	}
	if !t.failed && t.value != nil && t.value.Status == pagedata.StatusOK {
		return len(l.asks(t)) > 0
	}
	// A record can come to be readable with no sign of it at its own path. Until
	// it is, a start that's asked for is no reason to read: no read can answer it,
	// and each would be followed by another at once.
	since := now.Sub(t.ended)
	return since > idleGap || since < -jump
}

// closingDue says whether the closing message of t's stop should be read: once,
// and while the turn's last line isn't there again each time the record moved.
// The Loop's lock is held.
func (l *Loop) closingDue(t *talk, now time.Time) bool {
	s := t.finish
	if s == nil || t.out >= maxStuck || !l.covered(t) {
		return false
	}
	if !s.failed.IsZero() {
		since := now.Sub(s.failed)
		return since > idleGap || since < -jump
	}
	return !s.read || !s.got.Ended && s.moved
}

// covered says whether a window shows the session's workspace or has it open: a
// window can name an open session with another workspace, or with none. The
// Loop's lock is held.
func (l *Loop) covered(t *talk) bool {
	now, _ := l.shows(t.task.Entry.WorkspaceRoot, t.id)
	return now
}

// startTalks starts the reads that are due while there's a slot for them: the
// open conversations first, the one read longest ago before the others, and with
// none of them waiting one closing message at a time, so that a slot is left for
// a conversation someone opens. The Loop's lock is held.
func (l *Loop) startTalks(now time.Time) {
	var open, closing []*talk
	opening := false
	for _, t := range l.talks.by {
		if l.due(t, now) {
			open = append(open, t)
		}
		// One just opened is due as soon as its record has been looked at.
		since := now.Sub(t.lookedAt)
		opening = opening || t.open && !t.looked && since < limit && since > -jump
		if l.closingDue(t, now) {
			closing = append(closing, t)
		}
	}
	slices.SortFunc(open, func(a, b *talk) int {
		if a.open != b.open { // One that's only kept can wait.
			if a.open {
				return -1
			}
			return 1
		}
		return cmp.Or(a.ended.Compare(b.ended), cmp.Compare(a.id, b.id))
	})
	for _, t := range open {
		select {
		case l.Talks.Slots <- struct{}{}:
		default:
			return
		}
		t.count++
		r := &talkRead{n: t.count, opening: t.opening, at: now, task: t.task, record: t.record,
			of: talkOf{t.found, t.lines}, asks: l.asks(t), start: t.start}
		t.reading, t.want = r, false
		t.out++
		go l.readTalk(l.life, t, r)
	}
	if opening || l.talks.closing != nil || len(closing) == 0 {
		return
	}
	t := slices.MinFunc(closing, func(a, b *talk) int { return cmp.Compare(a.id, b.id) })
	select {
	case l.Talks.Slots <- struct{}{}:
	default:
		return
	}
	s := t.finish
	s.count++
	s.failed = time.Time{}
	c := &closingRead{t: t, s: s, n: s.count, at: now, task: t.task}
	l.talks.closing = c
	t.out++
	go l.readClosing(c)
}

// window reads the conversation from the earliest start asked for that there's a
// window at, else from where the entry starts, else its latest window.
func (l *Loop) window(ctx context.Context, r *talkRead) (doc pagedata.Conversation, calls []transcript.CallPlace) {
	defer func() {
		// A panic here would stop bunki-core.
		if recover() != nil {
			doc, calls = pagedata.Conversation{Status: pagedata.StatusUnreadable, Error: readFailed}, nil
		}
	}()
	for _, at := range r.asks {
		doc, calls = l.Talks.Read(ctx, r.task, pagedata.ConversationWindow{Mode: pagedata.WindowFrom, At: at})
		if doc.Status != pagedata.StatusOK || startsAt(doc, at) {
			return doc, calls
		}
		r.refused = append(r.refused, at)
	}
	// In place of one refused comes the latest window, which may do.
	switch latest := len(r.refused) > 0; {
	case latest && (r.start == nil || startsAt(doc, *r.start)):
		return doc, calls
	case r.start != nil:
		return l.Talks.Read(ctx, r.task, pagedata.ConversationWindow{Mode: pagedata.WindowFrom, At: *r.start})
	}
	return l.Talks.Read(ctx, r.task, pagedata.ConversationWindow{})
}

func startsAt(doc pagedata.Conversation, at int64) bool {
	return doc.Start == strconv.FormatInt(at, 10)
}

func (l *Loop) readTalk(ctx context.Context, t *talk, r *talkRead) {
	doc, calls := l.window(ctx, r)
	after := l.recordOf(r.task)
	l.mu.Lock()
	defer l.mu.Unlock()
	t.out--
	if t.reading == r {
		t.reading = nil
		<-l.Talks.Slots
	}
	l.tookTalk(t, r, doc, calls, after)
	l.startTalks(l.now())
}

// tookTalk takes in what the read r gave, unless something newer is known. A
// conversation whose record is gone or can't be read keeps the items it has, beside
// what went wrong. after is the record as it was when the read had ended. The Loop's
// lock is held.
func (l *Loop) tookTalk(t *talk, r *talkRead, doc pagedata.Conversation, calls []transcript.CallPlace, after fs.FileInfo) {
	if r.n < t.stood || r.opening != t.opening || !t.read() || !sameRecord(r.task, t.task) {
		return
	}
	if t.record != r.record || replaced(r.of.info, after) {
		// The items may be of either record. The next look names the new one.
		t.looked, t.want = false, true
		return
	}
	if r.start != nil && len(r.asks) == len(r.refused) && doc.Status == pagedata.StatusOK && !startsAt(doc, *r.start) {
		// The record was written over in place: nothing starts where it did.
		l.rename(t)
		t.want = true
		return
	}
	t.stood, t.of, t.ended, t.failed = r.n, r.of, l.now(), false
	v := store.Talk{}
	if t.value != nil && doc.Status != pagedata.StatusOK && sameRecord(t.from, t.task) {
		v = *t.value
	}
	v.Status, v.Error = doc.Status, doc.Error
	if doc.Status == pagedata.StatusOK {
		t.from = r.task
		t.notes("", calls)
		for _, at := range r.asks {
			if t.asked == nil || at < *t.asked {
				t.asked = &at
			}
		}
		for _, at := range r.refused {
			if t.refused == nil {
				t.refused = map[int64]bool{}
			}
			t.refused[at] = true
		}
		if at, err := strconv.ParseInt(doc.Start, 10, 64); err == nil {
			t.start = &at
		}
		v.Record, v.Start, v.Asked, v.Earlier = t.record, t.start, t.asked, doc.Earlier
		v.Items = make([]store.TalkItem, len(doc.Items))
		for i, it := range doc.Items {
			v.Items[i] = store.TalkItem{Item: it}
			if it.Kind != pagedata.KindPermission {
				v.Items[i].At = &it.Offset
			}
		}
	}
	t.value = &v
	l.commitTalk(t)
}

// notes keeps the places of calls of the session's own conversation, or with agent
// set of that agent's. The Loop's lock is held.
func (t *talk) notes(agent string, calls []transcript.CallPlace) {
	if len(calls) == 0 {
		return
	}
	if t.calls == nil {
		t.calls = map[string]map[string]transcript.CallPlace{}
	}
	if t.calls[agent] == nil {
		t.calls[agent] = map[string]transcript.CallPlace{}
	}
	for _, c := range calls {
		t.calls[agent][c.ID] = c
	}
}

// NoteCalls notes where the record of task's session has calls, or with agent set
// that agent's, for a conversation that's open or still kept: those of an earlier part or of an
// agent, which the Loop doesn't read, or one that was found elsewhere than it was.
func (l *Loop) NoteCalls(task tasks.Task, agent string, calls []transcript.CallPlace) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t := l.talks.by[task.Entry.ID]; t != nil && t.read() && sameRecord(t.task, task) {
		t.notes(agent, calls)
	}
}

// Call says where the record has a call of session id's conversation, or with agent
// set of that agent's, by the id the page has for it, and which task the session is,
// or was when niwa last listed it. The place is empty for a call that isn't known of.
// open is false when no window has the conversation open and it's no longer kept.
func (l *Loop) Call(id, agent, call string) (task tasks.Task, place transcript.CallPlace, open bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.talks.by[id]
	if t == nil || !t.read() {
		return tasks.Task{}, transcript.CallPlace{}, false
	}
	return t.task, t.calls[agent][call], true
}

// replaced says whether the file a look found before isn't the one found after,
// or has got shorter.
func replaced(before, after fs.FileInfo) bool {
	if before == nil || after == nil {
		return before != nil || after != nil
	}
	return !os.SameFile(before, after) || after.Size() < before.Size()
}

func (l *Loop) readClosing(c *closingRead) {
	info := l.recordOf(c.task)
	got := l.closing(c.task)
	l.mu.Lock()
	defer l.mu.Unlock()
	c.t.out--
	if l.talks.closing == c {
		l.talks.closing = nil
		<-l.Talks.Slots
	}
	// A stop that ended has nothing to say, and an older read nothing new.
	if s := c.s; c.t.finish == s && c.n > s.stood {
		s.stood, s.read, s.info, s.got, s.moved, s.failed = c.n, true, info, got, false, time.Time{}
		l.publish()
	}
	l.startTalks(l.now())
}

func (l *Loop) closing(task tasks.Task) (got Ending) {
	// A panic here would stop bunki-core.
	defer func() {
		if recover() != nil {
			got = Ending{}
		}
	}()
	return l.Talks.Closing(task)
}

// statusChanges is when the status in each of the harness's records last
// changed, by session. A record that doesn't say is left out.
func statusChanges(recs []marks.StatusRecord) map[string]string {
	out := map[string]string{}
	for _, rec := range recs {
		var doc struct {
			At json.RawMessage `json:"statusUpdatedAt"`
		}
		if rec.Session != "" && json.Unmarshal(rec.Data, &doc) == nil && len(doc.At) > 0 {
			out[rec.Session] += rec.Name + " " + string(doc.At) + " "
		}
	}
	return out
}

// placeClosings notes which sessions in put are at their turn, and puts the
// closing message in the entry of each one it's been read for. The Loop's lock
// is held.
func (l *Loop) placeClosings(put map[store.Key]store.Value) {
	if l.Talks == nil {
		return
	}
	for id, t := range l.talks.by {
		if _, listed := put[store.SessionKey(id)]; !listed {
			t.finish = nil
		}
	}
	for _, task := range l.known.tasks {
		id := task.Entry.ID
		e, ok := put[store.SessionKey(id)].(store.Session)
		if !ok {
			continue
		}
		if e.Mark != pagedata.MarkYourTurn {
			if t := l.talks.by[id]; t != nil {
				t.finish = nil
			}
			continue
		}
		t := l.talk(id, task)
		t.lists(task)
		session := task.Session.SessionID
		changed := l.talks.changed[session]
		s := t.finish
		if s == nil || s.session != session || s.changed != "" && changed != "" && s.changed != changed {
			t.finish = &finish{session: session, changed: changed}
		} else if s.changed == "" {
			s.changed = changed
		}
		if t.finish.got.Closing != nil {
			e.Closing = t.finish.got.Closing
			put[store.SessionKey(id)] = e
		}
	}
}
