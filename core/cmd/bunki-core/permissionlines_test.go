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

	"github.com/tsukumogami/bunki/core/internal/api"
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
	srv     *api.Server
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
	t.Cleanup(runWatch(srv))
	return &lineSession{t: t, record: e.writeRecord(t, nil), sock: sock, table: table, srv: srv, handler: srv.Handler(), cred: cred}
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

// allow and deny answer the held request, which leaves its line.
func (s *lineSession) allow() { s.t.Helper(); s.answer(true) }
func (s *lineSession) deny()  { s.t.Helper(); s.answer(false) }

func (s *lineSession) answer(allow bool) {
	s.t.Helper()
	if reason := s.table.ApplyAnswer(convTaskID, s.table.Card(convTaskID).ID, allow, ""); reason != "" {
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
	sameInStore(s.t, s.srv, s.handler, s.cred, doc)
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

// unidentified is how the text of a line ahead of its window starts.
const unidentified = "(call not identified) "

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

// Groups that text separates each keep their own lines.
func TestPermissionLinesInTwoGroups(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.ask("c1", "Bash", bash("make one"))
	s.ask("c2", "Bash", bash("make two"))
	s.text("m1", "Now the last one.")
	s.ask("c3", "Bash", bash("make three"))
	s.text("m2", "All tidy.")

	s.want("the groups' lines", s.read("").Items,
		"Tidy up.",
		"1: Bash", "allowed make one",
		"1: Bash", "allowed make two",
		"Now the last one.",
		"1: Bash", "allowed make three",
		"All tidy.",
	)
}

// Two equal calls that wait together can't be told apart, so their request's
// line stays after the group; once one has its result, the other can.
func TestPermissionLineOfEqualCalls(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash("make"))
	s.call("c2", "Bash", bash("make"))
	s.raise("Bash", bash("make"))
	s.allow()
	s.result("c1")
	s.call("c3", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.result("c3")
	s.want("equal calls waiting together", s.read("").Items,
		"Tidy up.", "3: Bash, Read", "allowed make", "no closing")

	s.raise("Bash", bash("make"))
	s.allow()
	s.result("c2")
	s.want("the second, alone now", s.read("").Items,
		"Tidy up.", "2: Bash", "allowed make", "1: Read", "allowed make", "no closing")
}

// Two calls whose long inputs start alike are told apart by the whole input,
// not by the text the line shows.
func TestPermissionLineOfLongInputs(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	long := "echo " + strings.Repeat("a", 5000)
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash(long+" one"))
	s.call("c2", "Bash", bash(long+" two"))
	s.raise("Bash", bash(long+" one"))
	card := s.table.Card(convTaskID)
	if !card.Shortened {
		t.Fatal("the request isn't shortened, so this shows nothing")
	}
	if reason := s.table.ApplyAnswer(convTaskID, card.ID, false, ""); reason != "" {
		t.Fatal(reason)
	}
	s.result("c1")
	s.result("c2")
	s.want("calls that start alike", s.read("").Items,
		"Tidy up.", "1: Bash", "denied "+card.Text, "1: Bash", "no closing")
}

// A group the page has drawn as one, read again from the same start as it
// grows and its lines come: every item the page held stays under its id and
// in its order, no call is counted twice or lost, and only the group's
// count changes.
func TestPermissionLineSplitsAGrowingGroup(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.result("c1")
	s.call("c2", "Bash", bash("make two"))
	s.call("c3", "Bash", bash("make three"))
	first := s.read("")
	from := "?from=" + first.Start

	ids := func(items []pagedata.Item) []string {
		var out []string
		for _, it := range items {
			if it.Kind != pagedata.KindNoClosing {
				out = append(out, it.ID)
			}
		}
		return out
	}
	held := ids(first.Items)
	poll := func(what string, want ...string) {
		t.Helper()
		doc := s.read(from)
		s.want(what, doc.Items, want...)
		now := ids(doc.Items)
		at := 0
		for _, id := range held {
			i := at
			for i < len(now) && now[i] != id {
				i++
			}
			if i == len(now) {
				t.Fatalf("%s: the item %s went, or moved: %v, then %v", what, id, held, now)
			}
			at = i + 1
		}
		held = now
	}

	poll("drawn as one", "Tidy up.", "3: Read, Bash", "no closing")
	s.raise("Bash", bash("make two"))
	poll("while the request waits", "Tidy up.", "3: Read, Bash", "no closing")
	s.allow()
	poll("split", "Tidy up.", "2: Read, Bash", "allowed make two", "1: Bash", "no closing")
	s.result("c2")
	s.raise("Bash", bash("make three"))
	s.allow()
	s.result("c3")
	poll("a second line", "Tidy up.", "2: Read, Bash", "allowed make two", "1: Bash", "allowed make three", "no closing")
	s.call("c4", "Read", map[string]any{"file_path": "/ws/b.go"})
	s.result("c4")
	poll("growing after it", "Tidy up.", "2: Read, Bash", "allowed make two", "1: Bash", "allowed make three", "1: Read", "no closing")
	s.text("m1", "All tidy.")
	poll("ended", "Tidy up.", "2: Read, Bash", "allowed make two", "1: Bash", "allowed make three", "1: Read", "All tidy.")
}

// A request can end before its call is in the record. Its line then stands
// after the group, where it still stands once the call is there.
func TestPermissionLineBeforeItsCallIsRecorded(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.result("c1")
	made := stamp()
	s.raise("Bash", bash("make"))
	s.allow()
	s.want("before the call is recorded", s.read("").Items,
		"Tidy up.", "1: Read", "allowed make", "no closing")
	s.write(toolLine("c2", made, "Bash", bash("make")))
	s.want("once it is", s.read("").Items,
		"Tidy up.", "2: Read, Bash", "allowed make", "no closing")
	s.result("c2")
	s.call("c3", "Read", map[string]any{"file_path": "/ws/b.go"})
	s.want("and the calls go on", s.read("").Items,
		"Tidy up.", "2: Read, Bash", "allowed make", "1: Read", "no closing")
}

// A denied request's line sits beside its call as an allowed one's does.
func TestPermissionLinesDenied(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash("make one"))
	s.raise("Bash", bash("make one"))
	s.deny()
	s.result("c1")
	s.ask("c2", "Bash", bash("make two"))
	s.call("c3", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.result("c3")
	s.want("a denied line", s.read("").Items,
		"Tidy up.", "1: Bash", "denied make one", "1: Bash", "allowed make two", "1: Read", "no closing")
}

// Calls made together whose requests come in another order each get their own
// line, so the lines stand in the calls' order, not the answers'.
func TestPermissionLinesOfParallelCalls(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash("make one"))
	s.call("c2", "Bash", bash("make two"))
	s.call("c3", "Bash", bash("make three"))
	for _, n := range []struct{ id, command string }{{"c3", "make three"}, {"c1", "make one"}, {"c2", "make two"}} {
		s.raise("Bash", bash(n.command))
		s.allow()
		s.result(n.id)
	}
	s.want("calls answered out of order", s.read("").Items,
		"Tidy up.",
		"1: Bash", "allowed make one",
		"1: Bash", "allowed make two",
		"1: Bash", "allowed make three",
		"no closing")
}

