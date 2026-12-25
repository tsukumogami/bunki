package api

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/signals"
	"github.com/tsukumogami/bunki/core/internal/steps"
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
	question := signals.Kinds{Question: true}
	say := func(c signals.Change) {
		if c.Session == "" {
			c.Session = "x"
		}
		srv.signalled([]signals.Change{c}, false)
	}
	of := func(names ...string) []string { return names }

	ask("with no signal", 1, 1)
	ask("with no signal, again", 2, 2)
	srv.signalled(nil, true)
	ask("once it's followed", 3, 3)
	ask("with nothing changed", 3, 3)
	touched := srv.touched.Load()
	say(signals.Change{Kinds: question, Anchors: of("anchor-s1")})
	if srv.touched.Load() == touched {
		t.Error("the page wasn't told")
	}
	ask("a need raised by the first", 4, 3)
	say(signals.Change{Kinds: question, Anchors: of("anchor-s1-s9")})
	ask("and by a later session of its family", 5, 3)
	say(signals.Change{Kinds: question, Anchors: of("anchor-elsewhere"), Above: of("anchor-s2")})
	ask("a need raised two sessions under the second", 5, 4)
	say(signals.Change{Kinds: question, Raisers: of("anchor-s2")})
	ask("an answer to the second's need", 5, 5)
	say(signals.Change{Kinds: question, Anchors: of("anchor-s1"), Raisers: of("anchor-s2")})
	ask("an answer the first gave to the second's need", 6, 6)
	touched = srv.touched.Load()
	say(signals.Change{Kinds: question, Anchors: of("anchor-elsewhere")})
	say(signals.Change{Kinds: question})
	say(signals.Change{Kinds: signals.Kinds{Mode: true, Wait: true, Step: true}, Session: "anchor-s1", Anchors: of("anchor-s1")})
	if srv.touched.Load() != touched {
		t.Error("the page was told of changes to nothing it shows")
	}
	ask("changes that touch neither", 6, 6)
	say(signals.Change{Kinds: signals.Kinds{Session: true}, Session: "anchor-s1", Anchors: of("anchor-s1")})
	ask("the first moved or linked", 7, 6)
	at = at.Add(SlowCheck)
	ask("after the slow check's time", 8, 7)
}

// A change that comes in the middle of a read has the page ask again, and the
// read's answer doesn't stand.
func TestAChangeDuringAReadIsAskedForAgain(t *testing.T) {
	koto := newHeldNeeds()
	srv, h, _ := needsServer(map[string]string{"t1": "s1"}, koto)
	srv.signalled(nil, true)
	first := serve(context.Background(), h, "/api/tasks/t1/needs")
	<-koto.started
	srv.signalled([]signals.Change{{Kinds: signals.Kinds{Question: true}, Session: "x", Anchors: []string{"anchor-s1"}}}, false)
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

// Once the signal can't be read each answer is asked for again each minute.
func TestAnAnswerStandsAMinuteWithNoSignal(t *testing.T) {
	at := time.Unix(1000, 0)
	lost := false
	r := newSharedReads(1, 0)
	r.now = func() time.Time { return at }
	r.lost = func() bool { return lost }
	r.follow(true)
	runs := 0
	read := func() {
		sr, _ := r.get(context.Background(), "k", func() {}, func(context.Context) int { runs++; return runs })
		<-sr.done
	}
	read()
	at = at.Add(FailedCheck)
	read()
	if runs != 1 {
		t.Errorf("with the signal followed: %d reads, want 1", runs)
	}
	lost = true
	read()
	read()
	if runs != 2 {
		t.Errorf("with it lost: %d reads, want 2", runs)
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

// A step's line lets go of the steps of the folder it names, by either of its
// names, and of every folder's when it names none.
func TestAStepTouchesItsOwnFolder(t *testing.T) {
	srv, _, _ := needsServer(nil, newHeldNeeds())
	real, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	elsewhere := t.TempDir()
	srv.signalled(nil, true)
	runs := map[string]int{}
	read := func() {
		for _, dir := range []string{link, elsewhere} {
			sr, _ := srv.stepReads.get(context.Background(), dir, func() {}, func(context.Context) steps.Answer {
				runs[dir]++
				return steps.Answer{Status: pagedata.StepsNone}
			})
			<-sr.done
		}
	}
	for _, c := range []struct {
		dir        string
		own, other int
	}{{"/other", 1, 1}, {real, 2, 1}, {"", 3, 2}} {
		read()
		srv.signalled([]signals.Change{{Session: "x", Kinds: signals.Kinds{Step: true}, Dir: c.dir}}, false)
		read()
		if runs[link] != c.own || runs[elsewhere] != c.other {
			t.Errorf("a step in %q: %v, want %d and %d", c.dir, runs, c.own, c.other)
		}
	}
}
