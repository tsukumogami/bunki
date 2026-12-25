package watch

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/internal/lineage"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// RecentList is how long a finished listing may stand in for a new one when
// the page refreshes or asks for something of a session. The Loop runs niwa on
// a sign, and idleGap after the last run without one, so a listing older than
// this means the Loop isn't ticking; the minute is for a run that's slow.
const RecentList = idleGap + time.Minute

// Above are the harness ids of the listed session whose harness id is session
// and of every session above it, as niwa's lineage has them, and none when it
// isn't listed.
func (l *Loop) Above(session string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	t, ok := l.known.bySession[session]
	var out []string
	for ok && !slices.Contains(out, t.Session.SessionID) {
		out = append(out, t.Session.SessionID)
		t, ok = l.known.byID[l.parents[t.Entry.ID]]
	}
	return out
}

// Listing is one answer to which sessions there are, a failed one included,
// and the workspaces it was held to.
type Listing struct {
	Roots  tasks.Roots
	Result tasks.SourceResult
}

// Found says how a lookup of a session ended.
type Found int

// How a lookup can end.
const (
	// Listed is a session niwa lists.
	Listed Found = iota
	// NotListed is one niwa's listing doesn't hold.
	NotListed
	// NotYet is one no listing could have held yet: niwa hasn't answered at
	// all, or bunki did something since it did.
	NotYet
	// ListingFailed is one the last listing would have told of, had it
	// worked.
	ListingFailed
)

// known is what the Loop goes by: the last listing that worked, with what
// bunki has done to its sessions since.
type known struct {
	// answered is set once a listing has worked.
	answered bool

	roots  map[string]bool // of the listed sessions
	within tasks.Roots
	result tasks.SourceResult
	tasks  []tasks.Task
	list   pagedata.TaskList

	byID      map[string]tasks.Task
	bySession map[string]tasks.Task

	// named are the workspaces of the last listing niwa itself gave, and
	// naming is set once there has been one. Output that's no listing is
	// answered from the session records, which name no workspace and so take
	// none of these away.
	named  []tasks.Workspace
	naming bool

	// failed is since when listings have failed, and why the last one did.
	failed since

	// unread are the workspaces the last listing couldn't read, whose
	// sessions are as listed before.
	unread map[string]since

	// removed are the sessions niwa said it removed, and unsure the ones it
	// gave no readable answer about, each with the runner's acts then. An
	// entry goes once a listing begun after it has worked, but an unsure one
	// not while its workspace can't be read, since that says nothing of it.
	removed map[string]int
	unsure  map[string]int

	// recent is the last listing, nil once one failed or niwa answered a
	// removal, at when it came. stale is set when niwa has started a session
	// or taken a message since it began.
	recent *Listing
	at     time.Time
	stale  bool
}

// since is when something went wrong, and what.
type since struct {
	at     time.Time
	reason string
}

func (k *known) clear() {
	*k = known{removed: map[string]int{}, unsure: map[string]int{}, unread: map[string]since{}}
	k.set(tasks.Roots{}, tasks.SourceResult{Mode: tasks.ModeListing})
}

// set takes a listing's sessions as the ones there are.
func (k *known) set(within tasks.Roots, result tasks.SourceResult) {
	k.within, k.result = within, result
	k.tasks, k.list = tasks.Shape(result, within)
	k.roots = map[string]bool{}
	k.byID = make(map[string]tasks.Task, len(k.tasks))
	k.bySession = make(map[string]tasks.Task, len(k.tasks))
	for _, t := range k.tasks {
		k.roots[t.Entry.WorkspaceRoot] = true
		k.byID[t.Entry.ID] = t
		k.bySession[t.Session.SessionID] = t
	}
}

