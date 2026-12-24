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
	"testing"
	"time"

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
			all.Restore("s", lines)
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
