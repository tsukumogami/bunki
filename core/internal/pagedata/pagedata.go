// Package pagedata holds the documents the core serves the page: the task
// list, one task's conversation and one task's workflow steps. Each carries
// its schema name, so a later event stream or remote client can check what
// it's reading.
package pagedata

import "time"

// Schema names of the documents.
const (
	TaskListSchema     = "bunki.task-list/v1"
	ConversationSchema = "bunki.conversation/v1"
	StepsSchema        = "bunki.steps/v1"
)

// LineageSchema names the third document, which says which listed session
// dispatched which. It's served apart from the task list so a slow or
// failing lineage read never holds the list back.
const LineageSchema = "bunki.lineage/v1"

// Lineage is the bunki.lineage/v1 document for one workspace root. Status is
// StatusOK or StatusUnreadable; Links is empty when it's unreadable.
type Lineage struct {
	Schema        string        `json:"schema"`
	WorkspaceRoot string        `json:"workspace_root"`
	Status        string        `json:"status"`
	Links         []LineageLink `json:"links"`
}

// LineageLink says the session ID was dispatched by the session Parent.
// Both are ids from the task list, and both sessions are listed under the
// document's workspace root. No id appears twice as ID, and following
// Parent from any link ends.
type LineageLink struct {
	ID     string `json:"id"`
	Parent string `json:"parent"`
}

// LineageStatuses are the statuses a lineage document may have.
var LineageStatuses = []string{StatusOK, StatusUnreadable}

// TaskList is the bunki.task-list/v1 document.
type TaskList struct {
	Schema   string      `json:"schema"`
	Mode     string      `json:"mode"`
	Problems []Problem   `json:"problems"`
	Tasks    []TaskEntry `json:"tasks"`

	// HeldElsewhere are the held messages of tasks the list no longer
	// shows, each under the task's last known name.
	HeldElsewhere []HeldTask `json:"held_elsewhere"`

	// HeldUnreadable is set when bunki found held-message files it couldn't
	// read. It leaves them as they are.
	HeldUnreadable bool `json:"held_unreadable"`

	// RequestsInTerminal is set when bunki-core couldn't make the plugin its
	// tasks carry or the socket their hook dials, so it starts tasks without
	// the plugin and each task's permission requests stay in its own
	// terminal.
	RequestsInTerminal bool `json:"requests_in_terminal"`
}

// HeldTask is a held message whose task isn't listed.
type HeldTask struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Held Held   `json:"held"`
}

// Held is a task's held message as the page shows it. Text is everything
// held, the text added during an attempt included. A delivered message
// carries the calls niwa declined; a returned one its reason word, bunki's
// sentence for it and niwa's detail.
type Held struct {
	State       string     `json:"state"`
	Text        string     `json:"text"`
	Reason      string     `json:"reason,omitempty"`
	Sentence    string     `json:"sentence,omitempty"`
	Detail      string     `json:"detail,omitempty"`
	Declined    []Declined `json:"declined"`
	Created     string     `json:"created"`
	LastAttempt string     `json:"last_attempt,omitempty"`
}

// Declined is one call niwa declined while delivering a message.
type Declined struct {
	Tool  string `json:"tool"`
	Label string `json:"label"`
}

// Held-message states.
const (
	HeldWaiting   = "waiting"
	HeldSending   = "sending"
	HeldDelivered = "delivered"
	HeldReturned  = "returned"
)

// HeldStates are the states a held message may be in.
var HeldStates = []string{HeldWaiting, HeldSending, HeldDelivered, HeldReturned}

// Problem is something that kept tasks from being listed: a command or a
// workspace root, and what went wrong with it.
type Problem struct {
	Subject string `json:"subject"`
	Error   string `json:"error"`
}

// TaskEntry is one task in the list.
type TaskEntry struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Created       *time.Time `json:"created"`
	Agent         string     `json:"agent"`
	WorkspaceRoot string     `json:"workspace_root"`

	// CurrentName is the name the session carries in its agent now, when
	// niwa reports one bunki accepts; Name is then the same name. It's absent
	// when niwa leaves it out or predates it, and Name is the dispatch name.
	CurrentName string `json:"current_name,omitempty"`

	// DispatchRole is the role niwa reports the session was dispatched in:
	// one of the DispatchRole constants. It's absent when niwa leaves the
	// field out because it predates it, which the page reads as a listing
	// with no roles at all.
	DispatchRole string `json:"dispatch_role,omitempty"`

	// Mark is what the task is doing: one of the Mark constants.
	Mark string `json:"mark"`

	// Wait says what a Waiting task waits on; absent for any other mark.
	Wait *Wait `json:"wait,omitempty"`

	// Held is the task's held message; absent when it has none.
	Held *Held `json:"held,omitempty"`

	// CanMessage is false once niwa refused a message to the task with a
	// reason saying it can't take messages any more; MessageReason is that
	// reason word and MessageSentence bunki's sentence for it.
	CanMessage      bool   `json:"can_message"`
	MessageReason   string `json:"message_reason,omitempty"`
	MessageSentence string `json:"message_sentence,omitempty"`
}

