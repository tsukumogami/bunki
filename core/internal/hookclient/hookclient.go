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
// A toolkit question (QuestionTool) raises the same hook but isn't a
// permission request: the hook prints nothing and returns 0 at once, without
// dialing bunki-core, so the question stands in the session untouched.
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
	// maxAnswer is the longest answer line the hook reads back.
	maxAnswer = 4 << 10
	// dialTimeout bounds the connect.
	dialTimeout = time.Second
	// StandingTime is how long the hook waits for an answer before it gives
	// up on its own: 30 seconds past the 45 minutes bunki-core holds a
	// request, and inside the harness's 46-minute timeout.
	StandingTime = 45*time.Minute + 30*time.Second
	// parentCheck is how often the hook checks its parent is still there.
	parentCheck = time.Second
)

// WireVersion is the version of the one-line messages on the socket.
const WireVersion = 1

// QuestionTool is the harness's toolkit question tool. The harness raises
// the PermissionRequest hook for it, but it's a question for the person in
// the session, never a permission request bunki holds.
const QuestionTool = "AskUserQuestion"

// Request is the line the hook sends bunki-core.
type Request struct {
	V         int             `json:"v"`
	SessionID string          `json:"session_id"`
	ToolName  string          `json:"tool_name"`
	ToolInput json.RawMessage `json:"tool_input,omitempty"`
}

// Answer is the line bunki-core sends back.
type Answer struct {
	V        int    `json:"v"`
	Decision string `json:"decision"`
	Message  string `json:"message,omitempty"`
}

// Decisions.
const (
	Allow = "allow"
	Deny  = "deny"
)

// output is what the hook prints for the harness.
type output struct {
	HookSpecificOutput struct {
		HookEventName string `json:"hookEventName"`
		Decision      struct {
			Behavior string `json:"behavior"`
			Message  string `json:"message,omitempty"`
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
	if err != nil || req.ToolName == QuestionTool {
		return nil, false
	}
	conn, err := net.DialTimeout("unix", socketName, dialTimeout)
	if err != nil {
		return nil, false
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(StandingTime)); err != nil {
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
			return render(a)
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

// exchange sends the request line and reads the answer line.
func exchange(conn net.Conn, req Request) (Answer, error) {
	line, err := json.Marshal(req)
	if err != nil {
		return Answer{}, err
	}
	if _, err := conn.Write(append(line, '\n')); err != nil {
		return Answer{}, err
	}
	r := bufio.NewReaderSize(io.LimitReader(conn, maxAnswer), maxAnswer)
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

// render is the line printed for an answer: an allow, which adds no rule,
// or a deny with its message.
func render(a Answer) ([]byte, bool) {
	var out output
	out.HookSpecificOutput.HookEventName = "PermissionRequest"
	switch a.Decision {
	case Allow:
		out.HookSpecificOutput.Decision.Behavior = Allow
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
