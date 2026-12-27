package api

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/makes"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// TestMakeForm posts each of the form's refused cases and checks the field,
// the line for a repository line, and the sentence, with no Go error text
// and nothing started or listed.
func TestMakeForm(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "plain")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, "acme")
	repos := []string{"https://example.test/api.git"}
	twentyOne := make([]string, 21)
	for i := range twentyOne {
		twentyOne[i] = "https://example.test/r.git"
	}
	line := func(i int) *int { return &i }
	for _, c := range []struct {
		what     string
		name     string
		folder   string
		repos    []string
		field    string
		line     *int
		sentence string
	}{
		{"empty name", "", folder, repos, FieldName, nil, refusal.FieldNameEmpty},
		{"name with a space", "my ws", folder, repos, FieldName, nil, refusal.FieldNameRule},
		{"name starting with a dot", ".x", folder, repos, FieldName, nil, refusal.FieldNameRule},
		{"name .git", ".git", folder, repos, FieldName, nil, refusal.FieldNameRule},
		{"name .niwa", ".niwa", folder, repos, FieldName, nil, refusal.FieldNameRule},
		{"name starting with -", "-x", folder, repos, FieldName, nil, refusal.FieldNameRule},
		{"no repository lines", "acme", folder, nil, FieldRepos, nil, refusal.FieldRepoCount},
		{"21 repository lines", "acme", folder, twentyOne, FieldRepos, nil, refusal.FieldRepoCount},
		{"an empty line", "acme", folder, []string{"https://example.test/api.git", ""}, FieldRepos, line(1), refusal.FieldRepoLine},
		{"a line starting with -", "acme", folder, []string{"--upload-pack=x"}, FieldRepos, line(0), refusal.FieldRepoLine},
		{"a line with a control character", "acme", folder, []string{"a", "https://example.test/\x01.git"}, FieldRepos, line(1), refusal.FieldRepoLine},
		{"a relative folder", "acme", "acme", repos, FieldFolder, nil, refusal.FieldFolderAbs},
		{"an empty folder", "acme", "", repos, FieldFolder, nil, refusal.FieldFolderAbs},
		{"a missing parent", "acme", filepath.Join(dir, "missing", "acme"), repos, FieldFolder, nil, refusal.FieldFolderNoParent},
		{"a parent that's a file", "acme", filepath.Join(file, "acme"), repos, FieldFolder, nil, refusal.FieldFolderNoParent},
	} {
		t.Run(c.what, func(t *testing.T) {
			st := &starter{}
			srv := startServer(st, niwarun.VersionReady)
			m := &maker{}
			srv.SetMakes(m)
			body, _ := json.Marshal(map[string]any{"name": c.name, "folder": c.folder, "repos": c.repos})
			rec := postMake(t, srv, string(body))
			var got FieldRefusal
			if err := json.Unmarshal(rec.Body.Bytes(), &got); rec.Code != 400 || err != nil {
				t.Fatalf("make = %d %s, want 400", rec.Code, rec.Body.String())
			}
			if got.Reason != "bad-request" || got.Field != c.field || got.Sentence != c.sentence {
				t.Errorf("make = %s, want field %q with %q", rec.Body.String(), c.field, c.sentence)
			}
			if (got.Line == nil) != (c.line == nil) || got.Line != nil && *got.Line != *c.line {
				t.Errorf("make = %s, want line %v", rec.Body.String(), c.line)
			}
			if strings.Contains(rec.Body.String(), "detail") {
				t.Errorf("make = %s, carries a detail", rec.Body.String())
			}
			if len(m.reqs) != 0 || st.listings != 0 {
				t.Errorf("%d makes started, niwa listed %d times; want none", len(m.reqs), st.listings)
			}
			if _, err := os.Stat(filepath.Join(dir, "missing")); err == nil {
				t.Errorf("bunki made the missing parent")
			}
		})
	}
}

