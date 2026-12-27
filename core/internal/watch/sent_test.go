package watch

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// keeps sends text to a session under an id and keeps it, on its way.
func (c *talking) keeps(id, message, text string) *Message {
	c.t.Helper()
	m, first := c.ClaimSend(id, message)
	if !first {
		c.t.Fatalf("%s was sent before", message)
	}
	if err := c.keep(m, text); err != nil {
		c.t.Fatal(err)
	}
	return m
}

func (c *talking) keep(m *Message, text string) error {
	c.Loop.mu.Lock()
	task := c.known.byID[m.session]
	c.Loop.mu.Unlock()
	return c.KeepSend(m, task, text)
}

// answers settles m and ends its request.
func (c *talking) answers(m *Message, state string) {
	c.SettleSend(m, state, "")
	c.EndSend(m, Reply{Status: 200, Body: []byte(state)}, true)
}

// prompts is a prompt's line written now, or later by d.
func (c *talking) prompts(session, id, text string, d time.Duration) string {
	return strings.Replace(asked(session, id, text), "2026-01-02T03:04:05Z", c.now().Add(d).UTC().Format("2006-01-02T15:04:05.000Z"), 1)
}

// seq is the number of the store's last commit.
func (c *talking) seq() uint64 {
	seq, _ := c.store.Commit(nil, nil)
	return seq
}

// goes lets d go by in steps the Loop doesn't take for a clock that was set.
func (c *talking) goes(d time.Duration) {
	for ; d > 0; d -= 4 * time.Second {
		c.run(Tick)
		c.jump(4*time.Second - Tick)
	}
	c.run(Tick)
}

// wantSent checks the messages an entry keeps, each as "id state", and the items
// that were sent messages, each as "item=id".
func (c *talking) wantSent(when, id string, want ...string) {
	c.t.Helper()
	var got []string
	if v, ok := c.store.Get(store.TalkKey(id)); ok {
		for _, s := range v.(store.Talk).Sent {
			got = append(got, s.ID+" "+s.State)
		}
		for _, it := range v.(store.Talk).Items {
			if it.Sent != "" {
				got = append(got, it.ID+"="+it.Sent)
			}
		}
	}
	if !slices.Equal(got, want) {
		c.t.Errorf("%s, %s keeps %q, want %q", when, id, got, want)
	}
}

func (c *talking) wantNoTalk(when, id string) {
	c.t.Helper()
	if v, ok := c.store.Get(store.TalkKey(id)); ok {
		c.t.Errorf("%s, there's an entry: %+v", when, v)
	}
}

// opened is a talking with a session a whose record holds one old prompt, open
// in a window when shown is set.
func opened(t *testing.T, shown bool) (*talking, string) {
	t.Helper()
	c := newTalking(t, "/ws:a")
	text := asked("s-a", "p1", "go on")
	c.writes("s-a", text)
	c.says(1, "s-a", busyRecord)
	if shown {
		c.open("d-a")
	}
	c.run(3 * time.Second)
	return c, text
}

// Of two messages with one text, a prompt is the one niwa has rather than one bunki
// can't tell about, which may never have arrived. When both arrived, both go.
func TestAMessageSentAgain(t *testing.T) {
	for _, underWay := range []bool{false, true} {
		for state, want := range map[string]struct{ first, both []string }{
			store.SentTaken:   {[]string{"m1 unknown", "p2=m2"}, []string{"p2=m2", "p3=m1"}},
			store.SentUnknown: {[]string{"m1 unknown", "p2=m2"}, []string{"p2=m2", "p3=m1"}},
			store.SentRefused: {[]string{"m2 refused", "p2=m1"}, []string{"m2 refused", "p2=m1"}},
			"":                {[]string{"p2=m1"}, []string{"p2=m1"}},
		} {
			if !underWay && state != store.SentTaken {
				continue
			}
			t.Run(fmt.Sprintf("%q, found under way %v", state, underWay), func(t *testing.T) {
				c, text := opened(t, true)
				c.answers(c.keeps("d-a", "m1", "heron"), store.SentUnknown)
				c.jump(10 * time.Millisecond)
				m := c.keeps("d-a", "m2", "heron")
				settle := func() {
					if state == "" {
						c.MoveHeld("d-a", func() []*Message { return []*Message{m} })
					} else {
						c.answers(m, state)
					}
				}
				if !underWay {
					settle()
				}
				text += c.prompts("s-a", "p2", "heron", 0)
				c.writes("s-a", text)
				c.run(2 * time.Second)
				c.wantSent("with one prompt", "d-a", "m1 unknown", "p2=m2")
				if underWay {
					settle()
				}
				c.wantSent("once niwa answered", "d-a", want.first...)
				if state == store.SentTaken || state == store.SentUnknown {
					c.writes("s-a", text+c.prompts("s-a", "p3", "heron", 0))
				}
				c.run(2 * time.Second)
				c.wantSent("at the end", "d-a", want.both...)
			})
		}
	}
}

