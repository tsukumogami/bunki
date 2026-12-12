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

// ErrRecordTooLarge is returned by LastTurnLine for a record larger than the
// read cap: the line read last wouldn't be the record's last line.
var ErrRecordTooLarge = errors.New("the record is larger than bunki reads")

// LastTurnLine returns the kind of the last turn-bearing line in the record
// of the session t points at: the last user, assistant or system line that
// isn't a sidechain's. The record is found and checked as Conversation finds
// it, and a record that begins with another session's line has none.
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
	info, err := fsread.Lstat(real)
	if err != nil {
		return LineKind{}, err
	}
	if info.Size() > fsread.RecordCaps.MaxBytes {
		return LineKind{}, ErrRecordTooLarge
	}

	var (
		last    LineKind
		found   bool
		checked bool
		other   bool
	)
	err = fsread.Lines(real, fsread.RecordCaps, func(raw []byte) bool {
		var l struct {
			Type        string `json:"type"`
			Subtype     string `json:"subtype"`
			SessionID   string `json:"sessionId"`
			IsSidechain bool   `json:"isSidechain"`
		}
		if json.Unmarshal(raw, &l) != nil {
			return true
		}
		switch l.Type {
		case "user", "assistant", "system":
		default:
			return true
		}
		if !checked && l.Type != "system" {
			checked = true
			if l.SessionID != t.Session.SessionID {
				other = true
				return false
			}
		}
		if l.IsSidechain {
			return true
		}
		last = LineKind{Type: l.Type}
		if l.Type == "system" {
			last.Subtype = l.Subtype
		}
		found = true
		return true
	})
	switch {
	case err != nil:
		return LineKind{}, err
	case other || !found:
		return LineKind{}, ErrNoTurnLine
	}
	return last, nil
}
