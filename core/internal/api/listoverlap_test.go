package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// These tests overlap two reads of what niwa knows. The older one is held up
// with what was true when it began, bunki starts or removes a session or sends
// to one, a newer read finishes, and only then does the older one. What bunki
// goes by has to follow the newer one, both before the older one ends and
// after.

// overlapNiwa answers listings and lineage reads with what it holds when each
// begins, and holds up the reads named in gates, whatever their context says.
type overlapNiwa struct {
	mu       sync.Mutex
	sessions []tasks.Session
	links    []string
	broken   bool
	// state is what niwa gives overlapRoot, "" for ok. In any other it lists
	// none of the workspace's sessions.
	state string
	// beside are the other workspaces niwa names. None has a session.
	beside  []tasks.Workspace
	calls   map[string]int
	gates   map[string]map[int]chan struct{}
	entered chan string
}

// The runs overlapNiwa can hold up.
const (
	listRead    = "listing"
	lineageRun  = "lineage"
	removalRun  = "removal"
	overlapRoot = "/ws"
)

func newOverlapNiwa(sessions ...string) *overlapNiwa {
	n := &overlapNiwa{calls: map[string]int{}, gates: map[string]map[int]chan struct{}{}, entered: make(chan string, 100)}
	for _, id := range sessions {
		n.add(id)
	}
	return n
}

func (n *overlapNiwa) add(id string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.sessions = append(n.sessions, session(overlapRoot, "d-"+id, "s-"+id))
}

func (n *overlapNiwa) drop(id string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.sessions = slices.DeleteFunc(slices.Clone(n.sessions), func(s tasks.Session) bool { return s.DispatchID == "d-"+id })
}

func (n *overlapNiwa) link(child, parent string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.links = append(slices.Clone(n.links), "s-"+child, "s-"+parent)
}

func (n *overlapNiwa) breakReads(broken bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.broken = broken
}

func (n *overlapNiwa) setState(state string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.state = state
}

func (n *overlapNiwa) setBeside(state string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.beside = []tasks.Workspace{{Root: "/beside", State: state}}
}

// holdNext holds up the next read of kind until the function it returns is
// called.
func (n *overlapNiwa) holdNext(kind string) func() {
	n.mu.Lock()
	defer n.mu.Unlock()
	gate := make(chan struct{})
	if n.gates[kind] == nil {
		n.gates[kind] = map[int]chan struct{}{}
	}
	n.gates[kind][n.calls[kind]+1] = gate
	return sync.OnceFunc(func() { close(gate) })
}

// begin counts a read of kind in and returns its gate, if it has one.
func (n *overlapNiwa) begin(kind string) chan struct{} {
	n.calls[kind]++
	return n.gates[kind][n.calls[kind]]
}

func (n *overlapNiwa) count(kind string) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.calls[kind]
}

func (n *overlapNiwa) wait(kind string, gate chan struct{}) {
	if gate != nil {
		n.entered <- kind
		<-gate
	}
}

func (n *overlapNiwa) Sessions(context.Context, tasks.Roots) tasks.SourceResult {
	n.mu.Lock()
	res := tasks.SourceResult{
		Mode: tasks.ModeListing, Sessions: slices.Clone(n.sessions),
		Workspaces: append([]tasks.Workspace{{Root: overlapRoot, State: tasks.WorkspaceOK}}, n.beside...),
	}
	if n.state != "" {
		res.Sessions, res.Workspaces[0].State = nil, n.state
	}
	if n.broken {
		res = tasks.SourceResult{Mode: tasks.ModeListing, Unread: true}
	}
	gate := n.begin(listRead)
	n.mu.Unlock()
	n.wait(listRead, gate)
	return res
}

func (n *overlapNiwa) Lineage(context.Context, string) (niwarun.Result, error) {
	n.mu.Lock()
	res := lineageOut(n.links...)
	if n.broken {
		res = niwarun.Result{ExitCode: 1}
	}
	gate := n.begin(lineageRun)
	n.mu.Unlock()
	n.wait(lineageRun, gate)
	return res, nil
}

// Remove, Retask and the starter's Dispatch are niwa's acts: each changes what
// the next read finds.
func (n *overlapNiwa) Remove(_ context.Context, _ niwarun.Folder, id niwarun.SessionID) niwarun.Answer {
	n.mu.Lock()
	gate := n.begin(removalRun)
	n.mu.Unlock()
	n.wait(removalRun, gate)
	n.drop(strings.TrimPrefix(id.Arg(), "s-"))
	return niwarun.Answer{Outcome: niwarun.Removed}
}

// overlapSends is a messenger that keeps the sessions it was asked to send to.
type overlapSends struct {
	mu sync.Mutex
	to []string
}

