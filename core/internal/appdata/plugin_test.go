package appdata

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWritePlugin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "it's data")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.WritePlugin("relative/bunki-core"); err == nil {
		t.Fatal("a relative executable was accepted")
	}
	// A stray file in the plugin directory goes; one beside it stays.
	if err := os.MkdirAll(filepath.Join(path, PluginDir, "skills"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := d.WritePlugin("/opt/bunki/bunki-core"); err != nil {
		t.Fatal(err)
	}
	pointer, err := os.ReadFile(filepath.Join(path, HookPath))
	if err != nil || string(pointer) != "/opt/bunki/bunki-core" {
		t.Fatalf("hook-path = %q %v", pointer, err)
	}
	if _, err := os.Lstat(filepath.Join(path, PluginDir, "skills")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the stray skills folder is still there: %v", err)
	}
	var manifest struct{ Name string }
	data, err := os.ReadFile(filepath.Join(path, PluginDir, ".claude-plugin", "plugin.json"))
	if err != nil || json.Unmarshal(data, &manifest) != nil || manifest.Name != "bunki" {
		t.Fatalf("plugin.json = %q %v", data, err)
	}
	var hooks struct {
		Hooks map[string][]struct {
			Matcher string
			Hooks   []struct {
				Type    string
				Timeout int
				Command string
			}
		}
	}
	data, err = os.ReadFile(filepath.Join(path, PluginDir, "hooks", "hooks.json"))
	if err != nil || json.Unmarshal(data, &hooks) != nil {
		t.Fatalf("hooks.json = %q %v", data, err)
	}
	h := hooks.Hooks["PermissionRequest"]
	if len(hooks.Hooks) != 1 || len(h) != 1 || h[0].Matcher != "*" || len(h[0].Hooks) != 1 ||
		h[0].Hooks[0].Type != "command" || h[0].Hooks[0].Timeout != 2760 || h[0].Hooks[0].Command != HookCommand(path) {
		t.Fatalf("hooks.json = %s", data)
	}
	// Writing again with another executable changes only the pointer.
	if err := d.WritePlugin("/usr/lib/bunki/bunki-core"); err != nil {
		t.Fatal(err)
	}
	if pointer, _ := os.ReadFile(filepath.Join(path, HookPath)); string(pointer) != "/usr/lib/bunki/bunki-core" {
		t.Fatalf("hook-path = %q after the second write", pointer)
	}
}

// The hook command runs the program hook-path names, from the data
// directory, and exits 0 whatever it does or when there's nothing to run.
func TestHookCommand(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "it's data")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	run := func() (string, error) {
		cmd := exec.Command("sh", "-c", HookCommand(dir))
		cmd.Dir = root
		out, err := cmd.Output()
		return string(out), err
	}
	if out, err := run(); err != nil || out != "" {
		t.Fatalf("with no hook-path: %q %v, want nothing and exit 0", out, err)
	}
	prog := filepath.Join(root, "prog")
	if err := os.WriteFile(prog, []byte("#!/bin/sh\necho \"$(pwd -P) $1\"\nexit 2\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, HookPath), []byte(prog), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := run()
	real, _ := filepath.EvalSymlinks(dir)
	if err != nil || strings.TrimSpace(out) != real+" hook" {
		t.Fatalf("= %q %v, want %q and exit 0", out, err, real+" hook")
	}
	if err := os.Chmod(prog, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := run(); err != nil || out != "" {
		t.Fatalf("with a non-executable hook-path: %q %v", out, err)
	}
}

func TestListenHook(t *testing.T) {
	dir, err := os.MkdirTemp("", "bunki")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "d")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	sock := filepath.Join(path, HookSocket)

	// A socket a crash left behind is replaced.
	ln, err := d.ListenHook()
	if err != nil {
		t.Fatal(err)
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	ln.Close()
	if _, err := os.Lstat(sock); err != nil {
		t.Fatalf("the stale socket isn't there: %v", err)
	}
	ln, err = d.ListenHook()
	if err != nil {
		t.Fatalf("the stale socket wasn't replaced: %v", err)
	}
	info, err := os.Lstat(sock)
	if err != nil || info.Mode().Type() != os.ModeSocket {
		t.Fatalf("hook.sock = %v %v, want a socket", info, err)
	}
	// Closing removes it.
	ln.Close()
	if _, err := os.Lstat(sock); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("hook.sock is still there after close: %v", err)
	}
	// Anything else at the name is left, and refused.
	if err := os.WriteFile(sock, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ListenHook(); err == nil {
		t.Fatal("listened over a regular file")
	}
	if data, err := os.ReadFile(sock); err != nil || string(data) != "x" {
		t.Fatalf("the regular file changed: %q %v", data, err)
	}
}

func TestListenHookPathTooLong(t *testing.T) {
	path := filepath.Join(t.TempDir(), strings.Repeat("d", 120))
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.ListenHook(); !errors.Is(err, ErrSocketPathTooLong) {
		t.Fatalf("= %v, want ErrSocketPathTooLong", err)
	}
}
