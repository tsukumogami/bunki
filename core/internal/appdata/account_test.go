package appdata

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/tools/offreal"
)

// dialArg runs the test binary as a dialer instead of the tests: given
// `appdata-dial <path>`, it dials the unix socket at path and prints "connected",
// "denied" for a permission error, or "failed: <error>".
const dialArg = "appdata-dial"

// sudoEnv, set to 1, asks for the part of TestListenHookRefusesAnotherAccount
// that runs a program as another account through sudo.
const sudoEnv = "BUNKI_TEST_SUDO"

func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == dialArg {
		conn, err := net.DialTimeout("unix", os.Args[2], 2*time.Second)
		switch {
		case err == nil:
			conn.Close()
			fmt.Println("connected")
		case errors.Is(err, syscall.EACCES) || errors.Is(err, os.ErrPermission):
			fmt.Println("denied")
		default:
			fmt.Printf("failed: %v\n", err)
		}
		os.Exit(0)
	}
	os.Exit(offreal.Run(m.Run))
}

// A connection to the hook socket from another user account is refused at
// the socket: the data directory is owner-only, so another account can't
// reach the name. The test runs a copy of itself as nobody through sudo, but
// starts sudo only under GitHub Actions or when BUNKI_TEST_SUDO=1 asks for it.
// Asked for, it skips with a reason when sudo can't run without a password
// here; under GitHub Actions, whose runners can, it fails instead, so CI can't
// skip it.
func TestListenHookRefusesAnotherAccount(t *testing.T) {
	// /tmp, resolved (on macOS it's a link to /private/tmp), is open to
	// every account, so only the data directory can refuse the other one.
	tmp, err := filepath.EvalSymlinks("/tmp")
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(tmp, "bunki-account")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	if err := os.Chmod(root, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "data")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	ln, err := d.ListenHook()
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	sock := filepath.Join(path, HookSocket)

	// What always holds: the socket sits in the data directory, which is
	// owner-only, a real directory and the person's own.
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := check(path, info); err != nil || info.Mode().Perm() != DirMode {
		t.Fatalf("the socket's directory is %v (%v), want owner-only", info.Mode(), err)
	}
	if filepath.Dir(sock) != path {
		t.Fatalf("the socket %s isn't in the data directory", sock)
	}

	inCI := os.Getenv("GITHUB_ACTIONS") == "true"
	if !inCI && os.Getenv(sudoEnv) != "1" {
		t.Skipf("sudo isn't started unless asked for, so another account isn't tried; set %s=1 to try it, as CI does without it", sudoEnv)
	}
	if err := exec.Command("sudo", "-n", "true").Run(); err != nil {
		if inCI {
			t.Fatalf("sudo can't run without a password, so another account can't be tried: %v", err)
		}
		t.Skipf("sudo can't run without a password here (%v), so another account can't be tried; CI runs it", err)
	}

	// A copy of this test binary the other account can run.
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(root, "probe")
	if err := copyFile(self, probe); err != nil {
		t.Fatal(err)
	}
	dial := func() string {
		t.Helper()
		out, err := exec.Command("sudo", "-n", "-u", "nobody", probe, dialArg, sock).CombinedOutput()
		if err != nil {
			t.Fatalf("running the probe as nobody: %v: %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if got := dial(); got != "denied" {
		t.Fatalf("nobody's dial of the hook socket: %s, want denied", got)
	}
	t.Log("nobody's dial of the hook socket in the owner-only data directory was denied")

	// The control: with the directory and the socket opened up, the same
	// dial connects, so the refusal above came from the data directory.
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(path, DirMode) }()
	if err := os.Chmod(sock, 0o777); err != nil {
		t.Fatal(err)
	}
	if got := dial(); got != "connected" {
		t.Fatalf("with the directory opened up, nobody's dial: %s, want connected", got)
	}
	t.Log("with the directory opened up, the same dial connected")
}

// copyFile copies the executable at from to a new file at to, mode 0755.
func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(to, 0o755)
}
