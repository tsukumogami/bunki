package niwarun

import (
	"path/filepath"
	"testing"
)

func TestConfigFile(t *testing.T) {
	for _, c := range []struct{ xdg, home, want string }{
		{"/x", "/home/p", "/x/niwa/config.toml"},
		{"", "/home/p", "/home/p/.config/niwa/config.toml"},
		{"/x", "", "/x/niwa/config.toml"},
		{"", "", ""},
	} {
		if got := ConfigFile(c.xdg, c.home); got != filepath.FromSlash(c.want) {
			t.Errorf("with XDG_CONFIG_HOME %q and home %q, niwa's configuration is at %q, want %q", c.xdg, c.home, got, c.want)
		}
	}
}