// Task marks. Working covers a turn in progress and background work after a
// turn ended. Waiting means the session is stopped on a person: a permission
// request, a question or another dialog. Your turn means the turn really
// ended. Gone means niwa says the session's Claude Code job no longer exists
// and no process of it is live, so it can't be resumed. Unknown is what any
// read bunki can't trust gives; it's never Working.
const (
	MarkWorking    = "working"
	MarkWaiting    = "waiting"
	MarkYourTurn   = "your_turn"
	MarkNotRunning = "not_running"
	MarkUnknown    = "unknown"
	MarkGone       = "gone"
)

// Marks are the marks a task entry may carry.
var Marks = []string{MarkWorking, MarkWaiting, MarkYourTurn, MarkNotRunning, MarkUnknown, MarkGone}

// The roles niwa reports a session was dispatched in, as `niwa sessions
// --json` gives them in dispatch_role (niwa#1173). None is a session
// dispatched without a role, one niwa didn't dispatch, a record written
// before niwa recorded roles, or any value bunki doesn't know.
const (
	DispatchRoleDirector = "director"
	DispatchRoleManager  = "manager"
	DispatchRoleWorker   = "worker"
	DispatchRoleNone     = "none"
)

// DispatchRoles are the roles a task entry may carry.
var DispatchRoles = []string{DispatchRoleDirector, DispatchRoleManager, DispatchRoleWorker, DispatchRoleNone}

// Wait is what a Waiting task waits on: the kind of wait, and whether
// bunki-core holds the session's permission request, so the page shows its
// card rather than a hand-off notice.
type Wait struct {
	Kind string `json:"kind"`
	Card bool   `json:"card"`
}

// The kinds of wait. A permission request reads "permission prompt" in the
// harness's status record and a toolkit question "input needed"; any other
// dialog is a dialog.
const (
	WaitPermission = "permission"
	WaitQuestion   = "question"
	WaitDialog     = "dialog"
)

// WaitKinds are the kinds a wait or a notice may have.
var WaitKinds = []string{WaitPermission, WaitQuestion, WaitDialog}

// Notice is the hand-off notice of a Waiting task with no card: the kind of
// wait, why bunki doesn't hold a permission request (only a permission
// notice carries one), and the command that attaches a terminal to the
// session, absent when bunki can't build one safely.
type Notice struct {
	Kind   string `json:"kind"`
	Reason string `json:"reason,omitempty"`
	Attach string `json:"attach,omitempty"`
}

// Why a permission notice stands in place of a card: bunki-core never held
// the request (it was raised while bunki-core wasn't running, or by a task
// bunki didn't start), it held it past the standing time and left it to
// the session, or the person answered it but the answer didn't reach the
// session.
const (
	NoticeNotHeld      = "not_held"
	NoticeStoodTooLong = "stood_too_long"
	NoticeNotDelivered = "not_delivered"
)

// NoticeReasons are the reasons a permission notice may carry.
var NoticeReasons = []string{NoticeNotHeld, NoticeStoodTooLong, NoticeNotDelivered}

// Conversation statuses.
const (
	StatusOK              = "ok"
	StatusNothingRecorded = "nothing_recorded"
	StatusOtherAgent      = "other_agent"
	StatusUnreadable      = "unreadable"
)

// Item kinds.
const (
	KindPrompt    = "prompt"
	KindBurst     = "burst"
	KindClosing   = "closing"
	KindNoClosing = "no_closing"
	// KindMessage is text the agent wrote in a turn that something else
	// followed in the same turn: a tool call or more text. The turn's last
	// text, with nothing after it, is its closing message.
	KindMessage = "message"
	// KindPermission is the line a permission request bunki held leaves
	// once it ends: allowed or denied from the page, declined by a message
	// the person sent, or answered or ended in the session.
	KindPermission = "permission"
	// KindUnknownCommand is the harness's word that the session's prompt
	// was a slash command it doesn't know, as a skill whose plugin the
	// workspace doesn't enable is; the session ran nothing for it.
	KindUnknownCommand = "unknown_command"
)

// How a permission request bunki held ended, as its line in the
// conversation says.
const (
	OutcomeAllowed        = "allowed"
	OutcomeDenied         = "denied"
	OutcomeEndedInSession = "ended_in_session"
	// OutcomeDeclined is a request a message the person sent with
	// "Decline and send" declined: niwa delivered the message, which ends
	// the session's prompt.
	OutcomeDeclined = "declined"
)

// Outcomes are the outcomes a permission line may carry.
var Outcomes = []string{OutcomeAllowed, OutcomeDenied, OutcomeEndedInSession, OutcomeDeclined}

