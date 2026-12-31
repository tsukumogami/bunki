// Package transcript reads one task's conversation from the harness record
// its session writes. It opens exactly one file, through fsread, and only
// after checking that the record is a regular file, not a symlink, whose real
// location stays under the harness's projects directory.
//
// The record is undocumented and records many things in the shape of a
// person's prompt, so lines are classified by whitelist: only person prompts,
// assistant text and tool calls count, and the harness's own "Unknown
// command: /<command>" line, which is all a session started with a command
// it doesn't know records; everything else is left out. A line too long to
// read can't be classified, so an item says something was left out there. A
// small turn assembler then turns those events into the items the page shows.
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

// startTurn names the turn before the first prompt or unknown command in its
// no_closing item's id, since no line that opened it lends it an id.
const startTurn = "start"

// unknownCommandPrefix starts the informational system line the harness
// writes when a session's prompt is a slash command it doesn't know, as one
// started as a skill whose plugin the workspace doesn't enable is.
const unknownCommandPrefix = "Unknown command: "

// unknownTool names a tool call that has no name.
const unknownTool = "unknown"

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
	"[Request interrupted by user", // turnEnd has the whole line
}

// Source reads conversations from the harness home in Home. HomeErr is set
// when no harness home could be worked out; every conversation is then
// unreadable.
type Source struct {
	Home    string
	HomeErr error

	// polls keeps what the page's polls have read, so each reads only the
	// lines written since the last; nil reads every poll from its window's
	// start.
	polls *pollCache
}

// NewSource finds the harness home: $CLAUDE_CONFIG_DIR when it's set, and
// ~/.claude otherwise.
func NewSource() Source {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return Source{Home: dir, polls: newPollCache()}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return Source{HomeErr: err}
	}
	return Source{Home: filepath.Join(home, ".claude"), polls: newPollCache()}
}

// RecordPath is where the harness writes the record of sessionID started in
// instancePath: <home>/projects/<instance path, each character other than a
// letter or digit replaced by "-">/<session id>.jsonl.
func RecordPath(home, instancePath, sessionID string) string {
	return recordIn(filepath.Join(home, "projects"), instancePath, sessionID)
}

// recordIn is RecordPath from the folder of all records.
func recordIn(projects, instancePath, sessionID string) string {
	dir := strings.Map(func(r rune) rune {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return r
		}
		return '-'
	}, instancePath)
	return filepath.Join(projects, dir, sessionID+".jsonl")
}

// Conversation reads window w of the record of the session t points at. It
// never fails: whatever went wrong is in the returned document's status. The
// record is found and checked by locate, then read as readWindow says.
func (s Source) Conversation(ctx context.Context, t tasks.Task, w pagedata.ConversationWindow) pagedata.Conversation {
	doc, _ := s.ConversationWithCalls(ctx, t, w)
	return doc
}

// ConversationWithCalls is Conversation, and the calls its bursts count, in
// the record's order, from the same read. Ahead of them come the calls made
// before the window that may have had no result yet where it starts, with no
// Burst (earlierCalls). For a window that ends before another, what
// became of the calls it leaves without a result comes from a second read,
// past its end (settle).
func (s Source) ConversationWithCalls(_ context.Context, t tasks.Task, w pagedata.ConversationWindow) (pagedata.Conversation, []Call) {
	doc := pagedata.Conversation{
		Schema: pagedata.ConversationSchema,
		Task:   pagedata.ConversationTask{ID: t.Entry.ID, Name: t.Entry.Name},
		Status: pagedata.StatusOK,
		Items:  []pagedata.Item{},
	}
	if t.Session.Agent != "" && t.Session.Agent != claudeAgent {
		doc.Status = pagedata.StatusOtherAgent
		return doc, nil
	}
	if s.HomeErr != nil {
		return unreadable(doc, "couldn't find the harness home: "+s.HomeErr.Error()), nil
	}

	real, status, problem := s.locate(t)
	switch status {
	case pagedata.StatusNothingRecorded:
		doc.Status = status
		return doc, nil
	case pagedata.StatusUnreadable:
		return unreadable(doc, problem), nil
	}
	path := RecordPath(s.Home, t.Session.InstancePath, t.Session.SessionID)

	who := whose{session: t.Session.SessionID}
	win, err := s.polls.readWindow(real, who, w)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		doc.Status = pagedata.StatusNothingRecorded
		return doc, nil
	case err != nil:
		return unreadable(doc, path+": "+err.Error()), nil
	case win.otherSession:
		doc.Status = pagedata.StatusNothingRecorded
		return doc, nil
	}
	win.tellCalls(real, who, t.Session.InstancePath)
	doc.Items = append(doc.Items, win.items...)
	doc.Start = strconv.FormatInt(win.start, 10)
	doc.End = strconv.FormatInt(win.end, 10)
	doc.Earlier = win.start > 0
	if win.start > 0 {
		doc.StartTime = win.startTime
	}
	doc.EndTime = win.endTime
	return doc, win.calls
}

