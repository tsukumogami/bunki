package sessions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// oldLimit is the longest log an earlier bunki read back.
const oldLimit = 8 << 20

// grow adds requests that ended to a session's log until it's past size bytes,
// with an act after them, as a long life does. It returns the requests, oldest
// first, and the time of the act.
func (w *world) grow(id hostlib.SessionID, size int) ([]permreq.Line, time.Time) {
	w.t.Helper()
	at := time.Now().UTC().Truncate(time.Second)
	var log bytes.Buffer
	add := func(e entry) {
		line, err := json.Marshal(e)
		if err != nil {
			w.t.Fatal(err)
		}
		log.Write(append(line, '\n'))
	}
	var lines []permreq.Line
	for log.Len() <= size {
		at = at.Add(time.Second)
		l := permreq.Line{ID: fmt.Sprintf("r%d", len(lines)), Tool: "Bash", Outcome: "refused", Reason: "not_open", At: at}
		lines = append(lines, l)
		add(entry{Time: l.At, Event: eventRequest, Request: l.ID, Tool: l.Tool, Outcome: l.Outcome, Reason: l.Reason})
	}
	at = at.Add(time.Second)
	add(entry{Time: at, Event: eventActed, Act: "interrupt"})

	f, err := os.OpenFile(filepath.Join(w.path, logPath(id)), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		w.t.Fatal(err)
	}
	_, err = f.Write(log.Bytes())
	if err := errors.Join(err, f.Close()); err != nil {
		w.t.Fatal(err)
	}
	return lines, at
}

// readLog reads a session's log back while no manager is open.
func (w *world) readLog(id hostlib.SessionID) replayed {
	w.t.Helper()
	d, err := appdata.Open(w.path)
	if err != nil {
		w.t.Fatal(err)
	}
	defer d.Close()
	r, err := readLog(d, id)
	if err != nil {
		w.t.Fatal(err)
	}
	return r
}

// long starts a session, lets its log grow past what an earlier bunki read
// back, and opens another manager on it. niwa lists no holds, so all it knows
// of the session is in the log.
func (w *world) long() Session {
	w.t.Helper()
	w.unlisted()
	w.open()
	s := w.start()
	w.kill()
	w.grow(s.ID, oldLimit)
	got := only(w.t, w.open())
	if got.Why == WhyUnreadable {
		w.t.Fatalf("past 8 MiB the log counts as unreadable: %+v", got)
	}
	return got
}

// However much a session's log has taken, an open reads back where the session
// stands, whether its first message went, and its latest ended requests.
func TestALongLogReadsBack(t *testing.T) {
	for _, c := range []struct {
		name   string
		set    func(*world) // before the start
		why    string
		unsure bool
		resent []string // what a resume sends
	}{
		{"sent", func(*world) {}, WhyAppEnded, false, nil},
		{"may have been sent", func(w *world) { w.procs.sendErr = errors.New("no") }, WhyStartFailed, true, nil},
		{"never sent", func(w *world) { w.lib.Fail("ConfirmHooks", errors.New("no")) }, WhyStartFailed, false, []string{"hello"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.unlisted()
			m := w.open()
			c.set(w)
			s, _ := m.Start(t.Context(), StartRequest{Workspace: "/work", Message: "hello"})
			w.procs.sendErr = nil
			w.lib.Fail("ConfirmHooks", nil)
			w.kill()
			lines, acted := w.grow(s.ID, oldLimit)
			if kept := len(w.readLog(s.ID).requests); kept != maxRequests {
				t.Errorf("%d requests kept, want %d", kept, maxRequests)
			}

			m = w.open()
			got := only(t, m)
			if got.Why == WhyUnreadable {
				t.Fatalf("past 8 MiB the log counts as unreadable: %+v", got)
			}
			wantState(t, got, Stopped, c.why)
			if got.DispatchID != s.DispatchID || got.Instance != s.Instance || !got.Registered.Equal(s.Registered) ||
				!got.LastAct.Equal(acted) || got.FirstMessageUnsure != c.unsure {
				t.Errorf("read back %+v, want what it was, %+v, last acted on at %s", got, s, acted)
			}
			// The conversation shows what it would with every line in hand.
			all := permreq.NewHosted(nil)
			all.Restore("s", "", lines)
			if got, want := w.requests.Lines(string(s.DispatchID)), all.Lines("s"); len(want) == 0 || !reflect.DeepEqual(got, want) {
				t.Errorf("%d ended requests read back, want the latest %d", len(got), len(want))
			}

			if err := m.Resume(t.Context(), s.ID); err != nil {
				t.Fatal(err)
			}
			if got := w.procs.latest().messages(); !slices.Equal(got, c.resent) {
				t.Errorf("the resume sent %q, want %q", got, c.resent)
			}
		})
	}
}

