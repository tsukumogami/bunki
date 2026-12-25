package permreq

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/shown"
)

// OutsideSandbox is the line before a Bash card's command when the call asks
// to run outside the sandbox.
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
// escaping: a Bash call's command and what else it asks for (bashText); a
// Write call's file path and content (writeText); an Edit or NotebookEdit
// call's parts under bunki's own labels (editText, notebookText); and any
// other call's input as indented JSON. A call whose input lacks the fields its
// tool's text needs shows as indented JSON too.
func cardText(tool string, input json.RawMessage) string {
	read := map[string]func(json.RawMessage) (string, bool){
		"Bash":         bashText,
		"Write":        writeText,
		"Edit":         editText,
		"NotebookEdit": notebookText,
	}[tool]
	if read != nil {
		if text, ok := read(input); ok {
			return text
		}
	}
	var out bytes.Buffer
	if err := json.Indent(&out, input, "", "  "); err != nil {
		return string(input)
	}
	return out.String()
}

// The markers a line of the call's own text starts with on a card with labels
// of bunki's: command for a command's, removed for text that goes, added for
// text that comes, and unknown for a field bunki has no label for. A value on
// a label's own line keeps to that line (oneLine), so no line of the call's
// starts as one of bunki's labels does. The piece of a long line that wraps
// has no marker; the page sets it in from where the labels stand. A Bash or
// Write card with nothing to label shows the call's lines as they are, unless
// one of them reads as a line of bunki's (imitates).
const (
	command = "$ "
	removed = "- "
	added   = "+ "
	unknown = "* "
)

// bashText is a Bash call's card text: the command, after a line saying so
// when it asks to run outside the sandbox. When the call says more, the
// command stands under a label, with whether it runs in the background before
// it, where a long command can't put that past the cut, and its time limit and
// what the agent says it's for after it, then any field bunki doesn't know
// (withUnknown). A field but the command holding another type than its own
// counts as one of those, so that it can't cost the card its first lines. ok is
// false for an input whose command it can't read.
func bashText(input json.RawMessage) (text string, ok bool) {
	in := readFields(input)
	run := in.text("command")
	if in.bad || run == nil || *run == "" {
		return "", false
	}
	outside, background := in.flag("dangerouslyDisableSandbox"), in.flag("run_in_background")
	timeout, about := in.number("timeout"), in.text("description")
	in.leaveBad()
	var first, last []string
	if outside {
		first = append(first, OutsideSandbox)
	}
	labelled := len(in.unknown()) > 0 || imitates(*run)
	// One of another type isn't known any more (leaveBad): it shows below.
	if in.known["run_in_background"] && in.has("run_in_background") {
		labelled = true
		said := "no"
		if background {
			said = "yes"
		}
		first = append(first, backgroundLabel+" "+said)
	}
	if timeout != "" {
		labelled = true
		last = append(last, timeoutLabel+" "+timeout+" ms")
	}
	if about != nil {
		labelled = true
		said := "none"
		if *about != "" {
			said = oneLine(*about)
		}
		last = append(last, aboutLabel+" "+said)
	}
	if !labelled {
		return strings.Join(append(first, *run), "\n"), true
	}
	text = strings.TrimPrefix(strings.Join(first, "\n")+part(commandLabel, command, *run), "\n\n")
	if len(last) > 0 {
		text += "\n\n" + strings.Join(last, "\n")
	}
	return in.withUnknown(text), true
}

// writeText is a Write call's card text: the file's path, then its content.
// Both stand under labels when the call holds a field bunki doesn't know
// (withUnknown), or when a line of theirs reads as one of bunki's. ok is false
// for an input it can't read in full.
func writeText(input json.RawMessage) (text string, ok bool) {
	in := readFields(input)
	path, content := in.text("file_path"), in.text("content")
	if in.bad || path == nil || *path == "" || content == nil {
		return "", false
	}
	file := oneLine(*path)
	if len(in.unknown()) == 0 && !imitates(file) && !imitates(*content) {
		return file + "\n\n" + *content, true
	}
	return in.withUnknown(fileLabel + " " + file + part(contentLabel, added, *content)), true
}

