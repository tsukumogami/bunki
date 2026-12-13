package permreq

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// table serves a table on a fresh socket whose lookup knows session s1 as
// task d1 and s2 as task d2, and returns it and the socket's path.
func table(t *testing.T) (*Table, string) {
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
	})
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
	tb := New(func(context.Context, string) (string, bool) { return "d1", true })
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
