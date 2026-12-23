package api

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// setupLine builds a setup line from items given as JSON.
func setupLine(items ...string) []byte {
	return []byte(`{"schema":"bunki-setup/1","items":[` + strings.Join(items, ",") + `]}`)
}

// setupItemJSON is one item as JSON, with fix given as JSON too.
func setupItemJSON(id, state, sentence, fix string) string {
	s, err := json.Marshal(sentence)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf(`{"id":%q,"state":%q,"sentence":%s,"fix":%s}`, id, state, s, fix)
}

// quoted is lines as a JSON array of strings.
func quoted(lines ...string) string {
	b, err := json.Marshal(lines)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// padded is line with spaces before its closing brace, n bytes long.
func padded(line []byte, n int) []byte {
	out := append([]byte{}, line[:len(line)-1]...)
	for len(out) < n-1 {
		out = append(out, ' ')
	}
	return append(out, '}')
}

func TestSetupParseAccepts(t *testing.T) {
	signIn := setupItemJSON("claude-sign-in", "failing", "Claude Code isn't signed in.", `["claude auth login"]`)
	sixIDs := []string{"niwa", "koto", "shirabe", "claude", "plugin", "claude-sign-in"}
	var six []string
	for _, id := range sixIDs {
		six = append(six, setupItemJSON(id, "unknown", "bunki couldn't tell about "+id+".", `[]`))
	}
	for _, c := range []struct {
		what string
		line []byte
		want []SetupItem
	}{
		{"one failing item", setupLine(signIn),
			[]SetupItem{{ID: "claude-sign-in", State: "failing", Sentence: "Claude Code isn't signed in.", Fix: []string{"claude auth login"}}}},
		{"an empty list", setupLine(), []SetupItem{}},
		{"fix absent", []byte(`{"schema":"bunki-setup/1","items":[{"id":"koto","state":"unknown","sentence":"s"}]}`),
			[]SetupItem{{ID: "koto", State: "unknown", Sentence: "s", Fix: []string{}}}},
		{"fix null", setupLine(setupItemJSON("koto", "unknown", "s", `null`)),
			[]SetupItem{{ID: "koto", State: "unknown", Sentence: "s", Fix: []string{}}}},
		{"fields the core doesn't know", []byte(`{"schema":"bunki-setup/1","later":1,"items":[{"id":"niwa","state":"failing","sentence":"s","fix":[],"more":{"a":[1]}}]}`),
			[]SetupItem{{ID: "niwa", State: "failing", Sentence: "s", Fix: []string{}}}},
		{"a 500-character sentence", setupLine(setupItemJSON("niwa", "failing", strings.Repeat("é", 500), `[]`)),
			[]SetupItem{{ID: "niwa", State: "failing", Sentence: strings.Repeat("é", 500), Fix: []string{}}}},
		{"four fix lines of 300 characters", setupLine(setupItemJSON("niwa", "failing", "s", quoted(strings.Repeat("a", 300), strings.Repeat("é", 300), "c", ""))),
			[]SetupItem{{ID: "niwa", State: "failing", Sentence: "s", Fix: []string{strings.Repeat("a", 300), strings.Repeat("é", 300), "c", ""}}}},
		{"a line of exactly 64 KiB", padded(setupLine(signIn), 64<<10),
			[]SetupItem{{ID: "claude-sign-in", State: "failing", Sentence: "Claude Code isn't signed in.", Fix: []string{"claude auth login"}}}},
	} {
		t.Run(c.what, func(t *testing.T) {
			got, ok := ParseSetup(c.line)
			if !ok || !reflect.DeepEqual(got, c.want) {
				t.Fatalf("ParseSetup = %+v, %v; want %+v", got, ok, c.want)
			}
		})
	}
	t.Run("six items", func(t *testing.T) {
		got, ok := ParseSetup(setupLine(six...))
		if !ok || len(got) != 6 {
			t.Fatalf("ParseSetup = %+v, %v; want the six items", got, ok)
		}
		for i, id := range sixIDs {
			if got[i].ID != id {
				t.Fatalf("item %d is %q, want %q: the order of the line is kept", i, got[i].ID, id)
			}
		}
	})
}

func TestSetupParseDrops(t *testing.T) {
	ok := setupItemJSON("niwa", "failing", "s", `[]`)
	var seven []string
	for range 7 {
		seven = append(seven, ok)
	}
	for what, line := range map[string][]byte{
		"not JSON":                       []byte(`not json`),
		"an empty line":                  {},
		"a JSON array":                   []byte(`[]`),
		"two documents":                  append(setupLine(), setupLine()...),
		"another schema":                 []byte(`{"schema":"bunki-setup/2","items":[]}`),
		"no schema":                      []byte(`{"items":[]}`),
		"no items list":                  []byte(`{"schema":"bunki-setup/1"}`),
		"a null items list":              []byte(`{"schema":"bunki-setup/1","items":null}`),
		"items not a list":               []byte(`{"schema":"bunki-setup/1","items":{}}`),
		"a line over 64 KiB":             padded(setupLine(ok), 64<<10+1),
		"seven items":                    setupLine(seven...),
		"an id twice":                    setupLine(ok, setupItemJSON("niwa", "unknown", "s", `[]`)),
		"an id outside the set":          setupLine(setupItemJSON("gh", "failing", "s", `[]`)),
		"an empty id":                    setupLine(setupItemJSON("", "failing", "s", `[]`)),
		"an id in another case":          setupLine(setupItemJSON("Niwa", "failing", "s", `[]`)),
		"another state":                  setupLine(setupItemJSON("niwa", "ok", "s", `[]`)),
		"no state":                       setupLine(`{"id":"niwa","sentence":"s"}`),
		"a 501-character sentence":       setupLine(setupItemJSON("niwa", "failing", strings.Repeat("é", 501), `[]`)),
		"an empty sentence":              setupLine(setupItemJSON("niwa", "failing", "", `[]`)),
		"a sentence of white space":      setupLine(setupItemJSON("niwa", "failing", " \t\n", `[]`)),
		"no sentence":                    setupLine(`{"id":"niwa","state":"failing"}`),
		"a sentence that's a number":     setupLine(`{"id":"niwa","state":"failing","sentence":5}`),
		"five fix lines":                 setupLine(setupItemJSON("niwa", "failing", "s", quoted("a", "b", "c", "d", "e"))),
		"a 301-character fix line":       setupLine(setupItemJSON("niwa", "failing", "s", quoted(strings.Repeat("é", 301)))),
		"a fix that's a string":          setupLine(setupItemJSON("niwa", "failing", "s", `"claude auth login"`)),
		"one bad item among good":        setupLine(setupItemJSON("koto", "failing", "s", `[]`), setupItemJSON("gh", "failing", "s", `[]`)),
		"bytes that aren't UTF-8":        setupLine(`{"id":"niwa","state":"failing","sentence":"a` + "\xff" + `b"}`),
		"a 501-character ASCII sentence": setupLine(setupItemJSON("niwa", "failing", strings.Repeat("a", 501), `[]`)),
	} {
		t.Run(what, func(t *testing.T) {
			if got, ok := ParseSetup(line); ok {
				t.Fatalf("ParseSetup took the line: %+v", got)
			}
		})
	}
}

// workspacesDoc reads the workspaces document and its body as it was sent.
func workspacesDoc(t *testing.T, srv *Server) (Workspaces, string) {
	t.Helper()
	rec := get(t, srv.Handler(), "GET", "/api/workspaces", nil)
	var doc Workspaces
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); rec.Code != 200 || err != nil {
		t.Fatalf("workspaces = %d %s", rec.Code, rec.Body.String())
	}
	return doc, rec.Body.String()
}

