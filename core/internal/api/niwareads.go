package api

import (
	"context"
	"sync"
)

// niwaReads counts the task-list and lineage reads in flight. Each runs niwa
// under the server's own context (life), apart from the request that started
// it, so the server ending cancels it and its niwa's process group is
// killed. That kill is sent from os/exec's own goroutine, though, and with
// no request open to hold the shutdown, bunki-core could return from its
// shutdown and exit before the kill went out, leaving niwa running
// (bunki#59). WaitReads lets the shutdown wait for each cancelled read to
// end, its niwa killed and reaped.
//
// Unlike a sync.WaitGroup it may be added to while a wait is under way: a
// read started after the server's context ended runs no niwa and ends at
// once.
type niwaReads struct {
	mu   sync.Mutex
	n    int
	idle chan struct{}
}

// begin counts a read in; end counts it out.
func (r *niwaReads) begin() {
	r.mu.Lock()
	r.n++
	r.mu.Unlock()
}

func (r *niwaReads) end() {
	r.mu.Lock()
	r.n--
	if r.n == 0 && r.idle != nil {
		close(r.idle)
		r.idle = nil
	}
	r.mu.Unlock()
}

// wait returns once no read is in flight, true, or when ctx ends first,
// false.
func (r *niwaReads) wait(ctx context.Context) bool {
	r.mu.Lock()
	if r.n == 0 {
		r.mu.Unlock()
		return true
	}
	if r.idle == nil {
		r.idle = make(chan struct{})
	}
	idle := r.idle
	r.mu.Unlock()
	select {
	case <-idle:
		return true
	case <-ctx.Done():
		return false
	}
}

// WaitReads waits for the task-list and lineage reads in flight to end, up
// to ctx, and says whether they did. Call it once the server's context has
// ended: that cancels each read, which ends within niwarun.KillWait as its
// niwa's process group is killed and reaped, so the wait takes no longer
// than that. Before, it would wait out niwa's own time limit.
func (s *Server) WaitReads(ctx context.Context) bool {
	return s.niwaReads.wait(ctx)
}