// Paging back, each line shows once, in its call's window and beside it.
func TestPermissionLinesInEarlierWindows(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	for _, n := range []string{"one", "two", "three"} {
		s.prompt("p-"+n, "Do "+n+".")
		s.ask("c-"+n, "Bash", bash("make "+n))
		s.call("r-"+n, "Read", map[string]any{"file_path": "/ws/a.go"})
		s.result("r-" + n)
		s.text("m-"+n, "Did "+n+".")
	}
	query := "?limit=3"
	for _, n := range []string{"three", "two", "one"} {
		doc := s.read(query)
		s.want("the window of "+n, doc.Items,
			"Do "+n+".", "1: Bash", "allowed make "+n, "1: Read", "Did "+n+".")
		if doc.Earlier != (n != "one") {
			t.Fatalf("the window of %s says earlier is %v", n, doc.Earlier)
		}
		query = "?limit=3&before=" + doc.Start
	}
}

// Two equal calls wait at once and the window starts after the first. The
// request could be either's, so in the window its line stands ahead of the
// text the window starts at, where no call is.
func TestPermissionLineOfACallBeforeTheWindow(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash("make"))
	s.text("m1", "And again.")
	s.call("c2", "Bash", bash("make"))
	s.call("c3", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.raise("Bash", bash("make"))
	s.allow()
	s.want("the whole record", s.read("").Items,
		"Tidy up.", "1: Bash", "And again.", "2: Bash, Read", "allowed make", "no closing")

	doc := s.read("?limit=2")
	got := drawn(doc.Items)
	if len(got) > 2 && got[1] == "1: Bash" && got[2] == "allowed make" {
		t.Fatalf("the line for the first is placed beside the second:\n  %s", strings.Join(got, "\n  "))
	}
	s.want("the window after the first call", doc.Items,
		"allowed "+unidentified+"make", "And again.", "2: Bash, Read", "no closing")
}

