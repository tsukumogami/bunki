package watch

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/hookclient"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

const permissionRecord = `"status":"waiting","waitingFor":"permission prompt"`

// The two ways a record is without its wait while the request may still stand.
const (
	outOfWaiting = "out of waiting"
	unreadable   = "unreadable"
)

const (
	// pageReads is how far apart a page's own readings are (POLL_MS).
	pageReads = 5 * time.Second
	noPage    = time.Duration(-1)

	// longCommand is long enough that bunki shortens it, so an allow that
	// doesn't say it was read whole tells whether an answer would be taken,
	// and changes nothing.
	longCommand = 15000
)

// holding is a Loop, a page and one session, d-a, whose requests a real table
// holds. at is how far the test's clock is past its start.
type holding struct {
	*marking
	tb   *permreq.Table
	hook string

	loops  bool          // The Loop reads the record.
	page   time.Duration // When a page first does, or noPage.
	at     time.Duration
	record string
}

func newHolding(t *testing.T, loops bool, page time.Duration) *holding {
	t.Helper()
	h := &holding{marking: newMarking(t, "/ws:a"), loops: loops, page: page}
	// A socket's path has to be short, and a test's own folder may not be.
	dir, err := os.MkdirTemp("", "lull")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	h.hook = filepath.Join(dir, "hook.sock")
	ln, err := net.Listen("unix", h.hook)
	if err != nil {
		t.Fatal(err)
	}
	h.tb = permreq.New(func(context.Context, string) (string, bool) { return "d-a", true }, 0)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); h.tb.Serve(ctx, ln) }()
	t.Cleanup(func() { cancel(); <-done })

	src := transcript.Source{Home: h.HarnessHome}
	marker := marks.New(src)
	marker.SetHeld(h.tb.Card)
	marker.SetObserve(func(rd marks.Reading) { h.tb.Observe(rd.Session, rd.At, rd.Permission, rd.Out) })
	h.Status = &Status{Mark: marker.MarkRecords, LastLine: src.LastTurnLine, DialogTags: src.DialogTags, Own: func([]tasks.Task, []marks.Mark) Own {
		return Own{Sessions: map[string]Fact{"d-a": {Card: h.tb.Card("d-a"), Question: h.tb.Question("d-a")}}}
	}}
	h.reads(permissionRecord)
	return h
}

// reads has the session's record be record, or unreadable.
func (h *holding) reads(record string) {
	h.t.Helper()
	h.record = record
	switch record {
	case outOfWaiting:
		h.says(1, "s-a", busyRecord)
	case unreadable:
		file(h.t, filepath.Join(h.HarnessHome, "sessions", "1.json"), `{"sessionId":"s-a","sta`, h.now())
	default:
		h.says(1, "s-a", record)
	}
}

// raises has the session's hook bring a request, and gives its id once it's
// held.
func (h *holding) raises(tool, input string) string {
	h.t.Helper()
	conn, err := net.Dial("unix", h.hook)
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { _ = conn.Close() })
	before := h.held()
	if _, err := conn.Write([]byte(`{"v":1,"session_id":"s-a","tool_name":"` + tool + `","tool_input":` + input + "}\n")); err != nil {
		h.t.Fatal(err)
	}
	h.until("the request", func() bool { return h.held() != "" && h.held() != before })
	return h.held()
}

func (h *holding) asks() string {
	h.t.Helper()
	return h.raises("Bash", `{"command":"`+strings.Repeat("l", longCommand)+`"}`)
}

// held is the id of the request or question held, or "".
func (h *holding) held() string {
	if q := h.tb.Question("d-a"); q != nil {
		return q.ID
	}
	return h.tb.Pending("d-a")
}

// tickOnce has the Loop and the page do what falls to them now, and calls
// after, before the clock moves a Tick on.
func (h *holding) tickOnce(after func()) {
	h.t.Helper()
	if h.loops {
		h.tick()
		h.settle()
	}
	if h.page != noPage && h.at >= h.page && (h.at-h.page)%pageReads == 0 {
		h.tb.Card("d-a")
		h.tb.Observe("s-a", h.now(), h.record == permissionRecord, h.record == outOfWaiting)
	}
	after()
	h.jump(Tick)
	h.at += Tick
}