// workspaces are the ones the last listing named and the Loop is held to. A
// niwa too old to list names none, and then they're the ones bunki-core was
// told of.
func (k *known) workspaces() []tasks.Workspace {
	var out []tasks.Workspace
	if k.result.Mode == tasks.ModeRecords {
		for _, r := range k.within.Usable {
			out = append(out, tasks.Workspace{Root: r.Path, State: tasks.WorkspaceOK})
		}
		return out
	}
	for _, w := range k.result.Workspaces {
		if !k.within.Named || k.within.Includes(w.Root) {
			out = append(out, w)
		}
	}
	return out
}

// readList is the listing's read.
func (l *Loop) readList(ctx context.Context) (Listing, string) {
	got := Listing{Roots: tasks.ResolveRoots(l.cfg.Roots)}
	got.Result = l.cfg.List(ctx, got.Roots)
	if !got.Result.Unread {
		return got, ""
	}
	if len(got.Result.Problems) > 0 {
		return got, got.Result.Problems[0].Error
	}
	return got, "niwa's session list couldn't be read"
}

// unread is the answer of a listing that never came back. Like a niwa run that
// fails, it's a list with no sessions and one problem.
func unread(reason string) Listing {
	subject := "niwa"
	if reason == failedUnexpectedly || reason == stopped {
		subject = "bunki-core"
	}
	return Listing{Result: tasks.SourceResult{
		Mode:     tasks.ModeListing,
		Problems: []tasks.Problem{{Subject: subject, Error: reason}},
		Unread:   true,
	}}
}

// tookList takes in a listing that stands. The Loop's lock is held.
func (l *Loop) tookList(cur *run[Listing]) {
	k := &l.known
	if cur.reason != "" {
		k.recent = nil
		if k.failed.at.IsZero() {
			k.failed.at = l.now()
		}
		k.failed.reason = cur.reason
		l.publish()
		return
	}
	k.failed = since{}
	for id, act := range k.removed {
		if act <= cur.began {
			delete(k.removed, id)
		}
	}
	// A run that stands may still have begun before a removal.
	result := &cur.answer.Result
	result.Sessions = slices.DeleteFunc(slices.Clone(result.Sessions), func(s tasks.Session) bool {
		_, gone := k.removed[s.ID()]
		return gone
	})
	k.recent, k.at, k.stale = &cur.answer, l.now(), cur.began < l.list.acts

	k.answered = true
	if result.Mode == tasks.ModeListing {
		k.named, k.naming = result.Workspaces, true
	}
	shown, kept := l.withUnread(*result)
	for id, act := range k.unsure {
		if act <= cur.began && !kept[id] {
			delete(k.unsure, id)
		}
	}
	k.set(cur.answer.Roots, shown)
	for root, t := range l.trees {
		if !k.roots[root] && t.run.running == nil {
			delete(l.trees, root)
		}
	}
	for id := range l.missed {
		if _, ok := k.byID[id]; ok {
			delete(l.missed, id)
		}
	}
	l.checkRecords()
	l.publish()
}

// withUnread is a listing with the sessions of the workspaces niwa couldn't
// read put back as they were last listed, and the ids of those. The Loop's lock
// is held.
func (l *Loop) withUnread(result tasks.SourceResult) (tasks.SourceResult, map[string]bool) {
	k := &l.known
	unread := map[string]since{}
	note := func(root, reason string) {
		if _, noted := unread[root]; noted {
			return
		}
		at := l.now()
		if before, ok := k.unread[root]; ok {
			at = before.at
		}
		unread[root] = since{at: at, reason: reason}
	}
	for _, p := range result.Problems {
		if p.Workspace {
			note(p.Subject, p.Error)
		}
	}
	for _, w := range result.Workspaces {
		if w.State == tasks.WorkspaceRootUnreadable || w.State == tasks.WorkspaceMidRefresh || w.State == tasks.WorkspaceSessionsUnreadable {
			note(w.Root, "niwa couldn't read this workspace: "+w.State)
		}
	}
	k.unread = unread
	if len(unread) == 0 {
		return result, nil
	}
	listed, kept := map[string]bool{}, map[string]bool{}
	for _, s := range result.Sessions {
		listed[s.ID()] = true
	}
	for _, s := range k.result.Sessions {
		if _, ok := unread[s.WorkspaceRoot]; ok && !listed[s.ID()] {
			result.Sessions = append(result.Sessions, s)
			kept[s.ID()] = true
		}
	}
	return result, kept
}

