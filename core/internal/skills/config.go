package skills

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/tsukumogami/bunki/core/internal/fsread"
)

// ConfigFile is a niwa workspace's config, under the workspace root.
const ConfigFile = ".niwa/workspace.toml"

// maxConfig is the most of a workspace config configNames reads.
const maxConfig = 1 << 20

// The narrow subset of TOML configNames reads: a table header line, and a
// plugins key whose value is an array of one-line basic or literal strings.
// Between the array's parts arrayRe takes what TOML does: spaces, line ends
// and comments, and one comma after the last string.
const (
	blankPart  = `(?:[ \t]|\r?\n|#[^\n]*\n)*`
	stringPart = `(?:"[^"\\\n]*"|'[^'\n]*')`
)

var (
	headerRe  = regexp.MustCompile(`^\[\s*([A-Za-z0-9_.\-" ]+?)\s*\]\s*(#.*)?$`)
	pluginsRe = regexp.MustCompile(`^plugins\s*=`)
	arrayRe   = regexp.MustCompile(`^\s*plugins[ \t]*=[ \t]*\[(` + blankPart +
		`(?:` + stringPart + blankPart + `(?:,` + blankPart + stringPart + blankPart + `)*(?:,` + blankPart + `)?)?` +
		`)\][ \t]*(?:#[^\n]*|\r)?(?:\n|$)`)
	// partRe finds the comments and strings of an array arrayRe matched. A
	// comment is found whole, so nothing in one is taken for a string.
	partRe = regexp.MustCompile(`#[^\n]*|"([^"\n]*)"|'([^'\n]*)'`)
)

// configNames reports whether the config of the workspace at root names
// shirabe in its [claude] plugins, which niwa turns into enabledPlugins in
// every instance it makes there. niwa writes the root's own settings only
// when the workspace is made or applied, so a plugin bunki adds to the config
// of a workspace it just made shows here first.
//
// It reads a narrow subset: the plugins key must sit under a [claude] header
// and hold an array of strings, on one line or several. An array it can't
// follow to its end says nothing, whatever it read on the way. Nor does
// anything else, an inline table, a dotted key, or a config that is missing,
// unreadable, a symlink or too large: the form then offers a plain request
// only, which the person can always run.
func configNames(root string) bool {
	data, err := fsread.ReadSmall(filepath.Join(root, ConfigFile), maxConfig)
	if err != nil {
		return false
	}
	table := ""
	for rest := string(data); rest != ""; {
		line, after := configLine(rest)
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "["):
			table = ""
			if m := headerRe.FindStringSubmatch(line); m != nil && !strings.HasPrefix(line, "[[") {
				table = strings.ReplaceAll(m[1], " ", "")
			}
		case (table == "claude" || table == `"claude"`) && pluginsRe.MatchString(line):
			// TOML allows the key once, so its first value is the answer.
			return arrayNames(rest)
		}
		rest = after
	}
	return false
}

// configLine splits at the first line end outside a string. A table or key
// in a quoted example belongs to that string, even at the start of a line.
func configLine(text string) (string, string) {
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\n':
			return text[:i], text[i+1:]
		case '#':
			_, after, _ := strings.Cut(text[i:], "\n")
			return text[:i], after
		case '"', '\'':
			n := quotedLength(text[i:])
			if n == 0 {
				return "", "" // No reliable start for the next line.
			}
			i += n - 1
		}
	}
	return text, ""
}

// quotedLength counts a TOML string including its quotes, or returns zero
// if it can't find the end. Only double-quoted strings use backslash escapes.
func quotedLength(text string) int {
	quotes := text[:1]
	if strings.HasPrefix(text, "\"\"\"") || strings.HasPrefix(text, "'''") {
		quotes = text[:3]
	}
	for i := len(quotes); i < len(text); i++ {
		switch {
		case text[i] == '\\' && text[0] == '"' && i+1 < len(text) && text[i+1] != '\n':
			i++
		case text[i] == '\n' && len(quotes) == 1:
			return 0
		case strings.HasPrefix(text[i:], quotes):
			end := i + len(quotes)
			// One or two quotes may sit just before the closing triple.
			if len(quotes) == 3 {
				for end < len(text) && end < i+5 && text[end] == text[0] {
					end++
				}
			}
			return end
		}
	}
	return 0
}

// arrayNames reports whether the plugins array text starts with names
// shirabe. An array it can't read whole names nothing.
func arrayNames(text string) bool {
	m := arrayRe.FindStringSubmatch(text)
	if m == nil {
		return false
	}
	for _, part := range partRe.FindAllStringSubmatch(m[1], -1) {
		if plugin, market, ok := strings.Cut(part[1]+part[2], "@"); ok && plugin == Plugin && market != "" {
			return true
		}
	}
	return false
}
