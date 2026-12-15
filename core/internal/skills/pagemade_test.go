package skills

import (
	"os"
	"path/filepath"
	"testing"
)

// A workspace made from the page, whose make form asked for skills, has the
// installed shirabe in its config's [claude] plugins and nothing in the
// root's Claude settings, which niwa wrote before bunki added the plugin.
// niwa enables the plugin in each instance it makes there, so its sessions
// run the skills and the form must offer them.
func TestAPageMadeWorkspaceRunsTheInstalledSkills(t *testing.T) {
	home := t.TempDir()
	writeRecord(t, home, map[string][]entry{
		"shirabe@shirabe": {{Scope: "local", Version: "0.67.0", InstallPath: install(t, home, "0.67.0", "work-on")}},
	})
	root := t.TempDir()
	for path, text := range map[string]string{
		filepath.Join(root, ".niwa", "workspace.toml"): "[workspace]\nname = \"made\"\n\n" +
			"# Added by bunki when this workspace was made, because the make form asked it to.\n" +
			"[claude]\ntrust_instances = true\nplugins = [\"shirabe@shirabe\"]\n",
		filepath.Join(root, ".claude", "settings.json"): `{"hooks":{}}`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if !Enabled(home, root) {
		t.Fatal("a workspace made from the page can't run the installed shirabe skills: " +
			"its config names shirabe@shirabe in [claude] plugins, but Enabled says no")
	}
}
