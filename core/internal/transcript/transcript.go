// Package transcript reads one task's conversation from the harness record
// its session writes. It opens exactly one file, through fsread, and only
// after checking that the file's real location stays under the harness's
// projects directory.
package transcript

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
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
// whatever went wrong is in the returned document's status.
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

	path := RecordPath(s.Home, t.Session.InstancePath, t.Session.SessionID)
	real, err := fsread.Resolve(path)
	if errors.Is(err, fs.ErrNotExist) {
		doc.Status = pagedata.StatusNothingRecorded
		return doc
	}
	if err != nil {
		return unreadable(doc, path+": "+err.Error())
	}
	projects, err := fsread.Resolve(filepath.Join(s.Home, "projects"))
	if err != nil {
		return unreadable(doc, path+": "+err.Error())
	}
	if !strings.HasPrefix(real, projects+string(filepath.Separator)) {
		return unreadable(doc, path+": the record resolves outside the harness's projects directory")
	}

	r := reader{sessionID: t.Session.SessionID}
	err = fsread.Lines(real, fsread.RecordCaps, r.line)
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
	doc.Items = append(doc.Items, r.items...)
	return doc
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
}

type origin struct {
	Kind string `json:"kind"`
}

type block struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// reader turns record lines into items. For now it keeps person prompts
// only; the turns between them come later.
type reader struct {
	sessionID    string
	checked      bool
	otherSession bool
	n            int
	items        []pagedata.Item
}

func (r *reader) line(raw []byte) bool {
	r.n++
	var l line
	if err := json.Unmarshal(raw, &l); err != nil {
		return true
	}
	if l.Type != "user" && l.Type != "assistant" {
		return true
	}
	if !r.checked {
		r.checked = true
		if l.SessionID != r.sessionID {
			r.otherSession = true
			return false
		}
	}
	if l.IsSidechain || l.IsMeta || l.IsCompactSummary || l.Type != "user" {
		return true
	}
	text, ok := promptText(l)
	if !ok {
		return true
	}
	first := len(r.items) == 0
	id := l.UUID
	if id == "" {
		id = "line-" + strconv.Itoa(r.n)
	}
	r.items = append(r.items, pagedata.Item{
		ID:      id,
		Kind:    pagedata.KindPrompt,
		Time:    timestamp(l.Timestamp),
		Text:    text,
		Request: &first,
	})
	return true
}

// promptText returns the text of a user line a person typed or queued, and
// false for every other user line.
func promptText(l line) (string, bool) {
	if l.Origin != nil && l.Origin.Kind != "human" {
		return "", false
	}
	if len(l.Message.Content) == 0 || string(l.Message.Content) == "null" {
		return "", false
	}
	var text string
	if err := json.Unmarshal(l.Message.Content, &text); err != nil {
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
