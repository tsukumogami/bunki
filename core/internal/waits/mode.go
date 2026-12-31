package waits

import (
	"context"
	"encoding/json"
	"maps"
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

// The reasons koto gives for its answer that change with the clock:
// becauseNoRecord, for a session nothing told it the mode of, does by niwa's
// facts, and the other two until the last lease or the person's window ends.
const (
	becauseNoRecord = "no-record"
	becauseLease    = "lease"
	becauseActivity = "activity"
)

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
	m, ok := RunMode(ctx, koto, h)
	if !ok {
		return pagedata.ModeDoc{Status: pagedata.ModeUnreadable}
	}
	return m.doc(niwa, now)
}

// Mode is koto's answer about one harness session's mode. It holds all that
// koto's own rule goes by, so the answer at a later moment needs no koto run.
type Mode struct {
	interactive bool
	because     string

	// recorded is set when koto has a mode on record for the session.
	recorded bool

	// leases are when each holder's lease ends, and active is when a person
	// last used the session, zero when koto gives no time.
	leases map[string]time.Time
	active time.Time

	// rest is everything else in the answer but the time it was given.
	rest string
}

// RunMode reads the mode of harness session h, and is false for each of the
// answers ReadMode calls unreadable.
func RunMode(ctx context.Context, koto ModeReader, h kotorun.HarnessID) (Mode, bool) {
	return ModeOf(koto.Mode(ctx, h))
}

// ModeOf reads koto's answer to a mode read or to a lease, which has the same
// form.
func ModeOf(res kotorun.Result, err error) (Mode, bool) {
	if err != nil || res.ExitCode != 0 {
		return Mode{}, false
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(res.Stdout, &raw); err != nil || raw == nil {
		return Mode{}, false
	}
	if _, ok := raw["error"]; ok {
		return Mode{}, false
	}
	var v json.Number
	if !decodeNumber(raw["v"], &v) || v.String() != formatVersion {
		return Mode{}, false
	}
	var m Mode
	if isNull(raw["interactive"]) || json.Unmarshal(raw["interactive"], &m.interactive) != nil {
		return Mode{}, false
	}
	// What bunki can't make out of the rest leaves koto's answer to stand.
	var because string
	if json.Unmarshal(raw["because"], &because) == nil {
		m.because = because
	}
	m.recorded = !isNull(raw["record"])
	var active struct {
		At time.Time `json:"at"`
	}
	if json.Unmarshal(raw["activity"], &active) == nil {
		m.active = active.At
	}
	delete(raw, "read_at")
	var leases []struct {
		Holder string    `json:"holder"`
		Kind   string    `json:"kind"`
		Until  time.Time `json:"expires_at"`
	}
	if json.Unmarshal(raw["leases"], &leases) == nil {
		delete(raw, "leases")
		m.leases = map[string]time.Time{}
		for _, l := range leases {
			if who := l.Kind + " " + l.Holder; l.Until.After(m.leases[who]) {
				m.leases[who] = l.Until
			}
		}
	}
	rest, _ := json.Marshal(raw)
	m.rest = string(rest)
	return m, true
}

// doc is the document for what koto answered, at the moment it did.
func (m Mode) doc(niwa NiwaFacts, now time.Time) pagedata.ModeDoc {
	if !m.interactive || m.because == becauseNoRecord && niwa.unattended(now) {
		return pagedata.ModeDoc{Status: pagedata.ModeNotInteractive}
	}
	return pagedata.ModeDoc{Status: pagedata.ModeInteractive}
}

// At is the document at now, which may be long after the read. A session koto
// counted as interactive for a lease, or for a person's use of it, is so until
// the last of those ends. Then koto goes by the mode on record, and without one
// it says no-record. Whatever else could change the answer is written to koto's
// files.
func (m Mode) At(niwa NiwaFacts, now time.Time) pagedata.ModeDoc {
	return m.at(now).doc(niwa, now)
}

// ByNiwa reports whether what At says at now rests on niwa's facts.
func (m Mode) ByNiwa(now time.Time) bool {
	m = m.at(now)
	return m.interactive && m.because == becauseNoRecord
}

// at is m with the leases and the person's use that have ended by now taken out.
func (m Mode) at(now time.Time) Mode {
	if !m.interactive || m.because != becauseLease && m.because != becauseActivity {
		return m
	}
	var until time.Time
	if !m.active.IsZero() {
		until = m.active.Add(PersonWindow)
	}
	for _, end := range m.leases {
		if end.After(until) {
			until = end
		}
	}
	if !until.IsZero() && !now.Before(until) {
		m.interactive, m.because = !m.recorded, becauseNoRecord
	}
	return m
}

// leaseKind is the kind koto gives a lease a program takes, as bunki's is.
const leaseKind = "program"

// LeaseEnd is when holder's lease ends, false when the answer has none.
func (m Mode) LeaseEnd(holder kotorun.Holder) (time.Time, bool) {
	end, held := m.leases[leaseKind+" "+holder.Arg()]
	return end, held
}

// Renews reports whether m, koto's answer to holder's lease, says the same as
// kept but for when that lease ends. A first take doesn't: kept has no lease of
// holder's then.
func (m Mode) Renews(kept Mode, holder kotorun.Holder) bool {
	who := leaseKind + " " + holder.Arg()
	until, held := m.leases[who]
	if _, before := kept.leases[who]; !held || !before {
		return false
	}
	leases := maps.Clone(kept.leases)
	leases[who] = until
	return maps.EqualFunc(leases, m.leases, time.Time.Equal) && m.rest == kept.rest
}