// The same with nothing after the second call, so a line after its group
// would read as the second's: once when the line could be either's, and once
// when only the first still waits.
func TestPermissionLineOfACallBeforeTheWindowWhenTheOtherIsLast(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash("make"))
	s.text("m1", "And again.")
	s.call("c2", "Bash", bash("make"))
	s.raise("Bash", bash("make"))
	s.allow()
	doc := s.read("?limit=2")
	s.want("the window, both waiting", doc.Items,
		"allowed "+unidentified+"make", "And again.", "1: Bash", "no closing")

	s.result("c2")
	s.raise("Bash", bash("make"))
	s.deny()
	want := []string{"allowed " + unidentified + "make", "denied " + unidentified + "make", "And again.", "1: Bash", "no closing"}
	s.want("the window, the first waiting", s.read("?limit=2").Items, want...)
	s.want("a poll of that window", s.read("?from="+doc.Start).Items, want...)
	// Paging back shows the first call's group, and no line a second time.
	s.want("the window before", s.read("?before="+doc.Start).Items, "Tidy up.", "1: Bash")
}

// Two equal calls, text between them, answered in either order or one while
// the other isn't made yet: the first is allowed and the second denied. In the
// whole record and in the window that starts after the first call, a line
// stands beside its own call or beside none of the window's.
func TestPermissionLinesOfEqualCallsAcrossTheWindowsStart(t *testing.T) {
	first := func(s *lineSession) {
		s.prompt("p1", "Tidy up.")
		s.call("c1", "Bash", bash("make"))
	}
	second := func(s *lineSession) {
		s.text("m1", "And again.")
		s.call("c2", "Bash", bash("make"))
		s.call("c3", "Read", map[string]any{"file_path": "/ws/a.go"})
	}
	for name, c := range map[string]struct {
		run           func(s *lineSession)
		whole, window []string
	}{
		// The first request could be either's; at the second only c2 waits.
		"the first call done first": {
			func(s *lineSession) {
				first(s)
				second(s)
				s.raise("Bash", bash("make"))
				s.allow()
				s.result("c1")
				s.raise("Bash", bash("make"))
				s.deny()
				s.result("c2")
			},
			[]string{"Tidy up.", "1: Bash", "And again.", "1: Bash", "denied make", "1: Read", "allowed make", "no closing"},
			[]string{"allowed " + unidentified + "make", "And again.", "1: Bash", "denied make", "1: Read", "no closing"},
		},
		// At the second only c1 waits, which the window doesn't show.
		"the second call done first": {
			func(s *lineSession) {
				first(s)
				second(s)
				s.raise("Bash", bash("make"))
				s.allow()
				s.result("c2")
				s.raise("Bash", bash("make"))
				s.deny()
				s.result("c1")
			},
			[]string{"Tidy up.", "1: Bash", "denied make", "And again.", "2: Bash, Read", "allowed make", "no closing"},
			[]string{"allowed " + unidentified + "make", "denied " + unidentified + "make", "And again.", "2: Bash, Read", "no closing"},
		},
		// The first is answered before the second is made, and runs on.
		"the first call answered and still running": {
			func(s *lineSession) {
				first(s)
				s.raise("Bash", bash("make"))
				s.allow()
				second(s)
				s.raise("Bash", bash("make"))
				s.deny()
			},
			[]string{"Tidy up.", "1: Bash", "allowed make", "And again.", "2: Bash, Read", "denied make", "no closing"},
			[]string{"denied " + unidentified + "make", "And again.", "2: Bash, Read", "no closing"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newLineSession(t, buildFake(t))
			c.run(s)
			s.want("the whole record", s.read("").Items, c.whole...)
			doc := s.read("?limit=2")
			s.want("the window after the first call", doc.Items, c.window...)
			s.want("a poll of that window", s.read("?from="+doc.Start).Items, c.window...)
		})
	}
}

