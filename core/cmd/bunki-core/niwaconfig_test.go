package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// With no page open, a change to niwa's own configuration under XDG_CONFIG_HOME
// has bunki-core list the sessions again. Its loop is tested in package watch;
// this is that it's given the file.
func TestNiwaConfigIsWatched(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	path := niwarun.ConfigFile(config, l.Home)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	start(t, l, l.Path())
	listings := func() (n int) {
		calls, err := fixture.ReadCalls(l.CallsLog())
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range calls {
			if slices.Equal(c.Args, []string{"sessions", "--json"}) {
				n++
			}
		}
		return n
	}
	// It's quiet once 4 seconds bring no listing: a sign has one run within 3. On a
	// machine that stalls for longer a late one could pass for the change's, so this
	// can miss a fault there but never finds one that isn't there.
	before := 0
	for deadline := time.Now().Add(time.Minute); ; {
		n := listings()
		time.Sleep(4 * time.Second)
		if before = listings(); n > 0 && before == n {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("after a minute bunki-core still lists the sessions, %d times so far", before)
		}
	}
	if err := os.WriteFile(path, []byte("# changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(time.Minute); listings() == before; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("a minute after niwa's configuration changed, the sessions weren't listed again")
		}
	}
}