// Conversation is the bunki.conversation/v1 document.
type Conversation struct {
	Schema string           `json:"schema"`
	Task   ConversationTask `json:"task"`
	Status string           `json:"status"`
	Error  string           `json:"error,omitempty"`
	Items  []Item           `json:"items"`

	// Start is the cursor of the window's first line, a decimal byte
	// offset into the record, and End the cursor where its items stop. The
	// page polls with from=Start and asks for the window before its
	// earliest Start with before=Start. Both are absent when the status
	// isn't ok.
	Start string `json:"start,omitempty"`
	End   string `json:"end,omitempty"`
	// Earlier is set when the record holds lines before Start, which an
	// Earlier messages read shows.
	Earlier bool `json:"earlier,omitempty"`

	// StartTime and EndTime bound the window in time for the permission
	// lines merged into it: from the time of its first line, unbounded at
	// the record's start, to the time of the line at End when the window
	// ends before the record's end, unbounded otherwise. Never sent.
	StartTime string `json:"-"`
	EndTime   string `json:"-"`

	// Card is the permission request bunki holds for the task, which the
	// person answers from the page; absent when it holds none.
	Card *Card `json:"card,omitempty"`

	// Notice is the hand-off notice of a task marked Waiting that has no
	// card; absent otherwise.
	Notice *Notice `json:"notice,omitempty"`
}

// ConversationWindow says which part of a conversation to read. The zero
// value is the latest window. With From, the window starts at the cursor At
// and runs to the record's end; with Before, it's the window that ends at
// At. Limit is the window's size in items, DefaultWindow when it's 0. A
// cursor the reader can't use gives the latest window.
type ConversationWindow struct {
	Limit int
	Mode  WindowMode
	At    int64
}

// WindowMode is how a ConversationWindow's cursor is read.
type WindowMode int

// The window modes.
const (
	WindowLatest WindowMode = iota
	WindowFrom
	WindowBefore
)

// DefaultWindow is how many items a conversation window holds when the page
// names no limit, and MaxWindow the most it may name.
const (
	DefaultWindow = 40
	MaxWindow     = 500
)

// Card is a permission request the task's session raised and bunki holds:
// its id, which an answer carries, the tool it asks to use, the text to show
// (a command for Bash, the file path and new content for Edit, Write and
// NotebookEdit, the call's input as indented JSON otherwise, with invisible
// characters shown as escapes), and when bunki received it. A text past
// 2,000 characters is cut there: Shortened is set and FullText holds the
// whole escaped text. TouchesBunki is set when the text names bunki's own
// data directory.
type Card struct {
	ID           string `json:"id"`
	Tool         string `json:"tool"`
	Text         string `json:"text"`
	Shortened    bool   `json:"shortened"`
	FullText     string `json:"full_text,omitempty"`
	TouchesBunki bool   `json:"touches_bunki"`
	RaisedAt     string `json:"raised_at"`
}

// ConversationTask names the task a conversation belongs to.
type ConversationTask struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Item is one entry in a conversation. A prompt carries Time, Text and
// Request, which is true for the first prompt only. A burst carries Calls and
// Tools, the tool names in order of first use. A closing message and a
// message carry Time and Text. A no_closing item carries only its id and
// kind. A permission line carries Time, Tool, Text (the card's text,
// shortened as it was) and Outcome, one of the Outcome constants. An unknown_command item carries Time
// and Text, the command, slash included.
type Item struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Time    string   `json:"time,omitempty"`
	Text    string   `json:"text,omitempty"`
	Request *bool    `json:"request,omitempty"`
	Calls   int      `json:"calls,omitempty"`
	Tools   []string `json:"tools,omitempty"`
	Tool    string   `json:"tool,omitempty"`
	Outcome string   `json:"outcome,omitempty"`
}

// Steps statuses. None means there's nothing to show: no running workflow,
// or no folder to read. Running means Runs holds what to show. Unreadable
// means the step couldn't be read, and the page shows a fixed sentence.
const (
	StepsNone       = "none"
	StepsRunning    = "running"
	StepsUnreadable = "unreadable"
)

// StepStatuses are the statuses a steps document may have.
var StepStatuses = []string{StepsNone, StepsRunning, StepsUnreadable}

// Steps is the bunki.steps/v1 document: the running root workflows koto
// lists for one task's instance folder, already filtered and ordered. Runs
// is present, and not empty, only with StepsRunning.
type Steps struct {
	Schema string    `json:"schema"`
	TaskID string    `json:"task_id"`
	Status string    `json:"status"`
	Runs   []StepRun `json:"runs,omitempty"`
}

// StepRun is one running workflow: its id, its current state's raw name and
// the time of its last event of any kind, as koto gave them. History is
// every state the workflow entered, oldest first as koto printed them, the
// last being its current state; it's present only when koto's history for
// the workflow is complete and holds together, and its absence means the
// history can't be read.
type StepRun struct {
	ID           string      `json:"id"`
	State        string      `json:"state"`
	LastActivity string      `json:"last_activity"`
	History      []StepEntry `json:"history,omitempty"`
}

// StepEntry is one state a workflow entered and the time koto recorded for
// it, as koto gave them.
type StepEntry struct {
	State     string `json:"state"`
	EnteredAt string `json:"entered_at"`
}
