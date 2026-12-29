package child

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

// The scripted program runs a script whether or not the script is closed. Here
// it's still open for writing, as it is for a moment in a process that another
// test starts during the write, and Linux refuses to start the same file itself.
func TestAScriptStillOpenForWriting(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "script")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString("#!/bin/sh\necho ran\nexit 7\n"); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(path).CombinedOutput(); !errors.Is(err, syscall.ETXTBSY) {
		t.Errorf("started itself, it ended with %v and said %q, want %v", err, out, syscall.ETXTBSY)
	}
	out, err := exec.Command(filepath.Join(scripted.folder, "claude"),
		flagPrint, flagInputFormat, formatStream, flagOutputFormat, formatStream, flagVerbose,
		flagPromptTool, promptToolStream, "--fake-script", path).CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 7 || string(out) != "ran\n" {
		t.Errorf("run by the scripted program, it ended with %v and said %q, want status 7 and %q", err, out, "ran\n")
	}
}