// A message bunki itself refuses is kept with its sentence, also for a session
// niwa doesn't list, and can be taken out.
func TestAMessageBunkiRefusesIsKept(t *testing.T) {
	c, _ := opened(t, false)
	for _, session := range []string{"d-a", "d-x"} {
		m, _ := c.ClaimSend(session, "m1")
		before := c.seq()
		if err := c.RefuseSend(m, "heron", "why"); err != nil {
			t.Fatal(err)
		}
		if n := c.seq() - before; n != 1 {
			t.Errorf("refusing the message took %d commits, want 1", n)
		}
		c.EndSend(m, Reply{Status: 200}, true)
		c.run(3 * time.Second)
		c.wantSent("refused", session, "m1 refused")
		if got := c.talk(session); got.Sent[0].Sentence != "why" || got.Sent[0].Text != "heron" || got.Unlisted != (session == "d-x") {
			t.Errorf("the entry of %s is %+v", session, got)
		}
		if _, first := c.ClaimSend(session, "m1"); first {
			t.Error("the id isn't remembered")
		}
		if text, err := c.DismissSend(session, "m1"); text != "heron" || err != nil {
			t.Errorf("taking it out got %q, %v", text, err)
		}
		c.run(2 * time.Second)
		c.wantNoTalk("once taken out", session)
	}
	c.answers(c.keeps("d-a", "big", strings.Repeat("x", maxSentText-10)), store.SentRefused)
	m, _ := c.ClaimSend("d-a", "over")
	if err := c.RefuseSend(m, strings.Repeat("x", 11), "why"); !errors.Is(err, ErrSentFull) {
		t.Errorf("one there's no room for got %v", err)
	}
	c.wantSent("with no room", "d-a", "big refused")
}

// A message is in its session's entry, open in a window or not, from before niwa
// answers, and then says what niwa answered.
func TestAMessageSaysWhatBecameOfIt(t *testing.T) {
	for _, shown := range []bool{true, false} {
		for _, state := range []string{store.SentTaken, store.SentRefused, store.SentUnknown} {
			t.Run(fmt.Sprintf("%s, open %v", state, shown), func(t *testing.T) {
				c, _ := opened(t, shown)
				m := c.keeps("d-a", "m1", "heron")
				c.wantSent("on its way", "d-a", "m1 on_its_way")
				got := c.talk("d-a")
				if s := got.Sent[0]; s.Text != "heron" || s.SentAt != stamped(c.now()) {
					t.Errorf("the message is %+v", s)
				}
				if want := map[bool]string{true: pagedata.StatusOK, false: store.TalkReading}[shown]; got.Status != want || got.Unlisted {
					t.Errorf("the entry has status %q, unlisted %v, want %q and listed", got.Status, got.Unlisted, want)
				}
				c.SettleSend(m, state, "why")
				c.wantSent("once niwa answered", "d-a", "m1 "+state)
				if s := c.talk("d-a").Sent[0]; s.Sentence != "why" {
					t.Errorf("the message has the sentence %q", s.Sentence)
				}
				c.run(3 * time.Second)
				c.wantSent("later", "d-a", "m1 "+state)
			})
		}
	}
}

// The commit that puts the record's item in takes the message out, also for one
// bunki couldn't tell about. A prompt from before the send isn't the message,
// and two messages with one text are two items.
func TestAMessageGoesWhenTheRecordHoldsIt(t *testing.T) {
	for _, state := range []string{store.SentTaken, store.SentUnknown} {
		t.Run(state, func(t *testing.T) {
			c, text := opened(t, true)
			text += c.prompts("s-a", "p2", "go on", -time.Second)
			c.answers(c.keeps("d-a", "m1", "go on\n"), state)
			c.jump(10 * time.Millisecond)
			c.answers(c.keeps("d-a", "m2", "go on"), state)
			c.writes("s-a", text)
			c.run(2 * time.Second)
			c.wantTexts("with the earlier prompts", "d-a", "go on", "go on")
			c.wantSent("with the earlier prompts", "d-a", "m1 "+state, "m2 "+state)

			before := c.seq()
			text += c.prompts("s-a", "p3", "go on", 0)
			c.writes("s-a", text)
			c.run(2 * time.Second)
			c.wantSent("with the first", "d-a", "m2 "+state, "p3=m1")
			if n := c.seq() - before; n != 1 {
				t.Errorf("the first took %d commits, want 1", n)
			}
			text += c.prompts("s-a", "p4", "go on", 0)
			c.writes("s-a", text)
			c.run(2 * time.Second)
			c.wantSent("with the second", "d-a", "p3=m1", "p4=m2")
			c.wantTexts("with the second", "d-a", "go on", "go on", "go on", "go on")
			c.writes("s-a", text+says("s-a", "a1", "done"))
			c.run(2 * time.Second)
			c.wantSent("with an answer", "d-a", "p3=m1", "p4=m2")
		})
	}
}

// The record may have the message in another form than it was typed in.
func TestAMessageIsFoundAsTheRecordHasIt(t *testing.T) {
	for _, row := range []struct{ typed, line string }{
		{"  heron\n", `"heron"`},
		{"/review  the plan ", `"<command-message>review</command-message>\n<command-name>/review</command-name>\n<command-args>the plan</command-args>"`},
	} {
		t.Run(row.typed, func(t *testing.T) {
			c, text := opened(t, true)
			c.answers(c.keeps("d-a", "m1", row.typed), store.SentTaken)
			c.writes("s-a", text+strings.Replace(c.prompts("s-a", "p2", "X", 0), `"X"`, row.line, 1))
			c.run(2 * time.Second)
			c.wantSent("with the prompt", "d-a", "p2=m1")
		})
	}
}

