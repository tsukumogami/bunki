package watch

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

const (
	busyRecord     = `"status":"busy"`
	idleRecord     = `"status":"idle"`
	questionRecord = `"status":"waiting","waitingFor":"input needed"`
)

// marking is a Loop that marks sessions with a real marker, in a harness folder
// with no records yet. facts are what bunki itself knows, which a test changes
// with set.
type marking struct {
	*clocked
	facts Own
}

func newMarking(t *testing.T, sessions ...string) *marking {
	t.Helper()
	res := listed(sessions...)
	for i := range res.Sessions {
		res.Sessions[i].Exists = "yes"
	}
	c := &marking{clocked: newClocked(t, res), facts: Own{Sessions: map[string]Fact{}}}
	c.HarnessHome = t.TempDir()
	folder(t, filepath.Join(c.HarnessHome, "sessions"))
	src := transcript.Source{Home: c.HarnessHome}
	c.Status = &Status{
		Mark: marks.New(src).MarkRecords, LastLine: src.LastTurnLine, DialogTags: src.DialogTags,
		Own: func([]tasks.Task, []marks.Mark) Own {
			c.mu.Lock()
			defer c.mu.Unlock()
			own := c.facts
			own.Sessions, own.Held = maps.Clone(own.Sessions), maps.Clone(own.Held)
			return own
		},
	}
	return c
}

// stepWith is step while niwa, the harness, koto or koto's folder hangs: each
// tick's other reads and looks end before the next, so that the clock doesn't
// make them late as well.
func (c *marking) stepWith(hung string, d time.Duration) {
	c.t.Helper()
	for ; d > 0; d -= Tick {
		c.tick()
		c.until("everything but "+hung, func() bool {
			c.Loop.mu.Lock()
			defer c.Loop.mu.Unlock()
			for root, p := range c.places {
				if p.busy && (root != harness || hung != "the harness") && (root != kotoPlace || hung != "koto's folder") {
					return false
				}
			}
			return c.list.running == nil || hung == "niwa"
		})
		c.jump(Tick)
	}
}

func (c *marking) set(change func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	change()
}

// says writes the harness's record of the process pid, for a session.
func (c *marking) says(pid int, session, status string) {
	c.t.Helper()
	file(c.t, filepath.Join(c.HarnessHome, "sessions", fmt.Sprintf("%d.json", pid)), `{"sessionId":"`+session+`",`+status+`}`, c.now())
}

// writes writes the transcript of a session in /ws.
func (c *marking) writes(session, text string) {
	c.t.Helper()
	file(c.t, transcript.RecordPath(c.HarnessHome, "/ws/inst", session), text, c.now())
}

func (c *marking) entry(id string) store.Session {
	c.t.Helper()
	v, ok := c.store.Get(store.SessionKey(id))
	if !ok {
		c.t.Fatalf("the store has no entry for %s", id)
	}
	return v.(store.Session)
}

func (c *marking) wantMark(when, id, mark string) {
	c.t.Helper()
	if got := c.entry(id).Mark; got != mark {
		c.t.Errorf("%s, %s is marked %q, want %q", when, id, got, mark)
	}
}

// change is the keys of the store's entries that were put or dropped since r
// last answered, none when nothing was.
func change(t *testing.T, r *store.Reader) []store.Key {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	line, err := r.Next(ctx)
	if err != nil {
		return nil
	}
	keys := slices.Clone(line.Drop)
	for k := range line.Put {
		keys = append(keys, k)
	}
	return keys
}

// A changed record changes its session's entry in the store at the next look,
// and no other's.
func TestARecordChangesItsSessionAlone(t *testing.T) {
	c := newMarking(t, "/ws:a", "/ws:b", "/ws:c")
	for i, s := range []string{"s-a", "s-b", "s-c"} {
		c.says(i+1, s, busyRecord)
	}
	c.step(3*time.Second, false)
	for _, id := range []string{"d-a", "d-b", "d-c"} {
		c.wantMark("at first", id, pagedata.MarkWorking)
	}
	r := c.store.Reader(store.Interest{Windows: []store.Window{{Workspace: "/ws"}}})
	change(t, r)
	c.says(2, "s-b", questionRecord)
	c.step(time.Second, false)
	if keys := change(t, r); len(keys) != 1 || keys[0] != store.SessionKey("d-b") {
		t.Errorf("b's record changed the entries %q, want b's alone", keys)
	}
	if e := c.entry("d-b"); e.Mark != pagedata.MarkWaiting || e.Wait == nil || e.Wait.Kind != pagedata.WaitQuestion {
		t.Errorf("b's entry is marked %q, wait %+v, want waiting on a question", e.Mark, e.Wait)
	}
}

