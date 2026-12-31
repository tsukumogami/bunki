// Package marks works out what each listed task is doing: Working, Waiting,
// Your turn, Not running, Gone or Unknown. It reads the harness's per-process
// status records, <harness home>/sessions/<pid>.json, through fsread, and
// keeps only each record's sessionId, status, waitingFor and
// statusUpdatedAt. It combines a
// session's record with its job state's work in flight, niwa's exists answer, the kind of the last
// turn-bearing line of the session's transcript, and whether bunki-core
// holds a permission request for the task.
//
// A task is Waiting when its record reads status waiting, with the kind of
// wait taken from waitingFor, or when bunki-core holds a live permission
// request for it: the hook's connection is open only while the harness's
// dialog stands, so a held request is a current reading of its own and wins
// over a record that can't be read.
//
// A task Waiting with kind question also carries the koto need identities
// tagged in its question dialog (DialogNeeds), read from the session's own
// record through a DialogTags function, but only when the caller asks with
// ReadWithTags, as the task list does; Read and Marks never read a record
// for them.
//
// A Waiting task with no card gets a hand-off notice (NoticeFor). A
// permission notice says why bunki holds no card: it held the request until
// the standing time ran out, or the person answered it and the answer didn't
// reach the session, which it learns through a HandOff function, or it never
// held it.
//
// Every look hands an Observe function one Reading per listed session, or two
// of the same time from a caller that calls MarkRecords twice: whether its
// record showed a permission wait, or the session out of waiting, or couldn't
// be read, which WhenRead keeps from the table. By these,
// bunki-core's permission table forgets a request it handed back to the
// session, and closes a held one that was answered in the session, whose hook
// the harness leaves running. The reading is the record's,
// before a held request marks the task Waiting, so a held session whose
// record reads busy counts as out of waiting.
//
// Which source each mark follows, and why. Your turn promises that the
// session has finished what it was doing, not only that the person could
// type. The process record says whether a turn is running: busy and shell
// are Working, waiting is Waiting. On Claude Code as of December 2026 it also
// stays busy while a background subagent runs after the turn, and reads shell
// while a background shell or Monitor runs, so those already read Working.
// The process record isn't a documented contract, though, and it can lag. So
// for an idle record marks also reads the session's job state,
// <harness home>/jobs/<short id>/state.json, the record niwa reads to decide
// whether a session is busy, and keeps only its sessionId, state, tempo,
// block, needs and inFlight. While its tempo is active, or it lists work in
// flight other than an armed self-wake (kind session_cron), and nothing in
// it says the session waits on a person (state or tempo blocked, a block or
// needs), the task is Working. That follows niwa's own busy rule
// (ClassifySessionActivity in niwa's internal/watch, over the job state as
// jobActivityFromState reads it), so the window never calls Your turn on a
// session niwa counts as working. Its state word alone never makes
// a task Working: Claude Code sets state working from the wording of the
// session's last message, and it stays working after the turn ends
// (niwa#1136), which niwa itself reads as a turn that's over. A job state
// that can't be read, or that names another session, leaves the process
// record's answer. niwa doesn't yet report this reading itself; once
// `niwa sessions --json` does (tsukumogami/niwa#1528), the mark should
// follow niwa's field instead of the job file.
//
// The records aren't a documented contract, so every read bunki can't trust
// gives Unknown, never Working. Marks starts no program and writes no file.
//
// One Marker is shared by every caller, so its "idle since" table is the
// same whether the task list or another caller asks. A process enters the
// table at the time its record says its status last changed, statusUpdatedAt,
// so the first read of a cold bunki-core judges an idle process the way a
// later read does. A record with no usable time, or one later than now,
// enters at the time the marker first saw it idle. A later time in the record of
// a process that's in the table moves it on: the session wasn't idle in between,
// and went idle again before any look. An earlier one never moves it back. Looks
// overlap, so the table follows the one that started last: one that started
// before it reads the table and changes nothing in it, though its own answer goes
// by a later time it read.
//
// There are two ways in. Read, ReadWithTags and Marks read the harness's
// files themselves. MarkRecords takes records its caller has read, opens
// nothing, and also says what an idle session's mark rests on. Both follow
// the same rules and share the table. IsWaiting gives no mark: it says only
// whether a session is waiting on a person, and leaves the table alone. The
// marker's lock guards that table alone and is never held during a read, so
// a caller with its records in hand never waits for another caller's slow
// folder.
package marks

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// IdleSettle is how long a process must be seen idle before its task is
// Your turn without a turn_duration line. An interrupt or a stop never
// writes that line. How soon after the status it comes otherwise, and on how
// many turns, isn't established.
const IdleSettle = 3 * time.Second

