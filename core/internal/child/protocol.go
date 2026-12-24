package child

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// This file holds everything the package knows about how Claude Code is
// spoken to but its flags, which are in command.go: the lines written to it and
// the lines read from it.
//
// Most of it was exercised against niwa's stand-in host and its scripted
// child, neither of which is Claude Code. These parts are unconfirmed: they
// come from the public Agent SDK or from reading, and nothing here has seen a
// real Claude Code accept them.
//
//   - Whether an "initialize" control request has to come first. The SDK sends
//     one before anything else; niwa's stand-in host doesn't, and neither does
//     this package. openingLines is the place to add it.
//   - flagPromptTool with "stdio", which asks for permission requests on the
//     stream, and the shape of a "can_use_tool" request and of its reply.
//   - "decisionClassification" in that reply, and what each label below makes
//     Claude Code write in the session's record.
//   - That a request's line spells out requestMark, with no escapes.
//   - That a question reaches the stream as a "can_use_tool" request for
//     questionTool, and the shape of its input.
//   - That a question is answered by an allow whose "updatedInput" is its own
//     input with "answers" added, from each question's text to its answer; that
//     a question may be left out of them; that several choices are one string,
//     joined with ", "; that a typed text may stand where a label would; and that
//     "answers", "annotations" and "response" are the only fields that hold what
//     a person said.
//   - "control_cancel_request", which takes a request back.
//   - The "interrupt" control request, its "control_response", and that the
//     process lives on and takes the next message.
//   - A message's "uuid", and "user_message_uuid" and "user_message_uuids" in a
//     result, which say whose result it is.
//   - "terminal_reason", with "aborted_streaming" or "aborted_tools" for a turn
//     that was interrupted. That an older Claude Code ends one with
//     "error_during_execution" and no terminal reason is an assumption.
//   - --session-id and --resume together with stream input.
//   - The "errors" list of an error result.
//   - Turns Claude Code starts by itself, for a finished background task say.
//     A result that names no message is taken for the turn in flight, so one
//     of those could end that turn early in the events.
//   - Whether a running claude keeps the arguments it was started with
//     readable to EndOrphan. If it doesn't, EndOrphan leaves it alone.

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
		"type":       requestMark,
		"request_id": id,
		"request":    map[string]any{"subtype": "interrupt"},
	}
}

// The labels a reply carries: who decided. Only a person's answer has one of
// the first two.
const (
	labelAllowed = "user_temporary" // a person allowed this one call
	labelDenied  = "user_reject"    // a person denied it
	labelRefused = "config"         // bunki refused by itself
)

// notAllowed is what the agent is told of an allow that isn't one: no person
// gave it, it changes what the person read, or its answers don't fit.
const notAllowed = "bunki refused this: it had no person's permission for the call as it is. Go on without this, or end the turn and say what you need."

// answerLine replies to a permission request or a question. The tool runs only
// when a person allowed the call as it is, and an allow holds nothing but the
// call's own input, with the person's answers added to a question's: no rule and
// no mode.
func answerLine(req Request, a Answer) any {
	input, ok := req.Input, len(a.Answers) == 0
	if req.Question {
		input, ok = AnsweredInput(req.Input, a.Answers)
	}
	var reply map[string]any
	switch {
	case a.Allow && a.ByPerson && a.Input == nil && ok:
		reply = map[string]any{"behavior": "allow", "updatedInput": input, "decisionClassification": labelAllowed}
	case a.Allow:
		reply = map[string]any{"behavior": "deny", "message": notAllowed, "decisionClassification": labelRefused}
	case a.ByPerson:
		reply = map[string]any{"behavior": "deny", "message": a.Message, "decisionClassification": labelDenied}
	default:
		reply = map[string]any{"behavior": "deny", "message": a.Message, "decisionClassification": labelRefused}
	}
	return map[string]any{
		"type":     "control_response",
		"response": map[string]any{"subtype": "success", "request_id": req.ID, "response": reply},
	}
}

// AnsweredInput is a question's own input with the person's answers in it. It
// reports false when there are none, or one is to a question the input doesn't
// ask. What the agent put in the fields the answering side fills in is dropped,
// so it can't pass for the person's words.
func AnsweredInput(input json.RawMessage, answers map[string]string) (json.RawMessage, bool) {
	// Maps, since a struct's fields would also take keys in another case.
	var fields map[string]json.RawMessage
	var questions []map[string]json.RawMessage
	if len(answers) == 0 || json.Unmarshal(input, &fields) != nil || json.Unmarshal(fields["questions"], &questions) != nil {
		return nil, false
	}
	unasked := maps.Clone(answers)
	for _, q := range questions {
		var text string
		if json.Unmarshal(q["question"], &text) == nil {
			delete(unasked, text)
		}
	}
	if len(unasked) > 0 {
		return nil, false
	}
	delete(fields, "annotations")
	delete(fields, "response")
	given, err := json.Marshal(answers)
	if err != nil {
		return nil, false
	}
	fields["answers"] = given
	out, err := json.Marshal(fields)
	return out, err == nil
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
// is assumed to give no terminal reason; its result counts only when an
// interrupt was sent.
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
	return shorten(text)
}

// shorten cuts text to maxReason, never inside a character.
func shorten(text string) string {
	if len(text) <= maxReason {
		return text
	}
	cut := maxReason
	for !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}

// requestMark is in every line that asks for something, so a line that has it
// and can't be read may be a request. It may be anywhere in the line: what's
// printed without a newline runs into the next line.
const requestMark = "control_request"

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
	case requestMark:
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
