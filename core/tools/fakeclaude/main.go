// Command fakeclaude stands in for Claude Code in core/internal/child's
// tests: it speaks the stream protocol on its input and output, calls no
// model and needs no login. It follows the scripted child in niwa's
// test/standin, so it shows what this repository expects of Claude Code, not
// what Claude Code does.
//
// A message is answered with "echo: <message>", unless it is one of these:
//
//	long          the turn runs until it's interrupted
//	fail          the turn ends in an error
//	fail and exit the same, and the process exits with status 1
//	exit          the process exits with status 3 in mid-turn
//	say and exit  the same, after part of an answer
//	die           the process is killed in mid-turn
//	die at the next  the turn ends, and the next message kills the process unread
//	garbage       a line that isn't JSON and one of 17 MiB come first
//	permission    permission for a Bash call is asked for; the answer is echoed
//	question      a question is asked; what was chosen is logged, the answer echoed
//	questions     the same with two at once, the second taking several options
//	bad question  the same with an input that isn't in the documented shape
//	take back     permission is asked for and the request taken back
//	race <time>   the same, <time> later; an answer that came first is taken
//	two           two permissions are asked for at once; the answers are echoed
//	again         permission is asked for after every answer, until it's interrupted
//	two keys      permission is asked for with a command under two spellings
//	stop reading  one is asked for with 1 MiB of input, and nothing is read after
//	no id         a request without an id
//	stray         a request on the line of some other text
//	joined        a request on the line of another message
//	long request  a request of 17 MiB
//	leave         a process that ignores SIGTERM is left in the group
//	escape        one is left outside the group, holding the output for 3 seconds
//
// A message that comes in the middle of a turn ends the process with status
// 4, so a test sees one that wasn't held back.
//
// Before a message that ends the process, or that is answered with a request
// nobody can read, takes effect, the program waits for a file named MayEnd in the
// folder it runs in. The test writes it once its sends have answered: a send whose
// process ends while its message is being written can't say whether it arrived.
//
// With --fake-script <file> among the launch's arguments the program does none of
// this: it becomes /bin/sh running that file. A test that needs a session of its
// own writes one as a plain file and starts this program, which was built before
// any test ran. Were the script itself the program, its start could fail on Linux
// with "text file busy": a child that another test starts while the script is
// being written holds it open for writing until the child runs its own program.
// Without a file to run, the program exits with status 6.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"time"
)

// shape is what every command line starts with.
var shape = []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--permission-prompt-tool", "stdio"}

// MayEnd is the file that lets a message end the process.
const MayEnd = "may-end"

