package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks/listing"
	"github.com/tsukumogami/bunki/core/internal/tasks/records"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// paced is a server over the fixture's fake niwa and fake koto whose clock
// only the test moves, so how many listings a run of requests starts never
// depends on how fast the machine is.
type paced struct {
	t    *testing.T
	l    fixture.Layout
	srv  *api.Server
	h    http.Handler
	host string
	cred string
	at   time.Time
}

func newPaced(t *testing.T) *paced {
	t.Helper()
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.EndTurn(l); err != nil {
		t.Fatal(err)
	}
	if err := fixture.SetWait(l.KotoDir, fixture.NeedsReply{Stdout: fixture.WaitChecks}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.SetModeInteractive(l.KotoDir); err != nil {
		t.Fatal(err)
	}
	api.EmptyEnvironment(t)
	t.Setenv("HOME", l.Home)
	t.Setenv("CLAUDE_CONFIG_DIR", l.ClaudeHome)

	p := &paced{t: t, l: l, host: "127.0.0.1:7471", at: time.Unix(1_000_000, 0)}
	g, err := guard.New(p.host)
	if err != nil {
		t.Fatal(err)
	}
	_, code, _ := strings.Cut(g.Link(), "#")
	cred, ok := g.Exchange(code)
	if !ok {
		t.Fatal("the start code wasn't accepted")
	}
	p.cred = cred
	niwa := niwarun.Runner{SearchPath: filepath.SplitList(l.Path())}
	koto := kotorun.Runner{SearchPath: niwa.SearchPath}
	conv := transcript.NewSource()
	p.srv = api.New(g, nil, listing.Source{Run: niwa.Sessions, Fallback: records.Source{}}, conv, niwa, fstest.MapFS{})
	p.srv.SetMarks(marks.New(conv))
	p.srv.SetLineage(niwa)
	p.srv.SetRemover(niwa)
	p.srv.SetSteps(koto)
	p.srv.SetNeeds(koto)
	p.srv.SetWaits(koto)
	p.srv.SetModes(koto)
	p.srv.SetStarting(api.Starting{Niwa: niwa, Version: niwarun.VersionReady, HarnessHome: conv.Home, Home: l.Home})
	api.SetNow(p.srv, func() time.Time { return p.at })
	p.h = p.srv.Handler()
	return p
}

// do sends one request as the page does and returns the answer's body.
func (p *paced) do(method, path, body string) string {
	p.t.Helper()
	r := httptest.NewRequest(method, "http://"+p.host+path, strings.NewReader(body))
	r.Host = p.host
	r.Header.Set(guard.CredentialHeader, p.cred)
	if method != http.MethodGet {
		r.Header.Set("Origin", "http://"+p.host)
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	p.h.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		p.t.Fatalf("%s %s = %d: %s", method, path, w.Code, w.Body)
	}
	return w.Body.String()
}

// listings counts the fake niwa's session listings so far.
func (p *paced) listings() int {
	p.t.Helper()
	calls, err := fixture.ReadCalls(p.l.CallsLog())
	if err != nil {
		p.t.Fatal(err)
	}
	n := 0
	for _, c := range calls {
		if slices.Equal(c.Args, []string{"sessions", "--json"}) {
			n++
		}
	}
	return n
}

// entry reads the fixture session's entry, not the gone one's that ListGone
// adds, from the task list at path.
func (p *paced) entry(path string) pagedata.TaskEntry {
	p.t.Helper()
	var list pagedata.TaskList
	if err := json.Unmarshal([]byte(p.do("GET", path, "")), &list); err != nil {
		p.t.Fatal(err)
	}
	for _, e := range list.Tasks {
		if e.WorkspaceRoot == p.l.Workspace && e.Mark != pagedata.MarkGone {
			return e
		}
	}
	p.t.Fatalf("%s doesn't list the fixture's session: %+v", path, list)
	return pagedata.TaskEntry{}
}

// lookups are the requests the page repeats for the session it shows and
// the ones waiting, besides the task list itself.
func (p *paced) lookups(id string) []string {
	task := "/api/tasks/" + url.PathEscape(id)
	return []string{
		task + "/conversation",
		task + "/steps",
		task + "/needs",
		task + "/raisers/anchor-" + fixture.SessionID + "/wait",
		task + "/wait",
		task + "/mode",
		"/api/lineage?root=" + url.QueryEscape(p.l.Workspace),
	}
}

// Each of the page's refreshes lists niwa's sessions once, and none of the
// page's other requests adds a listing, wherever in the refresh's 5 seconds
// they come (bunki#215). Every request here is sent once the one before it
// was answered, so none can share a listing that's still running: a server
// that lists for each lookup lists once per request.
func TestPageRequestsAddNoListings(t *testing.T) {
	p := newPaced(t)
	const refreshes = 6
	requests := 0
	for range refreshes {
		id := p.entry("/api/tasks").ID
		requests++
		// Once right after the list's answer, and once more just before
		// the next refresh.
		for _, later := range []time.Duration{0, 4900 * time.Millisecond} {
			p.at = p.at.Add(later)
			for _, path := range p.lookups(id) {
				p.do("GET", path, "")
				requests++
			}
		}
		p.at = p.at.Add(100 * time.Millisecond)
	}
	if n := p.listings(); n != refreshes {
		t.Fatalf("niwa listed sessions %d times over %d refreshes and %d page requests; want listings to start no more often than the page's refresh", n, refreshes, requests)
	}
}

// A session that starts waiting on a person, or stops, shows so at once
// while the list it was found in is old: the mark comes from the harness's
// own record on each request, and no listing runs for it.
func TestAWaitShowsWithAnOldList(t *testing.T) {
	p := newPaced(t)
	id := p.entry("/api/tasks").ID
	p.at = p.at.Add(4900 * time.Millisecond)
	before := p.listings()
	task := "/api/tasks/" + url.PathEscape(id)
	status := func(path string) string {
		t.Helper()
		var doc struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal([]byte(p.do("GET", path, "")), &doc); err != nil {
			t.Fatal(err)
		}
		return doc.Status
	}
	// loop is the mark the held-message loop would act on.
	loop := func() string {
		t.Helper()
		listed, ok := p.srv.Tasks(t.Context())
		if !ok || len(listed) == 0 {
			t.Fatalf("Tasks = %v, %v", listed, ok)
		}
		return marks.New(transcript.NewSource()).Marks(listed[:1])[0]
	}

	if err := fixture.SetPermissionPrompt(p.l); err != nil {
		t.Fatal(err)
	}
	if e := p.entry("/api/tasks?recent=1"); e.Mark != pagedata.MarkWaiting || e.Wait == nil || e.Wait.Kind != "permission" {
		t.Errorf("a session that asked for a permission reads %q, %+v; want waiting on a permission", e.Mark, e.Wait)
	}
	if body := p.do("GET", task+"/conversation", ""); !strings.Contains(body, `"notice"`) {
		t.Errorf("its conversation has no hand-off notice: %s", body)
	}
	if got := status(task + "/wait"); got == pagedata.WaitNotStopped {
		t.Errorf("its wait reads %q, want an answer for a stopped session", got)
	}
	if got := status(task + "/mode"); got != pagedata.ModeNotAsked {
		t.Errorf("its mode reads %q, want %q while the harness holds it", got, pagedata.ModeNotAsked)
	}
	if got := loop(); got != pagedata.MarkWaiting {
		t.Errorf("the held-message loop reads %q, want waiting", got)
	}

	if err := fixture.SetBusy(p.l); err != nil {
		t.Fatal(err)
	}
	if e := p.entry("/api/tasks?recent=1"); e.Mark != pagedata.MarkWorking {
		t.Errorf("a session whose wait ended reads %q, want working", e.Mark)
	}
	if got := status(task + "/wait"); got != pagedata.WaitNotStopped {
		t.Errorf("its wait reads %q, want %q", got, pagedata.WaitNotStopped)
	}
	if got := loop(); got != pagedata.MarkWorking {
		t.Errorf("the held-message loop reads %q, want working", got)
	}
	if n := p.listings() - before; n != 0 {
		t.Errorf("niwa listed sessions %d times for that, want none", n)
	}
}

// After a start, a message, an interrupt or a removal, the next request for
// a session is answered from a listing made after it, never from the list
// before, though that list is still recent.
func TestAnActionIsFollowedByANewListing(t *testing.T) {
	p := newPaced(t)
	if err := fixture.ListGone(p.l); err != nil {
		t.Fatal(err)
	}
	id := p.entry("/api/tasks").ID
	task := "/api/tasks/" + url.PathEscape(id)
	gone := ""
	var list pagedata.TaskList
	if err := json.Unmarshal([]byte(p.do("GET", "/api/tasks", "")), &list); err != nil {
		t.Fatal(err)
	}
	for _, e := range list.Tasks {
		if e.Mark == pagedata.MarkGone {
			gone = e.ID
		}
	}
	if gone == "" {
		t.Fatalf("no gone session is listed: %+v", list)
	}
	start, err := json.Marshal(map[string]string{"workspace": p.l.Workspace, "run_as": "plain", "text": "fix it"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ what, path, body, want string }{
		{"a start", "/api/tasks", string(start), "started"},
		{"a message", task + "/messages", `{"text":"go on","mode":"now"}`, "delivered"},
		{"an interrupt", task + "/messages", `{"text":"stop","mode":"interrupt"}`, "delivered"},
		{"a removal", "/api/tasks/" + url.PathEscape(gone) + "/remove", `{}`, "removed"},
	} {
		if body := p.do("POST", c.path, c.body); !strings.Contains(body, `"`+c.want+`"`) {
			t.Fatalf("%s answered %s, want %s", c.what, body, c.want)
		}
		acted := p.listings()
		p.do("GET", task+"/wait", "")
		if n := p.listings() - acted; n != 1 {
			t.Errorf("the lookup after %s started %d listings, want 1", c.what, n)
		}
		p.do("GET", task+"/wait", "")
		if n := p.listings() - acted; n != 1 {
			t.Errorf("two lookups after %s started %d listings, want 1", c.what, n)
		}
	}
}
