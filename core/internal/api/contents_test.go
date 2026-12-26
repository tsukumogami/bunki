package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

const (
	treeA = "anchor-a"
	treeB = "anchor-b"
)

// Two asks of treeA, by identity.
const (
	askOne = treeA + "/000000000001"
	askTwo = treeA + "/000000000002"
)

var (
	saysSomething = kotorun.Result{Stdout: []byte(`{"needed":"Merge it","question":"Ship it?"}`)}
	saysNothing   = kotorun.Result{ExitCode: 2, Stdout: []byte(`{"code":"decision_not_found"}`)}
	mustNotShow   = kotorun.Result{Stdout: []byte(`{"question":"Ship it?","must_show":1}`)}
)

// contentKoto stands in for koto's content read. It counts the runs per
// identity and notes whether two were ever in flight at once. answers are
// given in turn, the last one again and again. With hold set, a run waits for
// it to close or for its context to end.
type contentKoto struct {
	mu      sync.Mutex
	runs    map[string]int
	answers []any // kotorun.Result or error
	given   int
	flying  int
	overlap bool
	hold    chan struct{}
	ended   []error
}

func (k *contentKoto) Content(ctx context.Context, id kotorun.NeedID) (kotorun.Result, error) {
	k.mu.Lock()
	if k.runs == nil {
		k.runs = map[string]int{}
	}
	k.runs[id.Arg()]++
	k.flying++
	k.overlap = k.overlap || k.flying > 1
	answer := k.answers[min(k.given, len(k.answers)-1)]
	k.given++
	hold := k.hold
	k.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
		}
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.flying--
	k.ended = append(k.ended, ctx.Err())
	if err := ctx.Err(); err != nil {
		return kotorun.Result{}, err
	}
	if err, bad := answer.(error); bad {
		return kotorun.Result{}, err
	}
	return answer.(kotorun.Result), nil
}

func (k *contentKoto) ran(id string) int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.runs[id]
}

// askList is koto's needs answer listing ids, each raised age ago.
type askList struct {
	ids     []string
	age     time.Duration
	partial bool
	unread  bool
}

func (l askList) Needs(_ context.Context, a kotorun.Anchor) (kotorun.Result, error) {
	var items []string
	for _, id := range l.ids {
		items = append(items, fmt.Sprintf(`{"identity":%q,"question":"Ship it?","raised_by":%q,"age_seconds":%d,"waiting_on":"person:owner","kind":"open"}`,
			id, a.Arg(), int(l.age.Seconds())))
	}
	covered := fmt.Sprintf(`"covered":[%q],`, a.Arg())
	if l.partial {
		covered = ""
	}
	unread := ""
	if l.unread {
		unread = `{"session":"another","reason":"locked"}`
	}
	return kotorun.Result{Stdout: []byte(`{"v":1,"items":[` + strings.Join(items, ",") + `],"unread":[` + unread + `],` + covered + `"limits":[]}`)}, nil
}

// contentsRig is a needContents on a clock the test moves, with a second look
// short enough to wait for.
type contentsRig struct {
	*needContents
	t     *testing.T
	koto  *contentKoto
	clock sync.Mutex
	at    time.Time
}

func newContentsRig(t *testing.T, koto *contentKoto) *contentsRig {
	r := &contentsRig{needContents: newNeedContents(), t: t, koto: koto, at: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	r.needContents.koto = koto
	r.second = 50 * time.Millisecond
	r.now = func() time.Time {
		r.clock.Lock()
		defer r.clock.Unlock()
		return r.at
	}
	t.Cleanup(r.stop)
	return r
}

func (r *contentsRig) pass(d time.Duration) {
	r.clock.Lock()
	defer r.clock.Unlock()
	r.at = r.at.Add(d)
}

// hears gives the rig one needs answer for tree, as the route does.
func (r *contentsRig) hears(tree string, l askList) {
	r.t.Helper()
	id, err := niwarun.NewSessionID(strings.TrimPrefix(tree, "anchor-"))
	if err != nil {
		r.t.Fatal(err)
	}
	a := needs.Run(context.Background(), l, kotorun.AnchorFor(id))
	if a.Status != pagedata.NeedsOK || len(a.Asks) != len(l.ids) {
		r.t.Fatalf("the answer = %+v, want ok with %d asks", a, len(l.ids))
	}
	r.heard(context.Background(), tree, a)
}

// settled waits until no read runs or waits in line.
func (r *contentsRig) settled() {
	r.t.Helper()
	eventually(r.t, "the content reads to end", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return !r.reading && len(r.line) == 0
	})
}

