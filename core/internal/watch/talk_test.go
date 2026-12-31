package watch

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// talking is a marking Loop that reads conversations from real records. held
// maps "talk <id>" and "closing <id>" to what holds the next read of that name
// up once it has read the record, and gone a record's path to what holds every
// look at it up.
type talking struct {
	*marking
	began []string // every read, in the order they came to run
	out   int
	most  int // the most reads there were at a time
	held  map[string]*block
	gone  map[string]*block
	stuck map[string]int // the reads and looks held up now, by session
	looks map[string]int // by path
	lines string
}

// block holds up reads and looks of the session id until the test lets them go.
type block struct {
	id   string
	open chan struct{}
	over bool
	n    int
}

// blocks makes a block for the session id, and what lets go of all it holds up.
func (c *talking) blocks(id string) (b *block, release func()) {
	b = &block{id: id, open: make(chan struct{})}
	return b, func() {
		c.set(func() {
			b.over = true
			c.stuck[id] -= b.n
		})
		close(b.open)
	}
}

// waits returns once b is let go, at once when there's no b.
func (c *talking) waits(b *block) {
	if b == nil {
		return
	}
	c.set(func() {
		if !b.over {
			b.n++
			c.stuck[b.id]++
		}
	})
	<-b.open
}

func newTalking(t *testing.T, sessions ...string) *talking {
	t.Helper()
	c := &talking{marking: newMarking(t, sessions...), held: map[string]*block{}, gone: map[string]*block{}, stuck: map[string]int{}, looks: map[string]int{}}
	src := transcript.Source{Home: c.HarnessHome}
	c.look = func(path string) (fs.FileInfo, error) {
		c.mu.Lock()
		c.looks[path]++
		b := c.gone[path]
		c.mu.Unlock()
		c.waits(b)
		return fsread.Lstat(path)
	}
	read := func(name string, read func()) {
		c.mu.Lock()
		c.began = append(c.began, name)
		c.out++
		c.most = max(c.most, c.out)
		b := c.held[name]
		delete(c.held, name)
		c.mu.Unlock()
		read()
		c.waits(b)
		c.mu.Lock()
		c.out--
		c.mu.Unlock()
	}
	c.Talks = &Talks{
		Slots: make(chan struct{}, 2),
		Read: func(ctx context.Context, t tasks.Task, w pagedata.ConversationWindow) (doc pagedata.Conversation, places []transcript.CallPlace) {
			read("talk "+t.Entry.ID, func() {
				var calls []transcript.Call
				doc, calls = src.ConversationWithCalls(ctx, t, w)
				places = transcript.Places(calls)
			})
			return doc, places
		},
		Lines: func(tasks.Task) string {
			c.mu.Lock()
			defer c.mu.Unlock()
			return c.lines
		},
		Closing: func(t tasks.Task) (end Ending) {
			read("closing "+t.Entry.ID, func() {
				kind, _ := src.LastTurnLine(t)
				end.Ended = kind.TurnEnded()
				doc := src.Conversation(context.Background(), t, pagedata.ConversationWindow{Limit: 1})
				if n := len(doc.Items); n > 0 && doc.Items[n-1].Kind == pagedata.KindClosing {
					end.Closing = &store.Closing{Time: doc.Items[n-1].Time, Text: doc.Items[n-1].Text}
				}
			})
			return end
		},
	}
	return c
}

// run ticks until d has passed. Before the clock moves on, every read and look
// has ended and been taken in, but for those the test holds up, and those are
// held up already. A test that went on earlier would be about how fast the
// machine is: the clock could make late what only had yet to run.
func (c *talking) run(d time.Duration) {
	c.t.Helper()
	for ; d > 0; d -= Tick {
		c.tick()
		c.settle()
		c.until("the conversations to be read", func() bool {
			// With the Loop's lock held no read or look starts, so as many held
			// up as are out means that every one is.
			c.Loop.mu.Lock()
			defer c.Loop.mu.Unlock()
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.talks.round != nil && !c.roundHangs() {
				return false
			}
			for id, t := range c.talks.by {
				out := t.out
				if t.looking {
					out++
				}
				if out != c.stuck[id] {
					return false
				}
			}
			return true
		})
		c.jump(Tick)
	}
}

// roundHangs says whether the looks of the last tick are held up at one of them.
// Both locks are held.
func (c *talking) roundHangs() bool {
	for id, t := range c.talks.by {
		if t.looking && c.stuck[id] > 0 && t.lookedAt.Equal(c.at) {
			return true
		}
	}
	return false
}

// holds has the next read of the name, "talk <id>" or "closing <id>", wait for
// the returned function.
func (c *talking) holds(name string) (release func()) {
	_, id, _ := strings.Cut(name, " ")
	b, release := c.blocks(id)
	c.set(func() { c.held[name] = b })
	return release
}

func (c *talking) reads(name string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, b := range c.began {
		if b == name {
			n++
		}
	}
	return n
}

// looksAt is how many looks there were at the record of a session, those that a
// read of its closing message takes included.
func (c *talking) looksAt(session string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.looks[transcript.RecordPath(c.HarnessHome, "/ws/inst", session)]
}

// hangs has every look at a session's record wait for the returned function.
func (c *talking) hangs(id, session string) (release func()) {
	b, release := c.blocks(id)
	c.set(func() { c.gone[transcript.RecordPath(c.HarnessHome, "/ws/inst", session)] = b })
	return release
}

func (c *talking) wantReads(when, name string, want int) {
	c.t.Helper()
	if got := c.reads(name); got != want {
		c.t.Errorf("%s, there have been %d reads of %q, want %d", when, got, name, want)
	}
}

// wantPlaces checks how many places for reads are taken.
func (c *talking) wantPlaces(when string, want int) {
	c.t.Helper()
	if n := len(c.Talks.Slots); n != want {
		c.t.Errorf("%s, %d places are taken, want %d", when, n, want)
	}
}

// open has one window for each id, all on /ws.
func (c *talking) open(ids ...string) {
	in := store.Interest{Windows: []store.Window{{Workspace: "/ws"}}}
	for _, id := range ids {
		in.Windows = append(in.Windows, store.Window{Open: id})
	}
	c.SetFeed("f", in)
}

func (c *talking) talk(id string) store.Talk {
	c.t.Helper()
	v, ok := c.store.Get(store.TalkKey(id))
	if !ok {
		c.t.Fatalf("the store has no conversation for %s", id)
	}
	return v.(store.Talk)
}

// wantTexts checks what's said in a conversation's entry.
func (c *talking) wantTexts(when, id string, want ...string) {
	c.t.Helper()
	var got []string
	for _, it := range c.talk(id).Items {
		if it.Kind != pagedata.KindNoClosing {
			got = append(got, it.Text)
		}
	}
	if !slices.Equal(got, want) {
		c.t.Errorf("%s, the conversation of %s is %q, want %q", when, id, got, want)
	}
}

func (c *talking) wantClosing(when, id, want string) {
	c.t.Helper()
	got := ""
	if e := c.entry(id).Closing; e != nil {
		got = e.Text
	}
	if got != want {
		c.t.Errorf("%s, the closing message of %s is %q, want %q", when, id, got, want)
	}
}

// reader is a reader of the store that has had all there is.
func (c *talking) reader(open ...string) *store.Reader {
	in := store.Interest{Windows: []store.Window{{Workspace: "/ws"}}}
	for _, id := range open {
		in.Windows = append(in.Windows, store.Window{Workspace: "/ws", Open: id})
	}
	r := c.store.Reader(in)
	for change(c.t, r) != nil {
	}
	return r
}

func wantKeys(t *testing.T, when string, got []store.Key, want ...store.Key) {
	t.Helper()
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("%s, the entries %q changed, want %q", when, got, want)
	}
}

