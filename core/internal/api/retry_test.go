package api

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/makes"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/refusal"
)

const makeID = "0123456789abcdef"

var acting = map[string]string{"Origin": "http://" + addr}

func postRetry(t *testing.T, srv *Server, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	return send(t, srv.Handler(), "POST", "/api/makes/"+id+"/retry", body, acting)
}

func badRequest(t *testing.T, rec *httptest.ResponseRecorder, field string) {
	t.Helper()
	var doc struct{ Reason, Field string }
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); rec.Code != 400 || err != nil || doc.Reason != "bad-request" || doc.Field != field {
		t.Errorf("= %d %s, want 400 naming %q", rec.Code, rec.Body.String(), field)
	}
}

func TestRetryMake(t *testing.T) {
	m := &maker{}
	res := decodeMake(t, postRetry(t, makeServer(m, niwarun.VersionReady), makeID, `{"repo":"web"}`))
	if res.Result != "started" || res.ID != makeID || !slices.Equal(m.retries, []string{makeID + " web"}) {
		t.Fatalf("retry = %+v, retries %q", res, m.retries)
	}

	for _, c := range []struct {
		err              error
		reason, sentence string
	}{
		{makes.ErrBusy, "already-making", makes.BusySentence},
		{makes.ErrNoRetry, "instance-unknown", refusal.RetrySentence("instance-unknown")},
		{makes.ErrCloned, "repo-cloned", refusal.RetrySentence("repo-cloned")},
		{makes.ErrRecord, "record-unwritable", makes.RetryRecordSentence},
	} {
		m := &maker{retryErr: c.err, state: makes.State{Records: []makes.Kept{{ID: makeID, NoRetry: "instance-unknown"}}}}
		res := decodeMake(t, postRetry(t, makeServer(m, niwarun.VersionReady), makeID, `{"repo":"web"}`))
		if res.Result != "refused" || res.Reason != c.reason || res.Sentence != c.sentence {
			t.Errorf("%v = %+v, want %s %q", c.err, res, c.reason, c.sentence)
		}
	}

	m = &maker{retryErr: makes.ErrUnknown}
	rec := postRetry(t, makeServer(m, niwarun.VersionReady), makeID, `{"repo":"web"}`)
	var doc struct{ Reason string }
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); rec.Code != 404 || err != nil || doc.Reason != "unknown-make" {
		t.Errorf("unknown id = %d %s, want 404 unknown-make", rec.Code, rec.Body.String())
	}
	m = &maker{retryErr: makes.ErrRepo}
	badRequest(t, postRetry(t, makeServer(m, niwarun.VersionReady), makeID, `{"repo":"nope"}`), "repo")
}

func TestRetryMakeRefusesWithoutRetrying(t *testing.T) {
	m := &maker{}
	srv := makeServer(m, niwarun.VersionReady)
	for _, id := range []string{"ABCDEF0123456789", "0123456789abcde", "0123456789abcdef0", "0123456789abcdeg", "x"} {
		badRequest(t, postRetry(t, srv, id, `{"repo":"web"}`), "id")
	}
	for _, body := range []string{`not json`, `{}`, `{"repo":""}`, `{"repo":"-x"}`, `{"repo":"a/b"}`, `{"repo":".git"}`} {
		badRequest(t, postRetry(t, srv, makeID, body), "repo")
	}
	if res := decodeMake(t, postRetry(t, makeServer(m, niwarun.VersionMissing), makeID, `{"repo":"web"}`)); res.Result != "refused" || res.Reason != StateMissing {
		t.Errorf("no niwa = %+v", res)
	}
	if res := decodeMake(t, postRetry(t, makeServer(m, niwarun.VersionTooOld), makeID, `{"repo":"web"}`)); res.Result != "refused" || res.Reason != StateTooOld {
		t.Errorf("old niwa = %+v", res)
	}
	if res := decodeMake(t, postRetry(t, makeServer(nil, niwarun.VersionReady), makeID, `{"repo":"web"}`)); res.Result != "refused" || res.Reason != StateMissing {
		t.Errorf("no maker = %+v", res)
	}
	for what, headers := range map[string]map[string]string{
		"no credential":  {"Origin": "http://" + addr, guard.CredentialHeader: ""},
		"no Origin":      {},
		"sibling Origin": {"Origin": "http://127.0.0.1:7472"},
	} {
		if rec := send(t, srv.Handler(), "POST", "/api/makes/"+makeID+"/retry", `{"repo":"web"}`, headers); rec.Code != 403 {
			t.Errorf("retry with %s = %d, want 403", what, rec.Code)
		}
		if rec := send(t, srv.Handler(), "DELETE", "/api/makes/"+makeID, "", headers); rec.Code != 403 {
			t.Errorf("dismiss with %s = %d, want 403", what, rec.Code)
		}
	}
	if len(m.retries) != 0 || len(m.dismisses) != 0 {
		t.Fatalf("retries %q, dismisses %q; want none", m.retries, m.dismisses)
	}
}

