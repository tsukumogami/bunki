package niwarun

import (
	"bytes"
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

// StartAnswer is a dispatch's answer, and what niwa warned of when it started
// the task.
type StartAnswer struct {
	Answer
	Warnings Warnings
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
// --interactive, which is left out. A started task's answer carries its id
// in ID and what niwa warned of on standard error in Warnings.
func (r Runner) Dispatch(ctx context.Context, dir string, req DispatchRequest) StartAnswer {
	if !filepath.IsAbs(dir) || req.Prompt.s == "" {
		return StartAnswer{Answer: Answer{Outcome: Unreadable}}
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
		return StartAnswer{Answer: Answer{Outcome: Unreadable}}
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

// dispatch runs one dispatch invocation and reads its answer. When niwa has
// exited 0 but bunki stopped waiting for the rest of its output, a whole
// answer that names its session still counts as started: calling it unreadable
// would invite the person to start the same session twice. Any other answer
// cut short is unreadable.
func (r Runner) dispatch(ctx context.Context, inv invocation) StartAnswer {
	warned := &warningLines{}
	inv.warnings = warned
	inv.keepCutShort = true
	res, err := r.run(ctx, inv)
	if err != nil {
		return StartAnswer{Answer: Answer{Outcome: Unreadable}}
	}
	a := StartAnswer{Answer: readDispatch(res)}
	if res.CutShort && (a.Outcome != Started || a.ID == "") {
		return StartAnswer{Answer: Answer{Outcome: Unreadable}}
	}
	// The page shows warnings beside the session they came with. A refusal
	// has its own reason, and an answer bunki can't read names no session.
	if a.Outcome == Started {
		a.Warnings = warned.result(res.CutShort)
	}
	return a
}

// Caps on what a dispatch's standard error leaves: how many warnings are
// kept, and how many bytes of each.
const (
	maxWarnings    = 20
	maxWarningLine = 1000
)

// Warnings are the warnings niwa printed on standard error while it started
// a task. Lines holds niwa's own, each cut at maxWarningLine bytes and then
// ending in "…". LeftOut counts what isn't in Lines, which is kept nowhere:
// the warnings past maxWarnings, the ones that can hold a credential or that
// hold a terminal escape, and, once for each warning in Lines, that it goes
// on past its first line. CutShort says that bunki stopped waiting for the
// rest of what niwa printed, so there may be more that neither holds.
type Warnings struct {
	Lines    []string
	LeftOut  int
	CutShort bool
}

// ownWarningRe matches a line with niwa's own warning prefix, and
// anyWarningRe any line marked as a warning. niwa passes git's own messages
// on as warnings, and git prints an address with whatever token its query
// holds. ownWarningRe matches the prefix alone. It isn't a list of known
// warnings: a line it matches can carry another program's error text, and
// only the two exclusions below look for a credential in it. escapeRe matches
// a terminal's escape sequence, such as a colour code.
var (
	ownWarningRe = regexp.MustCompile(`^niwa(?: dispatch)?: warning: `)
	anyWarningRe = regexp.MustCompile(`^(?:[^:]+: )?warning:`)
	escapeRe     = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)
)

// What marks a line with niwa's prefix that is counted and not kept, since
// it can hold a credential: an address with a scheme, and the lines about a
// workspace's on-reap command, which carry that command's error output. A
// dispatch reaps finished sessions first, so it can print those.
const (
	addressMark = "://"
	onReapMark  = "on-reap"
)

// warningLines keeps the warnings written to it and drops every other line
// as it comes, so output before a warning can't push it out. It holds one
// line at a time, up to its cap, and always takes everything written, so
// niwa never blocks on a full pipe.
type warningLines struct {
	line  []byte // the line being read, at most maxWarningLine+1 bytes
	after bool   // the line before it was kept, so it may be the rest of it
	kept  Warnings
}

func (w *warningLines) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		part, rest, ended := bytes.Cut(p, []byte("\n"))
		// One byte past the cap shows that the line was longer.
		if room := maxWarningLine + 1 - len(w.line); len(part) > room {
			part = part[:room]
		}
		w.line = append(w.line, part...)
		if ended {
			w.end()
		}
		p = rest
	}
	return n, nil
}

// end takes the line read so far as a whole one. A line right after a kept
// warning is taken for the rest of it, unless it's blank or starts with
// niwa's name. That's a guess: niwa and the programs it runs also print
// ordinary lines without the name, and one there is counted too. A warning
// with an escape in it is only counted, since the escape can hide a mark.
func (w *warningLines) end() {
	line := string(bytes.TrimRight(w.line, "\r"))
	w.line = w.line[:0]
	after := w.after
	w.after = false
	plain := escapeRe.ReplaceAllString(line, "")
	if !anyWarningRe.MatchString(plain) {
		if after && strings.TrimSpace(plain) != "" && !strings.HasPrefix(plain, "niwa") {
			w.kept.LeftOut++
		}
		return
	}
	if strings.Contains(line, "\x1b") || !ownWarningRe.MatchString(line) || strings.Contains(line, addressMark) ||
		strings.Contains(line, onReapMark) || len(w.kept.Lines) == maxWarnings {
		w.kept.LeftOut++
		return
	}
	if cut := clip(line, maxWarningLine); cut != line {
		line = cut + "…"
	}
	w.kept.Lines = append(w.kept.Lines, line)
	w.after = true
}

// result is what was kept once niwa has exited. A last line with no newline
// is included, unless the run was cut short: that line may be half read.
func (w *warningLines) result(cutShort bool) Warnings {
	w.kept.CutShort = cutShort
	if !cutShort {
		w.end()
	}
	return w.kept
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
