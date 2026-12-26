package appdata

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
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

func TestReadLines(t *testing.T) {
	d, path := openNew(t)
	file := filepath.Join(path, "log")
	for _, c := range []struct {
		name, content string
		want          []string // a skipped line is "-"
	}{
		{"empty", "", nil},
		{"whole lines", "one\n\ntwo\n", []string{"one\n", "\n", "two\n"}},
		{"the last cut short", "one\ntw", []string{"one\n", "tw"}},
		{"the longest line there may be", "1234567\none\n", []string{"1234567\n", "one\n"}},
		{"the longest line cut short", "one\n1234567", []string{"one\n", "1234567"}},
		{"a longer line cut short", "one\n12345678", []string{"one\n", "-"}},
		{"a longer line", "one\n12345678\ntwo\n", []string{"one\n", "-", "two\n"}},
		{"longer lines", "12345678\n123456789\none\n", []string{"-", "-", "one\n"}},
		{"no line at all", strings.Repeat("\x00", 100), []string{"-"}},
		{"a line of many reads", "one\n" + strings.Repeat("x", 20000) + "\ntwo\n", []string{"one\n", "-", "two\n"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := os.WriteFile(file, []byte(c.content), 0o600); err != nil {
				t.Fatal(err)
			}
			var got []string
			err := d.ReadLines("log", 8, func(line []byte) { got = append(got, string(line)) }, func() { got = append(got, "-") })
			if err != nil || !slices.Equal(got, c.want) {
				t.Errorf("read %q, %v, want %q", got, err, c.want)
			}
		})
	}

	outside := filepath.Join(filepath.Dir(path), "outside")
	if err := errors.Join(os.WriteFile(outside, []byte("x\n"), 0o600), os.Symlink(outside, filepath.Join(path, "link")), d.MakeDir("folder")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"link", "../outside", "folder", "missing"} {
		if err := d.ReadLines(name, 8, func([]byte) { t.Errorf("%s gave a line", name) }, func() { t.Errorf("%s had a line skipped", name) }); err == nil {
			t.Errorf("%s was read", name)
		}
	}
}

// A read that fails partway says so, so the lines it gave aren't taken for the
// whole file.
func TestReadLinesFailingPartway(t *testing.T) {
	broken := errors.New("broken disk")
	var got []string
	err := readLines(io.MultiReader(strings.NewReader("one\ntw"), iotest.ErrReader(broken)), 8, func(line []byte) { got = append(got, string(line)) }, func() { got = append(got, "-") })
	if want := []string{"one\n", "tw"}; !errors.Is(err, broken) || !slices.Equal(got, want) {
		t.Errorf("read %q, %v, want %q, %v", got, err, want, broken)
	}
}

// A line too long to give is never held.
func TestReadLinesPastAnOverLongLine(t *testing.T) {
	d, path := openNew(t)
	const size = 32 << 20
	if err := os.WriteFile(filepath.Join(path, "log"), append(bytes.Repeat([]byte("x"), size), "\none\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	const max = 64 << 10
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	var got []string
	skipped := 0
	err := d.ReadLines("log", max, func(line []byte) { got = append(got, string(line)) }, func() { skipped++ })
	runtime.ReadMemStats(&after)
	if err != nil || skipped != 1 || !slices.Equal(got, []string{"one\n"}) {
		t.Fatalf("read %q, skipped %d, %v", got, skipped, err)
	}
	if took := after.TotalAlloc - before.TotalAlloc; took > 1<<20 {
		t.Errorf("reading past %d bytes took %d of memory", size, took)
	}
}

// A file takes the memory of its longest line, not of all of them.
func TestReadLinesOfALongFile(t *testing.T) {
	d, path := openNew(t)
	const size = 32 << 20
	line := strings.Repeat("x", 1023) + "\n"
	if err := os.WriteFile(filepath.Join(path, "log"), []byte(strings.Repeat(line, size/len(line))), 0o600); err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	n := 0
	err := d.ReadLines("log", 1<<20, func(line []byte) { n += len(line) }, func() { t.Error("a line was skipped") })
	runtime.ReadMemStats(&after)
	if err != nil || n != size {
		t.Fatalf("read %d bytes, %v", n, err)
	}
	if took := after.TotalAlloc - before.TotalAlloc; took > 1<<20 {
		t.Errorf("reading %d bytes took %d of memory", size, took)
	}
}
