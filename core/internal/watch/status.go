package watch

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/core/internal/waits"
)

// Status is how the Loop marks sessions and learns what bunki itself knows of
// them. Its functions are called with the Loop's lock released, and may call
// the Loop.
type Status struct {
	// HomeErr is why the harness's folder couldn't be worked out, nil when it
	// was.
	HomeErr error

	// Mark is marks.Marker.MarkRecords. The marker asks for the request held
	// for a session itself, and that has the request table count its closing
	// readings from the first look that finds it held.
	Mark func(ts []tasks.Task, recs marks.Records, now time.Time) []marks.Marked

	// LastLine and DialogTags read a session's transcript.
	LastLine   marks.LastLine
	DialogTags marks.DialogTags

	// Own is what bunki knows of the sessions ts, marked read, in its order.
	Own func(ts []tasks.Task, read []marks.Mark) Own
}

// Own is what bunki itself knows, and no file or niwa run tells.
type Own struct {
	// Sessions holds a Fact for each session asked about, by the page's id.
	Sessions map[string]Fact

	// Held are the messages bunki holds, by session, listed or not.
	Held               map[string]store.HeldSession
	HeldUnreadable     bool
	RequestsInTerminal bool

	// Changed is set when a request came or went after the marks it was asked
	// with were worked out, so that they don't fit the cards.
	Changed bool
}

// Fact is what bunki itself knows of one session. A MessageReason says why it
// can't be messaged; without one, niwa's listing says whether it can.
type Fact struct {
	MessageReason   string
	MessageSentence string
	Card            *pagedata.Card
	Question        *pagedata.Question
	Notice          *pagedata.Notice
}

// harnessLook is one look at the harness's records: when it had read them, the
// sessions listed as it began, by the page's id and with the harness's, and what
// it read, with when it began.
type harnessLook struct {
	now      time.Time
	sessions map[string]string
	recs     marks.Records
}

// status is what the Loop knows of one session besides its listing. It's true
// of the harness session it was worked out for, and dropped when niwa lists the
// entry with another.
type status struct {
	session string
	mark    marks.Mark
	fact    Fact
}

// lullLasts is how long every look has to find a session's record without a wait
// before the request table hears of it. It's the time between two of the page's
// refreshes (POLL_MS in ui/src/App.tsx), and changes with it. The table closes a
// request after two readings without a wait, a rule made for the page's: with one
// window reading, the record had to be without the wait for 5 seconds at least.
// The loop looks every second, and a record that's out of waiting for two of its
// looks may belong to a request that's still open.
const lullLasts = 5 * time.Second

// asking is the request or question bunki holds for a session, by its id.
type asking struct {
	id       string
	question bool
}

// lull is since when every look has found a session's record without a
// permission wait, and since when out of waiting altogether; zero for one the
// last look found. Both start again with each request bunki holds.
//
// unread is when the first of the looks since that couldn't read the record
// began, zero when the last one could. Such looks say nothing, so the time from
// there to the next look that reads it counts toward neither: both move on by it.
type lull struct {
	of                asking
	noPermission, out time.Time
	unread            time.Time
}

