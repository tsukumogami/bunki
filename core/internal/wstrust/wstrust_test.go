package wstrust

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// made is the config `niwa workspace make` writes, as niwa 0.55.0 wrote it.
const made = `# Written by ` + "`niwa workspace make`" + ` from a repository list.
# Edit it like any other workspace configuration.

[workspace]
name = "w"

[groups.repos]

[repos.app]
url = "https://example.com/app.git"
group = "repos"
setup_dir = ""
`

// workspace makes a folder holding .niwa/workspace.toml with config.
func workspace(t *testing.T, config string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".niwa"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ConfigFile), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func read(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestAddAppendsTrustToAMadeConfig(t *testing.T) {
	dir := workspace(t, made)
	got, err := Add(dir)
	if got != Added || err != nil {
		t.Fatalf("Add = %s, %v; want added", got, err)
	}
	if want := made + Block; read(t, dir) != want {
		t.Fatalf("config is\n%s\nwant\n%s", read(t, dir), want)
	}
	// A second Add finds the table it wrote and changes nothing.
	if got, err := Add(dir); got != Present || err != nil {
		t.Fatalf("second Add = %s, %v; want present", got, err)
	}
	if read(t, dir) != made+Block {
		t.Fatal("a second Add changed the config")
	}
}

func TestAddEndsAnUnterminatedLastLine(t *testing.T) {
	dir := workspace(t, strings.TrimSuffix(made, "\n"))
	if got, err := Add(dir); got != Added || err != nil {
		t.Fatalf("Add = %s, %v", got, err)
	}
	if want := strings.TrimSuffix(made, "\n") + "\n" + Block; read(t, dir) != want {
		t.Fatalf("config is\n%s", read(t, dir))
	}
}

func TestAddLeavesAnyClaudeSettingAlone(t *testing.T) {
	for _, extra := range []string{
		"[claude]\ntrust_instances = false\n",
		"[claude.content]\nx = 1\n",
		"  [ claude ]\n",
		"[\"claude\"]\n",
		"[[claude]]\n",
		"claude.trust_instances = false\n",
		"claude = { trust_instances = false }\n",
	} {
		config := extra + made
		dir := workspace(t, config)
		if got, err := Add(dir); got != Present || err != nil {
			t.Errorf("with %q: Add = %s, %v; want present", extra, got, err)
		}
		if read(t, dir) != config {
			t.Errorf("with %q: the config changed", extra)
		}
	}
	// A key that only starts with claude isn't the claude table.
	dir := workspace(t, "[repos.claudekit]\nurl = \"x\"\n")
	if got, _ := Add(dir); got != Added {
		t.Errorf("[repos.claudekit] read as a claude setting: %s", got)
	}
}

func TestAddRefusesWhatItShouldNotWrite(t *testing.T) {
	if got, err := Add("relative"); got != Failed || err == nil {
		t.Errorf("a relative folder gave %s, %v", got, err)
	}
	// No config: Add creates nothing.
	empty := t.TempDir()
	if got, _ := Add(empty); got != Failed {
		t.Errorf("a folder with no config gave %s", got)
	}
	if _, err := os.Stat(filepath.Join(empty, ".niwa")); !os.IsNotExist(err) {
		t.Errorf("Add created something in a folder with no config: %v", err)
	}
	// A config that is a symlink out of the folder is refused, and the
	// file it points to is left as it was.
	outside := filepath.Join(t.TempDir(), "elsewhere.toml")
	if err := os.WriteFile(outside, []byte(made), 0o644); err != nil {
		t.Fatal(err)
	}
	linked := t.TempDir()
	if err := os.Mkdir(filepath.Join(linked, ".niwa"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(linked, ConfigFile)); err != nil {
		t.Fatal(err)
	}
	if got, _ := Add(linked); got != Failed {
		t.Errorf("a symlinked config gave %s", got)
	}
	// So is a .niwa that is a symlink out of the folder.
	dotLinked := t.TempDir()
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(dotLinked, ".niwa")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(outside, filepath.Join(filepath.Dir(outside), "workspace.toml")); err != nil {
		t.Fatal(err)
	}
	if got, _ := Add(dotLinked); got != Failed {
		t.Errorf("a symlinked .niwa gave %s", got)
	}
	if data, _ := os.ReadFile(filepath.Join(filepath.Dir(outside), "workspace.toml")); string(data) != made {
		t.Error("Add wrote through a symlink out of the folder")
	}
	// A config that is a directory isn't written.
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ConfigFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, _ := Add(dir); got != Failed {
		t.Errorf("a directory config gave %s", got)
	}
	// Nor is one larger than bunki reads.
	big := workspace(t, made+strings.Repeat("# x\n", maxConfig/4+1))
	if got, _ := Add(big); got != Failed {
		t.Errorf("an oversize config gave %s", got)
	}
}
