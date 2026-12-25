package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// The page's read cycle and in-flight counts for wait, mode and needs
// reads (ui/src/waits.ts and ui/src/needs.ts): every key once a cycle, this
// many at a time, a busy answer asked once more after pageRetry.
const (
	pageCycle     = 5 * time.Second
	pageRetry     = time.Second
	waitsInFlight = 4
	modesInFlight = 2
)

// pageAnswer is a poller's latest answer for one key: its body and when it
// came.
type pageAnswer struct {
	body []byte
	at   time.Time
}

// pagePoller reads its keys the way the page's KeyedPoller does: each key
// once a cycle, inFlight at a time, a 503 asked once more after pageRetry,
// the next cycle starting pageCycle after the last began, or at once when
// the last ran longer. keys names the keys at each cycle's start, and path
// the request for a key. It keeps each key's latest 200 answer.
type pagePoller struct {
	s     started
	cred  string
	keys  func() []string
	path  func(key string) string
	limit int

	mu      sync.Mutex
	answers map[string]pageAnswer
	starts  []time.Time // when each cycle began
	tally   map[string]int
	stop    chan struct{}
	done    chan struct{}
}

func newPagePoller(s started, cred string, inFlight int, keys func() []string, path func(string) string) *pagePoller {
	return &pagePoller{s: s, cred: cred, keys: keys, path: path, limit: inFlight,
		answers: map[string]pageAnswer{}, tally: map[string]int{}, stop: make(chan struct{}), done: make(chan struct{})}
}

// start runs the cycles until halt.
func (p *pagePoller) start() {
	go func() {
		defer close(p.done)
		for {
			began := time.Now()
			p.mu.Lock()
			p.starts = append(p.starts, began)
			p.mu.Unlock()
			queue := make(chan string)
			var wg sync.WaitGroup
			for range p.limit {
				wg.Go(func() {
					for key := range queue {
						p.read(key)
					}
				})
			}
		feed:
			for _, key := range p.keys() {
				select {
				case <-p.stop:
					break feed
				case queue <- key:
				}
			}
			close(queue)
			wg.Wait()
			select {
			case <-p.stop:
				return
			case <-time.After(time.Until(began.Add(pageCycle))):
			}
		}
	}()
}

// read asks for key, and once more after pageRetry if it's busy.
func (p *pagePoller) read(key string) {
	for try := 0; try < 2; try++ {
		code, body, err := p.s.timedGet(p.cred, p.path(key))
		p.mu.Lock()
		switch {
		case err != nil:
			p.tally["failed"]++
		case code == 200:
			p.tally["ok"]++
			p.answers[key] = pageAnswer{body: body, at: time.Now()}
		case code == 503:
			p.tally["busy"]++
		default:
			p.tally["failed"]++
		}
		p.mu.Unlock()
		if err != nil || code != 503 {
			return
		}
		select {
		case <-p.stop:
			return
		case <-time.After(pageRetry):
		}
	}
}

// halt ends the cycles and waits for the one running to end.
func (p *pagePoller) halt() {
	close(p.stop)
	<-p.done
}

// latest is key's latest answer.
func (p *pagePoller) latest(key string) (pageAnswer, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	a, ok := p.answers[key]
	return a, ok
}

// cycleStarts is when each cycle so far began.
func (p *pagePoller) cycleStarts() []time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.starts)
}

// count is how many reads answered with what ("ok", "busy" or "failed").
func (p *pagePoller) count(what string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.tally[what]
}

// The load run: loadTrees trees, each a top and one child, all stopped at
// their turn, the children of the last loadUnarmed trees unarmed (no wait,
// so their mode is read), and loadWorking sessions working. Every fake koto
// read takes loadReadSleep seconds.
const (
	loadTrees     = 20
	loadUnarmed   = 10
	loadWorking   = 4
	loadReadSleep = 0.5
	// loadCycles is how many wait cycles the run lasts at least, after
	// every read has answered once.
	loadCycles = 3
	// loadWaitLimit is how soon a change to one session's wait shows in the
	// page's wait answers. A wait cycle holds 44 harness reads (the 4
	// working sessions' among them, which run no koto) and 7 raiser reads
	// of half a second, 4 at a time: about 6.4 seconds. A change made just
	// after the session's read is shown by its read in the next cycle,
	// about 6.9 seconds later, so 10 seconds leaves about 3 to spare.
	loadWaitLimit = 10 * time.Second
	// loadWarmLimit is how long every first read may take to answer. The
	// first wait cycle reads the harness waits (about 5.5 seconds); the
	// raisers come in the second, once the needs have answered (about 6.4
	// seconds more); the 10 modes follow their waits, 2 at a time (about
	// 2.5 seconds). That is about 13 seconds, so 30 leaves about 17.
	loadWarmLimit = 30 * time.Second
)

