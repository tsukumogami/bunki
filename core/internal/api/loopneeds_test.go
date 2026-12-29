package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/watch"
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
	w.srv.watch.SetFeed("f", store.Interest{Windows: []store.Window{{Workspace: "/ws"}}})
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
	after := time.Now()
	if len(doc.Needs) != 1 || doc.Needs[0].AgeSeconds != 7 {
		t.Errorf("the request got %+v, want a need 7 seconds old", doc)
	}
	w.until("the need to be in the store", func() bool { e, _ := w.needsEntry("d1"); return len(e.Needs) == 1 })
	e, _ := w.needsEntry("d1")
	raised, err := time.Parse(time.RFC3339, e.Needs[0].RaisedAt)
	// The entry's time is in whole seconds, and the read ended between the two.
	const age = 7 * time.Second
	if err != nil || raised.Before(before.Add(-age-time.Second)) || raised.After(after.Add(-age+time.Second)) {
		t.Errorf("the store says the need was raised at %q, want 7s before koto answered, between %s and %s", e.Needs[0].RaisedAt, before, after)
	}
}

// The loop's clock is set while koto rests after a slow read, with the reads it
// shares with the routes. Set back, its tree is read again in its usual time. Set
// on, or after the machine slept, the loop asks no more than once until the rest
// is over, though a session that stopped has it owe a read. A request in that rest
// gets the answer there is, and koto isn't run for either.
func TestTheClockSetWhileKotoRests(t *testing.T) {
	setting := func(t *testing.T, rest time.Duration) (w *watched, koto *slowNeeds, set, looked, asked *atomic.Int64) {
		t.Helper()
		koto, set, looked, asked = newSlowNeeds(), &atomic.Int64{}, &atomic.Int64{}, &atomic.Int64{}
		w = newWatched(t, func(w *watched) {
			w.lists(listedAs("d1", "s1"))
			w.srv.now = func() time.Time {
				looked.Add(1)
				return time.Now().Round(0).Add(time.Duration(set.Load()))
			}
			shortNeeds(w.srv, never, 0, rest, 2*never)
			w.srv.SetLineage(noLineage{})
			w.srv.SetNeeds(koto)
			w.srv.watch.SetKoto(watch.Koto{
				Home: t.TempDir(), WaitSlots: w.srv.waitReads.slots, ModeSlots: w.srv.modeReads.slots,
				Needs: func(life context.Context, a kotorun.Anchor, after int, told func(watch.Read[needs.Answer])) func() bool {
					asked.Add(1)
					return w.srv.askNeeds(life, a, after, told)
				},
			})
		})
		w.srv.watch.SetFeed("f", store.Interest{Windows: []store.Window{{Workspace: "/ws"}}})
		return w, koto, set, looked, asked
	}

	t.Run("back", func(t *testing.T) {
		w, koto, set, looked, _ := setting(t, shortWait)
		read := koto.next(t, "anchor-s1")
		set.Store(int64(-time.Hour))
		// The loop has seen by then that it was set, and won't again.
		since := looked.Load()
		w.until("the loop to go on", func() bool { return looked.Load() > since+20 })
		read.answer <- "report-check"
		koto.next(t, "anchor-s1")
	})

	t.Run("on", func(t *testing.T) {
		w, koto, set, looked, asked := setting(t, never)
		read := koto.next(t, "anchor-s1")
		w.says("s1", `"status":"idle"`)
		w.until("the stop to be seen", func() bool { return w.entry("d1").Mark != pagedata.MarkWorking })
		read.answer <- "report-check"
		w.until("the need to be in the store", func() bool { e, _ := w.needsEntry("d1"); return len(e.Needs) == 1 })
		before := asked.Load()
		set.Store(int64(2 * never))
		w.until("the loop to ask again", func() bool { return asked.Load() > before })
		// The loop takes the time as it ticks and as it's told of a read.
		since := looked.Load()
		w.until("the loop to go on", func() bool { return looked.Load() > since+20 })
		if n := asked.Load() - before; n != 1 {
			t.Errorf("the loop asked %d times while koto rested, want once", n)
		}
		if got := ask(t, w.h, "d1", http.StatusOK); got != "report-check" {
			t.Errorf("a request in the rest got %s's need", got)
		}
		koto.none(t, "during the rest")
	})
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
