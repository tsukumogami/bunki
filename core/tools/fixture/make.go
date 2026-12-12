package fixture

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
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
	return readStream("make-api-web.jsonl")
}

// MakeStreamAPIFirst is MakeStream with its two repo-finished lines
// swapped, so api is reported cloned before web: the other order niwa may
// print a make's repository lines in. Only the order of those two lines
// differs from the recording.
func MakeStreamAPIFirst() ([]byte, error) {
	stream, err := MakeStream()
	if err != nil {
		return nil, err
	}
	lines := bytes.SplitAfter(stream, []byte("\n"))
	var finished []int
	for i, line := range lines {
		if bytes.Contains(line, []byte(`"event":"repo-finished"`)) {
			finished = append(finished, i)
		}
	}
	if len(finished) != 2 || !bytes.Contains(lines[finished[0]], []byte(`"repo":"web"`)) {
		return nil, fmt.Errorf("the recorded make stream doesn't finish web and then api")
	}
	lines[finished[0]], lines[finished[1]] = lines[finished[1]], lines[finished[0]]
	return bytes.Join(lines, nil), nil
}

// MakeFailedStream is the stream niwa v0.49.0 printed for
// `niwa workspace make --json` of two public repositories named api and web
// whose web clone couldn't reach its host: api is reported cloned before
// web, web's repo-finished line and its entry in the make document say
// failed with reason network, the clone step still finishes ok, and niwa
// exited 7. It was recorded under a throwaway home with the home rewritten
// to /home/u.
func MakeFailedStream() ([]byte, error) {
	return readStream("make-api-web-network.jsonl")
}

// RetryStream is the stream niwa v0.49.0 printed for
// `niwa workspace retry --json acme web` run in the workspace
// MakeFailedStream left, once web's host could be reached: clone, content
// and state, then the niwa.workspace.retry/v1 document listing both
// repositories cloned. It was recorded the same way, and niwa exited 0.
func RetryStream() ([]byte, error) {
	return readStream("retry-web.jsonl")
}

// RetryRefusal is the one-line niwa.refusal/v1 document niwa prints when it
// refuses `niwa workspace retry --json acme web` with reason.
func RetryRefusal(reason, detail string) string {
	doc, _ := json.Marshal(map[string]any{
		"schema":  "niwa.refusal/v1",
		"command": "workspace retry",
		"request": map[string]string{"instance": MakeWorkspaceName, "repo": "web"},
		"reason":  reason,
		"detail":  detail,
	})
	return string(doc) + "\n"
}

// MakeRefusal is the one-line niwa.refusal/v1 document niwa prints when it
// refuses `niwa workspace make --json` of the workspace acme with reason.
func MakeRefusal(reason, detail string) string {
	doc, _ := json.Marshal(map[string]any{
		"schema":  "niwa.refusal/v1",
		"command": "workspace make",
		"request": map[string]string{"name": MakeWorkspaceName},
		"reason":  reason,
		"detail":  detail,
	})
	return string(doc) + "\n"
}

func readStream(name string) ([]byte, error) {
	repo, err := RepoRoot()
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(repo, "testdata", "niwa", "v0.49.0", name))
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
