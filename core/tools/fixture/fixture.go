// Package fixture lays out the files the end-to-end test and the
// sentinel-home check run bunki-core against: a home directory, a harness
// home holding one session's record, a workspace with one instance, and a
// directory holding a fake niwa that reports that session.
//
// It's test tooling. It writes files and runs the go command, so nothing in
// bunki-core may import it, which the dependency allowlist checks.
package fixture

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// The session the fake niwa reports and the record describes.
const (
	SessionID  = "7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b"
	DispatchID = "dispatch-fix-report"
	TaskName   = "fix-report-export"
	Request    = "Fix the flaky report export and add a test that covers <b>empty</b> reports."
)

// Layout is where Create put things.
type Layout struct {
	Root       string // the directory everything is under
	Home       string // HOME for bunki-core
	ClaudeHome string // CLAUDE_CONFIG_DIR for bunki-core
	Workspace  string // the workspace root the listing names
	Instance   string // the session's instance directory
	NiwaDir    string // holds the fake niwa; the only PATH entry bunki-core gets
}

// Watched names the directories bunki-core must leave untouched, keyed by a
// short label for reports.
func (l Layout) Watched() map[string]string {
	return map[string]string{
		"home":        l.Home,
		"claude-home": l.ClaudeHome,
		"workspace":   l.Workspace,
	}
}

// RepoRoot finds the module root by walking up from the working directory.
func RepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no go.mod above the working directory")
		}
		dir = parent
	}
}

// Create lays the fixture out under root and builds the fake niwa into it.
func Create(root string) (Layout, error) {
	l := Layout{
		Root:       root,
		Home:       filepath.Join(root, "home"),
		ClaudeHome: filepath.Join(root, "claude-home"),
		Workspace:  filepath.Join(root, "workspace"),
		NiwaDir:    filepath.Join(root, "bin"),
	}
	l.Instance = filepath.Join(l.Workspace, "inst-1")
	for _, dir := range []string{l.Home, l.ClaudeHome, l.Instance, l.NiwaDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return l, err
		}
	}
	if err := os.WriteFile(filepath.Join(l.Home, ".profile"), []byte("# fixture home\n"), 0o600); err != nil {
		return l, err
	}
	if err := os.WriteFile(filepath.Join(l.Instance, "README.md"), []byte("fixture instance\n"), 0o600); err != nil {
		return l, err
	}

	repo, err := RepoRoot()
	if err != nil {
		return l, err
	}
	record, err := os.ReadFile(filepath.Join(repo, "testdata", "harness", "record.jsonl"))
	if err != nil {
		return l, err
	}
	path := transcript.RecordPath(l.ClaudeHome, l.Instance, SessionID)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return l, err
	}
	if err := os.WriteFile(path, record, 0o600); err != nil {
		return l, err
	}

	listing, err := json.Marshal(sessionList(l))
	if err != nil {
		return l, err
	}
	if err := os.WriteFile(filepath.Join(l.NiwaDir, "stdout.txt"), append(listing, '\n'), 0o600); err != nil {
		return l, err
	}
	if err := os.WriteFile(filepath.Join(l.NiwaDir, "exit.txt"), []byte("0\n"), 0o600); err != nil {
		return l, err
	}

	if err := BuildFakeNiwa(filepath.Join(l.NiwaDir, "niwa")); err != nil {
		return l, err
	}
	return l, nil
}

// BuildFakeNiwa builds core/tools/fakeniwa to the executable at path. The
// fake reads stdout.txt, stderr.txt and exit.txt from beside path.
func BuildFakeNiwa(path string) error {
	repo, err := RepoRoot()
	if err != nil {
		return err
	}
	build := exec.Command("go", "build", "-o", path, "./core/tools/fakeniwa")
	build.Dir = repo
	if out, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("building the fake niwa: %v\n%s", err, out)
	}
	return nil
}

// CallsLog is where the fake niwa logs each call.
func (l Layout) CallsLog() string { return filepath.Join(l.NiwaDir, "calls.log") }

// Call is one logged run of the fake niwa.
type Call struct {
	Args []string `json:"args"`
	Env  []string `json:"env"`
	Pid  int      `json:"pid"`
}

