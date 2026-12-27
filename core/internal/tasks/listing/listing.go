// Package listing reads the task list from niwa's own session listing,
// `niwa sessions --json`. It decides what niwa printed by the document's
// schema, not by niwa's version, so development builds work too. Output that
// is neither a listing nor a refusal, which is what a niwa without the
// listing prints, goes to the fallback source.
package listing

import (
	"context"
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/spelling"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// Schema names of the niwa documents the listing understands.
const (
	sessionListSchema = "niwa.session.list/v1"
	refusalSchema     = "niwa.refusal/v1"
)

// The activity states and the one unknown reason that say something about when
// a person was last active. beyondRead means no person's turn sits in the last
// 8 MiB of the transcript, which is far more than a session writes in the time
// bunki asks about, so it's read as nobody there recently.
const (
	activityAt      = "at"
	activityNone    = "none"
	activityUnknown = "unknown"
	beyondRead      = "beyond-read"
)

// Runner runs `niwa sessions --json`. niwarun.Sessions is the real one.
type Runner func(ctx context.Context) (niwarun.Result, error)

// Source is a tasks.TaskSource backed by niwa's listing.
type Source struct {
	Run Runner

	// Fallback answers when the installed niwa has no listing. Without one,
	// that case is a failure naming the missing listing.
	Fallback tasks.TaskSource

	// Folders settles the spelling of the workspaces niwa names.
	Folders *spelling.Settler
}

type sessionList struct {
	Schema     string      `json:"schema"`
	Workspaces []workspace `json:"workspaces"`
	Sessions   []row       `json:"sessions"`
}

type workspace struct {
	Root  string `json:"root"`
	State string `json:"state"`
}

type row struct {
	Session struct {
		DispatchID    string `json:"dispatch_id"`
		SessionID     string `json:"session_id"`
		ShortID       string `json:"short_id"`
		SessionName   string `json:"session_name"`
		CurrentName   string `json:"current_name"`
		InstanceName  string `json:"instance_name"`
		InstancePath  string `json:"instance_path"`
		WorkspaceRoot string `json:"workspace_root"`
		Agent         string `json:"agent"`
	} `json:"session"`
	Exists  string `json:"exists"`
	Created string `json:"created"`

	// DispatchRole is niwa's dispatch_role for the row (niwa#1173); nil
	// when niwa leaves the key out because it predates it.
	DispatchRole *string `json:"dispatch_role"`

	// Mode and Activity are niwa's own facts about the session (niwa
	// v0.49.0); nil when niwa leaves them out.
	Mode *struct {
		Value      string `json:"value"`
		Unreadable bool   `json:"unreadable"`
	} `json:"mode"`
	Activity *activity `json:"activity"`
}

type activity struct {
	State  string `json:"state"`
	At     string `json:"at"`
	Reason string `json:"reason"`
}

// read is the session's activity as bunki uses it. A missing member, a state
// or reason that says nothing about a person, or one bunki doesn't know, and a
// time that doesn't parse are all can't tell.
func (a *activity) read() tasks.Activity {
	switch {
	case a == nil:
		return tasks.Activity{}
	case a.State == activityNone, a.State == activityUnknown && a.Reason == beyondRead:
		return tasks.Activity{Known: true}
	case a.State == activityAt:
		if t, err := time.Parse(time.RFC3339, a.At); err == nil {
			return tasks.Activity{Known: true, At: &t}
		}
	}
	return tasks.Activity{}
}

type refusal struct {
	Reason string `json:"reason"`
	Detail string `json:"detail"`
}

// Sessions runs niwa and turns what it printed into sessions and problems.
func (s Source) Sessions(ctx context.Context, roots tasks.Roots) tasks.SourceResult {
	res, err := s.Run(ctx)
	if err != nil {
		return failed("niwa", "couldn't run niwa sessions --json: "+err.Error())
	}

	var head struct {
		Schema string `json:"schema"`
	}
	_ = json.Unmarshal(res.Stdout, &head)

	switch head.Schema {
	case sessionListSchema:
		var doc sessionList
		if err := json.Unmarshal(res.Stdout, &doc); err != nil {
			return failed("niwa", "niwa sessions --json printed a listing that doesn't parse: "+err.Error())
		}
		return fromListing(doc, s.Folders)
	case refusalSchema:
		var r refusal
		_ = json.Unmarshal(res.Stdout, &r)
		msg := r.Detail
		if msg == "" {
			msg = r.Reason
		}
		if msg == "" {
			msg = "niwa refused without saying why"
		}
		return failed("niwa", "niwa refused to list sessions: "+msg)
	default:
		// An older niwa that has no session listing ends up here.
		if s.Fallback != nil {
			return s.Fallback.Sessions(ctx, roots)
		}
		return failed("niwa", "this niwa has no session listing (niwa sessions --json)")
	}
}

// unreadWords say, for each state in which niwa's listing holds none of a
// workspace's sessions though they may be there, what's wrong.
var unreadWords = map[string]string{
	tasks.WorkspaceRootUnreadable:     "niwa can't open this workspace's folder, so its sessions aren't listed. They're still there.",
	tasks.WorkspaceMidRefresh:         "niwa's refresh of this workspace stopped partway, so its sessions aren't listed. They're still there.",
	tasks.WorkspaceSessionsUnreadable: "this workspace's sessions are unreadable: niwa couldn't read its session records",
}

// settle gives every workspace in doc the one spelling bunki goes by. niwa
// resolves links itself, except in a folder it can't look into, which it names
// another way than it did before.
func (doc *sessionList) settle(f *spelling.Settler) {
	var named []*string
	for i := range doc.Workspaces {
		named = append(named, &doc.Workspaces[i].Root)
	}
	for i := range doc.Sessions {
		named = append(named, &doc.Sessions[i].Session.WorkspaceRoot)
	}
	// A root that isn't absolute is left for tasks.Shape to report.
	named = slices.DeleteFunc(named, func(root *string) bool { return !filepath.IsAbs(*root) })
	roots := map[string]string{}
	for _, root := range named {
		roots[*root] = ""
	}
	spelled := slices.Sorted(maps.Keys(roots))
	for i, got := range f.All(spelled) {
		roots[spelled[i]] = got.Folder
	}
	for _, root := range named {
		*root = roots[*root]
	}
	// A folder niwa read under one spelling lacks nothing for having another it
	// couldn't follow.
	read := map[string]bool{}
	for _, w := range doc.Workspaces {
		read[w.Root] = read[w.Root] || w.State == tasks.WorkspaceOK
	}
	doc.Workspaces = slices.DeleteFunc(doc.Workspaces, func(w workspace) bool {
		return read[w.Root] && w.State != tasks.WorkspaceOK
	})
}

func fromListing(doc sessionList, f *spelling.Settler) tasks.SourceResult {
	doc.settle(f)
	out := tasks.SourceResult{Mode: tasks.ModeListing}
	for _, w := range doc.Workspaces {
		out.Workspaces = append(out.Workspaces, tasks.Workspace{Root: w.Root, State: w.State})
		if why := unreadWords[w.State]; why != "" {
			out.Problems = append(out.Problems, tasks.Problem{Subject: w.Root, Error: why, Workspace: true})
		}
	}
	for _, r := range doc.Sessions {
		s := tasks.Session{
			DispatchID:    r.Session.DispatchID,
			SessionID:     r.Session.SessionID,
			ShortID:       r.Session.ShortID,
			SessionName:   r.Session.SessionName,
			CurrentName:   r.Session.CurrentName,
			InstanceName:  r.Session.InstanceName,
			InstancePath:  r.Session.InstancePath,
			WorkspaceRoot: r.Session.WorkspaceRoot,
			Agent:         r.Session.Agent,
			Exists:        r.Exists,
			DispatchRole:  r.DispatchRole,
			Activity:      r.Activity.read(),
		}
		if t, err := time.Parse(time.RFC3339, r.Created); err == nil {
			s.Created = &t
		}
		if m := r.Mode; m != nil && !m.Unreadable {
			s.NiwaMode = m.Value
		}
		out.Sessions = append(out.Sessions, s)
	}
	return out
}

func failed(subject, msg string) tasks.SourceResult {
	return tasks.SourceResult{
		Mode:     tasks.ModeListing,
		Problems: []tasks.Problem{{Subject: subject, Error: msg}},
		Unread:   true,
	}
}