func TestDismissMake(t *testing.T) {
	m := &maker{}
	srv := makeServer(m, niwarun.VersionReady)
	if res := decodeMake(t, send(t, srv.Handler(), "DELETE", "/api/makes/"+makeID, "", acting)); res.Result != "dismissed" || !slices.Equal(m.dismisses, []string{makeID}) {
		t.Fatalf("dismiss = %+v, %q", res, m.dismisses)
	}
	badRequest(t, send(t, srv.Handler(), "DELETE", "/api/makes/ABCDEF0123456789", "", acting), "id")
	if len(m.dismisses) != 1 {
		t.Fatalf("a bad id reached the manager: %q", m.dismisses)
	}

	m.dismissErr = makes.ErrBusy
	if res := decodeMake(t, send(t, srv.Handler(), "DELETE", "/api/makes/"+makeID, "", acting)); res.Result != "refused" || res.Reason != "already-making" || res.Sentence != makes.BusySentence {
		t.Errorf("busy = %+v", res)
	}
	m.dismissErr = makes.ErrRecord
	if res := decodeMake(t, send(t, srv.Handler(), "DELETE", "/api/makes/"+makeID, "", acting)); res.Result != "refused" || res.Sentence != makes.DismissRecordSentence {
		t.Errorf("unremovable = %+v", res)
	}
	m.dismissErr = makes.ErrUnknown
	if rec := send(t, srv.Handler(), "DELETE", "/api/makes/"+makeID, "", acting); rec.Code != 404 {
		t.Errorf("unknown = %d %s, want 404", rec.Code, rec.Body.String())
	}
}

func TestMakesStateServesRecords(t *testing.T) {
	m := &maker{state: makes.State{Records: []makes.Kept{{
		ID: makeID, Name: "acme", Folder: "/w/acme", Listed: true,
		Repos: []makes.Repo{{Name: "web", State: "failed", Reason: "unreachable", Detail: "d", Sentence: "s"}},
		Last:  makes.KeptLast{Result: "refused", Reason: "instance-unknown", Sentence: "x", Repo: "web"}, NoRetry: "instance-unknown", NoRetrySentence: "y",
	}}}}
	rec := get(t, makeServer(m, niwarun.VersionReady).Handler(), "GET", "/api/makes", nil)
	want := `{"schema":"bunki.makes/v1","default_parent":"/","current":null,"last":null,"records":[{"id":"0123456789abcdef","name":"acme","folder":"/w/acme","listed":true,` +
		`"repos":[{"name":"web","state":"failed","reason":"unreachable","detail":"d","sentence":"s"}],"running":"","retry_repo":"","no_retry":"instance-unknown","no_retry_sentence":"y",` +
		`"last":{"result":"refused","reason":"instance-unknown","sentence":"x","detail":"","repo":"web"}}]}`
	if got := rec.Body.String(); rec.Code != 200 || got != want+"\n" && got != want {
		t.Fatalf("makes = %d %s, want %s", rec.Code, got, want)
	}
}

