package marks

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// writeJob writes the harness's job state for a session under
// <home>/jobs/<dir>/state.json.
func (h *harness) writeJob(t *testing.T, dir, body string) {
	t.Helper()
	d := filepath.Join(h.home, "jobs", dir)
	if err := os.MkdirAll(d, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "state.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// shown names a mark the way the window shows it, so a failure reads in the
// window's words.
func shown(mark string) string {
	switch mark {
	case pagedata.MarkYourTurn:
		return "Your turn"
	case pagedata.MarkWorking:
		return "Working"
	}
	return mark
}

const (
	idleID    = "1f2e3d4c-0000-4000-8000-000000000001"
	idleShort = "1f2e3d4c"
)

// settled is a harness holding one idle process of idleID that has been idle
// past IdleSettle, with a transcript whose last line ended the turn: every
// signal the process record and the transcript give says Your turn.
func settled(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	since := h.clock.t.Add(-time.Minute).UnixMilli()
	h.write(t, "901.json", `{"sessionId":"`+idleID+`","status":"idle","statusUpdatedAt":`+strconv.FormatInt(since, 10)+`}`)
	h.lines[idleID] = turnEnd
	return h
}

func idleTask(short string) tasks.Task {
	tk := task(idleID, "yes")
	tk.Session.ShortID = short
	return tk
}

// TestIdleHarnessWorkingNiwa is issue 180: the harness's process record reads
// idle while the session still has work in flight that niwa counts as
// working (a subagent or a background task). The window must show Working,
// not Your turn.
func TestIdleHarnessWorkingNiwa(t *testing.T) {
	for _, c := range []struct {
		name, short, job string
	}{
		{"subagent in flight", idleShort, `{"sessionId":"` + idleID + `","state":"working","tempo":"idle","inFlight":{"tasks":1,"queued":0,"kinds":["local_agent"]}}`},
		{"background shell beside a self-wake", idleShort, `{"sessionId":"` + idleID + `","state":"working","tempo":"idle","inFlight":{"tasks":2,"queued":0,"kinds":["session_cron","local_bash"]}}`},
		{"tasks with no kinds listed", idleShort, `{"sessionId":"` + idleID + `","state":"done","tempo":"idle","inFlight":{"tasks":1,"queued":0}}`},
		{"tempo active, nothing listed in flight", idleShort, `{"sessionId":"` + idleID + `","state":"working","tempo":"active"}`},
		{"no short id from niwa", "", `{"sessionId":"` + idleID + `","state":"working","tempo":"idle","inFlight":{"tasks":1,"kinds":["local_agent"]}}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := settled(t)
			h.writeJob(t, idleShort, c.job)
			got := h.marker().Marks([]tasks.Task{idleTask(c.short)})
			if got[0] != pagedata.MarkWorking {
				t.Fatalf("a session the harness reads idle while niwa counts it working shows %q, want %q", shown(got[0]), shown(pagedata.MarkWorking))
			}
		})
	}
}

// TestIdleHarnessPlainYourTurn pins the cases that stay Your turn: a job
// state that reads working only because of the last message's wording, with
// nothing in flight (niwa#1136), an armed self-wake and nothing else, a
// session blocked on a person, and a job state that can't be read or isn't
// this session's.
func TestIdleHarnessPlainYourTurn(t *testing.T) {
	for _, c := range []struct {
		name, job string
	}{
		{"no job state", ""},
		{"turn over", `{"sessionId":"` + idleID + `","state":"done","tempo":"idle","inFlight":{"tasks":0,"queued":0,"kinds":[]}}`},
		{"sticky working, nothing in flight", `{"sessionId":"` + idleID + `","state":"working","tempo":"idle","inFlight":{"tasks":0,"queued":0,"kinds":[]}}`},
		{"sticky working, no inFlight at all", `{"sessionId":"` + idleID + `","state":"working","tempo":"idle"}`},
		{"armed self-wakes only", `{"sessionId":"` + idleID + `","state":"working","tempo":"idle","inFlight":{"tasks":2,"queued":0,"kinds":["session_cron"]}}`},
		{"blocked on a person", `{"sessionId":"` + idleID + `","state":"blocked","tempo":"blocked","inFlight":{"tasks":1,"kinds":["local_bash"]}}`},
		{"needs a person", `{"sessionId":"` + idleID + `","state":"working","tempo":"idle","needs":"an answer","inFlight":{"tasks":1,"kinds":["local_agent"]}}`},
		{"another session's job", `{"sessionId":"99999999-0000-4000-8000-000000000009","state":"working","tempo":"idle","inFlight":{"tasks":1,"kinds":["local_agent"]}}`},
		{"not JSON", `{"sessionId":`},
		{"tasks not a number", `{"sessionId":"` + idleID + `","inFlight":{"tasks":"1","kinds":["local_agent"]}}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := settled(t)
			if c.job != "" {
				h.writeJob(t, idleShort, c.job)
			}
			got := h.marker().Marks([]tasks.Task{idleTask(idleShort)})
			if got[0] != pagedata.MarkYourTurn {
				t.Fatalf("a settled idle session shows %q, want %q", shown(got[0]), shown(pagedata.MarkYourTurn))
			}
		})
	}
}

// TestJobStateShortIDMustBeSafe checks that a short id that isn't a plain
// directory name is never joined into a path.
func TestJobStateShortIDMustBeSafe(t *testing.T) {
	h := settled(t)
	h.writeJob(t, idleShort, `{"sessionId":"`+idleID+`","state":"working","tempo":"idle","inFlight":{"tasks":1,"kinds":["local_agent"]}}`)
	got := h.marker().Marks([]tasks.Task{idleTask("../jobs/" + idleShort)})
	if got[0] != pagedata.MarkYourTurn {
		t.Fatalf("a short id with a path in it shows %q, want %q", shown(got[0]), shown(pagedata.MarkYourTurn))
	}
}

// TestFreshIdleWithWorkInFlight checks that work in flight wins over the
// transcript's turn-ended line before IdleSettle has passed, too.
func TestFreshIdleWithWorkInFlight(t *testing.T) {
	h := newHarness(t)
	h.write(t, "902.json", `{"sessionId":"`+idleID+`","status":"idle","statusUpdatedAt":`+strconv.FormatInt(h.clock.t.UnixMilli(), 10)+`}`)
	h.lines[idleID] = turnEnd
	h.writeJob(t, idleShort, `{"sessionId":"`+idleID+`","state":"working","tempo":"idle","inFlight":{"tasks":1,"kinds":["local_agent"]}}`)
	got := h.marker().Marks([]tasks.Task{idleTask(idleShort)})
	if got[0] != pagedata.MarkWorking {
		t.Fatalf("a freshly idle session with work in flight shows %q, want %q", shown(got[0]), shown(pagedata.MarkWorking))
	}
}
