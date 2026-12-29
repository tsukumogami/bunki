package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// These tests read conversations end to end inside the test process: the
// real sources, a fake niwa found through PATH that lists one session, and a
// harness home holding that session's record, taken from testdata/harness or
// made by the case. Each case logs the items or the status it got, so a CI
// log shows them.

// convTaskID is the dispatch id the listing gives the session, and so the
// task's id.
const convTaskID = "dispatch-conversation"

// convEnv is where one case's session lives: the harness home bunki-core is
// given as CLAUDE_CONFIG_DIR, the workspace and instance niwa reports, the
// instance's name, the session's agent and its id.
type convEnv struct {
	home         string
	workspace    string
	instance     string
	instanceName string
	agent        string
	sessionID    string
}

func newConvEnv(t *testing.T) convEnv {
	t.Helper()
	root := t.TempDir()
	return convEnv{
		home:         filepath.Join(root, "claude-home"),
		workspace:    filepath.Join(root, "workspace"),
		instance:     filepath.Join(root, "workspace", "inst-1"),
		instanceName: "inst-1",
		agent:        "claude",
		sessionID:    fixture.SessionID,
	}
}

// recordPath is where the harness would write the session's record.
func (e convEnv) recordPath() string {
	return transcript.RecordPath(e.home, e.instance, e.sessionID)
}

