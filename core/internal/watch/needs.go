package watch

import (
	"cmp"
	"slices"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/lineage"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// The times of the needs reads, which the page's own reads go by too
// (ui/src/needsPoll.ts).
const (
	// needsCycle is how long a cycle lasts at least, and needsCycleMax at most,
	// from its start. Between the two it's needsWork times as long as its reads
	// ran, so that koto rests for most of it.
	needsCycle    = 5 * time.Second
	needsCycleMax = 7 * time.Second
	needsWork     = 4

	// needsLate is how long a tree's next read may be owed, and needsOld how old
	// its last answer may be, before both together make the answer slow.
	needsLate = 3 * time.Second
	needsOld  = 20 * time.Second

	// needsAsks is how many trees the Loop asks for at a time, as many as the
	// needs reads have slots. It never fills their line, then.
	needsAsks = 2
)

// needsState is what the Loop knows of the trees' needs. The Loop's lock guards
// it.
type needsState struct {
	// placed are the trees of each workspace windows show, or did until just
	// now, as they were last found.
	placed map[string][]lineage.Tree

	// trees are the ones needs are read for, by the page's id of the top.
	trees map[string]*needTree

	// contents are the contents of the needs in the trees' entries, by the
	// needs' identities, as last put there.
	contents map[string]pagedata.NeedContent

	// began is when the cycle did, zero before the first. ran is how long
	// reads ran in it so far, and since when some have been, if out isn't 0.
	began, since time.Time
	ran          time.Duration

	// out is how many asks haven't been answered, those for a tree that's gone
	// included. queued counts the places in the queue given so far, and asks the
	// asks made.
	out, queued, asks int
}

// needTree is one tree whose needs are read. A tree with another top, or whose
// top is another harness session, is another.
type needTree struct {
	top     string
	session string
	members []string
	shown   bool

	// anchor is what's read. A top that has none has its answer from the
	// start, and is fixed.
	anchor kotorun.Anchor
	fixed  bool

	// place is the tree's place in the queue, 0 when it isn't there, and turn
	// which of the asks its last one was. credit is one more than the cycles it
	// had less the reads, and a cycle never brings it over 1, so a tree is never
	// read more than once more than it had cycles.
	place, turn, credit int

	// asked is when the ask that's out was made, and last when the last one
	// was. back takes it back (Koto.Needs). waits is since when a read has been
	// owed, and rest until when koto isn't run for the tree.
	asked, last, waits, rest time.Time
	back                     func() bool

	// stopped is when a session of the tree was last seen to stop, zero once a
	// read has begun since. moves is the Loop's count of moves (kotoState) up to
	// which that has been looked for.
	stopped time.Time
	moves   int

	// joined is when a session of another tree was last found in this one, zero
	// once a read that began since has answered. Until then the needs here may
	// lack that session's, whose old tree's entry may be gone.
	joined time.Time

	// taken is what was taken over from the entries of trees that joined: needs
	// with their raisers, questions for somebody else and settled ones. A partial
	// answer moves a question among the three. They're shown beside held's until
	// a whole answer that began since the last of them joined, which is compared
	// with the needs here too (took).
	taken needs.Answer

	// number is the last read's. status and failed say how it went: failed when
	// there's an answer from before it to keep. some is the last good answer,
	// whole the last one koto left nothing out of, with the questions that partial
	// ones since have moved (needs.Moved), held the one that's shown and
	// good when the last good one came.
	number            int
	status            string
	failed            bool
	some, whole, held *needs.Answer
	good              time.Time

	// raised is when each need in held and taken was raised, by its identity.
	raised map[string]string

	// slow says the answer is old and the next one late.
	slow bool
}

// followNeeds brings the trees in line with what's listed, marked and shown.
// parents are who started whom, by the page's ids. It starts no read. The Loop's
// lock is held.
func (l *Loop) followNeeds(parents map[string]string) {
	k := &l.koto
	n := &k.needs
	if k.Needs == nil {
		return
	}
	at := make(map[string]tasks.Task, len(l.known.tasks))
	listed := map[string][]lineage.Member{}
	for _, t := range l.known.tasks {
		e := t.Entry
		at[e.ID] = t
		if l.opens.spaces[e.WorkspaceRoot] != nil {
			listed[e.WorkspaceRoot] = append(listed[e.WorkspaceRoot], lineage.Member{
				ID: e.ID, Parent: parents[e.ID], Created: e.Created, Gone: l.statuses[e.ID].mark.Mark == pagedata.MarkGone,
			})
		}
	}
	// was has each session's top until now.
	was := map[string]string{}
	for root, trees := range n.placed {
		for _, tree := range trees {
			for _, id := range tree.Members {
				was[id] = tree.Top
			}
		}
		if listed[root] == nil {
			delete(n.placed, root)
		}
	}
	for root, members := range listed {
		if l.placeable(root, members) {
			n.placed[root] = lineage.Trees(members)
		}
	}
	stands := map[string]bool{}
	for root, trees := range n.placed {
		for _, tree := range trees {
			t, there := at[tree.Top]
			if !there {
				continue // Its workspace can't be placed anew yet.
			}
			stands[tree.Top] = true
			has := n.trees[tree.Top]
			if has == nil || has.session != t.Session.SessionID {
				if has != nil {
					n.withdraw(k, has)
				}
				has = newNeedTree(t, k.moves)
				n.trees[tree.Top] = has
			}
			shown := l.opens.spaces[root].counts
			switch {
			case !shown:
				n.withdraw(k, has)
			case !has.shown && has.credit == 1:
				n.enqueue(has, l.now()) // Without a wait for the next cycle.
			}
			has.shown, has.members = shown, tree.Members
			for _, id := range tree.Members {
				if s := at[id].Session.SessionID; s != "" && k.states[s] == "stopped" && k.moved[s] > has.moves {
					has.stopped = l.now()
				}
				if top := was[id]; top != "" && top != tree.Top {
					has.joined = l.now()
					has.stopped = has.joined // Its read comes as early as for a stop.
					// The entry of a tree whose top joins goes. A tree that koto
					// isn't run for would never let go of what was in it.
					if old := n.trees[id]; top == id && old != nil && !has.fixed {
						has.takeOver(old)
					}
				}
			}
			has.moves = k.moves
		}
	}
	for top, t := range n.trees {
		if !stands[top] {
			n.withdraw(k, t)
			delete(n.trees, top)
		}
	}
}

// placeable says whether the trees of the workspace at root can be told: who
// started whom there was read, or couldn't be, and each of members, the sessions
// listed there, has had a look at its records, without which one that's gone would
// pass for a top. The Loop's lock is held.
func (l *Loop) placeable(root string, members []lineage.Member) bool {
	if t := l.trees[root]; t == nil || t.run.last == nil {
		return false
	}
	if l.Status == nil {
		return true
	}
	if p := l.places[harness]; p == nil || p.late {
		return p != nil
	}
	return !slices.ContainsFunc(members, func(m lineage.Member) bool {
		_, looked := l.lastLook.sessions[m.ID]
		return !looked
	})
}

func newNeedTree(top tasks.Task, moves int) *needTree {
	t := &needTree{top: top.Entry.ID, session: top.Session.SessionID, credit: 1, moves: moves, status: store.NeedsReading}
	anchor, answer, run := needs.AnchorOf(top)
	if t.anchor, t.fixed = anchor, !run; t.fixed {
		t.status = answer.Status
	}
	return t
}

// takeOver has t show what old, a tree that joins it, showed.
func (t *needTree) takeOver(old *needTree) {
	from := old.shows()
	if t.raised == nil {
		t.raised = map[string]string{}
	}
	for _, need := range from.Needs {
		if _, known := t.raised[need.Identity]; !known {
			t.raised[need.Identity] = old.raised[need.Identity]
		}
	}
	t.taken = beside(needs.Answer{Needs: from.Needs, Raisers: from.Raisers, Elsewhere: from.Elsewhere, Settled: from.Settled}, t.taken)
}

// shows is what t's entry says of its needs: its own, and those taken over.
func (t *needTree) shows() needs.Answer {
	var own needs.Answer
	if t.held != nil {
		own = *t.held
	}
	return beside(own, t.taken)
}

// tookOver says whether t has any question taken over from a tree that joined.
func (t *needTree) tookOver() bool {
	return len(t.taken.Needs)+len(t.taken.Elsewhere)+len(t.taken.Settled) > 0
}

// beside is a with the needs, the raisers, the questions for somebody else and
// the settled ones that b has and a lacks. Whom a question waits on, if on
// anybody, is what a says, if it does.
func beside(a, b needs.Answer) needs.Answer {
	b = needs.Moved(b, a)
	a.Needs, a.Raisers = slices.Clip(a.Needs), slices.Clip(a.Raisers)
	a.Elsewhere, a.Settled = b.Elsewhere, b.Settled
	for _, need := range b.Needs {
		if !slices.ContainsFunc(a.Needs, func(has pagedata.Need) bool { return has.Identity == need.Identity }) {
			a.Needs = append(a.Needs, need)
		}
	}
	for _, name := range b.Raisers {
		if !slices.Contains(a.Raisers, name) {
			a.Raisers = append(a.Raisers, name)
		}
	}
	return a
}

// enqueue puts t at the queue's end, unless it's there already or asked for.
func (n *needsState) enqueue(t *needTree, now time.Time) {
	if t.fixed || t.place > 0 || !t.asked.IsZero() {
		return
	}
	n.queued++
	t.place = n.queued
	if t.waits.IsZero() {
		t.waits = now
	}
}

// withdraw takes t out of the queue, and its ask back if no read has started for
// it. A read that runs goes on.
func (n *needsState) withdraw(k *kotoState, t *needTree) {
	t.place = 0
	if t.asked.IsZero() {
		t.waits = time.Time{}
	} else if t.back != nil && t.back() {
		t.credit++
		t.answered()
		n.returned(k, n.since)
	}
}

// passNeeds has the trees that no window shows but whose answers are kept wait for
// the next cycle, so that a feed that finds those answers sets off no read by
// coming. A stop in the meantime still brings one. The Loop's lock is held.
func (l *Loop) passNeeds(now time.Time) {
	for _, t := range l.koto.needs.trees {
		if !t.shown && t.number > 0 {
			t.credit, t.last = min(t.credit, 0), now
		}
	}
}

// returned takes in that an ask is out no longer.
func (n *needsState) returned(k *kotoState, now time.Time) {
	k.out--
	n.out--
	if n.out == 0 {
		n.ran += now.Sub(n.since)
	}
}

func (t *needTree) answered() { t.asked, t.waits, t.back = time.Time{}, time.Time{}, nil }

// over says whether the cycle has ended. The Loop goes by its ticks, so one that
// would run past the longest a cycle may take before the next tick ends now.
func (n *needsState) over(now time.Time) bool {
	if n.began.IsZero() {
		return true
	}
	lasts := needsCycleMax
	if n.out == 0 {
		lasts = min(needsCycleMax, max(needsCycle, needsWork*n.ran))
	}
	past := now.Sub(n.began)
	return past >= lasts || past+Tick > needsCycleMax
}

// askNeeds begins the next cycle when the last is over, notes the answers that
// have become slow, and asks for the trees whose turn it is. The Loop's lock is
// held.
func (l *Loop) askNeeds(now time.Time) {
	k := &l.koto
	n := &k.needs
	if len(n.trees) == 0 {
		n.began = time.Time{}
		return
	}
	next := n.over(now)
	if next {
		n.began, n.since, n.ran = now, now, 0
	}
	late := false
	for _, t := range n.order() {
		if next {
			t.credit = min(t.credit+1, 1)
		}
		// A read that a stop brought forward is made up for by a cycle with
		// none, but no tree goes unread for longer than the longest cycle.
		if t.shown && (next && t.credit == 1 || t.credit >= 0 && now.Sub(t.last)+Tick > needsCycleMax) {
			n.enqueue(t, now)
		}
		slow := !t.waits.IsZero() && now.Sub(t.waits) >= needsLate && t.held != nil && !t.failed && now.Sub(t.good) >= needsOld
		if slow && !t.slow {
			t.slow, late = true, true
		}
	}
	if late {
		l.publish()
	}
	l.pumpNeeds(now)
}

// order is the trees, those in the queue in its order and the others after
// them. Where several join the queue at once, the one read longest ago goes
// first.
func (n *needsState) order() []*needTree {
	out := make([]*needTree, 0, len(n.trees))
	for _, t := range n.trees {
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b *needTree) int {
		if a.place != b.place && a.place*b.place > 0 {
			return cmp.Compare(a.place, b.place)
		}
		return cmp.Or(cmp.Compare(b.place, a.place), cmp.Compare(a.turn, b.turn), cmp.Compare(a.top, b.top))
	})
	return out
}

