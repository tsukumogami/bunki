package skills

import (
	"os"
	"path/filepath"
	"testing"
)

// config writes text as the workspace config under a new root.
func config(t *testing.T, text string) (home, root string) {
	t.Helper()
	home, root = t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".niwa"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ConfigFile), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return home, root
}

// madeByBunki is a config `niwa workspace make` wrote, with the block bunki
// appends when the make form asks for trust and the plugin.
const madeByBunki = `[workspace]
name = "w"

[repos.app]
url = "https://example.com/app.git"

# Added by bunki when this workspace was made, because the make form asked it to.
[claude]
trust_instances = true
plugins = ["shirabe@shirabe"]
`

func TestEnabledReadsTheConfigsPlugins(t *testing.T) {
	const block = "[claude]\nplugins = [\"shirabe@shirabe\"]\n"
	for _, c := range []struct {
		what, text string
		want       bool
	}{
		{"the block bunki writes", madeByBunki, true},
		{"no claude table", "[workspace]\nname = \"w\"\n", false},
		{"a claude table without plugins", "[claude]\ntrust_instances = true\n", false},
		{"another plugin only", "[claude]\nplugins = [\"koto-skills@koto\"]\n", false},
		{"shirabe among others", "[claude]\nplugins = [ \"koto-skills@koto\" , 'shirabe@tsukumogami' ] # both\n", true},
		{"the trailing comma TOML allows", "[claude]\nplugins = [\"shirabe@shirabe\",]\n", true},
		{"a header with spaces and a comment", "[ claude ] # mine\nplugins = [\"shirabe@shirabe\"]\n", true},
		{"plugins under another table", "[claude.content]\nplugins = [\"shirabe@shirabe\"]\n", false},
		{"plugins after the claude table ends", "[claude]\ntrust_instances = true\n[workspace]\nplugins = [\"shirabe@shirabe\"]\n", false},
		{"plugins before any table", "plugins = [\"shirabe@shirabe\"]\n[claude]\n", false},
		{"an array of tables named claude", "[[claude]]\nplugins = [\"shirabe@shirabe\"]\n", false},
		{"a plugin with no marketplace", "[claude]\nplugins = [\"shirabe@\", \"shirabe\"]\n", false},
		{"a name that only starts with shirabe", "[claude]\nplugins = [\"shirabe-x@m\"]\n", false},
		{"an entry it can't read leaves the line unread", "[claude]\nplugins = [\"a\\\"b@c\", \"shirabe@shirabe\"]\n", false},
		{"a commented-out line", "[claude]\n# plugins = [\"shirabe@shirabe\"]\n", false},
		{"a block quoted in a description", "description = \"\"\"\n" + block + "\"\"\"\n", false},
		{"a block in a literal string", "description = '''\n" + block + "'''\n", false},
		{"the real block follows the example", "description = '''\n[claude]\nplugins = ['other@m']\n'''\n" + block, true},
		{"plugins quoted under the real header", "[claude]\nexample = '''\nplugins = ['shirabe@m']\n'''\n", false},
		{"an escaped quote in a basic string", "description = \"\"\"\n\\\"\"\"\n" + block + "\"\"\"\n", false},
		{"quotes in a comment and a one-line string", "# \"\"\"\nname = \"'''\" # '''\n" + block, true},
		{"a string on one line and a quoted ending", "name = '''a'''\ntext = \"\"\"quoted \"text\"\"\"\"\n" + block, true},
		{"a string left open", "description = '''\n" + block, false},
		{"a one-line string cannot continue", "name = \"a\\\nb\"\n" + block, false},
		{"windows line ends", "[claude]\r\nplugins = [\"shirabe@shirabe\"]\r\n", true},
	} {
		t.Run(c.what, func(t *testing.T) {
			home, root := config(t, c.text)
			if got := Enabled(home, root); got != c.want {
				t.Fatalf("Enabled = %v, want %v", got, c.want)
			}
		})
	}
}