// The lines of a record, as the harness writes them.
func asked(session, id, text string) string {
	return fmt.Sprintf(`{"type":"user","uuid":%q,"sessionId":%q,"timestamp":"2026-01-02T03:04:05Z","origin":{"kind":"human"},"message":{"content":%q}}`+"\n", id, session, text)
}

func says(session, id, text string) string {
	return fmt.Sprintf(`{"type":"assistant","uuid":%q,"sessionId":%q,"timestamp":"2026-01-02T03:04:06Z","message":{"content":[{"type":"text","text":%q}]}}`+"\n", id, session, text)
}

func turnEnd(session string) string {
	return fmt.Sprintf(`{"type":"system","subtype":"turn_duration","uuid":"end","sessionId":%q}`+"\n", session)
}

// long is a record with more turns than a window holds.
func long(session string) string {
	var b strings.Builder
	for i := range 60 {
		b.WriteString(asked(session, fmt.Sprintf("p%d", i), fmt.Sprintf("ask %d", i)))
		b.WriteString(says(session, fmt.Sprintf("m%d", i), fmt.Sprintf("say %d", i)))
	}
	return b.String()
}

// What's appended to an open conversation's record is in its entry within 2
// seconds, and no other entry changes.
func TestAnAppendedItemIsCommittedAlone(t *testing.T) {
	c := newTalking(t, "/ws:a", "/ws:b")
	text := asked("s-a", "p1", "Tidy up.")
	c.writes("s-a", text)
	c.writes("s-b", asked("s-b", "p1", "Build it."))
	c.says(1, "s-a", busyRecord)
	c.says(2, "s-b", busyRecord)
	c.open("d-a", "d-b")
	c.run(3 * time.Second)
	r := c.reader("d-a", "d-b")

	c.writes("s-a", text+says("s-a", "m1", "All tidy."))
	c.run(2 * time.Second)
	wantKeys(t, "after a line was appended", change(t, r), store.TalkKey("d-a"))
	c.wantTexts("after a line was appended", "d-a", "Tidy up.", "All tidy.")
	c.wantReads("after a line was appended", "talk d-a", 2)
	c.wantReads("after a line of another session", "talk d-b", 1)

	c.set(func() { c.lines = "a request ended" })
	c.run(time.Second)
	c.wantReads("after a request ended", "talk d-a", 3)
	looks := c.looksAt("s-a")
	c.run(time.Minute)
	c.wantReads("with nothing new for a minute", "talk d-a", 3)
	if n := c.looksAt("s-a") - looks; n != 240 {
		t.Errorf("a minute took %d looks, want 4 a second", n)
	}
}

// A line written while the record is read is in the next read, also when its
// time is before the read began.
func TestALineWrittenDuringARead(t *testing.T) {
	c := newTalking(t, "/ws:a")
	text := asked("s-a", "p1", "Tidy up.")
	c.writes("s-a", text)
	c.run(time.Second)
	release := c.holds("talk d-a")
	c.open("d-a")
	c.run(Tick)
	c.wantReads("before the line", "talk d-a", 1)
	file(t, transcript.RecordPath(c.HarnessHome, "/ws/inst", "s-a"), text+says("s-a", "m1", "All tidy."), c.now().Add(-time.Second))
	release()
	c.run(time.Second)
	c.wantTexts("after the read ended", "d-a", "Tidy up.", "All tidy.")
	c.wantReads("after the read ended", "talk d-a", 2)
}

// A session without a record has that in its entry. It's read once a minute,
// when the record appears, and each time someone opens it.
func TestAMissingRecord(t *testing.T) {
	c := newTalking(t, "/ws:a")
	c.open("d-a")
	c.run(2 * time.Second)
	if got := c.talk("d-a").Status; got != pagedata.StatusNothingRecorded {
		t.Errorf("the status is %q, want %q", got, pagedata.StatusNothingRecorded)
	}
	c.run(50 * time.Second)
	c.wantReads("inside a minute", "talk d-a", 1)
	c.run(15 * time.Second)
	c.wantReads("after a minute", "talk d-a", 2)
	c.open("d-a", "d-a")
	c.run(time.Second)
	c.wantReads("with another window on it", "talk d-a", 3)
	c.open()
	c.run(time.Second)
	c.open("d-a")
	c.run(time.Second)
	c.wantReads("opened again", "talk d-a", 4)
	c.writes("s-a", asked("s-a", "p1", "Tidy up."))
	c.run(time.Second)
	c.wantReads("once there's a record", "talk d-a", 5)
	c.wantTexts("once there's a record", "d-a", "Tidy up.")
}

// Two reads at most are under way, and closing messages wait until no open
// conversation does.
func TestTwoReadsAtATime(t *testing.T) {
	c := newTalking(t, "/ws:a", "/ws:b", "/ws:c", "/ws:d")
	for i, s := range []string{"s-a", "s-b", "s-c", "s-d"} {
		c.writes(s, asked(s, "p1", "Tidy up.")+says(s, "m1", "All tidy.")+turnEnd(s))
		c.says(i+1, s, busyRecord)
	}
	c.says(4, "s-d", idleRecord)
	c.run(2 * time.Second)
	c.wantMark("before anything is open", "d-d", pagedata.MarkYourTurn)
	releases := map[string]func(){}
	for _, name := range []string{"talk d-a", "talk d-b", "talk d-c"} {
		releases[name] = c.holds(name)
	}
	c.open("d-a", "d-b", "d-c")
	// Which conversation's look comes back first, and which of two reads
	// started together comes to run first, is up to the machine. So this lets
	// go of whichever are held up, and says how many of each kind there are.
	wants := func(when string, talks, closings int) []string {
		t.Helper()
		c.run(2 * time.Second)
		c.mu.Lock()
		defer c.mu.Unlock()
		closing := 0
		for _, name := range c.began {
			if name == "closing d-d" {
				closing++
			}
		}
		if len(c.began)-closing != talks || closing != closings || c.most != 2 {
			t.Fatalf("%s, the reads were %q, %d at a time at most; want %d of conversations, %d of the closing message and 2 at a time",
				when, c.began, c.most, talks, closings)
		}
		return slices.Clone(c.began)
	}
	two := wants("with two that hang", 2, 0)
	releases[two[0]]()
	three := wants("with a place free and a conversation waiting", 3, 0)
	releases[two[1]]()
	wants("with a place free and no conversation waiting", 3, 1)
	releases[three[2]]()
	wants("once all are back", 3, 1)
}

// Many windows on one session have it read once.
func TestOneReadForManyWindows(t *testing.T) {
	c := newTalking(t, "/ws:a")
	c.writes("s-a", asked("s-a", "p1", "Tidy up."))
	c.open("d-a", "d-a", "d-a")
	c.run(10 * time.Second)
	c.wantReads("with three windows", "talk d-a", 1)
}

// A stopped session's closing message is read once for the stop when the record
// says the turn ended, however many windows show the workspace.
func TestAClosingMessageIsReadOncePerStop(t *testing.T) {
	c := newTalking(t, "/ws:a")
	first := asked("s-a", "p1", "Tidy up.") + says("s-a", "m1", "All tidy.") + turnEnd("s-a")
	c.writes("s-a", first)
	c.says(1, "s-a", idleRecord+`,"statusUpdatedAt":1000`)
	c.SetFeed("f", store.Interest{Windows: []store.Window{{Workspace: "/ws"}, {Workspace: "/ws"}}})
	c.run(90 * time.Second)
	c.wantClosing("after the first turn", "d-a", "All tidy.")
	c.wantReads("stopped for a while", "closing d-a", 1)
	c.wantReads("with nothing open", "talk d-a", 0)

	// A whole turn between two looks.
	second := first + asked("s-a", "p2", "Build it.") + says("s-a", "m2", "Built.") + turnEnd("s-a")
	c.writes("s-a", second)
	c.says(1, "s-a", idleRecord+`,"statusUpdatedAt":2000`)
	c.run(2 * time.Second)
	c.wantClosing("after a turn no look saw", "d-a", "Built.")
	c.wantReads("after a turn no look saw", "closing d-a", 2)

	c.says(1, "s-a", busyRecord)
	c.run(2 * time.Second)
	c.wantClosing("while it works", "d-a", "")
	c.says(1, "s-a", idleRecord)
	c.run(5 * time.Second)
	c.wantClosing("stopped again", "d-a", "Built.")
	c.wantReads("stopped again", "closing d-a", 3)
}

