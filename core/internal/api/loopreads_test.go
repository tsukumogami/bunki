package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/steps"
	"github.com/tsukumogami/bunki/core/internal/watch"
)

// These tests ask for reads as the watch loop does, beside the page's requests.

type needsRead = watch.Read[needs.Answer]

func anchorOf(t *testing.T, id string) kotorun.Anchor {
	t.Helper()
	sid, err := niwarun.NewSessionID("s-" + id)
	if err != nil {
		t.Fatal(err)
	}
	return kotorun.AnchorFor(sid)
}

// loopAsks has srv tell the channel it returns of a read of id's tree.
func loopAsks(t *testing.T, srv *Server, id string, after int) (told chan needsRead, back func() bool) {
	t.Helper()
	told = make(chan needsRead, 2)
	back = srv.askNeeds(context.Background(), anchorOf(t, id), after, func(r needsRead) { told <- r })
	if back == nil {
		t.Fatalf("the loop's ask for %s wasn't taken", id)
	}
	return told, back
}

// loopGets is what the loop is told, which must be the one need raiser raised.
func loopGets(t *testing.T, told chan needsRead, raiser string) needsRead {
	t.Helper()
	select {
	case r := <-told:
		if r.Answer.Status != pagedata.NeedsOK || len(r.Answer.Needs) != 1 || r.Answer.Needs[0].RaisedBy.Name != raiser {
			t.Fatalf("the loop is told %+v, want %s's need", r.Answer, raiser)
		}
		return r
	case <-time.After(tooLong):
		t.Fatalf("the loop is never told of %s's need", raiser)
	}
	return needsRead{}
}

// needSlow sets how long a needs read has to take to count as slow.
func needSlow(srv *Server, slow time.Duration) {
	srv.needReads.mu.Lock()
	defer srv.needReads.mu.Unlock()
	srv.needReads.slow = slow
}

func inLine(srv *Server) int {
	srv.needReads.mu.Lock()
	defer srv.needReads.mu.Unlock()
	return len(srv.needReads.line)
}

// Whoever asks first, the loop and a request share one koto run, for the needs
// and for the steps.
func TestLoopAndRouteShareOneRead(t *testing.T) {
	for _, loopFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("loop first %v", loopFirst), func(t *testing.T) {
			koto := newSlowNeeds()
			srv, h := slowServer(koto, "a")
			shortNeeds(srv, never, never, never, never)
			joined := make(chan struct{}, 1)
			srv.needJoined = func() { joined <- struct{}{} }
			var told chan needsRead
			var page chan *httptest.ResponseRecorder
			var read *slowRead
			if loopFirst {
				told, _ = loopAsks(t, srv, "a", 0)
				read = koto.next(t, "anchor-s-a")
				page = serve(context.Background(), h, "/api/tasks/a/needs")
				<-joined
			} else {
				page = serve(context.Background(), h, "/api/tasks/a/needs")
				read = koto.next(t, "anchor-s-a")
				told, _ = loopAsks(t, srv, "a", 0)
			}
			read.answer <- "anchor-x"
			if r := loopGets(t, told, "anchor-x"); r.Number != 1 || r.Rest != 0 || r.Ended.Before(r.Began) {
				t.Errorf("the loop is told read %d from %s to %s with a rest of %s", r.Number, r.Began, r.Ended, r.Rest)
			}
			if doc := needsDoc(t, <-page); len(doc.Needs) != 1 || doc.Needs[0].AgeSeconds != 7 {
				t.Errorf("the page gets %+v, want the one need with its age", doc)
			}
			koto.none(t, "for a read the two share")

			lists := newHeldKoto()
			dir := stepsFolder(t)
			srv = testServer(nil, folderSource{map[string]string{"a": dir}}, &conversations{}, nil)
			srv.SetSteps(lists)
			srv.stepJoined = func() { joined <- struct{}{} }
			of, err := kotorun.NewDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			listed := make(chan watch.Read[steps.Answer], 1)
			loop := func() {
				if !srv.askSteps(context.Background(), of, func(r watch.Read[steps.Answer]) { listed <- r }) {
					t.Fatal("the loop's ask for steps wasn't taken")
				}
			}
			if loopFirst {
				loop()
				<-lists.started
				page = serve(context.Background(), srv.Handler(), "/api/tasks/a/steps")
				<-joined
			} else {
				page = serve(context.Background(), srv.Handler(), "/api/tasks/a/steps")
				<-lists.started
				loop()
			}
			lists.release(dir)
			checkRunning(t, stepsDoc(t, <-page), "a")
			if r := <-listed; r.Answer.Status != pagedata.StepsRunning {
				t.Errorf("the loop is told steps %+v", r.Answer)
			}
			if n := lists.calls[dir]; n != 1 {
				t.Errorf("koto listed the folder %d times", n)
			}
		})
	}
}

