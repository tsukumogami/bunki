package watch

import (
	"context"
	"fmt"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/steps"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// idle is a Loop over 50 stopped sessions of 5 workspaces, their files and
// koto's on disk, that windows show.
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
	src := transcript.Source{Home: home}
	l.Status = &Status{
		Mark: marks.New(src).MarkRecords, LastLine: src.LastTurnLine, DialogTags: src.DialogTags,
		Own: func([]tasks.Task, []marks.Mark) Own { return Own{} },
	}
	l.SetLineage(n.lineage)
	l.Talks = &Talks{
		Slots:   make(chan struct{}, 2),
		Read:    src.Conversation,
		Lines:   func(tasks.Task) string { return "" },
		Closing: func(tasks.Task) Ending { return Ending{Ended: true} },
	}

	// Half of the sessions wait for something, and koto is asked for the mode of
	// the others. Six feeds have windows on all the workspaces, with as many
	// conversations open as can be. Each session tops a tree with a need, whose
	// raiser's log is looked at too.
	koto := &fakeKoto{wait: map[string]func(int) string{}, mode: map[string]func(int) string{}, waits: map[string]int{}, modes: map[string]int{}}
	kept := filepath.Join(home, ".koto", "sessions")
	file(t, filepath.Join(kept, "report-check", "koto-report-check.state.jsonl"), "{}\n", old)
	koto.wait["report-check"] = waiting("report-check")
	needing := map[string]needsText{} // by the top's anchor
	for i, s := range res.Sessions {
		needing["anchor-"+s.SessionID] = needsText(asks(need("report-check", i, "Ship it?", time.Minute)))
	}
	number := 0
	readNeeds := func(ctx context.Context, a kotorun.Anchor, _ int, told func(Read[needs.Answer])) func() bool {
		number++ // The Loop asks with its lock held.
		r := Read[needs.Answer]{Number: number, Began: at, Ended: at}
		go func() { r.Answer = needs.Run(ctx, needing[a.Arg()], a); told(r) }()
		return func() bool { return false }
	}
	readSteps := func(_ context.Context, _ kotorun.Dir, told func(Read[steps.Answer])) bool {
		go told(Read[steps.Answer]{Number: 1, Answer: steps.Answer{Status: pagedata.StepsRunning, Runs: []pagedata.StepRun{{ID: "run", State: "building"}}}})
		return true
	}
	shown := make([]store.Interest, 6)
	for i, s := range res.Sessions {
		id := s.SessionID
		folder(t, s.InstancePath)
		record := transcript.RecordPath(home, s.InstancePath, id)
		file(t, record, asked(id, "p1", "Tidy up.")+says(id, "r1", "Done.")+turnEnd(id), old)
		file(t, filepath.Join(kept, "anchor-"+id, "ctx", "koto", "anchor", "mode"), "{}", old)
		if i%2 == 0 {
			koto.wait[id] = waiting("report-check")
			file(t, filepath.Join(kept, "anchor-"+id, "ctx", "koto", "wait", "pointer"), "report-check", old)
		}
		w := store.Window{Workspace: s.WorkspaceRoot}
		if i < maxOpen {
			w.Open = s.DispatchID
		}
		in := &shown[i%len(shown)]
		in.Windows = append(in.Windows, w)
	}
	l.SetKoto(Koto{
		Home: home, Waits: koto, Modes: koto, WaitSlots: make(chan struct{}, 4), ModeSlots: make(chan struct{}, 2),
		Needs: readNeeds, Steps: readSteps,
	})
	for i, in := range shown {
		l.SetFeed(fmt.Sprint(i), in)
	}
	return l, func() {
		l.tick()
		for busy := true; busy; {
			l.mu.Lock()
			busy = l.list.running != nil || l.koto.out > 0
			for _, t := range l.talks.by {
				busy = busy || t.out > 0 || t.looking
			}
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

// settled is how many ticks it takes until all that idle shows was read.
const settled = 200

// Looking at 50 sessions that don't change, with feeds that show them all, takes
// under 1% of one core: five minutes of ticks in under 3 seconds of processor
// time.
func TestIdleCost(t *testing.T) {
	l, tick := idle(t)
	for range settled {
		tick()
	}
	if n := len(l.records); n != 50 {
		t.Fatalf("the looks found %d records, want 50", n)
	}
	if n := len(l.places); n != 7 {
		t.Fatalf("%d places are looked at, want the 5 workspaces, the harness's folder and koto's", n)
	}
	waits, modes, talks := 0, 0, 0
	for _, s := range l.koto.stops {
		if s.answered && s.looked && s.filed {
			waits++
		}
		if s.known {
			modes++
		}
	}
	for id := range l.opens.open {
		if v, ok := l.cfg.Store.Get(store.TalkKey(id)); ok && len(v.(store.Talk).Items) > 0 {
			talks++
		}
	}
	if waits != 50 || modes != 25 || talks != maxOpen {
		t.Fatalf("%d waits, %d modes and %d conversations were read, want 50, 25 and %d", waits, modes, talks, maxOpen)
	}
	trees, raisers, open := 0, 0, 0
	for _, t := range l.koto.needs.trees {
		if t.status == pagedata.NeedsOK && len(t.held.Needs) == 1 {
			trees++
		}
	}
	for _, r := range l.koto.raisers {
		if r.answered && r.looked && r.log != nil {
			raisers++
		}
	}
	for _, s := range l.koto.steps {
		if s.answer.Status == pagedata.StepsRunning {
			open++
		}
	}
	if trees != 50 || raisers != 50 || open != maxOpen {
		t.Fatalf("the needs of %d trees, %d raisers and the steps of %d sessions were read, want 50, 50 and %d", trees, raisers, open, maxOpen)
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
	for range settled {
		tick()
	}
	b.ResetTimer()
	for range b.N {
		tick()
	}
}
