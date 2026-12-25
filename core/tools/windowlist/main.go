// Command windowlist checks docs/window-list.md, the list of what a person
// can see and do in the window, against the tests it names.
//
// Every entry has an id of its own and at least one proof. Each test a proof
// names has to exist, once, in its file; to be run by a step of ci.yml; and
// to have the source it had when somebody last read it against the entry,
// which the 12 digits beside it stand for. They're the start of the SHA-256
// of that one test's source, so an edit elsewhere in its file changes
// nothing, and a change in a helper it calls isn't noticed.
//
// It also holds ci.yml to running this check itself, in the step "Window
// list" of a job that waits for no other.
//
// With -refresh it writes the digits anew, prints each entry it touched and
// changes no other byte. Beside the list it opens only files under core/,
// ui/test/ and desktop/test/, ci.yml and two package.json files, and it runs
// nothing.
//
// Usage: go run ./core/tools/windowlist [-refresh] (from the repository root)
// Exit: 0 the list holds; 1 it doesn't, with every fault printed; 2 usage,
// which go run reports as 1 too.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const (
	listFile       = "docs/window-list.md"
	refreshCommand = "go run ./core/tools/windowlist -refresh"
)

func main() {
	refresh := flag.Bool("refresh", false, "write the fingerprints of the tests as they are now")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	os.Exit(run(".", *refresh, os.Stdout))
}

// run checks the list of the repository at dir and prints what it finds.
func run(dir string, refresh bool, out io.Writer) int {
	// An os.Root refuses a path that leaves the repository through a symlink.
	root, err := os.OpenRoot(dir)
	if err != nil {
		fmt.Fprintln(out, "windowlist:", err)
		return 1
	}
	defer root.Close()
	read := func(name string) (string, error) {
		b, err := root.ReadFile(name)
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("%s: there's no such file (run this from the repository root)", name)
		}
		if err != nil {
			return "", fmt.Errorf("%s: can't be read: %v", name, err)
		}
		return string(b), nil
	}

	text, err := read(listFile)
	if err != nil {
		fmt.Fprintln(out, err)
		return 1
	}
	entries, faults := parseList(text)
	runs, ciFaults := readCI(read)
	faults = append(faults, ciFaults...)
	if len(ciFaults) == 0 && runs.unguarded != "" {
		faults = append(faults, fault{0, fmt.Sprintf("%s: a step named %q has to run %s in a job with no needs: and no if:, after actions/checkout and actions/setup-go: %s", ciFile, ownStep, ownCommand, runs.unguarded)})
	}

	sums := map[int]string{}
	var touched []string
	tests := 0
	for _, e := range entries {
		changed := false
		for _, p := range e.proofs {
			if p.kind != "test" {
				continue
			}
			tests++
			sum, skipped, bad := checkTest(root, runs, p, len(ciFaults) == 0)
			for _, b := range bad {
				faults = append(faults, fault{p.line, fmt.Sprintf("%s: %s \"%s\": %s", e.id, p.file, p.name, b)})
			}
			if sum == "" || sum == p.sum {
				continue
			}
			sums[p.line] = sum
			changed = true
			// A refresh doesn't settle a skip, so a skipped test's message
			// doesn't advise one. Once the skip is gone, a test that still
			// differs gets the advice.
			if !refresh && !skipped {
				faults = append(faults, fault{p.line, staleText(e, p)})
			}
		}
		if changed {
			touched = append(touched, fmt.Sprintf("refreshed %s: %s", e.id, wrap(e.wording)))
		}
	}

	if refresh && len(sums) > 0 {
		if err := replace(filepath.Join(dir, listFile), refreshed(text, sums)); err != nil {
			fmt.Fprintf(out, "%s: can't be written: %v\n", listFile, err)
			return 1
		}
		for _, t := range touched {
			fmt.Fprintln(out, t)
		}
	}
	if len(faults) > 0 {
		sort.SliceStable(faults, func(i, j int) bool { return faults[i].line < faults[j].line })
		for _, f := range faults {
			if f.line > 0 {
				fmt.Fprintf(out, "%s:%d: ", listFile, f.line)
			}
			fmt.Fprintln(out, f.text)
		}
		return 1
	}
	fmt.Fprintf(out, "windowlist: %d entries and the %d tests they name hold\n", len(entries), tests)
	return 0
}