// writeRecord writes data as the session's record and returns its path.
func (e convEnv) writeRecord(t *testing.T, data []byte) string {
	t.Helper()
	path := e.recordPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// harnessRecord reads testdata/harness/<name>.
func harnessRecord(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "testdata", "harness", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestConversationFixtures(t *testing.T) {
	fake := buildFake(t)

	t.Run("two turns", func(t *testing.T) {
		e := newConvEnv(t)
		e.writeRecord(t, harnessRecord(t, "record.jsonl"))
		wantConversation(t, conversation(t, fake, e), "ok", []string{
			`prompt a0000000-0000-4000-8000-000000000001 request=true 2026-11-30T10:00:05.12Z "Fix the flaky report export and add a test that covers <b>empty</b> reports."`,
			`burst a0000000-0000-4000-8000-000000000002 1 Read`,
			`closing a0000000-0000-4000-8000-000000000006 2026-11-30T10:01:00Z "The export now handles empty reports, and a test covers it."`,
			`prompt a0000000-0000-4000-8000-000000000008 request=false 2026-11-30T10:03:00Z "Also note the fix in the changelog."`,
			`burst a0000000-0000-4000-8000-000000000010 3 Grep,Edit`,
			`message a0000000-0000-4000-8000-000000000016 2026-11-30T10:03:20Z "Running the tests before I finish."`,
			`burst a0000000-0000-4000-8000-000000000017 1 Bash`,
			`closing a0000000-0000-4000-8000-000000000020 2026-11-30T10:05:00Z "The changelog now notes the export fix."`,
		})
	})

	t.Run("a turn before the first prompt", func(t *testing.T) {
		e := newConvEnv(t)
		e.writeRecord(t, harnessRecord(t, "before-prompt.jsonl"))
		wantConversation(t, conversation(t, fake, e), "ok", []string{
			`burst c0000000-0000-4000-8000-000000000001 2 Read`,
			`message c0000000-0000-4000-8000-000000000005 2026-11-30T12:00:05Z "Text said mid-turn, before more calls."`,
			`burst c0000000-0000-4000-8000-000000000006 1 Glob`,
			`no_closing start:no-closing`,
			`prompt c0000000-0000-4000-8000-000000000008 request=true 2026-11-30T12:00:08Z "Now write the summary."`,
			`closing c0000000-0000-4000-8000-000000000009 2026-11-30T12:00:09Z "Summary written."`,
			`prompt c0000000-0000-4000-8000-000000000010 request=false 2026-11-30T12:00:10Z "And push it."`,
			`burst c0000000-0000-4000-8000-000000000011 1 Bash`,
			`no_closing c0000000-0000-4000-8000-000000000010:no-closing`,
		})
	})

	t.Run("bookkeeping lines are left out", func(t *testing.T) {
		e := newConvEnv(t)
		e.writeRecord(t, harnessRecord(t, "bookkeeping.jsonl"))
		wantConversation(t, conversation(t, fake, e), "ok", []string{
			`prompt b0000000-0000-4000-8000-000000000001 request=true 2026-11-30T11:00:01Z "Tidy the build script."`,
			`burst b0000000-0000-4000-8000-000000000014 1 Bash`,
			`closing b0000000-0000-4000-8000-000000000017 2026-11-30T11:00:17Z "The build script is tidy."`,
		})
	})

	t.Run("a niwa dispatch instance name with '+' lists and reads", func(t *testing.T) {
		// niwa names a dispatched instance <config>+<slug>-<id>.
		e := newConvEnv(t)
		e.instanceName = "workspace+fix_report-8a97da33"
		e.instance = filepath.Join(e.workspace, e.instanceName)
		e.writeRecord(t, harnessRecord(t, "record.jsonl"))
		list := taskList(t, niwaDir(t, fake, sessionListing(t, e), nil, 0), nil)
		wantProblems(t, list)
		wantTasks(t, list, []string{convTaskID}, []string{fixture.TaskName})
		doc := conversation(t, fake, e)
		if doc.Status != "ok" || len(doc.Items) != 8 {
			t.Fatalf("status %q with %d items, want ok with 8", doc.Status, len(doc.Items))
		}
	})

	t.Run("a missing record is nothing recorded", func(t *testing.T) {
		e := newConvEnv(t)
		wantConversation(t, conversation(t, fake, e), "nothing_recorded", []string{})
	})

	t.Run("another session's record is nothing recorded", func(t *testing.T) {
		e := newConvEnv(t)
		e.sessionID = "99999999-9999-4999-8999-999999999999"
		e.writeRecord(t, harnessRecord(t, "record.jsonl"))
		wantConversation(t, conversation(t, fake, e), "nothing_recorded", []string{})
	})

	t.Run("another agent's record isn't opened", func(t *testing.T) {
		// The record is a FIFO, which any check of it would call
		// unreadable, so other_agent shows nothing looked at it.
		e := newConvEnv(t)
		e.agent = "codex"
		makeFIFO(t, e.recordPath())
		wantConversation(t, conversation(t, fake, e), "other_agent", []string{})
	})

	t.Run("a symlinked directory is unreadable", func(t *testing.T) {
		e := newConvEnv(t)
		path := e.recordPath()
		outside := t.TempDir()
		if err := os.WriteFile(filepath.Join(outside, filepath.Base(path)), harnessRecord(t, "record.jsonl"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(e.home, "projects"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Dir(path)); err != nil {
			t.Fatal(err)
		}
		wantUnreadable(t, conversation(t, fake, e), path, "outside the harness's projects directory")
	})

	t.Run("a .. in the instance path is unreadable", func(t *testing.T) {
		e := newConvEnv(t)
		e.instance = e.workspace + "/elsewhere/../inst-1"
		path := e.writeRecord(t, harnessRecord(t, "record.jsonl"))
		wantUnreadable(t, conversation(t, fake, e), path, `the instance path has a ".." segment`)
	})

	t.Run("a .. in the harness home is unreadable", func(t *testing.T) {
		e := newConvEnv(t)
		e.writeRecord(t, harnessRecord(t, "record.jsonl"))
		e.home += "/sub/.."
		wantUnreadable(t, conversation(t, fake, e), e.recordPath(), `the harness home has a ".." segment`)
	})

	t.Run("a symlinked record inside projects is unreadable", func(t *testing.T) {
		e := newConvEnv(t)
		path := e.recordPath()
		inside := filepath.Join(filepath.Dir(path), "real-record.jsonl")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(inside, harnessRecord(t, "record.jsonl"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(inside, path); err != nil {
			t.Fatal(err)
		}
		wantUnreadable(t, conversation(t, fake, e), path, "the record is a symlink")
	})

	t.Run("a FIFO record is unreadable at once", func(t *testing.T) {
		e := newConvEnv(t)
		path := e.recordPath()
		makeFIFO(t, path)
		doc, _, took := fetchConversation(t, fake, e, time.Second)
		logConversation(t, doc)
		t.Logf("answered in %s", took)
		wantUnreadable(t, doc, path, "isn't a regular file")
	})

	t.Run("an oversized line is said to be left out", func(t *testing.T) {
		e := newConvEnv(t)
		long := strings.Repeat("x", 16<<20)
		record := recordLines(t,
			personLine("p1", "2026-11-30T13:00:00Z", "Summarise the logs."),
			textLine("big", "2026-11-30T13:00:01Z", long),
			textLine("t1", "2026-11-30T13:00:02Z", "The logs are summarised."),
		)
		e.writeRecord(t, record)
		wantConversation(t, conversation(t, fake, e), "ok", []string{
			`prompt p1 request=true 2026-11-30T13:00:00Z "Summarise the logs."`,
			"omitted line@198",
			`closing t1 2026-11-30T13:00:02Z "The logs are summarised."`,
		})
	})
}

// TestConversationSpeed reads a 20 MB record five times each way and
// prints the medians: its latest window, which the page asks for first and
// which holds only the record's last items, and the whole record from its
// start, which is the most a read can ask for: a poll reads from the
// latest window's start, and an Earlier read from its window's start
// back. Every request runs the same stand-in niwa, started once before the
// timing: a program's first start took 80 ms on one Mac, which would count
// as reading time (#340). Each request still gets a handler of its own,
// since a handler keeps what it has read of a window asked for by its
// start. The race detector slows reading several times over, so under it
// the timing is skipped; the CI step that runs this test runs without it.
func TestConversationSpeed(t *testing.T) {
	if raceDetector {
		t.Skip("timed only without the race detector")
	}
	e := newConvEnv(t)
	record, turns := bigRecord(t, 20<<20)
	e.writeRecord(t, record)
	niwa := niwaDir(t, buildFake(t), sessionListing(t, e), nil, 0)
	// Not a spare read: without it the first timed run also pays for the
	// stand-in's first start.
	fetchConversationFrom(t, niwa, e, "", time.Minute)

	timed := func(query string, check func(pagedata.Conversation)) time.Duration {
		var runs []time.Duration
		for range 5 {
			doc, _, took := fetchConversationFrom(t, niwa, e, query, time.Minute)
			runs = append(runs, took)
			check(doc)
		}
		sort.Slice(runs, func(i, j int) bool { return runs[i] < runs[j] })
		median := runs[len(runs)/2]
		t.Logf("%.1f MB record, %d turns, %q: median of 5 runs %s (runs %v)", float64(len(record))/(1<<20), turns, query, median, runs)
		if median >= 2*time.Second {
			t.Fatalf("%q: median %s, want under 2s", query, median)
		}
		return median
	}

	// Both reads carry what's told of each call.
	wantCalls := func(doc pagedata.Conversation) {
		if l := doc.Items[len(doc.Items)-2].List; len(l) != 2 || l[1].State != pagedata.CallDone {
			t.Fatalf("the last turn's calls are %+v", l)
		}
	}

	// The latest window holds the default number of items, or the two more
	// it takes to reach a line a window can start at, and they're the
	// record's last.
	latest := timed("", func(doc pagedata.Conversation) {
		if n := len(doc.Items); doc.Status != "ok" || n < pagedata.DefaultWindow || n > pagedata.DefaultWindow+2 || !doc.Earlier {
			t.Fatalf("latest window: status %q with %d items (earlier %v), want ok with %d and more before them", doc.Status, n, doc.Earlier, pagedata.DefaultWindow)
		}
		last := fmt.Sprintf("Module %d is tidy, and its tests still pass.", turns-1)
		if got := doc.Items[len(doc.Items)-1].Text; got != last {
			t.Fatalf("the latest window ends with %q, want %q", got, last)
		}
		wantCalls(doc)
	})
	whole := timed("from=0", func(doc pagedata.Conversation) {
		if doc.Status != "ok" || len(doc.Items) != 3*turns || doc.Earlier {
			t.Fatalf("whole record: status %q with %d items, want ok with %d", doc.Status, len(doc.Items), 3*turns)
		}
		wantCalls(doc)
	})
	if latest*4 > whole {
		t.Fatalf("the latest window took %s, more than a quarter of the whole record's %s", latest, whole)
	}
}

// conversation fetches the session's conversation, waiting up to a minute,
// logs it and returns it.
func conversation(t *testing.T, fake string, e convEnv) pagedata.Conversation {
	t.Helper()
	doc, _, _ := fetchConversation(t, fake, e, time.Minute)
	logConversation(t, doc)
	return doc
}

// fetchConversation serves GET /api/tasks/<id>/conversation with the real
// sources, a fake niwa listing e's session and e's harness home, and checks
// the response against the committed schema and the watch loop's own read of
// the conversation (sameInStore). The request runs on its own
// goroutine, so a read that blocks fails the test after limit instead of
// hanging it. It returns the document, the body and how long the request
// took.
func fetchConversation(t *testing.T, fake string, e convEnv, limit time.Duration) (pagedata.Conversation, []byte, time.Duration) {
	t.Helper()
	return fetchConversationQuery(t, fake, e, "", limit)
}

// fetchConversationQuery is fetchConversation with a query, such as
// "from=0", on the request.
func fetchConversationQuery(t *testing.T, fake string, e convEnv, query string, limit time.Duration) (pagedata.Conversation, []byte, time.Duration) {
	t.Helper()
	return fetchConversationFrom(t, niwaDir(t, fake, sessionListing(t, e), nil, 0), e, query, limit)
}

// fetchConversationFrom is fetchConversationQuery with the stand-in niwa
// already in the directory niwa, so several requests can run the same one.
func fetchConversationFrom(t *testing.T, niwa string, e convEnv, query string, limit time.Duration) (pagedata.Conversation, []byte, time.Duration) {
	t.Helper()
	t.Setenv("CLAUDE_CONFIG_DIR", e.home)
	srv, cred := handlerServer(t, niwa, nil)
	h := srv.Handler()
	path := "/api/tasks/" + convTaskID + "/conversation"
	if query != "" {
		path += "?" + query
	}
	req := httptest.NewRequest("GET", "http://"+fixtureAddr+path, nil)
	req.Header.Set(guard.CredentialHeader, cred)

	rec := httptest.NewRecorder()
	done := make(chan time.Duration, 1)
	go func() {
		began := time.Now()
		h.ServeHTTP(rec, req)
		done <- time.Since(began)
	}()
	var took time.Duration
	select {
	case took = <-done:
	case <-time.After(limit):
		t.Fatalf("the conversation request didn't answer within %s", limit)
	}

	if rec.Code != 200 {
		t.Fatalf("GET conversation = %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.Bytes()
	checkConversationSchema(t, body)
	var doc pagedata.Conversation
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	stop := runWatch(srv)
	defer stop()
	sameInStore(t, h, cred, doc)
	return doc, body, took
}

// runWatch runs srv's watch loop until the returned function is called.
func runWatch(srv *api.Server) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		srv.Watch(ctx)
	}()
	return func() {
		cancel()
		<-done
	}
}

// servedPage serves h, for feeds, until the returned function is called.
func servedPage(h http.Handler) (page started, stop func()) {
	// h takes requests to fixtureAddr only, and this server has a port of its own.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = fixtureAddr
		h.ServeHTTP(w, r)
	}))
	return started{base: server.URL + "/", origin: "http://" + fixtureAddr}, func() {
		server.CloseClientConnections() // Close waits for the feed.
		server.Close()
	}
}

// sameInStore opens the session of doc, which the conversation route answered,
// in a window of a feed of h, whose watch loop runs, and checks that the store's
// entry, as the feed gives it, has what the route gives. A window asks for doc's
// start: the entry starts there, or where the latest window does when that's
// earlier, and the route is asked for the same.
func sameInStore(t *testing.T, h http.Handler, cred string, doc pagedata.Conversation) {
	t.Helper()
	page, stop := servedPage(h)
	defer stop()

	// The feed is there before the session is opened, and the session is closed
	// before the feed ends. So it's a person who opens it each time, and the
	// record is read anew: a new feed gets what was kept, which may be older.
	feed := page.feed(t, cred, window("", ""))
	shows := func(w map[string]any) {
		t.Helper()
		headers := map[string]string{"Origin": page.origin, guard.CredentialHeader: cred}
		if code, answer := do(t, "PUT", page.base+"api/feed/"+feed.id+"/interest", interestOf(t, w), headers); code != 204 {
			t.Fatalf("telling what the window shows got %d %s", code, answer)
		}
	}
	defer shows(window("", ""))
	key := string(store.TalkKey(convTaskID))
	var talk store.Talk
	there := false
	until := func(what string, ok func() bool) {
		t.Helper()
		feed.until(what, func(line feedLineOf) bool {
			if line.Whole || slices.Contains(line.Drop, key) {
				talk, there = store.Talk{}, false
			}
			if tail, sent := line.Talks[key]; sent {
				items := append(talk.Items[:tail.Keep:tail.Keep], tail.Items...)
				talk, there = tail.Head, true
				talk.Items = items
			}
			return there && ok()
		})
	}
	shown := window("", convTaskID)
	shows(shown)
	until("the conversation's entry", func() bool { return true })
	if talk.Status != doc.Status || talk.Error != doc.Error {
		t.Fatalf("the store's entry says %q, %q and the route %q, %q", talk.Status, talk.Error, doc.Status, doc.Error)
	}
	if doc.Status != pagedata.StatusOK {
		return
	}
	at, err := strconv.ParseInt(doc.Start, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if at < *talk.Start {
		shown["start"], shown["record"] = at, talk.Record
		shows(shown)
		until("the earlier start", func() bool { return *talk.Start == at })
	}

	req := httptest.NewRequest("GET", fmt.Sprintf("http://%s/api/tasks/%s/conversation?from=%d", fixtureAddr, convTaskID, *talk.Start), nil)
	req.Header.Set(guard.CredentialHeader, cred)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var want pagedata.Conversation
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &want) != nil {
		t.Fatalf("GET conversation = %d: %s", rec.Code, rec.Body.String())
	}
	got := make([]pagedata.Item, len(talk.Items))
	last := *talk.Start
	for i, it := range talk.Items {
		got[i] = it.Item
		switch line := it.Kind == pagedata.KindPermission; {
		case line != (it.At == nil):
			t.Fatalf("the store has the item %s of kind %s at %v", it.ID, it.Kind, it.At)
		case !line && *it.At < last:
			t.Fatalf("the store has the item %s at %d, after one at %d", it.ID, *it.At, last)
		case !line:
			last = *it.At
		}
	}
	if a, b := string(mustJSON(t, got)), string(mustJSON(t, want.Items)); a != b || talk.Earlier != want.Earlier {
		t.Fatalf("the store has the items\n  %s\nand the route\n  %s", a, b)
	}
}

// sessionListing prints what `niwa sessions --json` prints for e's one
// session.
func sessionListing(t *testing.T, e convEnv) []byte {
	t.Helper()
	session := map[string]any{
		"dispatch_id":    convTaskID,
		"session_id":     e.sessionID,
		"short_id":       e.sessionID[:8],
		"session_name":   fixture.TaskName,
		"instance_name":  e.instanceName,
		"instance_path":  e.instance,
		"workspace_root": e.workspace,
		"agent":          e.agent,
	}
	row := map[string]any{
		"session":      session,
		"exists":       "yes",
		"has_instance": true,
		"created":      "2026-11-30T10:00:00Z",
	}
	workspace := map[string]any{"root": e.workspace, "names": []string{"workspace"}, "state": "ok"}
	doc := map[string]any{
		"schema":     "niwa.session.list/v1",
		"workspaces": []any{workspace},
		"sessions":   []any{row},
	}
	return append(mustJSON(t, doc), '\n')
}

// itemLines writes each item as one line, so a case can compare a whole
// conversation at once and the log shows it.
func itemLines(items []pagedata.Item) []string {
	out := []string{}
	for _, it := range items {
		switch it.Kind {
		case pagedata.KindPrompt:
			request := it.Request != nil && *it.Request
			out = append(out, fmt.Sprintf("prompt %s request=%v %s %q", it.ID, request, it.Time, it.Text))
		case pagedata.KindBurst:
			out = append(out, fmt.Sprintf("burst %s %d %s", it.ID, it.Calls, strings.Join(it.Tools, ",")))
		case pagedata.KindClosing, pagedata.KindMessage:
			out = append(out, fmt.Sprintf("%s %s %s %q", it.Kind, it.ID, it.Time, it.Text))
		default:
			out = append(out, it.Kind+" "+it.ID)
		}
	}
	return out
}

func logConversation(t *testing.T, doc pagedata.Conversation) {
	t.Helper()
	t.Logf("task %s %q: status %s, %d items", doc.Task.ID, doc.Task.Name, doc.Status, len(doc.Items))
	if doc.Error != "" {
		t.Logf("  error: %s", doc.Error)
	}
	for _, line := range itemLines(doc.Items) {
		t.Logf("  %s", line)
	}
}

func wantConversation(t *testing.T, doc pagedata.Conversation, status string, items []string) {
	t.Helper()
	if doc.Task.ID != convTaskID || doc.Task.Name != fixture.TaskName {
		t.Fatalf("task = %+v, want %s named %s", doc.Task, convTaskID, fixture.TaskName)
	}
	if doc.Status != status {
		t.Fatalf("status = %q (error %q), want %q", doc.Status, doc.Error, status)
	}
	if got := itemLines(doc.Items); !reflect.DeepEqual(got, items) {
		t.Fatalf("items:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(items, "\n  "))
	}
}

// wantUnreadable checks doc is unreadable, has no items, and has an error
// naming path and containing reason.
func wantUnreadable(t *testing.T, doc pagedata.Conversation, path, reason string) {
	t.Helper()
	if doc.Status != "unreadable" || len(doc.Items) != 0 {
		t.Fatalf("status = %q with %d items, want unreadable with none", doc.Status, len(doc.Items))
	}
	if !strings.Contains(doc.Error, path) || !strings.Contains(doc.Error, reason) {
		t.Fatalf("error = %q, want it to name %s and say %q", doc.Error, path, reason)
	}
}

func makeFIFO(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
}

// personLine, textLine, toolLine and resultLine build record lines of the
// fixture session.
func personLine(id, at, text string) map[string]any {
	l := recordLine("user", id, at, text)
	l["origin"] = map[string]any{"kind": "human"}
	return l
}

func textLine(id, at, text string) map[string]any {
	block := map[string]any{"type": "text", "text": text}
	return recordLine("assistant", id, at, []any{block})
}

func toolLine(id, at, name string, input map[string]any) map[string]any {
	block := map[string]any{"type": "tool_use", "id": "toolu_" + id, "name": name, "input": input}
	return recordLine("assistant", id, at, []any{block})
}

func resultLine(id, at, content string) map[string]any {
	block := map[string]any{"type": "tool_result", "tool_use_id": "toolu_" + id, "content": content}
	return recordLine("user", id, at, []any{block})
}

// recordLine is a line of type typ in the fixture session whose message
// holds content.
func recordLine(typ, id, at string, content any) map[string]any {
	return map[string]any{
		"type":      typ,
		"uuid":      id,
		"sessionId": fixture.SessionID,
		"timestamp": at,
		"message":   map[string]any{"role": typ, "content": content},
	}
}

// recordLines encodes lines as a record, one JSON object per line, each
// ending in a newline.
func recordLines(t *testing.T, lines ...map[string]any) []byte {
	t.Helper()
	var out []byte
	for _, l := range lines {
		out = append(out, mustJSON(t, l)...)
		out = append(out, '\n')
	}
	return out
}

// bigRecord builds a record of at least size bytes from whole turns, each a
// prompt, a Read and an Edit with their results, and closing text, the
// results making up most of it as they do in real records. It returns the
// record and the number of turns.
func bigRecord(t *testing.T, size int) ([]byte, int) {
	t.Helper()
	output := strings.Repeat("a line of tool output that the page never shows\n", 160)
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	var out []byte
	turns := 0
	for len(out) < size {
		at := start.Add(time.Duration(turns) * time.Minute).Format(time.RFC3339)
		id := func(n int) string { return fmt.Sprintf("%08d-0000-4000-8000-%012d", turns, n) }
		out = append(out, recordLines(t,
			personLine(id(1), at, fmt.Sprintf("Request number %d: tidy the next module.", turns)),
			toolLine(id(2), at, "Read", map[string]any{"file_path": fmt.Sprintf("/ws/inst/module%d.go", turns)}),
			ofCall(resultLine(id(3), at, output), "toolu_"+id(2)),
			toolLine(id(4), at, "Edit", map[string]any{"file_path": fmt.Sprintf("/ws/inst/module%d.go", turns), "old_string": "a", "new_string": "b"}),
			ofCall(resultLine(id(5), at, output[:len(output)/4]), "toolu_"+id(4)),
			textLine(id(6), at, fmt.Sprintf("Module %d is tidy, and its tests still pass.", turns)),
		)...)
		turns++
	}
	return out, turns
}

// checkConversationSchema validates a response against
// schema/bunki.conversation.v1.json, and checks the schema refuses the same
// response with a required field taken out.
func checkConversationSchema(t *testing.T, body []byte) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "schema", "bunki.conversation.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	if err := validateSchema(schema, doc, "$"); err != nil {
		t.Fatalf("the response doesn't match the schema: %v\n%.2000s", err, body)
	}

	delete(doc, "status")
	if validateSchema(schema, doc, "$") == nil {
		t.Fatal("the schema accepted a response with no status")
	}
	if items, _ := doc["items"].([]any); len(items) > 0 {
		var again map[string]any
		if err := json.Unmarshal(body, &again); err != nil {
			t.Fatal(err)
		}
		delete(again["items"].([]any)[0].(map[string]any), "kind")
		if validateSchema(schema, again, "$") == nil {
			t.Fatal("the schema accepted an item with no kind")
		}
	}
}
