package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
)

// noLineage can't say who started whom, so each session tops its own tree.
type noLineage struct{}

func (noLineage) Lineage(context.Context, string) (niwarun.Result, error) {
	return niwarun.Result{}, errors.New("no lineage")
}

// watchedNeeds is a server whose watch loop reads the needs of d1's tree from
// koto, with the first read under way.
func watchedNeeds(t *testing.T) (*watched, *slowRead) {
	t.Helper()
	koto := newSlowNeeds()
	w := newWatched(t, func(w *watched) {
		w.lists(listedAs("d1", "s1"))
		shortNeeds(w.srv, never, never, never, never)
		w.srv.SetLineage(noLineage{})
		w.srv.SetNeeds(koto)
		w.srv.WatchKoto(t.TempDir(), nil)
	})
	koto.none(t, "with no window's word")
	w.srv.watch.Show(store.Interest{Windows: []store.Window{{Workspace: "/ws"}}})
	return w, koto.next(t, "anchor-s1")
}

func (w *watched) needsEntry(top string) (e store.Needs, there bool) {
	v, there := w.srv.store.Get(store.NeedsKey(top))
	if there {
		e = v.(store.Needs)
	}
	return e, there
}

// One run of koto answers the loop and a request that came meanwhile. The store
// says when the need was raised, and the route how old it is, as it always has.
func TestTheLoopsNeedsAreTheRoutes(t *testing.T) {
	w, read := watchedNeeds(t)
	if e, there := w.needsEntry("d1"); !there || e.Status != store.NeedsReading {
		t.Errorf("while the first read runs the entry is %+v, %v", e, there)
	}
	answered := make(chan pagedata.Needs, 1)
	go func() {
		rec := get(t, w.h, http.MethodGet, "/api/tasks/d1/needs", nil)
		if rec.Code != http.StatusOK {
			t.Errorf("the request got %d", rec.Code)
		}
		var doc pagedata.Needs
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Error(err)
		}
		answered <- doc
	}()
	eventually(t, "the request to join the loop's read", func() bool {
		r := &w.srv.needReads
		r.mu.Lock()
		defer r.mu.Unlock()
		read := r.reads["anchor-s1"]
		return read != nil && read.requested
	})
	before := time.Now()
	read.answer <- "report-check"
	doc := <-answered
	if len(doc.Needs) != 1 || doc.Needs[0].AgeSeconds != 7 {
		t.Errorf("the request got %+v, want a need 7 seconds old", doc)
	}
	w.until("the need to be in the store", func() bool { e, _ := w.needsEntry("d1"); return len(e.Needs) == 1 })
	e, _ := w.needsEntry("d1")
	raised, err := time.Parse(time.RFC3339, e.Needs[0].RaisedAt)
	if since := before.Sub(raised); err != nil || since < 5*time.Second || since > 9*time.Second {
		t.Errorf("the store says the need was raised at %q, %s before koto answered, want 7s", e.Needs[0].RaisedAt, since)
	}
}

// bunki-core exits in time with a needs read of the loop's under way.
func TestExitWithTheLoopsNeedsReadUnderWay(t *testing.T) {
	w, read := watchedNeeds(t)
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
	if err := <-read.ended; err == nil {
		t.Error("the loop's read wasn't cancelled")
	}
}
