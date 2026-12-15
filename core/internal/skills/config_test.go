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
		{"an array over several lines isn't read", "[claude]\nplugins = [\n  \"shirabe@shirabe\",\n]\n", false},
		{"an entry it can't read leaves the line unread", "[claude]\nplugins = [\"a\\\"b@c\", \"shirabe@shirabe\"]\n", false},
		{"a commented-out line", "[claude]\n# plugins = [\"shirabe@shirabe\"]\n", false},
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
