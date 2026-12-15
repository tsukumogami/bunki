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
// plugins key whose array of basic or literal strings is on one line.
var (
	headerRe  = regexp.MustCompile(`^\[\s*([A-Za-z0-9_.\-" ]+?)\s*\]\s*(#.*)?$`)
	pluginsRe = regexp.MustCompile(`^plugins\s*=\s*\[(.*)\]\s*(#.*)?$`)
	entryRe   = regexp.MustCompile(`^\s*(?:"([^"\\]*)"|'([^']*)')\s*$`)
)

// configNames reports whether the config of the workspace at root names
// shirabe in its [claude] plugins, which niwa turns into enabledPlugins in
// every instance it makes there. niwa writes the root's own settings only
// when the workspace is made or applied, so a plugin bunki adds to the config
// of a workspace it just made shows here first.
//
// It reads a narrow subset: the plugins line must sit under a [claude]
// header, with its whole array on that line. Anything else, an array of
// several lines, an inline table, a dotted key, says nothing, as does a
// config that is missing, unreadable, a symlink or too large: the form then
// offers a plain request only, which the person can always run.
func configNames(root string) bool {
	data, err := fsread.ReadSmall(filepath.Join(root, ConfigFile), maxConfig)
	if err != nil {
		return false
	}
	table := ""
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if strings.HasPrefix(line, "[") {
			table = ""
			if m := headerRe.FindStringSubmatch(line); m != nil && !strings.HasPrefix(line, "[[") {
				table = strings.ReplaceAll(m[1], " ", "")
			}
			continue
		}
		if table != "claude" && table != `"claude"` {
			continue
		}
		m := pluginsRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		for _, item := range strings.Split(m[1], ",") {
			if strings.TrimSpace(item) == "" {
				continue
			}
			e := entryRe.FindStringSubmatch(item)
			if e == nil {
				// One entry it can't read leaves the line unread.
				break
			}
			key := e[1] + e[2]
			if plugin, market, ok := strings.Cut(key, "@"); ok && plugin == Plugin && market != "" {
				return true
			}
		}
	}
	return false
}
