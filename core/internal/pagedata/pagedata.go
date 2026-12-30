// Package pagedata holds the documents the core serves the page: the task
// list, one task's conversation, one task's workflow steps, the open
// needs of the session tree a task tops, and what a stopped session waits
// for. Each but the wait document carries its schema name, so a later event
// stream or remote client can check what it's reading; the wait document is
// told apart by its route and its closed status.
package pagedata

import (
	"encoding/json"
	"time"
)

// Schema names of the documents.
const (
	TaskListSchema     = "bunki.task-list/v1"
	ConversationSchema = "bunki.conversation/v1"
	StepsSchema        = "bunki.steps/v1"
	NeedsSchema        = "bunki.needs/v1"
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

	// HeldElsewhere has one held message of each task that has any and
	// isn't listed or is listed as gone, under the task's last known name.
	HeldElsewhere []HeldTask `json:"held_elsewhere"`

	// HeldBeside are the messages held for the turn's end of tasks, listed
	// or not, that also have one bunki handed back, which is then the one in
	// the task's Held or in HeldElsewhere. It's absent when there's none.
	HeldBeside []HeldTask `json:"held_beside,omitempty"`

	// HeldUnreadable is set when bunki found held-message files it couldn't
	// read. It leaves them as they are.
	HeldUnreadable bool `json:"held_unreadable"`

	// RequestsInTerminal is set when bunki-core couldn't make the plugin its
	// tasks carry or the socket their hook dials, so it starts tasks without
	// the plugin and each task's permission requests stay in its own
	// terminal.
	RequestsInTerminal bool `json:"requests_in_terminal"`

	// OwnUnread is set when bunki couldn't open the sessions it runs itself. It
	// can't tell which ones those are, so until its next start it sends no
	// message and removes no session. Its log says why.
	OwnUnread bool `json:"own_unread,omitempty"`
}

// HeldTask is a held message with the task it's for: its id, and the name
// bunki last kept with the message, or the id when it kept none.
type HeldTask struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Held Held   `json:"held"`
}

