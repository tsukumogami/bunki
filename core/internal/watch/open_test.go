package watch

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
)

// on is what a feed's windows show, each written "workspace", "workspace id" or
// " id" for a window that names no workspace.
func on(windows ...string) (in store.Interest) {
	for _, w := range windows {
		root, id, _ := strings.Cut(w, " ")
		in.Windows = append(in.Windows, store.Window{Workspace: root, Open: id})
	}
	return in
}

// silent is one window with d-a open that last answered so many seconds ago.
func silent(seconds int) store.Interest {
	return store.Interest{Windows: []store.Window{{Workspace: "/ws", Open: "d-a", Silent: seconds}}}
}

func (c *clocked) wantOpen(when, id string, want bool) {
	c.t.Helper()
	c.Loop.mu.Lock()
	defer c.Loop.mu.Unlock()
	if got := c.isOpen(id); got != want {
		c.t.Errorf("%s, %s counts as open: %v, want %v", when, id, got, want)
	}
}

// openFor has d go by and checks at each tick that id counts as open.
func (c *talking) openFor(when, id string, d time.Duration) {
	c.t.Helper()
	for ; d > 0; d -= Tick {
		c.run(Tick)
		c.wantOpen(when, id, true)
	}
}

// both is a Loop that reads conversations and asks koto, with a stopped session
// a in /ws whose wait koto knows.
func both(t *testing.T, sessions ...string) (*talking, *stopping) {
	t.Helper()
	c := newTalking(t, append([]string{"/ws:a"}, sessions...)...)
	k := asksKoto(t, c.marking)
	k.koto.wait["s-a"] = waiting("report-check")
	c.writes("s-a", asked("s-a", "p1", "Tidy up."))
	c.says(1, "s-a", questionRecord)
	return c, k
}

// runs is how often niwa was asked for the sessions, koto for a's wait and mode,
// and how many conversations and closing messages were read.
func runs(c *talking, k *stopping) string {
	lists, _ := c.niwa.counts("/ws")
	waits, modes := k.koto.counts("s-a")
	c.mu.Lock()
	defer c.mu.Unlock()
	return fmt.Sprintf("%d listings, %d waits, %d modes, reads %q", lists, waits, modes, c.began)
}

// A window that stopped answering counts until 30 seconds after its last answer,
// however long ago it says that was, whether or not its feed ends meanwhile.
func TestASilentWindow(t *testing.T) {
	for _, row := range []struct {
		silent int
		left   time.Duration
	}{{1, 29 * time.Second}, {12, 18 * time.Second}, {29, time.Second}} {
		t.Run(fmt.Sprint(row.silent), func(t *testing.T) {
			c := newTalking(t, "/ws:a")
			c.run(time.Second)
			c.SetFeed("f", silent(row.silent))
			c.openFor("before 30 seconds", "d-a", row.left)
			c.run(Tick)
			c.wantOpen("after 30 seconds", "d-a", false)

			c.SetFeed("f", on("/ws d-a"))
			c.run(time.Minute)
			c.wantOpen("answering again", "d-a", true)
		})
	}

	c := newTalking(t, "/ws:a")
	c.run(time.Second)
	for _, long := range []int{30, 1 << 62} {
		c.SetFeed("f", silent(long))
		c.wantOpen(fmt.Sprintf("silent for %d seconds", long), "d-a", false)
	}
	c.SetFeed("f", silent(20))
	c.run(5 * time.Second)
	c.EndFeed("f")
	c.openFor("its feed ended 5 seconds before", "d-a", 5*time.Second)
	c.run(Tick)
	c.wantOpen("its feed ended, 30 seconds after its answer", "d-a", false)

	c.SetFeed("g", silent(20))
	c.SetFeed("h", on("/ws d-a"))
	c.openFor("with another window that answers", "d-a", time.Minute)
}

// What an ended feed's windows had open counts as open for 15 seconds more, and
// the workspaces they showed no longer. A feed that names it inside them keeps it
// open throughout.
func TestAFeedEnds(t *testing.T) {
	c, _ := both(t)
	c.SetFeed("one", on("/ws d-a"))
	c.run(5 * time.Second)
	c.EndFeed("one")
	c.Loop.mu.Lock()
	if now, kept := c.shows("/ws", ""); now || !kept {
		t.Errorf("the workspace of an ended feed is shown: %v, and kept: %v; want it only kept", now, kept)
	}
	c.Loop.mu.Unlock()
	c.openFor("before 15 seconds", "d-a", endedFor)
	c.run(Tick)
	c.wantOpen("after 15 seconds", "d-a", false)
	c.EndFeed("one") // As a handler that ends twice would.
	c.wantOpen("ended again", "d-a", false)
	c.run(14 * time.Second)
	c.wantStates("29 seconds after the end", []string{"d-a"}, "r")
	c.run(time.Second)
	c.wantStates("30 seconds after the end", []string{"d-a"}, "-")

	c.SetFeed("two", on("/ws d-a"))
	c.run(time.Second)
	for i := range 5 {
		c.EndFeed([]string{"two", "three"}[i%2])
		c.openFor("between two feeds", "d-a", 14*time.Second)
		c.SetFeed([]string{"three", "two"}[i%2], on("/ws d-a"))
		c.openFor("with the next feed", "d-a", 20*time.Second)
	}
	c.wantReads("with one feed after another", "talk d-a", 2)
	if n := c.talks.by["d-a"].opening; n != 3 {
		t.Errorf("reading it began and ended %d times, want begun, ended and begun again", n)
	}
}

