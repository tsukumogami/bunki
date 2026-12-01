// Package tasks turns the sessions a source reports into the task list the
// page shows. Sources live in subpackages; Shape is shared by all of them, so
// they can't disagree about which tasks exist or what they're called.
package tasks

import (
	"context"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// Session is one session as a source reports it.
type Session struct {
	DispatchID, SessionID, SessionName, InstanceName string
	InstancePath, WorkspaceRoot, Agent               string
	Created                                          *time.Time
}

// Problem is a command or a root, and what failed.
type Problem struct{ Subject, Error string }

// Mode says where the sessions came from.
type Mode string

// The two modes a source can report.
const (
	ModeListing Mode = "listing"
	ModeRecords Mode = "records"
)

// SourceResult is everything a source found on one read.
type SourceResult struct {
	Sessions []Session
	Problems []Problem
	Mode     Mode
}

// TaskSource reads the sessions behind the task list. It's called on every
// request and keeps nothing between calls.
type TaskSource interface {
	Sessions(ctx context.Context) SourceResult
}

// Task is one list entry plus the session it currently points at.
type Task struct {
	Entry   pagedata.TaskEntry
	Session Session
}

// token is the shape of an id that may become part of a path: letters,
// digits, '.', '_' and '-'.
var token = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// displayName is the character set niwa allows in session names: letters,
// digits, spaces and -_.:/, at most 128 characters.
var displayName = regexp.MustCompile(`^[A-Za-z0-9 _.:/-]{1,128}$`)

// Shape validates the sessions in r, keys each by dispatch id (or session id
// when there's none), keeps the most recently created session per key, names
// each task and sorts newest first. It touches no file and runs nothing.
func Shape(r SourceResult) ([]Task, pagedata.TaskList) {
	list := pagedata.TaskList{
		Schema:   pagedata.TaskListSchema,
		Mode:     string(r.Mode),
		Problems: []pagedata.Problem{},
		Tasks:    []pagedata.TaskEntry{},
	}
	for _, p := range r.Problems {
		list.Problems = append(list.Problems, pagedata.Problem{Subject: p.Subject, Error: p.Error})
	}

	byKey := map[string]Session{}
	var order []string
	for _, s := range r.Sessions {
		if err := validate(s); err != "" {
			list.Problems = append(list.Problems, pagedata.Problem{Subject: subject(s), Error: err})
			continue
		}
		key := s.DispatchID
		if key == "" {
			key = s.SessionID
		}
		prev, seen := byKey[key]
		if !seen {
			order = append(order, key)
			byKey[key] = s
		} else if newer(s, prev) {
			byKey[key] = s
		}
	}

	tasks := make([]Task, 0, len(order))
	for _, key := range order {
		s := byKey[key]
		tasks = append(tasks, Task{
			Entry: pagedata.TaskEntry{
				ID:            key,
				Name:          name(s),
				Created:       s.Created,
				Agent:         s.Agent,
				WorkspaceRoot: s.WorkspaceRoot,
			},
			Session: s,
		})
	}
	sort.SliceStable(tasks, func(i, j int) bool {
		return before(tasks[i].Session, tasks[j].Session)
	})
	for _, t := range tasks {
		list.Tasks = append(list.Tasks, t.Entry)
	}
	return tasks, list
}

// validate returns why s can't be shown as a task, or "" when it can.
func validate(s Session) string {
	switch {
	case !isToken(s.SessionID):
		return "the session id isn't a plain token"
	case s.DispatchID != "" && !isToken(s.DispatchID):
		return "the dispatch id isn't a plain token"
	case s.InstancePath == "" || !filepath.IsAbs(s.InstancePath):
		return "the instance path isn't absolute"
	case s.WorkspaceRoot != "" && !filepath.IsAbs(s.WorkspaceRoot):
		return "the workspace root isn't absolute"
	case s.SessionName != "" && !displayName.MatchString(s.SessionName):
		return "the session name holds characters niwa doesn't allow"
	case s.InstanceName != "" && !displayName.MatchString(s.InstanceName):
		return "the instance name holds characters niwa doesn't allow"
	case s.Agent != "" && !isToken(s.Agent):
		return "the agent name isn't a plain token"
	}
	return ""
}

func isToken(s string) bool {
	return token.MatchString(s) && !strings.Contains(s, "..")
}

// subject names a session in a problem without repeating anything that
// failed validation.
func subject(s Session) string {
	if isToken(s.SessionID) {
		return "session " + s.SessionID
	}
	return "a session"
}

func name(s Session) string {
	switch {
	case s.SessionName != "":
		return s.SessionName
	case s.InstanceName != "":
		return s.InstanceName
	case len(s.SessionID) > 8:
		return s.SessionID[:8]
	default:
		return s.SessionID
	}
}

// newer reports whether a was created after b; a session with no creation
// time is never newer than one with a time.
func newer(a, b Session) bool {
	switch {
	case a.Created == nil:
		return false
	case b.Created == nil:
		return true
	default:
		return a.Created.After(*b.Created)
	}
}

// before orders tasks newest first, ties by session id, untimed last.
func before(a, b Session) bool {
	switch {
	case a.Created != nil && b.Created == nil:
		return true
	case a.Created == nil && b.Created != nil:
		return false
	case a.Created != nil && !a.Created.Equal(*b.Created):
		return a.Created.After(*b.Created)
	default:
		return a.SessionID < b.SessionID
	}
}
