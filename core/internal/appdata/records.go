package appdata

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
)

// CopyIDFile holds the id that tells this data directory's bunki from
// another.
const CopyIDFile = "copy-id"

var copyID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// CopyID returns the data directory's copy id, 128 random bits in hex, and
// writes it the first time. It never replaces one: niwa's holds name it, so a
// new id would leave this copy's sessions looking like another's. A file that
// doesn't hold an id is an error for the same reason.
func (d *Dir) CopyID() (string, error) {
	data, err := d.ReadFile(CopyIDFile, 64)
	if errors.Is(err, fs.ErrNotExist) {
		var b [16]byte
		if _, err := rand.Read(b[:]); err != nil {
			return "", err
		}
		id := hex.EncodeToString(b[:])
		if err := d.WriteFile(CopyIDFile, []byte(id+"\n")); err != nil {
			return "", fmt.Errorf("can't write %s in %s: %w", CopyIDFile, d.path, err)
		}
		return id, nil
	}
	if err != nil {
		return "", fmt.Errorf("can't read %s in %s: %w", CopyIDFile, d.path, err)
	}
	id := string(bytes.TrimSuffix(data, []byte("\n")))
	if !copyID.MatchString(id) {
		return "", fmt.Errorf("%s in %s doesn't hold a copy id", CopyIDFile, d.path)
	}
	return id, nil
}

// AppendLine adds line and a newline to the end of the file name, making it
// owner-only when it's missing, and syncs it. It changes nothing already
// there. When a crash or a full disk cut the last line short, it ends that
// line first, so only the cut line is lost.
func (d *Dir) AppendLine(name string, line []byte) error {
	if bytes.ContainsRune(line, '\n') {
		return errors.New("a log line can't hold a newline")
	}
	_, err := d.root.Lstat(name)
	created := errors.Is(err, fs.ErrNotExist)
	f, err := d.root.OpenFile(name, os.O_RDWR|os.O_APPEND|os.O_CREATE|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, FileMode)
	if err != nil {
		return err
	}
	err = appendLine(f, line)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if created {
		return d.syncDir(filepath.Dir(name))
	}
	return nil
}

// ReadLines gives each the lines of the regular file name in order, never
// following a symlink out of the data directory. A line comes with its newline,
// so one without is the last, cut short by a crash or a full disk. It's each's
// only until each returns: a file of any length takes the memory of its longest
// line. A line longer than max bytes, newline included, ends the reading with
// ErrTooLarge, once each has had the lines before it. So does a last line of
// max bytes with no newline: it would be longer with one. A read that fails
// partway returns its error, once each has had what came before.
func (d *Dir) ReadLines(name string, max int, each func(line []byte)) error {
	f, err := d.openRegular(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return readLines(f, max, each)
}

func readLines(r io.Reader, max int, each func(line []byte)) error {
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, max)
	lines.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			return i + 1, data[:i+1], nil
		}
		if atEOF && len(data) > 0 {
			return len(data), data, nil
		}
		return 0, nil, nil
	})
	for lines.Scan() {
		each(lines.Bytes())
	}
	if errors.Is(lines.Err(), bufio.ErrTooLong) {
		return ErrTooLarge
	}
	return lines.Err()
}

func appendLine(f *os.File, line []byte) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s isn't a regular file", f.Name())
	}
	var out []byte
	if size := info.Size(); size > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, size-1); err != nil {
			return err
		}
		if last[0] != '\n' {
			out = append(out, '\n')
		}
	}
	out = append(append(out, line...), '\n')
	if _, err := f.Write(out); err != nil {
		return err
	}
	return f.Sync()
}
