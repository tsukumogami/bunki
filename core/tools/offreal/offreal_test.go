package offreal

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestMain(m *testing.M) { os.Exit(Run(m.Run)) }

// reachEnv has TestReach, in a copy of this test binary, reach for the thing
// it names. The copies stand for test packages of their own.
const reachEnv = "OFFREAL_TEST_REACH"

// TestReach is what the copies run. It never fails by itself, so a copy that
// fails was failed by Run.
func TestReach(t *testing.T) {
	what := os.Getenv(reachEnv)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	switch what {
	case "":
		t.Skip("run by the tests below, in a copy of the test binary")
	case "nothing":
	case "niwa", "claude", "koto":
		out, err := exec.Command(what, "sessions", "--json").CombinedOutput()
		t.Logf("%s: %v: %s", what, err, out)
	case "home listing":
		entries, err := os.ReadDir(home)
		t.Logf("%v: %v", err, entries)
	case "claude sessions":
		entries, err := os.ReadDir(filepath.Join(home, ".claude", "sessions"))
		t.Logf("%v: %v", err, entries)
	case "claude config dir":
		entries, err := os.ReadDir(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects"))
		t.Logf("%v: %v", err, entries)
	case "missing record":
		_, err := os.Stat(filepath.Join(home, ".claude", "projects", "none", "none.jsonl"))
		t.Log(err)
	case "tool beside niwa":
		out, err := exec.Command("beside").CombinedOutput()
		t.Logf("%v: %s", err, out)
	case "own":
		// What a test should do: bring its own of both.
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "niwa"), []byte("#!/bin/sh\necho brought by the test\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir)
		t.Setenv("HOME", dir)
		out, err := exec.Command("niwa").CombinedOutput()
		t.Logf("%v: %s", err, out)
		if home, err = os.UserHomeDir(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.ReadDir(home); err != nil {
			t.Fatal(err)
		}
	case "settings":
		// Names only: a value could be a real one.
		for _, name := range slices.Concat(clearedSettings, keptSettings) {
			if _, set := os.LookupEnv(name); set {
				t.Logf("a test sees %s", name)
			}
		}
	case "settings in a copy":
		// What TestParentDeath and TestEndingNiwaLate do: start this binary
		// again with a marker the test sets itself.
		cmd := exec.Command(os.Args[0], "-test.run=^TestReach$", "-test.v")
		cmd.Env = append(os.Environ(), reachEnv+"=settings")
		for _, name := range clearedSettings {
			cmd.Env = append(cmd.Env, name+"=set by the test")
		}
		out, err := cmd.CombinedOutput()
		t.Logf("%v: %s", err, out)
	default:
		t.Fatalf("unknown %s=%q", reachEnv, what)
	}
}

// machine stands in for a person's machine: a home folder with a session
// record, and a folder on PATH with niwa, claude and koto, each of which
// writes the file ran, beside another program.
type machine struct{ home, bin, ran string }

func newMachine(t *testing.T) machine {
	t.Helper()
	dir := t.TempDir()
	m := machine{home: filepath.Join(dir, "home"), bin: filepath.Join(dir, "bin"), ran: filepath.Join(dir, "ran")}
	for _, folder := range []string{m.bin, filepath.Join(m.home, ".claude", "sessions"), filepath.Join(m.home, ".claude", "projects")} {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(m.home, ".claude", "sessions", "4242.json"): "{}",
		filepath.Join(m.bin, "beside"):                            "#!/bin/sh\necho beside answered\n",
	}
	for _, name := range programs {
		files[filepath.Join(m.bin, name)] = "#!/bin/sh\necho the machine\\'s own " + name + "\necho ran >" + quote(m.ran) + "\n"
	}
	for path, text := range files {
		if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

// reach runs TestReach in a copy of this test binary on m, and returns what it
// printed and whether it passed.
func (m machine) reach(t *testing.T, what string) (string, bool) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestReach$", "-test.v")
	cmd.Env = []string{reachEnv + "=" + what, "HOME=" + m.home, "PATH=" + m.bin, "TMPDIR=" + os.TempDir()}
	out, err := cmd.CombinedOutput()
	t.Logf("%s: %v\n%s", what, err, out)
	return string(out), err == nil
}

// clearedSettings has at least one variable of each kind Run clears, and
// keptSettings ones it leaves: the two that decide whether appdata's test may
// use sudo, and names that only resemble the cleared ones.
var (
	clearedSettings = []string{"KOTO_SESSION_BACKEND", "NIWA_CALLER_KEY", "AWS_PROFILE", "BUNKI_PARENT_DEATH_NIWA", "BUNKI_LATE_KILL_NIWA"}
	keptSettings    = []string{"GITHUB_ACTIONS", "BUNKI_TEST_SUDO", "KOTOS", "OTHER_NIWA_BIN"}
)

// reachFromAShell is reach from a shell that has every one of clearedSettings
// and keptSettings set.
func (m machine) reachFromAShell(t *testing.T, what string) string {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestReach$", "-test.v")
	cmd.Env = []string{reachEnv + "=" + what, "HOME=" + m.home, "PATH=" + m.bin, "TMPDIR=" + os.TempDir()}
	for _, name := range slices.Concat(clearedSettings, keptSettings) {
		cmd.Env = append(cmd.Env, name+"=planted")
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", what, err, out)
	}
	return string(out)
}

func TestInheritedSettingsAreCleared(t *testing.T) {
	out := newMachine(t).reachFromAShell(t, "settings")
	for _, name := range clearedSettings {
		if strings.Contains(out, "a test sees "+name+"\n") {
			t.Errorf("a test sees the %s of the shell it was started from", name)
		}
	}
	for _, name := range keptSettings {
		if !strings.Contains(out, "a test sees "+name+"\n") {
			t.Errorf("a test doesn't see %s, which has to stay", name)
		}
	}
}

// What a test sets itself reaches the copy of the binary it starts: only the
// first process clears what it inherited.
func TestACopyKeepsWhatItsTestSet(t *testing.T) {
	out := newMachine(t).reachFromAShell(t, "settings in a copy")
	for _, name := range slices.Concat(clearedSettings, keptSettings) {
		if !strings.Contains(out, "a test sees "+name+"\n") {
			t.Errorf("the copy doesn't see %s", name)
		}
	}
}

func TestReachingForARealProgramFails(t *testing.T) {
	for _, name := range programs {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t)
			out, passed := m.reach(t, name)
			if passed {
				t.Errorf("the run passed though a test started the machine's own %s", name)
			}
			if !strings.Contains(out, "started "+name+" sessions --json") {
				t.Errorf("the failure doesn't name %s and how it was started", name)
			}
			if _, err := os.Stat(m.ran); !os.IsNotExist(err) {
				t.Errorf("the machine's own %s was started", name)
			}
		})
	}
}

