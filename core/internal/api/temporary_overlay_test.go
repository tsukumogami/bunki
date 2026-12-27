package api

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// This file is here for one run on the hosted machines. It passes only when
// TestSteadyReader fails every time without the small send buffer.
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
	out, _ := exec.CommandContext(t.Context(), "go", "test", "-overlay", overlay, "-count=10", "-v", "-run", "^TestSteadyReader$", ".").CombinedOutput()
	if n := strings.Count(string(out), "--- FAIL: TestSteadyReader"); n != 10 {
		t.Errorf("without the buffer the test failed %d times of 10:\n%s", n, out)
	}
}
