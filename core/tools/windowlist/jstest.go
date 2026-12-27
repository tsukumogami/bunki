package main

import (
	"errors"
	"regexp"
	"strings"
)

// The page's tests (TypeScript) and the app's (JavaScript) are read by line:
// a test is a line that, after its indentation, starts test( and a string,
// and it ends at the line that closes the call at the same indentation. That
// rests on how the repository formats its tests, so whatever doesn't fit is
// an error, never a guess.

var (
	declForm = regexp.MustCompile("^(\\s*)(test|describe)(\\.skip|\\.todo)?\\((\"(?:[^\"\\\\]|\\\\.)*\"|`(?:[^`\\\\]|\\\\.)*`)(.*)$")
	// envSkip is the one skip option allowed: the variable isn't set.
	envSkip = regexp.MustCompile(`^process\.env(?:\["(\w+)"\]|\.(\w+)) === undefined$`)
	// optionKey finds a skip or todo key, or a spread that could hold one.
	optionKey = regexp.MustCompile(`(?:^|[{,\s"'])(skip|todo)\b["']?\s*(:?)|\.\.\.`)
	callback  = regexp.MustCompile(`^(?:async\b\s*)?(?:function\b\s*\w*\s*)?(?:\(\s*)?(\{|\w*)`)
	loopLine  = regexp.MustCompile(`^for (await )?\(`)
)

// decl is a test( or describe( line taken apart.
type decl struct {
	line   int // 0-based
	indent int
	word   string
	never  bool // .skip or .todo
	name   string
	rest   string // what follows the name on its line
}

func parseDecl(lines []string, i int) (decl, bool) {
	m := declForm.FindStringSubmatch(lines[i])
	if m == nil {
		return decl{}, false
	}
	return decl{i, len(m[1]), m[2], m[3] != "", m[4][1 : len(m[4])-1], m[5]}, true
}

// findJSTest finds the one test whose name is written name in its source.
func findJSTest(src, name string) (test, error) {
	lines := strings.Split(src, "\n")
	var found []decl
	comment := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "/*") {
			comment = true
		}
		if comment {
			comment = !strings.Contains(trimmed, "*/")
			continue
		}
		if d, ok := parseDecl(lines, i); ok && d.word == "test" && d.name == name {
			found = append(found, d)
		}
	}
	switch len(found) {
	case 0:
		return test{}, errors.New("the test can't be found: its file has no test( line with that name" + ifRenamed("name"))
	case 1:
	default:
		return test{}, errors.New("the name matches more than one test in its file")
	}
	d := found[0]
	end, ok := endOfTest(lines, d)
	if !ok {
		return test{}, errors.New("the test's end can't be found: it ends on its own line, or at the first later line of the same indentation, which starts with } and ends with );")
	}
	t := test{source: strings.Join(lines[d.line:end+1], "\n")}
	t.refused, t.needs = jsSkips(lines, d, end)
	return t, nil
}

func indentOf(line string) int { return len(line) - len(strings.TrimLeft(line, " \t")) }

// endOfTest is the line a test ends on. A line at the test's indentation or
// less that isn't its end means the end was missed. A template string that
// runs over several lines, a script a test writes, is stepped over: its lines
// have an indentation of their own.
func endOfTest(lines []string, d decl) (int, bool) {
	if call := "(" + d.rest; strings.TrimSpace(call[matching(call, 0)+1:]) == ";" {
		return d.line, true
	}
	template := inTemplate(d.rest, false)
	for i := d.line + 1; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], " \t\r")
		within := template || strings.HasPrefix(strings.TrimSpace(line), "`")
		template = inTemplate(line, template)
		if within || line == "" || indentOf(line) > d.indent {
			continue
		}
		return i, indentOf(line) == d.indent && line[d.indent] == '}' && strings.HasSuffix(line, ");")
	}
	return 0, false
}

// inTemplate reports whether a template string is open at the line's end,
// given whether one was at its start. A backtick in a quoted string or after
// // opens none.
func inTemplate(line string, open bool) bool {
	quote := byte(0)
	if open {
		quote = '`'
	}
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case c == '\\':
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'' || c == '`':
			quote = c
		case strings.HasPrefix(line[i:], "//"):
			return false
		}
	}
	return quote == '`'
}

