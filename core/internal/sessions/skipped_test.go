package sessions

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/hostlib"
)

// badLine is a line of a log that says nothing, with a word no other log may
// repeat.
const badLine = "\x00\x00private\n"

// afterLine puts line after the first line of the log that holds event.
func afterLine(t *testing.T, event, line string) func([][]byte) [][]byte {
	return func(lines [][]byte) [][]byte {
		i := slices.IndexFunc(lines, func(l []byte) bool { return bytes.Contains(l, []byte(`"event":"`+event+`"`)) })
		if i < 0 {
			t.Fatalf("no %s line in %q", event, lines)
		}
		return slices.Insert(lines, i+1, []byte(line))
	}
}

// blank replaces the first line of each of events with a bad one.
func blank(t *testing.T, events ...string) func([][]byte) [][]byte {
	return func(lines [][]byte) [][]byte {
		for _, event := range events {
			i := slices.IndexFunc(lines, func(l []byte) bool { return bytes.Contains(l, []byte(`"event":"`+event+`"`)) })
			if i < 0 {
				t.Fatalf("no %s line in %q", event, lines)
			}
			lines[i] = []byte(badLine)
		}
		return lines
	}
}

// A skipped line leaves where the session stands unknown until a later line
// settles it.
func TestWhatASkippedLineLeavesUnknown(t *testing.T) {
	line := func(event string) string { return `{"time":"2026-01-02T03:04:05Z","event":"` + event + `"}` + "\n" }
	first := `{"time":"2026-01-02T03:04:05Z","event":"prepared","instance":"/work","message":"hello"}` + "\n"
	sent := first + line("registered") + line("starting") + line("started") + line("sending") + line("sent")
	for _, c := range []struct {
		name, log string
		skipped   int
		damaged   bool
		unsure    bool
	}{
		{"none", sent, 0, false, false},
		{"the last", sent + badLine, 1, true, false},
		{"before an act", sent + badLine + line("acted"), 1, true, false},
		{"before a request", sent + badLine + line("request"), 1, true, false},
		{"before a stop", sent + badLine + line("stopped"), 1, false, false},
		{"before a stop that may have left a process", sent + badLine + `{"event":"stopped","unended":true}` + "\n", 1, true, false},
		{"before another process", sent + badLine + line("starting"), 1, false, false},
		{"before the end", sent + badLine + line("ended"), 1, false, false},
		{"after the end", sent + line("ended") + badLine, 1, false, false},
		{"before the removal", sent + badLine + line("removed"), 1, true, false},
		{"after the removal", sent + line("removed") + badLine, 1, true, false},
		{"after the removal, with the first message unsent", first + line("registered") + line("removed") + badLine, 1, true, true},
		{"two", sent + badLine + line("acted") + badLine, 2, true, false},
		{"an event bunki doesn't write", sent + line("endee"), 1, true, false},
		{"no event", sent + "{}\n", 1, true, false},
		{"too long", sent + string(overLong()), 1, true, false},
		{"too long and cut short", sent + strings.Repeat("x", maxLine), 1, true, false},
		{"cut short", sent + `{"time":"2026-01-02T03:04:05Z","event":"en`, 0, false, false},
		{"the first message's", first + line("registered") + line("starting") + line("started") + badLine + line("stopped"), 1, false, true},
		{"before the first message's", first + line("registered") + badLine + line("starting") + line("sending") + line("sent"), 1, false, false},
		{"the first", badLine + line("registered") + line("starting"), 1, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.open()
			w.kill()
			id := hostlib.SessionID("1f0c9a52-7b1e-4c3d-9a10-0123456789ab")
			if err := os.WriteFile(filepath.Join(w.path, logPath(id)), []byte(c.log), 0o600); err != nil {
				t.Fatal(err)
			}
			r := w.readLog(id)
			if r.skipped != c.skipped || r.history.damaged != c.damaged || r.history.unsure != c.unsure {
				t.Errorf("skipped %d, damaged %t, unsure %t; want %d, %t, %t", r.skipped, r.history.damaged, r.history.unsure, c.skipped, c.damaged, c.unsure)
			}
		})
	}
}

// bunki-core's own log says how many lines of which session's log were skipped,
// and nothing of what they held. The damaged log itself is left as it was.
func TestSkippedLinesAreLogged(t *testing.T) {
	w := newWorld(t)
	w.open()
	s := w.start()
	w.kill()
	w.spoil(s.ID, func(lines [][]byte) [][]byte { return append(lines, []byte(badLine), overLong()) })
	path := filepath.Join(w.path, logPath(s.ID))
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if w.own.Len() != 0 {
		t.Fatalf("bunki-core's log already holds %q", w.own.String())
	}
	m := w.open()
	if got, want := w.own.String(), "bunki-core: session "+string(s.ID)+": damaged lines skipped in its log: 2\n"; got != want {
		t.Errorf("logged %q, want %q", got, want)
	}
	wantState(t, only(t, m), Stopped, WhyDamaged)
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(after, before) {
		t.Errorf("the open changed the damaged log (%v)", err)
	}
}

