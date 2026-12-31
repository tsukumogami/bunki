package fsread

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
)

func collect(t *testing.T, path string, c Caps) []string {
	t.Helper()
	var got []string
	err := Lines(path, c, func(line []byte) bool {
		got = append(got, string(line))
		return true
	})
	if err != nil {
		t.Fatalf("Lines(%q): %v", path, err)
	}
	return got
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "record.jsonl")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLinesHoldsBackUnterminatedLastLine(t *testing.T) {
	path := writeFile(t, "one\ntwo\r\nthree")
	got := collect(t, path, RecordCaps)
	want := []string{"one", "two"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestLinesSkipsLongLines(t *testing.T) {
	long := strings.Repeat("x", 100)
	path := writeFile(t, "short\n"+long+"\nafter\n")
	got := collect(t, path, Caps{MaxBytes: 1 << 20, MaxLine: 10})
	want := []string{"short", "after"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestLinesSkipsLinesLongerThanTheBuffer(t *testing.T) {
	long := strings.Repeat("y", 200<<10)
	path := writeFile(t, long+"\nkept\n")
	got := collect(t, path, Caps{MaxBytes: 1 << 20, MaxLine: 1 << 10})
	if len(got) != 1 || got[0] != "kept" {
		t.Fatalf("got %d lines, want only %q", len(got), "kept")
	}
}

func TestLinesStopsAtMaxBytes(t *testing.T) {
	path := writeFile(t, "aaaa\nbbbb\ncccc\n")
	got := collect(t, path, Caps{MaxBytes: 7, MaxLine: 100})
	if len(got) != 1 || got[0] != "aaaa" {
		t.Fatalf("got %q, want only the first line", got)
	}
}

func TestLinesStopsWhenAsked(t *testing.T) {
	path := writeFile(t, "a\nb\nc\n")
	n := 0
	err := Lines(path, RecordCaps, func([]byte) bool {
		n++
		return false
	})
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v, want one call and no error", n, err)
	}
}

func TestLinesMissingFile(t *testing.T) {
	err := Lines(filepath.Join(t.TempDir(), "missing.jsonl"), RecordCaps, func([]byte) bool { return true })
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want fs.ErrNotExist", err)
	}
}

func TestLinesRefusesDirectory(t *testing.T) {
	err := Lines(t.TempDir(), RecordCaps, func([]byte) bool { return true })
	if !errors.Is(err, ErrNotRegular) {
		t.Fatalf("got %v, want ErrNotRegular", err)
	}
}

func TestLinesDoesNotFollowFinalSymlink(t *testing.T) {
	target := writeFile(t, "secret\n")
	link := filepath.Join(t.TempDir(), "link.jsonl")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	err := Lines(link, RecordCaps, func([]byte) bool { return true })
	if err == nil {
		t.Fatal("Lines followed a final symlink")
	}
}

func TestResolve(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	got, err := Resolve(link)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("Resolve = %q, want %q", got, want)
	}
	if _, err := Resolve(filepath.Join(dir, "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want fs.ErrNotExist", err)
	}
}

func TestReadSmall(t *testing.T) {
	path := writeFile(t, `{"session_id":"s1"}`)
	got, err := ReadSmall(path, 64)
	if err != nil || string(got) != `{"session_id":"s1"}` {
		t.Fatalf("ReadSmall = %q, %v", got, err)
	}
	if _, err := ReadSmall(path, 5); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v, want ErrTooLarge", err)
	}
	if _, err := ReadSmall(t.TempDir(), 64); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("got %v, want ErrNotRegular for a directory", err)
	}
	link := filepath.Join(t.TempDir(), "link.json")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSmall(link, 64); err == nil {
		t.Fatal("ReadSmall followed a final symlink")
	}
}

// failing is an opened file that can't be described when stat is set, and
// otherwise gives some of its content and then fails with read.
type failing struct {
	*os.File
	stat, read error
}

func (f failing) Stat() (fs.FileInfo, error) {
	if f.stat != nil {
		return nil, f.stat
	}
	return f.File.Stat()
}

func (f failing) Read(p []byte) (int, error) { return copy(p, "made-up"), f.read }

// A file that opens and then can't be described, or can't be read to its end,
// gives the error and no content.
func TestAFileThatFailsOnceOpenedGivesNoContent(t *testing.T) {
	path := writeFile(t, "made-up")
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	accept := func(fs.FileInfo) error { return nil }
	for name, broken := range map[string]failing{
		"described": {File: f, stat: syscall.EIO},
		"read":      {File: f, read: syscall.EIO},
	} {
		if got, err := readOpened(broken, path, 64, accept); !errors.Is(err, syscall.EIO) || got != nil {
			t.Errorf("a file that can't be %s: %q, %v; want its error and no content", name, got, err)
		}
	}
}

