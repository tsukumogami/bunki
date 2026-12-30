package transcript

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

const (
	// smallLimit is the most an agent's small file may hold.
	smallLimit = 64 << 10
	// atOnce is how much of the starters' records a request reads itself. More
	// is read in the background, and the list says reading meanwhile.
	atOnce = 4 << 20
	// maxMarks is how many sessions' end marks are kept.
	maxMarks = 32
	// agentNameLength is the most characters of an agent's name.
	agentNameLength = 200
	// worksOn is how long after its end an agent's record may still grow
	// without the agent counting as at work again.
	worksOn = 5 * time.Second
)

// agentCaps bound one read of a starter's record. A longer one is read in
// several, none of which holds more than a line.
var agentCaps = fsread.Caps{MaxBytes: 64 << 20, MaxLine: fsread.RecordCaps.MaxLine}

// timeCaps bound the look for the first or last line with a time.
var timeCaps = fsread.Caps{MaxBytes: 16 << 20, MaxLine: fsread.RecordCaps.MaxLine}

// Agents lists the agents that sessions started, from the harness's files: a
// record for each, a small file beside it, and the marks of its end in the
// record of whoever started it (docs/notes/core-sessions.md). It reads when it's
// asked and looks at nothing otherwise.
type Agents struct {
	src Source
	// place is what a background read holds, so one runs at a time.
	place chan struct{}

	mu   sync.Mutex
	kept map[string]*agentMarks // by the path of the session's record
	uses uint64
}

// NewAgents returns the reader of the agents of src's sessions.
func NewAgents(src Source) *Agents {
	return &Agents{src: src, place: make(chan struct{}, 1), kept: map[string]*agentMarks{}}
}

// agentMarks is what's kept of one session: when its agents started and ended,
// the ids of their calls, the names the harness gave with an end, and what their
// small files say. No other text of a record's is kept.
type agentMarks struct {
	used uint64 // guarded by Agents.mu

	mu sync.Mutex
	// reading is set while a background read runs. Until it's done, ends is
	// that read's alone. failed is set by one that couldn't read the session's
	// record, until a request has said so.
	reading, failed bool
	ends            *agentEnds

	small map[string]smallFile
	times map[string]times
}

// agentEnds are the marks the starters' records hold.
type agentEnds struct {
	// read says how far each starter's record was read; the session's own is "".
	read map[string]readTo
	// ends are an agent's ends, by a hash of the notice's text.
	ends map[string]map[[sha256.Size]byte]notices
	// refused has the ids of the calls whose result came as an error.
	refused map[string]bool
	// calls are the calls whose result names an agent, by the agent's id.
	calls map[string]agentCall
	// rests are when the harness last said that a member of a team rests, by the
	// name it was started under.
	rests map[string]time.Time
	// launched is set when the session's record names an agent it started.
	launched bool
}

// agentCall is the first call whose result named an agent. use is the harness's id
// of it.
type agentCall struct {
	at  time.Time
	use string
}

type agentEnd struct {
	at    time.Time
	state string
}

// notices are the times of the notices with one text. The harness writes a notice
// when it's queued and again when it's delivered, and sometimes queues it twice in
// a second, so first is the end's time. One queued again later is another end that
// is told in the same words.
type notices struct {
	first, queued, again time.Time
	state                string
}

// end is the last end these notices tell of.
func (n notices) end() agentEnd {
	if n.again.Sub(n.queued) > worksOn {
		return agentEnd{n.again, n.state}
	}
	return agentEnd{n.first, n.state}
}

// readTo is how far a record was read: next is where the next line starts, and
// size how long the record was. They differ while a line is being written.
type readTo struct {
	info       fs.FileInfo
	next, size int64
	// bad is set when the record couldn't be read.
	bad bool
}

type smallFile struct {
	info fs.FileInfo
	fields
}

// fields are what the small file beside an agent's record says.
type fields struct {
	Description string `json:"description"`
	Name        string `json:"name"`
	AgentType   string `json:"agentType"`
	Parent      string `json:"parentAgentId"`
	Call        string `json:"toolUseId"`
	Finished    bool   `json:"finished"`
	Stopped     bool   `json:"stoppedByUser"`
}

