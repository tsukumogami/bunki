package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appenv"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/hookclient"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// These tests place permission lines in a conversation end to end inside the
// test process: a session's record that grows as its harness would write it,
// requests raised on a real hook socket and held by the real table, and the
// conversation route.

// lineSession is a running session: its record, its hook's socket, and the
// handler that serves its conversation.
type lineSession struct {
	t       *testing.T
	record  string
	sock    string
	table   *permreq.Table
	handler http.Handler
	cred    string
}

func newLineSession(t *testing.T, fake string) *lineSession {
	t.Helper()
	e := newConvEnv(t)
	t.Setenv("CLAUDE_CONFIG_DIR", e.home)
	g, err := guard.New(fixtureAddr)
	if err != nil {
		t.Fatal(err)
	}
	_, code, _ := strings.Cut(g.Link(), "#")
	cred, ok := g.Exchange(code)
	if !ok {
		t.Fatal("the start code wasn't accepted")
	}
	env, err := appenv.Resolve(appenv.Options{DataDir: t.TempDir(), PATH: niwaDir(t, fake, sessionListing(t, e), nil, 0)})
	if err != nil {
		t.Fatal(err)
	}
	srv, _, _ := newServer(g, nil, niwarun.Runner{SearchPath: env.SearchPath}, niwarun.VersionReady, nil)

	table := permreq.New(func(_ context.Context, session string) (string, bool) {
		return convTaskID, session == e.sessionID
	}, 0)
	srv.SetRequests(table)
	// A socket's path has to be short, which t.TempDir's may not be.
	dir, err := os.MkdirTemp("", "lines")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "hook.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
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
	return &lineSession{t: t, record: e.writeRecord(t, nil), sock: sock, table: table, handler: srv.Handler(), cred: cred}
}

// stamp is the time now as the harness writes it, to the millisecond. It
// waits a few milliseconds first, so what happens next is after what
// happened last on a clock that fine.
func stamp() string {
	time.Sleep(3 * time.Millisecond)
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z07:00")
}

func (s *lineSession) write(line map[string]any) {
	s.t.Helper()
	f, err := os.OpenFile(s.record, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		s.t.Fatal(err)
	}
	if _, err := f.Write(recordLines(s.t, line)); err != nil {
		s.t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		s.t.Fatal(err)
	}
}

func (s *lineSession) prompt(id, text string) { s.write(personLine(id, stamp(), text)) }
func (s *lineSession) text(id, text string)   { s.write(textLine(id, stamp(), text)) }

// call records a call with the id id.
func (s *lineSession) call(id, tool string, input map[string]any) {
	s.write(toolLine(id, stamp(), tool, input))
}

// result records the result of the call with the id call.
func (s *lineSession) result(call string) {
	block := map[string]any{"type": "tool_result", "tool_use_id": "toolu_" + call, "content": "done"}
	s.write(recordLine("user", call+"-result", stamp(), []any{block}))
}

// raise raises a permission request on the hook's socket and waits until
// it's held.
func (s *lineSession) raise(tool string, input map[string]any) {
	s.t.Helper()
	time.Sleep(3 * time.Millisecond)
	conn, err := net.Dial("unix", s.sock)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { _ = conn.Close() })
	line := mustJSON(s.t, hookclient.Request{V: hookclient.WireVersion, SessionID: fixture.SessionID, ToolName: tool, ToolInput: mustJSON(s.t, input)})
	if _, err := conn.Write(append(line, '\n')); err != nil {
		s.t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); s.table.Card(convTaskID) == nil; {
		if time.Now().After(deadline) {
			s.t.Fatal("the request isn't held")
		}
		time.Sleep(time.Millisecond)
	}
}

// allow answers the held request, which leaves its line.
func (s *lineSession) allow() {
	s.t.Helper()
	if reason := s.table.ApplyAnswer(convTaskID, s.table.Card(convTaskID).ID, true, ""); reason != "" {
		s.t.Fatalf("the answer wasn't applied: %s", reason)
	}
}

// ask is a call that asks: recorded, its request allowed, then its result.
func (s *lineSession) ask(id, tool string, input map[string]any) {
	s.t.Helper()
	s.call(id, tool, input)
	s.raise(tool, input)
	s.allow()
	s.result(id)
}

// read reads the conversation route, checks the answer against the schema
// and that no two items share an id, and returns it.
func (s *lineSession) read(query string) pagedata.Conversation {
	s.t.Helper()
	req := httptest.NewRequest("GET", "http://"+fixtureAddr+"/api/tasks/"+convTaskID+"/conversation"+query, nil)
	req.Header.Set(guard.CredentialHeader, s.cred)
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		s.t.Fatalf("GET conversation = %d: %s", rec.Code, rec.Body.String())
	}
	checkConversationSchema(s.t, rec.Body.Bytes())
	var doc pagedata.Conversation
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		s.t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, it := range doc.Items {
		if seen[it.ID] {
			s.t.Fatalf("two items have the id %q:\n  %s", it.ID, strings.Join(drawn(doc.Items), "\n  "))
		}
		seen[it.ID] = true
	}
	return doc
}

// drawn writes each item as the page would show it, oldest first.
func drawn(items []pagedata.Item) []string {
	out := []string{}
	for _, it := range items {
		switch it.Kind {
		case pagedata.KindBurst:
			out = append(out, fmt.Sprintf("%d: %s", it.Calls, strings.Join(it.Tools, ", ")))
		case pagedata.KindPermission:
			out = append(out, it.Outcome+" "+it.Text)
		case pagedata.KindNoClosing:
			out = append(out, "no closing")
		default:
			out = append(out, it.Text)
		}
	}
	return out
}

func (s *lineSession) want(what string, items []pagedata.Item, want ...string) {
	s.t.Helper()
	if got := drawn(items); !reflect.DeepEqual(got, want) {
		s.t.Fatalf("%s:\n  %s\nwant:\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func bash(command string) map[string]any { return map[string]any{"command": command} }

// Each permission line sits beside the call it was for, in a turn with
// several requests and no text between the calls.
func TestPermissionLinesSeveralInOneTurn(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	// Asked a while ago, so the turn's first second plays no part.
	s.write(personLine("p1", time.Now().Add(-time.Minute).UTC().Format(time.RFC3339), "Tidy up."))
	s.ask("c1", "Bash", bash("make one"))
	s.ask("c2", "Bash", bash("make two"))
	s.call("c3", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.result("c3")
	s.ask("c4", "Bash", bash("make four"))
	s.call("c5", "Read", map[string]any{"file_path": "/ws/b.go"})
	s.result("c5")
	s.text("m1", "All tidy.")

	s.want("permission lines gather after all the tool-call lines of a turn", s.read("").Items,
		"Tidy up.",
		"1: Bash", "allowed make one",
		"1: Bash", "allowed make two",
		"2: Read, Bash", "allowed make four",
		"1: Read",
		"All tidy.",
	)
}

// A request that ends in the same second as the message before it stays
// below that message.
func TestPermissionLineInTheSecondOfAMessage(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.result("c1")
	// Early in a second, so the request ends in the same one.
	for time.Now().Nanosecond() > int(300*time.Millisecond) {
		time.Sleep(10 * time.Millisecond)
	}
	s.text("m1", "Now the build.")
	// The call isn't in the record, so only the times place the line.
	s.raise("Bash", bash("make"))
	s.allow()

	s.want("the line landed above the message it followed", s.read("").Items,
		"Tidy up.", "1: Read", "Now the build.", "allowed make")
}
