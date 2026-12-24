package hookclient

import (
	"bytes"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/tools/offreal"
)

// pidFileEnv names a file the test binary, run as `hook`, writes its
// process id to before it runs the hook, so a test can kill it mid-hold.
const pidFileEnv = "HOOKCLIENT_TEST_PID_FILE"

// TestMain runs the hook when the test binary is run as `hook`, as
// bunki-core's binary does, so the plugin's hook command can name it.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "hook" {
		if f := os.Getenv(pidFileEnv); f != "" {
			if err := os.WriteFile(f, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
				os.Exit(3)
			}
		}
		os.Exit(Run(os.Stdin, os.Stdout))
	}
	os.Exit(offreal.Run(m.Run))
}

// dataDir opens a data directory under a short temporary folder, so its
// socket's path fits, and returns it with its path resolved.
func dataDir(t *testing.T) (*appdata.Dir, string) {
	t.Helper()
	root, err := os.MkdirTemp("", "hook")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	if root, err = filepath.EvalSymlinks(root); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "data")
	d, err := appdata.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d, path
}

// holder accepts hook connections on the data directory's socket and never
// answers; it sends each connection it accepts on the returned channel.
func holder(t *testing.T, d *appdata.Dir) (net.Listener, chan net.Conn) {
	t.Helper()
	ln, err := d.ListenHook()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	accepted := make(chan net.Conn, 4)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			accepted <- conn
		}
	}()
	return ln, accepted
}

// With another bunki-core's lock on the data directory and only a stale
// socket there, no process listening, the hook is refused and prints
// nothing.
func TestHeldLock(t *testing.T) {
	d, path := dataDir(t)
	if _, err := appdata.Open(path); err == nil {
		t.Fatal("a second open took the held lock")
	}
	ln, err := d.ListenHook()
	if err != nil {
		t.Fatal(err)
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	ln.Close()
	if info, err := os.Lstat(filepath.Join(path, appdata.HookSocket)); err != nil || info.Mode().Type() != os.ModeSocket {
		t.Fatalf("no stale socket: %v %v", info, err)
	}
	t.Chdir(path)
	began := time.Now()
	if out, code := run(input); code != 0 || out != "" {
		t.Fatalf("= %d %q, want 0 and nothing", code, out)
	}
	if took := time.Since(began); took > dialTimeout+time.Second {
		t.Fatalf("the refused hook took %s", took)
	}
}

// When bunki-core ends the held connection, as its shutdown does, the hook
// returns 0 at once, printing nothing.
func TestQuitMidHold(t *testing.T) {
	d, path := dataDir(t)
	_, accepted := holder(t, d)
	t.Chdir(path)
	done := make(chan string, 1)
	go func() {
		out, code := run(input)
		if code != 0 {
			out = "exit " + strconv.Itoa(code)
		}
		done <- out
	}()
	var conn net.Conn
	select {
	case conn = <-accepted:
	case <-time.After(5 * time.Second):
		t.Fatal("the hook never connected")
	}
	select {
	case out := <-done:
		t.Fatalf("the hook ended before the connection closed: %q", out)
	case <-time.After(200 * time.Millisecond):
	}
	closed := time.Now()
	conn.Close()
	select {
	case out := <-done:
		if out != "" {
			t.Fatalf("the hook printed %q, want nothing", out)
		}
		if took := time.Since(closed); took > time.Second {
			t.Fatalf("the hook took %s to end after the close", took)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the hook was still waiting 5s after its connection closed")
	}
}

// The plugin's hook command, run as the harness runs it, exits 0 with no
// output when the hook it started is killed while bunki-core holds the
// request.
func TestKilledMidHold(t *testing.T) {
	d, path := dataDir(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := d.WritePlugin(exe); err != nil {
		t.Fatal(err)
	}
	_, accepted := holder(t, d)
	pidFile := filepath.Join(t.TempDir(), "pid")

	cmd := exec.Command("sh", "-c", appdata.HookCommand(path))
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), pidFileEnv+"="+pidFile)
	cmd.Stdin = strings.NewReader(input)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		select {
		case <-exited:
		case <-time.After(5 * time.Second):
		}
	})
	select {
	case <-accepted:
	case <-time.After(10 * time.Second):
		t.Fatal("the hook never connected")
	}
	b, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(string(b))
	if err != nil || pid <= 0 || pid == cmd.Process.Pid {
		t.Fatalf("the hook's process id reads %q", b)
	}
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-exited:
		exited <- err
		if err != nil || out.Len() != 0 {
			t.Fatalf("the hook command ended with %v, printing %q; want exit 0 and nothing", err, out.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the hook command was still running 5s after its hook was killed")
	}
}
