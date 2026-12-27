package api

import (
	"context"
	"net/http"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/waits"
	"github.com/tsukumogami/bunki/core/internal/watch"
)

// WaitSlots is how many wait reads may run koto at once, each for its own
// harness session or its own raiser under a top: harness and by-name reads
// share them. They're counted apart from StepSlots and NeedsSlots, so
// none of the three holds up another. A read that would start koto and
// finds every slot taken gets 503 at once. A read that runs no koto, or
// joins one in flight, takes no slot. The watch loop's own wait reads take
// from the same slots, as its mode reads do from ModeSlots.
const WaitSlots = 4

// SetWaits has the server read each stopped session's wait through koto.
func (s *Server) SetWaits(koto waits.Reader) {
	s.waitsKoto = koto
}

// WatchKoto has the watch loop read the waits and modes of the sessions windows
// show, through the readers SetWaits and SetModes gave and in the slots of the
// page's routes, and the needs of their trees and the steps of the open ones in
// those routes' own reads. What a need says is the needs route's too: the loop is
// told of each content as it's read, and starts no read of one. home is the home
// folder koto gets, and search the folders it's looked for in. Call it after
// SetWaits, SetModes, SetNeeds and SetSteps: it takes the readers as they are then.
// No window's word of what it shows reaches the loop yet, so it reads nothing.
func (s *Server) WatchKoto(home string, search []string) {
	k := watch.Koto{
		Home: home, Search: search,
		Waits: s.waitsKoto, Modes: s.modesKoto,
		WaitSlots: s.waitReads.slots, ModeSlots: s.modeReads.slots,
	}
	if s.needsKoto != nil {
		k.Needs, k.Content = s.askNeeds, s.contents.of
		s.contents.changed = s.watch.ContentChanged
	}
	if s.stepsKoto != nil {
		k.Steps = s.askSteps
	}
	s.watch.SetKoto(k)
}

// taskWait answers the bunki.wait/v1 document of a listed task: what koto
// says the session stopped for, read by the listed task's own harness
// session id, never one from the request. Only a session bunki-core marks
// stopped (Your turn or Waiting) is read; any other answers not_stopped
// without koto. A harness session's read is shared by every request for it
// made while it runs, and nothing is kept once it's answered; each request
// gets its own document, with each session a wait names matched against the
// tasks its own list read found. A request that goes away stops waiting and
// writes nothing, and the read goes on for the others.
func (s *Server) taskWait(w http.ResponseWriter, r *http.Request) {
	task, listed, ok := s.findListed(w, r)
	if !ok {
		return
	}
	if !waits.Stopped(s.markOf(task)) {
		writeJSON(w, pagedata.WaitDoc{Status: pagedata.WaitNotStopped})
		return
	}
	h, run := waits.HarnessOf(task)
	if s.waitsKoto == nil || !run {
		writeJSON(w, pagedata.WaitDoc{Status: pagedata.WaitUnreadable})
		return
	}
	read, ok := s.waitReads.get(s.life, h.Arg(), s.waitJoined, func(ctx context.Context) waits.Answer {
		return waits.Run(ctx, s.waitsKoto, h)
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
	writeJSON(w, read.answer.Doc(listed))
}

// raiserWait answers the bunki.wait/v1 document of a need's raiser, read by
// the koto name the tree's own needs answer gave: {id} is the top whose
// needs read named it, and {name} must equal a name recorded under that top
// in the last RaiserTTL (raisers.go), or it's 404 and koto isn't run. koto
// gets the stored SessionName, never the request's string, so a page can
// read only the raisers its trees' needs answers named. The raiser itself
// may be listed or not, stopped or not, so there's no stopped check: a
// Working raiser is read too, as the page needs to know it isn't holding up
// on the need. The read shares waitReads with the harness reads, keyed by
// top and name, and is answered and bounded the same way.
func (s *Server) raiserWait(w http.ResponseWriter, r *http.Request) {
	task, listed, ok := s.findListed(w, r)
	if !ok {
		return
	}
	top := task.Entry.ID
	n, ok := s.raisers.lookup(top, r.PathValue("name"))
	if !ok {
		http.Error(w, "no raiser by that name was named for that session", http.StatusNotFound)
		return
	}
	if s.waitsKoto == nil {
		writeJSON(w, pagedata.WaitDoc{Status: pagedata.WaitUnreadable})
		return
	}
	read, ok := s.waitReads.get(s.life, raiserKey(top, n.Arg()), s.waitJoined, func(ctx context.Context) waits.Answer {
		return waits.RunByName(ctx, s.waitsKoto, n)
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
	writeJSON(w, read.answer.Doc(listed))
}
