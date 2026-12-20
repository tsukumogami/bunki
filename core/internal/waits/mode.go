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
func ReadMode(ctx context.Context, koto ModeReader, h kotorun.HarnessID, niwa NiwaFacts, now time.Time) pagedata.ModeDoc {
	bad := pagedata.ModeDoc{Status: pagedata.ModeUnreadable}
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
	if interactive {
		var because string
		if json.Unmarshal(raw["because"], &because) == nil && because == becauseNoRecord && niwa.unattended(now) {
			return pagedata.ModeDoc{Status: pagedata.ModeNotInteractive}
		}
		return pagedata.ModeDoc{Status: pagedata.ModeInteractive}
	}
	return pagedata.ModeDoc{Status: pagedata.ModeNotInteractive}
}
