package api

import (
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// TestPendingRequestWithoutATable: bunki-core runs without a request table
// when the hook's socket can't be opened, and the delivery loop still asks
// before each send.
func TestPendingRequestWithoutATable(t *testing.T) {
	srv := testServer(nil, &source{}, &conversations{}, nil)
	if got := srv.PendingRequest("d1"); got != "" {
		t.Errorf("the pending request is %q, want none", got)
	}
}

// TestPendingRequest: a question bunki shows counts as much as a permission
// request it holds, for its own session alone.
func TestPendingRequest(t *testing.T) {
	card, question := &pagedata.Card{ID: "r1"}, &pagedata.Question{ID: "q1"}
	for _, c := range []struct {
		name string
		reqs requests
		want string
	}{
		{"neither", requests{}, ""},
		{"a request", requests{card: card}, "r1"},
		{"a question", requests{question: question}, "q1"},
		{"both", requests{card: card, question: question}, "r1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := testServer(nil, &source{}, &conversations{}, nil)
			srv.SetRequests(&c.reqs)
			if got := srv.PendingRequest("d1"); got != c.want {
				t.Errorf("the pending request is %q, want %q", got, c.want)
			}
			if got := srv.PendingRequest("d2"); got != "" {
				t.Errorf("another session's is %q, want none", got)
			}
		})
	}
}
