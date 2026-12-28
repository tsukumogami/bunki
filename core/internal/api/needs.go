package api

import (
	"context"
	"net/http"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/watch"
)

// NeedsSlots is how many needs reads may run koto at once, each for its own
// anchor. They're counted apart from StepSlots, so needs reads never hold
// up a steps read or the other way round. A read that would start koto and
// finds every slot taken gets 503 at once and waits in line for one. A read
// that runs no koto, or joins one in flight, takes no slot.
const NeedsSlots = 2

const (
	// NeedsWait is how long a needs read runs before its requests are told
	// it's still going, with a 202. It's below the page's 4-second limit on a
	// request (FETCH_TIMEOUT_MS in ui/src/api.ts).
	NeedsWait = 3 * time.Second
	// NeedsRest is how long after a slow needs read ends koto isn't run for
	// its anchor again. It's over the page's longest cycle
	// (NEEDS_CYCLE_MAX_MS in ui/src/needsPoll.ts), so every window that's
	// open asks within it and gets the answer.
	NeedsRest = 8 * time.Second
	// NeedsKept is how long the answer of a slow needs read, or of one that
	// waited in line, waits for the first request. The desktop app's windows
	// ask as often hidden as shown, but a browser may hold a hidden page's
	// timers to one a minute; this is twice that.
	NeedsKept = 2 * time.Minute
)

// newNeedReads is the needs route's reads: slow ones go on after their
// requests have ended, up to kotorun.NeedsTimeout, and are kept.
func newNeedReads() sharedReads[needs.Answer] {
	return sharedReads[needs.Answer]{
		slots: make(chan struct{}, NeedsSlots), failed: needs.Answer{Status: pagedata.NeedsUnreadable},
		limit: kotorun.NeedsTimeout, slow: NeedsWait, rest: NeedsRest, keep: NeedsKept,
		kept: map[string]*sharedRead[needs.Answer]{},
	}
}

// SetNeeds has the server read each task's tree's open needs through koto.
func (s *Server) SetNeeds(koto needs.Reader) {
	s.needsKoto = koto
}

// SetContents has the server read what each listed need's raiser wrote about
// it through koto. Without it every content is unreadable. Call it before
// any request is served.
func (s *Server) SetContents(koto needs.ContentReader) {
	s.contents.koto = koto
}

// readNeeds is the koto read of the needs under anchor.
func (s *Server) readNeeds(anchor kotorun.Anchor) func(context.Context) needs.Answer {
	return func(ctx context.Context) needs.Answer {
		a := needs.Run(ctx, s.needsKoto, anchor)
		// Here, once per koto read, and not per request, so no page load or
		// refresh that shares this read asks for a content.
		s.contents.heard(s.life, anchor.Arg(), a)
		return a
	}
}

// askNeeds has the watch loop told of a read of the needs under anchor, one of
// the route's own (sharedReads.ask).
func (s *Server) askNeeds(life context.Context, anchor kotorun.Anchor, after int, told func(watch.Read[needs.Answer])) (back func() bool) {
	return s.needReads.ask(life, anchor.Arg(), after, s.readNeeds(anchor), told)
}

// taskNeeds answers the bunki.needs/v1 document of a listed task: the open
// needs waiting on the person in the tree under the task's koto anchor,
// built from the listed task's own harness session id, never from the
// request. It's read apart from the task list, the conversation and the
// steps, so a slow or missing koto holds none of those up. An anchor's read
// is shared by every request for it made while it runs; each request gets its
// own document, with raisers matched against the tasks its own list read
// found. A request that goes away stops waiting and writes nothing, and the
// read goes on for the others. Once a read has run for NeedsWait its requests
// get 202 with no body, still reading, and a later one gets its answer
// (sharedReads). Each need carries its content as it stands when the document
// is written; the document never waits for one (needContents).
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
	read, ok := s.needReads.get(s.life, anchor.Arg(), s.needJoined, s.readNeeds(anchor))
	if !ok {
		s.raisers.renew(id)
		busy(w)
		return
	}
	late := time.NewTimer(time.Until(read.began.Add(s.needReads.slow)))
	defer late.Stop()
	select {
	case <-read.done:
	case <-late.C:
	case <-r.Context().Done():
		return
	}
	select {
	case <-read.done:
	default:
		s.raisers.renew(id)
		w.WriteHeader(http.StatusAccepted)
		return
	}
	// Only an ok answer names raisers the raiser route may read, and they're
	// recorded before the document is written, so a page that has it can ask
	// for any raiser it shows at once. A failed read records nothing and
	// leaves the names an earlier ok read gave to expire on their own.
	if read.answer.Status == pagedata.NeedsOK {
		s.raisers.record(id, read.answer.Raisers)
	}
	doc := read.answer.Doc(id, listed)
	s.contents.fill(doc.Needs)
	writeJSON(w, doc)
}