// handOn says which readings of the look under way go to the request table: at
// once those that keep what's held open, a permission wait for a request and
// for a question anything but out of waiting, never one that couldn't be read,
// and any other once it has lasted.
//
// What's held is as the last look left it. The table itself drops this look's
// reading for a request that came since: it's from before the table handed that
// one out.
//
// The look had read the records at read. A time without the wait starts there:
// the look began earlier, and while it hung the wait may still have stood.
func (l *Loop) handOn(p *place, read time.Time) func(marks.Reading) bool {
	holds := map[string]asking{}
	l.mu.Lock()
	for _, s := range l.statuses {
		if s.fact.Card != nil {
			holds[s.session] = asking{id: s.fact.Card.ID}
		} else if s.fact.Question != nil {
			holds[s.session] = asking{id: s.fact.Question.ID, question: true}
		}
	}
	l.mu.Unlock()
	was := p.lulls
	p.lulls = map[string]lull{}
	return func(rd marks.Reading) bool {
		now, of := was[rd.Session], holds[rd.Session]
		if now.of != of {
			now = lull{of: of}
		}
		if rd.Unread {
			if now.unread.IsZero() {
				now.unread = rd.At
			}
			p.lulls[rd.Session] = now
			return false
		}
		var unread time.Duration
		if !now.unread.IsZero() {
			unread, now.unread = rd.At.Sub(now.unread), time.Time{}
		}
		since := func(at *time.Time, lasts bool) {
			switch {
			case !lasts:
				*at = time.Time{}
			case at.IsZero():
				*at = read
			default:
				*at = at.Add(unread)
			}
		}
		since(&now.noPermission, !rd.Permission)
		since(&now.out, rd.Out)
		p.lulls[rd.Session] = now
		switch {
		case rd.Permission, of.question && !rd.Out:
			return true
		case rd.Out:
			return rd.At.Sub(now.out) >= lullLasts
		}
		return rd.At.Sub(now.noPermission) >= lullLasts
	}
}

// maxGathers is how often marks and cards are worked out again to have them
// fit. After that they're taken as they are, and the next look mends it.
const maxGathers = 3

// errNotLooked is the records' error for a session no look has covered yet.
var errNotLooked = errors.New("no look at the records has covered this session yet")

// gather works out every listed session's mark and what bunki knows of it from
// the look k, for publish. A session that wasn't listed as k began, or not with
// the same harness session, is Unknown until the next look, unless bunki holds
// a request for it: its record may be newer than k. The caller holds
// l.gathering, and not the Loop's lock.
func (l *Loop) gather(k harnessLook) (map[string]status, Own) {
	// The look handed its readings on when it read the records.
	none := func(marks.Reading) bool { return false }
	k.recs.HandOn = none
	l.mu.Lock()
	listed := l.known.tasks
	l.mu.Unlock()
	// The sessions k covers come first, and seen is how many there are.
	ts := slices.Clone(listed)
	slices.SortStableFunc(ts, func(a, b tasks.Task) int { return k.uncovered(a) - k.uncovered(b) })
	seen := 0
	for seen < len(ts) && k.uncovered(ts[seen]) == 0 {
		seen++
	}
	read := make([]marks.Mark, len(ts))
	var own Own
	for range maxGathers {
		for i, m := range l.Status.Mark(ts[:seen], k.recs, k.now) {
			read[i] = m.Mark
		}
		if seen < len(ts) {
			for i, m := range l.Status.Mark(ts[seen:], marks.Records{At: k.recs.At, Err: errNotLooked, HandOn: none}, k.now) {
				read[seen+i] = m.Mark
			}
		}
		if own = l.Status.Own(ts, read); !own.Changed {
			break
		}
	}
	out := make(map[string]status, len(ts))
	for i, t := range ts {
		out[t.Entry.ID] = status{session: t.Session.SessionID, mark: read[i], fact: own.Sessions[t.Entry.ID]}
	}
	return out, own
}

// uncovered is 0 for a session k covers and 1 for any other.
func (k harnessLook) uncovered(t tasks.Task) int {
	if session, ok := k.sessions[t.Entry.ID]; ok && session == t.Session.SessionID {
		return 0
	}
	return 1
}

// refresh publishes what bunki itself knows while a look at the harness's
// records is still out, since a request or a message can come and go however
// long the harness's folder hangs. It goes by the records of the last look that
// came back, as of when they were read, and does nothing while the marks are
// being worked out anyway.
func (l *Loop) refresh() {
	if !l.gathering.TryLock() {
		return
	}
	defer l.gathering.Unlock()
	l.mu.Lock()
	k := l.lastLook
	l.mu.Unlock()
	statuses, own := l.gather(k)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.statuses, l.own = statuses, own
	l.signStops()
	l.publish()
}

