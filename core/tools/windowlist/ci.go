package main

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

const ciFile = ".github/workflows/ci.yml"

// step is one step of a job, as text.
type step struct {
	keys map[string]string // if, working-directory, continue-on-error, ...
	env  map[string]string
	run  string
}

// job is one job of ci.yml, as text.
type job struct {
	id      string
	keys    map[string]string
	workdir string // defaults.run.working-directory
	shell   string // defaults.run.shell, as it's written there
	needs   []string
	steps   []step
	unsure  string // why a failure in it wouldn't stop a pull request; see unsure
}

var (
	jobKey  = regexp.MustCompile(`^  ([A-Za-z0-9_-]+):\s*(#.*)?$`)
	yamlKey = regexp.MustCompile(`^([A-Za-z0-9_-]+):(?:\s+(.*))?$`)
	assign  = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)
	// shellKey finds a shell among defaults, on its own line or in braces.
	// YAML allows quotes around a key.
	shellKey    = regexp.MustCompile(`(?:^|[\s{,])(["']?shell["']?\s*:[^,}#]*)`)
	defaultsKey = regexp.MustCompile(`^["']?defaults["']?\s*:`)
)

// readJob reads one job of ci.yml by its indentation: the file is this
// repository's own, and a shape this doesn't expect is an error.
func readJob(ci, id string) (job, error) {
	j := job{id: id, keys: map[string]string{}}
	lost := func(what string) (job, error) {
		return job{}, fmt.Errorf("it doesn't have the shape expected: looked for %s", what)
	}
	_, jobs, ok := strings.Cut("\n"+ci, "\njobs:\n")
	if !ok {
		return lost(`a line "jobs:"`)
	}
	var block []string
	in := false
	for _, line := range strings.Split(jobs, "\n") {
		if m := jobKey.FindStringSubmatch(line); m != nil {
			if in {
				break
			}
			in = m[1] == id
			continue
		}
		if in {
			block = append(block, line)
		}
	}
	if !in && len(block) == 0 {
		return lost(fmt.Sprintf("a job %q, a key indented by two spaces under \"jobs:\"", id))
	}

	// section is the job's key the lines belong to, key the step's.
	section, key := "", ""
	for i := 0; i < len(block); i++ {
		line := block[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed[0] == '#' {
			continue
		}
		indent := indentOf(line)
		if indent <= 4 {
			m := yamlKey.FindStringSubmatch(trimmed)
			if indent != 4 || m == nil {
				return lost(fmt.Sprintf("the keys of the job %q indented by four spaces, and met %q", id, trimmed))
			}
			section = m[1]
			j.keys[section] = scalar(m[2])
			if section == "defaults" {
				j.shell = shellIn(m[2])
			}
			if section == "needs" {
				// One id, or several between brackets.
				for _, id := range strings.Split(strings.Trim(j.keys[section], "[]"), ",") {
					if id = scalar(id); id != "" {
						j.needs = append(j.needs, id)
					}
				}
			}
			continue
		}
		if section == "needs" {
			id, ok := strings.CutPrefix(trimmed, "- ")
			if !ok {
				return lost(fmt.Sprintf("what the job %q needs as one line or a list, and met %q", id, trimmed))
			}
			j.needs = append(j.needs, scalar(id))
			continue
		}
		if section == "defaults" {
			if v, ok := strings.CutPrefix(trimmed, "working-directory:"); ok {
				j.workdir = scalar(v)
			}
			if v := shellIn(trimmed); v != "" {
				j.shell = v
			}
			continue
		}
		if section != "steps" {
			continue
		}
		if indent == 6 && strings.HasPrefix(trimmed, "- ") {
			j.steps = append(j.steps, step{keys: map[string]string{}, env: map[string]string{}})
			trimmed, indent, key = trimmed[2:], 8, ""
		}
		if len(j.steps) == 0 || indent < 8 {
			return lost(fmt.Sprintf("the steps of the job %q as a list indented by six spaces, and met %q", id, trimmed))
		}
		s := &j.steps[len(j.steps)-1]
		if indent > 8 {
			switch key {
			case "env":
				if m := yamlKey.FindStringSubmatch(trimmed); m != nil {
					s.env[m[1]] = scalar(m[2])
				}
			case "run":
				// A plain value that goes on on the next line.
				s.run += " " + trimmed
			}
			continue
		}
		m := yamlKey.FindStringSubmatch(trimmed)
		if m == nil {
			return lost(fmt.Sprintf("a key of a step in the job %q, and met %q", id, trimmed))
		}
		key = m[1]
		if key != "run" {
			s.keys[key] = scalar(m[2])
			continue
		}
		switch value := strings.TrimSpace(m[2]); value {
		case "|", "|-":
			// The script is every deeper line, comments and blank ones too.
			for i+1 < len(block) && (strings.TrimSpace(block[i+1]) == "" || indentOf(block[i+1]) > 8) {
				i++
				s.run += strings.TrimSpace(block[i]) + "\n"
			}
			key = ""
		default:
			if value == "" || strings.ContainsAny(value[:1], `>|"'`) {
				return lost(fmt.Sprintf("a run: of the job %q that is plain text or a | block, and met %q", id, value))
			}
			s.run = value
		}
	}
	if len(j.steps) == 0 {
		return lost(fmt.Sprintf("the steps of the job %q as a list under \"steps:\"", id))
	}
	return j, nil
}

// shellIn is the shell a line of a defaults: block sets, with its key, or "".
func shellIn(line string) string {
	if m := shellKey.FindStringSubmatch(line); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

// workflowShell is the shell the workflow's own defaults: sets, or "".
func workflowShell(ci string) string {
	in := false
	for _, line := range strings.Split(ci, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed[0] == '#' {
			continue
		}
		if indentOf(line) == 0 {
			in = defaultsKey.MatchString(line)
		}
		if v := shellIn(trimmed); in && v != "" {
			return v
		}
	}
	return ""
}

// scalar is a one-line YAML value without its quotes or a comment after it.
func scalar(v string) string {
	v = strings.TrimSpace(v)
	if len(v) > 1 && (v[0] == '"' || v[0] == '\'') {
		if end := strings.IndexByte(v[1:], v[0]); end >= 0 {
			return v[1 : end+1]
		}
	}
	if strings.HasPrefix(v, "#") {
		return ""
	}
	if at := strings.Index(v, " #"); at >= 0 {
		v = strings.TrimSpace(v[:at])
	}
	return v
}

// unsure says why a failure in a job of ci.yml wouldn't stop a pull request,
// or is empty. A job is skipped when one it needs is, so each of those is
// asked too, and what they need in turn. below holds the jobs that led here.
func unsure(ci string, j job, below ...string) string {
	if v, ok := j.keys["if"]; ok {
		return fmt.Sprintf("the job %q has if: %s", j.id, v)
	}
	if v, ok := j.keys["continue-on-error"]; ok && v != "false" {
		return fmt.Sprintf("the job %q has continue-on-error: %s", j.id, v)
	}
	below = append(below, j.id)
	for _, id := range j.needs {
		if slices.Contains(below, id) {
			return fmt.Sprintf("the job %q needs %q, which waits for it", j.id, id)
		}
		needed, err := readJob(ci, id)
		if err != nil {
			return fmt.Sprintf("the job %q needs %q, which can't be read: %v", j.id, id, err)
		}
		if why := unsure(ci, needed, below...); why != "" {
			return fmt.Sprintf("the job %q needs %q, and %s", j.id, id, why)
		}
	}
	return ""
}

// The step of ci.yml that runs this check.
const (
	ownStep    = "Window list"
	ownCommand = "go run ./core/tools/windowlist"
)

// unguarded says why no step of ci.yml surely runs this check, or is empty.
// The step has to be in a job that waits for no other, so that it still runs
// when the job holding the listed tests doesn't. This check can't notice its
// own step missing on a pull request, where it then doesn't run at all; its
// tests, which run in another job, read the same ci.yml and do. No shell
// may be set for the step, since one can be a command that drops the failure.
func unguarded(ci string) string {
	if v := workflowShell(ci); v != "" {
		return "the workflow's defaults have " + v
	}
	_, jobs, _ := strings.Cut("\n"+ci, "\njobs:\n")
	why := "no job whose steps can be read has a step of that name"
	for _, line := range strings.Split(jobs, "\n") {
		m := jobKey.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		j, err := readJob(ci, m[1])
		if err != nil {
			continue
		}
		for i, s := range j.steps {
			if s.keys["name"] != ownStep {
				continue
			}
			if why = j.unguardedAt(i); why == "" {
				return ""
			}
		}
	}
	return why
}

// unguardedAt says why the job's step i doesn't surely run this check.
func (j job) unguardedAt(i int) string {
	s := j.steps[i]
	for _, key := range []string{"needs", "if", "continue-on-error"} {
		if v, ok := j.keys[key]; ok {
			return strings.TrimSpace(fmt.Sprintf("its job %q has %s: %s", j.id, key, v))
		}
	}
	for _, key := range []string{"if", "continue-on-error", "working-directory", "shell"} {
		if v, ok := s.keys[key]; ok {
			return fmt.Sprintf("it has %s: %s", key, v)
		}
	}
	if j.workdir != "" {
		return fmt.Sprintf("its job %q runs its steps in %s", j.id, j.workdir)
	}
	if j.shell != "" {
		return fmt.Sprintf("the defaults of its job %q have %s", j.id, j.shell)
	}
	if strings.TrimSpace(s.run) != ownCommand {
		return fmt.Sprintf("it runs %q", strings.TrimSpace(s.run))
	}
	for _, before := range []string{"actions/checkout@", "actions/setup-go@"} {
		if !slices.ContainsFunc(j.steps[:i], func(s step) bool { return strings.HasPrefix(s.keys["uses"], before) }) {
			return fmt.Sprintf("no step before it in the job %q uses %s", j.id, strings.TrimSuffix(before, "@"))
		}
	}
	return ""
}

// counts reports whether a step always runs on Linux, in dir, and fails its
// job when it fails.
func (j job) counts(s step, dir string) bool {
	if v, ok := s.keys["if"]; ok && v != "runner.os == 'Linux'" {
		return false
	}
	if v, ok := s.keys["continue-on-error"]; ok && v != "false" {
		return false
	}
	wd, ok := s.keys["working-directory"]
	if !ok {
		wd = j.workdir
	}
	return path.Clean("./"+wd) == dir
}

// command is one simple command of a script: its words, without the
// variables it's given, and those.
type command struct {
	env   map[string]string
	words []string
}

// commands takes a script apart as far as finding a plain command needs:
// words, quotes, comments and what stands between commands. A command
// followed by ||, | or & is left out, since its failure doesn't count. A
// script handed to sh -c or bash -c is read too. An if, an exit or an &&
// isn't followed: a command they keep from running still reads as run, and so
// does one before an && whose failure the shell passes over.
func commands(script string) []command {
	var out []command
	var words []string
	var word strings.Builder
	inWord := false
	endWord := func() {
		if inWord {
			words = append(words, word.String())
		}
		word.Reset()
		inWord = false
	}
	endCommand := func(keep bool) {
		endWord()
		c := command{env: map[string]string{}}
		for len(words) > 0 {
			m := assign.FindStringSubmatch(words[0])
			if m == nil {
				break
			}
			c.env[m[1]] = m[2]
			words = words[1:]
		}
		c.words = words
		words = nil
		if !keep || len(c.words) == 0 {
			return
		}
		out = append(out, c)
		for i := 0; i+2 < len(c.words); i++ {
			if (c.words[i] == "sh" || c.words[i] == "bash") && c.words[i+1] == "-c" {
				out = append(out, commands(c.words[i+2])...)
			}
		}
	}
	script = strings.ReplaceAll(script, "\\\n", " ")
	for i := 0; i < len(script); i++ {
		switch c := script[i]; {
		case c == '\'' || c == '"':
			inWord = true
			for i++; i < len(script) && script[i] != c; i++ {
				if c == '"' && script[i] == '\\' && i+1 < len(script) {
					i++
				}
				word.WriteByte(script[i])
			}
		case c == ' ' || c == '\t':
			endWord()
		case c == '#' && !inWord:
			for i+1 < len(script) && script[i+1] != '\n' {
				i++
			}
		case c == '&' && (i > 0 && script[i-1] == '>' || i+1 < len(script) && script[i+1] == '>'):
			// A redirect, as in 2>&1.
			inWord = true
			word.WriteByte(c)
		case c == '&' && i+1 < len(script) && script[i+1] == '&':
			endCommand(true)
			i++
		case c == '&' || c == '|':
			endCommand(false)
			if i+1 < len(script) && script[i+1] == '|' {
				i++
			}
		case c == '\n' || c == ';':
			endCommand(true)
		default:
			inWord = true
			word.WriteByte(c)
		}
	}
	endCommand(true)
	return out
}

// goTest is one go test command of the core job, with what its step sets.
type goTest struct {
	env      map[string]string
	packages []string
	run      *regexp.Regexp // nil runs every test
	tags     []string
}

// readGoTest reads a go test command. ok is false for any other command, and
// for a go test with a flag not known here, which might not run the tests.
func readGoTest(c command) (goTest, bool) {
	if len(c.words) < 2 || c.words[0] != "go" || c.words[1] != "test" {
		return goTest{}, false
	}
	g := goTest{env: c.env}
	for i := 2; i < len(c.words); i++ {
		w := c.words[i]
		if !strings.HasPrefix(w, "-") {
			g.packages = append(g.packages, w)
			continue
		}
		name, value, has := strings.Cut(strings.TrimLeft(w, "-"), "=")
		switch name {
		case "v":
			continue
		case "race":
			g.tags = append(g.tags, "race")
			continue
		case "run", "count", "p", "timeout":
		default:
			return goTest{}, false
		}
		if !has {
			if i++; i == len(c.words) {
				return goTest{}, false
			}
			value = c.words[i]
		}
		switch name {
		case "count":
			if value == "0" {
				return goTest{}, false
			}
		case "run":
			// Past a slash the pattern picks subtests, so a test it matches
			// may run in part only.
			re, err := regexp.Compile(value)
			if err != nil || strings.Contains(value, "/") {
				return goTest{}, false
			}
			g.run = re
		}
	}
	return g, true
}

// covers reports whether the command's packages include the folder dir.
func (g goTest) covers(dir string) bool {
	for _, p := range g.packages {
		base, all := strings.CutSuffix(path.Clean(p), "...")
		base = strings.TrimSuffix(base, "/")
		if all && base == "" {
			base = "."
		}
		if base == dir {
			return true
		}
		if !all || (base != "." && !strings.HasPrefix(dir, base+"/")) {
			continue
		}
		// ./... walks into none of these.
		if !slices.ContainsFunc(strings.Split(dir, "/"), func(s string) bool {
			return s == "testdata" || s == "vendor" || s[0] == '_' || s[0] == '.'
		}) {
			return true
		}
	}
	return false
}

// npmRun is one step that runs an npm script, by the variables it's given.
type npmRun struct {
	script string
	env    map[string]string
}

// ci is what ci.yml and the two package.json files say runs.
type ci struct {
	core, ui, desktop job
	goTests           []goTest
	uiRuns            []npmRun
	desktopRuns       []npmRun
	uiScripts         map[string]string
	desktopScripts    map[string]string
	unguarded         string // why no step surely runs this check; see unguarded
}

func readCI(read func(string) (string, error)) (ci, []fault) {
	var c ci
	var faults []fault
	text, err := read(ciFile)
	if err != nil {
		return c, []fault{{0, err.Error()}}
	}
	for _, want := range []struct {
		id string
		to *job
	}{{"core", &c.core}, {"ui", &c.ui}, {"desktop", &c.desktop}} {
		if *want.to, err = readJob(text, want.id); err != nil {
			faults = append(faults, fault{0, ciFile + ": " + err.Error()})
			continue
		}
		want.to.unsure = unsure(text, *want.to)
	}
	c.unguarded = unguarded(text)
	for _, want := range []struct {
		file string
		to   *map[string]string
	}{{"ui/package.json", &c.uiScripts}, {"desktop/package.json", &c.desktopScripts}} {
		text, err := read(want.file)
		if err != nil {
			faults = append(faults, fault{0, err.Error()})
			continue
		}
		var doc struct {
			Scripts map[string]string `json:"scripts"`
		}
		if err := json.Unmarshal([]byte(text), &doc); err != nil || len(doc.Scripts) == 0 {
			faults = append(faults, fault{0, want.file + `: it doesn't have the shape expected: looked for an object "scripts" of strings`})
			continue
		}
		*want.to = doc.Scripts
	}
	for _, s := range c.core.steps {
		if !c.core.counts(s, ".") {
			continue
		}
		for _, cmd := range commands(s.run) {
			if g, ok := readGoTest(cmd); ok {
				g.env = both(s.env, cmd.env)
				c.goTests = append(c.goTests, g)
			}
		}
	}
	c.uiRuns = npmRuns(c.ui, "ui")
	c.desktopRuns = npmRuns(c.desktop, "desktop")
	return c, faults
}

func npmRuns(j job, dir string) []npmRun {
	var out []npmRun
	for _, s := range j.steps {
		if !j.counts(s, dir) {
			continue
		}
		for _, cmd := range commands(s.run) {
			w := cmd.words
			switch {
			case len(w) == 2 && w[0] == "npm" && w[1] == "test":
				out = append(out, npmRun{"test", both(s.env, cmd.env)})
			case len(w) == 3 && w[0] == "npm" && w[1] == "run":
				out = append(out, npmRun{w[2], both(s.env, cmd.env)})
			}
		}
	}
	return out
}

func both(a, b map[string]string) map[string]string {
	out := map[string]string{}
	for _, m := range []map[string]string{a, b} {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

// notCounted ends each message about a step that wasn't found: the step may
// be there and be passed over, for its command (see commands) or its keys
// (see counts).
const notCounted = "a command that is piped, sent to the background or followed by || doesn't count, " +
	"nor does a step with continue-on-error, an if: other than runner.os == 'Linux', or a working-directory other than its folder's"

// check says why no step of ci.yml runs the test, or is empty when one does.
// skipped says that steps run it and it's skipped in each.
func (c ci) check(file, name, src string, needs []string) (why string, skipped bool) {
	var j job
	var envs []map[string]string
	looked := ""
	dir, base := path.Split(file)
	dir = strings.TrimSuffix(dir, "/")
	switch {
	case strings.HasPrefix(file, "core/"):
		j = c.core
		looked = fmt.Sprintf("a go test in the job %q whose packages hold ./%s, whose -run pattern, if it has one, matches, and whose other flags are among -v, -race, -count, -p and -timeout, and a test file built on Linux", j.id, dir)
		if !strings.HasSuffix(base, "_test.go") {
			return "no step runs it: go test reads only files ending _test.go", false
		}
		for _, g := range c.goTests {
			if g.covers(dir) && (g.run == nil || g.run.MatchString(name)) && builtOnLinux(dir, base, src, g.tags) {
				envs = append(envs, g.env)
			}
		}
	case strings.HasPrefix(file, "ui/test/"):
		j = c.ui
		looked = fmt.Sprintf("npm test in the job %q, which runs the files of ui/test/ itself ending .test.ts or .test.tsx", j.id)
		// This mirrors ui/scripts/test.mjs, which picks the files it runs by the
		// same two endings, from ui/test itself and not its folders. Change both
		// together.
		pageTest := strings.HasSuffix(base, ".test.ts") || strings.HasSuffix(base, ".test.tsx")
		if dir != "ui/test" || !pageTest || !runsFile(c.uiScripts["test"], "scripts/test.mjs") {
			break
		}
		for _, r := range c.uiRuns {
			if r.script == "test" {
				envs = append(envs, r.env)
			}
		}
	default:
		j = c.desktop
		looked = fmt.Sprintf("its file in the \"test\" or \"test:installed\" script of desktop/package.json, and that script run in the job %q", j.id)
		for _, r := range c.desktopRuns {
			if (r.script == "test" || r.script == "test:installed") && runsFile(c.desktopScripts[r.script], strings.TrimPrefix(file, "desktop/")) {
				envs = append(envs, r.env)
			}
		}
	}
	if j.unsure != "" {
		return "no step surely runs it: " + j.unsure, false
	}
	if len(envs) == 0 {
		return "no step of " + ciFile + " runs it: looked for " + looked + "; " + notCounted, false
	}
	for _, env := range envs {
		if !slices.ContainsFunc(needs, func(n string) bool { return env[n] == "" }) {
			return "", false
		}
	}
	return fmt.Sprintf("the test is skipped in every step that runs it: it needs %s set on the step's run: line or under its env: key; looked for %s; %s", strings.Join(needs, " and "), looked, notCounted), true
}

// runsFile reports whether a package.json script has a command, one whose
// failure counts, that names the file and picks no tests by name.
func runsFile(script, file string) bool {
	return slices.ContainsFunc(commands(script), func(c command) bool {
		return slices.Contains(c.words, file) && !slices.ContainsFunc(c.words, func(w string) bool {
			return strings.HasPrefix(w, "--test-name-pattern") || strings.HasPrefix(w, "--test-skip-pattern") || w == "--test-only"
		})
	})
}