// pumpNeeds asks for the trees whose turn it is, as many as may be asked for at
// a time: first those with a session that stopped since their last read began,
// then the queue. The Loop's lock is held.
func (l *Loop) pumpNeeds(now time.Time) {
	n := &l.koto.needs
	if n.out >= needsAsks {
		return
	}
	order := n.order()
	for _, first := range []bool{true, false} {
		for _, t := range order {
			if n.out >= needsAsks {
				return
			}
			brought := !t.stopped.IsZero() && t.credit >= 0
			if t.fixed || !t.shown || !t.asked.IsZero() || now.Before(t.rest) || first && !brought || t.place == 0 && !brought {
				continue
			}
			l.askNeed(t, now)
		}
	}
}

// askNeed has a read of t's needs run, or joins one that does. The Loop's lock
// is held.
func (l *Loop) askNeed(t *needTree, now time.Time) {
	k := &l.koto
	n := &k.needs
	back := k.Needs(l.life, t.anchor, t.number, func(r Read[needs.Answer]) {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.tookNeeds(t, r)
	})
	if back == nil {
		return // bunki-core is stopping.
	}
	if t.waits.IsZero() {
		t.waits = now
	}
	n.asks++
	t.asked, t.last, t.back, t.place, t.turn = now, now, back, 0, n.asks
	t.credit--
	k.out++
	if n.out++; n.out == 1 {
		n.since = now
	}
}

