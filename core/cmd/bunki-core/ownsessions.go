package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/appenv"
	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/hostproc"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	sessionmgr "github.com/tsukumogami/bunki/core/internal/sessions"
)

// ownSessions is what bunki-core needs to run sessions itself. The zero value
// runs none, and is all main gives: no flag, setting or environment variable
// changes that.
type ownSessions struct {
	library hostlib.Library
	// opened, when set, is given the manager once it's open. No route starts a
	// session yet, so a test starts one through it.
	opened func(sessionmgr.Manager)
}

// open opens the session manager and has server go by it, before server is shared.
// Without a library it does nothing, and there's no manager.
func (o ownSessions) open(ctx context.Context, server *api.Server, g *guard.Guard, data *appdata.Dir, env appenv.Env,
	niwa niwarun.Runner, versions api.VersionReader, log io.Writer) (sessionmgr.Manager, error) {
	if o.library == nil {
		return nil, nil
	}
	// bunki-core's own environment stays as it is: what a session may not have
	// is left out of a copy.
	environ, err := hostproc.Env(os.Environ(), g.Credential())
	if err != nil {
		return nil, err
	}
	shell := os.Getenv("SHELL")
	if !filepath.IsAbs(shell) {
		shell = "/bin/sh"
	}
	claude := findProgram(env.SearchPath, "claude")
	requests := permreq.NewHosted(nil)
	requests.SetDataDir(dataDirSpellings(env.DataDir)...)
	c := sessionmgr.Config{
		Dir:     data,
		Library: o.library,
		Processes: hostproc.Processes{
			Own:    child.Own{Credential: g.Credential(), PluginFolder: filepath.Join(env.DataDir, appdata.PluginDir)},
			Claude: claude,
		},
		Requests:   requests,
		Folders:    niwa.Folders,
		Unsent:     server.HandBackUnsent,
		Env:        environ,
		Credential: g.Credential(),
		Log:        log,
		NiwaPath:   findProgram(niwa.SearchPath, "niwa"),
		Shell:      shell,
	}
	c.CheckTools = func(context.Context) error {
		if c.NiwaPath == "" || versions.Read() != niwarun.VersionReady {
			return errors.New("niwa is missing or too old")
		}
		if claude == "" {
			return errors.New("claude is missing")
		}
		return nil
	}
	m, err := sessionmgr.Open(ctx, c)
	if err != nil {
		return nil, err
	}
	server.SetHosted(requests)
	server.SetManager(m)
	if o.opened != nil {
		o.opened(m)
	}
	return m, nil
}

// findProgram is the first executable regular file named name in an absolute folder of
// searchPath, as niwarun looks for niwa, or "" when there is none.
func findProgram(searchPath []string, name string) string {
	for _, dir := range searchPath {
		if !filepath.IsAbs(dir) {
			continue
		}
		path := filepath.Join(dir, name)
		if info, err := fsread.Stat(path); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return path
		}
	}
	return ""
}
