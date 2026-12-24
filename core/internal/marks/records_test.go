package marks

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// readAll reads what the harness home holds, as a caller of MarkRecords
// does: every status record, and every listed session's job state, last line
// and dialog tags, whether or not its mark turns on them.
func (h *harness) readAll(t *testing.T, ts []tasks.Task, tags map[string][]string) Records {
	t.Helper()
	dir := filepath.Join(h.home, "sessions")
	names, err := fsread.List(dir, ".json")
	recs := Records{At: h.clock.t, Err: err, Sessions: map[string]SessionRecords{}}
	for _, name := range names {
		data, err := fsread.ReadSmall(filepath.Join(dir, name), MaxRecordBytes)
		recs.Status = append(recs.Status, StatusRecord{Name: name, Data: data, Err: err})
	}
	for _, tk := range ts {
		id := tk.Session.SessionID
		s := SessionRecords{LastLine: h.lines[id], DialogNeeds: tags[id]}
		if job, ok := JobDir(tk); ok {
			s.JobState, _ = fsread.ReadSmall(filepath.Join(h.home, "jobs", job, "state.json"), MaxJobStateBytes)
		}
		recs.Sessions[id] = s
	}
	return recs
}

// sameCase is one harness home marked both ways at each of its steps.
type sameCase struct {
	name    string
	setup   func(t *testing.T, h *harness)
	ts      []tasks.Task
	homeErr error
	held    []string
	// letGo has what's held end after the last step, and both ways mark
	// once more.
	letGo bool
	tags  map[string][]string
	// tagErr fails every read of tags: a caller then has none to hand over.
	tagErr error
	// steps change the home or the clock; both ways mark before the first
	// and after each.
	steps []func(t *testing.T, h *harness)
	// noRoot is set when the case rests on a permission root ignores.
	noRoot bool
}

func writes(files ...string) func(*testing.T, *harness) {
	return func(t *testing.T, h *harness) {
		for i := 0; i < len(files); i += 2 {
			h.write(t, files[i], files[i+1])
		}
	}
}

func later(d time.Duration) func(*testing.T, *harness) {
	return func(_ *testing.T, h *harness) { h.clock.t = h.clock.t.Add(d) }
}

func inOrder(fns ...func(*testing.T, *harness)) func(*testing.T, *harness) {
	return func(t *testing.T, h *harness) {
		for _, fn := range fns {
			fn(t, h)
		}
	}
}

// ended gives each session a transcript whose last line ends the turn.
func ended(sessions ...string) func(*testing.T, *harness) {
	return func(_ *testing.T, h *harness) {
		for _, s := range sessions {
			h.lines[s] = turnEnd
		}
	}
}

func shut(path ...string) func(*testing.T, *harness) {
	return func(t *testing.T, h *harness) {
		p := filepath.Join(append([]string{h.home}, path...)...)
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(p, 0o700) })
	}
}

func noSessionsFolder(t *testing.T, h *harness) {
	if err := os.Remove(filepath.Join(h.home, "sessions")); err != nil {
		t.Fatal(err)
	}
}

// idleRecord is idleID's record, idle since ago before the clock.
func idleRecord(ago time.Duration) func(*testing.T, *harness) {
	return func(t *testing.T, h *harness) {
		h.write(t, "901.json", `{"sessionId":"`+idleID+`","status":"idle","statusUpdatedAt":`+strconv.FormatInt(h.clock.t.Add(-ago).UnixMilli(), 10)+`}`)
	}
}

func job(body string) func(*testing.T, *harness) {
	return func(t *testing.T, h *harness) { h.writeJob(t, idleShort, body) }
}