func TestWorkspacesMarkNotFinished(t *testing.T) {
	kept := func(id, name, folder string, running string) makes.Kept {
		return makes.Kept{ID: id, Name: name, Folder: folder, Running: running, Repos: []makes.Repo{
			{Name: "api", State: "cloned"}, {Name: "web", State: "failed"}, {Name: "docs", State: "not-tried"},
		}}
	}
	listed := []niwarun.Workspace{{Name: "w", Root: "/w"}, {Name: "acme", Root: "/w/acme"}}
	m := &maker{state: makes.State{Records: []makes.Kept{
		kept(makeID, "acme", "/w/acme", ""),
		kept("1111111111111111", "lost", "/w/lost", "retry"),
		kept("2222222222222222", "new", "/w/new", "make"),
		kept("3333333333333333", "byname", "/elsewhere", ""),
	}}}
	listed = append(listed, niwarun.Workspace{Name: "byname", Root: "/w/byname"})
	srv := startServer(&starter{workspaces: listed}, niwarun.VersionReady)
	srv.SetMakes(m)
	rec := get(t, srv.Handler(), "GET", "/api/workspaces", nil)
	var doc Workspaces
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); rec.Code != 200 || err != nil {
		t.Fatalf("workspaces = %d %s", rec.Code, rec.Body.String())
	}
	want := []WorkspaceRow{
		{Name: "w", Root: "/w"},
		{Name: "acme", Root: "/w/acme", NotFinished: true, Missing: []string{"web", "docs"}, MakeID: makeID},
		{Name: "byname", Root: "/w/byname", NotFinished: true, Missing: []string{"web", "docs"}, MakeID: "3333333333333333"},
		{Name: "lost", Root: "/w/lost", NotFinished: true, Missing: []string{"web", "docs"}, MakeID: "1111111111111111"},
	}
	if doc.State != StateReady || len(doc.Workspaces) != len(want) {
		t.Fatalf("workspaces = %+v, want %+v", doc, want)
	}
	for i := range want {
		g, w := doc.Workspaces[i], want[i]
		if g.Name != w.Name || g.Root != w.Root || g.NotFinished != w.NotFinished || !slices.Equal(g.Missing, w.Missing) || g.MakeID != w.MakeID {
			t.Errorf("row %d = %+v, want %+v", i, g, w)
		}
	}
	if raw := rec.Body.String(); !strings.Contains(raw, `{"name":"w","root":"/w","skills":false}`) {
		t.Errorf("an unmarked row carries more than its name, root and skills: %s", raw)
	}

	// niwa lists nothing: a record's own row makes the box ready.
	srv = startServer(&starter{workspaces: []niwarun.Workspace{}}, niwarun.VersionReady)
	srv.SetMakes(&maker{state: makes.State{Records: []makes.Kept{kept(makeID, "acme", "/w/acme", "")}}})
	rec = get(t, srv.Handler(), "GET", "/api/workspaces", nil)
	doc = Workspaces{}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || doc.State != StateReady || doc.Sentence != "" || len(doc.Workspaces) != 1 || !doc.Workspaces[0].NotFinished {
		t.Fatalf("records only = %s", rec.Body.String())
	}

	// niwa's errors keep their states, records or not.
	srv = startServer(&starter{wsErr: niwarun.ErrUnreadable}, niwarun.VersionReady)
	srv.SetMakes(&maker{state: makes.State{Records: []makes.Kept{kept(makeID, "acme", "/w/acme", "")}}})
	rec = get(t, srv.Handler(), "GET", "/api/workspaces", nil)
	doc = Workspaces{}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || doc.State != StateUnreadable || len(doc.Workspaces) != 0 {
		t.Fatalf("unreadable with records = %s", rec.Body.String())
	}
}

func TestCutOffAndUnreadableRecords(t *testing.T) {
	// A retry of a not-listed or unreadable record is refused with bunki's
	// own sentence for why.
	for _, word := range []string{makes.NoRetryNotListed, makes.NoRetryUnreadable} {
		m := &maker{retryErr: makes.ErrNoRetry, state: makes.State{Records: []makes.Kept{{ID: makeID, NoRetry: word}}}}
		res := decodeMake(t, postRetry(t, makeServer(m, niwarun.VersionReady), makeID, `{"repo":"web"}`))
		if res.Result != "refused" || res.Reason != word || res.Sentence != refusal.NoRetrySentence(word) {
			t.Errorf("retry of a %s record = %+v", word, res)
		}
	}

	// A make while bunki keeps its most records is refused.
	m := &maker{err: makes.ErrFull}
	if res := decodeMake(t, postMake(t, makeServer(m, niwarun.VersionReady), goodMake(t))); res.Result != "refused" || res.Reason != "too-many-records" || res.Sentence != makes.FullSentence {
		t.Errorf("make with too many records = %+v", res)
	}

	// An unreadable record names no workspace in the box's choice.
	srv := startServer(&starter{workspaces: []niwarun.Workspace{{Name: "w", Root: "/w"}}}, niwarun.VersionReady)
	srv.SetMakes(&maker{state: makes.State{Records: []makes.Kept{{ID: makeID, Unreadable: true, File: makeID + ".json", NoRetry: makes.NoRetryUnreadable}}}})
	rec := get(t, srv.Handler(), "GET", "/api/workspaces", nil)
	var doc Workspaces
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || len(doc.Workspaces) != 1 || doc.Workspaces[0].NotFinished {
		t.Fatalf("workspaces with an unreadable record = %s", rec.Body.String())
	}
}
