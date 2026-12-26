package api

import (
	"context"
	"net/http"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/waits"
	"github.com/tsukumogami/bunki/core/internal/watch"
)

// ModeSlots is how many mode reads may run koto at once, each for its own
// harness session. They're counted apart from WaitSlots, NeedsSlots and
// StepSlots, so a page asking many modes holds up none of those reads. A
// read that would start koto and finds both slots taken gets 503 at once.
// A read that runs no koto, or joins one in flight, takes no slot.
const ModeSlots = 2

// SetModes has the server read a stopped session's mode through koto.
func (s *Server) SetModes(koto waits.ModeReader) {
	s.modesKoto = koto
}

// Leases is k for the presence loop, with the watch loop told of each renewal,
// so that bunki's own lease doesn't have it read a mode again every 40 seconds.
func (s *Server) Leases(k watch.Leaser) watch.Leaser { return s.watch.Leases(k) }

// taskMode answers the bunki.mode/v1 document of a listed task: whether
// koto counts the session as interactive, read by the listed task's own
// harness session id, never one from the request. When koto holds no mode for
// the session, the mode and activity in niwa's listing decide (see
// waits.ReadMode). Only a session bunki-core
// marks Your turn is read, since that's a stop with no harness hold; a
// Working session, one the harness holds on a person, and any other
// answers not_asked without koto. Reads are shared and bounded as wait
// reads are, in their own slots.
func (s *Server) taskMode(w http.ResponseWriter, r *http.Request) {
	task, _, ok := s.findListed(w, r)
	if !ok {
		return
	}
	if s.markOf(task) != pagedata.MarkYourTurn {
		writeJSON(w, pagedata.ModeDoc{Status: pagedata.ModeNotAsked})
		return
	}
	h, run := waits.HarnessOf(task)
	if s.modesKoto == nil || !run {
		writeJSON(w, pagedata.ModeDoc{Status: pagedata.ModeUnreadable})
		return
	}
	niwa := waits.NiwaFacts{Mode: task.Session.NiwaMode, Activity: task.Session.Activity}
	now := s.now()
	read, ok := s.modeReads.get(s.life, h.Arg(), s.modeJoined, func(ctx context.Context) pagedata.ModeDoc {
		return waits.ReadMode(ctx, s.modesKoto, h, niwa, now)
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
	writeJSON(w, read.answer)
}