// List is a new listing, or the one under way when it began after everything
// bunki did so far. It returns nil when ctx ends first.
func (l *Loop) List(ctx context.Context) *Listing {
	cur := l.list.get(ctx, false)
	if cur == nil {
		return nil
	}
	return &cur.answer
}

// Current is Newest while the Loop is ticking and nothing has moved, since niwa
// would then answer the same; else it's List.
func (l *Loop) Current(ctx context.Context) *Listing {
	l.mu.Lock()
	quiet := l.ticking() && !l.list.signed
	l.mu.Unlock()
	if quiet {
		return l.Newest(ctx)
	}
	return l.List(ctx)
}

// Recent is the last listing while it's at most RecentList old, none has
// failed and niwa has answered no removal since; else it's List. A start or a
// message doesn't end it: the sessions it holds are still there.
func (l *Loop) Recent(ctx context.Context) *Listing {
	l.mu.Lock()
	got := l.recent()
	l.mu.Unlock()
	if got != nil {
		return got
	}
	return l.List(ctx)
}

// Newest is the listing under way, else the one Recent would give unless niwa
// has started a session or taken a message since, else a new one. A request made
// beside the page's refresh so shares the refresh's listing, and its answer is as
// new as the list the refresh draws.
func (l *Loop) Newest(ctx context.Context) *Listing {
	l.mu.Lock()
	var got *Listing
	if l.list.running == nil && !l.known.stale {
		got = l.recent()
	}
	l.mu.Unlock()
	if got != nil {
		return got
	}
	return l.List(ctx)
}

// recent is the last listing while it's at most RecentList old, or nil. The
// Loop's lock is held.
func (l *Loop) recent() *Listing {
	if l.known.recent != nil && l.now().Sub(l.known.at) <= RecentList {
		return l.known.recent
	}
	return nil
}

// Session looks for the session the page knows by id in what's known, and
// never waits.
func (l *Loop) Session(id string) (tasks.Task, Found) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t, ok := l.known.byID[id]; ok {
		return t, Listed
	}
	switch {
	case l.list.last != nil && l.list.last.reason != "":
		return tasks.Task{}, ListingFailed
	case !l.known.answered || l.list.last.began < l.list.acts:
		return tasks.Task{}, NotYet
	}
	return tasks.Task{}, NotListed
}

// ForAct looks for the session the page knows by id, for something a person
// did to it. A session that's known is found at once, however long niwa takes.
// One that isn't sets off a listing, which everyone who misses then shares, and
// is looked for in that. NotYet means ctx ended first.
func (l *Loop) ForAct(ctx context.Context, id string) (tasks.Task, Found) {
	return l.find(ctx, func(k *known) (tasks.Task, bool) {
		t, ok := k.byID[id]
		return t, ok
	})
}

// BySession is ForAct by the harness's id for the session.
func (l *Loop) BySession(ctx context.Context, session string) (tasks.Task, Found) {
	return l.find(ctx, func(k *known) (tasks.Task, bool) {
		t, ok := k.bySession[session]
		return t, ok
	})
}

