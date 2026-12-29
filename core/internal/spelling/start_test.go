package spelling_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/spelling"
)

// These tests are here and not beside the routes they test, since only this
// package's tests can hold back a Settler's look at the disk.

const addr = "127.0.0.1:7471"

// linkedNiwa is a fake niwa that lists one workspace, registered through link,
// which is settled as niwarun.Workspaces does it. It keeps the folders it
// started sessions in. When they're set, earlier is what happens while niwa is
// being asked, and later what happens between its answer and the caller having it.
type linkedNiwa struct {
	folders        *spelling.Settler
	link           string
	earlier, later func()
	dirs           []string
}

func (n *linkedNiwa) Workspaces(context.Context) ([]niwarun.Workspace, error) {
	reading := n.folders.Read()
	defer reading.End()
	if n.earlier != nil {
		n.earlier()
	}
	found := []niwarun.Workspace{{Name: "w", Root: reading.Listed([]string{n.link})[0].Folder}}
	if n.later != nil {
		n.later()
	}
	return found, nil
}

func (n *linkedNiwa) Dispatch(_ context.Context, dir string, _ niwarun.DispatchRequest) niwarun.StartAnswer {
	n.dirs = append(n.dirs, dir)
	return niwarun.StartAnswer{Answer: niwarun.Answer{Outcome: niwarun.Started, ID: "d1"}}
}

// window is a page's side of a server: what it asks, it asks signed in.
type window struct {
	t    *testing.T
	h    http.Handler
	cred string
}

func open(t *testing.T, niwa *linkedNiwa) window {
	t.Helper()
	g, err := guard.New(addr)
	if err != nil {
		t.Fatal(err)
	}
	_, code, _ := strings.Cut(g.Link(), "#")
	cred, ok := g.Exchange(code)
	if !ok {
		t.Fatal("the start code wasn't accepted")
	}
	srv := api.New(g, nil, nil, nil, nil, fstest.MapFS{})
	srv.SetStarting(api.Starting{Niwa: niwa, Version: niwarun.VersionReady})
	srv.SetFolders(niwa.folders)
	return window{t, srv.Handler(), cred}
}

func (w window) ask(method, path, body string, into any) {
	w.t.Helper()
	req := httptest.NewRequest(method, "http://"+addr+path, strings.NewReader(body))
	req.Header.Set(guard.CredentialHeader, w.cred)
	req.Header.Set("Origin", "http://"+addr)
	rec := httptest.NewRecorder()
	w.h.ServeHTTP(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), into); rec.Code != http.StatusOK || err != nil {
		w.t.Fatalf("%s %s = %d %s", method, path, rec.Code, rec.Body.String())
	}
}

// listed is how the page is given the one workspace.
func (w window) listed() string {
	w.t.Helper()
	var doc api.Workspaces
	w.ask("GET", "/api/workspaces", "", &doc)
	if len(doc.Workspaces) != 1 {
		w.t.Fatalf("workspaces = %+v, want one", doc)
	}
	return doc.Workspaces[0].Root
}

func (w window) start(workspace string) api.StartResult {
	w.t.Helper()
	var res api.StartResult
	w.ask("POST", "/api/tasks", `{"workspace":`+strconv.Quote(workspace)+`,"run_as":"plain","text":"fix it"}`, &res)
	return res
}

// linkedFolder makes a folder and a link to it, and returns both, the folder
// with every link in it resolved.
func linkedFolder(t *testing.T) (folder, link string) {
	t.Helper()
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link = filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(folder, link); err != nil {
		t.Fatal(err)
	}
	return folder, link
}

