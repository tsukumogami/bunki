package permreq

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// openIn reports whether the holder counts d1's conversation as open.
func openIn(h *Hosted) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lapse()
	return h.isOpen("d1")
}

func refusedFor(t *testing.T, a asking, why Why) {
	t.Helper()
	if got := a.get(t); got.Allow || got.Message != refusals[why] {
		t.Errorf("answered %+v, want a refusal for %s", got, why)
	}
}

// stays gives the holder time to look at the clock, and checks the request is
// still there.
func stays(t *testing.T, h *Hosted, when string) {
	t.Helper()
	time.Sleep(10 * time.Millisecond)
	if len(openIDs(h, "d1")) != 1 {
		t.Fatalf("%s: the request is gone", when)
	}
}

// A word counts only for a session the holder has, named with its workspace as
// it's written, and one that doesn't leaves nothing behind.
func TestHostedWordNamesASession(t *testing.T) {
	t.Parallel()
	h, clock := hosted()
	h.Restore("d1", "/w", nil)
	h.Restore("lost", "", nil)
	a := ask(t, h, "d1", h.Answerer("d1", nil), "Bash", ls)
	for _, v := range []View{
		{Workspace: "/nowhere", Task: "d1"},
		{Workspace: "/w/", Task: "d1"},
		{Workspace: "/W", Task: "d1"},
		{Workspace: "", Task: "d1"},
		{Workspace: "/w", Task: "unknown"},
		{Workspace: "", Task: "lost"},
	} {
		v.Window, v.Word, v.Open = "a", 1, true
		h.Viewed(v)
		if h.Card("d1") != nil || len(h.windows) != 0 || h.Owns("unknown") {
			t.Errorf("%+v changed something", v)
		}
	}
	clock.advance(NotOpenWait)
	refusedFor(t, a, pagedata.RefusedNotOpen)

	h.Viewed(View{Workspace: "/w", Task: "d1", Window: "a", Word: 1, Open: true})
	h.Viewed(View{Workspace: "/nowhere", Task: "d1", Window: "a", Word: 2})
	if !openIn(h) {
		t.Error("a left that names another workspace closed the conversation")
	}
}

// One folder can be reached by two paths. When the session list comes to write
// a session's workspace another way while a request is open, words with either
// are about that session, and one that names another workspace still isn't.
func TestHostedWordInEitherSpelling(t *testing.T) {
	t.Parallel()
	h, clock := hosted()
	h.Restore("d1", "/link/w", nil)
	var n int64
	word := func(workspace string, open bool) {
		n++
		h.Viewed(View{Workspace: workspace, Task: "d1", Window: "a", Word: n, Open: open})
	}
	word("/disk/w", true)
	if openIn(h) {
		t.Fatal("a spelling nobody gave the holder counted")
	}
	word("/link/w", true)
	a := ask(t, h, "d1", h.Answerer("d1", nil), "Bash", ls)
	until(t, "the request", func() bool { return len(openIDs(h, "d1")) == 1 })

	h.Spelled("d1", "/disk/w")
	word("/elsewhere", false)
	if !openIn(h) {
		t.Fatal("a left that names another workspace counted")
	}
	word("/disk/w", false)
	if openIn(h) {
		t.Fatal("a left in the list's spelling didn't count")
	}
	word("/link/w", true)
	if !openIn(h) {
		t.Fatal("an open in the log's spelling no longer counts")
	}
	clock.advance(LeftWait)
	stays(t, h, "opened again")
	word("/link/w", false)
	clock.advance(LeftWait)
	refusedFor(t, a, pagedata.RefusedLeft)
}

