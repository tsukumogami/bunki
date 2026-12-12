package appenv

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestResolveNeedsADataDir(t *testing.T) {
	if _, err := Resolve(Options{PATH: "/usr/bin"}); !errors.Is(err, ErrNoDataDir) {
		t.Fatalf("err = %v, want ErrNoDataDir", err)
	}
}

func TestResolveMakesTheDataDirAbsolute(t *testing.T) {
	env, err := Resolve(Options{DataDir: "data/../bunki"})
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(env.DataDir) || filepath.Base(env.DataDir) != "bunki" || strings.Contains(env.DataDir, "..") {
		t.Fatalf("DataDir = %q", env.DataDir)
	}
}

func joinPATH(entries ...string) string {
	return strings.Join(entries, string(filepath.ListSeparator))
}

func mkdir(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestResolveKeepsOnlyAbsoluteSearchEntries(t *testing.T) {
	root := t.TempDir()
	niwaBin := mkdir(t, filepath.Join(root, "opt", "niwa", "bin"))
	usrBin := mkdir(t, filepath.Join(root, "usr", "bin"))
	path := joinPATH("bin", "", niwaBin+"/", ".", usrBin, niwaBin, "./tools")
	env, err := Resolve(Options{DataDir: "/tmp/bunki", PATH: path})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{niwaBin, usrBin}
	if !slices.Equal(env.SearchPath, want) {
		t.Fatalf("SearchPath = %q, want %q", env.SearchPath, want)
	}
}

// niwa refuses a search path holding any entry that isn't an existing
// directory, and ordinary PATHs carry stale entries, so Resolve keeps only the
// entries that are directories when it runs.
func TestResolveKeepsOnlyExistingDirectories(t *testing.T) {
	root := t.TempDir()
	first := mkdir(t, filepath.Join(root, "first"))
	missing := filepath.Join(root, "gone", "bin")
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	target := mkdir(t, filepath.Join(root, "target"))
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	dangling := filepath.Join(root, "dangling")
	if err := os.Symlink(filepath.Join(root, "nowhere"), dangling); err != nil {
		t.Fatal(err)
	}
	last := mkdir(t, filepath.Join(root, "last"))

	path := joinPATH(missing, first, file, link, dangling, first+"/", last, missing)
	env, err := Resolve(Options{DataDir: "/tmp/bunki", PATH: path})
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range env.SearchPath {
		if info, err := os.Stat(entry); err != nil || !info.IsDir() {
			t.Errorf("SearchPath kept %q, which isn't an existing directory", entry)
		}
	}
	want := []string{first, link, last}
	if !slices.Equal(env.SearchPath, want) {
		t.Fatalf("SearchPath = %q, want %q", env.SearchPath, want)
	}
}

func TestResolveWithAnEmptyPATH(t *testing.T) {
	env, err := Resolve(Options{DataDir: "/tmp/bunki"})
	if err != nil {
		t.Fatal(err)
	}
	if env.SearchPath == nil || len(env.SearchPath) != 0 {
		t.Fatalf("SearchPath = %#v, want empty", env.SearchPath)
	}
}