// tookNeeds takes in a read of t's needs, and asks for the next trees. Reads can
// be told out of turn, and an older one never takes a newer one's place. The
// Loop's lock is held.
func (l *Loop) tookNeeds(t *needTree, r Read[needs.Answer]) {
	k := &l.koto
	n := &k.needs
	now := l.now()
	t.answered()
	n.returned(k, now)
	t.rest = now.Add(r.Rest)
	switch {
	case n.trees[t.top] != t:
	case r.Number <= t.number:
		t.credit++ // koto wasn't run for it.
	default:
		// The clock may have been set since the read began, so it began since a
		// stop or a join only if the time of day and its length both say so.
		for _, since := range []*time.Time{&t.stopped, &t.joined} {
			if !r.Began.Before(*since) && !now.Add(-r.Ago).Before(*since) {
				*since = time.Time{}
			}
		}
		l.changedNeeds(t, t.took(r))
		l.publish()
	}
	l.pumpNeeds(now)
}

// took takes in a read, and returns the needs it changed: those that differ
// between what t showed before it and what it shows now, its own and those taken
// over alike. A first good answer is no change, since each stopped session has a
// first read of its own, unless t took needs over, which it's compared with.
//
// An answer koto left part of the tree out of keeps the needs of the last whole
// one, but for those it says wait on somebody else now or are settled, and says
// that it's partial. A failed read keeps the needs there are. Both keep those
// taken over too.
func (t *needTree) took(r Read[needs.Answer]) []pagedata.Need {
	a, before := r.Answer, t.shows().Needs
	t.number, t.status, t.slow = r.Number, a.Status, false
	last := t.whole
	if last == nil {
		last = t.some
	}
	if a.Status != pagedata.NeedsOK {
		t.failed, t.held = last != nil || t.tookOver(), last
		return nil
	}
	first := last == nil && !t.tookOver()
	held := a
	if !a.Unread {
		t.whole = &a
		if t.joined.IsZero() {
			t.taken = needs.Answer{}
		}
	} else {
		if t.tookOver() {
			t.taken = needs.Moved(t.taken, a)
		}
		if t.whole != nil {
			whole := needs.Moved(*t.whole, a)
			t.whole = &whole
			held.Needs, held.Raisers, held.Elsewhere, held.Settled = whole.Needs, whole.Raisers, whole.Elsewhere, whole.Settled
		}
	}
	t.some, t.held, t.failed, t.good = &a, &held, false, r.Ended.Round(0)
	after, raised := t.shows().Needs, map[string]string{}
	for _, need := range after {
		at, known := t.raised[need.Identity]
		if !known {
			at = stamped(r.Ended.Add(-time.Duration(need.AgeSeconds) * time.Second))
		}
		raised[need.Identity] = at
	}
	t.raised = raised
	if first {
		return nil
	}
	return needs.Changed(before, after)
}