// checkTest looks one named test up. sum is the fingerprint of its source as
// it is, empty when the test wasn't found; skipped says that nothing shows it
// runs, because its source is refused (always skipped, or skipped on a
// condition that can't be read) or because every step that runs it leaves out
// a variable it needs; bad is what's wrong with it that a refresh doesn't settle.
func checkTest(root *os.Root, runs ci, p proof, haveCI bool) (sum string, skipped bool, bad []string) {
	if why := pathRefused(p.file); why != "" {
		return "", false, []string{why}
	}
	b, err := root.ReadFile(p.file)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, []string{"the test can't be found: there's no such file" + ifRenamed("path")}
	}
	if err != nil {
		return "", false, []string{fmt.Sprintf("the test can't be found: its file can't be read: %v", err)}
	}
	src := string(b)
	find := findJSTest
	if strings.HasPrefix(p.file, "core/") {
		find = findGoTest
	}
	t, err := find(src, p.name)
	if err != nil {
		return "", false, []string{err.Error()}
	}
	why := t.refused
	skipped = why != ""
	if !skipped && haveCI {
		why, skipped = runs.check(p.file, p.name, src, t.needs)
	}
	if why != "" {
		bad = append(bad, why)
	}
	return fingerprint(t.source), skipped, bad
}

// ifRenamed is what to do about a test that can't be found because its name,
// or its file's path, changed.
func ifRenamed(what string) string {
	return fmt.Sprintf(". If it was renamed, change the %s on the entry's \"test:\" line in %s, then run: %s", what, listFile, refreshCommand)
}

// pathRefused says why a path isn't opened, or is empty.
func pathRefused(p string) string {
	if path.IsAbs(p) || strings.Contains(p, "..") || strings.Contains(p, `\`) || path.Clean(p) != p {
		return "the path is refused: it has to be relative to the repository root, with no .. in it"
	}
	for _, dir := range []string{"core/", "ui/test/", "desktop/test/"} {
		if strings.HasPrefix(p, dir) {
			return ""
		}
	}
	return "the path is refused: a test is under core/, ui/test/ or desktop/test/"
}

func fingerprint(source string) string {
	sum := sha256.Sum256([]byte(source))
	return hex.EncodeToString(sum[:])[:12]
}

// staleText is what a contributor reads when a listed test changed.
func staleText(e entry, p proof) string {
	return fmt.Sprintf(`%s: the test it rests on has changed
  what a person can do: %s
  test: %s "%s"
  If a person can still do exactly that, run:
    %s
  If what they can do has changed, first reword the entry in %s to say what
  a person does now, then run the same command. Commit the list with your change.`,
		e.id, wrap(e.wording), p.file, p.name, refreshCommand, listFile)
}

// wrap breaks a wording into lines, the later ones indented by four spaces.
func wrap(s string) string {
	var out strings.Builder
	width := 24 // about what stands ahead of the first word
	for i, w := range strings.Fields(s) {
		switch {
		case i == 0:
		case width+1+len(w) > 90:
			out.WriteString("\n    ")
			width = 4
		default:
			out.WriteByte(' ')
			width++
		}
		out.WriteString(w)
		width += len(w)
	}
	return out.String()
}

// replace writes a new file beside the old one and renames it over it, so
// the list is never left half written.
func replace(name, text string) error {
	info, err := os.Stat(name)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(name), ".window-list-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(text)
	if err := errors.Join(err, f.Chmod(info.Mode().Perm()), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), name)
}
