// Package wordcheck keeps the word "task" out of what bunki-core says.
//
// A person reads "session" everywhere on the page, and the page shows
// sentences bunki-core sends: refusal reasons, error bodies, the name rule.
// So no string literal of the core may hold "task", in any letter case,
// except inside a name on the wire, which nobody reads: an API path, a
// schema name, a field name, niwa's own command and tag names, an import
// path. WireNames is that list. Comments and identifiers aren't literals and
// aren't checked.
//
// The package has no command. Its test parses the core's packages and fails
// on a violation, and plants violations to show the check still catches
// them.
package wordcheck

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// Word is the word no sentence of the core may hold.
const Word = "task"

// Kind says where a wire name may appear.
type Kind int

const (
	// Anywhere names are excused wherever they appear in a string literal,
	// as long as no letter, digit, dot, hyphen or underscore comes right
	// before them and no letter, digit, hyphen or underscore right after.
	Anywhere Kind = iota
	// Field names are excused only as the JSON name of a struct tag.
	Field
	// Value names are excused only as a whole string literal, never inside
	// a longer one: a value another program writes on the wire.
	Value
)

// WireName is one name that keeps "task".
type WireName struct {
	Name string
	Kind Kind
}

// WireNames are the names that keep "task": none is a word a person reads.
// Each is needed by the source as it stands; the test fails when one can be
// removed without a violation appearing, so the list can't grow stale.
var WireNames = []WireName{
	// The routes: /api/tasks and everything under it.
	{"/api/tasks", Anywhere},
	// The session list's schema name.
	{"bunki.task-list/v1", Anywhere},
	// niwa's command, in its arguments and in sentences that name it.
	{"retask", Anywhere},
	// The schema name of that command's answer.
	{"niwa.retask/v1", Anywhere},
	// The harness's tag around a background run's notice in a transcript.
	{"<task-notification", Anywhere},
	// How the harness marks the line that holds it, and what it sets beside a
	// call it sent to the background.
	{"task-notification", Value},
	{"backgroundTaskId", Value},
	{"backgroundTaskId", Field},
	{"taskId", Value},
	{"taskId", Field},
	// The tag around the id of the run a notice is of.
	{"task-id", Value},
	// The import path of the package holding the session list's types.
	{"github.com/tsukumogami/bunki/core/internal/tasks", Anywhere},
	// The session list's field and the conversation's.
	{"tasks", Field},
	{"task", Field},
	// The steps and needs documents' field naming the session they were
	// read for, and a need raiser's field naming the listed session it is.
	{"task_id", Field},
	// koto's wait read: the reason a session waiting on a harness task is
	// armed, and the kind of an item that waits on one.
	{"task", Value},
	// The fixed words of the notices niwa puts ahead of a message it
	// delivers, which the transcript reader matches so as not to show them.
	{"This session was stopped and woken with a new task", Anywhere},
	{"The task follows", Anywhere},
	{"This is a notice from niwa, not a new task", Anywhere},
}

// Check parses each source and returns one line per string literal that
// holds Word outside the given wire names, sorted. A file that doesn't parse
// is a violation too, so a broken file can't pass by being skipped.
func Check(sources map[string][]byte, names []WireName) []string {
	var out []string
	fset := token.NewFileSet()
	for name, src := range sources {
		f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
		if err != nil {
			out = append(out, fmt.Sprintf("%s: doesn't parse: %v", name, err))
			continue
		}
		tags := map[*ast.BasicLit]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			if field, ok := n.(*ast.Field); ok && field.Tag != nil {
				tags[field.Tag] = true
			}
			return true
		})
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			value, err := strconv.Unquote(lit.Value)
			if err != nil {
				out = append(out, fmt.Sprintf("%s: a string literal can't be read: %v", fset.Position(lit.Pos()), err))
				return true
			}
			if !tags[lit] && wholeValue(value, names) {
				return true
			}
			rest := value
			if tags[lit] {
				rest = stripTag(rest, names)
			}
			rest = strip(rest, names)
			if strings.Contains(strings.ToLower(rest), Word) {
				out = append(out, fmt.Sprintf("%s: %q says %q; a person reads \"session\"", fset.Position(lit.Pos()), value, Word))
			}
			return true
		})
	}
	sort.Strings(out)
	return out
}

// wholeValue reports whether s is, as a whole, a Value wire name.
func wholeValue(s string, names []WireName) bool {
	for _, w := range names {
		if w.Kind == Value && w.Name == s {
			return true
		}
	}
	return false
}

// stripTag blanks a struct tag's JSON name when it is a Field wire name.
func stripTag(tag string, names []WireName) string {
	value, ok := reflect.StructTag(tag).Lookup("json")
	if !ok {
		return tag
	}
	name, _, _ := strings.Cut(value, ",")
	for _, w := range names {
		if w.Kind == Field && w.Name == name {
			return strings.Replace(tag, `json:"`+name, `json:"`, 1)
		}
	}
	return tag
}

// strip blanks every excused occurrence of an Anywhere wire name, longest
// name first so a name inside a longer one doesn't split it.
func strip(s string, names []WireName) string {
	var anywhere []string
	for _, w := range names {
		if w.Kind == Anywhere && w.Name != "" {
			anywhere = append(anywhere, w.Name)
		}
	}
	sort.Slice(anywhere, func(i, j int) bool { return len(anywhere[i]) > len(anywhere[j]) })
	for _, name := range anywhere {
		from := 0
		for {
			at := strings.Index(s[from:], name)
			if at < 0 {
				break
			}
			at += from
			end := at + len(name)
			if (at > 0 && joins(s[at-1], true)) || (end < len(s) && joins(s[end], false)) {
				from = at + 1
				continue
			}
			s = s[:at] + strings.Repeat(" ", len(name)) + s[end:]
			from = end
		}
	}
	return s
}

// joins says whether c, right before or right after a wire name, makes the
// name part of a longer word. A dot before does (the "retask" inside
// "niwa.retask/v1" is that longer name's, not its own); a dot or a slash
// after doesn't, so "/api/tasks/" and a sentence's full stop are fine.
func joins(c byte, before bool) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_':
		return true
	case c == '.':
		return before
	}
	return false
}
