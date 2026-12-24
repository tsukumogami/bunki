// Package hookclient is `bunki-core hook`, the program the plugin's
// PermissionRequest hook runs in a task bunki started. It reads the
// harness's request from standard input, hands it to the running bunki-core
// over the unix socket hook.sock in its working directory, which the hook
// command made the data directory, and waits for the person's answer.
//
// On an answer it prints the decision for the harness and returns 0. On
// anything else, a socket that isn't there or refuses, a connection that
// closes, the standing time running out, a termination signal, its parent
// going away, a panic or any error, it prints nothing and returns 0, so the
// request stands in the session for the person to answer there. It never
// returns anything but 0: the harness reads exit status 2 from a hook as a
// deny.
//
// A toolkit question (QuestionTool) raises the same hook. bunki-core closes the
// connection at once unless a page that draws questions has the session's
// conversation open, so the question then stands in the session untouched. When it
// does hold one, it says so first (Holding), and only then does the hook wait for
// the person, up to QuestionTime. A bunki-core that hangs, or has opened its
// socket and is still starting, says nothing, and the hook leaves after
// FirstWordTime. A person's answer comes back as
// the call's whole input with the answers in it. The hook never denies a
// question. render is the one place that knows the hook event's name and the
// shape of its output, which are taken from Claude Code's public hook
// documentation; that a question takes an answer this way is unconfirmed against
// the real program.
//
// It makes the one outbound connection in bunki-core's binary, to that one
// socket name; readonlycheck holds it to that.
package hookclient

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/signal"
	"time"
)

// socketName is the socket the hook dials, relative to its working
// directory, the data directory.
const socketName = "hook.sock"

// Limits.
const (
	// MaxInput is how much of the harness's request the hook reads.
	MaxInput = 1 << 20
	// maxAnswer is the longest answer line the hook reads back. An answered
	// question's holds the call's whole input.
	maxAnswer = MaxInput
	// dialTimeout bounds the connect.
	dialTimeout = time.Second
	// StandingTime is how long the hook waits for an answer before it gives
	// up on its own: 30 seconds past the 45 minutes bunki-core holds a
	// request, and inside the harness's 46-minute timeout.
	StandingTime = 45*time.Minute + 30*time.Second
	// FirstWordTime is how long the hook waits, once connected, for bunki-core
	// to say it's holding a question. Until it has, no page shows the question,
	// so the session gets it back.
	FirstWordTime = 2 * time.Second
	// QuestionTime is StandingTime for a question bunki-core said it's holding:
	// 30 seconds past the 2 minutes it holds one, so a bunki-core that hangs
	// after that can't keep it from the session for longer.
	QuestionTime = 2*time.Minute + 30*time.Second
	// parentCheck is how often the hook checks its parent is still there.
	parentCheck = time.Second
)

// questionTime is QuestionTime, which tests shorten.
var questionTime = QuestionTime

// WireVersion is the version of the one-line messages on the socket.
const WireVersion = 1

// QuestionTool is the harness's toolkit question tool. The harness raises
// the PermissionRequest hook for it, but it's a question for the person, never
// a permission request.
const QuestionTool = "AskUserQuestion"

// Request is the line the hook sends bunki-core.
type Request struct {
	V         int             `json:"v"`
	SessionID string          `json:"session_id"`
	ToolName  string          `json:"tool_name"`
	ToolInput json.RawMessage `json:"tool_input,omitempty"`
}

// Answer is the line bunki-core sends back. UpdatedInput is set only for an
// answered question: the call's own input with the person's answers in it.
type Answer struct {
	V            int             `json:"v"`
	Decision     string          `json:"decision"`
	Message      string          `json:"message,omitempty"`
	UpdatedInput json.RawMessage `json:"updated_input,omitempty"`
}

// Decisions. Holding decides nothing: it's the first word for a question, sent
// once bunki-core holds it, and a permission request has none.
const (
	Allow   = "allow"
	Deny    = "deny"
	Holding = "holding"
)

// output is what the hook prints for the harness.
type output struct {
	HookSpecificOutput struct {
		HookEventName string `json:"hookEventName"`
		Decision      struct {
			Behavior     string          `json:"behavior"`
			Message      string          `json:"message,omitempty"`
			UpdatedInput json.RawMessage `json:"updatedInput,omitempty"`
		} `json:"decision"`
	} `json:"hookSpecificOutput"`
}

// endSignals are the names of the signals that end the hook with no
// output. The hook asks for every signal with a bare signal.Notify, so it
// needs no syscall import, and ignores the rest, among them the runtime's
// own SIGURG.
var endSignals = map[string]bool{"terminated": true, "interrupt": true, "hangup": true, "quit": true}

