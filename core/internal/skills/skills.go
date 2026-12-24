// Package skills lists the shirabe skills a new task can be run as, read
// from the harness's installed-plugins record without running any program.
// It's one seam: a shirabe command that lists skills would replace this
// package alone.
//
// The record is <harness home>/plugins/installed_plugins.json. Of its shirabe
// entries (keys "shirabe@<marketplace>"), the one with scope user is used
// when there is one, and otherwise the one with the highest version, which
// is the best stand-in for what a new niwa instance will load. Its skills are
// the skills/<name>/SKILL.md directories under the entry's install path.
// Anything that can't be read yields no skills, and the page offers only a
// plain request.
//
// Installed isn't enabled: niwa enables plugins per workspace, from the
// workspace config's [claude] plugins, and a workspace made from the page
// names none unless the make form asked bunki to add the one Key names (see
// core/internal/wstrust). Enabled says, for one workspace, whether a session
// started there loads shirabe at all.
package skills

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/tsukumogami/bunki/core/internal/fsread"
)

// Plugin is the plugin whose skills are listed.
const Plugin = "shirabe"

// Limits on what's read.
const (
	maxRecord = 4 << 20
	maxSkills = 256
)

// nameRe is the shape of a skill name bunki lists.
var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// pullRequestKinds are the shirabe skills that end by opening a pull request
// themselves, or through a skill they run, so a session run as one needs gh
// signed in. shirabe doesn't say which of its skills these are, so the list is
// bunki's own. CI checks each name against shirabe at the tag the core job in
// .github/workflows/ci.yml checks out: raise that tag and this list together,
// by hand, after reading what the skills at the new tag do.
var pullRequestKinds = []string{
	"brief",
	"coordinate",
	"deliver",
	"design",
	"execute",
	"roadmap",
	"scope",
	"strategy",
	"work-on",
}

// OpensPullRequest reports whether the shirabe skill called name, without the
// "shirabe:" prefix, ends by opening a pull request.
func OpensPullRequest(name string) bool {
	return slices.Contains(pullRequestKinds, name)
}

// RecordPath is where the harness keeps the installed-plugins record.
func RecordPath(home string) string {
	return filepath.Join(home, "plugins", "installed_plugins.json")
}

// entry is one install of a plugin in the record.
type entry struct {
	Scope       string `json:"scope"`
	Version     string `json:"version"`
	InstallPath string `json:"installPath"`
	// key is the record key the entry sits under, "shirabe@<marketplace>".
	key string
}

// List returns the names of shirabe's skills, alphabetically, each without
// the "shirabe:" prefix. home is the harness home; an empty home, like any
// failure to read, gives no skills.
func List(home string) []string {
	if home == "" {
		return []string{}
	}
	e, ok := pick(home)
	if !ok {
		return []string{}
	}
	dir := filepath.Join(e.InstallPath, "skills")
	names, err := fsread.Dirs(dir)
	if err != nil {
		return []string{}
	}
	found := []string{}
	for _, name := range names {
		if len(found) == maxSkills {
			break
		}
		if !nameRe.MatchString(name) {
			continue
		}
		info, err := fsread.Lstat(filepath.Join(dir, name, "SKILL.md"))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		found = append(found, name)
	}
	sort.Strings(found)
	return found
}

// Key returns the record key of the shirabe install List reads skills from,
// "shirabe@<marketplace>", the name a workspace config's [claude] plugins
// gives it. An empty home, or a record with no shirabe install, gives false.
func Key(home string) (string, bool) {
	if home == "" {
		return "", false
	}
	e, ok := pick(home)
	if !ok {
		return "", false
	}
	return e.key, true
}

// maxSettings is the most of one Claude settings file Enabled reads.
const maxSettings = 1 << 20

// SettingsPaths are the Claude settings files whose enabledPlugins decide
// whether a session started in the workspace at root loads a plugin, in
// Claude Code's order of precedence, lowest first: the harness's user
// settings, then the workspace root's project and local settings. niwa writes
// a workspace config's [claude] plugins into the root's project settings, and
// into each instance's the same way, so the root stands in for the instance a
// new session gets.
func SettingsPaths(home, root string) []string {
	return []string{
		filepath.Join(home, "settings.json"),
		filepath.Join(root, ".claude", "settings.json"),
		filepath.Join(root, ".claude", "settings.local.json"),
	}
}

// Enabled reports whether a session started in the workspace at root loads
// shirabe, so its skills can run there: some "shirabe@<marketplace>" key in
// enabledPlugins is true once the files SettingsPaths names are read in
// order, each later file overriding a key an earlier one set, or the
// workspace config's [claude] plugins names shirabe (see configNames). A
// file that is missing, unreadable, a symlink or not JSON says nothing. An
// empty home or
// root, or a root that isn't absolute, gives false.
func Enabled(home, root string) bool {
	if home == "" || !filepath.IsAbs(root) {
		return false
	}
	enabled := map[string]bool{}
	for _, path := range SettingsPaths(home, root) {
		data, err := fsread.ReadSmall(path, maxSettings)
		if err != nil {
			continue
		}
		var settings struct {
			EnabledPlugins map[string]json.RawMessage `json:"enabledPlugins"`
		}
		if err := json.Unmarshal(data, &settings); err != nil {
			continue
		}
		for key, raw := range settings.EnabledPlugins {
			var on bool
			if json.Unmarshal(raw, &on) == nil {
				enabled[key] = on
			}
		}
	}
	for key, on := range enabled {
		if plugin, _, ok := strings.Cut(key, "@"); ok && plugin == Plugin && on {
			return true
		}
	}
	// The config's [claude] plugins become each instance's project settings,
	// which a user-level false doesn't override.
	return configNames(root)
}

// pick reads the record and chooses the shirabe entry to list.
func pick(home string) (entry, bool) {
	data, err := fsread.ReadSmall(RecordPath(home), maxRecord)
	if err != nil {
		return entry{}, false
	}
	var record struct {
		Plugins map[string][]entry `json:"plugins"`
	}
	if err := json.Unmarshal(data, &record); err != nil {
		return entry{}, false
	}
	var candidates []entry
	for key, entries := range record.Plugins {
		plugin, _, ok := strings.Cut(key, "@")
		if !ok || plugin != Plugin {
			continue
		}
		for _, e := range entries {
			if filepath.IsAbs(e.InstallPath) {
				e.key = key
				candidates = append(candidates, e)
			}
		}
	}
	return choose(candidates)
}

// choose takes the entry with scope user, or else the one with the highest
// version. Two user entries, or a tie on version, go to the higher version
// and then the install path sorted first, so the choice never depends on the
// record's map order.
func choose(candidates []entry) (entry, bool) {
	if len(candidates) == 0 {
		return entry{}, false
	}
	var users []entry
	for _, e := range candidates {
		if e.Scope == "user" {
			users = append(users, e)
		}
	}
	if len(users) > 0 {
		candidates = users
	}
	best := candidates[0]
	for _, e := range candidates[1:] {
		c := compareVersions(e.Version, best.Version)
		if c > 0 || (c == 0 && e.InstallPath < best.InstallPath) {
			best = e
		}
	}
	return best, true
}

// compareVersions compares two "major.minor.patch" versions numerically,
// ignoring a leading "v" and anything from the first "-" or "+". A version
// that doesn't parse sorts below every one that does.
func compareVersions(a, b string) int {
	pa, oka := parseVersion(a)
	pb, okb := parseVersion(b)
	switch {
	case !oka && !okb:
		return 0
	case !oka:
		return -1
	case !okb:
		return 1
	}
	for i := range pa {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
