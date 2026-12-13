package api

import (
	"encoding/json"
	"net/http"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// Requests holds the permission requests the tasks' hooks handed to
// bunki-core. permreq.Table is the real one.
type Requests interface {
	// Card is the request held for task taskID, or nil.
	Card(taskID string) *pagedata.Card
	// ApplyAnswer answers request id of task taskID and reports whether
	// the answer reached the request's hook.
	ApplyAnswer(taskID, id string, allow bool) bool
	// StoodTooLong reports whether the session's last request was held
	// until the standing time ran out and left to the session.
	StoodTooLong(sessionID string) bool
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

// stood is the requests' StoodTooLong, or nil without requests.
func (s *Server) stood() func(sessionID string) bool {
	if s.requests == nil {
		return nil
	}
	return s.requests.StoodTooLong
}

// The answers the page may post.
const (
	answerAllow = "allow"
	answerDeny  = "deny"
)

// reasonEnded is why an answer wasn't applied: the request isn't the
// task's current one any more, or never was.
const reasonEnded = "ended"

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
// answer is 409, the request having ended.
func (s *Server) answerRequest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Answer string `json:"answer"`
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
	if s.requests == nil || !s.requests.ApplyAnswer(task.Entry.ID, r.PathValue("request"), body.Answer == answerAllow) {
		writeStatus(w, http.StatusConflict, AnswerResult{Applied: false, Reason: reasonEnded})
		return
	}
	writeJSON(w, AnswerResult{Applied: true})
}
