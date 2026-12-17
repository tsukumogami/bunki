package marks

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// harness is a harness home with a sessions directory, and the kind each
// session's transcript ends with.
type harness struct {
	home  string
	lines map[string]transcript.LineKind
	clock *clock
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	return &harness{home: home, lines: map[string]transcript.LineKind{}, clock: &clock{t: time.Unix(1_800_000_000, 0)}}
}

func (h *harness) marker() *Marker {
	return newMarker(h.home, nil, func(t tasks.Task) (transcript.LineKind, error) {
		k, ok := h.lines[t.Session.SessionID]
		if !ok {
			return transcript.LineKind{}, transcript.ErrNoTurnLine
		}
		return k, nil
	}, h.clock.now)
}

func (h *harness) write(t *testing.T, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(h.home, "sessions", name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func task(id, exists string) tasks.Task {
	return tasks.Task{Session: tasks.Session{SessionID: id, Agent: "claude", Exists: exists}}
}

var turnEnd = transcript.LineKind{Type: "system", Subtype: "turn_duration"}

func want(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("marks = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("marks = %q, want %q", got, want)
		}
	}
}

func TestStatuses(t *testing.T) {
	h := newHarness(t)
	h.write(t, "101.json", `{"pid":101,"sessionId":"busy","status":"busy","waitingFor":null,"cwd":"/x"}`)
	h.write(t, "102.json", `{"sessionId":"shell","status":"shell"}`)
	h.write(t, "103.json", `{"sessionId":"perm","status":"waiting","waitingFor":"permission prompt"}`)
	h.write(t, "104.json", `{"sessionId":"question","status":"waiting","waitingFor":{"kind":"question"}}`)
	h.write(t, "105.json", `{"sessionId":"ended","status":"idle"}`)
	h.write(t, "106.json", `{"sessionId":"flipped","status":"idle"}`)
	h.write(t, "107.json", `{"sessionId":"strange","status":"dreaming"}`)
	h.write(t, "108.json", `{"sessionId":"bent","status":7}`)
	h.write(t, "109.json", `{"sessionId":"twice","status":"busy"}`)
	h.write(t, "110.json", `{"sessionId":"twice","status":"idle"}`)
	h.write(t, "111.json", `{"sessionId":"oddwait","status":"busy","waitingFor":[1]}`)
	h.lines["ended"] = turnEnd
	h.lines["perm"] = turnEnd
	h.lines["busy"] = turnEnd
	h.lines["flipped"] = transcript.LineKind{Type: "assistant"}

	got := h.marker().Marks([]tasks.Task{
		task("busy", "yes"), task("shell", "yes"), task("perm", "yes"), task("question", "yes"),
		task("ended", "yes"), task("flipped", "yes"), task("strange", "yes"), task("bent", "yes"),
		task("twice", "yes"), task("oddwait", "yes"),
		task("gone", "yes"), task("gone-no", "no"), task("gone-unknown", "unknown"), task("gone-records", ""),
	})
	want(t, got,
		pagedata.MarkWorking, pagedata.MarkWorking, pagedata.MarkWaiting, pagedata.MarkWaiting,
		pagedata.MarkYourTurn, pagedata.MarkWorking, pagedata.MarkUnknown, pagedata.MarkUnknown,
		pagedata.MarkUnknown, pagedata.MarkUnknown,
		pagedata.MarkNotRunning, pagedata.MarkGone, pagedata.MarkUnknown, pagedata.MarkUnknown,
	)
}

// TestGone pins when a session reads Gone: niwa says it no longer exists and
// no process of it is live. A live record wins, and a reading with stray
// records can't say no process is live.
func TestGone(t *testing.T) {
	t.Run("live record wins", func(t *testing.T) {
		h := newHarness(t)
		h.write(t, "700.json", `{"sessionId":"busy","status":"busy"}`)
		h.write(t, "701.json", `{"sessionId":"perm","status":"waiting","waitingFor":"permission prompt"}`)
		got := h.marker().Marks([]tasks.Task{task("busy", "no"), task("perm", "no"), task("gone", "no")})
		want(t, got, pagedata.MarkWorking, pagedata.MarkWaiting, pagedata.MarkGone)
	})

	t.Run("stray records", func(t *testing.T) {
		h := newHarness(t)
		h.write(t, "702.json", `{"status":"busy"}`)
		got := h.marker().Marks([]tasks.Task{task("gone", "no"), task("stopped", "yes")})
		want(t, got, pagedata.MarkUnknown, pagedata.MarkUnknown)
	})

	t.Run("no sessions directory", func(t *testing.T) {
		m := newMarker(t.TempDir(), nil, nil, time.Now)
		want(t, m.Marks([]tasks.Task{task("gone", "no")}), pagedata.MarkGone)
	})
}

func TestIdleSettles(t *testing.T) {
	h := newHarness(t)
	h.write(t, "200.json", `{"sessionId":"s","status":"idle"}`)
	m := h.marker()
	ts := []tasks.Task{task("s", "yes")}

	want(t, m.Marks(ts), pagedata.MarkWorking)
	h.clock.t = h.clock.t.Add(IdleSettle - time.Millisecond)
	want(t, m.Marks(ts), pagedata.MarkWorking)
	h.clock.t = h.clock.t.Add(time.Millisecond)
	want(t, m.Marks(ts), pagedata.MarkYourTurn)

	// The process went busy again: it starts over once it's idle.
	h.write(t, "200.json", `{"sessionId":"s","status":"busy"}`)
	want(t, m.Marks(ts), pagedata.MarkWorking)
	h.write(t, "200.json", `{"sessionId":"s","status":"idle"}`)
	h.clock.t = h.clock.t.Add(time.Second)
	want(t, m.Marks(ts), pagedata.MarkWorking)

	// A new process for the same session isn't the one seen idle.
	h.clock.t = h.clock.t.Add(IdleSettle)
	want(t, m.Marks(ts), pagedata.MarkYourTurn)
	if err := os.Remove(filepath.Join(h.home, "sessions", "200.json")); err != nil {
		t.Fatal(err)
	}
	h.write(t, "201.json", `{"sessionId":"s","status":"idle"}`)
	want(t, m.Marks(ts), pagedata.MarkWorking)
}

// TestColdReadUsesTheRecordsIdleTime pins the first read of a marker that has
// seen nothing yet, as on a cold bunki-core: a process the record says went
// idle long ago is Your turn on that read, the same as on the next one, even
// when its transcript doesn't end with turn_duration (#82).
func TestColdReadUsesTheRecordsIdleTime(t *testing.T) {
	h := newHarness(t)
	nowMs := h.clock.t.UnixMilli()
	h.write(t, "250.json", `{"sessionId":"long","status":"idle","statusUpdatedAt":`+strconv.FormatInt(nowMs-60_000, 10)+`}`)
	h.write(t, "251.json", `{"sessionId":"just","status":"idle","statusUpdatedAt":`+strconv.FormatInt(nowMs-time.Second.Milliseconds(), 10)+`}`)
	h.write(t, "252.json", `{"sessionId":"future","status":"idle","statusUpdatedAt":`+strconv.FormatInt(nowMs+60_000, 10)+`}`)
	h.write(t, "253.json", `{"sessionId":"odd","status":"idle","statusUpdatedAt":"yesterday"}`)
	m := h.marker()
	ts := []tasks.Task{task("long", "yes"), task("just", "yes"), task("future", "yes"), task("odd", "yes")}

	first := m.Marks(ts)
	if first[0] == pagedata.MarkWorking {
		t.Fatalf("the first session list marks idle sessions as Working: %q", first)
	}
	want(t, first, pagedata.MarkYourTurn, pagedata.MarkWorking, pagedata.MarkWorking, pagedata.MarkWorking)

	// The process that went idle a second ago settles on the record's time,
	// not on when bunki first saw it; one with no usable time settles from
	// the first read.
	h.clock.t = h.clock.t.Add(IdleSettle - time.Second)
	want(t, m.Marks(ts), pagedata.MarkYourTurn, pagedata.MarkYourTurn, pagedata.MarkWorking, pagedata.MarkWorking)
	h.clock.t = h.clock.t.Add(time.Second)
	want(t, m.Marks(ts), pagedata.MarkYourTurn, pagedata.MarkYourTurn, pagedata.MarkYourTurn, pagedata.MarkYourTurn)
}

func TestTheTableIsShared(t *testing.T) {
	h := newHarness(t)
	h.write(t, "300.json", `{"sessionId":"s","status":"idle"}`)
	m := h.marker()
	// Another caller saw the process idle first; the list sees it settled.
	want(t, m.Marks([]tasks.Task{task("s", "yes")}), pagedata.MarkWorking)
	h.clock.t = h.clock.t.Add(IdleSettle)
	want(t, m.Marks([]tasks.Task{task("other", "yes"), task("s", "yes")}), pagedata.MarkNotRunning, pagedata.MarkYourTurn)
}

func TestStrayRecords(t *testing.T) {
	for name, body := range map[string]string{
		"garbage":    `{"sessionId":`,
		"no session": `{"status":"busy"}`,
		"bad id":     `{"sessionId":5,"status":"busy"}`,
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.write(t, "400.json", `{"sessionId":"s","status":"busy"}`)
			h.write(t, "401.json", body)
			got := h.marker().Marks([]tasks.Task{task("s", "yes"), task("stopped", "yes")})
			// The stray record might be the stopped session's.
			want(t, got, pagedata.MarkWorking, pagedata.MarkUnknown)
		})
	}

	t.Run("unreadable", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads a file with no permissions")
		}
		h := newHarness(t)
		h.write(t, "402.json", `{"sessionId":"s","status":"busy"}`)
		if err := os.Chmod(filepath.Join(h.home, "sessions", "402.json"), 0); err != nil {
			t.Fatal(err)
		}
		want(t, h.marker().Marks([]tasks.Task{task("s", "yes")}), pagedata.MarkUnknown)
	})
}

