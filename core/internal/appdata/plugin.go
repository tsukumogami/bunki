package appdata

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"path/filepath"
	"runtime"
	"strings"
)

// The names bunki-core keeps for its permission hook, under the data
// directory.
const (
	// PluginDir is the plugin directory every task bunki starts carries.
	PluginDir = "plugin"
	// HookPath holds the absolute path of the running bunki-core, which the
	// plugin's hook command runs as `bunki-core hook`.
	HookPath = "hook-path"
	// HookSocket is the unix socket the hook dials and bunki-core listens
	// on.
	HookSocket = "hook.sock"
)

// The plugin's files, under PluginDir.
const (
	pluginMetaDir  = ".claude-plugin"
	pluginMetaFile = "plugin.json"
	pluginHooksDir = "hooks"
	pluginHooks    = "hooks.json"
)

// HookTimeout is the harness's timeout for the hook command, in seconds:
// 46 minutes, longer than the 45 minutes bunki-core holds a request and the
// 45 minutes 30 seconds the hook waits on its own, so the harness never cuts
// it first.
const HookTimeout = 2760

// pluginManifest is the plugin's .claude-plugin/plugin.json.
const pluginManifest = `{"name":"bunki","description":"Hands this session's permission requests to bunki."}` + "\n"

// HookCommand is the shell command the plugin's PermissionRequest hook runs
// for a data directory at dir: it reads the pointer file, and when it names
// an executable, changes to the data directory and runs it as `bunki-core
// hook`. It always exits 0, whatever the program does, since the harness
// reads exit status 2 from a hook as a deny and a Go program exits 2 on a
// fatal runtime error. dir is quoted, so the command doesn't depend on where
// the harness says the plugin lives.
func HookCommand(dir string) string {
	return "d=" + shellQuote(dir) + `; p=$(cat "$d/` + HookPath + `" 2>/dev/null) && [ -x "$p" ] && cd "$d" && "$p" hook; exit 0`
}

