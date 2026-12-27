package sessions

import (
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/hostlib"
)

// The line of a request the person answered that is stuck, or can't be written
// at all, costs neither the click nor the conversation anything. bunki-core's own
// log then names the session, and quotes nothing that was asked.
func TestALineThatIsNotWritten(t *testing.T) {
	const stuck, failed = "how a request ended isn't in its log after", "how a request ended isn't in its log: "
	click := func(t *testing.T, stop func(*world, Session)) (*world, Session, asked) {
		w := newWorld(t)
		m := w.open()
		m.stuck = time.Millisecond
		s := w.start()
		a, id := w.request(s, ls)
		stop(w, s)
		if got := w.requests.ApplyAnswer(t.Context(), string(s.DispatchID), id, true, ""); got != "" {
			t.Errorf("the click gave %q", got)
		}
		w.wantEnded(s, "allowed")
		return w, s, a
	}
	says := func(t *testing.T, w *world, id hostlib.SessionID, what string) {
		t.Helper()
		eventually(t, "a line in bunki-core's own log", func() bool { return strings.Contains(w.own.String(), what) })
		if got := w.own.String(); !strings.Contains(got, "session "+string(id)+": ") || strings.Contains(got, "hunter2") {
			t.Errorf("bunki-core's own log says %q", got)
		}
	}
	t.Run("stuck", func(t *testing.T) {
		var held *session
		w, s, a := click(t, func(w *world, s Session) {
			w.m.mu.Lock()
			held = w.m.sessions[s.ID]
			w.m.mu.Unlock()
			held.mu.Lock() // whoever writes to the session's log holds it
		})
		says(t, w, s.ID, stuck)
		held.mu.Unlock()
		if got := a.get(t); !got.Allow || !got.ByPerson {
			t.Errorf("the session was told %+v", got)
		}
		w.wantLog(s.ID, "prepared", "registered", "starting", "started", "sending", "sent", eventRequest)
		if got := w.own.String(); strings.Contains(got, failed) {
			t.Errorf("bunki-core's own log says %q of a line that was written", got)
		}
	})
	t.Run("failed", func(t *testing.T) {
		w, s, a := click(t, func(w *world, _ Session) { w.dir.Close() })
		says(t, w, s.ID, failed)
		if got := a.get(t); !got.Allow || !got.ByPerson {
			t.Errorf("the session was told %+v", got)
		}
	})
}