// The setup list is in the workspaces document in every state, the ones
// answered before niwa is asked among them, and is an empty list, never
// null or absent, when nothing is set.
func TestSetupOnWorkspacesInEveryState(t *testing.T) {
	ok := []niwarun.Workspace{{Name: "w", Root: "/w"}}
	items, parsed := ParseSetup(setupLine(
		setupItemJSON("claude-sign-in", "failing", "Claude Code isn't signed in.", `["claude auth login"]`),
		`{"id":"koto","state":"unknown","sentence":"bunki couldn't tell whether koto is there."}`,
	))
	if !parsed {
		t.Fatal("the line wasn't taken")
	}
	for _, c := range []struct {
		what    string
		st      *starter
		version niwarun.Version
		state   string
	}{
		{"ready", &starter{workspaces: ok}, niwarun.VersionReady, StateReady},
		{"none", &starter{workspaces: []niwarun.Workspace{}}, niwarun.VersionReady, StateNone},
		{"unreadable", &starter{wsErr: niwarun.ErrUnreadable}, niwarun.VersionReady, StateUnreadable},
		{"gone since start", &starter{wsErr: niwarun.ErrNotFound}, niwarun.VersionReady, StateMissing},
		{"missing", &starter{workspaces: ok}, niwarun.VersionMissing, StateMissing},
		{"too old", &starter{workspaces: ok}, niwarun.VersionTooOld, StateTooOld},
	} {
		t.Run(c.what, func(t *testing.T) {
			srv := startServer(c.st, c.version)
			doc, body := workspacesDoc(t, srv)
			if doc.State != c.state || doc.Setup == nil || len(doc.Setup) != 0 || !strings.Contains(body, `"setup":[]`) {
				t.Fatalf("with nothing set: %s; want state %s and \"setup\":[]", body, c.state)
			}

			srv.SetSetup(items)
			doc, body = workspacesDoc(t, srv)
			want := []SetupItem{
				{ID: "claude-sign-in", State: "failing", Sentence: "Claude Code isn't signed in.", Fix: []string{"claude auth login"}},
				{ID: "koto", State: "unknown", Sentence: "bunki couldn't tell whether koto is there.", Fix: []string{}},
			}
			if doc.State != c.state || !reflect.DeepEqual(doc.Setup, want) {
				t.Fatalf("setup = %+v in state %s; want %+v in state %s", doc.Setup, doc.State, want, c.state)
			}
			// An item with no fix still carries the list.
			if !strings.Contains(body, `"fix":[]`) {
				t.Fatalf("the item with no fix has no empty fix list: %s", body)
			}

			srv.SetSetup([]SetupItem{})
			if _, body := workspacesDoc(t, srv); !strings.Contains(body, `"setup":[]`) {
				t.Fatalf("after an empty line: %s; want \"setup\":[]", body)
			}
		})
	}
}

