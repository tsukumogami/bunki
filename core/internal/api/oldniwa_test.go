package api_test

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks/listing"
	"github.com/tsukumogami/bunki/core/internal/tasks/records"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// The page's own request to remove a session, sent while niwa reads too old,
// starts no `niwa cleanup`. It uses nothing from this package's other test
// files, so it also builds against a bunki-core from before the check.
func TestTheRemoveRouteNeverRunsAnOldNiwa(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", l.Home)
	t.Setenv("CLAUDE_CONFIG_DIR", l.ClaudeHome)
	const host = "127.0.0.1:7471"
	g, err := guard.New(host)
	if err != nil {
		t.Fatal(err)
	}
	_, code, _ := strings.Cut(g.Link(), "#")
	cred, ok := g.Exchange(code)
	if !ok {
		t.Fatal("the start code wasn't accepted")
	}
	niwa := niwarun.Runner{SearchPath: filepath.SplitList(l.Path())}
	srv := api.New(g, nil, listing.Source{Run: niwa.Sessions, Fallback: records.Source{}}, transcript.NewSource(), niwa, fstest.MapFS{})
	srv.SetRemover(niwa)
	srv.SetStarting(api.Starting{Niwa: niwa, Version: niwarun.VersionTooOld, Home: l.Home})
	do := func(method, path, body string, into any) {
		t.Helper()
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		r.Header.Set(guard.CredentialHeader, cred)
		r.Header.Set("Origin", "http://"+host)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, r)
		if err := json.Unmarshal(w.Body.Bytes(), into); w.Code != 200 || err != nil {
			t.Fatalf("%s %s = %d %s (%v)", method, path, w.Code, w.Body, err)
		}
	}
	var list pagedata.TaskList
	do("GET", "/api/tasks", "", &list)
	if len(list.Tasks) == 0 {
		t.Fatal("the fixture's session isn't listed")
	}
	var res api.ActResult
	do("POST", "/api/tasks/"+url.PathEscape(list.Tasks[0].ID)+"/remove", "{}", &res)
	calls, err := fixture.ReadCalls(l.CallsLog())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range calls {
		if len(c.Args) > 0 && c.Args[0] == "cleanup" {
			t.Fatalf("Remove never runs on a niwa that's too old, but it ran %q", c.Args)
		}
	}
	if res.Result != "refused" || res.Reason != api.StateTooOld {
		t.Fatalf("got %+v, want refused and too-old", res)
	}
}
