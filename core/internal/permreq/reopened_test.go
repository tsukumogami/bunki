package permreq

import (
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// These tests hold when a card that's still on the page takes an answer: not once
// a counted reading has seen its request end, and again once a permission wait
// has started the count again.

// answerable are readings that leave a card open, and whether an answer from
// the page is then taken.
var answerable = []struct {
	name     string
	readings []seen
	taken    bool
}{
	{"a miss", []seen{{1, left}}, false},
	{"a miss, then a wait", []seen{{1, left}, {2, waits}}, true},
	{"a miss, then a wait inside the gap", []seen{{1, left}, {1.5, waits}}, true},
	{"a miss, then a late wait that started after it", []seen{{1, left}, {1.5, left}, {1.2, waits}}, true},
	{"a miss, then a late wait that started before it", []seen{{2, left}, {1, waits}}, false},
	{"a miss, a wait, then a miss", []seen{{1, left}, {2, waits}, {3, left}}, false},
	{"a miss, a wait, a miss, then a wait", []seen{{1, left}, {2, waits}, {3, left}, {4, waits}}, true},
}

// observeAll hands rs, readings of session s1, to tb in their order.
func observeAll(tb *Table, rs []seen) {
	from := time.Now()
	for _, r := range rs {
		at := from.Add(time.Duration(r.at*float64(ReadingGap)) + time.Millisecond)
		tb.Observe("s1", at, r.shows == waits, r.shows == left)
	}
}

func TestCardAnswerAfterReadings(t *testing.T) {
	for _, tc := range answerable {
		for _, allow := range []bool{true, false} {
			name, wrote := tc.name+", denied", `{"v":1,"decision":"deny","message":"`+DenyMessage+`"}`+"\n"
			if allow {
				name, wrote = tc.name+", allowed", `{"v":1,"decision":"allow"}`+"\n"
			}
			t.Run(name, func(t *testing.T) {
				tb, path := table(t)
				conn := raise(t, path, "s1", "Bash", `{"command":"ls"}`)
				id := waitCard(t, tb, "d1")
				observeAll(tb, tc.readings)
				if c := tb.Card("d1"); c == nil || c.ID != id {
					t.Fatalf("card %+v, want the request's still on the page", c)
				}
				got := tb.ApplyAnswer("d1", id, allow, "")
				if !tc.taken {
					if got != AnswerEnded {
						t.Fatalf("ApplyAnswer = %q, want %q", got, AnswerEnded)
					}
					return
				}
				if got != "" {
					t.Fatalf("the answer is refused: ApplyAnswer = %q, want applied", got)
				}
				if got := readAnswer(t, conn); got != wrote {
					t.Fatalf("the hook read %q, want %q", got, wrote)
				}
			})
		}
	}
}

func TestQuestionAnswerAfterReadings(t *testing.T) {
	picks := []Pick{{Question: 0, Options: []int{0}}, {Question: 1, Options: []int{0}}}
	for _, tc := range answerable {
		t.Run(tc.name, func(t *testing.T) {
			tb, path := table(t)
			_, q := askTable(t, tb, path, twoAsked)
			observeAll(tb, tc.readings)
			if tb.Question("d1") == nil {
				t.Fatal("the question left the page")
			}
			want := AnswerEnded
			if tc.taken {
				want = ""
			}
			if got := tb.AnswerQuestion("d1", q.ID, picks); got != want {
				t.Fatalf("AnswerQuestion = %q, want %q", got, want)
			}
		})
	}
}

// A request that a wait brought back and two misses then closed is gone: an
// answer to it is refused, and its hook is told nothing.
func TestClosedCardRefusesAnswer(t *testing.T) {
	for _, allow := range []bool{true, false} {
		tb, path := table(t)
		conn := raise(t, path, "s1", "Bash", `{"command":"ls"}`)
		id := waitCard(t, tb, "d1")
		observeAll(tb, []seen{{1, left}, {2, waits}, {3, left}, {4, left}})
		if c := tb.Card("d1"); c != nil {
			t.Fatalf("allow=%v: card %+v after two misses in a row, want none", allow, c)
		}
		if got := tb.ApplyAnswer("d1", id, allow, ""); got != AnswerEnded {
			t.Fatalf("allow=%v: ApplyAnswer = %q, want %q", allow, got, AnswerEnded)
		}
		if got := readAnswer(t, conn); got != "" {
			t.Fatalf("allow=%v: the hook read %q, want nothing", allow, got)
		}
		if ls := tb.Lines("d1"); len(ls) != 1 || ls[0].Outcome != pagedata.OutcomeEndedInSession {
			t.Fatalf("allow=%v: lines %+v, want one ended in the session", allow, ls)
		}
	}
}

// A second request doesn't push out a card whose request a wait showed is still
// open, and does replace it once a later reading sees it end.
func TestReopenedCardKeepsItsPlace(t *testing.T) {
	tb, path := table(t)
	first := raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	id := waitCard(t, tb, "d1")
	at := gaps(time.Now())
	tb.Observe("s1", at(1), false, true)
	tb.Observe("s1", at(2), true, false)
	waitConnClosed(t, raise(t, path, "s1", "Bash", `{"command":"pwd"}`))
	if c := tb.Card("d1"); c == nil || c.ID != id {
		t.Fatalf("card %+v, want the first request's still", c)
	}
	tb.Observe("s1", at(3), false, true)
	raise(t, path, "s1", "Bash", `{"command":"date"}`)
	waitConnClosed(t, first)
	waitCard(t, tb, "d1")
	if c := tb.Card("d1"); c == nil || c.Text != "date" {
		t.Fatalf("card %+v, want the next request's", c)
	}
}
