package api

import "context"

// WaitReads waits for the task-list and lineage reads in flight to end, up
// to ctx, and says whether they did. Call it once the server's context has
// ended: that cancels each read, which ends within niwarun.KillWait as its
// niwa's process group is killed and reaped, so the wait takes no longer
// than that. Before, it would wait out niwa's own time limit.
func (s *Server) WaitReads(ctx context.Context) bool {
	return s.watch.WaitReads(ctx)
}
