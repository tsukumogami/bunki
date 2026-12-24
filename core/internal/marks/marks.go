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
// Each reading hands an Observe function one Reading per listed session:
// whether its record showed a permission wait, or the session out of
// waiting. bunki-core's permission table ends the memory of a request it
// handed back to the session there, and ends a held request answered in the session,
// whose hook the harness leaves running. The reading is the record's,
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
// enters at the time the marker first saw it idle.
package marks

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// IdleSettle is how long a process must be seen idle before its task is
// Your turn without a turn_duration line. An interrupt or a stop never
// writes that line, and the line normally follows the status by about two
// seconds.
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

// HandOff is why bunki left the session's last permission request to the
// session: pagedata.NoticeStoodTooLong when it held it until the standing
// time ran out, pagedata.NoticeNotDelivered when the person's answer didn't
// reach the session, and "" when it remembers neither.
// permreq.Table.HandOff is the real one.
type HandOff func(sessionID string) string

// Reading is what one read of the status records showed for one session:
// a permission wait (Permission), a state other than waiting (Out: Working,
// Your turn, Not running or Gone), or neither, which is another wait or a record
// that couldn't be read. At is when the read started.
type Reading struct {
	At         time.Time
	Session    string
	Permission bool
	Out        bool
}

// Observe is handed every Reading. A function around permreq.Table.Observe
// is the real one; marks takes the function rather than importing permreq.
type Observe func(Reading)

// Mark is one task's mark, with what it waits on when it's Waiting.
// DialogNeeds is set only by ReadWithTags, and only for a Waiting mark of
// kind question: the koto need identities tagged in the session's question
// dialog.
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
	observe    Observe

	mu        sync.Mutex
	idleSince map[process]time.Time
}

// process names one live process of one session: the session id and the
// record's file name, which carries the process id.
type process struct {
	session, file string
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
		idleSince: map[process]time.Time{},
	}
}

// SetHeld has the marker ask held whether bunki-core holds a permission
// request for a task. Set it before the marker is shared.
func (m *Marker) SetHeld(held HeldCard) {
	m.held = held
}

// SetObserve has the marker hand observe each listed session's Reading,
// once per read. Set it before the marker is shared.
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
}

// reading is one read of the sessions directory.
type reading struct {
	// failed is set when the directory couldn't be read at all.
	failed bool
	// stray is set when some record couldn't be read or attributed to a
	// session: it might be any session's.
	stray bool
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
		if w := out[i].Wait; out[i].Mark == pagedata.MarkWaiting && w != nil && w.Kind == pagedata.WaitQuestion {
			// A tag read that fails leaves the dialog with no tags.
			if tags, err := m.dialogTags(t); err == nil && len(tags) > 0 {
				out[i].DialogNeeds = tags
			}
		}
	}
	return out
}

// Read returns one mark per task, in order, each Waiting one with what it
// waits on. It reads the sessions directory once and no session's record
// for dialog tags, so DialogNeeds is always empty; ReadWithTags adds them.
func (m *Marker) Read(ts []tasks.Task) []Mark {
	at := m.now()
	r := m.read()
	now := m.now()
	held := make([]bool, len(ts))
	if m.held != nil {
		for i, t := range ts {
			held[i] = m.held(t.Entry.ID) != nil
		}
	}

	out, readings := m.markAll(ts, r, at, now, held)
	// Handed over outside m.mu, so the receiver may take locks of its own.
	for _, rd := range readings {
		m.observe(rd)
	}
	return out
}