// A last line cut short is what a crash leaves, not damage: nothing is said of
// it.
func TestALastLineCutShortIsntDamage(t *testing.T) {
	w := newWorld(t)
	w.open()
	s := w.start()
	w.kill()
	w.spoil(s.ID, func(lines [][]byte) [][]byte {
		return append(lines, []byte(`{"time":"2026-01-02T03:04:05Z","event":"en`))
	})
	wantState(t, only(t, w.open()), Stopped, WhyAppEnded)
	if w.own.Len() != 0 {
		t.Errorf("logged %q", w.own.String())
	}
}

// A crash in the middle of the started line leaves a process nobody named. The
// next line written ends the cut one, so from the second open on it's damage.
func TestAStartedLineCutShort(t *testing.T) {
	w := newWorld(t)
	w.unlisted()
	w.open()
	s := w.start()
	w.kill()
	w.spoil(s.ID, func(lines [][]byte) [][]byte { // prepared, registered, starting
		return append(lines[:3], []byte(`{"time":"2026-01-02T03:04:05Z","event":"sta`))
	})
	m := w.open()
	wantState(t, only(t, m), Stopped, WhyUnknown)
	// The first message waits for the started line to be whole, so none went.
	if only(t, m).FirstMessageUnsure {
		t.Error("a cut started line leaves it unsure whether the first message arrived")
	}
	wantRefusal(t, m.End(t.Context(), s.ID), ReasonProcessAlive)
	m = w.restart()
	wantState(t, only(t, m), Stopped, WhyDamaged)
	// By now the cut line is a skipped one, which may have been about it.
	if !only(t, m).FirstMessageUnsure {
		t.Error("a skipped line leaves it sure that the first message didn't go")
	}
	wantRefusal(t, m.Resume(t.Context(), s.ID), ReasonProcessAlive)
	if err := m.End(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	wantState(t, only(t, w.restart()), Finished, "")
}

// With the lines about the first message lost, a resume doesn't send it again.
func TestAFirstMessageWhoseLinesAreLost(t *testing.T) {
	w := newWorld(t)
	w.open()
	s := w.start()
	if err := w.m.Stop(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	w.kill()
	w.spoil(s.ID, blank(t, eventSending, eventSent))
	m := w.open()
	if got := only(t, m); !got.FirstMessageUnsure {
		t.Errorf("read back %+v, want it unsure the first message arrived", got)
	}
	if err := m.Resume(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	if got := w.procs.latest().messages(); len(got) != 0 {
		t.Errorf("the resume sent %q", got)
	}
}

// Where niwa lists no holds, a process only the lost line named may live. A
// resume is refused for it, but the session can be ended, even with its folder
// lost too.
func TestADamagedLogWithHoldsNotListed(t *testing.T) {
	for name, c := range map[string]struct {
		spoil  func(*testing.T) func([][]byte) [][]byte
		reason hostlib.Reason
	}{
		"the last line":    {func(t *testing.T) func([][]byte) [][]byte { return afterLine(t, eventSent, badLine) }, ReasonProcessAlive},
		"the folder's too": {func(t *testing.T) func([][]byte) [][]byte { return blank(t, eventPrepared, eventStarted, eventSent) }, ReasonLogUnreadable},
		"every line": {func(*testing.T) func([][]byte) [][]byte {
			return func([][]byte) [][]byte { return [][]byte{overLong()} }
		}, ReasonLogUnreadable},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.unlisted()
			w.open()
			s := w.start()
			w.kill()
			w.spoil(s.ID, func(lines [][]byte) [][]byte {
				return append(c.spoil(t)(lines), []byte(badLine))
			})
			m := w.open()
			wantState(t, only(t, m), Stopped, WhyDamaged)
			wantRefusal(t, m.Resume(t.Context(), s.ID), c.reason)
			if err := m.End(t.Context(), s.ID); err != nil {
				t.Fatal(err)
			}
			wantState(t, only(t, m), Finished, "")
			wantRefusal(t, m.End(t.Context(), s.ID), ReasonFinished)
			wantState(t, only(t, w.restart()), Finished, "")
		})
	}
}

// No open deletes a log with a skipped line, even after its last line says the
// session was removed.
func TestADamagedLogRemovedWhileOpen(t *testing.T) {
	w := newWorld(t)
	w.open()
	s := w.start()
	w.kill()
	w.spoil(s.ID, func(lines [][]byte) [][]byte { return append(lines[:1], []byte(badLine)) })
	m := w.open()
	wantState(t, only(t, m), Stopped, WhyDamaged)
	w.lib.DropHold(s.ID)
	m.sweep()
	m.acts.Wait()
	wantState(t, only(t, m), Removed, "")
	m = w.restart()
	wantState(t, only(t, m), Removed, "")
	if err := m.Dismiss(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	if got := m.List(); len(got) != 0 {
		t.Errorf("still listed: %+v", got)
	}
}

// A session logged as removed goes on when niwa lists its hold again, and so
// does what a damaged line means for it.
func TestADamagedLogWhoseHoldCameBack(t *testing.T) {
	for _, c := range []struct {
		name  string
		first bool // the resume sends the first message
		spoil []string
	}{
		{"the end", false, []string{eventEnded}},
		{"the first message's", true, []string{eventSending, eventSent}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.open()
			s := w.start()
			w.kill()
			if c.first {
				w.spoil(s.ID, func(lines [][]byte) [][]byte { return lines[:2] }) // prepared, registered
			}
			holds, err := w.lib.OwnHolds(t.Context(), w.m.copyID)
			if err != nil || len(holds) != 1 {
				t.Fatalf("holds = %+v, %v", holds, err)
			}
			m := w.open()
			w.lib.DropHold(s.ID)
			m.sweep()
			m.acts.Wait()
			w.kill()
			if r := w.readLog(s.ID); !r.history.removed {
				t.Fatal("the removal wasn't logged")
			}
			holds[0].Live = nil
			w.lib.AddHold(m.copyID, holds[0])
			m = w.open()
			if err := m.Resume(t.Context(), s.ID); err != nil {
				t.Fatal(err)
			}
			if !c.first {
				if err := m.End(t.Context(), s.ID); err != nil {
					t.Fatal(err)
				}
			}
			w.kill()
			w.spoil(s.ID, blank(t, c.spoil...))
			m = w.open()
			wantState(t, only(t, m), Stopped, WhyDamaged)
			if !c.first {
				return
			}
			if err := m.Resume(t.Context(), s.ID); err != nil {
				t.Fatal(err)
			}
			if got := w.procs.latest().messages(); len(got) != 0 {
				t.Errorf("the first message went again: %q", got)
			}
		})
	}
}

// With only the first line lost, the later ones settle where the session stands
// but nothing says where its folder is. It can still be ended.
func TestALogWithOnlyItsFolderLost(t *testing.T) {
	w := newWorld(t)
	w.unlisted()
	w.open()
	s := w.start()
	w.kill()
	w.spoil(s.ID, blank(t, eventPrepared))
	m := w.open()
	wantState(t, only(t, m), Stopped, WhyAppEnded)
	wantRefusal(t, m.Resume(t.Context(), s.ID), ReasonLogUnreadable)
	if err := m.End(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	wantState(t, only(t, w.restart()), Finished, "")
}

// A process the log does name, and that can't be confirmed gone, still keeps a
// damaged session from being ended.
func TestADamagedLogWithAnUnconfirmedProcess(t *testing.T) {
	w := newWorld(t)
	w.unlisted()
	w.open()
	s := w.start()
	w.kill()
	w.spoil(s.ID, afterLine(t, eventSent, badLine))
	w.procs.orphanErr = errors.New("can't tell")
	m := w.open()
	wantState(t, only(t, m), Stopped, WhyUnconfirmed)
	wantRefusal(t, m.End(t.Context(), s.ID), ReasonProcessAlive)
	w.procs.orphanErr = nil
	if err := m.End(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
}

// A session with a damaged log whose hold is gone reads removed, and its log
// goes when it's dismissed, never before.
func TestADamagedLogIsRemoved(t *testing.T) {
	for name, spoil := range map[string]func([][]byte) [][]byte{
		"with a process named": func(lines [][]byte) [][]byte { return append(lines, []byte(badLine)) },
		"with only the first line left": func(lines [][]byte) [][]byte {
			return append(lines[:1], []byte(badLine))
		},
		"with no line left": func([][]byte) [][]byte { return [][]byte{overLong()} },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.open()
			s := w.start()
			w.kill()
			w.lib.DropHold(s.ID)
			w.spoil(s.ID, spoil)
			m := w.open()
			wantState(t, only(t, m), Removed, "")
			path := filepath.Join(w.path, logPath(s.ID))
			if _, err := os.Lstat(path); err != nil {
				t.Fatalf("the log went before the session was dismissed: %v", err)
			}
			if err := m.Dismiss(t.Context(), s.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the log is still there: %v", err)
			}
		})
	}
}
