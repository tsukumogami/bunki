package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// presenceTable records each word it's given and answers answer.
type presenceTable struct {
	mu     sync.Mutex
	words  []string
	answer string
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

// presenceServer is a server over the one-session source, niwa listing the
// workspace /ws, and a presence table answering held. It returns the
// listed task's id.
func presenceServer(t *testing.T) (*Server, *presenceTable, string) {
	t.Helper()
	srv := testServer(nil, &source{}, &conversations{}, nil)
	srv.SetStarting(Starting{Niwa: &starter{workspaces: []niwarun.Workspace{{Name: "ws", Root: "/ws"}}}, Version: niwarun.VersionReady})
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

func TestPresenceAnswersUnreadableWorkspaces(t *testing.T) {
	srv, p, id := presenceServer(t)
	srv.SetStarting(Starting{Niwa: &starter{wsErr: niwarun.ErrUnreadable}, Version: niwarun.VersionReady})
	rec := postPresence(t, srv, `{"workspace":"/ws","task":"`+id+`","state":"present"}`)
	if rec.Code != 503 || !strings.Contains(rec.Body.String(), reasonWorkspacesUnread) {
		t.Fatalf("answered %d %s, want 503 %s", rec.Code, rec.Body.String(), reasonWorkspacesUnread)
	}
	if got := p.recorded(); len(got) != 0 {
		t.Fatalf("a word was recorded: %q", got)
	}
}
