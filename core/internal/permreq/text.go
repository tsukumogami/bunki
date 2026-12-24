package permreq

import (
	"bytes"
	"encoding/json"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/shown"
)

// OutsideSandbox is the line a Bash card's text starts with when the call
// asks to run outside the sandbox.
const OutsideSandbox = "Runs outside the sandbox."

// cardFor is the text a card shows for a call of tool with input, and whether
// it names one of dirs. Both holders use it, so the same call reads the same
// in either.
func cardFor(tool string, input json.RawMessage, dirs []string) (text shown.Text, touches bool) {
	raw := cardText(tool, input)
	return shown.Show(raw), touchesBunki(raw, dirs)
}

// card is a held request as the page shows it.
func card(id, tool string, text shown.Text, touches bool, raised time.Time) *pagedata.Card {
	return &pagedata.Card{
		ID:           id,
		Tool:         tool,
		Text:         text.Text,
		Shortened:    text.Shortened,
		FullText:     text.Full,
		TouchesBunki: touches,
		RaisedAt:     raised.UTC().Format(time.RFC3339),
	}
}

// spelled is the spellings of bunki's data directory that aren't empty.
func spelled(spellings []string) []string {
	var dirs []string
	for _, d := range spellings {
		if d != "" {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// cardText is what the card shows for a call of tool with input, before
// escaping: a Bash call's command, after a line saying so when it asks to
// run outside the sandbox; a Write call's file path, then its content; an
// Edit or NotebookEdit call's parts under bunki's own labels (editText,
// notebookText); and any other call's input as indented JSON. A call whose
// input lacks the fields its tool's text needs shows as indented JSON too.
// Bash and Write calls are read into structs, which take a key in any case;
// only the edits' parts are read by exact key (fields).
func cardText(tool string, input json.RawMessage) string {
	switch tool {
	case "Bash":
		var bash struct {
			Command                   string `json:"command"`
			DangerouslyDisableSandbox bool   `json:"dangerouslyDisableSandbox"`
		}
		if err := json.Unmarshal(input, &bash); err == nil && bash.Command != "" {
			if bash.DangerouslyDisableSandbox {
				return OutsideSandbox + "\n" + bash.Command
			}
			return bash.Command
		}
	case "Write":
		var write struct {
			FilePath string  `json:"file_path"`
			Content  *string `json:"content"`
		}
		if err := json.Unmarshal(input, &write); err == nil && write.FilePath != "" && write.Content != nil {
			return write.FilePath + "\n\n" + *write.Content
		}
	case "Edit":
		if text, ok := editText(input); ok {
			return text
		}
	case "NotebookEdit":
		if text, ok := notebookText(input); ok {
			return text
		}
	}
	var out bytes.Buffer
	if err := json.Indent(&out, input, "", "  "); err != nil {
		return string(input)
	}
	if tool == "Edit" || tool == "NotebookEdit" {
		// The input has no labels, so nothing in it may show their sign. In
		// JSON the escape means the sign itself.
		return strings.ReplaceAll(out.String(), sign, signEscape)
	}
	return out.String()
}

// The markers a line of an edit's text starts with on its card: removed for
// text that goes, added for text that comes. They say which text a line
// belongs to, but don't set bunki's own labels apart alone: the page wraps a
// long line, so a piece of one can be drawn at the card's edge with no marker
// before it. Each label therefore starts with sign, which text from the call
// never shows: it has signEscape there (unsigned).
const (
	removed    = "- "
	added      = "+ "
	sign       = "¶"
	signEscape = `\u00b6`
)

// editText is an Edit call's card text: the file, a line saying so when the
// edit replaces every match, then the replaced text and the new text, or the
// deleted text alone when nothing takes its place. ok is false for an input
// it can't read in full.
func editText(input json.RawMessage) (text string, ok bool) {
	in := readFields(input)
	path, before, after := in.text("file_path"), in.text("old_string"), in.text("new_string")
	every := in.flag("replace_all")
	if in.bad || path == nil || *path == "" || before == nil || after == nil {
		return "", false
	}
	text = sign + " File: " + oneLine(*path)
	if every {
		text += "\n" + sign + " Applies to every match in the file."
	}
	switch {
	case *before == "":
		return text + "\n" + sign + " Replaces no text." + part(sign+" New text:", added, *after), true
	case *after == "":
		return text + part(sign+" Deleted text:", removed, *before), true
	}
	return text + part(sign+" Replaced text:", removed, *before) + part(sign+" New text:", added, *after), true
}

// notebookText is a NotebookEdit call's card text: the notebook, what
// happens to which cell, then the new source. The call doesn't carry the
// source a cell holds now, so the card can't show it. ok is false for an
// input it can't read in full, an edit_mode it doesn't know included.
func notebookText(input json.RawMessage) (text string, ok bool) {
	in := readFields(input)
	path, source := in.text("notebook_path"), in.text("new_source")
	cell, kind, mode := in.text("cell_id"), in.text("cell_type"), in.text("edit_mode")
	if in.bad || path == nil || *path == "" || source == nil {
		return "", false
	}
	named := cell != nil && *cell != ""
	act, unnamed := sign+" Replaces the cell: ", sign+" Replaces a cell the call doesn't name."
	deletes := false
	if mode != nil {
		switch *mode {
		case "replace":
		case "insert":
			act, unnamed = sign+" Inserts a new cell after the cell: ", sign+" Inserts a new cell at the start of the notebook."
		case "delete":
			act, unnamed = sign+" Deletes the cell: ", sign+" Deletes a cell the call doesn't name."
			deletes = true
		default:
			return "", false
		}
	}
	text = sign + " Notebook: " + oneLine(*path) + "\n"
	if named {
		text += act + oneLine(*cell)
	} else {
		text += unnamed
	}
	if kind != nil && *kind != "" {
		// A replaced cell can change type too, and a code cell runs where a
		// markdown one doesn't, so the type is part of what is allowed.
		text += "\n" + sign + " Cell type: " + oneLine(*kind)
	}
	if !deletes {
		return text + part(sign+" New source:", added, *source), true
	}
	if *source != "" {
		// A deletion has no use for it, but the call holds it.
		text += part(sign+" Source sent with the call:", added, *source)
	}
	return text, true
}

// part is one labelled text of an edit, each of its lines after mark. A last
// newline shows as a line with the mark alone, so two texts that differ only
// there read differently.
func part(label, mark, text string) string {
	if text == "" {
		return "\n\n" + label + " none"
	}
	return "\n\n" + label + "\n" + mark + strings.ReplaceAll(unsigned(text), "\n", "\n"+mark)
}

// oneLine is a value that stands on a label's own line, a path or a cell's
// id, with its newlines as escapes so that it can't start a line. One that
// holds a backslash and an n reads the same as one with a newline: a card
// shows a single path, so there are no two to tell apart.
func oneLine(s string) string {
	return strings.ReplaceAll(unsigned(s), "\n", `\n`)
}

// unsigned is text from the call with the sign of bunki's labels as an
// escape, as shown.Show writes the characters it escapes. Backslashes right
// before the sign, or before the escape's own letters, are doubled, so no two
// texts show the same and an edit that swaps one for the other can be seen.
func unsigned(s string) string {
	return strings.ReplaceAll(beforeSign.ReplaceAllString(s, "$1$1$2"), sign, signEscape)
}

var beforeSign = regexp.MustCompile(`(\\+)(` + sign + `|` + strings.TrimPrefix(signEscape, `\`) + `)`)

// fields is a call's input, read by exact key: encoding/json fills a struct
// from a key in any case, which would let `OLD_STRING` stand in for the
// `old_string` the harness acts on. bad is set once a field that was read
// held a value of another type.
type fields struct {
	values map[string]json.RawMessage
	bad    bool
}

func readFields(input json.RawMessage) *fields {
	in := &fields{}
	in.bad = json.Unmarshal(input, &in.values) != nil
	return in
}

// text is the string key holds, nil when it's missing or null.
func (in *fields) text(key string) *string {
	var s *string
	if v, there := in.values[key]; there && json.Unmarshal(v, &s) != nil {
		in.bad = true
	}
	return s
}

// flag is the boolean key holds, false when it's missing or null.
func (in *fields) flag(key string) bool {
	var b bool
	if v, there := in.values[key]; there && json.Unmarshal(v, &b) != nil {
		in.bad = true
	}
	return b
}

// touchesBunki reports whether s names one of dirs, bunki's data directory
// in each spelling it might be written in. It matches the text as it is and
// as a shell or a JSON reader would read it: JSON escapes decoded (`\/`,
// `\u002f`), quotes and backslash escapes removed, so
// `"/home/me/.config/"bunki` and `Application\ Support` count, `${HOME}`
// read as `$HOME`, doubled slashes collapsed and `.` and `..` segments
// resolved. A glob segment counts when it matches the directory's segment
// (`~/.config/bun*`). It's a hint, not a guarantee: a path relative to a
// directory under the data directory, another variable or a command
// substitution that builds the path isn't followed, and the person still
// reads the whole text before allowing it.
func touchesBunki(s string, dirs []string) bool {
	var clean []string
	for _, d := range dirs {
		if d != "" {
			clean = append(clean, cleanPath(d))
		}
	}
	if len(clean) == 0 {
		return false
	}
	// A request's text is a shell command, a JSON document, or a command
	// inside a JSON string (an MCP tool's input, say), so the path is
	// looked for as written, as a shell reads it, as a JSON reader reads
	// it, and as a shell reads what the JSON reader gave. Each form is
	// cleaned only after it's unquoted, since quotes and escapes can hide
	// a slash, a dot or a `..` until they're read.
	unescaped := jsonUnescape(s)
	for _, form := range []string{s, shellUnquote(s), unescaped, shellUnquote(unescaped)} {
		form = cleanPath(form)
		for _, d := range clean {
			if names(form, d) {
				return true
			}
		}
	}
	return false
}

// names reports whether text names dir, or a path under it, spelled as it
// is or with glob segments that match its segments.
func names(text, dir string) bool {
	if strings.Contains(text, dir) {
		return true
	}
	if !strings.ContainsAny(text, "*?[") {
		return false
	}
	root, rest := dirRoot(dir)
	segs := strings.Split(rest, "/")
	for i := 0; i < len(text); {
		k := strings.Index(text[i:], root)
		if k < 0 {
			return false
		}
		at := i + k + len(root)
		if matchSegments(text[at:], segs) {
			return true
		}
		i += k + 1
	}
	return false
}

// dirRoot splits a cleaned directory into the root its spelling starts
// with ("/", "~/" or "$HOME/") and the segments after it.
func dirRoot(dir string) (root, rest string) {
	for _, r := range []string{"~/", "$HOME/", "/"} {
		if strings.HasPrefix(dir, r) {
			return r, dir[len(r):]
		}
	}
	return "", dir
}

// matchSegments reports whether text starts with segs, each written as
// itself or as a glob that matches it.
func matchSegments(text string, segs []string) bool {
	for i, seg := range segs {
		last := i == len(segs)-1
		if strings.HasPrefix(text, seg) && (last || strings.HasPrefix(text[len(seg):], "/")) {
			text = text[len(seg):]
		} else {
			end := strings.IndexFunc(text, func(r rune) bool { return r == '/' || wordEnd(r) })
			if end < 0 {
				end = len(text)
			}
			pattern := text[:end]
			if !strings.ContainsAny(pattern, "*?[") {
				return false
			}
			if ok, err := path.Match(pattern, seg); err != nil || !ok {
				return false
			}
			text = text[end:]
		}
		if !last {
			if !strings.HasPrefix(text, "/") {
				return false
			}
			text = text[1:]
		}
	}
	return true
}

// wordEnd reports whether r ends a word of a command: whitespace, or a
// character a shell or JSON puts between a path and what's around it.
func wordEnd(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune(";|&<>()=,:'\"`{}", r)
}

// jsonUnescape decodes the JSON escapes in s that can spell a path: `\/`,
// `\\`, `\"` and `\uXXXX`. Any other backslash is kept as it is.
func jsonUnescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			out.WriteByte(s[i])
			continue
		}
		switch c := s[i+1]; c {
		case '/', '\\', '"':
			out.WriteByte(c)
			i++
		case 'u':
			if i+6 <= len(s) {
				if n, err := strconv.ParseUint(s[i+2:i+6], 16, 32); err == nil {
					out.WriteRune(rune(n))
					i += 5
					continue
				}
			}
			out.WriteByte(s[i])
		default:
			out.WriteByte(s[i])
		}
	}
	return out.String()
}

