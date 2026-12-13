package permreq

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/hookclient"
)

// table serves a table on a fresh socket whose lookup knows session s1 as
// task d1 and s2 as task d2, and returns it and the socket's path.
func table(t *testing.T) (*Table, string) {
	t.Helper()
	return tableStanding(t, 0)
}

// tableStanding is table with a standing time of its own; zero is
// StandingTime.
func tableStanding(t *testing.T, standing time.Duration) (*Table, string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "permreq")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "hook.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	tasks := map[string]string{"s1": "d1", "s2": "d2"}
	tb := New(func(_ context.Context, session string) (string, bool) {
		id, ok := tasks[session]
		return id, ok
	}, standing)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		tb.Serve(ctx, ln)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return tb, path
}

// raise connects as a hook and sends a request line for session, tool and
// input.
func raise(t *testing.T, path, session, tool, input string) net.Conn {
	t.Helper()
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	line := `{"v":1,"session_id":"` + session + `","tool_name":"` + tool + `","tool_input":` + input + "}\n"
	if _, err := conn.Write([]byte(line)); err != nil {
		t.Fatal(err)
	}
	return conn
}

// waitCard waits for task's card.
func waitCard(t *testing.T, tb *Table, task string) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if c := tb.Card(task); c != nil {
			return c.ID
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no card for %s", task)
	return ""
}

// waitNoCard waits for task's card to go.
func waitNoCard(t *testing.T, tb *Table, task string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if tb.Card(task) == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the card for %s stayed", task)
}

// readAnswer reads what the table wrote back: a line, or "" when it closed
// the connection with none.
func readAnswer(t *testing.T, conn net.Conn) string {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil && err != io.EOF {
		t.Fatal(err)
	}
	return line
}

func TestDenyAndAllow(t *testing.T) {
	tb, path := table(t)
	conn := raise(t, path, "s1", "Bash", `{"command":"rm -rf build","description":"clean"}`)
	id := waitCard(t, tb, "d1")
	card := tb.Card("d1")
	if card.Tool != "Bash" || card.Text != "rm -rf build" || card.RaisedAt == "" || len(card.ID) != 32 {
		t.Fatalf("card = %+v", card)
	}
	if tb.ApplyAnswer("d2", id, false) {
		t.Fatal("an answer under another task applied")
	}
	if tb.ApplyAnswer("d1", "other", false) {
		t.Fatal("an answer to another id applied")
	}
	if !tb.ApplyAnswer("d1", id, false) {
		t.Fatal("deny didn't apply")
	}
	if got := readAnswer(t, conn); got != `{"v":1,"decision":"deny","message":"The person denied this in bunki."}`+"\n" {
		t.Fatalf("deny wrote %q", got)
	}
	if tb.ApplyAnswer("d1", id, true) {
		t.Fatal("a second answer applied")
	}
	if tb.Card("d1") != nil {
		t.Fatal("the card stayed after the answer")
	}

	conn = raise(t, path, "s1", "Bash", `{"command":"go test ./..."}`)
	second := waitCard(t, tb, "d1")
	if second == id {
		t.Fatal("the second request has the first one's id")
	}
	if !tb.ApplyAnswer("d1", second, true) {
		t.Fatal("allow didn't apply")
	}
	if got := readAnswer(t, conn); got != `{"v":1,"decision":"allow"}`+"\n" {
		t.Fatalf("allow wrote %q", got)
	}
}

// A request from a session no task is listed for, a bad line, or one of
// another version is closed unanswered and shows no card.
func TestUnmatchedClosedUnanswered(t *testing.T) {
	tb, path := table(t)
	for name, line := range map[string]string{
		"unknown session": `{"v":1,"session_id":"s9","tool_name":"Bash","tool_input":{"command":"ls"}}`,
		"no tool":         `{"v":1,"session_id":"s1","tool_input":{"command":"ls"}}`,
		"other version":   `{"v":2,"session_id":"s1","tool_name":"Bash","tool_input":{"command":"ls"}}`,
		"not JSON":        `hello`,
	} {
		conn, err := net.Dial("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Write([]byte(line + "\n")); err != nil {
			t.Fatal(err)
		}
		if got := readAnswer(t, conn); got != "" {
			t.Errorf("%s: got %q, want the connection closed unanswered", name, got)
		}
		conn.Close()
		if tb.Card("d1") != nil {
			t.Errorf("%s: a card showed", name)
		}
	}
}