// sameCases are the cases the package's other tests hold, by the test each
// comes from.
func sameCases() []sameCase {
	one := []tasks.Task{task("s", "yes")}
	cases := []sameCase{
		{name: "TestStatuses", setup: inOrder(writes(
			"101.json", `{"pid":101,"sessionId":"busy","status":"busy","waitingFor":null,"cwd":"/x"}`,
			"102.json", `{"sessionId":"shell","status":"shell"}`,
			"103.json", `{"sessionId":"perm","status":"waiting","waitingFor":"permission prompt"}`,
			"104.json", `{"sessionId":"question","status":"waiting","waitingFor":{"kind":"question"}}`,
			"105.json", `{"sessionId":"ended","status":"idle"}`,
			"106.json", `{"sessionId":"flipped","status":"idle"}`,
			"107.json", `{"sessionId":"strange","status":"dreaming"}`,
			"108.json", `{"sessionId":"bent","status":7}`,
			"109.json", `{"sessionId":"twice","status":"busy"}`,
			"110.json", `{"sessionId":"twice","status":"idle"}`,
			"111.json", `{"sessionId":"oddwait","status":"busy","waitingFor":[1]}`,
		), ended("ended", "perm", "busy"), func(_ *testing.T, h *harness) {
			h.lines["flipped"] = transcript.LineKind{Type: "assistant"}
		}), ts: []tasks.Task{
			task("busy", "yes"), task("shell", "yes"), task("perm", "yes"), task("question", "yes"),
			task("ended", "yes"), task("flipped", "yes"), task("strange", "yes"), task("bent", "yes"),
			task("twice", "yes"), task("oddwait", "yes"),
			task("gone", "yes"), task("gone-no", "no"), task("gone-unknown", "unknown"), task("gone-records", ""),
		}},
		{name: "TestGone/live record wins", setup: writes(
			"700.json", `{"sessionId":"busy","status":"busy"}`,
			"701.json", `{"sessionId":"perm","status":"waiting","waitingFor":"permission prompt"}`,
		), ts: []tasks.Task{task("busy", "no"), task("perm", "no"), task("gone", "no")}},
		{name: "TestGone/stray records", setup: writes("702.json", `{"status":"busy"}`),
			ts: []tasks.Task{task("gone", "no"), task("stopped", "yes")}},
		{name: "TestGone/no sessions directory", setup: noSessionsFolder, ts: []tasks.Task{task("gone", "no")}},
		{name: "TestIdleSettles", setup: writes("200.json", `{"sessionId":"s","status":"idle"}`), ts: one,
			steps: []func(*testing.T, *harness){
				later(IdleSettle - time.Millisecond),
				later(time.Millisecond),
				writes("200.json", `{"sessionId":"s","status":"busy"}`),
				inOrder(writes("200.json", `{"sessionId":"s","status":"idle"}`), later(time.Second)),
				later(IdleSettle),
				inOrder(func(t *testing.T, h *harness) {
					if err := os.Remove(filepath.Join(h.home, "sessions", "200.json")); err != nil {
						t.Fatal(err)
					}
				}, writes("201.json", `{"sessionId":"s","status":"idle"}`)),
			}},
		{name: "TestColdReadUsesTheRecordsIdleTime", setup: func(t *testing.T, h *harness) {
			ms := h.clock.t.UnixMilli()
			for i, at := range []string{strconv.FormatInt(ms-60_000, 10), strconv.FormatInt(ms-1000, 10), strconv.FormatInt(ms+60_000, 10), `"yesterday"`} {
				h.write(t, strconv.Itoa(250+i)+".json", `{"sessionId":"c`+strconv.Itoa(i)+`","status":"idle","statusUpdatedAt":`+at+`}`)
			}
		}, ts: []tasks.Task{task("c0", "yes"), task("c1", "yes"), task("c2", "yes"), task("c3", "yes")},
			steps: []func(*testing.T, *harness){later(IdleSettle - time.Second), later(time.Second)}},
		{name: "TestTheTableIsShared", setup: writes("300.json", `{"sessionId":"s","status":"idle"}`),
			ts:    []tasks.Task{task("other", "yes"), task("s", "yes")},
			steps: []func(*testing.T, *harness){later(IdleSettle)}},
		{name: "TestStrayRecords/unreadable", noRoot: true,
			setup: inOrder(writes("402.json", `{"sessionId":"s","status":"busy"}`), shut("sessions", "402.json")), ts: one},
		{name: "TestSkipsWhatIsntARecord", setup: func(t *testing.T, h *harness) {
			target := filepath.Join(t.TempDir(), "elsewhere.json")
			if err := os.WriteFile(target, []byte(`{"sessionId":"linked","status":"busy"}`), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, filepath.Join(h.home, "sessions", "500.json")); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(h.home, "sessions", "501.json"), 0o700); err != nil {
				t.Fatal(err)
			}
			h.write(t, "502.key", "secret")
			h.write(t, "notes.json", `{"sessionId":"named","status":"busy"}`)
		}, ts: []tasks.Task{task("linked", "yes"), task("named", "yes")}},
		{name: "TestUnreadableSource/no home", homeErr: errors.New("no home"), ts: one},
		{name: "TestUnreadableSource/no sessions directory", setup: noSessionsFolder, ts: one},
		{name: "TestUnreadableSource/too many records", setup: func(t *testing.T, h *harness) {
			for i := 0; i <= MaxRecords; i++ {
				h.write(t, strconv.Itoa(1000+i)+".json", `{"sessionId":"x","status":"busy"}`)
			}
		}, ts: one},
		{name: "TestUnreadableSource/directory unreadable", noRoot: true,
			setup: writes("600.json", `{"sessionId":"s","status":"busy"}`), ts: one,
			steps: []func(*testing.T, *harness){shut("sessions")}},
		{name: "TestUnreadableSource/other agent", ts: func() []tasks.Task {
			other := task("s", "yes")
			other.Session.Agent = "codex"
			return []tasks.Task{other}
		}()},
		{name: "TestWaitingKinds", setup: inOrder(writes(
			"701.json", `{"sessionId":"perm","status":"waiting","waitingFor":"permission prompt"}`,
			"702.json", `{"sessionId":"question","status":"waiting","waitingFor":"input needed"}`,
			"703.json", `{"sessionId":"other","status":"waiting","waitingFor":"worktree exit dialog"}`,
			"704.json", `{"sessionId":"missing","status":"waiting"}`,
			"705.json", `{"sessionId":"null","status":"waiting","waitingFor":null}`,
			"706.json", `{"sessionId":"object","status":"waiting","waitingFor":{"kind":"x"}}`,
			"707.json", `{"sessionId":"number","status":"waiting","waitingFor":7}`,
			"708.json", `{"sessionId":"stale","status":"busy","waitingFor":"permission prompt"}`,
			"709.json", `{"sessionId":"stale-idle","status":"idle","waitingFor":"input needed"}`,
		), ended("stale-idle")), ts: []tasks.Task{
			listed("t1", "perm"), listed("t2", "question"), listed("t3", "other"), listed("t4", "missing"),
			listed("t5", "null"), listed("t6", "object"), listed("t7", "number"), listed("t8", "stale"),
			listed("t9", "stale-idle"),
		}},
		{name: "TestHeldRequestMarksWaiting", setup: writes(
			"801.json", `{"sessionId":"busy","status":"busy"}`,
			"802.json", `{"sessionId":"question","status":"waiting","waitingFor":"input needed"}`,
			"803.json", `{"sessionId":"perm","status":"waiting","waitingFor":"permission prompt"}`,
			"804.json", `{"sessionId":"stale","status":"busy","waitingFor":"permission prompt"}`,
		), held: []string{"t1", "t2"},
			ts: []tasks.Task{listed("t1", "busy"), listed("t2", "question"), listed("t3", "perm"), listed("t4", "stale")}},
		{name: "TestHeldRequestMarksWaiting/an unreadable record", noRoot: true, setup: inOrder(writes(
			"805.json", `{"sessionId":"a","status":"busy"}`,
			"806.json", `{"sessionId":"b","status":"busy"}`,
		), shut("sessions", "805.json"), shut("sessions", "806.json")), held: []string{"ta"},
			ts: []tasks.Task{listed("ta", "a"), listed("tb", "b")}},
		{name: "TestHeldRequestMarksWaiting/a reading that fails", homeErr: os.ErrPermission, held: []string{"ta"},
			ts: []tasks.Task{listed("ta", "a"), listed("tb", "b")}},
		{name: "TestHeldRequestMarksWaiting/the request ends", setup: writes("801.json", `{"sessionId":"busy","status":"busy"}`),
			held: []string{"t1"}, letGo: true, ts: []tasks.Task{listed("t1", "busy")}},
		{name: "TestReadings", setup: inOrder(writes(
			"901.json", `{"sessionId":"idle","status":"idle"}`,
			"902.json", `{"sessionId":"busy","status":"busy"}`,
			"903.json", `{"sessionId":"shell","status":"shell"}`,
			"904.json", `{"sessionId":"waiting","status":"waiting","waitingFor":"permission prompt"}`,
			"905.json", `{"sessionId":"strange","status":"dreaming"}`,
			"906.json", `{"sessionId":"number","status":"waiting","waitingFor":7}`,
			"907.json", `{"sessionId":"held","status":"busy"}`,
			"908.json", `{"sessionId":"question","status":"waiting","waitingFor":"input needed"}`,
		), ended("idle")), held: []string{"t-held"}, ts: []tasks.Task{
			listed("t-idle", "idle"), listed("t-busy", "busy"), listed("t-shell", "shell"), listed("t-waiting", "waiting"),
			listed("t-strange", "strange"), listed("t-number", "number"), task("gone", "no"), task("unanswered", ""),
			listed("t-held", "held"), listed("t-question", "question"),
		}},
		{name: "TestDialogNeedsOnlyForAQuestionWait", setup: inOrder(writes(
			"901.json", `{"sessionId":"question","status":"waiting","waitingFor":"input needed"}`,
			"902.json", `{"sessionId":"permission","status":"waiting","waitingFor":"permission prompt"}`,
			"903.json", `{"sessionId":"dialog","status":"waiting","waitingFor":"worktree exit dialog"}`,
			"904.json", `{"sessionId":"held","status":"waiting","waitingFor":"input needed"}`,
			"905.json", `{"sessionId":"busy","status":"busy","waitingFor":"input needed"}`,
			"906.json", `{"sessionId":"idle","status":"idle","waitingFor":"input needed"}`,
			"907.json", `{"sessionId":"untagged","status":"waiting","waitingFor":"input needed"}`,
		), ended("idle")), held: []string{"t-held"}, tags: map[string][]string{
			"question": {"question/000000000001"}, "permission": {"permission/000000000001"},
			"dialog": {"dialog/000000000001"}, "held": {"held/000000000001"}, "busy": {"busy/000000000001"},
			"idle": {"idle/000000000001"}, "stopped": {"stopped/000000000001"},
		}, ts: []tasks.Task{
			listed("t-question", "question"), listed("t-permission", "permission"), listed("t-dialog", "dialog"),
			listed("t-held", "held"), listed("t-busy", "busy"), listed("t-idle", "idle"),
			listed("t-untagged", "untagged"), listed("t-stopped", "stopped"),
		}},
		{name: "TestDialogNeedsOnlyForAQuestionWait/a tag read that fails",
			setup: writes("901.json", `{"sessionId":"question","status":"waiting","waitingFor":"input needed"}`),
			tags:  map[string][]string{"question": {"x/000000000001"}}, tagErr: os.ErrPermission,
			ts: []tasks.Task{listed("t-question", "question")}},
		{name: "TestJobStateShortIDMustBeSafe", setup: inOrder(idleRecord(time.Minute), ended(idleID),
			job(`{"sessionId":"`+idleID+`","state":"working","tempo":"idle","inFlight":{"tasks":1,"kinds":["local_agent"]}}`)),
			ts: []tasks.Task{idleTask("../jobs/" + idleShort)}},
		{name: "TestFreshIdleWithWorkInFlight", setup: inOrder(idleRecord(0), ended(idleID),
			job(`{"sessionId":"`+idleID+`","state":"working","tempo":"idle","inFlight":{"tasks":1,"kinds":["local_agent"]}}`)),
			ts: []tasks.Task{idleTask(idleShort)}},
		{name: "TestIdleHarnessWorkingNiwa/no short id from niwa", setup: inOrder(idleRecord(time.Minute), ended(idleID),
			job(`{"sessionId":"`+idleID+`","state":"working","tempo":"idle","inFlight":{"tasks":1,"kinds":["local_agent"]}}`)),
			ts: []tasks.Task{idleTask("")}},
		{name: "TestIdleHarnessPlainYourTurn/no job state", setup: inOrder(idleRecord(time.Minute), ended(idleID)),
			ts: []tasks.Task{idleTask(idleShort)}},
	}
	for name, body := range map[string]string{
		"garbage":    `{"sessionId":`,
		"no session": `{"status":"busy"}`,
		"bad id":     `{"sessionId":5,"status":"busy"}`,
	} {
		cases = append(cases, sameCase{name: "TestStrayRecords/" + name,
			setup: writes("400.json", `{"sessionId":"s","status":"busy"}`, "401.json", body),
			ts:    []tasks.Task{task("s", "yes"), task("stopped", "yes")}})
	}
	for name, body := range map[string]string{
		"WorkingNiwa/subagent in flight":                     `{"sessionId":"` + idleID + `","state":"working","tempo":"idle","inFlight":{"tasks":1,"queued":0,"kinds":["local_agent"]}}`,
		"WorkingNiwa/background shell beside a self-wake":    `{"sessionId":"` + idleID + `","state":"working","tempo":"idle","inFlight":{"tasks":2,"queued":0,"kinds":["session_cron","local_bash"]}}`,
		"WorkingNiwa/tasks with no kinds listed":             `{"sessionId":"` + idleID + `","state":"done","tempo":"idle","inFlight":{"tasks":1,"queued":0}}`,
		"WorkingNiwa/tempo active, nothing listed in flight": `{"sessionId":"` + idleID + `","state":"working","tempo":"active"}`,
		"PlainYourTurn/turn over":                            `{"sessionId":"` + idleID + `","state":"done","tempo":"idle","inFlight":{"tasks":0,"queued":0,"kinds":[]}}`,
		"PlainYourTurn/sticky working, nothing in flight":    `{"sessionId":"` + idleID + `","state":"working","tempo":"idle","inFlight":{"tasks":0,"queued":0,"kinds":[]}}`,
		"PlainYourTurn/sticky working, no inFlight at all":   `{"sessionId":"` + idleID + `","state":"working","tempo":"idle"}`,
		"PlainYourTurn/armed self-wakes only":                `{"sessionId":"` + idleID + `","state":"working","tempo":"idle","inFlight":{"tasks":2,"queued":0,"kinds":["session_cron"]}}`,
		"PlainYourTurn/blocked on a person":                  `{"sessionId":"` + idleID + `","state":"blocked","tempo":"blocked","inFlight":{"tasks":1,"kinds":["local_bash"]}}`,
		"PlainYourTurn/needs a person":                       `{"sessionId":"` + idleID + `","state":"working","tempo":"idle","needs":"an answer","inFlight":{"tasks":1,"kinds":["local_agent"]}}`,
		"PlainYourTurn/another session's job":                `{"sessionId":"99999999-0000-4000-8000-000000000009","state":"working","tempo":"idle","inFlight":{"tasks":1,"kinds":["local_agent"]}}`,
		"PlainYourTurn/not JSON":                             `{"sessionId":`,
		"PlainYourTurn/tasks not a number":                   `{"sessionId":"` + idleID + `","inFlight":{"tasks":"1","kinds":["local_agent"]}}`,
	} {
		cases = append(cases, sameCase{name: "TestIdleHarness" + name,
			setup: inOrder(idleRecord(time.Minute), ended(idleID), job(body)), ts: []tasks.Task{idleTask(idleShort)}})
	}
	return cases
}

