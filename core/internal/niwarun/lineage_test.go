package niwarun

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLineageRunsInTheFolderWithTheFixedShape(t *testing.T) {
	dir := fakeNiwa(t, `pwd > cwd
for a in "$@"; do printf '%s\n' "$a"; done > args
echo listed
exit 1
`)
	ws := t.TempDir()
	res, err := Runner{SearchPath: []string{dir, "/bin"}}.Lineage(context.Background(), ws)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(res.Stdout)); got != "listed" || res.ExitCode != 1 {
		t.Fatalf("got output %q and exit code %d, want niwa's own: listed and 1", got, res.ExitCode)
	}
	args, _ := os.ReadFile(filepath.Join(ws, "args"))
	if want := "lineage\nlist\n--json\n"; string(args) != want {
		t.Fatalf("args = %q, want %q", args, want)
	}
	cwd, _ := os.ReadFile(filepath.Join(ws, "cwd"))
	resolved, _ := filepath.EvalSymlinks(ws)
	if got := strings.TrimSpace(string(cwd)); got != ws && got != resolved {
		t.Fatalf("niwa ran in %q, want %q", got, ws)
	}
}

func TestLineageRefusesARelativeFolder(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	r := Runner{SearchPath: []string{fakeNiwa(t, "touch "+marker+"\n"), "/bin"}}
	for _, dir := range []string{"", ".", "ws", "../ws"} {
		if _, err := r.Lineage(context.Background(), dir); err != ErrRelativeDir {
			t.Fatalf("Lineage(%q) err = %v, want ErrRelativeDir", dir, err)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("niwa ran for a relative folder")
	}
}
