// Command fakeniwa stands in for niwa in tests. Run as `fakeniwa --version`
// it logs the run and prints version.txt from beside its executable or, when
// that file is missing, "niwa version" and the lowest version bunki-core
// takes, and exits 0; it reads none of the files below, so a slow or failing
// one is set through the fixture's RunProbe trouble. Every run appends one
// JSON line holding its arguments, environment, working directory, process
// id and start time to calls.log beside its executable. Any run but
// `--version` then waits the number of seconds in sleep.txt when that file is
// there, prints stdout.txt and stderr.txt from beside it to standard output and standard error, and exits with the
// code in exit.txt (0 when that file is missing). A missing stdout.txt or
// stderr.txt prints nothing. For subcommand <sub>, the first argument,
// <sub>.sleep.txt, <sub>.stdout.txt, <sub>.stderr.txt and <sub>.exit.txt are
// used instead when present, and when the last argument is a plain lowercase
// word <last>, <sub>.<last>.stdout.txt and the others come before those;
// after those, when the second argument is a plain lowercase word <second>,
// <sub>.<second>.stdout.txt and the others come next. Given
// `--environment -`, it reads its standard input and logs it as stdin. An
// `authority check` without --session or -C exits 2 and says which is missing,
// as niwa does; with both it answers from authority.check.stdout.txt.
//
// Built under the name koto, it stands in for koto: it logs to
// koto-calls.log instead of calls.log, and answers from the same files.
// Once its answer is printed, just before it exits, it appends a second
// line, {"pid":<its id>,"end":<time>}, so a test can tell how long each
// koto run took and which ran at once. A run killed before it answered,
// as one cut at bunki-core's time limit is, logs no end.
// When KOTO_SESSION_BACKEND is cloud in its environment and a
// cloud.sleep.txt is beside it, it first waits the seconds written there,
// as koto 0.51.0's cloud backend does while it lists the whole bucket.
//
// As koto, a run whose arguments hold --steps answers the steps listing:
// when steps.stdout.txt is beside it, from steps.stdout.txt,
// steps.stderr.txt, steps.exit.txt, steps.sleep.txt and
// steps.ignore-term.txt only, with the meanings the plain files have
// (cloud.sleep.txt still applies); without it, it refuses the flag as koto
// 0.51.0 does, at once, after logging the call and before any wait or other
// file: exit 2, a usage text on standard error and nothing on standard
// output. The fake niwa never reads its arguments this way.
//
// As koto, a `decisions open ...` run answers the needs read from
// needs.stdout.txt, needs.stderr.txt, needs.exit.txt, needs.sleep.txt and
// needs.ignore-term.txt only, with the meanings the plain files have
// (cloud.sleep.txt still applies); a missing needs.stdout.txt prints
// nothing, never the plain stdout.txt meant for the session listing. When
// a folder needs-at/<anchor> is beside it, <anchor> being the value after
// --at, the run answers from stdout.txt, stderr.txt, exit.txt, sleep.txt
// and ignore-term.txt in that folder instead, so each tree can have an
// answer of its own.
//
// As koto, a `decisions content ...` run answers the content read the same
// way, from content.stdout.txt and the other content.-prefixed files, or, when
// a folder content-at/<key> is beside it, from the plain files in that folder,
// <key> being the last argument, a need's identity, with its slash written as
// a plus sign. With no stdout.txt and no exit.txt there it refuses as koto does
// a need it holds no content for: exit 2 and {"code":"decision_not_found"} on standard
// output, after any sleep.txt wait.
//
// As koto, a `decisions history ...` run answers what stands on a question from
// history.stdout.txt and the other history.-prefixed files, and a `decisions
// answer ...` run answers from the answer.-prefixed ones, never from the plain
// files meant for the session listing. With no answer.exit.txt an answer exits 0,
// as koto does once it's recorded; the history read doesn't change with it.
//
// As koto, a `wait show ...` run answers the wait read the same way, from
// wait.stdout.txt, wait.stderr.txt, wait.exit.txt, wait.sleep.txt and
// wait.ignore-term.txt only, or, when a folder wait-at/<value> is beside it,
// from the plain files in that folder, so each session can have a wait of
// its own. <value> is the argument after --harness-session for the harness
// form, `wait show --harness-session <id> --format v1`, and the koto name
// itself for the by-name form, `wait show <name> --format v1`: both forms
// read the same files, as koto answers both in one shape, so a raiser's
// answer is set the way a harness session's is (fixture.SetRaiserWaitAt).
//
// As koto, a `session mode get <id>` run answers the mode read the same
// way, from mode.stdout.txt, mode.stderr.txt, mode.exit.txt, mode.sleep.txt
// and mode.ignore-term.txt only, or, when a folder mode-at/<id> is beside
// it, <id> being the argument after get, from the plain files in that
// folder. A missing mode.stdout.txt prints nothing.
// As koto, a `session mode launch ...` run answers the auto launch from
// launch.stdout.txt, launch.stderr.txt, launch.exit.txt, launch.sleep.txt
// and launch.ignore-term.txt only, never from the session.mode. files the
// lease's take and release answer from; a missing launch.stdout.txt prints
// nothing.
//
// As niwa, a dispatch is answered from the dispatch. files whatever its
// flags, so a dispatch without --interactive gets the same answer as one
// with it.
//
// A sleep.txt holds seconds, whole or with a fraction (0.5); cloud.sleep.txt
// holds whole seconds.
//
// When a pauses.txt is found the same way (workspace.make.pauses.txt for
// `workspace make ...`), standard output is replayed one line at a time: it
// waits the i-th Go duration listed there before the i-th line, the last
// duration repeating, and after each line appends {"line":i,"at":<time>} to
// stream.log beside the executable, the time taken just before the line was
// printed.
//
// When an ignore-term.txt is found the same way, it ignores SIGTERM, as a
// niwa stuck in a clone might, so only a SIGKILL ends it; it does so before
// any sleep.txt wait.
//
// `lineage` is answered by the folder it's run in, as niwa's is. Any form
// but exactly `lineage list --json` exits 2 and prints nothing. Otherwise
// sleep.txt, stdout.txt, stderr.txt, exit.txt and ignore-term.txt are read
// from lineage/<key> beside the executable and from nowhere else, <key>
// being the first 16 hex characters of the SHA-256 of the working directory
// with its symlinks resolved. With no such folder it exits 2 and prints
// nothing, as a niwa without the command does.
//
// Each logged run carries its kind: listing, probe, lineage, workspaces,
// make, retry, dispatch, retask or cleanup for niwa; steps, needs, content, wait,
// history, answer, mode, lease, release or launch for koto; other for anything else. When
// trouble/<kind>.json is beside the executable, or trouble/all.json, the run
// does what it says (see trouble) right after it's logged, before any file
// above is looked at.
//
// As koto, a mode answer in koto's v1 shape is printed with read_at set to
// the time it's printed at (see stampReadAt).
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// wordRe is the shape of a last argument that picks its own files.
var wordRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func main() {
	exe, err := os.Executable()
	if err != nil {
		fail(err)
	}
	dir := filepath.Dir(exe)

	cwd, err := os.Getwd()
	if err != nil {
		fail(err)
	}
	stdin := ""
	if i := slices.Index(os.Args, "--environment"); i > 0 && i+1 < len(os.Args) && os.Args[i+1] == "-" {
		in, err := io.ReadAll(os.Stdin)
		if err != nil {
			fail(err)
		}
		stdin = string(in)
	}
	logName, kind := "calls.log", niwaKind(os.Args[1:])
	if filepath.Base(exe) == "koto" {
		logName, kind = "koto-calls.log", kotoKind(os.Args[1:])
	}
	call, err := json.Marshal(struct {
		Args  []string  `json:"args"`
		Kind  string    `json:"kind"`
		Env   []string  `json:"env"`
		Dir   string    `json:"dir"`
		Stdin string    `json:"stdin,omitempty"`
		Pid   int       `json:"pid"`
		At    time.Time `json:"at"`
	}{os.Args[1:], kind, os.Environ(), cwd, stdin, os.Getpid(), time.Now()})
	if err != nil {
		fail(err)
	}
	appendLine(filepath.Join(dir, logName), call)
	if code, ended := meetTrouble(dir, kind); ended {
		if logName == "koto-calls.log" {
			logEnd(filepath.Join(dir, logName))
		}
		os.Exit(code)
	}

	if kind == "probe" {
		if out, err := os.ReadFile(filepath.Join(dir, "version.txt")); err == nil {
			fmt.Print(string(out))
		} else {
			fmt.Println("niwa version " + niwarun.MinimumVersion)
		}
		return
	}

	sub := ""
	if len(os.Args) > 1 {
		sub = filepath.Base(os.Args[1])
	}
	last := ""
	if len(os.Args) > 2 && wordRe.MatchString(os.Args[len(os.Args)-1]) {
		last = os.Args[len(os.Args)-1]
	}
	second := ""
	if len(os.Args) > 2 && wordRe.MatchString(os.Args[2]) {
		second = os.Args[2]
	}
	file := func(name string) string {
		if sub != "" && last != "" {
			own := filepath.Join(dir, sub+"."+last+"."+name)
			if _, err := os.Stat(own); err == nil {
				return own
			}
		}
		if sub != "" && second != "" {
			own := filepath.Join(dir, sub+"."+second+"."+name)
			if _, err := os.Stat(own); err == nil {
				return own
			}
		}
		if sub != "" {
			own := filepath.Join(dir, sub+"."+name)
			if _, err := os.Stat(own); err == nil {
				return own
			}
		}
		return filepath.Join(dir, name)
	}
	if logName == "calls.log" && sub == "authority" && second == "check" {
		// niwa takes the session and the folder it's asked about from these
		// two flags alone, and refuses a call without either.
		for _, flag := range []string{"--session", "-C"} {
			if i := slices.Index(os.Args, flag); i < 0 || i+1 >= len(os.Args) || os.Args[i+1] == "" {
				fmt.Fprintf(os.Stderr, "%s is required\n", flag)
				os.Exit(2)
			}
		}
	}
	if sub == "lineage" {
		// niwa's lineage listing answers for the workspace it's run in, so
		// its files are picked by the working directory and by nothing else.
		if !slices.Equal(os.Args[2:], []string{"list", "--json"}) {
			os.Exit(2)
		}
		own := lineageDir(dir, cwd)
		if _, err := os.Stat(own); err != nil {
			os.Exit(2)
		}
		file = func(name string) string { return filepath.Join(own, name) }
	}

	if logName == "koto-calls.log" && slices.Contains(os.Args[1:], "--steps") {
		if _, err := os.Stat(filepath.Join(dir, "steps.stdout.txt")); err != nil {
			refuseSteps()
		}
		file = func(name string) string { return filepath.Join(dir, "steps."+name) }
	}
	if logName == "koto-calls.log" && sub == "decisions" && second == "open" {
		file = func(name string) string { return filepath.Join(dir, "needs."+name) }
		if i := slices.Index(os.Args, "--at"); i > 0 && i+1 < len(os.Args) && os.Args[i+1] == filepath.Base(os.Args[i+1]) && !strings.HasPrefix(os.Args[i+1], ".") {
			own := filepath.Join(dir, "needs-at", os.Args[i+1])
			if info, err := os.Stat(own); err == nil && info.IsDir() {
				file = func(name string) string { return filepath.Join(own, name) }
			}
		}
	}

	if kind == "content" {
		file = func(name string) string { return filepath.Join(dir, "content."+name) }
		key := strings.ReplaceAll(os.Args[len(os.Args)-1], "/", "+")
		if !strings.HasPrefix(key, ".") {
			own := filepath.Join(dir, "content-at", key)
			if info, err := os.Stat(own); err == nil && info.IsDir() {
				file = func(name string) string { return filepath.Join(own, name) }
			}
		}
	}

	if kind == "history" || kind == "answer" {
		file = func(name string) string { return filepath.Join(dir, kind+"."+name) }
	}

	if logName == "koto-calls.log" && sub == "wait" && second == "show" {
		file = func(name string) string { return filepath.Join(dir, "wait."+name) }
		value := ""
		if i := slices.Index(os.Args, "--harness-session"); i > 0 && i+1 < len(os.Args) {
			value = os.Args[i+1]
		} else if len(os.Args) > 3 && !strings.HasPrefix(os.Args[3], "-") {
			value = os.Args[3]
		}
		if value != "" && value == filepath.Base(value) && !strings.HasPrefix(value, ".") {
			own := filepath.Join(dir, "wait-at", value)
			if info, err := os.Stat(own); err == nil && info.IsDir() {
				file = func(name string) string { return filepath.Join(own, name) }
			}
		}
	}

	if logName == "koto-calls.log" && sub == "session" && second == "mode" && len(os.Args) > 3 && os.Args[3] == "get" {
		file = func(name string) string { return filepath.Join(dir, "mode."+name) }
		if len(os.Args) > 4 && os.Args[4] == filepath.Base(os.Args[4]) && !strings.HasPrefix(os.Args[4], ".") {
			own := filepath.Join(dir, "mode-at", os.Args[4])
			if info, err := os.Stat(own); err == nil && info.IsDir() {
				file = func(name string) string { return filepath.Join(own, name) }
			}
		}
	}

	if logName == "koto-calls.log" && sub == "session" && second == "mode" && len(os.Args) > 3 && os.Args[3] == "launch" {
		file = func(name string) string { return filepath.Join(dir, "launch."+name) }
	}

	if _, err := os.Stat(file("ignore-term.txt")); err == nil {
		signal.Ignore(syscall.SIGTERM)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "cloud.sleep.txt")); err == nil && logName == "koto-calls.log" && os.Getenv("KOTO_SESSION_BACKEND") == "cloud" {
		secs, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil {
			fail(err)
		}
		time.Sleep(time.Duration(secs) * time.Second)
	}
	if b, err := os.ReadFile(file("sleep.txt")); err == nil {
		secs, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
		if err != nil {
			fail(err)
		}
		time.Sleep(time.Duration(secs * float64(time.Second)))
	}

	out, err := os.ReadFile(file("stdout.txt"))
	if err != nil && !os.IsNotExist(err) {
		fail(err)
	}
	if _, set := os.Stat(file("exit.txt")); err != nil && set != nil && kind == "content" {
		fmt.Println(`{"code":"decision_not_found","message":"no content for that need"}`)
		logEnd(filepath.Join(dir, logName))
		os.Exit(2)
	}
	if logName == "koto-calls.log" && slices.Contains(modeKinds, kind) {
		out = stampReadAt(out, time.Now())
	}
	if pauses, err := os.ReadFile(file("pauses.txt")); err == nil {
		replay(out, pauses, filepath.Join(dir, "stream.log"))
	} else if _, err := os.Stdout.Write(out); err != nil {
		fail(err)
	}
	errOut, err := os.ReadFile(file("stderr.txt"))
	if err != nil && !os.IsNotExist(err) {
		fail(err)
	}
	if _, err := os.Stderr.Write(errOut); err != nil {
		fail(err)
	}

	code := 0
	if b, err := os.ReadFile(file("exit.txt")); err == nil {
		if code, err = strconv.Atoi(strings.TrimSpace(string(b))); err != nil {
			fail(err)
		}
	}
	if logName == "koto-calls.log" {
		logEnd(filepath.Join(dir, logName))
	}
	os.Exit(code)
}