// window is the part of a record one read assembled.
type window struct {
	items              []pagedata.Item
	calls              []Call
	start, end         int64
	startTime, endTime string
	otherSession       bool
	// part is set for a window that ends before another.
	part bool
}

// readWindow reads window w of the record at path.
//
// A window starts only at a cut: offset 0, a person's prompt, an unknown
// command line, or an assistant line whose first block that makes an item is
// text. The turn assembler's state there is known without reading anything
// before it, so the items from a cut on are the whole record's items from
// that line on, ids included, but one: a turn the window opens in the middle
// of, at a text cut, that ends with no closing text gets the no_closing id
// "<cut line id>:no-closing", the line that opened it being before the window.
//
// The latest window is found by reading backward from the record's end,
// counting the items each line makes, to the first cut with at least the
// window's limit counted, then assembled reading forward from there. A From
// window is assembled from its cursor to the end; a Before window is found
// backward from its cursor and assembled up to it. A From window the page
// polled before reads on from where the last poll of it stopped, with the
// reader that poll left (pollCache). A window that starts
// past 0 also reads forward from 0 up to the first prompt or the window,
// whichever comes first, to check the record is the session's and whether
// the window's first prompt is the request. One that starts at a text line
// reads back too, for the calls that may still wait there (earlierCalls). A
// cursor that isn't a cut of the record gives the latest window.
func (c *pollCache) readWindow(path string, who whose, w pagedata.ConversationWindow) (window, error) {
	limit := w.Limit
	if limit <= 0 {
		limit = pagedata.DefaultWindow
	}
	switch w.Mode {
	case pagedata.WindowFrom:
		win, ok, err := c.window(path, who, w.At)
		if ok || !stale(err) {
			return win, err
		}
	case pagedata.WindowBefore:
		if w.At > 0 {
			start, err := findStart(path, who, w.At, limit)
			if err == nil {
				var win window
				var ok bool
				win, ok, err = assemble(path, who, start, w.At)
				if ok {
					return win, err
				}
			}
			if !stale(err) {
				return window{}, err
			}
		}
	}
	start, err := findStart(path, who, -1, limit)
	if err != nil {
		return window{}, err
	}
	win, ok, err := assemble(path, who, start, 0)
	if err == nil && !ok {
		// The record changed under the read: the cut found going backward
		// is no longer one. Read the whole record rather than guess.
		win, _, err = assemble(path, who, 0, 0)
	}
	return win, err
}

// stale reports whether a window read failed only because its cursor wasn't
// a line start, or (err nil) wasn't a cut.
func stale(err error) bool {
	return err == nil || errors.Is(err, fsread.ErrNotLineStart)
}

// cut is the kind of cut a record line is.
type cut int

const (
	notCut cut = iota
	promptCut
	commandCut
	textCut
)

// classify returns what the reader looks at in a record line, and false for
// a line it leaves out whatever it holds: one that doesn't parse, isn't a
// user, assistant or system line, or is a sidechain's, meta or a compact
// summary.
func classify(raw []byte) (line, bool) {
	var l line
	if err := json.Unmarshal(raw, &l); err != nil {
		return l, false
	}
	switch l.Type {
	case "user", "assistant", "system":
	default:
		return l, false
	}
	return l, true
}