func (r *contentsRig) status(id string) string {
	doc := []pagedata.Need{{Identity: id}}
	r.fill(doc)
	return doc[0].Content.Status
}

func (r *contentsRig) want(id, status string, runs int) {
	r.t.Helper()
	if got, ran := r.status(id), r.koto.ran(id); got != status || ran != runs {
		r.t.Fatalf("%s is %s after %d koto runs, want %s after %d", id, got, ran, status, runs)
	}
}

// A content koto gave and one bunki can't show are each read once, however often
// the ask is listed and however long that goes on.
func TestAContentIsReadOncePerAsk(t *testing.T) {
	for _, c := range []struct {
		name   string
		answer kotorun.Result
		want   string
	}{
		{"read", saysSomething, pagedata.ContentRead},
		{"not shown", mustNotShow, pagedata.ContentNotShown},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newContentsRig(t, &contentKoto{answers: []any{c.answer}})
			for range 5 {
				r.hears(treeA, askList{ids: []string{askOne}, age: time.Hour})
				r.settled()
				r.pass(2 * ContentRetry)
			}
			r.want(askOne, c.want, 1)
		})
	}
}

// An ask may be listed before its content is stored, so having none is looked at
// once more, however old the ask, and what that finds is final.
func TestAnAskWithNoContentGetsOneSecondLook(t *testing.T) {
	for _, c := range []struct {
		name   string
		age    time.Duration
		second kotorun.Result
		want   string
	}{
		{"it's there by then", 0, saysSomething, pagedata.ContentRead},
		{"still none", 0, saysNothing, pagedata.ContentNone},
		{"an old ask's is there by then", time.Hour, saysSomething, pagedata.ContentRead},
		{"an old ask still has none", time.Hour, saysNothing, pagedata.ContentNone},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newContentsRig(t, &contentKoto{answers: []any{saysNothing, c.second}})
			r.hears(treeA, askList{ids: []string{askOne}, age: c.age})
			r.settled()
			eventually(t, "the second look", func() bool { return r.koto.ran(askOne) == 2 })
			r.settled()
			for range 3 {
				r.pass(2 * ContentRetry)
				r.hears(treeA, askList{ids: []string{askOne}, age: time.Hour})
				r.settled()
			}
			time.Sleep(3 * r.second)
			r.want(askOne, c.want, 2)
		})
	}
}

// Between the two looks an ask just raised says it's being read, since its
// content may be on its way, and an older one that it has none.
func TestAnAskAwaitingItsSecondLook(t *testing.T) {
	r := newContentsRig(t, &contentKoto{answers: []any{saysNothing}})
	r.second = time.Hour
	r.hears(treeA, askList{ids: []string{askOne}})
	r.hears(treeB, askList{ids: []string{askTwo}, age: time.Hour})
	r.settled()
	r.want(askOne, pagedata.ContentReading, 1)
	r.want(askTwo, pagedata.ContentNone, 1)
}

// The times themselves, since the tests here move the clock by them or shorten
// them.
func TestTheContentTimes(t *testing.T) {
	c := newNeedContents()
	if c.second != time.Minute || c.retry < 5*time.Minute {
		t.Fatalf("a second look after %v and a retry after %v, want 1m and at least 5m", c.second, c.retry)
	}
}

// A failed read is tried again by the first answer five minutes or more after
// the failure, and by nothing before it.
func TestAFailedContentReadIsTriedAgainAfterFiveMinutes(t *testing.T) {
	refused := kotorun.Result{ExitCode: 3}
	r := newContentsRig(t, &contentKoto{answers: []any{errors.New("cut"), refused, saysSomething}})
	list := askList{ids: []string{askOne}, age: time.Hour}
	r.hears(treeA, list)
	r.settled()
	r.pass(ContentRetry - time.Second)
	r.hears(treeA, list)
	r.settled()
	r.want(askOne, pagedata.ContentUnreadable, 1)

	r.pass(time.Second)
	r.want(askOne, pagedata.ContentUnreadable, 1) // no timer of its own
	r.hears(treeA, list)
	r.settled()
	r.want(askOne, pagedata.ContentUnreadable, 2)

	r.pass(ContentRetry - time.Second) // counted from the later failure
	r.hears(treeA, list)
	r.settled()
	r.want(askOne, pagedata.ContentUnreadable, 2)
	r.pass(time.Second)
	r.hears(treeA, list)
	r.settled()
	r.want(askOne, pagedata.ContentRead, 3)
}

