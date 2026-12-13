package api

import (
	"net/http"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/steps"
)

// StepSlots is how many steps reads may start koto at once. A read that
// finds every slot taken gets 503 at once, which the page shows as
// unreadable until its next poll.
const StepSlots = 2

// SetSteps has the server read each task's workflow steps through koto.
func (s *Server) SetSteps(koto steps.Lister) {
	s.koto = koto
}

// taskSteps answers the bunki.steps/v1 document of a listed task: the
// running root workflows koto lists for its instance folder. It's read
// apart from the task list and the conversation, so a slow or missing koto
// never holds those up.
func (s *Server) taskSteps(w http.ResponseWriter, r *http.Request) {
	task, ok := s.findTask(w, r)
	if !ok {
		return
	}
	if s.koto == nil {
		writeJSON(w, pagedata.Steps{Schema: pagedata.StepsSchema, TaskID: task.Entry.ID, Status: pagedata.StepsUnreadable})
		return
	}
	if !take(s.stepSlots) {
		busy(w)
		return
	}
	defer release(s.stepSlots)
	writeJSON(w, steps.Read(r.Context(), s.koto, task.Entry.ID, task.Session.InstancePath))
}
