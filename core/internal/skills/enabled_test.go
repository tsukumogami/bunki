package skills

import (
	"os"
	"path/filepath"
	"testing"
)

// settingsFiles writes the user, project and local settings Enabled reads;
// an empty text leaves that file out.
func settingsFiles(t *testing.T, user, project, local string) (home, root string) {
	t.Helper()
	home, root = t.TempDir(), t.TempDir()
	for i, text := range []string{user, project, local} {
		if text == "" {
			continue
		}
		path := SettingsPaths(home, root)[i]
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home, root
}

func TestEnabledReadsEnabledPluginsInPrecedence(t *testing.T) {
	const (
		on    = `{"enabledPlugins":{"shirabe@shirabe":true}}`
		off   = `{"enabledPlugins":{"shirabe@shirabe":false}}`
		other = `{"enabledPlugins":{"koto-skills@koto":true,"shirabe-x@m":true,"shirabe":true}}`
	)
	for _, c := range []struct {
		what                 string
		user, project, local string
		want                 bool
	}{
		{"nothing written", "", "", "", false},
		{"a workspace made from the page names no plugin", "", `{"hooks":{}}`, "", false},
		{"the workspace config's plugins, as niwa writes them", "", on, "", true},
		{"a user-scope install", on, "", "", true},
		{"another marketplace's shirabe", "", `{"enabledPlugins":{"shirabe@elsewhere":true}}`, "", true},
		{"other plugins only", other, other, other, false},
		{"the project turns the user's off", on, off, "", false},
		{"local turns the project's off", "", on, off, false},
		{"local turns it on", "", off, on, true},
		{"a value that isn't a boolean says nothing", on, `{"enabledPlugins":{"shirabe@shirabe":"no"}}`, "", true},
		{"a file that isn't JSON says nothing", "", "not json", on, true},
		{"enabledPlugins that isn't an object says nothing", "", `{"enabledPlugins":["shirabe@shirabe"]}`, "", false},
	} {
		t.Run(c.what, func(t *testing.T) {
			home, root := settingsFiles(t, c.user, c.project, c.local)
			if got := Enabled(home, root); got != c.want {
				t.Fatalf("Enabled = %v, want %v", got, c.want)
			}
		})
	}
}

func TestEnabledRefusesWhatItCantTrust(t *testing.T) {
	const on = `{"enabledPlugins":{"shirabe@shirabe":true}}`
	home, root := settingsFiles(t, "", on, "")
	if Enabled("", root) || Enabled(home, "") || Enabled(home, "relative/root") {
		t.Fatal("an empty home, an empty root or a relative root must give false")
	}

	// A project settings file that is a symlink isn't followed.
	elsewhere := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(elsewhere, []byte(on), 0o600); err != nil {
		t.Fatal(err)
	}
	home, root = settingsFiles(t, "", "", "")
	if err := os.MkdirAll(filepath.Join(root, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, SettingsPaths(home, root)[1]); err != nil {
		t.Fatal(err)
	}
	if Enabled(home, root) {
		t.Fatal("a symlinked settings file was read")
	}

	// A settings file past the read limit says nothing.
	big := make([]byte, maxSettings+1)
	copy(big, on)
	for i := len(on); i < len(big); i++ {
		big[i] = ' '
	}
	home, root = settingsFiles(t, "", string(big), "")
	if Enabled(home, root) {
		t.Fatal("a settings file past the limit was read")
	}
}