// A second look that fails is a failed read like any other, also for an older
// ask that said it had none: it's tried again five minutes later, and what that
// finds is final, with no further second look.
func TestAFailedSecondLookIsTriedAgain(t *testing.T) {
	r := newContentsRig(t, &contentKoto{answers: []any{saysNothing, errors.New("cut"), saysNothing}})
	r.second = 200 * time.Millisecond
	list := askList{ids: []string{askOne}, age: time.Hour}
	r.hears(treeA, list)
	r.settled()
	r.want(askOne, pagedata.ContentNone, 1)
	eventually(t, "the second look", func() bool { return r.koto.ran(askOne) == 2 })
	r.settled()
	r.pass(ContentRetry - time.Second)
	r.hears(treeA, list)
	r.settled()
	r.want(askOne, pagedata.ContentUnreadable, 2)

	r.pass(time.Second)
	r.hears(treeA, list)
	r.settled()
	r.want(askOne, pagedata.ContentNone, 3)
	r.pass(2 * ContentRetry)
	r.hears(treeA, list)
	time.Sleep(2 * r.second)
	r.settled()
	r.want(askOne, pagedata.ContentNone, 3)
}

// Many asks are read one after another, and no answer waits for them.
func TestContentsAreReadOneAtATime(t *testing.T) {
	koto := &contentKoto{answers: []any{saysSomething}, hold: make(chan struct{})}
	r := newContentsRig(t, koto)
	r.hears(treeA, askList{ids: []string{askOne, askTwo}, age: time.Hour})
	r.hears(treeB, askList{ids: []string{treeB + "/000000000001"}, age: time.Hour})
	eventually(t, "the first read", func() bool { return koto.ran(askOne) == 1 })
	r.want(askTwo, pagedata.ContentReading, 0)
	close(koto.hold)
	r.settled()
	for _, id := range []string{askOne, askTwo, treeB + "/000000000001"} {
		r.want(id, pagedata.ContentRead, 1)
	}
	if koto.overlap {
		t.Fatal("two content reads ran at once")
	}
}

// Only a complete answer without the ask drops it, and only once every tree
// that listed it has given one.
func TestAContentIsDroppedOnlyByACompleteAnswer(t *testing.T) {
	r := newContentsRig(t, &contentKoto{answers: []any{saysSomething}})
	list := askList{ids: []string{askOne}, age: time.Hour}
	r.hears(treeA, list)
	r.hears(treeB, list)
	r.settled()

	// Each kind of partial answer on its own: a family koto didn't list, and a
	// session it couldn't read.
	r.hears(treeB, askList{partial: true})
	r.hears(treeA, askList{partial: true})
	r.want(askOne, pagedata.ContentRead, 1)
	r.hears(treeB, askList{unread: true})
	r.hears(treeA, askList{unread: true})
	r.want(askOne, pagedata.ContentRead, 1)
	r.heard(context.Background(), treeA, needs.Answer{Status: pagedata.NeedsUnreadable})
	r.want(askOne, pagedata.ContentRead, 1)
	r.hears(treeA, askList{})
	r.want(askOne, pagedata.ContentRead, 1) // treeB still lists it

	r.hears(treeB, askList{})
	r.want(askOne, pagedata.ContentReading, 1)
	r.hears(treeA, list) // listed anew, so read anew
	r.settled()
	r.want(askOne, pagedata.ContentRead, 2)
}

// An ask that went while its read ran keeps nothing of it.
func TestAReadOfADroppedAskIsThrownAway(t *testing.T) {
	koto := &contentKoto{answers: []any{saysSomething}, hold: make(chan struct{})}
	r := newContentsRig(t, koto)
	r.hears(treeA, askList{ids: []string{askOne}, age: time.Hour})
	eventually(t, "the read", func() bool { return koto.ran(askOne) == 1 })
	r.hears(treeA, askList{})
	close(koto.hold)
	r.settled()
	r.want(askOne, pagedata.ContentReading, 1)
}

