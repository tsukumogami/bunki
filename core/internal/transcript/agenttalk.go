package transcript

import (
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// whose says which lines of a record make a conversation: the session's own, or
// with agent set those of that agent of the session's, whose record it is.
type whose struct{ session, agent string }

// The harness's words around a prompt that reached an agent at work. Its first
// line and how its last one starts are fixed.
const (
	wrappedFirst = "The coordinator sent a message while you were working:"
	wrappedLast  = "Address this before completing"
)

// classify is what the package's classify says of a line of w's record. In an
// agent's record the agent's own lines, which are marked as a sidechain's, come
// back as a session's would and any other as a sidechain's. A later prompt,
// which is marked as the harness's own (docs/notes/core-sessions.md), comes back
// as one a person typed.
func (w whose) classify(raw []byte) (line, bool) {
	l, ok := classify(raw)
	if w.agent == "" {
		return l, ok
	}
	l.IsSidechain = stringOf(l.AgentID) != w.agent
	if l.IsSidechain {
		return l, ok
	}
	from, content := l.Origin, l.Message.Content
	switch {
	case l.Type == "attachment":
		var a struct {
			Type   json.RawMessage `json:"type"`
			Origin *origin         `json:"origin"`
			Prompt json.RawMessage `json:"prompt"`
		}
		if json.Unmarshal(l.Attachment, &a) != nil || stringOf(a.Type) != "queued_command" {
			return l, ok
		}
		from, content = a.Origin, a.Prompt
	case !ok || l.Type != "user" || !l.IsMeta:
		return l, ok
	}
	if from == nil {
		return l, ok
	}
	switch from.Kind {
	case "task-notification":
		// Words of the harness's stand ahead of a notice here.
		if text := stringOf(content); l.Type == "user" {
			if i := strings.Index(text, "<task-notification"); i > 0 {
				l.Message.Content = asJSON(text[i:])
			}
		}
		return l, ok
	case "peer":
		if body := stringOf(from.Body); body != "" {
			content = asJSON(body)
		}
	case "coordinator":
		content = unwrapped(content)
	default:
		return l, ok
	}
	l.Type, l.IsMeta, l.Origin, l.Message.Content = "user", false, &origin{Kind: "human"}, content
	return l, true
}

func (r *reader) classify(raw []byte) (line, bool) { return whose{r.sessionID, r.agent}.classify(raw) }

func asJSON(s string) json.RawMessage {
	raw, err := json.Marshal(s)
	if err != nil {
		return nil
	}
	return raw
}

// unwrapped is a prompt's content without the harness's words around it, when
// both are there.
func unwrapped(content json.RawMessage) json.RawMessage {
	text, ok := strings.CutPrefix(strings.TrimSpace(stringOf(content)), wrappedFirst)
	last := strings.LastIndexByte(text, '\n')
	if !ok || last < 0 || !strings.HasPrefix(text[last+1:], wrappedLast) {
		return content
	}
	return asJSON(strings.TrimSpace(text[:last]))
}

// errNoAgent says that the session has no such agent.
var errNoAgent = errors.New("no such agent")

// recordOf is the record of agent id of the session t points at and the rule for
// its lines. The error is errNoAgent when that session has no such agent, and
// another when that can't be told, since a folder can't be read. A link where a folder
// should be is no folder of the session's, so there's no such agent. Every read of
// one agent starts here: the id becomes part of a path only once it's one of a file in the
// session's own agents' folder, and no folder on the way there is a link. The
// readers in fsread refuse a record that is one.
func (a *Agents) recordOf(t tasks.Task, id string) (path string, who whose, err error) {
	if !plainID(id) || t.Session.Agent != "" && t.Session.Agent != claudeAgent {
		return "", whose{}, errNoAgent
	}
	if a.src.HomeErr != nil {
		return "", whose{}, a.src.HomeErr
	}
	record, status, _ := a.src.locate(t)
	switch status {
	case pagedata.StatusNothingRecorded:
		return "", whose{}, errNoAgent
	case pagedata.StatusUnreadable:
		return "", whose{}, errors.New("the session's record can't be read")
	}
	dir, err := agentsFolder(record)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fsread.ErrNotRegular) {
		return "", whose{}, errNoAgent
	}
	if err != nil {
		return "", whose{}, err
	}
	ids, err := agentIDs(dir)
	if err != nil {
		return "", whose{}, err
	}
	if !slices.Contains(ids, id) {
		return "", whose{}, errNoAgent
	}
	return agentRecord(dir, id), whose{t.Session.SessionID, id}, nil
}

// Conversation reads window w of the conversation of agent id of the session t
// points at, and says where its record has the calls in it. It's false when that
// session has no such agent. What went wrong is in the status, in words that say
// nothing of what a file held.
func (a *Agents) Conversation(t tasks.Task, id string, w pagedata.ConversationWindow) (pagedata.AgentConversation, []CallPlace, bool) {
	doc := pagedata.AgentConversation{
		Schema: pagedata.AgentConversationSchema,
		Task:   pagedata.ConversationTask{ID: t.Entry.ID, Name: t.Entry.Name},
		Agent:  id,
		Status: pagedata.StatusOK,
		Items:  []pagedata.Item{},
	}
	path, who, err := a.recordOf(t, id)
	if errors.Is(err, errNoAgent) {
		return doc, nil, false
	}
	if err != nil {
		doc.Status, doc.Error = pagedata.StatusUnreadable, "the agent's record can't be read"
		return doc, nil, true
	}
	win, err := a.src.polls.readWindow(path, who, w)
	switch {
	case errors.Is(err, fs.ErrNotExist) || err == nil && win.otherSession:
		doc.Status = pagedata.StatusNothingRecorded
		return doc, nil, true
	case err != nil:
		doc.Status, doc.Error = pagedata.StatusUnreadable, "the agent's record can't be read"
		return doc, nil, true
	}
	win.tellCalls(path, who, t.Session.InstancePath)
	for i, it := range win.items {
		switch {
		case it.Kind == pagedata.KindPrompt:
			it.Kind, it.Request = pagedata.KindAsked, nil
		case it.Kind == pagedata.KindNoClosing && (win.part || i < len(win.items)-1):
			// The turn ended because the agent was given more while it worked.
			continue
		}
		doc.Items = append(doc.Items, it)
	}
	doc.Start = strconv.FormatInt(win.start, 10)
	doc.End = strconv.FormatInt(win.end, 10)
	doc.Earlier = win.start > 0
	return doc, Places(win.calls), true
}
