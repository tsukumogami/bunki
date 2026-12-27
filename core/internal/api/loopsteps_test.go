package api

import (
	"context"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
)

// watchedSteps is a server whose watch loop reads the steps of d1's folder from
// koto, with the first read under way.
func watchedSteps(t *testing.T) (*watched, *heldKoto, string) {
	t.Helper()
	dir := stepsFolder(t)
	koto := newHeldKoto()
	w := newWatched(t, func(w *watched) {
		task := listedAs("d1", "s1")
		task.InstancePath = dir
		w.lists(task)
		w.srv.SetSteps(koto)
		w.srv.WatchKoto(t.TempDir(), nil)
	})
	w.srv.watch.SetFeed("f", store.Interest{Windows: []store.Window{{Open: "d1"}}})
	if got := <-koto.started; got != dir {
		t.Fatalf("koto was asked about %q, want %q", got, dir)
	}
	return w, koto, dir
}

// One run of koto answers the loop and a request that came meanwhile.
func TestTheLoopsStepsAreTheRoutes(t *testing.T) {
	w, koto, dir := watchedSteps(t)
	joined := make(chan struct{}, 1)
	w.srv.stepJoined = func() { joined <- struct{}{} }
	rec := serve(context.Background(), w.h, "/api/tasks/d1/steps")
	<-joined
	if n := koto.callsFor(dir); n != 1 {
		t.Errorf("koto ran %d times, want once", n)
	}
	koto.release(dir)
	checkRunning(t, stepsDoc(t, <-rec), "d1")
	w.until("the steps to be in the store", func() bool {
		v, there := w.srv.store.Get(store.StepsKey("d1"))
		if !there {
			return false
		}
		e := v.(store.Steps)
		return e.Status == pagedata.StepsRunning && len(e.Runs) == 1 && e.Runs[0].ID == "scope-x"
	})
}

// bunki-core exits in time with a steps read of the loop's under way.
func TestExitWithTheLoopsStepsReadUnderWay(t *testing.T) {
	w, koto, _ := watchedSteps(t)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		w.srv.StopRuns(0)
	}()
	select {
	case <-stopped:
	case <-time.After(ShutdownLimit):
		t.Fatalf("the stop took over %s", ShutdownLimit)
	}
	koto.mu.Lock()
	defer koto.mu.Unlock()
	if len(koto.ctxErrs) != 1 || koto.ctxErrs[0] == nil {
		t.Errorf("the loop's read ended with %v, want one that was cancelled", koto.ctxErrs)
	}
}
