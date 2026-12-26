package api

import (
	"context"
	"net/http"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/steps"
	"github.com/tsukumogami/bunki/core/internal/watch"
)

// StepSlots is how many steps reads may run koto at once, each for its own
// instance folder. A read that would start koto and finds every slot taken
// gets 503 at once, which the page shows as unreadable until its next poll.
// A read that runs no koto, or joins one in flight, takes no slot.
const StepSlots = 2

// SetSteps has the server read each task's workflow steps through koto.
func (s *Server) SetSteps(koto steps.Lister) {
	s.stepsKoto = koto
}

// readSteps is the koto read of the steps in dir.
func (s *Server) readSteps(dir kotorun.Dir) func(context.Context) steps.Answer {
	return func(ctx context.Context) steps.Answer { return steps.List(ctx, s.stepsKoto, dir) }
}

// askSteps has the watch loop told of a read of the steps in dir, one of the
// route's own (sharedReads.ask), and is false when no slot is free for it.
func (s *Server) askSteps(life context.Context, dir kotorun.Dir, told func(watch.Read[steps.Answer])) bool {
	return s.stepReads.ask(life, dir.Arg(), 0, s.readSteps(dir), told) != nil
}

// taskSteps answers the bunki.steps/v1 document of a listed task: the
// running root workflows koto lists for its instance folder. It's read
// apart from the task list and the conversation, so a slow or missing koto
// never holds those up. A folder's read is shared by every request for it
// made while it runs, each answered with its own task id; a request that
// goes away stops waiting and writes nothing, and the read goes on for the
// others.
func (s *Server) taskSteps(w http.ResponseWriter, r *http.Request) {
	task, _, ok := s.findListed(w, r)
	if !ok {
		return
	}
	id := task.Entry.ID
	if s.stepsKoto == nil {
		writeJSON(w, steps.Answer{Status: pagedata.StepsUnreadable}.Doc(id))
		return
	}
	dir, answer, run := steps.Folder(task.Session.InstancePath)
	if !run {
		writeJSON(w, answer.Doc(id))
		return
	}
	read, ok := s.stepReads.get(s.life, dir.Arg(), s.stepJoined, s.readSteps(dir))
	if !ok {
		busy(w)
		return
	}
	select {
	case <-read.done:
	case <-r.Context().Done():
		return
	}
	writeJSON(w, read.answer.Doc(id))
}