// markAll marks each task from one reading, under m.mu, and returns the
// Reading of each listed session for Observe.
func (m *Marker) markAll(ts []tasks.Task, r reading, at, now time.Time, held []bool) ([]Mark, []Reading) {
	out := make([]Mark, len(ts))
	var readings []Reading
	m.mu.Lock()
	defer m.mu.Unlock()
	seen := map[process]bool{}
	for i, t := range ts {
		out[i] = m.mark(t, r, now, seen)
		if m.observe != nil && t.Session.SessionID != "" {
			rd := Reading{At: at, Session: t.Session.SessionID}
			switch out[i].Mark {
			case pagedata.MarkWorking, pagedata.MarkYourTurn, pagedata.MarkNotRunning, pagedata.MarkGone:
				// The record reads a state other than waiting, so whatever
				// stood in the session isn't standing now.
				rd.Out = true
			case pagedata.MarkWaiting:
				rd.Permission = out[i].Wait != nil && out[i].Wait.Kind == pagedata.WaitPermission
			}
			readings = append(readings, rd)
		}
		if held[i] {
			// A held request is the session's permission dialog standing
			// now, whatever the record says or whether it reads at all.
			out[i] = Mark{Mark: pagedata.MarkWaiting, Wait: &pagedata.Wait{Kind: pagedata.WaitPermission, Card: true}}
		}
	}
	if !r.failed {
		// Forget processes that are gone or no longer idle, so the table
		// holds only what the latest read saw idle.
		for p := range m.idleSince {
			if !seen[p] && !r.idle(p) {
				delete(m.idleSince, p)
			}
		}
	}
	return out, readings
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

func (m *Marker) mark(t tasks.Task, r reading, now time.Time, seen map[process]bool) Mark {
	plain := func(mark string) Mark { return Mark{Mark: mark} }
	if r.failed {
		return plain(pagedata.MarkUnknown)
	}
	if t.Session.Agent != "" && t.Session.Agent != claudeAgent {
		return plain(pagedata.MarkUnknown)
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
	case statusWaiting:
		// waitingFor counts only beside status waiting from this reading:
		// it can go stale while a subagent runs.
		return Mark{Mark: pagedata.MarkWaiting, Wait: &pagedata.Wait{Kind: rec.wait}}
	case statusBusy, statusShell:
		return plain(pagedata.MarkWorking)
	case statusIdle:
	default:
		return plain(pagedata.MarkUnknown)
	}

	p := process{session: t.Session.SessionID, file: rec.file}
	seen[p] = true
	since, ok := m.idleSince[p]
	if !ok {
		since = now
		if rec.since > 0 {
			if at := time.UnixMilli(rec.since); at.Before(now) {
				since = at
			}
		}
		m.idleSince[p] = since
	}
	if m.workInFlight(t) {
		// The turn ended, but work the session started is still running.
		return plain(pagedata.MarkWorking)
	}
	if now.Sub(since) >= IdleSettle {
		return plain(pagedata.MarkYourTurn)
	}
	if m.lastLine != nil {
		if k, err := m.lastLine(t); err == nil && k.TurnEnded() {
			return plain(pagedata.MarkYourTurn)
		}
	}
	// The harness flips its status before the transcript catches up.
	return plain(pagedata.MarkWorking)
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

// workInFlight reports whether t's job state reads tempo active or lists
// work in flight other than an armed self-wake, with nothing in it waiting on
// a person. Tasks count as niwa's jobActivityFromState counts them: when
// kinds are listed, one per kind other than session_cron; when none are,
// every task. A job state that can't be read, doesn't decode or names
// another session reports false.
func (m *Marker) workInFlight(t tasks.Task) bool {
	dir := t.Session.ShortID
	if dir == "" && len(t.Session.SessionID) >= 8 {
		dir = t.Session.SessionID[:8]
	}
	if !attachID.MatchString(dir) {
		return false
	}
	data, err := fsread.ReadSmall(filepath.Join(m.home, "jobs", dir, "state.json"), MaxJobStateBytes)
	if err != nil {
		return false
	}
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

// read reads every record in the sessions directory. A missing directory
// means no process is live. Anything else that keeps the directory from
// being read fails the whole reading.
func (m *Marker) read() reading {
	r := reading{bySession: map[string][]live{}}
	if m.homeErr != nil || m.home == "" {
		r.failed = true
		return r
	}
	dir := filepath.Join(m.home, "sessions")
	names, err := fsread.List(dir, ".json")
	if errors.Is(err, fs.ErrNotExist) {
		return r
	}
	if err != nil || len(names) > MaxRecords {
		r.failed = true
		return r
	}
	for _, name := range names {
		if !recordName.MatchString(name) {
			continue
		}
		data, err := fsread.ReadSmall(filepath.Join(dir, name), MaxRecordBytes)
		if errors.Is(err, fs.ErrNotExist) {
			// The process ended between the listing and the read.
			continue
		}
		if err != nil {
			r.stray = true
			continue
		}
		var rec record
		var session string
		if json.Unmarshal(data, &rec) != nil || json.Unmarshal(rec.SessionID, &session) != nil || session == "" {
			r.stray = true
			continue
		}
		l := live{file: name}
		if json.Unmarshal(rec.Status, &l.status) == nil {
			l.wait, l.known = waitKind(rec.WaitingFor)
		}
		// A time that doesn't read leaves since 0: the marker falls back
		// to when it first saw the process idle.
		_ = json.Unmarshal(rec.StatusUpdatedAt, &l.since)
		r.bySession[session] = append(r.bySession[session], l)
	}
	return r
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
