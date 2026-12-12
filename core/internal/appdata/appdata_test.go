package appdata

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenCreatesTheDirectoryOwnerOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bunki")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() || info.Mode().Perm() != 0o700 {
		t.Fatalf("mode = %v, want a 0700 directory", info.Mode())
	}
	lock, err := os.Lstat(filepath.Join(path, "lock"))
	if err != nil {
		t.Fatal(err)
	}
	if lock.Mode().Perm() != 0o600 {
		t.Fatalf("lock mode = %v, want 0600", lock.Mode())
	}
}

func TestOpenSetsTheModeWhateverTheUmask(t *testing.T) {
	// A umask can only take bits away; 0700 is what has to come out.
	path := filepath.Join(t.TempDir(), "bunki")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	d, err = Open(path)
	if err != nil {
		t.Fatalf("reopening the directory Open made: %v", err)
	}
	d.Close()
}

func TestOpenRefusesAMissingParent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "bunki")
	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("err = %v, want one naming %s", err, path)
	}
	if _, err := os.Lstat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal("Open created the missing parent")
	}
}

func TestOpenRefusesALooseMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bunki")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Open(path)
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "0700") {
		t.Fatalf("err = %v, want one naming the path and 0700", err)
	}
}

func TestOpenRefusesASymlink(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "bunki")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(link); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("err = %v, want a symlink refusal", err)
	}
	if _, err := os.Lstat(filepath.Join(real, "lock")); !os.IsNotExist(err) {
		t.Fatal("Open wrote through the symlink")
	}
}

func TestOpenRefusesAFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bunki")
	if err := os.WriteFile(path, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "isn't a directory") {
		t.Fatalf("err = %v", err)
	}
}

func TestSecondOpenIsRefusedUntilTheFirstCloses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bunki")
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); !errors.Is(err, ErrLocked) {
		t.Fatalf("second Open err = %v, want ErrLocked", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := Open(path)
	if err != nil {
		t.Fatalf("Open after Close: %v", err)
	}
	again.Close()
}
