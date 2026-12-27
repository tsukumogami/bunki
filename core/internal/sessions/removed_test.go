package sessions

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// removeAndRelist starts a session, has niwa drop its hold until its log says
// removed, and lists the hold again. No manager is left open.
func (w *world) removeAndRelist() hostlib.SessionID {
	w.t.Helper()
	m := w.open()
	s := w.start()
	holds, err := w.lib.OwnHolds(w.t.Context(), m.copyID)
	if err != nil || len(holds) != 1 {
		w.t.Fatalf("holds = %+v, %v", holds, err)
	}
	w.lib.DropHold(s.ID)
	m.sweep()
	m.acts.Wait()
	wantState(w.t, only(w.t, m), Removed, "")
	w.kill()
	if log := w.log(s.ID); log[len(log)-1] != eventRemoved {
		w.t.Fatalf("the log ends with %q", log[len(log)-1])
	}
	holds[0].Live = nil
	w.lib.AddHold(m.copyID, holds[0])
	return s.ID
}

// A session that went on after its removed line doesn't read removed where niwa
// lists no holds, and can't be dismissed.
func TestASessionThatWentOnAfterItsRemoval(t *testing.T) {
	for _, c := range []struct {
		name  string
		act   func(*world, hostlib.SessionID) error
		state State
		why   string
	}{
		{"resumed", func(w *world, id hostlib.SessionID) error { return w.m.Resume(w.t.Context(), id) }, Stopped, WhyAppEnded},
		{"resumed and stopped", func(w *world, id hostlib.SessionID) error {
			return errors.Join(w.m.Resume(w.t.Context(), id), w.m.Stop(w.t.Context(), id))
		}, Stopped, WhyStopped},
		{"ended", func(w *world, id hostlib.SessionID) error { return w.m.End(w.t.Context(), id) }, Finished, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			id := w.removeAndRelist()
			w.open()
			if err := c.act(w, id); err != nil {
				t.Fatal(err)
			}
			w.kill()

			w.unlisted()
			m := w.open()
			if only(t, m).State == Removed {
				t.Fatal("the session shows as removed although it went on")
			}
			wantState(t, only(t, m), c.state, c.why)
			path := filepath.Join(w.path, logPath(id))
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			wantRefusal(t, m.Dismiss(t.Context(), id), ReasonNotRemoved)
			if after, err := os.ReadFile(path); err != nil || !bytes.Equal(after, before) {
				t.Errorf("the refused dismiss changed the log (%v)", err)
			}
			if c.state != Stopped {
				return
			}
			if err := m.Resume(t.Context(), id); err != nil {
				t.Errorf("the session can't be resumed: %v", err)
			}
		})
	}
}

// With nothing after its removed line a session still reads removed where niwa
// lists no holds, at every open, and a dismiss deletes its log.
func TestASessionWithNothingAfterItsRemoval(t *testing.T) {
	w := newWorld(t)
	id := w.removeAndRelist()
	w.unlisted()
	w.open()
	m := w.restart()
	wantState(t, only(t, m), Removed, "")
	if err := m.Dismiss(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(w.path, logPath(id))); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the log is still there: %v", err)
	}
}

// Every line after a removed one takes it back, one that can't be read or was
// cut short included, but for another removed one.
func TestWhatTakesARemovalBack(t *testing.T) {
	line := func(event string) string { return `{"time":"2026-01-02T03:04:05Z","event":"` + event + `"}` + "\n" }
	const removed = `{"time":"2026-01-02T03:04:05Z","event":"removed"}` + "\n"
	for _, c := range []struct {
		name, after string
		removed     bool
	}{
		{"nothing", "", true},
		{"another removal", removed, true},
		{"a resume and another removal", line("acted") + line("starting") + line("resumed") + removed, true},
		{"an act", line("acted"), false},
		{"a process starting", line("starting"), false},
		{"a resume", line("acted") + line("starting") + line("resumed"), false},
		{"a stop", line("stopped"), false},
		{"an end", line("ended"), false},
		{"a request", line("request"), false},
		{"a line that can't be read", badLine, false},
		{"an over-long line", string(overLong()), false},
		{"a line cut short", `{"time":"2026-01-02T03:04:05Z","event":"sta`, false},
	} {
		for _, before := range []string{"started", "ended"} {
			t.Run(c.name+", "+before, func(t *testing.T) {
				w := newWorld(t)
				w.open()
				w.kill()
				id := hostlib.SessionID("1f0c9a52-7b1e-4c3d-9a10-0123456789ab")
				log := line("prepared") + line("registered") + line("starting") + line(before) + removed + c.after
				if err := os.WriteFile(filepath.Join(w.path, logPath(id)), []byte(log), 0o600); err != nil {
					t.Fatal(err)
				}
				if got := w.readLog(id).history.removed; got != c.removed {
					t.Errorf("removed = %t, want %t", got, c.removed)
				}
			})
		}
	}
}

// A removed session's log takes no further line, a request that ends late
// included. An open relies on it: it takes any line after a removed one as proof
// that niwa listed the hold again.
func TestARemovedSessionsLogTakesNoLine(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	id := w.start().ID
	w.lib.DropHold(id)
	m.sweep()
	m.acts.Wait()
	wantState(t, only(t, m), Removed, "")
	before := w.log(id)
	if before[len(before)-1] != eventRemoved {
		t.Fatalf("the log ends with %q", before[len(before)-1])
	}

	s := m.sessions[id]
	m.ended(s, permreq.Line{ID: "late", Tool: "Bash", Outcome: "refused", At: time.Now()})
	m.acted(s, "stop")
	for _, event := range []string{eventStarting, eventStopped, eventEnded, eventRemoved} {
		if err := m.record(s, entry{Event: event}); err != nil {
			t.Error(err)
		}
	}
	if after := w.log(id); !slices.Equal(after, before) {
		t.Errorf("the log went on: %q", after[len(before):])
	}
}
