package fixture

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// LineageEntry is one entry of a lineage listing: session's record names
// parent as the session that started it. WrittenAt is the entry's time as
// niwa writes it, RFC 3339; empty means 2026-11-30T10:00:00Z.
type LineageEntry struct {
	Session, Parent, WrittenAt string
}

// LineageList is the niwa.lineage.list/v1 document holding entries, each
// with the other fields niwa writes, which bunki doesn't read.
func LineageList(entries ...LineageEntry) string {
	list := []map[string]any{}
	for i, e := range entries {
		list = append(list, lineageRecord(fmt.Sprintf("d-%04d", i), e))
	}
	doc, _ := json.Marshal(map[string]any{"schema": "niwa.lineage.list/v1", "entries": list})
	return string(doc)
}

// lineageRecord is e as niwa records it for the start named dispatchID, and
// as its listing repeats it.
func lineageRecord(dispatchID string, e LineageEntry) map[string]any {
	at := e.WrittenAt
	if at == "" {
		at = "2026-11-30T10:00:00Z"
	}
	return map[string]any{
		"schema":          "niwa.lineage/v1",
		"dispatch_id":     dispatchID,
		"instance":        "inst-1",
		"agent":           "claude",
		"origin":          "dispatch",
		"written_at":      at,
		"session_id":      e.Session,
		"parent_session":  map[string]any{"id": e.Parent, "source": "observed"},
		"parent_dispatch": map[string]any{"id": "", "source": "unverified"},
		"principal":       "fixture",
	}
}

// WriteLineage writes e into the workspace at root as niwa keeps it, in
// .niwa-lineage/<dispatch id>.json: the change that says a session's starter
// may differ. What a lineage read answers is SetLineage's.
func WriteLineage(root, dispatchID string, e LineageEntry) error {
	return putJSON(filepath.Join(root, ".niwa-lineage", dispatchID+".json"), lineageRecord(dispatchID, e))
}

// LineageAnswer is how the fake niwa answers `lineage list --json` run in
// one folder: it waits Sleep seconds, prints Stdout and exits with Exit.
type LineageAnswer struct {
	Stdout string
	Exit   int
	Sleep  int
}

// LineageDir is where the fake niwa in niwaDir looks for its answer to a
// lineage listing run in workspace. The fake computes the same path.
func LineageDir(niwaDir, workspace string) string {
	if resolved, err := filepath.EvalSymlinks(workspace); err == nil {
		workspace = resolved
	}
	sum := sha256.Sum256([]byte(workspace))
	return filepath.Join(niwaDir, "lineage", hex.EncodeToString(sum[:8]))
}

// SetLineage makes the fake niwa in niwaDir answer a lineage listing run in
// workspace with a. workspace must exist, since its resolved path names the
// answer. Each file is written whole and renamed into place, so a listing
// running meanwhile reads the old answer or the new one.
func SetLineage(niwaDir, workspace string, a LineageAnswer) error {
	dir := LineageDir(niwaDir, workspace)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	files := map[string]string{
		"stdout.txt": a.Stdout + "\n",
		"exit.txt":   fmt.Sprintf("%d\n", a.Exit),
		"sleep.txt":  fmt.Sprintf("%d\n", a.Sleep),
	}
	for name, body := range files {
		tmp := filepath.Join(dir, "."+name+".tmp")
		if err := os.WriteFile(tmp, []byte(body), 0o600); err != nil {
			return err
		}
		if err := os.Rename(tmp, filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}

// ClearLineage removes the fake niwa's answer for workspace, so a lineage
// listing run there exits 2 and prints nothing, as a niwa without the
// command does.
func ClearLineage(niwaDir, workspace string) error {
	return os.RemoveAll(LineageDir(niwaDir, workspace))
}
