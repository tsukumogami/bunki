// Package appdata is the only package in bunki-core that writes a file, and
// it writes only under the one data directory it was opened on. Other
// packages write there through Dir's methods: MakeDir, WriteFile, which
// replaces a file atomically, AppendLine, which adds to a log, CopyID, which
// writes its file once, and Remove.
//
// Open creates the directory owner-only when it's missing. When it's there,
// it must be a real directory, not a symlink, owned by the current user and
// with mode 0700, or bunki-core stops. Every later file operation goes
// through an os.Root handle on that directory, so none can follow a link out
// of it, and files are created 0600. An advisory lock on the directory's
// `lock` file keeps a second bunki-core off the same directory; the operating
// system drops it when the process ends, so a crash leaves no stale lock. A
// second lock, on `cleaning`, says that the bunki-core holding the first is only
// waiting for niwa to clean up; it's dropped the same way.
package appdata

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"syscall"
	"time"
)

// DirMode and FileMode are the modes of everything appdata creates.
const (
	DirMode  fs.FileMode = 0o700
	FileMode fs.FileMode = 0o600
)

// lockName is the file the advisory lock is taken on.
const lockName = "lock"

// cleaningName is the file whose advisory lock Cleaning takes. The lock is the
// record, not the file, which stays behind empty and means nothing.
const cleaningName = "cleaning"

// ErrLocked is returned when another bunki-core holds the directory's lock.
var ErrLocked = errors.New("another bunki-core is already using this data directory")

// ErrCleaning is returned when the bunki-core holding the directory's lock has
// been told to stop and waits only for niwa to clean up (Cleaning). The desktop
// app knows it by this text (FINISHING_ERROR in desktop/src/main/core.ts).
var ErrCleaning = errors.New("an earlier bunki-core is still waiting for niwa to clean up; start bunki-core again in a few seconds")

// Dir is an open data directory, locked for this process.
type Dir struct {
	path string
	root *os.Root
	lock *os.File
	// cleaning holds the lock Cleaning took, or is nil.
	cleaning *os.File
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
	err = tryLock(lock, syscall.LOCK_EX)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		if isCleaning(root) {
			err = ErrCleaning
		} else if err = tryLock(lock, syscall.LOCK_EX); errors.Is(err, syscall.EWOULDBLOCK) {
			// The holder may have ended its clean-up and gone between the
			// two looks, so ErrLocked takes a second refusal.
			err = ErrLocked
		}
	}
	if err != nil {
		_ = lock.Close()
		_ = root.Close()
		if errors.Is(err, ErrLocked) || errors.Is(err, ErrCleaning) {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return nil, fmt.Errorf("can't lock the data directory %s: %w", path, err)
	}
	return &Dir{path: path, root: root, lock: lock}, nil
}

// tryLock takes f's advisory lock without waiting: syscall.EWOULDBLOCK means
// another process holds one that excludes it.
func tryLock(f *os.File, how int) error {
	return syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB)
}

