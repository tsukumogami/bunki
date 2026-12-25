package transcript

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// LineKind is the kind of one record line: its type and, for a system line,
// its subtype. Nothing else of the line is kept.
type LineKind struct {
	Type, Subtype string
}

// TurnEnded reports whether k is the line the harness writes when a turn
// ends: a system line of subtype turn_duration.
func (k LineKind) TurnEnded() bool {
	return k.Type == "system" && k.Subtype == "turn_duration"
}

// ErrNoTurnLine is returned by LastTurnLine when the record holds no
// turn-bearing line of the session, or doesn't exist yet.
var ErrNoTurnLine = errors.New("the record has no turn-bearing line")

// errLineSkipped is returned by a read back from the record's end that meets a
// line too long to read before the one it looks for. That line may have been
// the one, so an earlier line can't stand for it.
var errLineSkipped = errors.New("the record's end has a line too long to read")

// turnLine is the part of a record line LastTurnLine looks at.
type turnLine struct {
	Type        string `json:"type"`
	Subtype     string `json:"subtype"`
	SessionID   string `json:"sessionId"`
	IsSidechain bool   `json:"isSidechain"`
}

// parseTurnLine reads raw as a record line, and false for one that doesn't
// parse or isn't a user, assistant or system line.
func parseTurnLine(raw []byte) (turnLine, bool) {
	var l turnLine
	if json.Unmarshal(raw, &l) != nil {
		return l, false
	}
	switch l.Type {
	case "user", "assistant", "system":
		return l, true
	}
	return l, false
}

// LastTurnLine returns the kind of the last turn-bearing line in the record
// of the session t points at: the last user, assistant or system line that
// isn't a sidechain's. The record is found and checked as Conversation finds
// it, and a record that begins with another session's line has none. When a
// line too long to read comes after the last turn-bearing line, it returns an
// error: that line may have begun or ended a turn, so the kind isn't known.
//
// The task list reads every listed session's mark every few seconds, so the
// read doesn't grow with the record: it goes backward from the record's end
// to the first turn-bearing line, and the session check reads forward from
// the start only to the record's first user or assistant line, never past
// the line the backward read found. Each read keeps the read cap.
func (s Source) LastTurnLine(t tasks.Task) (LineKind, error) {
	if t.Session.Agent != "" && t.Session.Agent != claudeAgent {
		return LineKind{}, fmt.Errorf("agent %q keeps no harness record", t.Session.Agent)
	}
	if s.HomeErr != nil {
		return LineKind{}, s.HomeErr
	}
	real, status, problem := s.locate(t)
	switch status {
	case pagedata.StatusNothingRecorded:
		return LineKind{}, ErrNoTurnLine
	case pagedata.StatusUnreadable:
		return LineKind{}, errors.New(problem)
	}

	// The backward read also keeps the session of the earliest user or
	// assistant line it passed, a sidechain's, so the session check needn't
	// read past the line it found: when no user or assistant line comes
	// before that one, the earliest after it is the record's first.
	var (
		last       LineKind
		found      bool
		at         int64
		laterOther bool
		laterSeen  bool
		skipped    bool
	)
	err := fsread.LinesBack(real, fsread.RecordCaps, -1, func(raw []byte, lineAt int64) bool {
		l, ok := parseTurnLine(raw)
		if !ok {
			return true
		}
		if l.IsSidechain {
			if l.Type != "system" {
				laterSeen, laterOther = true, l.SessionID != t.Session.SessionID
			}
			return true
		}
		last = LineKind{Type: l.Type}
		if l.Type == "system" {
			last.Subtype = l.Subtype
		}
		found, at = true, lineAt
		return false
	}, func(int64) bool {
		skipped = true
		return false
	})
	switch {
	case err != nil:
		return LineKind{}, err
	case skipped:
		return LineKind{}, errLineSkipped
	case !found:
		return LineKind{}, ErrNoTurnLine
	}

	checked, other := false, false
	// A skipped line doesn't say whose record this is, so the next one is asked.
	_, err = fsread.LinesFrom(real, fsread.RecordCaps, 0, func(raw []byte, lineAt int64) bool {
		if lineAt > at {
			return false
		}
		l, ok := parseTurnLine(raw)
		if !ok || l.Type == "system" {
			return true
		}
		checked, other = true, l.SessionID != t.Session.SessionID
		return false
	}, nil)
	if err != nil {
		return LineKind{}, err
	}
	if !checked && laterSeen {
		other = laterOther
	}
	if other {
		return LineKind{}, ErrNoTurnLine
	}
	return last, nil
}
