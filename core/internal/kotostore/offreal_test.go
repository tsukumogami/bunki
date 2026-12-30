package kotostore

import (
	"os"
	"testing"

	"github.com/tsukumogami/bunki/core/tools/offreal"
)

func TestMain(m *testing.M) { os.Exit(offreal.Run(m.Run)) }

// Read and pick hold a file's text and settings before they are in their type, so
// no way through this package prints.
func TestNothingIsPrinted(t *testing.T) { offreal.Quiet(t, ".") }
