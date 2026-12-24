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

const questionInput = `{"session_id":"s1","hook_event_name":"PermissionRequest","tool_name":"AskUserQuestion","tool_input":{"questions":[{"question":"Which one?","header":"Pick","options":[{"label":"A","description":"a"},{"label":"B","description":"b"}],"multiSelect":false}]}}`

// A question goes to bunki-core whole, and the hook prints an allow only with
// the changed input that holds the answer. Any other reply, a deny included,
// prints nothing, so the question stands in the session.
func TestQuestion(t *testing.T) {
	const answered = `{"questions":[{"question":"Which one?"}],"answers":{"Which one?":"B"}}`
	for _, c := range []struct{ name, answer, want string }{
		{"answered", `{"v":1,"decision":"allow","updated_input":` + answered + `}`,
			`{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"allow","updatedInput":` + answered + `}}}` + "\n"},
		{"closed unanswered", "", ""},
		{"an allow with no answer", `{"v":1,"decision":"allow"}`, ""},
		{"a deny", `{"v":1,"decision":"deny","message":"no"}`, ""},
		{"a deny with an input", `{"v":1,"decision":"deny","updated_input":` + answered + `}`, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := core(t, c.answer)
			if out, code := run(questionInput); code != 0 || out != c.want {
				t.Errorf("= %d %q, want 0 %q", code, out, c.want)
			}
			if line := <-got; !strings.Contains(line, `"tool_name":"AskUserQuestion","tool_input":{"questions":[{"question":"Which one?","header":"Pick"`) {
				t.Errorf("bunki-core was sent %q", line)
			}
		})
	}
}

// A bunki-core that takes a question and never answers keeps it only for the
// question's own limit. Then the hook prints nothing and lets the connection go.
func TestQuestionSilentCore(t *testing.T) {
	shortQuestionTime(t)
	gone := silentCore(t, "")
	out, code := run(questionInput)
	if code != 0 || out != "" {
		t.Fatalf("= %d %q, want 0 and nothing", code, out)
	}
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Fatal("the hook ended and kept its connection")
	}
}

// The question's limit is no permission request's: one answered after it still
// gets its answer.
func TestRequestOutlastsQuestionTime(t *testing.T) {
	shortQuestionTime(t)
	silentCore(t, `{"v":1,"decision":"allow"}`)
	if out, code := run(input); code != 0 || out != allowLine {
		t.Fatalf("= %d %q, want 0 %q", code, out, allowLine)
	}
}

// shortQuestionTime makes the hook's limit on a question 100 milliseconds.
func shortQuestionTime(t *testing.T) {
	t.Helper()
	questionTime = 100 * time.Millisecond
	t.Cleanup(func() { questionTime = QuestionTime })
}

// silentCore is a core that reads the request and says nothing for four times
// the shortened limit, then sends late unless it's "". It closes gone once the
// hook's end of the connection is closed.
func silentCore(t *testing.T, late string) (gone chan struct{}) {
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
	gone = make(chan struct{})
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		_, _ = r.ReadString('\n')
		if late != "" {
			time.Sleep(4 * questionTime)
			_, _ = conn.Write([]byte(late + "\n"))
		}
		_, _ = r.ReadString('\n')
		close(gone)
	}()
	return gone
}

// No call but a question is allowed with a changed input.
func TestChangedInputOnlyForAQuestion(t *testing.T) {
	core(t, `{"v":1,"decision":"allow","updated_input":{"command":"rm"}}`)
	if out, code := run(input); code != 0 || out != "" {
		t.Errorf("= %d %q, want 0 and nothing", code, out)
	}
}