// The loop's steps read takes one of the route's slots, and none is waited for.
func TestLoopStepsWaitForNoSlot(t *testing.T) {
	lists := newHeldKoto()
	srv := testServer(nil, folderSource{}, &conversations{}, nil)
	srv.SetSteps(lists)
	var dirs []kotorun.Dir
	for range StepSlots + 1 {
		dir, err := kotorun.NewDir(stepsFolder(t))
		if err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, dir)
	}
	told := make(chan watch.Read[steps.Answer], len(dirs))
	for i, dir := range dirs {
		if took := srv.askSteps(context.Background(), dir, func(r watch.Read[steps.Answer]) { told <- r }); took != (i < StepSlots) {
			t.Errorf("ask %d was taken: %v", i+1, took)
		}
	}
	srv.StopRuns(0)
	if len(told) != StepSlots {
		t.Errorf("the loop was told of %d reads, want %d", len(told), StepSlots)
	}
}

// The loop reads a tree again while the page hasn't come for the answer of the
// read before. The page then gets the newer answer, whether it comes while that
// read runs or after, and never the older one after it.
func TestNoRequestGetsAnOlderAnswerAfterTheLoops(t *testing.T) {
	for _, during := range []bool{true, false} {
		t.Run(fmt.Sprintf("asked for during the newer read %v", during), func(t *testing.T) {
			koto := newSlowNeeds()
			srv, h := slowServer(koto, "a")
			shortNeeds(srv, never, shortWait, 0, never)
			joined := make(chan struct{}, 1)
			ask(t, h, "a", http.StatusAccepted)
			older := koto.next(t, "anchor-s-a")
			told, _ := loopAsks(t, srv, "a", 0)
			older.answer <- "anchor-old"
			first := loopGets(t, told, "anchor-old")

			needSlow(srv, never)
			srv.needJoined = func() { joined <- struct{}{} }
			told, _ = loopAsks(t, srv, "a", first.Number)
			newer := koto.next(t, "anchor-s-a")
			var page chan *httptest.ResponseRecorder
			if during {
				page = serve(context.Background(), h, "/api/tasks/a/needs")
				<-joined
			}
			newer.answer <- "anchor-new"
			if second := loopGets(t, told, "anchor-new"); second.Number <= first.Number {
				t.Errorf("the newer read is number %d after %d", second.Number, first.Number)
			}
			if !during {
				page = serve(context.Background(), h, "/api/tasks/a/needs")
			}
			if doc := needsDoc(t, <-page); doc.Needs[0].RaisedBy.Name != "anchor-new" {
				t.Fatalf("the page got %s's need", doc.Needs[0].RaisedBy.Name)
			}
			koto.none(t, "for an answer that was there")

			// It has the newer answer now, so the next one is read anew.
			page = serve(context.Background(), h, "/api/tasks/a/needs")
			koto.next(t, "anchor-s-a").answer <- "anchor-newest"
			if doc := needsDoc(t, <-page); doc.Needs[0].RaisedBy.Name != "anchor-newest" {
				t.Fatalf("after the newer answer the page got %s's need", doc.Needs[0].RaisedBy.Name)
			}
		})
	}
}