func TestSkipsWhatIsntARecord(t *testing.T) {
	h := newHarness(t)
	dir := filepath.Join(h.home, "sessions")
	target := filepath.Join(t.TempDir(), "elsewhere.json")
	if err := os.WriteFile(target, []byte(`{"sessionId":"linked","status":"busy"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "500.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "501.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	h.write(t, "502.key", "secret")
	h.write(t, "notes.json", `{"sessionId":"named","status":"busy"}`)
	got := h.marker().Marks([]tasks.Task{task("linked", "yes"), task("named", "yes")})
	want(t, got, pagedata.MarkNotRunning, pagedata.MarkNotRunning)
}

func TestUnreadableSource(t *testing.T) {
	ts := []tasks.Task{task("s", "yes")}

	t.Run("no home", func(t *testing.T) {
		m := newMarker("", errors.New("no home"), nil, time.Now)
		want(t, m.Marks(ts), pagedata.MarkUnknown)
	})

	t.Run("no sessions directory", func(t *testing.T) {
		m := newMarker(t.TempDir(), nil, nil, time.Now)
		want(t, m.Marks(ts), pagedata.MarkNotRunning)
	})

	t.Run("too many records", func(t *testing.T) {
		h := newHarness(t)
		for i := 0; i <= MaxRecords; i++ {
			h.write(t, strconv.Itoa(1000+i)+".json", `{"sessionId":"x","status":"busy"}`)
		}
		want(t, h.marker().Marks(ts), pagedata.MarkUnknown)
	})

	t.Run("directory unreadable", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads a directory with no permissions")
		}
		h := newHarness(t)
		h.write(t, "600.json", `{"sessionId":"s","status":"busy"}`)
		m := h.marker()
		want(t, m.Marks(ts), pagedata.MarkWorking)
		dir := filepath.Join(h.home, "sessions")
		if err := os.Chmod(dir, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
		want(t, m.Marks(ts), pagedata.MarkUnknown)
	})

	t.Run("other agent", func(t *testing.T) {
		h := newHarness(t)
		other := task("s", "yes")
		other.Session.Agent = "codex"
		want(t, h.marker().Marks([]tasks.Task{other}), pagedata.MarkUnknown)
	})
}