// TestMarkRecordsMarksAsReadDoes marks every case the package's other tests
// hold both ways, from the same files at the same times: the marks, what
// each waits on, the dialogs' needs and the readings handed to Observe are
// the same.
func TestMarkRecordsMarksAsReadDoes(t *testing.T) {
	for _, c := range sameCases() {
		t.Run(c.name, func(t *testing.T) {
			if c.noRoot && os.Geteuid() == 0 {
				t.Skip("root reads what has no permissions")
			}
			h := newHarness(t)
			if c.setup != nil {
				c.setup(t, h)
			}
			reader, given := h.marker(), New(transcript.Source{})
			reader.homeErr = c.homeErr
			reader.dialogTags = func(tk tasks.Task) ([]string, error) { return c.tags[tk.Session.SessionID], c.tagErr }
			tags := c.tags
			if c.tagErr != nil {
				tags = nil
			}
			var read, handed []Reading
			reader.SetObserve(func(rd Reading) { read = append(read, rd) })
			given.SetObserve(func(rd Reading) { handed = append(handed, rd) })
			reader.SetHeld(held(c.held...))
			given.SetHeld(held(c.held...))

			both := func(at string) {
				t.Helper()
				read, handed = nil, nil
				want := reader.ReadWithTags(c.ts)
				recs := h.readAll(t, c.ts, tags)
				if c.homeErr != nil {
					recs = Records{At: h.clock.t, Err: c.homeErr}
				}
				got := given.MarkRecords(c.ts, recs, h.clock.t)
				if len(got) != len(want) {
					t.Fatalf("%s: %d marks from records, want %d", at, len(got), len(want))
				}
				for i := range want {
					if !reflect.DeepEqual(got[i].Mark, want[i]) {
						t.Errorf("%s: %s marked %+v from records, want %+v", at, c.ts[i].Session.SessionID, got[i].Mark, want[i])
					}
				}
				if !slices.Equal(handed, read) {
					t.Errorf("%s: readings %+v from records, want %+v", at, handed, read)
				}
				if !reflect.DeepEqual(given.idleSince, reader.idleSince) {
					t.Errorf("%s: idle table %v from records, want %v", at, given.idleSince, reader.idleSince)
				}
			}
			both("first")
			for i, step := range c.steps {
				step(t, h)
				both("after step " + strconv.Itoa(i+1))
			}
			if c.letGo {
				reader.SetHeld(held())
				given.SetHeld(held())
				both("once nothing is held")
			}
		})
	}
}