// An item the record holds before niwa answered stands for the message, and is
// another one when niwa then says it didn't take it.
func TestTheRecordIsBeforeNiwasAnswer(t *testing.T) {
	for state, want := range map[string][]string{
		store.SentTaken:   {"p2=m1"},
		store.SentUnknown: {"p2=m1"},
		store.SentRefused: {"m1 refused"},
		"":                nil,
	} {
		t.Run("then "+state, func(t *testing.T) {
			c, text := opened(t, true)
			m := c.keeps("d-a", "m1", "heron")
			c.writes("s-a", text+c.prompts("s-a", "p2", "heron", 0))
			c.run(2 * time.Second)
			c.wantSent("before the answer", "d-a", "p2=m1")
			if state == "" {
				c.MoveHeld("d-a", func() []*Message { return []*Message{m} })
			} else {
				c.SettleSend(m, state, "")
			}
			c.wantSent("after the answer", "d-a", want...)
		})
	}
}

// A session no window has open is read for a message niwa took, until the record
// holds it, and has no entry after that.
func TestAMessageToASessionNobodyHasOpen(t *testing.T) {
	c, text := opened(t, false)
	c.run(3 * time.Second)
	c.wantReads("before the message", "talk d-a", 0)
	c.answers(c.keeps("d-a", "m1", "heron"), store.SentTaken)
	c.run(2 * time.Second)
	c.wantSent("while the record doesn't hold it", "d-a", "m1 taken")
	c.wantReads("while the record doesn't hold it", "talk d-a", 1)
	if got := c.talk("d-a"); got.Status != store.TalkReading || len(got.Items) > 0 {
		t.Errorf("the entry is %+v, want the message alone", got)
	}
	text += c.prompts("s-a", "p2", "heron", 0)
	c.writes("s-a", text)
	c.run(5 * time.Second)
	c.wantNoTalk("once the record holds it", "d-a")

	looks := c.looksAt("s-a")
	c.writes("s-a", text+says("s-a", "a1", "done"))
	c.run(10 * time.Second)
	c.wantReads("after that", "talk d-a", 2)
	if n := c.looksAt("s-a") - looks; n > 1 {
		t.Errorf("its record was looked at %d more times", n)
	}

	// A window that opens it finds the item named.
	c.open("d-a")
	c.run(2 * time.Second)
	c.wantSent("opened", "d-a", "p2=m1")
}

// readsAt has the clock's time at each read of a conversation from now on noted, and
// gives how long each came after since.
func (c *talking) readsAt() func(since time.Time) []time.Duration {
	var at []time.Time
	read := c.Talks.Read
	c.Talks.Read = func(ctx context.Context, t tasks.Task, w pagedata.ConversationWindow) pagedata.Conversation {
		now := c.now()
		c.set(func() { at = append(at, now) })
		return read(ctx, t, w)
	}
	return func(since time.Time) []time.Duration {
		c.mu.Lock()
		defer c.mu.Unlock()
		var out []time.Duration
		for _, a := range at {
			if !a.Before(since) {
				out = append(out, a.Sub(since))
			}
		}
		return out
	}
}

// A record that grows each second is read every 5 seconds for a message while no
// window has the session open, counted from the end of the last read, and at each
// change once one has.
func TestHowOftenARecordIsReadForAMessage(t *testing.T) {
	c, text := opened(t, false)
	reads := c.readsAt()
	grows := func(seconds int) {
		for range seconds {
			text += says("s-a", fmt.Sprint("a", len(text)), "more")
			c.writes("s-a", text)
			c.run(time.Second)
		}
	}
	c.answers(c.keeps("d-a", "m1", "heron"), store.SentTaken)
	c.run(2 * time.Second)
	first := c.now().Add(-2 * time.Second)
	if got := reads(first); len(got) != 1 {
		t.Fatalf("the first reads came after %v, want one", got)
	}
	began := first.Add(reads(first)[0])
	grows(21)
	got := reads(began)
	if len(got) != 5 {
		t.Errorf("in 21 seconds the reads came after %v, want one every 5 seconds", got)
	}
	for i := 1; i < len(got); i++ {
		if gap := got[i] - got[i-1]; gap < seekGap || gap > seekGap+Tick {
			t.Errorf("a read came %s after the last, want 5 seconds", gap)
		}
	}

	// A read that takes 3 seconds has the next one wait 5 more.
	release := c.holds("talk d-a")
	held := c.now()
	for len(reads(held)) == 0 {
		grows(1)
	}
	grows(3)
	release()
	ended := c.now()
	grows(8)
	if got := reads(ended); len(got) != 1 || got[0] < seekGap || got[0] > seekGap+2*Tick {
		t.Errorf("after a slow read ended, the reads came after %v, want one after 5 seconds", got)
	}

	c.open("d-a")
	c.run(time.Second)
	opened := c.now()
	grows(10)
	if got := reads(opened); len(got) != 10 {
		t.Errorf("open in a window, 10 changes were read after %v, want each", got)
	}
	c.wantSent("at the end", "d-a", "m1 taken")
}

