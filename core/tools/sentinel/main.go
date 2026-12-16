// Command sentinel is the sentinel-home check. It lays out the fixture, lists
// every file under the fixture's home, harness home and workspace (path,
// mode, size, modification time and content hash), runs a built bunki-core
// against them with its data directory outside them, and has it serve an
// open page's reads and then the scripted session (fixture.RunScript): the
// task's workflow step, read through a fake koto, a start, a message sent now, a held message withdrawn and another delivered
// once the turn ends, then a make of two repositories that fails one and a
// retry that clones it, then the removal of two sessions, one removed and
// one refused. It stops bunki-core with an interrupt, as a person
// does, and fails unless it exits by itself within api.ShutdownLimit. Then
// it lists the files again.
//
// During the script the fixture plays the harness and rewrites the
// session's process record and transcript; those two files must end with
// exactly the content the fixture wrote, and only their modification time
// may differ. Every other file must be unchanged, and the data directory
// must hold only bunki-core's lock, its held-message directory and its
// owner-only make-record directory, empty once the retry has finished.
//
// By default it fails when anything changed. With -expect-change it fails
// when nothing changed, which is how CI shows the check catches a writing
// build.
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

func main() {
	bin := flag.String("bin", "", "the bunki-core binary to run")
	expectChange := flag.Bool("expect-change", false, "fail unless the run changes a watched file")
	var extraEnv []string
	flag.Func("env", "extra KEY=VALUE for the binary's environment (repeatable)", func(kv string) error {
		if !strings.Contains(kv, "=") {
			return errors.New("want KEY=VALUE")
		}
		extraEnv = append(extraEnv, kv)
		return nil
	})
	flag.Parse()
	if *bin == "" {
		fmt.Fprintln(os.Stderr, "sentinel: -bin is required")
		os.Exit(2)
	}
	changes, err := check(*bin, extraEnv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sentinel: %v\n", err)
		os.Exit(1)
	}
	switch {
	case *expectChange && len(changes) == 0:
		fmt.Println("sentinel: FAIL: the writing build changed nothing the check could see")
		os.Exit(1)
	case *expectChange:
		for _, c := range changes {
			fmt.Printf("sentinel: caught the writing build: %s\n", c)
		}
	case len(changes) > 0:
		for _, c := range changes {
			fmt.Printf("sentinel: FAIL: %s\n", c)
		}
		os.Exit(1)
	default:
		fmt.Println("sentinel: no file under the fixture home, harness home or workspace changed")
	}
}

func check(bin string, extraEnv []string) ([]string, error) {
	bin, err := filepath.Abs(bin)
	if err != nil {
		return nil, err
	}
	root, err := os.MkdirTemp("", "bunki-sentinel-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(root)

	l, err := fixture.Create(root)
	if err != nil {
		return nil, err
	}
	before, err := snapshot(l.Watched())
	if err != nil {
		return nil, err
	}
	// The fixture plays the harness during the script and rewrites two of
	// its files; each may change only to the content the fixture gave it.
	writes, err := l.ScriptWrites()
	if err != nil {
		return nil, err
	}
	expected, err := expectedEntries(l.Watched(), before, writes)
	if err != nil {
		return nil, err
	}
	if err := exercise(bin, l, extraEnv); err != nil {
		return nil, err
	}
	after, err := snapshot(l.Watched())
	if err != nil {
		return nil, err
	}
	changes := diff(before, after, expected)
	if err := checkDataDir(l); err != nil {
		changes = append(changes, err.Error())
	}
	return changes, nil
}

// exercise starts bin, runs the scripted session against it and stops it.
func exercise(bin string, l fixture.Layout, extraEnv []string) error {
	// The data directory is outside every watched directory: writing there
	// is the one write bunki-core is allowed.
	cmd := exec.Command(bin, "--port", "0", "--data-dir", l.DataDir())
	cmd.Env = append([]string{
		"HOME=" + l.Home,
		"CLAUDE_CONFIG_DIR=" + l.ClaudeHome,
		"PATH=" + l.Path(),
	}, extraEnv...)
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	stopped := false
	defer func() {
		if !stopped {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()

	link, err := firstLine(stdout)
	if err != nil {
		return err
	}
	go func() { _, _ = io.Copy(io.Discard, stdout) }()
	c, err := fixture.Connect(link)
	if err != nil {
		return err
	}
	// Three conversation reads, as an open page makes.
	ts := struct {
		Tasks []struct {
			ID string `json:"id"`
		} `json:"tasks"`
	}{}
	if err := c.Do("GET", "api/tasks", "", &ts); err != nil {
		return err
	}
	if len(ts.Tasks) != 1 {
		return fmt.Errorf("task list has %d tasks, want 1", len(ts.Tasks))
	}
	for range 3 {
		var conv struct {
			Status string `json:"status"`
		}
		if err := c.Do("GET", "api/tasks/"+ts.Tasks[0].ID+"/conversation", "", &conv); err != nil {
			return err
		}
		if conv.Status != "ok" {
			return fmt.Errorf("conversation status %q, want ok", conv.Status)
		}
	}
	if err := fixture.RunScript(l, c, func(format string, args ...any) {
		fmt.Printf("sentinel: "+format+"\n", args...)
	}); err != nil {
		return err
	}

	// bunki-core ends on its normal signal, within its shutdown limit.
	stopped = true
	began := time.Now()
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("bunki-core exited with %v after an interrupt", err)
		}
		fmt.Printf("sentinel: bunki-core ended %s after an interrupt, within its %s limit\n", time.Since(began).Round(time.Millisecond), api.ShutdownLimit)
		return nil
	case <-time.After(api.ShutdownLimit):
		_ = cmd.Process.Kill()
		<-done
		return fmt.Errorf("bunki-core was still running %s after an interrupt", api.ShutdownLimit)
	}
}

// checkDataDir fails unless the data directory holds only the lock, the
// held-message directory, the make-record directory, that one owner-only
// and empty, and the permission hook's plugin and hook-path; the hook socket
// is gone once bunki-core has exited.
func checkDataDir(l fixture.Layout) error {
	entries, err := os.ReadDir(l.DataDir())
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, ",") != "held,hook-path,lock,makes,plugin" {
		return fmt.Errorf("the data directory holds %q, want only held, hook-path, lock, makes and plugin", names)
	}
	recs := filepath.Join(l.DataDir(), "makes")
	info, err := os.Lstat(recs)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm() != 0o700 {
		return fmt.Errorf("%s is %s, want a directory with mode 700", recs, info.Mode())
	}
	left, err := os.ReadDir(recs)
	if err != nil {
		return err
	}
	if len(left) != 0 {
		return fmt.Errorf("%s still holds %d records after the retry finished", recs, len(left))
	}
	return nil
}