// While the record doesn't say the turn ended, the closing message is read
// again when the record moves, and only then, by itself.
func TestAClosingMessageWrittenLate(t *testing.T) {
	c := newTalking(t, "/ws:a")
	text := asked("s-a", "p1", "Tidy up.") + says("s-a", "m1", "I'll look.")
	c.writes("s-a", text)
	c.says(1, "s-a", idleRecord)
	c.open()
	c.run(20 * time.Second)
	c.wantClosing("before the last line", "d-a", "I'll look.")
	looks := c.looksAt("s-a")
	c.run(20 * time.Second)
	c.wantReads("with a record that doesn't move", "closing d-a", 1)
	if n := c.looksAt("s-a") - looks; n != 20 {
		t.Errorf("20 seconds took %d looks, want one a second", n)
	}
	r := c.reader()
	lists, _ := c.niwa.counts("/ws")

	text += says("s-a", "m2", "All tidy.")
	c.writes("s-a", text)
	c.run(1250 * time.Millisecond)
	wantKeys(t, "after the last message", change(t, r), store.SessionKey("d-a"))
	c.wantClosing("after the last message", "d-a", "All tidy.")
	text += turnEnd("s-a")
	c.writes("s-a", text)
	c.run(5 * time.Second)
	c.wantReads("after the turn's last line", "closing d-a", 3)
	if got := change(t, r); got != nil {
		t.Errorf("the turn's last line changed %q", got)
	}
	c.writes("s-a", text+"{}\n")
	c.run(5 * time.Second)
	c.wantReads("after a line that isn't the turn's", "closing d-a", 3)
	if now, _ := c.niwa.counts("/ws"); now != lists {
		t.Errorf("niwa ran %d times for it", now-lists)
	}
}

// The looks go on for a conversation that's open. Its record moving after the
// turn's last line, at the same stop, has the closing message read no second time.
func TestAClosingMessageIsReadOnceWithItOpen(t *testing.T) {
	c := newTalking(t, "/ws:a")
	text := asked("s-a", "p1", "Tidy up.") + says("s-a", "m1", "All tidy.") + turnEnd("s-a")
	c.writes("s-a", text)
	c.says(1, "s-a", idleRecord)
	c.open("d-a")
	c.run(5 * time.Second)
	c.wantReads("stopped", "closing d-a", 1)
	c.writes("s-a", text+"{}\n")
	c.run(5 * time.Second)
	c.wantReads("after a line that isn't the turn's", "closing d-a", 1)
}

// A session that left the list keeps its conversation while it's open.
func TestAConversationThatLeftTheList(t *testing.T) {
	c := newTalking(t, "/ws:a", "/ws:b")
	c.writes("s-a", asked("s-a", "p1", "Tidy up."))
	c.open("d-a")
	c.run(time.Second)
	c.niwa.set(func() { c.niwa.result = listed("/ws:b") })
	c.Sent() // Has the sessions listed again.
	c.run(70 * time.Second)
	c.wantSessions("a minute later", "d-b")
	if !c.talk("d-a").Unlisted {
		t.Error("the conversation isn't said to be of a session that's not listed")
	}
	c.wantTexts("off the list", "d-a", "Tidy up.")
	c.open()
	c.run(lingers + time.Second)
	if _, ok := c.store.Get(store.TalkKey("d-a")); ok {
		t.Error("the conversation is there half a minute after the last window on it")
	}
	if len(c.talks.by) != 0 {
		t.Errorf("the Loop still keeps %d conversations", len(c.talks.by))
	}
}

// callID is the id a conversation's entry has for its call n.
func (c *talking) callID(id string, n int) string {
	c.t.Helper()
	var ids []string
	for _, it := range c.talk(id).Items {
		for _, call := range it.List {
			ids = append(ids, call.ID)
		}
	}
	if n >= len(ids) {
		c.t.Fatalf("the conversation of %s has %d calls, want more than %d", id, len(ids), n)
	}
	return ids[n]
}

// wantCall checks whether the place of a call of the session id is known.
func (c *talking) wantCall(when, id, call string, want bool) {
	c.t.Helper()
	if _, place, _ := c.Call(id, "", call); (place.ID == call) != want {
		c.t.Errorf("%s, the place of the call %s is %+v, want it known: %v", when, call, place, want)
	}
}

// An open conversation keeps what it has when its record goes or can't be read,
// beside what went wrong, and shows a new record's items once there is one.
func TestAConversationKeepsItsItems(t *testing.T) {
	path := func(c *talking) string { return transcript.RecordPath(c.HarnessHome, "/ws/inst", "s-a") }
	for name, how := range map[string]struct {
		spoil  func(*talking) error
		status string
	}{
		"removed": {func(c *talking) error { return os.Remove(path(c)) }, pagedata.StatusNothingRecorded},
		"a folder in its place": {func(c *talking) error {
			if err := os.Remove(path(c)); err != nil {
				return err
			}
			return os.Mkdir(path(c), 0o700)
		}, pagedata.StatusUnreadable},
	} {
		t.Run(name, func(t *testing.T) {
			c := newTalking(t, "/ws:a")
			c.writes("s-a", asked("s-a", "p1", "Tidy up.")+calls("s-a", "one")+answers("s-a", "one"))
			c.open("d-a")
			c.run(time.Second)
			before, call := c.talk("d-a"), c.callID("d-a", 0)

			if err := how.spoil(c); err != nil {
				t.Fatal(err)
			}
			c.run(2 * time.Second)
			got := c.talk("d-a")
			if got.Status != how.status || (got.Error == "") != (how.status == pagedata.StatusNothingRecorded) {
				t.Errorf("the status is %q (%q), want %q", got.Status, got.Error, how.status)
			}
			if !reflect.DeepEqual(got.Items, before.Items) {
				t.Errorf("the items are %+v, want those before", got.Items)
			}
			c.wantCall("with the record gone", "d-a", call, true)

			if err := os.RemoveAll(path(c)); err != nil {
				t.Fatal(err)
			}
			c.writes("s-a", asked("s-a", "p2", "Start over."))
			c.run(2 * time.Second)
			c.wantTexts("with a new record", "d-a", "Start over.")
			if got := c.talk("d-a"); got.Status != pagedata.StatusOK || got.Error != "" {
				t.Errorf("with a new record, the status is %q (%q)", got.Status, got.Error)
			}
		})
	}
}

// Items of another harness session aren't kept: they're not this one's.
func TestItemsOfAnotherHarnessSessionGo(t *testing.T) {
	c := newTalking(t, "/ws:a")
	c.writes("s-a", asked("s-a", "p1", "Tidy up.")+calls("s-a", "one"))
	c.open("d-a")
	c.run(time.Second)
	call := c.callID("d-a", 0)
	c.wantCall("while it's the session's", "d-a", call, true)
	c.niwa.set(func() {
		c.niwa.result = listed("/ws:a")
		c.niwa.result.Sessions[0].SessionID = "s-new"
	})
	c.Sent() // Has the sessions listed again.
	c.run(5 * time.Second)
	if got := c.talk("d-a"); got.Status != pagedata.StatusNothingRecorded || len(got.Items) != 0 {
		t.Errorf("for another harness session, the status is %q with %d items", got.Status, len(got.Items))
	}
	c.wantCall("for another harness session", "d-a", call, false)
}

