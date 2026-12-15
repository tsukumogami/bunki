package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// writeFile writes data at path, making its directories.
func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// skillsMachine builds a harness home with shirabe installed (not enabled at
// user scope) and two workspaces: one whose Claude settings enable shirabe,
// as niwa writes them for a config with [claude] plugins, and one made from
// the page, whose settings name no plugin.
func skillsMachine(t *testing.T) (home, enabled, pageMade string) {
	t.Helper()
	home = t.TempDir()
	install := filepath.Join(t.TempDir(), "shirabe", "0.67.0")
	writeFile(t, filepath.Join(install, "skills", "work-on", "SKILL.md"), "---\nname: work-on\n---\n")
	record, _ := json.Marshal(map[string]any{"plugins": map[string]any{
		"shirabe@shirabe": []map[string]string{{"scope": "local", "version": "0.67.0", "installPath": install, "projectPath": "/elsewhere"}},
	}})
	writeFile(t, filepath.Join(home, "plugins", "installed_plugins.json"), string(record))
	writeFile(t, filepath.Join(home, "settings.json"), `{"enabledPlugins":{"other@market":true}}`)

	enabled = t.TempDir()
	writeFile(t, filepath.Join(enabled, ".claude", "settings.json"), `{"enabledPlugins":{"shirabe@shirabe":true}}`)
	pageMade = t.TempDir()
	writeFile(t, filepath.Join(pageMade, ".claude", "settings.json"), `{"hooks":{}}`)
	return home, enabled, pageMade
}

func skillsServer(st *starter, home string) *Server {
	srv := testServer(nil, &source{}, &conversations{}, nil)
	srv.SetStarting(Starting{Niwa: st, Version: niwarun.VersionReady, HarnessHome: home})
	return srv
}

func TestWorkspacesSayWhichRunSkills(t *testing.T) {
	home, enabled, pageMade := skillsMachine(t)
	st := &starter{workspaces: []niwarun.Workspace{{Name: "tools", Root: enabled}, {Name: "made", Root: pageMade}}}
	rec := get(t, skillsServer(st, home).Handler(), "GET", "/api/workspaces", nil)
	var doc struct {
		Workspaces []map[string]any `json:"workspaces"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); rec.Code != 200 || err != nil || len(doc.Workspaces) != 2 {
		t.Fatalf("workspaces = %d %s", rec.Code, rec.Body.String())
	}
	if doc.Workspaces[0]["skills"] != true || doc.Workspaces[1]["skills"] != false {
		t.Fatalf("workspaces = %v; only the workspace that enables shirabe may offer its skills, or a start fails with %q",
			doc.Workspaces, "Unknown command: /shirabe:work-on")
	}
}

func TestASkillStartIsRefusedWhereTheWorkspaceCantRunIt(t *testing.T) {
	home, enabled, pageMade := skillsMachine(t)
	st := &starter{
		workspaces: []niwarun.Workspace{{Name: "tools", Root: enabled}, {Name: "made", Root: pageMade}},
		answer:     niwarun.Answer{Outcome: niwarun.Started, ID: "s1"},
	}
	srv := skillsServer(st, home)

	res := decodeStart(t, postStart(t, srv, `{"workspace":"`+pageMade+`","run_as":"shirabe:work-on","text":"fix the export"}`))
	if len(st.dispatches) != 0 || res.Result != "refused" || res.Reason != "skill-unavailable" || res.Sentence == "" {
		t.Fatalf("start = %+v after %d dispatches; a skill start in a workspace without shirabe must be refused with a sentence, not fail in the session with %q",
			res, len(st.dispatches), "Unknown command: /shirabe:work-on")
	}

	res = decodeStart(t, postStart(t, srv, `{"workspace":"`+enabled+`","run_as":"shirabe:work-on","text":"fix the export"}`))
	if len(st.dispatches) != 1 || res.Result != "started" || st.dispatches[0].Skill.String() != "shirabe:work-on" {
		t.Fatalf("start = %+v after %d dispatches, want the skill started in the workspace that enables shirabe", res, len(st.dispatches))
	}

	res = decodeStart(t, postStart(t, srv, `{"workspace":"`+pageMade+`","run_as":"plain","text":"fix the export"}`))
	if len(st.dispatches) != 2 || res.Result != "started" {
		t.Fatalf("start = %+v after %d dispatches, want a plain request started in the page-made workspace", res, len(st.dispatches))
	}
}

// A make's skills box asks for the installed shirabe's key, the one the Run
// as list reads; with none installed it asks with no key.
func TestAMakeAsksForTheInstalledPlugin(t *testing.T) {
	home, _, _ := skillsMachine(t)
	dir := t.TempDir()
	withSkills := strings.TrimSuffix(goodMakeIn(dir), "}") + `,"trust":true,"skills":true}`
	for _, c := range []struct {
		what, home, body string
		skills           bool
		key              string
	}{
		{"asked, installed", home, withSkills, true, "shirabe@shirabe"},
		{"asked, none installed", t.TempDir(), withSkills, true, ""},
		{"not asked", home, goodMakeIn(dir), false, ""},
	} {
		t.Run(c.what, func(t *testing.T) {
			m := &maker{}
			srv := makeServer(m, niwarun.VersionReady)
			srv.SetStarting(Starting{Niwa: &starter{}, Version: niwarun.VersionReady, HarnessHome: c.home})
			if res := decodeMake(t, postMake(t, srv, c.body)); res.Result != "started" || len(m.reqs) != 1 {
				t.Fatalf("make = %+v", res)
			}
			req := m.reqs[0]
			if req.Skills != c.skills || req.Plugin.Arg() != c.key {
				t.Fatalf("request asks skills %v with key %q; want %v, %q", req.Skills, req.Plugin.Arg(), c.skills, c.key)
			}
		})
	}
}