// SetSetup keeps a copy, so the caller changing its slice afterwards changes
// nothing the page reads.
func TestSetupKeepsItsOwnCopy(t *testing.T) {
	srv := startServer(&starter{}, niwarun.VersionReady)
	items := []SetupItem{{ID: "niwa", State: SetupFailing, Sentence: "first", Fix: []string{"one"}}}
	srv.SetSetup(items)
	items[0].Sentence, items[0].Fix[0] = "changed", "changed"
	doc, _ := workspacesDoc(t, srv)
	if doc.Setup[0].Sentence != "first" || doc.Setup[0].Fix[0] != "one" {
		t.Fatalf("setup = %+v, want what was set", doc.Setup)
	}
}

const setupStartBody = `{"workspace":"/w","run_as":"plain","text":"fix it"}`

// A failing item refuses a start with its sentence word for word, and niwa
// isn't run for it: no workspace list and no dispatch.
func TestSetupIncompleteRefusesTheStart(t *testing.T) {
	st := &starter{workspaces: []niwarun.Workspace{{Name: "w", Root: "/w"}}, answer: niwarun.Answer{Outcome: niwarun.Started, ID: "d1"}}
	srv := startServer(st, niwarun.VersionReady)
	sentence := `Claude Code isn't signed in. Run <b>"claude auth login"</b> & press 'Check again'.` + "\n\tThen wait…"
	items, ok := ParseSetup(setupLine(
		setupItemJSON("koto", "unknown", "bunki couldn't tell whether koto is there.", `[]`),
		setupItemJSON("claude-sign-in", "failing", sentence, `["claude auth login"]`),
		setupItemJSON("plugin", "failing", "a later failing item", `[]`),
	))
	if !ok {
		t.Fatal("the line wasn't taken")
	}
	srv.SetSetup(items)

	rec := postStart(t, srv, setupStartBody)
	res := decodeStart(t, rec)
	if res.Result != "refused" || res.Reason != "setup-incomplete" || res.Sentence != sentence || res.ID != "" {
		t.Fatalf("start = %+v, want refused, setup-incomplete, and the first failing item's sentence unchanged", res)
	}
	// The refusal has the shape of bunki's other refusals of a start.
	var shape map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &shape); err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"result": "refused", "reason": "setup-incomplete", "sentence": sentence, "declined": []any{}}; !reflect.DeepEqual(shape, want) {
		t.Fatalf("refusal = %s, want %v", rec.Body.String(), want)
	}
	if st.listings != 0 || len(st.dispatches) != 0 {
		t.Fatalf("niwa ran %d workspace lists and %d dispatches for a setup refusal, want none", st.listings, len(st.dispatches))
	}
	// The start lock wasn't taken and left held.
	if !srv.dispatching.TryLock() {
		t.Fatal("the start lock is held after a setup refusal")
	}
	srv.dispatching.Unlock()

	// A request that's wrong in itself is still told so first.
	for _, body := range []string{`not json`, `{"workspace":"/w","run_as":"plain","text":"   "}`, `{"workspace":"/w","run_as":"plain","text":"x","name":"-bad"}`} {
		if rec := postStart(t, srv, body); rec.Code != 400 {
			t.Errorf("%s got %d, want 400 ahead of the setup refusal", body, rec.Code)
		}
	}

	// A line with no items lifts the refusal.
	srv.SetSetup([]SetupItem{})
	if res := decodeStart(t, postStart(t, srv, setupStartBody)); res.Result != "started" || res.ID != "d1" {
		t.Fatalf("start with nothing failing = %+v, want started", res)
	}
}

