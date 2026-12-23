package skills

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// install lays out a plugin install with the given skill directories, each
// holding a SKILL.md, and returns its path.
func install(t *testing.T, root, version string, names ...string) string {
	t.Helper()
	dir := filepath.Join(root, "cache", version)
	for _, n := range names {
		if err := os.MkdirAll(filepath.Join(dir, "skills", n), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "skills", n, "SKILL.md"), []byte("# "+n+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func writeRecord(t *testing.T, home string, plugins map[string][]entry) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"version": 2, "plugins": plugins})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "plugins"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(RecordPath(home), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestListTakesTheUserScopeEntry(t *testing.T) {
	home := t.TempDir()
	user := install(t, home, "0.60.0", "work-on", "explore")
	local := install(t, home, "0.66.0", "scope")
	writeRecord(t, home, map[string][]entry{
		"shirabe@shirabe": {
			{Scope: "local", Version: "0.66.0", InstallPath: local},
			{Scope: "user", Version: "0.60.0", InstallPath: user},
		},
	})
	if got := strings.Join(List(home), "|"); got != "explore|work-on" {
		t.Fatalf("List = %q, want the user entry's skills, sorted", got)
	}
}

func TestListTakesTheHighestVersionWithoutAUserEntry(t *testing.T) {
	home := t.TempDir()
	older := install(t, home, "0.9.0", "old")
	newer := install(t, home, "0.10.0", "new")
	writeRecord(t, home, map[string][]entry{
		"shirabe@shirabe":    {{Scope: "local", Version: "0.9.0", InstallPath: older}},
		"shirabe@other":      {{Scope: "project", Version: "0.10.0", InstallPath: newer}},
		"notshirabe@shirabe": {{Scope: "user", Version: "9.0.0", InstallPath: older}},
	})
	if got := strings.Join(List(home), "|"); got != "new" {
		t.Fatalf("List = %q, want the highest version's skills", got)
	}
}

func TestListLeavesOutWhatIsntASkill(t *testing.T) {
	home := t.TempDir()
	dir := install(t, home, "1.0.0", "work-on", "Bad Name")
	if err := os.MkdirAll(filepath.Join(dir, "skills", "empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeRecord(t, home, map[string][]entry{"shirabe@shirabe": {{Scope: "user", Version: "1.0.0", InstallPath: dir}}})
	if got := strings.Join(List(home), "|"); got != "work-on" {
		t.Fatalf("List = %q, want only work-on", got)
	}
}

func TestListIsEmptyWhenNothingCanBeRead(t *testing.T) {
	cases := map[string]func(t *testing.T, home string){
		"no record": func(t *testing.T, home string) {},
		"no shirabe entry": func(t *testing.T, home string) {
			writeRecord(t, home, map[string][]entry{"koto@koto": {{Scope: "user", Version: "1.0.0", InstallPath: install(t, home, "1.0.0", "x")}}})
		},
		"unreadable skills directory": func(t *testing.T, home string) {
			writeRecord(t, home, map[string][]entry{"shirabe@shirabe": {{Scope: "user", Version: "1.0.0", InstallPath: filepath.Join(home, "gone")}}})
		},
		"relative install path": func(t *testing.T, home string) {
			writeRecord(t, home, map[string][]entry{"shirabe@shirabe": {{Scope: "user", Version: "1.0.0", InstallPath: "cache/1.0.0"}}})
		},
		"not JSON": func(t *testing.T, home string) {
			if err := os.MkdirAll(filepath.Join(home, "plugins"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(RecordPath(home), []byte("{"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			setup(t, home)
			if got := List(home); got == nil || len(got) != 0 {
				t.Fatalf("List = %#v, want an empty list", got)
			}
		})
	}
	if got := List(""); got == nil || len(got) != 0 {
		t.Fatalf("List(\"\") = %#v, want an empty list", got)
	}
}

func TestOpensPullRequest(t *testing.T) {
	want := "brief|coordinate|deliver|design|execute|roadmap|scope|strategy|work-on"
	if got := strings.Join(pullRequestKinds, "|"); got != want {
		t.Fatalf("pullRequestKinds = %q, want %q", got, want)
	}
	for _, name := range pullRequestKinds {
		if !OpensPullRequest(name) {
			t.Errorf("OpensPullRequest(%q) = false", name)
		}
	}
	for _, name := range []string{"", "plain", "explore", "decision", "Work-On", "shirabe:work-on", "work-on-2"} {
		if OpensPullRequest(name) {
			t.Errorf("OpensPullRequest(%q) = true", name)
		}
	}
}

// TestPullRequestKindsAreSkills holds the list to shirabe itself: each name
// has to be one of the skills in the checkout BUNKI_TEST_SHIRABE names. CI's
// core job hands it one at the tag the list was written against, and fails if
// this test was skipped there.
func TestPullRequestKindsAreSkills(t *testing.T) {
	checkout := os.Getenv("BUNKI_TEST_SHIRABE")
	if checkout == "" {
		t.Skip("skipped: no shirabe checkout given; set BUNKI_TEST_SHIRABE to one to check the list against it")
	}
	for _, name := range pullRequestKinds {
		info, err := os.Lstat(filepath.Join(checkout, "skills", name, "SKILL.md"))
		if err != nil {
			t.Errorf("%s isn't a skill in the shirabe checkout: %v", name, err)
		} else if !info.Mode().IsRegular() {
			t.Errorf("%s's SKILL.md in the shirabe checkout isn't a regular file", name)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"0.10.0", "0.9.0", 1},
		{"1.0.0", "1.0.0", 0},
		{"v1.2.3", "1.2.4", -1},
		{"1.2.3-rc1", "1.2.3", 0},
		{"junk", "0.0.1", -1},
	} {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
