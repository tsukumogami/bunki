package niwarun

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
)

// The argument words of niwa dispatch, beyond the shared ones.
const (
	flagDetach      = "--detach"
	flagInteractive = "--interactive"
	flagNoKeepAlive = "--keep-alive=false"
	flagPermission  = "--permission-mode"
	permDefault     = "default"
	flagEnvironment = "--environment"
	flagName        = "--name"
	flagSkill       = "--skill"
	stdinValue      = "-"
)

// dispatchSchema is the document a dispatch that started prints.
const dispatchSchema = "niwa.dispatch/v1"

// Started is the outcome of a dispatch that started a task.
const Started Outcome = "started"

// Name is the display name a person gives a new task: letters, digits,
// spaces and "-_.:/", starting with a letter or digit, at most 128
// characters, as niwa takes it. NewName is the only way to make one that
// isn't empty.
type Name struct{ s string }

var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 _.:/-]{0,127}$`)

// NewName validates s as a task name.
func NewName(s string) (Name, error) {
	if !nameRe.MatchString(s) || strings.HasSuffix(s, " ") {
		return Name{}, errors.New("a session name holds letters, digits, spaces and -_.:/, starts with a letter or digit, and is at most 128 characters")
	}
	return Name{s}, nil
}

// Arg is the name as niwa's argument.
func (n Name) Arg() string { return n.s }

// Skill names a plugin's skill as `<plugin>:<name>`, each part lowercase
// letters, digits, '-' and '_' and starting with a letter or digit.
// NewSkill is the only way to make one that isn't empty.
type Skill struct{ s string }

var skillPartRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// NewSkill validates plugin and name and joins them as a skill.
func NewSkill(plugin, name string) (Skill, error) {
	if !skillPartRe.MatchString(plugin) || !skillPartRe.MatchString(name) {
		return Skill{}, errors.New("a skill is <plugin>:<name>, each a plain lowercase token")
	}
	return Skill{plugin + ":" + name}, nil
}

// Arg is the skill as niwa's argument.
func (s Skill) Arg() string { return s.s }

// String is the skill as the page names it.
func (s Skill) String() string { return s.s }

// DispatchRequest is one task to start. Name and Skill may be empty; Prompt
// may not. Auto leaves out --interactive, for a session the person starts
// in auto mode; nothing in bunki-core sets it yet.
type DispatchRequest struct {
	Name   Name
	Skill  Skill
	Prompt Prompt
	Auto   bool
}

// Dispatch runs `niwa dispatch --detach --json --interactive
// --keep-alive=false --permission-mode default --environment - [--name n]
// [--skill s] -- <prompt>` from dir, the chosen workspace's folder, which must
// be absolute. niwa reads {"path": [...], "plugin_dirs": [...]} from its
// standard input: the search path, which it keeps first on the task's PATH,
// and bunki's plugin directory, whose hook hands the task's permission
// requests to bunki-core. plugin_dirs is left out when PluginDir is empty.
// The mode is `default`, so every call the person's rules don't allow raises
// a request. With req.Auto the arguments are the same but for
// --interactive, which is left out. A started task's Answer carries its id
// in ID.
func (r Runner) Dispatch(ctx context.Context, dir string, req DispatchRequest) Answer {
	if !filepath.IsAbs(dir) || req.Prompt.s == "" {
		return Answer{Outcome: Unreadable}
	}
	var plugins []string
	if r.PluginDir != "" {
		plugins = []string{r.PluginDir}
	}
	env, err := json.Marshal(struct {
		Path       []string `json:"path"`
		PluginDirs []string `json:"plugin_dirs,omitempty"`
	}{r.SearchPath, plugins})
	if err != nil {
		return Answer{Outcome: Unreadable}
	}
	switch {
	case req.Auto && req.Name.s != "" && req.Skill.s != "":
		return r.dispatch(ctx, invocation{dir: dir, stdin: env, timeout: DispatchTimeout, max: maxAnswer,
			args: []string{subDispatch, flagDetach, flagJSON, flagNoKeepAlive, flagPermission, permDefault, flagEnvironment, stdinValue,
				flagName, req.Name.Arg(), flagSkill, req.Skill.Arg(), endOfOptions, req.Prompt.Arg()}})
	case req.Auto && req.Name.s != "":
		return r.dispatch(ctx, invocation{dir: dir, stdin: env, timeout: DispatchTimeout, max: maxAnswer,
			args: []string{subDispatch, flagDetach, flagJSON, flagNoKeepAlive, flagPermission, permDefault, flagEnvironment, stdinValue,
				flagName, req.Name.Arg(), endOfOptions, req.Prompt.Arg()}})
	case req.Auto && req.Skill.s != "":
		return r.dispatch(ctx, invocation{dir: dir, stdin: env, timeout: DispatchTimeout, max: maxAnswer,
			args: []string{subDispatch, flagDetach, flagJSON, flagNoKeepAlive, flagPermission, permDefault, flagEnvironment, stdinValue,
				flagSkill, req.Skill.Arg(), endOfOptions, req.Prompt.Arg()}})
	case req.Auto:
		return r.dispatch(ctx, invocation{dir: dir, stdin: env, timeout: DispatchTimeout, max: maxAnswer,
			args: []string{subDispatch, flagDetach, flagJSON, flagNoKeepAlive, flagPermission, permDefault, flagEnvironment, stdinValue,
				endOfOptions, req.Prompt.Arg()}})
	case req.Name.s != "" && req.Skill.s != "":
		return r.dispatch(ctx, invocation{dir: dir, stdin: env, timeout: DispatchTimeout, max: maxAnswer,
			args: []string{subDispatch, flagDetach, flagJSON, flagInteractive, flagNoKeepAlive, flagPermission, permDefault, flagEnvironment, stdinValue,
				flagName, req.Name.Arg(), flagSkill, req.Skill.Arg(), endOfOptions, req.Prompt.Arg()}})
	case req.Name.s != "":
		return r.dispatch(ctx, invocation{dir: dir, stdin: env, timeout: DispatchTimeout, max: maxAnswer,
			args: []string{subDispatch, flagDetach, flagJSON, flagInteractive, flagNoKeepAlive, flagPermission, permDefault, flagEnvironment, stdinValue,
				flagName, req.Name.Arg(), endOfOptions, req.Prompt.Arg()}})
	case req.Skill.s != "":
		return r.dispatch(ctx, invocation{dir: dir, stdin: env, timeout: DispatchTimeout, max: maxAnswer,
			args: []string{subDispatch, flagDetach, flagJSON, flagInteractive, flagNoKeepAlive, flagPermission, permDefault, flagEnvironment, stdinValue,
				flagSkill, req.Skill.Arg(), endOfOptions, req.Prompt.Arg()}})
	default:
		return r.dispatch(ctx, invocation{dir: dir, stdin: env, timeout: DispatchTimeout, max: maxAnswer,
			args: []string{subDispatch, flagDetach, flagJSON, flagInteractive, flagNoKeepAlive, flagPermission, permDefault, flagEnvironment, stdinValue,
				endOfOptions, req.Prompt.Arg()}})
	}
}

