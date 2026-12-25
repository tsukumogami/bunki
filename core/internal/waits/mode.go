package waits

import (
	"context"
	"encoding/json"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// ModeReader runs koto's mode read of one harness session. kotorun.Runner
// is the real one.
type ModeReader interface {
	Mode(ctx context.Context, h kotorun.HarnessID) (kotorun.Result, error)
}

// PersonWindow is how long after a person was last active in a session they
// still count as there. It mirrors koto's default activity window, the one
// `koto session mode get` uses without --window.
const PersonWindow = 900 * time.Second

// personAhead is how far ahead of bunki-core's clock a person's activity may
// be and still count as recent, the allowance koto gives a caller's times. A
// time further ahead can't be trusted, so it counts as no activity.
const personAhead = 60 * time.Second

// becauseNoRecord is koto's reason for a session nothing told it the mode of.
const becauseNoRecord = "no-record"

// niwaAuto is the mode niwa holds for a session that runs unattended.
const niwaAuto = "auto"

// NiwaFacts are what niwa's listing says about a session's mode: the mode,
// empty when niwa gives none, and when a person was last active in the
// session.
type NiwaFacts struct {
	Mode     string
	Activity tasks.Activity
}

// unattended reports whether niwa says the session runs on its own: its mode
// is auto and niwa can tell that no person was active in it within
// PersonWindow of now.
func (f NiwaFacts) unattended(now time.Time) bool {
	if f.Mode != niwaAuto || !f.Activity.Known {
		return false
	}
	if f.Activity.At == nil {
		return true
	}
	age := now.Sub(*f.Activity.At)
	return age < -personAhead || age >= PersonWindow
}

// ModeAnswer is a mode read's document, and when it stops being true with
// nothing written: when a lease ends, or a person has been away for
// PersonWindow. koto writes nothing then, so no change signal comes. Until is
// zero for an answer time alone doesn't change.
type ModeAnswer struct {
	pagedata.ModeDoc
	Until time.Time
}

// modeUntil is the first moment after now that one of the things koto or niwa
// counted runs out. koto's own answer names each.
func modeUntil(raw map[string]json.RawMessage, niwa NiwaFacts, now time.Time) time.Time {
	var ends []time.Time
	var leases []struct {
		ExpiresAt time.Time `json:"expires_at"`
	}
	if json.Unmarshal(raw["leases"], &leases) == nil {
		for _, l := range leases {
			ends = append(ends, l.ExpiresAt)
		}
	}
	var activity *struct {
		At time.Time `json:"at"`
	}
	if json.Unmarshal(raw["activity"], &activity) == nil && activity != nil {
		ends = append(ends, activity.At.Add(PersonWindow))
	}
	if niwa.Activity.At != nil {
		ends = append(ends, niwa.Activity.At.Add(PersonWindow))
	}
	var first time.Time
	for _, end := range ends {
		if end.After(now) && (first.IsZero() || end.Before(first)) {
			first = end
		}
	}
	return first
}

// ReadMode reads whether koto counts harness session h as interactive, and
// answers from koto's exit code and answer:
//
//   - exit 0, a JSON object with no error member, v the number 1 and
//     interactive true: interactive, unless because is no-record and niwa
//     says the session is unattended, which is not_interactive;
//   - the same with interactive false: not_interactive;
//   - anything else: unreadable. That's a run that failed, was cut at the
//     time limit or printed past the cap, any non-zero exit (exit 2 from a
//     koto without the command included), an error member, a v other than
//     1, an interactive that isn't a boolean, and an answer that isn't a
//     JSON object.
//
// A koto without the mode read can't say a stop is a fault, so it reads as
// can't tell, never as not_interactive. koto's stderr is never read, and
// because is never passed on.
//
// koto answers no-record for most sessions niwa dispatched, since a dispatch
// doesn't tell koto the mode. niwa's facts decide that answer alone: a mode
// set by hand, a lease, recent activity and a launch record each give another
// because, and koto's answer stands.
func ReadMode(ctx context.Context, koto ModeReader, h kotorun.HarnessID, niwa NiwaFacts, now time.Time) ModeAnswer {
	bad := ModeAnswer{ModeDoc: pagedata.ModeDoc{Status: pagedata.ModeUnreadable}}
	res, err := koto.Mode(ctx, h)
	if err != nil || res.ExitCode != 0 {
		return bad
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(res.Stdout, &raw); err != nil || raw == nil {
		return bad
	}
	if _, ok := raw["error"]; ok {
		return bad
	}
	var v json.Number
	if !decodeNumber(raw["v"], &v) || v.String() != formatVersion {
		return bad
	}
	var interactive bool
	if isNull(raw["interactive"]) || json.Unmarshal(raw["interactive"], &interactive) != nil {
		return bad
	}
	answer := func(status string) ModeAnswer {
		return ModeAnswer{ModeDoc: pagedata.ModeDoc{Status: status}, Until: modeUntil(raw, niwa, now)}
	}
	if interactive {
		var because string
		if json.Unmarshal(raw["because"], &because) == nil && because == becauseNoRecord && niwa.unattended(now) {
			return answer(pagedata.ModeNotInteractive)
		}
		return answer(pagedata.ModeInteractive)
	}
	return answer(pagedata.ModeNotInteractive)
}
