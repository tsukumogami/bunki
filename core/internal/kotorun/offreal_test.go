package kotorun

import (
	"os"
	"testing"

	"github.com/tsukumogami/bunki/core/tools/offreal"
)

func TestMain(m *testing.M) { os.Exit(offreal.Run(m.Run)) }

// An answer's run holds the settings, so no way the answer's tests take prints.
func TestNothingIsPrinted(t *testing.T) {
	offreal.Quiet(t, "^Test(AnswerNeed|AnInvocation|AResult|NewOption)")
}
