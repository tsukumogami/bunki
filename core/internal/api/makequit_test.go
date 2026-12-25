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

// TestMakeWhileQuittingCutsTheVersionProbe: a make or a retry whose check of
// niwa's version bunki's quit cut off, so it couldn't be read, is refused
// because bunki is stopping too, and not because niwa didn't answer.
func TestMakeWhileQuittingCutsTheVersionProbe(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	srv := makeServer(&maker{}, niwarun.VersionUnread)
	srv.HTTPServer(ctx)
	for _, c := range []struct{ reason, sentence string }{
		{StateUnreadable, NiwaNoAnswer},
		{"stopping", StoppingSentence},
	} {
		for asked, res := range map[string]MakeResult{
			"a make":  decodeMake(t, postMake(t, srv, goodMake(t))),
			"a retry": decodeMake(t, postRetry(t, srv, makeID, `{"repo":"web"}`)),
		} {
			if res.Result != "refused" || res.Reason != c.reason || res.Sentence != c.sentence {
				t.Errorf("%s = %s %s %q, want refused %s %q", asked, res.Result, res.Reason, res.Sentence, c.reason, c.sentence)
			}
		}
		stop()
	}
}
