package niwarun

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// closeOnExec reports whether fd has FD_CLOEXEC set.
func closeOnExec(t *testing.T, fd int) bool {
	t.Helper()
	flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), syscall.F_GETFD, 0)
	if errno != 0 {
		t.Fatalf("fcntl(%d, F_GETFD): %v", fd, errno)
	}
	return flags&syscall.FD_CLOEXEC != 0
}

// A descriptor held without close-on-exec, as one inherited from the
// desktop app is, is marked close-on-exec and left open; standard input,
// output and error are left as they are.
func TestKeepInheritedFromChildren(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "held"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	// dup gives a descriptor without close-on-exec.
	fd, err := syscall.Dup(int(f.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	if closeOnExec(t, fd) {
		t.Fatalf("descriptor %d is close-on-exec before the call; the test can't show anything", fd)
	}
	stdio := map[int]bool{}
	for i := 0; i <= 2; i++ {
		stdio[i] = closeOnExec(t, i)
	}

	if err := KeepInheritedFromChildren(); err != nil {
		t.Fatal(err)
	}

	if !closeOnExec(t, fd) {
		t.Errorf("descriptor %d isn't close-on-exec after the call", fd)
	}
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		t.Errorf("descriptor %d was closed: %v", fd, err)
	}
	for i := 0; i <= 2; i++ {
		if got := closeOnExec(t, i); got != stdio[i] {
			t.Errorf("descriptor %d's close-on-exec changed from %v to %v", i, stdio[i], got)
		}
	}
}
