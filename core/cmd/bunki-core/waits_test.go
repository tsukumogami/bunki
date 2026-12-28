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

// checkWaitSchema validates a response against schema/bunki.wait.v1.json,
// and checks the schema refuses the same response with its status taken
// out and with a status it doesn't know.
func checkWaitSchema(t *testing.T, body []byte) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "schema", "bunki.wait.v1.json"))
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
	doc["status"] = "running"
	if validateSchema(schema, doc, "$") == nil {
		t.Fatal("the schema accepted a status it doesn't know")
	}
}

// The sessions the wait fixtures list: five stopped at their turn, each with
// a harness id koto takes, one stopped whose id holds a '.', which niwa
// takes and koto doesn't, and one working.
const (
	waitWorking = "wait-working"
	waitDotted  = "wait-dotted"
)

var waitStopped = []string{"wait-a", "wait-b", "wait-c", "wait-d", "wait-e"}

// waitsEnv is one bunki-core serving the wait fixtures with both fakes on
// PATH, the fake koto answering every wait read with fixture.WaitChecks.
type waitsEnv struct {
	stepsEnv
	ids map[string]string // task id by session name
	sid map[string]string // harness session id by session name
}

func newWaitsEnv(t *testing.T) waitsEnv {
	t.Helper()
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	turnEnded := []string{markPrompt, markReply, markTurnEnd}
	sessions := []markSession{
		{id: "b2000000-0000-4000-8000-000000000010", name: waitWorking, pid: 4210, status: "busy", lines: []string{markPrompt, markReply}},
		{id: "b2000000.0000-4000-8000-000000000011", name: waitDotted, pid: 4211, status: "idle", lines: turnEnded},
	}
	for i, name := range waitStopped {
		sessions = append(sessions, markSession{id: "b2000000-0000-4000-8000-00000000000" + string(rune('1'+i)), name: name, pid: 4201 + i, status: "idle", lines: turnEnded})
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
	s := start(t, l, l.Path())
	cred := s.exchange(t)
	ids := map[string]string{}
	for name, e := range s.entriesByName(t, cred) {
		ids[name] = e.ID
	}
	e := waitsEnv{stepsEnv: stepsEnv{l: l, s: s, cred: cred}, ids: ids, sid: sid}
	marks := s.marksByName(t, cred)
	for _, name := range append([]string{waitDotted}, waitStopped...) {
		if marks[name] != pagedata.MarkYourTurn {
			t.Fatalf("%s is marked %q, want your_turn", name, marks[name])
		}
	}
	if marks[waitWorking] != pagedata.MarkWorking {
		t.Fatalf("%s is marked %q, want working", waitWorking, marks[waitWorking])
	}
	return e
}

// koto has the fake koto answer every wait read with stdout and exit code,
// and, when set, wait sleep seconds first. The files go when the subtest
// ends, leaving fixture.WaitChecks.
func (e waitsEnv) koto(t *testing.T, stdout string, exit, sleep int) {
	t.Helper()
	e.kotoFiles(t, "wait.", stdout, exit, sleep, false)
	t.Cleanup(func() {
		_ = os.WriteFile(filepath.Join(e.l.KotoDir, "wait.stdout.txt"), []byte(fixture.WaitChecks+"\n"), 0o600)
	})
}

// wait reads the named session's wait, checks it against the schema and
// returns it with the koto calls the read made.
func (e waitsEnv) wait(t *testing.T, name string) (map[string]any, string, []fixture.Call) {
	t.Helper()
	before := len(e.kotoCalls(t))
	status, body := do(t, "GET", e.s.base+"api/tasks/"+e.ids[name]+"/wait", "", map[string]string{guard.CredentialHeader: e.cred})
	if status != 200 {
		t.Fatalf("wait of %s = %d: %s", name, status, body)
	}
	checkWaitSchema(t, body)
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	return doc, string(body), e.kotoCalls(t)[before:]
}

// TestWaitRouteStatuses reads stopped sessions' waits through the route
// against the fake koto, one fixture for each row of the mapping from
// koto's answer to the document's status, and checks a session koto can't
// be given, or one that isn't stopped, runs no koto.
func TestWaitRouteStatuses(t *testing.T) {
	e := newWaitsEnv(t)
	name := waitStopped[0]
	unseen := strings.Replace(fixture.WaitChecks, `"activity_hook":"seen"`, `"activity_hook":"unseen"`, 1)
	for _, c := range []struct {
		name   string
		stdout string
		exit   int
		sleep  int
		want   string
	}{
		{"exit 2 is update_koto", "", 2, 0, pagedata.WaitUpdateKoto},
		{"exit 1 unknown_session is unreadable", `{"v":1,"error":{"code":"unknown_session","message":"no such session"}}`, 1, 0, pagedata.WaitUnreadable},
		{"exit 1 no_anchor is unreadable", `{"v":1,"error":{"code":"no_anchor","message":"no anchor"}}`, 1, 0, pagedata.WaitUnreadable},
		{"exit 3 is unreadable", `{"v":1,"error":{"code":"store_unreadable","message":"x"}}`, 3, 0, pagedata.WaitUnreadable},
		{"an answer that isn't an object is unreadable", `["v",1]`, 0, 0, pagedata.WaitUnreadable},
		{"an answer that isn't JSON is unreadable", `not json`, 0, 0, pagedata.WaitUnreadable},
		{"an error member is unreadable", strings.Replace(fixture.WaitChecks, `"needs":[]`, `"needs":[],"error":{"code":"x","message":"y"}`, 1), 0, 0, pagedata.WaitUnreadable},
		{"v 2 is unreadable", strings.Replace(fixture.WaitChecks, `"v":1`, `"v":2`, 1), 0, 0, pagedata.WaitUnreadable},
		{"a reason outside koto's eight is unreadable", strings.Replace(fixture.WaitChecks, `"reason":"koto"`, `"reason":"sleeping"`, 1), 0, 0, pagedata.WaitUnreadable},
		{"armed not a boolean is unreadable", strings.Replace(fixture.WaitChecks, `"armed":true`, `"armed":1`, 1), 0, 0, pagedata.WaitUnreadable},
		{"over 1 MiB is unreadable", strings.Replace(fixture.WaitChecks, `"needs":[]`, `"needs":[],"pad":"`+strings.Repeat("x", 1<<20)+`"`, 1), 0, 0, pagedata.WaitUnreadable},
		{"still running at 3 s is unreadable", fixture.WaitChecks, 0, 4, pagedata.WaitUnreadable},
		{"unseen wait in effect is unconfirmed", unseen, 0, 0, pagedata.WaitUnconfirmed},
	} {
		t.Run(c.name, func(t *testing.T) {
			e.koto(t, c.stdout+"\n", c.exit, c.sleep)
			_, body, calls := e.wait(t, name)
			if body != `{"status":"`+c.want+`"}`+"\n" && body != `{"status":"`+c.want+`"}` {
				t.Fatalf("wait = %s, want status %s alone", body, c.want)
			}
			if len(calls) != 1 || !slices.Equal(calls[0].Args, fixture.WaitArgs(e.sid[name])) {
				t.Fatalf("koto calls = %+v, want one wait read", calls)
			}
		})
	}

	// koto v0.56.1 writes host for a wait the host ends itself; it reads as
	// seen, ok with the wait in effect.
	t.Run("a host-ended wait in effect is ok", func(t *testing.T) {
		e.koto(t, fixture.WaitChecksHost+"\n", 0, 0)
		doc, body, _ := e.wait(t, name)
		if doc["status"] != pagedata.WaitOK || !strings.Contains(body, `"activity_hook":"host"`) {
			t.Fatalf("wait = %s, want ok carrying activity_hook host", body)
		}
	})

	t.Run("ok with strings shown", func(t *testing.T) {
		e.koto(t, strings.Replace(fixture.WaitChecks, `"lint"`, `"lint\u202e"`, 1)+"\n", 0, 0)
		doc, body, calls := e.wait(t, name)
		if doc["status"] != pagedata.WaitOK || !strings.Contains(body, `"lint\\u202e"`) {
			t.Fatalf("wait = %s, want ok with U+202E shown as \\u202e", body)
		}
		if len(calls) != 1 {
			t.Fatalf("koto calls = %+v, want one", calls)
		}
	})

	// A session's own folder, wait-at/<id>, answers its read alone: the
	// other session's read still gets the shared wait. files.
	t.Run("a session's own answer", func(t *testing.T) {
		own := waitStopped[1]
		if err := fixture.SetWaitAt(e.l.KotoDir, e.sid[own], fixture.NeedsReply{Stdout: unseen}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(filepath.Join(e.l.KotoDir, "wait-at")) })
		_, body, calls := e.wait(t, own)
		if !strings.HasPrefix(body, `{"status":"unconfirmed"}`) || len(calls) != 1 || !slices.Equal(calls[0].Args, fixture.WaitArgs(e.sid[own])) {
			t.Fatalf("wait of %s = %s with koto calls %+v, want unconfirmed from its own folder after one read", own, body, calls)
		}
		doc, body, _ := e.wait(t, name)
		if doc["status"] != pagedata.WaitOK {
			t.Fatalf("wait of %s = %s, want the shared ok answer", name, body)
		}
	})

	t.Run("a harness id koto refuses", func(t *testing.T) {
		_, body, calls := e.wait(t, waitDotted)
		if !strings.HasPrefix(body, `{"status":"unreadable"}`) || len(calls) != 0 {
			t.Fatalf("wait = %s with koto calls %+v, want unreadable and no koto", body, calls)
		}
	})

	t.Run("Working session is not_stopped without koto", func(t *testing.T) {
		_, body, calls := e.wait(t, waitWorking)
		if !strings.HasPrefix(body, `{"status":"not_stopped"}`) || len(calls) != 0 {
			t.Fatalf("wait = %s with koto calls %+v, want not_stopped and no koto", body, calls)
		}
	})
}

