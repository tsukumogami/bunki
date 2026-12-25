package api

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/makes"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// maker is a fake make manager: Start answers err, or "id1"; Retry and
// Dismiss answer retryErr and dismissErr.
type maker struct {
	err        error
	reqs       []makes.Request
	state      makes.State
	retryErr   error
	retries    []string
	dismissErr error
	dismisses  []string
}

func (m *maker) Retry(id, repo string) error {
	m.retries = append(m.retries, id+" "+repo)
	return m.retryErr
}

func (m *maker) Dismiss(id string) error {
	m.dismisses = append(m.dismisses, id)
	return m.dismissErr
}

func (m *maker) Start(req makes.Request) (string, error) {
	m.reqs = append(m.reqs, req)
	if m.err != nil {
		return "", m.err
	}
	return "id1", nil
}

func (m *maker) State() makes.State { return m.state }

func makeServer(m *maker, version niwarun.Version) *Server {
	srv := startServer(&starter{}, version)
	if m != nil {
		srv.SetMakes(m)
	}
	return srv
}

func postMake(t *testing.T, srv *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	return send(t, srv.Handler(), "POST", "/api/makes", body, map[string]string{"Origin": "http://" + addr})
}

func decodeMake(t *testing.T, rec *httptest.ResponseRecorder) MakeResult {
	t.Helper()
	var res MakeResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); rec.Code != 200 || err != nil {
		t.Fatalf("make = %d %s", rec.Code, rec.Body.String())
	}
	return res
}

// goodMakeIn is a make request of two repositories into <dir>/acme.
func goodMakeIn(dir string) string {
	b, _ := json.Marshal(map[string]any{"name": "acme", "folder": filepath.Join(dir, "acme"), "repos": []string{"https://example.test/api.git", "https://example.test/web.git"}})
	return string(b)
}

// goodMake is a make request whose folder's parent exists.
func goodMake(t *testing.T) string {
	t.Helper()
	return goodMakeIn(t.TempDir())
}

func TestStartMake(t *testing.T) {
	m := &maker{}
	dir := t.TempDir()
	res := decodeMake(t, postMake(t, makeServer(m, niwarun.VersionReady), goodMakeIn(dir)))
	if res.Result != "started" || res.ID != "id1" || len(m.reqs) != 1 {
		t.Fatalf("make = %+v, %d starts", res, len(m.reqs))
	}
	req := m.reqs[0]
	if req.Name.Arg() != "acme" || req.Folder.Arg() != filepath.Join(dir, "acme") || len(req.Repos.Lines()) != 2 {
		t.Fatalf("request = %+v", req)
	}
	if req.Trust {
		t.Fatal("a make that didn't ask for trust asks for it")
	}
	withTrust := strings.TrimSuffix(goodMakeIn(dir), "}") + `,"trust":true}`
	if res := decodeMake(t, postMake(t, makeServer(m, niwarun.VersionReady), withTrust)); res.Result != "started" || len(m.reqs) != 2 || !m.reqs[1].Trust {
		t.Fatalf("a make asking for trust = %+v, %+v", res, m.reqs)
	}

	m.err = makes.ErrBusy
	if res := decodeMake(t, postMake(t, makeServer(m, niwarun.VersionReady), goodMake(t))); res.Result != "refused" || res.Reason != "already-making" || res.Sentence != makes.BusySentence {
		t.Fatalf("busy = %+v", res)
	}
	m.err = makes.ErrRecord
	if res := decodeMake(t, postMake(t, makeServer(m, niwarun.VersionReady), goodMake(t))); res.Result != "refused" || res.Sentence != makes.RecordSentence {
		t.Fatalf("no record = %+v", res)
	}
}

