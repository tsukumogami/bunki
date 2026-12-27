package sessions

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/hostlib"
)

// lostID is a session only its log names.
const lostID = hostlib.SessionID("1f0c9a52-7b1e-4c3d-9a10-0123456789ab")

// preparedLine is a log's first line as the manager writes it, newline included.
// Its message holds what the fields of a log look like.
func preparedLine(t *testing.T) string {
	t.Helper()
	w := newWorld(t)
	m := w.open()
	s, err := m.Start(t.Context(), StartRequest{Workspace: "/work", Message: `a private "event":"ended"} {"event":"started"`})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(w.path, logPath(s.ID)))
	if err != nil {
		t.Fatal(err)
	}
	line, _, _ := strings.Cut(string(data), "\n")
	return line + "\n"
}

// put writes a log for lostID while no manager is open.
func (w *world) put(log string) (path string) {
	w.t.Helper()
	path = filepath.Join(w.path, logPath(lostID))
	if err := os.WriteFile(path, []byte(log), 0o600); err != nil {
		w.t.Fatal(err)
	}
	return path
}

// wantDropped checks that the open deleted lostID's log and said so, with the
// session's name and none of the log's text.
func (w *world) wantDropped(path string) {
	w.t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		w.t.Errorf("the log is still there: %v", err)
	}
	want := "bunki-core: session " + string(lostID) + ": its log is deleted; it doesn't say that the session was made\n"
	if got := w.own.String(); got != want {
		w.t.Errorf("logged %q, want %q", got, want)
	}
}

// A log that lost every line break keeps its session, where niwa can't say that
// there is one.
func TestALogWithoutItsLineBreaks(t *testing.T) {
	w := newWorld(t)
	w.unlisted()
	w.open()
	s := w.start()
	w.kill()
	w.spoil(s.ID, func(lines [][]byte) [][]byte {
		if len(lines) < 3 {
			t.Fatalf("the log holds only %q", lines)
		}
		for i := range lines {
			lines[i] = bytes.TrimSuffix(lines[i], []byte("\n"))
		}
		return lines
	})
	path := filepath.Join(w.path, logPath(s.ID))
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	m := w.open()
	if len(m.List()) == 0 {
		t.Fatalf("the session is gone from bunki, whose own log says %q", w.own.String())
	}
	wantState(t, only(t, m), Stopped, WhyDamaged)
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(after, before) {
		t.Errorf("the open changed the log (%v)", err)
	}
	if got, want := w.own.String(), "bunki-core: session "+string(s.ID)+": damaged lines skipped in its log: 1\n"; got != want {
		t.Errorf("logged %q, want %q", got, want)
	}
	// It's handled as any other that lost its folder's line: an end is allowed,
	// and a resume isn't.
	wantRefusal(t, m.Resume(t.Context(), s.ID), ReasonLogUnreadable)
	if err := m.End(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	wantState(t, only(t, w.restart()), Finished, "")
}

// Wherever a crash cuts the first line short, an open deletes the log and says
// so.
func TestEveryCutOfAFirstLine(t *testing.T) {
	line := strings.TrimSuffix(preparedLine(t), "\n")
	for n := 1; n < len(line); n++ {
		var r replayed
		r.add([]byte(line[:n]))
		if r.begun || r.skipped != 0 {
			t.Errorf("%q is taken for more than the start of a first line", line[:n])
		}
	}
	for _, log := range []string{"", line[:1], line[:len(line)/2], line[:len(line)-1]} {
		for _, listed := range []bool{true, false} {
			w := newWorld(t)
			if !listed {
				w.unlisted()
			}
			w.open()
			w.kill()
			path := w.put(log)
			if l := w.open().List(); len(l) != 0 {
				t.Errorf("%q, holds listed %t: listed %+v", log, listed, l)
			}
			w.wantDropped(path)
		}
	}
}

// A log with no line break that can't be the start of a first line is kept, and
// its session reads as damaged, or as having the process the log names.
func TestALogThatIsNoCutFirstLine(t *testing.T) {
	first := strings.TrimSuffix(preparedLine(t), "\n")
	const at = `{"time":"2026-01-02T03:04:05Z",`
	for _, c := range []struct{ name, log, why string }{
		{"two lines", first + at + `"event":"registered"}`, WhyDamaged},
		{"two lines, the second cut", first + at + `"eve`, WhyDamaged},
		{"two lines, a brace of it left", first + "{", WhyDamaged},
		{"another event, with a process", at + `"event":"started","pid":4242}`, WhyUnconfirmed},
		{"another event, cut", at + `"event":"star`, WhyDamaged},
		{"another field after the time, cut", at + `"pid":4242`, WhyDamaged},
		{"no object, cut", `"ti`, WhyDamaged},
		{"another field first, cut", `{"pid":4242,"event":"prep`, WhyDamaged},
		{"lines run together in an object", first[:len(first)-1] + `,"event":"started","pi`, WhyDamaged},
		{"bytes that say nothing", strings.TrimSuffix(badLine, "\n"), WhyDamaged},
		{"a first line's start, then NULs", first[:len(first)/2] + "\x00\x00\x00", WhyDamaged},
		{"spaces", "   ", WhyDamaged},
		{"an empty object", "{}", WhyDamaged},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.unlisted()
			w.open()
			w.kill()
			path := w.put(c.log)
			wantState(t, only(t, w.open()), Stopped, c.why)
			if got, err := os.ReadFile(path); err != nil || string(got) != c.log {
				t.Errorf("the log holds %q (%v)", got, err)
			}
			if got, want := w.own.String(), "bunki-core: session "+string(lostID)+": damaged lines skipped in its log: 1\n"; got != want {
				t.Errorf("logged %q, want %q", got, want)
			}
		})
	}
}

