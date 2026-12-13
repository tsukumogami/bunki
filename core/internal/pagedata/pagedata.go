// Package pagedata holds the two documents the core serves the page: the task
// list and one task's conversation. Each carries its schema name, so a later
// event stream or remote client can check what it's reading.
package pagedata

import "time"

// Schema names of the two documents.
const (
	TaskListSchema     = "bunki.task-list/v1"
	ConversationSchema = "bunki.conversation/v1"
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

	// Mark is what the task is doing: one of the Mark constants.
	Mark string `json:"mark"`

	// Held is the task's held message; absent when it has none.
	Held *Held `json:"held,omitempty"`

	// CanMessage is false once niwa refused a message to the task with a
	// reason saying it can't take messages any more; MessageReason is that
	// reason word and MessageSentence bunki's sentence for it.
	CanMessage      bool   `json:"can_message"`
	MessageReason   string `json:"message_reason,omitempty"`
	MessageSentence string `json:"message_sentence,omitempty"`
}

// Task marks. Working covers a turn in progress, a permission request or a
// question waiting on a person, and background work after a turn ended. Your
// turn means the turn really ended. Unknown is what any read bunki can't
// trust gives; it's never Working.
const (
	MarkWorking    = "working"
	MarkYourTurn   = "your_turn"
	MarkNotRunning = "not_running"
	MarkUnknown    = "unknown"
)

// Marks are the marks a task entry may carry.
var Marks = []string{MarkWorking, MarkYourTurn, MarkNotRunning, MarkUnknown}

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
)

// Conversation is the bunki.conversation/v1 document.
type Conversation struct {
	Schema string           `json:"schema"`
	Task   ConversationTask `json:"task"`
	Status string           `json:"status"`
	Error  string           `json:"error,omitempty"`
	Items  []Item           `json:"items"`
}

// ConversationTask names the task a conversation belongs to.
type ConversationTask struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Item is one entry in a conversation. A prompt carries Time, Text and
// Request, which is true for the first prompt only. A burst carries Calls and
// Tools, the tool names in order of first use. A closing message carries Time
// and Text. A no_closing item carries only its id and kind.
type Item struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Time    string   `json:"time,omitempty"`
	Text    string   `json:"text,omitempty"`
	Request *bool    `json:"request,omitempty"`
	Calls   int      `json:"calls,omitempty"`
	Tools   []string `json:"tools,omitempty"`
}
