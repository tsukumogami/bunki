package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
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
	key     string
	journal *journal  // told of each command before it runs
	stderr  io.Writer // given niwa's error text; nil throws it away
}

func newNiwa(path string, environ, searchPath []string, key string) niwa {
	keyless := niwarun.Env(environ, searchPath)
	return niwa{path: path, env: append(slices.Clone(keyless), callerKey+"="+key), keyless: keyless, key: key}
}

// rollback is how long a dispatch that is cut short is given to end by itself.
// niwa takes back a session it has half made when it's told to stop, and
// allows itself ten seconds for that.
const rollback = 12 * time.Second

// call prints c, runs it from dir and returns what niwa printed on standard
// output and its exit code. What it prints on standard error can name things
// that don't belong in this command's output, so it's thrown away unless
// n.stderr takes it, as only the stop and the cleanup have it do. An error
// means it couldn't be started, or ctx ended first.
func (n niwa) call(ctx context.Context, dir string, stdin []byte, c command) ([]byte, int, error) {
	n.journal.add("running", c)
	cmd := exec.CommandContext(ctx, n.path, c.args...)
	cmd.Dir, cmd.Env, cmd.Stderr = dir, n.env, n.stderr
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	ownGroup(cmd)
	if c.args[0] == "dispatch" {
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
	out, code, err := n.call(ctx, dir, nil, checkCommand(caller, dir))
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
	// bunki's own code runs this one, and TestCommands holds what's printed to
	// what it runs.
	t.niwa.journal.add("running", workspacesCommand())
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

// errRefused is niwa refusing to list its sessions, which is never asked again.
var errRefused = errors.New("niwa refused to list its sessions")

// sessions reads niwa's list of sessions from root, a workspace's. niwa still
// answers when it can't read a workspace, with that workspace's sessions left
// out, so an answer that doesn't show root as read is an error too.
func (n niwa) sessions(ctx context.Context, root string) ([]row, error) {
	out, code, err := n.call(ctx, root, nil, sessionsCommand())
	if err != nil {
		return nil, err
	}
	if _, refused := refusalIn(out); refused {
		return nil, errRefused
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
	suffix, ok := strings.CutPrefix(listed, listedStart(name))
	return ok && suffixForm.MatchString(suffix)
}

// listedStart is how the name niwa makes from name starts.
func listedStart(name string) string { return strings.ReplaceAll(name, "-", "_") + "-" }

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
		Detail    string `json:"detail"`
		Processes []struct {
			Command string `json:"command"`
		} `json:"processes"`
	} `json:"blockers"`

	details []string // detailsIn the same answer
}

const (
	instanceInUse     = "instance-in-use"
	removalGate       = "removal-gate"       // the workspace's own check before a removal kept the instance
	cleanupIncomplete = "cleanup-incomplete" // cleanup had begun to remove things, and a step of it failed
)

// refusalIn reads niwa's answer as a refusal, and reports whether it is one.
func refusalIn(out []byte) (refusal, bool) {
	var r refusal
	if json.Unmarshal(out, &r) != nil || r.Schema != "niwa.refusal/v1" {
		return refusal{}, false
	}
	r.details = detailsIn(out)
	return r, true
}

// act runs c, a command on one session, and says whether niwa carried it out.
// When it didn't, r is its refusal, or empty when the answer can't be read.
func (n niwa) act(ctx context.Context, dir string, c command) (done bool, r refusal, err error) {
	out, code, err := n.call(ctx, dir, nil, c)
	if err != nil {
		return false, r, err
	}
	var doc struct {
		Schema string `json:"schema"`
	}
	if code == 0 && json.Unmarshal(out, &doc) == nil && doc.Schema == "niwa."+c.args[0]+"/v1" {
		return true, refusal{}, nil
	}
	if r, refused := refusalIn(out); refused && reasonForm.MatchString(r.Reason) {
		return false, r, nil
	}
	return false, refusal{}, nil
}

var (
	// gateForm is the whole of what niwa says of a removal the workspace's check
	// kept: the last line the check printed, quoted, and after it, when a program
	// still used the instance, that the check wasn't told the session had ended.
	gateForm = regexp.MustCompile(`^the workspace's before-removal gate kept instance [^\s:;"]+: ` +
		`reason from before_remove: (".*")` +
		`(; the command wasn't told its sessions have ended: process [0-9]+ is still using the instance)?` +
		`; once that is settled, run niwa cleanup again$`)
	// uncheckedForm is koto's line when its look for copies of the session's
	// questions in the bucket ran out of time. koto cuts the line's end. Without
	// the limit in it, the look failed for another reason.
	uncheckedForm = regexp.MustCompile(`^can't decide: [0-9]+ of [0-9]+ sessions' bucket copies weren't checked ` +
		`\(the [0-9]+ m?s limit was reached\); session \S.*$`)
)

// gateWaits reports whether detail, what niwa says of a removal the workspace's
// check kept, gives a reason that passes by itself and no other: the check ran
// out of time. inUse is whether it also says that a program still uses the
// instance, which niwa only ever adds to a reason of the check's own. The text
// has to match from end to end, so one worded another way isn't waited for.
func gateWaits(detail string) (waits, inUse bool) {
	m := gateForm.FindStringSubmatch(detail)
	if m == nil {
		return false, false
	}
	line, err := strconv.Unquote(m[1])
	if err != nil || !uncheckedForm.MatchString(line) {
		return false, false
	}
	return true, m[2] != ""
}

// passes reports whether everything niwa says is in the way passes by itself:
// a program still using the instance, the workspace's check having run out of
// time, or both. inUse is whether the program is among them.
func (r refusal) passes() (passes, inUse bool) {
	if len(r.Blockers) == 0 {
		return r.Reason == instanceInUse, r.Reason == instanceInUse
	}
	if r.Reason != instanceInUse && r.Reason != removalGate {
		return false, false
	}
	for _, b := range r.Blockers {
		switch b.Reason {
		case instanceInUse:
			inUse = true
		case removalGate:
			waits, using := gateWaits(b.Detail)
			if !waits {
				return false, false
			}
			inUse = inUse || using
		default:
			return false, false
		}
	}
	return true, inUse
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
