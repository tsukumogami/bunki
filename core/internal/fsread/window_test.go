package fsread

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type placed struct {
	line string
	at   int64
}

// skippedLine stands in what back and from return for a line the read skipped.
const skippedLine = "(skipped)"

func back(t *testing.T, path string, c Caps, end int64) []placed {
	t.Helper()
	var got []placed
	err := LinesBack(path, c, end, func(line []byte, at int64) bool {
		got = append(got, placed{string(line), at})
		return true
	}, func(at int64) bool {
		got = append(got, placed{skippedLine, at})
		return true
	})
	if err != nil {
		t.Fatalf("LinesBack(%q, %d): %v", path, end, err)
	}
	return got
}

func from(t *testing.T, path string, c Caps, start int64) ([]placed, int64) {
	t.Helper()
	var got []placed
	end, err := LinesFrom(path, c, start, func(line []byte, at int64) bool {
		got = append(got, placed{string(line), at})
		return true
	}, func(at int64) bool {
		got = append(got, placed{skippedLine, at})
		return true
	})
	if err != nil {
		t.Fatalf("LinesFrom(%q, %d): %v", path, start, err)
	}
	return got, end
}

// lines builds a file of n lines of varied lengths, some longer than one
// backward chunk, and returns it with each line and its offset.
func lines(n int) (string, []placed) {
	var b strings.Builder
	var want []placed
	for i := range n {
		line := fmt.Sprintf("line %d %s", i, strings.Repeat("x", (i*7919)%(backChunk/3)))
		if i%40 == 0 {
			line += strings.Repeat("y", backChunk+5)
		}
		if i%3 == 0 {
			line += "\r"
		}
		want = append(want, placed{strings.TrimRight(line, "\r"), int64(b.Len())})
		b.WriteString(line + "\n")
	}
	return b.String(), want
}

func TestLinesBackReadsEveryLineAcrossChunks(t *testing.T) {
	content, want := lines(200)
	path := writeFile(t, content+"held back, no newline")
	got := back(t, path, RecordCaps, -1)
	slices.Reverse(got)
	if !slices.Equal(got, want) {
		t.Fatalf("LinesBack read %d lines, want %d, the same as forward", len(got), len(want))
	}
	fwd, end := from(t, path, RecordCaps, 0)
	if !slices.Equal(fwd, want) || end != int64(len(content)) {
		t.Fatalf("LinesFrom read %d lines ending at %d, want %d ending at %d", len(fwd), end, len(want), len(content))
	}
}

func TestLinesBackFromALineStart(t *testing.T) {
	content, want := lines(120)
	path := writeFile(t, content)
	end := want[77].at
	got := back(t, path, RecordCaps, end)
	slices.Reverse(got)
	if !slices.Equal(got, want[:77]) {
		t.Fatalf("LinesBack from line 77 read %d lines, want the 77 before it", len(got))
	}
	fwd, stop := from(t, path, RecordCaps, end)
	if !slices.Equal(fwd, want[77:]) || stop != int64(len(content)) {
		t.Fatalf("LinesFrom line 77 read %d lines, want %d", len(fwd), len(want)-77)
	}
}

