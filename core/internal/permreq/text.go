package permreq

import (
	"bytes"
	"encoding/json"
	"path"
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
// run outside the sandbox; an Edit, Write or NotebookEdit call's file path,
// then its new content; and any other call's input as indented JSON. A call
// whose input lacks the fields its tool's text needs shows as indented JSON
// too.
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
	case "Edit", "Write", "NotebookEdit":
		var edit struct {
			FilePath     string  `json:"file_path"`
			NotebookPath string  `json:"notebook_path"`
			NewString    *string `json:"new_string"`
			Content      *string `json:"content"`
			NewSource    *string `json:"new_source"`
		}
		if err := json.Unmarshal(input, &edit); err == nil {
			path, content := edit.FilePath, edit.NewString
			switch tool {
			case "Write":
				content = edit.Content
			case "NotebookEdit":
				path, content = edit.NotebookPath, edit.NewSource
			}
			if path != "" && content != nil {
				return path + "\n\n" + *content
			}
		}
	}
	var out bytes.Buffer
	if err := json.Indent(&out, input, "", "  "); err != nil {
		return string(input)
	}
	return out.String()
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
