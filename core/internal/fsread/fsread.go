// Package fsread is the only package in bunki-core that touches the file
// system, and it only reads. Every open is read-only, doesn't follow a final
// symlink and doesn't block on a FIFO, and every read is capped.
package fsread

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Caps bounds a Lines read: MaxBytes is the most it reads from the file, and
// a line longer than MaxLine bytes is skipped.
type Caps struct {
	MaxBytes int64
	MaxLine  int
}

// RecordCaps are the caps for a harness record: 256 MB per file, 16 MB per
// line.
var RecordCaps = Caps{MaxBytes: 256 << 20, MaxLine: 16 << 20}

// ErrNotRegular is returned when the path names something other than a
// regular file, such as a directory or a FIFO.
var ErrNotRegular = errors.New("not a regular file")

// Lines reads the file at path and calls fn with each complete line, without
// its line ending. A last line with no newline may still be being written, so
// it's held back. A line longer than c.MaxLine is skipped, and reading stops
// after c.MaxBytes. The slice fn receives is reused for the next line, so fn
// must copy anything it keeps. Returning false from fn stops the read.
//
// A missing file returns an error that matches fs.ErrNotExist.
func Lines(path string, c Caps, fn func(line []byte) bool) error {
	_, err := LinesFrom(path, c, 0, func(line []byte, _ int64) bool { return fn(line) }, nil)
	return err
}

// ErrNotLineStart is returned by LinesFrom and LinesBack for an offset that
// isn't the start of a line in the file: past its end, or not just after a
// newline.
var ErrNotLineStart = errors.New("the offset isn't the start of a line")

// openRecord opens the file at path read-only, without following a final
// symlink or blocking on a FIFO, and checks it's a regular file.
func openRecord(path string) (*os.File, fs.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		f.Close()
		return nil, nil, fmt.Errorf("%s: %w", path, ErrNotRegular)
	}
	return f, info, nil
}

// lineStart checks that offset at is the start of a line of f, whose size is
// size: 0, or just after a newline, and not past the end.
func lineStart(f *os.File, size, at int64) error {
	if at < 0 || at > size {
		return ErrNotLineStart
	}
	if at == 0 {
		return nil
	}
	var b [1]byte
	if _, err := f.ReadAt(b[:], at-1); err != nil {
		return err
	}
	if b[0] != '\n' {
		return ErrNotLineStart
	}
	return nil
}

// LinesFrom is Lines starting at offset start, which must be the start of a
// line (ErrNotLineStart otherwise). fn also gets the offset each line starts
// at. For a line it skips, it calls skipped, unless that's nil, with the
// offset the line starts at and nothing of what it held; returning false from
// it stops the read too. c.MaxBytes bounds what's read from start on. It
// returns the offset just past the last complete line it read or skipped,
// which is start when there was none.
func LinesFrom(path string, c Caps, start int64, fn func(line []byte, at int64) bool, skipped func(at int64) bool) (int64, error) {
	f, info, err := openRecord(path)
	if err != nil {
		return start, err
	}
	defer f.Close()
	if err := lineStart(f, info.Size(), start); err != nil {
		return start, err
	}

	r := bufio.NewReaderSize(io.NewSectionReader(f, start, c.MaxBytes), 64<<10)
	var line []byte
	skipping := false
	at, pos := start, start
	for {
		chunk, err := r.ReadSlice('\n')
		pos += int64(len(chunk))
		if len(chunk) > 0 && !skipping {
			if len(line)+len(chunk) > c.MaxLine+1 {
				skipping = true
				line = line[:0]
			} else {
				line = append(line, chunk...)
			}
		}
		switch {
		case err == nil:
			lineAt := at
			at = pos
			more := true
			switch {
			case !skipping:
				more = fn(bytes.TrimRight(line, "\r\n"), lineAt)
			case skipped != nil:
				more = skipped(lineAt)
			}
			if !more {
				return at, nil
			}
			line = line[:0]
			skipping = false
		case errors.Is(err, bufio.ErrBufferFull):
			// The line goes on past the buffer; keep collecting it.
		case errors.Is(err, io.EOF):
			// Whatever is left has no newline yet and is held back.
			return at, nil
		default:
			return at, err
		}
	}
}

// backChunk is how much LinesBack reads at a time.
const backChunk = 64 << 10