// matching is the index of the bracket that closes the one at s[open], with
// strings stepped over, and -1 when there's none.
func matching(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch c := s[i]; c {
		case '"', '\'', '`':
			for i++; i < len(s) && s[i] != c; i++ {
				if s[i] == '\\' {
					i++
				}
			}
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

const (
	alwaysSkipped = "the test is always skipped"
	unknownSkip   = "the test may be skipped: only the option { skip: process.env[\"X\"] === undefined } is allowed"
)

// jsSkips reads whether a test is skipped: by its own declaration, by its
// body, or by what it stands in.
func jsSkips(lines []string, d decl, end int) (refused string, needs []string) {
	refused, needs, fn := declSkips(lines, d, end)
	if refused != "" {
		return refused, nil
	}
	if fn == "" || fn[0] == ')' {
		return "the test has no body, so it proves nothing", nil
	}
	if refused := bodySkips(lines, d, end, callback.FindStringSubmatch(fn)[1]); refused != "" {
		return refused, nil
	}

	// What it stands in: a describe, which may be skipped as a whole, or a
	// loop. A test inside anything else may never be declared.
	indent := d.indent
	for i := d.line - 1; i >= 0 && indent > 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" || indentOf(lines[i]) >= indent {
			continue
		}
		indent = indentOf(lines[i])
		if outer, ok := parseDecl(lines, i); ok && outer.word == "describe" {
			refused, more, _ := declSkips(lines, outer, d.line)
			if refused != "" {
				return "the describe around it: " + refused, nil
			}
			needs = append(needs, more...)
			continue
		}
		switch {
		case loopLine.MatchString(line):
		case line[0] == ']' || line[0] == ')':
			// The last line of a loop's list: its first is further up, at the
			// same indentation.
			indent++
		default:
			return "the test stands inside something that may leave it out: only a describe or a for loop is allowed around it", nil
		}
	}
	return "", needs
}

// declSkips reads a declaration's own skip: its .skip or .todo, or its
// options. fn is what follows them, the callback.
func declSkips(lines []string, d decl, end int) (refused string, needs []string, fn string) {
	if d.never {
		return alwaysSkipped, nil, ""
	}
	rest := strings.TrimSpace(strings.Join(append([]string{d.rest}, lines[d.line+1:end+1]...), "\n"))
	rest = strings.TrimSpace(strings.TrimPrefix(rest, ","))
	if !strings.HasPrefix(rest, "{") {
		// A name here could be options held elsewhere.
		if !strings.HasPrefix(rest, "(") && !strings.HasPrefix(rest, ")") && !strings.HasPrefix(rest, "async") && !strings.HasPrefix(rest, "function") {
			return unknownSkip, nil, ""
		}
		return "", nil, rest
	}
	stop := matching(rest, 0)
	if stop < 0 {
		return unknownSkip, nil, ""
	}
	options := rest[1:stop]
	fn = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest[stop+1:]), ","))
	keys := optionKey.FindAllStringSubmatchIndex(options, -1)
	if len(keys) == 0 {
		return "", nil, fn
	}
	if k := keys[0]; len(keys) == 1 && k[2] >= 0 && k[4] < k[5] {
		value := options[k[5]:]
		if comma := strings.IndexByte(value, ','); comma >= 0 {
			value = value[:comma]
		}
		value = strings.TrimSpace(value)
		word := options[k[2]:k[3]]
		if m := envSkip.FindStringSubmatch(value); m != nil && word == "skip" {
			return "", []string{m[1] + m[2]}, fn
		}
		if word == "todo" || value == "true" || strings.ContainsAny(value[:min(1, len(value))], "\"'`") {
			return alwaysSkipped, nil, ""
		}
	}
	return unknownSkip, nil, ""
}

// bodySkips looks for ctx.skip( and ctx.todo( in a test's body, ctx being
// the name the callback gives its test context. One at the body's own
// indentation always applies; any other is refused too, a subtest's of the
// same name included, since the reader can't tell when it applies.
func bodySkips(lines []string, d decl, end int, ctx string) string {
	switch ctx {
	case "":
		return ""
	case "{":
		return "the test takes its context apart, so a skip in it can't be seen: give the context a name"
	}
	skip := regexp.MustCompile(`\b` + ctx + `\.(skip|todo)\(`)
	if d.line == end {
		if skip.MatchString(d.rest) {
			return alwaysSkipped
		}
		return ""
	}
	body := -1
	for _, line := range lines[d.line+1 : end] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") {
			continue
		}
		if body < 0 {
			body = indentOf(line)
		}
		if at := skip.FindStringIndex(trimmed); at != nil {
			if at[0] == 0 && indentOf(line) == body {
				return alwaysSkipped
			}
			return unknownSkip
		}
	}
	return ""
}