// The labels of a Bash or Write card, and saysUnknown, what each of
// withUnknown's own lines says somewhere.
const (
	backgroundLabel = "Runs in the background:"
	commandLabel    = "Command:"
	timeoutLabel    = "Timeout:"
	aboutLabel      = "Description:"
	fileLabel       = "File:"
	contentLabel    = "Content:"
	saysUnknown     = "bunki doesn't know"
)

// ownLines is how bunki's lines on a Bash or Write card start. A new one goes
// here too, or a command could imitate it.
var ownLines = []string{
	OutsideSandbox, backgroundLabel, commandLabel, timeoutLabel, aboutLabel, fileLabel, contentLabel,
}

// imitates reports whether a line of text would read as one of bunki's own, so
// that the text can't go on a card without its markers. It compares what is
// left once spaces and what a reader could miss are gone (plain), and a
// character outside ASCII can stand for one it may be drawn like (standsFor).
// What draws as nothing needs no care here: shown.Show makes it visible.
// It takes many lines that are only close: an ordinary "timeout: 5", a row of
// symbols, or a short word in another script before a colon. That puts the text
// behind its markers and does nothing else.
func imitates(text string) bool {
	says := plain(saysUnknown)
	var owns [][]rune
	for _, own := range ownLines {
		owns = append(owns, plain(own))
	}
	for line := range strings.Lines(text) {
		start := plain(line)
		for _, own := range owns {
			if reads(start, own, false) {
				return true
			}
		}
		if reads(start, says, true) {
			return true
		}
	}
	return false
}

// drawnAlike is letters that read as one.
var drawnAlike = strings.NewReplacer("rn", "m", "vv", "w")

// plain is s without spaces, combining marks and capitals, and without the
// differences a reader could miss: between i, l, 1 and |, between o and 0, and
// those of drawnAlike.
func plain(s string) []rune {
	var out strings.Builder
	for _, r := range s {
		switch r = unicode.ToLower(r); {
		case unicode.IsSpace(r), unicode.In(r, unicode.Mn, unicode.Me):
			continue
		case r == 'i', r == '1', r == '|':
			r = 'l'
		case r == '0':
			r = 'o'
		case r == '\ufb01', r == '\ufb02':
			// The ligatures of fi and fl, one character drawn as two. An i
			// reads as an l here.
			out.WriteRune('f')
			r = 'l'
		}
		out.WriteRune(r)
	}
	return []rune(drawnAlike.Replace(out.String()))
}

// reads reports whether line starts with own, or holds it anywhere, in
// characters that are own's or can stand for them. A mark that takes room of
// its own may be drawn as one of own's characters, as U+0903 is as a colon, or
// be an extra mark beside one, so both are tried. at[i] says that own's first i
// characters have been read: one pass over the line, however many such marks
// it holds.
func reads(line, own []rune, anywhere bool) bool {
	at := make([]bool, len(own)+1)
	at[0] = true
	for _, r := range line {
		extra := unicode.Is(unicode.Mc, r)
		some := false
		// From the end, so that at[i-1] still says what was read before r.
		for i := len(own); i > 0; i-- {
			at[i] = at[i] && extra || at[i-1] && (r == own[i-1] || standsFor(r, own[i-1]))
			some = some || at[i]
		}
		if at[len(own)] {
			return true
		}
		at[0] = anywhere || at[0] && extra
		if !some && !at[0] {
			return false
		}
	}
	return false
}

// standsFor reports whether r, from outside ASCII, may be drawn like want. Any
// may for a letter: symbols and numbers have such shapes too. For a colon, a
// stop or an apostrophe, a letter of another script people write in doesn't
// count, nor does the long vowel mark of Japanese, or most lines in Russian or
// Japanese would read as a label. The letters drawn as those marks, such as
// U+02D0 and U+A78C, are of no such script.
func standsFor(r, want rune) bool {
	if r < utf8.RuneSelf {
		return false
	}
	return unicode.IsLetter(want) || r != '\u30fc' && r != '\uff70' && (!unicode.IsLetter(r) ||
		!unicode.In(r, unicode.Greek, unicode.Cyrillic, unicode.Hebrew, unicode.Arabic,
			unicode.Devanagari, unicode.Thai, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul))
}