// idleRecords is one idle session's records, idle since since.
func idleRecords(since time.Time, s SessionRecords) Records {
	return Records{
		At:       since,
		Status:   []StatusRecord{{Name: "901.json", Data: []byte(`{"sessionId":"` + idleID + `","status":"idle","statusUpdatedAt":` + strconv.FormatInt(since.UnixMilli(), 10) + `}`)}},
		Sessions: map[string]SessionRecords{idleID: s},
	}
}

var runningJob = []byte(`{"sessionId":"` + idleID + `","state":"working","tempo":"idle","inFlight":{"tasks":1,"kinds":["local_agent"]}}`)

// TestMarkRecordsSaysWhatAnIdleMarkRestsOn pins the three answers for an idle
// session: with its turn-end line, without it, and with work still running.
func TestMarkRecordsSaysWhatAnIdleMarkRestsOn(t *testing.T) {
	since := time.UnixMilli(1_800_000_000_000)
	ts := []tasks.Task{idleTask(idleShort)}
	for _, c := range []struct {
		name          string
		s             SessionRecords
		fresh, later  string
		ended, atWork bool
	}{
		{"a turn-end line", SessionRecords{LastLine: turnEnd}, pagedata.MarkYourTurn, pagedata.MarkYourTurn, true, false},
		{"no turn-end line", SessionRecords{LastLine: transcript.LineKind{Type: "assistant"}}, pagedata.MarkWorking, pagedata.MarkYourTurn, false, false},
		{"nothing read of it", SessionRecords{}, pagedata.MarkWorking, pagedata.MarkYourTurn, false, false},
		{"work running", SessionRecords{JobState: runningJob}, pagedata.MarkWorking, pagedata.MarkWorking, false, true},
		{"a turn-end line and work running", SessionRecords{LastLine: turnEnd, JobState: runningJob}, pagedata.MarkWorking, pagedata.MarkWorking, true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := New(transcript.Source{})
			for _, at := range []struct {
				after time.Duration
				mark  string
			}{{IdleSettle - time.Millisecond, c.fresh}, {IdleSettle, c.later}} {
				got := m.MarkRecords(ts, idleRecords(since, c.s), since.Add(at.after))[0]
				if got.Mark.Mark != at.mark {
					t.Errorf("after %v: %q, want %q", at.after, shown(got.Mark.Mark), shown(at.mark))
				}
				want := Idle{Since: since, TurnEnded: c.ended, WorkRunning: c.atWork}
				if got.Idle == nil || !got.Idle.Since.Equal(want.Since) || got.Idle.TurnEnded != want.TurnEnded || got.Idle.WorkRunning != want.WorkRunning {
					t.Errorf("after %v: idle %+v, want %+v", at.after, got.Idle, want)
				}
			}
		})
	}

	t.Run("no usable time", func(t *testing.T) {
		m := New(transcript.Source{})
		recs := Records{Status: []StatusRecord{{Name: "901.json", Data: []byte(`{"sessionId":"` + idleID + `","status":"idle"}`)}}}
		m.MarkRecords(ts, recs, since)
		got := m.MarkRecords(ts, recs, since.Add(time.Second))[0]
		if got.Idle == nil || !got.Idle.Since.Equal(since) {
			t.Fatalf("idle %+v, want since the first look at %v", got.Idle, since)
		}
	})

	t.Run("a held request", func(t *testing.T) {
		m := New(transcript.Source{})
		m.SetHeld(held("t"))
		tk := idleTask(idleShort)
		tk.Entry.ID = "t"
		got := m.MarkRecords([]tasks.Task{tk}, idleRecords(since, SessionRecords{LastLine: turnEnd}), since)[0]
		wantRead(t, "held", got.Mark, pagedata.MarkWaiting, pagedata.WaitPermission, true)
		if got.Idle == nil || !got.Idle.TurnEnded {
			t.Fatalf("idle %+v, want what the records say", got.Idle)
		}
	})

	t.Run("not idle", func(t *testing.T) {
		m := New(transcript.Source{})
		got := m.MarkRecords([]tasks.Task{task("busy", "yes"), task("stopped", "yes")}, Records{
			Status:   []StatusRecord{{Name: "1.json", Data: []byte(`{"sessionId":"busy","status":"busy"}`)}},
			Sessions: map[string]SessionRecords{"busy": {LastLine: turnEnd}},
		}, since)
		if got[0].Idle != nil || got[1].Idle != nil {
			t.Fatalf("idle %+v and %+v for sessions not idle, want none", got[0].Idle, got[1].Idle)
		}
	})
}

