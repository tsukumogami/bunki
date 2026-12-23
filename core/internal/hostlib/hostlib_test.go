package hostlib

import (
	"fmt"
	"strings"
	"testing"
)

func TestNoVerbPrintsAnEnvironmentOrArguments(t *testing.T) {
	env := Hidden{"TOKEN=hunter2"}
	for _, v := range []any{
		env,
		PrepareOptions{Env: env},
		&PrepareOptions{Env: env},
		Resume{Env: env},
		Launch{Env: env, Args: Hidden{"--settings", "hunter2"}},
		[]Launch{{Env: env}},
	} {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
			got := fmt.Sprintf(verb, v)
			if strings.Contains(got, "hunter2") || strings.Contains(got, "TOKEN") || strings.Contains(got, fmt.Sprintf("%x", "hunter2")) {
				t.Errorf("%s of a %T shows a secret: %s", verb, v, got)
			}
		}
	}
}

func TestDispatchIDGrammar(t *testing.T) {
	good := DispatchID("1f0c9a52-7b1e-4c3d-9a10-0123456789ab")
	if !good.Valid() {
		t.Errorf("%s isn't valid", good)
	}
	for _, id := range []DispatchID{
		"", "../x", "../" + good, good + "\n", good + ".jsonl",
		"1F0C9A52-7B1E-4C3D-9A10-0123456789AB", // upper case
		"1f0c9a52-7b1e-1c3d-9a10-0123456789ab", // version 1
		"1f0c9a52-7b1e-4c3d-7a10-0123456789ab", // another variant
	} {
		if id.Valid() {
			t.Errorf("%q is valid", id)
		}
	}
}
