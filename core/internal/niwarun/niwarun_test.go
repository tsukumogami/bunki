package niwarun

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestEnvKeepsOnlyAllowedVariables(t *testing.T) {
	in := []string{
		"PATH=/bin",
		"HOME=/home/dev",
		"LANG=C.UTF-8",
		"LC_ALL=C",
		"XDG_CONFIG_HOME=/c",
		"XDG_STATE_HOME=/s",
		"XDG_DATA_HOME=/d",
		"XDG_RUNTIME_DIR=/r",
		"CLAUDE_CONFIG_DIR=/claude",
		"ANTHROPIC_API_KEY=secret",
		"PATHX=/nope",
		"broken",
	}
	got := Env(in)
	want := []string{
		"PATH=/bin",
		"HOME=/home/dev",
		"LANG=C.UTF-8",
		"LC_ALL=C",
		"XDG_CONFIG_HOME=/c",
		"XDG_STATE_HOME=/s",
		"XDG_DATA_HOME=/d",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Env = %q, want %q", got, want)
	}
}

func fakeNiwa(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "niwa")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestSessionsReturnsOutputAndExitCode(t *testing.T) {
	fakeNiwa(t, "printf '%s\\n' \"$*\"\nexit 3\n")
	res, err := Sessions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(res.Stdout)); got != "sessions --json" {
		t.Fatalf("niwa saw arguments %q, want %q", got, "sessions --json")
	}
	if res.ExitCode != 3 {
		t.Fatalf("exit code %d, want 3", res.ExitCode)
	}
}

func TestSessionsReportsAMissingNiwa(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := Sessions(context.Background()); err == nil {
		t.Fatal("Sessions succeeded with no niwa on PATH")
	}
}

func TestCappedBufferNotesOverflow(t *testing.T) {
	b := &cappedBuffer{max: 4}
	if n, err := b.Write([]byte("abc")); n != 3 || err != nil {
		t.Fatalf("Write = %d, %v", n, err)
	}
	if b.over {
		t.Fatal("over set before the cap")
	}
	if n, err := b.Write([]byte("def")); n != 3 || err != nil {
		t.Fatalf("Write = %d, %v", n, err)
	}
	if !b.over || string(b.buf) != "abcd" {
		t.Fatalf("buf=%q over=%v, want %q and true", b.buf, b.over, "abcd")
	}
}