// niwaKind and kotoKind name what a run asks for, by its arguments: the kind
// it's logged under and the name its trouble is set by. The fixture package's
// Run constants are these names.
func niwaKind(args []string) string {
	switch {
	case slices.Equal(args, []string{"--version"}):
		return "probe"
	case startsWith(args, "sessions"):
		return "listing"
	case startsWith(args, "workspace", "list"):
		return "workspaces"
	case startsWith(args, "workspace", "make"):
		return "make"
	case startsWith(args, "workspace", "retry"):
		return "retry"
	case startsWith(args, "lineage"), startsWith(args, "dispatch"), startsWith(args, "retask"), startsWith(args, "cleanup"):
		return args[0]
	}
	return "other"
}

// kotoKind: see niwaKind.
func kotoKind(args []string) string {
	switch {
	case startsWith(args, "session", "list"):
		return "steps"
	case startsWith(args, "decisions", "open"):
		return "needs"
	case startsWith(args, "decisions", "content"):
		return "content"
	case startsWith(args, "decisions", "history"):
		return "history"
	case startsWith(args, "decisions", "answer"):
		return "answer"
	case startsWith(args, "wait", "show"):
		return "wait"
	case startsWith(args, "session", "mode", "get"):
		return "mode"
	case startsWith(args, "session", "mode", "lease"):
		if slices.Contains(args, "--release") {
			return "release"
		}
		return "lease"
	case startsWith(args, "session", "mode", "launch"):
		return "launch"
	}
	return "other"
}

