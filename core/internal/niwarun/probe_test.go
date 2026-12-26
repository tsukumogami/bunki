package niwarun

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// versionsTest is a Versions over real files whose probe is a function that
// counts its runs, and whose clock moves only when the test moves it.
type versionsTest struct {
	*Versions
	testMu   sync.Mutex
	runs     int
	answer   Version
	clock    time.Time
	inFlight int
	most     int
	// during, when set, runs inside each probe.
	during func()
}

func newVersionsTest(t *testing.T, answer Version, dirs ...string) *versionsTest {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	v := &versionsTest{Versions: NewVersions(ctx, Runner{SearchPath: dirs}), answer: answer, clock: time.Unix(1_800_000_000, 0)}
	v.now = func() time.Time {
		v.testMu.Lock()
		defer v.testMu.Unlock()
		return v.clock
	}
	v.probe = func(context.Context) Version {
		v.testMu.Lock()
		v.runs++
		v.inFlight++
		v.most = max(v.most, v.inFlight)
		answer, during := v.answer, v.during
		v.testMu.Unlock()
		if during != nil {
			during()
		}
		v.testMu.Lock()
		v.inFlight--
		v.testMu.Unlock()
		return answer
	}
	return v
}

func (v *versionsTest) pass(d time.Duration) {
	v.testMu.Lock()
	defer v.testMu.Unlock()
	v.clock = v.clock.Add(d)
}

// want reads once and checks the answer and how many probes have run.
func (v *versionsTest) want(t *testing.T, what string, version Version, runs int) {
	t.Helper()
	got := v.Read()
	v.testMu.Lock()
	defer v.testMu.Unlock()
	if got != version || v.runs != runs {
		t.Fatalf("%s: read %s after %d probes, want %s after %d", what, got, v.runs, version, runs)
	}
}

// putNiwa writes an executable niwa into dir with body and a set time.
func putNiwa(t *testing.T, dir, body string, at time.Time) string {
	t.Helper()
	path := filepath.Join(dir, "niwa")
	next := path + ".next"
	if err := os.WriteFile(next, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(next, at, at); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, path); err != nil {
		t.Fatal(err)
	}
	return path
}

var installed = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

func TestReadRunsNothingWhileNiwaIsReady(t *testing.T) {
	dir := t.TempDir()
	putNiwa(t, dir, "one", installed)
	v := newVersionsTest(t, VersionReady, dir)
	for range 20 {
		v.want(t, "ready", VersionReady, 1)
		v.pass(time.Minute)
	}
}