func TestLinesBackSkipsLongLines(t *testing.T) {
	long := strings.Repeat("z", 3*backChunk)
	path := writeFile(t, "first\n"+long+"\nshort\n"+long[:20]+"\nlast\n")
	got := back(t, path, Caps{MaxBytes: 1 << 30, MaxLine: 10}, -1)
	want := []placed{
		{"last", int64(6 + len(long) + 1 + 6 + 21)}, {skippedLine, int64(6 + len(long) + 1 + 6)},
		{"short", int64(6 + len(long) + 1)}, {skippedLine, 6}, {"first", 0},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// A line as long as the limit is read and one a byte longer is skipped, the
// same in both directions, whether or not the line is longer than a chunk.
func TestTheLongestLineRead(t *testing.T) {
	for _, limit := range []int{10, backChunk - 1, backChunk, 2*backChunk + 3} {
		at, over := strings.Repeat("a", limit), strings.Repeat("b", limit+1)
		path := writeFile(t, at+"\n"+over+"\n"+at+"\n"+over+"\n"+over)
		n := int64(limit)
		want := []placed{{at, 0}, {skippedLine, n + 1}, {at, 2*n + 3}, {skippedLine, 3*n + 4}}
		c := Caps{MaxBytes: 1 << 30, MaxLine: limit}
		fwd, end := from(t, path, c, 0)
		if !slices.Equal(fwd, want) || end != 4*n+6 {
			t.Errorf("limit %d: LinesFrom gives other lines, or ends at %d, not %d", limit, end, 4*n+6)
		}
		got := back(t, path, c, -1)
		slices.Reverse(got)
		if !slices.Equal(got, want) {
			t.Errorf("limit %d: LinesBack gives other lines than LinesFrom", limit)
		}
	}
}

// A read stops at a skipped line when it's told to, and a nil skipped passes
// over it.
func TestASkippedLineStopsTheRead(t *testing.T) {
	path := writeFile(t, "a\ntoo long\nb\n")
	c := Caps{MaxBytes: 1 << 30, MaxLine: 3}
	for _, tc := range []struct {
		name      string
		skipped   func(int64) bool
		fwd, back string
	}{
		{"stop", func(int64) bool { return false }, "a", "b"},
		{"go on", func(int64) bool { return true }, "ab", "ba"},
		{"nil", nil, "ab", "ba"},
	} {
		got := ""
		keep := func(line []byte, _ int64) bool { got += string(line); return true }
		if _, err := LinesFrom(path, c, 0, keep, tc.skipped); err != nil || got != tc.fwd {
			t.Errorf("%s: LinesFrom read %q, %v; want %q", tc.name, got, err, tc.fwd)
		}
		got = ""
		if err := LinesBack(path, c, -1, keep, tc.skipped); err != nil || got != tc.back {
			t.Errorf("%s: LinesBack read %q, %v; want %q", tc.name, got, err, tc.back)
		}
	}
}

func TestLinesBackStopsAtMaxBytes(t *testing.T) {
	path := writeFile(t, "aaaa\nbbbb\ncccc\n")
	got := back(t, path, Caps{MaxBytes: 7, MaxLine: 100}, -1)
	if len(got) != 1 || got[0] != (placed{"cccc", 10}) {
		t.Fatalf("got %v, want only the last line", got)
	}
}

func TestLinesBackStopsWhenAsked(t *testing.T) {
	path := writeFile(t, "a\nb\nc\n")
	n := 0
	err := LinesBack(path, RecordCaps, -1, func([]byte, int64) bool {
		n++
		return false
	}, nil)
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v, want one call and no error", n, err)
	}
}

func TestLinesBackAndFromRefuseOffsetsInsideALine(t *testing.T) {
	path := writeFile(t, "one\ntwo\n")
	for _, at := range []int64{1, 5, 9, -2} {
		if err := LinesBack(path, RecordCaps, at, func([]byte, int64) bool { return true }, nil); at >= 0 && !errors.Is(err, ErrNotLineStart) {
			t.Errorf("LinesBack(%d) = %v, want ErrNotLineStart", at, err)
		}
		if _, err := LinesFrom(path, RecordCaps, at, func([]byte, int64) bool { return true }, nil); !errors.Is(err, ErrNotLineStart) {
			t.Errorf("LinesFrom(%d) = %v, want ErrNotLineStart", at, err)
		}
	}
	if got := back(t, path, RecordCaps, 8); len(got) != 2 {
		t.Errorf("LinesBack from the end offset read %v", got)
	}
	if got, end := from(t, path, RecordCaps, 8); len(got) != 0 || end != 8 {
		t.Errorf("LinesFrom the end read %v, end %d", got, end)
	}
}

func TestLinesBackRefusals(t *testing.T) {
	ok := func([]byte, int64) bool { return true }
	if err := LinesBack(filepath.Join(t.TempDir(), "missing.jsonl"), RecordCaps, -1, ok, nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: got %v, want fs.ErrNotExist", err)
	}
	if err := LinesBack(t.TempDir(), RecordCaps, -1, ok, nil); !errors.Is(err, ErrNotRegular) {
		t.Errorf("directory: got %v, want ErrNotRegular", err)
	}
	if _, err := LinesFrom(t.TempDir(), RecordCaps, 0, ok, nil); !errors.Is(err, ErrNotRegular) {
		t.Errorf("LinesFrom directory: got %v, want ErrNotRegular", err)
	}
	target := writeFile(t, "secret\n")
	link := filepath.Join(t.TempDir(), "link.jsonl")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := LinesBack(link, RecordCaps, -1, ok, nil); err == nil {
		t.Error("LinesBack followed a final symlink")
	}
	if _, err := LinesFrom(link, RecordCaps, 0, ok, nil); err == nil {
		t.Error("LinesFrom followed a final symlink")
	}
}