// A new feed inside the 30 seconds after one ended has all there was in its first
// commit, and sets off no run of niwa or koto and no read: not after 15 seconds
// either, nor with an answer over a minute old.
func TestTheNextFeedFindsWhatWasKept(t *testing.T) {
	for _, after := range []time.Duration{0, 10 * time.Second, 20 * time.Second, 29 * time.Second} {
		t.Run(after.String(), func(t *testing.T) {
			c, k := both(t)
			c.SetFeed("one", on("/ws d-a"))
			c.run(80 * time.Second)
			lists, _ := c.niwa.counts("/ws")
			c.EndFeed("one")
			c.run(after)
			before := runs(c, k)
			if now, _ := c.niwa.counts("/ws"); now != lists {
				t.Fatalf("niwa's regular run came in the %s, which this test can't tell from another", after)
			}

			r := c.store.Reader(on("/ws d-a"))
			c.SetFeed("two", on("/ws d-a"))
			line, err := r.Next(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if a := line.Put[store.SessionKey("d-a")].(store.Session).WaitAnswer; a == nil || a.Status != pagedata.WaitOK {
				t.Errorf("the first commit has the wait %+v", a)
			}
			if talk := line.Talks[store.TalkKey("d-a")]; len(talk.Items) == 0 || talk.Head.Status != pagedata.StatusOK {
				t.Errorf("the first commit has the conversation %+v", talk)
			}
			c.run(5 * time.Second)
			if now := runs(c, k); now != before {
				t.Errorf("the next feed has led to %s, want no more than %s", now, before)
			}
		})
	}
}

// Once the last window on a conversation closes, it's read for 30 seconds more
// and then no longer. koto's answers about the workspace go then too, and a
// window that shows it again gets none until koto has answered anew.
func TestAWindowCloses(t *testing.T) {
	c, k := both(t)
	c.says(1, "s-a", idleRecord) // On a question its record is looked at anyway.
	c.SetFeed("f", on("/ws d-a"))
	c.run(5 * time.Second)
	k.wantWait("in a window", "1")
	c.SetFeed("f", on("/other"))
	c.wantOpen("with the window on another workspace", "d-a", false)
	c.run(20 * time.Second)
	text := asked("s-a", "p1", "Tidy up.") + says("s-a", "m1", "All tidy.")
	c.writes("s-a", text)
	c.run(9 * time.Second)
	c.wantTexts("29 seconds later", "d-a", "Tidy up.", "All tidy.")
	c.wantReads("29 seconds later", "talk d-a", 2)
	k.wantWait("29 seconds later", "1")

	c.run(2 * time.Second)
	if _, ok := c.store.Get(store.TalkKey("d-a")); ok {
		t.Error("31 seconds later, the conversation is still there")
	}
	k.wantWait("31 seconds later", "")
	looks := c.looksAt("s-a")
	c.writes("s-a", text+says("s-a", "m2", "And swept."))
	c.run(time.Minute)
	c.wantReads("a minute and a half later", "talk d-a", 2)
	if n := c.looksAt("s-a") - looks; n != 0 {
		t.Errorf("with no window on it, the record was looked at %d times", n)
	}

	release := k.koto.hold(waitRead)
	c.SetFeed("f", on("/ws d-a"))
	k.stepWith("koto", 3*time.Second)
	k.wantWait("in a window again, with koto still to answer", "")
	release()
	c.run(time.Second)
	k.wantWait("in a window again", "2")
	c.wantTexts("in a window again", "d-a", "Tidy up.", "All tidy.", "And swept.")
}

// A person who closes a conversation and opens it again never sees it as it was
// before: what was kept goes at once, and the entry that comes has what the
// record holds by then. A window that has it open all along keeps it there.
func TestAConversationOpenedAgainIsReadAnew(t *testing.T) {
	for _, away := range []time.Duration{0, time.Second, 29 * time.Second} {
		t.Run(away.String(), func(t *testing.T) {
			c := newTalking(t, "/ws:a")
			c.writes("s-a", asked("s-a", "p1", "Tidy up."))
			c.SetFeed("f", on("/ws d-a"))
			c.run(5 * time.Second)
			c.SetFeed("f", on("/ws"))
			c.run(away)
			c.writes("s-a", asked("s-a", "p1", "Tidy up.")+says("s-a", "m1", "All tidy."))
			release := c.holds("talk d-a")
			c.SetFeed("f", on("/ws d-a"))
			c.wantStates("as it's opened again", []string{"d-a"}, "-")
			c.run(time.Second)
			c.wantStates("while it's read", []string{"d-a"}, "-")
			release()
			c.run(Tick)
			c.wantTexts("opened again", "d-a", "Tidy up.", "All tidy.")
		})
	}

	c := newTalking(t, "/ws:a")
	c.writes("s-a", asked("s-a", "p1", "Tidy up."))
	c.SetFeed("f", on("/ws d-a"))
	c.SetFeed("g", on("/ws d-a"))
	c.run(5 * time.Second)
	c.SetFeed("f", on("/ws"))
	c.SetFeed("f", on("/ws d-a"))
	c.wantStates("open in another window all along", []string{"d-a"}, "r")
	c.run(time.Second)
	c.wantReads("open in another window all along", "talk d-a", 1)
}

// many is a Loop with n sessions in /ws, each with a record of its own.
func many(t *testing.T, n int) (c *talking, ids, windows []string) {
	t.Helper()
	var sessions []string
	for i := range n {
		sessions = append(sessions, fmt.Sprintf("/ws:%02d", i))
		ids = append(ids, fmt.Sprintf("d-%02d", i))
		windows = append(windows, " "+ids[i])
	}
	c = newTalking(t, sessions...)
	for i := range n {
		s := fmt.Sprintf("s-%02d", i)
		c.writes(s, asked(s, "p1", "Tidy up."))
	}
	c.run(time.Second)
	return c, ids, windows
}

// states are which of ids can be read, "r", say that too many are open, "b", or
// have no entry, "-".
func (c *talking) states(ids []string) string {
	c.t.Helper()
	out := ""
	for _, id := range ids {
		v, ok := c.store.Get(store.TalkKey(id))
		switch talk, _ := v.(store.Talk); {
		case !ok:
			out += "-"
		case talk.Status == pagedata.StatusOK:
			out += "r"
		case talk.Status == pagedata.StatusUnreadable && talk.Error == tooManyOpen:
			out += "b"
		default:
			c.t.Fatalf("%s's entry says %q, %q", id, talk.Status, talk.Error)
		}
	}
	return out
}

func (c *talking) wantStates(when string, ids []string, want string) {
	c.t.Helper()
	if got := c.states(ids); got != want {
		c.t.Errorf("%s, the conversations are\n%s, want\n%s", when, got, want)
	}
}

// 32 different conversations are open at most, over all feeds. The next one says
// so, and is read by itself as soon as another is closed. The places go to those
// open longest.
func TestTheThirtyThirdConversation(t *testing.T) {
	c, ids, windows := many(t, 35)
	r := strings.Repeat
	c.SetFeed("one", on(windows[:20]...))
	c.SetFeed("two", on(append([]string{windows[0]}, windows[15:32]...)...))
	c.run(3 * time.Second)
	c.wantStates("with 32 open", ids, r("r", 32)+"---")
	c.SetFeed("three", on(windows[33], windows[32]))
	c.SetFeed("four", on(windows[34]))
	c.wantStates("as three more are opened", ids, r("r", 32)+"bbb")
	c.run(20 * time.Second)
	c.wantStates("20 seconds later", ids, r("r", 32)+"bbb")
	c.wantReads("without a place", "talk d-32", 0)

	c.SetFeed("one", on(windows[1:20]...))
	c.run(time.Second)
	c.wantStates("with the first closed in one of two windows", ids, r("r", 32)+"bbb")
	c.SetFeed("two", on(windows[15:32]...))
	c.run(time.Second)
	c.wantStates("with it closed in both", ids, "-"+r("r", 31)+"brb")
	c.SetFeed("one", on(windows[2:20]...))
	c.run(time.Second)
	c.wantStates("with the second closed", ids, "--"+r("r", 31)+"rb")

	// What's closed keeps what was read, while there's room beside the open ones,
	// and goes the oldest first.
	c.SetFeed("one", on(windows[5:20]...))
	c.run(time.Second)
	c.SetFeed("one", on(windows[7:20]...))
	c.run(time.Second)
	c.wantStates("with five more closed and one waiting", ids, "---"+r("r", 32))
	c.SetFeed("one", on(append([]string{windows[0]}, windows[7:20]...)...))
	c.run(time.Second)
	c.wantStates("with the first opened again", ids, "r--"+"-"+r("r", 31))
}

// A session niwa doesn't list takes no place, and is read once it's listed.
func TestAnUnlistedSessionTakesNoPlace(t *testing.T) {
	c, ids, windows := many(t, 32)
	var unknown []string
	for i := range 40 {
		unknown = append(unknown, fmt.Sprintf(" d-x%02d", i))
	}
	c.SetFeed("one", on(unknown...))
	c.SetFeed("two", on(windows...))
	c.run(3 * time.Second)
	c.wantStates("beside 40 niwa doesn't list", ids, strings.Repeat("r", 32))
	c.niwa.set(func() { c.niwa.result.Sessions = append(c.niwa.result.Sessions, listed("/ws:x00").Sessions...) })
	c.Sent()
	c.run(3 * time.Second)
	c.wantStates("with one of them listed", append(ids, "d-x00"), strings.Repeat("r", 32)+"b")
	c.SetFeed("two", on(windows[1:]...))
	c.run(time.Second)
	if got := c.talk("d-x00"); got.Status != pagedata.StatusNothingRecorded {
		t.Errorf("with a place free, its entry says %q, %q", got.Status, got.Error)
	}
}

// A stopped session's closing message is read while a window has it open, also
// when that window names no workspace, or another one than the session's.
func TestAClosingMessageOfAnOpenSession(t *testing.T) {
	for name, window := range map[string]string{"no workspace": " d-a", "another workspace": "/other d-a"} {
		t.Run(name, func(t *testing.T) {
			c := newTalking(t, "/ws:a", "/other:b")
			c.writes("s-a", asked("s-a", "p1", "Tidy up.")+says("s-a", "m1", "All tidy.")+turnEnd("s-a"))
			c.says(1, "s-a", idleRecord)
			c.SetFeed("f", on("/other"))
			c.run(5 * time.Second)
			c.wantClosing("with the other workspace shown", "d-a", "")
			c.SetFeed("f", on(window))
			c.run(5 * time.Second)
			c.wantClosing("open in a window that names "+name, "d-a", "All tidy.")
			c.wantReads("open in a window that names "+name, "closing d-a", 1)
		})
	}
}

// Conversations a window has open are read before those that are only kept.
func TestAnOpenConversationGoesFirst(t *testing.T) {
	c, _, windows := many(t, 4)
	c.SetFeed("f", on(windows[:3]...))
	c.run(3 * time.Second)
	// The last one read, so it would be last by how long ago that was.
	c.SetFeed("f", on(windows[3]))
	c.run(3 * time.Second)
	for range 2 {
		c.Talks.Slots <- struct{}{}
	}
	for i := range 4 {
		s := fmt.Sprintf("s-%02d", i)
		c.writes(s, asked(s, "p1", "Tidy up.")+says(s, "m1", "All tidy."))
	}
	c.run(2 * time.Second)
	c.mu.Lock()
	before := len(c.began)
	c.mu.Unlock()
	<-c.Talks.Slots
	c.run(time.Second)
	<-c.Talks.Slots
	c.mu.Lock()
	defer c.mu.Unlock()
	if got := c.began[before:]; len(got) != 4 || got[0] != "talk d-03" {
		t.Errorf("the conversations were read in the order %q, want the open one first", got)
	}
}

// A clock that was set, or a machine that slept, ends nothing by itself: what
// was counted starts over from there.
func TestWhatCountsAsTheClockJumps(t *testing.T) {
	clockJumps(t, func(t *testing.T, by time.Duration) {
		c := newTalking(t, "/ws:a", "/ws:b", "/ws:c")
		for _, s := range []string{"s-a", "s-b", "s-c"} {
			c.writes(s, asked(s, "p1", "Tidy up."))
		}
		c.SetFeed("silent", silent(10))
		c.SetFeed("ended", on(" d-b"))
		c.SetFeed("closed", on(" d-c"))
		c.run(5 * time.Second)
		c.EndFeed("ended")
		c.SetFeed("closed", on())
		c.run(5 * time.Second)
		c.jump(by)
		c.run(14 * time.Second)
		c.wantOpen("14 seconds after the jump", "d-a", true)
		c.wantOpen("14 seconds after the jump", "d-b", true)
		c.wantStates("14 seconds after the jump", []string{"d-a", "d-b", "d-c"}, "rrr")
		c.run(2 * time.Second)
		c.wantOpen("16 seconds after the jump", "d-a", true)
		c.wantOpen("16 seconds after the jump", "d-b", false)
		c.run(15 * time.Second)
		c.wantOpen("31 seconds after the jump", "d-a", false)
		c.wantStates("31 seconds after the jump", []string{"d-a", "d-b", "d-c"}, "r--")
	})
}

// A read under way as its window closes, or as a feed ends and the next names
// the conversation, counts. One of a conversation that was let go of doesn't.
func TestAReadAsItsWindowCloses(t *testing.T) {
	for _, how := range []string{"closed", "its feed ended", "another feed", "let go of", "let go of and opened"} {
		t.Run(how, func(t *testing.T) {
			c := newTalking(t, "/ws:a")
			c.writes("s-a", asked("s-a", "p1", "Tidy up."))
			c.run(time.Second)
			release := c.holds("talk d-a")
			c.SetFeed("one", on("/ws d-a"))
			c.run(time.Second)
			c.wantReads("held up", "talk d-a", 1)
			want, reads := []string{"Tidy up."}, 1
			switch how {
			case "closed":
				c.SetFeed("one", on("/ws"))
			case "its feed ended":
				c.EndFeed("one")
			case "another feed":
				c.EndFeed("one")
				c.SetFeed("two", on("/ws d-a"))
			default:
				c.SetFeed("one", on("/ws"))
				c.run(lingers + time.Second)
				want = nil
			}
			if how == "let go of and opened" {
				c.SetFeed("one", on("/ws d-a"))
				want, reads = []string{"Tidy up."}, 2
			}
			release()
			c.run(Tick)
			c.wantReads("once it's back", "talk d-a", reads)
			if want == nil {
				if v, ok := c.store.Get(store.TalkKey("d-a")); ok {
					t.Errorf("a read of a conversation no window shows made the entry %+v", v)
				}
				return
			}
			c.wantTexts("once it's back", "d-a", want...)
		})
	}
}

// pages has koto unable to say one kind of thing about a, and a page show it for
// twelve minutes as show does, called at each tick with how many there were. It
// returns when a was read, each as the time from the start.
func pages(t *testing.T, kind int, show func(c *stopping, tick int)) (at []time.Duration) {
	t.Helper()
	c := newStopping(t, "/ws:a", "/ws:b")
	c.fails(kind, "s-a")
	c.says(1, "s-a", idleRecord)
	c.step(5*time.Second, false)
	start, n := c.now(), 0
	for tick := range int(12 * time.Minute / Tick) {
		show(c, tick)
		c.step(Tick, false)
		if now := c.reads(kind, "s-a"); now != n {
			at, n = append(at, c.now().Sub(start)), now
		}
	}
	return at
}

// A page that connects again and again, names the same windows again, or closes
// and opens the session again and again, gives a failing read no new tries, and
// has none made sooner. That holds for one that's away for longer than the 15
// seconds in which what it had open still counts.
func TestReconnectingTriesNoMore(t *testing.T) {
	// comes has a page connect every so often, away for a while before each.
	comes := func(every, away time.Duration, windows ...string) func(c *stopping, tick int) {
		return func(c *stopping, tick int) {
			switch at := time.Duration(tick) * Tick; at % every {
			case 0:
				c.SetFeed(fmt.Sprint(at/every), on(windows...))
			case every - away:
				c.EndFeed(fmt.Sprint(at / every))
			}
		}
	}
	for kind, name := range kindNames {
		steady := pages(t, kind, func(c *stopping, tick int) {
			if tick == 0 {
				c.SetFeed("f", on("/ws d-a"))
			}
		})
		if len(steady) < 7 {
			t.Fatalf("with one feed, a's %s was read at %v", name, steady)
		}
		for page, show := range map[string]func(c *stopping, tick int){
			"connects every 3 seconds":              comes(3*time.Second, time.Second, "/ws d-a"),
			"is away for 20 seconds each time":      comes(25*time.Second, 20*time.Second, "/ws d-a"),
			"is away for 20 seconds, no workspace":  comes(90*time.Second, 20*time.Second, " d-a"),
			"is away for 29 seconds every 2 minute": comes(2*time.Minute, 29*time.Second, "/ws d-a"),
			"names the same windows again": func(c *stopping, tick int) {
				if tick%8 == 0 {
					c.SetFeed("f", on("/ws d-a"))
				}
			},
			"closes and opens it": func(c *stopping, tick int) {
				if tick%8 == 0 {
					c.SetFeed("f", on([]string{"/ws", "/ws d-a"}[tick/8%2]))
				}
			},
			"opens it every 90 seconds": func(c *stopping, tick int) {
				if every := int(45 * time.Second / Tick); tick%every == 0 {
					c.SetFeed("f", on([]string{"/ws d-a", "/ws"}[tick/every%2]))
				}
			},
		} {
			t.Run(name+", "+page, func(t *testing.T) {
				got := pages(t, kind, show)
				if len(got) > len(steady) {
					t.Fatalf("a's %s was read at %v, and with one feed at %v", name, got, steady)
				}
				for i, at := range got {
					if at < steady[i] {
						t.Errorf("read %d of a's %s came at %s, and with one feed at %s", i+1, name, at, steady[i])
					}
				}
			})
		}
	}
}

// Over ten idle minutes, with a feed open on every session, nothing is run: not
// niwa, for the listing or the lineage of a workspace, and not koto.
func TestIdleWithAFeed(t *testing.T) {
	one, two := workspace(t), workspace(t)
	c, k := both(t, one+":b", two+":c")
	c.SetLineage(c.niwa.lineage)
	c.niwa.set(func() { c.niwa.result.Sessions[0].Exists = "yes" })
	c.says(2, "s-b", idleRecord)
	c.says(3, "s-c", busyRecord)
	c.SetFeed("f", on("/ws d-a", one+" d-b", two+" d-c", one, two))
	c.SetFeed("g", on("/ws d-a"))
	c.run(20 * time.Second)
	reads := func() (n [3]int) {
		k.koto.set(func() {
			for _, count := range k.koto.waits {
				n[0] += count
			}
			for _, count := range k.koto.modes {
				n[1] += count
			}
		})
		c.set(func() { n[2] = len(c.began) })
		return n
	}
	if got := reads(); got[0] != 2 || got[1] != 1 || got[2] == 0 {
		t.Fatalf("at first there were %d waits, %d modes and %d conversations read, want 2, 1 and some", got[0], got[1], got[2])
	}
	before := reads()
	lists, ones := c.niwa.counts(one)
	_, twos := c.niwa.counts(two)
	r := c.reader("d-a", "d-b", "d-c")
	c.unread()
	c.run(10 * time.Minute)
	if got := reads(); got[0] != before[0] || got[1] != before[1] {
		t.Errorf("ten idle minutes had koto asked %d times for waits and %d times for modes", got[0]-before[0], got[1]-before[1])
	}
	nowLists, nowOnes := c.niwa.counts(one)
	_, nowTwos := c.niwa.counts(two)
	for what, n := range map[string]int{"listing": nowLists - lists, "one lineage": nowOnes - ones, "other lineage": nowTwos - twos} {
		if n != 0 {
			t.Errorf("ten idle minutes ran the %s %d times", what, n)
		}
	}
	if got := change(t, r); got != nil {
		t.Errorf("in ten idle minutes the entries %q changed", got)
	}
}

// unread fails the test when a listed session's record can't be read, which
// would have conversations read again by the clock.
func (c *talking) unread() {
	c.t.Helper()
	for _, id := range c.listEntry().Sessions {
		if v, ok := c.store.Get(store.TalkKey(id)); ok && v.(store.Talk).Status == pagedata.StatusUnreadable {
			c.t.Fatalf("%s's conversation can't be read: %q", id, v.(store.Talk).Error)
		}
	}
}

// However many windows show a workspace, over however many feeds, niwa and koto
// are asked each question as often as for one.
func TestThreeWindowsAskOnce(t *testing.T) {
	count := func(show func(c *talking)) (int, int, int, int) {
		root := workspace(t)
		c, k := both(t, root+":b")
		clear(k.koto.wait) // With no wait on record its mode is asked for.
		c.SetLineage(c.niwa.lineage)
		show(c)
		for i := range 5 {
			c.run(30 * time.Second)
			c.says(1, "s-a", questionRecord+fmt.Sprintf(`,"updatedAt":%d`, i))
			c.run(15 * time.Second)
			c.says(1, "s-a", idleRecord+fmt.Sprintf(`,"updatedAt":%d`, i))
			c.Sent() // Has the sessions listed again.
			age(t, filepath.Join(root, ".niwa-lineage"), c.now())
			c.run(15 * time.Second)
		}
		lists, trees := c.niwa.counts(root)
		waits, modes := k.koto.counts("s-a")
		return lists, trees, waits, modes
	}
	lists, trees, waits, modes := count(func(c *talking) { c.SetFeed("f", on("/ws d-a")) })
	if waits < 5 || modes < 5 || lists < 4 || trees < 4 {
		t.Fatalf("with one window there were %d listings, %d lineage reads, %d waits and %d modes", lists, trees, waits, modes)
	}
	for name, show := range map[string]func(c *talking){
		"one feed": func(c *talking) { c.SetFeed("f", on("/ws d-a", "/ws d-a", "/ws")) },
		"three feeds": func(c *talking) {
			c.SetFeed("f", on("/ws d-a"))
			c.SetFeed("g", on("/ws d-a"))
			c.SetFeed("h", on("/ws"))
		},
	} {
		lists3, trees3, waits3, modes3 := count(show)
		for what, n := range map[string]int{"listings": lists3 - lists, "lineage reads": trees3 - trees, "waits": waits3 - waits, "modes": modes3 - modes} {
			if n < -1 || n > 1 {
				t.Errorf("with three windows of %s there were %+d %s", name, n, what)
			}
		}
	}
}

// failLook has the looks at the harness's records fail until the returned
// function is called.
func (c *stopping) failLook() (mend func()) {
	dir := filepath.Join(c.HarnessHome, "sessions")
	c.look = func(path string) (fs.FileInfo, error) {
		if path == dir {
			return nil, &fs.PathError{Op: "lstat", Path: path, Err: fs.ErrPermission}
		}
		return fsread.Lstat(path)
	}
	return func() { c.look = fsread.Lstat }
}

// A look at the harness's folder that fails takes no answer of koto's away, and
// has none read again.
func TestOneFailedLook(t *testing.T) {
	for name, record := range map[string]string{"at its turn": idleRecord, "on a question": questionRecord} {
		t.Run(name, func(t *testing.T) {
			c := newStopping(t, "/ws:a")
			c.says(1, "s-a", record)
			c.shows("/ws")
			c.step(5*time.Second, false)
			wait, mode := c.entry("d-a").WaitAnswer, c.entry("d-a").ModeAnswer
			_, modes := c.koto.counts("s-a")
			mend := c.failLook()
			c.step(time.Second, false)
			c.wantMark("with a look that failed", "d-a", pagedata.MarkUnknown)
			same := func(when string) {
				t.Helper()
				e := c.entry("d-a")
				if e.WaitAnswer == nil || wait == nil || e.WaitAnswer.Status != wait.Status {
					t.Errorf("%s, the wait answer is %+v, want %+v", when, e.WaitAnswer, wait)
				}
				if (e.ModeAnswer == nil) != (mode == nil) || mode != nil && *e.ModeAnswer != *mode {
					t.Errorf("%s, the mode answer is %+v, want %+v", when, e.ModeAnswer, mode)
				}
			}
			same("with a look that failed")
			c.step(20*time.Second, false)
			same("with looks that fail")
			mend()
			c.step(5*time.Second, false)
			same("once a look is good again")
			c.wantReads("once a look is good again", 1, modes)
		})
	}
}

// An answer of koto's goes when the session works again, also when a look failed
// just before that, when it leaves niwa's list, and when no window has shown it
// for 30 seconds, and it doesn't come back with the next stop.
func TestAnAnswerGoes(t *testing.T) {
	for name, row := range map[string]struct {
		goes  func(c *stopping)
		again func(c *stopping)
	}{
		"works again": {
			func(c *stopping) { c.says(1, "s-a", busyRecord) },
			func(c *stopping) { c.says(1, "s-a", questionRecord) },
		},
		"works again after a failed look": {
			func(c *stopping) {
				mend := c.failLook()
				c.step(time.Second, false)
				c.says(1, "s-a", busyRecord)
				mend()
			},
			func(c *stopping) { c.says(1, "s-a", questionRecord) },
		},
		"another harness session": {
			func(c *stopping) {
				c.failLook()
				c.niwa.set(func() { c.niwa.result = listed("/ws:b"); c.niwa.result.Sessions[0].DispatchID = "d-a" })
				c.Sent()
			},
			nil,
		},
		"leaves the list": {
			func(c *stopping) { c.niwa.set(func() { c.niwa.result = listed("/ws:b") }); c.Sent() },
			func(c *stopping) { c.niwa.set(func() { c.niwa.result = listed("/ws:a") }); c.Sent() },
		},
		"no window for 30 seconds": {
			func(c *stopping) { c.shows(); c.step(lingers, false) },
			func(c *stopping) { c.shows("/ws") },
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := newStopping(t, "/ws:a")
			c.koto.wait["s-a"] = waiting("report-check")
			c.says(1, "s-a", questionRecord)
			c.shows("/ws")
			c.step(5*time.Second, false)
			c.wantWait("at first", "1")
			row.goes(c)
			c.step(3*time.Second, false)
			if slices.Contains(c.listEntry().Sessions, "d-a") {
				c.wantWait("gone", "")
			}
			if row.again == nil {
				return
			}
			release := c.koto.hold(waitRead)
			row.again(c)
			c.stepWith("koto", 3*time.Second)
			c.wantWait("with koto still to answer", "")
			release()
			c.step(time.Second, false)
			c.wantWait("asked anew", "2")
		})
	}
}

