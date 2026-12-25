package api

import "testing"

// TestPendingRequestWithoutATable: bunki-core runs without a request table
// when the hook's socket can't be opened, and the delivery loop still asks
// before each send.
func TestPendingRequestWithoutATable(t *testing.T) {
	srv := testServer(nil, &source{}, &conversations{}, nil)
	if got := srv.PendingRequest("d1"); got != "" {
		t.Errorf("the pending request is %q, want none", got)
	}
}
