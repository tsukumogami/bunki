package kotorun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/kotostore"
)

// AnswerTimeout is the longest an answer may take. koto checks where the asking
// session's record is kept and writes there before it says that the answer is
// recorded. An answer stopped at this limit may have been recorded or not.
const AnswerTimeout = 45 * time.Second

// HistoryTimeout is the longest a read of what stands on a question may take.
// One runs before an answer and one after an unclear end, so a press takes the
// answer's limit and twice this at most, which the page waits for.
const HistoryTimeout = 20 * time.Second

// HistoryMaxAnswer is the most standard output the core keeps from a read of a
// question's history.
const HistoryMaxAnswer = 4 << 20

// AnswerMaxAnswer is the most standard output the core keeps from an answer.
// koto prints the decision it wrote, whose texts it bounds at 16 KiB each.
const AnswerMaxAnswer = 256 << 10

// answerErrors is the most of an answer's standard error that's looked through.
const answerErrors = 64 << 10

// maxOption is the longest option koto takes, in bytes.
const maxOption = 4 << 10

// ErrNotStarted is returned when koto was found and couldn't be started, so it
// did nothing.
var ErrNotStarted = errors.New("koto couldn't be started")

// ErrNoAnswer is returned by AnswerNeed when a value is empty or the settings
// weren't read, without running koto.
var ErrNoAnswer = errors.New("no question, option or settings to answer with")

// Option is one of a question's own options, by the label koto keeps for it,
// passed as --option=<label> in one argument, so a label that starts with '-'
// can't read as a flag. NewOption is the only way to make one that isn't empty
// (core/tools/readonlycheck refuses an Option literal with a value anywhere
// else, and a call of NewOption outside core/internal/needs, so the only
// options koto is given are ones it listed for that question).
type Option struct{ label string }

// NewOption is label as an Option, or an error when koto couldn't have kept it
// or a process couldn't be given it.
func NewOption(label string) (Option, error) {
	if strings.TrimSpace(label) == "" {
		return Option{}, errors.New("the option's label is blank")
	}
	if len(label) > maxOption {
		return Option{}, fmt.Errorf("the option's label is over %d bytes", maxOption)
	}
	if !utf8.ValidString(label) || strings.ContainsRune(label, 0) {
		return Option{}, errors.New("the option's label can't be an argument")
	}
	return Option{label}, nil
}

// Arg is the option as koto gets it, or empty for the zero Option.
func (o Option) Arg() string {
	if o.label == "" {
		return ""
	}
	return "--option=" + o.label
}

// Decision is the id of a question inside the session that raised it, the
// twelve digits that end its identity. DecisionOf is the only way to make one
// that isn't empty.
type Decision struct{ s string }

// DecisionOf is the id in a question's identity.
func DecisionOf(id NeedID) Decision {
	_, digits, _ := strings.Cut(id.Arg(), "/")
	return Decision{digits}
}

// Arg is the id as koto gets it.
func (d Decision) Arg() string { return d.s }

// AnswerNeed runs `koto decisions answer --program bunki --by person:owner
// --option=<label> -- <session> <id>` from dir, the asking session's instance
// folder, with that session's store settings s: it records the person's answer.
// A press on the page is the one thing that may call it (readonlycheck, rule
// perm-answer). It returns what List does. An error matching ErrNotFound,
// ErrNotStarted or ErrNoAnswer means koto did nothing; after any other, koto may
// have recorded the answer, so the caller reads what stands.
func (r Runner) AnswerNeed(ctx context.Context, s kotostore.Settings, dir Dir, o Option, n SessionName, d Decision) (Result, error) {
	if !s.Known() || dir.Arg() == "" || o.Arg() == "" || n.Arg() == "" || d.Arg() == "" {
		return Result{}, ErrNoAnswer
	}
	return r.run(ctx, invocation{args: []string{subDecisions, subAnswer, flagProgram, programBunki, flagBy, personHandle, o.Arg(), endOfFlags, n.Arg(), d.Arg()}, dir: dir.Arg(), max: AnswerMaxAnswer, cut: AnswerTimeout, store: s.StoreEnv()})
}

// History runs `koto decisions history -- <id>` from RootDir on the local store:
// whether the question is open and what stands on it. It writes nothing. It
// returns what List does, the same way.
func (r Runner) History(ctx context.Context, id NeedID) (Result, error) {
	if id.Arg() == "" {
		return Result{}, ErrNoNeedID
	}
	return r.run(ctx, invocation{args: []string{subDecisions, subHistory, endOfFlags, id.Arg()}, dir: RootDir, max: HistoryMaxAnswer, cut: HistoryTimeout})
}

// saysUnwritten reports whether koto's output says that it wrote nothing.
func saysUnwritten(out []byte) bool {
	low := bytes.ToLower(out)
	return bytes.Contains(low, []byte("nothing was written")) || bytes.Contains(low, []byte("nothing was recorded"))
}
