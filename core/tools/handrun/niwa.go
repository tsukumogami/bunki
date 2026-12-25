package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// callerKey is the variable niwa knows a dispatched session's commands by.
const callerKey = "NIWA_CALLER_KEY"

// niwa runs niwa with the environment bunki-core gives it and, beyond that,
// the caller's key, so that the session this run starts is the calling
// session's own to remove.
type niwa struct {
	path    string
	env     []string
	keyless []string // env without the caller's key, for what isn't niwa
}

func newNiwa(path string, environ, searchPath []string, key string) niwa {
	keyless := niwarun.Env(environ, searchPath)
	return niwa{path: path, env: append(slices.Clone(keyless), callerKey+"="+key), keyless: keyless}
}

// rollback is how long a dispatch that is cut short is given to end by itself.
// niwa takes back a session it has half made when it's told to stop, and
// allows itself ten seconds for that.
const rollback = 12 * time.Second

// call runs niwa from dir and returns what it printed on standard output and
// its exit code. What it prints on standard error can name things that don't
// belong in this command's output, so it's thrown away. An error means it
// couldn't be started, or ctx ended first.
func (n niwa) call(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, int, error) {
	cmd := exec.CommandContext(ctx, n.path, args...)
	cmd.Dir, cmd.Env = dir, n.env
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	ownGroup(cmd)
	if args[0] == "dispatch" {
		cmd.WaitDelay = rollback
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	}
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, 0, ctx.Err()
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return out, exit.ExitCode(), nil
	}
	return out, 0, err
}

// checkBound asks niwa whether the calling session is the one it dispatched
// into the instance that holds dir, and refuses every answer but a plain yes.
// Neither the session's id nor what niwa printed is repeated.
func (n niwa) checkBound(ctx context.Context, caller, dir string) error {
	out, code, err := n.call(ctx, dir, nil, "authority", "check", "--json", "--session", caller, "-C", dir)
	if err != nil || code != 0 {
		return errors.New("niwa authority check didn't answer, so it isn't known whether this run could remove its session: " +
			"check that niwa is up to date and that the folder --instance names is in a niwa instance")
	}
	var doc struct {
		Schema string `json:"schema"`
		State  string `json:"state"`
	}
	if json.Unmarshal(out, &doc) != nil || doc.Schema != "niwa.authority.check/v1" {
		return errors.New("niwa authority check answered in a form this command doesn't know, so it isn't known whether this run could remove its session")
	}
	switch doc.State {
	case "bound":
		return nil
	case "not-dispatched":
		return errors.New("niwa didn't dispatch this session into the instance that holds the folder it was asked about: " +
			"pass --instance with a folder in the session's own instance")
	case "record-unusable":
		return errors.New("niwa can't use its own record of this session, so this run couldn't remove the session it starts: " +
			"run this from another dispatched session")
	}
	return errors.New("niwa authority check answered with a state this command doesn't know, so it isn't known whether this run could remove its session")
}

// workspaceRoot is the root of the workspace that holds the instance folder,
// taken from niwa's own list, which is where bunki takes the folder it starts
// a session from.
func (t *tool) workspaceRoot(ctx context.Context) (string, error) {
	list, err := niwarun.Runner{SearchPath: t.searchPath}.Workspaces(ctx)
	if err != nil {
		return "", errors.New("niwa workspace list can't be read, so there's no workspace to start a session in")
	}
	inside := resolve(t.instance)
	best, length := "", -1
	for _, w := range list {
		root := resolve(w.Root)
		rel, err := filepath.Rel(root, inside)
		if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
			continue
		}
		if len(root) > length {
			best, length = w.Root, len(root)
		}
	}
	if best == "" {
		return "", errors.New("no workspace niwa lists holds the folder this run asks about: " +
			"pass --instance with a folder in the session's own instance")
	}
	return best, nil
}

// resolve is path with its symlinks followed, or as it is when that fails.
func resolve(path string) string {
	if to, err := filepath.EvalSymlinks(path); err == nil {
		return to
	}
	return path
}

// model is the one argument bunki's own start doesn't pass.
var model = []string{"--model", "opus"}