func TestReachingForTheRealHomeFolderFails(t *testing.T) {
	for what, named := range map[string]string{
		"home listing":      "looked in the home folder: ~",
		"claude sessions":   "looked in the home folder: ~/.claude/sessions",
		"claude config dir": "looked in the home folder: ~/.claude/projects",
	} {
		t.Run(what, func(t *testing.T) {
			out, passed := newMachine(t).reach(t, what)
			if passed {
				t.Error("the run passed though a test read the home folder it was started with")
			}
			if !strings.Contains(out, named) {
				t.Errorf("the failure doesn't say %q", named)
			}
			if strings.Contains(out, "4242.json") {
				t.Error("the test saw the machine's own session record")
			}
		})
	}
}

// On Linux even a lookup of something that isn't there is seen. macOS doesn't
// promise a link's access time, so nothing is claimed there.
func TestLookingForAMissingRecordFails(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("not Linux: a lookup that finds nothing isn't promised to be seen here")
	}
	out, passed := newMachine(t).reach(t, "missing record")
	if passed || !strings.Contains(out, "looked in the home folder: ~/.claude") {
		t.Error("a lookup in the home folder's .claude wasn't reported")
	}
}

func TestATestThatBringsItsOwnPasses(t *testing.T) {
	for what, said := range map[string]string{"nothing": "PASS", "own": "brought by the test", "tool beside niwa": "beside answered"} {
		t.Run(what, func(t *testing.T) {
			out, passed := newMachine(t).reach(t, what)
			if !passed || !strings.Contains(out, said) {
				t.Errorf("passed %v, want a pass that says %q", passed, said)
			}
		})
	}
}

