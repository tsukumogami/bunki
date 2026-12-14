package permreq

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxCardText is how many characters of a card's text the card shows; a
// longer text is cut there and the card marked shortened.
const MaxCardText = 2000

// OutsideSandbox is the line a Bash card's text starts with when the call
// asks to run outside the sandbox.
const OutsideSandbox = "Runs outside the sandbox."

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

// shown is a card's text as the page gets it: escaped, cut at MaxCardText
// characters, and the whole escaped text when it was cut.
type shown struct {
	text      string
	shortened bool
	full      string
}

// showText escapes s and cuts it at MaxCardText characters, never inside an
// escape.
func showText(s string) shown {
	var full strings.Builder
	cut, count := -1, 0
	for _, r := range s {
		piece := escapeRune(r)
		n := utf8.RuneCountInString(piece)
		if cut < 0 && count+n > MaxCardText {
			cut = full.Len()
		}
		count += n
		full.WriteString(piece)
	}
	if cut < 0 {
		return shown{text: full.String()}
	}
	f := full.String()
	return shown{text: f[:cut], shortened: true, full: f}
}

// escapeRune is r as the card shows it: itself, or a visible escape for a
// character that would hide or reorder what's shown. Newlines and tabs stay,
// since commands and file contents are laid out with them.
func escapeRune(r rune) string {
	if r == '\n' || r == '\t' {
		return string(r)
	}
	if invisible(r) {
		if r > 0xffff {
			return fmt.Sprintf(`\U%08x`, r)
		}
		return fmt.Sprintf(`\u%04x`, r)
	}
	return string(r)
}

// invisible reports whether r is a control character, a format character
// (bidirectional overrides and isolates, zero-width spaces and joiners, the
// byte-order mark, tag characters and the like), a line or paragraph
// separator, the replacement for bytes that weren't UTF-8, or one of the
// characters that draw as blank without being spaces.
func invisible(r rune) bool {
	switch {
	case unicode.IsControl(r), unicode.Is(unicode.Cf, r), unicode.In(r, unicode.Zl, unicode.Zp):
		return true
	case r == utf8.RuneError:
		return true
	case unicode.Is(unicode.Variation_Selector, r):
		return true
	}
	switch r {
	case 0x034f, // combining grapheme joiner
		0x115f, 0x1160, 0x3164, 0xffa0, // Hangul fillers
		0x180e, // Mongolian vowel separator
		0x2800: // braille blank
		return true
	}
	return false
}

// touchesBunki reports whether s names one of dirs, bunki's data directory
// in each spelling it might be written in.
func touchesBunki(s string, dirs []string) bool {
	for _, d := range dirs {
		if d != "" && strings.Contains(s, d) {
			return true
		}
	}
	return false
}
