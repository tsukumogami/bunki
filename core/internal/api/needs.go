package api

import (
	"context"
	"net/http"

	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// NeedsSlots is how many needs reads may run koto at once, each for its own
// anchor. They're counted apart from StepSlots, so needs reads never hold
// up a steps read or the other way round. A read that would start koto and
// finds every slot taken gets 503 at once. A read that runs no koto, or
// joins one in flight, takes no slot.
const NeedsSlots = 2

// SetNeeds has the server read each task's tree's open needs through koto.
func (s *Server) SetNeeds(koto needs.Reader) {
	s.needsKoto = koto
}

// taskNeeds answers the bunki.needs/v1 document of a listed task: the open
// needs waiting on the person in the tree under the task's koto anchor,
// built from the listed task's own harness session id, never from the
// request. It's read apart from the task list, the conversation and the
// steps, so a slow or missing koto holds none of those up. An anchor's read
// is shared by every request for it made while it runs, and nothing is kept
// once it's answered; each request gets its own document, with raisers
// matched against the tasks its own list read found. A request that goes
// away stops waiting and writes nothing, and the read goes on for the
// others.
func (s *Server) taskNeeds(w http.ResponseWriter, r *http.Request) {
	task, listed, ok := s.findIn(w, r, s.recentRead(r.Context()))
	if !ok {
		return
	}
	id := task.Entry.ID
	if s.needsKoto == nil {
		writeJSON(w, needs.Answer{Status: pagedata.NeedsUnreadable}.Doc(id, listed))
		return
	}
	anchor, answer, run := needs.AnchorOf(task)
	if !run {
		writeJSON(w, answer.Doc(id, listed))
		return
	}
	read, ok := s.needReads.get(s.life, anchor.Arg(), s.needJoined, func(ctx context.Context) needs.Answer {
		return needs.Run(ctx, s.needsKoto, anchor)
	})
	if !ok {
		busy(w)
		return
	}
	select {
	case <-read.done:
	case <-r.Context().Done():
		return
	}
	// Only an ok answer names raisers the raiser route may read, and they're
	// recorded before the document is written, so a page that has it can ask
	// for any raiser it shows at once. A failed read records nothing and
	// leaves the names an earlier ok read gave to expire on their own.
	if read.answer.Status == pagedata.NeedsOK {
		s.raisers.record(id, read.answer.Raisers)
	}
	writeJSON(w, read.answer.Doc(id, listed))
}
