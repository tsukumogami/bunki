package api

import (
	"os"
	"testing"

	"github.com/tsukumogami/bunki/core/tools/offreal"
)

func TestMain(m *testing.M) { os.Exit(offreal.Run(m.Run)) }

// A look and a press have the settings read, so no way their tests take prints. In
// the tests of answer_test.go the server's own log goes to standard error, for this.
func TestNothingIsPrinted(t *testing.T) {
	offreal.Quiet(t, "^Test(APress|AnotherSessions|AWorkflow|AnAsker|SettingsThat|NothingIsSent|AStopped|LooksWait|OnePress|StopRunsEnds|NoAnswerer|WhereARun|AnswersLand)")
}
