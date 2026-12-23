package child

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// This file holds everything the package knows about how Claude Code is
// spoken to: the flags, the lines written to it and the lines read from it.
//
// Most of it was exercised against niwa's stand-in host and its scripted
// child. These parts are unconfirmed: they come from the public Agent SDK or
// from reading, and nothing here has seen a real Claude Code accept them.
//
//   - Whether an "initialize" control request has to come first. The SDK sends
//     one before anything else; niwa's stand-in host doesn't, and neither does
//     this package. openingLines is the place to add it.
//   - flagPromptTool with "stdio", which asks for permission requests on the
//     stream, and the shape of a "can_use_tool" request and of its reply.
//   - That a question reaches the stream as a "can_use_tool" request for
//     questionTool.
//   - "control_cancel_request", which takes a request back.
//   - --session-id and --resume together with stream input.
//   - The "errors" list of an error result.
//   - Turns Claude Code starts by itself, for a finished background task say.
//     A result that names no message is taken for the turn in flight, so one
//     of those could end that turn early in the events.
//   - Whether a running claude keeps the arguments it was started with
//     readable to EndOrphan. If it doesn't, EndOrphan leaves it alone.

// The flags this package adds, the whole of what it puts on a command line.
const (
	flagPrint        = "-p"
	flagInputFormat  = "--input-format"
	flagOutputFormat = "--output-format"
	formatStream     = "stream-json"
	flagVerbose      = "--verbose" // stream output needs it
	flagPromptTool   = "--permission-prompt-tool"
	promptToolStream = "stdio"
)

// refusedFlags are the flags a launch's arguments may not hold: the ones
// above, those that change what the stream carries, those that would make the
// process another session's, and the two that skip permissions beside the
// permission mode. The mode is the caller's to choose, and a session that is to
// ask for nothing has to say so there.
var refusedFlags = []string{
	flagPrint, "--print", flagInputFormat, flagOutputFormat, flagVerbose, flagPromptTool,
	"--include-partial-messages", "--replay-user-messages",
	"-c", "--continue", "--fork-session", "--",
	"--dangerously-skip-permissions", "--allow-dangerously-skip-permissions",
}

// sessionFlags are the flags that name the session a process is.
var sessionFlags = []string{"--session-id", "--resume", "-r"}

// questionTool is the tool Claude Code asks a person a question with.
const questionTool = "AskUserQuestion"

// openingLines are written before the first message.
func openingLines() []any { return nil }

// userLine is a person's message. Its result names it by uuid.
func userLine(uuid, text string) any {
	return map[string]any{
		"type":               "user",
		"message":            map[string]any{"role": "user", "content": text},
		"parent_tool_use_id": nil,
		"uuid":               uuid,
	}
}

// interruptLine asks for the turn in flight to stop.
func interruptLine(id string) any {
	return map[string]any{
		"type":       "control_request",
		"request_id": id,
		"request":    map[string]any{"subtype": "interrupt"},
	}
}

// answerLine replies to a permission request or a question.
func answerLine(req Request, a Answer) any {
	reply := map[string]any{"behavior": "deny", "message": a.Message}
	if a.Allow {
		input := a.Input
		if input == nil {
			input = req.Input
		}
		reply = map[string]any{"behavior": "allow", "updatedInput": input}
	}
	return map[string]any{
		"type":     "control_response",
		"response": map[string]any{"subtype": "success", "request_id": req.ID, "response": reply},
	}
}

// refusalLine answers a control request this package doesn't take.
func refusalLine(id string) any {
	return map[string]any{
		"type":     "control_response",
		"response": map[string]any{"subtype": "error", "request_id": id, "error": "bunki doesn't answer this request"},
	}
}

// resultLine ends a turn.
type resultLine struct {
	Subtype          string          `json:"subtype"`
	IsError          bool            `json:"is_error"`
	Result           json.RawMessage `json:"result"`
	Errors           json.RawMessage `json:"errors"`
	TerminalReason   string          `json:"terminal_reason"`
	UserMessageUUID  string          `json:"user_message_uuid"`
	UserMessageUUIDs []string        `json:"user_message_uuids"`
}

// answers reports whether the result can be the message uuid's. One that
// names messages has to name it; one that names none is taken for it.
func (r resultLine) answers(uuid string) bool {
	named := r.UserMessageUUIDs
	if r.UserMessageUUID != "" {
		named = append(slices.Clone(named), r.UserMessageUUID)
	}
	return len(named) == 0 || slices.Contains(named, uuid)
}

// interrupted reports whether the turn was cut short. An older Claude Code
// gives no terminal reason; its result counts only when an interrupt was sent.
func (r resultLine) interrupted(asked bool) bool {
	switch r.TerminalReason {
	case "aborted_streaming", "aborted_tools":
		return true
	case "":
		return asked && r.Subtype == "error_during_execution"
	}
	return false
}

// maxReason bounds a reason, in bytes.
const maxReason = 2000

// reason says why an error result's turn ended.
func (r resultLine) reason() string {
	var text string
	var list []string
	if json.Unmarshal(r.Errors, &list) == nil {
		text = strings.TrimSpace(strings.Join(list, "; "))
	}
	if text == "" && json.Unmarshal(r.Result, &text) == nil {
		text = strings.TrimSpace(text)
	}
	if text == "" {
		text = r.Subtype
	}
	if text == "" {
		text = "the turn ended in an error"
	}
	if len(text) > maxReason {
		cut := maxReason
		for !utf8.RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut]
	}
	return text
}

// controlLine is a request Claude Code makes, or takes back.
type controlLine struct {
	RequestID string `json:"request_id"`
	Request   struct {
		Subtype  string          `json:"subtype"`
		ToolName string          `json:"tool_name"`
		Input    json.RawMessage `json:"input"`
	} `json:"request"`
}

// responseLine is Claude Code's answer to a request of ours.
type responseLine struct {
	Response struct {
		Subtype   string `json:"subtype"`
		RequestID string `json:"request_id"`
		Error     string `json:"error"`
	} `json:"response"`
}

// read acts on one line of the process's output. It reports false for a line
// it can't parse; a line of a kind it has no use for is fine.
func (p *process) read(line []byte) bool {
	var kind struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(line, &kind) != nil {
		return false
	}
	switch kind.Type {
	case "assistant":
		p.working()
	case "result":
		var r resultLine
		if json.Unmarshal(line, &r) != nil {
			return false
		}
		p.turnEnded(r)
	case "control_request":
		var c controlLine
		if json.Unmarshal(line, &c) != nil || c.RequestID == "" {
			return false
		}
		if c.Request.Subtype != "can_use_tool" {
			p.lines.put(refusalLine(c.RequestID))
			break
		}
		p.working()
		p.asked(Request{
			ID:       c.RequestID,
			Tool:     c.Request.ToolName,
			Question: c.Request.ToolName == questionTool,
			Input:    c.Request.Input,
		})
	case "control_cancel_request":
		var c controlLine
		if json.Unmarshal(line, &c) != nil {
			return false
		}
		p.takenBack(c.RequestID)
	case "control_response":
		var r responseLine
		if json.Unmarshal(line, &r) != nil {
			return false
		}
		p.interruptAnswered(r.Response.RequestID, r.Response.Subtype == "success", r.Response.Error)
	}
	return true
}

// newUUID is a random (version 4) UUID.
func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // it never returns an error
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
