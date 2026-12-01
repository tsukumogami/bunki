package fsread

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