// A change in the 5 seconds after a read is read once they're over, though the
// record doesn't change again.
func TestAChangeBetweenTwoReadsIsReadLater(t *testing.T) {
	c, text := opened(t, false)
	c.answers(c.keeps("d-a", "m1", "heron"), store.SentTaken)
	c.run(2 * time.Second)
	c.wantReads("at first", "talk d-a", 1)
	c.writes("s-a", text+c.prompts("s-a", "p2", "heron", 0))
	c.run(2 * time.Second)
	c.wantReads("inside 5 seconds", "talk d-a", 1)
	c.wantSent("inside 5 seconds", "d-a", "m1 taken")
	c.run(3 * time.Second)
	c.wantReads("after 5 seconds", "talk d-a", 2)
	c.wantNoTalk("after 5 seconds", "d-a")
}

// A window that opens the session in the 5 seconds after a read has it read at
// once, with what changed since.
func TestOpeningASessionDoesNotWaitForTheNextRead(t *testing.T) {
	for _, changes := range []bool{true, false} {
		t.Run(fmt.Sprintf("changed %v", changes), func(t *testing.T) {
			c, text := opened(t, false)
			c.answers(c.keeps("d-a", "m1", "heron"), store.SentTaken)
			c.run(time.Second)
			c.wantReads("at first", "talk d-a", 1)
			want, sent := []string{"go on"}, "m1 taken"
			if changes {
				c.writes("s-a", text+c.prompts("s-a", "p2", "heron", 0))
				c.run(time.Second) // The look finds it, and the read is put off.
				c.wantReads("before the window", "talk d-a", 1)
				want, sent = []string{"go on", "heron"}, "p2=m1"
			}
			c.open("d-a")
			c.run(2 * Tick)
			c.wantReads("opened", "talk d-a", 2)
			c.wantTexts("opened", "d-a", want...)
			c.wantSent("opened", "d-a", sent)
			c.run(10 * time.Second)
			c.wantReads("later", "talk d-a", 2)
		})
	}
}

// The message stays while windows come and go, and so does the look for it.
func TestAMessageOutlivesTheWindow(t *testing.T) {
	c, text := opened(t, true)
	c.answers(c.keeps("d-a", "m1", "heron"), store.SentTaken)
	c.open()
	c.goes(3 * time.Minute)
	c.wantSent("with the window closed", "d-a", "m1 taken")
	if got := c.talk("d-a"); got.Status != store.TalkReading || len(got.Items) > 0 {
		t.Errorf("with the window closed, the entry is %+v", got)
	}
	c.open("d-a")
	c.run(2 * time.Second)
	c.wantTexts("opened again", "d-a", "go on")
	c.wantSent("opened again", "d-a", "m1 taken")
	c.open()
	c.goes(3 * time.Minute)
	c.writes("s-a", text+c.prompts("s-a", "p2", "heron", 0))
	c.run(3 * time.Second)
	c.wantNoTalk("once the record holds it", "d-a")
}

// The one message niwa took and a prompt no message matches are the same after
// 5 seconds. With two such messages, or one on its way, nobody can tell which.
func TestAMessageTheHarnessRewrote(t *testing.T) {
	c, text := opened(t, true)
	c.answers(c.keeps("d-a", "m1", "heron"), store.SentTaken)
	text += c.prompts("s-a", "p2", "a heron, please", 0)
	c.writes("s-a", text)
	c.run(4 * time.Second)
	c.wantSent("before 5 seconds", "d-a", "m1 taken")
	c.run(2 * time.Second)
	c.wantSent("after 5 seconds", "d-a", "p2=m1")

	c.answers(c.keeps("d-a", "m2", "egret"), store.SentTaken)
	m3 := c.keeps("d-a", "m3", "plover")
	text += c.prompts("s-a", "p3", "an egret, please", 0)
	c.writes("s-a", text)
	c.run(10 * time.Second)
	c.wantSent("with one on its way", "d-a", "m2 taken", "m3 on_its_way", "p2=m1")
	c.answers(m3, store.SentTaken)
	c.run(10 * time.Second)
	c.wantSent("with two taken", "d-a", "m2 taken", "m3 taken", "p2=m1")
	c.writes("s-a", text+c.prompts("s-a", "p4", "plover", 0))
	c.run(2 * time.Second)
	c.wantSent("once one is found", "d-a", "m2 taken", "p2=m1", "p4=m3")
	c.run(5 * time.Second)
	c.wantSent("5 seconds after", "d-a", "p2=m1", "p3=m2", "p4=m3")
}

// A read that began before a newer one and ends after it changes nothing: the
// message the newer one found stays found.
func TestAnOlderReadDoesNotBringAMessageBack(t *testing.T) {
	c, text := opened(t, false)
	c.answers(c.keeps("d-a", "m1", "heron"), store.SentTaken)
	release := c.holds("talk d-a")
	c.run(2 * time.Second)
	c.wantReads("with the older read held up", "talk d-a", 1)
	c.writes("s-a", text+c.prompts("s-a", "p2", "heron", 0))
	c.open("d-a")
	c.run(limit + 2*time.Second) // Until the older one is given up on.
	c.wantReads("opened", "talk d-a", 2)
	c.wantSent("after the newer read", "d-a", "p2=m1")
	seq := c.seq()
	release()
	c.run(2 * time.Second)
	c.wantSent("after the older read", "d-a", "p2=m1")
	c.wantTexts("after the older read", "d-a", "go on", "heron")
	if c.seq() != seq {
		t.Error("the older read changed the store")
	}
}