func (m *overlapSends) Retask(_ context.Context, _ string, target niwarun.Target, _ niwarun.Prompt) niwarun.Answer {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.to = append(m.to, target.Arg())
	return niwarun.Answer{Outcome: niwarun.Delivered}
}

func (m *overlapSends) RetaskInterrupt(ctx context.Context, dir string, target niwarun.Target, prompt niwarun.Prompt) niwarun.Answer {
	return m.Retask(ctx, dir, target, prompt)
}

func (m *overlapSends) sent(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Contains(m.to, "s-"+id)
}

func overlapServer(n *overlapNiwa) (*Server, *overlapSends) {
	sends := &overlapSends{}
	srv := testServer(nil, n, &conversations{}, sends)
	srv.SetLineage(n)
	srv.SetRemover(n)
	srv.SetStarting(Starting{Niwa: &starter{
		workspaces: []niwarun.Workspace{{Name: "w", Root: overlapRoot}},
		answer:     niwarun.Answer{Outcome: niwarun.Started, ID: "d-c"},
	}, Version: niwarun.VersionReady})
	return srv, sends
}

// within fails the test unless f returns inside 5 seconds. It then lets the
// older read go, so f ends before the test does.
func within(t *testing.T, release func(), what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Errorf("%s waited over 5 seconds, with only the older read held up", what)
		release()
		<-done
		t.FailNow()
	}
}

func listedIDs(t *testing.T, rec *httptest.ResponseRecorder) []string {
	t.Helper()
	var doc pagedata.TaskList
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || rec.Code != 200 {
		t.Fatalf("the list route answered %d %s", rec.Code, rec.Body)
	}
	ids := []string{}
	for _, e := range doc.Tasks {
		ids = append(ids, strings.TrimPrefix(e.ID, "d-"))
	}
	slices.Sort(ids)
	return ids
}

func TestAnOlderListingNeverWins(t *testing.T) {
	// Each act gets as far as niwa before the older listing begins, and what
	// it returns has niwa answer.
	remove := func(t *testing.T, srv *Server, n *overlapNiwa) func() {
		answer := n.holdNext(removalRun)
		removed := make(chan *httptest.ResponseRecorder, 1)
		go func() { removed <- postRemove(t, srv, "d-b", "{}") }()
		<-n.entered
		return func() {
			answer()
			if rec := <-removed; !strings.Contains(rec.Body.String(), `"removed"`) {
				t.Errorf("the removal answered %d %s", rec.Code, rec.Body)
			}
		}
	}
	start := func(t *testing.T, srv *Server, n *overlapNiwa) func() {
		return func() {
			n.add("c")
			if rec := postStart(t, srv, `{"workspace":"/ws","run_as":"plain","text":"fix it"}`); !strings.Contains(rec.Body.String(), `"started"`) {
				t.Errorf("the start answered %d %s", rec.Code, rec.Body)
			}
		}
	}
	// A message brings a session back under another harness session.
	message := func(_ *testing.T, srv *Server, n *overlapNiwa) func() {
		return func() {
			n.drop("b")
			n.add("c")
			srv.NoteSent()
		}
	}
	for _, c := range []struct {
		name string
		// older is what the held read answers: the list as it was, or a
		// failure.
		broken bool
		act    func(*testing.T, *Server, *overlapNiwa) func()
		want   []string
	}{
		{"a removal", false, remove, []string{"a"}},
		{"a start", false, start, []string{"a", "b", "c"}},
		{"a message", false, message, []string{"a", "c"}},
		{"a removal, and the older one fails", true, remove, []string{"a"}},
		{"a start, and the older one fails", true, start, []string{"a", "b", "c"}},
		{"a message, and the older one fails", true, message, []string{"a", "c"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			n := newOverlapNiwa("a", "b")
			srv, sends := overlapServer(n)
			holder := &fakeHosted{open: map[string]bool{"d-a": true, "d-b": true, "d-c": true}}
			srv.SetRequests(niwaHeld{holder})
			srv.SetPresence(&presenceTable{answer: "held"})
			h := srv.Handler()
			ctx := context.Background()
			<-serve(ctx, h, "/api/tasks")

			answered := c.act(t, srv, n)
			release := n.holdNext(listRead)
			defer release()
			n.breakReads(c.broken)
			older := serve(ctx, h, "/api/tasks")
			<-n.entered
			n.breakReads(false)
			within(t, release, "the act", answered)

			// check asks everything that looks a session up. The held-message
			// loop goes first, since the list route brings news with it.
			check := func(when string) {
				t.Helper()
				var got []string
				within(t, release, "the held-message loop's list "+when, func() {
					listed, ok := srv.Tasks(ctx)
					if !ok {
						t.Errorf("%s, the held-message loop has no list", when)
					}
					for _, s := range listed {
						got = append(got, strings.TrimPrefix(s.Entry.ID, "d-"))
					}
				})
				slices.Sort(got)
				if !slices.Equal(got, c.want) {
					t.Errorf("%s, the held-message loop goes by %q, want %q", when, got, c.want)
				}
				for _, id := range []string{"a", "b", "c"} {
					want := slices.Contains(c.want, id)
					within(t, release, "a permission request's lookup "+when, func() {
						if _, ok := srv.TaskForSession(ctx, "s-"+id); ok != want {
							t.Errorf("%s, a permission request from %s finds its session: %v, want %v", when, id, ok, want)
						}
					})
				}
				within(t, release, "the list route "+when, func() {
					if got := listedIDs(t, <-serve(ctx, h, "/api/tasks")); !slices.Equal(got, c.want) {
						t.Errorf("%s, the list route answers %q, want %q", when, got, c.want)
					}
				})
				within(t, release, "the recent list "+when, func() {
					if got := listedIDs(t, <-serve(ctx, h, "/api/tasks?recent=1")); !slices.Equal(got, c.want) {
						t.Errorf("%s, the recent list answers %q, want %q", when, got, c.want)
					}
				})
			}

			within(t, release, "the newer listing", func() { <-serve(ctx, h, "/api/tasks") })
			check("with the older listing still held up")
			release()
			<-older
			check("after the older listing ended")

			for _, id := range []string{"a", "b", "c"} {
				if rec := postPresence(t, srv, presentIn(overlapRoot, "d-"+id)); (rec.Code == 200) != slices.Contains(c.want, id) {
					t.Errorf("a presence word for %s answered %d %s", id, rec.Code, rec.Body)
				}
				rec := send(t, h, "POST", "/api/tasks/d-"+id+"/requests/r1", allowIt, acting)
				if want := slices.Contains(c.want, id); (rec.Code == 200) != want || slices.Contains(holder.applied, "d-"+id) != want {
					t.Errorf("an answer to %s got %d, and %q were applied, want it applied: %v", id, rec.Code, holder.applied, want)
				}
				// Last, since a message ends the request it finds open.
				rec = send(t, h, "POST", "/api/tasks/d-"+id+"/messages", `{"text":"go on","mode":"now"}`, acting)
				if want := slices.Contains(c.want, id); (rec.Code == 200) != want || sends.sent(id) != want {
					t.Errorf("a send to %s answered %d and reached niwa: %v, want %v", id, rec.Code, sends.sent(id), want)
				}
			}
		})
	}
}

