package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// The short times these tests give the needs reads in place of the real ones.
const (
	shortWait = 20 * time.Millisecond
	// never is long enough that nothing set to it happens within a test.
	never = time.Hour
	// tooLong is how long a test waits for something that should happen.
	tooLong = 10 * time.Second
)

// shortNeeds gives srv's needs reads these times, before any is served.
func shortNeeds(srv *Server, limit, slow, rest, keep time.Duration) {
	r := &srv.needReads
	r.limit, r.slow, r.rest, r.keep = limit, slow, rest, keep
}

// slowNeeds stands in for a koto that answers each needs read when the test
// says so, or never. It counts the most reads in flight at once.
type slowNeeds struct {
	started chan *slowRead

	mu            sync.Mutex
	running, most int
}

// slowRead is one read of slowNeeds: it ends with the answer the test sends,
// or when its context ends.
type slowRead struct {
	anchor string
	answer chan string
	ended  chan error
}

func newSlowNeeds() *slowNeeds { return &slowNeeds{started: make(chan *slowRead, 64)} }

func (k *slowNeeds) Needs(ctx context.Context, a kotorun.Anchor) (kotorun.Result, error) {
	k.mu.Lock()
	k.running++
	k.most = max(k.most, k.running)
	k.mu.Unlock()
	defer func() {
		k.mu.Lock()
		k.running--
		k.mu.Unlock()
	}()
	read := &slowRead{anchor: a.Arg(), answer: make(chan string), ended: make(chan error, 1)}
	k.started <- read
	select {
	case raiser := <-read.answer:
		read.ended <- nil
		return kotorun.Result{Stdout: []byte(raisedBy(a.Arg(), raiser))}, nil
	case <-ctx.Done():
		read.ended <- ctx.Err()
		return kotorun.Result{}, ctx.Err()
	}
}

// next is the next read to start, which must be a's.
func (k *slowNeeds) next(t *testing.T, a string) *slowRead {
	t.Helper()
	select {
	case read := <-k.started:
		if read.anchor != a {
			t.Fatalf("koto read %s, want %s", read.anchor, a)
		}
		return read
	case <-time.After(tooLong):
		t.Fatalf("koto never read %s", a)
	}
	return nil
}

// none fails when a read has started that the test hasn't taken.
func (k *slowNeeds) none(t *testing.T, why string) {
	t.Helper()
	select {
	case read := <-k.started:
		t.Fatalf("%s: koto read %s", why, read.anchor)
	default:
	}
}

// slowServer lists one task per id, its session's id s-<id>.
func slowServer(koto *slowNeeds, ids ...string) (*Server, http.Handler) {
	sessions := map[string]string{}
	for _, id := range ids {
		sessions[id] = "s-" + id
	}
	srv := testServer(nil, sessionSource{sessions}, &conversations{}, nil)
	srv.SetNeeds(koto)
	return srv, srv.Handler()
}

// ask makes one needs request for task id and fails unless it's answered want.
// It gives the raiser of the one need a 200 holds.
func ask(t *testing.T, h http.Handler, id string, want int) string {
	t.Helper()
	rec := <-serve(context.Background(), h, "/api/tasks/"+id+"/needs")
	if rec.Code != want {
		t.Fatalf("needs of %s got %d %q, want %d", id, rec.Code, rec.Body.String(), want)
	}
	if want == http.StatusAccepted && rec.Body.Len() != 0 {
		t.Fatalf("a 202 came with %q, want no body", rec.Body.String())
	}
	if want != http.StatusOK {
		return ""
	}
	doc := needsDoc(t, rec)
	if doc.Status != pagedata.NeedsOK || len(doc.Needs) != 1 {
		t.Fatalf("needs of %s = %+v, want ok with one need", id, doc)
	}
	return doc.Needs[0].RaisedBy.Name
}

// settle waits until no needs read runs.
func settle(t *testing.T, srv *Server) {
	t.Helper()
	eventually(t, "the needs reads to end", func() bool {
		srv.needReads.mu.Lock()
		defer srv.needReads.mu.Unlock()
		return len(srv.needReads.reads) == 0
	})
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(tooLong); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("waited %s for %s", tooLong, what)
		}
	}
}

// A koto slower than the page's request: the requests get 202, the read goes
// on with none of them waiting, and the need comes with the next request. A
// second window, or a reload, gets the same answer during the rest, and koto
// isn't run for it.
func TestASlowNeedsReadIsAnsweredToALaterRequest(t *testing.T) {
	koto := newSlowNeeds()
	srv, h := slowServer(koto, "a")
	shortNeeds(srv, never, shortWait, never, never)
	ask(t, h, "a", http.StatusAccepted)
	read := koto.next(t, "anchor-s-a")
	ask(t, h, "a", http.StatusAccepted)
	koto.none(t, "a request while the read ran")

	read.answer <- "anchor-first"
	settle(t, srv)
	for range 3 {
		if got := ask(t, h, "a", http.StatusOK); got != "anchor-first" {
			t.Fatalf("the need is %s's, want anchor-first's", got)
		}
	}
	koto.none(t, "during the rest")
	// The raiser the answer named may be read by name.
	if _, ok := srv.raisers.lookup("a", "anchor-first"); !ok {
		t.Fatal("a kept answer didn't record its raiser")
	}
}

