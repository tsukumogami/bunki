package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// presenceTable records each word it's given and answers answer.
type presenceTable struct {
	mu     sync.Mutex
	words  []string
	answer string
	// holds names the "<workspace>|<task>" pairs Holds answers true for.
	holds map[string]bool
}

func (p *presenceTable) Holds(workspace, task string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.holds[workspace+"|"+task]
}

func (p *presenceTable) Record(workspace, task, state string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.words = append(p.words, workspace+"|"+task+"|"+state)
	return p.answer
}

func (p *presenceTable) recorded() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.words...)
}

// presentIn is the page's word that the owner is in task of workspace.
func presentIn(workspace, task string) string {
	return `{"workspace":"` + workspace + `","task":"` + task + `","state":"present"}`
}

// presenceServer is a server that has listed the one-session source, whose
// workspace is /ws, and a presence table answering held. It returns the
// listed task's id.
func presenceServer(t *testing.T) (*Server, *presenceTable, string) {
	t.Helper()
	srv := testServer(nil, &source{}, &conversations{}, nil)
	srv.SetStarting(Starting{Niwa: &starter{}, Version: niwarun.VersionReady})
	p := &presenceTable{answer: "held"}
	srv.SetPresence(p)
	found, ok := srv.Tasks(context.Background())
	if !ok || len(found) != 1 {
		t.Fatalf("the source listed %d tasks (%t), want one", len(found), ok)
	}
	return srv, p, found[0].Entry.ID
}

func postPresence(t *testing.T, srv *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	return send(t, srv.Handler(), "POST", "/api/presence", body, map[string]string{"Origin": "http://" + addr})
}

func TestPresenceRecordsTheWordAndAnswersTheLease(t *testing.T) {
	srv, p, id := presenceServer(t)
	for _, c := range []struct{ body, word string }{
		{`{"workspace":"/ws","task":"` + id + `","state":"present"}`, "/ws|" + id + "|present"},
		{`{"workspace":"/ws","task":"` + id + `","state":"away"}`, "/ws|" + id + "|away"},
		{`{"workspace":"/ws","task":"` + id + `","state":"left"}`, "/ws|" + id + "|left"},
		{`{"workspace":"/ws","task":null,"state":"left"}`, "/ws||left"},
		{`{"workspace":"/ws","state":"away"}`, "/ws||away"},
	} {
		rec := postPresence(t, srv, c.body)
		var doc map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); rec.Code != 200 || err != nil || doc["lease"] != "held" || len(doc) != 1 {
			t.Fatalf("%s answered %d %s, want 200 {\"lease\":\"held\"}", c.body, rec.Code, rec.Body.String())
		}
		if got := p.recorded(); got[len(got)-1] != c.word {
			t.Fatalf("%s recorded %q, want %q last", c.body, got, c.word)
		}
	}
}

func TestPresenceRefusesBadOrUnlistedWordsWithoutRecording(t *testing.T) {
	srv, p, id := presenceServer(t)
	for _, c := range []struct {
		body   string
		code   int
		reason string
	}{
		{`{"workspace":"/ws","task":null,"state":"present"}`, 400, "bad-request"},
		{`{"workspace":"/ws","state":"present"}`, 400, "bad-request"},
		{`{"workspace":"/ws","task":"","state":"present"}`, 400, "bad-request"},
		{`{"workspace":"/ws","task":"` + id + `","state":"here"}`, 400, "bad-request"},
		{`{"workspace":"ws","task":"` + id + `","state":"present"}`, 400, "bad-request"},
		{`{"workspace":"/ws","task":"` + id + `","state":"present"`, 400, "bad-request"},
		{`{"workspace":"/ws","task":"` + id + `","state":"present","pad":"` + strings.Repeat("x", maxPresenceBody) + `"}`, 400, "bad-request"},
		{`{"workspace":"/other","task":"` + id + `","state":"present"}`, 404, reasonNoWorkspace},
		{`{"workspace":"/ws/","task":"` + id + `","state":"present"}`, 404, reasonNoWorkspace},
		{`{"workspace":"/other","task":null,"state":"left"}`, 404, reasonNoWorkspace},
		{`{"workspace":"/ws","task":"no-such-task","state":"present"}`, 404, reasonNoTask},
	} {
		rec := postPresence(t, srv, c.body)
		var doc map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); rec.Code != c.code || err != nil || doc["reason"] != c.reason {
			t.Errorf("%.80s answered %d %s, want %d %s", c.body, rec.Code, rec.Body.String(), c.code, c.reason)
		}
	}
	if got := p.recorded(); len(got) != 0 {
		t.Fatalf("refused words were recorded: %q", got)
	}
}