func (l *Loop) find(ctx context.Context, in func(*known) (tasks.Task, bool)) (tasks.Task, Found) {
	// look is false for a session niwa may have removed: only a listing begun
	// since can say.
	look := func() (tasks.Task, bool) {
		l.mu.Lock()
		defer l.mu.Unlock()
		t, ok := in(&l.known)
		if _, unsure := l.known.unsure[t.Entry.ID]; !ok || unsure {
			return tasks.Task{}, false
		}
		return t, true
	}
	l.mu.Lock()
	count := l.list.count
	l.mu.Unlock()
	for {
		if t, ok := look(); ok {
			return t, Listed
		}
		cur := l.list.get(ctx, true)
		if cur == nil {
			return tasks.Task{}, NotYet
		}
		if t, ok := look(); ok {
			return t, Listed
		}
		if cur.reason != "" {
			return tasks.Task{}, ListingFailed
		}
		if cur.n > count || cur.miss {
			return tasks.Task{}, NotListed
		}
		// The listing had begun before this lookup, so a session started
		// just now may not be in it. One that another miss set off will do,
		// or misses in a row would each run niwa: it knows of whatever bunki
		// itself had started by then.
	}
}

// Tasks are the sessions there are, for a loop that looks some of them up
// again and again. It waits for niwa only until the first listing has ended, and
// is false when none has worked. A session niwa may have removed is still among
// them.
func (l *Loop) Tasks(ctx context.Context) ([]tasks.Task, bool) {
	l.FirstEnded(ctx)
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.known.tasks), l.known.answered
}

// FirstEnded waits until the first listing has ended, whether it worked or not,
// and is false when ctx ends first. Asked before any has begun, it begins the
// one the first tick would. Once a listing has ended it never waits.
func (l *Loop) FirstEnded(ctx context.Context) bool {
	l.mu.Lock()
	ended := l.list.last != nil
	l.mu.Unlock()
	return ended || l.list.get(ctx, false) != nil
}

// Want is told the ids of every session the held messages wait for. Each one that
// isn't known sets off one listing, and after it the ones that run anyway will
// do. Each call replaces the ids of the one before, so every caller has to pass
// the same messages' ids: two with ids of their own would set off a listing at
// every look.
func (l *Loop) Want(ids []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	missed := map[string]bool{}
	for _, id := range ids {
		if _, ok := l.known.byID[id]; ok {
			continue
		}
		if !l.missed[id] {
			l.list.signed = true
		}
		missed[id] = true
	}
	l.missed = missed
}

// Workspaces are the roots of the workspaces in the last listing that worked,
// in niwa's order, and whether there is such a listing. They don't age: while
// listings fail, or niwa prints something that's no listing, they're the ones
// of the last that was. A niwa too old to list names none.
//
// They pass the checks niwarun.Workspaces makes of `niwa workspace list`: a
// folder that is a workspace, a root bunki goes by, each once, and no more than
// niwarun.MaxWorkspaces. That command says ok of a workspace whose session
// records can't be read, so the state this listing has for it counts too. niwa
// lists sessions by resolved root, so one folder under two names is one root
// here, and no file has to be looked at to tell.
func (l *Loop) Workspaces() ([]string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.known.naming {
		return nil, false
	}
	var roots []string
	seen := map[string]bool{}
	for _, w := range l.known.named {
		if len(roots) == niwarun.MaxWorkspaces {
			break
		}
		root, ok := niwarun.CleanRoot(w.Root)
		if !ok || seen[root] || w.State != tasks.WorkspaceOK && w.State != tasks.WorkspaceSessionsUnreadable {
			continue
		}
		seen[root] = true
		roots = append(roots, root)
	}
	return roots, true
}

// Started is told that niwa answered a start, whatever it answered.
func (l *Loop) Started() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.known.stale = true
	l.list.overtake()
	for _, t := range l.trees {
		t.run.overtake()
	}
}

// Sent is told that niwa took a message, or may have. It may have started the
// session again to deliver it.
func (l *Loop) Sent() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.known.stale = true
	l.list.overtake()
}