// What was kept of a record that's gone is there for as long as a window has the
// conversation open, off the list too.
func TestKeptItemsLastAsLongAsTheWindows(t *testing.T) {
	c := newTalking(t, "/ws:a", "/ws:b")
	c.writes("s-a", asked("s-a", "p1", "Tidy up.")+calls("s-a", "one"))
	c.open("d-a", "d-a")
	c.run(time.Second)
	before := c.talk("d-a").Items
	if err := os.Remove(transcript.RecordPath(c.HarnessHome, "/ws/inst", "s-a")); err != nil {
		t.Fatal(err)
	}
	kept := func(when string) {
		t.Helper()
		if got := c.talk("d-a"); got.Status == pagedata.StatusOK || len(before) == 0 || !reflect.DeepEqual(got.Items, before) {
			t.Errorf("%s, the status is %q with the items %+v, want those before", when, got.Status, got.Items)
		}
	}
	c.run(2 * time.Second)
	kept("with the record gone")
	c.open("d-a")
	c.run(lingers + time.Second)
	kept("with one window of two closed")
	c.niwa.set(func() { c.niwa.result = listed("/ws:b") })
	c.Sent()
	c.run(70 * time.Second)
	kept("off the list")
	c.open()
	c.run(lingers + time.Second)
	if _, ok := c.store.Get(store.TalkKey("d-a")); ok {
		t.Error("the entry is there with no window")
	}
}

// The places of a conversation's calls are there while a window has it open.
func TestWhereCallsAreLastsAsLongAsTheWindows(t *testing.T) {
	c := newTalking(t, "/ws:a", "/ws:b")
	c.writes("s-a", asked("s-a", "p1", "Tidy up.")+calls("s-a", "one"))
	c.open("d-a", "d-a")
	c.run(time.Second)
	call := c.callID("d-a", 0)
	task, _, open := c.Call("d-a", "", call)
	if !open || task.Session.SessionID != "s-a" {
		t.Errorf("the session is %+v, open %v", task.Session, open)
	}
	c.wantCall("with two windows", "d-a", call, true)
	c.wantCall("for a call nobody made", "d-a", "0123456789abcdef", false)

	// What a page read of an earlier part is noted for its own conversation alone.
	earlier := []transcript.CallPlace{{ID: "0123456789abcdef"}}
	c.NoteCalls(task, "", earlier)
	c.wantCall("once it's noted", "d-a", "0123456789abcdef", true)
	other := task
	other.Entry.ID = "d-b"
	c.NoteCalls(other, "", earlier)
	// An agent's call is that agent's alone.
	c.NoteCalls(task, "one", []transcript.CallPlace{{ID: "fedcba9876543210"}})
	for agent, want := range map[string]bool{"one": true, "two": false, "": false} {
		if _, place, _ := c.Call("d-a", agent, "fedcba9876543210"); (place.ID != "") != want {
			t.Errorf("the place of the call of agent one, asked for as %q's, is %+v", agent, place)
		}
	}
	c.wantCall("noted with another conversation's harness session", "d-b", "0123456789abcdef", false)

	c.open("d-a")
	c.run(lingers + time.Second)
	c.wantCall("with one window of two closed", "d-a", call, true)
	c.niwa.set(func() { c.niwa.result = listed("/ws:b") })
	c.Sent()
	c.run(70 * time.Second)
	c.wantCall("off the list", "d-a", call, true)
	c.open()
	c.run(lingers + time.Second)
	c.wantCall("with no window", "d-a", call, false)
	if _, place, open := c.Call("d-a", "one", "fedcba9876543210"); open || place.ID != "" {
		t.Errorf("with no window the place of an agent's call is %+v, open %v", place, open)
	}
	if _, ok := c.store.Get(store.TalkKey("d-a")); ok {
		t.Error("the entry is there with no window")
	}
}

// asks has one window open id from the place at in the record named record.
func (c *talking) asks(id, record string, at int64) {
	c.SetFeed("f", store.Interest{Windows: []store.Window{{Workspace: "/ws", Open: id, Record: record, Start: &at}}})
}

// A window can have the entry start earlier, at a place the record can be read
// from.
func TestAnEarlierStart(t *testing.T) {
	c := newTalking(t, "/ws:a")
	c.writes("s-a", long("s-a"))
	c.open("d-a")
	c.run(time.Second)
	latest := c.talk("d-a")
	if latest.Start == nil || *latest.Start == 0 || !latest.Earlier || latest.Asked != nil {
		t.Fatalf("the entry starts at %v, asked %v, with more before it %v", latest.Start, latest.Asked, latest.Earlier)
	}
	c.asks("d-a", latest.Record, 5)
	c.run(5 * time.Second)
	got := c.talk("d-a")
	if *got.Start != *latest.Start || got.Asked == nil || *got.Asked != 5 {
		t.Errorf("asked for a place no window starts at, the entry starts at %d and says %v was asked", *got.Start, got.Asked)
	}
	c.wantReads("after a start that can't be used", "talk d-a", 2)
	c.asks("d-a", "another record", 0)
	c.run(time.Second)
	c.wantReads("after a start in another record", "talk d-a", 2)
	c.asks("d-a", latest.Record, 0)
	c.run(time.Second)
	if got := c.talk("d-a"); *got.Start != 0 || *got.Asked != 0 || len(got.Items) != 120 {
		t.Errorf("asked for the record's first place, the entry starts at %d with %d items", *got.Start, len(got.Items))
	}
	c.open("d-a")
	c.writes("s-a", long("s-a")+asked("s-a", "last", "One more."))
	c.run(time.Second)
	if got := c.talk("d-a"); *got.Start != 0 || len(got.Items) != 122 {
		t.Errorf("a line later, the entry starts at %d with %d items", *got.Start, len(got.Items))
	}
}

// Another file in the record's place, or one that got shorter, has another
// name, and starts from before it count for nothing.
func TestAReplacedRecordHasAnotherName(t *testing.T) {
	for _, how := range []string{"replaced", "shorter", "written over"} {
		t.Run(how, func(t *testing.T) {
			c := newTalking(t, "/ws:a")
			c.writes("s-a", long("s-a"))
			c.open("d-a")
			c.run(time.Second)
			was := c.talk("d-a").Record
			c.asks("d-a", was, 0)
			c.run(time.Second)

			path := transcript.RecordPath(c.HarnessHome, "/ws/inst", "s-a")
			switch how {
			case "replaced":
				file(t, path+".new", long("s-a")+asked("s-a", "last", "One more."), c.now())
				if err := os.Rename(path+".new", path); err != nil {
					t.Fatal(err)
				}
			case "shorter":
				c.writes("s-a", strings.TrimPrefix(long("s-a"), asked("s-a", "p0", "ask 0")))
			case "written over":
				// Only a start other than the record's first place can tell.
				at := int64(len(asked("s-a", "p0", "ask 0")))
				c.open()
				c.run(time.Second)
				c.asks("d-a", was, at)
				c.run(time.Second)
				if got := c.talk("d-a"); *got.Start != at {
					t.Fatalf("the entry starts at %d, want %d", *got.Start, at)
				}
				c.writes("s-a", asked("s-a", "p0", "another first ask")+long("s-a"))
			}
			c.run(2 * time.Second)
			got := c.talk("d-a")
			if got.Record == was || got.Record == "" {
				t.Errorf("the record's name is %q, and was %q", got.Record, was)
			}
			if got.Asked != nil || *got.Start == 0 || !got.Earlier {
				t.Errorf("the entry starts at %d, with %v asked; want the latest window", *got.Start, got.Asked)
			}
		})
	}
}