// In a window that starts in the middle of a turn, a request whose own call is
// there and the only one that fits has its line beside it, while another call
// from before the window still waits. When too much is recorded between the
// two for bunki to read back, it can't know that no equal call waits, and until
// the next prompt a line stands ahead of the text the window starts at.
func TestPermissionLineInAWindowThatStartsMidTurn(t *testing.T) {
	for name, c := range map[string]struct {
		output int
		want   []string
	}{
		"little output before it":  {10, []string{"And again.", "1: Bash", "allowed make test", "1: Read", "no closing"}},
		"5 MB of output before it": {5 << 20, []string{"allowed " + unidentified + "make test", "And again.", "2: Bash, Read", "no closing"}},
	} {
		t.Run(name, func(t *testing.T) {
			s := newLineSession(t, buildFake(t))
			s.prompt("p1", "Tidy up.")
			s.call("c1", "Bash", bash("make"))
			s.call("c0", "Read", map[string]any{"file_path": "/ws/big"})
			s.write(resultLine("c0", stamp(), strings.Repeat("r", c.output)))
			s.text("m1", "And again.")
			s.call("c2", "Bash", bash("make test"))
			s.call("c3", "Read", map[string]any{"file_path": "/ws/a.go"})
			s.raise("Bash", bash("make test"))
			s.allow()
			doc := s.read("?limit=2")
			s.want("the window after the first call", doc.Items, c.want...)

			s.prompt("p2", "Go on.")
			s.ask("c4", "Bash", bash("make"))
			s.call("c5", "Read", map[string]any{"file_path": "/ws/a.go"})
			s.want("after the next prompt", s.read("?from="+doc.Start).Items,
				append(c.want, "Go on.", "1: Bash", "allowed make", "1: Read", "no closing")...)
		})
	}
}

