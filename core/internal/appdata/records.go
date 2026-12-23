package appdata

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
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
