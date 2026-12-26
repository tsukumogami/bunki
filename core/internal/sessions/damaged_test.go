package sessions

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/hostlib"
)

// damagedWhy is what a session says when a line bunki had to skip may have
// moved it.
const damagedWhy = "this session's log is damaged, so bunki can't tell where it stood"

// spoil rewrites a session's log, as damage or another writer would, while no
// manager is open. change gets its lines, each with its newline.
func (w *world) spoil(id hostlib.SessionID, change func(lines [][]byte) [][]byte) {
	w.t.Helper()
	path := filepath.Join(w.path, logPath(id))
	data, err := os.ReadFile(path)
	if err != nil {
		w.t.Fatal(err)
	}
	lines := change(slices.Collect(bytes.Lines(data)))
	if err := os.WriteFile(path, bytes.Join(lines, nil), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// overLong is a line longer than bunki writes.
func overLong() []byte { return append(bytes.Repeat([]byte("x"), maxLine), '\n') }

// One over-long line costs only itself: what the good lines around it say is
// kept, and the session can be ended.
func TestAnOverLongLineAmongGoodOnes(t *testing.T) {
	w := newWorld(t)
	w.open()
	s := w.start()
	if err := w.m.Stop(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	stopped := only(t, w.m)
	w.kill()
	w.spoil(s.ID, func(lines [][]byte) [][]byte {
		return slices.Insert(lines, len(lines)-1, overLong())
	})

	m := w.open()
	got := only(t, m)
	if got.Why == WhyUnreadable {
		t.Fatal("the session reads as unreadable, though only one of its lines is")
	}
	wantState(t, got, Stopped, WhyStopped)
	if !got.Registered.Equal(stopped.Registered) || !got.LastAct.Equal(stopped.LastAct) {
		t.Errorf("read back %+v, want what the good lines say, %+v", got, stopped)
	}
	if err := m.End(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	wantState(t, only(t, w.restart()), Finished, "")
}

// With the line that said it ended damaged, a session isn't said to have
// stopped as the line before has it.
func TestADamagedEndedLine(t *testing.T) {
	w := newWorld(t)
	w.open()
	s := w.start()
	if err := w.m.End(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	w.kill()
	w.spoil(s.ID, func(lines [][]byte) [][]byte {
		last := lines[len(lines)-1]
		if !bytes.Contains(last, []byte(`"ended"`)) {
			t.Fatalf("the last line is %s", last)
		}
		last[0] = 0
		return lines
	})

	m := w.open()
	wantState(t, only(t, m), Stopped, damagedWhy)
	// Nothing was written that hides it from the next open.
	m = w.restart()
	wantState(t, only(t, m), Stopped, damagedWhy)
	if err := m.End(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	wantState(t, only(t, w.restart()), Finished, "")
}
