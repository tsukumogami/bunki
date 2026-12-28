package sessions

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// logDir is the data directory's folder of logs, one per session, each named
// by its session id, which is known before niwa registers the session.
const (
	logDir    = "sessions"
	logSuffix = ".jsonl"
)

// maxLine is the longest line of a log, newline included. A log has no limit of
// its own: it's read back line by line. The longest line holds the first
// message, which bunki-core's API takes up to 64 KiB of. JSON can write a byte
// as six, so that's up to 384 KiB of the line.
const maxLine = 1 << 20

// maxRequests is how many ended requests are read back, the newest. It's as
// many as permreq.Hosted keeps of a session, its maxLines: change the two
// together.
const maxRequests = 200

// maxWhy is the longest reason logged, in bytes. A process gives its own
// reason for exiting, so its length isn't bunki's to choose.
const maxWhy = 500

// The events a log line can hold.
const (
	eventPrepared   = "prepared"
	eventRegistered = "registered"
	eventStarting   = "starting" // a process is about to start
	eventStarted    = "started"
	eventStopped    = "stopped"
	eventResumed    = "resumed"
	eventSending    = "sending" // the first message is about to go
	eventSent       = "sent"    // and went
	eventEnded      = "ended"
	eventRemoved    = "removed"
	eventActed      = "acted"
	eventRequest    = "request" // a permission request or a question has ended
)

// actMessage is the act of sending a message.
const actMessage = "message"

// entry is one line of a log. It has no field for an environment, an argument,
// an error's text or what a permission request asked for, so none of those can
// reach the file.
type entry struct {
	// Time and Event stay first: startsFirstLine knows a first line that was cut
	// short by them.
	Time  time.Time `json:"time"`
	Event string    `json:"event"`
	// SessionID, Workspace, Instance and Message are on the prepared line, written
	// before niwa registers the session so that a crash loses none. niwa
	// doesn't keep the first message, and a start that failed before sending
	// it needs it again; nor does its hold name the workspace.
	SessionID hostlib.SessionID `json:"session_id,omitempty"`
	Workspace string            `json:"workspace,omitempty"`
	Instance  string            `json:"instance,omitempty"`
	Message   string            `json:"message,omitempty"`
	// DispatchID is on the registered line.
	DispatchID hostlib.DispatchID `json:"dispatch_id,omitempty"`
	// PID and Began, the process's id and when it started, are on a started
	// and a resumed line.
	PID   int   `json:"pid,omitempty"`
	Began int64 `json:"began,omitempty"`
	// Program is the path of the program the process runs, on the same lines.
	// A log from before bunki wrote it has none.
	Program string `json:"program,omitempty"`
	// Why is on a stopped line, and Unended with it when the process may
	// still be alive.
	Why     string `json:"why,omitempty"`
	Unended bool   `json:"unended,omitempty"`
	// Act is on an acted line.
	Act string `json:"act,omitempty"`
	// Request, Tool, Outcome and Reason are on a request line, whose time is
	// when the request ended.
	Request string      `json:"request,omitempty"`
	Tool    string      `json:"tool,omitempty"`
	Outcome string      `json:"outcome,omitempty"`
	Reason  permreq.Why `json:"reason,omitempty"`
}

// logPath is a session's log, relative to the data directory. The caller has
// checked id with Valid.
func logPath(id hostlib.SessionID) string {
	return filepath.Join(logDir, string(id)+logSuffix)
}

// history is what a log says of its session.
type history struct {
	dispatchID hostlib.DispatchID
	workspace  string
	instance   string
	registered time.Time
	lastAct    time.Time
	// last is the last event that moved the session: not an act, the first
	// message, or its removal, which niwa's holds say better.
	last string
	why  string
	// message is the first message until it has been sent, and empty from then
	// on, or when the log is lost. unsure is whether it was about to be sent
	// when bunki or the send failed, or a line that may have said so was
	// skipped, so nobody can tell whether it arrived.
	message  string
	unsure   bool
	finished bool
	// removed is whether the last line of a log read back says so, for an open;
	// after that the session's own removed is what counts. bunki writes nothing
	// more to a removed session's log (recordLocked), so a line after that one,
	// whatever it holds, was written once niwa listed the hold again.
	removed bool
	// left is the process the log has as running, along with one niwa named at
	// open when they couldn't all be ended. unknown is whether one may be
	// running that the log can't name.
	left    []hostlib.LiveProcess
	unknown bool
	// damaged is whether a line was skipped that may have moved the session, with
	// none after it that settles where it stands.
	damaged bool
}

// withLive is left with the process niwa names, if any, added. One with the
// same id is the same process when either start time is unknown, and then the
// known time is kept, since a process can't be confirmed without it.
func withLive(left []hostlib.LiveProcess, live *hostlib.LiveProcess) []hostlib.LiveProcess {
	if live == nil {
		return left
	}
	all := slices.Clone(left)
	for i, p := range all {
		if p.PID == live.PID && (p.Started == live.Started || p.Started == 0 || live.Started == 0) {
			all[i].Started = cmp.Or(p.Started, live.Started)
			all[i].Program = cmp.Or(p.Program, live.Program)
			return all
		}
	}
	return append(all, *live)
}

// skip takes the place of a line that can't be read. Any line may have been the
// one that moved the session, until a later one settles it: a process starting,
// a stop that left none, or an end. A removal doesn't, since the session goes on
// where it stood when niwa lists its hold again. Nothing moves a session after its
// end but its removal, which niwa's holds say better.
func (h *history) skip() {
	if h.finished {
		return
	}
	h.damaged = true
	if h.message != "" || h.registered.IsZero() {
		h.unsure = true // the line may have said the first message was going
	}
}