type waitFetched struct {
	status int
	body   string
	err    error
	took   time.Duration
}

// fetchWait reads task id's wait without failing the test, so it can run
// beside other reads; the answer arrives on the channel.
func (e waitsEnv) fetchWait(id string) chan waitFetched {
	out := make(chan waitFetched, 1)
	go func() {
		began := time.Now()
		req, err := http.NewRequestWithContext(context.Background(), "GET", e.s.base+"api/tasks/"+id+"/wait", nil)
		if err != nil {
			out <- waitFetched{err: err}
			return
		}
		req.Header.Set(guard.CredentialHeader, e.cred)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			out <- waitFetched{err: err, took: time.Since(began)}
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		out <- waitFetched{status: resp.StatusCode, body: string(body), err: err, took: time.Since(began)}
	}()
	return out
}

func waitOK(t *testing.T, f waitFetched, name string) {
	t.Helper()
	if f.err != nil || f.status != 200 || !strings.HasPrefix(f.body, `{"status":"ok"`) {
		t.Fatalf("wait of %s = %d %s (%v), want ok", name, f.status, f.body, f.err)
	}
}

// TestWaitRouteSharesReads checks that requests for one session made while
// its koto read runs share it, and that only reads that start koto count
// against the four wait slots, so a fifth session gets 503 at once while
// they're taken, and its needs and steps reads, counted apart, still
// answer.
func TestWaitRouteSharesReads(t *testing.T) {
	e := newWaitsEnv(t)

	t.Run("three requests for one session share one koto run", func(t *testing.T) {
		e.koto(t, fixture.WaitChecks+"\n", 0, 1)
		name := waitStopped[0]
		before := len(e.kotoCalls(t))
		a := e.fetchWait(e.ids[name])
		e.waitKotoCalls(t, before+1)
		b := e.fetchWait(e.ids[name])
		c := e.fetchWait(e.ids[name])
		waitOK(t, <-a, name)
		waitOK(t, <-b, name)
		waitOK(t, <-c, name)
		calls := e.kotoCalls(t)[before:]
		if len(calls) != 1 || !slices.Equal(calls[0].Args, fixture.WaitArgs(e.sid[name])) || calls[0].Dir != "/" {
			t.Fatalf("koto calls = %+v, want one wait read from /", calls)
		}
	})

	t.Run("a fifth session gets 503 at once while four reads hold the slots", func(t *testing.T) {
		e.koto(t, fixture.WaitChecks+"\n", 0, 2)
		before := len(e.kotoCalls(t))
		var held []chan waitFetched
		for _, name := range waitStopped[:4] {
			held = append(held, e.fetchWait(e.ids[name]))
		}
		e.waitKotoCalls(t, before+4)
		fifth := waitStopped[4]
		f := <-e.fetchWait(e.ids[fifth])
		if f.err != nil || f.status != http.StatusServiceUnavailable || f.took > 500*time.Millisecond {
			t.Fatalf("the fifth session's wait = %d (%v) after %s, want 503 within 500ms", f.status, f.err, f.took)
		}
		for _, route := range []string{"needs", "steps"} {
			status, body := do(t, "GET", e.s.base+"api/tasks/"+e.ids[fifth]+"/"+route, "", map[string]string{guard.CredentialHeader: e.cred})
			if status != 200 {
				t.Fatalf("a %s read with every wait slot held = %d %s, want 200", route, status, body)
			}
		}
		for i, ch := range held {
			waitOK(t, <-ch, waitStopped[i])
		}
		waitOK(t, <-e.fetchWait(e.ids[fifth]), fifth)
	})
}

