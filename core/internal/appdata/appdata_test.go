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

func TestCleaningIsWhatASecondOpenSaysUntilClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bunki")
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Cleaning(); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); !errors.Is(err, ErrCleaning) || errors.Is(err, ErrLocked) {
		t.Fatalf("Open during the clean-up = %v, want ErrCleaning", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := Open(path)
	if err != nil {
		t.Fatalf("Open after Close: %v", err)
	}
	defer again.Close()
	// The file is still there, but nothing holds its lock.
	if _, err := os.Lstat(filepath.Join(path, "cleaning")); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); !errors.Is(err, ErrLocked) || errors.Is(err, ErrCleaning) {
		t.Fatalf("Open beside a leftover cleaning file = %v, want ErrLocked", err)
	}
}

func TestCleaningFollowsNoSymlinkOut(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside")
	path := filepath.Join(t.TempDir(), "bunki")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := os.Symlink(outside, filepath.Join(path, "cleaning")); err != nil {
		t.Fatal(err)
	}
	if err := d.Cleaning(); err == nil {
		t.Fatal("Cleaning followed a symlink out of the directory")
	}
	if _, err := os.Lstat(outside); !os.IsNotExist(err) {
		t.Fatalf("Cleaning made a file outside: %v", err)
	}
	if _, err := Open(path); !errors.Is(err, ErrLocked) {
		t.Fatalf("second Open err = %v, want ErrLocked", err)
	}
}

func TestFilesInASubdirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bunki")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.MakeDir("held"); err != nil {
		t.Fatal(err)
	}
	if err := d.MakeDir("held"); err != nil {
		t.Fatalf("making it again: %v", err)
	}
	if info, err := os.Lstat(filepath.Join(path, "held")); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("held mode %v %v", info.Mode(), err)
	}
	name := filepath.Join("held", "a.json")
	for _, body := range []string{"first", "second"} {
		if err := d.WriteFile(name, []byte(body)); err != nil {
			t.Fatal(err)
		}
		got, err := d.ReadFile(name, 1<<10)
		if err != nil || string(got) != body {
			t.Fatalf("read %q %v, want %q", got, err, body)
		}
	}
	if info, err := os.Lstat(filepath.Join(path, name)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode %v %v", info.Mode(), err)
	}
	names, err := d.List("held")
	if err != nil || strings.Join(names, ",") != "a.json" {
		t.Fatalf("list = %q %v, want only the file, no temporary one", names, err)
	}
	if _, err := d.ReadFile(name, 3); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("a read over the limit = %v", err)
	}
	if err := d.Remove(name); err != nil {
		t.Fatal(err)
	}
	if err := d.Remove(name); err != nil {
		t.Fatalf("removing a missing file: %v", err)
	}
}

func TestFileOperationsStayInTheDirectory(t *testing.T) {
	outside := t.TempDir()
	path := filepath.Join(t.TempDir(), "bunki")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := os.Symlink(outside, filepath.Join(path, "held")); err != nil {
		t.Fatal(err)
	}
	if err := d.MakeDir("held"); err == nil {
		t.Fatal("a symlinked subdirectory was accepted")
	}
	if err := d.WriteFile(filepath.Join("held", "a.json"), []byte("x")); err == nil {
		t.Fatal("a write followed a symlink out of the directory")
	}
	if err := d.WriteFile(filepath.Join("..", "escape"), []byte("x")); err == nil {
		t.Fatal("a write left the directory")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("something was written outside: %v", entries)
	}
}

func TestMakeDirTakesPermissionsAwayAndAddsNone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bunki")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, c := range []struct {
		name       string
		have, want os.FileMode
	}{
		{"open", 0o755, 0o700},
		{"read-only", 0o555, 0o500},
	} {
		dir := filepath.Join(path, c.name)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, c.have); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
		if err := d.MakeDir(c.name); err != nil {
			t.Fatalf("MakeDir(%s) = %v", c.name, err)
		}
		if info, err := os.Lstat(dir); err != nil || info.Mode().Perm() != c.want {
			t.Fatalf("%s mode %v %v, want %o", c.name, info.Mode(), err, c.want)
		}
	}
	if err := d.WriteFile(filepath.Join("read-only", "a.json"), []byte("x")); err == nil && os.Getuid() != 0 {
		t.Fatal("a write into the read-only directory worked")
	}
}
