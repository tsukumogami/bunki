package waits

import (
	"context"
	"encoding/json"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// ModeReader runs koto's mode read of one harness session. kotorun.Runner
// is the real one.
type ModeReader interface {
	Mode(ctx context.Context, h kotorun.HarnessID) (kotorun.Result, error)
}

// ReadMode reads whether koto counts harness session h as interactive, and
// answers from koto's exit code and answer:
//
//   - exit 0, a JSON object with no error member, v the number 1 and
//     interactive true: interactive, whatever because says (a session koto
//     holds no mode for reads interactive, because no-record);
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
func ReadMode(ctx context.Context, koto ModeReader, h kotorun.HarnessID) pagedata.ModeDoc {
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
		return pagedata.ModeDoc{Status: pagedata.ModeInteractive}
	}
	return pagedata.ModeDoc{Status: pagedata.ModeNotInteractive}
}