// A second request while the session holds one is closed unanswered, and
// the first keeps its card.
func TestSecondRequestRefused(t *testing.T) {
	tb, path := table(t)
	raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	id := waitCard(t, tb, "d1")
	second := raise(t, path, "s1", "Bash", `{"command":"pwd"}`)
	if got := readAnswer(t, second); got != "" {
		t.Fatalf("the second request got %q", got)
	}
	if c := tb.Card("d1"); c == nil || c.ID != id || c.Text != "ls" {
		t.Fatalf("card = %+v, want the first", c)
	}
}

// When the hook goes away, its card goes, and an answer to it applies
// nothing.
func TestHookGoneDropsCard(t *testing.T) {
	tb, path := table(t)
	conn := raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	id := waitCard(t, tb, "d1")
	conn.Close()
	waitNoCard(t, tb, "d1")
	if tb.ApplyAnswer("d1", id, true) {
		t.Fatal("an answer to a gone hook applied")
	}
}

// Ending Serve closes every held request unanswered.
func TestServeEndCloses(t *testing.T) {
	dir, err := os.MkdirTemp("", "permreq")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	ln, err := net.Listen("unix", filepath.Join(dir, "hook.sock"))
	if err != nil {
		t.Fatal(err)
	}
	tb := New(func(context.Context, string) (string, bool) { return "d1", true }, 0)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		tb.Serve(ctx, ln)
	}()
	conn := raise(t, filepath.Join(dir, "hook.sock"), "s1", "Bash", `{"command":"ls"}`)
	waitCard(t, tb, "d1")
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Serve didn't end")
	}
	if got := readAnswer(t, conn); got != "" {
		t.Fatalf("got %q, want closed unanswered", got)
	}
	if tb.Card("d1") != nil {
		t.Fatal("a card stayed after Serve ended")
	}
}

func TestCardText(t *testing.T) {
	if got := cardText("Bash", json.RawMessage(`{"command":"make"}`)); got != "make" {
		t.Errorf("Bash = %q", got)
	}
	got := cardText("Write", json.RawMessage(`{"file_path":"/a","content":"x"}`))
	if !strings.Contains(got, "\n  \"file_path\": \"/a\"") {
		t.Errorf("Write = %q, want indented JSON", got)
	}
}

// A request held for the standing time is dropped: its card goes, its
// connection closes with nothing written, and the table remembers its
// session stood too long.
func TestStandingTimeDrop(t *testing.T) {
	tb, path := tableStanding(t, 150*time.Millisecond)
	if tb.standing != 150*time.Millisecond {
		t.Fatalf("standing = %v", tb.standing)
	}
	conn := raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	id := waitCard(t, tb, "d1")
	if tb.StoodTooLong("s1") {
		t.Fatal("stood too long while still held")
	}
	if got := readAnswer(t, conn); got != "" {
		t.Fatalf("the standing time wrote %q, want the connection closed unanswered", got)
	}
	waitNoCard(t, tb, "d1")
	if !tb.StoodTooLong("s1") {
		t.Fatal("the dropped request isn't remembered as stood too long")
	}
	if tb.StoodTooLong("s2") {
		t.Fatal("another session is remembered")
	}
	if tb.ApplyAnswer("d1", id, true) {
		t.Fatal("an answer to a dropped request applied")
	}
}

// New with no standing time holds a request for StandingTime.
func TestDefaultStandingTime(t *testing.T) {
	if got := New(nil, 0).standing; got != StandingTime {
		t.Fatalf("standing = %v, want %v", got, StandingTime)
	}
	if got := New(nil, -time.Second).standing; got != StandingTime {
		t.Fatalf("a negative standing time gave %v, want %v", got, StandingTime)
	}
}