// LinesBack reads the file at path backward and calls fn with each complete
// line before offset end, last line first, with the offset it starts at. A
// negative end means the file's end, where a last line with no newline is
// held back; any other end must be the start of a line (ErrNotLineStart
// otherwise). A line longer than c.MaxLine is skipped, and skipped called with
// its offset as LinesFrom does. Reading stops after c.MaxBytes, leaving out
// the line that cut short, for which neither is called. Returning false from
// fn or skipped stops the read. fn may keep the slice it receives.
//
// A missing file returns an error that matches fs.ErrNotExist.
func LinesBack(path string, c Caps, end int64, fn func(line []byte, at int64) bool, skipped func(at int64) bool) error {
	f, info, err := openRecord(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if end < 0 {
		end = info.Size()
	} else if err := lineStart(f, info.Size(), end); err != nil {
		return err
	}

	buf := make([]byte, backChunk)
	// parts hold the line being collected, last part first: what lies
	// between the newline found last and the one before it, which isn't
	// found yet. started says a newline has been found, so the bytes after
	// it, the held-back last line, are behind.
	var parts [][]byte
	held := 0
	started, skipping := false, false
	emit := func(at int64) bool {
		if skipping {
			return skipped == nil || skipped(at)
		}
		line := make([]byte, 0, held)
		for i := len(parts) - 1; i >= 0; i-- {
			line = append(line, parts[i]...)
		}
		return fn(bytes.TrimRight(line, "\r\n"), at)
	}
	keep := func(b []byte) {
		if skipping || len(b) == 0 {
			return
		}
		if held+len(b) > c.MaxLine {
			skipping = true
			parts, held = nil, 0
			return
		}
		parts = append(parts, bytes.Clone(b))
		held += len(b)
	}
	pos, read := end, int64(0)
	for pos > 0 {
		n := min(int64(backChunk), pos, c.MaxBytes-read)
		if n <= 0 {
			return nil
		}
		pos -= n
		read += n
		data := buf[:n]
		if _, err := f.ReadAt(data, pos); err != nil {
			return err
		}
		i := len(data)
		for {
			j := bytes.LastIndexByte(data[:i], '\n')
			if j < 0 {
				if started {
					keep(data[:i])
				}
				break
			}
			if started {
				keep(data[j+1 : i])
				if !emit(pos + int64(j) + 1) {
					return nil
				}
			}
			started = true
			parts, held, skipping = nil, 0, false
			i = j
		}
	}
	if started {
		emit(0)
	}
	return nil
}

// Resolve returns path with every symlink in it resolved. A missing path
// returns an error that matches fs.ErrNotExist.
func Resolve(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}

// Stat describes the file at path, following symlinks.
func Stat(path string) (fs.FileInfo, error) {
	return os.Stat(path)
}

// Lstat describes the file at path without following a final symlink, so a
// symlink reports as one. It opens nothing, so a FIFO at path can't block it.
// A missing path returns an error that matches fs.ErrNotExist.
func Lstat(path string) (fs.FileInfo, error) {
	return os.Lstat(path)
}

// ErrTooLarge is returned by ReadSmall when the file holds more than the
// limit.
var ErrTooLarge = errors.New("file is larger than the read limit")

// ReadSmall reads the whole of the small file at path, opened the same way
// Lines opens a file. A file holding more than limit bytes returns an error
// matching ErrTooLarge and no content.
func ReadSmall(path string, limit int64) ([]byte, error) {
	return readSmall(path, limit, func(fs.FileInfo) error { return nil })
}

// ErrNotPrivate is returned by ReadPrivate when the file's mode lets its group
// or everyone read, change or run it.
var ErrNotPrivate = errors.New("other users can read or change the file")

// ReadPrivate is ReadSmall for a file only its owner may use: any other returns
// an error matching ErrNotPrivate and no content. The mode is the opened file's
// own, so a file put in its place meanwhile isn't read in its name.
func ReadPrivate(path string, limit int64) ([]byte, error) {
	return readSmall(path, limit, func(info fs.FileInfo) error {
		if info.Mode().Perm()&0o077 != 0 {
			return fmt.Errorf("%s: %w", path, ErrNotPrivate)
		}
		return nil
	})
}

// readSmall is ReadSmall for a file whose description check accepts.
func readSmall(path string, limit int64, check func(fs.FileInfo) error) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readOpened(f, path, limit, check)
}

// opened is what readOpened uses of a file, so that a test can give it one that
// can't be described or read, as a file on a network drive can turn out to be.
type opened interface {
	io.Reader
	Stat() (fs.FileInfo, error)
}

// readOpened is readSmall once the file at path is opened as f.
func readOpened(f opened, path string, limit int64, check func(fs.FileInfo) error) ([]byte, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: %w", path, ErrNotRegular)
	}
	if err := check(info); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s: %w", path, ErrTooLarge)
	}
	return data, nil
}

// ErrSize is returned by Ends for a file that hasn't the size it should have.
var ErrSize = errors.New("the file has another size")

// Ends reads the first and the last each bytes of the file at path, opened the
// same way Lines opens a file, or the whole of it as head when it holds no more
// than both. The file has to hold size bytes: any other gives an error matching
// ErrSize and no content.
func Ends(path string, size int64, each int) (head, tail []byte, err error) {
	f, info, err := openRecord(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	if info.Size() != size {
		return nil, nil, fmt.Errorf("%s: %w", path, ErrSize)
	}
	if size <= 2*int64(each) {
		head = make([]byte, size)
	} else {
		head, tail = make([]byte, each), make([]byte, each)
	}
	if _, err := io.ReadFull(io.NewSectionReader(f, 0, size), head); err != nil {
		return nil, nil, err
	}
	if _, err := io.ReadFull(io.NewSectionReader(f, size-int64(len(tail)), int64(len(tail))), tail); err != nil {
		return nil, nil, err
	}
	return head, tail, nil
}

// List returns the names of the regular files in dir whose names end in
// suffix, sorted. Symlinks, directories and other entries are left out. A
// missing dir returns an error that matches fs.ErrNotExist.
func List(dir, suffix string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), suffix) {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// Names returns the names of every entry in dir, in the order the system
// lists them, without looking any entry up. That is what /dev/fd needs: on
// macOS a lookup of an entry whose descriptor closed while the directory
// was read fails the whole read (bunki#73), and the descriptor this read
// opens is one of those entries.
func Names(dir string) ([]string, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Readdirnames(-1)
}

// Dirs returns the names of the directories in dir, sorted. Symlinks and
// every other kind of entry are left out. A missing dir returns an error that
// matches fs.ErrNotExist.
func Dirs(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}
