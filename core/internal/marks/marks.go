// Package marks works out what each listed task is doing: Working, Your
// turn, Not running or Unknown. It reads the harness's per-process status
// records, <harness home>/sessions/<pid>.json, through fsread, and keeps only
// each record's sessionId, status and waitingFor. It combines a session's
// record with niwa's exists answer and the kind of the last turn-bearing
// line of the session's transcript.
//
// The records aren't a documented contract, so every read bunki can't trust
// gives Unknown, never Working. Marks starts no program and writes no file.
//
// One Marker is shared by every caller, so its "idle since" table, the time
// it first saw each process idle, is the same whether the task list or
// another caller asks.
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
)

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

// LastLine reads the kind of the last turn-bearing line of a task's
// transcript. transcript.Source.LastTurnLine is the real one.
type LastLine func(t tasks.Task) (transcript.LineKind, error)

// Marker marks tasks. Build one with New and share it.
type Marker struct {
	home     string
	homeErr  error
	lastLine LastLine
	now      func() time.Time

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
	return newMarker(src.Home, src.HomeErr, src.LastTurnLine, time.Now)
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

// record is the part of a per-process record marks keeps. Each field is
// decoded on its own, so a record whose session id reads but whose other
// fields don't match the known shape still counts as that session's.
type record struct {
	SessionID  json.RawMessage `json:"sessionId"`
	Status     json.RawMessage `json:"status"`
	WaitingFor json.RawMessage `json:"waitingFor"`
}

// live is one record read and attributed to a session.
type live struct {
	file   string
	status string
	known  bool // the record matched the known shape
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

// Marks returns one mark per task, in order. It reads the sessions
// directory once.
func (m *Marker) Marks(ts []tasks.Task) []string {
	out := make([]string, len(ts))
	r := m.read()
	now := m.now()

	m.mu.Lock()
	defer m.mu.Unlock()
	seen := map[process]bool{}
	for i, t := range ts {
		out[i] = m.mark(t, r, now, seen)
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
	return out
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

func (m *Marker) mark(t tasks.Task, r reading, now time.Time, seen map[process]bool) string {
	if r.failed {
		return pagedata.MarkUnknown
	}
	if t.Session.Agent != "" && t.Session.Agent != claudeAgent {
		return pagedata.MarkUnknown
	}
	recs := r.bySession[t.Session.SessionID]
	switch {
	case len(recs) > 1:
		return pagedata.MarkUnknown
	case len(recs) == 0:
		if r.stray || !t.Session.Answered() {
			return pagedata.MarkUnknown
		}
		return pagedata.MarkNotRunning
	}
	rec := recs[0]
	if !rec.known {
		return pagedata.MarkUnknown
	}
	switch rec.status {
	case statusBusy, statusShell, statusWaiting:
		// A permission request or a question is waiting on a person, but
		// it's never Your turn.
		return pagedata.MarkWorking
	case statusIdle:
	default:
		return pagedata.MarkUnknown
	}

	p := process{session: t.Session.SessionID, file: rec.file}
	seen[p] = true
	since, ok := m.idleSince[p]
	if !ok {
		since = now
		m.idleSince[p] = now
	}
	if now.Sub(since) >= IdleSettle {
		return pagedata.MarkYourTurn
	}
	if m.lastLine != nil {
		if k, err := m.lastLine(t); err == nil && k.TurnEnded() {
			return pagedata.MarkYourTurn
		}
	}
	// The harness flips its status before the transcript catches up.
	return pagedata.MarkWorking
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
		if json.Unmarshal(rec.Status, &l.status) == nil && validWaitingFor(rec.WaitingFor) {
			l.known = true
		}
		r.bySession[session] = append(r.bySession[session], l)
	}
	return r
}

// validWaitingFor reports whether a record's waitingFor is absent, null, a
// string or an object: the shapes the harness writes.
func validWaitingFor(raw json.RawMessage) bool {
	if raw == nil {
		return true
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return false
	}
	switch v.(type) {
	case nil, string, map[string]any:
		return true
	}
	return false
}
