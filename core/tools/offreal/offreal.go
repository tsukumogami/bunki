// Package offreal keeps a package's Go tests off the machine they run on: off
// its own niwa, claude and koto, and off the home folder of whoever runs them.
// Every test package runs its tests through Run, from TestMain:
//
//	func TestMain(m *testing.M) { os.Exit(offreal.Run(m.Run)) }
//
// Run gives the process a decoy home folder, Claude folder and XDG folders, and
// a PATH without the machine's three programs, before any test runs. So a test
// that forgets to bring its own reaches a decoy, never the real thing. Run then
// fails the package when a decoy was reached, so the test gets fixed.
//
// Run also clears the settings the shell had for koto, niwa and AWS, every
// KOTO_*, NIWA_* and AWS_* variable, and the two markers that have niwarun's
// test binary play another part, BUNKI_PARENT_DEATH_NIWA and
// BUNKI_LATE_KILL_NIWA. It clears no other variable. GITHUB_ACTIONS and
// BUNKI_TEST_SUDO have to stay: they decide whether appdata's test may use
// sudo, and without GITHUB_ACTIONS, CI would skip that part unnoticed.
//
// What it can't see is listed in docs/notes/core-tests.md.
package offreal

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"time"
)

// programs are the ones a test must bring itself.
var programs = []string{"niwa", "claude", "koto"}

// homeFolders are the folders those programs keep in a home folder.
var homeFolders = []string{".claude", ".niwa", ".koto"}

// A variable is cleared when its name starts with one of settingPrefixes or is
// one of markers, which tell a restarted test binary of niwarun what to play.
var (
	settingPrefixes = []string{"KOTO_", "NIWA_", "AWS_"}
	markers         = []string{"BUNKI_PARENT_DEATH_NIWA", "BUNKI_LATE_KILL_NIWA"}
)

// Run runs tests, normally m.Run, with the decoys in place, and returns the
// exit code: tests' own, or 1 when a test reached a decoy. The environment isn't
// put back, though the decoys are gone by then, so a package's own set-up and
// clean-up belong inside tests, and nothing but os.Exit after Run.
//
// A test binary that a guarded test starts again with the same HOME and PATH
// keeps the decoys and the variables it was given, and the outer run reports
// for both.
func Run(tests func() int) int {
	if guarded() {
		return tests()
	}
	d, err := setUp()
	if d != nil {
		defer func() { _ = os.RemoveAll(d.dir) }()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "offreal: no test was run, since the machine's own programs and home folder can't be kept out: %v\n", err)
		return 1
	}
	code := tests()
	reached, err := d.reached()
	if err != nil {
		fmt.Fprintf(os.Stderr, "offreal: can't tell whether a test reached the machine's own programs or home folder: %v\n", err)
		return 1
	}
	if len(reached) == 0 {
		return code
	}
	fmt.Fprintln(os.Stderr, "offreal: FAIL: a test in this package reached for something of the machine's own, and got a decoy:")
	for _, r := range reached {
		fmt.Fprintf(os.Stderr, "offreal:   %s\n", r)
	}
	fmt.Fprintln(os.Stderr, "offreal: have the test bring its own (t.Setenv of PATH, HOME and CLAUDE_CONFIG_DIR); -run with one test at a time finds which it was")
	return 1
}

// decoys is what one run put in place, all under dir.
type decoys struct {
	dir   string
	log   string // each run of a trap program, one per line
	marks []mark
}

// mark is a decoy whose access time tells whether anything went through it.
type mark struct {
	path   string // the link or folder itself
	name   string // what a person would call it
	before time.Time
}

const (
	homeName = "home"
	trapName = "bin"
	logName  = "called"
)

// guarded says whether this process already has the decoys of the test that
// started it.
func guarded() bool {
	dir := filepath.Dir(os.Getenv("HOME"))
	path := filepath.SplitList(os.Getenv("PATH"))
	if len(path) == 0 || path[0] != filepath.Join(dir, trapName) || os.Getenv("HOME") != filepath.Join(dir, homeName) {
		return false
	}
	_, err := os.Lstat(filepath.Join(dir, logName))
	return err == nil
}

// clearSettings unsets the inherited settings and markers.
func clearSettings() error {
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		starts := func(prefix string) bool { return strings.HasPrefix(name, prefix) }
		if !slices.ContainsFunc(settingPrefixes, starts) && !slices.Contains(markers, name) {
			continue
		}
		if err := os.Unsetenv(name); err != nil {
			return err
		}
	}
	return nil
}

