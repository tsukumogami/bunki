// Package appdata is the only package in bunki-core that writes a file, and
// it writes only under the one data directory it was opened on.
//
// Open creates the directory owner-only when it's missing. When it's there,
// it must be a real directory, not a symlink, owned by the current user and
// with mode 0700, or bunki-core stops. Every later file operation goes
// through an os.Root handle on that directory, so none can follow a link out
// of it, and files are created 0600. An advisory lock on the directory's
// `lock` file keeps a second bunki-core off the same directory; the operating
// system drops it when the process ends, so a crash leaves no stale lock.
package appdata

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

// DirMode and FileMode are the modes of everything appdata creates.
const (
	DirMode  fs.FileMode = 0o700
	FileMode fs.FileMode = 0o600
)

// lockName is the file the advisory lock is taken on.
const lockName = "lock"

// ErrLocked is returned when another bunki-core holds the directory's lock.
var ErrLocked = errors.New("another bunki-core is already using this data directory")

// Dir is an open data directory, locked for this process.
type Dir struct {
	path string
	root *os.Root
	lock *os.File
}

// Open checks or creates the data directory at path, which must be absolute,
// opens it and takes its lock. Every error names the path.
func Open(path string) (*Dir, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		// Only the directory itself is made: a missing parent is an error,
		// so bunki-core never creates a directory it wasn't told about.
		if err := os.Mkdir(path, DirMode); err != nil {
			return nil, fmt.Errorf("can't create the data directory %s: %w", path, err)
		}
		// The umask may have taken bits off; set the mode exactly.
		if err := os.Chmod(path, DirMode); err != nil {
			return nil, fmt.Errorf("can't make the data directory %s owner-only: %w", path, err)
		}
		info, err = os.Lstat(path)
	}
	if err != nil {
		return nil, fmt.Errorf("can't read the data directory %s: %w", path, err)
	}
	if err := check(path, info); err != nil {
		return nil, err
	}

	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, fmt.Errorf("can't open the data directory %s: %w", path, err)
	}
	// The path could have been swapped between the check and the open; the
	// handle must be the directory that was checked.
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		_ = root.Close()
		return nil, fmt.Errorf("the data directory %s changed while it was being opened", path)
	}

	lock, err := root.OpenFile(lockName, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, FileMode)
	if err != nil {
		_ = root.Close()
		return nil, fmt.Errorf("can't open the lock file in %s: %w", path, err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = lock.Close()
		_ = root.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("%s: %w", path, ErrLocked)
		}
		return nil, fmt.Errorf("can't lock the data directory %s: %w", path, err)
	}
	return &Dir{path: path, root: root, lock: lock}, nil
}

// check refuses a data directory that is a symlink, isn't a directory, isn't
// owned by the current user or isn't mode 0700.
func check(path string, info fs.FileInfo) error {
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		return fmt.Errorf("the data directory %s is a symlink; give the directory itself", path)
	case !info.IsDir():
		return fmt.Errorf("the data directory %s isn't a directory", path)
	case info.Mode().Perm() != DirMode:
		return fmt.Errorf("the data directory %s has mode %04o; it must be 0700, readable only by you", path, info.Mode().Perm())
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) != os.Getuid() {
		return fmt.Errorf("the data directory %s isn't owned by you", path)
	}
	return nil
}

// Path is the directory Open was given.
func (d *Dir) Path() string { return d.path }

// Close releases the lock and the directory handle.
func (d *Dir) Close() error {
	return errors.Join(d.lock.Close(), d.root.Close())
}
