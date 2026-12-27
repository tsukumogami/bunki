package api

import "context"

// WaitReads waits for the task-list and lineage reads in flight, and the watch
// loop's koto reads of waits and modes, to end, up to ctx, and says whether they
// did. The loop's reads of needs and steps are shared with the routes, and
// StopRuns waits for those. Call it once the server's context has ended: that
// cancels each read, which ends within niwarun.KillWait as its program's process
// group is killed and reaped, so the wait takes no longer than that. Before, it
// would wait out the program's own time limit.
func (s *Server) WaitReads(ctx context.Context) bool {
	return s.watch.WaitReads(ctx)
}
