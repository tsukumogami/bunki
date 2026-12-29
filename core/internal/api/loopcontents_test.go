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
	"github.com/tsukumogami/bunki/core/internal/watch"
)

// countedAsks is an askList that counts koto's runs. With once set, every run but
// the first lasts until it's cancelled.
type countedAsks struct {
	askList
	runs atomic.Int32
	once bool
}

func (k *countedAsks) Needs(ctx context.Context, a kotorun.Anchor) (kotorun.Result, error) {
	if k.runs.Add(1) > 1 && k.once {
		<-ctx.Done()
		return kotorun.Result{}, ctx.Err()
	}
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

// newSaidByLoop has koto answer the content reads. second is how long after one
// that found nothing the second look comes. before is called ahead of the loop's
// first read.
func newSaidByLoop(t *testing.T, koto *contentKoto, second time.Duration, before ...func(*saidByLoop)) *saidByLoop {
	t.Helper()
	w := &saidByLoop{koto: koto, needs: &countedAsks{askList: askList{ids: []string{loopsAsk}, age: time.Hour}}}
	w.watched = newWatched(t, func(o *watched) {
		w.watched = o
		o.lists(listedAs("d1", "s1"))
		o.srv.now = func() time.Time { return time.Now().Round(0).Add(time.Duration(w.set.Load())) }
		shortNeeds(o.srv, never, never, never, never)
		o.srv.contents.second = second
		o.srv.contents.now = func() time.Time { return time.Now().Add(time.Duration(w.content.Load())) }
		o.srv.SetLineage(noLineage{})
		o.srv.SetNeeds(w.needs)
		o.srv.SetContents(koto)
		o.srv.WatchKoto(t.TempDir(), nil)
		for _, do := range before {
			do(w)
		}
	})
	t.Cleanup(func() { w.srv.StopRuns(0) })
	w.srv.watch.SetFeed("f", store.Interest{Windows: []store.Window{{Workspace: "/ws"}}})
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
		w.srv.watch.SetFeed("f", store.Interest{Windows: []store.Window{{Workspace: "/ws"}, {Workspace: "/ws", Open: "d1"}}})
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
	w.content.Add(int64(time.Hour))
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

// With no request, the loop's own answer has the content read, and it's in the entry
// by the time the loop has been told of it, with no needs answer after that.
func TestAContentWaitsForNoNeedsAnswer(t *testing.T) {
	koto := &contentKoto{answers: []any{saysSomething}, hold: make(chan struct{})}
	told := make(chan pagedata.NeedContent, 1)
	w := newSaidByLoop(t, koto, never, func(w *saidByLoop) {
		w.needs.once = true
		c := w.srv.contents
		tell := c.changed
		if tell == nil {
			t.Error("nobody tells the loop of a content")
			return
		}
		c.changed = func(identity string) {
			tell(identity)
			if e, _ := w.needsEntry("d1"); len(e.Needs) == 1 {
				told <- e.Needs[0].Content
			}
		}
	})
	w.saysOf(pagedata.ContentReading)
	close(koto.hold)
	select {
	case content := <-told:
		if content.Status != pagedata.ContentRead {
			t.Errorf("once the loop has been told, the entry's content is %s, want read", content.Status)
		}
	case <-time.After(tooLong):
		t.Error("the loop was told of no content")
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

// Once the last window has left, the contents in line and the second look still owed
// are read, and nothing beyond them: no needs answer comes any more, so a content
// that can't be read isn't tried again.
func TestContentsOwedAsTheLastWindowLeaves(t *testing.T) {
	const second, third = "anchor-s1/000000000002", "anchor-s1/000000000003"
	koto := &contentKoto{answers: []any{saysNothing, saysSomething, errors.New("cut"), saysSomething}, hold: make(chan struct{})}
	w := newSaidByLoop(t, koto, 50*time.Millisecond, func(w *saidByLoop) { w.needs.ids = []string{loopsAsk, second, third} })
	w.until("the first content read", func() bool { return koto.ran(loopsAsk) == 1 })
	w.srv.watch.SetFeed("f", store.Interest{})
	needs := w.needs.runs.Load()
	close(koto.hold)
	c := w.srv.contents
	for id, want := range map[string]string{loopsAsk: pagedata.ContentRead, second: pagedata.ContentRead, third: pagedata.ContentUnreadable} {
		w.until("the content of "+id+" to be "+want, func() bool {
			content, _ := c.of(id)
			return content.Status == want
		})
	}
	w.content.Add(int64(ContentRetry))
	w.set.Add(int64(time.Hour)) // A clock that's set has a cycle begin.
	time.Sleep(4 * watch.Tick)  // With a window, it would have read the needs by now.
	if n := w.needs.runs.Load(); n != needs {
		t.Errorf("koto read the needs %d times after the last window left, want none", n-needs)
	}
	for id, want := range map[string]int{loopsAsk: 2, second: 1, third: 1} {
		if n := koto.ran(id); n != want {
			t.Errorf("koto ran %d times for the content of %s, want %d", n, id, want)
		}
	}
}

// A content that's read after the last feed has ended is put in the entry with no feed
// there, and is in the first commit of the next one. No second needs answer comes.
func TestTheNextFeedHasAContentReadWithoutOne(t *testing.T) {
	koto := &contentKoto{answers: []any{saysSomething}, hold: make(chan struct{})}
	var f *feeding
	w := newSaidByLoop(t, koto, never, func(w *saidByLoop) {
		w.needs.once = true
		f = newFeeding(t, w.srv, nil) // It sets what the loop's reads run under.
	})
	w.saysOf(pagedata.ContentReading)
	w.srv.watch.EndFeed("f")
	close(koto.hold)
	w.saysOf(pagedata.ContentRead)

	var e store.Needs
	first := f.feed(`[{"workspace":"/ws"}]`).commit("the first commit")
	if err := json.Unmarshal(first.Put[string(store.NeedsKey("d1"))], &e); err != nil || !first.Whole {
		t.Fatalf("the next feed begins with %+v: %v", first, err)
	}
	if len(e.Needs) != 1 || e.Needs[0].Content.Status != pagedata.ContentRead || e.Needs[0].Content.Needed == nil || e.Needs[0].Content.Needed.Text != "Merge it" {
		t.Errorf("the next feed begins with the needs %+v, want the content read in between", e)
	}
}

// The end of bunki-core waits until the loop has been told of a content just read,
// so nothing is put after it, and what tells the loop holds no lock the loop wants.
func TestStopWaitsForTheLoopToBeToldOfAContent(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	koto := &contentKoto{answers: []any{saysSomething}, hold: make(chan struct{})}
	w := newSaidByLoop(t, koto, never, func(w *saidByLoop) {
		c := w.srv.contents
		tell := c.changed
		c.changed = func(identity string) {
			close(entered)
			<-release
			tell(identity)
		}
	})
	w.saysOf(pagedata.ContentReading)
	close(koto.hold)
	<-entered
	c := w.srv.contents
	go func() {
		defer close(release)
		for end := time.Now().Add(tooLong); time.Now().Before(end); time.Sleep(time.Millisecond) {
			c.mu.Lock()
			stopping := c.stopping
			c.mu.Unlock()
			if stopping {
				return
			}
		}
		t.Error("the stop never began")
	}()
	w.srv.StopRuns(0)
	if e, _ := w.needsEntry("d1"); len(e.Needs) != 1 || e.Needs[0].Content.Status != pagedata.ContentRead {
		t.Errorf("as the stop returns the entry is %+v, want the content in it", e)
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