// shellUnquote removes the quoting a shell would: single and double quotes
// go, and a backslash leaves the character after it.
func shellUnquote(s string) string {
	if !strings.ContainsAny(s, `'"\`) {
		return s
	}
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'', '"':
		case '\\':
			if i+1 < len(s) {
				i++
				out.WriteByte(s[i])
			}
		default:
			out.WriteByte(s[i])
		}
	}
	return out.String()
}

// cleanPath reads `${HOME}` as `$HOME`, collapses runs of slashes, drops
// `.` segments and resolves `..` against the segment before it, throughout
// s. A `..` right after a root (a leading slash, or a slash that starts a
// word) stays at the root, as it does in a path.
func cleanPath(s string) string {
	s = strings.ReplaceAll(s, "${HOME}", "$HOME")
	if !strings.Contains(s, "/") {
		return s
	}
	parts := strings.Split(s, "/")
	out := make([]string, 0, len(parts))
	for i, p := range parts {
		if i == 0 {
			out = append(out, p)
			continue
		}
		switch p {
		case "", ".":
			continue
		case "..":
			top := out[len(out)-1]
			last, _ := utf8.DecodeLastRuneInString(top)
			if top == "" || wordEnd(last) {
				// A root: `/..` is `/`.
				continue
			}
			// The first segment is whatever stands before the
			// path's first slash, a command and its arguments
			// included, so it's never popped whole; neither is `~`
			// or `$HOME`, since `~/..` names the folder above the
			// home folder, which the text can't resolve, and a
			// pop would make `~/../x` read as `x`. wordEnd marks
			// where a shell word ends, so only the last word of a
			// segment is taken as the path's.
			if top != "." && top != ".." && top != "~" && top != "$HOME" {
				if cut := strings.LastIndexFunc(top, wordEnd); cut >= 0 {
					out[len(out)-1] = top[:cut+1]
					continue
				}
				if len(out) > 1 {
					out = out[:len(out)-1]
					continue
				}
			}
		}
		out = append(out, p)
	}
	return strings.Join(out, "/")
}
