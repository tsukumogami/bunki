package hookclient

import (
	"bufio"
	"bytes"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

const (
	denyLine  = `{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"deny","message":"The person denied this in bunki."}}}` + "\n"
	allowLine = `{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"allow"}}}` + "\n"
	input     = `{"session_id":"s1","hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"ls"}}`
)

// core listens on hook.sock in a fresh working directory and answers the
// first request with answer ("" to close it unanswered), sending the line
// it read on got.
func core(t *testing.T, answer string) chan string {
	t.Helper()
	dir, err := os.MkdirTemp("", "hook")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Chdir(dir)
	ln, err := net.Listen("unix", socketName)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	got := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		line, _ := bufio.NewReader(conn).ReadString('\n')
		got <- line
		if answer != "" {
			_, _ = conn.Write([]byte(answer + "\n"))
		}
	}()
	return got
}

func run(in string) (string, int) {
	var out bytes.Buffer
	code := Run(strings.NewReader(in), &out)
	return out.String(), code
}

func TestDeny(t *testing.T) {
	got := core(t, `{"v":1,"decision":"deny","message":"The person denied this in bunki."}`)
	out, code := run(input)
	if code != 0 || out != denyLine {
		t.Fatalf("= %d %q, want 0 %q", code, out, denyLine)
	}
	if line := <-got; line != `{"v":1,"session_id":"s1","tool_name":"Bash","tool_input":{"command":"ls"}}`+"\n" {
		t.Fatalf("bunki-core read %q", line)
	}
}

func TestAllow(t *testing.T) {
	core(t, `{"v":1,"decision":"allow"}`)
	if out, code := run(input); code != 0 || out != allowLine {
		t.Fatalf("= %d %q, want 0 %q", code, out, allowLine)
	}
}

// Anything but a clear answer prints nothing, so the request stands in the
// session: no answer, another version, an unknown decision.
func TestNoDecision(t *testing.T) {
	for _, answer := range []string{"", `{"v":2,"decision":"allow"}`, `{"v":1,"decision":"always"}`, `allow`} {
		core(t, answer)
		if out, code := run(input); code != 0 || out != "" {
			t.Errorf("answer %q: = %d %q, want 0 and nothing", answer, code, out)
		}
	}
}

// With no bunki-core listening, or a request the hook can't read, the hook
// prints nothing and exits 0.
func TestNothingToAsk(t *testing.T) {
	dir, err := os.MkdirTemp("", "hook")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	t.Chdir(dir)
	for _, in := range []string{input, `{"tool_name":"Bash"}`, `{"session_id":"s1"}`, `not json`, strings.Repeat("x", MaxInput+1)} {
		if out, code := run(in); code != 0 || out != "" {
			t.Errorf("= %d %q, want 0 and nothing", code, out)
		}
	}
}

// A toolkit question is never a permission request bunki holds: the hook
// prints nothing, exits 0 and never dials bunki-core, so the question stands
// in the session for the person to answer there.
func TestQuestionNotForwarded(t *testing.T) {
	got := core(t, `{"v":1,"decision":"allow"}`)
	question := `{"session_id":"s1","hook_event_name":"PermissionRequest","tool_name":"AskUserQuestion","tool_input":{"questions":[{"question":"Which one?","header":"Pick","options":[{"label":"A","description":"a"},{"label":"B","description":"b"}],"multiSelect":false}]}}`
	out, code := run(question)
	if code != 0 || out != "" {
		t.Errorf("bunki-core holds it as a permission request: = %d %q, want 0 and nothing", code, out)
	}
	select {
	case line := <-got:
		t.Fatalf("bunki-core holds it as a permission request: the hook sent %q", line)
	case <-time.After(200 * time.Millisecond):
	}
}