// A session niwa has only just started, which bunki's last listing doesn't
// hold, gets one new listing before a presence word or an answer to a request is
// refused, however recent the last one is. After that listing it's known, and
// nothing more is listed for it.
func TestASessionJustStartedGetsOneListing(t *testing.T) {
	for _, what := range []string{"a presence word", "an answer"} {
		t.Run(what, func(t *testing.T) {
			n := newOverlapNiwa("a")
			srv, _ := overlapServer(n)
			table, holder := &presenceTable{answer: "held"}, &fakeHosted{open: map[string]bool{"d-b": true}}
			srv.SetPresence(table)
			srv.SetRequests(niwaHeld{holder})
			srv.Tasks(context.Background())
			n.add("b")
			post := func() *httptest.ResponseRecorder {
				if what == "an answer" {
					return send(t, srv.Handler(), "POST", "/api/tasks/d-b/requests/r1", allowIt, acting)
				}
				return postPresence(t, srv, presentIn(overlapRoot, "d-b"))
			}
			if rec := post(); rec.Code != 200 || n.count(listRead) != 2 {
				t.Fatalf("got %d %s after %d listings, want 200 after 2", rec.Code, rec.Body, n.count(listRead))
			}
			if len(table.recorded())+len(holder.applied) != 1 {
				t.Errorf("recorded %q, applied %q, want one of them", table.recorded(), holder.applied)
			}
			// A second answer finds the request gone, but the session known.
			if rec := post(); rec.Code == 404 || n.count(listRead) != 2 {
				t.Errorf("the second got %d after %d listings, want the session known after 2", rec.Code, n.count(listRead))
			}
		})
	}
}