// Run is the hook: it reads the request from stdin, waits for bunki-core's
// answer and prints the decision to stdout. It always returns 0.
func Run(stdin io.Reader, stdout io.Writer) (code int) {
	defer func() {
		if recover() != nil {
			code = 0
		}
	}()
	line, ok := decide(stdin)
	if !ok {
		return 0
	}
	_, _ = stdout.Write(line)
	return 0
}

// decide does the work of Run and returns the line to print, or false when
// nothing is printed.
func decide(stdin io.Reader) ([]byte, bool) {
	req, err := readRequest(stdin)
	if err != nil {
		return nil, false
	}
	conn, err := net.DialTimeout("unix", socketName, dialTimeout)
	if err != nil {
		return nil, false
	}
	defer conn.Close()
	limit := StandingTime
	if req.ToolName == QuestionTool {
		limit = FirstWordTime
	}
	if err := conn.SetDeadline(time.Now().Add(limit)); err != nil {
		return nil, false
	}

	answered := make(chan Answer, 1)
	go func() {
		defer func() { _ = recover() }()
		if a, err := exchange(conn, req); err == nil {
			answered <- a
		}
		close(answered)
	}()

	signals := make(chan os.Signal, 8)
	signal.Notify(signals)
	defer signal.Stop(signals)
	parent := os.Getppid()
	tick := time.NewTicker(parentCheck)
	defer tick.Stop()
	for {
		select {
		case a, ok := <-answered:
			if !ok {
				return nil, false
			}
			return render(req.ToolName, a)
		case s := <-signals:
			if endSignals[s.String()] {
				return nil, false
			}
		case <-tick.C:
			if os.Getppid() != parent {
				return nil, false
			}
		}
	}
}

// readRequest reads the harness's request, at most MaxInput bytes, keeping
// the session, the tool and its input.
func readRequest(stdin io.Reader) (Request, error) {
	data, err := io.ReadAll(io.LimitReader(stdin, MaxInput+1))
	if err != nil {
		return Request{}, err
	}
	if len(data) > MaxInput {
		return Request{}, errors.New("the request is too long")
	}
	var in struct {
		SessionID string          `json:"session_id"`
		ToolName  string          `json:"tool_name"`
		ToolInput json.RawMessage `json:"tool_input"`
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return Request{}, err
	}
	if in.SessionID == "" || in.ToolName == "" {
		return Request{}, errors.New("the request names no session or no tool")
	}
	return Request{V: WireVersion, SessionID: in.SessionID, ToolName: in.ToolName, ToolInput: in.ToolInput}, nil
}

// exchange sends the request line and reads the answer line. For a question it
// first reads the line that says bunki-core is holding it, and only then gives the
// person questionTime to answer.
func exchange(conn net.Conn, req Request) (Answer, error) {
	line, err := json.Marshal(req)
	if err != nil {
		return Answer{}, err
	}
	if _, err := conn.Write(append(line, '\n')); err != nil {
		return Answer{}, err
	}
	limited := &io.LimitedReader{R: conn, N: maxAnswer}
	r := bufio.NewReader(limited)
	if req.ToolName == QuestionTool {
		first, err := readAnswer(r)
		if err != nil {
			return Answer{}, err
		}
		if first.Decision != Holding {
			return Answer{}, errors.New("an answer to a question bunki-core didn't say it holds")
		}
		if err := conn.SetDeadline(time.Now().Add(questionTime)); err != nil {
			return Answer{}, err
		}
		limited.N = maxAnswer
	}
	return readAnswer(r)
}

// readAnswer reads one of bunki-core's lines.
func readAnswer(r *bufio.Reader) (Answer, error) {
	got, err := r.ReadBytes('\n')
	if err != nil {
		return Answer{}, err
	}
	var a Answer
	if err := json.Unmarshal(got, &a); err != nil {
		return Answer{}, err
	}
	if a.V != WireVersion {
		return Answer{}, errors.New("an answer of another version")
	}
	return a, nil
}

// render is the line printed for an answer to a call of tool: an allow, which
// adds no rule, or a deny with its message. A question is only ever allowed with
// its answers, and no other call is allowed with a changed input; anything else
// prints nothing.
func render(tool string, a Answer) ([]byte, bool) {
	answered := a.Decision == Allow && len(a.UpdatedInput) > 0
	if answered != (tool == QuestionTool) || !answered && len(a.UpdatedInput) > 0 {
		return nil, false
	}
	var out output
	out.HookSpecificOutput.HookEventName = "PermissionRequest"
	switch a.Decision {
	case Allow:
		out.HookSpecificOutput.Decision.Behavior = Allow
		out.HookSpecificOutput.Decision.UpdatedInput = a.UpdatedInput
	case Deny:
		out.HookSpecificOutput.Decision.Behavior = Deny
		out.HookSpecificOutput.Decision.Message = a.Message
	default:
		return nil, false
	}
	line, err := json.Marshal(out)
	if err != nil {
		return nil, false
	}
	return append(line, '\n'), true
}
