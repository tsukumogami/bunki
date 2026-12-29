package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// startLinked starts bunki-core on the fixture with its workspace registered
// through a symbolic link: niwa lists the workspace by the link, and its
// session by the folder the link leads to.
func startLinked(t *testing.T) (s started, link string) {
	t.Helper()
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link = filepath.Join(l.Root, "link")
	if err := os.Symlink(l.Workspace, link); err != nil {
		t.Fatal(err)
	}
	niwaFile(t, l, "workspace.stdout.txt", fixture.WorkspaceListOf(map[string]string{fixture.WorkspaceName: link}))
	return start(t, l, l.Path()), link
}

// A window that still has its workspace by the link gets the workspace's session
// over the feed, and what koto says of it, and its Refresh has niwa asked who
// started whom there.
func TestFeedOfAWorkspaceThroughALink(t *testing.T) {
	s, link := startLinked(t)
	cred := s.exchange(t)
	id := s.taskID(t, cred)
	r := s.feed(t, cred, window(link, ""))
	r.until("the session, its needs and the lineage", func(feedLineOf) bool {
		var needs store.Needs
		if b := r.put["needs/"+id]; b != nil {
			if err := json.Unmarshal(b, &needs); err != nil {
				t.Fatal(err)
			}
		}
		return r.put["session/"+id] != nil && needs.Status == pagedata.NeedsOK && r.put["lineage/"+s.l.Workspace] != nil
	})
	if root := r.session(id).WorkspaceRoot; root != s.l.Workspace {
		t.Errorf("the feed's session is in %s, want %s", root, s.l.Workspace)
	}

	lineages := func() int {
		runs, err := s.l.NiwaRuns()
		if err != nil {
			t.Fatal(err)
		}
		return runs["lineage"]
	}
	before, pressed := lineages(), time.Now()
	if before == 0 {
		t.Fatal("no lineage run is recorded")
	}
	body := `{"workspace":` + strconv.Quote(link) + `}`
	// Pressed until it shows, since a press during a run is answered by that run.
	waitFor(t, "the lineage read again", pressed, 10*time.Second, func() bool {
		if status, answer := do(t, "POST", s.base+"api/refresh", body, map[string]string{guard.CredentialHeader: cred, "Origin": s.origin}); status != 204 {
			t.Fatalf("a refresh got %d %s", status, answer)
		}
		return lineages() > before
	})
}

// The page finds a workspace's sessions by its folder, so the workspace and
// its session have to come with the same one. The presence word and a start go
// by it too.
func TestWorkspaceThroughALinkHasItsSessions(t *testing.T) {
	s, _ := startLinked(t)
	cred := s.exchange(t)
	ws, list := s.workspaces(t, cred).Workspaces, s.list(t, cred)
	if len(ws) != 1 || len(list.Tasks) != 1 {
		t.Fatalf("bunki lists the workspaces %+v and the sessions %+v, want one of each", ws, list.Tasks)
	}
	root := ws[0].Root
	if list.Tasks[0].WorkspaceRoot != root {
		t.Fatalf("the workspace registered through a symbolic link is given as %s and its session's as %s, so its window shows no session",
			root, list.Tasks[0].WorkspaceRoot)
	}
	if root != s.l.Workspace {
		t.Errorf("the workspace is given as %s, want the folder %s", root, s.l.Workspace)
	}
	word := `{"workspace":` + strconv.Quote(root) + `,"task":` + strconv.Quote(list.Tasks[0].ID) + `,"state":"present"}`
	if status, body := do(t, "POST", s.base+"api/presence", word, map[string]string{guard.CredentialHeader: cred, "Origin": s.origin}); status != 200 {
		t.Errorf("the presence word is answered %d %s, want it taken", status, body)
	}
	if res := s.start(t, cred, startBody(t, root, "plain", "fix the login", "")); res.Result != "started" {
		t.Errorf("start = %+v, want started", res)
	}
	if calls := dispatchCalls(t, s.l); len(calls) != 1 || calls[0].Dir != s.l.Workspace {
		t.Errorf("niwa's starts are %+v, want one from %s", calls, s.l.Workspace)
	}
}

