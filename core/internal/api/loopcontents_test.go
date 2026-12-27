package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
)

// countedAsks is an askList that counts koto's runs.
type countedAsks struct {
	askList
	runs atomic.Int32
}

func (k *countedAsks) Needs(ctx context.Context, a kotorun.Anchor) (kotorun.Result, error) {
	k.runs.Add(1)
	return k.askList.Needs(ctx, a)
}

// saidByLoop is a server whose watch loop reads the needs of d1's tree, which hold
// one ask, an hour old. set is how far the loop's clock is set on, and content how
// far that of the content reads is.
type saidByLoop struct {
	*watched
	needs        *countedAsks
	koto         *contentKoto
	set, content atomic.Int64
}

const loopsAsk = "anchor-s1/000000000001"

func newSaidByLoop(t *testing.T, koto *contentKoto, second time.Duration) *saidByLoop {
	t.Helper()
	w := &saidByLoop{koto: koto, needs: &countedAsks{askList: askList{ids: []string{loopsAsk}, age: time.Hour}}}
	w.watched = newWatched(t, func(o *watched) {
		o.lists(listedAs("d1", "s1"))
		o.srv.now = func() time.Time { return time.Now().Round(0).Add(time.Duration(w.set.Load())) }
		shortNeeds(o.srv, never, never, never, never)
		o.srv.contents.second = second
		o.srv.contents.now = func() time.Time { return time.Now().Add(time.Duration(w.content.Load())) }
		o.srv.SetLineage(noLineage{})
		o.srv.SetNeeds(w.needs)
		o.srv.SetContents(koto)
		o.srv.WatchKoto(t.TempDir(), nil)
	})
	t.Cleanup(func() { w.srv.StopRuns(0) })
	w.srv.watch.Show(store.Interest{Windows: []store.Window{{Workspace: "/ws"}}})
	return w
}

// saysOf waits until d1's entry holds the ask, question and all, with this status.
func (w *saidByLoop) saysOf(status string) (content pagedata.NeedContent) {
	w.t.Helper()
	w.until("the content to be "+status, func() bool {
		e, _ := w.needsEntry("d1")
		if len(e.Needs) != 1 || e.Needs[0].Text != "Ship it?" {
			return false
		}
		content = e.Needs[0].Content
		return content.Status == status
	})
	return content
}

// cycles has the loop read the needs n times more, with a window more and requests
// for them each time.
func (w *saidByLoop) cycles(n int) {
	w.t.Helper()
	for range n {
		before := w.needs.runs.Load()
		w.set.Add(int64(time.Hour)) // A clock that's set has a cycle begin.
		w.until("another needs read of the loop's", func() bool { return w.needs.runs.Load() > before })
		w.srv.watch.Show(store.Interest{Windows: []store.Window{{Workspace: "/ws"}, {Workspace: "/ws", Open: "d1"}}})
		for range 3 {
			w.route()
		}
	}
	// A read that these set off would be under way or in line by now.
	c := w.srv.contents
	w.until("the content reads to end", func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return !c.reading && len(c.line) == 0
	})
}