// editText is an Edit call's card text: the file, a line saying so when the
// edit replaces every match, then the replaced text and the new text, or the
// deleted text alone when nothing takes its place, and any field bunki
// doesn't know (withUnknown). ok is false for an input it can't read in full.
func editText(input json.RawMessage) (text string, ok bool) {
	in := readFields(input)
	path, before, after := in.text("file_path"), in.text("old_string"), in.text("new_string")
	every := in.flag("replace_all")
	if in.bad || path == nil || *path == "" || before == nil || after == nil {
		return "", false
	}
	text = "File: " + oneLine(*path)
	if every {
		text += "\nApplies to every match in the file."
	}
	switch {
	case *before == "":
		text += "\nReplaces no text." + part("New text:", added, *after)
	case *after == "":
		text += part("Deleted text:", removed, *before)
	default:
		text += part("Replaced text:", removed, *before) + part("New text:", added, *after)
	}
	return in.withUnknown(text), true
}

// notebookText is a NotebookEdit call's card text: the notebook, what
// happens to which cell, then the new source, and any field bunki doesn't
// know (withUnknown). The call doesn't carry the source a cell holds now, so
// the card can't show it. ok is false for an input it can't read in full, an
// edit_mode it doesn't know included.
func notebookText(input json.RawMessage) (text string, ok bool) {
	in := readFields(input)
	path, source := in.text("notebook_path"), in.text("new_source")
	cell, kind, mode := in.text("cell_id"), in.text("cell_type"), in.text("edit_mode")
	if in.bad || path == nil || *path == "" || source == nil {
		return "", false
	}
	named := cell != nil && *cell != ""
	act, unnamed := "Replaces the cell: ", "Replaces a cell the call doesn't name."
	deletes := false
	if mode != nil {
		switch *mode {
		case "replace":
		case "insert":
			act, unnamed = "Inserts a new cell after the cell: ", "Inserts a new cell at the start of the notebook."
		case "delete":
			act, unnamed = "Deletes the cell: ", "Deletes a cell the call doesn't name."
			deletes = true
		default:
			return "", false
		}
	}
	text = "Notebook: " + oneLine(*path) + "\n"
	if named {
		text += act + oneLine(*cell)
	} else {
		text += unnamed
	}
	if kind != nil && *kind != "" {
		// A replaced cell can change type too, and a code cell runs where a
		// markdown one doesn't, so the type is part of what is allowed.
		text += "\nCell type: " + oneLine(*kind)
	}
	if !deletes {
		text += part("New source:", added, *source)
	} else if *source != "" {
		// A deletion has no use for it, but the call holds it.
		text += part("Source sent with the call:", added, *source)
	}
	return in.withUnknown(text), true
}

// part is one labelled text of a call, each of its lines after mark. A last
// newline shows as a line with the mark alone, so two texts that differ only
// there read differently.
func part(label, mark, text string) string {
	if text == "" {
		return "\n\n" + label + " none"
	}
	return "\n\n" + label + "\n" + mark + strings.ReplaceAll(text, "\n", "\n"+mark)
}

// oneLine is a value that stands on a label's own line, a path, a description
// or a cell's id or type, with its newlines as escapes so that it can't start a line. One
// that holds a backslash and an n reads the same as one with a newline.
func oneLine(s string) string {
	return strings.ReplaceAll(s, "\n", `\n`)
}

// fields is a call's input, read by exact key: encoding/json fills a struct
// from a key in any case, which would let `OLD_STRING` stand in for the
// `old_string` the harness acts on. bad is set once a field that was read
// held a value of another type, and wrong names each such field. known is the
// keys text, flag and number were asked for, there or not, less those leaveBad
// takes out for holding another type; the rest are fields bunki has no label
// for.
type fields struct {
	values map[string]json.RawMessage
	known  map[string]bool
	wrong  []string
	bad    bool
}