// A bunki-core that starts again gives each record a name it hasn't had.
func TestARestartNamesTheRecordAnew(t *testing.T) {
	names := map[string]bool{}
	for range 2 {
		c := newTalking(t, "/ws:a")
		c.writes("s-a", long("s-a"))
		c.open("d-a")
		c.run(time.Second)
		names[c.talk("d-a").Record] = true
	}
	if len(names) != 2 {
		t.Errorf("two starts gave the records the names %v", names)
	}
}

// A read that began before a newer one ended after it has no say.
func TestAnOlderReadDoesntReplaceANewer(t *testing.T) {
	c := newTalking(t, "/ws:a")
	text := asked("s-a", "p1", "Tidy up.") + says("s-a", "m1", "I'll look.")
	c.writes("s-a", text)
	c.says(1, "s-a", idleRecord)
	c.run(5 * time.Second)
	releases := []func(){c.holds("talk d-a"), c.holds("closing d-a")}
	c.open("d-a")
	c.run(2 * time.Second)
	c.wantReads("with both held up", "talk d-a", 1)
	c.wantReads("with both held up", "closing d-a", 1)
	c.writes("s-a", text+says("s-a", "m2", "All tidy."))
	c.run(80 * time.Second)
	r := c.reader("d-a")
	for _, what := range []string{"after the newer reads", "after the older ones"} {
		c.wantTexts(what, "d-a", "Tidy up.", "I'll look.", "All tidy.")
		c.wantClosing(what, "d-a", "All tidy.")
		for _, release := range releases {
			release()
		}
		releases = nil
		c.until("the older reads", func() bool {
			c.Loop.mu.Lock()
			defer c.Loop.mu.Unlock()
			return c.talks.by["d-a"].out == 0
		})
	}
	// Not even for a moment, until the record is read again.
	if got := change(t, r); got != nil {
		t.Errorf("the older reads changed %q", got)
	}
}

func calls(session, id string) string {
	return fmt.Sprintf(`{"type":"assistant","uuid":%q,"sessionId":%q,"timestamp":"2026-01-02T03:04:06Z","message":{"content":[{"type":"tool_use","id":%q,"name":"Bash","input":{}}]}}`+"\n", "l-"+id, session, id)
}

func answers(session, id string) string {
	return fmt.Sprintf(`{"type":"user","uuid":%q,"sessionId":%q,"timestamp":"2026-01-02T03:04:07Z","message":{"content":[{"type":"tool_result","tool_use_id":%q,"content":"ok"}]}}`+"\n", "r-"+id, session, id)
}

// callStates are the states of all the calls a conversation's entry lists.
func callStates(talk store.Talk) string {
	var out []string
	for _, it := range talk.Items {
		for _, c := range it.List {
			out = append(out, c.State)
		}
	}
	return strings.Join(out, " ")
}

// A call that ended isn't at work again when a read from before its end comes
// back, and an entry someone still holds keeps what it said. Run with -race.
func TestACallsEndAmongReads(t *testing.T) {
	c := newTalking(t, "/ws:a")
	text := asked("s-a", "p1", "Tidy up.") + calls("s-a", "c1") + calls("s-a", "c2")
	c.writes("s-a", text)
	c.run(time.Second)
	c.open("d-a")
	c.run(time.Second)
	held := c.talk("d-a")
	if got := callStates(held); got != "running running" {
		t.Fatalf("the calls are %q", got)
	}
	stop, read := make(chan struct{}), make(chan string, 1)
	stopped := sync.OnceFunc(func() { close(stop) })
	t.Cleanup(stopped)
	go func() {
		got := callStates(held)
		for {
			select {
			case <-stop:
				read <- got
				return
			default:
				got = callStates(held)
			}
		}
	}()

	before := c.reads("talk d-a")
	release := c.holds("talk d-a")
	text += answers("s-a", "c1")
	c.writes("s-a", text)
	c.run(2 * time.Second)
	c.wantReads("with the older read held up", "talk d-a", before+1)
	c.Loop.mu.Lock()
	out := c.talks.by["d-a"].out
	c.Loop.mu.Unlock()
	if out != 1 {
		t.Fatalf("%d reads are out, want the one held up", out)
	}
	c.writes("s-a", text+answers("s-a", "c2"))
	c.run(80 * time.Second)
	r := c.reader("d-a")
	for _, when := range []string{"after the newer read", "after the older one"} {
		if got := callStates(c.talk("d-a")); got != "done done" {
			t.Errorf("%s, the calls are %q, want both done", when, got)
		}
		if release != nil {
			release()
			release = nil
		}
		c.until("the older read", func() bool {
			c.Loop.mu.Lock()
			defer c.Loop.mu.Unlock()
			return c.talks.by["d-a"].out == 0
		})
	}
	// Not even for a moment, until the record is read again.
	if got := change(t, r); got != nil {
		t.Errorf("the older read changed %q", got)
	}
	stopped()
	if got := <-read; got != "running running" {
		t.Errorf("the entry held from before says %q", got)
	}
}

// A closing message read for a stop that ended meanwhile is thrown away.
func TestAClosingReadForAStopThatEnded(t *testing.T) {
	for _, how := range []string{"works again", "leaves the list"} {
		t.Run(how, func(t *testing.T) {
			c := newTalking(t, "/ws:a", "/ws:b")
			c.writes("s-a", asked("s-a", "p1", "Tidy up.")+says("s-a", "m1", "All tidy.")+turnEnd("s-a"))
			c.says(1, "s-a", idleRecord)
			release := c.holds("closing d-a")
			c.open()
			c.run(2 * time.Second)
			c.wantReads("with it held up", "closing d-a", 1)
			if how == "works again" {
				c.says(1, "s-a", busyRecord)
				c.run(2 * time.Second)
			} else {
				c.niwa.set(func() { c.niwa.result = listed("/ws:b") })
				c.Sent()
				c.run(2 * time.Second)
				c.wantSessions("after it left", "d-b")
			}
			r := c.reader()
			release()
			c.run(Tick)
			if got := change(t, r); got != nil {
				t.Errorf("the late answer changed %q", got)
			}
			if how == "works again" {
				c.wantClosing("while it works", "d-a", "")
			} else if _, ok := c.store.Get(store.SessionKey("d-a")); ok {
				t.Error("the session is back")
			}
		})
	}
}

// A conversation that hangs, looked at or read, keeps the items it had and
// holds up nothing else, the end of bunki-core included.
func TestAHangingConversation(t *testing.T) {
	for _, how := range []string{"look", "read"} {
		t.Run(how, func(t *testing.T) {
			c := newTalking(t, "/ws:a", "/ws:b")
			k := asksKoto(t, c.marking).koto
			text := asked("s-a", "p1", "Tidy up.")
			c.writes("s-a", text)
			c.writes("s-b", asked("s-b", "p1", "Build it."))
			c.says(1, "s-a", busyRecord)
			c.says(2, "s-b", busyRecord)
			c.open("d-a", "d-b")
			c.run(2 * time.Second)

			var release func()
			if how == "look" {
				release = c.hangs("d-a", "s-a")
			} else {
				release = c.holds("talk d-a")
			}
			c.writes("s-a", text+says("s-a", "m1", "All tidy."))
			c.run(time.Second)
			c.set(func() {
				if c.stuck["d-a"] != 1 {
					t.Errorf("%d reads and looks hang, want 1", c.stuck["d-a"])
				}
			})
			c.writes("s-b", asked("s-b", "p1", "Build it.")+says("s-b", "m1", "Built.")+turnEnd("s-b"))
			c.says(2, "s-b", idleRecord)
			lists, _ := c.niwa.counts("/ws")
			waits, _ := k.counts("s-b")
			c.Sent()
			c.run(3 * time.Second)
			c.wantTexts("while it hangs", "d-a", "Tidy up.")
			c.wantTexts("while another hangs", "d-b", "Build it.", "Built.")
			c.wantMark("while another's conversation hangs", "d-b", pagedata.MarkYourTurn)
			c.wantClosing("while another's conversation hangs", "d-b", "Built.")
			if now, _ := c.niwa.counts("/ws"); now == lists {
				t.Error("niwa wasn't run while a conversation hung")
			}
			if now, _ := k.counts("s-b"); now == waits {
				t.Error("koto wasn't asked about a session that stopped while a conversation hung")
			}

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if !c.WaitReads(ctx) {
				t.Error("the end of bunki-core waits for the conversation")
			}
			release()
			c.run(2 * time.Second)
			c.wantTexts("once it's back", "d-a", "Tidy up.", "All tidy.")
		})
	}
}

