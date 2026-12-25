// Command fakeniwa stands in for niwa in tests. Run as `fakeniwa --version`
// it prints "niwa 0.49.0", the lowest version the desktop app accepts, and
// exits 0 without logging, so the app's toolkit check adds no line to
// calls.log for tests that count niwa runs to see. Any other run appends one
// JSON line holding its arguments, environment, working directory, process
// id and start time to calls.log beside its executable, waits the number of
// seconds in sleep.txt when that file is there, prints stdout.txt and stderr.txt
// from beside it to standard output and standard error, and exits with the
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
// stream.log beside the executable, so a test knows when each line was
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
)

// wordRe is the shape of a last argument that picks its own files.
var wordRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("niwa 0.49.0")
		return
	}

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
	call, err := json.Marshal(struct {
		Args  []string  `json:"args"`
		Env   []string  `json:"env"`
		Dir   string    `json:"dir"`
		Stdin string    `json:"stdin,omitempty"`
		Pid   int       `json:"pid"`
		At    time.Time `json:"at"`
	}{os.Args[1:], os.Environ(), cwd, stdin, os.Getpid(), time.Now()})
	if err != nil {
		fail(err)
	}
	logName := "calls.log"
	if filepath.Base(exe) == "koto" {
		logName = "koto-calls.log"
	}
	log, err := os.OpenFile(filepath.Join(dir, logName), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		fail(err)
	}
	if _, err := log.Write(append(call, '\n')); err != nil {
		fail(err)
	}
	if err := log.Close(); err != nil {
		fail(err)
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
	log, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		fail(err)
	}
	if _, err := log.Write(append(end, '\n')); err != nil {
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
// logs when each line was printed.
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
		if _, err := os.Stdout.WriteString(line); err != nil {
			fail(err)
		}
		entry, err := json.Marshal(struct {
			Line int       `json:"line"`
			At   time.Time `json:"at"`
		}{i, time.Now()})
		if err != nil {
			fail(err)
		}
		log, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
		if err != nil {
			fail(err)
		}
		if _, err := log.Write(append(entry, '\n')); err != nil {
			fail(err)
		}
		if err := log.Close(); err != nil {
			fail(err)
		}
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