// setUp clears the inherited settings, makes the decoys and points the
// environment at them. It returns the decoys made so far beside an error, for
// the caller to remove.
func setUp() (*decoys, error) {
	if err := clearSettings(); err != nil {
		return nil, err
	}
	// The Go tool runs in some tests, and its caches stay where they are, or
	// every build would start from nothing. Asked before HOME changes.
	env, err := goPlaces()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "bunki-offreal")
	if err != nil {
		return nil, err
	}
	d := &decoys{dir: dir, log: filepath.Join(dir, logName)}
	if err := os.WriteFile(d.log, nil, 0o600); err != nil {
		return d, err
	}

	path, err := d.searchPath(os.Getenv("PATH"))
	if err != nil {
		return d, err
	}
	env["PATH"] = path
	home, err := d.home()
	if err != nil {
		return d, err
	}
	env["HOME"] = home
	env["CLAUDE_CONFIG_DIR"] = filepath.Join(home, ".claude")
	for _, name := range []string{"XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_RUNTIME_DIR"} {
		env[name] = filepath.Join(dir, strings.ToLower(name))
		if err := os.Mkdir(env[name], 0o700); err != nil {
			return d, err
		}
	}
	// Go stamps a build by running git, which would look in the home folder.
	env["GIT_CONFIG_GLOBAL"] = os.DevNull
	for name, value := range env {
		if err := os.Setenv(name, value); err != nil {
			return d, err
		}
	}
	// In a new home folder the Go tool would start its telemetry afresh, with
	// a process that can outlive the test.
	config, err := os.UserConfigDir()
	if err != nil {
		return d, err
	}
	telemetry := filepath.Join(config, "go", "telemetry")
	if err := os.MkdirAll(telemetry, 0o700); err != nil {
		return d, err
	}
	if err := os.WriteFile(filepath.Join(telemetry, "mode"), []byte("off"), 0o600); err != nil {
		return d, err
	}
	return d, d.arm()
}

// goPlaces returns the variables that keep the Go tool's own files where they
// are now. There are none when no go is on PATH, as when a compiled test
// binary runs alone.
func goPlaces() (map[string]string, error) {
	env := map[string]string{}
	if _, err := exec.LookPath("go"); err != nil {
		return env, nil
	}
	out, err := exec.Command("go", "env", "-json", "GOENV", "GOPATH", "GOCACHE", "GOMODCACHE").Output()
	if err != nil {
		return nil, fmt.Errorf("go env: %w", err)
	}
	if err := json.Unmarshal(out, &env); err != nil {
		return nil, fmt.Errorf("go env: %w", err)
	}
	return env, nil
}

// searchPath makes the trap programs and returns the PATH that finds them
// first and holds none of the machine's own: a directory of inherited that has
// one is replaced by a folder of links to everything else in it, so a go or
// strace installed beside a niwa is still found.
func (d *decoys) searchPath(inherited string) (string, error) {
	traps := filepath.Join(d.dir, trapName)
	if err := os.Mkdir(traps, 0o700); err != nil {
		return "", err
	}
	for _, name := range programs {
		// The shell's own commands only: a bare name would be looked up on a
		// PATH that starts with these traps.
		script := "#!/bin/sh\n" +
			"printf '%s\\n' \"" + name + " $*\" >>" + quote(d.log) + "\n" +
			"echo '" + name + ": a decoy, since the test brought none of its own' >&2\n" +
			"exit 97\n"
		if err := os.WriteFile(filepath.Join(traps, name), []byte(script), 0o700); err != nil {
			return "", err
		}
	}
	path := []string{traps}
	for i, from := range filepath.SplitList(inherited) {
		if !filepath.IsAbs(from) {
			continue
		}
		entries, err := os.ReadDir(from)
		if err != nil {
			continue // nothing can be found in it
		}
		own := func(e fs.DirEntry) bool { return slices.Contains(programs, e.Name()) }
		if !slices.ContainsFunc(entries, own) {
			path = append(path, from)
			continue
		}
		rest := filepath.Join(d.dir, fmt.Sprintf("path-%d", i))
		if err := os.Mkdir(rest, 0o700); err != nil {
			return "", err
		}
		for _, e := range entries {
			if own(e) {
				continue
			}
			if err := os.Symlink(filepath.Join(from, e.Name()), filepath.Join(rest, e.Name())); err != nil {
				return "", err
			}
		}
		path = append(path, rest)
	}
	return strings.Join(path, string(os.PathListSeparator)), nil
}

