package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// checkModeSchema validates a response against schema/bunki.mode.v1.json,
// and checks the schema refuses the same response with its status taken
// out and with a status it doesn't know.
func checkModeSchema(t *testing.T, body []byte) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "schema", "bunki.mode.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	parse := func() map[string]any {
		var doc map[string]any
		if err := json.Unmarshal(body, &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	if err := validateSchema(schema, parse(), "$"); err != nil {
		t.Fatalf("the response doesn't match the schema: %v\n%s", err, body)
	}
	doc := parse()
	delete(doc, "status")
	if validateSchema(schema, doc, "$") == nil {
		t.Fatal("the schema accepted a response with no status")
	}
	doc = parse()
	doc["status"] = "update_koto"
	if validateSchema(schema, doc, "$") == nil {
		t.Fatal("the schema accepted a status it doesn't know")
	}
}

// The sessions the mode fixtures list: three stopped at their turn, each
// with a harness id koto takes, one stopped whose id holds a '.', one the
// harness holds on a permission prompt, and one working.
const (
	modeWorking = "mode-working"
	modeHeld    = "mode-held"
	modeDotted  = "mode-dotted"
)

var modeStopped = []string{"mode-a", "mode-b", "mode-c"}

// modesEnv is one bunki-core serving the mode fixtures with both fakes on
// PATH, the fake koto answering every mode read with
// fixture.ModeNotInteractive and every wait read with fixture.WaitChecks.
type modesEnv struct {
	stepsEnv
	ids map[string]string // task id by session name
	sid map[string]string // harness session id by session name
}