func TestReadSeesAChangedFile(t *testing.T) {
	for _, c := range []struct {
		what   string
		change func(t *testing.T, first, second string)
	}{
		{"replaced by a file with an older time", func(t *testing.T, _, second string) {
			putNiwa(t, second, "two", installed.Add(-24*time.Hour))
		}},
		{"replaced by a file with the same size and time", func(t *testing.T, _, second string) {
			putNiwa(t, second, "one", installed)
		}},
		{"written over in place", func(t *testing.T, _, second string) {
			path := filepath.Join(second, "niwa")
			if err := os.WriteFile(path, []byte("longer"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(path, installed, installed); err != nil {
				t.Fatal(err)
			}
		}},
		{"written over in place with the same size and an older time", func(t *testing.T, _, second string) {
			path := filepath.Join(second, "niwa")
			if err := os.WriteFile(path, []byte("two"), 0o700); err != nil {
				t.Fatal(err)
			}
			older := installed.Add(-24 * time.Hour)
			if err := os.Chtimes(path, older, older); err != nil {
				t.Fatal(err)
			}
		}},
		{"another niwa earlier on the search path", func(t *testing.T, first, _ string) {
			putNiwa(t, first, "two", installed)
		}},
	} {
		t.Run(c.what, func(t *testing.T) {
			first, second := t.TempDir(), t.TempDir()
			putNiwa(t, second, "one", installed)
			v := newVersionsTest(t, VersionReady, first, second)
			v.want(t, "at start", VersionReady, 1)
			v.pass(ProbeGap)
			c.change(t, first, second)
			v.answer = VersionTooOld
			v.want(t, "after the change", VersionTooOld, 2)
		})
	}
}

// A package manager may switch versions by repointing a link: the link's own
// path stays, and what it leads to changes.
func TestReadSeesARepointedLink(t *testing.T) {
	dir, one, two := t.TempDir(), t.TempDir(), t.TempDir()
	putNiwa(t, one, "same", installed)
	putNiwa(t, two, "same", installed)
	link := filepath.Join(dir, "niwa")
	if err := os.Symlink(filepath.Join(one, "niwa"), link); err != nil {
		t.Fatal(err)
	}
	v := newVersionsTest(t, VersionReady, dir)
	v.want(t, "at start", VersionReady, 1)
	v.pass(ProbeGap)
	v.want(t, "the same target", VersionReady, 1)
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(two, "niwa"), link); err != nil {
		t.Fatal(err)
	}
	v.answer = VersionTooOld
	v.want(t, "the other target", VersionTooOld, 2)
}

func TestReadSeesARemovedNiwaAtOnce(t *testing.T) {
	dir := t.TempDir()
	path := putNiwa(t, dir, "one", installed)
	v := newVersionsTest(t, VersionReady, dir)
	v.want(t, "at start", VersionReady, 1)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	v.want(t, "removed", VersionMissing, 1)
	v.pass(ProbeGap)
	v.want(t, "still removed", VersionMissing, 1)
	putNiwa(t, dir, "one", installed)
	v.want(t, "back", VersionReady, 2)
}

// The reading belongs to the file it was taken from: one replaced while its
// probe runs is probed again at the next read.
func TestReadTakesAgainAReadingOfAReplacedFile(t *testing.T) {
	dir := t.TempDir()
	putNiwa(t, dir, "one", installed)
	v := newVersionsTest(t, VersionReady, dir)
	v.during = func() { putNiwa(t, dir, "two", installed.Add(time.Hour)) }
	v.want(t, "the first file", VersionReady, 1)
	v.during, v.answer = nil, VersionTooOld
	v.pass(ProbeGap)
	v.want(t, "the second file", VersionTooOld, 2)
	v.pass(ProbeGap)
	v.answer = VersionReady
	v.want(t, "the second file again", VersionReady, 3)
	v.pass(ProbeGap)
	v.want(t, "settled", VersionReady, 3)
}

func TestReadKeepsTheLeastTimeBetweenProbes(t *testing.T) {
	dir := t.TempDir()
	putNiwa(t, dir, "one", installed)
	v := newVersionsTest(t, VersionTooOld, dir)
	v.want(t, "at start", VersionTooOld, 1)
	v.answer = VersionReady
	// A second ask inside the time gets the last answer, a changed file
	// included.
	v.pass(ProbeGap - time.Millisecond)
	v.want(t, "too soon", VersionTooOld, 1)
	putNiwa(t, dir, "two", installed)
	v.want(t, "too soon, another file", VersionTooOld, 1)
	v.pass(time.Millisecond)
	v.want(t, "in time", VersionReady, 2)
}

// A niwa that hangs costs an ask the probe's time limit once, then answers
// at once for three times as long, unless its file changes.
func TestReadRestsAfterASlowProbe(t *testing.T) {
	dir := t.TempDir()
	putNiwa(t, dir, "one", installed)
	v := newVersionsTest(t, VersionUnread, dir)
	v.during = func() { v.pass(ProbeTimeout) }
	v.want(t, "hanging", VersionUnread, 1)
	v.pass(3*ProbeTimeout - time.Millisecond)
	v.want(t, "resting", VersionUnread, 1)
	v.pass(time.Millisecond)
	v.want(t, "rested", VersionUnread, 2)
	v.pass(ProbeGap)
	v.during, v.answer = nil, VersionReady
	v.want(t, "resting again", VersionUnread, 2)
	putNiwa(t, dir, "two", installed)
	v.want(t, "another file", VersionReady, 3)
}

func TestDoubtHasTheNextReadProbe(t *testing.T) {
	dir := t.TempDir()
	putNiwa(t, dir, "one", installed)
	v := newVersionsTest(t, VersionReady, dir)
	v.want(t, "at start", VersionReady, 1)
	v.pass(ProbeGap)
	v.answer = VersionTooOld
	v.Doubt()
	v.want(t, "in doubt", VersionTooOld, 2)
	v.pass(ProbeGap)
	v.answer = VersionReady
	v.want(t, "not ready", VersionReady, 3)
	v.pass(ProbeGap)
	v.want(t, "the doubt is settled", VersionReady, 3)
}

// Many asks at once share one probe, and each gets its answer.
func TestReadsShareOneProbe(t *testing.T) {
	dir := t.TempDir()
	putNiwa(t, dir, "one", installed)
	v := newVersionsTest(t, VersionReady, dir)
	entered, release := make(chan struct{}), make(chan struct{})
	v.during = func() {
		close(entered)
		<-release
	}
	const asks = 20
	got := make(chan Version, asks)
	for range asks {
		go func() { got <- v.Read() }()
	}
	<-entered
	select {
	case answer := <-got:
		t.Fatalf("an ask got %s before the probe ended", answer)
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	for range asks {
		if answer := <-got; answer != VersionReady {
			t.Fatalf("an ask got %s, want ready", answer)
		}
	}
	if v.runs != 1 || v.most != 1 {
		t.Fatalf("%d probes ran, %d at once, want one", v.runs, v.most)
	}
}

// Ending the context ends a hanging niwa's probe and lets go whoever waits
// for it, and no probe starts afterwards.
func TestEndingTheContextEndsTheProbe(t *testing.T) {
	dir := t.TempDir()
	// The stand-in loops in the shell itself, so it starts no other program.
	started := filepath.Join(dir, "started")
	body := "#!/bin/sh\n: > '" + started + "'\nwhile :; do :; done\n"
	putNiwa(t, dir, body, installed)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	v := NewVersions(ctx, Runner{SearchPath: []string{dir}})
	got := make(chan Version, 1)
	go func() { got <- v.Read() }()
	for deadline := time.Now().Add(ProbeTimeout); ; time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the probe never started niwa")
		}
	}
	cancel()
	v.Wait()
	if answer := <-got; answer != VersionUnread {
		t.Fatalf("the cut-off probe read %s, want unread", answer)
	}
	// Long after, so the least time between probes isn't what holds it.
	v.now = func() time.Time { return time.Now().Add(time.Hour) }
	v.probe = func(context.Context) Version {
		t.Error("a probe started after the context ended")
		return VersionReady
	}
	if answer := v.Read(); answer != VersionUnread {
		t.Fatalf("a read after the end gave %s, want the last answer", answer)
	}
}

