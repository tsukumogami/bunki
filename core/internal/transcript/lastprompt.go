package transcript

import (
	"bytes"
	"errors"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// LastPrompt returns when the newest prompt in the record of the session t points
// at was sent, zero when it finds none. It reads back from the record's end to that
// prompt, but no further than the read cap, so it finds none before a longer turn.
// An error says the newest prompt can't be told: the record can't be read, or a line
// too long to read comes after the last one that can, and may have been one.
func (s Source) LastPrompt(t tasks.Task) (time.Time, error) {
	if s.HomeErr != nil {
		return time.Time{}, s.HomeErr
	}
	real, status, problem := s.locate(t)
	switch status {
	case pagedata.StatusNothingRecorded:
		return time.Time{}, nil
	case pagedata.StatusUnreadable:
		return time.Time{}, errors.New(problem)
	}
	var at time.Time
	var bad error
	err := fsread.LinesBack(real, fsread.RecordCaps, -1, func(raw []byte, _ int64) bool {
		// Only a line that could be a prompt is decoded: a turn can be long.
		if !bytes.Contains(raw, []byte(`"user"`)) {
			return true
		}
		l, ok := classify(raw)
		if !ok || l.Type != "user" || l.IsSidechain || l.IsMeta || l.IsCompactSummary || l.SessionID != t.Session.SessionID {
			return true
		}
		if _, ok := promptText(l); !ok {
			return true
		}
		at, bad = time.Parse(time.RFC3339Nano, l.Timestamp)
		return false
	}, func(int64) bool {
		bad = errLineSkipped
		return false
	})
	if err == nil {
		err = bad
	}
	if err != nil {
		return time.Time{}, err
	}
	return at, nil
}