// startsWith reports whether args begins with words.
func startsWith(args []string, words ...string) bool {
	return len(args) >= len(words) && slices.Equal(args[:len(words)], words)
}

// modeKinds are koto's runs that answer with a session's mode.
var modeKinds = []string{"mode", "lease", "release", "launch"}

// trouble is what fixture.Trouble writes in trouble/<kind>.json.
type trouble struct {
	Hang       bool          `json:"hang"`
	Late       time.Duration `json:"late"`
	Fail       bool          `json:"fail"`
	Unreadable bool          `json:"unreadable"`
}

// hangPoll is how often a hung run looks whether its trouble was taken away.
const hangPoll = 10 * time.Millisecond

// meetTrouble does what the trouble set for a run of kind says: the file of
// that kind, or else the one for every run. It reports the code to exit with
// and true when the run ends there, having printed all it will. With no
// trouble set, or once a hang or a late answer is over, the run answers as
// it would have.
func meetTrouble(dir, kind string) (int, bool) {
	read := func() (trouble, bool) {
		for _, name := range []string{kind, "all"} {
			b, err := os.ReadFile(filepath.Join(dir, "trouble", name+".json"))
			if os.IsNotExist(err) {
				continue
			}
			var t trouble
			if err != nil {
				fail(err)
			}
			if err := json.Unmarshal(b, &t); err != nil {
				fail(err)
			}
			return t, true
		}
		return trouble{}, false
	}
	t, set := read()
	// Polling lets a test end a hang by changing the trouble, and ends a run
	// nobody killed once the fixture's folder is gone.
	for set && t.Hang {
		time.Sleep(hangPoll)
		t, set = read()
	}
	time.Sleep(t.Late)
	switch {
	case t.Fail:
		fmt.Fprintln(os.Stderr, "error: the fixture has this run fail")
		return 1, true
	case t.Unreadable:
		fmt.Println(`{"v":1,"cut off`)
		return 0, true
	}
	return 0, false
}