// open8 is a talking with the conversations of the sessions named before and 0 to
// 7 open and read, and those 8 names.
func open8(t *testing.T, before string, more ...string) (c *talking, names []string) {
	t.Helper()
	for i := range 8 {
		names = append(names, fmt.Sprint(before, i))
	}
	var sessions, ids []string
	for _, n := range append(slices.Clone(names), more...) {
		sessions, ids = append(sessions, "/ws:"+n), append(ids, "d-"+n)
	}
	c = newTalking(t, sessions...)
	for i, n := range append(slices.Clone(names), more...) {
		c.writes("s-"+n, asked("s-"+n, "p1", "Tidy up."))
		c.says(i+1, "s-"+n, busyRecord)
	}
	c.open(ids...)
	c.run(3 * time.Second)
	for _, id := range ids {
		c.wantTexts("once open", id, "Tidy up.")
	}
	return c, names
}

// Looks that hang, one or many, hold the others up until the next tick at most.
// No other look is sent after one that's out, and once it's back they go on.
func TestLooksThatHang(t *testing.T) {
	for _, many := range []int{1, 8} {
		t.Run(fmt.Sprint(many), func(t *testing.T) {
			var hanging []string
			for i := range many {
				hanging = append(hanging, fmt.Sprint("h", i))
			}
			c, healthy := open8(t, "a", hanging...)
			var release []func()
			before := map[string]int{}
			for _, n := range append(slices.Clone(healthy), hanging...) {
				before[n] = c.looksAt("s-" + n)
			}
			for _, n := range hanging {
				release = append(release, c.hangs("d-"+n, "s-"+n))
			}
			c.run(2 * Tick)
			first := map[string]int{}
			for _, n := range healthy {
				first[n] = c.looksAt("s-" + n)
				if first[n] == before[n] {
					t.Errorf("a tick after the looks hung, %s hasn't been looked at", n)
				}
			}
			for i := range 40 {
				c.run(Tick)
				for _, n := range healthy {
					if got := c.looksAt("s-"+n) - first[n]; got != i+1 {
						t.Fatalf("in %d more ticks %s was looked at %d times", i+1, n, got)
					}
				}
				for _, n := range hanging {
					if got := c.looksAt("s-"+n) - before[n]; got != 1 {
						t.Fatalf("%d looks at %s are out, want 1", got, n)
					}
				}
			}
			for _, let := range release {
				let()
			}
			c.run(Tick) // They may come back after it.
			for _, n := range hanging {
				before[n] = c.looksAt("s-" + n)
			}
			c.run(5 * Tick)
			for _, n := range hanging {
				if got := c.looksAt("s-"+n) - before[n]; got != 5 {
					t.Errorf("5 ticks after its look came back, %s was looked at %d times", n, got)
				}
			}
		})
	}
}

// An open conversation's record is looked at each tick, and a stopped session's
// once a second while its turn's last line is missing. One that a look that hangs
// kept from its turn has it at the next tick.
func TestHowOftenRecordsAreLookedAt(t *testing.T) {
	var stopped []string
	for i := range 8 {
		stopped = append(stopped, fmt.Sprint("s", i))
	}
	c, open := open8(t, "a", append(stopped, "done")...)
	for i, n := range append(slices.Clone(stopped), "done") {
		text := asked("s-"+n, "p1", "Tidy up.") + says("s-"+n, "m1", "I'll look.")
		if n == "done" {
			text += turnEnd("s-" + n)
		}
		c.writes("s-"+n, text)
		c.says(9+i, "s-"+n, idleRecord)
	}
	var ids []string
	for _, n := range open {
		ids = append(ids, "d-"+n)
	}
	c.open(ids...)
	c.run(lingers + 10*time.Second)

	since := map[string]int{}
	count := func() {
		for _, n := range append(append(slices.Clone(open), stopped...), "done") {
			since[n] = c.looksAt("s-" + n)
		}
	}
	want := func(when string, names []string, looks int) {
		t.Helper()
		for _, n := range names {
			if got := c.looksAt("s-"+n) - since[n]; got != looks {
				t.Errorf("%s, %s was looked at %d times, want %d", when, n, got, looks)
			}
		}
	}
	count()
	c.run(time.Minute)
	want("in a minute", open, 240)
	want("in a minute", stopped, 60)
	want("in a minute", []string{"done"}, 0)

	for c.ticks%lookEvery != 0 {
		c.run(Tick)
	}
	count()
	for _, n := range open {
		defer c.hangs("d-"+n, "s-"+n)()
	}
	c.run(2 * Tick)
	want("a tick after the others hung", stopped, 1)
}

// A stopped session's look can be so slow that it's still out at the next slow
// looks, which then leave its record out. What's written meanwhile comes with the
// ones after, a second late.
func TestALineWrittenDuringASlowLook(t *testing.T) {
	c, open := open8(t, "a", "s")
	text := asked("s-s", "p1", "Tidy up.") + says("s-s", "m1", "I'll look.")
	c.writes("s-s", text)
	c.says(9, "s-s", idleRecord)
	var ids []string
	for _, n := range open {
		ids = append(ids, "d-"+n)
	}
	c.open(ids...)
	c.run(lingers + 10*time.Second)
	for c.ticks%lookEvery != 0 {
		c.run(Tick)
	}
	c.wantClosing("before", "d-s", "I'll look.")

	// The look has seen the record, and doesn't come back. The others hang, so
	// it mostly has a goroutine of its own.
	b, release := c.blocks("d-s")
	look, record, first := c.look, transcript.RecordPath(c.HarnessHome, "/ws/inst", "s-s"), true
	c.look = func(path string) (fs.FileInfo, error) {
		held := false
		if path == record {
			c.set(func() { held, first = first, false })
		}
		info, err := look(path)
		if held {
			c.waits(b)
		}
		return info, err
	}
	for _, n := range open {
		defer c.hangs("d-"+n, "s-"+n)()
	}
	looks := c.looksAt("s-s")
	c.run(2 * Tick)
	c.writes("s-s", text+says("s-s", "m2", "All tidy."))
	c.run((lookEvery - 1) * Tick) // The next slow looks are the last of these.
	if n := c.looksAt("s-s") - looks; n != 1 {
		t.Fatalf("with its look out, there were %d looks at the record, want 1", n)
	}
	release()
	c.run((lookEvery - 1) * Tick)
	c.wantClosing("before the slow looks after those", "d-s", "I'll look.")
	c.run(Tick)
	c.wantClosing("after them", "d-s", "All tidy.")
}