// An item the check couldn't tell about is shown and refuses nothing.
func TestSetupUnknownRefusesNothing(t *testing.T) {
	st := &starter{workspaces: []niwarun.Workspace{{Name: "w", Root: "/w"}}, answer: niwarun.Answer{Outcome: niwarun.Started, ID: "d1"}}
	srv := startServer(st, niwarun.VersionReady)
	items, ok := ParseSetup(setupLine(setupItemJSON("claude-sign-in", "unknown", "bunki couldn't tell whether Claude Code is signed in.", `["claude auth status"]`)))
	if !ok {
		t.Fatal("a line with an unknown item wasn't taken")
	}
	srv.SetSetup(items)
	doc, _ := workspacesDoc(t, srv)
	want := []SetupItem{{ID: "claude-sign-in", State: "unknown", Sentence: "bunki couldn't tell whether Claude Code is signed in.", Fix: []string{"claude auth status"}}}
	if doc.State != StateReady || !reflect.DeepEqual(doc.Setup, want) {
		t.Fatalf("workspaces = %+v, want ready with %+v", doc, want)
	}
	if res := decodeStart(t, postStart(t, srv, setupStartBody)); res.Result != "started" || res.ID != "d1" {
		t.Fatalf("start with only an unknown item = %+v, want started", res)
	}
}

// With niwa missing or too old as well, the start keeps niwa's reason and
// sentence.
func TestSetupRefusalComesAfterNiwas(t *testing.T) {
	for _, c := range []struct {
		what     string
		version  niwarun.Version
		reason   string
		sentence string
	}{
		{"missing", niwarun.VersionMissing, StateMissing, NiwaMissingSentence},
		{"too old", niwarun.VersionTooOld, StateTooOld, NiwaTooOldSentence},
	} {
		t.Run(c.what, func(t *testing.T) {
			st := &starter{workspaces: []niwarun.Workspace{{Name: "w", Root: "/w"}}}
			srv := startServer(st, c.version)
			srv.SetSetup([]SetupItem{{ID: "claude-sign-in", State: SetupFailing, Sentence: "Claude Code isn't signed in.", Fix: []string{}}})
			res := decodeStart(t, postStart(t, srv, setupStartBody))
			if res.Result != "refused" || res.Reason != c.reason || res.Sentence != c.sentence {
				t.Fatalf("start = %+v, want niwa's refusal %s %q", res, c.reason, c.sentence)
			}
			if st.listings != 0 || len(st.dispatches) != 0 {
				t.Fatalf("niwa ran %d workspace lists and %d dispatches", st.listings, len(st.dispatches))
			}
		})
	}
}