func readFields(input json.RawMessage) *fields {
	in := &fields{known: map[string]bool{}}
	in.bad = json.Unmarshal(input, &in.values) != nil
	return in
}

// text is the string key holds, nil when it's missing or null.
func (in *fields) text(key string) *string {
	in.known[key] = true
	var s *string
	if v, there := in.values[key]; there && json.Unmarshal(v, &s) != nil {
		in.bad, in.wrong = true, append(in.wrong, key)
		return nil
	}
	return s
}

// flag is the boolean key holds, false when it's missing or null.
func (in *fields) flag(key string) bool {
	in.known[key] = true
	var b bool
	if v, there := in.values[key]; there && json.Unmarshal(v, &b) != nil {
		in.bad, in.wrong = true, append(in.wrong, key)
	}
	return b
}

// has reports whether the call holds key, with a value other than null.
func (in *fields) has(key string) bool {
	v, there := in.values[key]
	return there && string(v) != "null"
}

// number is the number key holds, digit for digit, "" when it's missing or
// null. A json.Number would take a quoted one too, which is another type.
func (in *fields) number(key string) string {
	in.known[key] = true
	if !in.has(key) {
		return ""
	}
	v := in.values[key]
	var n json.Number
	if v[0] == '"' || json.Unmarshal(v, &n) != nil {
		in.bad, in.wrong = true, append(in.wrong, key)
		return ""
	}
	return n.String()
}

// leaveBad takes the known fields that hold another type than the one they were
// read as for fields bunki doesn't know.
func (in *fields) leaveBad() {
	for _, key := range in.wrong {
		delete(in.known, key)
	}
}

// unknown is the names of the call's fields that no label was read for, in
// order. Call it once every known field was read.
func (in *fields) unknown() []string {
	var names []string
	for _, name := range slices.Sorted(maps.Keys(in.values)) {
		if !in.known[name] {
			names = append(names, name)
		}
	}
	return names
}

// withUnknown is text, a labelled card's text, with the call's fields that no
// label was read for: a last part holding each one's name and value on a line
// of its own, by name, and a first line saying they're there. That line comes
// before anything of the call's, so a card cut short still says so, however
// long the path or the texts are. Call it once every known field was read.
func (in *fields) withUnknown(text string) string {
	var lines []string
	for _, name := range in.unknown() {
		lines = append(lines, unknown+oneLineJSON(name)+": "+oneLineJSON(in.values[name]))
	}
	if len(lines) == 0 {
		return text
	}
	said := "The call has a field " + saysUnknown + ". It's shown last."
	if len(lines) > 1 {
		said = fmt.Sprintf("The call has %d fields %s. They're shown last.", len(lines), saysUnknown)
	}
	return said + "\n" + text + "\n\nFields " + saysUnknown + ":\n" + strings.Join(lines, "\n")
}

// oneLineJSON is v, a string or a field's raw value, as JSON on one line: a
// line break in a string is `\n`, and a string reads apart from a number, a
// boolean or null. A raw value is decoded first, so that a path spelled with
// escapes it doesn't need (`\u002f`) shows as the path, with its numbers kept
// digit for digit. The call's own JSON has been read by then, so neither
// fallback is expected to run; both still show the value.
func oneLineJSON(v any) string {
	if raw, ok := v.(json.RawMessage); ok {
		in := json.NewDecoder(bytes.NewReader(raw))
		in.UseNumber()
		if in.Decode(&v) != nil {
			return oneLine(string(raw))
		}
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return oneLine(fmt.Sprint(v))
	}
	return strings.TrimSuffix(out.String(), "\n")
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

// jsonUnescape decodes the JSON escapes in s that can spell a path, `\/`,
// `\\`, `\"` and `\uXXXX`, or end one, `\n`, `\r` and `\t`: an unknown
// field's value is shown as JSON, so a glob before a line break is followed by
// those two characters, which would otherwise read as part of its name. Any
// other backslash is kept as it is.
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
		case 'n', 'r', 't':
			out.WriteByte(map[byte]byte{'n': '\n', 'r': '\r', 't': '\t'}[c])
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