func newModesEnv(t *testing.T) modesEnv {
	t.Helper()
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	turnEnded := []string{markPrompt, markReply, markTurnEnd}
	sessions := []markSession{
		{id: "c3000000-0000-4000-8000-000000000010", name: modeWorking, pid: 4310, status: "busy", lines: []string{markPrompt, markReply}},
		{id: "c3000000-0000-4000-8000-000000000011", name: modeHeld, pid: 4311, status: "waiting", waitingFor: "permission prompt", lines: []string{markPrompt, markReply}},
		{id: "c3000000.0000-4000-8000-000000000012", name: modeDotted, pid: 4312, status: "idle", lines: turnEnded},
	}
	for i, name := range modeStopped {
		sessions = append(sessions, markSession{id: "c3000000-0000-4000-8000-00000000000" + string(rune('1'+i)), name: name, pid: 4301 + i, status: "idle", lines: turnEnded})
	}
	var listed []fixture.Listed
	sid := map[string]string{}
	for _, s := range sessions {
		listed = append(listed, writeMarkSession(t, l, s))
		sid[s.name] = s.id
	}
	listSessions(t, l, listed)
	if err := fixture.SetWait(l.KotoDir, fixture.NeedsReply{Stdout: fixture.WaitChecks}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.SetModeNotInteractive(l.KotoDir); err != nil {
		t.Fatal(err)
	}
	s := start(t, l, l.Path())
	cred := s.exchange(t)
	ids := map[string]string{}
	for name, e := range s.entriesByName(t, cred) {
		ids[name] = e.ID
	}
	e := modesEnv{stepsEnv: stepsEnv{l: l, s: s, cred: cred}, ids: ids, sid: sid}
	marks := s.marksByName(t, cred)
	for _, name := range append([]string{modeDotted}, modeStopped...) {
		if marks[name] != pagedata.MarkYourTurn {
			t.Fatalf("%s is marked %q, want your_turn", name, marks[name])
		}
	}
	if marks[modeHeld] != pagedata.MarkWaiting {
		t.Fatalf("%s is marked %q, want waiting", modeHeld, marks[modeHeld])
	}
	if marks[modeWorking] != pagedata.MarkWorking {
		t.Fatalf("%s is marked %q, want working", modeWorking, marks[modeWorking])
	}
	return e
}

// koto has the fake koto answer every mode read with stdout and exit code,
// and, when set, wait sleep seconds first. The files go when the subtest
// ends, leaving fixture.ModeNotInteractive.
func (e modesEnv) koto(t *testing.T, stdout string, exit, sleep int) {
	t.Helper()
	e.kotoFiles(t, "mode.", stdout, exit, sleep, false)
	t.Cleanup(func() {
		_ = os.WriteFile(filepath.Join(e.l.KotoDir, "mode.stdout.txt"), []byte(fixture.ModeNotInteractive+"\n"), 0o600)
	})
}

// mode reads the named session's mode, checks it against the schema and
// returns the body with the koto calls the read made.
func (e modesEnv) mode(t *testing.T, name string) (string, []fixture.Call) {
	t.Helper()
	before := len(e.kotoCalls(t))
	status, body := do(t, "GET", e.s.base+"api/tasks/"+e.ids[name]+"/mode", "", map[string]string{guard.CredentialHeader: e.cred})
	if status != 200 {
		t.Fatalf("mode of %s = %d: %s", name, status, body)
	}
	checkModeSchema(t, body)
	return strings.TrimSuffix(string(body), "\n"), e.kotoCalls(t)[before:]
}

// TestModeRouteStatuses reads stopped sessions' modes through the route
// against the fake koto, one fixture for each row of the mapping from
// koto's answer to the document's status, and checks a session that isn't
// stopped, one the harness holds and one koto can't be given run no koto.
func TestModeRouteStatuses(t *testing.T) {
	e := newModesEnv(t)
	name := modeStopped[0]
	for _, c := range []struct {
		name   string
		stdout string
		exit   int
		sleep  int
		want   string
	}{
		{"interactive true is interactive", `{"v":1,"interactive":true,"because":"hand"}`, 0, 0, pagedata.ModeInteractive},
		{"interactive true because no-record is interactive", fixture.ModeInteractive, 0, 0, pagedata.ModeInteractive},
		{"interactive false is not_interactive", fixture.ModeNotInteractive, 0, 0, pagedata.ModeNotInteractive},
		{"exit 2 from a koto without the command is unreadable", "", 2, 0, pagedata.ModeUnreadable},
		{"exit 1 with an error is unreadable", `{"v":1,"error":{"code":"unknown_session","message":"x"}}`, 1, 0, pagedata.ModeUnreadable},
		{"exit 3 is unreadable", fixture.ModeNotInteractive, 3, 0, pagedata.ModeUnreadable},
		{"an error member is unreadable", strings.Replace(fixture.ModeNotInteractive, `"v":1`, `"v":1,"error":{"code":"x","message":"y"}`, 1), 0, 0, pagedata.ModeUnreadable},
		{"v 2 is unreadable", strings.Replace(fixture.ModeNotInteractive, `"v":1`, `"v":2`, 1), 0, 0, pagedata.ModeUnreadable},
		{"interactive not a boolean is unreadable", strings.Replace(fixture.ModeNotInteractive, `"interactive":false`, `"interactive":"false"`, 1), 0, 0, pagedata.ModeUnreadable},
		{"an answer that isn't an object is unreadable", `["v",1]`, 0, 0, pagedata.ModeUnreadable},
		{"an answer that isn't JSON is unreadable", `not json`, 0, 0, pagedata.ModeUnreadable},
		{"over 1 MiB is unreadable", strings.Replace(fixture.ModeNotInteractive, `"v":1`, `"v":1,"pad":"`+strings.Repeat("x", 1<<20)+`"`, 1), 0, 0, pagedata.ModeUnreadable},
		{"still running at 3 s is unreadable", fixture.ModeNotInteractive, 0, 4, pagedata.ModeUnreadable},
	} {
		t.Run(c.name, func(t *testing.T) {
			e.koto(t, c.stdout+"\n", c.exit, c.sleep)
			body, calls := e.mode(t, name)
			if body != `{"status":"`+c.want+`"}` {
				t.Fatalf("mode = %s, want status %s alone", body, c.want)
			}
			if len(calls) != 1 || !slices.Equal(calls[0].Args, fixture.ModeArgs(e.sid[name])) || calls[0].Dir != "/" {
				t.Fatalf("koto calls = %+v, want one mode read from /", calls)
			}
		})
	}

	t.Run("a session's own answer", func(t *testing.T) {
		own := modeStopped[1]
		if err := fixture.SetModeAt(e.l.KotoDir, e.sid[own], fixture.NeedsReply{Stdout: fixture.ModeInteractive}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(filepath.Join(e.l.KotoDir, "mode-at")) })
		body, calls := e.mode(t, own)
		if body != `{"status":"interactive"}` || len(calls) != 1 || !slices.Equal(calls[0].Args, fixture.ModeArgs(e.sid[own])) {
			t.Fatalf("mode of %s = %s with koto calls %+v, want interactive from its own folder after one read", own, body, calls)
		}
		if body, _ := e.mode(t, name); body != `{"status":"not_interactive"}` {
			t.Fatalf("mode of %s = %s, want the shared not_interactive answer", name, body)
		}
	})

	for _, c := range []struct{ name, session string }{
		{"Working session is not_asked without koto", modeWorking},
		{"a session the harness holds is not_asked without koto", modeHeld},
	} {
		t.Run(c.name, func(t *testing.T) {
			body, calls := e.mode(t, c.session)
			if body != `{"status":"not_asked"}` || len(calls) != 0 {
				t.Fatalf("mode = %s with koto calls %+v, want not_asked and no koto", body, calls)
			}
		})
	}

	t.Run("a harness id koto refuses", func(t *testing.T) {
		body, calls := e.mode(t, modeDotted)
		if body != `{"status":"unreadable"}` || len(calls) != 0 {
			t.Fatalf("mode = %s with koto calls %+v, want unreadable and no koto", body, calls)
		}
	})

	t.Run("an unlisted id is 404 and no credential is 403", func(t *testing.T) {
		before := len(e.kotoCalls(t))
		if status, body := do(t, "GET", e.s.base+"api/tasks/not-a-listed-task/mode", "", map[string]string{guard.CredentialHeader: e.cred}); status != 404 {
			t.Fatalf("an unlisted session's mode = %d %s, want 404", status, body)
		}
		if status, body := do(t, "GET", e.s.base+"api/tasks/"+e.ids[name]+"/mode", "", nil); status != 403 {
			t.Fatalf("a mode read with no credential = %d %s, want 403", status, body)
		}
		if calls := e.kotoCalls(t)[before:]; len(calls) != 0 {
			t.Fatalf("koto calls = %+v, want none", calls)
		}
	})
}