// Of two sends under way at once, each answer changes its own message, whichever
// comes first.
func TestTwoSendsAtOnce(t *testing.T) {
	c, _ := opened(t, false)
	older, newer := c.keeps("d-a", "m1", "heron"), c.keeps("d-a", "m2", "egret")
	c.answers(newer, store.SentTaken)
	c.wantSent("after the newer's answer", "d-a", "m1 on_its_way", "m2 taken")
	c.answers(older, store.SentRefused)
	c.wantSent("after the older's", "d-a", "m1 refused", "m2 taken")
	c.SettleSend(older, store.SentTaken, "")
	c.wantSent("after a second answer to one", "d-a", "m1 refused", "m2 taken")
}

// The second request with an id waits for the first's answer and gets it, for an
// hour after the message is no longer kept.
func TestAnIDIsSentOnce(t *testing.T) {
	c, text := opened(t, true)
	m := c.keeps("d-a", "m1", "heron")
	again := func(when string) *Message {
		t.Helper()
		other, first := c.ClaimSend("d-a", "m1")
		if first {
			t.Fatalf("%s, the id is a new one", when)
		}
		return other
	}
	short, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	if _, ok := again("on its way").Wait(short); ok {
		t.Error("there was an answer before niwa's")
	}
	got := make(chan Reply)
	go func() { r, _ := again("on its way").Wait(context.Background()); got <- r }()
	c.answers(m, store.SentTaken)
	if r := <-got; string(r.Body) != store.SentTaken {
		t.Errorf("the second got %+v", r)
	}
	c.goes(30 * time.Minute)
	c.writes("s-a", text+c.prompts("s-a", "p2", "heron", 0))
	c.run(2 * time.Second)
	c.wantSent("once found", "d-a", "p2=m1")
	c.goes(59 * time.Minute)
	if r, ok := again("inside the hour").Wait(context.Background()); !ok || string(r.Body) != store.SentTaken {
		t.Errorf("inside the hour the second got %+v", r)
	}
	if _, first := c.ClaimSend("d-b", "m1"); !first {
		t.Error("another session's message has the id too")
	}
	c.goes(2 * time.Minute)
	if _, first := c.ClaimSend("d-a", "m1"); !first {
		t.Error("the id is remembered for over an hour")
	}

	n, _ := c.ClaimSend("d-a", "m9")
	c.EndSend(n, Reply{Status: 503}, false)
	if _, first := c.ClaimSend("d-a", "m9"); !first {
		t.Error("an id nothing was done with is remembered")
	}
}

// Fifty messages on their way or taken, and 1 MiB of text over all that's kept,
// is what a session has room for.
func TestASessionKeepsSoManyMessages(t *testing.T) {
	c, _ := opened(t, false)
	refused := c.keeps("d-a", "refused", "no")
	c.answers(refused, store.SentRefused)
	for i := range maxSent {
		m := c.keeps("d-a", fmt.Sprint(i), "heron")
		if i%2 == 0 {
			c.answers(m, store.SentTaken)
		}
	}
	over, _ := c.ClaimSend("d-a", "over")
	if err := c.keep(over, "heron"); !errors.Is(err, ErrSentFull) {
		t.Errorf("one message more got %v", err)
	}
	if n := len(c.talk("d-a").Sent); n != maxSent+1 {
		t.Errorf("%d messages are kept, want %d", n, maxSent+1)
	}

	c, _ = opened(t, false)
	c.answers(c.keeps("d-a", "big", strings.Repeat("x", maxSentText-10)), store.SentRefused)
	over, _ = c.ClaimSend("d-a", "over")
	if err := c.keep(over, strings.Repeat("x", 11)); !errors.Is(err, ErrSentFull) {
		t.Errorf("a byte too many got %v", err)
	}
	if err := c.keep(over, strings.Repeat("x", 10)); err != nil {
		t.Errorf("the last bytes got %v", err)
	}
}

// A message niwa took goes after an hour. One that's refused, on its way or that
// bunki can't tell about stays, and the record isn't read for it after the hour.
func TestATakenMessageGoesAfterAnHour(t *testing.T) {
	c, _ := opened(t, false)
	c.keeps("d-a", "m1", "heron")
	c.answers(c.keeps("d-a", "m2", "egret"), store.SentTaken)
	c.answers(c.keeps("d-a", "m3", "plover"), store.SentRefused)
	c.answers(c.keeps("d-a", "m4", "osprey"), store.SentUnknown)
	c.goes(59 * time.Minute)
	c.wantSent("before the hour", "d-a", "m1 on_its_way", "m2 taken", "m3 refused", "m4 unknown")
	c.goes(2 * time.Minute)
	c.wantSent("after the hour", "d-a", "m1 on_its_way", "m3 refused", "m4 unknown")
	looks := c.looksAt("s-a")
	c.goes(time.Minute)
	if n := c.looksAt("s-a") - looks; n > 0 {
		t.Errorf("the record was looked at %d times after the hour", n)
	}
}