// A koto that never answers: the read ends at its limit, the page is told the
// needs can't be read, and the slots are free again.
func TestANeedsReadThatNeverEndsIsCutAndFreesItsSlot(t *testing.T) {
	koto := newSlowNeeds()
	srv, h := slowServer(koto, "a", "b", "c", "d")
	shortNeeds(srv, 25*shortWait, shortWait, never, never)
	for _, id := range []string{"a", "b"} {
		ask(t, h, id, http.StatusAccepted)
		read := koto.next(t, "anchor-s-"+id)
		defer func() {
			if err := <-read.ended; !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("the read of %s ended with %v, want its limit", id, err)
			}
		}()
	}
	settle(t, srv)
	for _, id := range []string{"a", "b"} {
		doc := needsDoc(t, <-serve(context.Background(), h, "/api/tasks/"+id+"/needs"))
		if doc.Status != pagedata.NeedsUnreadable {
			t.Fatalf("needs of %s = %+v, want unreadable", id, doc)
		}
	}
	for _, id := range []string{"c", "d"} {
		ask(t, h, id, http.StatusAccepted)
		koto.next(t, "anchor-s-"+id)
	}
	srv.StopRuns(0)
}

// An older read is held up, what it read changes, and a newer request comes:
// it joins the older read rather than overtaking it. Once the newer read has
// begun, the older answer is never given again.
func TestAnOlderNeedsAnswerNeverFollowsANewerOne(t *testing.T) {
	koto := newSlowNeeds()
	srv, h := slowServer(koto, "a")
	shortNeeds(srv, never, shortWait, 0, never)
	ask(t, h, "a", http.StatusAccepted)
	older := koto.next(t, "anchor-s-a")
	ask(t, h, "a", http.StatusAccepted)
	koto.none(t, "a newer request while the older read ran")
	older.answer <- "anchor-old"
	settle(t, srv)
	if got := ask(t, h, "a", http.StatusOK); got != "anchor-old" {
		t.Fatalf("got %s's need, want anchor-old's", got)
	}

	ask(t, h, "a", http.StatusAccepted)
	newer := koto.next(t, "anchor-s-a")
	ask(t, h, "a", http.StatusAccepted)
	newer.answer <- "anchor-new"
	settle(t, srv)
	if got := ask(t, h, "a", http.StatusOK); got != "anchor-new" {
		t.Fatalf("got %s's need after the newer read, want anchor-new's", got)
	}
}

// With both slots taken by slow reads, the sessions that found none wait in
// line, each once however often it's asked for, and core starts their reads
// itself, in turn, as slots free. A session read before goes behind them.
func TestSlowNeedsReadsTakeTurns(t *testing.T) {
	koto := newSlowNeeds()
	srv, h := slowServer(koto, "a", "b", "c", "d")
	shortNeeds(srv, never, shortWait, 0, never)
	ask(t, h, "a", http.StatusAccepted)
	a := koto.next(t, "anchor-s-a")
	ask(t, h, "b", http.StatusAccepted)
	b := koto.next(t, "anchor-s-b")
	for range 3 {
		ask(t, h, "c", http.StatusServiceUnavailable)
		ask(t, h, "d", http.StatusServiceUnavailable)
	}
	if n := len(srv.needReads.line); n != 2 {
		t.Fatalf("%d reads wait in line for two sessions", n)
	}

	a.answer <- "anchor-x"
	c := koto.next(t, "anchor-s-c")
	ask(t, h, "a", http.StatusOK)
	ask(t, h, "a", http.StatusServiceUnavailable)
	b.answer <- "anchor-x"
	d := koto.next(t, "anchor-s-d")
	c.answer <- "anchor-x"
	again := koto.next(t, "anchor-s-a")
	d.answer <- "anchor-x"
	again.answer <- "anchor-x"
	settle(t, srv)
	koto.none(t, "with nothing left in line")
	if koto.most > NeedsSlots {
		t.Fatalf("%d needs reads ran at once, want at most %d", koto.most, NeedsSlots)
	}
}