// Held is a task's held message as the page shows it. ID names it to the
// route that takes it out, and changes when other text joins a message bunki
// handed back. Text is everything held, the text added during an attempt
// included. A delivered message carries the calls niwa declined; a returned
// one its reason word, bunki's sentence for it and niwa's detail, which
// is left out where refusal.Detail does. MayHaveArrived is set on a returned
// one when the message may have arrived all the same.
type Held struct {
	ID             string     `json:"id"`
	State          string     `json:"state"`
	Text           string     `json:"text"`
	Reason         string     `json:"reason,omitempty"`
	Sentence       string     `json:"sentence,omitempty"`
	Detail         string     `json:"detail,omitempty"`
	MayHaveArrived bool       `json:"may_have_arrived,omitempty"`
	Declined       []Declined `json:"declined"`
	Created        string     `json:"created"`
	LastAttempt    string     `json:"last_attempt,omitempty"`

	// Unsaved is set on a returned message bunki couldn't write to its file: the
	// text is lost once bunki ends.
	Unsaved bool `json:"unsaved,omitempty"`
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

	// DialogNeeds are the koto need identities tagged `[need <identity>]` in
	// the question dialog a task Waiting with kind question stands on, at
	// most 16, each in koto's identity grammar; absent for any other mark
	// or kind of wait, and when the dialog has none.
	DialogNeeds []string `json:"dialog_needs,omitempty"`

	// Held is the task's held message; absent when it has none. With one
	// handed back and another held, it's the one handed back, and the other
	// is in the list's HeldBeside.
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
// card rather than a hand-off notice. Tool is the name of the tool that request
// is for, and nothing else of the request; it's empty when bunki-core holds none,
// and when what it holds is a question of a session it runs itself.
type Wait struct {
	Kind string `json:"kind"`
	Card bool   `json:"card"`
	Tool string `json:"tool,omitempty"`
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
	// KindOmitted stands where the record holds a line too long to read,
	// which may have been anything: a prompt, a text, a call or its result.
	KindOmitted = "omitted"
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
	// OutcomeRefused is a request of a session bunki runs that nobody
	// answered; its line's Reason says why. OutcomeWithdrawn is one the
	// session took back.
	OutcomeRefused   = "refused"
	OutcomeWithdrawn = "withdrawn"
	// OutcomeAnswered is a question the person answered, in part or in full,
	// and OutcomeDismissed one they closed without an answer.
	OutcomeAnswered  = "answered"
	OutcomeDismissed = "dismissed"
)

// Outcomes are the outcomes a permission line may carry.
var Outcomes = []string{OutcomeAllowed, OutcomeDenied, OutcomeEndedInSession, OutcomeDeclined, OutcomeRefused, OutcomeWithdrawn, OutcomeAnswered, OutcomeDismissed}

// Why a request of a session bunki runs was refused, as its line says.
const (
	RefusedNotOpen     = "not_open"     // nobody had the conversation open
	RefusedLeft        = "left"         // the person left the conversation
	RefusedNoAnswer    = "no_answer"    // it was open, and nobody answered
	RefusedInterrupted = "interrupted"  // the session was interrupted
	RefusedStopped     = "stopped"      // the session was stopped or ended
	RefusedBunkiClosed = "bunki_closed" // bunki closed
	RefusedExited      = "exited"       // the session's process exited
	RefusedCannotShow  = "cannot_show"  // bunki couldn't show it
)

// RefusalReasons are the reasons a refused permission line may carry.
var RefusalReasons = []string{RefusedNotOpen, RefusedLeft, RefusedNoAnswer, RefusedInterrupted, RefusedStopped, RefusedBunkiClosed, RefusedExited, RefusedCannotShow}

// Conversation is the bunki.conversation/v1 document.
type Conversation struct {
	Schema string           `json:"schema"`
	Task   ConversationTask `json:"task"`
	Status string           `json:"status"`
	Error  string           `json:"error,omitempty"`
	Items  []Item           `json:"items"`

	// ItemsWithLines is the whole list to show in place of Items once later
	// windows are loaded: Items, with the permission lines of later windows
	// whose call is surely one of this window's, each beside its call. A
	// group of calls is split where such a line stands and calls follow it:
	// its first piece keeps the group's id, and a later piece takes the full
	// id of its first call. Such a line keeps the id it has in the later
	// window, but its text has no "(call not identified)". Absent unless the
	// window ends before another and such a line is there. Items never holds
	// those lines.
	ItemsWithLines []Item `json:"items_with_lines,omitempty"`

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

	// Question is the question bunki holds for the task, which the person
	// answers or closes from the page; absent when it holds none. It may be
	// there beside a Card: each is answered by its own id.
	Question *Question `json:"question,omitempty"`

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
// (a command for Bash, the file path and content for Write, the labelled
// parts of the edit for Edit and NotebookEdit, the call's input as indented
// JSON otherwise, with invisible characters shown as escapes), and when
// bunki received it. A text past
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

// Question is a question the task's session asked the person and bunki holds:
// its id, which an answer carries, when bunki received it, and what it asks.
// An answer names a question and its options by their places in these lists,
// from 0. Every text is the agent's, whole, with invisible characters shown as
// escapes, so it's drawn as text and never sent back as an answer.
// AnswerInSession is set for a question the page shows but can't answer, and
// says why it's left to the session's terminal: one of QuestionReasons.
type Question struct {
	ID              string         `json:"id"`
	RaisedAt        string         `json:"raised_at"`
	Questions       []QuestionPart `json:"questions"`
	AnswerInSession string         `json:"answer_in_session,omitempty"`
}

// Why a question the page shows is answered in the session's terminal: it's
// meant for a record that takes only the person's own answer, or bunki held it
// as long as it holds one and left it to the session.
const (
	QuestionForRecord    = "for_record"
	QuestionStoodTooLong = "stood_too_long"
)

// QuestionReasons are the values AnswerInSession may take.
var QuestionReasons = []string{QuestionForRecord, QuestionStoodTooLong}

// QuestionPart is one of the questions asked together. Header is a short label
// for it and may be empty. The person picks one of the options or types a text
// of their own; when Multiple is set, any number of options and a text.
type QuestionPart struct {
	Header   string           `json:"header"`
	Text     string           `json:"text"`
	Multiple bool             `json:"multiple"`
	Options  []QuestionOption `json:"options"`
}

// QuestionOption is one answer the agent offers. Description says what it
// means and may be empty. Preview is a longer sample of it, such as code.
type QuestionOption struct {
	Label       string `json:"label"`
	Description string `json:"description"`
	Preview     string `json:"preview,omitempty"`
}

// ConversationTask names the task a conversation belongs to.
type ConversationTask struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Item is one entry in a conversation. A prompt carries Time, Text and
// Request, which is true for the first prompt only. A burst carries Calls and
// Tools, the tool names in order of first use, and List, its latest calls in
// order, with More, how many came before those. A closing message and a
// message carry Time and Text. A no_closing item carries only its id and
// kind. A permission line carries Time, Tool, Text (the card's text, or what
// a question asked, shortened as a card's is) and Outcome, one of the Outcome constants, with Reason
// beside a refused one, one of the Refused constants. An unknown_command item
// carries Time and Text, the command, slash included. An omitted item carries
// nothing but its ID, one item for each line left out.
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
	Reason  string   `json:"reason,omitempty"`

	List []CallFact `json:"list,omitempty"`
	More int        `json:"more,omitempty"`

	// Offset is where the record line the item is of starts: a burst's first
	// call, and for a no_closing item the turn's last line that made anything.
	// A permission line has none. The page isn't told it.
	Offset int64 `json:"-"`
}

// The kinds of call.
const (
	CallCommand = "command"
	CallRead    = "read"
	CallChange  = "change"
	CallAgent   = "agent"
	CallOther   = "other"
)

// CallKinds are the kinds a call may have.
var CallKinds = []string{CallCommand, CallRead, CallChange, CallAgent, CallOther}

// The states of a call. Background means it was sent there and no notice of its
// end was read; none is looked for past the end of an earlier part. Denied means
// a person or a rule refused it, and stopped that it was interrupted, or that
// Claude Code called it off itself. Unknown means the record doesn't say how it
// ended.
const (
	CallRunning    = "running"
	CallBackground = "background"
	CallDone       = "done"
	CallFailed     = "failed"
	CallDenied     = "denied"
	CallStopped    = "stopped"
	CallUnknown    = "unknown"
)

// CallStates are the states a call may have.
var CallStates = []string{CallRunning, CallBackground, CallDone, CallFailed, CallDenied, CallStopped, CallUnknown}

// CallFact is what a burst's list tells the page of one tool call: nothing else of
// what the call was given or answered is in it. About, at most 200 characters, says
// what a read or a change was of, or which other tool was used. For a command or an
// agent it can be the description exactly as it was given, or the name of a
// command's program, so a command of one word can be there whole, and so can one its
// description repeats. A permission line, an item of its own, still says what
// its request was about, a command itself included. ID is a hash of the harness's
// id. Files are the files it names, one at most with today's tools, each at most
// 1,024 characters: the path in the session's folder or, when a file isn't clearly
// in it, the name alone. Files and FileCount are absent when they aren't known, as
// a command's are. Size is the result's, in bytes. EndedAt and Size are absent
// while the call is at work or when the record doesn't say. Size is absent for a
// result with no text too.
type CallFact struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	About     string   `json:"about"`
	Files     []string `json:"files,omitempty"`
	FileCount int      `json:"file_count,omitempty"`
	State     string   `json:"state"`
	At        string   `json:"at,omitempty"`
	EndedAt   string   `json:"ended_at,omitempty"`
	Size      int64    `json:"size,omitempty"`
}