// Setting the clock takes no message away.
func TestAMessageWhenTheClockIsSet(t *testing.T) {
	c, text := opened(t, false)
	c.answers(c.keeps("d-a", "m1", "heron"), store.SentTaken)
	c.run(time.Second)
	for _, d := range []time.Duration{3 * time.Hour, -5 * time.Hour} {
		c.jump(d)
		c.run(2 * time.Second)
		c.wantSent(fmt.Sprintf("after %s", d), "d-a", "m1 taken")
	}
	c.writes("s-a", text+c.prompts("s-a", "p2", "heron", 0))
	c.run(3 * time.Second)
	c.wantNoTalk("once the record holds it", "d-a")
}

// Only a refused message and one bunki can't tell about can be taken out.
func TestDismissingAMessage(t *testing.T) {
	c, _ := opened(t, false)
	c.keeps("d-a", "m1", "heron")
	c.answers(c.keeps("d-a", "m2", "egret"), store.SentTaken)
	c.answers(c.keeps("d-a", "m3", "plover"), store.SentRefused)
	c.answers(c.keeps("d-a", "m4", "osprey"), store.SentUnknown)
	for _, row := range []struct {
		session, id, text string
		err               error
	}{
		{"d-a", "m1", "", ErrOnItsWay}, {"d-a", "m2", "", ErrTaken},
		{"d-a", "m3", "plover", nil}, {"d-a", "m4", "osprey", nil},
		{"d-a", "m3", "", ErrNoSent}, {"d-b", "m1", "", ErrNoSent},
	} {
		if text, err := c.DismissSend(row.session, row.id); text != row.text || !errors.Is(err, row.err) {
			t.Errorf("taking out %s of %s got %q, %v, want %q, %v", row.id, row.session, text, err, row.text, row.err)
		}
	}
	c.wantSent("after that", "d-a", "m1 on_its_way", "m2 taken")
}

// keptAs has what bunki holds for d-a be text, in this state.
func (c *talking) keptAs(state, text string) {
	c.set(func() {
		c.facts.Held = map[string]store.HeldSession{"d-a": {ID: "d-a", Name: "a", Held: &pagedata.Held{ID: "h1", State: state, Text: text, Declined: []pagedata.Declined{}}}}
	})
}

// A message becomes a held one, and a held one a sent one, in one commit.
func TestHeldAndSentChangeTogether(t *testing.T) {
	c, text := opened(t, false)
	m := c.keeps("d-a", "m1", "heron")
	before := c.seq()
	c.MoveHeld("d-a", func() []*Message { c.keptAs(pagedata.HeldWaiting, "heron"); return []*Message{m} })
	if n := c.seq() - before; n != 1 {
		t.Errorf("holding the message took %d commits, want 1", n)
	}
	c.wantNoTalk("once held", "d-a")
	if h := c.entry("d-a").Held; h == nil || h.Text != "heron" {
		t.Errorf("the session's held message is %+v", h)
	}

	before = c.seq()
	c.TakeHeld("d-a", "h1", "heron", c.now(), func() bool { c.keptAs(pagedata.HeldDelivered, "heron"); return true })
	if n := c.seq() - before; n != 1 {
		t.Errorf("taking the message took %d commits, want 1", n)
	}
	c.wantSent("once taken", "d-a", "h1 taken")
	if h := c.entry("d-a").Held; h == nil || h.State != pagedata.HeldDelivered || h.Text != "" {
		t.Errorf("the session's held message is %+v", h)
	}
	c.writes("s-a", text+c.prompts("s-a", "p2", "heron", 0))
	c.run(3 * time.Second)
	c.wantNoTalk("once the record holds it", "d-a")
}

// What a look read of the held messages before one changed doesn't undo it when
// the look comes back later.
func TestAnOlderLookDoesNotUndoAHeldMessage(t *testing.T) {
	c, _ := opened(t, false)
	m := c.keeps("d-a", "m1", "heron")
	read, entered, release := c.Status.Own, make(chan struct{}), make(chan struct{})
	var held atomic.Bool
	c.Status.Own = func(ts []tasks.Task, ms []marks.Mark) Own {
		own := read(ts, ms)
		if !held.Swap(true) {
			close(entered)
			<-release
		}
		return own
	}
	var both sync.WaitGroup
	both.Go(c.refresh)
	<-entered
	both.Go(func() {
		c.MoveHeld("d-a", func() []*Message { c.keptAs(pagedata.HeldWaiting, "heron"); return []*Message{m} })
	})
	time.Sleep(20 * time.Millisecond)
	c.wantSent("while the look is out", "d-a", "m1 on_its_way")
	close(release)
	both.Wait()
	c.wantNoTalk("after both", "d-a")
	if h := c.entry("d-a").Held; h == nil || h.Text != "heron" {
		t.Errorf("after both, the session's held message is %+v", h)
	}
}