// Sessions nothing changed about keep their mark at every tick of five minutes
// while twenty others change each second.
func TestQuietSessionsKeepTheirMarks(t *testing.T) {
	names := []string{"/ws:working", "/ws:turn", "/ws:asks", "/ws:stopped"}
	for i := range 20 {
		names = append(names, fmt.Sprintf("/ws:%d", i))
	}
	c := newMarking(t, names...)
	c.says(1000, "s-working", busyRecord)
	c.says(1001, "s-turn", idleRecord)
	c.says(1002, "s-asks", questionRecord)
	quiet := map[string]string{
		"d-working": pagedata.MarkWorking, "d-turn": pagedata.MarkYourTurn,
		"d-asks": pagedata.MarkWaiting, "d-stopped": pagedata.MarkNotRunning,
	}
	c.step(5*time.Second, false)
	seen := map[string]bool{}
	for sample := range int(5 * time.Minute / Tick) {
		if sample%lookEvery == 0 {
			for i := range 20 {
				c.says(i+1, fmt.Sprintf("s-%d", i), []string{busyRecord, idleRecord, questionRecord}[(sample/lookEvery+i)%3])
			}
		}
		c.step(Tick, false)
		for id, mark := range quiet {
			c.wantMark(fmt.Sprintf("at tick %d", sample), id, mark)
		}
		seen[c.entry("d-0").Mark] = true
		if t.Failed() {
			return
		}
	}
	if !seen[pagedata.MarkWorking] || !seen[pagedata.MarkWaiting] {
		t.Errorf("one of the twenty others was marked %v, so they didn't change", seen)
	}
}

// With niwa's listing hanging, the listed sessions' marks go on changing.
func TestMarksWithTheListingHanging(t *testing.T) {
	c := newMarking(t, "/ws:a")
	c.says(1, "s-a", busyRecord)
	c.step(3*time.Second, false)
	release := c.niwa.hold()
	defer release()
	lists, _ := c.niwa.counts("")
	c.until("another listing to hang", func() bool {
		c.step(Tick, true)
		n, _ := c.niwa.counts("")
		return n > lists
	})
	for _, m := range []struct{ record, mark string }{
		{questionRecord, pagedata.MarkWaiting}, {busyRecord, pagedata.MarkWorking}, {questionRecord, pagedata.MarkWaiting},
	} {
		// All three fit in the 10 seconds before the Loop gives the listing up.
		c.says(1, "s-a", m.record)
		c.stepWith("niwa", 2*time.Second)
		c.wantMark("with the listing hanging", "d-a", m.mark)
	}
	c.Loop.mu.Lock()
	defer c.Loop.mu.Unlock()
	if c.list.running == nil {
		t.Error("the listing no longer hangs, so the marks weren't held to it")
	}
}

// While the harness's folder doesn't answer, every workspace's list is out of
// date and the entries stay, with what bunki itself knows kept right. Once it
// answers, the lists are up to date again.
func TestMarksWithTheHarnessHanging(t *testing.T) {
	c := newMarking(t, "/one:a", "/two:b")
	c.says(1, "s-a", questionRecord)
	c.says(2, "s-b", busyRecord)
	c.step(3*time.Second, false)
	release := hangAt(c.clocked, c.HarnessHome)
	c.stepWith("the harness", 8*time.Second)
	if stale := c.listEntry().StaleWorkspaces; len(stale) != 0 {
		t.Errorf("inside 10 seconds, the workspaces out of date are %+v", stale)
	}
	c.set(func() {
		c.facts.Sessions["d-b"] = Fact{Card: &pagedata.Card{ID: "p1"}}
		c.facts.HeldUnreadable = true
	})
	c.stepWith("the harness", 4*time.Second)
	if stale := c.listEntry().StaleWorkspaces; len(stale) != 2 {
		t.Errorf("after 10 seconds, the workspaces out of date are %+v, want both", stale)
	}
	c.wantMark("with the folder hanging", "d-a", pagedata.MarkWaiting)
	c.wantMark("with the folder hanging", "d-b", pagedata.MarkWorking)
	c.until("the new card", func() bool {
		c.stepWith("the harness", Tick)
		return c.entry("d-b").Card != nil
	})
	if !c.listEntry().HeldUnreadable {
		t.Error("the list doesn't say that the held messages can't be read")
	}
	release()
	c.settle()
	c.step(time.Second, false)
	if stale := c.listEntry().StaleWorkspaces; len(stale) != 0 {
		t.Errorf("once the folder answered, the workspaces out of date are %+v", stale)
	}
}

