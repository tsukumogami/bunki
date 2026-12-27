package niwarun

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// The app and the guides state the lowest niwa bunki works with too, and
// each must say what MinimumVersion says.
func TestRequiredNiwaVersionAgrees(t *testing.T) {
	const guideRow = `(?m)^\| niwa \| ([^ |]+) \|`
	places := map[string]string{
		"desktop/src/main/toolkit.ts": `export const MINIMUMS[^}]*?\bniwa: "([^"]+)"`,
		"docs/bunki-core.md":          `It needs niwa (\S+) or later`,
		"desktop/test/app-walks.md":   `niwa must be (\S+) or newer`,
	}
	guides, err := filepath.Glob("../../../docs/install/*.md")
	if err != nil {
		t.Fatal(err)
	}
	rows := 0
	for _, guide := range guides {
		text, err := os.ReadFile(guide)
		if err != nil {
			t.Fatal(err)
		}
		if regexp.MustCompile(guideRow).Match(text) {
			rows++
			places["docs/install/"+filepath.Base(guide)] = guideRow
		}
	}
	if rows < 6 {
		t.Errorf("%d install guides name the niwa version in their table, want at least 6", rows)
	}
	for file, pattern := range places {
		text, err := os.ReadFile(filepath.Join("../../..", file))
		if err != nil {
			t.Fatal(err)
		}
		found := regexp.MustCompile(pattern).FindAllSubmatch(text, -1)
		if len(found) != 1 {
			t.Errorf("%s states niwa's version %d times where one is expected", file, len(found))
			continue
		}
		if got := string(found[0][1]); got != MinimumVersion {
			t.Errorf("%s says niwa %s, but bunki-core requires %s", file, got, MinimumVersion)
		}
	}
}
