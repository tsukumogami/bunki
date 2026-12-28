// Package tasks turns the sessions a source reports into the task list the
// page shows. Sources live in subpackages; ResolveRoots and Shape are shared
// by all of them, so they can't disagree about which tasks exist, which roots
// they come from or what they're called.
package tasks

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/spelling"
)

// Session is one session as a source reports it.
type Session struct {
	DispatchID, SessionID, SessionName, InstanceName string
	InstancePath, WorkspaceRoot, Agent               string
	Created                                          *time.Time

	// ShortID is niwa's short id for the session, the one `claude attach`
	// takes; empty when the source doesn't give one.
	ShortID string

	// CurrentName is the name the session carries in its agent now, which a
	// person may have changed after dispatch (Claude Code's /rename), while
	// SessionName stays the dispatch-time name. niwa v0.57.0 and later report
	// it as current_name; it's empty when niwa leaves it out or predates it.
	CurrentName string

	// DispatchRole is the dispatch_role niwa reports for the session, as
	// niwa wrote it; nil when the source doesn't give one, which is what a
	// niwa from before the field, or the records fallback, gives.
	DispatchRole *string

	// NiwaMode is the mode niwa holds for the session, "auto" or
	// "interactive", as niwa wrote it. It's empty when niwa gives none or
	// couldn't read it, which is also what the records fallback gives.
	NiwaMode string

	// Activity is when a person was last active in the session, as niwa
	// reports it.
	Activity Activity

	// Exists is niwa's answer to whether the session still exists: "yes",
	// "no", or anything else, such as "unknown" or nothing at all, when niwa
	// couldn't tell or a source doesn't say.
	Exists string
}

// ID is what the page knows the session by: its dispatch id, or its session id
// when it has none.
func (s Session) ID() string {
	if s.DispatchID != "" {
		return s.DispatchID
	}
	return s.SessionID
}

// Activity is what niwa knows of a person's last activity in a session. The
// zero value is that niwa can't tell, so a source that says nothing is never
// taken for one that found nobody there.
type Activity struct {
	// Known is set when niwa could tell: a person was last active at At, or,
	// with At nil, not recently.
	Known bool
	At    *time.Time
}

// Answered reports whether niwa answered for the session, whichever way.
func (s Session) Answered() bool {
	return s.Exists == "yes" || s.Exists == "no"
}

// Problem is a command or a root, and what failed. Workspace is set when
// Subject is a workspace root, so Shape can leave out problems about roots
// the developer didn't name.
type Problem struct {
	Subject, Error string
	Workspace      bool
}

// Mode says where the sessions came from.
type Mode string

// The two modes a source can report.
const (
	ModeListing Mode = "listing"
	ModeRecords Mode = "records"
)

// Workspace is one workspace niwa's listing names, and what niwa says of it.
type Workspace struct {
	Root, State string
}

// Unread reports whether niwa named the workspace but couldn't read its
// sessions, so they may be there though the listing holds none.
func (w Workspace) Unread() bool {
	switch w.State {
	case WorkspaceRootUnreadable, WorkspaceMidRefresh, WorkspaceSessionsUnreadable:
		return true
	}
	return false
}

// The states niwa gives a workspace that bunki tells apart. In the last three
// niwa couldn't read the workspace's sessions, so its listing holds none.
const (
	WorkspaceOK                 = "ok"
	WorkspaceRootUnreadable     = "root-unreadable"
	WorkspaceMidRefresh         = "mid-refresh"
	WorkspaceSessionsUnreadable = "sessions-unreadable"
)

// SourceResult is everything a source found on one read. Workspaces are the
// ones niwa's listing names; the records fallback names none. Unread is set
// when the read gave no session list at all (niwa didn't run, refused, or
// printed something that isn't a listing), so a session missing from Sessions
// may well exist. A read that worked and found no sessions leaves it false.
type SourceResult struct {
	Sessions   []Session
	Workspaces []Workspace
	Problems   []Problem
	Mode       Mode
	Unread     bool
}

