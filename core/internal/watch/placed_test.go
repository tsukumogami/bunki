package watch

import (
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// placesOf are n places, whose ids start with name and are as long as real ones.
func placesOf(name string, n int) []transcript.CallPlace {
	out := make([]transcript.CallPlace, n)
	for i := range out {
		out[i].ID = fmt.Sprintf("%s%0*d", name, 16-len(name), i)
	}
	return out
}

// listing is a Loop that knows n sessions, d-0 and on, and what niwa lists of them.
func listing(t *testing.T, n int) (*talking, []tasks.Task) {
	t.Helper()
	var names []string
	for i := range n {
		names = append(names, fmt.Sprintf("/ws:%d", i))
	}
	c := newTalking(t, names...)
	c.run(time.Second)
	ts, _ := c.Tasks(t.Context())
	if len(ts) != n {
		t.Fatalf("the loop knows %d sessions, want %d", len(ts), n)
	}
	return c, ts
}

// placedNow is what the table holds, and checks that it has counted it right.
func (c *talking) placedNow() (conversations, places int) {
	c.Loop.mu.Lock()
	defer c.Loop.mu.Unlock()
	for _, p := range c.placed.by {
		sum := 0
		for _, calls := range p.calls {
			sum += len(calls)
		}
		if sum != p.n {
			c.t.Errorf("a conversation counts %d calls and has %d", p.n, sum)
		}
		places += sum
	}
	if places != c.placed.n {
		c.t.Errorf("the table counts %d calls and has %d", c.placed.n, places)
	}
	return len(c.placed.by), places
}

// The calls a route found are known for lingers after the last read of their
// conversation, with no window on it and nothing read by the loop.
func TestCallsOfARouteAreKnownForAWhile(t *testing.T) {
	c, ts := listing(t, 2)
	task := ts[0]
	id := task.Entry.ID
	own, agents := placesOf("a", 1), placesOf("b", 1)
	c.NoteCalls(task, "", own)
	c.NoteCalls(task, "one", agents)
	c.wantCall("read by a route", id, own[0].ID, true)
	c.wantCall("of an agent, asked for as the session's", id, agents[0].ID, false)
	c.wantCall("of another conversation", ts[1].Entry.ID, own[0].ID, false)
	if got, place, known := c.Call(id, "one", agents[0].ID); !known || place != agents[0] || got.Entry.ID != id {
		t.Errorf("an agent's call is at %+v, known %v", place, known)
	}

	// A read of the agent's keeps the whole conversation, one that finds no call too.
	c.run(lingers - 5*time.Second)
	c.NoteCalls(task, "one", nil)
	c.run(lingers - 5*time.Second)
	c.wantCall("lingers less 5 seconds after the last read", id, own[0].ID, true)
	// A call that's found elsewhere is no read of the conversation.
	c.MovedCall(task, "", own[0])
	c.MovedCall(task, "", placesOf("c", 1)[0])
	c.wantCall("moved without being known", id, placesOf("c", 1)[0].ID, false)
	c.run(6 * time.Second)
	// The loop lets go of them by itself, before anybody asks.
	if n, places := c.placedNow(); n != 0 || places != 0 {
		t.Errorf("lingers after the last read %d conversations with %d calls are held", n, places)
	}
	c.wantCall("lingers after the last read", id, own[0].ID, false)
	c.wantReads("with routes alone", "talk "+id, 0)
}

// A session niwa no longer lists has no known calls, though a route read it, and
// neither has one that goes on as another harness session.
func TestCallsOfARouteGoWithTheSession(t *testing.T) {
	c, ts := listing(t, 2)
	own := placesOf("a", 1)
	c.NoteCalls(ts[0], "", own)
	c.NoteCalls(ts[1], "", own)
	c.niwa.set(func() { c.niwa.result = listed("/ws:1") })
	c.Sent()
	c.run(3 * time.Second)
	if _, place, known := c.Call(ts[0].Entry.ID, "", own[0].ID); known || place.ID != "" {
		t.Errorf("off the list, the call is at %+v, known %v", place, known)
	}
	c.wantCall("of the one still listed", ts[1].Entry.ID, own[0].ID, true)

	// An answer that comes late is of the harness session before.
	before, late := ts[1], placesOf("b", 1)
	before.Session.SessionID = "before"
	c.NoteCalls(before, "", late)
	c.wantCall("of the listed one, after a late answer", ts[1].Entry.ID, own[0].ID, true)
	c.wantCall("of the late answer", ts[1].Entry.ID, late[0].ID, false)
	c.placedNow()

	// The same while niwa's list leaves the session out for a moment.
	c.niwa.set(func() { c.niwa.result = listed("/ws:0") })
	c.Sent()
	c.run(3 * time.Second)
	c.NoteCalls(before, "", late)
	c.niwa.set(func() { c.niwa.result = listed("/ws:1") })
	c.Sent()
	c.run(3 * time.Second)
	c.wantCall("of the one that's listed again", ts[1].Entry.ID, own[0].ID, true)
	c.placedNow()

	// What was noted before niwa named another harness session gives way to that one's.
	c.niwa.set(func() {
		c.niwa.result = listed("/ws:1")
		c.niwa.result.Sessions[0].SessionID = "after"
	})
	c.Sent()
	c.run(3 * time.Second)
	now, _ := c.Tasks(t.Context())
	if len(now) != 1 || now[0].Session.SessionID != "after" {
		t.Fatalf("niwa lists %+v, want the session with another harness session", now)
	}
	c.wantCall("of the harness session before", now[0].Entry.ID, own[0].ID, false)
	c.NoteCalls(now[0], "", late)
	c.wantCall("of the one niwa names now", now[0].Entry.ID, late[0].ID, true)
	c.placedNow()
}

// A late answer of a harness session niwa no longer names, or of a session it doesn't
// list, pushes nothing out.
func TestALateAnswerTakesNoPlace(t *testing.T) {
	c, ts := listing(t, maxPlaced+1)
	own := placesOf("a", 1)
	for _, task := range ts[:maxPlaced] {
		c.NoteCalls(task, "", own)
		c.jump(100 * time.Millisecond)
	}
	before := ts[maxPlaced]
	before.Session.SessionID = "before"
	c.NoteCalls(before, "", own)
	gone := ts[maxPlaced]
	gone.Entry.ID = "d-gone"
	c.NoteCalls(gone, "", own)
	c.wantCall("read longest ago", ts[0].Entry.ID, own[0].ID, true)
	c.placedNow()
}

// A read that finds no call takes no conversation's place.
func TestReadsWithoutCalls(t *testing.T) {
	c, ts := listing(t, maxPlaced+1)
	own := placesOf("a", 1)
	c.NoteCalls(ts[0], "", own)
	for _, task := range ts[1:] {
		c.jump(100 * time.Millisecond)
		c.NoteCalls(task, "", nil)
	}
	c.wantCall("read before the others", ts[0].Entry.ID, own[0].ID, true)
	if n, _ := c.placedNow(); n != 1 {
		t.Errorf("%d conversations are held, want 1", n)
	}
}

// A clock that's set back ends what was read later than it says now.
func TestCallsWithTheClockSetBack(t *testing.T) {
	var p placed
	var task tasks.Task
	now := time.Now()
	p.note(now, task, "", placesOf("a", 1))
	p.forget(now)
	if len(p.by) != 1 {
		t.Fatal("the read just now is forgotten")
	}
	p.forget(now.Add(-time.Second))
	if len(p.by) != 0 || p.n != 0 {
		t.Errorf("%d conversations with %d calls are held", len(p.by), p.n)
	}
}

// An earlier part that was read before the window opened is known once it has.
func TestCallsOfARouteBeforeTheFeed(t *testing.T) {
	c := newTalking(t, "/ws:a")
	c.writes("s-a", asked("s-a", "p1", "Tidy up.")+calls("s-a", "one"))
	c.run(time.Second)
	ts, _ := c.Tasks(t.Context())
	routed := placesOf("c", 1)
	c.NoteCalls(ts[0], "", routed)
	c.open("d-a")
	c.run(time.Second)
	c.wantCall("found by the loop", "d-a", c.callID("d-a", 0), true)
	c.wantCall("found by a route before", "d-a", routed[0].ID, true)
}

// placeAfter is where a record has the call "one" when it begins with before.
func placeAfter(t *testing.T, before string) transcript.CallPlace {
	t.Helper()
	var task tasks.Task
	task.Session.SessionID, task.Session.InstancePath = "s", "/ws/inst"
	src := transcript.Source{Home: t.TempDir()}
	file(t, transcript.RecordPath(src.Home, "/ws/inst", "s"), before+calls("s", "one"), time.Now())
	_, found := src.ConversationWithCalls(t.Context(), task, pagedata.ConversationWindow{Mode: pagedata.WindowFrom, Limit: pagedata.MaxWindow})
	places := transcript.Places(found)
	if len(places) != 1 {
		t.Fatalf("the record has %d calls, want 1", len(places))
	}
	return places[0]
}

// A call that's found elsewhere is looked for there the next time, in both tables,
// and in neither when it was another harness session's.
func TestACallFoundElsewhere(t *testing.T) {
	was := placeAfter(t, asked("s", "p1", "Tidy up."))
	now := placeAfter(t, asked("s", "p1", "Tidy up everything there is."))
	if was.ID != now.ID || was == now {
		t.Fatalf("the places are %+v and %+v, want one call at two places", was, now)
	}
	c := newTalking(t, "/ws:a", "/ws:b")
	c.writes("s-a", asked("s-a", "p1", "Tidy up."))
	c.open("d-a")
	c.run(time.Second)
	ts, _ := c.Tasks(t.Context())
	for _, task := range ts {
		at := func(when string, want transcript.CallPlace) {
			t.Helper()
			if _, place, _ := c.Call(task.Entry.ID, "", was.ID); place != want {
				t.Errorf("%s, %s: the call is at %+v, want %+v", task.Entry.ID, when, place, want)
			}
		}
		c.NoteCalls(task, "", []transcript.CallPlace{was})
		other := task
		other.Session.SessionID = "before"
		c.MovedCall(other, "", now)
		at("moved for another harness session", was)
		c.MovedCall(task, "", now)
		at("moved", now)
	}
}

// A conversation on the feed too has the calls of both, each for its own time.
func TestCallsOfARouteBesideTheFeed(t *testing.T) {
	c := newTalking(t, "/ws:a", "/ws:b")
	c.writes("s-a", asked("s-a", "p1", "Tidy up.")+calls("s-a", "one"))
	c.open("d-a")
	c.run(time.Second)
	fed, routed := c.callID("d-a", 0), placesOf("c", 1)
	task, _, _ := c.Call("d-a", "", fed)
	c.NoteCalls(task, "", routed)
	c.run(lingers + 5*time.Second)
	c.wantCall("found by the loop", "d-a", fed, true)
	c.wantCall("found by a route while the window was open", "d-a", routed[0].ID, true)

	c.open()
	c.run(lingers - 2*time.Second)
	c.NoteCalls(task, "", routed)
	c.run(5 * time.Second)
	c.wantCall("found by the loop, lingers after the window", "d-a", fed, false)
	c.wantCall("found by a route, just now", "d-a", routed[0].ID, true)
	c.run(lingers)
	c.wantCall("found by a route, lingers ago", "d-a", routed[0].ID, false)
}

// At most maxPlaced conversations are held, and the one read longest ago goes first.
func TestTooManyConversationsWithCalls(t *testing.T) {
	c, ts := listing(t, maxPlaced+1)
	own := placesOf("a", 2)
	for _, task := range ts[:maxPlaced] {
		c.NoteCalls(task, "", own)
		c.jump(100 * time.Millisecond)
	}
	c.NoteCalls(ts[0], "", own)
	c.jump(100 * time.Millisecond)
	if n, _ := c.placedNow(); n != maxPlaced {
		t.Errorf("%d conversations are held, want %d", n, maxPlaced)
	}
	c.NoteCalls(ts[maxPlaced], "", own)
	for i, task := range ts {
		c.wantCall(fmt.Sprintf("of conversation %d", i), task.Entry.ID, own[0].ID, i != 1)
	}
	if n, places := c.placedNow(); n != maxPlaced || places != 2*maxPlaced {
		t.Errorf("%d conversations with %d calls are held, want %d with %d", n, places, maxPlaced, 2*maxPlaced)
	}
}

// At most maxPlaces calls are held, whoever's they are.
func TestTooManyCalls(t *testing.T) {
	c, ts := listing(t, 3)
	id := func(i int) string { return ts[i].Entry.ID }
	third := placesOf("a", maxPlaces/3)
	for _, task := range ts {
		c.NoteCalls(task, "", third)
		c.jump(time.Second)
	}
	if n, _ := c.placedNow(); n != 3 {
		t.Fatalf("%d conversations are held, want 3", n)
	}
	// An agent's count with its session's, which goes over the bound with them.
	c.NoteCalls(ts[2], "one", placesOf("b", 3))
	c.wantCall("of the one read longest ago", id(0), third[0].ID, false)
	c.wantCall("of the one after it", id(1), third[0].ID, true)
	c.wantCall("of the one over the bound", id(2), third[0].ID, true)

	// One that's over it alone keeps the newest calls of the last read.
	many := placesOf("d", maxPlaces+5)
	c.NoteCalls(ts[1], "", many)
	c.wantCall("before the newest", id(1), many[4].ID, false)
	c.wantCall("among the newest", id(1), many[5].ID, true)
	c.wantCall("the newest", id(1), many[maxPlaces+4].ID, true)
	c.wantCall("read before", id(1), third[0].ID, false)
	if n, places := c.placedNow(); n != 1 || places != maxPlaces {
		t.Errorf("%d conversations with %d calls are held, want 1 with %d", n, places, maxPlaces)
	}
}

// What the table can take in memory at most, with ids as long as the harness's.
func TestWhatPlacesCost(t *testing.T) {
	const each = maxPlaces / maxPlaced
	text := asked("s", "p1", "Tidy up.")
	for i := range each {
		text += calls("s", fmt.Sprintf("toolu_01%022d", i))
	}
	var task tasks.Task
	task.Session.SessionID, task.Session.InstancePath = "s", "/ws/inst"
	src := transcript.Source{Home: t.TempDir()}
	file(t, transcript.RecordPath(src.Home, "/ws/inst", "s"), text, time.Now())
	found := func() []transcript.CallPlace {
		_, calls := src.ConversationWithCalls(t.Context(), task, pagedata.ConversationWindow{Mode: pagedata.WindowFrom, Limit: pagedata.MaxWindow})
		return transcript.Places(calls)
	}
	if n := len(found()); n != each {
		t.Fatalf("a read finds %d calls, want %d", n, each)
	}
	heap := func() uint64 {
		runtime.GC()
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return m.HeapAlloc
	}
	var p placed
	before := heap()
	for i := range maxPlaced {
		task.Entry.ID = fmt.Sprint("d-", i)
		p.note(time.Now(), task, "", found())
	}
	took := float64(heap()-before) / float64(p.n)
	t.Logf("%d calls of %d conversations take %.0f bytes each, %.1f MiB in all", p.n, len(p.by), took, took*maxPlaces/(1<<20))
	if took > 400 {
		t.Errorf("a call takes %.0f bytes, want at most 400", took)
	}
	runtime.KeepAlive(&p)
}