// A disk that doesn't answer the first look at a link leaves its workspace
// listed by the link. A form opened then still names it that way once bunki
// knows the folder, and its start is taken, in the folder.
func TestStartNamesTheWorkspaceByItsLink(t *testing.T) {
	folder, link := linkedFolder(t)
	synctest.Test(t, func(t *testing.T) {
		folders, answers := spelling.New(), make(chan struct{})
		folders.SlowLooks(answers)
		niwa := &linkedNiwa{folders: folders, link: link}
		w := open(t, niwa)

		chosen := w.listed()
		if chosen != link {
			t.Fatalf("while the disk doesn't answer, the workspace is given as %s, want the link %s", chosen, link)
		}
		close(answers)
		synctest.Wait()
		if now := w.listed(); now != folder {
			t.Fatalf("once the disk answers, the workspace is given as %s, want the folder %s", now, folder)
		}

		if res := w.start(chosen); res.Result != "started" {
			t.Errorf("a start in %s = %+v, want started", chosen, res)
		}
		// A path niwa doesn't list is refused, a link or not. That holds for a
		// link of somebody's own to the listed folder too: bunki doesn't look
		// where a path only the request names leads.
		other, own := link+"-other", link+"-own"
		for at, to := range map[string]string{other: filepath.Dir(link), own: folder} {
			if err := os.Symlink(to, at); err != nil {
				t.Fatal(err)
			}
		}
		for _, unlisted := range []string{other, own, filepath.Dir(link)} {
			if res := w.start(unlisted); res.Result != "refused" || res.Sentence != api.WorkspaceGoneSentence {
				t.Errorf("a start in %s, which niwa doesn't list, = %+v, want refused", unlisted, res)
			}
		}
		if !slices.Equal(niwa.dirs, []string{folder}) {
			t.Errorf("niwa started sessions in %q, want one in %s", niwa.dirs, folder)
		}
	})
}

// The disk may answer just after a start's own list gave up on it, and another
// window's list, begun later, learn the folder before the start compares. The
// start's own list still names the workspace by its link, and the page may have
// either spelling. niwa is run from the folder all the same.
func TestStartWhileAnotherListLearnsTheFolder(t *testing.T) {
	folder, link := linkedFolder(t)
	for _, c := range []struct{ what, sent string }{{"the link", link}, {"the folder", folder}} {
		t.Run(c.what, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				folders, answers := spelling.New(), make(chan struct{})
				folders.SlowLooks(answers)
				niwa := &linkedNiwa{folders: folders, link: link}
				niwa.later = func() {
					close(answers)
					synctest.Wait()
					other := folders.Read()
					defer other.End()
					if got := other.Listed([]string{link})[0].Folder; got != folder {
						t.Fatalf("the other window's list names the workspace by %s, want the folder %s", got, folder)
					}
				}
				if res := open(t, niwa).start(c.sent); res.Result != "started" || !slices.Equal(niwa.dirs, []string{folder}) {
					t.Errorf("a start in %s = %+v, in %q, want one started in %s", c.sent, res, niwa.dirs, folder)
				}
			})
		})
	}
}

// Another window's list may also be begun after the start's and end before it,
// while the disk still doesn't answer. If the disk answers then, the start's own
// list names the folder, and the newer list was given the link.
func TestStartWhileAnotherListMissesTheFolder(t *testing.T) {
	folder, link := linkedFolder(t)
	for _, c := range []struct{ what, sent string }{{"the link", link}, {"the folder", folder}} {
		t.Run(c.what, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				folders, answers := spelling.New(), make(chan struct{})
				folders.SlowLooks(answers)
				niwa := &linkedNiwa{folders: folders, link: link}
				niwa.earlier = func() {
					other := folders.Read()
					defer other.End()
					if got := other.Listed([]string{link})[0].Folder; got != link {
						t.Fatalf("the other window's list names the workspace by %s, want the link %s", got, link)
					}
					close(answers)
					synctest.Wait()
				}
				if res := open(t, niwa).start(c.sent); res.Result != "started" || !slices.Equal(niwa.dirs, []string{folder}) {
					t.Errorf("a start in %s = %+v, in %q, want one started in %s", c.sent, res, niwa.dirs, folder)
				}
			})
		})
	}
}

// A window's address is asked for with the link too. It's sent on to the folder
// as soon as the disk has answered, with no newer list.
func TestAPageAskedForByALinkLearnedAfterTheList(t *testing.T) {
	folder, link := linkedFolder(t)
	synctest.Test(t, func(t *testing.T) {
		folders, answers := spelling.New(), make(chan struct{})
		folders.SlowLooks(answers)
		w := open(t, &linkedNiwa{folders: folders, link: link})
		w.listed()
		close(answers)
		synctest.Wait()

		rec := httptest.NewRecorder()
		w.h.ServeHTTP(rec, httptest.NewRequest("GET", "http://"+addr+"/?workspace="+url.QueryEscape(link), nil))
		if got, want := rec.Header().Get("Location"), "/?workspace="+url.QueryEscape(folder); rec.Code != http.StatusTemporaryRedirect || got != want {
			t.Errorf("the page by the link = %d, sent on to %q, want 307 and %q", rec.Code, got, want)
		}
	})
}
