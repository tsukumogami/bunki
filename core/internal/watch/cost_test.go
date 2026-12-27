package watch

import (
	"fmt"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// idle is a Loop over 50 sessions of 5 workspaces, their files on disk, that
// has listed them once.
func idle(t testing.TB) (l *Loop, tick func()) {
	t.Helper()
	at := time.Now()
	old := at.Add(-time.Hour)
	home := t.TempDir()
	var names []string
	for w := range 5 {
		root := workspace(t)
		for s := range 10 {
			names = append(names, fmt.Sprintf("%s:%d-%d", root, w, s))
		}
	}
	res := listed(names...)
	for i := range res.Sessions {
		s := &res.Sessions[i]
		s.ShortID, s.CurrentName = fmt.Sprintf("short%d", i), s.SessionName
		file(t, filepath.Join(home, "sessions", fmt.Sprintf("%d.json", 100+i)), `{"sessionId":"`+s.SessionID+`","status":"idle"}`, old)
		file(t, filepath.Join(home, "jobs", s.ShortID, "state.json"), `{"name":"`+s.CurrentName+`","state":"done"}`, old)
	}
	n := &niwa{result: res, trees: map[string]int{}, links: map[string][]string{}, broken: map[string]bool{}}
	l = New(Config{List: n.list, Store: store.New(), Now: func() time.Time { return at }})
	l.HarnessHome = home
	l.NiwaConfig = filepath.Join(t.TempDir(), "config")
	file(t, l.NiwaConfig, "", old)
	src := transcript.Source{Home: home}
	l.Status = &Status{
		Mark: marks.New(src).MarkRecords, LastLine: src.LastTurnLine, DialogTags: src.DialogTags,
		Own: func([]tasks.Task, []marks.Mark) Own { return Own{} },
	}
	l.SetLineage(n.lineage)
	return l, func() {
		l.tick()
		for busy := true; busy; {
			l.mu.Lock()
			busy = l.list.running != nil
			for _, t := range l.trees {
				busy = busy || t.run.running != nil
			}
			for _, p := range l.places {
				busy = busy || p.busy
			}
			l.mu.Unlock()
			if busy {
				time.Sleep(20 * time.Microsecond)
			}
		}
		at = at.Add(Tick)
	}
}

// Looking at 50 sessions that don't change takes under 1% of one core: five
// minutes of ticks in under 3 seconds of processor time.
//
// That's bunki-core as it runs. The race detector adds processor time of its own to
// each access to memory, so under it the test checks only that every look is in
// place. A CI step of its own runs the test without it, and fails when it left
// the limit out.
func TestIdleCost(t *testing.T) {
	l, tick := idle(t)
	for range 8 {
		tick()
	}
	if n := len(l.records); n != 50 {
		t.Fatalf("the looks found %d records, want 50", n)
	}
	if n := len(l.places); n != 7 {
		t.Fatalf("%d places are looked at, want the 5 workspaces, the harness's folder and niwa's configuration", n)
	}
	there := 0
	for _, j := range l.places[harness].jobs {
		if j.there {
			there++
		}
	}
	if there != 50 {
		t.Fatalf("the looks found %d job states, want 50", there)
	}
	if raceDetector {
		t.Skip("every look is in place; what they take is measured without the race detector")
	}
	const span = 5 * time.Minute
	before := used(t)
	for range int(span / Tick) {
		tick()
	}
	if spent := used(t) - before; spent > span/100 {
		t.Errorf("%s of ticks took %s of processor time, want under %s", span, spent, span/100)
	} else {
		t.Logf("%s of ticks took %s of processor time", span, spent)
	}
}

// used is the processor time this process has taken.
func used(t *testing.T) time.Duration {
	t.Helper()
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		t.Fatal(err)
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

func BenchmarkIdleTick(b *testing.B) {
	_, tick := idle(b)
	for range 8 {
		tick()
	}
	b.ResetTimer()
	for range b.N {
		tick()
	}
}