// stampReadAt gives a mode answer in koto's v1 shape the time it's printed
// at, in read_at, as koto does for a read, a lease, a release and a launch.
// Anything else is printed as it was set: an answer that isn't an object, or
// one with no "v":1, which koto never writes and a test compares whole.
func stampReadAt(out []byte, now time.Time) []byte {
	var answer map[string]json.RawMessage
	if json.Unmarshal(out, &answer) != nil || string(answer["v"]) != "1" {
		return out
	}
	answer["read_at"] = json.RawMessage(now.UTC().Format(`"2006-01-02T15:04:05.000Z"`))
	stamped, err := json.Marshal(answer)
	if err != nil {
		fail(err)
	}
	return append(stamped, '\n')
}

// logEnd appends this run's end line to the log at path: its process id
// and the time now.
func logEnd(path string) {
	end, err := json.Marshal(struct {
		Pid int       `json:"pid"`
		End time.Time `json:"end"`
	}{os.Getpid(), time.Now()})
	if err != nil {
		fail(err)
	}
	appendLine(path, end)
}

// appendLine appends line and a newline to the log at path, holding a lock on
// the log until both are there: a reader can see the first part of a long line
// before the rest, and tells by the lock whether the rest is still to come.
func appendLine(path string, line []byte) {
	log, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		fail(err)
	}
	if err := syscall.Flock(int(log.Fd()), syscall.LOCK_EX); err != nil {
		fail(err)
	}
	if _, err := log.Write(append(line, '\n')); err != nil {
		fail(err)
	}
	if err := log.Close(); err != nil {
		fail(err)
	}
}