// Bounds on one read of the sessions directory.
const (
	// MaxRecords is the most records read; a directory holding more makes
	// every task Unknown.
	MaxRecords = 1024
	// MaxRecordBytes is the largest record read.
	MaxRecordBytes = 64 << 10
	// MaxJobStateBytes is the largest job state read.
	MaxJobStateBytes = 256 << 10
)

// sessionCron is the in-flight kind of an armed self-wake, which keeps a
// job state's task count up while the session sits idle.
const sessionCron = "session_cron"

// The statuses a record may carry.
const (
	statusBusy    = "busy"
	statusShell   = "shell"
	statusWaiting = "waiting"
	statusIdle    = "idle"
)

// statusWords are all of them. Any other is Unknown.
var statusWords = []string{statusBusy, statusShell, statusWaiting, statusIdle}

// claudeAgent is the only agent whose processes keep these records.
const claudeAgent = "claude"

// recordName is a record's file name: the process id, then .json.
var recordName = regexp.MustCompile(`^[0-9]{1,10}\.json$`)

// The waitingFor values that name a kind of wait; any other string, an
// object, or no value at all is another dialog.
const (
	waitingPermission = "permission prompt"
	waitingQuestion   = "input needed"
)

// attachID is what a session id must look like to go into the hand-off
// notice's command.
var attachID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,63}$`)

// HeldCard returns the permission request bunki-core holds for the task
// with id, nil when it holds none. permreq.Table.Card is the real one; marks
// takes the function rather than importing permreq.
type HeldCard func(taskID string) *pagedata.Card

// PendingRequest returns the id of the permission request bunki-core holds
// for the task with id, "" when it holds none. Unlike a HeldCard, asking
// doesn't count as showing the request's card. permreq.Table.Pending is
// behind the real one.
type PendingRequest func(taskID string) string

// HandOff is why bunki left the session's last permission request to the
// session: pagedata.NoticeStoodTooLong when it held it until the standing
// time ran out, pagedata.NoticeNotDelivered when the person's answer didn't
// reach the session, and "" when it remembers neither.
// permreq.Table.HandOff is the real one.
type HandOff func(sessionID string) string

// Reading is what one read of the status records showed for one session:
// a permission wait (Permission), a state other than waiting (Out: Working,
// Your turn, Not running or Gone), neither, which is another wait, or that its
// status couldn't be told (Unread), which says nothing of what the session does.
// Unread goes with the mark Unknown, and with a record that stands as an earlier
// look read it or that is known to be the session's and can't be read. A session
// with several records is Unknown too, but its Reading is Permission when one that
// was read waits on a permission, whatever the others are, and neither when all of
// them read and none does: a crashed process can leave its record for hours, and
// the request table has to see that a request was answered. At is
// when the read started, or, from MarkRecords, its caller's Records.At.
type Reading struct {
	At         time.Time
	Session    string
	Permission bool
	Out        bool
	Unread     bool
}

// Observe is handed every Reading. Several callers mark at once, so one that
// started earlier can come after one that started later; At tells them apart.
// WhenRead around permreq.Table.Observe is the real one; marks takes the
// function rather than importing permreq.
type Observe func(Reading)

// WhenRead is an Observe that calls observe for each Reading but the Unread
// ones. The request table closes a request after two readings without its wait,
// and one that couldn't be read is no sign that the wait is over.
func WhenRead(observe func(session string, at time.Time, permission, out bool)) Observe {
	return func(rd Reading) {
		if !rd.Unread {
			observe(rd.Session, rd.At, rd.Permission, rd.Out)
		}
	}
}

// Mark is one task's mark, with what it waits on when it's Waiting.
// DialogNeeds is set only by ReadWithTags and MarkRecords, and only for a
// Waiting mark of kind question: the koto need identities tagged in the
// session's question dialog.
type Mark struct {
	Mark        string
	Wait        *pagedata.Wait
	DialogNeeds []string
}

// LastLine reads the kind of the last turn-bearing line of a task's
// transcript. transcript.Source.LastTurnLine is the real one.
type LastLine func(t tasks.Task) (transcript.LineKind, error)

// DialogTags reads the koto need identities tagged in the question dialog
// a task's session last asked. transcript.Source.DialogTags is the real one.
type DialogTags func(t tasks.Task) ([]string, error)

// Marker marks tasks. Build one with New and share it.
type Marker struct {
	home       string
	homeErr    error
	lastLine   LastLine
	dialogTags DialogTags
	now        func() time.Time
	held       HeldCard
	pending    PendingRequest
	observe    Observe

	mu        sync.Mutex
	idleSince map[process]idleEntry
	// newest is when the look that last set idleSince started.
	newest time.Time
}

// process names one live process of one session: the session id and the
// record's file name, which carries the process id.
type process struct {
	session, file string
}

// idleEntry is since when a process has been idle. told is the latest
// statusUpdatedAt a look put in the table, in milliseconds since the epoch, 0
// for none. The two can differ, as when the record gave no time, or one ahead of
// the clock.
type idleEntry struct {
	since time.Time
	told  int64
}

// New returns a Marker reading the harness home a transcript source
// resolved, and the transcript's last turn-bearing line through it.
func New(src transcript.Source) *Marker {
	m := newMarker(src.Home, src.HomeErr, src.LastTurnLine, time.Now)
	m.dialogTags = src.DialogTags
	return m
}

func newMarker(home string, homeErr error, lastLine LastLine, now func() time.Time) *Marker {
	return &Marker{
		home:      home,
		homeErr:   homeErr,
		lastLine:  lastLine,
		now:       now,
		idleSince: map[process]idleEntry{},
	}
}

// SetHeld has the marker ask held whether bunki-core holds a permission
// request for a task. Set it before the marker is shared.
func (m *Marker) SetHeld(held HeldCard) {
	m.held = held
}

// SetPending has IsWaiting ask pending whether bunki-core holds a permission
// request for a task. Set it before the marker is shared.
func (m *Marker) SetPending(pending PendingRequest) {
	m.pending = pending
}

// SetObserve has the marker hand observe each listed session's Reading, once
// for each Read and, where its HandOn agrees, each call of MarkRecords. Set it
// before the marker is shared.
func (m *Marker) SetObserve(observe Observe) {
	m.observe = observe
}

// record is the part of a per-process record marks keeps. Each field is
// decoded on its own, so a record whose session id reads but whose other
// fields don't match the known shape still counts as that session's.
type record struct {
	SessionID       json.RawMessage `json:"sessionId"`
	Status          json.RawMessage `json:"status"`
	WaitingFor      json.RawMessage `json:"waitingFor"`
	StatusUpdatedAt json.RawMessage `json:"statusUpdatedAt"`
}

// live is one record read and attributed to a session.
type live struct {
	file   string
	status string
	wait   string // the kind of wait, for status waiting
	known  bool   // the record matched the known shape
	// since is when the status last changed, in milliseconds since the
	// epoch; 0 when the record gives no usable time.
	since int64
	torn  bool // StatusRecord.Torn
}

// reading is one read of the sessions directory.
type reading struct {
	// failed is set when the directory couldn't be read at all.
	failed bool
	// stray is set when some record couldn't be read or attributed to a
	// session: it might be any session's.
	stray bool
	// torn is set when some record is Torn and was never read: it might be any
	// session's too, but no mark goes by it yet.
	torn bool
	// lost are the sessions a record that can't be read is known to be of.
	lost map[string]bool
	// bySession holds each session's live records.
	bySession map[string][]live
}

// Marks returns one mark per task, in order, without what each waits on.
// Like Read, it reads no session's record for dialog tags.
func (m *Marker) Marks(ts []tasks.Task) []string {
	read := m.Read(ts)
	out := make([]string, len(read))
	for i, r := range read {
		out[i] = r.Mark
	}
	return out
}

// ReadWithTags is Read, and then, for each task Waiting on a question, a
// read of its session's record for the need tags in its dialog
// (DialogNeeds). Only the task list shows the tags, so only it pays for
// that read; the held loop, a send's mark and the conversation's notice
// use Read.
func (m *Marker) ReadWithTags(ts []tasks.Task) []Mark {
	out := m.Read(ts)
	if m.dialogTags == nil {
		return out
	}
	for i, t := range ts {
		if out[i].asks() {
			// A tag read that fails leaves the dialog with no tags.
			if tags, err := m.dialogTags(t); err == nil && len(tags) > 0 {
				out[i].DialogNeeds = tags
			}
		}
	}
	return out
}

// asks reports whether m is Waiting on a question.
func (m Mark) asks() bool {
	return m.Mark == pagedata.MarkWaiting && m.Wait != nil && m.Wait.Kind == pagedata.WaitQuestion
}

// Read returns one mark per task, in order, each Waiting one with what it
// waits on. It reads the sessions directory once and no session's record
// for dialog tags, so DialogNeeds is always empty; ReadWithTags adds them.
func (m *Marker) Read(ts []tasks.Task) []Mark {
	at := m.now()
	r := m.read()
	now := m.now()
	return m.markAll(ts, r, at, now, nil, func(i int, since time.Time) string {
		return idleMark(now.Sub(since), workRunning(ts[i], m.readJobState(ts[i])), func() bool {
			if m.lastLine == nil {
				return false
			}
			k, err := m.lastLine(ts[i])
			return err == nil && k.TurnEnded()
		})
	})
}

// IsWaiting reports whether t's session is waiting on a person now: its
// status record reads waiting, or bunki-core holds a permission request for
// it. It's the held loop's last look before it sends, so it reads the status
// records, asks for a held request, and opens nothing after that: no job
// state and no transcript. It isn't a look the request table or the table of
// idle processes goes by: it hands Observe nothing, hands no card out and
// leaves idleSince alone.
//
// A record that can't be read or trusted doesn't show a wait, so it reports
// false, and the caller goes by the mark it has. Reporting true would hold a
// message for as long as such a record stays.
func (m *Marker) IsWaiting(t tasks.Task) bool {
	if KeepsRecords(t) {
		if _, waits := m.read().waitOf(t); waits {
			return true
		}
	}
	return m.pending != nil && m.pending(t.Entry.ID) != ""
}

// MovedOn reports whether the harness session's status record shows it doing
// something other than wait on a permission now: it works, is idle or waits on
// another dialog. The request table asks it before it shows a card for a request
// whose session niwa listed late (SetMovedOn). It isn't one of the readings that
// close a card already shown, and hands Observe nothing.
//
// It's false whenever the records don't say so plainly: with none for the
// session, several, one that can't be read or one of no known shape.
func (m *Marker) MovedOn(session string) bool {
	recs := m.read().bySession[session]
	if len(recs) != 1 || !recs[0].known || !slices.Contains(statusWords, recs[0].status) {
		return false
	}
	return recs[0].status != statusWaiting || recs[0].wait != pagedata.WaitPermission
}

// KeepsRecords reports whether t's agent is one whose processes keep status
// records. One niwa doesn't name is taken for it.
func KeepsRecords(t tasks.Task) bool {
	return t.Session.Agent == "" || t.Session.Agent == claudeAgent
}

// waitOf is the kind of wait t's status record shows, and whether it shows one.
// It's the one rule for that, for the mark and for IsWaiting: a session with
// one record, of the known shape, whose status is waiting. waitingFor counts
// for nothing beside another status, since it can go stale while a subagent
// runs.
func (r reading) waitOf(t tasks.Task) (kind string, waits bool) {
	recs := r.bySession[t.Session.SessionID]
	if !KeepsRecords(t) || len(recs) != 1 || !recs[0].known || recs[0].status != statusWaiting {
		return "", false
	}
	return recs[0].wait, true
}

// Records is what a caller of MarkRecords has read.
type Records struct {
	// At is when the caller started the look the records stand for: the
	// read itself, or the latest look that found nothing changed since. It
	// becomes each Reading's At, and tells an older look from a newer one, so
	// it should carry the machine's own clock, as time.Now gives it.
	At time.Time
	// Err is why the harness home's sessions folder couldn't be listed, nil
	// when it was. fs.ErrNotExist means the folder isn't there, so no process
	// is live; any other error makes every task Unknown. A harness home that
	// couldn't be worked out is such an other error: pass one that doesn't
	// wrap fs.ErrNotExist, or its sessions read Not running.
	Err error
	// Status holds every .json file of that folder. Leaving one out says its
	// process has ended. More than MaxRecords makes every task Unknown.
	Status []StatusRecord
	// Sessions holds what was read of single sessions, by session id. Only
	// an idle session's and one Waiting on a question's are looked at. One
	// left out counts as holding nothing: no work running, no turn-end line.
	// So their marks come from the second of the two calls MarkRecords asks
	// for.
	Sessions map[string]SessionRecords
	// HandOn is asked of each Reading whether Observe gets it; nil hands every
	// one on. A caller that looks more often than the page does decides here
	// which of its looks count.
	HandOn func(Reading) bool
}

// StatusRecord is one file of the sessions folder.
type StatusRecord struct {
	// Name is the file's name, without its folder.
	Name string
	// Data is the file's bytes, at most MaxRecordBytes.
	Data []byte
	// Err is why the file couldn't be read, a file over MaxRecordBytes
	// included. fs.ErrNotExist means the process ended since the listing.
	Err error
	// Session is the session an earlier look read the file as, "" when none
	// has. It's looked at only beside an Err.
	Session string
	// Torn is set when this look couldn't read the file and the caller has the
	// record stand for now: Data is as an earlier look read it, or nil when none
	// has, which marks as if the file weren't there. Either way the Reading of a
	// session it may be about is Unread.
	Torn bool
}

// SessionRecords is what was read of one session besides its status record.
// A part that couldn't be read is left zero.
type SessionRecords struct {
	// JobState is the bytes of <harness home>/jobs/<JobDir>/state.json, at
	// most MaxJobStateBytes.
	JobState []byte
	// LastLine is the kind of the transcript's last turn-bearing line.
	LastLine transcript.LineKind
	// DialogNeeds is the koto need identities tagged in the question dialog
	// the session last asked.
	DialogNeeds []string
}

// Marked is one task's mark from records its caller read.
type Marked struct {
	Mark
	// Idle is what the records say of a session whose process reads idle,
	// nil for any other. A held request marks a task Waiting and leaves
	// Idle as the records have it.
	Idle *Idle
}

// Idle is what the mark of an idle session rests on. WorkRunning gives
// Working whatever the rest says; without it, TurnEnded or IdleSettle since
// Since gives Your turn.
type Idle struct {
	// Since is when the process went idle, by the table all callers share.
	Since time.Time
	// TurnEnded is whether the transcript's last turn-bearing line ends the
	// turn.
	TurnEnded bool
	// WorkRunning is whether work the session started is still running.
	WorkRunning bool
}

// MarkRecords marks each task, in order, as ReadWithTags does, from records
// the caller has read, as of now. It opens no file. Like Read, it takes a
// held request into account, hands each listed session's Reading to Observe,
// and keeps the table of idle processes to those recs shows idle, so recs
// must hold the whole folder and not only what changed.
//
// Call it as soon as the status records are read, with Sessions empty, and
// only then read any job state or transcript. Observe gets the Readings from
// that call: one that waited for a slow transcript could bring a permission
// wait too late to keep its card open. Then call it again with Sessions in
// and the same At, for the marks of the idle sessions. Where a newer look has
// set the table of idle processes in between, that second call leaves it
// alone.
func (m *Marker) MarkRecords(ts []tasks.Task, recs Records, now time.Time) []Marked {
	r := newReading(len(recs.Status), recs.Err)
	if !r.failed {
		for _, f := range recs.Status {
			r.add(f)
		}
	}
	idles := make([]*Idle, len(ts))
	marks := m.markAll(ts, r, recs.At, now, recs.HandOn, func(i int, since time.Time) string {
		s := recs.Sessions[ts[i].Session.SessionID]
		idles[i] = &Idle{Since: since, TurnEnded: s.LastLine.TurnEnded(), WorkRunning: workRunning(ts[i], s.JobState)}
		return idleMark(now.Sub(since), idles[i].WorkRunning, func() bool { return idles[i].TurnEnded })
	})
	out := make([]Marked, len(ts))
	for i, t := range ts {
		if needs := recs.Sessions[t.Session.SessionID].DialogNeeds; marks[i].asks() && len(needs) > 0 {
			marks[i].DialogNeeds = needs
		}
		out[i] = Marked{Mark: marks[i], Idle: idles[i]}
	}
	return out
}

// markAll marks each task from one reading and hands each listed session's
// Reading to Observe, but for those handOn, when there's one, refuses. idle
// gives the mark of the task at i, whose process has been idle since since;
// like Observe, it's called without m.mu.
//
// The Readings go out before any call of idle, which may read a transcript:
// they rest on the status records alone, and a slow transcript, any listed
// session's, would otherwise let a newer look's Readings pass them. A
// permission wait passed that way comes too late to keep a card open.
func (m *Marker) markAll(ts []tasks.Task, r reading, at, now time.Time, handOn func(Reading) bool, idle func(i int, since time.Time) string) []Mark {
	held := make([]*pagedata.Card, len(ts))
	if m.held != nil {
		for i, t := range ts {
			held[i] = m.held(t.Entry.ID)
		}
	}
	out, since := m.statuses(ts, r, at, now)
	if m.observe != nil {
		for i, t := range ts {
			if t.Session.SessionID == "" {
				continue
			}
			// Idle is Working or Your turn, whichever idle says below.
			rd := Reading{At: at, Session: t.Session.SessionID}
			switch mark := out[i].Mark; {
			case r.permissionFor(t):
				rd.Permission = true
			case r.unreadFor(t, mark):
				rd.Unread = true
			case mark == pagedata.MarkUnknown, mark == pagedata.MarkWaiting:
				// Several records or another wait, and no permission wait.
			default:
				// The record reads a state other than waiting, so whatever
				// stood in the session isn't standing now.
				rd.Out = true
			}
			if handOn == nil || handOn(rd) {
				m.observe(rd)
			}
		}
	}
	for i := range ts {
		if since[i] != nil {
			out[i] = Mark{Mark: idle(i, *since[i])}
		}
		if c := held[i]; c != nil {
			// A held request is the session's permission dialog standing
			// now, whatever the record says or whether it reads at all. Of
			// the request, the mark has the tool's name and no more.
			out[i] = Mark{Mark: pagedata.MarkWaiting, Wait: &pagedata.Wait{Kind: pagedata.WaitPermission, Card: true, Tool: c.Tool}}
		}
	}
	return out
}

// statuses returns each task's mark by its status record alone or, for a
// session whose one record reads idle, since when, which the mark is then
// worked out from. It brings the table of idle processes up to date, unless a
// look that started after at has set it, and is all that's done under m.mu.
func (m *Marker) statuses(ts []tasks.Task, r reading, at, now time.Time) ([]Mark, []*time.Time) {
	out := make([]Mark, len(ts))
	since := make([]*time.Time, len(ts))
	m.mu.Lock()
	defer m.mu.Unlock()
	late := at.Before(m.newest)
	for i, t := range ts {
		out[i], since[i] = m.status(t, r, now, late)
	}
	if !r.failed && !late {
		m.newest = at
		// Forget processes that are gone or no longer idle, so the table
		// holds only what the reading last marked from shows idle.
		for p := range m.idleSince {
			if !r.idle(p) {
				delete(m.idleSince, p)
			}
		}
	}
	return out, since
}

// permissionFor reports whether a record of t's session that this look read waits
// on a permission, whatever others the session has. The mark is Unknown beside
// others, but the request table must hear of the wait: it may be the held
// request's, and moments without it would add up if none was heard in between.
func (r reading) permissionFor(t tasks.Task) bool {
	return KeepsRecords(t) && slices.ContainsFunc(r.bySession[t.Session.SessionID], func(l live) bool {
		return !l.torn && l.known && l.status == statusWaiting && l.wait == pagedata.WaitPermission
	})
}

// unreadFor reports whether the reading says nothing of what t's session, marked
// mark by it and with no permission wait by permissionFor, does. That's so when a
// record of the session's, or with none one that might be its, is Torn or can't be
// read, and when it's Unknown, but for a session with several records that all read.
//
// A file no look has read might be any session's. A session with a good record of
// its own goes by that all the same: otherwise a single stray file would keep
// every session's requests on the page.
func (r reading) unreadFor(t tasks.Task, mark string) bool {
	recs := r.bySession[t.Session.SessionID]
	if len(recs) == 0 && r.torn || r.lost[t.Session.SessionID] || slices.ContainsFunc(recs, func(l live) bool { return l.torn }) {
		return true
	}
	if mark != pagedata.MarkUnknown {
		return false
	}
	return !KeepsRecords(t) || len(recs) < 2 || slices.ContainsFunc(recs, func(l live) bool {
		return !l.known || !slices.Contains(statusWords, l.status)
	})
}

// idle reports whether the reading holds p's record with status idle.
func (r reading) idle(p process) bool {
	for _, l := range r.bySession[p.session] {
		if l.file == p.file && l.known && l.status == statusIdle {
			return true
		}
	}
	return false
}

// status is statuses for one task. A late look puts nothing in the table. Call
// it with m.mu held.
func (m *Marker) status(t tasks.Task, r reading, now time.Time, late bool) (Mark, *time.Time) {
	plain := func(mark string) (Mark, *time.Time) { return Mark{Mark: mark}, nil }
	if r.failed || !KeepsRecords(t) {
		return plain(pagedata.MarkUnknown)
	}
	if kind, waits := r.waitOf(t); waits {
		return Mark{Mark: pagedata.MarkWaiting, Wait: &pagedata.Wait{Kind: kind}}, nil
	}
	recs := r.bySession[t.Session.SessionID]
	switch {
	case len(recs) > 1:
		return plain(pagedata.MarkUnknown)
	case len(recs) == 0:
		if r.stray || !t.Session.Answered() {
			return plain(pagedata.MarkUnknown)
		}
		if t.Session.Exists == "no" {
			// niwa says the job is gone and no process of it is live.
			return plain(pagedata.MarkGone)
		}
		return plain(pagedata.MarkNotRunning)
	}
	rec := recs[0]
	if !rec.known {
		return plain(pagedata.MarkUnknown)
	}
	switch rec.status {
	case statusBusy, statusShell:
		return plain(pagedata.MarkWorking)
	case statusIdle:
	default:
		return plain(pagedata.MarkUnknown)
	}

	p := process{session: t.Session.SessionID, file: rec.file}
	was, ok := m.idleSince[p]
	entry := was
	// A time already seen says nothing new, not even once the clock has caught up
	// with one that was ahead of it. So once the clock is set back, a turn no look
	// saw goes unnoticed here until the records' times are past told.
	if !ok || rec.since > was.told {
		entry = idleEntry{since: now, told: rec.since}
		if at := time.UnixMilli(rec.since); rec.since > 0 && at.Before(now) {
			entry.since = at
		}
		if ok && entry.since.Before(was.since) {
			entry.since = was.since
		}
	}
	if !late {
		m.idleSince[p] = entry
	}
	return Mark{}, &entry.since
}

// idleMark is the mark of a session whose process has been idle for idle.
// turnEnded is asked only when nothing else settles it.
func idleMark(idle time.Duration, working bool, turnEnded func() bool) string {
	if working {
		// The turn ended, but work the session started is still running.
		return pagedata.MarkWorking
	}
	if idle >= IdleSettle || turnEnded() {
		return pagedata.MarkYourTurn
	}
	// The harness flips its status before the transcript catches up.
	return pagedata.MarkWorking
}

// NoticeFor is the hand-off notice for task t marked m, or nil when m isn't
// Waiting or bunki holds the task's request, which shows as a card instead.
// A permission notice's reason is the one handOff gives for the session,
// stood_too_long or not_delivered, and not_held otherwise, a nil handOff
// included. Its command attaches a terminal to the
// session by niwa's short id, or the session id when there's none, and is
// left out when that id isn't one a command can safely carry.
func NoticeFor(t tasks.Task, m Mark, handOff HandOff) *pagedata.Notice {
	if m.Mark != pagedata.MarkWaiting || m.Wait == nil || m.Wait.Card {
		return nil
	}
	n := &pagedata.Notice{Kind: m.Wait.Kind}
	if n.Kind == pagedata.WaitPermission {
		n.Reason = pagedata.NoticeNotHeld
		if handOff != nil && t.Session.SessionID != "" {
			switch r := handOff(t.Session.SessionID); r {
			case pagedata.NoticeStoodTooLong, pagedata.NoticeNotDelivered:
				n.Reason = r
			}
		}
	}
	id := t.Session.ShortID
	if id == "" {
		id = t.Session.SessionID
	}
	if attachID.MatchString(id) {
		n.Attach = "claude attach " + id
	}
	return n
}

// jobState is the part of a session's job state marks keeps.
type jobState struct {
	SessionID string          `json:"sessionId"`
	State     string          `json:"state"`
	Tempo     string          `json:"tempo"`
	Block     json.RawMessage `json:"block"`
	Needs     string          `json:"needs"`
	InFlight  *struct {
		Tasks int      `json:"tasks"`
		Kinds []string `json:"kinds"`
	} `json:"inFlight"`
}

// JobDir is the folder under <harness home>/jobs that holds t's job state,
// and false when niwa's ids for t don't make a safe folder name.
func JobDir(t tasks.Task) (string, bool) {
	dir := t.Session.ShortID
	if dir == "" && len(t.Session.SessionID) >= 8 {
		dir = t.Session.SessionID[:8]
	}
	if !attachID.MatchString(dir) {
		return "", false
	}
	return dir, true
}

// readJobState reads t's job state, nil when it can't be read.
func (m *Marker) readJobState(t tasks.Task) []byte {
	dir, ok := JobDir(t)
	if !ok {
		return nil
	}
	data, err := fsread.ReadSmall(filepath.Join(m.home, "jobs", dir, "state.json"), MaxJobStateBytes)
	if err != nil {
		return nil
	}
	return data
}

// workRunning reports whether data, t's job state, reads tempo active or
// lists work in flight other than an armed self-wake, with nothing in it
// waiting on a person. Tasks count as niwa's jobActivityFromState counts
// them: when kinds are listed, one per kind other than session_cron; when
// none are, every task. A job state that couldn't be read, doesn't decode or
// names another session reports false.
func workRunning(t tasks.Task, data []byte) bool {
	var js jobState
	if json.Unmarshal(data, &js) != nil || js.SessionID != t.Session.SessionID {
		return false
	}
	blocked := len(js.Block) > 0 && string(js.Block) != "null"
	if js.State == "blocked" || js.Tempo == "blocked" || blocked || js.Needs != "" {
		return false
	}
	if js.Tempo == "active" {
		return true
	}
	if js.InFlight == nil {
		return false
	}
	if len(js.InFlight.Kinds) == 0 {
		return js.InFlight.Tasks > 0
	}
	if js.InFlight.Tasks <= 0 {
		return false
	}
	for _, k := range js.InFlight.Kinds {
		if k != sessionCron {
			return true
		}
	}
	return false
}

// read reads every record in the sessions directory.
func (m *Marker) read() reading {
	if m.homeErr != nil || m.home == "" {
		return reading{failed: true}
	}
	dir := filepath.Join(m.home, "sessions")
	names, err := fsread.List(dir, ".json")
	r := newReading(len(names), err)
	if r.failed {
		return r
	}
	for _, name := range names {
		if !recordName.MatchString(name) {
			continue
		}
		data, err := fsread.ReadSmall(filepath.Join(dir, name), MaxRecordBytes)
		r.add(StatusRecord{Name: name, Data: data, Err: err})
	}
	return r
}

// newReading starts a reading of a sessions directory whose listing gave n
// files or err. A missing directory means no process is live. Any other
// error, or too many files, fails the whole reading.
func newReading(n int, err error) reading {
	if (err != nil && !errors.Is(err, fs.ErrNotExist)) || n > MaxRecords {
		return reading{failed: true}
	}
	return reading{lost: map[string]bool{}, bySession: map[string][]live{}}
}

// add takes the file f into the reading. A file that isn't named as a record is
// passed over.
func (r *reading) add(f StatusRecord) {
	if !recordName.MatchString(f.Name) {
		return
	}
	if errors.Is(f.Err, fs.ErrNotExist) {
		// The process ended between the listing and the read.
		return
	}
	if f.Err != nil {
		r.stray = true
		if f.Session != "" {
			r.lost[f.Session] = true
		}
		return
	}
	if f.Torn && f.Data == nil {
		r.torn = true
		return
	}
	var rec record
	var session string
	if json.Unmarshal(f.Data, &rec) != nil || json.Unmarshal(rec.SessionID, &session) != nil || session == "" {
		r.stray = true
		return
	}
	l := live{file: f.Name, torn: f.Torn}
	if json.Unmarshal(rec.Status, &l.status) == nil {
		l.wait, l.known = waitKind(rec.WaitingFor)
	}
	// A time that doesn't read leaves since 0: the marker falls back
	// to when it first saw the process idle.
	_ = json.Unmarshal(rec.StatusUpdatedAt, &l.since)
	r.bySession[session] = append(r.bySession[session], l)
}

// waitKind reads a record's waitingFor as a kind of wait. It reports false
// unless the value is absent, null, a string or an object, the shapes the
// harness writes; any of those but the two known strings is a dialog.
func waitKind(raw json.RawMessage) (string, bool) {
	if raw == nil {
		return pagedata.WaitDialog, true
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return "", false
	}
	switch v := v.(type) {
	case string:
		switch v {
		case waitingPermission:
			return pagedata.WaitPermission, true
		case waitingQuestion:
			return pagedata.WaitQuestion, true
		}
		return pagedata.WaitDialog, true
	case nil, map[string]any:
		return pagedata.WaitDialog, true
	}
	return "", false
}