// TestMarkRecordsOpensNothing gives the marker a home where every read fails,
// and transcript reads that fail the test: the marks come from the records
// alone.
func TestMarkRecordsOpensNothing(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// Nothing can be opened under a regular file, by root either.
	home := filepath.Join(file, "home")
	now := time.UnixMilli(1_800_000_000_000)
	allowed := true
	m := newMarker(home, nil, func(tasks.Task) (transcript.LineKind, error) {
		if !allowed {
			t.Error("MarkRecords read a transcript for its last line")
		}
		return transcript.LineKind{}, fs.ErrPermission
	}, func() time.Time {
		if !allowed {
			t.Error("MarkRecords read the marker's clock, want the caller's time")
		}
		return now
	})
	m.dialogTags = func(tasks.Task) ([]string, error) {
		if !allowed {
			t.Error("MarkRecords read a transcript for tags")
		}
		return nil, fs.ErrPermission
	}

	ts := []tasks.Task{idleTask(idleShort), task("ended", "yes"), task("fresh", "yes"), task("asks", "yes"), task("busy", "yes"), task("stopped", "yes"), task("left", "yes")}
	want(t, m.Marks(ts), pagedata.MarkUnknown, pagedata.MarkUnknown, pagedata.MarkUnknown, pagedata.MarkUnknown, pagedata.MarkUnknown, pagedata.MarkUnknown, pagedata.MarkUnknown)

	allowed = false
	recs := idleRecords(now, SessionRecords{JobState: runningJob})
	recs.Status = append(recs.Status,
		StatusRecord{Name: "2.json", Data: []byte(`{"sessionId":"ended","status":"idle"}`)},
		StatusRecord{Name: "3.json", Data: []byte(`{"sessionId":"fresh","status":"idle"}`)},
		StatusRecord{Name: "4.json", Data: []byte(`{"sessionId":"asks","status":"waiting","waitingFor":"input needed"}`)},
		StatusRecord{Name: "5.json", Data: []byte(`{"sessionId":"busy","status":"busy"}`)},
		StatusRecord{Name: "6.json", Err: fs.ErrNotExist},
	)
	recs.Sessions["ended"] = SessionRecords{LastLine: turnEnd}
	recs.Sessions["asks"] = SessionRecords{DialogNeeds: []string{"asks/000000000001"}}
	got := m.MarkRecords(ts, recs, now)
	names := make([]string, len(got))
	for i, g := range got {
		names[i] = g.Mark.Mark
	}
	want(t, names, pagedata.MarkWorking, pagedata.MarkYourTurn, pagedata.MarkWorking, pagedata.MarkWaiting, pagedata.MarkWorking, pagedata.MarkNotRunning, pagedata.MarkNotRunning)
	if !got[0].Idle.WorkRunning {
		t.Error("the job state the caller read wasn't used")
	}
	if !slices.Equal(got[3].DialogNeeds, []string{"asks/000000000001"}) {
		t.Errorf("dialog needs %q, want the ones the caller read", got[3].DialogNeeds)
	}
}

