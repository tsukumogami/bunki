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
	"github.com/tsukumogami/bunki/core/internal/shown"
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
	return tableWrapped(t, standing, nil)
}

// wrapListener hands each accepted connection through wrap.
type wrapListener struct {
	net.Listener
	wrap func(net.Conn) net.Conn
}

func (l wrapListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return l.wrap(c), nil
}

// tableWrapped is tableStanding with each connection the table accepts
// handed through wrap, when it isn't nil.
func tableWrapped(t *testing.T, standing time.Duration, wrap func(net.Conn) net.Conn) (*Table, string) {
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
	served := ln
	if wrap != nil {
		served = wrapListener{ln, wrap}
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
		tb.Serve(ctx, served)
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
	if card.Tool != "Bash" || card.Text != "Command:\n$ rm -rf build\n\nDescription: clean" || card.RaisedAt == "" || len(card.ID) != 32 {
		t.Fatalf("card = %+v", card)
	}
	if tb.ApplyAnswer("d2", id, false, "") == "" {
		t.Fatal("an answer under another task applied")
	}
	if tb.ApplyAnswer("d1", "other", false, "") == "" {
		t.Fatal("an answer to another id applied")
	}
	if tb.ApplyAnswer("d1", id, false, "") != "" {
		t.Fatal("deny didn't apply")
	}
	if got := readAnswer(t, conn); got != `{"v":1,"decision":"deny","message":"The person denied this in bunki."}`+"\n" {
		t.Fatalf("deny wrote %q", got)
	}
	if tb.ApplyAnswer("d1", id, true, "") == "" {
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
	if tb.ApplyAnswer("d1", second, true, "") != "" {
		t.Fatal("allow didn't apply")
	}
	if got := readAnswer(t, conn); got != `{"v":1,"decision":"allow"}`+"\n" {
		t.Fatalf("allow wrote %q", got)
	}
}

// failingConn fails every write, as a write past its deadline does.
type failingConn struct{ net.Conn }

func (failingConn) Write([]byte) (int, error) { return 0, os.ErrDeadlineExceeded }

// gatedConn holds each write until gate closes.
type gatedConn struct {
	net.Conn
	gate <-chan struct{}
}

func (c gatedConn) Write(b []byte) (int, error) {
	<-c.gate
	return c.Conn.Write(b)
}

// An answer whose write to the hook fails records no line and answers
// not_delivered: the card goes, the connection closes with nothing on it,
// and the session is remembered as handed an answer that didn't reach it
// until its record leaves waiting. A write that succeeds records its line.
func TestAnswerNotDelivered(t *testing.T) {
	for _, allow := range []bool{true, false} {
		tb, path := tableWrapped(t, 0, func(c net.Conn) net.Conn { return failingConn{c} })
		conn := raise(t, path, "s1", "Bash", `{"command":"make deploy"}`)
		id := waitCard(t, tb, "d1")
		if got := tb.ApplyAnswer("d1", id, allow, ""); got != AnswerNotDelivered {
			t.Fatalf("allow=%v: ApplyAnswer = %q, want %q", allow, got, AnswerNotDelivered)
		}
		if got := readAnswer(t, conn); got != "" {
			t.Fatalf("allow=%v: the hook read %q, want nothing", allow, got)
		}
		if tb.Card("d1") != nil {
			t.Fatalf("allow=%v: the card stayed", allow)
		}
		if ls := tb.Lines("d1"); len(ls) != 0 {
			t.Fatalf("allow=%v: lines %+v, want none", allow, ls)
		}
		if got := tb.HandOff("s1"); got != HandOffNotDelivered {
			t.Fatalf("allow=%v: hand-off %q, want %q", allow, got, HandOffNotDelivered)
		}
		if tb.HandOff("s2") != "" || tb.StoodTooLong("s1") {
			t.Fatalf("allow=%v: another session remembered, or s1 as stood too long", allow)
		}
		if got := tb.ApplyAnswer("d1", id, allow, ""); got != AnswerEnded {
			t.Fatalf("allow=%v: a second answer gave %q, want %q", allow, got, AnswerEnded)
		}
		// Still waiting, or unread, keeps it; out of waiting forgets it.
		tb.Observe("s1", time.Now(), true, false)
		tb.Observe("s1", time.Now(), false, false)
		if tb.HandOff("s1") != HandOffNotDelivered {
			t.Fatalf("allow=%v: a reading still waiting forgot s1", allow)
		}
		tb.Observe("s1", time.Now(), false, true)
		if tb.HandOff("s1") != "" {
			t.Fatalf("allow=%v: a reading out of waiting kept s1", allow)
		}
	}

	// A new request held for the session forgets it too.
	tb, path := tableWrapped(t, 0, func(c net.Conn) net.Conn { return failingConn{c} })
	raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	id := waitCard(t, tb, "d1")
	_ = tb.ApplyAnswer("d1", id, true, "")
	waitNoCard(t, tb, "d1")
	raise(t, path, "s1", "Bash", `{"command":"pwd"}`)
	waitCard(t, tb, "d1")
	if tb.HandOff("s1") != "" {
		t.Fatal("a new held request didn't forget s1")
	}
}

// A request one reading saw end in the session isn't answered: the answer
// is ended, nothing reaches the hook and no allowed or denied line is
// recorded.
func TestAnswerAfterEndedInSession(t *testing.T) {
	for _, allow := range []bool{true, false} {
		tb, path := table(t)
		conn := raise(t, path, "s1", "Bash", `{"command":"make deploy"}`)
		id := waitCard(t, tb, "d1")
		at := gaps(time.Now())
		tb.Observe("s1", at(1), false, true)
		if got := tb.ApplyAnswer("d1", id, allow, ""); got != AnswerEnded {
			t.Fatalf("allow=%v: ApplyAnswer = %q, want %q", allow, got, AnswerEnded)
		}
		if ls := tb.Lines("d1"); len(ls) != 0 {
			t.Fatalf("allow=%v: lines %+v, want none", allow, ls)
		}
		if tb.HandOff("s1") != "" {
			t.Fatalf("allow=%v: s1 remembered as handed off", allow)
		}
		// A second reading out of waiting closes the connection; nothing
		// was written to it before.
		tb.Observe("s1", at(2), false, true)
		if got := readAnswer(t, conn); got != "" {
			t.Fatalf("allow=%v: the hook read %q, want nothing", allow, got)
		}
		for _, l := range tb.Lines("d1") {
			if l.Outcome == "allowed" || l.Outcome == "denied" {
				t.Fatalf("allow=%v: line %+v, want no allowed or denied line", allow, l)
			}
		}
	}
}

// The answered line is recorded only once the write has succeeded: while
// the write is held, the card is gone and there's no line yet.
func TestAnswerLineAfterWrite(t *testing.T) {
	gate := make(chan struct{})
	tb, path := tableWrapped(t, 0, func(c net.Conn) net.Conn { return gatedConn{c, gate} })
	conn := raise(t, path, "s1", "Bash", `{"command":"go test ./..."}`)
	id := waitCard(t, tb, "d1")
	done := make(chan string, 1)
	go func() { done <- tb.ApplyAnswer("d1", id, true, "") }()
	waitNoCard(t, tb, "d1")
	time.Sleep(50 * time.Millisecond)
	if ls := tb.Lines("d1"); len(ls) != 0 {
		t.Fatalf("lines %+v before the write, want none", ls)
	}
	select {
	case got := <-done:
		t.Fatalf("ApplyAnswer returned %q before its write", got)
	default:
	}
	close(gate)
	if got := <-done; got != "" {
		t.Fatalf("ApplyAnswer = %q, want applied", got)
	}
	if got := readAnswer(t, conn); got != `{"v":1,"decision":"allow"}`+"\n" {
		t.Fatalf("allow wrote %q", got)
	}
	ls := tb.Lines("d1")
	if len(ls) != 1 || ls[0].Outcome != "allowed" {
		t.Fatalf("lines %+v, want one allowed line", ls)
	}
	if tb.HandOff("s1") != "" {
		t.Fatal("a delivered answer is remembered as handed off")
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
	if tb.ApplyAnswer("d1", id, true, "") == "" {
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

// The card's text per tool: a Bash command, with its own line when the
// call runs outside the sandbox; a Write call's path then its content
// (commandtext_test.go has the rest of both); an Edit or NotebookEdit call's
// labelled parts (edittext_test.go has the rest of those); any other call, or one missing its fields, as indented JSON.
func TestCardText(t *testing.T) {
	cases := []struct {
		name, tool, input, want string
	}{
		{"Bash", "Bash", `{"command":"make"}`, "make"},
		{"Bash outside the sandbox", "Bash", `{"command":"make","dangerouslyDisableSandbox":true}`, OutsideSandbox + "\nmake"},
		{"Bash in the sandbox", "Bash", `{"command":"make","dangerouslyDisableSandbox":false}`, "make"},
		{"Edit", "Edit", `{"file_path":"/w/a.go","old_string":"x","new_string":"y := 1"}`, "File: /w/a.go\n\nReplaced text:\n- x\n\nNew text:\n+ y := 1"},
		{"Write", "Write", `{"file_path":"/w/b.txt","content":"hello"}`, "/w/b.txt\n\nhello"},
		{"NotebookEdit", "NotebookEdit", `{"notebook_path":"/w/n.ipynb","new_source":"print(1)"}`, "Notebook: /w/n.ipynb\nReplaces a cell the call doesn't name.\n\nNew source:\n+ print(1)"},
		{"another tool", "WebFetch", `{"url":"https://example.com","prompt":"read"}`, "{\n  \"url\": \"https://example.com\",\n  \"prompt\": \"read\"\n}"},
		{"Write missing its content", "Write", `{"file_path":"/w/b.txt"}`, "{\n  \"file_path\": \"/w/b.txt\"\n}"},
	}
	for _, c := range cases {
		want := c.want
		if got := cardText(c.tool, json.RawMessage(c.input)); got != want {
			t.Errorf("%s: %q, want %q", c.name, got, want)
		} else {
			t.Logf("%s: %q", c.name, got)
		}
	}
}

// A card whose text names bunki's data directory, in any spelling the
// table was given, is flagged; one that doesn't isn't.
func TestTouchesBunki(t *testing.T) {
	tb, path := table(t)
	tb.SetDataDir("/home/p/.config/bunki/core", "/data/real/core", "", "~/.config/bunki/core")
	for _, c := range []struct {
		input string
		want  bool
	}{
		{`{"command":"cat /home/p/.config/bunki/core/hook-path"}`, true},
		{`{"command":"rm -rf /data/real/core/plugin"}`, true},
		{`{"command":"ls ~/.config/bunki/core"}`, true},
		{`{"command":"ls /home/p/project"}`, false},
	} {
		conn := raise(t, path, "s1", "Bash", c.input)
		waitCard(t, tb, "d1")
		if got := tb.Card("d1").TouchesBunki; got != c.want {
			t.Errorf("%s: touches_bunki %v, want %v", c.input, got, c.want)
		} else {
			t.Logf("%s: touches_bunki %v", c.input, got)
		}
		conn.Close()
		waitNoCard(t, tb, "d1")
	}
}

// The data directory written any other way than its plain spellings still
// counts: JSON-escaped, under ${HOME}, with `..` segments or doubled
// slashes, split by shell quoting or a backslash escape, or as a glob. A
// sibling directory, the parent alone and another home's directory don't.
// A sibling whose name starts with the directory's (bunkix) still counts,
// as it did before: the warning is a hint and errs toward showing.
func TestTouchesBunkiSpellings(t *testing.T) {
	linux := []string{"/home/me/.config/bunki", "~/.config/bunki", "$HOME/.config/bunki", "${HOME}/.config/bunki"}
	mac := []string{"/Users/me/Library/Application Support/bunki", "~/Library/Application Support/bunki",
		"$HOME/Library/Application Support/bunki", "${HOME}/Library/Application Support/bunki"}
	for _, c := range []struct {
		name, text string
		dirs       []string
		want       bool
	}{
		{"the plain path", "cat /home/me/.config/bunki/hook-path", linux, true},
		{"JSON-escaped slashes", `{"path": "\/home\/me\/.config\/bunki\/held"}`, linux, true},
		{"JSON unicode-escaped slashes", `{"path": "\u002fhome\u002fme\u002f.config\u002fbunki"}`, linux, true},
		{"${HOME}", "rm -rf ${HOME}/.config/bunki", linux, true},
		{"${HOME} with a doubled slash", "rm -rf ${HOME}//.config/bunki", linux, true},
		{"a .. segment", "cat /home/me/project/../.config/bunki/hook-path", linux, true},
		{"two .. segments", "cat /home/me/a/b/../../.config/bunki", linux, true},
		{"a .. segment under ~", "ls ~/src/../.config/bunki", linux, true},
		{"a .. segment at the root", "ls /../home/me/.config/bunki", linux, true},
		{"a .. after a command word", "cd /tmp/x/../../home/me/.config//bunki && ls", linux, true},
		{"a . segment", "ls /home/me/./.config/./bunki", linux, true},
		{"doubled slashes", "ls /home//me///.config//bunki", linux, true},
		{"split double quoting", `cat "/home/me/.config/"bunki/hook-path`, linux, true},
		{"split single quoting", `cat '/home/me/.con'fig/bunki`, linux, true},
		{"a backslash escape", `cat /home/me/.config/bun\ki`, linux, true},
		{"JSON-escaped and split quoting", `{"command":"cat \"/home/me/.config/\"bunki"}`, linux, true},
		{"a glob on the last segment", "rm -rf ~/.config/bun*", linux, true},
		{"a glob on every child", "rm -rf ~/.config/*", linux, true},
		{"a glob on an earlier segment", "cat /home/me/.c?nfig/bunki/hook-path", linux, true},
		{"a bracket glob", "cat $HOME/.config/[b]unki", linux, true},
		{"a quoted path with a space", `ls "/Users/me/Library/Application Support/bunki"`, mac, true},
		{"a backslash-escaped space", `ls ~/Library/Application\ Support/bunki`, mac, true},
		{"a glob over the space", "ls ~/Library/Appl*/bunki", mac, true},
		{"a longer name that starts the same way", "ls /home/me/.config/bunkix", linux, true},
		{"a sibling directory", "ls /home/me/.config/other", linux, false},
		{"a glob that doesn't match it", "ls ~/.config/z*", linux, false},
		{"the parent only", "ls /home/me/.config", linux, false},
		{"a .. that leaves it", "ls /home/me/.config/bunki/../other", linux, false},
		{"another home", "ls /home/you/.config/bunki-not", linux, false},
	} {
		if got := touchesBunki(c.text, c.dirs); got != c.want {
			t.Errorf("%s: touchesBunki(%q) = %v, want %v", c.name, c.text, got, c.want)
		}
	}
}

// The card carries the shortened text, the mark and the whole text.
func TestCardShortened(t *testing.T) {
	tb, path := table(t)
	raise(t, path, "s1", "Bash", `{"command":"`+strings.Repeat("z", 3000)+`"}`)
	waitCard(t, tb, "d1")
	c := tb.Card("d1")
	if !c.Shortened || len(c.Text) != shown.MaxText || len(c.FullText) != 3000 {
		t.Fatalf("card shortened %v, text %d, full %d", c.Shortened, len(c.Text), len(c.FullText))
	}
}

// An allow for a shortened request needs the digest of its whole text: one
// with no digest, or the shortened text's, is refused as not shown and the
// request keeps waiting with no line; the whole text's digest allows it. A
// request that isn't shortened needs none.
func TestAllowShortenedNeedsDigest(t *testing.T) {
	tb, path := table(t)
	conn := raise(t, path, "s1", "Bash", `{"command":"`+strings.Repeat("z", 3000)+`"}`)
	id := waitCard(t, tb, "d1")
	c := tb.Card("d1")
	for _, shownText := range []string{"", ShownDigest(c.Text), ShownDigest(c.FullText) + "0"} {
		if got := tb.ApplyAnswer("d1", id, true, shownText); got != AnswerNotShown {
			t.Fatalf("allow with %q gave %q, want %q", shownText, got, AnswerNotShown)
		}
	}
	if tb.Pending("d1") != id || len(tb.Lines("d1")) != 0 {
		t.Fatalf("pending %q, lines %v: a refused allow ended the request", tb.Pending("d1"), tb.Lines("d1"))
	}
	if got := tb.ApplyAnswer("d1", id, true, ShownDigest(c.FullText)); got != "" {
		t.Fatalf("allow with the whole text's digest gave %q", got)
	}
	if got := readAnswer(t, conn); !strings.Contains(got, `"decision":"allow"`) {
		t.Fatalf("hook got %q, want allow", got)
	}

	conn = raise(t, path, "s2", "Bash", `{"command":"ls"}`)
	id = waitCard(t, tb, "d2")
	if got := tb.ApplyAnswer("d2", id, true, ""); got != "" {
		t.Fatalf("allow of a whole card gave %q", got)
	}
	if got := readAnswer(t, conn); !strings.Contains(got, `"decision":"allow"`) {
		t.Fatalf("hook got %q, want allow", got)
	}
}

// A deny for a shortened request needs no digest.
func TestDenyShortenedNeedsNoDigest(t *testing.T) {
	tb, path := table(t)
	conn := raise(t, path, "s1", "Bash", `{"command":"`+strings.Repeat("z", 3000)+`"}`)
	id := waitCard(t, tb, "d1")
	if got := tb.ApplyAnswer("d1", id, false, ""); got != "" {
		t.Fatalf("deny gave %q", got)
	}
	if got := readAnswer(t, conn); !strings.Contains(got, `"decision":"deny"`) {
		t.Fatalf("hook got %q, want deny", got)
	}
}

// waitConnClosed waits for the table to close conn with nothing written.
func waitConnClosed(t *testing.T, conn net.Conn) {
	t.Helper()
	if got := readAnswer(t, conn); got != "" {
		t.Fatalf("the connection got %q, want closed unanswered", got)
	}
}

// A second request for a held session is closed unanswered until a reading
// taken after the card was shown sees the record out of waiting; then the
// next one replaces the held one, whose connection closes unanswered and
// whose card becomes an ended-in-the-session line.
func TestReplacementAfterOneReading(t *testing.T) {
	tb, path := table(t)
	first := raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	id := waitCard(t, tb, "d1")
	second := raise(t, path, "s1", "Bash", `{"command":"pwd"}`)
	waitConnClosed(t, second)
	t.Log("a second request before any reading was closed unanswered")

	// A reading started before the card was shown, one out of waiting
	// inside the gap, a permission wait, an unreadable reading and another
	// session's reading mark nothing ended.
	at := gaps(time.Now())
	tb.Observe("s1", time.Now().Add(-time.Hour), false, true)
	tb.Observe("s1", time.Now(), false, true)
	tb.Observe("s1", at(1), true, false)
	tb.Observe("s1", at(1), false, false)
	tb.Observe("s1", at(1), true, false)
	tb.Observe("s2", at(1), false, true)
	third := raise(t, path, "s1", "Bash", `{"command":"date"}`)
	waitConnClosed(t, third)
	if c := tb.Card("d1"); c == nil || c.ID != id {
		t.Fatalf("card %+v, want the first still", c)
	}
	t.Log("an early, an in-gap, a waiting, an unreadable and another session's reading marked nothing ended")

	tb.Observe("s1", at(2), false, true)
	if c := tb.Card("d1"); c == nil || c.ID != id {
		t.Fatalf("one reading out of waiting closed the card: %+v", c)
	}
	fourth := raise(t, path, "s1", "Bash", `{"command":"whoami"}`)
	waitConnClosed(t, first)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if c := tb.Card("d1"); c != nil && c.ID != id && c.Text == "whoami" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the new request's card didn't show: %+v", tb.Card("d1"))
		}
		time.Sleep(10 * time.Millisecond)
	}
	lines := tb.Lines("d1")
	if len(lines) != 1 || lines[0].Outcome != "ended_in_session" || lines[0].Text != "ls" || lines[0].Tool != "Bash" || lines[0].Kind != "permission" {
		t.Fatalf("lines %+v, want the first ended in the session", lines)
	}
	t.Log("after one reading out of waiting, the next request replaced the held one; the old hook's connection closed unanswered and its card became an ended-in-the-session line")
	_ = fourth
}

// Two readings in a row after the card was shown with no permission wait
// close the card and the hook's connection unanswered; a permission wait
// between them starts the count again, and an unreadable reading counts.
func TestTwoReadingsClose(t *testing.T) {
	tb, path := table(t)
	conn := raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	waitCard(t, tb, "d1")
	at := gaps(time.Now())
	tb.Observe("s1", at(1), false, true)
	tb.Observe("s1", at(1), true, false)
	tb.Observe("s1", at(2), false, false)
	if tb.Card("d1") == nil {
		t.Fatal("readings broken by a permission wait closed the card")
	}
	tb.Observe("s1", at(3), false, true)
	waitConnClosed(t, conn)
	waitNoCard(t, tb, "d1")
	lines := tb.Lines("d1")
	if len(lines) != 1 || lines[0].Outcome != "ended_in_session" {
		t.Fatalf("lines %+v", lines)
	}
	t.Log("an unreadable reading then one out of waiting closed the card and its hook's connection unanswered")

	conn = raise(t, path, "s1", "Bash", `{"command":"pwd"}`)
	waitCard(t, tb, "d1")
	at = gaps(time.Now())
	tb.Observe("s1", at(1), false, false)
	tb.Observe("s1", at(2), false, false)
	waitConnClosed(t, conn)
	waitNoCard(t, tb, "d1")
	t.Log("two unreadable readings closed a card too")
}

// gaps gives the times k ReadingGaps after from, plus a millisecond so
// the card's handout, taken just before from, falls a full gap behind.
func gaps(from time.Time) func(k int) time.Time {
	return func(k int) time.Time {
		return from.Add(time.Duration(k)*ReadingGap + time.Millisecond)
	}
}

// Two readings out of waiting 10 milliseconds apart, just after the card
// was handed out, end nothing and close nothing: the status record may
// trail the hook.
func TestReadingsInsideGap(t *testing.T) {
	tb, path := table(t)
	conn := raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	id := waitCard(t, tb, "d1")
	now := time.Now()
	tb.Observe("s1", now, false, true)
	tb.Observe("s1", now.Add(10*time.Millisecond), false, true)
	if c := tb.Card("d1"); c == nil || c.ID != id {
		t.Fatalf("card %+v after two readings inside the gap, want it kept", c)
	}
	tb.mu.Lock()
	r := tb.bySession["s1"]
	ended, misses := r.ended, r.misses
	tb.mu.Unlock()
	if ended || misses != 0 {
		t.Fatalf("ended %v, misses %d after readings inside the gap, want neither", ended, misses)
	}
	// The request is still answerable from the page.
	if got := tb.ApplyAnswer("d1", id, true, ""); got != "" {
		t.Fatalf("ApplyAnswer = %q, want applied", got)
	}
	if got := readAnswer(t, conn); got != `{"v":1,"decision":"allow"}`+"\n" {
		t.Fatalf("allow wrote %q", got)
	}
}

// The same readings spaced by the gap count: the first marks the request
// ended in the session, and one 10 milliseconds later is inside the gap
// after it, so only one a gap later closes the card.
func TestReadingsSpacedByGap(t *testing.T) {
	tb, path := table(t)
	conn := raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	id := waitCard(t, tb, "d1")
	at := gaps(time.Now())
	tb.Observe("s1", at(1), false, true)
	tb.Observe("s1", at(1).Add(10*time.Millisecond), false, true)
	if c := tb.Card("d1"); c == nil || c.ID != id {
		t.Fatalf("card %+v after one counted reading, want it kept", c)
	}
	if got := tb.ApplyAnswer("d1", id, true, ""); got != AnswerEnded {
		t.Fatalf("ApplyAnswer = %q, want %q", got, AnswerEnded)
	}
	tb.Observe("s1", at(2), false, true)
	waitConnClosed(t, conn)
	waitNoCard(t, tb, "d1")
	if ls := tb.Lines("d1"); len(ls) != 1 || ls[0].Outcome != "ended_in_session" {
		t.Fatalf("lines %+v, want one ended in the session", ls)
	}
}

// A permission wait inside the gap still sets the misses back to none, so
// the next counted reading is the first of two again.
func TestPermissionWaitInsideGapResets(t *testing.T) {
	tb, path := table(t)
	conn := raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	id := waitCard(t, tb, "d1")
	at := gaps(time.Now())
	tb.Observe("s1", at(1), false, false)
	tb.Observe("s1", at(1).Add(10*time.Millisecond), true, false)
	tb.Observe("s1", at(2), false, false)
	if c := tb.Card("d1"); c == nil || c.ID != id {
		t.Fatalf("card %+v, want a permission wait inside the gap to have reset the misses", c)
	}
	tb.Observe("s1", at(3), false, false)
	waitConnClosed(t, conn)
	waitNoCard(t, tb, "d1")
}

// An answered card leaves an allowed or denied line, a hook that went away
// an ended one, and the standing time none; the lines go when Serve ends.
func TestLines(t *testing.T) {
	tb, path := tableStanding(t, 300*time.Millisecond)
	raise(t, path, "s1", "Bash", `{"command":"make"}`)
	id := waitCard(t, tb, "d1")
	tb.ApplyAnswer("d1", id, true, "")
	raise(t, path, "s1", "Write", `{"file_path":"/w/a","content":"x"}`)
	id = waitCard(t, tb, "d1")
	tb.ApplyAnswer("d1", id, false, "")
	gone := raise(t, path, "s1", "Bash", `{"command":"pwd"}`)
	waitCard(t, tb, "d1")
	gone.Close()
	waitNoCard(t, tb, "d1")
	stood := raise(t, path, "s1", "Bash", `{"command":"sleep"}`)
	waitCard(t, tb, "d1")
	waitConnClosed(t, stood)
	var got []string
	for _, l := range tb.Lines("d1") {
		if l.Time == "" || !strings.HasPrefix(l.ID, "request-") {
			t.Errorf("line %+v", l)
		}
		got = append(got, l.Outcome+":"+l.Tool+":"+strings.ReplaceAll(l.Text, "\n", " "))
	}
	want := "allowed:Bash:make,denied:Write:/w/a  x,ended_in_session:Bash:pwd"
	if strings.Join(got, ",") != want {
		t.Fatalf("lines %q, want %q", strings.Join(got, ","), want)
	}
	if len(tb.Lines("d2")) != 0 {
		t.Fatal("another task has lines")
	}
	t.Logf("lines: %s", want)
}

// A session's newest 200 ended requests keep their lines; the oldest go.
func TestLinesKeepTheNewest200(t *testing.T) {
	tb, path := table(t)
	for i := range 201 {
		conn := raise(t, path, "s1", "Bash", fmt.Sprintf(`{"command":"make n%d"}`, i))
		id := waitCard(t, tb, "d1")
		if problem := tb.ApplyAnswer("d1", id, false, ""); problem != "" {
			t.Fatalf("request %d wasn't answered: %s", i, problem)
		}
		_ = conn.Close()
	}
	lines := tb.Lines("d1")
	if len(lines) != 200 || lines[0].Text != "make n1" || lines[199].Text != "make n200" {
		t.Fatalf("%d lines, from %q to %q, want the newest 200", len(lines), lines[0].Text, lines[len(lines)-1].Text)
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
	if tb.ApplyAnswer("d1", id, true, "") == "" {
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
	tb.Observe("s2", time.Now(), false, true)
	tb.Observe("s1", time.Now(), true, false)
	tb.Observe("s1", time.Now(), false, false)
	if !tb.StoodTooLong("s1") {
		t.Fatal("another session leaving waiting, or s1 waiting or unread, forgot s1")
	}
	tb.Observe("s1", time.Now(), false, true)
	if tb.StoodTooLong("s1") {
		t.Fatal("a reading out of waiting didn't forget s1")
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
	if tb.ApplyAnswer("d2", id, true, "") != "" {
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
		tb.remember(fmt.Sprintf("s%d", i), HandOffStoodTooLong)
		time.Sleep(time.Microsecond)
	}
	n := len(tb.handedOff)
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

// A message delivered over a held request declines it: the card goes, the
// connection closes with nothing written, and the line says declined. A
// stale id, another task's id or a second decline changes nothing.
func TestDecline(t *testing.T) {
	tb, path := table(t)
	conn := raise(t, path, "s1", "Bash", `{"command":"make release"}`)
	id := waitCard(t, tb, "d1")
	if got := tb.Pending("d1"); got != id {
		t.Fatalf("pending %q, want %q", got, id)
	}
	if tb.Pending("d2") != "" {
		t.Fatal("another task has a pending request")
	}
	if tb.Decline("d2", id) || tb.Decline("d1", "other") || tb.Decline("d1", "") {
		t.Fatal("a decline of another task's or another id applied")
	}
	if tb.Card("d1") == nil {
		t.Fatal("the card went after declines that didn't apply")
	}
	if !tb.Decline("d1", id) {
		t.Fatal("decline didn't apply")
	}
	waitConnClosed(t, conn)
	if tb.Card("d1") != nil || tb.Pending("d1") != "" {
		t.Fatal("the card stayed after the decline")
	}
	if tb.Decline("d1", id) {
		t.Fatal("a second decline applied")
	}
	if tb.ApplyAnswer("d1", id, true, "") == "" {
		t.Fatal("an answer to a declined request applied")
	}
	lines := tb.Lines("d1")
	if len(lines) != 1 || lines[0].Outcome != "declined" || lines[0].Tool != "Bash" || lines[0].Text != "make release" || lines[0].Time == "" {
		t.Fatalf("lines %+v, want one declined Bash line for make release", lines)
	}
	t.Logf("declined: the connection closed unanswered and the line reads %s %s %q", lines[0].Outcome, lines[0].Tool, lines[0].Text)
}

// When the hook went away first, as when niwa's retask ends the session's
// prompt and the harness ends the hook before the send returns, the
// request's ended-in-the-session line becomes declined. A line for an
// answered request, or for another request, stays as it was.
func TestDeclineAfterHookGone(t *testing.T) {
	tb, path := table(t)
	raise(t, path, "s1", "Bash", `{"command":"make"}`)
	allowed := waitCard(t, tb, "d1")
	tb.ApplyAnswer("d1", allowed, true, "")
	other := raise(t, path, "s1", "Bash", `{"command":"pwd"}`)
	waitCard(t, tb, "d1")
	other.Close()
	waitNoCard(t, tb, "d1")
	gone := raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	id := waitCard(t, tb, "d1")
	gone.Close()
	waitNoCard(t, tb, "d1")
	if tb.Decline("d1", allowed) {
		t.Fatal("an allowed request was declined")
	}
	if !tb.Decline("d1", id) {
		t.Fatal("the gone request's line wasn't declined")
	}
	var got []string
	for _, l := range tb.Lines("d1") {
		got = append(got, l.Outcome+":"+l.Text)
	}
	if want := "allowed:make,ended_in_session:pwd,declined:ls"; strings.Join(got, ",") != want {
		t.Fatalf("lines %q, want %q", strings.Join(got, ","), want)
	}
}

// A toolkit question is never held: its connection is closed unanswered,
// it gets no card and leaves no line, and a permission request after it is
// held as before.
func TestQuestionNotHeld(t *testing.T) {
	tb, path := table(t)
	conn := raise(t, path, "s1", "AskUserQuestion", `{"questions":[{"question":"Which one?","header":"Pick","options":[{"label":"A","description":"a"},{"label":"B","description":"b"}],"multiSelect":false}]}`)
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	line, err := bufio.NewReader(conn).ReadString('\n')
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatalf("bunki-core holds it as a permission request: the connection stayed open, card %+v", tb.Card("d1"))
	}
	if line != "" {
		t.Fatalf("bunki-core holds it as a permission request: it answered %q", line)
	}
	if c := tb.Card("d1"); c != nil {
		t.Fatalf("bunki-core holds it as a permission request: card %+v", c)
	}
	if ls := tb.Lines("d1"); len(ls) != 0 {
		t.Fatalf("bunki-core holds it as a permission request: lines %+v", ls)
	}
	raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	waitCard(t, tb, "d1")
	if c := tb.Card("d1"); c == nil || c.Tool != "Bash" || c.Text != "ls" {
		t.Fatalf("card = %+v, want the Bash request", c)
	}
}

// waitChanges waits for the table's change count to reach want, failing
// when it's still short after 5 seconds or goes past it.
func waitChanges(t *testing.T, tb *Table, want uint64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		got := tb.Changes()
		if got == want {
			return
		}
		if got > want {
			t.Fatalf("changes = %d, want %d", got, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("changes = %d, want %d", tb.Changes(), want)
}

// The change count moves once for each request held and once for each one
// that stops being held, whichever way it ends, and not for a request the
// table doesn't hold.
func TestChanges(t *testing.T) {
	tb, path := table(t)
	if got := tb.Changes(); got != 0 {
		t.Fatalf("a new table counts %d changes", got)
	}

	conn := raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	id := waitCard(t, tb, "d1")
	waitChanges(t, tb, 1)
	t.Log("held: 1")

	// A second request while the first is held, and one for a session no
	// task lists, are closed unanswered and change nothing held.
	second := raise(t, path, "s1", "Bash", `{"command":"pwd"}`)
	waitConnClosed(t, second)
	unmatched := raise(t, path, "s9", "Bash", `{"command":"pwd"}`)
	waitConnClosed(t, unmatched)
	if got := tb.Changes(); got != 1 {
		t.Fatalf("a refused and an unmatched request counted: changes = %d, want 1", got)
	}

	if tb.ApplyAnswer("d1", id, true, "") != "" {
		t.Fatal("allow didn't apply")
	}
	readAnswer(t, conn)
	waitChanges(t, tb, 2)
	t.Log("answered: 2")

	raise(t, path, "s2", "Bash", `{"command":"make release"}`)
	id = waitCard(t, tb, "d2")
	waitChanges(t, tb, 3)
	if !tb.Decline("d2", id) {
		t.Fatal("decline didn't apply")
	}
	waitChanges(t, tb, 4)
	t.Log("held and declined: 4")

	conn = raise(t, path, "s2", "Bash", `{"command":"go vet ./..."}`)
	waitCard(t, tb, "d2")
	waitChanges(t, tb, 5)
	_ = conn.Close()
	waitNoCard(t, tb, "d2")
	waitChanges(t, tb, 6)
	t.Log("held and its hook gone: 6")

	conn = raise(t, path, "s1", "Bash", `{"command":"git status"}`)
	waitCard(t, tb, "d1")
	waitChanges(t, tb, 7)
	at := gaps(time.Now())
	tb.Observe("s1", at(1), false, false)
	tb.Observe("s1", at(2), false, false)
	waitConnClosed(t, conn)
	waitChanges(t, tb, 8)
	t.Log("held and closed by two readings: 8")
}

// A request dropped at the standing time counts as a change too.
func TestChangesStandingTime(t *testing.T) {
	tb, path := tableStanding(t, 150*time.Millisecond)
	conn := raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	waitCard(t, tb, "d1")
	waitChanges(t, tb, 1)
	if got := readAnswer(t, conn); got != "" {
		t.Fatalf("the standing time wrote %q", got)
	}
	waitNoCard(t, tb, "d1")
	waitChanges(t, tb, 2)
}