// mayEnd waits for MayEnd.
func mayEnd() {
	for range 3000 {
		if _, err := os.Stat(MayEnd); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	fail(5, "the test never wrote "+MayEnd)
}

// Start is the first line of the log: how the process was started.
type Start struct {
	Args []string
	Env  []string
	Dir  string
}

type line struct {
	Type      string `json:"type"`
	UUID      string `json:"uuid"`
	RequestID string `json:"request_id"`
	Message   struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"message"`
	Request struct {
		Subtype string `json:"subtype"`
	} `json:"request"`
	Response struct {
		RequestID string          `json:"request_id"`
		Subtype   string          `json:"subtype"`
		Response  json.RawMessage `json:"response"`
	} `json:"response"`
}

func main() {
	args := os.Args[1:]
	if len(args) == 2 && args[0] == "sleep" {
		signal.Ignore(syscall.SIGTERM)
		d, _ := time.ParseDuration(args[1])
		time.Sleep(d)
		return
	}
	if len(args) < len(shape) || !slices.Equal(args[:len(shape)], shape) {
		fail(2, "unexpected arguments")
	}
	// The rest is the launch's, --fake-* flags of this program's among it.
	if i := slices.Index(args, "--fake-script"); i >= 0 {
		become(args[i+1:])
	}
	has := func(name string) bool { return slices.Contains(args, name) }
	if has("--fake-ignore-term") {
		signal.Ignore(syscall.SIGTERM)
	}
	log := func(any) {}
	if i := slices.Index(args, "--fake-log"); i >= 0 {
		f, err := os.OpenFile(args[i+1], os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			fail(2, err.Error())
		}
		enc := json.NewEncoder(f)
		log = func(v any) { _ = enc.Encode(v) }
	}
	dir, _ := os.Getwd()
	log(Start{Args: args, Env: os.Environ(), Dir: dir})

	s := &session{log: log, refuse: has("--fake-refuse-interrupt")}
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(nil, 1<<20)
	for in.Scan() {
		log(json.RawMessage(slices.Clone(in.Bytes())))
		var l line
		if err := json.Unmarshal(in.Bytes(), &l); err != nil {
			fail(2, err.Error())
		}
		s.take(l)
	}
	for has("--fake-ignore-close") {
		time.Sleep(time.Hour)
	}
}

// become replaces this process with a shell that runs the script rest starts with.
func become(rest []string) {
	if len(rest) == 0 {
		fail(6, "--fake-script names no file")
	}
	if info, err := os.Stat(rest[0]); err != nil {
		fail(6, "--fake-script: "+err.Error())
	} else if !info.Mode().IsRegular() {
		fail(6, "--fake-script: "+rest[0]+" isn't a file")
	}
	err := syscall.Exec("/bin/sh", []string{"/bin/sh", rest[0]}, os.Environ())
	fail(6, "--fake-script: /bin/sh: "+err.Error())
}

// Chosen is the log's line for an answered question: what the person chose, by
// the question's text, as an agent would read it.
type Chosen struct {
	Chosen map[string]string
}

type session struct {
	log    func(any)
	input  any      // what the question being waited on asks, or nil
	turn   string   // the uuid of the message being answered, or ""
	asked  []string // the requests being waited on
	late   []string // those taken back, whose answers may have crossed that
	got    []string // the answers so far
	turns  int
	again  bool // the turn asks after every answer
	refuse bool
}

func (s *session) take(l line) {
	switch l.Type {
	case "user":
		if l.Message.Role != "user" || l.UUID == "" {
			fail(2, "a message without a role or uuid")
		}
		if s.turn != "" {
			fail(4, "a message in the middle of a turn")
		}
		s.turn = l.UUID
		if s.turns == 0 {
			print(map[string]any{"type": "system", "subtype": "init"})
		}
		s.turns++
		s.answer(l.Message.Content)
	case "control_request":
		if l.Request.Subtype != "interrupt" {
			fail(2, "an unexpected control request")
		}
		if s.refuse {
			print(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "error", "request_id": l.RequestID, "error": "not now"}})
			s.end(map[string]any{"subtype": "error_during_execution", "is_error": true})
			return
		}
		print(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "request_id": l.RequestID, "response": map[string]any{}}})
		if s.turn != "" {
			// Nothing waits for an answer any more; one may be on its way.
			s.late = append(s.late, s.asked...)
			s.asked, s.got, s.input, s.again = nil, nil, nil, false
			s.end(map[string]any{"subtype": "error_during_execution", "is_error": true, "terminal_reason": "aborted_streaming"})
		}
	case "control_response":
		if slices.Contains(s.late, l.Response.RequestID) {
			return
		}
		i := slices.Index(s.asked, l.Response.RequestID)
		if i < 0 || l.Response.Subtype != "success" {
			fail(2, "an answer to nothing that was asked")
		}
		s.asked = slices.Delete(s.asked, i, i+1)
		if s.input != nil {
			s.chosen(l.Response.Response)
			s.input = nil
		}
		s.got = append(s.got, string(l.Response.Response))
		if s.again {
			time.Sleep(50 * time.Millisecond) // so the request comes right before an interrupt sent with the answer
			s.ask("Bash", map[string]any{"command": "ls"})
		}
		if len(s.asked) == 0 {
			s.reply(strings.Join(s.got, " "))
			s.got = nil
		}
	default:
		fail(2, "an unexpected line")
	}
}

func (s *session) answer(msg string) {
	if d, ok := strings.CutPrefix(msg, "race "); ok {
		wait, err := time.ParseDuration(d)
		if err != nil {
			fail(2, err.Error())
		}
		s.ask("Bash", map[string]any{"command": "ls"})
		time.Sleep(wait)
		s.late = append(s.late, s.asked...)
		s.takeBack()
		s.reply(msg)
		return
	}
	switch msg {
	case "fail and exit", "say and exit", "exit", "die", "no id", "stray", "joined", "long request":
		mayEnd()
	}
	switch msg {
	case "long":
	case "fail", "fail and exit":
		s.end(map[string]any{"subtype": "error_during_execution", "is_error": true, "errors": []string{"the model is overloaded"}})
		if msg != "fail" {
			fail(1, "a word on standard error")
		}
	case "say and exit":
		s.say(msg)
		fail(3, "a word on standard error")
	case "exit":
		fail(3, "a word on standard error")
	case "die":
		_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
		time.Sleep(time.Hour)
	case "die at the next":
		s.reply(msg)
		// One byte, to know that it's there: nothing is logged or answered.
		_, _ = os.Stdin.Read(make([]byte, 1))
		mayEnd()
		_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
		time.Sleep(time.Hour)
	case "garbage":
		fmt.Println("this isn't JSON")
		fmt.Println(`{"type":"assistant","text":"` + strings.Repeat("x", 17<<20) + `"}`)
		s.reply(msg)
	case "permission":
		s.ask("Bash", map[string]any{"command": "ls"})
	case "question":
		s.question(database)
	case "questions":
		s.question(database, checks)
	case "bad question":
		s.question("Which one?")
	case "take back":
		s.ask("Bash", map[string]any{"command": "ls"})
		s.takeBack()
		s.reply(msg)
	case "two":
		s.ask("Bash", map[string]any{"command": "ls"})
		s.ask("Bash", map[string]any{"command": "pwd"})
	case "again":
		s.again = true
		s.ask("Bash", map[string]any{"command": "ls"})
	case "two keys":
		s.ask("Bash", map[string]any{"command": "ls", "Command": "rm"})
	case "stop reading":
		s.ask("Bash", map[string]any{"command": strings.Repeat("x", 1<<20)})
		time.Sleep(time.Hour)
	case "no id":
		print(request("", "Bash", map[string]any{"command": "ls"}))
	case "stray":
		fmt.Print("a word without its newline")
		s.ask("Bash", map[string]any{"command": "ls"})
	case "joined":
		fmt.Print(`{"type":"assistant","message":{"role":"assistant","content":[]}}`)
		s.ask("Bash", map[string]any{"command": "ls"})
	case "long request":
		s.ask("Bash", map[string]any{"command": strings.Repeat("x", 17<<20)})
	case "leave":
		leave("1h", nil)
		s.reply(msg)
	case "escape":
		leave("3s", &syscall.SysProcAttr{Setpgid: true})
		s.reply(msg)
	default:
		s.reply(msg)
	}
}

// The questions asked, in the shape Claude Code documents.
var (
	database = map[string]any{"question": "Which database should this use?", "header": "Database", "multiSelect": false, "options": []any{
		map[string]any{"label": "SQLite", "description": "One file, no server"},
		map[string]any{"label": "Postgres", "description": "A server", "preview": "docker run postgres"},
	}}
	checks = map[string]any{"question": "Which checks should run?", "header": "Checks", "multiSelect": true, "options": []any{
		map[string]any{"label": "Lint", "description": "The linter"},
		map[string]any{"label": "Unit", "description": "The unit tests"},
		map[string]any{"label": "Race", "description": "The race detector"},
	}}
)

func (s *session) question(questions ...any) {
	s.input = questions
	s.ask("AskUserQuestion", map[string]any{"questions": questions})
}

// chosen logs what an allow of the question answers. The questions have to come
// back as they were asked, since the reply's input replaces the whole of it.
func (s *session) chosen(reply json.RawMessage) {
	var r struct {
		Behavior string `json:"behavior"`
		Input    struct {
			Questions json.RawMessage   `json:"questions"`
			Answers   map[string]string `json:"answers"`
		} `json:"updatedInput"`
	}
	if err := json.Unmarshal(reply, &r); err != nil {
		fail(2, err.Error())
	}
	if r.Behavior != "allow" {
		return
	}
	var asked, back any
	b, _ := json.Marshal(s.input)
	_ = json.Unmarshal(b, &asked)
	_ = json.Unmarshal(r.Input.Questions, &back)
	if !reflect.DeepEqual(asked, back) {
		fail(2, "the questions didn't come back as they were asked")
	}
	s.log(Chosen{r.Input.Answers})
}

func (s *session) ask(tool string, input any) {
	id := fmt.Sprintf("request-%d-%d", s.turns, len(s.asked)+len(s.got))
	s.asked = append(s.asked, id)
	print(request(id, tool, input))
}

func request(id, tool string, input any) map[string]any {
	r := map[string]any{"type": "control_request",
		"request": map[string]any{"subtype": "can_use_tool", "tool_name": tool, "input": input}}
	if id != "" {
		r["request_id"] = id
	}
	return r
}

func (s *session) takeBack() {
	for _, id := range s.asked {
		print(map[string]any{"type": "control_cancel_request", "request_id": id})
	}
	s.asked = nil
}

func (s *session) say(text string) {
	print(map[string]any{"type": "assistant", "message": map[string]any{"role": "assistant",
		"content": []any{map[string]any{"type": "text", "text": "echo: " + text}}}})
}

func (s *session) reply(text string) {
	s.say(text)
	s.end(map[string]any{"subtype": "success", "is_error": false, "result": "echo: " + text})
}

func (s *session) end(result map[string]any) {
	result["type"] = "result"
	result["num_turns"] = s.turns
	result["user_message_uuid"] = s.turn
	s.turn = ""
	print(result)
}

// leave starts this program as one that only sleeps, holding the output open.
func leave(d string, attr *syscall.SysProcAttr) {
	self, err := os.Executable()
	if err != nil {
		fail(2, err.Error())
	}
	cmd := exec.Command(self, "sleep", d)
	cmd.Stdout = os.Stdout
	cmd.SysProcAttr = attr
	if err := cmd.Start(); err != nil {
		fail(2, err.Error())
	}
}

func print(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		fail(2, err.Error())
	}
	if _, err := os.Stdout.Write(append(b, '\n')); err != nil {
		os.Exit(1)
	}
}

func fail(code int, why string) {
	fmt.Fprintln(os.Stderr, "fakeclaude: "+why)
	os.Exit(code)
}
