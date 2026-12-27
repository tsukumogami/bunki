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
// the page asks for something of a session: twice the page's 5-second refresh.
// While a page is open its own refresh brings a new listing well before that,
// so such a request never starts one, even when a refresh runs a little late.
const RecentList = 10 * time.Second

// Listing is one answer to which sessions there are, a failed one included,
// and the workspaces it was held to.
type Listing struct {
	Roots  tasks.Roots
	Result tasks.SourceResult
}

// mayLack reports whether a session that isn't in the listing may still be
// there: niwa's list wasn't read, or niwa couldn't read its workspace. home is
// that workspace, "" when bunki never listed the session.
func (l *Listing) mayLack(home string) bool {
	return l.Result.Unread || l.unread(home)
}

// unread reports whether niwa couldn't read the workspace at home. When the
// listing doesn't name home, that may be any it couldn't read: niwa names a
// workspace by the path it was registered with while it can't follow that to the
// folder. A workspace outside the ones the listing was held to doesn't count,
// since bunki never lists its sessions.
func (l *Listing) unread(home string) bool {
	named := slices.ContainsFunc(l.Result.Workspaces, func(w tasks.Workspace) bool { return w.Root == home })
	return slices.ContainsFunc(l.Result.Workspaces, func(w tasks.Workspace) bool {
		return w.Unread() && (!named || w.Root == home) && (!l.Roots.Named || l.Roots.Includes(w.Root))
	})
}

// MayLack reports whether the session the page knows by id may still be there
// though it isn't in listing.
func (l *Loop) MayLack(listing *Listing, id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return listing.mayLack(l.known.homeByID[id])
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
	// WorkspaceUnread is one the listing doesn't hold, though it may be there:
	// niwa couldn't read its workspace, or, for a session bunki never listed,
	// one of them.
	WorkspaceUnread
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

	// homeByID and homeBySession are the workspace of every session listed
	// since bunki-core started, the ones that are gone too.
	homeByID      map[string]string
	homeBySession map[string]string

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
	*k = known{
		removed: map[string]int{}, unsure: map[string]int{}, unread: map[string]since{},
		homeByID: map[string]string{}, homeBySession: map[string]string{},
	}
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
		k.homeByID[t.Entry.ID] = t.Entry.WorkspaceRoot
		k.homeBySession[t.Session.SessionID] = t.Entry.WorkspaceRoot
	}
}