// CallTextSchema names the document that says what one call was given and what it
// answered. It's read from the record each time it's asked for and never kept.
const CallTextSchema = "bunki.call/v1"

// Statuses of a call's text. CallTextNoResult is a call the record has no result
// of, CallTextRecordGone a record that's no longer there, CallTextNotInRecord a
// call that isn't in the record, or isn't known of in the open conversation, and
// CallTextUnreadable a read that failed, took too long or couldn't reach far enough
// to tell.
const (
	CallTextOK          = "ok"
	CallTextNoResult    = "no_result"
	CallTextRecordGone  = "record_gone"
	CallTextNotInRecord = "not_in_record"
	CallTextUnreadable  = "unreadable"
)

// CallTextStatuses are the statuses a call's text may have.
var CallTextStatuses = []string{CallTextOK, CallTextNoResult, CallTextRecordGone, CallTextNotInRecord, CallTextUnreadable}

// CallText is the bunki.call/v1 document. Session and Call are bunki's own ids, as
// the conversation has them, and Agent is the agent of the session's whose call it is,
// absent for one of the session's own. Result is there with CallTextOK alone, and
// Input with that and CallTextNoResult. With CallTextUnreadable it may be there, when
// the call was read and a line that could hold its result couldn't be.
type CallText struct {
	Schema  string      `json:"schema"`
	Session string      `json:"session"`
	Agent   string      `json:"agent,omitempty"`
	Call    string      `json:"call"`
	Status  string      `json:"status"`
	Input   *CallInput  `json:"input,omitempty"`
	Result  *CallResult `json:"result,omitempty"`
}