// Every folder with Go tests runs them through Run, so a new test package
// can't be forgotten.
func TestEveryTestPackageUsesRun(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatal(err)
	}
	found, without, err := testPackages(root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(found, filepath.Join("core", "cmd", "bunki-core")) {
		t.Fatalf("the search missed core/cmd/bunki-core: %q", found)
	}
	for _, dir := range without {
		t.Errorf("%s has tests that don't run through offreal.Run; add a TestMain as offreal's package comment shows", dir)
	}
	t.Logf("%d test packages", len(found))
}

func TestAPackageWithoutRunIsFound(t *testing.T) {
	root := t.TempDir()
	const head = "package p\n\nimport (\n\t\"os\"\n\t\"testing\"\n\n\t\"" + importPath + "\"\n)\n\n"
	for dir, src := range map[string]string{
		"guarded":  head + "func TestMain(m *testing.M) { os.Exit(offreal.Run(m.Run)) }\n",
		"plain":    head + "var _ = offreal.Run\n\nfunc TestMain(m *testing.M) { os.Exit(m.Run()) }\n",
		"nomain":   "package p\n",
		"testdata": "package p\n",
	} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, "p_test.go"), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	found, without, err := testPackages(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"guarded", "nomain", "plain"}; !slices.Equal(found, want) {
		t.Errorf("found %q, want %q", found, want)
	}
	if want := []string{"nomain", "plain"}; !slices.Equal(without, want) {
		t.Errorf("without Run %q, want %q", without, want)
	}
}

// The helper changes the environment and starts programs, so nothing but a test
// may import it.
func TestOnlyTestsImportThis(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatal(err)
	}
	importers, err := importersOutsideTests(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range importers {
		t.Errorf("%s imports offreal, which is for _test.go files only", path)
	}
}

func TestAnImportOutsideATestIsFound(t *testing.T) {
	root := t.TempDir()
	const src = "package p\n\nimport _ \"" + importPath + "\"\n"
	for name, text := range map[string]string{
		"p.go":      src,
		"tagged.go": "//go:build never\n\n" + src,
		"p_test.go": src,
		"other.go":  "package p\n\nimport _ \"os\"\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := importersOutsideTests(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"p.go", "tagged.go"}; !slices.Equal(got, want) {
		t.Errorf("found %q, want %q", got, want)
	}
}

// importersOutsideTests returns the Go files under root, tests aside, that
// import this package, whatever their build constraints.
func importersOutsideTests(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() && path != root && notOurs(e.Name()) {
			return fs.SkipDir
		}
		if e.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return fmt.Errorf("parsing %s: %w", path, err)
		}
		if slices.ContainsFunc(file.Imports, func(i *ast.ImportSpec) bool { return i.Path.Value == strconv.Quote(importPath) }) {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			out = append(out, rel)
		}
		return nil
	})
	return out, err
}

const importPath = "github.com/tsukumogami/bunki/core/tools/offreal"

// notOurs says whether a folder of this name holds no package of this module:
// the ones the go command leaves out of ./..., which other checkouts can be
// under, and npm's.
func notOurs(name string) bool {
	return name == "testdata" || name == "node_modules" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

// testPackages returns the folders under root that hold Go tests, and those of
// them with no TestMain that calls Run.
func testPackages(root string) (found, without []string, err error) {
	uses := map[string]bool{}
	err = filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			if path != root && notOurs(e.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		dir, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return fmt.Errorf("parsing %s: %w", path, err)
		}
		uses[dir] = uses[dir] || mainCallsRun(file)
		return nil
	})
	for dir, ok := range uses {
		found = append(found, dir)
		if !ok {
			without = append(without, dir)
		}
	}
	slices.Sort(found)
	slices.Sort(without)
	return found, without, err
}

// mainCallsRun says whether file's TestMain calls offreal.Run, or, in this
// package itself, Run.
func mainCallsRun(file *ast.File) bool {
	imported := slices.ContainsFunc(file.Imports, func(i *ast.ImportSpec) bool {
		path, err := strconv.Unquote(i.Path.Value)
		return err == nil && path == importPath && i.Name == nil
	})
	calls := false
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != "TestMain" {
			continue
		}
		ast.Inspect(fn, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch f := call.Fun.(type) {
			case *ast.SelectorExpr:
				x, ok := f.X.(*ast.Ident)
				calls = calls || imported && ok && x.Name == "offreal" && f.Sel.Name == "Run"
			case *ast.Ident:
				calls = calls || file.Name.Name == "offreal" && f.Name == "Run"
			}
			return true
		})
	}
	return calls
}
