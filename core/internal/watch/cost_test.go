package watch

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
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
	l.NiwaConfig = filepath.Join(t.TempDir(), "config")
	file(t, l.NiwaConfig, "", old)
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
	// raiser's log is looked at too. The needs are read once: koto's regular reads,
	// of needs and of steps, are no looks.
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
		r := Read[needs.Answer]{Number: number, Began: at, Ended: at, Rest: time.Hour}
		go func() { r.Answer = needs.Run(ctx, needing[a.Arg()], a); told(r) }()
		return func() bool { return false }
	}
	shown := make([]store.Interest, 6)
	for i, s := range res.Sessions {
		id := s.SessionID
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
		Needs: readNeeds,
	})
	for i, in := range shown {
		l.SetFeed(fmt.Sprint(i), in)
	}
	return l, func() {
		l.tick()
		for busy := true; busy; {
			l.mu.Lock()
			busy = l.list.running != nil || l.koto.out > 0 || l.talks.round != nil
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

// idleLooks is how many looks five minutes take: at the records of the maxOpen
// open conversations at each tick, and at everything else once a second.
const idleLooks = 145500

// Looking at 50 sessions that don't change, with feeds that show them all, takes
// under 1% of one core: five minutes of ticks in under 3 seconds of processor
// time, with no look left out.
//
// That's bunki-core as it runs. The race detector adds processor time of its own to
// each access to memory, so under it the test checks only that every look is in
// place. A CI step of its own runs the test without it, and fails when it left
// the limit out.
func TestIdleCost(t *testing.T) {
	l, tick := idle(t)
	var looks atomic.Int64
	look := l.look
	l.look = func(path string) (fs.FileInfo, error) { looks.Add(1); return look(path) }
	for range settled {
		tick()
	}
	if n := len(l.records); n != 50 {
		t.Fatalf("the looks found %d records, want 50", n)
	}
	if n := len(l.places); n != 8 {
		t.Fatalf("%d places are looked at, want the 5 workspaces, the harness's folder, niwa's configuration and koto's", n)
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
	trees, raisers := 0, 0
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
	if trees != 50 || raisers != 50 {
		t.Fatalf("the needs of %d trees were read and %d raisers looked at, want 50 of each", trees, raisers)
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
	before, looked := used(t), looks.Load()
	for range int(span / Tick) {
		tick()
	}
	spent := used(t) - before
	if n := looks.Load() - looked; n < idleLooks {
		t.Errorf("%s of ticks took %d looks, want %d", span, n, idleLooks)
	}
	if spent > span/100 {
		t.Errorf("%s of ticks took %s of processor time, want under %s", span, spent, span/100)
	} else {
		t.Logf("%s of ticks took %s of processor time", span, spent)
	}
}

// used is the processor time this process has taken.
func used(t testing.TB) time.Duration {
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

// BenchmarkSends takes five minutes of ticks over 50 sessions no window has open,
// whose records get a line each second, and says how much processor time that takes
// without a message, and with one to each session that its record never holds. It
// has no limit. One round is enough:
//
//	go test -run '^$' -bench '^BenchmarkSends$' -benchtime 1x ./core/internal/watch
func BenchmarkSends(b *testing.B) {
	const span = 5 * time.Minute
	for _, row := range []struct {
		name  string
		lines int // of about 1 KB, in each record before the ticks
		sends bool
	}{{"no message, long records", 1000, false}, {"a message, long records", 1000, true}, {"a message, short records", 50, true}} {
		b.Run(row.name, func(b *testing.B) {
			var spent time.Duration
			var reads atomic.Int64
			for range b.N {
				l, tick := idle(b)
				for i := range 6 {
					l.SetFeed(fmt.Sprint(i), store.Interest{})
				}
				b.Setenv("CLAUDE_CONFIG_DIR", l.HarnessHome)
				src := transcript.NewSource()
				l.Talks.Read = func(ctx context.Context, t tasks.Task, w pagedata.ConversationWindow) pagedata.Conversation {
					reads.Add(1)
					return src.Conversation(ctx, t, w)
				}
				for range settled {
					tick()
				}
				line := strings.Repeat("All of it is tidy now. ", 40)
				var records []string
				listed, _ := l.Tasks(b.Context())
				for _, t := range listed {
					path := transcript.RecordPath(l.HarnessHome, t.Session.InstancePath, t.Session.SessionID)
					var text strings.Builder
					for i := range row.lines {
						text.WriteString(says(t.Session.SessionID, fmt.Sprintf("a%d", i), line))
					}
					adds(b, path, text.String())
					records = append(records, path)
					if !row.sends {
						continue
					}
					m, _ := l.ClaimSend(t.Entry.ID, "m1")
					if err := l.KeepSend(m, t, "heron"); err != nil {
						b.Fatal(err)
					}
					l.SettleSend(m, store.SentTaken, "")
					l.EndSend(m, Reply{Status: 200}, true)
				}
				reads.Store(0)
				for i := range int(span / Tick) {
					if i%int(time.Second/Tick) == 0 {
						for n, path := range records {
							adds(b, path, says(listed[n].Session.SessionID, fmt.Sprintf("b%d", i), line))
						}
					}
					before := used(b)
					tick()
					spent += used(b) - before
				}
				for _, t := range listed {
					v, ok := l.cfg.Store.Get(store.TalkKey(t.Entry.ID))
					if ok != row.sends || ok && len(v.(store.Talk).Sent) != 1 {
						b.Fatalf("%s keeps %+v at the end", t.Entry.ID, v)
					}
				}
			}
			b.ReportMetric(spent.Seconds()/float64(b.N), "cpu-s/op")
			b.ReportMetric(float64(reads.Load()), "reads")
		})
	}
}

// adds writes text at the end of a file.
func adds(t testing.TB, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