// times are when an agent's record starts, as the page is told it, and when its
// last line is from. turned is how that line ended the agent's turn: finished,
// failed, stopped, or "" when it didn't.
type times struct {
	info   fs.FileInfo
	began  string
	last   time.Time
	turned string
}

func newAgentEnds() *agentEnds {
	return &agentEnds{
		read:    map[string]readTo{},
		ends:    map[string]map[[sha256.Size]byte]notices{},
		refused: map[string]bool{},
		calls:   map[string]agentCall{},
		rests:   map[string]time.Time{},
	}
}

// List lists the agents of the session t points at. live says the session is
// working or waiting on the person: only then can one of its agents be at work. A
// read in the background ends with life. List never fails: what went wrong is in
// the status, with nothing of what a file held.
func (a *Agents) List(life context.Context, t tasks.Task, live bool) pagedata.Agents {
	doc := pagedata.Agents{
		Schema: pagedata.AgentsSchema,
		Task:   pagedata.ConversationTask{ID: t.Entry.ID, Name: t.Entry.Name},
		Status: pagedata.AgentsUnreadable,
	}
	if t.Session.Agent != "" && t.Session.Agent != claudeAgent {
		doc.Status = pagedata.AgentsNone
		return doc
	}
	if a.src.HomeErr != nil {
		return doc
	}
	record, status, _ := a.src.locate(t)
	switch status {
	case pagedata.StatusNothingRecorded:
		doc.Status = pagedata.AgentsNone
		return doc
	case pagedata.StatusUnreadable:
		return doc
	}
	dir, err := agentsFolder(record)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return doc
	}
	var ids []string
	if dir != "" {
		if ids, err = agentIDs(dir); err != nil {
			return doc
		}
	}

	m := a.marksOf(record)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lookAt(dir, ids)
	if m.failed {
		// Said once. The next request reads again.
		m.failed = false
		return doc
	}
	if !m.reading {
		starters := m.starters(record, dir, ids)
		if m.ends.behind(starters) > atOnce {
			m.reading = true
			go a.readThrough(life, m, starters, t.Session.SessionID)
		} else if err := m.ends.readAll(life, starters, t.Session.SessionID); err != nil {
			m.ends = newAgentEnds()
			return doc
		}
	}
	switch {
	case m.reading:
		doc.Status = pagedata.AgentsReading
	case len(ids) > 0:
		doc.Status = pagedata.AgentsRead
	case m.ends.launched:
		return doc
	default:
		doc.Status = pagedata.AgentsNone
		return doc
	}
	doc.Agents, doc.More = arrange(m.facts(dir, ids, live))
	return doc
}

// marksOf returns what's kept of the session whose record is at path, dropping
// the session asked for longest ago when there are too many.
func (a *Agents) marksOf(path string) *agentMarks {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.uses++
	m := a.kept[path]
	if m == nil {
		if len(a.kept) >= maxMarks {
			oldest := ""
			for p, k := range a.kept {
				if oldest == "" || k.used < a.kept[oldest].used {
					oldest = p
				}
			}
			delete(a.kept, oldest)
		}
		m = &agentMarks{ends: newAgentEnds(), small: map[string]smallFile{}, times: map[string]times{}}
		a.kept[path] = m
	}
	m.used = a.uses
	return m
}

// readThrough reads the starters' records in the background, once the place is
// free. However it ends, the session is no longer reading.
func (a *Agents) readThrough(life context.Context, m *agentMarks, starters []starter, session string) {
	var err error
	select {
	case a.place <- struct{}{}:
		err = m.ends.readAll(life, starters, session)
		<-a.place
	case <-life.Done():
		err = life.Err()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reading = false
	if err != nil {
		m.failed = true
		m.ends = newAgentEnds()
	}
}

// agentsFolder is the folder with the files of the agents of the session whose
// record is at record, a path with no link in it. Neither of the folders on the
// way may be a link.
func agentsFolder(record string) (string, error) {
	dir := strings.TrimSuffix(record, ".jsonl")
	for _, next := range []string{"", "subagents"} {
		dir = filepath.Join(dir, next)
		info, err := fsread.Lstat(dir)
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", fsread.ErrNotRegular
		}
	}
	return dir, nil
}