// LongItemText is the text of item i (counted from 1) of a conversation
// WriteLongConversation wrote with n items: "Item 0001 of 0500", with
// "(prompt)" or "(closing)" after it.
func LongItemText(i, n int) string {
	kind := "prompt"
	if i%2 == 0 {
		kind = "closing"
	}
	return fmt.Sprintf("Item %04d of %04d (%s)", i, n, kind)
}

// WriteLongConversation replaces the session's record with one that the
// page shows as exactly n conversation items, n even: n/2 turns, each a
// person's prompt followed by the assistant's closing message. Item i reads
// LongItemText(i, n).
func (l Layout) WriteLongConversation(n int) error {
	if n <= 0 || n%2 != 0 {
		return fmt.Errorf("a long conversation needs a positive, even item count, not %d", n)
	}
	type message struct {
		Role    string `json:"role"`
		Content any    `json:"content"`
	}
	type origin struct {
		Kind string `json:"kind"`
	}
	type line struct {
		Type        string  `json:"type"`
		UUID        string  `json:"uuid"`
		ParentUUID  *string `json:"parentUuid"`
		SessionID   string  `json:"sessionId"`
		Timestamp   string  `json:"timestamp"`
		IsSidechain bool    `json:"isSidechain"`
		Origin      *origin `json:"origin,omitempty"`
		Message     message `json:"message"`
	}
	start := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	var out []byte
	var parent *string
	for i := 1; i <= n; i++ {
		rec := line{
			UUID:       fmt.Sprintf("b0000000-0000-4000-8000-%012d", i),
			ParentUUID: parent,
			SessionID:  SessionID,
			Timestamp:  start.Add(time.Duration(i) * time.Second).Format("2006-01-02T15:04:05.000Z"),
		}
		if i%2 == 1 {
			rec.Type = "user"
			rec.Origin = &origin{Kind: "human"}
			rec.Message = message{Role: "user", Content: LongItemText(i, n)}
		} else {
			rec.Type = "assistant"
			rec.Message = message{Role: "assistant", Content: []map[string]string{{"type": "text", "text": LongItemText(i, n)}}}
		}
		b, err := json.Marshal(rec)
		if err != nil {
			return err
		}
		out = append(append(out, b...), '\n')
		id := rec.UUID
		parent = &id
	}
	path := transcript.RecordPath(l.ClaudeHome, l.Instance, SessionID)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, out, 0o600)
}

// Hang makes the fake niwa wait secs seconds before it answers.
func (l Layout) Hang(secs int) error {
	return os.WriteFile(filepath.Join(l.NiwaDir, "sleep.txt"), []byte(fmt.Sprintf("%d\n", secs)), 0o600)
}

// sessionList is the niwa.session.list/v1 document reporting the fixture's
// one session.
func sessionList(l Layout) any {
	type session struct {
		DispatchID    string `json:"dispatch_id"`
		SessionID     string `json:"session_id"`
		ShortID       string `json:"short_id"`
		SessionName   string `json:"session_name"`
		InstanceName  string `json:"instance_name"`
		InstancePath  string `json:"instance_path"`
		WorkspaceRoot string `json:"workspace_root"`
		Agent         string `json:"agent"`
	}
	type row struct {
		Session     session `json:"session"`
		Exists      string  `json:"exists"`
		HasInstance bool    `json:"has_instance"`
		Created     string  `json:"created"`
	}
	type workspace struct {
		Root  string   `json:"root"`
		Names []string `json:"names"`
		State string   `json:"state"`
	}
	return struct {
		Schema     string      `json:"schema"`
		Workspaces []workspace `json:"workspaces"`
		Sessions   []row       `json:"sessions"`
	}{
		Schema:     "niwa.session.list/v1",
		Workspaces: []workspace{{Root: l.Workspace, Names: []string{"fixture"}, State: "ok"}},
		Sessions: []row{{
			Session: session{
				DispatchID:    DispatchID,
				SessionID:     SessionID,
				ShortID:       SessionID[:8],
				SessionName:   TaskName,
				InstanceName:  "inst-1",
				InstancePath:  l.Instance,
				WorkspaceRoot: l.Workspace,
				Agent:         "claude",
			},
			Exists:      "yes",
			HasInstance: true,
			Created:     "2026-11-30T10:00:00Z",
		}},
	}
}
