package api

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/makes"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/refusal"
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

func TestDefaultParent(t *testing.T) {
	const home = "/home/u"
	ws := func(roots ...string) []niwarun.Workspace {
		out := []niwarun.Workspace{}
		for _, r := range roots {
			out = append(out, niwarun.Workspace{Name: filepath.Base(r), Root: r})
		}
		return out
	}
	for _, c := range []struct {
		what  string
		found []niwarun.Workspace
		err   error
		want  string
	}{
		{"a majority parent", ws("/a/x", "/b/y", "/b/z", "/c/q"), nil, "/b"},
		{"a tie, by byte order", ws("/z/x", "/m/y", "/z/w", "/m/v"), nil, "/m"},
		{"a tie, upper case first", ws("/b/x", "/B/y"), nil, "/B"},
		{"no ok rows", ws(), nil, home},
		{"a failing listing", nil, niwarun.ErrUnreadable, home},
		{"niwa missing", nil, niwarun.ErrNotFound, home},
	} {
		t.Run(c.what, func(t *testing.T) {
			srv := testServer(nil, &source{}, &conversations{}, nil)
			srv.SetStarting(Starting{Niwa: &starter{workspaces: c.found, wsErr: c.err}, Version: niwarun.VersionReady, Home: home})
			rec := get(t, srv.Handler(), "GET", "/api/makes", nil)
			var doc Makes
			if err := json.Unmarshal(rec.Body.Bytes(), &doc); rec.Code != 200 || err != nil {
				t.Fatalf("makes = %d %s", rec.Code, rec.Body.String())
			}
			if doc.DefaultParent != c.want {
				t.Errorf("default_parent = %q, want %q", doc.DefaultParent, c.want)
			}
		})
	}

	// niwa too old to ask: the home directory.
	srv := testServer(nil, &source{}, &conversations{}, nil)
	st := &starter{workspaces: ws("/b/y")}
	srv.SetStarting(Starting{Niwa: st, Version: niwarun.VersionTooOld, Home: home})
	if got := get(t, srv.Handler(), "GET", "/api/makes", nil).Body.String(); !strings.Contains(got, `"default_parent":"`+home+`"`) || st.listings != 0 {
		t.Errorf("old niwa = %s after %d listings, want home and no listing", got, st.listings)
	}
}

// TestDefaultParentWhileRunning checks that the poll during a live run
// answers the last default parent without listing again.
func TestDefaultParentWhileRunning(t *testing.T) {
	st := &starter{workspaces: []niwarun.Workspace{{Name: "x", Root: "/b/x"}}}
	srv := startServer(st, niwarun.VersionReady)
	m := &maker{}
	srv.SetMakes(m)
	read := func() Makes {
		var doc Makes
		rec := get(t, srv.Handler(), "GET", "/api/makes", nil)
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	if doc := read(); doc.DefaultParent != "/b" || st.listings != 1 {
		t.Fatalf("idle = %q after %d listings", doc.DefaultParent, st.listings)
	}
	m.state = makes.State{Current: &makes.Run{ID: "id1"}}
	for range 3 {
		if doc := read(); doc.DefaultParent != "/b" {
			t.Fatalf("running = %q", doc.DefaultParent)
		}
	}
	if st.listings != 1 {
		t.Fatalf("niwa listed %d times while a run was live, want 1 in all", st.listings)
	}
	m.state = makes.State{}
	st.wsErr = errors.New("gone")
	if doc := read(); doc.DefaultParent != "" || st.listings != 2 {
		t.Fatalf("idle again = %q after %d listings, want the empty home and a new listing", doc.DefaultParent, st.listings)
	}
}