// runs lets d pass, and stops when request id is no longer held. It says how
// long that took, and when an answer to it was last refused, both from now and
// negative for never.
func (h *holding) runs(id string, d time.Duration) (closed, refused time.Duration) {
	h.t.Helper()
	closed, refused = -1, -1
	for from := h.at; h.at < from+d && closed < 0; {
		h.tickOnce(func() {
			if h.held() != id {
				closed = h.at - from
			} else if h.tb.ApplyAnswer("d-a", id, true, "") == permreq.AnswerEnded {
				refused = h.at - from
			}
		})
	}
	return closed, refused
}

// lulled is what became of a request while its record was without its wait, all
// counted from when that began: when the request was closed, and when an answer
// was last refused; negative for never.
type lulled struct{ closed, refused time.Duration }

// lullFor has bunki hold a request whose session's record is without its wait
// for so long and then has it back. The page's first reading is page into the
// lull.
func lullFor(t *testing.T, how string, long, page time.Duration, loops bool) lulled {
	t.Helper()
	const before = 2 * pageReads
	if page != noPage {
		page += before
	}
	h := newHolding(t, loops, page)
	id := h.asks()
	if closed, refused := h.runs(id, before); closed >= 0 || refused >= 0 {
		t.Fatalf("while the record waits, the request was closed after %v and refused an answer after %v", closed, refused)
	}
	h.reads(how)
	closed, refused := h.runs(id, long)
	if closed >= 0 {
		return lulled{closed, refused}
	}
	h.reads(permissionRecord)
	closed, later := h.runs(id, 2*pageReads)
	if closed >= 0 {
		closed += long
	}
	if later >= 0 {
		refused = long + later
	}
	return lulled{closed, refused}
}

// A request that's still open in its session stays open while its record is
// without the wait for one look, and takes an answer. Without the Loop, as when
// only a page reads the record, a request stays open through any lull shorter
// than the time between two of the page's readings. It does so with the Loop
// beside the page too, wherever the page's readings fall.
func TestALullKeepsARequestOpen(t *testing.T) {
	for _, how := range []string{outOfWaiting, unreadable} {
		t.Run(how, func(t *testing.T) {
			if got := lullFor(t, how, time.Second, noPage, true); got != (lulled{-1, -1}) {
				t.Errorf("for one look of the Loop: closed %v, last refused %v, want neither", got.closed, got.refused)
			}
			for _, long := range []time.Duration{time.Second, 2 * time.Second, 3 * time.Second, pageReads - Tick} {
				for page := time.Duration(0); page < pageReads; page += 750 * time.Millisecond {
					today, now := lullFor(t, how, long, page, false), lullFor(t, how, long, page, true)
					if today.closed >= 0 || now.closed >= 0 {
						t.Errorf("a lull of %v, the page reading %v into it: closed after %v without the Loop and %v with it", long, page, today.closed, now.closed)
					}
					// The next look with the wait has the request take an answer
					// again, so the Loop's makes it sooner than the page's.
					if now.refused > today.refused || now.refused >= long+time.Second {
						t.Errorf("a lull of %v, the page reading %v into it: an answer was last refused after %v without the Loop and %v with it", long, page, today.refused, now.refused)
					}
				}
			}
		})
	}
}

// A request that ended in its session is closed with no page reading, once the
// record has been without the wait for pageReads and one look more. A page's
// readings beside the Loop's never bring that under pageReads.
func TestALullThatLastsClosesTheRequest(t *testing.T) {
	for _, how := range []string{outOfWaiting, unreadable} {
		for _, page := range []time.Duration{noPage, 0, time.Second, 2 * time.Second, 3 * time.Second, 4 * time.Second} {
			got := lullFor(t, how, 4*pageReads, page, true)
			t.Logf("%s, the page's first reading %v into it: closed after %v", how, page, got.closed)
			if got.closed < pageReads || got.closed > pageReads+3*time.Second {
				t.Errorf("%s, the page's first reading %v into it: closed after %v, want %v to %v", how, page, got.closed, pageReads, pageReads+3*time.Second)
			}
		}
	}
}

