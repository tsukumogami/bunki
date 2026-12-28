package niwarun

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/refusal"
)

// Schema names of the documents retask prints.
const (
	retaskSchema  = "niwa.retask/v1"
	refusalSchema = "niwa.refusal/v1"
)

// Limits on what a retask answer may hold.
const (
	maxAnswer   = 1 << 20
	maxDetail   = 4 << 10
	maxDeclined = 64
	// MaxPrompt is the longest prompt bunki-core passes niwa, in bytes. niwa
	// carries it in one argument, alongside up to 4 KiB of its own.
	MaxPrompt = 64 << 10
)

// Target names a niwa session: a plain token of letters, digits, '.', '_'
// and '-', never "..", at most 128 characters. NewTarget is the only way to
// make one that isn't empty.
type Target struct{ s string }

var tokenRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// NewTarget validates s as a target.
func NewTarget(s string) (Target, error) {
	if !tokenRe.MatchString(s) || strings.Contains(s, "..") {
		return Target{}, errors.New("the target isn't a plain token")
	}
	return Target{s}, nil
}

// Arg is the target as niwa's argument.
func (t Target) Arg() string { return t.s }

// Prompt is text for a session: valid UTF-8 with no NUL byte, not only
// whitespace, at most MaxPrompt bytes. It always follows "--" on niwa's
// command line, so it can't be read as a flag. NewPrompt is the only way to
// make one that isn't empty.
type Prompt struct{ s string }

// NewPrompt validates s as a prompt.
func NewPrompt(s string) (Prompt, error) {
	switch {
	case strings.TrimSpace(s) == "":
		return Prompt{}, errors.New("the text is empty")
	case len(s) > MaxPrompt:
		return Prompt{}, errors.New("the text is longer than 64 KiB")
	case !utf8.ValidString(s) || strings.ContainsRune(s, 0):
		return Prompt{}, errors.New("the text isn't valid UTF-8 text")
	}
	return Prompt{s}, nil
}

// Arg is the prompt as niwa's argument.
func (p Prompt) Arg() string { return p.s }

// Outcome is what came of a state-changing niwa command.
type Outcome string

// The outcomes, with Started in dispatch.go. Unreadable covers a run that couldn't start, timed out, or
// printed no document bunki-core can read: niwa may or may not have acted.
const (
	Delivered  Outcome = "delivered"
	Refused    Outcome = "refused"
	Unreadable Outcome = "unreadable"
)

// Declined is one call niwa's retask declined, by tool and label.
type Declined struct {
	Tool  string `json:"tool"`
	Label string `json:"label"`
}

// Answer is a state-changing command's result, read by schema and reason
// word only, but for GateTimedOut.
type Answer struct {
	Outcome  Outcome
	ID       string // a started task's id: niwa's dispatch id, or its session id
	Reason   string
	Detail   string
	Declined []Declined

	// Blockers are the reason words of everything that keeps a refused removal
	// from going ahead, Reason first.
	Blockers []string

	// GateTimedOut says that the workspace's own check, removal-gate among
	// Blockers, ran out of time and found nothing. niwa has no word for it, so
	// it's read from niwa's text.
	GateTimedOut bool

	// Losses is the work niwa names in a removal it refused, as niwa gives it.
	Losses []refusal.Loss

	// Unchecked is whether niwa names, beside that work, checks it couldn't make.
	Unchecked bool
}

// reasonRe is the shape of a niwa reason word.
var reasonRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// flagInterrupt has retask stop the session's turn before it delivers.
const flagInterrupt = "--interrupt"

// Retask runs `niwa retask --json -- <target> <prompt>` from dir, the task's
// workspace root, which must be absolute.
func (r Runner) Retask(ctx context.Context, dir string, target Target, prompt Prompt) Answer {
	if !filepath.IsAbs(dir) || target.s == "" || prompt.s == "" {
		return Answer{Outcome: Unreadable}
	}
	return r.retask(ctx, invocation{
		args:    []string{subRetask, flagJSON, endOfOptions, target.Arg(), prompt.Arg()},
		dir:     dir,
		timeout: RetaskTimeout,
		max:     maxAnswer,
	})
}

// RetaskInterrupt runs `niwa retask --json --interrupt -- <target> <prompt>`
// from dir, the task's workspace root, which must be absolute: niwa stops the
// session's turn and then delivers.
func (r Runner) RetaskInterrupt(ctx context.Context, dir string, target Target, prompt Prompt) Answer {
	if !filepath.IsAbs(dir) || target.s == "" || prompt.s == "" {
		return Answer{Outcome: Unreadable}
	}
	return r.retask(ctx, invocation{
		args:    []string{subRetask, flagJSON, flagInterrupt, endOfOptions, target.Arg(), prompt.Arg()},
		dir:     dir,
		timeout: RetaskTimeout,
		max:     maxAnswer,
	})
}

// retask runs one retask invocation and reads its answer. One that says the
// message was delivered counts also when the run was cut short (see ifWhole).
func (r Runner) retask(ctx context.Context, inv invocation) Answer {
	inv.keepCutShort = true
	res, err := r.run(ctx, inv)
	if err != nil {
		return Answer{Outcome: Unreadable}
	}
	return res.ifWhole(readRetask(res), Delivered)
}

// readRetask reads a retask run's output: a niwa.retask/v1 document on exit
// 0 is a delivery, a niwa.refusal/v1 document with a reason word is a
// refusal, and anything else is unreadable.
func readRetask(res Result) Answer {
	var head struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(res.Stdout, &head); err != nil {
		return Answer{Outcome: Unreadable}
	}
	switch head.Schema {
	case retaskSchema:
		if res.ExitCode != 0 {
			return Answer{Outcome: Unreadable}
		}
		var doc struct {
			Declined []Declined `json:"declined"`
		}
		if err := json.Unmarshal(res.Stdout, &doc); err != nil {
			return Answer{Outcome: Unreadable}
		}
		if len(doc.Declined) > maxDeclined {
			doc.Declined = doc.Declined[:maxDeclined]
		}
		return Answer{Outcome: Delivered, Declined: doc.Declined}
	case refusalSchema:
		return readRefusal(res.Stdout)
	default:
		return Answer{Outcome: Unreadable}
	}
}

// readRefusal reads a niwa.refusal/v1 document: its reason word and detail,
// or unreadable when the reason isn't a reason word.
func readRefusal(out []byte) Answer {
	var doc struct {
		Reason string `json:"reason"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(out, &doc); err != nil || !reasonRe.MatchString(doc.Reason) {
		return Answer{Outcome: Unreadable}
	}
	return Answer{Outcome: Refused, Reason: doc.Reason, Detail: clip(doc.Detail, maxDetail)}
}

// clip cuts s to at most n bytes, on a rune boundary.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