// apply adds one line to what's known. It reports whether the line is of a kind
// bunki writes, and changes nothing when it isn't.
func (h *history) apply(e entry) bool {
	switch e.Event {
	case eventActed:
		h.lastAct = e.Time
		if e.Act == actMessage {
			h.message, h.unsure = "", false // the person has moved on
		}
		return true
	case eventSending:
		h.unsure = true
		return true
	case eventSent:
		h.message, h.unsure = "", false
		return true
	case eventPrepared:
		h.workspace, h.instance, h.message = e.Workspace, e.Instance, e.Message
		h.registered, h.lastAct = e.Time, e.Time
	case eventRegistered:
		h.dispatchID = e.DispatchID
	case eventRemoved:
		h.removed = true
		h.left, h.unknown = nil, false // no more is known of a process by now
		// damaged stays: see skip.
		return true
	case eventStarting:
		h.why, h.left, h.unknown, h.damaged = "", nil, true, false
	case eventStarted, eventResumed:
		h.why, h.unknown, h.damaged = "", false, false
		h.left = []hostlib.LiveProcess{{PID: e.PID, Started: e.Began, Program: e.Program}}
	case eventStopped:
		h.why = e.Why
		if !e.Unended {
			h.left, h.unknown, h.damaged = nil, false, false
		}
	case eventEnded:
		h.finished = true
		h.why = ""
		// It's logged only once no process is left that bunki knows of.
		h.left, h.unknown, h.damaged = nil, false, false
	default:
		return false
	}
	h.last = e.Event
	return true
}

// replayed is what a log's lines say, taken one at a time.
type replayed struct {
	history  history
	requests []permreq.Line // those that have ended, oldest first
	// begun is whether the log holds more than the start of its first line. One
	// that doesn't was cut short as that line was written.
	begun bool
	// skipped is how many lines couldn't be read: too long, not JSON, or of no
	// kind bunki writes. A last line cut short isn't one, unless it's the only
	// one and can't be the start of a first line.
	skipped int
}

// skip takes the place of a line that can't be read.
func (r *replayed) skip() {
	r.history.removed = false
	r.begun = true
	r.skipped++
	r.history.skip()
}

// add takes the next line. A last one that a crash cut short is passed over:
// niwa, a process and the first message each wait for a line of their own
// (prepared, starting, sending), so the ones before it allow for whatever had
// happened by then. The next line written ends it, and from then on it counts as
// any other that can't be read. Even cut short, it takes back a removal before it.
//
// An only line with no newline is a crash's cut when it can be the start of a
// first line. A first line that lacks just its newline counts as written: a crash
// may have cut it there, before niwa was asked for the session, but it may also
// have lost the newline later, and nothing in the log tells the two apart.
// Anything else is a log that lost its line breaks. It's damaged, but a line that
// can be read still counts for what it names, a process say.
func (r *replayed) add(line []byte) {
	r.history.removed = false // unless this one says it again
	whole := bytes.HasSuffix(line, []byte("\n"))
	var e entry
	known := json.Unmarshal(line, &e) == nil
	if known && e.Event != eventRequest {
		known = r.history.apply(e)
	}
	switch {
	case whole && known, known && e.Event == eventPrepared:
		r.begun = true
	case whole, !r.begun && !startsFirstLine(line):
		r.skip()
	}
	if !known || e.Event != eventRequest {
		return
	}
	// A request can end after its process has, so it says nothing of where the
	// session stands.
	if len(r.requests) == 2*maxRequests { // seldom, since it moves them all
		r.requests = slices.Delete(r.requests, 0, maxRequests)
	}
	r.requests = append(r.requests, permreq.Line{ID: e.Request, Tool: e.Tool, Outcome: e.Outcome, Reason: e.Reason, At: e.Time})
}

// startsFirstLine reports whether line can be the start of a log's first line,
// cut short: an unfinished object with nothing but a time before its event,
// which is prepared as far as it goes. Lines that run together give a finished
// object with more after it, or hold a second event. A quote in the first message
// is escaped, so none of its text reads as a field.
func startsFirstLine(line []byte) bool {
	var object json.RawMessage
	if err := json.NewDecoder(bytes.NewReader(line)).Decode(&object); !errors.Is(err, io.ErrUnexpectedEOF) {
		return false
	}
	rest, ok := strings.CutPrefix(string(line), "{")
	if !ok {
		return false
	}
	const start, field = `"time":"`, `"event":`
	if strings.HasPrefix(start, rest) {
		return true // cut before the time
	}
	if time, ok := strings.CutPrefix(rest, start); ok {
		_, rest, _ = strings.Cut(time, `",`) // nothing is left when it's cut in the time
	}
	const event = field + `"` + eventPrepared + `"`
	n := min(len(rest), len(event))
	return rest[:n] == event[:n] && strings.Count(rest, field) <= 1
}

// readLog reads what it can of a session's log back, in the memory of its
// longest line and the requests it keeps, however long the log is.
func readLog(d *appdata.Dir, id hostlib.SessionID) (replayed, error) {
	var r replayed
	if err := d.ReadLines(logPath(id), maxLine, r.add, r.skip); err != nil {
		return replayed{}, err
	}
	r.requests = r.requests[max(0, len(r.requests)-maxRequests):]
	return r, nil
}

// clip makes a reason fit a log line. Bytes that aren't UTF-8 become a
// question mark, since the page's fonts don't draw U+FFFD.
func clip(why string) string {
	why = strings.ToValidUTF8(why, "?")
	if len(why) <= maxWhy {
		return why
	}
	cut := maxWhy
	for !utf8.RuneStart(why[cut]) {
		cut--
	}
	return why[:cut]
}