// TaskSource reads the sessions behind the task list. It's called for every
// listing and keeps nothing between calls.
type TaskSource interface {
	Sessions(ctx context.Context, roots Roots) SourceResult
}

// Root is one usable workspace root named with --workspace-root.
type Root struct {
	// Path is the root as named, cleaned.
	Path string

	// Resolved is the folder Path settles on (package spelling), which is how
	// bunki names the workspace everywhere else. A source reads under it and
	// reports it as the sessions' workspace root.
	Resolved string

	// Unread is why a usable root can't be reached now, though it led to
	// Resolved before; else it's empty.
	Unread string
}

// Roots is what ResolveRoots made of the named roots.
type Roots struct {
	// Named is whether any root was named. With none, the listing shows
	// every registered workspace and the fallback has nothing to read.
	Named bool

	// Usable are the named roots that exist and hold a .niwa directory, the
	// ones that can't be reached now but could before, and, after Counting, the
	// ones niwa lists though it can't read them.
	Usable []Root

	// Problems name each root that isn't usable, and by its folder each usable
	// one that can't be reached now.
	Problems []Problem

	// unusable are the absolute named roots that aren't usable.
	unusable []Root
}

// ResolveRoots checks each named root through fsread: it must be absolute,
// exist and hold a .niwa directory. f resolves symlinks, and a root named twice
// is kept once. Each root that fails becomes a problem naming it. One that may
// be there though it can't be resolved now, where f knows the folder it led to,
// still counts as that folder: its workspace is unread, not a mistake. One that
// isn't there is a mistake, whatever it led to before.
func ResolveRoots(named []string, f *spelling.Settler) Roots {
	rs := Roots{Named: len(named) > 0}
	at := map[string]int{}
	var paths []string
	for _, n := range named {
		if filepath.IsAbs(n) {
			paths = append(paths, filepath.Clean(n))
		}
	}
	settled := f.All(paths)
	for _, n := range named {
		if !filepath.IsAbs(n) {
			rs.Problems = append(rs.Problems, Problem{Subject: n, Error: "this workspace root isn't an absolute path", Workspace: true})
			continue
		}
		p, got := filepath.Clean(n), settled[0]
		settled = settled[1:]
		resolved, err := got.Folder, got.Err
		if err != nil && got.Known && !errors.Is(err, fs.ErrNotExist) {
			if _, ok := at[resolved]; !ok {
				at[resolved] = len(rs.Usable)
				rs.Usable = append(rs.Usable, Root{Path: p, Resolved: resolved, Unread: "this workspace root is unreadable: " + err.Error()})
			}
			continue
		}
		if err != nil {
			rs.Problems = append(rs.Problems, Problem{Subject: p, Error: "this workspace root is unreadable: " + err.Error(), Workspace: true})
			rs.unusable = append(rs.unusable, Root{Path: p, Resolved: resolved})
			continue
		}
		info, err := fsread.Stat(filepath.Join(resolved, ".niwa"))
		if err != nil || !info.IsDir() {
			rs.Problems = append(rs.Problems, Problem{Subject: p, Error: "this isn't a niwa workspace root: it has no .niwa directory", Workspace: true})
			rs.unusable = append(rs.unusable, Root{Path: p, Resolved: resolved})
			continue
		}
		// Another spelling of a root that can't be reached may reach it.
		if i, ok := at[resolved]; ok {
			rs.Usable[i].Unread = ""
			continue
		}
		at[resolved] = len(rs.Usable)
		rs.Usable = append(rs.Usable, Root{Path: p, Resolved: resolved})
	}
	for _, r := range rs.Usable {
		if r.Unread != "" {
			rs.Problems = append(rs.Problems, Problem{Subject: r.Resolved, Error: r.Unread, Workspace: true})
		}
	}
	return rs
}

