package fixture

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// MakeStream is the stream niwa v0.49.0 printed for
// `niwa workspace make --json` of two repositories named api and web, both
// cloned, recorded under a throwaway home with the workspace's folder
// rewritten to /home/u/acme.
func MakeStream() ([]byte, error) {
	repo, err := RepoRoot()
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(repo, "testdata", "niwa", "v0.49.0", "make-api-web.jsonl"))
}

// MakeWorkspaceName is the workspace MakeStream makes.
const MakeWorkspaceName = "acme"

// Printed is one line the fake niwa replayed, and when.
type Printed struct {
	Line int       `json:"line"`
	At   time.Time `json:"at"`
}

// StreamLog reads what the fake niwa logged while replaying a stream; a
// replay that hasn't printed anything yet reads as no lines.
func (l Layout) StreamLog() ([]Printed, error) {
	f, err := os.Open(filepath.Join(l.NiwaDir, "stream.log"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Printed
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var p Printed
		if err := json.Unmarshal(sc.Bytes(), &p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, sc.Err()
}

// WorkspaceListOf is the niwa.workspace.list/v1 document listing each of
// roots, keyed by name, in state ok.
func WorkspaceListOf(rows map[string]string) string {
	list := []map[string]any{}
	for name, root := range rows {
		list = append(list, map[string]any{"name": name, "root": root, "state": "ok", "instances": 1, "repos": 1})
	}
	doc, _ := json.Marshal(map[string]any{"schema": "niwa.workspace.list/v1", "workspaces": list})
	return string(doc)
}
