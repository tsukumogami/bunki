// Package transcript reads one task's conversation from the harness record
// its session writes. It opens exactly one file, through fsread, and only
// after checking that the record is a regular file, not a symlink, whose real
// location stays under the harness's projects directory.
//
// The record is undocumented and records many things in the shape of a
// person's prompt, so lines are classified by whitelist: only person prompts,
// assistant text and tool calls count, and the harness's own "Unknown
// command: /<command>" line, which is all a session started with a command
// it doesn't know records; everything else is left out. A small turn
// assembler then turns those events into the items the page shows.
package transcript

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// claudeAgent is the only agent whose records this package reads.
const claudeAgent = "claude"

// startTurn names the turn before the first prompt in its no_closing item's
// id, since that turn has no prompt id to borrow.
const startTurn = "start"

// unknownCommandPrefix starts the informational system line the harness
// writes when a session's prompt is a slash command it doesn't know, as one
// started as a skill whose plugin the workspace doesn't enable is.
const unknownCommandPrefix = "Unknown command: "

// maxCommand bounds the command an unknown_command item names.
const maxCommand = 200

// harnessTags start the text of user lines the harness writes itself. They
// are only consulted for records written before lines carried an origin.
var harnessTags = []string{
	"<task-notification",
	"<command-name",
	"<command-message",
	"<local-command-",
	"<system-reminder",
	"[Request interrupted by user",
}

// Source reads conversations from the harness home in Home. HomeErr is set
// when no harness home could be worked out; every conversation is then
// unreadable.
type Source struct {
	Home    string
	HomeErr error
}

// NewSource finds the harness home: $CLAUDE_CONFIG_DIR when it's set, and
// ~/.claude otherwise.
func NewSource() Source {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return Source{Home: dir}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return Source{HomeErr: err}
	}
	return Source{Home: filepath.Join(home, ".claude")}
}

// RecordPath is where the harness writes the record of sessionID started in
// instancePath: <home>/projects/<instance path, each character other than a
// letter or digit replaced by "-">/<session id>.jsonl.
func RecordPath(home, instancePath, sessionID string) string {
	dir := strings.Map(func(r rune) rune {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return r
		}
		return '-'
	}, instancePath)
	return filepath.Join(home, "projects", dir, sessionID+".jsonl")
}

// Conversation reads the record of the session t points at. It never fails:
// whatever went wrong is in the returned document's status. The record is
// found and checked by locate.
func (s Source) Conversation(_ context.Context, t tasks.Task) pagedata.Conversation {
	doc := pagedata.Conversation{
		Schema: pagedata.ConversationSchema,
		Task:   pagedata.ConversationTask{ID: t.Entry.ID, Name: t.Entry.Name},
		Status: pagedata.StatusOK,
		Items:  []pagedata.Item{},
	}
	if t.Session.Agent != "" && t.Session.Agent != claudeAgent {
		doc.Status = pagedata.StatusOtherAgent
		return doc
	}
	if s.HomeErr != nil {
		return unreadable(doc, "couldn't find the harness home: "+s.HomeErr.Error())
	}

	real, status, problem := s.locate(t)
	switch status {
	case pagedata.StatusNothingRecorded:
		doc.Status = status
		return doc
	case pagedata.StatusUnreadable:
		return unreadable(doc, problem)
	}
	path := RecordPath(s.Home, t.Session.InstancePath, t.Session.SessionID)

	r := reader{sessionID: t.Session.SessionID}
	err := fsread.Lines(real, fsread.RecordCaps, r.line)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		doc.Status = pagedata.StatusNothingRecorded
		return doc
	case err != nil:
		return unreadable(doc, path+": "+err.Error())
	case r.otherSession:
		doc.Status = pagedata.StatusNothingRecorded
		return doc
	}
	r.closeTurn()
	doc.Items = append(doc.Items, r.items...)
	return doc
}

