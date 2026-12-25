package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/hookclient"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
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
// out: by its status record, or by a permission request bunki holds. The last
// case is a session that doesn't start waiting.
func TestHeldMessageKeepsANewRequest(t *testing.T) {
	for _, c := range []struct {
		name            string
		record, request bool
	}{
		{"its record reads waiting", true, false},
		{"bunki holds a permission request", false, true},
		{"it isn't waiting", false, false},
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
				cancel()
				return mark
			}
			loop.Run(ctx)

			got := store.All()[convTaskID]
			if !c.record && !c.request {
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

// hookedTable is a real request table on a hook socket of its own, which
// holds the requests of session for the conversation tests' task, and a
// function that raises one and returns once it's held. It doesn't ask for
// the request's card.
func hookedTable(t *testing.T, session string) (*permreq.Table, func()) {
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
	return table, func() {
		t.Helper()
		conn, err := net.Dial("unix", sock)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		line := mustJSON(t, hookclient.Request{V: hookclient.WireVersion, SessionID: session, ToolName: "Bash", ToolInput: mustJSON(t, map[string]any{"command": "ls"})})
		if _, err := conn.Write(append(line, '\n')); err != nil {
			t.Fatal(err)
		}
		for deadline := time.Now().Add(5 * time.Second); table.Pending(convTaskID) == ""; {
			if time.Now().After(deadline) {
				t.Fatal("the request isn't held")
			}
			time.Sleep(time.Millisecond)
		}
	}
}
