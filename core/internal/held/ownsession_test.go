package held

import (
	"context"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// A message held for a session bunki runs itself comes back on the loop's next
// pass, whatever the session's mark: niwa isn't run, and the session's mark isn't
// even worked out.
func TestDelivererHandsBackAnOwnSessionsMessage(t *testing.T) {
	d, _ := openDir(t)
	c := &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	s := newStore(t, d, c)
	if _, err := s.Hold(task1, "heron"); err != nil {
		t.Fatal(err)
	}
	r := &retasker{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
	own, marked := false, 0
	dl := &Deliverer{
		Store: s, Niwa: r, now: c.now,
		Tasks:      func(context.Context) ([]tasks.Task, bool) { return nil, true },
		Mark:       func(tasks.Task) string { marked++; return pagedata.MarkWaiting },
		RunsItself: func(id string) bool { return own && id == "d1" },
	}
	dl.tick(context.Background())
	if got := s.All()["d1"]; got.State != pagedata.HeldWaiting || marked != 1 {
		t.Fatalf("another's session: %+v, marked %d times", got, marked)
	}
	own = true
	dl.tick(context.Background())
	dl.wg.Wait()
	if got := s.All()["d1"]; got.State != pagedata.HeldReturned || got.Reason != "own-session" || got.Text != "heron" {
		t.Errorf("held message = %+v, want returned/own-session with its text", got)
	}
	if r.count() != 0 || marked != 1 {
		t.Errorf("niwa ran %d times and the session was marked %d times", r.count(), marked)
	}
}