// lineageDir is the folder holding the lineage answer for a run in cwd:
// lineage/<key> beside the executable, the key being the first 16 hex
// characters of the SHA-256 of cwd with its symlinks resolved. The fixture
// package's LineageDir computes the same path.
func lineageDir(dir, cwd string) string {
	if resolved, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = resolved
	}
	sum := sha256.Sum256([]byte(cwd))
	return filepath.Join(dir, "lineage", hex.EncodeToString(sum[:8]))
}

// replay prints out line by line, waiting the listed pause before each, and
// logs for each line the time just before it was printed, so nothing can have
// read the line before that time.
func replay(out, pauses []byte, logPath string) {
	var waits []time.Duration
	for _, f := range strings.Fields(string(pauses)) {
		d, err := time.ParseDuration(f)
		if err != nil {
			fail(err)
		}
		waits = append(waits, d)
	}
	lines := strings.SplitAfter(string(out), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, line := range lines {
		if len(waits) > 0 {
			time.Sleep(waits[min(i, len(waits)-1)])
		}
		at := time.Now()
		if _, err := os.Stdout.WriteString(line); err != nil {
			fail(err)
		}
		entry, err := json.Marshal(struct {
			Line int       `json:"line"`
			At   time.Time `json:"at"`
		}{i, at})
		if err != nil {
			fail(err)
		}
		appendLine(logPath, entry)
	}
}

// stepsUsage is what koto 0.51.0, which has no --steps, prints on standard
// error when it's given the flag.
const stepsUsage = `error: unexpected argument '--steps' found

Usage: koto session list [OPTIONS]

For more information, try '--help'.
`

// refuseSteps answers as koto 0.51.0 does to --steps: the usage text on
// standard error, nothing on standard output, exit 2.
func refuseSteps() {
	if _, err := os.Stderr.WriteString(stepsUsage); err != nil {
		fail(err)
	}
	os.Exit(2)
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "fakeniwa: %v\n", err)
	os.Exit(70)
}