// CallInput is what a call was given, a part for each of its fields, in the order
// they were given. An input of more than 256 KiB holds the first and the last 128
// KiB of all its text.
type CallInput struct {
	Parts []CallPart `json:"parts"`
}

// CallPart is one field of a call's input. Label is the field's name, but "file" for
// the file a call names, and "removed" and "added" for the two texts of each edit;
// "input" labels an input that isn't an object, or has more than 2000 parts and is
// given as its JSON. A name of more than 100 characters is shortened. Tail is the end
// of a text that isn't all there, and LeftOut how many bytes are missing between Text
// and Tail, those of whole parts left out after this one included.
type CallPart struct {
	Label   string `json:"label"`
	Text    string `json:"text"`
	Tail    string `json:"tail,omitempty"`
	LeftOut int64  `json:"left_out"`
}

// CallResult is what a call answered. Head is all of its text, or the first 128 KiB
// of more than 256 KiB, with the last 128 KiB in Tail and the bytes between counted
// in LeftOut. Images counts the images it held, and Others what was neither an image
// nor text; neither is given. RestGone is set when the harness kept the text in a
// file of its own and that can't be read, so that Head is only what the record has of
// it. A command that prints the harness's own words for that sets it too.
type CallResult struct {
	Head     string `json:"head"`
	Tail     string `json:"tail"`
	LeftOut  int64  `json:"left_out"`
	Images   int    `json:"images"`
	Others   int    `json:"others"`
	RestGone bool   `json:"rest_gone"`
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

// Needs statuses. OK means koto read the tree and Needs holds what waits on
// the person, possibly nothing. UpdateKoto means the koto on the search path
// refuses the read's flags and can't read the tree at all, so the page asks
// the person to update it.
// Unreadable means the read failed, and the page says so rather than show
// the tree as having no needs.
const (
	NeedsOK         = "ok"
	NeedsUpdateKoto = "update_koto"
	NeedsUnreadable = "unreadable"
)

// NeedsStatuses are the statuses a needs document may have.
var NeedsStatuses = []string{NeedsOK, NeedsUpdateKoto, NeedsUnreadable}

// The kinds of need koto writes. A need with no kind, or one this version
// doesn't know, is an ask, as koto reads it.
const (
	NeedAsk    = "ask"
	NeedAction = "action"
	NeedCheck  = "check"
	NeedReview = "review"
)

// NeedKinds are the kinds a need may have.
var NeedKinds = []string{NeedAsk, NeedAction, NeedCheck, NeedReview}

// Needs is the bunki.needs/v1 document for one listed task: the open needs
// waiting on the person in the session tree the task tops, as koto reads
// them under the task's anchor. Needs is empty unless Status is NeedsOK.
// Unread is set when koto said some part of the tree couldn't be read, so
// the list may be missing needs. FamilyUnread, only with NeedsOK and left
// out when false, is set when koto's answer named no anchors it covered:
// a koto released before it read an anchor's whole family, which answers
// for the anchor's own tree but leaves out the needs raised under the
// family's later anchors, after the session was continued. Elsewhere, only
// with NeedsOK and left out when empty, names the tree's open questions that
// koto says wait on somebody else, and Settled, likewise, the identities of the
// questions it lists as settled, settled-on-intent among them, which wait on
// nobody. Neither are needs: nothing counts them.
type Needs struct {
	Schema       string      `json:"schema"`
	TaskID       string      `json:"task_id"`
	Status       string      `json:"status"`
	Unread       bool        `json:"unread"`
	FamilyUnread bool        `json:"family_unread,omitempty"`
	Needs        []Need      `json:"needs"`
	Elsewhere    []Elsewhere `json:"elsewhere,omitempty"`
	Settled      []string    `json:"settled,omitempty"`
}

// Elsewhere is one open question that waits on somebody other than the
// person: koto's identity for it and whom it waits on.
type Elsewhere struct {
	Identity  string    `json:"identity"`
	WaitingOn Addressee `json:"waiting_on"`
}

// The kinds of addressee: a session, by its own name or its anchor's, a
// person who isn't the owner, or one this version of bunki can't tell.
const (
	AddresseeSession = "session"
	AddresseePerson  = "person"
	AddresseeUnknown = "unknown"
)

// AddresseeKinds are the kinds an addressee may have.
var AddresseeKinds = []string{AddresseeSession, AddresseePerson, AddresseeUnknown}

// Addressee is whom a question waits on. Name is koto's name for it, left out
// when it can't be shown as it is, and TaskID the listed session's id when the
// name is that session's anchor.
type Addressee struct {
	Kind   string `json:"kind"`
	Name   string `json:"name,omitempty"`
	TaskID string `json:"task_id,omitempty"`
}

// NeedIdentityPattern is koto's grammar for a need's identity, the one
// `koto decisions history` accepts: the raiser's session id (1 to 128
// letters, digits, '.', '_', '~' and '-', not starting with '.'), a slash,
// and the 12-digit decision id. The needs read holds each identity koto
// answers with to it, the dialog tag read keeps only tags that match it,
// and the needs and task-list schemas hold Need.identity and dialog_needs
// to it.
const NeedIdentityPattern = `^[A-Za-z0-9_~-][A-Za-z0-9._~-]{0,127}/[0-9]{12}$`

// Need is one open need: koto's identity for it, its kind, the question's
// text and its choices, the session that raised it and how long ago, in
// seconds. Text, like a card's, has invisible characters shown as escapes
// and is cut at 2,000 characters, with Shortened set and FullText holding
// the whole escaped text. NotifyText is the question as a desktop
// notification may carry it (shown.Notify): what Text would escape removed,
// not escaped, and cut at 100 characters.
type Need struct {
	Identity   string     `json:"identity"`
	NeedKind   string     `json:"need_kind"`
	Text       string     `json:"text"`
	Shortened  bool       `json:"shortened"`
	FullText   string     `json:"full_text,omitempty"`
	NotifyText string     `json:"notify_text"`
	Choices    []Choice   `json:"choices"`
	RaisedBy   NeedRaiser `json:"raised_by"`
	AgeSeconds int        `json:"age_seconds"`
	// Content is what the session that raised the need wrote about it beside
	// the question, read once per need, apart from the needs read.
	Content NeedContent `json:"content"`
}

// The statuses of a need's content. Having none, not having read it yet and
// failing to read it are three different answers.
const (
	// ContentReading: koto hasn't been asked yet, or hasn't answered.
	ContentReading = "reading"
	// ContentNone: koto holds no content for the need.
	ContentNone = "none"
	// ContentRead: the content's fields follow.
	ContentRead = "read"
	// ContentUnreadable: the read failed. It's tried again later.
	ContentUnreadable = "unreadable"
	// ContentNotShown: koto answered with a content this version of bunki
	// can't show whole, so it shows none of it.
	ContentNotShown = "not_shown"
)

// ContentStatuses lists every status a need's content may have.
var ContentStatuses = []string{ContentReading, ContentNone, ContentRead, ContentUnreadable, ContentNotShown}

// NeedContent is what the session that raised a need wrote about it. Only
// status read carries more than the status, and then a text left out is one
// the content doesn't have. Needed is what the need takes from the person in
// a few words, Ask the closing question, Context and Problem the background,
// Label a short name for the need, and Waiting what waits on the answer.
// Command is the command the person may run, one line of printable ASCII, as
// it was written and never cut; CommandWithheld says there was one that
// breaks that and isn't given. Standing says the answer sets a rule that
// outlives the need. Options are the possible answers.
type NeedContent struct {
	Status          string          `json:"status"`
	Needed          *ShownText      `json:"needed,omitempty"`
	Ask             *ShownText      `json:"ask,omitempty"`
	Context         *ShownText      `json:"context,omitempty"`
	Problem         *ShownText      `json:"problem,omitempty"`
	Label           *ShownText      `json:"label,omitempty"`
	Command         string          `json:"command,omitempty"`
	CommandWithheld bool            `json:"command_withheld,omitempty"`
	Standing        bool            `json:"standing,omitempty"`
	Options         []ContentOption `json:"options,omitempty"`
	Waiting         []ShownText     `json:"waiting,omitempty"`
}

// ContentOption is one possible answer: its label, why one would give it,
// what it means, and the rule it sets when Standing says it sets one.
type ContentOption struct {
	Label       ShownText  `json:"label"`
	Reason      *ShownText `json:"reason,omitempty"`
	Description *ShownText `json:"description,omitempty"`
	Rule        *ShownText `json:"rule,omitempty"`
	Standing    bool       `json:"standing,omitempty"`
	// Key, OwnWords and Stored are as in Choice.
	Key      string `json:"key,omitempty"`
	OwnWords bool   `json:"own_words,omitempty"`
	Stored   string `json:"-"`
}

// ShownText is a text from koto as the page shows it, escaped and cut as a
// need's text is: FullText is the whole escaped text, there whenever
// Shortened is true.
type ShownText struct {
	Text      string `json:"text"`
	Shortened bool   `json:"shortened"`
	FullText  string `json:"full_text,omitempty"`
}

// Choice is one of a need's options: its label and the meaning koto gives
// it, each escaped and cut as a need's text is. Key names the option in a
// person's answer from the page; an option without one is shown and can't be
// given there. OwnWords says an option has none because it needs what the person
// would write. Stored is the label as koto keeps it, which an answer gives back;
// the page never gets it.
type Choice struct {
	Label            string `json:"label"`
	LabelShortened   bool   `json:"label_shortened"`
	LabelFullText    string `json:"label_full_text,omitempty"`
	Meaning          string `json:"meaning"`
	MeaningShortened bool   `json:"meaning_shortened"`
	MeaningFullText  string `json:"meaning_full_text,omitempty"`
	Key              string `json:"key,omitempty"`
	OwnWords         bool   `json:"own_words,omitempty"`
	Stored           string `json:"-"`
}

// NeedRaiser names the session that raised a need: koto's name for it and,
// when that name is a listed task's anchor, the task's id.
type NeedRaiser struct {
	Name   string `json:"name"`
	TaskID string `json:"task_id,omitempty"`
}

// WaitSchema names the wait document. Unlike the other documents, it
// carries no schema member: its one required member is Status.
const WaitSchema = "bunki.wait/v1"

// Wait document statuses. OK means koto read the session's wait and the
// document carries what it said. Unconfirmed means a wait is in effect but
// koto never saw the harness's activity hook for the session, so nothing is
// known to end it when the session works. Unreadable means the read failed
// or koto's answer wasn't in shape, and UpdateKoto that the koto on the
// search path has no wait read. NotStopped means bunki-core's own mark for
// the session isn't Your turn or Waiting, and koto wasn't asked.
const (
	WaitOK          = "ok"
	WaitUnconfirmed = "unconfirmed"
	WaitUnreadable  = "unreadable"
	WaitUpdateKoto  = "update_koto"
	WaitNotStopped  = "not_stopped"
)

// WaitStatuses are the statuses a wait document may have.
var WaitStatuses = []string{WaitOK, WaitUnconfirmed, WaitUnreadable, WaitUpdateKoto, WaitNotStopped}

// WaitReasons are the reasons koto gives for a session being armed or not,
// as koto writes them.
var WaitReasons = []string{"koto", "task", "schedule", "watcher", "owner", "none-declared", "no-signal", "all-met"}

// The activity_hook values koto writes for a wait. host is a wait the host
// itself ends (koto's wait set --ended-by-host, from v0.56.1), which a
// reader trusts as it trusts seen: only unseen leaves a wait in effect
// unconfirmed.
const (
	HookSeen   = "seen"
	HookUnseen = "unseen"
	HookHost   = "host"
)

// WaitHooks are the activity_hook values a wait may have.
var WaitHooks = []string{HookSeen, HookUnseen, HookHost}

// MetUnknown is the met of an item koto can't settle, which counts as
// unmet; the others are the booleans true and false.
const MetUnknown = "unknown"

// WaitDoc is the bunki.wait/v1 document for one listed session: what koto's
// wait read says it stopped for. Only a document with Status WaitOK carries
// the other members, and it carries all of them, Wait and Session as null
// when koto gave none (MarshalJSON); every other status is the status
// alone, so no page code can read Armed off an answer that can't tell.
// Every string from koto has passed through core/internal/shown.
type WaitDoc struct {
	Status  string      `json:"status"`
	Armed   *bool       `json:"armed,omitempty"`
	Reason  string      `json:"reason,omitempty"`
	Wait    *WaitRecord `json:"wait,omitempty"`
	Needs   []WaitNeed  `json:"needs,omitempty"`
	Session *string     `json:"session,omitempty"`
}

// waitOK is a WaitDoc with Status WaitOK as it's sent: every member, the
// nullable ones as null.
type waitOK struct {
	Status  string      `json:"status"`
	Armed   bool        `json:"armed"`
	Reason  string      `json:"reason"`
	Wait    *WaitRecord `json:"wait"`
	Needs   []WaitNeed  `json:"needs"`
	Session *string     `json:"session"`
}

// MarshalJSON writes an ok document with every member and any other with
// its status alone.
func (d WaitDoc) MarshalJSON() ([]byte, error) {
	if d.Status != WaitOK {
		return json.Marshal(struct {
			Status string `json:"status"`
		}{d.Status})
	}
	needs := d.Needs
	if needs == nil {
		needs = []WaitNeed{}
	}
	armed := d.Armed != nil && *d.Armed
	return json.Marshal(waitOK{Status: d.Status, Armed: armed, Reason: d.Reason, Wait: d.Wait, Needs: needs, Session: d.Session})
}

// ModeSchema names the mode document. Like the wait document, it carries no
// schema member: Status is its one member.
const ModeSchema = "bunki.mode/v1"

// Mode document statuses. Interactive means koto counts the session as
// interactive, so a stop with nothing armed is the person's turn;
// NotInteractive means it doesn't, or that koto holds no mode for the session
// and niwa says it runs unattended, so such a stop is a fault. Unreadable
// means the read failed, koto's answer wasn't in shape, or the koto on the
// search path has no mode read: unlike the wait read there's no update_koto,
// since a missing mode read can't tell either way. NotAsked means
// bunki-core's own mark for the session isn't Your turn, so it's working or
// held by the harness, and koto wasn't asked.
const (
	ModeInteractive    = "interactive"
	ModeNotInteractive = "not_interactive"
	ModeUnreadable     = "unreadable"
	ModeNotAsked       = "not_asked"
)

// ModeStatuses are the statuses a mode document may have.
var ModeStatuses = []string{ModeInteractive, ModeNotInteractive, ModeUnreadable, ModeNotAsked}

// ModeDoc is the bunki.mode/v1 document for one listed session: whether
// koto counts it as interactive. koto's because is never passed on.
type ModeDoc struct {
	Status string `json:"status"`
}

// WaitRecord is the wait koto holds for the session, in effect or ended:
// when koto recorded it, whether koto saw the harness's activity hook, its
// items in koto's order, and when it ended (nil while in effect).
type WaitRecord struct {
	RecordedAt   string     `json:"recorded_at"`
	ActivityHook string     `json:"activity_hook"`
	Items        []WaitItem `json:"items"`
	EndedAt      *string    `json:"ended_at"`
}

// WaitItem is one thing a wait waits for: its kind as koto gave it, whether
// koto says it's met (true, false or MetUnknown), koto's note on that when
// it gave one, and the fields that name its target for the kinds bunki
// knows. An item of a kind bunki doesn't know keeps only its kind and met.
type WaitItem struct {
	Kind     string        `json:"kind"`
	Met      any           `json:"met"`
	Note     string        `json:"note,omitempty"`
	Ref      *string       `json:"ref,omitempty"`
	Checks   []string      `json:"checks,omitempty"`
	Sessions []WaitSession `json:"sessions,omitempty"`
	Needs    []string      `json:"needs,omitempty"`
	Event    *string       `json:"event,omitempty"`
	At       *string       `json:"at,omitempty"`
	Task     *string       `json:"task,omitempty"`
}

// WaitSession is one session a session item waits on: koto's name for it
// and, when that name is a listed task's anchor, the task's id.
type WaitSession struct {
	Name string `json:"name"`
	Task string `json:"task,omitempty"`
}

// WaitNeed is one open need the session raised, and whether the wait in
// effect names it, so it holds the session up.
type WaitNeed struct {
	Identity string `json:"identity"`
	NeedKind string `json:"need_kind"`
	Blocking bool   `json:"blocking"`
}

// NeedAnswerSchema is the "schema" value of whether a need can be answered from
// the page, and NeedAnsweredSchema that of what came of an answer.
const (
	NeedAnswerSchema   = "bunki.need-answer/v1"
	NeedAnsweredSchema = "bunki.need-answered/v1"
)

// NeedAnswer says whether bunki can hand koto a person's answer to one need.
// Buttons is all it says: why not isn't told, since the reason would be about
// the asking session's settings. A look that couldn't find out has no document: it
// answers 503.
type NeedAnswer struct {
	Schema  string `json:"schema"`
	Buttons bool   `json:"buttons"`
}

// What came of an answer. Only recorded says that this press's answer stands.
const (
	// AnswerRecorded: koto recorded this press's answer.
	AnswerRecorded = "recorded"
	// AnswerNotRecorded: this press recorded nothing. Reason says why.
	AnswerNotRecorded = "not_recorded"
	// AnswerAnswered: the need was no longer open before anything was sent, so
	// nothing was.
	AnswerAnswered = "answered"
	// AnswerNotKnown: koto was given the answer and nothing says whether it
	// recorded it, or koto says it applied the answer and the need doesn't show it.
	AnswerNotKnown = "not_known"
)

// AnswerResults lists every result a press may have.
var AnswerResults = []string{AnswerRecorded, AnswerNotRecorded, AnswerAnswered, AnswerNotKnown}

// Why an answer wasn't recorded.
const (
	// AnswerNotChecked: bunki couldn't read whether the need is still open, or
	// where the asking session runs, so it sent nothing.
	AnswerNotChecked = "not_checked"
	// AnswerUpdateKoto: this koto would take the answer without checking that
	// the asking session runs here, so nothing was sent.
	AnswerUpdateKoto = "update_koto"
	// AnswerPassedOn: the need waits on somebody other than the owner now, so
	// nothing was sent.
	AnswerPassedOn = "passed_on"
	// AnswerSettings: the asking session's settings can't be used any more, so
	// nothing was sent.
	AnswerSettings = "settings"
	// AnswerElsewhere: the asking session lives on another machine (Machine).
	AnswerElsewhere = "elsewhere"
	// AnswerStoreMismatch: the asking session belongs to another store than the
	// one its instance's settings name, and koto refused the answer for it. koto
	// doesn't refuse every such session: one opened on the local store is answered.
	AnswerStoreMismatch = "store_mismatch"
	// AnswerUploadOwed: something koto recorded earlier has to be uploaded
	// first. Command is what koto says to run.
	AnswerUploadOwed = "upload_owed"
	// AnswerUnreachable, AnswerTimeout and AnswerThrottled: koto couldn't read
	// where the session is kept, for now.
	AnswerUnreachable = "unreachable"
	AnswerTimeout     = "timeout"
	AnswerThrottled   = "throttled"
	// AnswerDenied: the store refused this machine.
	AnswerDenied = "denied"
	// AnswerUnreadable: koto couldn't make out where the session is kept, for a
	// reason that trying again doesn't change or bunki doesn't know.
	AnswerUnreadable = "unreadable"
	// AnswerCopiedHome: this machine's koto folder is a copy of another's.
	// Command is what koto says to run.
	AnswerCopiedHome = "copied_home"
	// AnswerOther: another answer stands, and AnswerClosed: the need was closed
	// without one.
	AnswerOther  = "other_answer"
	AnswerClosed = "closed"
	// AnswerNotTaken: koto takes no answer to the need any more, and the need
	// read again doesn't show why.
	AnswerNotTaken = "not_taken"
	// AnswerRefused: koto refused the answer for any other reason, a conflict
	// between two copies of the session among them, or couldn't be started.
	AnswerRefused = "refused"
)

// AnswerReasons lists every reason a press may carry.
var AnswerReasons = []string{
	AnswerNotChecked, AnswerUpdateKoto, AnswerPassedOn, AnswerSettings, AnswerElsewhere, AnswerStoreMismatch,
	AnswerUploadOwed, AnswerUnreachable, AnswerTimeout, AnswerThrottled, AnswerDenied, AnswerUnreadable,
	AnswerCopiedHome, AnswerOther, AnswerClosed, AnswerNotTaken, AnswerRefused,
}

// NeedAnswered is what came of one press. TryAgain says the same press may be
// made again. Answer is what stands on the need, when koto said. Machine is the
// name koto gave of the machine to answer on, and Command a command of koto's
// for the person to run; bunki never runs it. NotUploaded says the recorded
// answer is on this machine alone until it's pushed, by Command when there is
// one. UploadUnknown says that bunki knows of the recorded answer only from the
// need read again, so nothing says whether it was uploaded.
type NeedAnswered struct {
	Schema      string     `json:"schema"`
	Result      string     `json:"result"`
	Reason      string     `json:"reason,omitempty"`
	TryAgain    bool       `json:"try_again,omitempty"`
	Answer      *ShownText `json:"answer,omitempty"`
	Machine     string     `json:"machine,omitempty"`
	Command     string     `json:"command,omitempty"`
	NotUploaded bool       `json:"not_uploaded,omitempty"`

	UploadUnknown bool `json:"upload_unknown,omitempty"`
}
