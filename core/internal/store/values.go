package store

import (
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// Value is what an entry holds: a List, Session, Talk, Needs, Raiser, Steps
// or Lineage, each under its own kind of key and never as a pointer. A value
// holds times and never an age, so nothing changes because time passed.
//
// Whoever commits a value doesn't change it afterwards, and whoever gets one
// doesn't change it either: the store and its readers share it.
type Value interface{ value() }

func (List) value()    {}
func (Session) value() {}
func (Talk) value()    {}
func (Needs) value()   {}
func (Raiser) value()  {}
func (Steps) value()   {}
func (Lineage) value() {}

// List is the value of ListKey: which sessions there are, and how far that
// can be relied on.
type List struct {
	// Sessions are the ids of every listed session, of every workspace.
	Sessions []string `json:"sessions"`

	// Mode is how the sessions were listed, as in pagedata.TaskList.
	Mode     string             `json:"mode"`
	Problems []pagedata.Problem `json:"problems"`

	// Waiting is set until niwa's first listing has answered or failed.
	Waiting bool `json:"waiting"`

	// OutOfDate is set while the listing as a whole can't be relied on.
	// StaleWorkspaces are the workspaces that alone can't be: niwa couldn't
	// read them, or their folder doesn't answer.
	OutOfDate       *OutOfDate       `json:"out_of_date,omitempty"`
	StaleWorkspaces []StaleWorkspace `json:"stale_workspaces"`

	// HeldElsewhere are the messages held for sessions whose own entry can't
	// show them: niwa doesn't list the session, or it's marked gone. A
	// message is here or in its session's entry, never in both.
	// HeldUnreadable is set when bunki couldn't read some held messages.
	HeldElsewhere  []HeldSession `json:"held_elsewhere,omitempty"`
	HeldUnreadable bool          `json:"held_unreadable,omitempty"`

	// RequestsInTerminal is set when bunki can't receive permission requests,
	// so each one can only be answered in its session's terminal.
	RequestsInTerminal bool `json:"requests_in_terminal,omitempty"`
	// OwnUnread is set when bunki couldn't open the sessions it runs itself, so
	// it sends no message and removes no session.
	OwnUnread bool `json:"own_unread,omitempty"`
}

// HeldSession is what's held for a session with no entry to show it: its id,
// its last known name, and its messages as in Session.
type HeldSession struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Held       *pagedata.Held `json:"held,omitempty"`
	HeldBeside *pagedata.Held `json:"held_beside,omitempty"`
}

// OutOfDate says since when something is out of date, and why.
type OutOfDate struct {
	Since  string `json:"since"`
	Reason string `json:"reason"`
}

// StaleWorkspace is one workspace whose sessions are as last listed.
type StaleWorkspace struct {
	Root   string `json:"root"`
	Since  string `json:"since"`
	Reason string `json:"reason"`
}

// Session is the value of a session's key. Its first fields are the ones
// pagedata.TaskEntry has, declared here and not embedded, so that each has an
// origin of its own; that type says what each one means.
type Session struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	Created         *time.Time     `json:"created"`
	Agent           string         `json:"agent"`
	WorkspaceRoot   string         `json:"workspace_root"`
	CurrentName     string         `json:"current_name,omitempty"`
	DispatchRole    string         `json:"dispatch_role,omitempty"`
	Mark            string         `json:"mark"`
	Wait            *pagedata.Wait `json:"wait,omitempty"`
	DialogNeeds     []string       `json:"dialog_needs,omitempty"`
	CanMessage      bool           `json:"can_message"`
	MessageReason   string         `json:"message_reason,omitempty"`
	MessageSentence string         `json:"message_sentence,omitempty"`

	// Held is the message bunki holds for the session. With two, it's the one
	// bunki handed back, and HeldBeside the one that waits for the turn's end.
	Held       *pagedata.Held `json:"held,omitempty"`
	HeldBeside *pagedata.Held `json:"held_beside,omitempty"`

	// Parent is the id of the listed session that started this one.
	Parent string `json:"parent,omitempty"`

	// WaitAnswer and ModeAnswer are koto's answers for a stopped session;
	// absent while there's none.
	WaitAnswer *pagedata.WaitDoc `json:"wait_answer,omitempty"`
	ModeAnswer *pagedata.ModeDoc `json:"mode_answer,omitempty"`

	// Card, Question and Notice are as in pagedata.Conversation.
	Card     *pagedata.Card     `json:"card,omitempty"`
	Question *pagedata.Question `json:"question,omitempty"`
	Notice   *pagedata.Notice   `json:"notice,omitempty"`

	// Closing is the closing message of the turn the session last ended.
	Closing *Closing `json:"closing,omitempty"`
}

// Closing is a turn's closing message.
type Closing struct {
	Time string `json:"time"`
	Text string `json:"text"`
}