// The other order: the loop's read is the older one, held up, and the page asks
// after it. The page joins it, and the loop joins the page's newer one.
func TestNoRequestGetsTheLoopsOlderAnswerAfterItsOwn(t *testing.T) {
	koto := newSlowNeeds()
	srv, h := slowServer(koto, "a")
	shortNeeds(srv, never, shortWait, 0, never)
	told, _ := loopAsks(t, srv, "a", 0)
	older := koto.next(t, "anchor-s-a")
	ask(t, h, "a", http.StatusAccepted)
	koto.none(t, "a newer request while the loop's read ran")
	older.answer <- "anchor-old"
	first := loopGets(t, told, "anchor-old")
	if got := ask(t, h, "a", http.StatusOK); got != "anchor-old" {
		t.Fatalf("the page got %s's need, want anchor-old's", got)
	}

	ask(t, h, "a", http.StatusAccepted)
	newer := koto.next(t, "anchor-s-a")
	told, _ = loopAsks(t, srv, "a", first.Number)
	newer.answer <- "anchor-new"
	if second := loopGets(t, told, "anchor-new"); second.Number <= first.Number {
		t.Errorf("the newer read is number %d after %d", second.Number, first.Number)
	}
	if got := ask(t, h, "a", http.StatusOK); got != "anchor-new" {
		t.Fatalf("the page got %s's need after the newer read, want anchor-new's", got)
	}
}

// An answer that waits for the page's next request is told to the loop too, and
// still waits for the page after that.
func TestTheLoopLeavesThePageItsAnswer(t *testing.T) {
	koto := newSlowNeeds()
	srv, h := slowServer(koto, "a")
	shortNeeds(srv, never, shortWait, 0, never)
	ask(t, h, "a", http.StatusAccepted)
	koto.next(t, "anchor-s-a").answer <- "anchor-x"
	settle(t, srv)
	told, _ := loopAsks(t, srv, "a", 0)
	loopGets(t, told, "anchor-x")
	if got := ask(t, h, "a", http.StatusOK); got != "anchor-x" {
		t.Fatalf("the page got %s's need, want anchor-x's", got)
	}
	koto.none(t, "for an answer that was kept")
}

// koto rests after a slow read of the loop's as after a request's, and the loop
// is told how much of the rest is left. A request in that time gets the answer.
// After it one is read anew, since no request was promised that one.
func TestTheLoopRestsAfterASlowRead(t *testing.T) {
	koto := newSlowNeeds()
	srv, h := slowServer(koto, "a")
	shortNeeds(srv, never, 0, never, 2*never)
	told, _ := loopAsks(t, srv, "a", 0)
	koto.next(t, "anchor-s-a").answer <- "anchor-x"
	first := loopGets(t, told, "anchor-x")
	if first.Rest <= never/2 || first.Rest > never {
		t.Fatalf("as the read ended %s of the rest were left, want %s", first.Rest, never)
	}
	told, _ = loopAsks(t, srv, "a", first.Number)
	if again := loopGets(t, told, "anchor-x"); again.Number != first.Number || again.Rest <= never/2 || again.Rest >= first.Rest {
		t.Errorf("during the rest the loop is told read %d with %s of the rest left, want %d and less than %s", again.Number, again.Rest, first.Number, first.Rest)
	} else if first.Ago < first.Ended.Sub(first.Began) || again.Ago <= first.Ago {
		t.Errorf("the read took %s and is said to have begun %s ago, and later %s ago", first.Ended.Sub(first.Began), first.Ago, again.Ago)
	}
	if got := ask(t, h, "a", http.StatusOK); got != "anchor-x" {
		t.Errorf("during the rest the page got %s's need", got)
	}
	koto.none(t, "during the rest")

	srv, h = slowServer(koto, "a")
	shortNeeds(srv, never, 0, 0, never)
	told, _ = loopAsks(t, srv, "a", 0)
	koto.next(t, "anchor-s-a").answer <- "anchor-x"
	loopGets(t, told, "anchor-x")
	needSlow(srv, never)
	page := serve(context.Background(), h, "/api/tasks/a/needs")
	koto.next(t, "anchor-s-a").answer <- "anchor-y"
	if doc := needsDoc(t, <-page); doc.Needs[0].RaisedBy.Name != "anchor-y" {
		t.Errorf("after the rest the page got %s's need", doc.Needs[0].RaisedBy.Name)
	}
}

