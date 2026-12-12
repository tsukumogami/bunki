package appenv

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestResolveNeedsADataDir(t *testing.T) {
	if _, err := Resolve(Options{PATH: "/usr/bin"}); !errors.Is(err, ErrNoDataDir) {
		t.Fatalf("err = %v, want ErrNoDataDir", err)
	}
}

func TestResolveMakesTheDataDirAbsolute(t *testing.T) {
	env, err := Resolve(Options{DataDir: "data/../bunki"})
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(env.DataDir) || filepath.Base(env.DataDir) != "bunki" || strings.Contains(env.DataDir, "..") {
		t.Fatalf("DataDir = %q", env.DataDir)
	}
}

func TestResolveKeepsOnlyAbsoluteSearchEntries(t *testing.T) {
	path := strings.Join([]string{"bin", "", "/opt/niwa/bin/", ".", "/usr/bin", "/opt/niwa/bin", "./tools"}, string(filepath.ListSeparator))
	env, err := Resolve(Options{DataDir: "/tmp/bunki", PATH: path})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/opt/niwa/bin", "/usr/bin"}
	if !slices.Equal(env.SearchPath, want) {
		t.Fatalf("SearchPath = %q, want %q", env.SearchPath, want)
	}
}

func TestResolveWithAnEmptyPATH(t *testing.T) {
	env, err := Resolve(Options{DataDir: "/tmp/bunki"})
	if err != nil {
		t.Fatal(err)
	}
	if env.SearchPath == nil || len(env.SearchPath) != 0 {
		t.Fatalf("SearchPath = %#v, want empty", env.SearchPath)
	}
}
