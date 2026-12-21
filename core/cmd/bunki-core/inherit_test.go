package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
)

// TestEndToEndInheritedDescriptors starts a built bunki-core, named by
// BUNKI_CORE_BIN, with a file open on its descriptor 3 without close-on-exec,
// the way the desktop app's Electron process hands bunki-core the
// descriptors it opened that way on Linux (app.asar, files under the app's
// folder, the DevTools listening socket). The niwa bunki-core runs for its
// version probe must not hold that file: a niwa that outlives the app, as
// its observer does, would otherwise keep the window's files and sockets
// open after the app quits. bunki-core still holds the file itself; only
// what passes on to its children changes.
//
// The niwa here is a small Go program the test builds. It compares each of
// its descriptors 0 to 63 with the inherited file by device and inode, after
// opening the file once itself, so the test knows the check can see a held
// file at all.
func TestEndToEndInheritedDescriptors(t *testing.T) {
	bin := os.Getenv("BUNKI_CORE_BIN")
	if bin == "" {
		t.Skip("set BUNKI_CORE_BIN to a built bunki-core to run the end-to-end test")
	}
	root := t.TempDir()
	heldPath := filepath.Join(root, "held")
	if err := os.WriteFile(heldPath, []byte("held\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	report := filepath.Join(root, "niwa-fds")
	niwaDir := filepath.Join(root, "bin")
	if err := os.Mkdir(niwaDir, 0o700); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "standin.go")
	if err := os.WriteFile(src, []byte(fmt.Sprintf(standInNiwa, heldPath, report)), 0o600); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-o", filepath.Join(niwaDir, "niwa"), src)
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the stand-in niwa: %v\n%s", err, out)
	}

	held, err := os.Open(heldPath)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	cmd := exec.Command(bin, "--port", "0", "--data-dir", filepath.Join(root, "data"), "--exit-with-stdin")
	cmd.Env = []string{"HOME=" + root, "PATH=" + niwaDir}
	// os/exec gives each of these to the child as descriptor 3 onward,
	// without close-on-exec.
	cmd.ExtraFiles = []*os.File{held}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })

	// The version probe runs before bunki-core prints its address.
	readLines(t, stdout, 1)
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
	case <-time.After(api.ShutdownLimit + time.Second):
		t.Fatalf("bunki-core still running after stdin closed, stderr %q", stderr.String())
	}

	data, err := os.ReadFile(report)
	if err != nil {
		t.Fatalf("the stand-in niwa left no report, so bunki-core never ran it: %v; stderr %q", err, stderr.String())
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if !slices.Contains(lines, "done") {
		t.Fatalf("the stand-in niwa didn't finish its check: %q", lines)
	}
	if !slices.Contains(lines, "self") {
		t.Fatalf("the stand-in niwa didn't see the file it opened itself, so its check can't see a held file: %q", lines)
	}
	var inherited []string
	for _, line := range lines {
		if fd, ok := strings.CutPrefix(line, "held "); ok {
			inherited = append(inherited, fd)
		}
	}
	if len(inherited) > 0 {
		t.Errorf("want: niwa's process holds none of bunki's files; got: the niwa bunki-core ran held the file bunki-core inherited, on descriptor %s", strings.Join(inherited, ", "))
	}
}

// standInNiwa is the stand-in niwa's source, given the inherited file's path
// and the report's. It appends "self" for the descriptor it opened itself,
// "held <n>" for any other descriptor that is the file, then "done", and
// exits 2, which bunki-core reads as a niwa it can't use and starts anyway.
const standInNiwa = `package main

import (
	"fmt"
	"os"
	"syscall"
)

func main() {
	var want syscall.Stat_t
	if err := syscall.Stat(%q, &want); err != nil {
		os.Exit(3)
	}
	report, err := os.OpenFile(%q, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		os.Exit(3)
	}
	self, err := syscall.Open(%[1]q, syscall.O_RDONLY, 0)
	if err != nil {
		os.Exit(3)
	}
	for fd := 0; fd < 64; fd++ {
		var st syscall.Stat_t
		if syscall.Fstat(fd, &st) != nil || st.Dev != want.Dev || st.Ino != want.Ino {
			continue
		}
		if fd == self {
			fmt.Fprintln(report, "self")
		} else {
			fmt.Fprintf(report, "held %%d\n", fd)
		}
	}
	fmt.Fprintln(report, "done")
	os.Exit(2)
}
`