// Stopping ends the read in flight, waits for it, and starts no other: not
// the asks in line, not a second look, not a later answer's.
func TestStoppingEndsTheContentReads(t *testing.T) {
	koto := &contentKoto{answers: []any{saysSomething}, hold: make(chan struct{})}
	r := newContentsRig(t, koto)
	r.hears(treeA, askList{ids: []string{askOne, askTwo}, age: time.Hour})
	eventually(t, "the read", func() bool { return koto.ran(askOne) == 1 })
	r.stop()
	if len(koto.ended) != 1 || !errors.Is(koto.ended[0], context.Canceled) {
		t.Fatalf("the read ended with %v, want one cancelled before stop returned", koto.ended)
	}
	r.hears(treeB, askList{ids: []string{treeB + "/000000000001"}})
	if n := len(koto.runs); n != 1 {
		t.Fatalf("koto was run for %d asks, want 1", n)
	}
	r.want(askOne, pagedata.ContentReading, 1) // a stopped read says nothing

	again := newContentsRig(t, &contentKoto{answers: []any{saysNothing}})
	again.hears(treeA, askList{ids: []string{askOne}})
	again.settled()
	again.stop()
	time.Sleep(3 * again.second)
	again.want(askOne, pagedata.ContentReading, 1)
}

// Past the most asks kept, and without a koto, a content is unreadable
// rather than reading for ever.
func TestAContentThatCantBeKeptIsUnreadable(t *testing.T) {
	r := newContentsRig(t, &contentKoto{answers: []any{saysSomething}})
	r.kept = 1
	r.hears(treeA, askList{ids: []string{askOne, askTwo}, age: time.Hour})
	r.settled()
	r.want(askOne, pagedata.ContentRead, 1)
	r.want(askTwo, pagedata.ContentUnreadable, 0)

	// An ask no answer has listed for a while makes room for a new one, and one
	// still listed doesn't.
	r.pass(ContentUnheard - time.Second)
	r.hears(treeB, askList{ids: []string{askTwo}, age: time.Hour})
	r.want(askTwo, pagedata.ContentUnreadable, 0)
	r.pass(time.Second)
	r.hears(treeA, askList{ids: []string{askTwo, askOne}, age: time.Hour})
	r.settled()
	r.want(askOne, pagedata.ContentRead, 1)
	r.want(askTwo, pagedata.ContentUnreadable, 0)
	r.pass(ContentUnheard)
	r.hears(treeB, askList{ids: []string{askTwo}, age: time.Hour})
	r.settled()
	r.want(askTwo, pagedata.ContentRead, 1)

	bare := &contentsRig{needContents: newNeedContents(), t: t, koto: &contentKoto{}}
	bare.hears(treeA, askList{ids: []string{askOne}})
	bare.want(askOne, pagedata.ContentUnreadable, 0)
}

// The needs route serves the list without waiting for a content, and no
// request starts one again.
func TestTheNeedsRouteNeverWaitsForAContent(t *testing.T) {
	koto := newHeldNeeds()
	koto.started = make(chan string, 4096)
	srv, h, _ := needsServer(map[string]string{"t": "a"}, koto)
	contents := &contentKoto{answers: []any{saysSomething}, hold: make(chan struct{})}
	srv.SetContents(contents)
	defer srv.StopRuns(0)
	koto.release(treeA)
	get := func() pagedata.Need {
		t.Helper()
		doc := needsDoc(t, <-serve(context.Background(), h, "/api/tasks/t/needs"))
		if len(doc.Needs) != 1 {
			t.Fatalf("needs = %+v, want one", doc)
		}
		return doc.Needs[0]
	}
	if got := get().Content.Status; got != pagedata.ContentReading {
		t.Fatalf("the content is %s while its read runs, want reading", got)
	}
	close(contents.hold)
	eventually(t, "the content", func() bool { return get().Content.Status == pagedata.ContentRead })
	for range 5 {
		get()
	}
	if got := get().Content; got.Needed == nil || got.Needed.Text != "Merge it" {
		t.Fatalf("the content = %+v, want what's needed", got)
	}
	if ran := contents.ran(askOne); ran != 1 {
		t.Fatalf("koto read the content %d times, want 1", ran)
	}
}