// What a round of looks comes to is looked at as it is by then: not when it was
// let go of or dropped, and in its new place when it's another harness session's.
func TestAConversationThatChangedBeforeItsLook(t *testing.T) {
	c, names := open8(t, "a")
	c.writes("s-new", asked("s-new", "p1", "Build it."))
	before := map[string]int{}
	for _, n := range names {
		before[n] = c.looksAt("s-" + n)
	}
	// No read has a place: each would look at its record too.
	for range cap(c.Talks.Slots) {
		c.Talks.Slots <- struct{}{}
	}
	c.Loop.mu.Lock()
	r := &talkRound{}
	for _, n := range names[:5] {
		r.left = append(r.left, c.talks.by["d-"+n])
	}
	closed, dropped, moved, again := r.left[0], r.left[1], r.left[2], r.left[3]
	c.letGo(closed)
	delete(c.talks.by, dropped.id)
	task := moved.task
	task.Session.SessionID = "s-new"
	moved.lists(task)
	c.letGo(again)
	c.openTalk(again)
	c.Loop.mu.Unlock()

	c.takeRound(r)
	for i, want := range []int{0, 0, 0, 1, 1} {
		if got := c.looksAt("s-"+names[i]) - before[names[i]]; got != want {
			t.Errorf("%s was looked at %d times, want %d", names[i], got, want)
		}
	}
	if got := c.looksAt("s-new"); got != 1 {
		t.Errorf("the new session's record was looked at %d times, want 1", got)
	}
	c.Loop.mu.Lock()
	defer c.Loop.mu.Unlock()
	if !moved.looked || !again.looked {
		t.Errorf("the one that moved counts as looked at: %v, and the one opened again: %v, want both", moved.looked, again.looked)
	}
}

// What a look finds is read at once, not at the next tick.
func TestALookHasWhatItFoundRead(t *testing.T) {
	c := newTalking(t, "/ws:a", "/ws:b")
	text := asked("s-a", "p1", "Tidy up.")
	c.writes("s-a", text)
	c.says(1, "s-a", busyRecord)
	late := asked("s-b", "p1", "Build it.") + says("s-b", "m1", "I'll look.")
	c.writes("s-b", late)
	c.says(2, "s-b", idleRecord)
	c.open()
	c.run(20 * time.Second)
	c.wantReads("stopped", "closing d-b", 1)
	c.open("d-a")
	c.run(Tick)
	c.wantReads("in the tick it was opened", "talk d-a", 1)
	c.writes("s-a", text+says("s-a", "m1", "All tidy."))
	c.run(Tick)
	c.wantReads("in the tick after a line", "talk d-a", 2)
	c.set(func() { c.lines = "a request ended" })
	c.run(Tick)
	c.wantReads("in the tick after a request", "talk d-a", 3)
	c.writes("s-b", late+says("s-b", "m2", "Built."))
	for c.ticks%lookEvery != 0 {
		c.run(Tick)
	}
	c.wantReads("before the slow looks", "closing d-b", 1)
	c.run(Tick)
	c.wantReads("in the tick of the slow looks", "closing d-b", 2)

	c.set(func() { c.lines = "" }) // Or they'd be new to d-b.
	c.run(Tick)
	c.open("d-a", "d-b")
	c.run(Tick)
	c.wantReads("in the tick it was opened, with a record known before", "talk d-b", 1)
}

// A conversation whose record never answered says so after 10 seconds.
func TestAConversationThatNeverAnswered(t *testing.T) {
	c := newTalking(t, "/ws:a")
	c.writes("s-a", asked("s-a", "p1", "Tidy up."))
	c.run(time.Second)
	release := c.holds("talk d-a")
	c.open("d-a")
	c.run(9 * time.Second)
	c.wantReads("before 10 seconds", "talk d-a", 1)
	if _, ok := c.store.Get(store.TalkKey("d-a")); ok {
		t.Error("the conversation has an entry before 10 seconds")
	}
	c.run(2 * time.Second)
	if got := c.talk("d-a"); got.Status != pagedata.StatusUnreadable || got.Error != noAnswer {
		t.Errorf("after 10 seconds, the entry says %q, %q", got.Status, got.Error)
	}
	c.wantPlaces("with a read that hangs", 0)
	release()
	c.run(time.Second)
	c.wantTexts("once it answered", "d-a", "Tidy up.")
}

// While reads that hang have both places, a conversation waits 10 seconds for
// each two of them that are ahead of it, and no longer.
func TestAConversationBehindReadsThatHang(t *testing.T) {
	c := newTalking(t, "/ws:a", "/ws:b", "/ws:c", "/ws:d", "/ws:e")
	for _, s := range []string{"s-a", "s-b", "s-c", "s-d", "s-e"} {
		c.writes(s, asked(s, "p1", "Tidy up."))
	}
	c.run(time.Second)
	hang := []string{"d-a", "d-b", "d-c", "d-d"}
	for _, id := range hang {
		defer c.holds("talk " + id)()
	}
	c.open(hang...)
	c.run(time.Second)
	c.open(append(hang, "d-e")...)
	want := func(when string, hanging, behind int) {
		t.Helper()
		n := 0
		for _, id := range hang {
			n += c.reads("talk " + id)
		}
		if n != hanging {
			t.Errorf("%s, %d of the reads that hang have begun, want %d", when, n, hanging)
		}
		c.wantReads(when, "talk d-e", behind)
	}
	c.run(8 * time.Second)
	want("before 10 seconds", 2, 0)
	c.run(2 * time.Second)
	want("after 10 seconds", 4, 0)
	c.run(8 * time.Second)
	want("before 20 seconds", 4, 0)
	c.run(2 * time.Second)
	want("after 20 seconds", 4, 1)
	c.wantTexts("after 20 seconds", "d-e", "Tidy up.")
}

// The items a conversation has stay when reads of it are given up on, also when
// the clock is set meanwhile: that it can't be read says nothing against them.
func TestItemsStayWhenReadsAreGivenUpOn(t *testing.T) {
	c := newTalking(t, "/ws:a")
	text := asked("s-a", "p1", "Tidy up.")
	c.writes("s-a", text)
	c.says(1, "s-a", busyRecord)
	c.open("d-a")
	c.run(2 * time.Second)
	r := c.reader("d-a")
	releases := []func(){c.holds("talk d-a")}
	c.writes("s-a", text+says("s-a", "m1", "All tidy."))
	stays := func(when string, reads int) {
		t.Helper()
		c.run(12 * time.Second)
		c.wantReads(when, "talk d-a", reads)
		c.wantPlaces(when, 0)
		c.wantTexts(when, "d-a", "Tidy up.")
		if got := change(t, r); got != nil {
			t.Errorf("%s, the entries %q changed", when, got)
		}
	}
	stays("with a read given up on", 2)
	releases = append(releases, c.holds("talk d-a"))
	c.jump(time.Hour)
	stays("with another given up on, an hour later", 3)
	for _, release := range releases {
		release()
	}
	c.run(time.Second)
	c.wantTexts("once they're back", "d-a", "Tidy up.", "All tidy.")
}

// A conversation there's no room to read says so too, after 10 seconds: one
// opened again with as many of its reads out as may be, and one opened while
// others have both places.
func TestAConversationThatCantBeReadYet(t *testing.T) {
	for _, how := range []string{"its own reads hang", "others have the places"} {
		t.Run(how, func(t *testing.T) {
			c := newTalking(t, "/ws:a")
			text := asked("s-a", "p1", "Tidy up.")
			c.writes("s-a", text)
			c.run(time.Second)
			var free func()
			if how == "its own reads hang" {
				var releases []func()
				c.open("d-a")
				for i := range maxStuck {
					text += says("s-a", fmt.Sprintf("m%d", i), "More.")
					c.writes("s-a", text)
					releases = append(releases, c.holds("talk d-a"))
					c.run(11 * time.Second)
				}
				c.wantReads("with four that hang", "talk d-a", maxStuck)
				c.open()
				c.run(time.Second)
				free = func() {
					for _, release := range releases {
						release()
					}
				}
			} else {
				for range cap(c.Talks.Slots) {
					c.Talks.Slots <- struct{}{}
				}
				free = func() {
					for range cap(c.Talks.Slots) {
						<-c.Talks.Slots
					}
				}
			}
			before := c.reads("talk d-a")
			c.open("d-a")
			c.run(9 * time.Second)
			if _, ok := c.store.Get(store.TalkKey("d-a")); ok {
				t.Error("the conversation has an entry before 10 seconds")
			}
			c.run(2 * time.Second)
			if v, ok := c.store.Get(store.TalkKey("d-a")); !ok {
				t.Error("after 10 seconds, the conversation has no entry")
			} else if got := v.(store.Talk); got.Status != pagedata.StatusUnreadable || got.Error != noAnswer {
				t.Errorf("after 10 seconds, the entry says %q, %q", got.Status, got.Error)
			}
			c.wantReads("while there's no room", "talk d-a", before)
			free()
			c.run(2 * time.Second)
			if got := c.talk("d-a"); got.Status != pagedata.StatusOK || got.Error != "" {
				t.Errorf("once there's room, the entry says %q, %q", got.Status, got.Error)
			}
		})
	}
}