// A slow record, or anything else a mark rests on, holds up no lookup and no
// commit.
func TestASlowRecordHoldsUpNothing(t *testing.T) {
	for _, slow := range []string{"the record", "the marker", "a last line", "a question's tags", "what bunki knows"} {
		t.Run(slow, func(t *testing.T) {
			c := newMarking(t, "/ws:a", "/ws:b")
			c.step(2*time.Second, false)
			gate, entered := make(chan struct{}), make(chan struct{}, 100)
			wait := func() { entered <- struct{}{}; <-gate }
			switch st, was := c.Status, *c.Status; slow {
			case "the record":
				look := c.look
				c.look = func(path string) (fs.FileInfo, error) {
					if filepath.Base(path) == "1.json" {
						wait()
					}
					return look(path)
				}
			case "the marker":
				st.Mark = func(ts []tasks.Task, recs marks.Records, now time.Time) []marks.Marked {
					wait()
					return was.Mark(ts, recs, now)
				}
			case "a last line":
				st.LastLine = func(t tasks.Task) (transcript.LineKind, error) { wait(); return was.LastLine(t) }
			case "a question's tags":
				st.DialogTags = func(t tasks.Task) ([]string, error) { wait(); return was.DialogTags(t) }
			case "what bunki knows":
				st.Own = func(ts []tasks.Task, read []marks.Mark) Own { wait(); return was.Own(ts, read) }
			}
			c.says(1, "s-a", idleRecord)
			c.says(2, "s-b", questionRecord)
			c.writes("s-b", "{}\n")
			c.tick()
			<-entered
			c.niwa.set(func() { c.niwa.result = listed("/ws:a", "/ws:b", "/ws:c") })
			looked := make(chan Found, 1)
			go func() { _, found := c.BySession(context.Background(), "s-c"); looked <- found }()
			c.until("a listing and its commit", func() bool {
				c.step(Tick, true)
				_, ok := c.store.Get(store.SessionKey("d-c"))
				return ok
			})
			if <-looked != Listed {
				t.Error("the lookup didn't find the new session")
			}
			close(gate)
			c.settle()
			c.step(time.Second, false)
			c.wantMark("once it answered", "d-b", pagedata.MarkWaiting)
		})
	}
}

// Every call for one look carries the look's own time, which has the machine's
// clock. Marks that don't fit what bunki holds are worked out again.
func TestOneLookHasOneTime(t *testing.T) {
	c := newMarking(t, "/ws:a")
	var mu sync.Mutex
	var ats []time.Time
	mark := c.Status.Mark
	c.Status.Mark = func(ts []tasks.Task, recs marks.Records, now time.Time) []marks.Marked {
		mu.Lock()
		defer mu.Unlock()
		ats = append(ats, recs.At)
		return mark(ts, recs, now)
	}
	c.step(2*time.Second, false)
	calls := func() []time.Time {
		t.Helper()
		mu.Lock()
		ats = nil
		mu.Unlock()
		c.tick()
		c.settle()
		at := c.now()
		c.jump(Tick)
		c.step(time.Second-Tick, false)
		mu.Lock()
		defer mu.Unlock()
		for _, a := range ats {
			//nolint:revive,staticcheck // == tells whether both hold the machine's clock, which Equal doesn't
			if a != at {
				t.Errorf("a call for the look at %v has the time %v", at, a)
			}
		}
		return ats
	}
	if n := len(calls()); n != 2 {
		t.Errorf("a look marked the sessions %d times, want 2", n)
	}
	c.set(func() { c.facts.Changed = true })
	if n := len(calls()); n != 1+maxGathers {
		t.Errorf("with requests coming and going, a look marked the sessions %d times, want %d", n, 1+maxGathers)
	}
}

