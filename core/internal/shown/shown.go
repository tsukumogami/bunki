// Package shown turns text bunki didn't write into text a page can show:
// every character that would hide or reorder what's shown becomes a visible
// escape, and a long text is cut at MaxText characters, never inside an
// escape, with the whole escaped text kept beside it.
package shown

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxText is how many characters of a text the page shows; a longer text is
// cut there and marked shortened.
const MaxText = 2000

// Text is a text as the page gets it: escaped, cut at MaxText characters,
// and the whole escaped text when it was cut.
type Text struct {
	Text      string
	Shortened bool
	Full      string
}

// Show escapes s and cuts it at MaxText characters, never inside an escape.
func Show(s string) Text {
	var full strings.Builder
	cut, count := -1, 0
	for _, r := range s {
		piece := escapeRune(r)
		n := utf8.RuneCountInString(piece)
		if cut < 0 && count+n > MaxText {
			cut = full.Len()
		}
		count += n
		full.WriteString(piece)
	}
	if cut < 0 {
		return Text{Text: full.String()}
	}
	f := full.String()
	return Text{Text: f[:cut], Shortened: true, Full: f}
}

// MaxNotify is how many characters of a text a notification may carry.
const MaxNotify = 100

// Notify is s as a desktop notification may carry it, cut at MaxNotify
// characters. A notification draws no escape and lays out no lines, so a run
// of spaces (U+0020 or any other space separator, such as a no-break space),
// newlines and tabs between two words leaves one plain space, so the words
// don't run together, and none is left at either end; every other character
// Show would escape is removed.
func Notify(s string) string {
	var out strings.Builder
	count := 0
	space := false
	for _, r := range strings.TrimSpace(s) {
		if r == '\n' || r == '\t' || unicode.Is(unicode.Zs, r) {
			space = count > 0
			continue
		}
		if invisible(r) {
			continue
		}
		if space {
			if count+1 >= MaxNotify {
				break
			}
			out.WriteByte(' ')
			count++
			space = false
		}
		if count >= MaxNotify {
			break
		}
		out.WriteRune(r)
		count++
	}
	return out.String()
}

// Strip is s without the characters Show would escape, newlines kept. A tab and
// a space separator other than U+0020 become a plain space, so the words around
// them don't run together.
func Strip(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t' || unicode.Is(unicode.Zs, r):
			return ' '
		case invisible(r):
			return -1
		}
		return r
	}, s)
}

// Line is Strip on one line, cut to at most limit characters, the last of them
// an ellipsis when something was cut.
func Line(s string, limit int) string {
	line := strings.Join(strings.Fields(Strip(s)), " ")
	if utf8.RuneCountInString(line) <= limit {
		return line
	}
	return string([]rune(line)[:limit-1]) + "\u2026"
}

// Plain reports whether s shows as itself: no character in it is a control
// character, newlines and tabs included, or one Show would escape. A string
// that isn't UTF-8 isn't plain either, since its bad bytes read as U+FFFD.
// Names the page shows without escaping, such as a workflow state or a
// need's raiser, must be plain.
func Plain(s string) bool {
	return !strings.ContainsFunc(s, invisible)
}

// escapeRune is r as the page shows it: itself, or a visible escape for a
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
// separator, a space separator other than U+0020 (the no-break, en, em,
// thin, ideographic and other spaces, which look like a space but aren't
// one to a shell), a private-use character (which draws as whatever the
// font puts there, often nothing or a lookalike), the replacement for bytes
// that weren't UTF-8, one Unicode says to draw as nothing even where it has no
// character yet (the Hangul fillers and U+2065 among them), or one that draws
// as blank without being a space.
func invisible(r rune) bool {
	switch {
	case unicode.IsControl(r), unicode.Is(unicode.Cf, r), unicode.In(r, unicode.Zl, unicode.Zp):
		return true
	case r != ' ' && unicode.Is(unicode.Zs, r):
		return true
	case unicode.Is(unicode.Co, r):
		return true
	case r == utf8.RuneError:
		return true
	case unicode.Is(unicode.Variation_Selector, r):
		return true
	case unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r):
		return true
	}
	return r == 0x2800 || r == 0x1d159 // the braille blank and the musical null notehead
}