// TestMarkRecordsGoesByTheRecordsGiven gives the marker a home that says
// something else than the records do: the records are what counts.
func TestMarkRecordsGoesByTheRecordsGiven(t *testing.T) {
	h := newHarness(t)
	h.write(t, "901.json", `{"sessionId":"`+idleID+`","status":"busy"}`)
	h.write(t, "902.json", `{"sessionId":"other","status":"busy"}`)
	h.writeJob(t, idleShort, string(runningJob))
	h.lines[idleID] = turnEnd
	got := h.marker().MarkRecords([]tasks.Task{idleTask(idleShort), task("other", "yes")}, idleRecords(h.clock.t, SessionRecords{}), h.clock.t)
	want(t, []string{got[0].Mark.Mark, got[1].Mark.Mark}, pagedata.MarkWorking, pagedata.MarkNotRunning)
	if i := got[0].Idle; i == nil || i.WorkRunning || i.TurnEnded {
		t.Fatalf("idle %+v, want idle with neither a turn-end line nor work running, as the records say", i)
	}
}

// TestMarkRecordsSharesTheIdleTable checks that a process either way in saw
// idle first settles for the other from that time.
func TestMarkRecordsSharesTheIdleTable(t *testing.T) {
	ts := []tasks.Task{task("s", "yes")}
	start := func(t *testing.T) (*harness, *Marker) {
		h := newHarness(t)
		h.write(t, "300.json", `{"sessionId":"s","status":"idle"}`)
		return h, h.marker()
	}

	t.Run("Read first", func(t *testing.T) {
		h, m := start(t)
		first := h.clock.t
		want(t, m.Marks(ts), pagedata.MarkWorking)
		h.clock.t = first.Add(IdleSettle)
		got := m.MarkRecords(ts, h.readAll(t, ts, nil), h.clock.t)[0]
		if got.Mark.Mark != pagedata.MarkYourTurn || !got.Idle.Since.Equal(first) {
			t.Fatalf("%q since %v, want %q since %v", got.Mark.Mark, got.Idle.Since, pagedata.MarkYourTurn, first)
		}
	})

	t.Run("MarkRecords first", func(t *testing.T) {
		h, m := start(t)
		m.MarkRecords(ts, h.readAll(t, ts, nil), h.clock.t)
		h.clock.t = h.clock.t.Add(IdleSettle)
		want(t, m.Marks(ts), pagedata.MarkYourTurn)
	})
}