// The loop, with many trees and two asks out all the time, can hold both slots.
// A request that found none free still has the next one, and two reads run at
// once at most.
func TestARequestGetsItsTurnBesideTheLoop(t *testing.T) {
	const trees, requests = 20, 6
	koto := newSlowNeeds()
	var ids []string
	for i := range trees + requests {
		ids = append(ids, fmt.Sprintf("t%d", i))
	}
	srv, h := slowServer(koto, ids...)
	shortNeeds(srv, never, never, 0, never)
	var asks atomic.Int64 // The two reads that end with the server are told of at once.
	var next func()
	asked := make(chan struct{}, trees)
	next = func() {
		id := ids[(asks.Add(1)-1)%trees]
		srv.askNeeds(context.Background(), anchorOf(t, id), 0, func(needsRead) {
			next()
			asked <- struct{}{}
		})
	}
	next()
	next()
	running := []*slowRead{<-koto.started, <-koto.started}
	for i := 0; i < requests; i += 2 {
		theirs := ids[trees+i : trees+i+2]
		for _, id := range theirs {
			ask(t, h, id, http.StatusServiceUnavailable)
		}
		// As each of the loop's reads ends, the slot is the next request's, and
		// the loop's next ask waits behind both.
		var reads []*slowRead
		for j, id := range theirs {
			running[j].answer <- "anchor-x"
			reads = append(reads, koto.next(t, "anchor-s-"+id))
			<-asked
		}
		for j, id := range theirs {
			reads[j].answer <- "anchor-y"
			running[j] = <-koto.started
			if got := ask(t, h, id, http.StatusOK); got != "anchor-y" {
				t.Fatalf("the request got %s's need", got)
			}
		}
	}
	if koto.most > NeedsSlots {
		t.Errorf("%d needs reads ran at once, want at most %d", koto.most, NeedsSlots)
	}
	srv.StopRuns(0)
}

// Asks of the loop's and requests are in one line, and two reads run in all.
func TestTwoInAllOverBoth(t *testing.T) {
	koto := newSlowNeeds()
	ids := []string{"a", "b", "c", "d", "e", "f"}
	srv, h := slowServer(koto, ids...)
	shortNeeds(srv, never, never, 0, never)
	var loops []chan needsRead
	for _, id := range ids[:4] {
		told, _ := loopAsks(t, srv, id, 0)
		loops = append(loops, told)
	}
	for _, id := range ids[4:] {
		ask(t, h, id, http.StatusServiceUnavailable)
	}
	srv.needReads.mu.Lock()
	under := len(srv.needReads.reads)
	srv.needReads.mu.Unlock()
	if under != NeedsSlots {
		t.Errorf("%d needs reads were let start, want %d", under, NeedsSlots)
	}
	// Each read ends only once another has started beside it, but for the last.
	running := <-koto.started
	for range ids[1:] {
		next := <-koto.started
		running.answer <- "anchor-x"
		running = next
	}
	running.answer <- "anchor-x"
	for _, told := range loops {
		loopGets(t, told, "anchor-x")
	}
	settle(t, srv)
	if koto.most != NeedsSlots {
		t.Errorf("%d needs reads ran at once at most, want %d", koto.most, NeedsSlots)
	}
}

// The loop takes back an ask no read has started for: koto isn't run for it,
// unless a request waits for the same tree.
func TestTheLoopTakesItsPlaceInLineBack(t *testing.T) {
	koto := newSlowNeeds()
	srv, h := slowServer(koto, "a", "b", "c", "d")
	shortNeeds(srv, never, never, 0, never)
	runs, runsBack := loopAsks(t, srv, "a", 0)
	loopAsks(t, srv, "b", 0)
	first, second := <-koto.started, <-koto.started
	if second.anchor == "anchor-s-a" {
		first, second = second, first
	}
	lone, loneBack := loopAsks(t, srv, "c", 0)
	twin, _ := loopAsks(t, srv, "c", 0)
	shared, sharedBack := loopAsks(t, srv, "d", 0)
	ask(t, h, "d", http.StatusServiceUnavailable)
	if n := inLine(srv); n != 2 {
		t.Fatalf("%d trees wait in line, want 2", n)
	}
	if runsBack() {
		t.Error("the ask of a read that runs was taken back")
	}
	if !loneBack() || loneBack() {
		t.Error("an ask in line is taken back once")
	}
	if n := inLine(srv); n != 2 {
		t.Errorf("%d trees wait in line with another ask for one of them, want 2", n)
	}
	if !sharedBack() || inLine(srv) != 2 {
		t.Error("taking the loop's ask back took the request's place")
	}
	first.answer <- "anchor-x"
	loopGets(t, runs, "anchor-x")
	koto.next(t, "anchor-s-c").answer <- "anchor-y"
	loopGets(t, twin, "anchor-y")
	koto.next(t, "anchor-s-d").answer <- "anchor-z"
	second.answer <- "anchor-x"
	settle(t, srv)
	if got := ask(t, h, "d", http.StatusOK); got != "anchor-z" {
		t.Errorf("the request got %s's need", got)
	}
	if len(lone)+len(shared) != 0 {
		t.Error("the loop was told of an ask it took back")
	}

	a, _ := loopAsks(t, srv, "a", 0)
	loopAsks(t, srv, "b", 0)
	_, back := loopAsks(t, srv, "c", 0)
	one, two := <-koto.started, <-koto.started
	if !back() || inLine(srv) != 0 {
		t.Error("the only ask was taken back and its tree is still in line")
	}
	one.answer <- "anchor-x"
	two.answer <- "anchor-x"
	loopGets(t, a, "anchor-x")
	settle(t, srv)
	koto.none(t, "for a tree nobody asks for")
}

