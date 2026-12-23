package child_test

import (
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/child"
)

// A quit ends every session inside the time bunki-core already has to shut
// down: SIGTERM's grace, then the kill and the last of the output.
func TestQuitFitsTheShutdown(t *testing.T) {
	if child.Grace > api.RunGrace {
		t.Errorf("a session gets %v to end, more than the %v a run gets at a shutdown", child.Grace, api.RunGrace)
	}
	if spare := api.ShutdownLimit - child.Grace - child.DrainWait; spare < 400*time.Millisecond {
		t.Errorf("the shutdown leaves %v for the kill", spare)
	}
}