// TestMarkRecordsHandsOverTheLooksTime checks that a Reading carries when the
// caller's look started, not when it asked for the marks.
func TestMarkRecordsHandsOverTheLooksTime(t *testing.T) {
	m := New(transcript.Source{})
	var got []Reading
	m.SetObserve(func(rd Reading) { got = append(got, rd) })
	at := time.UnixMilli(1_800_000_000_000)
	m.MarkRecords([]tasks.Task{idleTask(idleShort)}, idleRecords(at, SessionRecords{}), at.Add(time.Second))
	if want := []Reading{{At: at, Session: idleID, Out: true}}; !slices.Equal(got, want) {
		t.Fatalf("readings %+v, want %+v", got, want)
	}
}

// TestReadHoldsNobodyUp checks that a caller with its records in hand gets
// its marks while another caller's Read waits on a transcript.
func TestReadHoldsNobodyUp(t *testing.T) {
	h := newHarness(t)
	h.write(t, "300.json", `{"sessionId":"s","status":"idle"}`)
	ts := []tasks.Task{task("s", "yes")}
	recs := h.readAll(t, ts, nil)
	reading, release := make(chan struct{}), make(chan struct{})
	m := newMarker(h.home, nil, func(tasks.Task) (transcript.LineKind, error) {
		close(reading)
		<-release
		return turnEnd, nil
	}, h.clock.now)

	read := make(chan []string, 1)
	go func() { read <- m.Marks(ts) }()
	<-reading
	marked := make(chan struct{})
	go func() {
		defer close(marked)
		m.MarkRecords(ts, recs, h.clock.t)
	}()
	select {
	case <-marked:
	case <-time.After(5 * time.Second):
		t.Error("MarkRecords waited for another caller's read")
	}
	close(release)
	want(t, <-read, pagedata.MarkYourTurn)
	<-marked
}