// A workspace made in a folder typed through a link keeps its make's record
// under the folder as typed, and niwa lists it by one spelling or the other.
// Either way it's one workspace, under the folder the link leads to: the row
// carries the record, and a start with the row's folder is taken.
func TestMakeThroughALinkIsOneWorkspace(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	parent, link := filepath.Join(l.Root, "made"), filepath.Join(l.Root, "made-link")
	folder, typed := filepath.Join(parent, fixture.MakeWorkspaceName), filepath.Join(link, fixture.MakeWorkspaceName)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(parent, link); err != nil {
		t.Fatal(err)
	}
	s, _ := startIn(t, l, l.NiwaDir, filepath.Join(t.TempDir(), "data"))
	cred := s.exchange(t)
	id := makeNotFinished(t, l, s, cred, typed)
	if k := keptOf(t, s.makes(t, cred), id); k.Folder != typed {
		t.Fatalf("the make's record has the folder %s, want it as typed, %s", k.Folder, typed)
	}

	// made is the one row niwa's list gives the new workspace.
	made := func() api.WorkspaceRow {
		t.Helper()
		var rows []api.WorkspaceRow
		all := s.workspaces(t, cred).Workspaces
		for _, row := range all {
			if row.Name == fixture.MakeWorkspaceName {
				rows = append(rows, row)
			}
		}
		if len(rows) != 1 {
			t.Fatalf("bunki gives %+v, want the made workspace once", all)
		}
		return rows[0]
	}
	listAs := func(root string) {
		t.Helper()
		niwaFile(t, l, "workspace.stdout.txt", fixture.WorkspaceListOf(map[string]string{
			fixture.WorkspaceName: l.Workspace, fixture.MakeWorkspaceName: root,
		}))
	}
	spellings := []string{folder, typed}
	for _, root := range spellings {
		listAs(root)
		if row := made(); row.Root != folder || row.MakeID != id || !row.NotFinished {
			t.Errorf("listed as %s, the made workspace is %+v, want it not finished, with its record, at %s", root, row, folder)
		}
	}

	if status, res, raw := s.dismiss(t, cred, id); status != 200 || res.Result != "dismissed" {
		t.Fatalf("dismiss = %d %s, want dismissed", status, raw)
	}
	for i, root := range spellings {
		listAs(root)
		if res := s.start(t, cred, startBody(t, made().Root, "plain", "add a readme", "")); res.Result != "started" {
			t.Errorf("listed as %s, a start in the made workspace = %+v, want started", root, res)
		}
		if calls := dispatchCalls(t, l); len(calls) != i+1 || calls[i].Dir != folder {
			t.Errorf("listed as %s, niwa's starts are %+v, want %d, the last from %s", root, calls, i+1, folder)
		}
	}
}

// A window saved under the link is sent to the folder, on the first thing it
// does: load its address, before anything has asked for the workspaces.
func TestWindowSavedUnderALinkIsSentToTheFolder(t *testing.T) {
	s, link := startLinked(t)
	saved := url.Values{"workspace": {link}, "other": {"a b&c"}}
	req, err := http.NewRequest("GET", s.base+"?"+saved.Encode(), nil)
	if err != nil {
		t.Fatal(err)
	}
	// The transport alone follows no redirect.
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	to, err := resp.Location()
	if resp.StatusCode != http.StatusTemporaryRedirect || err != nil {
		t.Fatalf("a window saved under the link is answered %d, %v, want sent on", resp.StatusCode, err)
	}
	checkSecurityHeaders(t, resp, false)
	// A browser keeps the start code after the # only when the address it's
	// sent to has none of its own.
	if to.Scheme+"://"+to.Host != s.origin || to.Path != "/" || to.Fragment != "" || resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("it's sent to %s, cached as %q, want this page, with nothing after a # and not kept", to, resp.Header.Get("Cache-Control"))
	}
	if q := to.Query(); q.Get("workspace") != s.l.Workspace || q.Get("other") != "a b&c" || len(q) != 2 {
		t.Errorf("it's sent to %q, want the folder %s and the rest as it was", q, s.l.Workspace)
	}
	unlisted := filepath.Join(s.l.Root, "unlisted")
	if err := os.Symlink(s.l.Workspace, unlisted); err != nil {
		t.Fatal(err)
	}
	for what, address := range map[string]string{
		"the page there":           to.String(),
		"no workspace":             s.base,
		"a link niwa doesn't list": s.base + "?workspace=" + url.QueryEscape(unlisted),
	} {
		if resp, _ := fetch(t, "GET", address, nil); resp.StatusCode != http.StatusOK || resp.Request.URL.String() != address {
			t.Errorf("%s is answered %d at %s, want the page where it was asked for", what, resp.StatusCode, resp.Request.URL)
		}
	}
}

// bunki-core started on a link keeps the workspace once the link can't be
// followed any more: its session while niwa lists it, and the reason the
// session isn't listed while niwa can't follow the link either.
func TestNamedLinkBreaksWhileBunkiRuns(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(l.Root, "link")
	if err := os.Symlink(l.Workspace, link); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(l.Workspace, ".niwa"), 0o700); err != nil {
		t.Fatal(err)
	}
	s, _ := startIn(t, l, l.NiwaDir, filepath.Join(t.TempDir(), "data"), "--workspace-root", link)
	cred := s.exchange(t)
	check := func(when string, sessions int, unread bool) {
		t.Helper()
		list := s.list(t, cred)
		if len(list.Tasks) != sessions || sessions > 0 && list.Tasks[0].WorkspaceRoot != l.Workspace {
			t.Errorf("%s bunki lists %+v, want %d in %s", when, list.Tasks, sessions, l.Workspace)
		}
		if named := len(list.Problems) == 1 && list.Problems[0].Subject == l.Workspace; named != unread || !unread && len(list.Problems) > 0 {
			t.Errorf("%s the problems are %+v, want one on the folder alone: %v", when, list.Problems, unread)
		}
	}
	leads := func(to string) {
		t.Helper()
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, link); err != nil {
			t.Fatal(err)
		}
	}
	check("with the link followed", 1, false)
	// A link to itself can't be followed.
	leads(link)
	check("with the link out of reach", 1, true)

	// This answer goes before the fixture's own.
	sessions := filepath.Join(l.NiwaDir, "sessions.stdout.txt")
	unread := `{"schema":"niwa.session.list/v1","workspaces":[{"root":` + strconv.Quote(link) + `,"state":"root-unreadable"}],"sessions":[]}`
	if err := os.WriteFile(sessions, []byte(unread), 0o600); err != nil {
		t.Fatal(err)
	}
	check("with niwa kept out too", 0, true)
	leads(l.Workspace)
	if err := os.Remove(sessions); err != nil {
		t.Fatal(err)
	}
	check("with the link followed again", 1, false)
}
