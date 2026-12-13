// Package records is the task list's fallback for a niwa that has no
// session listing: it reads niwa's own session record files,
// <root>/.niwa/sessions/<session id>.json, under each root named with
// --workspace-root. Those files are niwa's private format, so this package
// only reads and maps fields; validation, filtering, naming and ordering are
// tasks.Shape's, shared with the listing.
//
// Delete this package, and the fallback branch in tasks/listing, once every
// niwa bunki supports has `niwa sessions --json`.
package records

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// MaxRecord is the largest session record file read. niwa's records are a
// few hundred bytes; a larger file is skipped like one that doesn't parse.
const MaxRecord = 64 << 10

// claudeAgent is what niwa reads an absent agent as: records written before
// niwa recorded the agent describe Claude sessions.
const claudeAgent = "claude"

// NoRootsMessage is the problem shown when the fallback has no root to read.
const NoRootsMessage = "this niwa has no session listing (niwa sessions --json); " +
	"start bunki-core with --workspace-root <workspace root> for each workspace to read its session records directly"

// Source is a tasks.TaskSource that reads session record files.
type Source struct{}

// record is the part of niwa's session record the task list uses.
type record struct {
	SessionID    string `json:"session_id"`
	DispatchID   string `json:"dispatch_id"`
	SessionName  string `json:"session_name"`
	InstanceName string `json:"instance_name"`
	InstancePath string `json:"instance_path"`
	Agent        string `json:"agent"`
	Created      string `json:"created"`
}

// Sessions reads every usable root's session records. With no roots named it
// returns one problem saying how to name them; a root whose records can't be
// listed becomes a problem naming that root, and the other roots still count.
func (Source) Sessions(ctx context.Context, roots tasks.Roots) tasks.SourceResult {
	out := tasks.SourceResult{Mode: tasks.ModeRecords}
	if !roots.Named {
		out.Problems = append(out.Problems, tasks.Problem{Subject: "niwa", Error: NoRootsMessage})
		return out
	}
	for _, root := range roots.Usable {
		// The api server reads the task list under a context that's never
		// cancelled, so a client going away doesn't end this loop; what
		// bounds it there is the record size cap. The check stays for a
		// caller that passes a cancellable context.
		if ctx.Err() != nil {
			out.Problems = append(out.Problems, tasks.Problem{Subject: "bunki-core", Error: "the request ended before every root was read"})
			out.Unread = true
			return out
		}
		sessions, err := readRoot(root.Path)
		if err != nil {
			out.Problems = append(out.Problems, tasks.Problem{
				Subject:   root.Path,
				Error:     "this workspace's sessions are unreadable: " + err.Error(),
				Workspace: true,
			})
			continue
		}
		out.Sessions = append(out.Sessions, sessions...)
	}
	return out
}

// readRoot maps each record under root. A workspace with no sessions
// directory has no sessions, as niwa itself reads it. A file that can't be
// read or doesn't parse is skipped.
func readRoot(root string) ([]tasks.Session, error) {
	dir := filepath.Join(root, ".niwa", "sessions")
	names, err := fsread.List(dir, ".json")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []tasks.Session
	for _, name := range names {
		// A record that can't be read, is too large or doesn't parse is
		// skipped without a problem entry: niwa writes records while a
		// session runs, so a half-written file is expected and says nothing
		// about the workspace. A session with a bad field still parses and
		// reaches tasks.Shape, which reports it.
		data, err := fsread.ReadSmall(filepath.Join(dir, name), MaxRecord)
		if err != nil {
			continue
		}
		var r record
		if err := json.Unmarshal(data, &r); err != nil {
			continue
		}
		out = append(out, session(r, root))
	}
	return out, nil
}

func session(r record, root string) tasks.Session {
	s := tasks.Session{
		DispatchID:    r.DispatchID,
		SessionID:     r.SessionID,
		SessionName:   r.SessionName,
		InstanceName:  r.InstanceName,
		InstancePath:  r.InstancePath,
		WorkspaceRoot: root,
		Agent:         r.Agent,
	}
	if s.Agent == "" {
		s.Agent = claudeAgent
	}
	// The listing prints creation times in UTC to the second; cutting the
	// record's time the same way keeps both sources ordering ties alike.
	if t, err := time.Parse(time.RFC3339, r.Created); err == nil && !t.IsZero() {
		t = t.UTC().Truncate(time.Second)
		s.Created = &t
	}
	return s
}
