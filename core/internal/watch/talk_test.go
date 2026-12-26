package watch

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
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
	c := &talking{marking: newMarking(t, sessions...), held: map[string]*block{}, gone: map[string]*block{}, stuck: map[string]int{}}
	src := transcript.Source{Home: c.HarnessHome}
	c.look = func(path string) (fs.FileInfo, error) {
		c.mu.Lock()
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
		Read: func(ctx context.Context, t tasks.Task, w pagedata.ConversationWindow) (doc pagedata.Conversation) {
			read("talk "+t.Entry.ID, func() { doc = src.Conversation(ctx, t, w) })
			return doc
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

func (c *talking) wantReads(when, name string, want int) {
	c.t.Helper()
	if got := c.reads(name); got != want {
		c.t.Errorf("%s, there have been %d reads of %q, want %d", when, got, name, want)
	}
}

// open has one window for each id, all on /ws.
func (c *talking) open(ids ...string) {
	in := store.Interest{Windows: []store.Window{{Workspace: "/ws"}}}
	for _, id := range ids {
		in.Windows = append(in.Windows, store.Window{Open: id})
	}
	c.Show(in)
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
	c.run(time.Minute)
	c.wantReads("with nothing new for a minute", "talk d-a", 3)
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
	c.Show(store.Interest{Windows: []store.Window{{Workspace: "/ws"}, {Workspace: "/ws"}}})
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
	c.wantReads("with a record that doesn't move", "closing d-a", 1)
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

// A session that left the list keeps its conversation while it's open.
func TestAConversationThatLeftTheList(t *testing.T) {
	c := newTalking(t, "/ws:a", "/ws:b")
	c.writes("s-a", asked("s-a", "p1", "Tidy up."))
	c.open("d-a")
	c.run(time.Second)
	c.niwa.set(func() { c.niwa.result = listed("/ws:b") })
	c.run(70 * time.Second)
	c.wantSessions("a minute later", "d-b")
	if !c.talk("d-a").Unlisted {
		t.Error("the conversation isn't said to be of a session that's not listed")
	}
	c.wantTexts("off the list", "d-a", "Tidy up.")
	c.open()
	c.run(time.Second)
	if _, ok := c.store.Get(store.TalkKey("d-a")); ok {
		t.Error("the conversation is there with no window on it")
	}
	if len(c.talks.by) != 0 {
		t.Errorf("the Loop still keeps %d conversations", len(c.talks.by))
	}
}

// asks has one window open id from the place at in the record named record.
func (c *talking) asks(id, record string, at int64) {
	c.Show(store.Interest{Windows: []store.Window{{Workspace: "/ws", Open: id, Record: record, Start: &at}}})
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
			text := asked("s-a", "p1", "Tidy up.")
			c.writes("s-a", text)
			c.writes("s-b", asked("s-b", "p1", "Build it."))
			c.says(1, "s-a", busyRecord)
			c.says(2, "s-b", busyRecord)
			c.open("d-a", "d-b")
			c.run(2 * time.Second)

			var release func()
			if how == "look" {
				var b *block
				b, release = c.blocks("d-a")
				c.set(func() { c.gone[transcript.RecordPath(c.HarnessHome, "/ws/inst", "s-a")] = b })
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
			c.Sent()
			c.run(3 * time.Second)
			c.wantTexts("while it hangs", "d-a", "Tidy up.")
			c.wantTexts("while another hangs", "d-b", "Build it.", "Built.")
			c.wantMark("while another's conversation hangs", "d-b", pagedata.MarkYourTurn)
			c.wantClosing("while another's conversation hangs", "d-b", "Built.")
			if now, _ := c.niwa.counts("/ws"); now == lists {
				t.Error("niwa wasn't run while a conversation hung")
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
	if n := len(c.Talks.Slots); n != 0 {
		t.Errorf("the read that hangs keeps %d places", n)
	}
	release()
	c.run(time.Second)
	c.wantTexts("once it answered", "d-a", "Tidy up.")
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
		if n := len(c.Talks.Slots); n != 0 {
			t.Errorf("%s, it keeps %d places", when, n)
		}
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

// A read under way as the machine slept, or as the clock was set, hasn't taken
// all that time.
func TestAConversationReadAsTheClockJumps(t *testing.T) {
	for _, by := range []time.Duration{time.Hour, -time.Hour} {
		t.Run(by.String(), func(t *testing.T) {
			c := newTalking(t, "/ws:a")
			c.writes("s-a", asked("s-a", "p1", "Tidy up."))
			c.run(time.Second)
			release := c.holds("talk d-a")
			c.open("d-a")
			c.run(2 * time.Second)
			c.wantReads("before the clock jumps", "talk d-a", 1)
			c.jump(by)
			c.run(5 * time.Second)
			if _, ok := c.store.Get(store.TalkKey("d-a")); ok {
				t.Error("the conversation has an entry 5 seconds after the clock jumped")
			}
			c.run(6 * time.Second)
			if got := c.talk("d-a"); got.Error != noAnswer {
				t.Errorf("10 seconds after the clock jumped, the entry says %q", got.Error)
			}
			release()
			c.run(time.Second)
			c.wantTexts("once it answered", "d-a", "Tidy up.")
		})
	}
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
	looked := 0
	look := c.look
	c.look = func(path string) (fs.FileInfo, error) {
		if strings.HasSuffix(path, "s-a.jsonl") {
			c.set(func() { looked++ })
		}
		return look(path)
	}
	c.run(70 * time.Second)
	c.wantMark("a minute later", "d-a", pagedata.MarkYourTurn)
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.began) != 0 || looked != 0 {
		t.Errorf("there were %d looks at the record and the reads %q", looked, c.began)
	}
}
