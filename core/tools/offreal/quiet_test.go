package offreal

import "testing"

// Only the testing package's own lines of a run that passed count as nothing.
func TestBesideKeepsEveryOtherLine(t *testing.T) {
	for out, want := range map[string]string{
		"PASS\n":                                    "",
		"PASS\ncoverage: 12.5% of statements\n":     "",
		"a line\nPASS\n":                            "a line",
		"PASS\na line after\n":                      "a line after",
		"no newlinePASS\n":                          "no newlinePASS",
		"testing: warning: no tests to run\nPASS\n": "testing: warning: no tests to run",
	} {
		if got := beside(out); got != want {
			t.Errorf("beside(%q) = %q, want %q", out, got, want)
		}
	}
}