// locate finds the record of the session t points at and returns its real
// path, with status ok. A record that isn't there gives nothing_recorded, and
// one that can't be read safely gives unreadable and a problem naming the
// path.
//
// The checks run cheapest and least trusting first. The parts the path is
// built from are checked as text, then the unresolved record path is checked
// with a no-follow stat, which opens nothing, and only then are symlinks in
// its directories resolved and the result held to the projects directory.
// fsread.Lines opens the resolved path without following a final symlink and
// checks the open file is regular, so a record swapped after these checks is
// still refused.
func (s Source) locate(t tasks.Task) (real, status, problem string) {
	path := RecordPath(s.Home, t.Session.InstancePath, t.Session.SessionID)
	if problem := pathProblem(s.Home, t.Session.InstancePath, t.Session.SessionID); problem != "" {
		return "", pagedata.StatusUnreadable, path + ": " + problem
	}

	info, err := fsread.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", pagedata.StatusNothingRecorded, ""
	case err != nil:
		return "", pagedata.StatusUnreadable, path + ": " + err.Error()
	case info.Mode()&fs.ModeSymlink != 0:
		return "", pagedata.StatusUnreadable, path + ": the record is a symlink; bunki reads only a regular file"
	case !info.Mode().IsRegular():
		return "", pagedata.StatusUnreadable, path + ": the record isn't a regular file"
	}

	real, err = fsread.Resolve(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", pagedata.StatusNothingRecorded, ""
	}
	if err != nil {
		return "", pagedata.StatusUnreadable, path + ": " + err.Error()
	}
	projects, err := fsread.Resolve(filepath.Join(s.Home, "projects"))
	if err != nil {
		return "", pagedata.StatusUnreadable, path + ": " + err.Error()
	}
	if !strings.HasPrefix(real, projects+string(filepath.Separator)) {
		return "", pagedata.StatusUnreadable, path + ": the record resolves outside the harness's projects directory"
	}
	return real, pagedata.StatusOK, ""
}