// The holder keeps the last four spellings, one given again among them, and none
// for a session it doesn't have.
func TestHostedSpellings(t *testing.T) {
	t.Parallel()
	h, _ := hosted()
	h.Spelled("unknown", "/w")
	if h.Owns("unknown") {
		t.Error("the holder took a session from a spelling")
	}
	h.Restore("d1", "/1", nil)
	for _, w := range []string{"/2", "/3", "", "/4", "/1", "/5"} {
		h.Spelled("d1", w)
	}
	if got := h.sessions["d1"].workspaces; !slices.Equal(got, []string{"/3", "/4", "/1", "/5"}) {
		t.Errorf("kept %q", got)
	}
}

// An older word, whichever it is, can't undo a newer one.
func TestHostedOldWord(t *testing.T) {
	t.Parallel()
	h, _ := hosted()
	h.Restore("d1", "/w", nil)
	word := func(window string, n int64, open bool) {
		h.Viewed(View{Workspace: "/w", Task: "d1", Window: window, Word: n, Open: open})
	}
	word("a", 1, true)
	word("a", 3, false)
	word("a", 2, true)
	word("a", 3, true)
	if openIn(h) {
		t.Error("a word that came late opened the conversation again")
	}
	word("a", 5, true)
	word("a", 4, false)
	if !openIn(h) {
		t.Error("a left that came late closed the conversation")
	}
	word("a", 6, false)
	// The left arrives first of all.
	word("b", 2, false)
	word("b", 1, true)
	if openIn(h) {
		t.Error("a word older than the window's first opened the conversation")
	}
	// A page loaded again is a new window, whose words count from 1.
	word("c", 1, true)
	if !openIn(h) {
		t.Error("the first word of a page loaded again didn't count")
	}
}

// Two windows on one workspace both count.
func TestHostedTwoWindows(t *testing.T) {
	t.Parallel()
	h, clock := hosted()
	says(h, "a", "d1", true)
	says(h, "b", "d1", true)
	a := ask(t, h, "d1", h.Answerer("d1", nil), "Bash", ls)
	says(h, "b", "d2", true)
	clock.advance(LeftWait)
	stays(t, h, "with one of two windows gone elsewhere")
	says(h, "a", "d1", false)
	clock.advance(LeftWait - time.Second)
	stays(t, h, "just under a minute after the last left")
	clock.advance(time.Second)
	refusedFor(t, a, pagedata.RefusedLeft)
}

// A window that falls silent, as one that crashed, counts until WindowWait has
// passed, and the minute for one that left starts when that's noticed.
func TestHostedSilentWindow(t *testing.T) {
	t.Parallel()
	h, clock := hosted()
	says(h, "a", "d1", true)
	a := ask(t, h, "d1", h.Answerer("d1", nil), "Bash", ls)
	clock.advance(WindowWait - time.Second)
	stays(t, h, "just under the limit")
	if !openIn(h) {
		t.Fatal("the window was dropped early")
	}
	clock.advance(time.Second)
	until(t, "the window being dropped", func() bool { return !openIn(h) })
	clock.advance(LeftWait - time.Second)
	stays(t, h, "just under a minute after the window was dropped")
	clock.advance(time.Second)
	refusedFor(t, a, pagedata.RefusedLeft)
}

// A window that repeats itself keeps its conversation open past WindowWait, and
// one more window that went silent changes nothing.
func TestHostedRepeatingWindow(t *testing.T) {
	t.Parallel()
	h, clock := hosted()
	says(h, "silent", "d1", true)
	says(h, "a", "d1", true)
	a := ask(t, h, "d1", h.Answerer("d1", nil), "Bash", ls)
	const beat = 10 * time.Second
	for at := beat; at < AnswerWait; at += beat {
		clock.advance(beat)
		if !openIn(h) {
			t.Fatalf("not open after %s", at)
		}
		says(h, "a", "d1", true)
	}
	stays(t, h, "just under 10 minutes")
	clock.advance(beat)
	refusedFor(t, a, pagedata.RefusedNoAnswer)
}