// route is the one ask as the needs route answers it.
func (w *saidByLoop) route() pagedata.Need {
	w.t.Helper()
	var doc pagedata.Needs
	rec := get(w.t, w.h, http.MethodGet, "/api/tasks/d1/needs", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || rec.Code != http.StatusOK || len(doc.Needs) != 1 {
		w.t.Fatalf("the request got %d %s", rec.Code, rec.Body)
	}
	return doc.Needs[0]
}

// The ask is in the entry before its content, which follows once koto has given
// it and is the one the route gives. However many cycles, windows and requests
// follow, koto runs once for it, and nothing is put again.
func TestTheLoopsContentIsTheRoutes(t *testing.T) {
	koto := &contentKoto{answers: []any{saysSomething}, hold: make(chan struct{})}
	w := newSaidByLoop(t, koto, never)
	w.saysOf(pagedata.ContentReading)
	if got := w.route().Content.Status; got != pagedata.ContentReading {
		t.Errorf("the route says %s, want reading", got)
	}
	close(koto.hold)
	content := w.saysOf(pagedata.ContentRead)
	if content.Needed == nil || content.Needed.Text != "Merge it" {
		t.Errorf("the entry's content is %+v, want what's needed", content)
	}
	if got := w.route().Content; !reflect.DeepEqual(got, content) {
		t.Errorf("the route's content is %+v and the entry's %+v", got, content)
	}
	w.cycles(3)
	if n := koto.ran(loopsAsk); n != 1 {
		t.Errorf("koto ran %d times for the content, want once", n)
	}
	var put []string
	for _, v := range w.commits(store.NeedsKey("d1")) {
		if e := v.(store.Needs); len(e.Needs) == 1 {
			put = append(put, e.Needs[0].Content.Status)
		}
	}
	// A window that falls behind may get the two as one.
	if !slices.Equal(put, []string{pagedata.ContentReading, pagedata.ContentRead}) && !slices.Equal(put, []string{pagedata.ContentRead}) {
		t.Errorf("windows were given the contents %q, want reading and then read", put)
	}
}

// Under the loop, too, a content that isn't there is looked for once more, and one
// that can't be read again only by a needs answer 5 minutes after it failed. What
// either finds is put in the entry.
func TestTheLoopKeepsTheContentRules(t *testing.T) {
	t.Run("none, and then there", func(t *testing.T) {
		koto := &contentKoto{answers: []any{saysNothing, saysSomething}}
		w := newSaidByLoop(t, koto, 50*time.Millisecond)
		w.saysOf(pagedata.ContentRead)
		w.cycles(2)
		if n := koto.ran(loopsAsk); n != 2 {
			t.Errorf("koto ran %d times, want twice", n)
		}
	})
	t.Run("none", func(t *testing.T) {
		koto := &contentKoto{answers: []any{saysNothing}}
		w := newSaidByLoop(t, koto, never)
		w.saysOf(pagedata.ContentNone)
		w.cycles(3)
		if n := koto.ran(loopsAsk); n != 1 {
			t.Errorf("koto ran %d times before the second look, want once", n)
		}
	})
	t.Run("unreadable", func(t *testing.T) {
		koto := &contentKoto{answers: []any{errors.New("cut"), saysSomething}}
		w := newSaidByLoop(t, koto, never)
		w.saysOf(pagedata.ContentUnreadable)
		w.content.Add(int64(ContentRetry - time.Minute))
		w.cycles(3)
		if n := koto.ran(loopsAsk); n != 1 {
			t.Errorf("koto ran %d times in 4 minutes, want once", n)
		}
		w.saysOf(pagedata.ContentUnreadable)
		w.content.Add(int64(time.Minute))
		w.cycles(1)
		w.saysOf(pagedata.ContentRead)
		w.cycles(2)
		if n := koto.ran(loopsAsk); n != 2 {
			t.Errorf("koto ran %d times in all, want twice", n)
		}
	})
}

// The end of bunki-core waits until the loop has been told of a content, which it
// is with no lock held that the loop could want, and no content is read after.
func TestStopWaitsForTheLoopToBeToldOfAContent(t *testing.T) {
	r := newContentsRig(t, &contentKoto{answers: []any{saysSomething}})
	entered, release := make(chan struct{}), make(chan struct{})
	var told atomic.Bool
	r.changed = func(identity string) {
		close(entered)
		<-release
		if content, held := r.of(identity); !held || content.Status != pagedata.ContentRead {
			t.Errorf("the loop is told of a content that's %s", content.Status)
		}
		told.Store(true)
	}
	r.hears(treeA, askList{ids: []string{askOne, askTwo}, age: time.Hour})
	<-entered
	go func() {
		eventually(t, "the stop to begin", func() bool {
			r.mu.Lock()
			defer r.mu.Unlock()
			return r.stopping
		})
		close(release)
	}()
	r.stop()
	if !told.Load() {
		t.Error("the stop didn't wait for the loop to be told")
	}
	if n := r.koto.ran(askTwo); n != 0 {
		t.Errorf("the ask in line was read %d times after the stop", n)
	}
}

// bunki-core ends in time with a content read of the loop's under way, and kills it.
func TestExitWithTheLoopsContentReadUnderWay(t *testing.T) {
	koto := &contentKoto{answers: []any{saysSomething}, hold: make(chan struct{})}
	w := newSaidByLoop(t, koto, never)
	w.until("the content read", func() bool { return koto.ran(loopsAsk) == 1 })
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
	if len(koto.ended) != 1 || !errors.Is(koto.ended[0], context.Canceled) {
		t.Errorf("the content reads ended with %v, want one cancelled by the time the stop returned", koto.ended)
	}
}