// Counting is rs with each named root that bunki can't use, but that niwa lists
// as a workspace it can't read either, among the usable ones: it's a workspace
// all the same, set aside in a refresh, say. niwa's state then says what's wrong
// with it, so its own problem goes. A root niwa doesn't list so stays a mistake.
func (rs Roots) Counting(workspaces []Workspace) Roots {
	out := Roots{Named: rs.Named, Usable: slices.Clone(rs.Usable), Problems: slices.Clone(rs.Problems)}
	unread := func(r Root) bool {
		return slices.ContainsFunc(workspaces, func(w Workspace) bool { return w.Unread() && r.is(filepath.Clean(w.Root)) })
	}
	for _, r := range rs.Usable {
		if r.Unread != "" && unread(r) {
			out.Problems = slices.DeleteFunc(out.Problems, func(p Problem) bool { return p.Subject == r.Resolved })
		}
	}
	for _, r := range rs.unusable {
		if !unread(r) {
			out.unusable = append(out.unusable, r)
			continue
		}
		if !out.Includes(r.Resolved) {
			out.Usable = append(out.Usable, r)
		}
		out.Problems = slices.DeleteFunc(out.Problems, func(p Problem) bool { return p.Subject == r.Path })
	}
	return out
}

// is reports whether path, cleaned, is the root by its named or its resolved
// form.
func (r Root) is(path string) bool {
	return path == r.Path || path == r.Resolved
}