// An ask that waited in line can't be taken back once its read has started, or the
// loop would count it as out no longer and then be told of it.
func TestAnAskWhoseReadStartedIsntTakenBack(t *testing.T) {
	koto := newSlowNeeds()
	srv, _ := slowServer(koto, "a", "b", "c")
	shortNeeds(srv, never, never, 0, never)
	loopAsks(t, srv, "a", 0)
	loopAsks(t, srv, "b", 0)
	first, second := <-koto.started, <-koto.started
	told, back := loopAsks(t, srv, "c", 0)
	first.answer <- "anchor-x"
	read := koto.next(t, "anchor-s-c")
	if back() {
		t.Error("the ask was taken back while its read ran")
	}
	read.answer <- "anchor-y"
	loopGets(t, told, "anchor-y")
	if back() {
		t.Error("the ask was taken back after the loop was told")
	}
	second.answer <- "anchor-x"
	settle(t, srv)
}

// bunki-core stopping waits for the loop to be told of an answer kept for the
// rest, which no read runs for.
func TestStopWaitsForAKeptAnswerToBeTold(t *testing.T) {
	koto := newSlowNeeds()
	srv, _ := slowServer(koto, "a")
	shortNeeds(srv, never, 0, never, 2*never)
	told, _ := loopAsks(t, srv, "a", 0)
	koto.next(t, "anchor-s-a").answer <- "anchor-x"
	first := loopGets(t, told, "anchor-x")
	loop, telling := make(chan struct{}), make(chan struct{})
	srv.askNeeds(context.Background(), anchorOf(t, "a"), first.Number, func(needsRead) {
		close(telling)
		<-loop
	})
	<-telling
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		srv.StopRuns(0)
	}()
	// A stop that didn't wait would be over about now. This is the time it's
	// given to show that, and nothing here fails for taking longer.
	select {
	case <-stopped:
		t.Error("the stop didn't wait for the loop to be told")
	case <-time.After(shortWait):
	}
	close(loop)
	select {
	case <-stopped:
	case <-time.After(tooLong):
		t.Error("the stop never ended")
	}
}

// bunki-core stopping ends the loop's read, tells the loop and waits for that,
// however long the loop takes to come round to it, and takes no ask after.
func TestStopEndsTheLoopsRead(t *testing.T) {
	koto := newSlowNeeds()
	srv, _ := slowServer(koto, "a", "b")
	shortNeeds(srv, never, never, never, never)
	loop := make(chan struct{})
	told := make(chan needsRead, 1)
	srv.askNeeds(context.Background(), anchorOf(t, "a"), 0, func(r needsRead) {
		<-loop
		told <- r
	})
	read := koto.next(t, "anchor-s-a")
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		srv.StopRuns(0)
	}()
	if err := <-read.ended; err == nil {
		t.Error("the loop's read wasn't cancelled")
	}
	settle(t, srv)
	select {
	case <-stopped:
		t.Error("the stop didn't wait for the loop to be told")
	default:
	}
	close(loop)
	select {
	case <-stopped:
	case <-time.After(ShutdownLimit):
		t.Fatalf("the stop took over %s", ShutdownLimit)
	}
	if len(told) != 1 {
		t.Error("the loop wasn't told by the time the stop was done")
	}
	if back := srv.askNeeds(context.Background(), anchorOf(t, "b"), 0, func(needsRead) { t.Error("told after the stop") }); back != nil {
		t.Error("an ask was taken after the stop")
	}
	koto.none(t, "after the stop")
}
