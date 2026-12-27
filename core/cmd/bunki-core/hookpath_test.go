package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// hook-path may name the running bunki-core through a symlink: on macOS
// os.Executable gives the path the program was started by, on Linux the
// resolved one. Any other program is still refused, a copy of the same bytes
// among them.
func TestCheckHookPath(t *testing.T) {
	root := t.TempDir()
	program := func(folder, name string) string {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(root, folder), 0o700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, folder, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	bin := program("real", "bunki-core")
	other := program("real", "other")
	copied := program("copy", "bunki-core")
	link := filepath.Join(root, "link")
	if err := os.Symlink("real", link); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(link, "bunki-core")
	real, err := filepath.EvalSymlinks(bin)
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name, pointer, bin string
		ok                 bool
	}{
		{"the same path", bin, bin, true},
		{"hook-path through a symlinked folder", linked, bin, true},
		{"the binary through a symlinked folder", bin, linked, true},
		{"both through a symlinked folder", linked, linked, true},
		{"another program", other, bin, false},
		{"another program through a symlinked folder", filepath.Join(link, "other"), bin, false},
		{"a copy", copied, bin, false},
		{"a relative path", "bunki-core", bin, false},
		{"a missing file", filepath.Join(root, "real", "gone"), bin, false},
		{"nothing", "", bin, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := t.TempDir()
			if err := os.WriteFile(filepath.Join(data, "hook-path"), []byte(c.pointer), 0o600); err != nil {
				t.Fatal(err)
			}
			err := checkHookPath(data, c.bin)
			if c.ok && err != nil {
				t.Errorf("%s: refused: %v", c.name, err)
			}
			if c.ok {
				return
			}
			if err == nil {
				t.Fatalf("hook-path %q was taken for %q", c.pointer, c.bin)
			}
			for _, path := range []string{c.pointer, real} {
				if !strings.Contains(err.Error(), strconv.Quote(path)) {
					t.Errorf("the refusal %q doesn't show %q", err, path)
				}
			}
		})
	}
}

// TestEndToEndHookPathSymlink starts a built bunki-core, named by
// BUNKI_CORE_BIN, through a symlinked folder, as an app in a linked folder
// is. hook-path must name that bunki-core, and the hook the plugin installs
// must reach it: the request gets its card and the answer comes back. Only
// on macOS does hook-path keep the link; TestCheckHookPath has both forms.
func TestEndToEndHookPathSymlink(t *testing.T) {
	bin := os.Getenv("BUNKI_CORE_BIN")
	if bin == "" {
		t.Skip("set BUNKI_CORE_BIN to a built bunki-core to run the end-to-end test")
	}
	bin, err := filepath.Abs(bin)
	if err != nil {
		t.Fatal(err)
	}
	// t.TempDir's folder holds the test's name, which on macOS makes the hook
	// socket's path too long to listen on.
	root, err := os.MkdirTemp("", "bunki")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(root); err != nil {
			t.Errorf("removing %s: %v", root, err)
		}
	})
	l, err := fixture.Create(root)
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(l.Root, "link")
	if err := os.Symlink(filepath.Dir(bin), link); err != nil {
		t.Fatal(err)
	}
	_, c, _, _ := startCore(t, filepath.Join(link, filepath.Base(bin)), l)

	if err := checkHookPath(l.DataDir(), bin); err != nil {
		t.Fatal(err)
	}
	pointer, err := os.ReadFile(filepath.Join(l.DataDir(), "hook-path"))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("started through %s, hook-path names %s", link, pointer)

	var list pagedata.TaskList
	if err := c.Do("GET", "api/tasks", "", &list); err != nil || len(list.Tasks) != 1 {
		t.Fatalf("task list = %+v %v", list, err)
	}
	id := list.Tasks[0].ID
	hook, err := fixture.RunHook(l.DataDir(), l.Root, fixture.HookInput(fixture.SessionID, fixture.AllowedCommand))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if hook.Running() {
			_ = hook.KillHook()
		}
	})
	card, err := c.WaitCard(id, "")
	if err != nil {
		t.Fatal(err)
	}
	if status, body, err := c.Answer(id, card.ID, "allow"); err != nil || status != 200 {
		t.Fatalf("allow answered %d %s %v, want 200", status, body, err)
	}
	if out, err := hook.Wait(fixture.CardLimit); err != nil || out != fixture.AllowLine+"\n" {
		t.Fatalf("after Allow once the hook printed %q %v, want %q", out, err, fixture.AllowLine)
	}
}