// dispatch runs one dispatch invocation and reads its answer.
func (r Runner) dispatch(ctx context.Context, inv invocation) Answer {
	res, err := r.run(ctx, inv)
	if err != nil {
		return Answer{Outcome: Unreadable}
	}
	return readDispatch(res)
}

// readDispatch reads a dispatch run's output: a niwa.dispatch/v1 document on
// exit 0 is a start, a niwa.refusal/v1 document with a reason word is a
// refusal, and anything else is unreadable.
func readDispatch(res Result) Answer {
	var doc struct {
		Schema  string `json:"schema"`
		Session struct {
			DispatchID string `json:"dispatch_id"`
			SessionID  string `json:"session_id"`
		} `json:"session"`
	}
	if err := json.Unmarshal(res.Stdout, &doc); err != nil {
		return Answer{Outcome: Unreadable}
	}
	switch doc.Schema {
	case dispatchSchema:
		if res.ExitCode != 0 {
			return Answer{Outcome: Unreadable}
		}
		id := doc.Session.DispatchID
		if id == "" {
			id = doc.Session.SessionID
		}
		if !tokenRe.MatchString(id) {
			id = ""
		}
		return Answer{Outcome: Started, ID: id}
	case refusalSchema:
		return readRefusal(res.Stdout)
	default:
		return Answer{Outcome: Unreadable}
	}
}
