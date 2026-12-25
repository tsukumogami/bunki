package niwarun

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
)

// subCleanup is niwa's command that removes one session: its instance folder,
// its Claude Code entry and its session record.
const subCleanup = "cleanup"

// cleanupSchema is the document a cleanup that removed its target prints.
const cleanupSchema = "niwa.cleanup/v1"

// RemoveTimeout is how long a removal may run. niwa deletes an instance
// folder, which can be large, so it gets longer than a retask.
const RemoveTimeout = 5 * time.Minute

// Removed is the outcome of a cleanup niwa says it carried out.
const Removed Outcome = "removed"

// SessionID names one niwa session by the id niwa's listing gives it: a
// letter or digit, then letters, digits, '.', '_' and '-', never "..", at
// most 128 characters. It never starts with '-' and never holds '+', so it
// can't be read as a flag. NewSessionID is the only way to make one that
// isn't empty.
type SessionID struct{ s string }

var sessionIDRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// NewSessionID validates s as a session id.
func NewSessionID(s string) (SessionID, error) {
	if !sessionIDRe.MatchString(s) || strings.Contains(s, "..") {
		return SessionID{}, errors.New("a session id holds letters, digits, '.', '_' and '-', starts with a letter or digit, and is at most 128 characters")
	}
	return SessionID{s}, nil
}

// Arg is the session id as niwa's argument.
func (id SessionID) Arg() string { return id.s }

// Remove runs `niwa cleanup --json -- <session-id>` from root, the session's
// workspace root. It never asks niwa to skip a check: no force, no discard
// of unpushed work, no keeping the session. A zero root or id answers
// Unreadable without running niwa. An answer that says the session was removed
// counts also when the run was cut short (see ifWhole).
func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) Answer {
	if root.s == "" || id.s == "" {
		return Answer{Outcome: Unreadable}
	}
	res, err := r.run(ctx, invocation{
		args:    []string{subCleanup, flagJSON, endOfOptions, id.Arg()},
		dir:     root.Arg(),
		timeout: RemoveTimeout,
		max:     maxAnswer,

		keepCutShort: true,
	})
	if err != nil {
		return Answer{Outcome: Unreadable}
	}
	return res.ifWhole(readCleanup(res), Removed)
}

// readCleanup reads a cleanup run's output: a niwa.cleanup/v1 document on
// exit 0 is a removal, a niwa.refusal/v1 document with a reason word is a
// refusal, and anything else is unreadable. Only the schema of the removal
// document is read, not its per-record outcomes.
func readCleanup(res Result) Answer {
	var head struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(res.Stdout, &head); err != nil {
		return Answer{Outcome: Unreadable}
	}
	switch head.Schema {
	case cleanupSchema:
		if res.ExitCode != 0 {
			return Answer{Outcome: Unreadable}
		}
		return Answer{Outcome: Removed}
	case refusalSchema:
		return readRefusal(res.Stdout)
	default:
		return Answer{Outcome: Unreadable}
	}
}