// signStops has the sessions listed when one of which niwa holds the mode stopped
// working, since a person may have used it meanwhile, which only niwa can tell. A
// mark that's unknown for a while in between says neither. The Loop's lock is held.
func (l *Loop) signStops() {
	marked := map[string]string{}
	for _, t := range l.known.tasks {
		session := t.Session.SessionID
		before, mark := l.marked[session], pagedata.MarkUnknown
		if st, ok := l.statuses[t.Entry.ID]; ok && st.session == session {
			mark = st.mark.Mark
		}
		if mark == pagedata.MarkUnknown {
			mark = before
		}
		marked[session] = mark
		if waits.Stopped(mark) && before == pagedata.MarkWorking && t.Session.NiwaMode != "" {
			l.list.signed = true
		}
	}
	l.marked = marked
}

// signEnds has the sessions listed when one's last process ended, whatever it was
// doing. That's an extra look at the point where most sessions change: niwa goes by a
// session's job, not by its process, and lookHarness signs a job that goes.
//
// An end between a listing and the first look at its session leaves no record to
// miss. What shows it is that niwa counted the session as there and it has neither
// a process nor a job state. The other way round, niwa couldn't tell whether a
// session is there, as when its job state was half written or its job was being
// removed, and by now the job state can be read or is gone. Either has the sessions
// listed once for each answer niwa gives. An agent that keeps no status records is
// left out: a job state says nothing about its sessions. records and jobs are what
// a look that could read the harness's records found. The Loop's lock is held.
func (l *Loop) signEnds(records map[string]time.Time, jobs map[string]job) {
	ran, doubted := map[string]bool{}, map[string]string{}
	for session := range records {
		ran[session] = true
	}
	for _, t := range l.known.tasks {
		id, session := t.Entry.ID, t.Session.SessionID
		if ran[session] {
			continue
		}
		if l.ran[session] {
			l.list.signed = true
		}
		j, looked := jobs[session]
		if !looked || !marks.KeepsRecords(t) {
			continue
		}
		if t.Session.Exists == "yes" && !j.there || t.Session.Exists == "unknown" && (j.data != nil || !j.there) {
			// By the entry, since two workspaces may list one session with two answers.
			doubted[id] = t.Session.Exists
			if l.doubted[id] != t.Session.Exists {
				l.list.signed = true
			}
		}
	}
	l.ran, l.doubted = ran, doubted
}

// readRecords reads the harness's status records, each only when it changed.
// Its error is the folder's.
func (l *Loop) readRecords(p *place, read map[string]readFile) ([]marks.StatusRecord, error) {
	if l.HarnessHome == "" {
		// Not wrapped: a home that isn't there mustn't pass for a folder with
		// no records, which says that nothing runs.
		return nil, fmt.Errorf("the harness's folder couldn't be found: %v", l.Status.HomeErr)
	}
	dir := filepath.Join(l.HarnessHome, "sessions")
	if _, err := l.look(dir); err != nil {
		return nil, err
	}
	names, err := fsread.List(dir, ".json")
	if err != nil {
		return nil, err
	}
	if len(names) > marks.MaxRecords {
		// The marker goes by how many there are, and then by none of them.
		return make([]marks.StatusRecord, len(names)), nil
	}
	var out []marks.StatusRecord
	for _, name := range names {
		if !recordName.MatchString(name) {
			continue
		}
		path := filepath.Join(dir, name)
		f, ok := l.readFile(p, read, path, "sessionId", marks.MaxRecordBytes)
		if !ok {
			continue // Gone since.
		}
		// One that's new and half written has no data yet: until the next look
		// it's as if the process hadn't started.
		out = append(out, marks.StatusRecord{Name: name, Data: f.data, Err: f.err, Session: f.field, Torn: f.torn})
	}
	return out, nil
}