func TestASessionWithALongLogIsResumed(t *testing.T) {
	w := newWorld(t)
	s := w.long()
	if err := w.m.Resume(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	wantState(t, only(t, w.m), Running, "")
	if err := w.m.Stop(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	// What it did since is read back too.
	wantState(t, only(t, w.restart()), Stopped, WhyStopped)
}

func TestASessionWithALongLogIsEnded(t *testing.T) {
	w := newWorld(t)
	s := w.long()
	if err := w.m.End(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	wantState(t, only(t, w.restart()), Finished, "")
}

// A long log whose last line a crash cut short reads back without that line, and
// its session can be ended.
func TestALongLogCutShortIsEnded(t *testing.T) {
	w := newWorld(t)
	w.unlisted()
	w.open()
	s := w.start()
	w.kill()
	_, acted := w.grow(s.ID, oldLimit)
	f, err := os.OpenFile(filepath.Join(w.path, logPath(s.ID)), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString(`{"time":"2026-01-02T03:04:05Z","event":"en`)
	if err := errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}

	m := w.open()
	got := only(t, m)
	wantState(t, got, Stopped, WhyAppEnded)
	if !got.LastAct.Equal(acted) {
		t.Errorf("last acted on at %s, want %s", got.LastAct, acted)
	}
	if err := m.End(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	wantState(t, only(t, w.restart()), Finished, "")
}

// A log with a line longer than bunki writes, or one bunki may not read, can't
// be read, whatever its other lines say, and the session can't be ended.
func TestALogThatCantBeRead(t *testing.T) {
	for name, spoil := range map[string]func(string) error{
		"damaged": func(path string) error {
			f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
			if err != nil {
				return err
			}
			_, err = f.Write(append(make([]byte, maxLine), "\n{}\n"...))
			return errors.Join(err, f.Close())
		},
		"no permission": func(path string) error { return os.Chmod(path, 0) },
	} {
		t.Run(name, func(t *testing.T) {
			if name == "no permission" && os.Getuid() == 0 {
				t.Skip("root reads every file")
			}
			w := newWorld(t)
			w.open()
			s := w.start()
			w.kill()
			w.grow(s.ID, 0)
			if err := spoil(filepath.Join(w.path, logPath(s.ID))); err != nil {
				t.Fatal(err)
			}
			m := w.open()
			wantState(t, only(t, m), Stopped, WhyUnreadable)
			wantRefusal(t, m.End(t.Context(), s.ID), ReasonLogUnreadable)
			if got := w.ended(s); len(got) != 0 {
				t.Errorf("requests were read back: %q", got)
			}
		})
	}
}

// A first message whose line couldn't be read back is refused before niwa is
// asked for the session. One that just fits is read back.
func TestAFirstMessageTooLongToLog(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	message := strings.Repeat("x", maxLine)
	if _, err := m.Start(t.Context(), StartRequest{Workspace: "/work", Message: message}); err == nil {
		t.Fatal("it started")
	}
	if names, err := w.dir.List(logDir); err != nil || len(names) != 0 || len(m.List()) != 0 {
		t.Errorf("left the logs %q, %v, and %d sessions", names, err, len(m.List()))
	}
	if slices.Contains(w.lib.Calls(), "Register") {
		t.Error("niwa was asked to register it")
	}

	w.procs.startErr = errors.New("no process") // so the message stays to be sent
	message = message[:maxLine-1<<10]
	s, err := m.Start(t.Context(), StartRequest{Workspace: "/work", Message: message})
	if err == nil {
		t.Fatal("the start didn't fail")
	}
	w.procs.startErr = nil
	m = w.restart()
	if err := m.Resume(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	if got := w.procs.latest().messages(); !slices.Equal(got, []string{message}) {
		t.Errorf("the resume sent %d messages, want the first one whole", len(got))
	}
}

// The longest line that is written is read back, and one a byte longer isn't
// written.
func TestTheLongestLine(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	s, err := m.find(w.start().ID)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Truncate(time.Second)
	short, err := json.Marshal(entry{Time: at, Event: eventActed, Act: "x"})
	if err != nil {
		t.Fatal(err)
	}
	longest := entry{Time: at, Event: eventActed, Act: strings.Repeat("x", maxLine-len(short))}
	longer := longest
	longer.Act += "x"
	if err := m.record(s, longer); err == nil {
		t.Error("a line longer than bunki reads back was written")
	}
	if err := m.record(s, longest); err != nil {
		t.Fatal(err)
	}
	got := only(t, w.restart())
	if got.Why == WhyUnreadable || !got.LastAct.Equal(at) {
		t.Errorf("read back %+v, want it last acted on at %s", got, at)
	}
}

// replay reads back a log held in memory.
func replay(data []byte) (history, []permreq.Line) {
	var r replayed
	for line := range bytes.Lines(data) {
		r.add(line)
	}
	return r.history, r.requests
}
