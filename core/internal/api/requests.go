package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// Holder holds permission requests and questions until something answers or
// ends them. Requests and Hosted are the two, each for sessions of its own.
//
// Each has an ApplyAnswer and an AnswerQuestion, and the page is told
// applied: true when they give "". From Requests that means the hook took the
// answer. From Hosted it means the reply is queued to the session's process,
// not that the process has read it. They aren't declared here because only
// Hosted's take a context: its answers can be stuck behind a process.
type Holder interface {
	// Card is the request held for task taskID, or nil.
	Card(taskID string) *pagedata.Card
	// Question is the question shown for task taskID, or nil.
	Question(taskID string) *pagedata.Question
	// Lines are the lines of task taskID's ended requests, oldest first,
	// as conversation items of kind permission.
	Lines(taskID string) []pagedata.Item
	// Changes counts the changes to what the holder shows since it started
	// (GET /api/changes).
	Changes() uint64
}

// Requests holds the requests the tasks' hooks handed to bunki-core, those of
// the sessions niwa runs. permreq.Table is the real one.
type Requests interface {
	Holder
	// ApplyAnswer answers request id of task taskID and gives "" when the
	// answer reached what waits for it, or why it didn't:
	// permreq.AnswerEnded when the request isn't one of the task's that can
	// be answered now, permreq.AnswerNotShown when it allows a
	// shortened request and shown isn't the digest of the whole text
	// (permreq.ShownDigest), permreq.AnswerNotChosen when it allows a
	// question, and permreq.AnswerNotDelivered when the write to the hook
	// failed.
	ApplyAnswer(taskID, id string, allow bool, shown string) string
	// AnswerQuestion answers question id of task taskID with the person's
	// picks, and gives what ApplyAnswer does, or permreq.AnswerNotChosen
	// when the picks aren't an answer to it. ApplyAnswer's deny closes a
	// question.
	AnswerQuestion(taskID, id string, picks []permreq.Pick) string
	// Viewed notes that a page that draws questions read the open
	// conversation of task taskID, whose session is sessionID. A question is
	// held only while one does.
	Viewed(taskID, sessionID string)
	// HandOff is why the session's last request was left to the session,
	// "stood_too_long" or "not_delivered", or "".
	HandOff(sessionID string) string
	// Asked says of each of Lines' lines, by its id, what its request asked
	// and when.
	Asked(taskID string) map[string]permreq.Asked
	// Pending is the id of the request held for task taskID, or "".
	Pending(taskID string) string
	// Decline ends request id of task taskID as declined by a message
	// niwa delivered, closing its hook's connection unanswered, and
	// reports whether it changed anything.
	Decline(taskID, id string) bool
}

// Hosted holds the requests of the sessions whose process bunki runs itself.
// permreq.Hosted is the real one.
type Hosted interface {
	Holder
	// ApplyAnswer and AnswerQuestion do what Requests' do, but for
	// permreq.AnswerNotDelivered. They give permreq.AnswerNotKnown when ctx
	// ends, or permreq.HandWait passes, before they can tell whether the
	// reply was queued. The answer counts all the same.
	ApplyAnswer(ctx context.Context, taskID, id string, allow bool, shown string) string
	AnswerQuestion(ctx context.Context, taskID, id string, picks []permreq.Pick) string
	// Owns reports whether taskID is one of those sessions. Its requests are
	// then held here and never in Requests.
	Owns(taskID string) bool
	// Viewed takes a window's word that it has a session's conversation open,
	// in place of any other, or no longer has. The holder goes by it to tell
	// that the person left. Nothing has checked the word: the holder leaves out
	// one that names no session of its own with that session's workspace, and
	// one older than the window's last.
	Viewed(permreq.View)
	// Spelled tells the holder how the session list writes the root of a
	// session's workspace, which is how the page's words write it. It ignores a
	// session it doesn't have.
	Spelled(taskID, workspace string)
}

// SetRequests has the server show the requests r holds as cards and apply
// the page's answers to them.
func (s *Server) SetRequests(r Requests) {
	s.requests = r
}

// SetHosted has the server do the same with the requests h holds, for the
// sessions h owns. Set it before the server is shared.
func (s *Server) SetHosted(h Hosted) {
	s.hosted = h
}

// spelled tells Hosted how a listing writes the workspaces of ts, before the page
// can have read them there.
func (s *Server) spelled(ts []tasks.Task) {
	if s.hosted == nil {
		return
	}
	for _, t := range ts {
		s.hosted.Spelled(t.Entry.ID, t.Entry.WorkspaceRoot)
	}
}