// workspaces are the ones the last listing named and the Loop is held to. A
// niwa too old to list names none, and then they're the ones bunki-core was
// told of.
func (k *known) workspaces() []tasks.Workspace {
	var out []tasks.Workspace
	if k.result.Mode == tasks.ModeRecords {
		for _, r := range k.within.Usable {
			out = append(out, tasks.Workspace{Root: r.Resolved, State: tasks.WorkspaceOK})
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

// absent says whether niwa named the workspace at root and found none there, as
// when the folder is missing. One it couldn't read isn't absent: that's asked
// for again by the clock (unsighted). The Loop's lock is held.
func (k *known) absent(root string) bool {
	return slices.ContainsFunc(k.workspaces(), func(w tasks.Workspace) bool {
		return w.Root == root && w.State != tasks.WorkspaceOK && !w.Unread()
	})
}

// readList is the listing's read.
func (l *Loop) readList(ctx context.Context) (Listing, string) {
	got := Listing{Roots: tasks.ResolveRoots(l.cfg.Roots, l.Folders)}
	got.Result = l.cfg.List(ctx, got.Roots)
	got.Roots = got.Roots.Counting(got.Result.Workspaces)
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
	shown, kept := l.withUnread(cur.answer)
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
	close(l.stood)
	l.stood = make(chan struct{})
}

// withUnread is a listing with the sessions of the workspaces niwa couldn't
// read put back as they were last listed, and the ids of those. A session whose
// workspace the listing doesn't name is put back too while it may be one of those
// (unread). The Loop's lock is held.
func (l *Loop) withUnread(got Listing) (tasks.SourceResult, map[string]bool) {
	k, result := &l.known, got.Result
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
		if w.Unread() {
			note(w.Root, "niwa couldn't read this workspace: "+w.State)
		}
	}
	// Where bunki can't follow a named root but niwa's own state for its
	// workspace isn't an unread one, niwa's answer says which sessions are there.
	read := map[string]bool{}
	for _, r := range got.Roots.Usable {
		if r.Unread != "" {
			note(r.Resolved, r.Unread)
			read[r.Resolved] = slices.ContainsFunc(result.Workspaces, func(w tasks.Workspace) bool {
				return w.Root == r.Resolved && !w.Unread()
			})
		}
	}
	defer func() { k.unread = unread }()
	if len(unread) == 0 {
		return result, nil
	}
	listed, kept := map[string]bool{}, map[string]bool{}
	for _, s := range result.Sessions {
		listed[s.ID()] = true
	}
	for _, s := range k.result.Sessions {
		if _, ok := unread[s.WorkspaceRoot]; (ok || got.unread(s.WorkspaceRoot)) && !read[s.WorkspaceRoot] && !listed[s.ID()] {
			result.Sessions = append(result.Sessions, s)
			kept[s.ID()] = true
			// It goes by its own spelling, so that one is out of date too.
			note(s.WorkspaceRoot, "niwa couldn't read this workspace, or another it may be")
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
	return l.find(ctx, func(k *known) (tasks.Task, bool, string) {
		t, ok := k.byID[id]
		return t, ok, k.homeByID[id]
	})
}

// BySession is ForAct by the harness's id for the session.
func (l *Loop) BySession(ctx context.Context, session string) (tasks.Task, Found) {
	return l.find(ctx, bySession(session))
}

// bySession gives find the session the harness knows as session.
func bySession(session string) func(*known) (tasks.Task, bool, string) {
	return func(k *known) (tasks.Task, bool, string) {
		t, ok := k.bySession[session]
		return t, ok, k.homeBySession[session]
	}
}

// When the lookups of AwaitSession ask for a listing of their own.
const (
	// waiterAsks is how long the oldest has waited by then. A listing begun
	// signGap later that takes all of limit still ends within the 30 seconds a
	// permission request waits (permreq.LookupLimit). One that has to wait for a
	// slow listing under way, or for retryGap after a failed one, may not.
	waiterAsks = 15 * time.Second
	// waiterShares is how long another has to have waited for that listing to
	// be its own too. One that came later asks again, so lookups that keep
	// coming run niwa for it once in 5 seconds at most.
	waiterShares = 10 * time.Second
)

// waiter is one lookup of AwaitSession.
type waiter struct {
	since time.Time
	// asked is set once a listing was asked for that's this lookup's too.
	asked bool
}

// AwaitSession is BySession for a session that niwa may be starting just now: it
// runs before niwa has written the record its listing goes by. When the session
// isn't there it's looked for again in each listing that stands, until ctx ends.
//
// Those are the listings the Loop runs anyway, on a start's end or a change in
// the sessions folder, however many lookups wait. Only once, late, does a group
// of them ask for one of their own (askForWaiters), so a session is found too
// when no change was noticed.
//
// When ctx ends first, Found is what the first look came to, not how things
// stand by then.
func (l *Loop) AwaitSession(ctx context.Context, session string) (tasks.Task, Found) {
	w := &waiter{since: l.now()}
	l.mu.Lock()
	l.waiters[w] = struct{}{}
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(l.waiters, w)
	}()
	t, found := l.BySession(ctx, session)
	for found != Listed {
		// This look and the read of stood share one hold of the lock. Else a
		// listing that stood since the last look would go unseen, with the
		// wait below for the one after it.
		l.mu.Lock()
		again, ok, _ := l.seek(bySession(session))
		stood := l.stood
		l.mu.Unlock()
		if ok {
			return again, Listed
		}
		select {
		case <-stood:
		case <-ctx.Done():
			return tasks.Task{}, found
		}
	}
	return t, Listed
}

// askForWaiters asks for one listing for the lookups of AwaitSession that have
// waited long and had none asked for them. The Loop's lock is held.
func (l *Loop) askForWaiters(now time.Time) {
	ask := false
	for w := range l.waiters {
		ask = ask || !w.asked && now.Sub(w.since) >= waiterAsks
	}
	if !ask {
		return
	}
	for w := range l.waiters {
		w.asked = w.asked || now.Sub(w.since) >= waiterShares
	}
	l.list.signed = true
}

// seek looks a session up with in, as find does, in what's known. It's false for
// a session niwa may have removed: only a listing begun since can say. The Loop's
// lock is held.
func (l *Loop) seek(in func(*known) (tasks.Task, bool, string)) (t tasks.Task, ok bool, home string) {
	t, ok, home = in(&l.known)
	if _, unsure := l.known.unsure[t.Entry.ID]; !ok || unsure {
		return tasks.Task{}, false, home
	}
	return t, true, home
}

// find looks a session up with in, which gives the session, whether it's known
// and the workspace it was last listed in, "" when it never was.
func (l *Loop) find(ctx context.Context, in func(*known) (tasks.Task, bool, string)) (tasks.Task, Found) {
	look := func() (tasks.Task, bool, string) {
		l.mu.Lock()
		defer l.mu.Unlock()
		return l.seek(in)
	}
	l.mu.Lock()
	count := l.list.count
	l.mu.Unlock()
	for {
		if t, ok, _ := look(); ok {
			return t, Listed
		}
		cur := l.list.get(ctx, true)
		if cur == nil {
			return tasks.Task{}, NotYet
		}
		t, ok, home := look()
		if ok {
			return t, Listed
		}
		if cur.reason != "" {
			return tasks.Task{}, ListingFailed
		}
		if cur.n > count || cur.miss {
			if cur.answer.mayLack(home) {
				return tasks.Task{}, WorkspaceUnread
			}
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
	l.follow()
	l.letStops()
	l.tellStops()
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
		entry := store.Session{
			ID: e.ID, Name: e.Name, Created: e.Created, Agent: e.Agent, WorkspaceRoot: e.WorkspaceRoot,
			CurrentName: e.CurrentName, DispatchRole: e.DispatchRole, Mark: e.Mark, CanMessage: e.CanMessage,
			Parent: parents[e.ID],
		}
		l.describe(&entry, t)
		l.describeKoto(&entry, t)
		l.describeHeld(&entry)
		put[store.SessionKey(e.ID)] = entry
	}
	l.placeHeld(put, &list)
	l.placeClosings(put)
	put[store.ListKey] = list
	l.followNeeds(parents)
	l.followRaisers()
	l.followSteps()
	l.putNeeds(put)
	l.putRaisers(put)
	l.putSteps(put)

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
// the ones niwa couldn't read, the ones whose folder, or the harness's, doesn't
// answer a look, and all of them while the harness's can't be read. The Loop's
// lock is held.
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
	if p := l.places[harness]; p != nil && (p.late || p.failed.reason != "") {
		s := p.failed
		if p.late {
			s = since{p.out, "the folder the sessions' records are in doesn't answer"}
		}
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