// readSessions reads what the marks of the sessions marked rest on besides
// their status records: the job state and the last line of an idle one, and the
// tags of the question one waits on. A last line is read only while the process
// has been idle for less than marks.IdleSettle, since after that it changes
// nothing. jobs are the job states read in this look, by session.
func (l *Loop) readSessions(p *place, ts []tasks.Task, marked []marks.Marked, jobs map[string]job, now time.Time) map[string]marks.SessionRecords {
	out := map[string]marks.SessionRecords{}
	tags := map[string]readTags{}
	for i, m := range marked {
		t := ts[i]
		switch id := t.Session.SessionID; {
		case m.Idle != nil:
			s := marks.SessionRecords{JobState: jobs[id].data}
			if now.Sub(m.Idle.Since) < marks.IdleSettle {
				if line, err := l.Status.LastLine(t); err == nil {
					s.LastLine = line
				}
			}
			out[id] = s
		case m.Wait != nil && m.Wait.Kind == pagedata.WaitQuestion:
			got, ok := l.readTags(p, t)
			if ok {
				tags[id] = got
			}
			out[id] = marks.SessionRecords{DialogNeeds: got.needs}
		}
	}
	p.tags = tags
	return out
}

// readTags are the tags of a question dialog, and its session's transcript when
// they were read.
type readTags struct {
	info  fs.FileInfo
	needs []string
}

// readTags reads the tags of the question t's session waits on, again only when
// its transcript has changed: a question can stand for hours. ok is false when
// they can't be kept.
func (l *Loop) readTags(p *place, t tasks.Task) (got readTags, ok bool) {
	info, err := l.look(transcript.RecordPath(l.HarnessHome, t.Session.InstancePath, t.Session.SessionID))
	if err != nil {
		return readTags{}, false
	}
	if before, seen := p.tags[t.Session.SessionID]; seen && same(before.info, info) {
		return before, true
	}
	needs, err := l.Status.DialogTags(t)
	if err != nil {
		return readTags{}, false
	}
	return readTags{info: info, needs: needs}, true
}

// describe adds to a session's entry its mark and what bunki itself knows of
// it. The Loop's lock is held.
func (l *Loop) describe(e *store.Session, t tasks.Task) {
	s, ok := l.statuses[e.ID]
	if !ok || s.session != t.Session.SessionID {
		return
	}
	e.Mark, e.Wait, e.DialogNeeds = s.mark.Mark, s.mark.Wait, s.mark.DialogNeeds
	e.Card, e.Question, e.Notice = s.fact.Card, s.fact.Question, s.fact.Notice
	if s.fact.MessageReason != "" {
		e.CanMessage, e.MessageReason, e.MessageSentence = false, s.fact.MessageReason, s.fact.MessageSentence
	}
}

// placeHeld puts each held message in its session's entry in put, or in list
// when there's no such entry or it's marked gone, as the page's list does. The
// Loop's lock is held.
func (l *Loop) placeHeld(put map[store.Key]store.Value, list *store.List) {
	for id := range l.talks.wasHeld {
		if _, ok := l.own.Held[id]; !ok {
			delete(l.talks.wasHeld, id)
		}
	}
	for id, h := range l.own.Held {
		h = l.withoutSent(h)
		if e, ok := put[store.SessionKey(id)].(store.Session); ok && e.Mark != pagedata.MarkGone {
			e.Held, e.HeldBeside = h.Held, h.HeldBeside
			put[store.SessionKey(id)] = e
			continue
		}
		list.HeldElsewhere = append(list.HeldElsewhere, h)
	}
	slices.SortFunc(list.HeldElsewhere, func(a, b store.HeldSession) int { return strings.Compare(a.ID, b.ID) })
	list.HeldUnreadable = l.own.HeldUnreadable
	list.RequestsInTerminal = l.own.RequestsInTerminal
}