func firstLine(r io.Reader) (string, error) {
	line := make(chan string, 1)
	go func() {
		s := bufio.NewScanner(r)
		if s.Scan() {
			line <- s.Text()
		}
		close(line)
	}()
	select {
	case l, ok := <-line:
		if !ok || !strings.HasPrefix(l, "http://127.0.0.1:") {
			return "", fmt.Errorf("bunki-core didn't print its address (got %q)", l)
		}
		return l, nil
	case <-time.After(20 * time.Second):
		return "", errors.New("bunki-core didn't print its address within 20s")
	}
}

// entry describes one file or directory: its mode, size and, for a file
// its content hash and for a symlink its target, and apart from those its
// modification time.
type entry struct {
	desc  string
	mtime int64
}

func (e entry) String() string { return fmt.Sprintf("%s mtime=%d", e.desc, e.mtime) }

func describe(mode fs.FileMode, size int64, extra string) string {
	d := fmt.Sprintf("%s size=%d", mode, size)
	if extra != "" {
		d += " " + extra
	}
	return d
}

// snapshot describes every entry under each watched directory, keyed by
// "<label>/<relative path>".
func snapshot(watched map[string]string) (map[string]entry, error) {
	out := map[string]entry{}
	for label, dir := range watched {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			info, err := os.Lstat(path)
			if err != nil {
				return err
			}
			extra := ""
			switch {
			case info.Mode().IsRegular():
				sum, err := hashFile(path)
				if err != nil {
					return err
				}
				extra = "sha256=" + sum
			case info.Mode()&fs.ModeSymlink != 0:
				target, err := os.Readlink(path)
				if err != nil {
					return err
				}
				extra = "target=" + target
			}
			out[key(label, rel)] = entry{desc: describe(info.Mode(), info.Size(), extra), mtime: info.ModTime().UnixNano()}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func key(label, rel string) string { return filepath.ToSlash(filepath.Join(label, rel)) }

// expectedEntries turns the fixture's own writes, by absolute path, into
// the description each file must have afterwards, keyed as snapshot keys
// them: the mode it had before, the written content's size and hash.
func expectedEntries(watched map[string]string, before map[string]entry, writes map[string][]byte) (map[string]string, error) {
	out := map[string]string{}
	for path, content := range writes {
		k := ""
		for label, dir := range watched {
			if rel, err := filepath.Rel(dir, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				k = key(label, rel)
			}
		}
		old, ok := before[k]
		if k == "" || !ok {
			return nil, fmt.Errorf("the fixture writes %s, which isn't a watched file", path)
		}
		mode, _, _ := strings.Cut(old.desc, " ")
		sum := sha256.Sum256(content)
		out[k] = mode + fmt.Sprintf(" size=%d sha256=%s", len(content), hex.EncodeToString(sum[:]))
	}
	return out, nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// diff lists what changed between two snapshots. A file the fixture
// rewrote must match its expected description; only its modification time
// may differ.
func diff(before, after map[string]entry, expected map[string]string) []string {
	var changes []string
	for path, now := range after {
		old, ok := before[path]
		want, rewritten := expected[path]
		switch {
		case !ok:
			changes = append(changes, "created "+path)
		case rewritten && now.desc != want:
			changes = append(changes, "changed "+path+" (want "+want+" as the fixture wrote it, got "+now.desc+")")
		case !rewritten && old != now:
			changes = append(changes, "changed "+path+" ("+old.String()+" -> "+now.String()+")")
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			changes = append(changes, "removed "+path)
		}
	}
	sort.Strings(changes)
	return changes
}