// RemovalEnded is told what niwa answered about removing the session the page
// knows by id. One that's gone is out of everything the Loop knows before this
// returns, and no listing begun earlier brings it back.
func (l *Loop) RemovalEnded(id string, how niwarun.Outcome) {
	l.mu.Lock()
	defer l.mu.Unlock()
	k := &l.known
	k.recent = nil
	l.list.overtake()
	switch how {
	case niwarun.Removed:
		k.removed[id] = l.list.acts
		result := k.result
		result.Sessions = slices.DeleteFunc(slices.Clone(result.Sessions), func(s tasks.Session) bool { return s.ID() == id })
		k.set(k.within, result)
		l.publish()
	case niwarun.Refused:
	default:
		k.unsure[id] = l.list.acts
	}
}

// publish commits what's known. The store leaves an entry that's the same as it
// was. The Loop's lock is held.
func (l *Loop) publish() {
	k := &l.known
	list := store.List{
		Sessions:        []string{},
		Mode:            k.list.Mode,
		Problems:        k.list.Problems,
		Waiting:         l.list.last == nil,
		StaleWorkspaces: l.staleWorkspaces(),
	}
	if !k.failed.at.IsZero() {
		list.OutOfDate = &store.OutOfDate{Since: stamped(k.failed.at), Reason: k.failed.reason}
	}
	put := map[store.Key]store.Value{}
	parents := map[string]string{}
	for root := range k.roots {
		status := store.LineageNotRead
		if t := l.trees[root]; t != nil {
			status = t.status()
			for _, link := range lineage.Join(t.entries, k.tasks, root) {
				parents[link.ID] = link.Parent
			}
		}
		put[store.LineageKey(root)] = store.Lineage{Status: status}
	}
	for _, t := range k.tasks {
		e := t.Entry
		list.Sessions = append(list.Sessions, e.ID)
		put[store.SessionKey(e.ID)] = store.Session{
			ID: e.ID, Name: e.Name, Created: e.Created, Agent: e.Agent, WorkspaceRoot: e.WorkspaceRoot,
			CurrentName: e.CurrentName, DispatchRole: e.DispatchRole, Mark: e.Mark, CanMessage: e.CanMessage,
			Parent: parents[e.ID],
		}
	}
	put[store.ListKey] = list
	l.parents = parents

	var drop []store.Key
	for key := range l.put {
		if _, ok := put[key]; !ok {
			drop = append(drop, key)
		}
	}
	l.put = make(map[store.Key]bool, len(put))
	for key := range put {
		l.put[key] = true
	}
	l.cfg.Store.Commit(put, drop)
}

// staleWorkspaces are the workspaces that can't be relied on by themselves:
// the ones niwa couldn't read, and the ones whose folder, or the harness's,
// doesn't answer a look. The Loop's lock is held.
func (l *Loop) staleWorkspaces() []store.StaleWorkspace {
	k := &l.known
	out := []store.StaleWorkspace{}
	add := func(root string, s since) {
		if k.within.Named && !k.within.Includes(root) {
			return
		}
		if slices.ContainsFunc(out, func(w store.StaleWorkspace) bool { return w.Root == root }) {
			return
		}
		out = append(out, store.StaleWorkspace{Root: root, Since: stamped(s.at), Reason: s.reason})
	}
	for root, s := range k.unread {
		add(root, s)
	}
	for _, w := range k.workspaces() {
		if p := l.places[w.Root]; p != nil && p.late {
			add(w.Root, since{p.out, "this workspace's folder doesn't answer"})
		}
	}
	if p := l.places[harness]; p != nil && p.late {
		s := since{p.out, "the folder the sessions' records are in doesn't answer"}
		for root := range k.roots {
			add(root, s)
		}
		for _, w := range k.workspaces() {
			add(w.Root, s)
		}
	}
	slices.SortFunc(out, func(a, b store.StaleWorkspace) int { return strings.Compare(a.Root, b.Root) })
	return out
}

// stamped is a time as the store's entries carry it.
func stamped(at time.Time) string { return at.UTC().Format(time.RFC3339) }