// A window that asks for an earlier start of a record that can't be read doesn't
// have it read over and over: it waits out the minute like any other.
func TestAStartInARecordThatCantBeRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	c := newTalking(t, "/ws:a")
	c.writes("s-a", long("s-a"))
	c.open("d-a")
	c.run(time.Second)
	was := c.talk("d-a")
	path := transcript.RecordPath(c.HarnessHome, "/ws/inst", "s-a")
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	c.asks("d-a", was.Record, 0)
	defer c.open() // Ends the reads of a Loop that goes on and on.
	// Reads over and over follow one another without a tick, so run would never
	// see one end with no other out, and fail.
	c.run(2 * time.Second)
	c.wantReads("with a start asked for in a record that can't be read", "talk d-a", 2)
	if got := c.talk("d-a").Status; got != pagedata.StatusUnreadable {
		t.Errorf("the status is %q, want %q", got, pagedata.StatusUnreadable)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	c.run(65 * time.Second)
	if got := c.talk("d-a"); got.Status != pagedata.StatusOK || *got.Start != 0 {
		t.Errorf("once it can be read, the entry says %q and starts at %v", got.Status, got.Start)
	}
}

// clockJumps runs test for a machine that slept for an hour, or a clock that was
// set forward, and for a clock that was set back.
func clockJumps(t *testing.T, test func(t *testing.T, by time.Duration)) {
	for _, by := range []time.Duration{time.Hour, -time.Hour} {
		t.Run(by.String(), func(t *testing.T) { test(t, by) })
	}
}

// A read under way as the machine slept, or as the clock was set, hasn't taken
// all that time: it has its place, and its conversation no error, for 10 seconds
// from then.
func TestAConversationReadAsTheClockJumps(t *testing.T) {
	clockJumps(t, func(t *testing.T, by time.Duration) {
		c := newTalking(t, "/ws:a")
		c.writes("s-a", asked("s-a", "p1", "Tidy up."))
		c.run(time.Second)
		release := c.holds("talk d-a")
		c.open("d-a")
		c.run(2 * time.Second)
		c.wantReads("before the clock jumps", "talk d-a", 1)
		c.jump(by)
		c.run(5 * time.Second)
		c.wantPlaces("5 seconds after the clock jumped", 1)
		if _, ok := c.store.Get(store.TalkKey("d-a")); ok {
			t.Error("the conversation has an entry 5 seconds after the clock jumped")
		}
		c.run(6 * time.Second)
		c.wantPlaces("11 seconds after the clock jumped", 0)
		if v, _ := c.store.Get(store.TalkKey("d-a")); v == nil || v.(store.Talk).Error != noAnswer {
			t.Errorf("11 seconds after the clock jumped, the entry is %+v", v)
		}
		release()
		c.run(time.Second)
		c.wantTexts("once it answered", "d-a", "Tidy up.")
	})
}

// So has the read of a closing message.
func TestAClosingReadAsTheClockJumps(t *testing.T) {
	clockJumps(t, func(t *testing.T, by time.Duration) {
		c := newTalking(t, "/ws:a")
		c.writes("s-a", asked("s-a", "p1", "Tidy up.")+says("s-a", "m1", "All tidy.")+turnEnd("s-a"))
		c.says(1, "s-a", idleRecord)
		c.run(time.Second)
		release := c.holds("closing d-a")
		c.open()
		c.run(2 * time.Second)
		c.wantReads("before the clock jumps", "closing d-a", 1)
		c.jump(by)
		c.run(5 * time.Second)
		c.wantPlaces("5 seconds after the clock jumped", 1)
		c.run(6 * time.Second)
		c.wantPlaces("11 seconds after the clock jumped", 0)
		release()
		c.run(time.Second)
		c.wantClosing("once it answered", "d-a", "All tidy.")
	})
}

// Closing messages wait for the first look at a conversation someone opened,
// for 10 seconds at most, and from the jump when the clock jumps meanwhile. The
// conversation says by then that it couldn't be read.
func TestAFirstLookAsTheClockJumps(t *testing.T) {
	clockJumps(t, func(t *testing.T, by time.Duration) {
		c := newTalking(t, "/ws:a", "/ws:b")
		c.writes("s-a", asked("s-a", "p1", "Build it."))
		c.writes("s-b", asked("s-b", "p1", "Tidy up.")+says("s-b", "m1", "All tidy.")+turnEnd("s-b"))
		c.says(2, "s-b", idleRecord)
		c.run(time.Second)
		release := c.hangs("d-a", "s-a")
		c.open("d-a")
		c.run(2 * time.Second)
		c.wantMark("before the clock jumps", "d-b", pagedata.MarkYourTurn)
		c.jump(by)
		c.run(5 * time.Second)
		c.wantReads("5 seconds after the clock jumped", "closing d-b", 0)
		c.run(6 * time.Second)
		c.wantReads("11 seconds after the clock jumped", "closing d-b", 1)
		if v, _ := c.store.Get(store.TalkKey("d-a")); v == nil || v.(store.Talk).Error != noAnswer {
			t.Errorf("11 seconds after the clock jumped, the entry is %+v", v)
		}
		release()
		c.run(time.Second)
		c.wantTexts("once the look is back", "d-a", "Build it.")
	})
}

// What windows show is said once, to the conversations and the koto reads alike.
func TestShowReachesTheConversationsAndKoto(t *testing.T) {
	c := newTalking(t, "/ws:a")
	k := asksKoto(t, c.marking)
	c.writes("s-a", asked("s-a", "p1", "Tidy up.")+says("s-a", "m1", "All tidy.")+turnEnd("s-a"))
	c.says(1, "s-a", idleRecord)
	c.run(5 * time.Second)
	k.wantReads("with no window", 0, 0)
	c.wantReads("with no window", "talk d-a", 0)
	c.wantReads("with no window", "closing d-a", 0)

	c.open("d-a")
	c.run(5 * time.Second)
	k.wantReads("in a window", 1, 1)
	c.wantTexts("in a window", "d-a", "Tidy up.", "All tidy.")
	c.wantClosing("in a window", "d-a", "All tidy.")
}

// With no window, no record is looked at or read.
func TestNothingIsReadWithoutAWindow(t *testing.T) {
	c := newTalking(t, "/ws:a")
	c.writes("s-a", asked("s-a", "p1", "Tidy up.")+says("s-a", "m1", "All tidy."))
	c.says(1, "s-a", idleRecord)
	c.run(5 * time.Second)
	c.Sent() // Has the sessions listed again.
	c.run(70 * time.Second)
	c.wantMark("a minute later", "d-a", pagedata.MarkYourTurn)
	looked := c.looksAt("s-a")
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.began) != 0 || looked != 0 {
		t.Errorf("there were %d looks at the record and the reads %q", looked, c.began)
	}
}