// TestEnabledReadsAnArrayOverSeveralLines: TOML allows line ends, comments
// and one trailing comma inside an array. An array the reader can't follow to
// its end names nothing, whatever it read on the way.
func TestEnabledReadsAnArrayOverSeveralLines(t *testing.T) {
	const reads = "[claude]\nplugins = "
	for _, c := range []struct {
		what, text string
		want       bool
	}{
		{"one entry a line, with a trailing comma", reads + "[\n  \"koto-skills@koto\",\n  \"shirabe@shirabe\",\n]\n", true},
		{"no trailing comma", reads + "[\n  \"koto-skills@koto\",\n  'shirabe@shirabe'\n]\n", true},
		{"comments between the entries", reads + "[ # the plugins\n  # workflows\n  \"shirabe@shirabe\", # it's this one, [sic]\n\n  # \"other@m\",\n  \"koto-skills@koto\"\n  # end\n] # done\ntrust_instances = true\n", true},
		{"a comma on a line of its own", reads + "[\"koto-skills@koto\"\n  ,\n  \"shirabe@shirabe\"]", true},
		{"windows line ends", "[claude]\r\nplugins = [\r\n  \"shirabe@shirabe\", # one\r\n]\r\n", true},
		{"after other keys, indented", "[workspace]\nname = \"w\"\n\n[claude]\ntrust_instances = true\n  plugins = [\n\t\"shirabe@shirabe\",\n  ]\n", true},
		{"a string holding a comma, a bracket and a hash", reads + "[\n  \"a,]#b@m\",\n  \"shirabe@shirabe\",\n]\n", true},
		{"no shirabe", reads + "[\n  \"koto-skills@koto\",\n]\n", false},
		{"an empty array", reads + "[\n]\n", false},
		{"shirabe only in a comment", reads + "[\n  # \"shirabe@shirabe\",\n  \"koto-skills@koto\", # 'shirabe@shirabe'\n]\n", false},
		{"shirabe only inside another string", reads + "[\n  \"x, 'shirabe@shirabe'\",\n]\n", false},
		{"another table's array", "[workspace]\nplugins = [\n  \"shirabe@shirabe\",\n]\n[claude]\n", false},
		{"no closing bracket", reads + "[\n  \"shirabe@shirabe\",\n", false},
		{"a table where the closing bracket should be", reads + "[\n  \"shirabe@shirabe\",\n[workspace]\nx = []\n", false},
		{"no comma between two entries", reads + "[\n  \"shirabe@shirabe\"\n  \"koto-skills@koto\"\n]\n", false},
		{"two commas", reads + "[\"shirabe@shirabe\",,]\n", false},
		{"a leading comma", reads + "[, \"shirabe@shirabe\"]\n", false},
		{"a value that isn't a string", reads + "[\n  \"shirabe@shirabe\",\n  5,\n]\n", false},
		{"an escape after shirabe", reads + "[\n  \"shirabe@shirabe\",\n  \"a\\\"b@c\",\n]\n", false},
		{"a string that never closes", reads + "[\n  \"shirabe@shirabe\",\n  \"koto-skills@koto,\n]\n", false},
		{"a string across lines", reads + "[\"\"\"\nshirabe@shirabe\"\"\"]\n", false},
		{"something after the closing bracket", reads + "[\n  \"shirabe@shirabe\",\n] x\n", false},
	} {
		t.Run(c.what, func(t *testing.T) {
			home, root := config(t, c.text)
			switch got := Enabled(home, root); {
			case c.want && !got:
				t.Error("an array written over several lines reads as no skills")
			case !c.want && got:
				t.Error("a config that names no skills, or can't be parsed, reads as some")
			}
		})
	}
}

func TestEnabledRefusesAConfigItCantTrust(t *testing.T) {
	// A config that is a symlink isn't followed.
	elsewhere := filepath.Join(t.TempDir(), "workspace.toml")
	if err := os.WriteFile(elsewhere, []byte(madeByBunki), 0o600); err != nil {
		t.Fatal(err)
	}
	home, root := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".niwa"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(root, ConfigFile)); err != nil {
		t.Fatal(err)
	}
	if Enabled(home, root) {
		t.Fatal("a symlinked config was read")
	}
	// Nor is one past the read limit.
	big := make([]byte, maxConfig+1)
	for i := range big {
		big[i] = '\n'
	}
	copy(big, madeByBunki)
	home, root = config(t, string(big))
	if Enabled(home, root) {
		t.Fatal("a config past the limit was read")
	}
}

func TestKeyNamesTheInstallListReads(t *testing.T) {
	home := t.TempDir()
	if _, ok := Key(home); ok {
		t.Fatal("no record gave a key")
	}
	if _, ok := Key(""); ok {
		t.Fatal("an empty home gave a key")
	}
	writeRecord(t, home, map[string][]entry{
		"shirabe@older":       {{Scope: "local", Version: "0.60.0", InstallPath: install(t, home, "0.60.0", "a")}},
		"shirabe@tsukumogami": {{Scope: "local", Version: "0.67.0", InstallPath: install(t, home, "0.67.0", "a")}},
		"koto-skills@koto":    {{Scope: "user", Version: "9.0.0", InstallPath: install(t, home, "9.0.0", "a")}},
	})
	if key, ok := Key(home); !ok || key != "shirabe@tsukumogami" {
		t.Fatalf("Key = %q, %v; want the highest version's", key, ok)
	}
	writeRecord(t, home, map[string][]entry{
		"shirabe@tsukumogami": {{Scope: "local", Version: "0.67.0", InstallPath: install(t, home, "0.67.0", "a")}},
		"shirabe@shirabe":     {{Scope: "user", Version: "0.50.0", InstallPath: install(t, home, "0.50.0", "a")}},
	})
	if key, ok := Key(home); !ok || key != "shirabe@shirabe" {
		t.Fatalf("Key = %q, %v; want the user-scope one's", key, ok)
	}
}