// parentStage is a server whose niwa lists workspaces in folders under base,
// and whose home folder is parentHome. Its workspace list, which the default
// folder never comes from, names one in another folder.
type parentStage struct {
	*Server
	base string
	src  *heldListing
	niwa *starter
}

// heldListing is a listing that, with gate set, signals on entered and waits for
// gate to close before it answers. gate is set before anything is asked.
type heldListing struct {
	listing
	entered chan struct{}
	gate    chan struct{}
}

func (h *heldListing) Sessions(ctx context.Context, roots tasks.Roots) tasks.SourceResult {
	res := h.listing.Sessions(ctx, roots)
	if h.gate != nil {
		h.entered <- struct{}{}
		<-h.gate
	}
	return res
}

const parentHome = "/home/u"

func newParentStage(t *testing.T, version niwarun.Version, m Maker) *parentStage {
	t.Helper()
	s := &parentStage{base: t.TempDir(), src: &heldListing{entered: make(chan struct{}, 10)}}
	for _, dir := range []string{"a", "b", "B", "m", "z", "unasked"} {
		// Two of them are one folder where case doesn't tell names apart.
		if err := os.MkdirAll(filepath.Join(s.base, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(s.base, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s.niwa = &starter{workspaces: []niwarun.Workspace{{Name: "x", Root: filepath.Join(s.base, "unasked", "x")}}}
	s.Server = testServer(nil, s.src, &conversations{}, nil)
	s.SetStarting(Starting{Niwa: s.niwa, Version: version, Home: parentHome})
	if m != nil {
		s.SetMakes(m)
	}
	return s
}

// name has niwa list the workspaces from now on, each "<folder>/<name>" under
// base, with its state after a space unless that's ok.
func (s *parentStage) name(workspaces ...string) {
	var out []tasks.Workspace
	for _, w := range workspaces {
		root, state, _ := strings.Cut(w, " ")
		if state == "" {
			state = tasks.WorkspaceOK
		}
		out = append(out, tasks.Workspace{Root: filepath.Join(s.base, root), State: state})
	}
	s.src.name(out...)
}

// list has niwa list anew.
func (s *parentStage) list() { <-serve(context.Background(), s.Handler(), "/api/tasks") }

// parent is the default folder, as "<folder>" when it's under base.
func (s *parentStage) parent(t *testing.T) string {
	t.Helper()
	return s.parentIn(t, get(t, s.Handler(), "GET", "/api/makes", nil))
}

// parentIn is the default folder an answer gives, as parent has it.
func (s *parentStage) parentIn(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var doc Makes
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); rec.Code != 200 || err != nil {
		t.Fatalf("makes = %d %s", rec.Code, rec.Body.String())
	}
	return strings.TrimPrefix(doc.DefaultParent, s.base+string(filepath.Separator))
}

// The default folder comes from the workspaces of niwa's last session listing.
// Reading it has niwa list only when nothing has yet.
func TestDefaultParent(t *testing.T) {
	for _, c := range []struct {
		what  string
		found []string
		want  string
	}{
		{"a majority parent", []string{"a/x", "b/y", "b/z", "m/q"}, "b"},
		{"a tie, by byte order", []string{"z/x", "m/y", "z/w", "m/v"}, "m"},
		{"a tie, upper case first", []string{"b/x", "B/y"}, "B"},
		{"no workspaces", nil, parentHome},
		{"folders that are no workspace", []string{"a/x", "b/y root-missing", "b/z not-a-workspace"}, "a"},
		{"workspaces whose sessions can't be read", []string{"a/x", "b/y sessions-unreadable", "b/z sessions-unreadable"}, "b"},
		{"a parent that's gone", []string{"a/x", "gone/y", "gone/z"}, "a"},
		{"a parent that's a file", []string{"a/x", "file/y", "file/z"}, "a"},
		{"only a parent that's gone", []string{"gone/y"}, parentHome},
	} {
		t.Run(c.what, func(t *testing.T) {
			s := newParentStage(t, niwarun.VersionReady, nil)
			s.name(c.found...)
			for range 2 {
				if got := s.parent(t); got != c.want {
					t.Errorf("the default folder is %q, want %q", got, c.want)
				}
			}
			s.src.fail(true)
			s.list()
			if got := s.parent(t); got != c.want {
				t.Errorf("after a listing that failed the default folder is %q, want %q still", got, c.want)
			}
			if n := s.src.count(); n != 2 || s.niwa.listings != 0 {
				t.Errorf("niwa listed sessions %d times and workspaces %d times, want 2 and none", n, s.niwa.listings)
			}
		})
	}

	for _, version := range []niwarun.Version{niwarun.VersionTooOld, niwarun.VersionMissing} {
		s := newParentStage(t, version, nil)
		s.name("b/y")
		if got := s.parent(t); got != parentHome || s.src.count() != 0 {
			t.Errorf("with niwa %s the default folder is %q after %d listings, want the home folder after none", version, got, s.src.count())
		}
		s.list()
		if got := s.parent(t); got != parentHome {
			t.Errorf("with niwa %s the default folder is %q, want the home folder", version, got)
		}
	}
}

// The form asks for the default folder once, so a request made before the first
// listing has ended waits for it, without another. One that ends first writes
// nothing and leaves nothing behind.
func TestDefaultParentWaitsForTheFirstListing(t *testing.T) {
	s := newParentStage(t, niwarun.VersionReady, nil)
	s.name("a/x", "b/y", "b/z")
	s.src.gate = make(chan struct{})
	release := sync.OnceFunc(func() { close(s.src.gate) })
	defer release()
	asked := serve(context.Background(), s.Handler(), "/api/makes")
	<-s.src.entered

	gone, leave := context.WithCancel(context.Background())
	left := serve(gone, s.Handler(), "/api/makes")
	leave()
	select {
	case rec := <-left:
		if rec.Body.Len() != 0 {
			t.Errorf("a request that ended first was answered %s", rec.Body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a request that ended is still waiting")
	}
	if !s.parentMu.TryLock() {
		t.Fatal("the default folder's lock is held while niwa is waited for")
	}
	if s.Server.parent != "" {
		t.Errorf("a request that ended first left %q as the default folder", s.Server.parent)
	}
	s.parentMu.Unlock()
	select {
	case rec := <-asked:
		t.Fatalf("answered %s before the first listing ended", rec.Body)
	case <-time.After(50 * time.Millisecond):
	}

	release()
	if got := s.parentIn(t, <-asked); got != "b" {
		t.Errorf("the default folder is %q, want b, which the first listing gives", got)
	}
	if n := s.src.count(); n != 1 || s.niwa.listings != 0 {
		t.Errorf("niwa listed sessions %d times and workspaces %d times, want 1 and none", n, s.niwa.listings)
	}
}

// A first listing that fails leaves the home folder, at once from then on,
// until one works.
func TestDefaultParentAfterAFailedFirstListing(t *testing.T) {
	s := newParentStage(t, niwarun.VersionReady, nil)
	s.name("b/y")
	s.src.fail(true)
	for range 2 {
		if got := s.parent(t); got != parentHome {
			t.Errorf("with the first listing failed the default folder is %q, want the home folder", got)
		}
	}
	if n := s.src.count(); n != 1 {
		t.Errorf("niwa listed sessions %d times, want 1", n)
	}
	s.src.fail(false)
	s.list()
	if got := s.parent(t); got != "b" {
		t.Errorf("after a listing that worked the default folder is %q, want b", got)
	}
}

// A look at a folder that doesn't come back holds up nobody else, and that
// folder isn't offered. When it comes back after a run has begun, the folder
// the form was told meanwhile stays.
func TestDefaultParentWithAFolderThatDoesntAnswer(t *testing.T) {
	for _, late := range []bool{false, true} {
		m := &maker{}
		s := newParentStage(t, niwarun.VersionReady, m)
		s.name("b/x")
		if got := s.parent(t); got != "b" {
			t.Fatalf("the default folder is %q, want b", got)
		}
		hung, looking := make(chan struct{}), make(chan struct{}, 10)
		release := sync.OnceFunc(func() { close(hung) })
		defer release()
		s.lookAt = func(path string) (fs.FileInfo, error) {
			if filepath.Base(path) == "a" {
				looking <- struct{}{}
				<-hung
			}
			return os.Stat(path)
		}
		s.name("a/x", "a/y", "b/x")
		s.list()
		older := serve(context.Background(), s.Handler(), "/api/makes")
		<-looking

		m.state = makes.State{Current: &makes.Run{ID: "id1"}}
		running := serve(context.Background(), s.Handler(), "/api/makes")
		select {
		case rec := <-running:
			if got := s.parentIn(t, rec); got != "b" {
				t.Errorf("while a run is live the default folder is %q, want b still", got)
			}
		case <-time.After(parentWait / 2):
			t.Fatal("a run's poll waits for a folder that doesn't answer")
		}
		if late {
			release()
		}
		if got := s.parentIn(t, <-older); got != "b" {
			t.Errorf("the request that looked at the folder was told %q, want b", got)
		}
		if got := s.parent(t); got != "b" {
			t.Errorf("the default folder became %q under the form, want b", got)
		}

		// With no run to keep the folder as it was, the look alone decides.
		m.state = makes.State{}
		want := "b"
		if late {
			want = "a"
		}
		if got := s.parent(t); got != want {
			t.Errorf("once the run ended, with the folder answering: %v, the default folder is %q, want %q", late, got, want)
		}
	}
}

// niwa keeps a workspace under the path it was registered by, and lists its
// sessions under the one that leads to. The page knows the second, so that one
// takes presence words, and the default folder is the one it's in.
func TestAWorkspaceBehindALink(t *testing.T) {
	for _, c := range []struct{ what, link, to, registered string }{
		{"the workspace is a link", "links/ws", "real/ws", "links/ws"},
		{"the folder it's in is a link", "linked", "real", "linked/ws"},
	} {
		t.Run(c.what, func(t *testing.T) {
			base, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			for _, dir := range []string{"real/ws/.niwa", "links"} {
				if err := os.MkdirAll(filepath.Join(base, dir), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(filepath.Join(base, c.to), filepath.Join(base, c.link)); err != nil {
				t.Fatal(err)
			}
			registered := filepath.Join(base, c.registered)
			root, err := filepath.EvalSymlinks(registered)
			if err != nil || root == registered {
				t.Fatalf("%s leads to %q, %v", registered, root, err)
			}

			srv := testServer([]string{registered}, &listing{sessions: []tasks.Session{session(root, "d1", "s1")}}, &conversations{}, nil)
			srv.SetStarting(Starting{
				Niwa:    &starter{workspaces: []niwarun.Workspace{{Name: "ws", Root: registered}}},
				Version: niwarun.VersionReady, Home: parentHome,
			})
			table := &presenceTable{answer: "held"}
			srv.SetPresence(table)
			var doc Makes
			rec := get(t, srv.Handler(), "GET", "/api/makes", nil)
			if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || doc.DefaultParent != filepath.Join(base, "real") {
				t.Errorf("the default folder is %q, %v, want the one the link leads to", doc.DefaultParent, err)
			}
			wantPresence(t, srv, "a word with the path niwa lists", presentIn(root, "d1"), 200, "held")
			wantPresence(t, srv, "a word with the link's path", presentIn(registered, "d1"), 404, reasonNoWorkspace)
			if got := table.recorded(); len(got) != 1 || got[0] != root+"|d1|present" {
				t.Errorf("recorded %q, want the first word alone", got)
			}
		})
	}
}

// While a run is live the default folder stays what it was, whatever niwa lists
// meanwhile.
func TestDefaultParentWhileRunning(t *testing.T) {
	m := &maker{}
	s := newParentStage(t, niwarun.VersionReady, m)
	s.name("b/x")
	s.list()
	if got := s.parent(t); got != "b" {
		t.Fatalf("idle = %q, want b", got)
	}
	m.state = makes.State{Current: &makes.Run{ID: "id1"}}
	s.name("a/x")
	s.list()
	if got := s.parent(t); got != "b" {
		t.Fatalf("running = %q, want b still", got)
	}
	m.state = makes.State{}
	if got := s.parent(t); got != "a" {
		t.Fatalf("idle again = %q, want a, from the listing since", got)
	}
}

// endingMaker is a maker whose make ends when ended is set. asked counts how
// often its state was read.
type endingMaker struct {
	maker
	ended atomic.Bool
	asked atomic.Int64
}

func (m *endingMaker) State() makes.State {
	m.asked.Add(1)
	if !m.ended.Load() {
		return makes.State{}
	}
	return makes.State{Last: &makes.Last{ID: "id1", Kind: makes.KindMake, Result: "made"}}
}

// A workspace made a moment ago doesn't count towards the default folder until
// niwa has listed again, which the make's end sets off by itself.
func TestDefaultParentAfterAMake(t *testing.T) {
	m := &endingMaker{}
	s := newParentStage(t, niwarun.VersionReady, m)
	s.name("m/x")
	s.list()
	ctx, stop := context.WithCancel(context.Background())
	watching := make(chan struct{})
	go func() {
		defer close(watching)
		s.Watch(ctx)
	}()
	defer func() {
		stop()
		<-watching
	}()
	wait := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s didn't happen", what)
			}
		}
	}
	// The loop's first look only learns which make ended last, and may have niwa
	// list. By the third that listing is in, and nothing sets off another.
	before := m.asked.Load()
	wait("the loop's third look", func() bool { return m.asked.Load() >= before+3 })
	s.name("m/x", "b/made")
	if got := s.parent(t); got != "m" {
		t.Fatalf("before niwa has listed the new workspace the default folder is %q, want m still", got)
	}
	m.ended.Store(true)
	wait("the default folder's move to b", func() bool { return s.parent(t) == "b" })
}

// stuckMaker is a maker that answers its first State at once, and every later
// one, about a later make, once gate is closed.
type stuckMaker struct {
	maker
	gate  chan struct{}
	asked atomic.Int64
}

func (m *stuckMaker) State() makes.State {
	id := "id1"
	if m.asked.Add(1) > 1 {
		<-m.gate
		id = "id2"
	}
	return makes.State{Last: &makes.Last{ID: id, Kind: makes.KindMake, Result: "made"}}
}

// A make that holds up its state while it ends doesn't hold up the watch loop,
// which asks on every tick: it goes by the last answer, asks no second time,
// and hears of the make once the state comes.
func TestLastMadeDoesntWait(t *testing.T) {
	m := &stuckMaker{gate: make(chan struct{})}
	srv := startServer(&starter{}, niwarun.VersionReady)
	srv.SetMakes(m)
	release := sync.OnceFunc(func() { close(m.gate) })
	defer release()
	for end := time.Now().Add(10 * time.Second); srv.lastMade() != "id1 made"; {
		if time.Now().After(end) {
			t.Fatal("the first make's end was never told")
		}
	}
	for range 3 {
		within(t, release, "the watch loop's look at the makes", func() {
			if got := srv.lastMade(); got != "id1 made" {
				t.Errorf("with the state held up, the last make is %q, want the one before", got)
			}
		})
	}
	if n := m.asked.Load(); n != 2 {
		t.Errorf("with the state held up, it was asked for %d times in all, want 2", n)
	}
	release()
	for end := time.Now().Add(10 * time.Second); srv.lastMade() != "id2 made"; {
		if time.Now().After(end) {
			t.Fatal("the later make's end was never told")
		}
	}
}
