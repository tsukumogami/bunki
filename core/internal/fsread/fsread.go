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
	"os"
	"path/filepath"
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
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s: %w", path, ErrNotRegular)
	}

	r := bufio.NewReaderSize(io.LimitReader(f, c.MaxBytes), 64<<10)
	var line []byte
	skipping := false
	for {
		chunk, err := r.ReadSlice('\n')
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
			if !skipping {
				if !fn(bytes.TrimRight(line, "\r\n")) {
					return nil
				}
			}
			line = line[:0]
			skipping = false
		case errors.Is(err, bufio.ErrBufferFull):
			// The line goes on past the buffer; keep collecting it.
		case errors.Is(err, io.EOF):
			// Whatever is left has no newline yet and is held back.
			return nil
		default:
			return err
		}
	}
}

// Resolve returns path with every symlink in it resolved. A missing path
// returns an error that matches fs.ErrNotExist.
func Resolve(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}