// countLine says what line l makes, for the backward count. A run of tool
// calls is one burst, so a call counts only when the next thing after it
// (later), within the line or in a later line, isn't a call; later says
// whether that next thing is a call.
func countLine(l line, later bool) (c cut, items int, laterNow bool) {
	if l.IsSidechain || l.IsMeta || l.IsCompactSummary {
		return notCut, 0, later
	}
	switch l.Type {
	case "system":
		if _, ok := unknownCommand(l); ok {
			return commandCut, 1, false
		}
	case "user":
		if _, ok := promptText(l); ok {
			return promptCut, 1, false
		}
	case "assistant":
		blocks := assistantBlocks(l.Message.Content)
		first := notCut
		found := false
		for i := len(blocks) - 1; i >= 0; i-- {
			switch b := blocks[i]; {
			case b.Type == "text" && strings.TrimSpace(b.Text) != "":
				items++
				later = false
				first, found = textCut, true
			case b.Type == "tool_use":
				if !later {
					items++
				}
				later = true
				first, found = notCut, true
			}
		}
		if found {
			return first, items, later
		}
	}
	return notCut, 0, later
}

// findStart reads the record backward from end (its end when negative) and
// returns the first cut before which at least limit items are counted, or 0
// when the record holds fewer.
func findStart(path string, who whose, end int64, limit int) (int64, error) {
	count := 0
	later := false
	start := int64(-1)
	first := int64(-1)
	err := fsread.LinesBack(path, fsread.RecordCaps, end, func(raw []byte, at int64) bool {
		first = at
		l, ok := who.classify(raw)
		if !ok {
			return true
		}
		c, n, now := countLine(l, later)
		later = now
		count += n
		if c != notCut {
			start = at
			if count >= limit {
				return false
			}
		}
		return true
	}, func(at int64) bool {
		// It makes one item, between the calls on either side of it. What it
		// held isn't known, so it's no cut.
		first = at
		later = false
		count++
		return true
	})
	switch {
	case err != nil:
		return 0, err
	case first == 0 || start < 0:
		// The read reached the record's first line, or the record is
		// longer than the read cap and holds no cut within it.
		return 0, nil
	}
	return start, nil
}

// assemble reads the record at path forward from the cut at start and
// assembles its items, up to the line at before when it's above 0 and to
// the record's end otherwise. It returns false, with no error, when start
// or before isn't a cut of the record.
func assemble(path string, who whose, start, before int64) (window, bool, error) {
	win := window{start: start}
	r, other, err := openReader(path, who, start, before)
	switch {
	case err != nil:
		return win, false, err
	case other:
		win.otherSession = true
		return win, true, nil
	}
	end, err := fsread.LinesFrom(path, fsread.RecordCaps, start, r.line, r.omit)
	switch {
	case err != nil:
		return win, false, err
	case r.otherSession:
		win.otherSession = true
		return win, true, nil
	case r.stale || !r.startSeen || (before > 0 && !r.stopped):
		return win, false, nil
	}
	if before > 0 {
		end = before
		win.part = true
	} else {
		r.closeTurn()
	}
	win.items = r.items
	win.calls = r.calls
	win.end = end
	win.startTime = r.startTime
	win.endTime = r.stopTime
	return win, true, nil
}

// openReader returns the reader for a window of the record at path from
// the cut at start, up to the line at before when it's above 0, set up as
// the whole record's reader would be at start; true when the record is
// another session's.
func openReader(path string, who whose, start, before int64) (reader, bool, error) {
	r := reader{sessionID: who.session, agent: who.agent, startAt: start, stopAt: before, startSeen: start == 0}
	if start > 0 {
		other, prompted, err := beforeWindow(path, who, start)
		if err != nil || other {
			return r, other, err
		}
		r.checked = true
		r.prompted = prompted
		// They're for permission lines, which an agent's conversation has none of.
		if who.agent == "" {
			if r.calls, err = earlierCalls(path, start); err != nil {
				return r, false, err
			}
		}
	}
	return r, false, nil
}