// agentIDs are the ids of the agents whose records are in dir. Only a regular
// file counts, so a link is no agent's record.
func agentIDs(dir string) ([]string, error) {
	names, err := fsread.List(dir, ".jsonl")
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, name := range names {
		id, ok := strings.CutPrefix(strings.TrimSuffix(name, ".jsonl"), "agent-")
		if ok && plainID(id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// plainID reports whether id holds only letters, digits and dashes, as every
// agent's id does, so it can be part of a file's name and nothing else.
func plainID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for _, c := range []byte(id) {
		if (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && c != '-' {
			return false
		}
	}
	return true
}

func agentRecord(dir, id string) string { return filepath.Join(dir, "agent-"+id+".jsonl") }

// sameLook reports whether two looks at a file found it as it was.
func sameLook(a, b fs.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// lookAt brings what's kept of the agents' own files up to date. A file that
// can't be read leaves its agent with less said of it, and the others as they are.
// It's tried again on the next request, since it can come back looking the same.
func (m *agentMarks) lookAt(dir string, ids []string) {
	small, at := map[string]smallFile{}, map[string]times{}
	for _, id := range ids {
		path := filepath.Join(dir, "agent-"+id+".meta.json")
		if info, err := fsread.Lstat(path); err == nil {
			kept := m.small[id]
			if !sameLook(kept.info, info) {
				kept = smallFile{info: info}
				if raw, err := fsread.ReadSmall(path, smallLimit); err == nil {
					_ = json.Unmarshal(raw, &kept.fields)
				} else {
					kept.info = nil
				}
				if !plainID(kept.Parent) {
					kept.Parent = ""
				}
			}
			small[id] = kept
		}
		path = agentRecord(dir, id)
		if info, err := fsread.Lstat(path); err == nil {
			kept := m.times[id]
			if !sameLook(kept.info, info) {
				kept.info = info
				kept.last, kept.turned = lastLine(path)
				if kept.began == "" {
					kept.began = firstLineTime(path)
				}
				if !opens(path) {
					kept.info = nil
				}
			}
			at[id] = kept
		}
	}
	m.small, m.times = small, at
}

// timedLine is a line that a person's or an agent's word is on, as the harness
// writes them while an agent is at work.
func timedLine(raw []byte) (time.Time, bool) {
	var l struct {
		Type      string `json:"type"`
		Timestamp string `json:"timestamp"`
	}
	if json.Unmarshal(raw, &l) != nil || l.Type != "user" && l.Type != "assistant" {
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339Nano, l.Timestamp)
	return at, err == nil
}

func lastLine(path string) (at time.Time, turned string) {
	_ = fsread.LinesBack(path, timeCaps, -1, func(raw []byte, _ int64) bool {
		var ok bool
		if at, ok = timedLine(raw); ok {
			turned = turnEnd(raw)
		}
		return !ok
	}, nil)
	return at, turned
}

// interrupted starts the harness's line for a turn that was broken off.
const interrupted = "[Request interrupted by user"

// turnEnd is how line raw ended its agent's turn: an answer that stopped for
// another reason than to use a tool, or the harness's word that it was broken off.
// An answer that says the model couldn't be asked is a failure.
func turnEnd(raw []byte) string {
	var l struct {
		Type    string `json:"type"`
		Error   bool   `json:"isApiErrorMessage"`
		Message struct {
			Stop    string          `json:"stop_reason"`
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(raw, &l) != nil {
		return ""
	}
	if l.Type == "user" {
		var blocks []struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(l.Message.Content, &blocks) == nil && len(blocks) > 0 && strings.HasPrefix(blocks[0].Text, interrupted) {
			return pagedata.AgentStopped
		}
		return ""
	}
	switch l.Message.Stop {
	case "", "tool_use", "pause_turn":
		return ""
	}
	if l.Error {
		return pagedata.AgentFailed
	}
	return pagedata.AgentFinished
}

func firstLineTime(path string) string {
	var at time.Time
	_, _ = fsread.LinesFrom(path, timeCaps, 0, func(raw []byte, _ int64) bool {
		var ok bool
		at, ok = timedLine(raw)
		return !ok
	}, nil)
	return stamp(at)
}

func stamp(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.UTC().Format(time.RFC3339Nano)
}

// starter is a record that can hold the end of an agent: the session's, whose id
// is "", or that of an agent that started others.
type starter struct {
	id, path string
}

func (m *agentMarks) starters(record, dir string, ids []string) []starter {
	out := []starter{{path: record}}
	started := map[string]bool{}
	for _, f := range m.small {
		started[f.Parent] = true
	}
	for _, id := range ids {
		if started[id] {
			out = append(out, starter{id, agentRecord(dir, id)})
		}
	}
	return out
}

// behind is how many bytes of the starters' records weren't read yet.
func (e *agentEnds) behind(starters []starter) (n int64) {
	for _, s := range starters {
		info, err := fsread.Lstat(s.path)
		if err != nil {
			continue
		}
		r := e.read[s.id]
		switch {
		case r.bad && !opens(s.path):
			// There's nothing to read until it can be.
		case !r.bad && r.info != nil && os.SameFile(r.info, info) && info.Size() >= r.size:
			n += info.Size() - r.size
		default:
			n += info.Size()
		}
	}
	return n
}

// opens reports whether the record at path can be read.
func opens(path string) bool {
	_, err := fsread.LinesFrom(path, timeCaps, 0, func([]byte, int64) bool { return false }, nil)
	return err == nil
}

// readAll reads what the starters' records grew by, one read after another. It
// fails when life ended or the session's own record can't be read. An agent's
// that can't be is noted, since what it would say isn't known then.
func (e *agentEnds) readAll(life context.Context, starters []starter, session string) error {
	for _, s := range starters {
		info, err := fsread.Lstat(s.path)
		if err != nil {
			if s.id == "" {
				return err
			}
			// Its file went since the folder was listed.
			continue
		}
		err = e.readOne(life, s, info, session)
		if life.Err() != nil {
			return life.Err()
		}
		if err != nil {
			if s.id == "" {
				return err
			}
			e.read[s.id] = readTo{info: info, size: info.Size(), bad: true}
		}
	}
	return nil
}

func (e *agentEnds) readOne(life context.Context, s starter, info fs.FileInfo, session string) error {
	r := e.read[s.id]
	if r.bad || r.info == nil || !os.SameFile(r.info, info) || info.Size() < r.size {
		// Another record is under this name, or it's the first look. Ends read
		// from the one before stay: they're of agents by the same ids.
		r = readTo{}
	}
	if r.info != nil && info.Size() == r.size {
		return nil
	}
	caps := agentCaps
	for r.next < info.Size() {
		end, err := fsread.LinesFrom(s.path, caps, r.next, func(raw []byte, _ int64) bool {
			e.take(raw, s.id, session)
			return life.Err() == nil
		}, func(int64) bool { return life.Err() == nil })
		if err != nil {
			return err
		}
		if life.Err() != nil {
			return life.Err()
		}
		if end == r.next {
			if caps == fsread.RecordCaps {
				// The last line isn't whole yet.
				break
			}
			// It may be a line longer than one read.
			caps = fsread.RecordCaps
			continue
		}
		r.next = end
	}
	e.read[s.id] = readTo{info: info, next: r.next, size: info.Size()}
	return nil
}

// endLine is what a line that can hold an agent's end has.
type endLine struct {
	Type        string          `json:"type"`
	Operation   string          `json:"operation"`
	SessionID   string          `json:"sessionId"`
	AgentID     string          `json:"agentId"`
	Timestamp   string          `json:"timestamp"`
	IsSidechain bool            `json:"isSidechain"`
	IsMeta      bool            `json:"isMeta"`
	IsSummary   bool            `json:"isCompactSummary"`
	Prompt      json.RawMessage `json:"promptSource"`
	Origin      json.RawMessage `json:"origin"`
	Content     json.RawMessage `json:"content"`
	Attachment  json.RawMessage `json:"attachment"`
	Result      json.RawMessage `json:"toolUseResult"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// take keeps what line raw of a starter's record says of an agent's end. It has
// its own rule for whose line that is, not whose.classify: a queue-operation line
// is no item of a conversation, and most lines are passed over undecoded.
func (e *agentEnds) take(raw []byte, starter, session string) {
	notice := bytes.Contains(raw, []byte("task-notification"))
	result := bytes.Contains(raw, []byte(`"toolUseResult"`))
	rest := bytes.Contains(raw, []byte("idle_notification"))
	if !notice && !result && !rest {
		return
	}
	var l endLine
	if json.Unmarshal(raw, &l) != nil || l.SessionID != session || l.IsSidechain != (starter != "") {
		return
	}
	if starter != "" && l.AgentID != starter {
		return
	}
	at, err := time.Parse(time.RFC3339Nano, l.Timestamp)
	if err != nil {
		return
	}
	if notice {
		e.takeNotice(l, at)
	}
	if result && l.Type == "user" {
		e.takeResult(l, at, starter)
	}
	if rest && l.Type == "user" {
		e.takeRests(l, at)
	}
}

// takeRests keeps when members of a team came to rest. The harness tells the session
// so in a message of its own, among those the members wrote, on a line that says
// nothing of who it's from. A person's line does, and neither a call's result nor a
// summary has the first tag where this one does. But a member's text can hold
// anything, so a rest counts only where the member's own record bears it out
// (resting).
func (e *agentEnds) takeRests(l endLine, at time.Time) {
	if l.Origin != nil || l.Prompt != nil || l.Result != nil || l.IsMeta || l.IsSummary {
		return
	}
	_, text, _ := strings.Cut(stringOf(l.Message.Content), "\n")
	if !strings.HasPrefix(text, "<teammate-message ") {
		return
	}
	for {
		_, rest, ok := strings.Cut(text, "<teammate-message ")
		if !ok {
			return
		}
		tag, body, _ := strings.Cut(rest, ">")
		var m struct {
			Type string    `json:"type"`
			From string    `json:"from"`
			At   time.Time `json:"timestamp"`
		}
		// The result in it can hold any tag, so it ends where the JSON does.
		doc := json.NewDecoder(strings.NewReader(body))
		if strings.Contains(tag, " summary=") || doc.Decode(&m) != nil {
			_, text, _ = strings.Cut(body, "</teammate-message>")
			continue
		}
		text = body[doc.InputOffset():]
		if m.Type == "idle_notification" && m.From != "" && !m.At.After(at) && m.At.After(e.rests[m.From]) {
			e.rests[m.From] = m.At
		}
	}
}

// takeNotice keeps the harness's notice that an agent ended. The id and the
// status are the harness's own and stand ahead of any text of the agent's. What
// noticeOf reads from the same notice is the call it's about; a status the harness
// adds has to go in both.
func (e *agentEnds) takeNotice(l endLine, at time.Time) {
	var text string
	switch l.Type {
	case "queue-operation":
		if l.Operation == "enqueue" {
			text = stringOf(l.Content)
		}
	case "attachment":
		var a struct {
			Mode   string          `json:"commandMode"`
			Prompt json.RawMessage `json:"prompt"`
		}
		if json.Unmarshal(l.Attachment, &a) == nil && a.Mode == "task-notification" {
			text = stringOf(a.Prompt)
		}
	case "user":
		var o origin
		if json.Unmarshal(l.Origin, &o) != nil || o.Kind != "task-notification" {
			return
		}
		text = stringOf(l.Message.Content)
		// In an agent's record the harness's own words stand ahead of it.
		if i := strings.Index(text, "<task-notification>"); i > 0 {
			text = text[i:]
		}
	}
	text, ok := strings.CutPrefix(strings.TrimSpace(text), "<task-notification>")
	if !ok {
		return
	}
	head, _, _ := strings.Cut(text, "<summary>")
	id := element(head, "task-id")
	var state string
	switch element(head, "status") {
	case "completed":
		state = pagedata.AgentFinished
	case "failed":
		state = pagedata.AgentFailed
	case "stopped", "killed":
		state = pagedata.AgentStopped
	default:
		return
	}
	if plainID(id) {
		e.add(id, sha256.Sum256([]byte(text)), agentEnd{at, state}, l.Type == "queue-operation")
	}
}

// takeResult keeps what the result of a call says of the agent it started: which
// call that was, and the end of one the call waited for. One that says only that
// the agent was started says nothing of its end.
func (e *agentEnds) takeResult(l endLine, at time.Time, starter string) {
	var r struct {
		Agent  string `json:"agentId"`
		Status string `json:"status"`
		Async  bool   `json:"isAsync"`
	}
	var blocks []struct {
		Type  string `json:"type"`
		Use   string `json:"tool_use_id"`
		Error bool   `json:"is_error"`
	}
	if firstByte(l.Message.Content) != '[' || json.Unmarshal(l.Message.Content, &blocks) != nil {
		blocks = nil
	}
	if json.Unmarshal(l.Result, &r) == nil && r.Agent != "" {
		if starter == "" {
			e.launched = true
		}
		if r.Status == "completed" && !r.Async && plainID(r.Agent) {
			e.add(r.Agent, sha256.Sum256([]byte(l.Timestamp)), agentEnd{at, pagedata.AgentFinished}, false)
		}
		// With the results of two calls on the line, it doesn't say whose agent it is.
		if len(blocks) == 1 && blocks[0].Type == "tool_result" && blocks[0].Use != "" {
			e.addCall(r.Agent, agentCall{at, blocks[0].Use})
		}
		return
	}
	for _, b := range blocks {
		if b.Type == "tool_result" && b.Error && b.Use != "" {
			e.refused[b.Use] = true
		}
	}
}

// addCall keeps the call that named agent id first: that one started it, and a
// later one gave it more to do. The records can be read in any order.
func (e *agentEnds) addCall(id string, call agentCall) {
	if had, ok := e.calls[id]; !ok || call.at.Before(had.at) {
		e.calls[id] = call
	}
}

// add keeps an end of agent id's. The copies of its notice can be read in any
// order, since they can be in two records.
func (e *agentEnds) add(id string, notice [sha256.Size]byte, end agentEnd, queued bool) {
	if e.ends[id] == nil {
		e.ends[id] = map[[sha256.Size]byte]notices{}
	}
	n := e.ends[id][notice]
	n.state = end.state
	if n.first.IsZero() || end.at.Before(n.first) {
		n.first = end.at
	}
	if queued {
		if n.queued.IsZero() || end.at.Before(n.queued) {
			n.queued = end.at
		}
		if end.at.After(n.again) {
			n.again = end.at
		}
	}
	e.ends[id][notice] = n
}

// newest is an agent's last end; false when the records hold none.
func (e *agentEnds) newest(id string) (agentEnd, bool) {
	var last agentEnd
	for _, n := range e.ends[id] {
		if end := n.end(); end.at.After(last.at) {
			last = end
		}
	}
	return last, last.state != ""
}

// facts are what the page is told of each agent, in no order yet. The small file
// says which call started an agent. That of one started under a name doesn't, and
// then the call's result does.
func (m *agentMarks) facts(dir string, ids []string, live bool) []pagedata.AgentFact {
	out := make([]pagedata.AgentFact, 0, len(ids))
	for _, id := range ids {
		f := m.small[id].fields
		use, call := f.Call, ""
		if use == "" && !m.reading {
			use = m.ends.calls[id].use
		}
		if use != "" {
			call = callID(use, "")
		}
		fact := pagedata.AgentFact{
			ID: id, Name: shorten(strings.TrimSpace(f.Description), agentNameLength), Kind: shorten(strings.TrimSpace(f.AgentType), agentNameLength),
			Parent: f.Parent, Call: call, At: m.times[id].began,
		}
		if fact.Name == "" {
			fact.Name = id
		}
		if !m.reading {
			fact.State, fact.EndedAt = m.state(id, f, live)
		}
		out = append(out, fact)
	}
	return out
}

// resting is how the last turn of agent id ended, and when, if the harness said
// after it that the agent rests. Any later line of the agent's record means it was
// given more, however soon that came. A name two agents have says nothing of either.
func (m *agentMarks) resting(id, name string) (at time.Time, state string) {
	at, last := m.ends.rests[name], m.times[id]
	if last.last.After(at) {
		return time.Time{}, ""
	}
	for other, f := range m.small {
		if other != id && f.Name == name {
			return time.Time{}, ""
		}
	}
	return at, last.turned
}

// state is how agent id stands, and when it ended. Its newest end decides, and for
// a member of a team its rest is one. The small file's mark says only that it
// finished, also of one that failed, so it counts when no end was read. When its
// starter's record can't be read, that may hold its end, so it isn't said to be
// working.
func (m *agentMarks) state(id string, f fields, live bool) (state, ended string) {
	atWork := pagedata.AgentUnknown
	if live && !m.ends.read[f.Parent].bad {
		atWork = pagedata.AgentWorking
	}
	end, ok := m.ends.newest(id)
	if at, rest := m.resting(id, f.Name); rest != "" && at.After(end.at) {
		return rest, stamp(at)
	}
	if ok {
		if m.times[id].last.Sub(end.at) > worksOn {
			return atWork, ""
		}
		return end.state, stamp(end.at)
	}
	switch {
	case f.Stopped:
		return pagedata.AgentStopped, ""
	case f.Finished:
		return pagedata.AgentFinished, ""
	case m.ends.refused[f.Call]:
		return pagedata.AgentUnknown, ""
	}
	return atWork, ""
}

// arrange puts each agent after the one that started it. Among those with the
// same starter the ones at work come first, then the latest started, and an agent
// counts as at work while any below it is. It keeps MaxAgents, leaving out ones
// that aren't at work first, and says how many it left out.
func arrange(all []pagedata.AgentFact) ([]pagedata.AgentFact, int) {
	byID := map[string]pagedata.AgentFact{}
	for _, f := range all {
		byID[f.ID] = f
	}
	// Up from each agent at work. The marks end a loop of starters too.
	busy := map[string]bool{}
	for _, f := range all {
		if f.State != pagedata.AgentWorking {
			continue
		}
		for id := f.ID; id != "" && !busy[id]; id = byID[id].Parent {
			busy[id] = true
		}
	}
	under := map[string][]pagedata.AgentFact{}
	for _, f := range all {
		starter := f.Parent
		if _, ok := byID[starter]; !ok {
			starter = ""
		}
		under[starter] = append(under[starter], f)
	}
	for _, fs := range under {
		slices.SortFunc(fs, func(a, b pagedata.AgentFact) int {
			if busy[a.ID] != busy[b.ID] {
				if busy[a.ID] {
					return -1
				}
				return 1
			}
			return cmp.Or(startOf(b).Compare(startOf(a)), cmp.Compare(a.ID, b.ID))
		})
	}
	order := make([]pagedata.AgentFact, 0, len(all))
	seen := map[string]bool{}
	var walk func(fs []pagedata.AgentFact)
	walk = func(fs []pagedata.AgentFact) {
		for _, f := range fs {
			if !seen[f.ID] {
				seen[f.ID] = true
				order = append(order, f)
				walk(under[f.ID])
			}
		}
	}
	walk(under[""])
	// Agents that name each other as starters hang under nothing.
	walk(all)

	over := len(order) - pagedata.MaxAgents
	if over <= 0 {
		return order, 0
	}
	// From the end, so none is left out before those it started.
	keep := make([]bool, len(order))
	left := pagedata.MaxAgents
	for _, wanted := range []bool{true, false} {
		for i, f := range order {
			if busy[f.ID] == wanted && left > 0 {
				keep[i] = true
				left--
			}
		}
	}
	out := make([]pagedata.AgentFact, 0, pagedata.MaxAgents)
	for i, f := range order {
		if keep[i] {
			out = append(out, f)
		}
	}
	return out, over
}

func startOf(f pagedata.AgentFact) time.Time {
	at, _ := time.Parse(time.RFC3339Nano, f.At)
	return at
}
