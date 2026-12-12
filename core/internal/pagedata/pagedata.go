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

// TaskList is the bunki.task-list/v1 document.
type TaskList struct {
	Schema   string      `json:"schema"`
	Mode     string      `json:"mode"`
	Problems []Problem   `json:"problems"`
	Tasks    []TaskEntry `json:"tasks"`
}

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