// A held message niwa took is a sent one also when the session has no more room:
// the oldest one niwa took goes for it.
func TestATakenHeldMessageHasRoom(t *testing.T) {
	c, _ := opened(t, false)
	for i := range maxSent {
		c.answers(c.keeps("d-a", fmt.Sprint(i), "heron"), store.SentTaken)
	}
	c.TakeHeld("d-a", "h1", "egret", c.now(), func() bool { return true })
	sent := c.talk("d-a").Sent
	if len(sent) != maxSent || sent[0].ID != "1" || sent[maxSent-1].ID != "h1" {
		t.Errorf("%d messages are kept, from %s to %s", len(sent), sent[0].ID, sent[len(sent)-1].ID)
	}
}

// The text of a held message niwa took is in one place: in the conversation when
// the message is a sent one now or the record holds it, and else with what's held.
func TestTheTextOfATakenHeldMessage(t *testing.T) {
	const text = "a heron by the water"
	for _, row := range []struct {
		name    string
		session string
		before  func(c *talking, record string)
		state   string
		record  bool
		sent    []string
		held    string
	}{
		{"kept as sent", "d-a", nil, pagedata.HeldDelivered, true, []string{"h1 taken"}, ""},
		{"in the record already", "d-a", func(c *talking, record string) {
			c.open("d-a")
			c.writes("s-a", record+c.prompts("s-a", "p2", text, 0))
			c.run(2 * time.Second)
		}, pagedata.HeldDelivered, true, []string{"p2=h1"}, ""},
		{"of a session that isn't listed", "d-x", nil, pagedata.HeldDelivered, true, nil, text},
		{"with no room for it", "d-a", func(c *talking, _ string) {
			c.answers(c.keeps("d-a", "big", strings.Repeat("x", maxSentText-len(text)+1)), store.SentRefused)
			c.answers(c.keeps("d-a", "m1", "egret"), store.SentTaken)
		}, pagedata.HeldDelivered, true, []string{"big refused", "m1 taken"}, text},
		{"not written down as taken", "d-a", nil, pagedata.HeldSending, false, nil, text},
	} {
		t.Run(row.name, func(t *testing.T) {
			c, record := opened(t, false)
			began := c.now()
			if row.before != nil {
				row.before(c, record)
			}
			h := pagedata.Held{ID: "h1", State: row.state, Text: text, Declined: []pagedata.Declined{}}
			c.TakeHeld(row.session, "h1", text, began, func() bool {
				c.set(func() {
					c.facts.Held = map[string]store.HeldSession{row.session: {ID: row.session, Name: "a", Held: &h}}
				})
				return row.record
			})
			for _, when := range []string{"at once", "after more looks"} {
				c.wantSent(when, row.session, row.sent...)
				var got *pagedata.Held
				if row.session == "d-a" {
					got = c.entry("d-a").Held
				} else if v, ok := c.store.Get(store.ListKey); ok && len(v.(store.List).HeldElsewhere) == 1 {
					got = v.(store.List).HeldElsewhere[0].Held
				}
				if got == nil || got.State != row.state || got.Text != row.held {
					t.Errorf("%s, what's held is %+v, want it %s with the text %q", when, got, row.state, row.held)
				}
				c.run(3 * time.Second)
			}
		})
	}
}

// wantHeld checks the text of the one message held for d-a, in its entry or, for a
// session niwa doesn't list, in the list's.
func (c *talking) wantHeld(when string, listed bool, text string) {
	c.t.Helper()
	v, _ := c.store.Get(store.ListKey)
	all := slices.Clone(v.(store.List).HeldElsewhere)
	if v, ok := c.store.Get(store.SessionKey("d-a")); ok && v.(store.Session).Held != nil {
		all = append(all, store.HeldSession{ID: "d-a", Held: v.(store.Session).Held})
	} else if ok != listed {
		c.t.Errorf("%s, the session is listed: %v, want %v", when, ok, listed)
	}
	if len(all) != 1 || all[0].Held.State != pagedata.HeldDelivered || all[0].Held.Text != text {
		c.t.Errorf("%s, what's held is %+v, want one delivered message with the text %q", when, all, text)
	}
}

// lists has niwa list the session a, or not, from now on.
func (c *talking) lists(there bool) {
	c.niwa.set(func() {
		c.niwa.result = listed("/ws:b")
		if there {
			c.niwa.result = listed("/ws:a", "/ws:b")
		}
		for i := range c.niwa.result.Sessions {
			c.niwa.result.Sessions[i].Exists = "yes"
		}
	})
	c.Sent() // Has the sessions listed again.
	c.run(5 * time.Second)
}

// After a restart bunki-core knows of no sent message, and the held file still has
// the text of one niwa took. Of a listed session the record has it, so it isn't with
// what's held too. Of one that isn't listed it's there until niwa lists the session.
func TestADeliveredMessageAfterARestart(t *testing.T) {
	t.Run("listed", func(t *testing.T) {
		c := newTalking(t, "/ws:a", "/ws:b")
		c.keptAs(pagedata.HeldDelivered, "heron")
		c.writes("s-a", asked("s-a", "p1", "heron"))
		c.run(3 * time.Second)
		c.wantHeld("before a window has it open", true, "")
		c.open("d-a")
		c.run(3 * time.Second)
		c.wantTexts("opened", "d-a", "heron")
		c.wantHeld("opened", true, "")
		c.open()
		c.goes(time.Minute)
		c.wantNoTalk("with the window closed", "d-a")
		c.wantHeld("with the window closed", true, "")
	})
	t.Run("not listed", func(t *testing.T) {
		c := newTalking(t, "/ws:b")
		c.keptAs(pagedata.HeldDelivered, "heron")
		c.writes("s-a", asked("s-a", "p1", "heron"))
		c.run(3 * time.Second)
		c.wantHeld("at first", false, "heron")
		c.lists(true)
		c.wantHeld("once listed", true, "")
		c.open("d-a")
		c.run(time.Second)
		c.wantTexts("opened", "d-a", "heron")
		c.lists(false)
		c.wantHeld("off the list again", false, "heron")
	})
}