// okKeys are the members of an ok wait document, and no others.
var okKeys = []string{"armed", "needs", "reason", "session", "status", "wait"}

// TestWaitRouteOK reads the ok rows of the mapping: koto's answer is passed
// on with every member, whatever the wait holds, and a session item naming
// a listed session by its anchor carries that session's task id.
func TestWaitRouteOK(t *testing.T) {
	e := newWaitsEnv(t)
	name := waitStopped[0]
	ended := strings.Replace(fixture.WaitChecks, `"ended_at":null`, `"ended_at":"2026-12-17T20:45:00Z"`, 1)
	other := waitStopped[1]
	// noWait is fixture.WaitChecks with its wait taken out.
	waitAt := strings.Index(fixture.WaitChecks, `"wait":{`)
	noWait := fixture.WaitChecks[:waitAt] + `"wait":null` + fixture.WaitChecks[strings.Index(fixture.WaitChecks, `,"needs"`):]
	for _, c := range []struct {
		name   string
		stdout string
		check  func(t *testing.T, doc map[string]any)
	}{
		{"wait null is ok", noWait, func(t *testing.T, doc map[string]any) {
			if doc["wait"] != nil {
				t.Fatalf("wait = %v, want null", doc["wait"])
			}
		}},
		{"ended wait is ok", ended, func(t *testing.T, doc map[string]any) {
			w, _ := doc["wait"].(map[string]any)
			if w == nil || w["ended_at"] != "2026-12-17T20:45:00Z" {
				t.Fatalf("wait = %v, want the ended wait", doc["wait"])
			}
		}},
		{"ended wait marked unseen is ok", strings.Replace(ended, `"activity_hook":"seen"`, `"activity_hook":"unseen"`, 1), func(t *testing.T, doc map[string]any) {
			w, _ := doc["wait"].(map[string]any)
			if w == nil || w["activity_hook"] != "unseen" {
				t.Fatalf("wait = %v, want the ended unseen wait", doc["wait"])
			}
		}},
		{"session null is ok", strings.Replace(fixture.WaitChecks, `"session":"anchor-`+fixture.SessionID+`"`, `"session":null`, 1), func(t *testing.T, doc map[string]any) {
			if v, ok := doc["session"]; !ok || v != nil {
				t.Fatalf("session = %v (%v), want null", v, ok)
			}
		}},
		{"a session item naming a listed session carries its task id", strings.Replace(fixture.WaitChecks, `{"kind":"checks","checks":["build","lint"],"met":"unknown"}`,
			`{"kind":"session","sessions":["anchor-`+e.sid[other]+`","anchor-somewhere-else"],"met":false}`, 1), func(t *testing.T, doc map[string]any) {
			item := doc["wait"].(map[string]any)["items"].([]any)[0].(map[string]any)
			ss := item["sessions"].([]any)
			first, second := ss[0].(map[string]any), ss[1].(map[string]any)
			if first["name"] != "anchor-"+e.sid[other] || first["task"] != e.ids[other] {
				t.Fatalf("first session = %v, want its name and task id %s", first, e.ids[other])
			}
			if _, ok := second["task"]; ok || second["name"] != "anchor-somewhere-else" {
				t.Fatalf("second session = %v, want koto's name alone", second)
			}
		}},
		{"an item of a kind bunki doesn't know is kept", strings.Replace(fixture.WaitChecks, `{"kind":"checks","checks":["build","lint"],"met":"unknown"}`,
			`{"kind":"webhook","url":"https://example.invalid","met":false}`, 1), func(t *testing.T, doc map[string]any) {
			items := doc["wait"].(map[string]any)["items"].([]any)
			if len(items) != 1 || items[0].(map[string]any)["kind"] != "webhook" || items[0].(map[string]any)["met"] != false {
				t.Fatalf("items = %v, want the webhook item kept", items)
			}
		}},
		{"a wait for a time carries that time", strings.Replace(fixture.WaitChecks, `{"kind":"checks","checks":["build","lint"],"met":"unknown"}`,
			`{"kind":"time","at":"2026-12-18T09:30:00Z","met":false}`, 1), func(t *testing.T, doc map[string]any) {
			items := doc["wait"].(map[string]any)["items"].([]any)
			if len(items) != 1 || items[0].(map[string]any)["kind"] != "time" || items[0].(map[string]any)["at"] != "2026-12-18T09:30:00Z" {
				t.Fatalf("items = %v, want the time item with its time", items)
			}
		}},
		{"a stop with nothing to wake it says so and why", fixture.NoWait("anchor-" + fixture.SessionID), func(t *testing.T, doc map[string]any) {
			if doc["armed"] != false || doc["reason"] != "none-declared" || doc["wait"] != nil {
				t.Fatalf("wait = %v, want nothing armed, for the reason koto gave", doc)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e.koto(t, c.stdout+"\n", 0, 0)
			doc, body, calls := e.wait(t, name)
			if doc["status"] != pagedata.WaitOK {
				t.Fatalf("wait = %s, want ok", body)
			}
			var keys []string
			for k := range doc {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			if !slices.Equal(keys, okKeys) {
				t.Fatalf("members = %v, want %v", keys, okKeys)
			}
			if len(calls) != 1 || !slices.Equal(calls[0].Args, fixture.WaitArgs(e.sid[name])) {
				t.Fatalf("koto calls = %+v, want one wait read", calls)
			}
			c.check(t, doc)
		})
	}
}