// shellQuote quotes s for sh in single quotes; each single quote in s ends
// the quoting, is escaped with a backslash, and starts it again.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// hooksDocument is the plugin's hooks/hooks.json for a data directory at dir:
// one PermissionRequest command hook, for every tool.
func hooksDocument(dir string) ([]byte, error) {
	type hook struct {
		Type    string `json:"type"`
		Timeout int    `json:"timeout"`
		Command string `json:"command"`
	}
	type matcher struct {
		Matcher string `json:"matcher"`
		Hooks   []hook `json:"hooks"`
	}
	doc := map[string]map[string][]matcher{
		"hooks": {"PermissionRequest": {{Matcher: "*", Hooks: []hook{{Type: "command", Timeout: HookTimeout, Command: HookCommand(dir)}}}}},
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WritePlugin writes the plugin every task bunki starts carries,
// PluginDir/.claude-plugin/plugin.json and PluginDir/hooks/hooks.json, each
// only when its content differs, removes anything else under PluginDir, and
// points HookPath at executable, the running bunki-core. The plugin's
// content depends only on the data directory's path, so the path given to
// niwa stays valid across restarts and updates, and a changed copy is put
// back at the next start.
func (d *Dir) WritePlugin(executable string) error {
	if !filepath.IsAbs(executable) {
		return fmt.Errorf("the executable path %q isn't absolute", executable)
	}
	hooks, err := hooksDocument(d.path)
	if err != nil {
		return err
	}
	files := map[string]map[string][]byte{
		pluginMetaDir:  {pluginMetaFile: []byte(pluginManifest)},
		pluginHooksDir: {pluginHooks: hooks},
	}
	if err := d.pluginDir(PluginDir); err != nil {
		return err
	}
	if err := d.clearStray(PluginDir, map[string]bool{pluginMetaDir: true, pluginHooksDir: true}); err != nil {
		return err
	}
	for sub, want := range files {
		dir := filepath.Join(PluginDir, sub)
		if err := d.pluginDir(dir); err != nil {
			return err
		}
		keep := map[string]bool{}
		for name := range want {
			keep[name] = true
		}
		if err := d.clearStray(dir, keep); err != nil {
			return err
		}
		for name, content := range want {
			if err := d.writeIfChanged(filepath.Join(dir, name), content); err != nil {
				return fmt.Errorf("can't write %s in %s: %w", filepath.Join(dir, name), d.path, err)
			}
		}
	}
	if err := d.writeIfChanged(HookPath, []byte(executable)); err != nil {
		return fmt.Errorf("can't write %s in %s: %w", HookPath, d.path, err)
	}
	return nil
}

// pluginDir makes the directory name under the plugin owner-only, first
// removing whatever else stands at that name.
func (d *Dir) pluginDir(name string) error {
	info, err := d.root.Lstat(name)
	if err == nil && !info.IsDir() {
		if err := d.root.RemoveAll(name); err != nil {
			return fmt.Errorf("can't remove %s in %s: %w", name, d.path, err)
		}
	}
	if err := d.MakeDir(name); err != nil {
		return err
	}
	// The plugin is bunki's own, so a directory found read-only is made
	// writable again for its owner.
	return d.root.Chmod(name, DirMode)
}

// clearStray removes every entry of the plugin directory dir that keep
// doesn't name.
func (d *Dir) clearStray(dir string, keep map[string]bool) error {
	if dir != PluginDir && !strings.HasPrefix(dir, PluginDir+string(filepath.Separator)) {
		return fmt.Errorf("%s isn't under the plugin directory", dir)
	}
	f, err := d.root.Open(dir)
	if err != nil {
		return err
	}
	entries, err := f.ReadDir(-1)
	cerr := f.Close()
	if err := errors.Join(err, cerr); err != nil {
		return err
	}
	for _, e := range entries {
		if keep[e.Name()] {
			continue
		}
		if err := d.root.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return fmt.Errorf("can't remove %s in %s: %w", filepath.Join(dir, e.Name()), d.path, err)
		}
	}
	return nil
}

// writeIfChanged writes content to name unless it already holds exactly
// that.
func (d *Dir) writeIfChanged(name string, content []byte) error {
	if old, err := d.ReadFile(name, int64(len(content))); err == nil && bytes.Equal(old, content) {
		if info, err := d.root.Lstat(name); err == nil && info.Mode().IsRegular() && info.Mode().Perm() == FileMode {
			return nil
		}
	}
	if info, err := d.root.Lstat(name); err == nil && !info.Mode().IsRegular() {
		if err := d.root.RemoveAll(name); err != nil {
			return err
		}
	}
	return d.WriteFile(name, content)
}

// ErrSocketPathTooLong is returned by ListenHook when the hook socket's path
// is longer than the platform allows a unix socket's.
var ErrSocketPathTooLong = errors.New("the data directory's path is too long for its hook socket")

// socketPathLimit is the size of a unix socket address's path on this
// platform, its terminating NUL included.
func socketPathLimit() int {
	if runtime.GOOS == "darwin" {
		return 104
	}
	return 108
}

// ListenHook listens on HookSocket in the data directory, for the hooks of
// the tasks bunki started. A stale socket a crash left is removed first;
// anything else at that name is an error. The bind names the socket by the
// path of the directory Open checked as owner-only and not a link, so only
// the person's own account can connect. Closing the listener removes the
// socket.
func (d *Dir) ListenHook() (net.Listener, error) {
	path := filepath.Join(d.path, HookSocket)
	if len(path) >= socketPathLimit() {
		return nil, fmt.Errorf("%s: %w", path, ErrSocketPathTooLong)
	}
	info, err := d.root.Lstat(HookSocket)
	switch {
	case err == nil && info.Mode().Type() == fs.ModeSocket:
		if err := d.root.Remove(HookSocket); err != nil {
			return nil, fmt.Errorf("can't remove the stale hook socket in %s: %w", d.path, err)
		}
	case err == nil:
		return nil, fmt.Errorf("%s in %s isn't a socket; bunki leaves it as it is", HookSocket, d.path)
	case !errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("can't read %s in %s: %w", HookSocket, d.path, err)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, fmt.Errorf("can't listen on %s: %w", path, err)
	}
	return ln, nil
}
