package api

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// This file is here for one run on the hosted machines. It passes only when
// TestSteadyReader passes every time as it is, and fails every time without the
// small send buffer.
func TestTemporaryWithoutSendBuffer(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("feed.go")
	if err != nil {
		t.Fatal(err)
	}
	set := []byte("_ = c.SetWriteBuffer(sendBuffer)")
	if bytes.Count(src, set) != 1 {
		t.Fatal("the buffer isn't set in one place")
	}
	tmp := t.TempDir()
	without := filepath.Join(tmp, "feed.go")
	if err := os.WriteFile(without, bytes.Replace(src, set, []byte("_ = c"), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := json.Marshal(map[string]map[string]string{"Replace": {filepath.Join(dir, "feed.go"): without}})
	if err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(overlay, doc, 0o600); err != nil {
		t.Fatal(err)
	}
	var both sync.WaitGroup
	defer both.Wait()
	for _, c := range []struct {
		name, line string
		args       []string
	}{
		{"with", "--- PASS: TestSteadyReader", nil},
		{"without", "--- FAIL: TestSteadyReader", []string{"-overlay", overlay}},
	} {
		both.Go(func() {
			args := append([]string{"test"}, c.args...)
			out, _ := exec.CommandContext(t.Context(), "go", append(args, "-count=10", "-v", "-run", "^TestSteadyReader$", ".")...).CombinedOutput()
			n := strings.Count(string(out), c.line)
			t.Logf("COUNTED %s the buffer: %q %d times of 10", c.name, c.line, n)
			if n != 10 {
				t.Errorf("%s the buffer:\n%s", c.name, out)
			}
		})
	}
}
