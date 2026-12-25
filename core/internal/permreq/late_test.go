package permreq

import (
	"net"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// These tests hand over readings of one session in another order than the one
// they started in, as two overlapping reads of it can.

// seen is one reading: when it started, in ReadingGaps after the card was
// handed out, and what it showed.
type seen struct {
	at    float64
	shows string
}

const (
	waits   = "a permission wait"
	left    = "out of waiting"
	unclear = "unreadable"
)

// lateReadings are orders two misses and a wait can come in. The readings
// before the last leave the card open, and the last closes it.
var lateReadings = []struct {
	name     string
	readings []seen
	// cardOnly leaves out the question's card, for which an unreadable
	// reading isn't a miss.
	cardOnly bool
}{
	{"in order", []seen{{1, left}, {2, left}}, false},
	{"in order, a wait between", []seen{{1, left}, {2, waits}, {3, left}, {4, left}}, false},
	{"a miss older than the wait taken before it", []seen{{2, waits}, {1, left}, {3, left}, {4, left}}, false},
	{"an unreadable miss older than the wait", []seen{{2, waits}, {1, unclear}, {3, left}, {4, left}}, true},
	{"a miss older than the miss taken before it", []seen{{3, left}, {1, left}, {4, left}}, false},
	// The wait came after the first miss and before the reading inside the
	// gap, so it's late but still breaks the row.
	{"a late wait newer than the first miss", []seen{{1, left}, {1.5, left}, {1.2, waits}, {2.5, left}, {3.5, left}}, false},
	{"a late wait older than the first miss", []seen{{2, left}, {1, waits}, {3, left}}, false},
}

// handOver hands rs to tb in their order, checking that the card is open before
// the last and gone after it.
func handOver(t *testing.T, tb *Table, rs []seen, open func() bool) {
	t.Helper()
	from := time.Now()
	for i, r := range rs {
		if !open() {
			t.Fatalf("closed by reading %d of %d", i, len(rs))
		}
		at := from.Add(time.Duration(r.at*float64(ReadingGap)) + time.Millisecond)
		tb.Observe("s1", at, r.shows == waits, r.shows == left)
	}
	if open() {
		t.Fatal("still open after two misses in a row")
	}
}

func TestLateReadingsCard(t *testing.T) {
	for _, tc := range lateReadings {
		t.Run(tc.name, func(t *testing.T) {
			tb, path := table(t)
			raise(t, path, "s1", "Bash", `{"command":"ls"}`)
			waitCard(t, tb, "d1")
			handOver(t, tb, tc.readings, func() bool { return tb.Card("d1") != nil })
		})
	}
}

func TestLateReadingsQuestion(t *testing.T) {
	for _, tc := range lateReadings {
		if tc.cardOnly {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			tb, path := table(t)
			askTable(t, tb, path, twoAsked)
			handOver(t, tb, tc.readings, func() bool { return tb.Question("d1") != nil })
		})
	}
}

// A reading older than the wait taken before it doesn't mark the request or the
// question ended either, so the person can still answer it.
func TestLateReadingStillAnswerable(t *testing.T) {
	late := func(tb *Table) {
		from := time.Now()
		tb.Observe("s1", from.Add(3*ReadingGap), true, false)
		tb.Observe("s1", from.Add(2*ReadingGap), false, true)
	}
	t.Run("card", func(t *testing.T) {
		tb, path := table(t)
		raise(t, path, "s1", "Bash", `{"command":"ls"}`)
		id := waitCard(t, tb, "d1")
		late(tb)
		if got := tb.ApplyAnswer("d1", id, true, ""); got != "" {
			t.Fatalf("ApplyAnswer = %q, want applied", got)
		}
	})
	t.Run("question", func(t *testing.T) {
		tb, path := table(t)
		_, q := askTable(t, tb, path, twoAsked)
		late(tb)
		if got := tb.AnswerQuestion("d1", q.ID, []Pick{{Question: 0, Options: []int{0}}, {Question: 1, Options: []int{0}}}); got != "" {
			t.Fatalf("AnswerQuestion = %q, want applied", got)
		}
	})
}

// A reading out of waiting that started before the hand-back doesn't forget its
// reason, nor does a later one still waiting; one out of waiting that started
// after it does.
func TestLateReadingKeepsHandOff(t *testing.T) {
	tb, path := tableWrapped(t, 0, func(c net.Conn) net.Conn { return failingConn{c} })
	before := time.Now()
	raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	id := waitCard(t, tb, "d1")
	if got := tb.ApplyAnswer("d1", id, true, ""); got != AnswerNotDelivered {
		t.Fatalf("ApplyAnswer = %q, want %q", got, AnswerNotDelivered)
	}
	after := time.Now().Add(time.Millisecond)
	tb.Observe("s1", before, false, true)
	tb.Observe("s1", after, true, false)
	if got := tb.HandOff("s1"); got != pagedata.NoticeNotDelivered {
		t.Fatalf("the reason reads %q, want %q", got, pagedata.NoticeNotDelivered)
	}
	tb.Observe("s1", after, false, true)
	if got := tb.HandOff("s1"); got != "" {
		t.Fatalf("the reason still reads %q after the session left waiting", got)
	}
}
