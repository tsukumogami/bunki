package api

import (
	"context"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/signals"
)

// While koto's change signal is followed a needs answer stands until a line
// touches it: one held by the session's own anchor, one aimed at the session
// that raised a need it holds, or one that can't say which tree it's in.
func TestAnAnswerStandsUntilAChangeTouchesIt(t *testing.T) {
	koto := newHeldNeeds()
	koto.release("anchor-s1")
	koto.release("anchor-s2")
	srv, h, _ := needsServer(map[string]string{"t1": "s1", "t2": "s2"}, koto)
	at := time.Now()
	srv.now = func() time.Time { return at }
	ask := func(why string, one, two int) {
		t.Helper()
		<-serve(context.Background(), h, "/api/tasks/t1/needs")
		<-serve(context.Background(), h, "/api/tasks/t2/needs")
		if a, b := koto.callsFor("anchor-s1"), koto.callsFor("anchor-s2"); a != one || b != two {
			t.Errorf("%s: koto ran %d and %d times, want %d and %d", why, a, b, one, two)
		}
	}
	need := func(target string, anchors ...string) []signals.Change {
		return []signals.Change{{Kind: signals.Need, Session: "x", Anchors: anchors, Target: target}}
	}

	ask("with no signal", 1, 1)
	ask("with no signal, again", 2, 2)
	srv.signalled(nil, true)
	ask("once it's followed", 3, 3)
	ask("with nothing changed", 3, 3)
	touched := srv.touched.Load()
	srv.signalled(need("", "anchor-s1"), false)
	if srv.touched.Load() == touched {
		t.Error("the page wasn't told")
	}
	ask("a need raised by the first", 4, 3)
	srv.signalled(need("", "anchor-s1-s2"), false)
	ask("and by a later session of its family", 5, 3)
	srv.signalled(need("anchor-s2"), false)
	ask("an answer aimed at the second's need", 5, 4)
	srv.signalled(need("anchor-s2", "anchor-s1"), false)
	ask("an answer the first gave to the second's need", 6, 5)
	srv.signalled(need(""), false)
	ask("a need held by no anchor", 7, 6)
	srv.signalled(need("", "anchor-elsewhere"), false)
	ask("a need of a session niwa doesn't list", 8, 7)
	srv.signalled([]signals.Change{{Kind: signals.Mode, Session: "anchor-s1", Anchors: []string{"anchor-s1"}}}, false)
	ask("a change of mode", 8, 7)
	at = at.Add(SlowCheck)
	ask("after the slow check's time", 9, 8)
}

// A change that comes in the middle of a read has the page ask again, and the
// read's answer doesn't stand.
func TestAChangeDuringAReadIsAskedForAgain(t *testing.T) {
	koto := newHeldNeeds()
	srv, h, _ := needsServer(map[string]string{"t1": "s1"}, koto)
	srv.signalled(nil, true)
	first := serve(context.Background(), h, "/api/tasks/t1/needs")
	<-koto.started
	srv.signalled([]signals.Change{{Kind: signals.Need, Session: "x", Anchors: []string{"anchor-s1"}}}, false)
	before := srv.touched.Load()
	koto.release("anchor-s1")
	<-first
	for end := time.Now().Add(5 * time.Second); srv.touched.Load() == before; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the page wasn't told once the read ended")
		}
	}
	<-serve(context.Background(), h, "/api/tasks/t1/needs")
	if n := koto.callsFor("anchor-s1"); n != 2 {
		t.Errorf("koto ran %d times, want 2", n)
	}
}

// An answer that time alone changes is let go of then.
func TestAnAnswerStandsNoLongerThanItSays(t *testing.T) {
	at := time.Unix(1000, 0)
	r := newSharedReads(1, 0)
	r.now = func() time.Time { return at }
	r.until = func(int) time.Time { return time.Unix(1060, 0) }
	r.follow(true)
	runs := 0
	read := func() {
		sr, _ := r.get(context.Background(), "k", func() {}, func(context.Context) int { runs++; return runs })
		<-sr.done
	}
	read()
	at = at.Add(59 * time.Second)
	read()
	if runs != 1 {
		t.Errorf("before its time it was read %d times, want 1", runs)
	}
	at = at.Add(time.Second)
	read()
	if runs != 2 {
		t.Errorf("at its time it was read %d times, want 2", runs)
	}
}