func TestPresenceIsGuardedAndUnavailableWithoutATable(t *testing.T) {
	srv, p, id := presenceServer(t)
	body := `{"workspace":"/ws","task":"` + id + `","state":"present"}`
	if rec := send(t, srv.Handler(), "POST", "/api/presence", body, nil); rec.Code != 403 {
		t.Fatalf("a word with no Origin answered %d, want 403", rec.Code)
	}
	if rec := send(t, srv.Handler(), "POST", "/api/presence", body, map[string]string{"Origin": "http://" + addr, "X-Bunki-Credential": ""}); rec.Code != 403 {
		t.Fatalf("a word with no credential answered %d, want 403", rec.Code)
	}
	if got := p.recorded(); len(got) != 0 {
		t.Fatalf("refused words were recorded: %q", got)
	}
	bare := testServer(nil, &source{}, &conversations{}, nil)
	bare.SetStarting(Starting{Niwa: &starter{workspaces: []niwarun.Workspace{{Name: "ws", Root: "/ws"}}}, Version: niwarun.VersionReady})
	if rec := postPresence(t, bare, body); rec.Code != 503 {
		t.Fatalf("a word with no presence table answered %d, want 503", rec.Code)
	}
}

// presenceOver is a server over src that has listed nothing yet.
func presenceOver(src tasks.TaskSource) (*Server, *presenceTable) {
	srv := testServer(nil, src, &conversations{}, nil)
	srv.SetStarting(Starting{Niwa: &starter{}, Version: niwarun.VersionReady})
	p := &presenceTable{answer: "held"}
	srv.SetPresence(p)
	return srv, p
}

func wantPresence(t *testing.T, srv *Server, what, body string, code int, reason string) {
	t.Helper()
	if rec := postPresence(t, srv, body); rec.Code != code || !strings.Contains(rec.Body.String(), reason) {
		t.Errorf("%s answered %d %s, want %d %s", what, rec.Code, rec.Body.String(), code, reason)
	}
}

// Until a listing has worked no workspace is known, so every word is refused as
// unreadable, and none has niwa run. One that fails later takes away nothing
// that's known, but a session bunki doesn't know can't be told from one that
// isn't there.
func TestPresenceAnswersUnreadableListings(t *testing.T) {
	src := &listing{sessions: []tasks.Session{session("/ws", "d1", "s1")}}
	srv, p := presenceOver(src)
	wantPresence(t, srv, "before any listing, a word", presentIn("/ws", "d1"), 503, reasonWorkspacesUnread)
	if n := src.count(); n != 0 {
		t.Errorf("the word had niwa list %d times, want none", n)
	}
	src.fail(true)
	srv.Tasks(context.Background())
	wantPresence(t, srv, "after a failed listing, a word", presentIn("/ws", "d1"), 503, reasonWorkspacesUnread)
	if got := p.recorded(); len(got) != 0 {
		t.Fatalf("a word was recorded: %q", got)
	}

	src.fail(false)
	<-serve(context.Background(), srv.Handler(), "/api/tasks")
	src.fail(true)
	<-serve(context.Background(), srv.Handler(), "/api/tasks")
	wantPresence(t, srv, "with the last listing failed, a word for a known session", presentIn("/ws", "d1"), 200, "held")
	wantPresence(t, srv, "with the last listing failed, a word for another", presentIn("/ws", "d9"), 503, reasonTasksUnread)
	wantPresence(t, srv, "with the last listing failed, a word for another in a workspace bunki doesn't know", presentIn("/made", "d9"), 503, reasonWorkspacesUnread)
	if got := p.recorded(); len(got) != 1 {
		t.Errorf("recorded %q, want the known session's word alone", got)
	}
}