// A page whose timers a browser holds to one a minute asks once, finds no
// slot, and asks again only a minute or more later: its place in line is kept
// and so is the answer, however quick the read was. The page's own times fit
// the core's.
func TestASeldomAskedNeedsReadStillGetsItsAnswer(t *testing.T) {
	const slowestPoll = time.Minute
	if NeedsKept < 2*slowestPoll {
		t.Errorf("NeedsKept is %s, want two of the slowest polls", NeedsKept)
	}
	// NEEDS_CYCLE_MAX_MS and FETCH_TIMEOUT_MS in ui/src.
	if NeedsRest <= 7*time.Second || NeedsWait >= 4*time.Second {
		t.Errorf("NeedsRest %s isn't over the page's 7-second cycle, or NeedsWait %s not under its 4-second limit", NeedsRest, NeedsWait)
	}

	koto := newSlowNeeds()
	srv, h := slowServer(koto, "a", "b", "seldom")
	// The seldom asked read is quick, and the times are too long to pass.
	shortNeeds(srv, never, shortWait, 0, never)
	for _, id := range []string{"a", "b"} {
		ask(t, h, id, http.StatusAccepted)
	}
	first := <-koto.started
	<-koto.started
	ask(t, h, "seldom", http.StatusServiceUnavailable)
	srv.needReads.slow = never
	first.answer <- "anchor-x"
	koto.next(t, "anchor-s-seldom").answer <- "anchor-y"
	eventually(t, "the answer to be kept", func() bool {
		srv.needReads.mu.Lock()
		defer srv.needReads.mu.Unlock()
		return srv.needReads.kept["anchor-s-seldom"] != nil
	})
	if got := ask(t, h, "seldom", http.StatusOK); got != "anchor-y" {
		t.Fatalf("the seldom asked session got %s's need, want anchor-y's", got)
	}
	koto.none(t, "for an answer that was kept")
	srv.StopRuns(0)
}

// Kept answers are one for each session and go once their time is up.
func TestKeptNeedsAnswersAreBounded(t *testing.T) {
	koto := newSlowNeeds()
	srv, h := slowServer(koto, "a", "b")
	shortNeeds(srv, never, shortWait, 0, 10*shortWait)
	kept := func() int {
		srv.needReads.mu.Lock()
		defer srv.needReads.mu.Unlock()
		return len(srv.needReads.kept)
	}
	for range 3 {
		for _, id := range []string{"a", "b"} {
			// A kept answer not yet given may come first.
			for rec := <-serve(context.Background(), h, "/api/tasks/"+id+"/needs"); rec.Code != http.StatusAccepted; {
				rec = <-serve(context.Background(), h, "/api/tasks/"+id+"/needs")
			}
			koto.next(t, "anchor-s-"+id).answer <- "anchor-x"
			settle(t, srv)
		}
	}
	eventually(t, "the kept answers to go", func() bool { return kept() == 0 })
}

// An older answer's time running out doesn't take a newer one with it.
func TestANewerKeptAnswerOutlivesTheOlderOnesTime(t *testing.T) {
	r := newNeedReads()
	older, newer := &sharedRead[needs.Answer]{}, &sharedRead[needs.Answer]{}
	r.mu.Lock()
	r.keep = shortWait
	r.keepAnswer("a", older)
	r.keepAnswer("b", older)
	r.keep = never
	r.keepAnswer("a", newer)
	r.mu.Unlock()
	kept := func(key string) *sharedRead[needs.Answer] {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.kept[key]
	}
	eventually(t, "the older answer to go", func() bool { return kept("b") == nil })
	time.Sleep(2 * shortWait)
	if kept("a") != newer {
		t.Fatal("the newer answer went when the older one's time was up")
	}
}

// A session gone from the list, or shown by no window any more, isn't asked
// for again, so after the time an answer is kept it leaves the line unread.
func TestALineLeavesOutWhatNobodyAsksForAnyMore(t *testing.T) {
	koto := newSlowNeeds()
	srv, h := slowServer(koto, "a", "b", "gone", "here")
	shortNeeds(srv, never, shortWait, 0, never)
	for _, id := range []string{"a", "b"} {
		ask(t, h, id, http.StatusAccepted)
	}
	first := <-koto.started
	<-koto.started
	ask(t, h, "gone", http.StatusServiceUnavailable)
	ask(t, h, "here", http.StatusServiceUnavailable)
	srv.needReads.mu.Lock()
	srv.needReads.line[0].asked = time.Now().Add(-never)
	srv.needReads.mu.Unlock()
	first.answer <- "anchor-x"
	koto.next(t, "anchor-s-here")
	srv.needReads.mu.Lock()
	left := len(srv.needReads.line)
	srv.needReads.mu.Unlock()
	if left != 0 {
		t.Fatalf("%d reads still wait in line", left)
	}
	srv.StopRuns(0)
}

