package appdata

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func openNew(t *testing.T) (*Dir, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bunki")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d, path
}

func TestCopyIDIsWrittenOnce(t *testing.T) {
	d, path := openNew(t)
	id, err := d.CopyID()
	if err != nil || !copyID.MatchString(id) {
		t.Fatalf("id = %q, %v", id, err)
	}
	info, err := os.Lstat(filepath.Join(path, CopyIDFile))
	if err != nil || info.Mode().Perm() != FileMode {
		t.Fatalf("file = %v, %v", info, err)
	}
	d.Close()
	d, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if again, err := d.CopyID(); err != nil || again != id {
		t.Fatalf("after reopening: %q, %v, want %q", again, err, id)
	}
	other, _ := openNew(t)
	if o, err := other.CopyID(); err != nil || o == id {
		t.Fatalf("another directory has id %q, %v", o, err)
	}
}

func TestCopyIDNeverReplacesAFileItCantUse(t *testing.T) {
	for _, content := range []string{"", "short", strings.Repeat("g", 32), strings.Repeat("a", 100)} {
		d, path := openNew(t)
		file := filepath.Join(path, CopyIDFile)
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if id, err := d.CopyID(); err == nil {
			t.Errorf("%q was read as %q", content, id)
		}
		if got, err := os.ReadFile(file); err != nil || string(got) != content {
			t.Errorf("the file now holds %q, %v", got, err)
		}
	}
}

func TestAppendLine(t *testing.T) {
	d, path := openNew(t)
	if err := d.MakeDir("logs"); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(path, "logs", "a")
	for _, l := range []string{"one", "two"} {
		if err := d.AppendLine("logs/a", []byte(l)); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.AppendLine("logs/a", []byte("x\ny")); err == nil {
		t.Error("a line holding a newline was taken")
	}
	// A crash cut the last line short.
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("thr"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := d.AppendLine("logs/a", []byte("four")); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != "one\ntwo\nthr\nfour\n" {
		t.Fatalf("the file holds %q, %v", got, err)
	}
	if info, err := os.Lstat(file); err != nil || info.Mode().Perm() != FileMode {
		t.Fatalf("file = %v, %v", info, err)
	}
}

func TestAppendLineStaysInTheDirectory(t *testing.T) {
	d, path := openNew(t)
	outside := filepath.Join(filepath.Dir(path), "outside")
	if err := os.WriteFile(outside, []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(path, "link")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"link", "../outside"} {
		if err := d.AppendLine(name, []byte("x")); err == nil {
			t.Errorf("%s was written", name)
		}
	}
	if got, _ := os.ReadFile(outside); string(got) != "kept" {
		t.Errorf("the file outside holds %q", got)
	}
}