// After the machine slept, the page has a minute to speak again, for a request
// raised before the sleep and for one raised as it ends.
func TestHostedAfterASleep(t *testing.T) {
	t.Parallel()
	const slept = 5 * time.Minute
	for _, before := range []bool{true, false} {
		for _, back := range []bool{true, false} {
			t.Run(fmt.Sprintf("raised before %t, back %t", before, back), func(t *testing.T) {
				h, clock := hosted()
				says(h, "a", "d1", true)
				answer := h.Answerer("d1", nil)
				var a asking
				if before {
					a = ask(t, h, "d1", answer, "Bash", ls)
				}
				clock.advance(slept)
				if !before {
					a = ask(t, h, "d1", answer, "Bash", ls)
				}
				until(t, "the window being dropped", func() bool { return !openIn(h) })
				clock.advance(LeftWait - time.Second)
				stays(t, h, "59 seconds after the sleep")
				if back {
					says(h, "a", "d1", true)
					clock.advance(LeftWait)
					stays(t, h, "with the page back")
					if h.Card("d1") == nil {
						t.Error("no card with the page back")
					}
					h.Refuse("d1", WhyStopped, false)
					a.get(t)
					return
				}
				clock.advance(time.Second)
				if before {
					refusedFor(t, a, pagedata.RefusedLeft)
				} else {
					refusedFor(t, a, pagedata.RefusedNotOpen)
				}
			})
		}
	}
}

// A session the person left has no such minute: a request raised after that
// waits NotOpenWait.
func TestHostedLeftAfterASilence(t *testing.T) {
	t.Parallel()
	h, clock := hosted()
	says(h, "a", "d1", true)
	clock.advance(WindowWait)
	if openIn(h) {
		t.Fatal("the silent window still counts")
	}
	says(h, "a", "d1", true)
	says(h, "a", "d1", false)
	a := ask(t, h, "d1", h.Answerer("d1", nil), "Bash", ls)
	clock.advance(NotOpenWait)
	refusedFor(t, a, pagedata.RefusedNotOpen)
}

// The window heard longest ago makes room for one past MaxWindows.
func TestHostedWindowsAreBounded(t *testing.T) {
	t.Parallel()
	h, clock := hosted()
	says(h, "first", "d1", true)
	for i := range MaxWindows - 1 {
		clock.advance(time.Millisecond)
		says(h, fmt.Sprint(i), "d2", true)
	}
	if !openIn(h) || len(h.windows) != MaxWindows {
		t.Fatalf("%d windows, d1 open %t", len(h.windows), openIn(h))
	}
	says(h, "one more", "d2", true)
	if openIn(h) || len(h.windows) != MaxWindows {
		t.Errorf("%d windows after one more, d1 open %t", len(h.windows), openIn(h))
	}
}

// A quick switch from one session to a second and a third counts the third
// alone as open in that window, in whatever order the words arrive.
func TestHostedQuickSwitch(t *testing.T) {
	t.Parallel()
	said := []View{
		{Task: "a", Word: 1, Open: true},
		{Task: "a", Word: 2},
		{Task: "b", Word: 3, Open: true},
		{Task: "b", Word: 4, Open: true},
		{Task: "b", Word: 5},
		{Task: "c", Word: 6, Open: true},
		{Task: "c", Word: 7, Open: true},
	}
	var arrive func(done, rest []View)
	arrive = func(done, rest []View) {
		for i, v := range rest {
			arrive(append(slices.Clone(done), v), slices.Delete(slices.Clone(rest), i, i+1))
		}
		if len(rest) > 0 {
			return
		}
		h, _ := hosted()
		var order []int64
		for _, id := range []string{"a", "b", "c"} {
			h.Restore(id, "/w", nil)
		}
		for _, v := range done {
			v.Workspace, v.Window = "/w", "w"
			h.Viewed(v)
			order = append(order, v.Word)
		}
		if h.isOpen("a") || h.isOpen("b") || !h.isOpen("c") {
			t.Errorf("after %v, open is a %t, b %t, c %t", order, h.isOpen("a"), h.isOpen("b"), h.isOpen("c"))
		}
	}
	arrive(nil, said)
}
