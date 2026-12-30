package needs

import (
	"os"
	"testing"

	"github.com/tsukumogami/bunki/core/tools/offreal"
)

func TestMain(m *testing.M) { os.Exit(offreal.Run(m.Run)) }

// A refusal's text can repeat a setting, so no way through this package prints.
func TestNothingIsPrinted(t *testing.T) { offreal.Quiet(t, ".") }
