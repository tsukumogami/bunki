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
	got, err := Add(dir, trustOnly)
	if got != Added || err != nil {
		t.Fatalf("Add = %s, %v; want added", got, err)
	}
	if want := made + trustBlock; read(t, dir) != want {
		t.Fatalf("config is\n%s\nwant\n%s", read(t, dir), want)
	}
	// A second Add finds the table it wrote and changes nothing.
	if got, err := Add(dir, trustOnly); got != Present || err != nil {
		t.Fatalf("second Add = %s, %v; want present", got, err)
	}
	if read(t, dir) != made+trustBlock {
		t.Fatal("a second Add changed the config")
	}
}

func TestAddEndsAnUnterminatedLastLine(t *testing.T) {
	dir := workspace(t, strings.TrimSuffix(made, "\n"))
	if got, err := Add(dir, trustOnly); got != Added || err != nil {
		t.Fatalf("Add = %s, %v", got, err)
	}
	if want := strings.TrimSuffix(made, "\n") + "\n" + trustBlock; read(t, dir) != want {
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
		if got, err := Add(dir, trustOnly); got != Present || err != nil {
			t.Errorf("with %q: Add = %s, %v; want present", extra, got, err)
		}
		if read(t, dir) != config {
			t.Errorf("with %q: the config changed", extra)
		}
	}
	// A key that only starts with claude isn't the claude table.
	dir := workspace(t, "[repos.claudekit]\nurl = \"x\"\n")
	if got, _ := Add(dir, trustOnly); got != Added {
		t.Errorf("[repos.claudekit] read as a claude setting: %s", got)
	}
}

func TestAddRefusesWhatItShouldNotWrite(t *testing.T) {
	if got, err := Add("relative", trustOnly); got != Failed || err == nil {
		t.Errorf("a relative folder gave %s, %v", got, err)
	}
	// No config: Add creates nothing.
	empty := t.TempDir()
	if got, _ := Add(empty, trustOnly); got != Failed {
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
	if got, _ := Add(linked, trustOnly); got != Failed {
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
	if got, _ := Add(dotLinked, trustOnly); got != Failed {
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
	if got, _ := Add(dir, trustOnly); got != Failed {
		t.Errorf("a directory config gave %s", got)
	}
	// Nor is one larger than bunki reads.
	big := workspace(t, made+strings.Repeat("# x\n", maxConfig/4+1))
	if got, _ := Add(big, trustOnly); got != Failed {
		t.Errorf("an oversize config gave %s", got)
	}
}

// trustOnly is the make form with only the trust box ticked.
var trustOnly = Settings{Trust: true}

// trustBlock is what Add appends for trustOnly.
const trustBlock = "\n" +
	"# Added by bunki when this workspace was made, because the make form asked it to.\n" +
	"# niwa marks each folder it makes for a session here as trusted in Claude Code,\n" +
	"# so a session can start there. Set trust_instances to false to stop.\n" +
	"[claude]\n" +
	"trust_instances = true\n"

func plugin(t *testing.T, key string) Plugin {
	t.Helper()
	p, err := NewPlugin(key)
	if err != nil {
		t.Fatalf("NewPlugin(%q): %v", key, err)
	}
	return p
}

func TestAddWritesThePluginInTheSameTable(t *testing.T) {
	both := "\n" +
		"# Added by bunki when this workspace was made, because the make form asked it to.\n" +
		"# niwa marks each folder it makes for a session here as trusted in Claude Code,\n" +
		"# so a session can start there. Set trust_instances to false to stop.\n" +
		"# niwa enables this plugin, as installed on this machine, in each folder it makes\n" +
		"# for a session here, so a session can run its skills. Remove it to stop.\n" +
		"[claude]\n" +
		"trust_instances = true\n" +
		"plugins = [\"shirabe@shirabe\"]\n"
	pluginOnly := "\n" +
		"# Added by bunki when this workspace was made, because the make form asked it to.\n" +
		"# niwa enables this plugin, as installed on this machine, in each folder it makes\n" +
		"# for a session here, so a session can run its skills. Remove it to stop.\n" +
		"[claude]\n" +
		"plugins = [\"shirabe@tsuku-local.dev_2\"]\n"
	for _, c := range []struct {
		name string
		s    Settings
		want string
	}{
		{"trust and plugin", Settings{Trust: true, Plugin: plugin(t, "shirabe@shirabe")}, both},
		{"plugin alone", Settings{Plugin: plugin(t, "shirabe@tsuku-local.dev_2")}, pluginOnly},
	} {
		dir := workspace(t, made)
		if got, err := Add(dir, c.s); got != Added || err != nil {
			t.Fatalf("%s: Add = %s, %v; want added", c.name, got, err)
		}
		if read(t, dir) != made+c.want {
			t.Fatalf("%s: config is\n%s\nwant\n%s", c.name, read(t, dir), made+c.want)
		}
		// The table it wrote is a claude setting, so a second Add leaves it.
		if got, _ := Add(dir, c.s); got != Present {
			t.Fatalf("%s: second Add = %s; want present", c.name, got)
		}
	}
	// A config with a claude setting already is left alone, plugin or not.
	config := "[claude]\ntrust_instances = true\n" + made
	dir := workspace(t, config)
	if got, _ := Add(dir, Settings{Trust: true, Plugin: plugin(t, "shirabe@shirabe")}); got != Present {
		t.Errorf("a config with [claude] gave %s", got)
	}
	if read(t, dir) != config {
		t.Error("Add changed a config that had a claude setting")
	}
}

func TestPluginKeysAreHeldToOneShape(t *testing.T) {
	for _, key := range []string{
		"shirabe@shirabe", "shirabe@tsukumogami", "shirabe@a.b-c_d", "shirabe@" + strings.Repeat("m", 100),
	} {
		if _, err := NewPlugin(key); err != nil {
			t.Errorf("NewPlugin(%q) refused: %v", key, err)
		}
	}
	for _, key := range []string{
		"", "shirabe", "shirabe@", "other@shirabe", "shirabe@shi\"rabe", "shirabe@x\"]\n[evil",
		"shirabe@x\n", "shirabe@x y", "shirabe@-x", "shirabe@.x", "shirabe@x'y", "shirabe@x\\y",
		"shirabe@" + strings.Repeat("m", 101), "SHIRABE@shirabe",
	} {
		if _, err := NewPlugin(key); err == nil {
			t.Errorf("NewPlugin(%q) was accepted", key)
		}
	}
	// Settings that ask for nothing write nothing.
	dir := workspace(t, made)
	if got, err := Add(dir, Settings{}); got != Failed || err == nil {
		t.Errorf("empty settings gave %s, %v", got, err)
	}
	if read(t, dir) != made {
		t.Error("empty settings changed the config")
	}
	// A Plugin made without NewPlugin can't carry a key past Add.
	if got, _ := Add(dir, Settings{Plugin: Plugin{key: "shirabe@x\"]"}}); got != Failed {
		t.Errorf("an unchecked key gave %s", got)
	}
	if read(t, dir) != made {
		t.Error("an unchecked key changed the config")
	}
}
