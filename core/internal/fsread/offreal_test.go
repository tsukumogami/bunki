package fsread

import (
	"os"
	"testing"

	"github.com/tsukumogami/bunki/core/tools/offreal"
)

func TestMain(m *testing.M) { os.Exit(offreal.Run(m.Run)) }

// A private file's bytes are a session's settings, so no way through this package prints.
func TestNothingIsPrinted(t *testing.T) { offreal.Quiet(t, ".") }
