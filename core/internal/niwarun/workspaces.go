package niwarun

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/tsukumogami/bunki/core/internal/fsread"
)

// Schema names of the documents read here.
const (
	workspaceListSchema = "niwa.workspace.list/v1"
	stateOK             = "ok"
)

// MaxWorkspaces is the most workspaces bunki-core keeps from one answer.
const MaxWorkspaces = 512

// ErrUnreadable is returned when niwa ran but its answer isn't a document
// bunki-core can read, or the run didn't finish.
var ErrUnreadable = errors.New("bunki couldn't read niwa's answer")

// Workspace is one workspace a task can be started in: its registered name
// and its root folder, absolute and cleaned.
type Workspace struct {
	Name string `json:"name"`
	Root string `json:"root"`
}

// Workspaces runs `niwa workspace list --json` and returns the workspaces in
// state ok, one per folder, in niwa's order. An error is ErrNotFound when
// niwa isn't on the search path, and ErrUnreadable otherwise.
func (r Runner) Workspaces(ctx context.Context) ([]Workspace, error) {
	res, err := r.run(ctx, invocation{
		args:    []string{subWorkspace, subList, flagJSON},
		timeout: WorkspacesTimeout,
		max:     MaxOutput,
	})
	if errors.Is(err, ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil || res.ExitCode != 0 {
		return nil, ErrUnreadable
	}
	return readWorkspaces(res.Stdout)
}

// readWorkspaces reads a niwa.workspace.list/v1 document. Rows in any state
// but ok are left out, and so are rows whose root isn't an absolute path or
// whose name or root holds a control character. A folder niwa lists twice,
// under two names or through a symlink, is kept once, under the name it has
// first.
func readWorkspaces(out []byte) ([]Workspace, error) {
	var doc struct {
		Schema     string `json:"schema"`
		Workspaces []struct {
			Name  string `json:"name"`
			Root  string `json:"root"`
			State string `json:"state"`
		} `json:"workspaces"`
	}
	if err := json.Unmarshal(out, &doc); err != nil || doc.Schema != workspaceListSchema {
		return nil, ErrUnreadable
	}
	found := []Workspace{}
	seen := map[string]bool{}
	for _, row := range doc.Workspaces {
		if len(found) == MaxWorkspaces {
			break
		}
		root, ok := CleanRoot(row.Root)
		if row.State != stateOK || !ok || hasControl(row.Name) {
			continue
		}
		folder := root
		if resolved, err := fsread.Resolve(root); err == nil {
			folder = resolved
		}
		if seen[folder] {
			continue
		}
		seen[folder] = true
		found = append(found, Workspace{Name: row.Name, Root: root})
	}
	return found, nil
}

// CleanRoot is a workspace root as niwa printed it, cleaned, and whether bunki
// goes by it: an absolute path that holds no control character.
func CleanRoot(root string) (string, bool) {
	if !filepath.IsAbs(root) || hasControl(root) {
		return "", false
	}
	return filepath.Clean(root), true
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, unicode.IsControl)
}