// A removal's reading is never an earlier one: not one taken a moment ago, in
// the time a Read answers from it, nor one whose probe began before the ask.
func TestReadFreshAnswersOnlyFromALaterProbe(t *testing.T) {
	dir := t.TempDir()
	putNiwa(t, dir, "one", installed)
	v := newVersionsTest(t, VersionReady, dir)
	v.want(t, "at start", VersionReady, 1)
	v.answer = VersionTooOld
	v.want(t, "a read just after", VersionReady, 1)
	if got := v.ReadFresh(); got != VersionTooOld || v.runs != 2 {
		t.Fatalf("just after a ready reading, ReadFresh gave %s after %d probes, want too-old after 2", got, v.runs)
	}
	v.answer = VersionReady
	if got := v.ReadFresh(); got != VersionReady || v.runs != 3 {
		t.Fatalf("with a new enough niwa back, ReadFresh gave %s after %d probes, want ready after 3", got, v.runs)
	}

	entered, release := make(chan struct{}), make(chan struct{})
	v.during = func() {
		close(entered)
		<-release
	}
	first := make(chan Version, 1)
	go func() { first <- v.ReadFresh() }()
	<-entered
	late := make(chan Version, 1)
	go func() { late <- v.ReadFresh() }()
	time.Sleep(20 * time.Millisecond)
	// The probe in flight has what it will answer; the next one finds niwa
	// too old.
	v.testMu.Lock()
	v.during, v.answer = nil, VersionTooOld
	v.testMu.Unlock()
	close(release)
	if got := <-late; got != VersionTooOld || v.runs != 5 {
		t.Fatalf("asked during a probe, ReadFresh gave %s after %d probes, want too-old from the next one, the fifth", got, v.runs)
	}
	<-first

	if err := os.Remove(filepath.Join(dir, "niwa")); err != nil {
		t.Fatal(err)
	}
	if got := v.ReadFresh(); got != VersionMissing || v.runs != 5 {
		t.Fatalf("with niwa gone, ReadFresh gave %s after %d probes, want missing and no probe more", got, v.runs)
	}
}

// Once bunki-core's context has ended, a removal's reading is unread: the last
// answer, ready though it was, isn't given, and no probe starts, neither for a
// call made then nor for one that was waiting for its turn.
func TestReadFreshAfterTheContextEnds(t *testing.T) {
	dir := t.TempDir()
	putNiwa(t, dir, "one", installed)
	v := newVersionsTest(t, VersionReady, dir)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	v.ctx = ctx
	v.want(t, "at start", VersionReady, 1)

	entered, release := make(chan struct{}), make(chan struct{})
	v.during = func() {
		close(entered)
		<-release
	}
	first := make(chan Version, 1)
	go func() { first <- v.ReadFresh() }()
	<-entered
	waiting := make(chan Version, 1)
	go func() { waiting <- v.ReadFresh() }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	close(release)
	<-first
	if got := <-waiting; got != VersionUnread || v.runs != 2 {
		t.Fatalf("waiting when the context ended, ReadFresh gave %s after %d probes, want unread after 2", got, v.runs)
	}
	if got := v.ReadFresh(); got != VersionUnread || v.runs != 2 {
		t.Fatalf("asked after the context ended, ReadFresh gave %s after %d probes, want unread and no probe more", got, v.runs)
	}
}

// A niwa replaced while its version is being read isn't the one the answer is
// about, so a removal's reading is taken again on the one that's there now.
func TestReadFreshAsksAgainWhenNiwaIsReplacedMeanwhile(t *testing.T) {
	dir := t.TempDir()
	putNiwa(t, dir, "one", installed)
	v := newVersionsTest(t, VersionReady, dir)
	entered, release := make(chan struct{}), make(chan struct{})
	v.during = func() {
		close(entered)
		<-release
	}
	fresh := make(chan Version, 1)
	go func() { fresh <- v.ReadFresh() }()
	<-entered
	putNiwa(t, dir, "an older one", installed.Add(-time.Hour))
	v.testMu.Lock()
	v.during, v.answer = nil, VersionTooOld
	v.testMu.Unlock()
	close(release)
	if got := <-fresh; got != VersionTooOld || v.runs != 2 {
		t.Fatalf("with niwa replaced during the probe, ReadFresh gave %s after %d probes, want too-old after 2", got, v.runs)
	}
}