// TestModeRouteNoRecordFollowsNiwa reads, through the route, stopped sessions
// koto holds no mode for: the mode and activity in niwa's listing decide each,
// with one koto run.
func TestModeRouteNoRecordFollowsNiwa(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	auto := map[string]any{"value": "auto", "set_by": "dispatch"}
	cases := []struct {
		name           string
		mode, activity map[string]any
		want           string
	}{
		{"nr-auto", auto, map[string]any{"state": "none"}, pagedata.ModeNotInteractive},
		{"nr-chatting", auto, map[string]any{"state": "at", "at": time.Now().UTC().Format(time.RFC3339)}, pagedata.ModeInteractive},
		{"nr-long-ago", auto, map[string]any{"state": "at", "at": "2026-11-30T10:00:00Z"}, pagedata.ModeNotInteractive},
		{"nr-beyond-read", auto, map[string]any{"state": "unknown", "reason": "beyond-read"}, pagedata.ModeNotInteractive},
		{"nr-ambiguous", auto, map[string]any{"state": "unknown", "reason": "ambiguous-claim"}, pagedata.ModeInteractive},
		{"nr-no-activity", auto, nil, pagedata.ModeInteractive},
		{"nr-interactive", map[string]any{"value": "interactive", "set_by": "dispatch"}, map[string]any{"state": "none"}, pagedata.ModeInteractive},
		{"nr-none", nil, map[string]any{"state": "none"}, pagedata.ModeInteractive},
		{"nr-unreadable", map[string]any{"unreadable": true}, map[string]any{"state": "none"}, pagedata.ModeInteractive},
	}
	var listed []fixture.Listed
	sid := map[string]string{}
	for i, c := range cases {
		s := markSession{id: "c4000000-0000-4000-8000-00000000000" + string(rune('1'+i)), name: c.name, pid: 4401 + i, status: "idle", lines: []string{markPrompt, markReply, markTurnEnd}}
		row := writeMarkSession(t, l, s)
		row.Mode, row.Activity = c.mode, c.activity
		listed = append(listed, row)
		sid[c.name] = s.id
	}
	listSessions(t, l, listed)
	if err := fixture.SetModeInteractive(l.KotoDir); err != nil {
		t.Fatal(err)
	}
	s := start(t, l, l.Path())
	cred := s.exchange(t)
	ids := map[string]string{}
	for name, e := range s.entriesByName(t, cred) {
		ids[name] = e.ID
	}
	e := modesEnv{stepsEnv: stepsEnv{l: l, s: s, cred: cred}, ids: ids, sid: sid}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			body, calls := e.mode(t, c.name)
			if body != `{"status":"`+c.want+`"}` {
				t.Fatalf("mode = %s, want status %s alone", body, c.want)
			}
			if len(calls) != 1 || !slices.Equal(calls[0].Args, fixture.ModeArgs(sid[c.name])) {
				t.Fatalf("koto calls = %+v, want one mode read", calls)
			}
		})
	}
}

