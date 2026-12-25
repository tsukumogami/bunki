package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/waits"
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

// modeKey is the key of harness session h's mode read. niwa's facts are part of
// it, since the answer goes by them: a listing that gives others has koto asked
// again. A NUL is in neither a HarnessID nor a mode.
func modeKey(h string, niwa waits.NiwaFacts) string {
	key := h + "\x00" + niwa.Mode + "\x00" + strconv.FormatBool(niwa.Activity.Known)
	if niwa.Activity.At != nil {
		key += niwa.Activity.At.UTC().Format(time.RFC3339Nano)
	}
	return key
}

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
	read, ok := s.modeReads.get(s.life, modeKey(h.Arg(), niwa), s.modeJoined, func(ctx context.Context) waits.ModeAnswer {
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
	writeJSON(w, read.answer.ModeDoc)
}
