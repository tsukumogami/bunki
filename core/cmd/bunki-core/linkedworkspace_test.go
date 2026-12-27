package main

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/guard"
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
	return start(t, l, l.NiwaDir), link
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

// bunki-core started on a link keeps the workspace's session once the link can't
// be followed any more.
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
	if list := s.list(t, cred); len(list.Tasks) != 1 {
		t.Fatalf("with the link followed bunki lists %+v, want one session", list.Tasks)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	// A link to itself can't be followed.
	if err := os.Symlink(link, link); err != nil {
		t.Fatal(err)
	}
	if list := s.list(t, cred); len(list.Tasks) != 1 || list.Tasks[0].WorkspaceRoot != l.Workspace {
		t.Errorf("with the link out of reach bunki lists %+v, want the session still, in %s", list.Tasks, l.Workspace)
	}
}
