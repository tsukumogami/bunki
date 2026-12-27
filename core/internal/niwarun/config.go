package niwarun

import "path/filepath"

// ConfigFile is where niwa keeps its own configuration, which names the
// workspaces it lists: niwa/config.toml under xdg, the value of
// XDG_CONFIG_HOME, else under .config in home. It's empty with neither.
func ConfigFile(xdg, home string) string {
	if xdg == "" {
		if home == "" {
			return ""
		}
		xdg = filepath.Join(home, ".config")
	}
	return filepath.Join(xdg, "niwa", "config.toml")
}