// Talk is the value of an open conversation's key: the part of its record
// from the earliest start a window asked for that can be used.
type Talk struct {
	// Status is one of the conversation statuses in pagedata, and Error
	// what went wrong when the record can't be read. Items read before the
	// record went or couldn't be read stay beside a status other than ok.
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`

	// Record is bunki's own name for the record the items were read from.
	// It's another name once the file is replaced or gets shorter.
	Record string `json:"record,omitempty"`

	// Start is the place in the record the items start at, and Asked the
	// earliest start a window had asked for in this record when it was read.
	// An Asked before Start is a start that couldn't be used. Both are nil
	// when there's none, since 0 is the record's first place.
	Start *int64 `json:"start,omitempty"`
	Asked *int64 `json:"asked,omitempty"`

	// Earlier is set when the record holds lines before Start.
	Earlier bool `json:"earlier,omitempty"`

	// Unlisted is set once niwa no longer lists the session.
	Unlisted bool `json:"unlisted,omitempty"`

	// Sent are the messages sent from the page that the record doesn't
	// hold yet, oldest first.
	Sent []Sent `json:"sent,omitempty"`

	Items []TalkItem `json:"items,omitempty"`
}

// TalkItem is an item with its place in the record.
type TalkItem struct {
	pagedata.Item

	// At is where the item's line starts in the record; nil for a line of
	// bunki's own.
	At *int64 `json:"at,omitempty"`
}

// Sent is a message on its way from the page to its session.
type Sent struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	State string `json:"state"`

	// Sentence says why a refused message was refused.
	Sentence string `json:"sentence,omitempty"`
	SentAt   string `json:"sent_at"`
}

// What became of a sent message: niwa hasn't answered, niwa took it and the
// record doesn't hold it yet, it was refused, or bunki can't tell. One niwa
// is too busy to take is a held message and not here.
const (
	SentOnItsWay = "on_its_way"
	SentTaken    = "taken"
	SentRefused  = "refused"
	SentUnknown  = "unknown"
)

// Needs is the value of the needs key of a tree's top session. Its fields are
// as in pagedata.Needs.
type Needs struct {
	// Status is what the last read said, or NeedsReading.
	Status       string `json:"status"`
	Unread       bool   `json:"unread"`
	FamilyUnread bool   `json:"family_unread,omitempty"`

	// ReadFailed is set when the last read failed and Needs are the ones
	// read before it. Status then says how it failed, or NeedsReading.
	ReadFailed bool `json:"read_failed,omitempty"`

	// Slow is set when Needs are some time old and the read after them hasn't
	// answered yet.
	Slow      bool        `json:"slow,omitempty"`
	Needs     []Need      `json:"needs"`
	Elsewhere []Elsewhere `json:"elsewhere,omitempty"`
	Settled   []string    `json:"settled,omitempty"`
}

// Elsewhere is one open question that waits on somebody other than the person,
// as in pagedata.Elsewhere.
type Elsewhere struct {
	Identity  string    `json:"identity"`
	WaitingOn Addressee `json:"waiting_on"`
}

// Addressee is whom such a question waits on: its kind, its name as the page may
// show it and, when it's a listed session, its id.
type Addressee struct {
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"`
	ID   string `json:"id,omitempty"`
}

// NeedsReading is the status of a tree whose first read hasn't answered yet:
// neither a tree without needs nor one that can't be read. A tree that another's
// session joined has it too until a read from after that has answered, beside the
// needs it had. The page's own document says so with the response's status code instead.
const NeedsReading = "reading"

// Need is one open need, as in pagedata.Need but for its age: RaisedAt is the
// time it was raised, worked out once from the age koto first gave and then
// kept, so a later answer that differs only in the age is no change. Content is
// read apart from the needs, so it can change while nothing else here does.
type Need struct {
	Identity   string               `json:"identity"`
	NeedKind   string               `json:"need_kind"`
	Text       string               `json:"text"`
	Shortened  bool                 `json:"shortened"`
	FullText   string               `json:"full_text,omitempty"`
	NotifyText string               `json:"notify_text"`
	Choices    []pagedata.Choice    `json:"choices"`
	RaisedBy   NeedRaiser           `json:"raised_by"`
	RaisedAt   string               `json:"raised_at"`
	Content    pagedata.NeedContent `json:"content"`
}

// NeedRaiser is the session that raised a need: its name as the page may show
// it and, when it's a listed session, its id.
type NeedRaiser struct {
	Name string `json:"name"`
	ID   string `json:"id,omitempty"`
}

// Raiser is the value of a raiser's key: koto's wait answer for it.
type Raiser struct {
	Wait pagedata.WaitDoc `json:"wait"`
}

// Steps is the value of a session's steps key. Its fields are as in
// pagedata.Steps.
type Steps struct {
	Status string             `json:"status"`
	Runs   []pagedata.StepRun `json:"runs,omitempty"`
}

// Lineage is the value of a workspace's lineage key: whether niwa's word on
// who started whom there has been read. Who did is in each Session's Parent.
type Lineage struct {
	Status string `json:"status"`
}

// The states of a workspace's lineage.
const (
	LineageRead    = "read"
	LineageNotRead = "not_read"
	LineageFailed  = "failed"
)