// A harness folder that can't be found out or read says nothing about a
// session: none is Not running, and every list is out of date.
func TestAHarnessFolderThatCantBeRead(t *testing.T) {
	for _, kind := range []string{"not found out", "not a folder", "not there"} {
		t.Run(kind, func(t *testing.T) {
			c := newMarking(t, "/one:a", "/two:b")
			sessions := filepath.Join(c.HarnessHome, "sessions")
			switch kind {
			case "not found out":
				// As a home folder that's missing would say it.
				src := transcript.Source{HomeErr: fmt.Errorf("no home folder: %w", fs.ErrNotExist)}
				c.Status.HomeErr, c.HarnessHome = src.HomeErr, ""
				c.Status.Mark = marks.New(src).MarkRecords
			default:
				if err := os.Remove(sessions); err != nil {
					t.Fatal(err)
				}
				if kind == "not a folder" {
					file(t, sessions, "", c.now())
				}
			}
			c.step(3*time.Second, false)
			mark, stale := pagedata.MarkUnknown, 2
			if kind == "not there" {
				// No process has written a record, which does say something.
				mark, stale = pagedata.MarkNotRunning, 0
			}
			c.wantMark("with the folder "+kind, "d-a", mark)
			if got := c.listEntry().StaleWorkspaces; len(got) != stale {
				t.Errorf("the workspaces out of date are %+v, want %d", got, stale)
			}
			if kind != "not a folder" {
				return
			}
			if err := os.Remove(sessions); err != nil {
				t.Fatal(err)
			}
			folder(t, sessions)
			c.says(1, "s-a", busyRecord)
			c.step(time.Second, false)
			c.wantMark("with the folder back", "d-a", pagedata.MarkWorking)
			if got := c.listEntry().StaleWorkspaces; len(got) != 0 {
				t.Errorf("with the folder back, the workspaces out of date are %+v", got)
			}
		})
	}
}

// A record that can't even be looked at isn't one that's gone: its session is
// Unknown and never Not running.
func TestARecordThatCantBeLookedAt(t *testing.T) {
	for _, fromTheStart := range []bool{true, false} {
		t.Run(fmt.Sprintf("from the start %v", fromTheStart), func(t *testing.T) {
			c := newMarking(t, "/ws:a")
			c.says(1, "s-a", busyRecord)
			look := c.look
			if !fromTheStart {
				c.step(3*time.Second, false)
			}
			c.look = func(path string) (fs.FileInfo, error) {
				if filepath.Base(path) == "1.json" {
					return nil, &fs.PathError{Op: "lstat", Path: path, Err: fs.ErrPermission}
				}
				return look(path)
			}
			if !fromTheStart {
				c.step(time.Second, false)
				c.wantMark("not looked at once", "d-a", pagedata.MarkWorking)
			}
			c.step(3*time.Second, false)
			c.wantMark("not looked at since", "d-a", pagedata.MarkUnknown)
			c.look = look
			c.step(time.Second, false)
			c.wantMark("looked at again", "d-a", pagedata.MarkWorking)
		})
	}
}

// A session that goes idle while a slow look is out counts as idle from then at
// the earliest, and not from when the look began.
func TestIdleDuringASlowLook(t *testing.T) {
	c := newMarking(t, "/ws:a")
	c.says(1, "s-a", busyRecord)
	c.step(3*time.Second, false)
	release := hangAt(c.clocked, c.HarnessHome)
	c.stepWith("the harness", 7*time.Second)
	c.says(1, "s-a", idleRecord)
	c.stepWith("the harness", 500*time.Millisecond)
	release()
	c.settle()
	c.wantMark("as the look comes back", "d-a", pagedata.MarkWorking)
	c.step(time.Second, false)
	c.wantMark("at the next look", "d-a", pagedata.MarkWorking)
	c.step(marks.IdleSettle, false)
	c.wantMark("once it settled", "d-a", pagedata.MarkYourTurn)
}