// beforeWindow reads the record forward from its start up to its first
// prompt or the window's start at, whichever comes first. It says whether
// the record's first line is another session's, and whether a prompt, or a
// line too long to read that may have been one, comes before the window,
// which makes the window's first prompt not the request.
func beforeWindow(path string, who whose, at int64) (other, prompted bool, err error) {
	checked := false
	_, err = fsread.LinesFrom(path, fsread.RecordCaps, 0, func(raw []byte, lineAt int64) bool {
		if lineAt >= at {
			return false
		}
		l, ok := who.classify(raw)
		if !ok {
			return true
		}
		if !checked {
			checked = true
			if l.SessionID != who.session {
				other = true
				return false
			}
		}
		if c, _, _ := countLine(l, false); c == promptCut {
			prompted = true
		}
		return !prompted
	}, func(lineAt int64) bool {
		if lineAt >= at {
			return false
		}
		prompted = true
		// It doesn't say whose record this is, so read on for that.
		return !checked
	})
	return other, prompted, err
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
// fsread opens the resolved path without following a final symlink and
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
		// ID is the agent message an assistant line holds a block of; the
		// harness writes one line per block.
		ID      string          `json:"id"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	// Content is a system line's text; user and assistant lines keep
	// theirs in Message.
	Content json.RawMessage `json:"content"`

	// What the harness sets beside a call or its result: where the session was,
	// how the call ended (resultBlock.ending) and a notice (noticeOf). They're
	// kept undecoded, so one of an unknown shape doesn't leave the line out.
	CWD           json.RawMessage `json:"cwd"`
	DenialKind    json.RawMessage `json:"toolDenialKind"`
	CallEnded     json.RawMessage `json:"toolCallEnded"`
	BySendNow     json.RawMessage `json:"interruptedBySendNow"`
	ByShutdown    json.RawMessage `json:"interruptedByShutdown"`
	ToolUseResult json.RawMessage `json:"toolUseResult"`
	Attachment    json.RawMessage `json:"attachment"`
	AgentID       json.RawMessage `json:"agentId"`
}

type origin struct {
	Kind string `json:"kind"`
	// Body is the text of a prompt one agent sent another, for whose.classify.
	Body json.RawMessage `json:"body"`
}

// block is one content block. ID, Name and Input are set on tool_use blocks.
type block struct {
	Type  string          `json:"type"`
	Text  string          `json:"text"`
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// reader turns record lines into items. It holds the turn being read until a
// prompt, an unknown command or the end of the record closes it.
//
// startAt is the offset of the window's first line; past 0 that line must be
// a cut (stale otherwise), and a text cut opens the reader in the middle of
// a turn. stopAt, when above 0, is the offset of the line after the window,
// which must be a cut too: the reader ends there as the whole record's
// reader would before that line's items (stopped).
type reader struct {
	sessionID    string
	agent        string // whose.agent
	checked      bool
	otherSession bool
	// prompted says a prompt was read, or a line too long to read that may
	// have been one, so the next prompt isn't the request.
	prompted bool
	turn     turn
	// at is where the line being read starts.
	at    int64
	items []pagedata.Item
	// calls are the calls of the items' bursts and the open one, the open
	// turn's from turnCalls on. A window that opens in the middle of a turn
	// starts with that turn's earlierCalls.
	calls     []Call
	turnCalls int

	startAt, stopAt     int64
	startSeen, stale    bool
	stopped             bool
	startTime, stopTime string
}

// turn is the turn being read. prompt is the id of the prompt that opened it,
// or of the window's first line when the window opens in the middle of the turn,
// and command the id of the unknown command line that opened it; both are empty
// for the turn before the first of either. events records whether anything
// happened in it, since a turn with no prompt in which nothing happened shows
// nothing at all. omitted says the last thing in it was a line too long to read,
// which may have been its closing message. at is where the last line that made
// anything in it starts.
type turn struct {
	prompt  string
	command string
	at      int64
	events  bool
	omitted bool
	burst   *burst
	pending *pagedata.Item
}

// burst is a run of tool calls with no assistant text between them. id is
// the id of the line holding its first call, and at where that line starts.
type burst struct {
	id    string
	at    int64
	calls int
	tools []string
}

func (r *reader) line(raw []byte, at int64) bool {
	if r.stopAt > 0 && at >= r.stopAt {
		return r.stop(raw, at)
	}
	r.at = at
	l, ok := r.classify(raw)
	if at == r.startAt && r.startAt > 0 {
		r.startSeen = true
		var c cut
		if ok {
			c, _, _ = countLine(l, false)
		}
		if c == notCut {
			r.stale = true
			return false
		}
		r.startTime = timestamp(l.Timestamp)
		if c == textCut {
			// The window opens in the middle of a turn whose first line
			// is before it. The turn has had events, and its no_closing item,
			// if it gets one, is named by this line.
			r.turn = turn{prompt: lineID(l, at), events: true}
		}
	}
	// Ahead of the return below: a notice can be an attachment, which classify
	// leaves out.
	if e, found := noticeOf(l); found {
		e.give(r.calls)
	}
	if !ok {
		if unread(raw, l) {
			loseOpen(r.calls)
		}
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
	id := lineID(l, at)

	if l.Type == "system" {
		if command, ok := unknownCommand(l); ok {
			r.endCalls(l.Timestamp)
			r.closeTurn()
			r.items = append(r.items, pagedata.Item{ID: id, Kind: pagedata.KindUnknownCommand, Time: timestamp(l.Timestamp), Text: command, Offset: at})
			r.turn = turn{command: id}
		}
		return true
	}

	if l.Type == "user" {
		// Tool results, reminders, notifications and every other user line
		// the harness writes produce nothing and leave the turn open. A
		// result ends its call.
		if r.results(l) {
			return true
		}
		text, ok := promptText(l)
		if !ok {
			return true
		}
		r.endCalls(l.Timestamp)
		r.closeTurn()
		first := !r.prompted
		r.prompted = true
		r.items = append(r.items, pagedata.Item{
			ID:      id,
			Kind:    pagedata.KindPrompt,
			Time:    timestamp(l.Timestamp),
			Text:    text,
			Request: &first,
			Offset:  at,
		})
		r.turn = turn{prompt: id, at: at}
		return true
	}

	// The harness writes one block per assistant line, so a block's id is
	// its line's. A line holding several blocks is still read in block
	// order, and every block after the first gets "#<index>" after the line's
	// id, so two items never share one.
	for i, b := range assistantBlocks(l.Message.Content) {
		bid := blockID(id, i)
		switch b.Type {
		case "text":
			if strings.TrimSpace(b.Text) != "" {
				r.text(bid, timestamp(l.Timestamp), b.Text)
			}
		case "tool_use":
			r.tool(bid, l, b)
		}
		// thinking blocks and kinds this reader doesn't know produce nothing.
	}
	return true
}

// stop ends the window at the line after it, which starts at offset at: a
// prompt or an unknown command line closes the open turn, and a text cut
// shows the open burst and the held text, which the text after them makes a
// message. Any other line means the cursor isn't a cut, and the window is
// stale.
func (r *reader) stop(raw []byte, at int64) bool {
	r.stopped = true
	l, ok := r.classify(raw)
	var c cut
	if ok && at == r.stopAt {
		c, _, _ = countLine(l, false)
	}
	switch c {
	case promptCut, commandCut:
		r.endCalls(l.Timestamp)
		r.closeTurn()
	case textCut:
		r.flushBurst()
		r.flushPending()
	default:
		r.stale = true
		return false
	}
	r.stopTime = timestamp(l.Timestamp)
	return false
}

// omit puts an item where the line that starts at offset at, too long to read,
// was left out. The line may have been anything, so nothing is taken from it,
// and nothing said that it could make wrong: the text before it isn't called
// the turn's closing message, a turn that ends with it isn't said to have
// none, and a prompt after it isn't called the first. Like a line that isn't a
// cut, it can't start a window or come right after one: at a window's start it
// leaves startSeen unset, which makes the window stale.
func (r *reader) omit(at int64) bool {
	if r.stopAt > 0 && at >= r.stopAt {
		r.stopped, r.stale = true, true
		return false
	}
	r.flushBurst()
	r.flushPending()
	r.turn.omitted = true
	r.prompted = true
	loseOpen(r.calls)
	r.items = append(r.items, pagedata.Item{ID: placeID(at), Kind: pagedata.KindOmitted, Offset: at})
	return true
}

// lineID is the id of the line l that starts at offset at: its uuid, or for
// a line with none its place in the record, which is the same on every read.
func lineID(l line, at int64) string {
	if l.UUID != "" {
		return l.UUID
	}
	return placeID(at)
}

// blockID is the id of the block with index i of the line whose id is line.
func blockID(line string, i int) string {
	if i == 0 {
		return line
	}
	return line + "#" + strconv.Itoa(i)
}

// placeID is the id of the line that starts at offset at, by its place alone.
func placeID(at int64) string {
	return "line@" + strconv.FormatInt(at, 10)
}

// tool adds the call block c makes to the open burst, opening one if needed.
// Text said before it was said mid-turn, so it shows as a message, not as the
// turn's closing message.
func (r *reader) tool(id string, l line, c block) {
	r.turn.events = true
	r.turn.at = r.at
	r.turn.omitted = false
	r.flushPending()
	if r.turn.burst == nil {
		r.turn.burst = &burst{id: id, at: r.at}
	}
	if c.Name == "" {
		c.Name = unknownTool
	}
	b := r.turn.burst
	b.calls++
	if !slices.Contains(b.tools, c.Name) {
		b.tools = append(b.tools, c.Name)
	}
	call := newCall(b.id, id, c, l.Timestamp)
	call.Offset = r.at
	call.facts = newFacts(c, l, id)
	r.calls = append(r.calls, call)
}

// text closes the open burst and holds the text as the turn's closing
// message. Text held before it was said mid-turn, so it shows as a message.
// Nothing the agent writes is dropped.
func (r *reader) text(id, at, text string) {
	r.turn.events = true
	r.turn.at = r.at
	r.turn.omitted = false
	r.flushBurst()
	r.flushPending()
	r.turn.pending = &pagedata.Item{ID: id, Kind: pagedata.KindClosing, Time: at, Text: text, Offset: r.at}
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
	r.items = append(r.items, pagedata.Item{ID: b.id, Kind: pagedata.KindBurst, Calls: b.calls, Tools: b.tools, Offset: b.at})
	r.turn.burst = nil
}

// closeTurn ends the turn being read: its open burst becomes an item, then
// its pending text becomes the closing message, or the turn gets a
// no_closing item, unless it ended with a line too long to read.
func (r *reader) closeTurn() {
	r.flushBurst()
	switch {
	case r.turn.pending != nil:
		r.items = append(r.items, *r.turn.pending)
	case r.turn.omitted:
	case r.turn.prompt != "":
		r.items = append(r.items, pagedata.Item{ID: r.turn.prompt + ":no-closing", Kind: pagedata.KindNoClosing, Offset: r.turn.at})
	case r.turn.events && r.turn.command != "":
		r.items = append(r.items, pagedata.Item{ID: r.turn.command + ":no-closing", Kind: pagedata.KindNoClosing, Offset: r.turn.at})
	case r.turn.events:
		r.items = append(r.items, pagedata.Item{ID: startTurn + ":no-closing", Kind: pagedata.KindNoClosing, Offset: r.turn.at})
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

// promptText returns the text of a user line a person typed or queued, without
// what niwa's retask puts ahead of it, and false for every other user line.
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
	if command, ok := commandInvocation(text); ok {
		return command, true
	}
	return withoutRetask(text), true
}

// commandInvocation reads the line the harness writes for a slash command a
// person ran, a session started as a skill among them: <command-message>,
// <command-name> and <command-args> elements and nothing else. It returns the
// command as the person would have typed it, "/<name>" and then the args when
// there are any, and false for any other text, which is shown as written.
func commandInvocation(text string) (string, bool) {
	rest := strings.TrimSpace(text)
	fields := map[string]string{}
	for rest != "" {
		var found bool
		for _, tag := range []string{"command-message", "command-name", "command-args"} {
			open, end := "<"+tag+">", "</"+tag+">"
			if !strings.HasPrefix(rest, open) {
				continue
			}
			value, after, ok := strings.Cut(rest[len(open):], end)
			if _, seen := fields[tag]; !ok || seen {
				return "", false
			}
			fields[tag] = value
			rest = strings.TrimSpace(after)
			found = true
			break
		}
		if !found {
			return "", false
		}
	}
	name := fields["command-name"]
	if !strings.HasPrefix(name, "/") || len(name) < 2 ||
		strings.IndexFunc(name, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return "", false
	}
	if args := strings.TrimSpace(fields["command-args"]); args != "" {
		return name + " " + args, true
	}
	return name, true
}

// timestamp passes on a valid RFC 3339 time and drops anything else.
func timestamp(s string) string {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}