// Two reads that never end hold both slots until they're cut, and the sessions
// in line are read then. A read core starts from the line has the limit any
// other has, and bunki stopping ends it and starts none of those still waiting.
func TestReadsFromTheLineEndAtTheLimitAndTheStop(t *testing.T) {
	koto := newSlowNeeds()
	srv, h := slowServer(koto, "a", "b", "c", "d", "e", "f")
	shortNeeds(srv, 50*shortWait, shortWait, never, never)
	for _, id := range []string{"a", "b"} {
		ask(t, h, id, http.StatusAccepted)
	}
	for _, id := range []string{"c", "d"} {
		ask(t, h, id, http.StatusServiceUnavailable)
	}
	var reads []*slowRead
	for range 4 {
		select {
		case read := <-koto.started:
			reads = append(reads, read)
		case <-time.After(tooLong):
			t.Fatalf("koto started %d reads, want 4", len(reads))
		}
	}
	for _, read := range reads {
		if err := <-read.ended; !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("the read of %s ended with %v, want its limit", read.anchor, err)
		}
	}
	settle(t, srv)

	srv, h = slowServer(koto, "a", "b", "c", "d", "e", "f")
	shortNeeds(srv, never, shortWait, never, never)
	for _, id := range []string{"a", "b"} {
		ask(t, h, id, http.StatusAccepted)
	}
	first, second := <-koto.started, <-koto.started
	for _, id := range []string{"c", "d", "e"} {
		ask(t, h, id, http.StatusServiceUnavailable)
	}
	first.answer <- "anchor-x"
	fromLine := koto.next(t, "anchor-s-c")
	began := time.Now()
	srv.StopRuns(0)
	if took := time.Since(began); took > ShutdownLimit {
		t.Fatalf("StopRuns took %s, past %s", took, ShutdownLimit)
	}
	for _, read := range []*slowRead{second, fromLine} {
		if err := <-read.ended; !errors.Is(err, context.Canceled) {
			t.Fatalf("the read of %s ended with %v at the stop, want it cancelled", read.anchor, err)
		}
	}
	koto.none(t, "after the stop")
}

// While a top's next answer is slow to come, or waits for a slot, its last
// raisers stay readable, so their needs keep their stop marks; one that had
// expired doesn't return.
func TestASlowNeedsReadKeepsTheLastRaisers(t *testing.T) {
	c := &clock{at: time.Unix(1_800_000_000, 0)}
	koto := newSlowNeeds()
	srv, h := slowServer(koto, "a", "other", "inline")
	srv.raisers = newRaiserNames(c.now)
	shortNeeds(srv, never, shortWait, 0, never)
	srv.raisers.record("a", sessionNames(t, "anchor-x"))
	srv.raisers.record("b", sessionNames(t, "anchor-x"))
	srv.raisers.record("inline", sessionNames(t, "anchor-x"))
	c.add(RaiserTTL - time.Second)
	ask(t, h, "a", http.StatusAccepted)
	ask(t, h, "other", http.StatusAccepted)
	ask(t, h, "inline", http.StatusServiceUnavailable)
	c.add(RaiserTTL - time.Second)
	for _, top := range []string{"a", "inline"} {
		if _, ok := srv.raisers.lookup(top, "anchor-x"); !ok {
			t.Fatalf("the raiser of %s expired while the next answer was slow to come", top)
		}
	}
	if _, ok := srv.raisers.lookup("b", "anchor-x"); ok {
		t.Fatal("another top's raiser was kept too")
	}
	c.add(time.Second)
	ask(t, h, "a", http.StatusAccepted)
	if _, ok := srv.raisers.lookup("a", "anchor-x"); ok {
		t.Fatal("a raiser that had expired came back")
	}
	srv.StopRuns(0)
}

// Only the needs reads are slow ones: every other koto read is cut at
// kotorun.Timeout, keeps nothing and has no line.
func TestOnlyNeedsReadsGetTheLongerLimit(t *testing.T) {
	srv := testServer(nil, sessionSource{}, &conversations{}, nil)
	got := []time.Duration{srv.stepReads.limit, srv.waitReads.limit, srv.modeReads.limit, srv.stepReads.keep, srv.waitReads.keep, srv.modeReads.keep}
	if want := []time.Duration{kotorun.Timeout, kotorun.Timeout, kotorun.Timeout, 0, 0, 0}; !slices.Equal(got, want) {
		t.Fatalf("the steps, wait and mode reads' limits and keeping are %v, want %v", got, want)
	}
	r := &srv.needReads
	got = []time.Duration{r.limit, r.slow, r.rest, r.keep}
	if want := []time.Duration{kotorun.NeedsTimeout, NeedsWait, NeedsRest, NeedsKept}; !slices.Equal(got, want) {
		t.Fatalf("the needs reads' times are %v, want %v", got, want)
	}
}