// pathProblem says what's wrong with the parts a record path is built from,
// or returns "" when nothing is. A ".." segment in the harness home or the
// instance path is refused before anything is resolved: a path that climbs
// is never one the harness wrote a record for, and filepath.Join would
// quietly clean it into some other directory. The session id is the file
// name, so it must be one plain name. The task list already validates ids;
// this keeps the reader safe on its own.
func pathProblem(home, instancePath, sessionID string) string {
	switch {
	case hasDotDot(home):
		return `the harness home has a ".." segment`
	case hasDotDot(instancePath):
		return `the instance path has a ".." segment`
	case sessionID == "" || strings.Contains(sessionID, "..") || strings.ContainsAny(sessionID, `/\`):
		return "the session id isn't a plain file name"
	}
	return ""
}

// hasDotDot reports whether p has a ".." path segment. Names that merely
// contain dots, such as "a..b" or ".config", are fine.
func hasDotDot(p string) bool {
	return slices.Contains(strings.Split(filepath.ToSlash(p), "/"), "..")
}

func unreadable(doc pagedata.Conversation, msg string) pagedata.Conversation {
	doc.Status = pagedata.StatusUnreadable
	doc.Error = msg
	doc.Items = []pagedata.Item{}
	return doc
}

// line is the part of a record line the reader looks at.
type line struct {
	Type             string  `json:"type"`
	Subtype          string  `json:"subtype"`
	UUID             string  `json:"uuid"`
	SessionID        string  `json:"sessionId"`
	Timestamp        string  `json:"timestamp"`
	IsSidechain      bool    `json:"isSidechain"`
	IsMeta           bool    `json:"isMeta"`
	IsCompactSummary bool    `json:"isCompactSummary"`
	Origin           *origin `json:"origin"`
	Message          struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	// Content is a system line's text; user and assistant lines keep
	// theirs in Message.
	Content json.RawMessage `json:"content"`
}

type origin struct {
	Kind string `json:"kind"`
}

// block is one content block. Name is set on tool_use blocks.
type block struct {
	Type string `json:"type"`
	Text string `json:"text"`
	Name string `json:"name"`
}

// reader turns record lines into items. It holds the turn being read until a
// prompt or the end of the record closes it.
type reader struct {
	sessionID    string
	checked      bool
	otherSession bool
	n            int
	prompts      int
	turn         turn
	items        []pagedata.Item
}

// turn is the turn being read. prompt is the id of the prompt that opened it,
// empty for the turn before the first prompt. events records whether anything
// happened in it, since a turn before the first prompt in which nothing
// happened shows nothing at all.
type turn struct {
	prompt  string
	events  bool
	burst   *burst
	pending *pagedata.Item
}

// burst is a run of tool calls with no assistant text between them. id is
// the id of the line holding its first call.
type burst struct {
	id    string
	calls int
	tools []string
}

func (r *reader) line(raw []byte) bool {
	r.n++
	var l line
	if err := json.Unmarshal(raw, &l); err != nil {
		return true
	}
	if l.Type != "user" && l.Type != "assistant" && l.Type != "system" {
		return true
	}
	if !r.checked {
		r.checked = true
		if l.SessionID != r.sessionID {
			r.otherSession = true
			return false
		}
	}
	if l.IsSidechain || l.IsMeta || l.IsCompactSummary {
		return true
	}
	id := l.UUID
	if id == "" {
		// A line with no uuid is named by its place in the record, which is
		// still the same on the next read.
		id = "line-" + strconv.Itoa(r.n)
	}

	if l.Type == "system" {
		if command, ok := unknownCommand(l); ok {
			r.closeTurn()
			r.items = append(r.items, pagedata.Item{ID: id, Kind: pagedata.KindUnknownCommand, Time: timestamp(l.Timestamp), Text: command})
		}
		return true
	}

	if l.Type == "user" {
		// Tool results, reminders, notifications and every other user line
		// the harness writes produce nothing and leave the turn open.
		text, ok := promptText(l)
		if !ok {
			return true
		}
		r.closeTurn()
		first := r.prompts == 0
		r.prompts++
		r.items = append(r.items, pagedata.Item{
			ID:      id,
			Kind:    pagedata.KindPrompt,
			Time:    timestamp(l.Timestamp),
			Text:    text,
			Request: &first,
		})
		r.turn = turn{prompt: id}
		return true
	}

	// The harness writes one block per assistant line, so a block's id is
	// its line's. A line holding several blocks is still read in block
	// order, and every block after the first gets "#<index>" after the line's
	// id, so two items never share one.
	for i, b := range assistantBlocks(l.Message.Content) {
		bid := id
		if i > 0 {
			bid = id + "#" + strconv.Itoa(i)
		}
		switch b.Type {
		case "text":
			if strings.TrimSpace(b.Text) != "" {
				r.text(bid, timestamp(l.Timestamp), b.Text)
			}
		case "tool_use":
			r.tool(bid, b.Name)
		}
		// thinking blocks and kinds this reader doesn't know produce nothing.
	}
	return true
}

// tool adds one call to the open burst, opening one if needed. Text said
// before it was said mid-turn, so it shows as a message, not as the turn's
// closing message.
func (r *reader) tool(id, name string) {
	r.turn.events = true
	r.flushPending()
	if r.turn.burst == nil {
		r.turn.burst = &burst{id: id}
	}
	if name == "" {
		name = "unknown"
	}
	b := r.turn.burst
	b.calls++
	if !slices.Contains(b.tools, name) {
		b.tools = append(b.tools, name)
	}
}

// text closes the open burst and holds the text as the turn's closing
// message. Text held before it was said mid-turn, so it shows as a message.
// Nothing the agent writes is dropped.
func (r *reader) text(id, at, text string) {
	r.turn.events = true
	r.flushBurst()
	r.flushPending()
	r.turn.pending = &pagedata.Item{ID: id, Kind: pagedata.KindClosing, Time: at, Text: text}
}

// flushPending shows the held text as a message: something came after it
// in the same turn, so it isn't the turn's closing message.
func (r *reader) flushPending() {
	p := r.turn.pending
	if p == nil {
		return
	}
	p.Kind = pagedata.KindMessage
	r.items = append(r.items, *p)
	r.turn.pending = nil
}

func (r *reader) flushBurst() {
	b := r.turn.burst
	if b == nil {
		return
	}
	r.items = append(r.items, pagedata.Item{ID: b.id, Kind: pagedata.KindBurst, Calls: b.calls, Tools: b.tools})
	r.turn.burst = nil
}

// closeTurn ends the turn being read: its open burst becomes an item, then
// its pending text becomes the closing message, or the turn gets a
// no_closing item.
func (r *reader) closeTurn() {
	r.flushBurst()
	switch {
	case r.turn.pending != nil:
		r.items = append(r.items, *r.turn.pending)
	case r.turn.prompt != "":
		r.items = append(r.items, pagedata.Item{ID: r.turn.prompt + ":no-closing", Kind: pagedata.KindNoClosing})
	case r.turn.events:
		r.items = append(r.items, pagedata.Item{ID: startTurn + ":no-closing", Kind: pagedata.KindNoClosing})
	}
	r.turn = turn{}
}

// assistantBlocks returns an assistant line's content as blocks. Content
// that is a plain string is one text block; content that is neither gives
// none.
func assistantBlocks(content json.RawMessage) []block {
	switch firstByte(content) {
	case '"':
		var text string
		if err := json.Unmarshal(content, &text); err != nil {
			return nil
		}
		return []block{{Type: "text", Text: text}}
	case '[':
		var blocks []block
		if err := json.Unmarshal(content, &blocks); err != nil {
			return nil
		}
		return blocks
	}
	return nil
}

// firstByte returns the first byte of content that isn't JSON whitespace, or
// 0 when there is none. Content is decoded only as the one shape that byte
// allows: every json.Unmarshal scans the whole input before it decodes, and
// tool results can make up most of a record, so trying a string first and
// blocks second would read each of them twice.
func firstByte(content json.RawMessage) byte {
	for _, c := range content {
		switch c {
		case ' ', '\t', '\n', '\r':
			continue
		}
		return c
	}
	return 0
}

// unknownCommand returns the command an informational system line says the
// harness didn't know: one slash, then up to maxCommand characters with no
// space or control character.
func unknownCommand(l line) (string, bool) {
	if l.Subtype != "informational" || firstByte(l.Content) != '"' {
		return "", false
	}
	var text string
	if err := json.Unmarshal(l.Content, &text); err != nil {
		return "", false
	}
	command, ok := strings.CutPrefix(text, unknownCommandPrefix)
	if !ok || len(command) < 2 || len(command) > maxCommand || command[0] != '/' {
		return "", false
	}
	if strings.IndexFunc(command, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return "", false
	}
	return command, true
}

// promptText returns the text of a user line a person typed or queued, and
// false for every other user line.
func promptText(l line) (string, bool) {
	if l.Origin != nil && l.Origin.Kind != "human" {
		return "", false
	}
	var text string
	switch firstByte(l.Message.Content) {
	case '"':
		if err := json.Unmarshal(l.Message.Content, &text); err != nil {
			return "", false
		}
	case '[':
		var blocks []block
		if err := json.Unmarshal(l.Message.Content, &blocks); err != nil || len(blocks) == 0 {
			return "", false
		}
		var parts []string
		for _, b := range blocks {
			switch b.Type {
			case "text":
				parts = append(parts, b.Text)
			case "image":
				parts = append(parts, "[image]")
			default:
				return "", false
			}
		}
		text = strings.Join(parts, "\n")
	}
	if strings.TrimSpace(text) == "" {
		return "", false
	}
	if l.Origin == nil {
		trimmed := strings.TrimLeftFunc(text, unicode.IsSpace)
		for _, tag := range harnessTags {
			if strings.HasPrefix(trimmed, tag) {
				return "", false
			}
		}
	}
	return text, true
}

// timestamp passes on a valid RFC 3339 time and drops anything else.
func timestamp(s string) string {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}