// A whole first line that lacks only its newline counts as written. The next
// line starts on one of its own, so both can be read.
func TestAFirstLineWithoutItsNewline(t *testing.T) {
	line := preparedLine(t)
	w := newWorld(t)
	w.unlisted()
	w.open()
	w.kill()
	path := w.put(strings.TrimSuffix(line, "\n"))

	m := w.open()
	if s := only(t, m); s.Why == WhyDamaged || s.State != Stopped {
		t.Errorf("read back %+v", s)
	}
	if err := m.End(t.Context(), lostID); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(data), "\n")
	if len(lines) < 3 || lines[0] != line {
		t.Fatalf("the log holds %q", lines)
	}
	for _, l := range lines[:len(lines)-1] {
		var e entry
		if err := json.Unmarshal([]byte(l), &e); err != nil {
			t.Errorf("%q can't be read: %v", l, err)
		}
	}
	wantState(t, only(t, w.restart()), Finished, "")
	if w.own.Len() != 0 {
		t.Errorf("logged %q", w.own.String())
	}

	// Where niwa lists holds, and none for it, the session was never made.
	w = newWorld(t)
	w.open()
	w.kill()
	path = w.put(strings.TrimSuffix(line, "\n"))
	if l := w.open().List(); len(l) != 0 {
		t.Errorf("listed %+v", l)
	}
	w.wantDropped(path)
}

// A log that can't be deleted isn't said to be.
func TestALogThatCantBeDeleted(t *testing.T) {
	w := newWorld(t)
	w.unlisted()
	w.open()
	w.kill()
	path := w.put("")
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if l := w.open().List(); len(l) != 0 {
		t.Errorf("listed %+v", l)
	}
	if _, err := os.Lstat(path); err != nil {
		t.Skipf("this user can delete from a folder that isn't writable: %v", err)
	}
	want := "bunki-core: session " + string(lostID) + ": its log couldn't be deleted for certain; it doesn't say that the session was made\n"
	if got := w.own.String(); got != want {
		t.Errorf("logged %q, want %q", got, want)
	}
}

// A log that names a removal and then a line cut short is kept by an open that
// can't list holds, and so is one whose only line is a removal without its newline.
// Neither session reads removed, so neither log can be dismissed.
func TestARemovalInALogWithACutLine(t *testing.T) {
	const at = `{"time":"2026-01-02T03:04:05Z",`
	const removed = at + `"event":"removed"}`
	for _, c := range []struct{ name, log, why string }{
		{"a line cut short after it", preparedLine(t) + at + `"event":"registered"}` + "\n" + removed + "\n" + at + `"event":"sta`, WhyAppEnded},
		{"no newline, and nothing else", removed, WhyDamaged},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.unlisted()
			w.open()
			w.kill()
			path := w.put(c.log)
			m := w.open()
			wantState(t, only(t, m), Stopped, c.why)
			wantRefusal(t, m.Dismiss(t.Context(), lostID), ReasonNotRemoved)
			if after, err := os.ReadFile(path); err != nil || !strings.HasPrefix(string(after), c.log) {
				t.Errorf("the log no longer starts with what it held: %q (%v)", after, err)
			}
		})
	}
}
