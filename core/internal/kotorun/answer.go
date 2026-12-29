package kotorun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/kotostore"
)

// AnswerTimeout is the longest an answer may take. koto checks where the asking
// session's record is kept and writes there before it says that the answer is
// recorded. An answer stopped at this limit may have been recorded or not.
const AnswerTimeout = 45 * time.Second

// HistoryTimeout is the longest a read of what stands on a question may take.
// One runs when a question's card first appears, one before an answer and one
// after an unclear end. With the listing that finds a workflow's instance
// (Timeout), koto has 88 seconds at most for a press. The listing of sessions a
// press looks the question up in can take 10 more.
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

// Program is the name an answer from the page is recorded under, and Person the
// one it's recorded for, as koto writes both back.
const (
	Program = programBunki
	Person  = personHandle
)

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
	return r.run(ctx, invocation{args: []string{subDecisions, subAnswer, flagProgram, programBunki, flagBy, personHandle, o.Arg(), endOfFlags, n.Arg(), d.Arg()}, dir: dir.Arg(), max: AnswerMaxAnswer, cut: AnswerTimeout, store: s.StoreEnv})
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

// minPart is the length from which a setting is looked for inside a longer word.
// A shorter one, such as a region or the backend's own name, counts only as a
// word of its own, since it can be part of any machine's or session's name.
const minPart = 8

// holdsAny reports, for a text, whether it holds the value of one of env's
// NAME=value entries, or, of an address, what follows its scheme, its host, the
// name and password in it, or any other part of it of minPart characters or more: a
// label of its host, a folder of its path or a value of its query, since each can
// name an account, as it stands there and with its %-escapes undone. The endpoint and
// any value with a colon are read as addresses, with a scheme or without.
func holdsAny(env []string) func(string) bool {
	return func(text string) bool {
		text = strings.ToLower(text)
		for _, kv := range env {
			name, value, _ := strings.Cut(strings.ToLower(kv), "=")
			value = strings.TrimSpace(value)
			_, address, _ := strings.Cut(value, "://")
			looked := []string{value, strings.Trim(address, "/")}
			if address == "" {
				address = strings.TrimLeft(value, "/")
			}
			if strings.HasSuffix(name, "_endpoint") || strings.Contains(value, ":") {
				looked = append(looked, whereAndWho(address)...)
				looked = append(looked, longParts(address)...)
				if u, err := url.Parse("//" + address); err == nil {
					password, _ := u.User.Password()
					looked = append(looked, u.Host, u.Hostname(), u.User.Username(), password)
					looked = append(looked, longParts(u.Path)...)
				}
			}
			for _, v := range looked {
				// An escape can stand for a capital, so each is lowered once undone.
				plain, err := url.PathUnescape(v)
				if holdsWord(text, strings.ToLower(v)) || err == nil && holdsWord(text, strings.ToLower(plain)) {
					return true
				}
			}
		}
		return false
	}
}

// whereAndWho are the host of an address, with its port and without, and the name
// and password before it, as they stand in it: one url.Parse refuses has them too.
func whereAndWho(address string) []string {
	if end := strings.IndexAny(address, "/?#"); end >= 0 {
		address = address[:end]
	}
	who, host := "", address
	if at := strings.LastIndex(address, "@"); at >= 0 {
		who, host = address[:at], address[at+1:]
	}
	name, password, _ := strings.Cut(who, ":")
	bare := host
	if colon := strings.LastIndex(host, ":"); colon >= 0 {
		bare = host[:colon]
	}
	return []string{host, strings.Trim(bare, "[]"), name, password}
}

// longParts are the parts of an address of minPart characters or more, as they
// stand in it.
func longParts(address string) []string {
	parts := strings.FieldsFunc(address, func(r rune) bool { return strings.ContainsRune("/.:@?&=#", r) })
	return slices.DeleteFunc(parts, func(p string) bool { return len(p) < minPart })
}

// holdsWord reports whether text holds v, as a word of its own when v is short.
func holdsWord(text, v string) bool {
	if v == "" {
		return false
	}
	if len(v) >= minPart {
		return strings.Contains(text, v)
	}
	inWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	for from := 0; ; {
		i := strings.Index(text[from:], v)
		if i < 0 {
			return false
		}
		at := from + i
		before, _ := utf8.DecodeLastRuneInString(text[:at])
		after, _ := utf8.DecodeRuneInString(text[at+len(v):])
		if (at == 0 || !inWord(before)) && (at+len(v) == len(text) || !inWord(after)) {
			return true
		}
		_, size := utf8.DecodeRuneInString(text[at:])
		from = at + size
	}
}

// saysUnwritten reports whether koto's output says that it wrote nothing.
func saysUnwritten(out []byte) bool {
	low := bytes.ToLower(out)
	return bytes.Contains(low, []byte("nothing was written")) || bytes.Contains(low, []byte("nothing was recorded"))
}