type modeFetched struct {
	status int
	body   string
	err    error
	took   time.Duration
}

// fetchMode reads task id's mode without failing the test, so it can run
// beside other reads; the answer arrives on the channel.
func (e modesEnv) fetchMode(id string) chan modeFetched {
	out := make(chan modeFetched, 1)
	go func() {
		began := time.Now()
		req, err := http.NewRequestWithContext(context.Background(), "GET", e.s.base+"api/tasks/"+id+"/mode", nil)
		if err != nil {
			out <- modeFetched{err: err}
			return
		}
		req.Header.Set(guard.CredentialHeader, e.cred)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			out <- modeFetched{err: err, took: time.Since(began)}
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		out <- modeFetched{status: resp.StatusCode, body: string(body), err: err, took: time.Since(began)}
	}()
	return out
}

func modeNotInteractive(t *testing.T, f modeFetched, name string) {
	t.Helper()
	if f.err != nil || f.status != 200 || strings.TrimSpace(f.body) != `{"status":"not_interactive"}` {
		t.Fatalf("mode of %s = %d %s (%v), want not_interactive", name, f.status, f.body, f.err)
	}
}

// TestModeRouteSharesReads checks that requests for one session made while
// its koto read runs share it, and that only reads that start koto count
// against the two mode slots, so a third session gets 503 at once while
// they're taken, and its wait and needs reads, counted apart, still answer.
func TestModeRouteSharesReads(t *testing.T) {
	e := newModesEnv(t)

	t.Run("three requests for one session share one koto run", func(t *testing.T) {
		e.koto(t, fixture.ModeNotInteractive+"\n", 0, 1)
		name := modeStopped[0]
		before := len(e.kotoCalls(t))
		a := e.fetchMode(e.ids[name])
		e.waitKotoCalls(t, before+1)
		b := e.fetchMode(e.ids[name])
		c := e.fetchMode(e.ids[name])
		modeNotInteractive(t, <-a, name)
		modeNotInteractive(t, <-b, name)
		modeNotInteractive(t, <-c, name)
		calls := e.kotoCalls(t)[before:]
		if len(calls) != 1 || !slices.Equal(calls[0].Args, fixture.ModeArgs(e.sid[name])) || calls[0].Dir != "/" {
			t.Fatalf("koto calls = %+v, want one mode read from /", calls)
		}
	})

	t.Run("a third session gets 503 at once while two reads hold the slots", func(t *testing.T) {
		e.koto(t, fixture.ModeNotInteractive+"\n", 0, 2)
		before := len(e.kotoCalls(t))
		var held []chan modeFetched
		for _, name := range modeStopped[:2] {
			held = append(held, e.fetchMode(e.ids[name]))
		}
		e.waitKotoCalls(t, before+2)
		third := modeStopped[2]
		f := <-e.fetchMode(e.ids[third])
		if f.err != nil || f.status != http.StatusServiceUnavailable || f.took > 500*time.Millisecond {
			t.Fatalf("the third session's mode = %d (%v) after %s, want 503 within 500ms", f.status, f.err, f.took)
		}
		for _, route := range []string{"wait", "needs"} {
			status, body := do(t, "GET", e.s.base+"api/tasks/"+e.ids[third]+"/"+route, "", map[string]string{guard.CredentialHeader: e.cred})
			if status != 200 {
				t.Fatalf("a %s read with every mode slot held = %d %s, want 200", route, status, body)
			}
		}
		for i, ch := range held {
			modeNotInteractive(t, <-ch, modeStopped[i])
		}
		modeNotInteractive(t, <-e.fetchMode(e.ids[third]), third)
	})
}