// changedNeeds has the wait of each stopped session in t read again when some of
// its needs changed, and that of each raiser one of those names. The Loop's lock
// is held.
func (l *Loop) changedNeeds(t *needTree, changed []pagedata.Need) {
	if len(changed) == 0 {
		return
	}
	for _, id := range t.members {
		if s := l.koto.stops[id]; s != nil {
			s.wait.sign()
		}
	}
	for of, r := range l.koto.raisers {
		if of.top == t.top && slices.ContainsFunc(changed, func(need pagedata.Need) bool { return need.RaisedBy.Name == of.name.Arg() }) {
			r.sign()
		}
	}
}

// putNeeds puts an entry for each tree in put. A tree whose first read hasn't
// answered says so, so one that has just got another top never passes for a tree
// without needs. So does one that another tree's session joined, with the needs it
// has itself and those it took over, until a read from after that has answered. The
// Loop's lock is held.
func (l *Loop) putNeeds(put map[store.Key]store.Value) {
	n := &l.koto.needs
	contents := map[string]pagedata.NeedContent{}
	for top, t := range n.trees {
		shows := t.shows()
		e := store.Needs{Status: t.status, Unread: shows.Unread, FamilyUnread: shows.FamilyUnread, ReadFailed: t.failed, Slow: t.slow, Needs: []store.Need{}}
		if !t.joined.IsZero() && !t.fixed {
			e.Status = store.NeedsReading
		}
		for _, need := range shows.Needs {
			contents[need.Identity] = l.contentOf(need.Identity)
			need.Content = contents[need.Identity]
			need = needs.Offer(need)
			e.Needs = append(e.Needs, store.Need{
				Identity: need.Identity, NeedKind: need.NeedKind,
				Text: need.Text, Shortened: need.Shortened, FullText: need.FullText, NotifyText: need.NotifyText,
				Choices:  need.Choices,
				RaisedBy: store.NeedRaiser{Name: need.RaisedBy.Name, ID: needs.RaiserTask(need.RaisedBy.Name, l.known.tasks)},
				RaisedAt: t.raised[need.Identity],
				Content:  need.Content,
			})
		}
		e.Settled = slices.Clone(shows.Settled)
		for _, q := range shows.Elsewhere {
			e.Elsewhere = append(e.Elsewhere, store.Elsewhere{Identity: q.Identity,
				WaitingOn: store.Addressee{Kind: q.WaitingOn.Kind, Name: q.WaitingOn.Name, ID: needs.AddresseeTask(q.WaitingOn, l.known.tasks)}})
		}
		put[store.NeedsKey(top)] = e
	}
	n.contents = contents
}

