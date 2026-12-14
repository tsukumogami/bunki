package api

import (
	"context"
	"net/http"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/steps"
)

// StepSlots is how many steps reads may run koto at once, each for its own
// instance folder. A read that would start koto and finds every slot taken
// gets 503 at once, which the page shows as unreadable until its next poll.
// A read that runs no koto, or joins one in flight, takes no slot.
const StepSlots = 2

// stepRead is one shared koto read of an instance folder: every request for
// a task in that folder made while it runs waits for the same answer, which
// is set before done is closed and never after.
type stepRead struct {
	done   chan struct{}
	answer steps.Answer
	// cancel ends the read; stopSteps calls it.
	cancel context.CancelFunc
}

// SetSteps has the server read each task's workflow steps through koto.
func (s *Server) SetSteps(koto steps.Lister) {
	s.koto = koto
}

// taskSteps answers the bunki.steps/v1 document of a listed task: the
// running root workflows koto lists for its instance folder. It's read
// apart from the task list and the conversation, so a slow or missing koto
// never holds those up. A folder's read is shared by every request for it
// made while it runs, each answered with its own task id; a request that
// goes away stops waiting and writes nothing, and the read goes on for the
// others.
func (s *Server) taskSteps(w http.ResponseWriter, r *http.Request) {
	task, ok := s.findTask(w, r)
	if !ok {
		return
	}
	id := task.Entry.ID
	if s.koto == nil {
		writeJSON(w, steps.Answer{Status: pagedata.StepsUnreadable}.Doc(id))
		return
	}
	dir, answer, run := steps.Folder(task.Session.InstancePath)
	if !run {
		writeJSON(w, answer.Doc(id))
		return
	}
	read, ok := s.sharedSteps(dir)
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

// sharedSteps returns the koto read of dir in flight, starting one when
// there's none and a slot is free; false means every slot is taken or
// bunki-core is stopping. The read runs apart from the request that starts
// it, under the server's own context, so a starter whose client goes away
// doesn't end it for the others, and the server stopping cancels it, as
// does stopSteps, which kills koto's process group. It's bounded by
// kotorun.Timeout. Once it's done its slot is
// released and it's cleared before done is closed, so a request arriving
// after that starts a new read.
func (s *Server) sharedSteps(dir kotorun.Dir) (*stepRead, bool) {
	key := dir.Arg()
	s.stepsMu.Lock()
	if read := s.stepReads[key]; read != nil {
		s.stepsMu.Unlock()
		if s.stepJoined != nil {
			s.stepJoined()
		}
		return read, true
	}
	if s.stepsStopping || !take(s.stepSlots) {
		s.stepsMu.Unlock()
		return nil, false
	}
	s.stepsRunning.Add(1)
	ctx := context.Background()
	if s.life != nil {
		ctx = s.life
	}
	ctx, cancel := context.WithTimeout(ctx, kotorun.Timeout)
	read := &stepRead{done: make(chan struct{}), cancel: cancel}
	if s.stepReads == nil {
		s.stepReads = map[string]*stepRead{}
	}
	s.stepReads[key] = read
	s.stepsMu.Unlock()

	go func() {
		defer cancel()
		defer func() {
			// A panic here would stop the server, as net/http recovers
			// only a handler's; every waiter gets unreadable instead.
			if recover() != nil {
				read.answer = steps.Answer{Status: pagedata.StepsUnreadable}
			}
			s.stepsMu.Lock()
			delete(s.stepReads, key)
			release(s.stepSlots)
			s.stepsMu.Unlock()
			close(read.done)
			s.stepsRunning.Done()
		}()
		read.answer = steps.List(ctx, s.koto, dir)
	}()
	return read, true
}

// stopSteps refuses new steps reads, cancels those in flight and waits for
// them to end. kotorun bounds that wait: a cancel kills the read's koto
// process group, kotorun stops waiting for it shortly after, and no read
// outlives kotorun.Timeout in any case. It cancels them itself rather than count on the
// server's context having ended, which it hasn't when the server failed.
// Without the wait a waiter's request, cancelled as the server stops,
// would return at once and bunki-core could exit with koto still being
// killed.
func (s *Server) stopSteps() {
	s.stepsMu.Lock()
	s.stepsStopping = true
	for _, read := range s.stepReads {
		read.cancel()
	}
	s.stepsMu.Unlock()
	s.stepsRunning.Wait()
}
