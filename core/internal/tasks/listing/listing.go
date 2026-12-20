// Package listing reads the task list from niwa's own session listing,
// `niwa sessions --json`. It decides what niwa printed by the document's
// schema, not by niwa's version, so development builds work too. Output that
// is neither a listing nor a refusal, which is what a niwa without the
// listing prints, goes to the fallback source.
package listing

import (
	"context"
	"encoding/json"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// Schema names of the niwa documents the listing understands.
const (
	sessionListSchema = "niwa.session.list/v1"
	refusalSchema     = "niwa.refusal/v1"
)

// unreadableState is the workspace state niwa reports when it couldn't read
// a workspace's session records.
const unreadableState = "sessions-unreadable"

// activityAt is the one activity state niwa gives a time with.
const activityAt = "at"

// Runner runs `niwa sessions --json`. niwarun.Sessions is the real one.
type Runner func(ctx context.Context) (niwarun.Result, error)

// Source is a tasks.TaskSource backed by niwa's listing.
type Source struct {
	Run Runner

	// Fallback answers when the installed niwa has no listing. Without one,
	// that case is a failure naming the missing listing.
	Fallback tasks.TaskSource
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
	Activity *struct {
		State string `json:"state"`
		At    string `json:"at"`
	} `json:"activity"`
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
		return fromListing(doc)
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

func fromListing(doc sessionList) tasks.SourceResult {
	out := tasks.SourceResult{Mode: tasks.ModeListing}
	for _, w := range doc.Workspaces {
		if w.State == unreadableState {
			out.Problems = append(out.Problems, tasks.Problem{
				Subject:   w.Root,
				Error:     "this workspace's sessions are unreadable: niwa couldn't read its session records",
				Workspace: true,
			})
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
		}
		if t, err := time.Parse(time.RFC3339, r.Created); err == nil {
			s.Created = &t
		}
		if m := r.Mode; m != nil && !m.Unreadable {
			s.NiwaMode = m.Value
		}
		if a := r.Activity; a != nil && a.State == activityAt {
			if t, err := time.Parse(time.RFC3339, a.At); err == nil {
				s.ActiveAt = &t
			}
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
