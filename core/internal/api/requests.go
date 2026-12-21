package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// Requests holds the permission requests the tasks' hooks handed to
// bunki-core. permreq.Table is the real one.
type Requests interface {
	// Card is the request held for task taskID, or nil.
	Card(taskID string) *pagedata.Card
	// ApplyAnswer answers request id of task taskID and gives "" when the
	// answer reached the request's hook, or why it didn't:
	// permreq.AnswerEnded when the request isn't the task's current one or
	// has ended in the session, permreq.AnswerNotShown when it allows a
	// shortened request and shown isn't the digest of the whole text
	// (permreq.ShownDigest), permreq.AnswerNotDelivered when the write to
	// the hook failed.
	ApplyAnswer(taskID, id string, allow bool, shown string) string
	// HandOff is why the session's last request was left to the session,
	// "stood_too_long" or "not_delivered", or "".
	HandOff(sessionID string) string
	// Lines are the lines of task taskID's ended requests, oldest first,
	// as conversation items of kind permission.
	Lines(taskID string) []pagedata.Item
	// Pending is the id of the request held for task taskID, or "".
	Pending(taskID string) string
	// Decline ends request id of task taskID as declined by a message
	// niwa delivered, closing its hook's connection unanswered, and
	// reports whether it changed anything.
	Decline(taskID, id string) bool
	// Changes counts the changes to the set of held requests since the
	// table started (GET /api/changes).
	Changes() uint64
}

// SetRequests has the server show the requests r holds as cards and apply
// the page's answers to them.
func (s *Server) SetRequests(r Requests) {
	s.requests = r
}

// SetRequestsInTerminal has the task list say that bunki-core can't receive
// permission requests, its plugin or its hook socket not made, so each
// task's requests stay in its own terminal. Set it before the server is
// shared.
func (s *Server) SetRequestsInTerminal() {
	s.requestsInTerminal = true
}

// handOff is the requests' HandOff, or nil without requests.
func (s *Server) handOff() func(sessionID string) string {
	if s.requests == nil {
		return nil
	}
	return s.requests.HandOff
}

// mergeLines puts each permission line among items after the item it
// follows: before the first item with a later time, and otherwise before a
// closing "no closing message yet" item, or at the end.
func mergeLines(items, lines []pagedata.Item) []pagedata.Item {
	if len(lines) == 0 {
		return items
	}
	out := make([]pagedata.Item, 0, len(items)+len(lines))
	li := 0
	for _, it := range items {
		if at, ok := itemTime(it); ok {
			for li < len(lines) {
				lt, _ := itemTime(lines[li])
				if !lt.Before(at) {
					break
				}
				out = append(out, lines[li])
				li++
			}
		}
		if it.Kind == pagedata.KindNoClosing {
			out = append(out, lines[li:]...)
			li = len(lines)
		}
		out = append(out, it)
	}
	return append(out, lines[li:]...)
}

// linesWithin keeps the permission lines inside a conversation window's
// time range: from start, when it's set, to before end, when it's set. A
// line with no time that parses goes with the latest window, whose range
// has no end. Each line so shows in exactly one window.
func linesWithin(lines []pagedata.Item, start, end string) []pagedata.Item {
	if start == "" && end == "" {
		return lines
	}
	from, hasFrom := itemTime(pagedata.Item{Time: start})
	to, hasTo := itemTime(pagedata.Item{Time: end})
	var out []pagedata.Item
	for _, l := range lines {
		at, ok := itemTime(l)
		switch {
		case !ok:
			if hasTo {
				continue
			}
		case hasFrom && at.Before(from), hasTo && !at.Before(to):
			continue
		}
		out = append(out, l)
	}
	return out
}

// itemTime is an item's time, when it has one that parses.
func itemTime(it pagedata.Item) (time.Time, bool) {
	if it.Time == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, it.Time)
	return t, err == nil
}

// The answers the page may post.
const (
	answerAllow = "allow"
	answerDeny  = "deny"
)

// maxAnswerBody bounds an answer's body.
const maxAnswerBody = 1 << 10

// AnswerResult is the answer to a posted answer.
type AnswerResult struct {
	Applied bool   `json:"applied"`
	Reason  string `json:"reason,omitempty"`
}

// answerRequest applies the person's Allow once or Deny to request
// {request} of task {id}, as the page posted it. It's the one place in
// bunki-core that answers a request, which readonlycheck holds to. The
// answer is applied only when the request is the listed task's current one
// and its hook is still waiting; otherwise nothing is applied and the
// answer is 409, the request having ended. An answer whose write to the
// hook failed is 409 too, with reason not_delivered: the request stands in
// the session and the task gets a hand-off notice. An allow for a
// shortened request carries shown_sha256, the digest of the text the page
// showed when the person clicked; one that isn't the whole text's digest
// is 409 not_shown and the request keeps waiting. A deny needs none.
func (s *Server) answerRequest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Answer string `json:"answer"`
		Shown  string `json:"shown_sha256"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAnswerBody)).Decode(&body); err != nil ||
		(body.Answer != answerAllow && body.Answer != answerDeny) {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	task, ok := s.findTask(w, r)
	if !ok {
		return
	}
	if s.requests == nil {
		writeStatus(w, http.StatusConflict, AnswerResult{Applied: false, Reason: permreq.AnswerEnded})
		return
	}
	switch why := s.requests.ApplyAnswer(task.Entry.ID, r.PathValue("request"), body.Answer == answerAllow, body.Shown); why {
	case "":
	case permreq.AnswerEnded, permreq.AnswerNotDelivered, permreq.AnswerNotShown:
		writeStatus(w, http.StatusConflict, AnswerResult{Applied: false, Reason: why})
		return
	default:
		// An outcome the table doesn't name isn't passed off as ended.
		writeStatus(w, http.StatusInternalServerError, map[string]string{"reason": "unknown-outcome"})
		return
	}
	writeJSON(w, AnswerResult{Applied: true})
}