// Includes reports whether path is one of the usable roots, by its named or
// its resolved form.
func (rs Roots) Includes(path string) bool {
	p := filepath.Clean(path)
	return slices.ContainsFunc(rs.Usable, func(r Root) bool { return r.is(p) })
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

// instanceName is the shape of the instance directory names niwa makes: a
// config name (letters, digits, '.', '_' and '-'), and for a dispatched or
// named instance a '+' and a slug, as in <config>+<slug>-<id>. At most 128
// characters.
var instanceName = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,128}$`)

// Shape turns what a source found into the task list. It lists the roots'
// problems and the source's, validates every session, and drops the
// sessions, and the workspace problems, of roots the developer didn't name
// when any were named. It then keys each session by dispatch id (or session
// id when there's none), keeps the most recently created session per key,
// names each task and sorts newest first. It touches no file and runs
// nothing.
func Shape(r SourceResult, roots Roots) ([]Task, pagedata.TaskList) {
	list := pagedata.TaskList{
		Schema:   pagedata.TaskListSchema,
		Mode:     string(r.Mode),
		Problems: []pagedata.Problem{},
		Tasks:    []pagedata.TaskEntry{},

		HeldElsewhere: []pagedata.HeldTask{},
	}
	for _, p := range roots.Problems {
		list.Problems = append(list.Problems, pagedata.Problem{Subject: p.Subject, Error: p.Error})
	}
	for _, p := range r.Problems {
		if p.Workspace && roots.Named && !roots.Includes(p.Subject) {
			continue
		}
		list.Problems = append(list.Problems, pagedata.Problem{Subject: p.Subject, Error: p.Error})
	}

	byKey := map[string]Session{}
	var order []string
	for _, s := range r.Sessions {
		if err := validate(s); err != "" {
			list.Problems = append(list.Problems, pagedata.Problem{Subject: subject(s), Error: err})
			continue
		}
		if roots.Named && !roots.Includes(s.WorkspaceRoot) {
			continue
		}
		key := s.ID()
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
				CurrentName:   currentName(s),
				DispatchRole:  dispatchRole(s),
				Created:       s.Created,
				Agent:         s.Agent,
				WorkspaceRoot: s.WorkspaceRoot,
				Mark:          pagedata.MarkUnknown,
				CanMessage:    true,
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

// The rules a session must pass, as a problem entry states them.
const (
	ruleSessionID     = "the session id isn't a plain token (letters, digits, '.', '_' and '-', never '..')"
	ruleDispatchID    = "the dispatch id isn't a plain token (letters, digits, '.', '_' and '-', never '..')"
	ruleInstancePath  = "the instance path isn't absolute"
	ruleWorkspaceRoot = "the workspace root isn't absolute"
	ruleSessionName   = "the session name holds characters niwa doesn't allow"
	ruleInstanceName  = "the instance name isn't one niwa makes (letters, digits, '.', '_', '-' and '+', never '.' or '..')"
	ruleAgent         = "the agent name isn't a plain token"
)

// validate returns the rule s breaks, or "" when it can be shown as a task.
func validate(s Session) string {
	switch {
	case !isToken(s.SessionID):
		return ruleSessionID
	case s.DispatchID != "" && !isToken(s.DispatchID):
		return ruleDispatchID
	case !filepath.IsAbs(s.InstancePath):
		return ruleInstancePath
	case !filepath.IsAbs(s.WorkspaceRoot):
		return ruleWorkspaceRoot
	case s.SessionName != "" && !displayName.MatchString(s.SessionName):
		return ruleSessionName
	case s.InstanceName != "" && !isInstanceName(s.InstanceName):
		return ruleInstanceName
	case s.Agent != "" && !isToken(s.Agent):
		return ruleAgent
	}
	return ""
}

func isToken(s string) bool {
	return token.MatchString(s) && !strings.Contains(s, "..")
}

// isInstanceName reports whether s is a name niwa could give an instance: one
// directory name, so never '.' and never holding "..".
func isInstanceName(s string) bool {
	return instanceName.MatchString(s) && s != "." && !strings.Contains(s, "..")
}

// maxSubjectID is how much of an invalid session id a problem repeats.
const maxSubjectID = 64

// subject names a session in a problem. A valid id is shown as it is; an
// invalid one is quoted with every byte outside printable ASCII escaped and
// cut to maxSubjectID characters, so the session is named without echoing
// what failed validation.
func subject(s Session) string {
	switch {
	case isToken(s.SessionID):
		return "session " + s.SessionID
	case s.SessionID == "":
		return "a session with no id"
	}
	id := s.SessionID
	if len(id) > maxSubjectID {
		id = id[:maxSubjectID]
	}
	return "session " + strconv.QuoteToASCII(id)
}

// name is what the task is called: the session's current name when niwa
// reports one bunki accepts, so a session renamed after dispatch shows under
// its new name, else the dispatch-time session name, the instance name or the
// start of the session id.
func name(s Session) string {
	switch {
	case usableCurrentName(s.CurrentName):
		return s.CurrentName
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

// dispatchRole is the role the task entry carries: director, manager or
// worker as niwa gives it, none for any other value niwa gives, and "" (left
// out of the entry) when the source gives no role at all. The role is never
// worked out from anything else about the session.
func dispatchRole(s Session) string {
	if s.DispatchRole == nil {
		return ""
	}
	switch r := *s.DispatchRole; r {
	case pagedata.DispatchRoleDirector, pagedata.DispatchRoleManager, pagedata.DispatchRoleWorker:
		return r
	default:
		return pagedata.DispatchRoleNone
	}
}

// currentName is the session's current name when name shows it, else "".
func currentName(s Session) string {
	if usableCurrentName(s.CurrentName) {
		return s.CurrentName
	}
	return ""
}

// maxCurrentName is the most characters a current name may have; a longer one
// is ignored, as niwa caps the session names it makes at the same length.
const maxCurrentName = 128

// usableCurrentName reports whether n can be shown as a task's name. niwa
// passes the agent's name through its display-text cleaning, which leaves out
// a name holding a control character, invalid UTF-8 or a bidirectional
// formatting character, but sets no length and allows any other character.
// bunki checks the same again, since the name is what a person typed, and
// adds the length cap and a name that isn't only spaces. A name that fails
// isn't a reason to drop the session: the task keeps its dispatch name.
func usableCurrentName(n string) bool {
	if strings.TrimSpace(n) == "" || !utf8.ValidString(n) || utf8.RuneCountInString(n) > maxCurrentName {
		return false
	}
	for _, r := range n {
		if unicode.IsControl(r) || isBidiControl(r) {
			return false
		}
	}
	return true
}

// isBidiControl reports whether r changes the direction text is shown in:
// the Arabic letter mark, the left-to-right and right-to-left marks, the
// embeddings, pop and overrides, and the isolates.
func isBidiControl(r rune) bool {
	switch {
	case r == 0x061c, r == 0x200e, r == 0x200f:
		return true
	case r >= 0x202a && r <= 0x202e:
		return true
	case r >= 0x2066 && r <= 0x2069:
		return true
	}
	return false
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