// loadNeed is one open need a tree's needs answer lists.
type loadNeed struct {
	identity, raiser string
}

// loadTreeAnswer is koto's v1 needs answer for the tree under anchor,
// listing needs, each an ask waiting on the person.
func loadTreeAnswer(t *testing.T, anchor string, needs []loadNeed) string {
	t.Helper()
	items := []map[string]any{}
	for i, n := range needs {
		items = append(items, map[string]any{
			"identity": n.identity, "question": "Ship the load report?", "need_kind": "ask",
			"options":   []map[string]string{{"label": "Ship", "meaning": "confirmed"}},
			"raised_by": n.raiser, "machine": "fixture", "age_seconds": 30 + i, "waiting_on": "person:owner",
			"kind": "open", "raiser_ended": false, "key": nil, "links": []string{}, "anomalies": []string{},
		})
	}
	b, err := json.Marshal(map[string]any{"v": 1, "items": items, "unread": []string{}, "limits": []string{}, "covered": []string{anchor}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// kotoRead is one koto read in koto-calls.log, classed.
type kotoRead struct {
	kind  string // "wait", "raiser", "mode", "needs" or "content"
	value string // the harness id, koto name, anchor or need read
	call  fixture.Call
}

// classify names the read a koto call is, or "" for any other run.
func classify(c fixture.Call) kotoRead {
	a := c.Args
	switch {
	case len(a) == 6 && a[0] == "wait" && a[1] == "show" && a[2] == "--harness-session" && a[4] == "--format":
		return kotoRead{"wait", a[3], c}
	case len(a) == 5 && a[0] == "wait" && a[1] == "show" && a[3] == "--format":
		return kotoRead{"raiser", a[2], c}
	case len(a) == 4 && a[0] == "session" && a[1] == "mode" && a[2] == "get":
		return kotoRead{"mode", a[3], c}
	case len(a) > 5 && a[0] == "decisions" && a[1] == "open":
		if i := slices.Index(a, "--at"); i > 0 && i+1 < len(a) {
			return kotoRead{"needs", a[i+1], c}
		}
	case len(a) == 5 && slices.Equal(a, fixture.ContentArgs(a[4])):
		return kotoRead{"content", a[4], c}
	}
	return kotoRead{}
}

// mostAtOnce is the most of reads that ran at one time, from each read's
// start to its logged end. A read with no end counts as running from its
// start on.
func mostAtOnce(reads []kotoRead) int {
	type event struct {
		at    time.Time
		delta int
	}
	var events []event
	for _, r := range reads {
		events = append(events, event{r.call.At, 1})
		if !r.call.End.IsZero() {
			events = append(events, event{r.call.End, -1})
		}
	}
	// An end at the same instant as a start comes first: the slot was free.
	slices.SortFunc(events, func(a, b event) int {
		if c := a.at.Compare(b.at); c != 0 {
			return c
		}
		return a.delta - b.delta
	})
	n, most := 0, 0
	for _, e := range events {
		n += e.delta
		most = max(most, n)
	}
	return most
}

// TestMostAtOnce checks the in-flight count the load run holds the reads
// to, with planted reads.
func TestMostAtOnce(t *testing.T) {
	base := time.Now()
	read := func(from, to int) kotoRead {
		c := fixture.Call{At: base.Add(time.Duration(from) * time.Millisecond)}
		if to >= 0 {
			c.End = base.Add(time.Duration(to) * time.Millisecond)
		}
		return kotoRead{call: c}
	}
	for _, c := range []struct {
		name  string
		reads []kotoRead
		most  int
	}{
		{"none", nil, 0},
		{"one", []kotoRead{read(0, 500)}, 1},
		{"back to back", []kotoRead{read(0, 500), read(500, 1000), read(1000, 1500)}, 1},
		{"two overlapping", []kotoRead{read(0, 500), read(499, 900)}, 2},
		{"five at once, logged out of order", []kotoRead{read(40, 600), read(0, 500), read(10, 510), read(20, 520), read(30, 530)}, 5},
		{"one never ended", []kotoRead{read(0, -1), read(5000, 5500)}, 2},
	} {
		if got := mostAtOnce(c.reads); got != c.most {
			t.Errorf("%s: %d at once, want %d", c.name, got, c.most)
		}
	}
}

// TestLoadWaits is the load run. It lists 20 trees with 40 stopped
// sessions, 10 of them unarmed so their mode is read, and 4 working ones,
// with every fake koto read taking half a second, and reads them as the
// page does for at least three wait cycles: each tree's needs (2 at a
// time), each stopped session's wait and the raiser of each need shown (4
// at a time, sharing bunki-core's wait slots), the mode of each session
// whose wait leaves the stop to it (2 at a time), all on the 5-second
// cycle, and the task list and a conversation each cycle. Six trees list a
// need of a raiser no task lists; one more need is listed in two trees'
// answers and read once, under the tree that owns it (the page's owner
// rule, ownedNeeds); and two trees list a need their own child raised,
// which that child's harness read covers. The working sessions' waits are
// asked too, as a page holding a list a moment old would.
//
// From koto-calls.log, with each read's start and logged end, it checks:
// wait reads (harness and raiser) never more than api.WaitSlots at once,
// mode reads never more than api.ModeSlots, needs reads never more than
// api.NeedsSlots; every read ended by itself within kotorun.Timeout; koto
// read only listed stopped sessions' waits, the raisers of shown needs, the
// unarmed sessions' modes and the tops' needs; and the need shown in two
// trees cost at most one read of its raiser per cycle. A change to one
// session's wait must show within loadWaitLimit, and every task-list and
// conversation request must answer within requestLimit.
func TestLoadWaits(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	turnEnded := []string{markPrompt, markReply, markTurnEnd}
	var tops, children, working []markSession
	var listed []fixture.Listed
	var links []fixture.LineageEntry
	for i := range loadTrees {
		top := markSession{id: fmt.Sprintf("%08x-7777-4888-8999-%012x", i, 1), name: fmt.Sprintf("load-%02d", i), pid: 6000 + 2*i, status: "idle", lines: turnEnded}
		child := markSession{id: fmt.Sprintf("%08x-7777-4888-8999-%012x", i, 2), name: fmt.Sprintf("load-%02d-child", i), pid: 6001 + 2*i, status: "idle", lines: turnEnded}
		tops, children = append(tops, top), append(children, child)
		listed = append(listed, writeMarkSession(t, l, top), writeMarkSession(t, l, child))
		links = append(links, fixture.LineageEntry{Session: child.id, Parent: top.id})
	}
	for i := range loadWorking {
		w := markSession{id: fmt.Sprintf("%08x-7777-4888-8999-%012x", i, 3), name: fmt.Sprintf("load-working-%d", i), pid: 6100 + i, status: "busy", lines: []string{markPrompt, markReply}}
		working = append(working, w)
		listed = append(listed, writeMarkSession(t, l, w))
	}
	listSessions(t, l, listed)
	setLineage(t, l, l.Workspace, fixture.LineageAnswer{Stdout: fixture.LineageList(links...)})

	reply := func(stdout string) fixture.NeedsReply {
		return fixture.NeedsReply{Stdout: stdout, Sleep: loadReadSleep}
	}
	stopped := map[string]bool{} // harness id
	unarmed := map[string]bool{}
	for i, s := range slices.Concat(tops, children) {
		stopped[s.id] = true
		answer := fixture.WaitOn("anchor-"+s.id, "")
		if i >= loadTrees && i-loadTrees >= loadTrees-loadUnarmed {
			unarmed[s.id] = true
			answer = fixture.NoWait("anchor-" + s.id)
			if err := fixture.SetModeAt(l.KotoDir, s.id, reply(fixture.ModeNotInteractive)); err != nil {
				t.Fatal(err)
			}
		}
		if err := fixture.SetWaitAt(l.KotoDir, s.id, reply(answer)); err != nil {
			t.Fatal(err)
		}
	}
	// Each tree's needs: trees 0 to 5 a need of an unlisted raiser of their
	// own, trees 6 and 7 one need of an unlisted raiser listed in both, trees
	// 8 and 9 a need their own child raised, the rest none.
	shownRaisers := map[string]bool{}
	const shared = "anchor-load-shared"
	sharedNeed := loadNeed{identity: shared + "/202612180099", raiser: shared}
	for i, top := range tops {
		var needs []loadNeed
		switch {
		case i < 6:
			n := loadNeed{identity: fmt.Sprintf("anchor-%s/2026121800%02d", top.id, i+1), raiser: fmt.Sprintf("anchor-load-raiser-%d", i)}
			needs = append(needs, n)
			shownRaisers[n.raiser] = true
			if err := fixture.SetRaiserWaitAt(l.KotoDir, n.raiser, reply(fixture.WaitOn(n.raiser, n.identity))); err != nil {
				t.Fatal(err)
			}
		case i < 8:
			needs = append(needs, sharedNeed)
		case i < 10:
			c := children[i]
			needs = append(needs, loadNeed{identity: fmt.Sprintf("anchor-%s/202612180050", c.id), raiser: "anchor-" + c.id})
		}
		if err := fixture.SetNeedsAt(l.KotoDir, "anchor-"+top.id, reply(loadTreeAnswer(t, "anchor-"+top.id, needs))); err != nil {
			t.Fatal(err)
		}
	}
	shownRaisers[shared] = true
	if err := fixture.SetRaiserWaitAt(l.KotoDir, shared, reply(fixture.WaitOn(shared, sharedNeed.identity))); err != nil {
		t.Fatal(err)
	}

	s, _ := startIn(t, l, l.Path(), filepath.Join(t.TempDir(), "data"))
	cred := s.exchange(t)
	entries := s.entriesByName(t, cred)
	if len(entries) != 2*loadTrees+loadWorking {
		t.Fatalf("%d tasks listed, want %d", len(entries), 2*loadTrees+loadWorking)
	}
	taskOf := map[string]string{} // task id by harness id
	for _, m := range slices.Concat(tops, children, working) {
		e := entries[m.name]
		want := pagedata.MarkYourTurn
		if !stopped[m.id] {
			want = pagedata.MarkWorking
		}
		if e.Mark != want {
			t.Fatalf("%s is marked %q, want %s", m.name, e.Mark, want)
		}
		taskOf[m.id] = e.ID
	}

	times := &requestTimes{base: s.base, slowest: map[string]time.Duration{}, count: map[string]int{}}
	timing.Store(times)
	t.Cleanup(func() { timing.Store(nil) })

	// The needs poller: each top's tree.
	var topIDs []string
	for _, top := range tops {
		topIDs = append(topIDs, taskOf[top.id])
	}
	needsPoll := newPagePoller(s, cred, needsInFlight, func() []string { return topIDs }, func(id string) string { return "api/tasks/" + id + "/needs" })

	// The wait poller: each stopped session's harness read ("w" keys), each
	// working one's too, and the raiser of each need shown, under the first
	// tree whose answer lists it ("r" keys), unless the raiser is a stopped
	// member of that tree whose harness answer names it.
	var harnessKeys []string
	for _, m := range slices.Concat(tops, children, working) {
		harnessKeys = append(harnessKeys, "w "+taskOf[m.id])
	}
	var waitPoll *pagePoller
	waitKeys := func() []string {
		keys := slices.Clone(harnessKeys)
		owned := map[string]bool{}
		for i, top := range topIDs {
			a, ok := needsPoll.latest(top)
			var doc pagedata.Needs
			if !ok || json.Unmarshal(a.body, &doc) != nil || doc.Status != pagedata.NeedsOK {
				continue
			}
			for _, n := range doc.Needs {
				if owned[n.Identity] {
					continue
				}
				owned[n.Identity] = true
				if id := n.RaisedBy.TaskID; id == taskOf[children[i].id] {
					if w, ok := waitPoll.latest("w " + id); ok {
						var wd pagedata.WaitDoc
						if json.Unmarshal(w.body, &wd) == nil && wd.Session != nil && *wd.Session == n.RaisedBy.Name {
							continue
						}
					}
				}
				keys = append(keys, "r "+top+" "+n.RaisedBy.Name)
			}
		}
		return keys
	}
	waitPoll = newPagePoller(s, cred, waitsInFlight, waitKeys, func(key string) string {
		f := strings.Fields(key)
		if f[0] == "w" {
			return "api/tasks/" + f[1] + "/wait"
		}
		return "api/tasks/" + f[1] + "/raisers/" + f[2] + "/wait"
	})

	// The mode poller: each stopped session whose wait answer is ok and
	// unarmed, or has no wait in effect.
	modePoll := newPagePoller(s, cred, modesInFlight, func() []string {
		var ids []string
		for _, m := range slices.Concat(tops, children) {
			a, ok := waitPoll.latest("w " + taskOf[m.id])
			var wd pagedata.WaitDoc
			if !ok || json.Unmarshal(a.body, &wd) != nil || wd.Status != pagedata.WaitOK {
				continue
			}
			if wd.Armed == nil || !*wd.Armed || wd.Wait == nil || wd.Wait.EndedAt != nil {
				ids = append(ids, taskOf[m.id])
			}
		}
		return ids
	}, func(id string) string { return "api/tasks/" + id + "/mode" })

	// The task list and one conversation, once a cycle.
	listPoll := newPagePoller(s, cred, 1, func() []string {
		return []string{"api/tasks", "api/tasks/" + taskOf[tops[0].id] + "/conversation"}
	}, func(path string) string { return path })

	began := time.Now()
	for _, p := range []*pagePoller{needsPoll, waitPoll, modePoll, listPoll} {
		p.start()
	}
	halted := false
	haltAll := func() {
		if !halted {
			halted = true
			for _, p := range []*pagePoller{needsPoll, waitPoll, modePoll, listPoll} {
				p.halt()
			}
		}
	}
	t.Cleanup(haltAll)

	// Every stopped session's wait, every unarmed one's mode and every shown
	// raiser's wait answers once.
	waitFor(t, "every first read answered", began, loadWarmLimit, func() bool {
		for _, m := range slices.Concat(tops, children) {
			if _, ok := waitPoll.latest("w " + taskOf[m.id]); !ok {
				return false
			}
			if _, ok := modePoll.latest(taskOf[m.id]); unarmed[m.id] && !ok {
				return false
			}
		}
		for i := range 7 {
			key := "r " + topIDs[i] + " " + fmt.Sprintf("anchor-load-raiser-%d", i)
			if i == 6 {
				key = "r " + topIDs[6] + " " + shared
			}
			if _, ok := waitPoll.latest(key); !ok {
				return false
			}
		}
		return true
	})

	// One session's wait changes: koto adds a smoke check.
	changed := tops[3]
	smoke := strings.Replace(fixture.WaitOn("anchor-"+changed.id, ""), `["deploy"]`, `["deploy","smoke"]`, 1)
	if err := fixture.SetWaitAt(l.KotoDir, changed.id, reply(smoke)); err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	waitFor(t, "a wait change shown under load", at, loadWaitLimit, func() bool {
		a, ok := waitPoll.latest("w " + taskOf[changed.id])
		return ok && a.at.After(at) && strings.Contains(string(a.body), `"smoke"`)
	})

	// Run on until loadCycles more wait cycles have begun.
	startsBefore := len(waitPoll.cycleStarts())
	waitFor(t, fmt.Sprintf("%d more wait cycles", loadCycles), time.Now(), time.Duration(loadCycles+1)*2*pageCycle, func() bool {
		return len(waitPoll.cycleStarts()) >= startsBefore+loadCycles
	})
	haltAll()
	t.Logf("the load run read for %s", time.Since(began).Round(100*time.Millisecond))

	for name, p := range map[string]*pagePoller{"needs": needsPoll, "wait": waitPoll, "mode": modePoll, "task list": listPoll} {
		t.Logf("%s reads: %d ok, %d busy, %d failed", name, p.count("ok"), p.count("busy"), p.count("failed"))
		if p.count("failed") > 0 {
			t.Errorf("%d %s reads failed", p.count("failed"), name)
		}
	}
	times.mu.Lock()
	for _, kind := range []string{"task list", "conversation"} {
		t.Logf("%d %s requests, the slowest answered in %s (limit %s)", times.count[kind], kind, times.slowest[kind].Round(time.Millisecond), requestLimit)
		if times.count[kind] == 0 {
			t.Errorf("no %s request was timed", kind)
		}
		if times.slowest[kind] > requestLimit {
			t.Errorf("a %s request took %s, want at most %s", kind, times.slowest[kind].Round(time.Millisecond), requestLimit)
		}
	}
	times.mu.Unlock()

	calls, err := fixture.ReadCalls(l.KotoLog())
	if err != nil {
		t.Fatal(err)
	}
	byKind := map[string][]kotoRead{}
	read := map[string]map[string]int{"wait": {}, "raiser": {}, "mode": {}, "needs": {}, "content": {}}
	for _, c := range calls {
		r := classify(c)
		if r.kind == "" {
			t.Errorf("koto ran %q, which the load run doesn't make", c.Args)
			continue
		}
		if c.Dir != "/" {
			t.Errorf("koto ran %q from %s, want /", c.Args, c.Dir)
		}
		byKind[r.kind] = append(byKind[r.kind], r)
		read[r.kind][r.value]++
		took, ended := c.Ended()
		switch {
		case !ended:
			t.Errorf("koto's %q logged no end: it was cut or never ended", c.Args)
		case took > kotorun.Timeout:
			t.Errorf("koto's %q ran %s, past %s", c.Args, took.Round(time.Millisecond), kotorun.Timeout)
		}
	}

	// In flight: harness and raiser reads share the wait slots.
	for _, b := range []struct {
		what  string
		reads []kotoRead
		limit int
	}{
		{"wait", slices.Concat(byKind["wait"], byKind["raiser"]), api.WaitSlots},
		{"mode", byKind["mode"], api.ModeSlots},
		{"needs", byKind["needs"], api.NeedsSlots},
		{"content", byKind["content"], 1},
	} {
		most := mostAtOnce(b.reads)
		t.Logf("koto ran %d %s reads, at most %d at once (limit %d)", len(b.reads), b.what, most, b.limit)
		if most > b.limit {
			t.Errorf("%d %s reads ran at once, want at most %d", most, b.what, b.limit)
		}
	}

	// What was read: only listed stopped sessions, shown raisers, unarmed
	// modes and the tops' trees, and each of them.
	for id := range read["wait"] {
		if !stopped[id] {
			t.Errorf("koto read the wait of %s, not a listed stopped session", id)
		}
	}
	for id := range stopped {
		if read["wait"][id] == 0 {
			t.Errorf("the wait of stopped session %s was never read", id)
		}
	}
	for name := range read["raiser"] {
		if !shownRaisers[name] {
			t.Errorf("koto read raiser %s by name, not the raiser of a shown need it had to read", name)
		}
	}
	for name := range shownRaisers {
		if read["raiser"][name] == 0 {
			t.Errorf("raiser %s was never read", name)
		}
	}
	for id := range read["mode"] {
		if !unarmed[id] {
			t.Errorf("koto read the mode of %s, not an unarmed session", id)
		}
	}
	for id := range unarmed {
		if read["mode"][id] == 0 {
			t.Errorf("the mode of unarmed session %s was never read", id)
		}
	}
	for _, top := range tops {
		if read["needs"]["anchor-"+top.id] == 0 {
			t.Errorf("the needs of tree %s were never read", top.name)
		}
	}
	for id, n := range read["content"] {
		// Its needs are under a minute old and have no content, so each is owed
		// one second look and nothing more.
		if n > 2 {
			t.Errorf("koto read the content of %s %d times, want at most twice", id, n)
		}
	}
	if len(read["content"]) == 0 {
		t.Error("koto never read a need's content")
	}
	if n := len(read["needs"]); n != loadTrees {
		t.Errorf("koto read the needs of %d anchors, want the %d tops", n, loadTrees)
	}

	// The need shown in two trees: one read of its raiser per wait cycle.
	starts := waitPoll.cycleStarts()
	for i, from := range starts {
		to := time.Now()
		if i+1 < len(starts) {
			to = starts[i+1]
		}
		n := 0
		for _, r := range byKind["raiser"] {
			if r.value == shared && !r.call.At.Before(from) && r.call.At.Before(to) {
				n++
			}
		}
		if n > 1 {
			t.Errorf("wait cycle %d read the shared need's raiser %d times, want once", i+1, n)
		}
	}
	t.Logf("%d wait cycles; the shared need's raiser was read %d times", len(starts), read["raiser"][shared])
}