// quote quotes s for sh.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// home makes the decoy home folder and returns its path. In it each of
// homeFolders is a link: following one sets its access time, even when what
// was looked up beyond it doesn't exist. The folders inside .claude are the ones
// bunki-core reads. They're there so that listing one works, and is named in the
// failure; a folder left out is still seen on Linux, through the link.
func (d *decoys) home() (string, error) {
	home := filepath.Join(d.dir, homeName)
	files := home
	if runtime.GOOS == "linux" {
		// The home folder is a link too, so anything at all looked up in it
		// is seen. Not on macOS, whose own tools look in ~/Library.
		files = filepath.Join(d.dir, "home-files")
	}
	if err := os.Mkdir(files, 0o700); err != nil {
		return "", err
	}
	for _, name := range homeFolders {
		folder := filepath.Join(d.dir, "home"+name)
		link := filepath.Join(files, name)
		if err := os.Mkdir(folder, 0o700); err != nil {
			return "", err
		}
		if err := os.Symlink(folder, link); err != nil {
			return "", err
		}
		d.marks = append(d.marks, mark{path: link, name: "~/" + name}, mark{path: folder, name: "~/" + name})
		if name != ".claude" {
			continue
		}
		for _, sub := range []string{"sessions", "projects", "jobs", "plugins"} {
			if err := os.Mkdir(filepath.Join(folder, sub), 0o700); err != nil {
				return "", err
			}
			d.marks = append(d.marks, mark{path: filepath.Join(folder, sub), name: "~/.claude/" + sub})
		}
	}
	d.marks = append(d.marks, mark{path: files, name: "~"})
	if files != home {
		if err := os.Symlink(files, home); err != nil {
			return "", err
		}
		d.marks = append(d.marks, mark{path: home, name: "~"})
	}
	return home, nil
}

// arm notes each mark's access time, once it has checked that the temporary
// folder's file system keeps them.
func (d *decoys) arm() error {
	probe := mark{path: filepath.Join(d.dir, "probe"), name: "probe"}
	if err := os.Mkdir(probe.path, 0o700); err != nil {
		return err
	}
	for _, m := range append([]mark{probe}, d.marks...) {
		info, err := os.Lstat(m.path)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			continue // a link's times can't be set portably, and a new link needs none
		}
		// File systems commonly move an access time only when it's older
		// than the last change.
		if err := os.Chtimes(m.path, time.Now().Add(-time.Hour), time.Now()); err != nil {
			return err
		}
	}
	// So that a link followed from now on gets a later time than its making.
	time.Sleep(20 * time.Millisecond)
	for i := range d.marks {
		at, err := accessed(d.marks[i].path)
		if err != nil {
			return err
		}
		d.marks[i].before = at
	}
	before, err := accessed(probe.path)
	if err != nil {
		return err
	}
	if _, err := os.ReadDir(probe.path); err != nil {
		return err
	}
	after, err := accessed(probe.path)
	if err != nil {
		return err
	}
	if after.Equal(before) {
		return fmt.Errorf("%s keeps no access times, which is how a read of the home folder is seen; set TMPDIR to a folder on a file system that does", os.TempDir())
	}
	return nil
}

// reached says which decoys were used: each trap run with its arguments, and
// each part of the home folder looked in.
func (d *decoys) reached() ([]string, error) {
	log, err := os.ReadFile(d.log)
	if err != nil {
		return nil, err
	}
	var out []string
	for line := range strings.Lines(string(log)) {
		out = append(out, "started "+strings.TrimSpace(line))
	}
	for _, m := range d.marks {
		at, err := accessed(m.path)
		if err != nil {
			return nil, err
		}
		if what := "looked in the home folder: " + m.name; !at.Equal(m.before) && !slices.Contains(out, what) {
			out = append(out, what)
		}
	}
	return out, nil
}

// accessed is the last access time of path itself, not of what a link names.
func accessed(path string) (time.Time, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return time.Time{}, err
	}
	// The field is Atim on Linux and Atimespec on macOS. Reading it by name
	// saves a file for each system.
	stat := reflect.Indirect(reflect.ValueOf(info.Sys()))
	if stat.Kind() == reflect.Struct {
		for _, name := range []string{"Atim", "Atimespec"} {
			if at := stat.FieldByName(name); at.IsValid() {
				return time.Unix(at.FieldByName("Sec").Int(), at.FieldByName("Nsec").Int()), nil
			}
		}
	}
	return time.Time{}, errors.New("this system gives no access times")
}