// holder is what holds task taskID's requests, nil when nothing does, and
// whether that's Hosted, bunki running the session itself. A caller asks once:
// a session can come to Hosted, or go, between two asks.
func (s *Server) holder(taskID string) (h Holder, owned bool) {
	if s.RunsItself(taskID) {
		return s.hosted, true
	}
	if s.requests == nil {
		return nil, false
	}
	return s.requests, false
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

// The answers the page may post.
const (
	answerAllow = "allow"
	answerDeny  = "deny"
	// answerChoose answers a question with picks.
	answerChoose = "choose"
)

// Limits on an answer's body.
const (
	// maxAnswerBody bounds an allow or a deny, and maxChooseBody an answer
	// to a question.
	maxAnswerBody = 1 << 10
	maxChooseBody = 64 << 10
	// maxTyped is how many characters a typed text may have.
	maxTyped = 2000
)

// posted is an answer as the page posts it. A pick names a question and its
// options by their places in the document's question, from 0. The places are
// pointers so that a missing or null one is refused, not read as the first.
type posted struct {
	Answer string `json:"answer"`
	Shown  string `json:"shown_sha256"`
	Picks  []struct {
		Question *int   `json:"question"`
		Options  []*int `json:"options"`
		Text     string `json:"text"`
	} `json:"picks"`
}

// readAnswer reads a posted answer, and reports false for one that isn't in
// shape or passes a limit.
func readAnswer(w http.ResponseWriter, r *http.Request) (posted, bool) {
	var body posted
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxChooseBody))
	if dec.Decode(&body) != nil {
		return posted{}, false
	}
	switch body.Answer {
	case answerAllow, answerDeny:
		return body, dec.InputOffset() <= maxAnswerBody && body.Picks == nil
	case answerChoose:
		for _, p := range body.Picks {
			if p.Question == nil || slices.Contains(p.Options, nil) || utf8.RuneCountInString(p.Text) > maxTyped {
				return posted{}, false
			}
		}
		return body, true
	}
	return posted{}, false
}

// AnswerResult is the answer to a posted answer.
type AnswerResult struct {
	Applied bool   `json:"applied"`
	Reason  string `json:"reason,omitempty"`
}

// answerRequest applies the person's Allow once or Deny to request
// {request} of task {id}, as the page posted it. It's the one place in
// bunki-core that answers a request, which readonlycheck holds to. The
// answer goes to what holds the task's requests, which for a session niwa runs
// has to be a listed one, and is applied only when the request is one of that
// task's still waiting; otherwise nothing is applied and the answer is 409 ended,
// though a request only marked ended can become answerable again
// (permreq.Table's Observe). For a session niwa runs, an answer whose write to the hook failed is 409 too, with reason
// not_delivered: the request may still stand in the session, and the task gets a
// hand-off notice while the session waits. An allow for a
// shortened request carries shown_sha256, the digest of the text the page
// showed when the person clicked; one that isn't the whole text's digest
// is 409 not_shown and the request keeps waiting. A deny needs none.
//
// A question is answered with choose and the person's picks, and closed with a
// deny. Picks that aren't an answer to it, and an allow, are 409 not_chosen and
// the question keeps waiting.
//
// An answer to a session bunki runs is 202 with reason not_known, and no
// applied, while bunki can't tell whether it was queued.
func (s *Server) answerRequest(w http.ResponseWriter, r *http.Request) {
	body, ok := readAnswer(w, r)
	if !ok {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	// The holder of bunki's own sessions is asked before niwa's listing, so an
	// answer to one of them never waits for niwa.
	taskID := r.PathValue("id")
	h, owned := s.holder(taskID)
	if !owned {
		task, ok := s.findToAct(w, r)
		if !ok {
			return
		}
		taskID = task.Entry.ID
	}
	if h == nil {
		writeStatus(w, http.StatusConflict, AnswerResult{Applied: false, Reason: permreq.AnswerEnded})
		return
	}
	var why string
	if id := r.PathValue("request"); body.Answer == answerChoose {
		var picks []permreq.Pick
		for _, p := range body.Picks {
			pick := permreq.Pick{Question: *p.Question, Text: p.Text}
			for _, o := range p.Options {
				pick.Options = append(pick.Options, *o)
			}
			picks = append(picks, pick)
		}
		if owned {
			why = s.hosted.AnswerQuestion(r.Context(), taskID, id, picks)
		} else {
			why = s.requests.AnswerQuestion(taskID, id, picks)
		}
	} else if owned {
		why = s.hosted.ApplyAnswer(r.Context(), taskID, id, body.Answer == answerAllow, body.Shown)
	} else {
		why = s.requests.ApplyAnswer(taskID, id, body.Answer == answerAllow, body.Shown)
	}
	switch why {
	case "":
	case permreq.AnswerNotKnown:
		writeStatus(w, http.StatusAccepted, map[string]string{"reason": why})
		return
	case permreq.AnswerEnded, permreq.AnswerNotDelivered, permreq.AnswerNotShown, permreq.AnswerNotChosen:
		writeStatus(w, http.StatusConflict, AnswerResult{Applied: false, Reason: why})
		return
	default:
		// An outcome the table doesn't name isn't passed off as ended.
		writeStatus(w, http.StatusInternalServerError, map[string]string{"reason": "unknown-outcome"})
		return
	}
	writeJSON(w, AnswerResult{Applied: true})
}
