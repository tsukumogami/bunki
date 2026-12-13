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
// the time of its last event of any kind, as koto gave them.
type StepRun struct {
	ID           string `json:"id"`
	State        string `json:"state"`
	LastActivity string `json:"last_activity"`
}