func TestReadPrivateReadsOnlyAFileOfItsOwnersAlone(t *testing.T) {
	path := writeFile(t, "{}")
	for mode, private := range map[os.FileMode]bool{0o600: true, 0o400: true, 0o640: false, 0o604: false, 0o620: false, 0o601: false} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		got, err := ReadPrivate(path, 64)
		if private && (err != nil || string(got) != "{}") {
			t.Errorf("mode %o: %q, %v", mode, got, err)
		}
		if !private && (!errors.Is(err, ErrNotPrivate) || got != nil) {
			t.Errorf("mode %o: %q, %v; want ErrNotPrivate", mode, got, err)
		}
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadPrivate(path, 1); !errors.Is(err, ErrTooLarge) {
		t.Errorf("over the limit: %v", err)
	}
	link := filepath.Join(t.TempDir(), "link.json")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadPrivate(link, 64); err == nil {
		t.Error("ReadPrivate followed a final symlink")
	}
}

func TestListKeepsRegularFilesWithTheSuffix(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b.json", "a.json", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "dir.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "a.json"), filepath.Join(dir, "link.json")); err != nil {
		t.Fatal(err)
	}
	got, err := List(dir, ".json")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, "|") != "a.json|b.json" {
		t.Fatalf("List = %q, want only the two regular .json files, sorted", got)
	}
	if _, err := List(filepath.Join(dir, "missing"), ".json"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want fs.ErrNotExist", err)
	}
}

func TestStat(t *testing.T) {
	info, err := Stat(t.TempDir())
	if err != nil || !info.IsDir() {
		t.Fatalf("Stat = %v, %v", info, err)
	}
}

func TestLstatDoesNotFollowOrOpen(t *testing.T) {
	target := writeFile(t, "inside\n")
	dir := t.TempDir()

	link := filepath.Join(dir, "link.jsonl")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	info, err := Lstat(link)
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Fatalf("Lstat(symlink) = %v, %v; want a symlink", info, err)
	}

	info, err = Lstat(target)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("Lstat(regular file) = %v, %v", info, err)
	}

	fifo := filepath.Join(dir, "fifo.jsonl")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan fs.FileInfo, 1)
	go func() {
		info, _ := Lstat(fifo)
		done <- info
	}()
	select {
	case info := <-done:
		if info == nil || info.Mode()&fs.ModeNamedPipe == 0 {
			t.Fatalf("Lstat(fifo) = %v, want a named pipe", info)
		}
	case <-time.After(time.Second):
		t.Fatal("Lstat blocked on a FIFO")
	}

	if _, err := Lstat(filepath.Join(dir, "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Lstat(missing) = %v, want fs.ErrNotExist", err)
	}
}

func TestNamesListsEveryEntry(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// A dangling link: listing it must not look it up.
	if err := os.Symlink(filepath.Join(dir, "gone"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	got, err := Names(dir)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(got)
	if strings.Join(got, "|") != "file|link|sub" {
		t.Fatalf("Names = %q, want every entry", got)
	}
	if _, err := Names(filepath.Join(dir, "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want fs.ErrNotExist", err)
	}
}

func TestDirsKeepsOnlyDirectories(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b", "a"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "a"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	got, err := Dirs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, "|") != "a|b" {
		t.Fatalf("Dirs = %q, want only the two directories, sorted", got)
	}
	if _, err := Dirs(filepath.Join(dir, "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want fs.ErrNotExist", err)
	}
}

func TestEnds(t *testing.T) {
	path := writeFile(t, "abcdefgh")
	for _, c := range []struct {
		each       int
		head, tail string
	}{
		{3, "abc", "fgh"},
		{4, "abcdefgh", ""},
		{5, "abcdefgh", ""},
	} {
		head, tail, err := Ends(path, 8, c.each)
		if err != nil || string(head) != c.head || string(tail) != c.tail {
			t.Errorf("the ends of %d bytes are %q and %q (%v), want %q and %q", c.each, head, tail, err, c.head, c.tail)
		}
	}
}

func TestEndsRefuses(t *testing.T) {
	path := writeFile(t, "abcdefgh")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		path string
		size int64
	}{
		"a file with more":  {path, 7},
		"a file with less":  {path, 9},
		"a link":            {link, 8},
		"a folder":          {filepath.Dir(path), 8},
		"a file that isn't": {path + "x", 8},
	} {
		if head, tail, err := Ends(c.path, c.size, 2); err == nil || head != nil || tail != nil {
			t.Errorf("%s gives %q and %q (%v), want an error alone", name, head, tail, err)
		}
	}
	if _, _, err := Ends(path, 7, 2); !errors.Is(err, ErrSize) {
		t.Errorf("another size gives %v, want ErrSize", err)
	}
}