func TestStartMakeRefusesWithoutStarting(t *testing.T) {
	m := &maker{}
	for _, c := range []struct{ body, field string }{
		{`not json`, ""},
		{`{"name":"-x","folder":"/w/acme","repos":["r"]}`, "name"},
		{`{"name":"acme","folder":"/no/such/parent/acme","repos":["r"]}`, "folder"},
		{`{"name":"acme","folder":"acme","repos":["r"]}`, "folder"},
		{`{"name":"acme","folder":"/","repos":["r"]}`, "folder"},
		{`{"name":"acme","folder":"/w/acme","repos":[]}`, "repos"},
		{`{"name":"acme","folder":"/w/acme","repos":["--upload-pack=x"]}`, "repos"},
		{`{"name":"acme","folder":"/w/acme","repos":[" r"]}`, "repos"},
	} {
		rec := postMake(t, makeServer(m, niwarun.VersionReady), c.body)
		var doc struct{ Reason, Field string }
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); rec.Code != 400 || err != nil || doc.Reason != "bad-request" || doc.Field != c.field {
			t.Errorf("%s = %d %s, want 400 naming %q", c.body, rec.Code, rec.Body.String(), c.field)
		}
	}
	if res := decodeMake(t, postMake(t, makeServer(m, niwarun.VersionMissing), goodMake(t))); res.Result != "refused" || res.Reason != StateMissing {
		t.Errorf("no niwa = %+v", res)
	}
	if res := decodeMake(t, postMake(t, makeServer(m, niwarun.VersionTooOld), goodMake(t))); res.Result != "refused" || res.Reason != StateTooOld {
		t.Errorf("old niwa = %+v", res)
	}
	if res := decodeMake(t, postMake(t, makeServer(nil, niwarun.VersionReady), goodMake(t))); res.Result != "refused" || res.Reason != StateMissing {
		t.Errorf("no maker = %+v", res)
	}
	if len(m.reqs) != 0 {
		t.Fatalf("%d makes started", len(m.reqs))
	}
}

func TestStartMakeIsGuarded(t *testing.T) {
	m := &maker{}
	srv := makeServer(m, niwarun.VersionReady)
	for what, headers := range map[string]map[string]string{
		"no credential":  {"Origin": "http://" + addr, guard.CredentialHeader: ""},
		"no Origin":      {},
		"sibling Origin": {"Origin": "http://127.0.0.1:7472"},
	} {
		if rec := send(t, srv.Handler(), "POST", "/api/makes", goodMake(t), headers); rec.Code != 403 {
			t.Errorf("%s = %d, want 403", what, rec.Code)
		}
	}
	if rec := get(t, srv.Handler(), "GET", "/api/makes", map[string]string{guard.CredentialHeader: ""}); rec.Code != 403 {
		t.Errorf("GET with no credential = %d, want 403", rec.Code)
	}
	if len(m.reqs) != 0 {
		t.Fatalf("%d makes started", len(m.reqs))
	}
}

func TestMakesState(t *testing.T) {
	var doc map[string]any
	rec := get(t, makeServer(nil, niwarun.VersionReady).Handler(), "GET", "/api/makes", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); rec.Code != 200 || err != nil || doc["schema"] != "bunki.makes/v1" || doc["current"] != nil || doc["last"] != nil {
		t.Fatalf("no maker = %d %s", rec.Code, rec.Body.String())
	}
	m := &maker{state: makes.State{Current: &makes.Run{ID: "id1", Kind: "make", Name: "acme", Folder: "/w/acme", Steps: []makes.Step{}, Repos: []makes.Repo{}}}}
	rec = get(t, makeServer(m, niwarun.VersionReady).Handler(), "GET", "/api/makes", nil)
	want := `{"schema":"bunki.makes/v1","default_parent":"/","current":{"id":"id1","kind":"make","name":"acme","folder":"/w/acme","listed":false,"steps":[],"repos":[]},"last":null,"records":[]}`
	if got := rec.Body.String(); rec.Code != 200 || got != want+"\n" && got != want {
		t.Fatalf("makes = %d %s, want %s", rec.Code, got, want)
	}
}
