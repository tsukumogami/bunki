package sessions

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/hostlib"
)

// logDir is the data directory's folder of logs, one per session, each named
// by its dispatch id.
const (
	logDir    = "sessions"
	logSuffix = ".jsonl"
)

// maxLog is the longest log read back, about a hundred thousand acts.
const maxLog = 8 << 20

// maxWhy is the longest reason logged, in bytes. A process gives its own
// reason for exiting, so its length isn't bunki's to choose.
const maxWhy = 500

// The events a log line can hold.
const (
	eventRegistered = "registered"
	eventStarted    = "started"
	eventStopped    = "stopped"
	eventResumed    = "resumed"
	eventEnded      = "ended"
	eventRemoved    = "removed"
	eventActed      = "acted"
)

// entry is one line of a log. It has no field for a message, an environment,
// an argument or a folder, so none of those can reach the file.
type entry struct {
	Time  time.Time `json:"time"`
	Event string    `json:"event"`
	// Kind, DispatchID, SessionID and From are on the registered line.
	Kind       string             `json:"kind,omitempty"`
	DispatchID hostlib.DispatchID `json:"dispatch_id,omitempty"`
	SessionID  hostlib.SessionID  `json:"session_id,omitempty"`
	From       string             `json:"from,omitempty"`
	// Why is on a stopped line, Act on an acted one.
	Why string `json:"why,omitempty"`
	Act string `json:"act,omitempty"`
}

// logPath is a session's log, relative to the data directory. The caller has
// checked id with Valid.
func logPath(id hostlib.DispatchID) string {
	return filepath.Join(logDir, string(id)+logSuffix)
}

// history is what a log says of its session.
type history struct {
	sessionID  hostlib.SessionID
	registered time.Time
	lastAct    time.Time
	// last is the last event that moved the session: neither an act nor its
	// removal, which niwa's holds say better.
	last string
	why  string
	// started is whether its process ever started.
	started  bool
	finished bool
}

// apply adds one line to what's known.
func (h *history) apply(e entry) {
	switch e.Event {
	case eventActed:
		h.lastAct = e.Time
		return
	case eventRegistered:
		h.sessionID, h.registered, h.lastAct = e.SessionID, e.Time, e.Time
	case eventStarted, eventResumed:
		h.started = true
		h.why = ""
	case eventStopped:
		h.why = e.Why
	case eventEnded:
		h.finished = true
		h.why = ""
	default:
		return
	}
	h.last = e.Event
}

// replay reads a log. A line that doesn't parse, as one a crash cut short, is
// passed over.
func replay(data []byte) history {
	var h history
	for line := range bytes.Lines(data) {
		var e entry
		if json.Unmarshal(line, &e) == nil {
			h.apply(e)
		}
	}
	return h
}

// clip makes a reason fit a log line.
func clip(why string) string {
	why = strings.ToValidUTF8(why, "\uFFFD")
	if len(why) <= maxWhy {
		return why
	}
	cut := maxWhy
	for !utf8.RuneStart(why[cut]) {
		cut--
	}
	return why[:cut]
}
