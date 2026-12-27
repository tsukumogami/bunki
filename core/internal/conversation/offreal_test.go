package conversation

import (
	"os"
	"testing"

	"github.com/tsukumogami/bunki/core/tools/offreal"
)

func TestMain(m *testing.M) { os.Exit(offreal.Run(m.Run)) }