// One look that finds the wait again starts the count afresh: lulls with a wait
// between them don't add up.
func TestAWaitBetweenLullsStartsAgain(t *testing.T) {
	for _, how := range []string{outOfWaiting, unreadable} {
		h := newHolding(t, true, noPage)
		id := h.asks()
		h.runs(id, 2*time.Second)
		for range 4 {
			h.reads(how)
			if closed, refused := h.runs(id, 4*time.Second); closed >= 0 || refused >= 0 {
				t.Fatalf("%s: closed after %v, an answer refused after %v, want neither", how, closed, refused)
			}
			h.reads(permissionRecord)
			if closed, _ := h.runs(id, time.Second); closed >= 0 {
				t.Fatalf("%s: closed while the record waits", how)
			}
		}
	}
}

// The next request of the same session has the whole of pageReads too, however
// long the record was without a wait for the one before. The test's clock runs
// ahead of the table's own, which so counts every reading it's given.
func TestTheNextRequestStartsAgain(t *testing.T) {
	// Each has the first request end, or about to be replaced, with the
	// record out of waiting by then.
	for name, ends := range map[string]func(h *holding, id string){
		"closed by the Loop": func(h *holding, id string) {
			if closed, _ := h.runs(id, 10*time.Second); closed < 0 {
				t.Fatal("the first request is still held")
			}
		},
		"answered on the page": func(h *holding, id string) {
			h.runs(id, 4*time.Second)
			if why := h.tb.ApplyAnswer("d-a", id, false, ""); why != "" {
				t.Fatalf("the deny = %q", why)
			}
		},
		// The page's reading has the table take the next in its place.
		"replaced by the next": func(h *holding, id string) {
			h.page = h.at + time.Second
			if closed, _ := h.runs(id, 4*time.Second); closed >= 0 {
				t.Fatalf("the first request was closed after %v", closed)
			}
			h.page = noPage
		},
	} {
		for wait := time.Duration(0); wait < time.Second; wait += Tick {
			h := newHolding(t, true, noPage)
			first := h.asks()
			h.runs(first, 2*time.Second)
			h.reads(outOfWaiting)
			ends(h, first)
			for range int(wait / Tick) {
				h.tickOnce(func() {})
			}
			second := h.asks()
			closed, _ := h.runs(second, 4*pageReads)
			if closed < pageReads || closed > pageReads+3*time.Second {
				t.Errorf("the first %s, the second %v after: closed after %v, want %v to %v", name, wait, closed, pageReads, pageReads+3*time.Second)
			}
		}
	}
}

// A question is held the same way, though its wait isn't a permission's: a lull
// under pageReads leaves it open, and one that lasts has it let go. When the
// page's reading catches a lull, the Loop's next look at the wait has the
// question take an answer again.
func TestALullKeepsAQuestionOpen(t *testing.T) {
	const question = `{"questions":[{"question":"Which one?","header":"Pick","options":[{"label":"A"},{"label":"B"}]}]}`
	h := newHolding(t, true, noPage)
	h.reads(questionRecord)
	h.tb.Viewed("d-a", "s-a")
	id := h.raises(hookclient.QuestionTool, question)
	// An answer with no picks changes nothing either.
	takes := func() bool { return h.tb.AnswerQuestion("d-a", id, nil) != permreq.AnswerEnded }
	run := func(d time.Duration) time.Duration {
		t.Helper()
		for from := h.at; h.at < from+d; {
			h.tickOnce(func() {})
			if h.held() != id {
				return h.at - Tick - from
			}
		}
		return -1
	}
	run(2 * time.Second) // Past the table's first second.
	// Caught by the page within pageReads of the question's coming, when its
	// record has been without a permission's wait for less than that.
	h.reads(outOfWaiting)
	h.page = h.at
	run(time.Second)
	h.page = noPage
	if takes() {
		t.Fatal("the page's reading out of waiting didn't mark the question ended")
	}
	h.reads(questionRecord)
	if run(time.Second); !takes() {
		t.Error("a look at the question's wait didn't have it take an answer again")
	}
	for _, long := range []time.Duration{time.Second, 2 * time.Second, pageReads - time.Second} {
		h.reads(outOfWaiting)
		if closed := run(long); closed >= 0 || !takes() {
			t.Fatalf("a lull of %v: closed after %v, takes an answer: %v", long, closed, takes())
		}
		h.reads(questionRecord)
		run(time.Second)
	}
	h.reads(outOfWaiting)
	if closed := run(4 * pageReads); closed < pageReads || closed > pageReads+3*time.Second {
		t.Errorf("closed after %v out of waiting, want %v to %v", closed, pageReads, pageReads+3*time.Second)
	}
}