// TestReadOpensOnlyWhatTheMarkNeeds pins what Read, and so the list route,
// pays for: a transcript only for an idle session neither its job state nor
// IdleSettle settles.
func TestReadOpensOnlyWhatTheMarkNeeds(t *testing.T) {
	h := newHarness(t)
	ms := strconv.FormatInt(h.clock.t.Add(-IdleSettle).UnixMilli(), 10)
	h.write(t, "1.json", `{"sessionId":"busy","status":"busy"}`)
	h.write(t, "2.json", `{"sessionId":"settled","status":"idle","statusUpdatedAt":`+ms+`}`)
	h.write(t, "3.json", `{"sessionId":"fresh","status":"idle"}`)
	h.write(t, "4.json", `{"sessionId":"`+idleID+`","status":"idle"}`)
	h.writeJob(t, idleShort, string(runningJob))
	var asked []string
	m := newMarker(h.home, nil, func(tk tasks.Task) (transcript.LineKind, error) {
		asked = append(asked, tk.Session.SessionID)
		return turnEnd, nil
	}, h.clock.now)
	got := m.Marks([]tasks.Task{task("busy", "yes"), task("settled", "yes"), task("fresh", "yes"), idleTask(idleShort), task("stopped", "yes")})
	want(t, got, pagedata.MarkWorking, pagedata.MarkYourTurn, pagedata.MarkYourTurn, pagedata.MarkWorking, pagedata.MarkNotRunning)
	if !slices.Equal(asked, []string{"fresh"}) {
		t.Fatalf("transcripts read: %q, want only the fresh idle session's", asked)
	}
}