// A request answered in the session leaves its line only when bunki notices,
// by when its call can have its result and the agent have gone on, or the
// person have written again. The line's time is then in a window that starts
// after its call, which no longer waits where that window starts. The line
// stands ahead of it, not after the equal call made since.
func TestPermissionLineThatEndedAfterTheWindowsStart(t *testing.T) {
	of := func(message string, line map[string]any) map[string]any {
		line["message"].(map[string]any)["id"] = message
		return line
	}
	line, marked := "ended_in_session make", "ended_in_session "+unidentified+"make"
	for name, c := range map[string]struct {
		next                  func(s *lineSession)
		whole, window, before []string
	}{
		"the agent's next message": {
			func(s *lineSession) { s.write(of("msg_2", textLine("m2", stamp(), "And again."))) },
			[]string{"Tidy up.", "1: Bash", line, "And again.", "1: Bash", "no closing"},
			[]string{marked, "And again.", "1: Bash", "no closing"},
			[]string{"Tidy up.", "1: Bash"},
		},
		"the next prompt": {
			func(s *lineSession) { s.prompt("p2", "Once more.") },
			[]string{"Tidy up.", "1: Bash", line, "no closing", "Once more.", "1: Bash", "no closing"},
			[]string{marked, "Once more.", "1: Bash", "no closing"},
			[]string{"Tidy up.", "1: Bash", "no closing"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newLineSession(t, buildFake(t))
			s.prompt("p1", "Tidy up.")
			s.write(of("msg_1", toolLine("c1", stamp(), "Bash", bash("make"))))
			s.raise("Bash", bash("make"))
			s.result("c1")
			c.next(s)
			s.write(of("msg_2", toolLine("c2", stamp(), "Bash", bash("make"))))
			now := time.Now()
			s.table.Observe(fixture.SessionID, now.Add(2*permreq.ReadingGap), false, true)
			s.table.Observe(fixture.SessionID, now.Add(4*permreq.ReadingGap), false, true)

			s.want("the whole record", s.read("").Items, c.whole...)
			doc := s.read("?limit=2")
			s.want("the window after its call", doc.Items, c.window...)
			s.want("a poll of that window", s.read("?from="+doc.Start).Items, c.window...)
			s.want("the window before", s.read("?before="+doc.Start).Items, c.before...)
		})
	}
}

// With the earlier messages loaded, a line ahead of the window follows the
// last item before it, which can be an equal call's group and not its own. The
// line says that its call wasn't identified, in both windows drawn together
// and on a poll. One beside its own call in the window doesn't.
func TestPermissionLineAheadOfTheWindowSaysItsCallIsNotIdentified(t *testing.T) {
	denied := "denied " + unidentified + "make"
	for name, c := range map[string]struct {
		run            func(s *lineSession)
		before, window []string
	}{
		// The second call ran, and the denied one is the first.
		"an equal call that was done ends the group before": {
			func(s *lineSession) {
				s.call("c1", "Bash", bash("make"))
				s.text("m1", "And again.")
				s.call("c2", "Bash", bash("make"))
				s.result("c2")
				s.text("m2", "Now a file.")
				s.call("c3", "Read", map[string]any{"file_path": "/ws/a.go"})
				s.raise("Bash", bash("make"))
				s.deny()
			},
			[]string{"Tidy up.", "1: Bash", "And again.", "1: Bash"},
			[]string{denied, "Now a file.", "1: Read", "no closing"},
		},
		// The first call was allowed, and the denied one is the second.
		"an equal call from before still runs": {
			func(s *lineSession) {
				s.call("c1", "Bash", bash("make"))
				s.raise("Bash", bash("make"))
				s.allow()
				s.text("m1", "And again.")
				s.call("c2", "Bash", bash("make"))
				s.raise("Bash", bash("make"))
				s.deny()
			},
			[]string{"Tidy up.", "1: Bash", "allowed make"},
			[]string{denied, "And again.", "1: Bash", "no closing"},
		},
		"its own call is in the window": {
			func(s *lineSession) {
				s.call("c1", "Bash", bash("make"))
				s.result("c1")
				s.text("m1", "And again.")
				s.call("c2", "Bash", bash("make"))
				s.raise("Bash", bash("make"))
				s.deny()
			},
			[]string{"Tidy up.", "1: Bash"},
			[]string{"And again.", "1: Bash", "denied make", "no closing"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newLineSession(t, buildFake(t))
			s.prompt("p1", "Tidy up.")
			c.run(s)
			doc := s.read("?limit=2")
			both := append(s.read("?before="+doc.Start).Items, doc.Items...)
			s.want("both windows together", both, append(c.before, c.window...)...)
			s.want("a poll of the window", s.read("?from="+doc.Start).Items, c.window...)
		})
	}
}