// The memory goes when the session's record leaves waiting, or when a new
// request for the session is held; a request that isn't held keeps it.
func TestStoodTooLongForgotten(t *testing.T) {
	tb, path := tableStanding(t, 150*time.Millisecond)
	stand := func(session, task string) {
		t.Helper()
		conn := raise(t, path, session, "Bash", `{"command":"ls"}`)
		waitCard(t, tb, task)
		_ = readAnswer(t, conn)
		waitNoCard(t, tb, task)
		if !tb.StoodTooLong(session) {
			t.Fatalf("%s isn't remembered", session)
		}
	}
	stand("s1", "d1")
	tb.LeftWaiting("s2")
	if !tb.StoodTooLong("s1") {
		t.Fatal("another session leaving waiting forgot s1")
	}
	tb.LeftWaiting("s1")
	if tb.StoodTooLong("s1") {
		t.Fatal("LeftWaiting didn't forget s1")
	}

	stand("s1", "d1")
	// A request that matches no task, a bad line, and one from another
	// session aren't held for s1, so s1 is still remembered.
	unmatched := raise(t, path, "s9", "Bash", `{"command":"ls"}`)
	_ = readAnswer(t, unmatched)
	bad, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = bad.Write([]byte(`{"v":1,"session_id":"s1"}` + "\n"))
	_ = readAnswer(t, bad)
	bad.Close()
	other := raise(t, path, "s2", "Bash", `{"command":"ls"}`)
	waitCard(t, tb, "d2")
	if !tb.StoodTooLong("s1") {
		t.Fatal("requests not held for s1 forgot it")
	}
	other.Close()
	waitNoCard(t, tb, "d2")

	// A new request held for s1 forgets it while it's held.
	held := raise(t, path, "s1", "Bash", `{"command":"pwd"}`)
	waitCard(t, tb, "d1")
	if tb.StoodTooLong("s1") {
		t.Fatal("a new held request didn't forget s1")
	}
	_ = readAnswer(t, held)
}

// Only the standing time is remembered: a hook that goes away, an answer
// and Serve's end leave nothing.
func TestOnlyStandingTimeRemembers(t *testing.T) {
	tb, path := table(t)
	conn := raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	waitCard(t, tb, "d1")
	conn.Close()
	waitNoCard(t, tb, "d1")
	if tb.StoodTooLong("s1") {
		t.Fatal("a hook that went away is remembered as stood too long")
	}
	conn = raise(t, path, "s2", "Bash", `{"command":"ls"}`)
	id := waitCard(t, tb, "d2")
	if !tb.ApplyAnswer("d2", id, true) {
		t.Fatal("allow didn't apply")
	}
	_ = readAnswer(t, conn)
	if tb.StoodTooLong("s2") {
		t.Fatal("an answered request is remembered as stood too long")
	}

	// Serve's end forgets what stood too long, and remembers no request
	// it closes.
	tb, path = tableStanding(t, 150*time.Millisecond)
	conn = raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	waitCard(t, tb, "d1")
	_ = readAnswer(t, conn)
	waitNoCard(t, tb, "d1")
	if !tb.StoodTooLong("s1") {
		t.Fatal("s1 isn't remembered")
	}
	tb.closeAll()
	if tb.StoodTooLong("s1") {
		t.Fatal("closing the table kept s1")
	}
}

// The memory is bounded: past maxStood sessions, the oldest is forgotten.
func TestStoodBounded(t *testing.T) {
	tb := New(nil, time.Minute)
	tb.mu.Lock()
	for i := 0; i <= maxStood; i++ {
		tb.remember(fmt.Sprintf("s%d", i))
		time.Sleep(time.Microsecond)
	}
	n := len(tb.stood)
	tb.mu.Unlock()
	if n != maxStood {
		t.Fatalf("remembers %d sessions, want %d", n, maxStood)
	}
	if tb.StoodTooLong("s0") || !tb.StoodTooLong(fmt.Sprintf("s%d", maxStood)) || !tb.StoodTooLong("s1") {
		t.Fatal("the oldest session wasn't the one forgotten")
	}
}

// The hook, run against a real table, exits 0 with no output when its
// request is dropped at the standing time.
func TestHookExitsQuietlyOnStandingTime(t *testing.T) {
	tb, path := tableStanding(t, 300*time.Millisecond)
	t.Chdir(filepath.Dir(path))
	in := `{"session_id":"s1","hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"ls"}}`
	var out bytes.Buffer
	done := make(chan int, 1)
	go func() { done <- hookclient.Run(strings.NewReader(in), &out) }()
	waitCard(t, tb, "d1")
	select {
	case code := <-done:
		if code != 0 || out.Len() != 0 {
			t.Fatalf("the hook returned %d printing %q, want 0 and nothing", code, out.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the hook was still waiting 5s after the standing time")
	}
	waitNoCard(t, tb, "d1")
	if !tb.StoodTooLong("s1") {
		t.Fatal("the request isn't remembered as stood too long")
	}
}