// isCleaning reports whether the process holding the directory's lock holds
// the clean-up lock too. It asks for a shared lock, so two bunki-cores asking
// at once don't take each other for the holder.
func isCleaning(root *os.Root) bool {
	f, err := root.OpenFile(cleaningName, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	return errors.Is(tryLock(f, syscall.LOCK_SH), syscall.EWOULDBLOCK)
}

// Cleaning records, until Close or the end of the process, that this
// bunki-core has been told to stop and only waits for niwa to clean up, so an
// Open meanwhile is refused with ErrCleaning. Call it at most once.
func (d *Dir) Cleaning() error {
	f, err := d.root.OpenFile(cleaningName, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, FileMode)
	if err != nil {
		return fmt.Errorf("can't open %s in %s: %w", cleaningName, d.path, err)
	}
	// Another bunki-core looking at the lock (isCleaning) holds it for a
	// moment, so a refusal is tried again, but never waited on for long.
	for range 20 {
		if err = tryLock(f, syscall.LOCK_EX); !errors.Is(err, syscall.EWOULDBLOCK) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err != nil {
		_ = f.Close()
		return fmt.Errorf("can't lock %s in %s: %w", cleaningName, d.path, err)
	}
	d.cleaning = f
	return nil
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

// Close releases the locks and the directory handle, the directory's lock
// first: the other way round, an Open in between would find the clean-up over
// and the directory still in use. When both go between Open's two looks, its
// second try gets the directory.
func (d *Dir) Close() error {
	err := d.lock.Close()
	if d.cleaning != nil {
		err = errors.Join(err, d.cleaning.Close())
	}
	return errors.Join(err, d.root.Close())
}

// ErrTooLarge is returned by ReadFile for a file longer than its limit, and by
// ReadLines for a line longer than its.
var ErrTooLarge = errors.New("the file, or a line of it, is larger than bunki reads")

// TmpSuffix is what WriteFile adds to a name for the temporary file it
// writes before renaming it into place, so a reader of the directory can tell
// one left by a crash from a real file.
const TmpSuffix = ".tmp"

// MakeDir makes the subdirectory name, owner-only (0700), when it's missing.
// When it's there it must be a real directory, not a symlink; its group and
// other permissions are taken away, and none is added, so a directory the
// person made read-only stays read-only and a write in it fails.
func (d *Dir) MakeDir(name string) error {
	mode := DirMode
	err := d.root.Mkdir(name, DirMode)
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("can't create %s in %s: %w", name, d.path, err)
	}
	existed := err != nil
	info, err := d.root.Lstat(name)
	if err != nil {
		return fmt.Errorf("can't read %s in %s: %w", name, d.path, err)
	}
	if !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("%s in %s isn't a directory", name, d.path)
	}
	if existed {
		mode = info.Mode().Perm() & DirMode
	}
	if err := d.root.Chmod(name, mode); err != nil {
		return fmt.Errorf("can't make %s in %s owner-only: %w", name, d.path, err)
	}
	return nil
}

// List names the regular files in the subdirectory dir, sorted.
func (d *Dir) List(dir string) ([]string, error) {
	f, err := d.root.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	entries, err := f.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

// ReadFile reads the regular file name, never following a symlink out of the
// data directory, and refuses one longer than max bytes.
func (d *Dir) ReadFile(name string, max int64) ([]byte, error) {
	f, err := d.openRegular(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, ErrTooLarge
	}
	return data, nil
}

// openRegular opens the regular file name to read. The root follows a symlink
// inside the data directory, O_NOFOLLOW or not, and refuses one that leads out
// of it.
func (d *Dir) openRegular(name string) (*os.File, error) {
	f, err := d.root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("%s isn't a regular file", name)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// WriteFile replaces the file name with data atomically: it writes a
// temporary file beside it, owner-only, syncs it, renames it into place and
// syncs the directory. A reader sees the old content or the new, never part
// of either.
func (d *Dir) WriteFile(name string, data []byte) error {
	tmp := name + TmpSuffix
	f, err := d.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, FileMode)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	serr := f.Sync()
	cerr := f.Close()
	if err := errors.Join(werr, serr, cerr); err != nil {
		_ = d.root.Remove(tmp)
		return err
	}
	if err := d.root.Chmod(tmp, FileMode); err != nil {
		_ = d.root.Remove(tmp)
		return err
	}
	if err := d.root.Rename(tmp, name); err != nil {
		_ = d.root.Remove(tmp)
		return err
	}
	return d.syncDir(filepath.Dir(name))
}

// Remove removes the file name; a file already gone isn't an error.
func (d *Dir) Remove(name string) error {
	err := d.root.Remove(name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return d.syncDir(filepath.Dir(name))
}

// syncDir syncs the subdirectory dir, so a rename or removal in it lasts.
func (d *Dir) syncDir(dir string) error {
	f, err := d.root.OpenFile(dir, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	serr := f.Sync()
	return errors.Join(serr, f.Close())
}
