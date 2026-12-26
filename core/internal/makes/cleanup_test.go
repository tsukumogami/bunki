package makes

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// TestTimeLimitWaitsForNiwasCleanup: a make at its time limit lets a niwa
// that needs 5 seconds to clean up finish, given the grace bunki-core gives.
// Until niwa ends the run stays current, marked as cleaning up, and holds the
// slot, so nothing can be retried; it's over when niwa ends, not at the
// grace.
func TestTimeLimitWaitsForNiwasCleanup(t *testing.T) {
	dir := t.TempDir()
	cleaned, ready := filepath.Join(dir, "cleaned"), filepath.Join(dir, "ready")
	// The long sleep, standing in for git, starts before the handler is set: a
	// child forked with one set loses a SIGTERM that lands before its exec, and
	// would then hold niwa's output until the grace is up. The clean-up kills it
	// first all the same, so one that ignores SIGTERM doesn't hold it either.
	//
	// The loop isn't a wait: a SIGTERM that lands around one can go untaken until
	// the child ends, or crash the shell, in macOS's bash 3.2. It's counted so a
	// script nobody stops ends by itself, after a minute or so.
	script := "#!/bin/sh\nsleep 60 &\ntrap 'kill -KILL $! 2>/dev/null; sleep 5; echo done > " + cleaned + "; exit 1' TERM\necho ready > " + ready + "\ni=0; while [ $i -lt 1200 ]; do sleep 0.05; i=$((i+1)); done\n"
	if err := os.WriteFile(filepath.Join(dir, "niwa"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	niwa := holdNiwa(niwarun.Runner{SearchPath: []string{dir, "/bin", "/usr/bin"}})
	d, _ := openDir(t)
	// api.MakeGrace, which this package can't import.
	m := New(context.Background(), d, niwa, 11*time.Second)
	m.makeLimit = 300 * time.Millisecond
	t.Cleanup(func() { niwa.release(); m.Wait() })
	id, err := m.Start(limitedRequest(t))
	if err != nil {
		t.Fatal(err)
	}
	if cur := m.State().Current; cur == nil || cur.Cleaning {
		t.Fatalf("current = %+v, want a run that isn't cleaning up yet", cur)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		_, err := os.Stat(ready)
		if cur := m.State().Current; err == nil && cur != nil && cur.Cleaning {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("past its limit the run reads %+v, want it cleaning up", m.State().Current)
		}
		time.Sleep(10 * time.Millisecond)
	}
	// The page reads it by this name, MakeRun's in ui/src/types.ts.
	if served, err := json.Marshal(m.State()); err != nil || !strings.Contains(string(served), `"cleaning":true`) {
		t.Errorf("the run is served as %s (%v), want \"cleaning\":true in it", served, err)
	}
	began := time.Now()
	niwa.release()
	if err := m.Retry(id, "api"); !errors.Is(err, ErrBusy) {
		t.Errorf("a retry during the clean-up = %v, want ErrBusy", err)
	}
	m.Wait()
	took := time.Since(began)
	if _, err := os.Stat(cleaned); err != nil {
		t.Fatalf("niwa was ended after %s, before its 5s clean-up was done", took)
	}
	if took > 9*time.Second {
		t.Errorf("the run ended %s after the limit, long after niwa's 5s clean-up", took)
	}
	if cur := m.State().Current; cur != nil {
		t.Errorf("current = %+v once niwa had ended, want none", cur)
	}
}

// TestNoRunStartsOnceBunkiIsQuitting: a make asked for after bunki-core was
// told to stop is refused, so a stop that found no run waits for none.
func TestNoRunStartsOnceBunkiIsQuitting(t *testing.T) {
	stuck, _ := stuckNiwa(t)
	d, _ := openDir(t)
	ctx, cancel := context.WithCancel(context.Background())
	m := New(ctx, d, stuck, testGrace)
	cancel()
	t.Cleanup(m.Wait)
	if _, err := m.Start(limitedRequest(t)); !errors.Is(err, ErrStopping) {
		t.Errorf("a make while bunki quits = %v, want ErrStopping", err)
	}
}

// TestQuittingIsSaidBeforeBusy: while bunki quits and a make is still cleaning
// up, another make or a retry is refused because bunki is quitting, not
// because a workspace is being made: waiting for that one wouldn't help.
func TestQuittingIsSaidBeforeBusy(t *testing.T) {
	stuck, _ := stuckNiwa(t)
	niwa := holdNiwa(stuck)
	d, _ := openDir(t)
	ctx, cancel := context.WithCancel(context.Background())
	m := New(ctx, d, niwa, testGrace)
	t.Cleanup(func() { cancel(); niwa.release(); m.Wait() })
	id, err := m.Start(limitedRequest(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Start(limitedRequest(t)); !errors.Is(err, ErrBusy) {
		t.Errorf("a second make = %v, want ErrBusy", err)
	}
	cancel()
	if _, err := m.Start(limitedRequest(t)); !errors.Is(err, ErrStopping) {
		t.Errorf("a make while bunki quits = %v, want ErrStopping", err)
	}
	if err := m.Retry(id, "api"); !errors.Is(err, ErrStopping) {
		t.Errorf("a retry while bunki quits = %v, want ErrStopping", err)
	}
	if m.State().Current == nil {
		t.Error("the first make had ended, so nothing held the slot")
	}
}