// While niwa can't read a workspace, a word for a session bunki doesn't know
// is refused as unreadable, not as naming a workspace or a session that isn't
// there. A folder niwa couldn't open isn't among the workspaces bunki knows, so
// there it's the workspace nobody can speak for. Once every workspace is read,
// the word is refused as before.
func TestPresenceWithAWorkspaceUnread(t *testing.T) {
	for state, reason := range map[string]string{
		tasks.WorkspaceRootUnreadable:     reasonWorkspacesUnread,
		tasks.WorkspaceMidRefresh:         reasonWorkspacesUnread,
		tasks.WorkspaceSessionsUnreadable: reasonTasksUnread,
	} {
		t.Run(state, func(t *testing.T) {
			src := &listing{sessions: []tasks.Session{session("/ws", "d1", "s1")}}
			ws := tasks.Workspace{Root: "/ws", State: tasks.WorkspaceOK}
			src.name(ws, tasks.Workspace{Root: "/unread", State: state})
			srv, p := presenceOver(src)
			srv.Tasks(context.Background())
			wantPresence(t, srv, "a word for a session in the workspace", presentIn("/unread", "d9"), 503, reason)
			if got := p.recorded(); len(got) != 0 {
				t.Errorf("a refused word was recorded: %q", got)
			}
			wantPresence(t, srv, "a word for a known session elsewhere", presentIn("/ws", "d1"), 200, "held")
			src.name(ws, tasks.Workspace{Root: "/unread", State: tasks.WorkspaceOK})
			wantPresence(t, srv, "once it's read, the first word", presentIn("/unread", "d9"), 404, reasonNoTask)
		})
	}
}

// Only a workspace niwa vouches for takes a word, and only for a session of its
// own. One whose sessions niwa can't read is still a workspace, so a lease held
// there can be let go.
func TestPresenceChecksTheWorkspace(t *testing.T) {
	src := &listing{sessions: []tasks.Session{session("/ws", "d1", "s1")}}
	src.name(
		tasks.Workspace{Root: "/ws", State: tasks.WorkspaceOK},
		tasks.Workspace{Root: "/other", State: tasks.WorkspaceOK},
		tasks.Workspace{Root: "/missing", State: "root-missing"},
		tasks.Workspace{Root: "/not-one", State: "not-a-workspace"},
		tasks.Workspace{Root: "/locked", State: tasks.WorkspaceRootUnreadable},
		tasks.Workspace{Root: "/refreshing", State: tasks.WorkspaceMidRefresh},
		tasks.Workspace{Root: "/unread", State: tasks.WorkspaceSessionsUnreadable},
	)
	srv, p := presenceOver(src)
	p.holds = map[string]bool{"/unread|d7": true}
	srv.Tasks(context.Background())
	for _, root := range []string{"/missing", "/not-one", "/locked", "/refreshing", "/unnamed", "/ws/", "/other/../ws"} {
		wantPresence(t, srv, root, `{"workspace":"`+root+`","task":null,"state":"left"}`, 404, reasonNoWorkspace)
	}
	wantPresence(t, srv, "a session of another workspace", presentIn("/other", "d1"), 404, reasonNoTask)
	if got := p.recorded(); len(got) != 0 {
		t.Fatalf("refused words were recorded: %q", got)
	}
	wantPresence(t, srv, "leaving a session whose lease is held", `{"workspace":"/unread","task":"d7","state":"left"}`, 200, "held")
}