// A session niwa didn't list when it took the message, and does later, has the text
// in its record from then on.
func TestATakenHeldMessageOfASessionListedLater(t *testing.T) {
	c := newTalking(t, "/ws:b")
	c.run(time.Second)
	c.writes("s-a", c.prompts("s-a", "p1", "heron", 0))
	c.TakeHeld("d-a", "h1", "heron", c.now(), func() bool { c.keptAs(pagedata.HeldDelivered, "heron"); return true })
	c.wantHeld("once taken", false, "heron")
	c.run(3 * time.Second)
	c.wantHeld("later", false, "heron")
	c.lists(true)
	c.wantHeld("once listed", true, "")
}

// The text of a sent message that was held isn't with what's held when its session
// leaves the list, for as long as the conversation's entry has it.
func TestATakenHeldMessageOfASessionThatLeavesTheList(t *testing.T) {
	c := newTalking(t, "/ws:a", "/ws:b")
	c.run(time.Second)
	c.TakeHeld("d-a", "h1", "heron", c.now(), func() bool { c.keptAs(pagedata.HeldDelivered, "heron"); return true })
	c.lists(false)
	c.wantSent("off the list", "d-a", "h1 taken")
	c.wantHeld("off the list", false, "")
	before := c.seq()
	c.goes(time.Hour)
	c.wantNoTalk("after an hour", "d-a")
	c.wantHeld("after an hour", false, "heron")
	if n := c.seq() - before; n != 1 {
		t.Errorf("that took %d commits, want 1", n)
	}
}

// The text of a message there was no room for goes in the commit that has the
// record's item, also of a session nobody has open and however late.
func TestAMessageWithNoRoomIsFoundInTheRecord(t *testing.T) {
	const text = "a heron by the water"
	for _, shown := range []bool{true, false} {
		t.Run(fmt.Sprintf("open %v", shown), func(t *testing.T) {
			c, record := opened(t, shown)
			c.answers(c.keeps("d-a", "big", strings.Repeat("x", maxSentText-len(text)+1)), store.SentRefused)
			c.TakeHeld("d-a", "h1", text, c.now(), func() bool { c.keptAs(pagedata.HeldDelivered, text); return true })
			c.goes(time.Minute)
			if shown {
				c.goes(2 * time.Hour)
			}
			c.wantSent("before the record has it", "d-a", "big refused")
			c.wantHeld("before the record has it", true, text)
			if _, err := c.DismissSend("d-a", "h1"); !errors.Is(err, ErrNoSent) {
				t.Errorf("taking it out got %v", err)
			}
			c.writes("s-a", record+c.prompts("s-a", "p2", text, 0))
			before := c.seq()
			c.run(6 * time.Second)
			c.wantHeld("once the record has it", true, "")
			want := []string{"big refused"}
			if shown {
				want = append(want, "p2=h1")
			}
			c.wantSent("once the record has it", "d-a", want...)
			if n := c.seq() - before; n != 1 {
				t.Errorf("that took %d commits, want 1", n)
			}
			c.run(6 * time.Second)
			c.wantHeld("later", true, "")
		})
	}
}

// Once a person has cleared the notice, bunki no longer looks for a message there was
// no room for.
func TestAMessageWithNoRoomIsLetGo(t *testing.T) {
	c, _ := opened(t, false)
	c.answers(c.keeps("d-a", "big", strings.Repeat("x", maxSentText)), store.SentRefused)
	c.TakeHeld("d-a", "h1", "heron", c.now(), func() bool { c.keptAs(pagedata.HeldDelivered, "heron"); return true })
	c.run(5 * time.Second)
	c.wantReads("while it's held", "talk d-a", 1)
	c.set(func() { c.facts.Held = nil })
	c.refresh()
	c.run(3 * time.Second)
	looks := c.looksAt("s-a")
	c.run(20 * time.Second)
	if n := c.looksAt("s-a") - looks; n > 0 {
		t.Errorf("the record was looked at %d times after that", n)
	}
	c.wantSent("at the end", "d-a", "big refused")
}

// A message bunki refuses isn't on its way, so fifty that are leave it room.
func TestARefusedMessageBesideFifty(t *testing.T) {
	c, _ := opened(t, false)
	for i := range maxSent {
		c.answers(c.keeps("d-a", fmt.Sprint(i), "egret"), store.SentTaken)
	}
	m, _ := c.ClaimSend("d-a", "refused")
	if err := c.RefuseSend(m, "heron", "why"); err != nil {
		t.Errorf("refusing it got %v", err)
	}
	if n := len(c.talk("d-a").Sent); n != maxSent+1 {
		t.Errorf("%d messages are kept, want %d", n, maxSent+1)
	}
}
