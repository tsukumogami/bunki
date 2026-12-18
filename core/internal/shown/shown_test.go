package shown

import (
	"strings"
	"testing"
)

// Control, bidirectional and invisible format characters show as escapes;
// newlines and tabs stay.
func TestTextEscapes(t *testing.T) {
	cases := []struct{ in, want string }{
		{"rm -rf /\u202e/gnp.txt", `rm -rf /\u202e/gnp.txt`},
		{"ls\u200bx", `ls\u200bx`},
		{"a\u2066b\u2069c", `a\u2066b\u2069c`},
		{"x\x1b[2Jy", `x\u001b[2Jy`},
		{"cr\rhidden", `cr\u000dhidden`},
		{"bom\ufeff", `bom\ufeff`},
		{"tag\U000e0041", `tag\U000e0041`},
		{"line\u2028sep", `line\u2028sep`},
		{"keep\n\tlayout", "keep\n\tlayout"},
		{"plain é ü 日本", "plain é ü 日本"},
	}
	for _, c := range cases {
		got := Show(c.in)
		if got.Text != c.want || got.Shortened {
			t.Errorf("%q shown as %+v, want %q", c.in, got, c.want)
		} else {
			t.Logf("%q shown as %q", c.in, got.Text)
		}
	}
}

// A text past MaxText characters is cut there and marked shortened,
// with the whole escaped text kept; a cut never splits an escape.
func TestTextCut(t *testing.T) {
	long := "echo " + strings.Repeat("x", 2995)
	got := Show(long)
	if !got.Shortened || len([]rune(got.Text)) != MaxText || got.Full != long || !strings.HasPrefix(long, got.Text) {
		t.Fatalf("a 3,000-character text: shortened %v, %d characters shown, full kept %v", got.Shortened, len([]rune(got.Text)), got.Full == long)
	}
	t.Logf("a 3,000-character text was cut at %d characters and marked shortened", len([]rune(got.Text)))
	if s := Show(strings.Repeat("y", MaxText)); s.Shortened || s.Full != "" {
		t.Fatalf("a text of exactly %d characters was shortened", MaxText)
	}
	edge := strings.Repeat("y", MaxText-3) + "\u202e" + "tail"
	s := Show(edge)
	if !s.Shortened || strings.Contains(s.Text, `\u`) || len([]rune(s.Text)) != MaxText-3 {
		t.Fatalf("an escape across the cut: %q (%d characters)", s.Text[len(s.Text)-10:], len([]rune(s.Text)))
	}
	if !strings.HasSuffix(s.Full, `\u202etail`) {
		t.Fatalf("the full text lost the escape: %q", s.Full[len(s.Full)-12:])
	}
}

// A plain string holds no character Show would escape and no newline or
// tab; one planted character of each class makes it not plain.
func TestPlain(t *testing.T) {
	for _, s := range []string{"", "plan", "review_done", "anchor-s1-s2", "plain é ü 日本", "a b.c:d/e"} {
		if !Plain(s) {
			t.Errorf("%q isn't plain", s)
		}
	}
	plants := []struct{ class, s string }{
		{"a C0 control", "a\x1bb"},
		{"a newline", "a\nb"},
		{"a tab", "a\tb"},
		{"a C1 control", "a\u0085b"},
		{"a bidirectional override", "a\u202eb"},
		{"a bidirectional isolate", "a\u2066b"},
		{"a zero-width space", "a\u200bb"},
		{"a zero-width joiner", "a\u200db"},
		{"a byte-order mark", "a\ufeffb"},
		{"a tag character", "a\U000e0041b"},
		{"a line separator", "a\u2028b"},
		{"a paragraph separator", "a\u2029b"},
		{"the replacement character", "a\ufffdb"},
		{"a byte that isn't UTF-8", "a\xffb"},
		{"a variation selector", "a\ufe0fb"},
		{"a supplementary variation selector", "a\U000e0100b"},
		{"the Hangul choseong filler", "a\u115fb"},
		{"the Hangul jungseong filler", "a\u1160b"},
		{"the Hangul filler", "a\u3164b"},
		{"the halfwidth Hangul filler", "a\uffa0b"},
		{"the combining grapheme joiner", "a\u034fb"},
		{"the Mongolian vowel separator", "a\u180eb"},
		{"the braille blank", "a\u2800b"},
	}
	for _, p := range plants {
		if Plain(p.s) {
			t.Errorf("%s (%q) reads as plain", p.class, p.s)
		}
		if p.s != "a\nb" && p.s != "a\tb" && Show(p.s).Text == p.s {
			t.Errorf("%s (%q) isn't escaped by Show, so Plain and Show disagree", p.class, p.s)
		}
	}
	t.Logf("%d planted characters, one per class, each made a string not plain", len(plants))
}

// Notify removes what Show would escape, rather than escaping it, folds a
// run of spaces, newlines and tabs into one space and cuts at MaxNotify
// characters.
func TestNotify(t *testing.T) {
	cases := []struct{ in, want string }{
		{"rm -rf /\u202e/gnp.txt", "rm -rf //gnp.txt"},
		{"ls\u200bx", "lsx"},
		{"a\u2066b\u2069c", "abc"},
		{"x\x1b[2Jy", "x[2Jy"},
		{"bom\ufeff tag\U000e0041", "bom tag"},
		{"Ship\nit?\t\tNow", "Ship it? Now"},
		{"  \n padded \t ", "padded"},
		{"plain é ü 日本", "plain é ü 日本"},
	}
	for _, c := range cases {
		if got := Notify(c.in); got != c.want {
			t.Errorf("Notify(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	long := strings.Repeat("日", 150)
	if got := Notify(long); len([]rune(got)) != MaxNotify || got != strings.Repeat("日", MaxNotify) {
		t.Errorf("a 150-character text gave %d characters, want the first %d", len([]rune(got)), MaxNotify)
	}
	spaced := strings.Repeat("x", MaxNotify-1) + " y"
	if got := Notify(spaced); got != strings.Repeat("x", MaxNotify-1) {
		t.Errorf("a cut at a space gave %q, want no space at its end", got)
	}
}