// An entry a listing writes again keeps its mark and what bunki knows of its
// session, with no look having come back since. One whose harness session is
// another by then loses them until the next look.
func TestAnEntryWrittenAgainKeepsItsStatus(t *testing.T) {
	c := newMarking(t, "/ws:a")
	c.says(1, "s-a", questionRecord)
	c.set(func() {
		c.facts.Sessions["d-a"] = Fact{MessageReason: "session-gone", MessageSentence: "It's gone."}
	})
	c.step(3*time.Second, false)
	// No look comes back from here on, and nothing is worked out anew.
	defer hangAt(c.clocked, c.HarnessHome)()
	c.gathering.Lock()
	defer c.gathering.Unlock()
	for _, s := range []struct{ name, session, mark, reason string }{
		{"renamed", "s-a", pagedata.MarkWaiting, "session-gone"},
		{"renamed again", "s-other", pagedata.MarkUnknown, ""},
	} {
		c.niwa.set(func() {
			res := listed("/ws:a")
			res.Sessions[0].CurrentName, res.Sessions[0].SessionID = s.name, s.session
			c.niwa.result = res
		})
		c.Loop.mu.Lock()
		c.list.signed = true
		c.Loop.mu.Unlock()
		c.until("the new name", func() bool {
			c.step(Tick, true)
			return c.entry("d-a").CurrentName == s.name
		})
		if e := c.entry("d-a"); e.Mark != s.mark || e.MessageReason != s.reason || e.CanMessage != (s.reason == "") {
			t.Errorf("%s: marked %q, can be messaged: %v (%q)", s.name, e.Mark, e.CanMessage, e.MessageReason)
		}
	}
}

// A record caught half written stands as it was for one look. One that stays
// so makes its session Unknown.
func TestATornRecordStandsForOneLook(t *testing.T) {
	c := newMarking(t, "/ws:a")
	c.says(1, "s-a", questionRecord)
	c.step(3*time.Second, false)
	path := filepath.Join(c.HarnessHome, "sessions", "1.json")
	file(t, path, `{"sessionId":"s-a","sta`, c.now())
	c.step(time.Second, false)
	c.wantMark("half written at one look", "d-a", pagedata.MarkWaiting)
	c.says(1, "s-a", busyRecord)
	c.step(time.Second, false)
	c.wantMark("whole again", "d-a", pagedata.MarkWorking)
	file(t, path, `{"sessionId":"s-a","sta`, c.now())
	c.step(2*time.Second, false)
	c.wantMark("half written at two looks", "d-a", pagedata.MarkUnknown)
}

// A record written twice in one instant, at the same size, is seen to change.
func TestARecordWrittenTwiceInOneInstant(t *testing.T) {
	c := newMarking(t, "/ws:a")
	c.says(1, "s-a", busyRecord)
	at := c.now()
	c.step(time.Second, false)
	path := filepath.Join(c.HarnessHome, "sessions", "1.json")
	f, err := os.OpenFile(path, os.O_WRONLY, 0) // The same file, so nothing but its text differs.
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"sessionId":"s-a","status":"what"}`); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	age(t, path, at)
	c.step(time.Second, false)
	c.wantMark("after the second write", "d-a", pagedata.MarkUnknown)
}

// The tags of a standing question are read once, and again when its session's
// transcript has changed.
func TestQuestionTagsAreReadOnce(t *testing.T) {
	c := newMarking(t, "/ws:a")
	asks := func(need string) {
		c.writes("s-a", `{"type":"assistant","sessionId":"s-a","message":{"content":[{"type":"tool_use","name":"AskUserQuestion","input":{"questions":[{"question":"Ship it? [need `+need+`]","header":"Ship","options":[]}]}}]}}`+"\n")
	}
	reads := 0
	tags := c.Status.DialogTags
	c.Status.DialogTags = func(t tasks.Task) ([]string, error) { reads++; return tags(t) }
	c.says(1, "s-a", questionRecord)
	for i, need := range []string{"one/000000000001", "three/000000000002"} {
		asks(need)
		c.step(10*time.Second, false)
		if got := c.entry("d-a").DialogNeeds; !slices.Equal(got, []string{need}) {
			t.Errorf("the entry's needs are %q, want %q", got, need)
		}
		if reads != i+1 {
			t.Errorf("the transcript was read %d times, want %d", reads, i+1)
		}
	}
}
