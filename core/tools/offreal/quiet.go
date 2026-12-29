package offreal

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Quiet runs those of the package's tests that pattern names once more, in a
// process of their own, and fails t when that process writes anything besides what
// the testing package says of a run that passed. So a line the code under test prints
// on any way these tests take is found, wherever it's printed: Go's logger, slog,
// standard output, standard error or println. The process gets nothing of the
// environment, but a PATH of its own, so what it wrote can be shown.
//
// It's for code that handles a session's store settings, all of them made up in the
// tests. The test that calls it isn't run again.
func Quiet(t *testing.T, pattern string) {
	t.Helper()
	again := exec.Command(os.Args[0], "-test.run="+pattern, "-test.skip=^"+t.Name()+"$", "-test.v=false", "-test.timeout=3m")
	// GOTOOLCHAIN: an older go found there answers Run's question itself, rather than
	// fetching the one go.mod names.
	again.Env = []string{"PATH=/usr/bin:/bin", "GOTOOLCHAIN=local"}
	out, err := again.CombinedOutput()
	wrote := beside(string(out))
	if err != nil || wrote != "" {
		t.Errorf("%s ended with %v and wrote this, want nothing:\n%s", pattern, err, wrote[:min(len(wrote), 8000)])
	} else if !strings.HasPrefix(string(out), "PASS\n") {
		t.Errorf("%s wrote an empty line, or ended before its tests did", pattern)
	}
}

// beside is what out holds besides the testing package's own lines of a run that
// passed. A run that found no test to run isn't one.
func beside(out string) string {
	var lines []string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line != "PASS" && !strings.HasPrefix(line, "coverage: ") {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}
