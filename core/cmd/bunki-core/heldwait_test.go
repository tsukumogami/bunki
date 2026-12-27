package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/hookclient"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// deliveredTexts is a niwa that takes every message, and the texts it got.
type deliveredTexts struct{ texts []string }

func (d *deliveredTexts) Retask(_ context.Context, _ string, _ niwarun.Target, prompt niwarun.Prompt) niwarun.Answer {
	d.texts = append(d.texts, prompt.Arg())
	return niwarun.Answer{Outcome: niwarun.Delivered}
}

// TestHeldMessageKeepsANewRequest runs the delivery loop bunki-core wires
// for one pass over a message that's due. The session's turn has ended when
// its mark is read, and it starts waiting on a person before the message goes
// out: by its status record, by a permission request bunki holds or by a question
// it shows. Or its record stops being readable, when it may be waiting. The last
// case is a session that doesn't start waiting.
func TestHeldMessageKeepsANewRequest(t *testing.T) {
	for _, c := range []struct {
		name                          string
		record, request, asks, unread bool
	}{
		{name: "its record reads waiting", record: true},
		{name: "bunki holds a permission request", request: true},
		{name: "bunki shows a question", asks: true},
		{name: "its record can't be read", unread: true},
		{name: "it isn't waiting"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newConvEnv(t)
			t.Setenv("CLAUDE_CONFIG_DIR", e.home)
			if err := os.MkdirAll(filepath.Join(e.home, "sessions"), 0o700); err != nil {
				t.Fatal(err)
			}
			writeStatus := func(status string) {
				t.Helper()
				body := fmt.Sprintf(`{"sessionId":%q,"status":%q,"waitingFor":"input needed","statusUpdatedAt":%d}`,
					e.sessionID, status, time.Now().Add(-time.Minute).UnixMilli())
				if err := os.WriteFile(filepath.Join(e.home, "sessions", "4100.json"), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			writeStatus("idle")

			dir, err := appdata.Open(filepath.Join(t.TempDir(), "data"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = dir.Close() })
			store, err := held.Load(dir, func() ([]string, error) { return []string{e.workspace}, nil })
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.Hold(held.Task{ID: convTaskID, SessionID: e.sessionID, Target: e.sessionID, Workspace: e.workspace, Name: fixture.TaskName}, "heron"); err != nil {
				t.Fatal(err)
			}

			g, err := guard.New(fixtureAddr)
			if err != nil {
				t.Fatal(err)
			}
			srv, loop, marker := newServer(g, nil, niwarun.Runner{}, niwarun.VersionReady, store)
			table, raise := hookedTable(t, e.sessionID)
			srv.SetRequests(table)
			marker.SetHeld(table.Card)

			niwa := &deliveredTexts{}
			loop.Niwa = niwa
			loop.Tasks = func(context.Context) ([]tasks.Task, bool) {
				return []tasks.Task{{
					Entry:   pagedata.TaskEntry{ID: convTaskID, WorkspaceRoot: e.workspace},
					Session: tasks.Session{SessionID: e.sessionID, WorkspaceRoot: e.workspace, Agent: e.agent, Exists: "yes"},
				}}, true
			}
			// The loop ends after its first pass: everything below runs on
			// this goroutine but the send, which Run waits for.
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			readMark, read := loop.Mark, false
			loop.Mark = func(task tasks.Task) string {
				if read {
					return pagedata.MarkWaiting
				}
				read = true
				mark := readMark(task)
				if mark != pagedata.MarkYourTurn {
					t.Errorf("the session's mark is %q before it starts waiting, want %q", mark, pagedata.MarkYourTurn)
				}
				if c.record {
					writeStatus("waiting")
				}
				if c.request {
					raise()
				}
				if c.asks {
					table.Viewed(convTaskID, e.sessionID)
					raise(`{"questions":[{"question":"Which one?","header":"Pick","options":[{"label":"A"},{"label":"B"}],"multiSelect":false}]}`)
				}
				if c.unread {
					if err := os.WriteFile(filepath.Join(e.home, "sessions", "4100.json"), []byte(`{"sess`), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				cancel()
				return mark
			}
			loop.Run(ctx)

			got := store.All()[convTaskID]
			if !c.record && !c.request && !c.asks && !c.unread {
				if len(niwa.texts) != 1 || niwa.texts[0] != "heron" || got.State != pagedata.HeldDelivered {
					t.Fatalf("niwa got %q and the message is %+v, want it sent once and delivered", niwa.texts, got)
				}
				return
			}
			if len(niwa.texts) != 0 {
				t.Errorf("the session started waiting on a person, and the message is sent all the same: %q", niwa.texts)
			}
			if got.State != pagedata.HeldWaiting || got.Text != "heron" || got.LastAttempt != "" {
				t.Errorf("the message is %+v, want it still held with no try counted", got)
			}
			if c.request {
				// The table counts looks from when a card is first shown,
				// and closes it after two that show no wait. Nothing has
				// shown this one, the check before the send included.
				id := table.Pending(convTaskID)
				for _, after := range []time.Duration{2, 4} {
					table.Observe(e.sessionID, time.Now().Add(after*permreq.ReadingGap), false, true)
				}
				if id == "" || table.Pending(convTaskID) != id {
					t.Error("the request closed, so the check before the send counted as showing its card")
				}
			}
		})
	}
}

// TestTheLastLookBesideTheWatchLoop has the delivery loop's last look asked
// again and again, by the record and by a held request, while the watch loop
// bunki-core wires marks the same session through the same marker. It says
// waiting exactly when one of the two does. The watch loop alone then closes
// the request, since no page reads anything here.
func TestTheLastLookBesideTheWatchLoop(t *testing.T) {
	e := newConvEnv(t)
	t.Setenv("CLAUDE_CONFIG_DIR", e.home)
	record := func(status string) {
		t.Helper()
		if err := fixture.ProcessRecord(e.home, 4100, e.sessionID, status, "permission prompt"); err != nil {
			t.Fatal(err)
		}
	}
	record("busy")
	g, err := guard.New(fixtureAddr)
	if err != nil {
		t.Fatal(err)
	}
	path := niwaDir(t, buildFake(t), sessionListing(t, e), nil, 0)
	srv, loop, marker := newServer(g, nil, niwarun.Runner{SearchPath: []string{path}}, niwarun.VersionReady, nil)
	table, raise := hookedTable(t, e.sessionID)
	holdRequests(srv, marker, table)

	ctx, cancel := context.WithCancel(context.Background())
	watching := make(chan struct{})
	go func() { defer close(watching); srv.Watch(ctx) }()
	defer func() { cancel(); <-watching }()
	listed, ok := loop.Tasks(ctx)
	if !ok || len(listed) != 1 {
		t.Fatalf("niwa lists %+v (%v), want the one session", listed, ok)
	}
	look := func(what string, want bool, long time.Duration) {
		t.Helper()
		for end := time.Now().Add(long); time.Now().Before(end); time.Sleep(time.Millisecond) {
			if got := loop.Waiting(listed[0]); got != want {
				t.Fatalf("with %s, the last look says waiting: %v", what, got)
			}
		}
	}
	for range 3 {
		record("waiting")
		look("a record that waits", true, 400*time.Millisecond)
		record("busy")
		look("a record that's busy", false, 400*time.Millisecond)
	}
	raise()
	look("a request held", true, 1200*time.Millisecond)
	for end := time.Now().Add(15 * time.Second); table.Pending(convTaskID) != ""; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the watch loop didn't close a request whose session isn't waiting")
		}
	}
	look("the request closed", false, 100*time.Millisecond)
}

// TestHeldMessageKeepsARequestItsRecordCantShow has a page's list, the watch
// loop and the delivery loop bunki-core wires read the record of a session whose
// permission request is held, and which can't be read. A message held for the
// session is due 10 seconds after it was written, and sending it would decline
// the request, which still stands in the terminal. Once the request is gone the
// message stays held for as long as the record can't be read, since another may
// stand, and goes out once it can.
func TestHeldMessageKeepsARequestItsRecordCantShow(t *testing.T) {
	e := newConvEnv(t)
	t.Setenv("CLAUDE_CONFIG_DIR", e.home)
	if err := fixture.ProcessRecord(e.home, 4100, e.sessionID, "waiting", "permission prompt"); err != nil {
		t.Fatal(err)
	}
	dir, err := appdata.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dir.Close() })
	store, err := held.Load(dir, func() ([]string, error) { return []string{e.workspace}, nil })
	if err != nil {
		t.Fatal(err)
	}
	g, err := guard.New(fixtureAddr)
	if err != nil {
		t.Fatal(err)
	}
	path := niwaDir(t, buildFake(t), sessionListing(t, e), nil, 0)
	srv, loop, marker := newServer(g, nil, niwarun.Runner{SearchPath: []string{path}}, niwarun.VersionReady, store)
	table, raise := hookedTable(t, e.sessionID)
	holdRequests(srv, marker, table)
	niwa := &deliveredTexts{}
	loop.Niwa = niwa

	raise()
	id := table.Pending(convTaskID)
	if err := os.WriteFile(filepath.Join(e.home, "sessions", "4100.json"), []byte(`{"sess`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Hold(held.Task{ID: convTaskID, SessionID: e.sessionID, Target: e.sessionID, Workspace: e.workspace, Name: fixture.TaskName}, "heron"); err != nil {
		t.Fatal(err)
	}
	written := time.Now()
	// A page's list reads it first, more often than the table needs to close a
	// request. The watch loop drops such readings itself, and would hide it if
	// they reached the table from here.
	_, code, _ := strings.Cut(g.Link(), "#")
	cred, ok := g.Exchange(code)
	if !ok {
		t.Fatal("the start code wasn't accepted")
	}
	for i := range 3 {
		if i > 0 {
			time.Sleep(permreq.ReadingGap + 100*time.Millisecond)
		}
		req := httptest.NewRequest("GET", "http://"+fixtureAddr+"/api/tasks", nil)
		req.Header.Set(guard.CredentialHeader, cred)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("the list answers %d: %s", rec.Code, rec.Body)
		}
	}
	if got := table.Pending(convTaskID); got == "" || got != id {
		t.Fatalf("after a page's readings the request held is %q, want %q still", got, id)
	}

	// Both loops run until the delivery loop has gone over the message three
	// times since it was due, however slow the machine is.
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	readMark, passes := loop.Mark, 0
	loop.Mark = func(task tasks.Task) string {
		if time.Since(written) > held.Retry {
			if passes++; passes == 3 {
				cancel()
			}
		}
		return readMark(task)
	}
	watching := make(chan struct{})
	go func() { defer close(watching); srv.Watch(ctx) }()
	loop.Run(ctx)
	<-watching

	if passes < 3 {
		t.Fatalf("the delivery loop went over the message %d times since it was due, want 3", passes)
	}
	if len(niwa.texts) != 0 {
		t.Errorf("the message was sent with the request still open: %q", niwa.texts)
	}
	if got := store.All()[convTaskID]; got.State != pagedata.HeldWaiting || got.Text != "heron" {
		t.Errorf("the message is %+v, want it still held", got)
	}
	if got := table.Pending(convTaskID); got == "" || got != id {
		t.Errorf("the request held is %q, want %q still", got, id)
	}

	for _, after := range []time.Duration{2, 4} {
		table.Observe(e.sessionID, time.Now().Add(after*permreq.ReadingGap), false, true)
	}
	if got := table.Pending(convTaskID); got != "" {
		t.Fatalf("the request held is %q, want none", got)
	}
	ctx, cancel = context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	passes = 0
	loop.Mark = func(task tasks.Task) string {
		if passes++; passes == 3 {
			cancel()
		}
		return readMark(task)
	}
	loop.Run(ctx)
	if len(niwa.texts) != 0 {
		t.Errorf("with a record that can't be read niwa got %q, want nothing", niwa.texts)
	}

	if err := fixture.ProcessRecord(e.home, 4100, e.sessionID, "busy", ""); err != nil {
		t.Fatal(err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	loop.Mark, loop.Sent = readMark, cancel
	loop.Run(ctx)
	if len(niwa.texts) != 1 || niwa.texts[0] != "heron" {
		t.Errorf("once the record can be read niwa got %q, want the message", niwa.texts)
	}
}

// TestHeldMessageOfASessionNoLongerListed has the watch loop and the delivery loop
// bunki-core wires, with the real marker, go over a message whose session niwa
// doesn't list. The message is handed back once a listing that read the session's
// workspace tells that the session is gone, also after a restart, and niwa isn't
// asked to deliver it. A listing that failed, or couldn't read that workspace, or
// was running before the message was seen hands nothing back.
func TestHeldMessageOfASessionNoLongerListed(t *testing.T) {
	fake := buildFake(t)
	for _, c := range []struct {
		name string
		// before is a session niwa lists until its message is held, and the
		// restart a bunki-core that finds the message in its data folder.
		before, restart bool
		// without is what niwa answers once the session isn't listed.
		without func(e convEnv) string
		late    string // how many seconds each listing after the first takes
		runs    bool   // a process of the session is at work
		back    bool
	}{
		{name: "it goes while bunki-core runs", before: true, back: true},
		{name: "it went before a restart", restart: true, back: true},
		{name: "a process of it runs", restart: true, runs: true},
		{name: "every listing fails", restart: true, without: func(convEnv) string {
			return `{"schema":"niwa.refusal/v1","reason":"registry-locked","detail":"the registry is locked"}`
		}},
		{name: "its workspace can't be read", restart: true, without: func(e convEnv) string {
			return listingWithout(e, tasks.WorkspaceSessionsUnreadable)
		}},
		{name: "its workspace's folder is missing", restart: true, without: func(e convEnv) string { return listingWithout(e, "root-missing") }},
		{name: "its workspace isn't listed", restart: true, without: func(e convEnv) string {
			e.workspace = "/elsewhere"
			return listingWithout(e, tasks.WorkspaceOK)
		}},
		{name: "the listing is older than the message", restart: true, late: "60"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newConvEnv(t)
			t.Setenv("CLAUDE_CONFIG_DIR", e.home)
			if err := os.MkdirAll(filepath.Join(e.home, "sessions"), 0o700); err != nil {
				t.Fatal(err)
			}
			if c.runs {
				if err := fixture.ProcessRecord(e.home, 4100, e.sessionID, "busy", ""); err != nil {
					t.Fatal(err)
				}
			}
			without := listingWithout(e, tasks.WorkspaceOK)
			if c.without != nil {
				without = c.without(e)
			}
			first := []byte(without)
			if c.before {
				first = sessionListing(t, e)
			}
			path := niwaDir(t, fake, first, nil, 0)
			answers := func(file, text string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(path, file), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			dir, err := appdata.Open(filepath.Join(t.TempDir(), "data"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = dir.Close() })
			load := func() *held.Store {
				t.Helper()
				store, err := held.Load(dir, func() ([]string, error) { return []string{e.workspace}, nil })
				if err != nil {
					t.Fatal(err)
				}
				return store
			}
			store := load()
			hold := func() {
				t.Helper()
				if _, err := store.Hold(held.Task{ID: convTaskID, SessionID: e.sessionID, Target: e.sessionID, Workspace: e.workspace, Name: fixture.TaskName}, "heron"); err != nil {
					t.Fatal(err)
				}
			}
			if c.restart {
				hold()
				store = load()
			}

			g, err := guard.New(fixtureAddr)
			if err != nil {
				t.Fatal(err)
			}
			srv, loop, _ := newServer(g, nil, niwarun.Runner{SearchPath: []string{path}}, niwarun.VersionReady, store)
			niwa := &deliveredTexts{}
			loop.Niwa = niwa
			// What stays held has time for two listings, the second one after a failure.
			long := 8 * time.Second
			if c.back || c.runs {
				long = 25 * time.Second // It ends once the message is no longer held.
			}
			ctx, cancel := context.WithTimeout(context.Background(), long)
			defer cancel()
			watching := make(chan struct{})
			go func() { defer close(watching); srv.Watch(ctx) }()
			listed, ok := loop.Tasks(ctx)
			if c.before != (len(listed) == 1) || c.without == nil && !ok {
				t.Fatalf("niwa's first listing gave %+v (%v)", listed, ok)
			}
			if c.before {
				hold()
				answers("stdout.txt", without)
				srv.NoteSent() // So that the sessions are listed again.
			}
			if c.late != "" {
				answers("sleep.txt", c.late)
			}
			go func() {
				for ctx.Err() == nil {
					if store.All()[convTaskID].State != pagedata.HeldWaiting {
						cancel()
					}
					time.Sleep(10 * time.Millisecond)
				}
			}()
			loop.Run(ctx)
			<-watching

			got := store.All()[convTaskID]
			switch {
			case c.runs:
				// The usual rules hold for it, and niwa says what's to be said.
				if len(niwa.texts) != 1 || got.State != pagedata.HeldDelivered {
					t.Errorf("niwa got %q and the message is %+v, want it sent", niwa.texts, got)
				}
				return
			case len(niwa.texts) != 0:
				t.Errorf("niwa was asked to deliver %q", niwa.texts)
			}
			if c.back && (got.State != pagedata.HeldReturned || got.Reason != refusal.SessionGone || got.Text != "heron") {
				t.Errorf("the message is %+v, want it handed back since its session is gone", got)
			}
			if !c.back && (got.State != pagedata.HeldWaiting || got.Text != "heron" || got.LastAttempt != "") {
				t.Errorf("the message is %+v, want it still held", got)
			}
		})
	}
}

// listingWithout is a niwa listing with no sessions, whose one workspace is e's, in
// the given state.
func listingWithout(e convEnv, state string) string {
	return fmt.Sprintf(`{"schema":"niwa.session.list/v1","workspaces":[{"root":%q,"names":["workspace"],"state":%q}],"sessions":[]}`, e.workspace, state)
}

// hookedTable is a real request table on a hook socket of its own, which
// holds the requests of session for the conversation tests' task, and a
// function that raises one and returns once it's held, or a question when it's
// given one's input. It doesn't ask for the request's card.
func hookedTable(t *testing.T, session string) (*permreq.Table, func(question ...string)) {
	t.Helper()
	// A socket's path has to be short, which t.TempDir's may not be.
	dir, err := os.MkdirTemp("", "wait")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "hook.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	table := permreq.New(func(_ context.Context, id string) (string, bool) { return convTaskID, id == session }, 0)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		table.Serve(ctx, ln)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return table, func(question ...string) {
		t.Helper()
		tool, input, pending := "Bash", mustJSON(t, map[string]any{"command": "ls"}), table.Pending
		if len(question) > 0 {
			tool, input, pending = hookclient.QuestionTool, []byte(question[0]), table.PendingQuestion
		}
		conn, err := net.Dial("unix", sock)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		line := mustJSON(t, hookclient.Request{V: hookclient.WireVersion, SessionID: session, ToolName: tool, ToolInput: input})
		if _, err := conn.Write(append(line, '\n')); err != nil {
			t.Fatal(err)
		}
		for deadline := time.Now().Add(5 * time.Second); pending(convTaskID) == ""; {
			if time.Now().After(deadline) {
				t.Fatal("the request isn't held")
			}
			time.Sleep(time.Millisecond)
		}
	}
}
