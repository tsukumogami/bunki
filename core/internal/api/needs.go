package api

import (
	"context"
	"net/http"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// NeedsSlots is how many needs reads may run koto at once, each for its own
// anchor. They're counted apart from StepSlots, so needs reads never hold
// up a steps read or the other way round. A read that would start koto and
// finds every slot taken gets 503 at once, which the page retries shortly.
// A read that runs no koto, or joins one in flight, takes no slot.
const NeedsSlots = 2

// needRead is one shared koto read of an anchor: every request for that
// anchor made while it runs waits for the same answer, which is set before
// done is closed and never after.
type needRead struct {
	done   chan struct{}
	answer needs.Answer
	// cancel ends the read; stopNeeds calls it.
	cancel context.CancelFunc
}

// SetNeeds has the server read each task's tree's open needs through koto.
func (s *Server) SetNeeds(koto needs.Reader) {
	s.needs = koto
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
	task, listed, ok := s.findListed(w, r)
	if !ok {
		return
	}
	id := task.Entry.ID
	if s.needs == nil {
		writeJSON(w, needs.Answer{Status: pagedata.NeedsUnreadable}.Doc(id, listed))
		return
	}
	anchor, answer, run := needs.AnchorOf(task)
	if !run {
		writeJSON(w, answer.Doc(id, listed))
		return
	}
	read, ok := s.sharedNeeds(anchor)
	if !ok {
		busy(w)
		return
	}
	select {
	case <-read.done:
	case <-r.Context().Done():
		return
	}
	writeJSON(w, read.answer.Doc(id, listed))
}

// sharedNeeds returns the koto read of anchor a in flight, starting one
// when there's none and a needs slot is free; false means every slot is
// taken or bunki-core is stopping. The read runs apart from the request
// that starts it, under the server's own context, so a starter whose client
// goes away doesn't end it for the others, and the server stopping cancels
// it, as does stopNeeds, which kills koto's process group. It's bounded by
// kotorun.Timeout. Once it's done its slot is released and it's cleared
// before done is closed, so a request arriving after that starts a new
// read: no answer outlives its read.
func (s *Server) sharedNeeds(a kotorun.Anchor) (*needRead, bool) {
	key := a.Arg()
	s.needsMu.Lock()
	if read := s.needReads[key]; read != nil {
		s.needsMu.Unlock()
		if s.needJoined != nil {
			s.needJoined()
		}
		return read, true
	}
	if s.needsStopping || !take(s.needSlots) {
		s.needsMu.Unlock()
		return nil, false
	}
	s.needsRunning.Add(1)
	ctx := context.Background()
	if s.life != nil {
		ctx = s.life
	}
	ctx, cancel := context.WithTimeout(ctx, kotorun.Timeout)
	read := &needRead{done: make(chan struct{}), cancel: cancel}
	if s.needReads == nil {
		s.needReads = map[string]*needRead{}
	}
	s.needReads[key] = read
	s.needsMu.Unlock()

	go func() {
		defer cancel()
		defer func() {
			// A panic here would stop the server, as net/http recovers
			// only a handler's; every waiter gets unreadable instead.
			if recover() != nil {
				read.answer = needs.Answer{Status: pagedata.NeedsUnreadable}
			}
			s.needsMu.Lock()
			delete(s.needReads, key)
			release(s.needSlots)
			s.needsMu.Unlock()
			close(read.done)
			s.needsRunning.Done()
		}()
		read.answer = needs.Run(ctx, s.needs, a)
	}()
	return read, true
}

// stopNeeds refuses new needs reads, cancels those in flight and waits for
// them to end, as stopSteps does for the steps reads and for the same
// reasons: a cancel kills the read's koto process group, kotorun stops
// waiting for it shortly after, and no read outlives kotorun.Timeout.
func (s *Server) stopNeeds() {
	s.needsMu.Lock()
	s.needsStopping = true
	for _, read := range s.needReads {
		read.cancel()
	}
	s.needsMu.Unlock()
	s.needsRunning.Wait()
}