// contentOf is what a need's entry says of its content. A content that's no
// longer held stays as it was put last: a request's needs answer without the need
// may have had it let go of before the Loop's own takes the need out of the entry.
// The Loop's lock is held.
func (l *Loop) contentOf(identity string) pagedata.NeedContent {
	content, held := pagedata.NeedContent{Status: pagedata.ContentUnreadable}, false
	if l.koto.Content != nil {
		content, held = l.koto.Content(identity)
	}
	if last, there := l.koto.needs.contents[identity]; there && !held {
		return last
	}
	return content
}

// ContentChanged is told that the content of the need with this identity has been
// read, and puts it in the entries that hold the need. It takes the Loop's lock.
func (l *Loop) ContentChanged(identity string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, there := l.koto.needs.contents[identity]; there {
		l.publish()
	}
}

// needsJumped has the needs reads go by a clock that was set: a cycle begins, and
// what was under way or owed hasn't been for all that time. The Loop's lock is
// held.
func (l *Loop) needsJumped(now time.Time) {
	n := &l.koto.needs
	n.began, n.since = time.Time{}, now
	for _, t := range n.trees {
		for _, at := range []*time.Time{&t.last, &t.rest, &t.good} {
			if at.After(now) {
				*at = now
			}
		}
		// Set to now, both come after the begin of any read under way, so it
		// answers neither.
		for _, at := range []*time.Time{&t.stopped, &t.joined} {
			if !at.IsZero() {
				*at = now
			}
		}
		if !t.waits.IsZero() {
			t.waits = now
		}
	}
}
