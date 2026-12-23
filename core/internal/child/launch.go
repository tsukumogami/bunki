package child

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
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
	// FirstMessage is sent as soon as the process starts, exactly as it is.
	// Empty sends nothing.
	FirstMessage string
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

// Program is where a claude is installed. NewProgram is the only way to make
// one that isn't empty.
type Program struct{ folder string }

// NewProgram takes the absolute path of a program named claude.
func NewProgram(path string) (Program, error) {
	if !filepath.IsAbs(path) || filepath.Base(path) != "claude" {
		return Program{}, errors.New("the program must be the absolute path of claude")
	}
	return Program{filepath.Dir(path)}, nil
}

// find returns the program's path once it is an executable file.
func (p Program) find() (string, error) {
	if p.folder == "" {
		return "", errors.New("no program was given")
	}
	path := filepath.Join(p.folder, "claude")
	info, err := fsread.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return "", fmt.Errorf("%s isn't an executable file", path)
	}
	return path, nil
}

// Args are a launch's arguments once checked. NewArgs is the only way to make
// one that isn't empty.
type Args struct{ list []string }

// Args returns the arguments for the command line.
func (a Args) Args() []string { return a.list }

// NewArgs checks a launch's arguments: they name session id once, to start it
// or resume it, and hold no flag that belongs to this package or would make
// the process another session's.
func NewArgs(args []string, id niwarun.SessionID) (Args, error) {
	if id.Arg() == "" {
		return Args{}, errors.New("no session id was given")
	}
	for _, arg := range args {
		if name, _, _ := strings.Cut(arg, "="); slices.Contains(refusedFlags, name) {
			return Args{}, fmt.Errorf("the arguments already hold %s", name)
		}
	}
	if named := sessionsNamed(args); len(named) != 1 || named[0] != id.Arg() {
		return Args{}, errors.New("the arguments must name the session once, with --session-id or --resume")
	}
	return Args{slices.Clone(args)}, nil
}

// sessionsNamed returns the value of every flag in args that names a session.
func sessionsNamed(args []string) []string {
	var ids []string
	for i, arg := range args {
		name, value, joined := strings.Cut(arg, "=")
		if !slices.Contains(sessionFlags, name) {
			continue
		}
		if !joined && i+1 < len(args) {
			value = args[i+1]
		}
		ids = append(ids, value)
	}
	return ids
}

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
		if strings.Contains(entry, own.Credential) {
			name, _, _ := strings.Cut(entry, "=")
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
