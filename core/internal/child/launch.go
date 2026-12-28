package child

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tsukumogami/bunki/core/internal/fsread"
)

// Launch is a finished launch of one session. The caller composes all of it;
// this package adds only the stream protocol's own flags.
type Launch struct {
	// Folder is the absolute path the process starts in.
	Folder string
	// Program is the claude to run.
	Program Program
	// Args are claude's arguments, passed on unchanged: the session id to
	// start or resume, the settings, the permission mode, the model and the
	// plugin folders. They name the session once, with --session-id or
	// --resume, and hold no flag this package sets itself.
	Args []string
	// Env is the whole environment, as KEY=VALUE entries. Nothing of
	// bunki-core's own environment is added to it.
	Env []string
}

// Own is what bunki keeps from the sessions it starts. Start needs both to
// refuse a launch that holds either.
type Own struct {
	// Credential is the API credential of this bunki-core.
	Credential string
	// PluginFolder is the folder of the plugin bunki gives the sessions it
	// starts through niwa, whose hook these don't need.
	PluginFolder string
}

// Format keeps the credential out of anything printed, a struct with an Own too.
func (Own) Format(w fmt.State, _ rune) { _, _ = io.WriteString(w, "child.Own") }

// notItsOwn are the variables Claude Code sets for what it starts. A bunki-core
// started from inside a Claude Code session has them, and a session that got
// them would pass for that one's: what a person says in it would be recorded as
// said somewhere else. Whoever makes the environment leaves them out, and more
// (see hostproc.Env); this is the check that nothing put them back.
var notItsOwn = []string{"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT"}

// check refuses a launch that isn't finished or that would hand a session
// something of bunki's own. No error holds a value from the environment.
func (l Launch) check(own Own) error {
	if own.Credential == "" || own.PluginFolder == "" {
		return errors.New("bunki's own credential and plugin folder must be given, to keep them from the session")
	}
	if !filepath.IsAbs(l.Folder) {
		return errors.New("the folder must be an absolute path")
	}
	// exec gives a process with no environment set bunki-core's own.
	if len(l.Env) == 0 {
		return errors.New("the environment is empty")
	}
	for _, entry := range l.Env {
		name, _, _ := strings.Cut(entry, "=")
		if slices.Contains(notItsOwn, name) {
			return fmt.Errorf("the environment holds %s, which says the session was started from another one", name)
		}
		if strings.Contains(entry, own.Credential) {
			if strings.Contains(name, own.Credential) {
				name = "a variable's name"
			}
			return fmt.Errorf("the environment holds bunki's own credential, in %s", name)
		}
	}
	for _, arg := range l.Args {
		if strings.Contains(arg, own.Credential) {
			return errors.New("the arguments hold bunki's own credential")
		}
		values := []string{arg}
		if _, value, ok := strings.Cut(arg, "="); ok {
			values = append(values, value)
		}
		for _, v := range values {
			if l.inside(v, own.PluginFolder) {
				return errors.New("the arguments name bunki's own plugin folder")
			}
		}
	}
	return nil
}

// inside reports whether path, taken from the launch's folder when it's
// relative, is folder or something in it, however either is spelled.
func (l Launch) inside(path, folder string) bool {
	if !filepath.IsAbs(path) {
		path = filepath.Join(l.Folder, path)
	}
	path, folder = filepath.Clean(path), filepath.Clean(folder)
	if real, err := fsread.Resolve(path); err == nil {
		path = real
	}
	own, ownErr := fsread.Stat(folder)
	for {
		if path == folder {
			return true
		}
		if ownErr == nil {
			if info, err := fsread.Stat(path); err == nil && os.SameFile(info, own) {
				return true
			}
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false
		}
		path = parent
	}
}