// After an update of koto that brings waits and can't read a mode yet, the modes
// are read as soon as another koto is there, with no other sign. So is a wait
// that failed.
func TestKotoUpdateBringsWaitsOnly(t *testing.T) {
	c := newStopping(t, "/ws:a")
	bin := t.TempDir()
	c.Loop.koto.Search = []string{bin}
	install := func(text string) {
		file(t, filepath.Join(bin, "koto"), text, c.now())
		if err := os.Chmod(filepath.Join(bin, "koto"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	install("old")
	c.koto.set(func() { c.koto.tooOld = true })
	c.says(1, "s-a", idleRecord)
	c.shows("/ws")
	c.step(10*time.Second, false)
	c.wantWait("with the old koto", pagedata.WaitUpdateKoto)

	c.koto.set(func() { c.koto.tooOld = false })
	c.fails(modeRead, "s-a")
	install("with waits")
	c.step(3*time.Minute, false)
	c.wantWait("with one that has waits", pagedata.WaitOK)
	c.wantMode("with one that has waits", pagedata.ModeUnreadable)
	waits, modes := c.koto.counts("s-a")
	c.step(3*time.Minute, false)
	c.wantReads("in the 5 minutes between two tries", waits, modes)

	c.broken(false)
	install("with modes too")
	c.step(3*time.Second, false)
	c.wantMode("with one that has modes too", pagedata.ModeInteractive)
	c.wantReads("with one that has modes too", waits, modes+1)

	c.broken(true)
	c.signs(waitRead, 1, "s-a")
	c.step(3*time.Minute, false)
	c.wantWait("with a koto that fails", pagedata.WaitUnreadable)
	c.broken(false)
	install("mended")
	c.step(3*time.Second, false)
	c.wantWait("with a mended koto", pagedata.WaitOK)
}

// Refresh runs a listing and a lineage read at once and has koto asked again
// about the open session, and about each wait and mode that failed of the
// sessions the window shows, whose tries start over.
func TestRefresh(t *testing.T) {
	root := workspace(t)
	c := newStopping(t, root+":a", root+":b", root+":c", "/other:d")
	c.SetLineage(c.niwa.lineage)
	for i, s := range []string{"s-a", "s-b", "s-c", "s-d"} {
		c.says(i+1, s, idleRecord)
	}
	c.fails(waitRead, "s-b", "s-d")
	c.fails(modeRead, "s-c")
	c.shows(root, "/other")
	c.step(3*time.Minute, false) // The next try is over 2 minutes away.
	counts := func() (out []int) {
		lists, trees := c.niwa.counts(root)
		out = append(out, lists, trees)
		for _, s := range []string{"s-a", "s-b", "s-c", "s-d"} {
			w, m := c.koto.counts(s)
			out = append(out, w, m)
		}
		return out
	}
	want := func(when string, was []int, more ...int) {
		t.Helper()
		got := counts()
		for i := range got {
			got[i] -= was[i]
		}
		if !slices.Equal(got, more) {
			t.Errorf("%s, there were %v more listings, lineage reads and then waits and modes of each session, want %v", when, got, more)
		}
	}
	was := counts()
	c.Refresh(root, "d-a")
	c.step(2*time.Second, false)
	want("with a open", was, 1, 1, 1, 0, 1, 0, 0, 1, 0, 0)
	c.step(4*time.Second, false)
	want("5 seconds on, as after a first failure", was, 1, 1, 1, 0, 2, 0, 0, 2, 0, 0)

	was = counts()
	c.Refresh(root, "")
	c.step(2*time.Second, false)
	want("with nothing open", was, 1, 1, 0, 0, 1, 0, 0, 1, 0, 0)
	was = counts()
	c.Refresh("/unknown", "d-unknown")
	c.step(2*time.Second, false)
	want("of what niwa doesn't list", was, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	if _, trees := c.niwa.counts("/unknown"); trees != 0 {
		t.Error("niwa was run in a folder it didn't list")
	}
}

// Pressed again and again, Refresh starts nothing beside what's under way, and
// lets go of none of it: its answers count.
func TestRefreshAgainAndAgain(t *testing.T) {
	root := workspace(t)
	c := newStopping(t, root+":a", root+":b")
	c.SetLineage(c.niwa.lineage)
	c.koto.wait["s-a"] = waiting("report-check")
	c.says(1, "s-a", questionRecord)
	c.says(2, "s-b", questionRecord)
	c.fails(waitRead, "s-b")
	c.shows(root)
	c.step(3*time.Minute, false)
	c.wantWait("at first", "1")
	lists, trees := c.niwa.counts(root)
	bs := c.reads(waitRead, "s-b")

	let, release := c.niwa.hold(), c.koto.hold(waitRead)
	for range 10 {
		c.Refresh(root, "d-a")
		c.stepWith("niwa", Tick)
	}
	if now, nowTrees := c.niwa.counts(root); now != lists+1 || nowTrees > trees+10 {
		t.Errorf("ten presses ran %d listings and %d lineage reads", now-lists, nowTrees-trees)
	}
	c.wantReads("after ten presses", 2, 0)
	if n := c.reads(waitRead, "s-b"); n != bs+1 {
		t.Errorf("ten presses had b's wait read %d times, want once", n-bs)
	}
	release()
	let()
	c.settle()
	c.wantWait("once koto has answered", "2")
	c.step(3*time.Second, false)
	c.wantReads("3 seconds later", 2, 0)
	if n := c.reads(waitRead, "s-b"); n != bs+1 {
		t.Errorf("3 seconds later b's wait has been read %d times, want once", n-bs)
	}
	c.step(3*time.Second, false)
	if n := c.reads(waitRead, "s-b"); n != bs+2 {
		t.Errorf("6 seconds later b's wait has been read %d times, want twice, as after a first failure", n-bs)
	}
}

// Refresh also tries again the wait of who raised a need in the workspace, once
// for many presses, and leaves one in another workspace and one that was read.
func TestRefreshOfWhoRaisedANeed(t *testing.T) {
	c := newNeeding(t, "/ws:a", "/other:b")
	c.tell("s-a", asks(need("broken", 1, "one", 0), need("well", 2, "two", 0)))
	c.tell("s-b", asks(need("elsewhere", 3, "three", 0)))
	c.fails(waitRead, "broken", "elsewhere")
	c.koto.set(func() { c.koto.wait["well"] = waiting("well") })
	c.working("/ws", "s-a", "s-b")
	c.shows("/ws", "/other")
	c.goes(3 * time.Minute) // The next try is over 2 minutes away.
	was := map[string]int{}
	for _, name := range []string{"broken", "well", "elsewhere"} {
		was[name] = c.reads(waitRead, name)
	}
	if was["broken"] < 3 || was["well"] != 1 || was["elsewhere"] < 3 {
		t.Fatalf("at first the waits were read %v times", was)
	}
	release := c.koto.hold(waitRead)
	for range 5 {
		c.Refresh("/ws", "")
		c.goes(Tick)
	}
	release()
	c.goes(time.Second)
	c.wantByName("after five presses", "broken", was["broken"]+1)
	c.wantByName("after five presses", "well", was["well"])
	c.wantByName("after five presses", "elsewhere", was["elsewhere"])
}

// readsAll is a Loop that reads needs, who raised them and workflow steps. The first
// session has one need, raised by report-check, and is at building. All work.
func readsAll(t *testing.T, sessions ...string) (*needing, *stepped) {
	t.Helper()
	c := newNeeding(t, sessions...)
	s := readsSteps(c.stopping, sessions...)
	c.tell("s-a", asks(need("report-check", 1, "one", 0)))
	c.koto.wait["report-check"] = waiting("report-check")
	s.is("a", "building")
	for i, name := range sessions {
		_, id, _ := strings.Cut(name, ":")
		c.says(i+1, "s-"+id, busyRecord)
	}
	c.goes(2 * time.Second) // Each has had a look at its record by then.
	return c, s
}

// askedOf is how often koto was asked for a's needs, its steps and the wait of
// report-check.
func askedOf(c *needing, s *stepped) [3]int {
	return [3]int{c.count("s-a"), len(s.times("a")), c.reads(waitRead, "report-check")}
}

// A new feed inside the 30 seconds after one ended has the needs, who raised them
// and the steps in its first commit, and has none of them read by coming. The next
// cycle brings them again.
func TestTheNextFeedFindsNeedsAndSteps(t *testing.T) {
	// None of these ends as a cycle of a feed that stayed would begin.
	for _, after := range []time.Duration{0, time.Second, 21 * time.Second, 29 * time.Second} {
		t.Run(after.String(), func(t *testing.T) {
			c, s := readsAll(t, "/ws:a")
			c.SetFeed("one", on("/ws d-a"))
			c.goes(62 * time.Second)
			c.EndFeed("one")
			c.goes(after)
			before := askedOf(c, s)

			r := c.store.Reader(on("/ws d-a"))
			c.SetFeed("two", on("/ws d-a"))
			line, err := r.Next(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if e, _ := line.Put[store.NeedsKey("d-a")].(store.Needs); e.Status != pagedata.NeedsOK || len(e.Needs) != 1 || e.Needs[0].RaisedAt == "" {
				t.Errorf("the first commit has the needs %+v", e)
			}
			if e, _ := line.Put[store.RaiserKey("d-a", "report-check")].(store.Raiser); e.Wait.Status != pagedata.WaitOK {
				t.Errorf("the first commit has the raiser's wait %+v", e.Wait)
			}
			if e, _ := line.Put[store.StepsKey("d-a")].(store.Steps); len(e.Runs) != 1 || e.Runs[0].State != "building" {
				t.Errorf("the first commit has the steps %+v", e)
			}
			c.goes(2 * Tick)
			if now := askedOf(c, s); now != before {
				t.Errorf("as the next feed came, needs, steps and the raiser had been read %v times, want %v", now, before)
			}
			c.goes(needsCycleMax)
			now := askedOf(c, s)
			if now[0] <= before[0] || now[1] <= before[1] || now[2] != before[2] {
				t.Errorf("a cycle after the next feed came, needs, steps and the raiser had been read %v times, from %v", now, before)
			}
		})
	}
}

// A tree with a session that stopped while no window showed it is read as the next
// feed comes: the stop asks for that, not the feed.
func TestAStopBetweenTwoFeeds(t *testing.T) {
	c, _ := readsAll(t, "/ws:a")
	c.SetFeed("one", on("/ws"))
	c.goes(10 * time.Second)
	c.EndFeed("one")
	c.goes(5 * time.Second)
	c.says(1, "s-a", idleRecord)
	c.goes(6 * time.Second) // A cycle doesn't begin then, which would bring one too.
	before := c.count("s-a")
	c.SetFeed("two", on("/ws"))
	c.goes(2 * Tick)
	if n := c.count("s-a") - before; n != 1 {
		t.Errorf("after a stop between two feeds the needs were read %d times, want once", n)
	}
}

// A page that connects again and again has needs and steps read no more often than
// one that stays, no sooner after one another, and still has them read. A raiser's
// wait that fails gets no try sooner for it.
func TestReconnectingReadsNoMoreNeedsOrSteps(t *testing.T) {
	const span = 5 * time.Minute
	count := func(every, away time.Duration) [3]int {
		c, s := readsAll(t, "/ws:a")
		c.fails(waitRead, "report-check")
		for tick := range int(span / Tick) {
			switch at := time.Duration(tick) * Tick; {
			case every == 0 && tick == 0, every > 0 && at%every == 0:
				c.SetFeed(fmt.Sprint(tick), on("/ws d-a"))
			case every > 0 && at%every == every-away:
				c.EndFeed(fmt.Sprint(tick - int((every-away)/Tick)))
			}
			c.goes(Tick)
		}
		var began []time.Time
		for _, run := range c.sofar() {
			began = append(began, run.began)
		}
		for what, times := range map[string][]time.Time{"needs": began, "steps": s.times("a")} {
			for i := 1; i < len(times); i++ {
				if gap := times[i].Sub(times[i-1]); gap < stepsCycle-Tick {
					t.Errorf("connecting every %s, the %s were read again after %s", every, what, gap)
				}
			}
		}
		return askedOf(c, s)
	}
	steady := count(0, 0)
	for _, page := range []struct{ every, away time.Duration }{
		{3 * time.Second, time.Second}, {25 * time.Second, 20 * time.Second}, {40 * time.Second, 29 * time.Second},
	} {
		got := count(page.every, page.away)
		for i, what := range []string{"needs", "steps", "raiser's wait"} {
			if got[i] > steady[i] || got[i] < 5 {
				t.Errorf("away for %s of every %s, the %s was read %d times in %s, with one feed %d times", page.away, page.every, what, got[i], span, steady[i])
			}
		}
	}
}

// What a closed window showed is given up at once, by its feed's word alone: steps
// of a session no window has open are read no longer, nor are the needs of a
// workspace none shows. The entries go 30 seconds later. What another window still
// shows is read on, and a window that's back then finds nothing until koto has
// answered anew.
func TestNeedsAndStepsOfAClosedWindow(t *testing.T) {
	c, s := readsAll(t, "/ws:a")
	c.SetFeed("f", on("/ws d-a", "/ws"))
	c.goes(10 * time.Second)
	c.SetFeed("f", on("/ws"))
	before := askedOf(c, s)
	c.goes(29 * time.Second)
	s.wantSteps("29 seconds after its window closed", "d-a", "building")
	c.goes(2 * time.Second)
	s.wantSteps("31 seconds after its window closed", "d-a", "none yet")
	now := askedOf(c, s)
	if now[1] != before[1] {
		t.Errorf("the steps of a closed session were read %d times", now[1]-before[1])
	}
	if now[0] < before[0]+4 {
		t.Errorf("with a window left on the workspace, its needs were read %d times in 31 seconds", now[0]-before[0])
	}

	c.SetFeed("f", on("/other"))
	before = askedOf(c, s)
	c.goes(29 * time.Second)
	c.wantNeeds("29 seconds after the last window left", "d-a", "ok: one")
	c.wantRaiser("29 seconds after the last window left", "d-a", "report-check", "1")
	c.goes(2 * time.Second)
	c.wantNeeds("31 seconds after the last window left", "d-a", "none")
	c.wantRaiser("31 seconds after the last window left", "d-a", "report-check", "none")
	c.goes(time.Minute)
	if now := askedOf(c, s); now != before {
		t.Errorf("with no window, needs, steps and the raiser had been read %v times, want %v", now, before)
	}

	c.SetFeed("f", on("/ws d-a"))
	c.wantNeeds("as a window comes back", "d-a", "reading:")
	s.wantSteps("as a window comes back", "d-a", "none yet")
	c.goes(time.Second)
	c.wantNeeds("with a window back", "d-a", "ok: one")
	s.wantSteps("with a window back", "d-a", "building")
}

// The steps of what an ended feed had open are read for the 15 seconds in which it
// still counts as open, and the needs of its workspace no longer.
func TestStepsAfterAFeedEnds(t *testing.T) {
	c, s := readsAll(t, "/ws:a")
	c.SetFeed("one", on("/ws d-a"))
	c.goes(10 * time.Second)
	c.EndFeed("one")
	before := askedOf(c, s)
	c.goes(endedFor + Tick)
	now := askedOf(c, s)
	if n := now[1] - before[1]; n < 2 || n > 3 || now[0] != before[0] {
		t.Errorf("15 seconds after the end there were %d more reads of steps, want 2 or 3, and %d of needs, want none", n, now[0]-before[0])
	}
	c.goes(20 * time.Second)
	if later := askedOf(c, s); later != now {
		t.Errorf("then needs, steps and the raiser had been read %v times, want %v", later, now)
	}
}

// However many windows show a tree, over however many feeds, koto is asked for its
// needs, for who raised them and for the steps of an open session as often as for
// one.
func TestThreeWindowsReadNeedsOnce(t *testing.T) {
	count := func(feeds ...store.Interest) [3]int {
		c, s := readsAll(t, "/ws:a", "/ws:b")
		for i, in := range feeds {
			c.SetFeed(fmt.Sprint(i), in)
		}
		for i := range 5 {
			c.goes(time.Minute)
			c.file(logOf("report-check"), strings.Repeat("moved", i+1))
		}
		return askedOf(c, s)
	}
	one := count(on("/ws d-a"))
	if one[0] < 40 || one[1] < 50 || one[2] < 4 {
		t.Fatalf("with one window, needs, steps and the raiser were read %v times", one)
	}
	for name, feeds := range map[string][]store.Interest{
		"one feed":    {on("/ws d-a", "/ws d-a", "/ws")},
		"three feeds": {on("/ws d-a"), on("/ws d-a"), on("/ws")},
	} {
		three := count(feeds...)
		for i, what := range []string{"needs", "steps", "raiser's wait"} {
			if n := three[i] - one[i]; n < -1 || n > 1 {
				t.Errorf("with three windows of %s the %s was read %+d times", name, what, n)
			}
		}
	}
}

// A feed gets a tree's new top in the commit that takes the old one's entry away,
// with the need the old one showed.
func TestAFeedIsToldOfAnotherTop(t *testing.T) {
	c, _ := readsAll(t, "/ws:a", "/ws:p")
	c.under()
	c.SetFeed("f", on("/ws"))
	c.goes(10 * time.Second)
	r := c.store.Reader(on("/ws"))
	change(t, r)
	c.under("s-a", "s-p")
	line, err := r.Next(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	e, _ := line.Put[store.NeedsKey("d-p")].(store.Needs)
	if !slices.Contains(line.Drop, store.NeedsKey("d-a")) || e.Status != store.NeedsReading || len(e.Needs) != 1 {
		t.Errorf("one line drops %q and has the new top's needs %+v, want the old top's dropped and its need under the new one, being read", line.Drop, e)
	}
}
