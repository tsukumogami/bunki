package api

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/makes"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// TestMakeWhileQuittingSaysSo: a make or a retry asked for once bunki-core was
// told to stop is refused because bunki is stopping, not because a workspace
// is being made, with the make manager bunki-core itself uses (bunki#357).
func TestMakeWhileQuittingSaysSo(t *testing.T) {
	dir, err := appdata.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dir.Close() })
	ctx, stop := context.WithCancel(context.Background())
	stop()
	// No niwa is found on an empty search path, so none could run.
	m := makes.New(ctx, dir, niwarun.Runner{}, time.Second)
	t.Cleanup(m.Wait)
	srv := startServer(&starter{}, niwarun.VersionReady)
	srv.SetMakes(m)

	for asked, res := range map[string]MakeResult{
		"a make":  decodeMake(t, postMake(t, srv, goodMake(t))),
		"a retry": decodeMake(t, postRetry(t, srv, makeID, `{"repo":"web"}`)),
	} {
		if res.Result != "refused" || res.Reason != "stopping" || res.Sentence != StoppingSentence {
			t.Errorf("%s while bunki quits = %s %s %q, want refused stopping %q", asked, res.Result, res.Reason, res.Sentence, StoppingSentence)
		}
	}
}
