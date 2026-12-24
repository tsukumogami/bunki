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
	ln := listen(t)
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
		{"answered", holding + "\n" + `{"v":1,"decision":"allow","updated_input":` + answered + `}`,
			`{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"allow","updatedInput":` + answered + `}}}` + "\n"},
		{"not held", "", ""},
		{"held and closed unanswered", holding, ""},
		{"an answer before the first word", `{"v":1,"decision":"allow","updated_input":` + answered + `}`, ""},
		{"an allow with no answer", holding + "\n" + `{"v":1,"decision":"allow"}`, ""},
		{"a deny", holding + "\n" + `{"v":1,"decision":"deny","message":"no"}`, ""},
		{"a deny with an input", holding + "\n" + `{"v":1,"decision":"deny","updated_input":` + answered + `}`, ""},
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

// A bunki-core that never says it's holding a question keeps it from the session
// only for a moment, whether it hangs with the question read or is still starting
// and has only opened its socket. The hook then prints nothing and lets the
// connection go. The time is the real one, not a shortened one.
func TestQuestionNoFirstWord(t *testing.T) {
	shortQuestionTime(t, 10*time.Second) // what a hook with no such limit waits
	for name, start := range map[string]func(*testing.T) chan struct{}{
		"a silent core":   func(t *testing.T) chan struct{} { return slowCore(t, "", 0, "") },
		"a starting core": func(t *testing.T) chan struct{} { listen(t); return nil },
	} {
		t.Run(name, func(t *testing.T) {
			gone := start(t)
			began := time.Now()
			out, code := run(questionInput)
			if took := time.Since(began); took > 4*time.Second {
				t.Errorf("the hook took %s", took)
			}
			if code != 0 || out != "" {
				t.Fatalf("= %d %q, want 0 and nothing", code, out)
			}
			if gone != nil {
				wentAway(t, gone)
			}
		})
	}
}

// Once bunki-core says it's holding the question, the hook waits for the person,
// well past the time it gives the first word.
func TestQuestionHeldAnsweredLate(t *testing.T) {
	slowCore(t, holding, 3*time.Second, `{"v":1,"decision":"allow","updated_input":{"answers":{"Which one?":"B"}}}`)
	const want = `{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"allow","updatedInput":{"answers":{"Which one?":"B"}}}}}` + "\n"
	if out, code := run(questionInput); code != 0 || out != want {
		t.Fatalf("= %d %q, want 0 %q", code, out, want)
	}
}

// A bunki-core that holds a question and then hangs keeps it only for the
// question's own limit.
func TestQuestionSilentCore(t *testing.T) {
	shortQuestionTime(t, 100*time.Millisecond)
	gone := slowCore(t, holding, 0, "")
	out, code := run(questionInput)
	if code != 0 || out != "" {
		t.Fatalf("= %d %q, want 0 and nothing", code, out)
	}
	wentAway(t, gone)
}

// Neither of a question's limits is a permission request's: one answered after
// both, with no first word, still gets its answer.
func TestRequestOutlastsQuestionTime(t *testing.T) {
	shortQuestionTime(t, 100*time.Millisecond)
	slowCore(t, "", 3*time.Second, `{"v":1,"decision":"allow"}`)
	if out, code := run(input); code != 0 || out != allowLine {
		t.Fatalf("= %d %q, want 0 %q", code, out, allowLine)
	}
}

// holding is the line bunki-core sends once it holds a question.
const holding = `{"v":1,"decision":"holding"}`

// shortQuestionTime makes the hook's limit on a held question d.
func shortQuestionTime(t *testing.T, d time.Duration) {
	t.Helper()
	questionTime = d
	t.Cleanup(func() { questionTime = QuestionTime })
}

// wentAway checks the hook closed its connection.
func wentAway(t *testing.T, gone chan struct{}) {
	t.Helper()
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Fatal("the hook ended and kept its connection")
	}
}

// listen opens hook.sock in a fresh working directory. Until something accepts
// on it, it's a core that is still starting.
func listen(t *testing.T) net.Listener {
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
	return ln
}

// slowCore is a core that reads the request and sends first at once and late
// after wait, leaving out either that is "". It closes gone once the hook's end
// of the connection is closed.
func slowCore(t *testing.T, first string, wait time.Duration, late string) (gone chan struct{}) {
	t.Helper()
	ln := listen(t)
	gone = make(chan struct{})
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		_, _ = r.ReadString('\n')
		if first != "" {
			_, _ = conn.Write([]byte(first + "\n"))
		}
		if late != "" {
			time.Sleep(wait)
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