// A session just started in a workspace just made gets its one listing too,
// though it's the workspace bunki doesn't know first. A workspace nobody has
// heard of takes no word from a session bunki knows, and has niwa list nothing.
func TestPresenceInAWorkspaceJustMade(t *testing.T) {
	src := &listing{sessions: []tasks.Session{session("/ws", "d1", "s1")}}
	srv, p := presenceOver(src)
	srv.Tasks(context.Background())
	src.mu.Lock()
	src.sessions = append(src.sessions, session("/made", "d2", "s2"))
	src.mu.Unlock()
	wantPresence(t, srv, "a known session elsewhere", presentIn("/made", "d1"), 404, reasonNoWorkspace)
	if n := src.count(); n != 1 {
		t.Errorf("a known session's word had niwa list %d times in all, want 1", n)
	}
	wantPresence(t, srv, "the new session", presentIn("/made", "d2"), 200, "held")
	if n := src.count(); n != 2 {
		t.Errorf("the new session's word had niwa list %d times in all, want 2", n)
	}
	if got := p.recorded(); !slices.Equal(got, []string{"/made|d2|present"}) {
		t.Errorf("recorded %q, want the new session's word alone", got)
	}
}

// A word for a session niwa doesn't list, in a workspace it has only just
// listed, has niwa list once, not once for the workspace and again for the
// session.
func TestPresenceLooksOnce(t *testing.T) {
	src := &listing{sessions: []tasks.Session{session("/ws", "d1", "s1")}}
	srv, p := presenceOver(src)
	srv.Tasks(context.Background())
	src.mu.Lock()
	src.sessions = append(src.sessions, session("/made", "d2", "s2"))
	src.mu.Unlock()
	wantPresence(t, srv, "a session niwa doesn't list", presentIn("/made", "d9"), 404, reasonNoTask)
	if n := src.count(); n != 2 {
		t.Errorf("the word had niwa list %d times in all, want 2", n)
	}
	if got := p.recorded(); len(got) != 0 {
		t.Errorf("a refused word was recorded: %q", got)
	}
}

// A left or away naming the task whose lease is held goes through after the
// task has dropped off the listing, so its release still runs; any other
// unlisted task, and a present for the held one, are still refused.
func TestPresenceLetsTheHeldSessionGoAfterItLeavesTheListing(t *testing.T) {
	srv, p, _ := presenceServer(t)
	const gone = "gone-task"
	p.holds = map[string]bool{"/ws|" + gone: true}
	for _, state := range []string{"away", "left"} {
		rec := postPresence(t, srv, `{"workspace":"/ws","task":"`+gone+`","state":"`+state+`"}`)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"lease":"held"`) {
			t.Fatalf("%s for the held, unlisted session answered %d %s, want 200", state, rec.Code, rec.Body.String())
		}
	}
	if got, want := p.recorded(), []string{"/ws|" + gone + "|away", "/ws|" + gone + "|left"}; !slices.Equal(got, want) {
		t.Fatalf("recorded %q, want %q", got, want)
	}
	for _, c := range []struct{ body, reason string }{
		{`{"workspace":"/ws","task":"` + gone + `","state":"present"}`, reasonNoTask},
		{`{"workspace":"/ws","task":"other-task","state":"left"}`, reasonNoTask},
		{`{"workspace":"/ws","task":"other-task","state":"away"}`, reasonNoTask},
		{`{"workspace":"/other","task":"` + gone + `","state":"left"}`, reasonNoWorkspace},
	} {
		rec := postPresence(t, srv, c.body)
		if rec.Code != 404 || !strings.Contains(rec.Body.String(), c.reason) {
			t.Errorf("%s answered %d %s, want 404 %s", c.body, rec.Code, rec.Body.String(), c.reason)
		}
	}
	if got := p.recorded(); len(got) != 2 {
		t.Fatalf("refused words were recorded: %q", got)
	}
}