// A session niwa says it removed takes no presence word, no answer to a request
// and no message, though bunki's last listing holds it.
func TestASessionJustRemovedTakesNothing(t *testing.T) {
	n := newOverlapNiwa("a", "b")
	srv, sends := overlapServer(n)
	table, holder := &presenceTable{answer: "held"}, &fakeHosted{open: map[string]bool{"d-b": true}}
	srv.SetPresence(table)
	srv.SetRequests(niwaHeld{holder})
	srv.Tasks(context.Background())
	if rec := postRemove(t, srv, "d-b", "{}"); !strings.Contains(rec.Body.String(), `"removed"`) {
		t.Fatalf("the removal answered %d %s", rec.Code, rec.Body)
	}
	if rec := postPresence(t, srv, presentIn(overlapRoot, "d-b")); rec.Code != 404 || !strings.Contains(rec.Body.String(), reasonNoTask) {
		t.Errorf("a presence word got %d %s, want 404 %s", rec.Code, rec.Body, reasonNoTask)
	}
	rec := send(t, srv.Handler(), "POST", "/api/tasks/d-b/requests/r1", allowIt, acting)
	if rec.Code != 404 || strings.TrimSpace(rec.Body.String()) != noSuchSession {
		t.Errorf("an answer got %d %s, want 404", rec.Code, rec.Body)
	}
	rec = send(t, srv.Handler(), "POST", "/api/tasks/d-b/messages", `{"text":"go on","mode":"now"}`, acting)
	if rec.Code != 404 || sends.sent("b") {
		t.Errorf("a message got %d %s and reached niwa: %v, want 404 and no niwa run", rec.Code, rec.Body, sends.sent("b"))
	}
	if len(table.recorded())+len(holder.applied) != 0 {
		t.Errorf("recorded %q, applied %q, want nothing", table.recorded(), holder.applied)
	}
}

// A session removed outside bunki is one bunki knows until a listing no longer
// has it. Until then it takes a presence word, and an answer only to a request
// that's still open; after, neither, though the request is.
func TestASessionRemovedElsewhere(t *testing.T) {
	n := newOverlapNiwa("a", "b")
	srv, _ := overlapServer(n)
	table, holder := &presenceTable{answer: "held"}, &fakeHosted{open: map[string]bool{"d-b": true}}
	srv.SetPresence(table)
	srv.SetRequests(niwaHeld{holder})
	srv.Tasks(context.Background())
	n.drop("b")
	answer := func() *httptest.ResponseRecorder {
		return send(t, srv.Handler(), "POST", "/api/tasks/d-b/requests/r1", allowIt, acting)
	}
	wantPresence(t, srv, "before a listing without the session, a presence word", presentIn(overlapRoot, "d-b"), 200, "held")
	if rec := answer(); rec.Code != 200 {
		t.Errorf("before a listing without the session, an answer got %d %s, want 200", rec.Code, rec.Body)
	}
	if rec := answer(); rec.Code != 409 {
		t.Errorf("an answer to a request that's gone got %d %s, want 409", rec.Code, rec.Body)
	}
	if got := n.count(listRead); got != 1 {
		t.Errorf("niwa listed %d times, want 1", got)
	}

	<-serve(context.Background(), srv.Handler(), "/api/tasks")
	holder.open["d-b"] = true
	wantPresence(t, srv, "after a listing without the session, a presence word", presentIn(overlapRoot, "d-b"), 404, reasonNoTask)
	if rec := answer(); rec.Code != 404 || strings.TrimSpace(rec.Body.String()) != noSuchSession {
		t.Errorf("after a listing without the session, an answer got %d %s, want 404", rec.Code, rec.Body)
	}
	if len(table.recorded()) != 1 || !slices.Equal(holder.applied, []string{"d-b"}) {
		t.Errorf("recorded %q, applied %q, want only what came before the listing", table.recorded(), holder.applied)
	}
}

func TestAnOlderLineageReadNeverWins(t *testing.T) {
	for _, c := range []struct {
		name   string
		broken bool
	}{
		{"it knows no link yet", false},
		{"it fails", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			n := newOverlapNiwa("a", "b")
			n.link("b", "a")
			srv, _ := overlapServer(n)
			h := srv.Handler()
			ctx := context.Background()
			path := lineagePath(overlapRoot)
			wantLineage(t, readLineage(t, <-serve(ctx, h, path)), overlapRoot, pagedata.StatusOK, link("d-b", "d-a"))

			release := n.holdNext(lineageRun)
			defer release()
			n.breakReads(c.broken)
			older := serve(ctx, h, path)
			// The lookup of the root may list first; only the lineage read is
			// held.
			<-n.entered
			n.breakReads(false)

			n.add("c")
			n.link("c", "b")
			if res := decodeStart(t, postStart(t, srv, `{"workspace":"/ws","run_as":"plain","text":"fix it"}`)); res.Result != "started" {
				t.Fatalf("the start answered %+v", res)
			}
			check := func(when string) {
				t.Helper()
				within(t, release, "a lineage request "+when, func() {
					doc := readLineage(t, <-serve(ctx, h, path))
					if len(doc.Links) != 2 || doc.Links[0] != link("d-b", "d-a") || doc.Links[1] != link("d-c", "d-b") {
						t.Errorf("%s, who started whom is %q %+v, want b by a and c by b", when, doc.Status, doc.Links)
					}
				})
			}
			check("with the older read still held up")
			release()
			<-older
			check("after the older read ended")
		})
	}
}