// dispatchArgs is bunki's own argument list for a named session, with the
// model ahead of the name. A test compares it with a start through bunki.
func dispatchArgs(name, prompt string) []string {
	args := []string{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false",
		"--permission-mode", "default", "--environment", "-"}
	args = append(args, model...)
	return append(args, "--name", name, "--", prompt)
}

// dispatchStdin is the environment document bunki passes: the search path,
// which names no folder twice, and the plugin that brings the session's
// permission requests to this run's bunki-core.
func dispatchStdin(searchPath []string, dataDir string) []byte {
	doc, _ := json.Marshal(map[string][]string{
		"path":        searchPath,
		"plugin_dirs": {filepath.Join(dataDir, appdata.PluginDir)},
	})
	return doc
}

// row is one session as niwa lists it.
type row struct {
	Session struct {
		DispatchID   string `json:"dispatch_id"`
		SessionID    string `json:"session_id"`
		SessionName  string `json:"session_name"`
		InstancePath string `json:"instance_path"`
	} `json:"session"`
}

// sessions reads niwa's list of sessions from root, a workspace's. niwa still
// answers when it can't read a workspace, with that workspace's sessions left
// out, so an answer that doesn't show root as read is an error too.
func (n niwa) sessions(ctx context.Context, root string) ([]row, error) {
	out, code, err := n.call(ctx, root, nil, "sessions", "--json")
	if err != nil {
		return nil, err
	}
	var doc struct {
		Schema     string `json:"schema"`
		Workspaces []struct {
			Root  string `json:"root"`
			State string `json:"state"`
		} `json:"workspaces"`
		Sessions []row `json:"sessions"`
	}
	unread := errors.New("niwa's list of sessions can't be read")
	if code != 0 || json.Unmarshal(out, &doc) != nil || doc.Schema != "niwa.session.list/v1" {
		return nil, unread
	}
	for _, w := range doc.Workspaces {
		if w.State == "ok" && resolve(w.Root) == resolve(root) {
			return doc.Sessions, nil
		}
	}
	return nil, unread
}

// listedAs reports whether listed is the name niwa makes from name: its slug,
// with the hyphens as underscores, and the instance's own suffix after one
// hyphen.
func listedAs(name, listed string) bool {
	suffix, ok := strings.CutPrefix(listed, strings.ReplaceAll(name, "-", "_")+"-")
	return ok && suffixForm.MatchString(suffix)
}

var (
	suffixForm = regexp.MustCompile(`^[0-9a-z]+$`)
	reasonForm = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	// programForm is a program's name that can be printed as it is.
	programForm = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,64}$`)
)

// refusal is niwa's answer to a verb it didn't carry out.
type refusal struct {
	Schema   string `json:"schema"`
	Reason   string `json:"reason"`
	Blockers []struct {
		Reason    string `json:"reason"`
		Processes []struct {
			Command string `json:"command"`
		} `json:"processes"`
	} `json:"blockers"`
}

const instanceInUse = "instance-in-use"

// act runs stop or cleanup on one session and says whether niwa carried it
// out. When it didn't, r is its refusal, or empty when the answer can't be
// read.
func (n niwa) act(ctx context.Context, dir, verb, id string) (done bool, r refusal, err error) {
	out, code, err := n.call(ctx, dir, nil, verb, "--json", "--", id)
	if err != nil {
		return false, r, err
	}
	if json.Unmarshal(out, &r) != nil {
		return false, refusal{}, nil
	}
	if code == 0 && r.Schema == "niwa."+verb+"/v1" {
		return true, refusal{}, nil
	}
	if r.Schema != "niwa.refusal/v1" || !reasonForm.MatchString(r.Reason) {
		return false, refusal{}, nil
	}
	return false, r, nil
}

// onlyInUse reports whether a program still using the instance is all that
// niwa says is in the way.
func (r refusal) onlyInUse() bool {
	if r.Reason != instanceInUse {
		return false
	}
	for _, b := range r.Blockers {
		if b.Reason != instanceInUse {
			return false
		}
	}
	return true
}

// reasons are the words niwa gives for what is in the way, each once.
func (r refusal) reasons() []string {
	var out []string
	seen := map[string]bool{}
	add := func(word string) {
		if reasonForm.MatchString(word) && !seen[word] {
			seen[word] = true
			out = append(out, word)
		}
	}
	add(r.Reason)
	for _, b := range r.Blockers {
		add(b.Reason)
	}
	return out
}
