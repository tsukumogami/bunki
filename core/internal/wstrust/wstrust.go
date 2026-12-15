// Package wstrust turns on niwa's instance trust for a workspace bunki made,
// when the person asked for it on the make form. It's the one place
// bunki-core writes outside its data directory, and it writes one file: the
// workspace's own .niwa/workspace.toml, which `niwa workspace make` has just
// written. It appends
//
//	[claude]
//	trust_instances = true
//
// with a comment saying why, and only when the file has no claude table or
// key already, so a setting the person or niwa wrote is never overridden.
//
// With the key on, niwa marks each instance it makes for this workspace,
// a task's included, as trusted in Claude Code's user config, and takes the
// mark back when it removes the instance. Without it Claude Code refuses to
// start a task in the fresh instance ("Workspace not trusted").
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
	// Added is a config that now turns instance trust on.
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

// Block is what Add appends.
const Block = "\n" +
	"# Added by bunki when this workspace was made, because the make form asked it to.\n" +
	"# niwa marks each folder it makes for a session here as trusted in Claude Code,\n" +
	"# so a session can start there. Set it to false to stop.\n" +
	"[claude]\n" +
	"trust_instances = true\n"

// maxConfig is the most of the config Add reads; a larger file is left alone.
const maxConfig = 1 << 20

// claudeRe finds a claude table header ([claude], [claude.x], [[claude]])
// or a top-level claude key (claude.x = ..., claude = {...}), quoted or not.
var claudeRe = regexp.MustCompile(`(?m)^[ \t]*(\[{1,2}[ \t]*"?claude"?[ \t]*[\].]|"?claude"?[ \t]*[.=])`)

// Add turns on instance trust in the config of the workspace at folder,
// which must be absolute. The file is opened through a root at folder, so
// a .niwa that is a symlink out of the folder is refused; workspace.toml
// must already exist as a regular file, not a symlink: Add never creates one.
func Add(folder string) (Outcome, error) {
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
	block := Block
	if len(data) > 0 && data[len(data)-1] != '\n' {
		block = "\n" + block
	}
	if _, err := f.WriteString(block); err != nil {
		return Failed, err
	}
	if err := f.Sync(); err != nil {
		return Failed, err
	}
	return Added, nil
}
