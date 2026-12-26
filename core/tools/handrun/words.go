package main

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// What niwa itself says is printed for two commands, the stop and the cleanup,
// and only when niwa doesn't carry one out: a person then has to finish the
// removal, and may need to know what niwa ran into. It can name folders and
// sessions of this machine, and a program that is in the way together with its
// first argument, so it's for this command's output alone and never goes into
// the record.

// How much of it is kept while niwa runs, and how much of that is shown. The
// end is what's kept, since niwa says last why it gave up.
const (
	keptBytes  = 64 << 10
	shownRunes = 4000
	shownLines = 40
)

// tail keeps the end of what is written to it.
type tail struct{ kept []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.kept = append(t.kept, p...)
	if over := len(t.kept) - keptBytes; over > 0 {
		t.kept = slices.Delete(t.kept, 0, over)
	}
	return len(p), nil
}

// note is one entry of the lists a refusal can hold: a record cleanup went
// through, something in the way, a check that failed, or work that would be
// lost. Each kind fills only some of these.
type note struct {
	Name     string `json:"name"`
	Outcome  string `json:"outcome"`
	Check    string `json:"check"`
	Kind     string `json:"kind"`
	Reason   string `json:"reason"`
	Detail   string `json:"detail"`
	Evidence string `json:"evidence"`
}

// detailsIn are the words of a refusal beyond its reason that say what failed,
// one line each. The programs a blocker lists are left out here: programs names
// them without their arguments. Nothing looks for programs in niwa's error text,
// so that can still name one with its first argument.
func detailsIn(out []byte) []string {
	var doc struct {
		Detail   string `json:"detail"`
		Records  []note `json:"records"`
		Blockers []note `json:"blockers"`
		Checks   []note `json:"checks"`
		Losses   []note `json:"losses"`
	}
	// A field of another form costs that field and no other.
	_ = json.Unmarshal(out, &doc)
	lines := []string{doc.Detail}
	for _, n := range slices.Concat(doc.Records, doc.Blockers, doc.Checks, doc.Losses) {
		why := slices.DeleteFunc([]string{n.Reason, n.Detail, n.Evidence}, func(word string) bool { return word == "" })
		// A record with no reason went as it should, or wasn't come to. The
		// answer's own detail mostly repeats the entry that ended the command.
		if len(why) == 0 || strings.Contains(doc.Detail, why[len(why)-1]) {
			continue
		}
		what := slices.DeleteFunc([]string{n.Name, n.Outcome, n.Check, n.Kind}, func(word string) bool { return word == "" })
		lines = append(lines, strings.Join(append(what, why...), ": "))
	}
	return slices.DeleteFunc(lines, func(line string) bool { return line == "" })
}

// shown is niwa's text as this command prints it: its last lines, with the
// caller's key taken out and every character that isn't plain text, an escape
// sequence's first among them, turned into a question mark. The key goes
// first, while it's still whole.
func shown(text, key string) []string {
	if key != "" {
		text = strings.ReplaceAll(text, key, "<the caller's key, not printed>")
	}
	text = strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case r == utf8.RuneError || !unicode.IsPrint(r):
			return '?'
		}
		return r
	}, strings.ReplaceAll(text, "\r\n", "\n"))
	cut := false
	if runes := []rune(text); len(runes) > shownRunes {
		text, cut = string(runes[len(runes)-shownRunes:]), true
	}
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) > shownLines {
		lines, cut = lines[len(lines)-shownLines:], true
	}
	if cut {
		lines = append([]string{"(what came before this is left out)"}, lines...)
	}
	return lines
}

// quote prints what niwa said of a stop or a cleanup it didn't carry out: the
// words of its answer, then its error text. A cleanup that is tried again
// mostly fails in the same words, which are printed once.
func (h *hand) quote(verb string, details []string, errorText []byte) {
	text := string(errorText)
	details = slices.DeleteFunc(slices.Clone(details), func(line string) bool { return strings.Contains(text, line) })
	lines := shown(strings.Join(append(details, text), "\n"), h.niwa.key)
	if len(lines) == 0 || slices.Equal(lines, h.quoted) {
		return
	}
	h.quoted = lines
	for _, line := range lines {
		h.say("niwa %s said: %s", verb, line)
	}
}
