package store

// source is where a fact in the record comes from.
type source string

const (
	// fromNiwa is niwa's listing or its lineage.
	fromNiwa source = "niwa"
	// fromHarness is the agent's own files: a session's status record, its
	// job state and its conversation record.
	fromHarness source = "harness"
	// fromKoto is koto's answers.
	fromKoto source = "koto"
	// fromBunki is what bunki-core itself knows or decided.
	fromBunki source = "bunki"
	// fromItem is for a field each item of a conversation has: it comes from
	// the harness's record for an item with a place in it (TalkItem.At), and
	// from bunki for a line without one.
	fromItem source = "the item's maker"
)

// origin gives fields of one type their origin. Type is the Go type's name
// and Fields are JSON names, so a fact is listed as a window gets it.
type origin struct {
	Type   string
	From   source
	Fields []string
}

// origins lists every field of every value a key can hold, and of every type
// inside one, with the one place its fact comes from. Two sources for one
// fact would let one be shown while the other says something else, so a new
// field gets its origin here before anything fills it. origins_test.go fails
// on a field that's missing, listed twice or gone.
var origins = []origin{
	{"List", fromNiwa, []string{"sessions", "problems"}},
	{"List", fromBunki, []string{"mode", "waiting", "out_of_date", "stale_workspaces", "held_elsewhere", "held_unreadable", "requests_in_terminal", "own_unread"}},
	{"HeldSession", fromBunki, []string{"id", "name", "held", "held_beside"}},
	{"Held", fromBunki, []string{"id", "state", "text", "reason", "sentence", "detail", "may_have_arrived", "declined", "created", "last_attempt", "unsaved"}},
	{"Declined", fromBunki, []string{"tool", "label"}},
	{"Problem", fromNiwa, []string{"subject", "error"}},
	{"OutOfDate", fromBunki, []string{"since", "reason"}},
	{"StaleWorkspace", fromBunki, []string{"root", "since", "reason"}},

	{"Session", fromNiwa, []string{"id", "name", "created", "agent", "workspace_root", "current_name", "dispatch_role", "parent"}},
	// For a session with no process, the mark also rests on niwa's word that
	// it can still be resumed. For one whose process bunki holds, bunki's
	// session manager stands in for the harness's files.
	{"Session", fromHarness, []string{"mark", "wait", "dialog_needs", "closing"}},
	// koto has no mode for some sessions, and then the answer follows niwa's.
	{"Session", fromKoto, []string{"wait_answer", "mode_answer"}},
	{"Session", fromBunki, []string{"can_message", "message_reason", "message_sentence", "held", "held_beside", "card", "question", "notice"}},
	{"Wait", fromHarness, []string{"kind"}},
	{"Wait", fromBunki, []string{"card", "tool"}},
	{"Closing", fromHarness, []string{"time", "text"}},
	{"Card", fromBunki, []string{"id", "tool", "text", "shortened", "full_text", "touches_bunki", "raised_at"}},
	{"Question", fromBunki, []string{"id", "raised_at", "questions", "answer_in_session"}},
	{"QuestionPart", fromBunki, []string{"header", "text", "multiple", "options"}},
	{"QuestionOption", fromBunki, []string{"label", "description", "preview"}},
	{"Notice", fromBunki, []string{"kind", "reason", "attach"}},

	{"Talk", fromHarness, []string{"status", "error", "start", "earlier"}},
	{"Talk", fromBunki, []string{"record", "asked", "sent"}},
	{"Talk", fromNiwa, []string{"unlisted"}},
	{"Talk", fromItem, []string{"items"}},
	{"TalkItem", fromHarness, []string{"at"}},
	{"Item", fromItem, []string{"id", "kind", "time", "text"}},
	{"Item", fromHarness, []string{"request", "calls", "tools", "list", "more"}},
	{"Item", fromBunki, []string{"tool", "outcome", "reason"}},
	{"CallFact", fromBunki, []string{"id"}},
	{"CallFact", fromHarness, []string{"kind", "about", "files", "file_count", "state", "at", "ended_at", "size"}},
	{"Sent", fromBunki, []string{"id", "text", "state", "sentence", "sent_at"}},

	{"Needs", fromKoto, []string{"status", "unread", "family_unread", "needs", "elsewhere", "settled"}},
	{"Elsewhere", fromKoto, []string{"identity", "waiting_on"}},
	{"Addressee", fromKoto, []string{"kind", "name", "id"}},
	{"Needs", fromBunki, []string{"read_failed", "slow"}},
	{"Need", fromKoto, []string{"identity", "need_kind", "text", "shortened", "full_text", "notify_text", "choices", "raised_by", "raised_at", "content"}},
	{"NeedRaiser", fromKoto, []string{"name", "id"}},
	{"NeedContent", fromKoto, []string{"status", "needed", "ask", "context", "problem", "label", "command", "command_withheld", "standing", "options", "waiting"}},
	{"ContentOption", fromKoto, []string{"label", "reason", "description", "rule", "standing"}},
	{"ContentOption", fromBunki, []string{"key", "own_words"}},
	{"ShownText", fromKoto, []string{"text", "shortened", "full_text"}},
	{"Choice", fromKoto, []string{"label", "label_shortened", "label_full_text", "meaning", "meaning_shortened", "meaning_full_text"}},
	{"Choice", fromBunki, []string{"key", "own_words"}},

	{"Raiser", fromKoto, []string{"wait"}},
	{"WaitDoc", fromKoto, []string{"status", "armed", "reason", "wait", "needs", "session"}},
	{"WaitRecord", fromKoto, []string{"recorded_at", "activity_hook", "items", "ended_at"}},
	{"WaitItem", fromKoto, []string{"kind", "met", "note", "ref", "checks", "sessions", "needs", "event", "at", "task"}},
	{"WaitSession", fromKoto, []string{"name", "task"}},
	{"WaitNeed", fromKoto, []string{"identity", "need_kind", "blocking"}},
	{"ModeDoc", fromKoto, []string{"status"}},

	{"Steps", fromKoto, []string{"status", "runs"}},
	{"StepRun", fromKoto, []string{"id", "state", "last_activity", "history"}},
	{"StepEntry", fromKoto, []string{"state", "entered_at"}},

	{"Lineage", fromNiwa, []string{"status"}},
}
