package pagedata

// AgentsSchema names the document that lists the agents a session started.
const AgentsSchema = "bunki.agents/v1"

// The statuses of a list of agents. Reading means the records that say how the
// agents ended are still being read through: the agents are listed with no
// state. None means the session started none. Unreadable means the list can't be
// read, or that the record names agents and none of their files is there.
const (
	AgentsReading    = "reading"
	AgentsRead       = "read"
	AgentsNone       = "none"
	AgentsUnreadable = "unreadable"
)

// AgentsStatuses are the statuses a list of agents may have.
var AgentsStatuses = []string{AgentsReading, AgentsRead, AgentsNone, AgentsUnreadable}

// The states of an agent. Stopped is for one the record says was stopped.
// Unknown means the record doesn't say how it stands.
const (
	AgentWorking  = "working"
	AgentFinished = "finished"
	AgentFailed   = "failed"
	AgentStopped  = "stopped"
	AgentUnknown  = "unknown"
)

// AgentStates are the states an agent may have.
var AgentStates = []string{AgentWorking, AgentFinished, AgentFailed, AgentStopped, AgentUnknown}

// MaxAgents is how many agents a list holds.
const MaxAgents = 200

// Agents is the bunki.agents/v1 document: the agents a session started, each
// after the one that started it. More is how many are left out.
type Agents struct {
	Schema string           `json:"schema"`
	Task   ConversationTask `json:"task"`
	Status string           `json:"status"`
	Agents []AgentFact      `json:"agents,omitempty"`
	More   int              `json:"more,omitempty"`
}

// AgentFact is one agent of a session. Name is what the call that started it
// said it was for, at most 200 characters, or its id when that isn't known, and
// Kind the sort of agent. Parent is the id of the agent that started it, absent
// for one the session started, and may name one that isn't listed. Call is the
// id the page has for the call that started it, absent when that isn't known,
// as it can be while the list is still reading. State is absent while it is. At
// is when it started, and EndedAt when it ended last, absent when that isn't
// known and while it works.
type AgentFact struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind,omitempty"`
	Parent  string `json:"parent,omitempty"`
	Call    string `json:"call,omitempty"`
	State   string `json:"state,omitempty"`
	At      string `json:"at,omitempty"`
	EndedAt string `json:"ended_at,omitempty"`
}

// AgentConversationSchema names the document of one agent's conversation.
const AgentConversationSchema = "bunki.agent/v1"

// KindAsked is a prompt an agent was given, its first or a later one, by whoever
// started it or by another agent. Only an agent's conversation has it, and has no
// KindPrompt.
// The schemas share one list of kinds, so each allows some that it never has.
const KindAsked = "asked"

// AgentConversation is a window of the conversation of one agent of a session.
// Status, Items, Start, End and Earlier are as in a Conversation. Error, for an
// unreadable one, is fixed words.
type AgentConversation struct {
	Schema  string           `json:"schema"`
	Task    ConversationTask `json:"task"`
	Agent   string           `json:"agent"`
	Status  string           `json:"status"`
	Error   string           `json:"error,omitempty"`
	Items   []Item           `json:"items"`
	Start   string           `json:"start,omitempty"`
	End     string           `json:"end,omitempty"`
	Earlier bool             `json:"earlier,omitempty"`
}
