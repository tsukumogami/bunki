// Package wstrust writes the claude settings the make form asks for into a
// workspace bunki made. It's the one place bunki-core writes outside its
// data directory, and it writes one file: the workspace's own
// .niwa/workspace.toml, which `niwa workspace make` has just written. It
// appends one [claude] block, with a comment saying why, holding what the
// person asked for:
//
//	[claude]
//	trust_instances = true
//	plugins = ["shirabe@shirabe"]
//
// and only when the file has no claude table or key already, so a setting
// the person or niwa wrote is never overridden.
//
// With trust_instances on, niwa marks each instance it makes for this
// workspace, a task's included, as trusted in Claude Code's user config,
// and takes the mark back when it removes the instance. Without it Claude
// Code refuses to start a task in the fresh instance ("Workspace not
// trusted").
//
// With plugins naming shirabe, niwa enables the plugin in each instance it
// makes and installs it there from the marketplace Claude Code already has
// registered, so a task started as a shirabe skill can run it. The key is
// the installed one, from the harness's installed-plugins record, and no
// marketplaces line is written: niwa would then register the marketplace
// itself and track its latest release, a source and version the person
// didn't choose. Without the plugin a task started as a skill stops at
// "Unknown command".
package wstrust

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

// Outcome is what Add did.
type Outcome string

const (
	// Added is a config that now holds every setting asked for.
	Added Outcome = "added"
	// Present is a config that already names a claude table or key; bunki
	// left it as it was.
	Present Outcome = "present"
	// Failed is a config bunki couldn't read or write; nothing was changed,
	// or, for a write cut short, the write is reported failed.
	Failed Outcome = "failed"
)

// ConfigFile is the workspace config's path under the workspace's folder.
const ConfigFile = ".niwa/workspace.toml"

// The block's parts. block joins them, and nothing else reaches the file.
const (
	header = "\n" +
		"# Added by bunki when this workspace was made, because the make form asked it to.\n"
	trustLines = "# niwa marks each folder it makes for a session here as trusted in Claude Code,\n" +
		"# so a session can start there. Set trust_instances to false to stop.\n"
	pluginLines = "# niwa enables this plugin, as installed on this machine, in each folder it makes\n" +
		"# for a session here, so a session can run its skills. Remove it to stop.\n"
	table    = "[claude]\n"
	trustKey = "trust_instances = true\n"
)

// maxConfig is the most of the config Add reads; a larger file is left alone.
const maxConfig = 1 << 20

// claudeRe finds a claude table header ([claude], [claude.x], [[claude]])
// or a top-level claude key (claude.x = ..., claude = {...}), quoted or not.
var claudeRe = regexp.MustCompile(`(?m)^[ \t]*(\[{1,2}[ \t]*"?claude"?[ \t]*[\].]|"?claude"?[ \t]*[.=])`)

// pluginRe is the shape of a plugin key bunki writes: shirabe, an @ and a
// marketplace name of letters, digits, dots, dashes and underscores. It
// holds nothing TOML would read as more than a string's characters.
var pluginRe = regexp.MustCompile(`^shirabe@[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

// Plugin is a validated plugin key. Its zero value is no plugin.
type Plugin struct{ key string }

// NewPlugin validates key as a shirabe plugin key bunki may write.
func NewPlugin(key string) (Plugin, error) {
	if !pluginRe.MatchString(key) {
		return Plugin{}, errors.New("the installed plugin's key isn't one bunki writes")
	}
	return Plugin{key: key}, nil
}

// Arg is the key, as written between the quotes.
func (p Plugin) Arg() string { return p.key }

// Settings is what the make form asked for. A zero Plugin asks for none.
type Settings struct {
	Trust  bool
	Plugin Plugin
}

// Asked reports whether s asks for anything to be written.
func (s Settings) Asked() bool { return s.Trust || s.Plugin != (Plugin{}) }

// Text is what Add appends for s to a config whose last line is ended.
func Text(s Settings) string { return block(false, s.Trust, s.Plugin.Arg()) }

// block is the text Add appends for s; newline says the file's last line
// needs ending first. readonlycheck holds every write in this package to a
// call of block, and block's arguments to names and a Plugin's Arg().
func block(newline, trust bool, plugin string) string {
	b := header
	if newline {
		b = "\n" + b
	}
	if trust {
		b += trustLines
	}
	if plugin != "" {
		b += pluginLines
	}
	b += table
	if trust {
		b += trustKey
	}
	if plugin != "" {
		b += "plugins = [\"" + plugin + "\"]\n"
	}
	return b
}

// Add writes s into the config of the workspace at folder, which must be
// absolute. The file is opened through a root at folder, so a .niwa that
// is a symlink out of the folder is refused; workspace.toml must already
// exist as a regular file, not a symlink: Add never creates one. Settings
// that ask for nothing change nothing and give Failed.
func Add(folder string, s Settings) (Outcome, error) {
	if !s.Asked() {
		return Failed, errors.New("nothing was asked for")
	}
	if s.Plugin != (Plugin{}) && !pluginRe.MatchString(s.Plugin.Arg()) {
		return Failed, errors.New("the installed plugin's key isn't one bunki writes")
	}
	if !filepath.IsAbs(folder) {
		return Failed, errors.New("the workspace folder isn't absolute")
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return Failed, err
	}
	defer root.Close()
	// The root keeps every step inside folder; the Lstat refuses a config
	// that is a symlink even to a file inside it, so only the file niwa
	// wrote is written.
	if info, err := root.Lstat(ConfigFile); err != nil {
		return Failed, err
	} else if !info.Mode().IsRegular() {
		return Failed, errors.New("the workspace config isn't a regular file")
	}
	f, err := root.OpenFile(ConfigFile, os.O_RDWR|os.O_APPEND, 0)
	if err != nil {
		return Failed, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Failed, err
	}
	if !info.Mode().IsRegular() {
		return Failed, errors.New("the workspace config isn't a regular file")
	}
	if info.Size() > maxConfig {
		return Failed, errors.New("the workspace config is larger than bunki reads")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxConfig+1))
	if err != nil {
		return Failed, err
	}
	if len(data) > maxConfig {
		return Failed, errors.New("the workspace config is larger than bunki reads")
	}
	if claudeRe.Match(data) {
		return Present, nil
	}
	unended := len(data) > 0 && data[len(data)-1] != '\n'
	if _, err := f.WriteString(block(unended, s.Trust, s.Plugin.Arg())); err != nil {
		return Failed, err
	}
	if err := f.Sync(); err != nil {
		return Failed, err
	}
	return Added, nil
}
