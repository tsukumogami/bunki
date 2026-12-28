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

// What the session's record can be besides one that waits: out of waiting or
// ended, which both say the wait is over, or not to be read, by itself or with
// the whole folder, which say nothing.
const (
	outOfWaiting = "out of waiting"
	ended        = "ended"
	unreadable   = "unreadable"
	unlistable   = "unlistable"
)

// And what a session's two records can be: a process that crashed leaves its
// own beside that of the one its session was resumed in.
const (
	twoRunning = "two records, neither waiting"
	twoOneAsks = "two records, one waiting on a permission"
	twoOneLost = "two records, one of them unreadable"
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
	tb     *permreq.Table
	hook   string
	marker *marks.Marker
	conn   net.Conn // of the hook that asked last

	loops bool          // The Loop reads the record.
	page  time.Duration // When a page first does, or noPage.
	at    time.Duration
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
	marker.SetObserve(marks.WhenRead(h.tb.Observe))
	h.marker = marker
	h.Status = &Status{Mark: marker.MarkRecords, LastLine: src.LastTurnLine, DialogTags: src.DialogTags, Own: func([]tasks.Task, []marks.Mark) Own {
		return Own{Sessions: map[string]Fact{"d-a": {Card: h.tb.Card("d-a"), Question: h.tb.Question("d-a")}}}
	}}
	h.reads(permissionRecord)
	if !loops {
		h.List(context.Background()) // As the page's own list does.
	}
	return h
}

// reads has the session's record be record, or one of the above.
func (h *holding) reads(record string) {
	h.t.Helper()
	sessions := filepath.Join(h.HarnessHome, "sessions")
	if err := os.RemoveAll(sessions); err != nil {
		h.t.Fatal(err)
	}
	switch record {
	case outOfWaiting:
		h.says(1, "s-a", busyRecord)
	case ended:
		folder(h.t, sessions)
	case unreadable:
		file(h.t, filepath.Join(sessions, "1.json"), `{"sessionId":"s-a","sta`, h.now())
	case twoRunning:
		h.says(1, "s-a", busyRecord)
		h.says(2, "s-a", idleRecord)
	case twoOneAsks:
		h.says(1, "s-a", permissionRecord)
		h.says(2, "s-a", busyRecord)
	case twoOneLost:
		file(h.t, filepath.Join(sessions, "1.json"), `{"sessionId":"s-a","sta`, h.now())
		h.says(2, "s-a", busyRecord)
	case unlistable:
		file(h.t, sessions, "", h.now())
	default:
		h.says(1, "s-a", record)
	}
}

// pageLooks is one look by a page: it reads the records and marks by them, as a
// route has the marker do, but by the test's clock.
func (h *holding) pageLooks() {
	h.t.Helper()
	recs := marks.Records{At: h.now()}
	dir := filepath.Join(h.HarnessHome, "sessions")
	files, err := os.ReadDir(dir)
	recs.Err = err
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(dir, f.Name()))
		recs.Status = append(recs.Status, marks.StatusRecord{Name: f.Name(), Data: data, Err: err})
	}
	h.Loop.mu.Lock()
	ts := h.known.tasks
	h.Loop.mu.Unlock()
	h.marker.MarkRecords(ts, recs, h.now())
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
	h.conn = conn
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

// asksAQuestion is asks for a question, whose record waits on that.
func (h *holding) asksAQuestion() string {
	h.t.Helper()
	h.reads(questionRecord)
	h.tb.Viewed("d-a", "s-a")
	return h.raises(hookclient.QuestionTool, `{"questions":[{"question":"Which one?","header":"Pick","options":[{"label":"A"},{"label":"B"}]}]}`)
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
		h.pageLooks()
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
			} else if h.refuses(id) {
				refused = h.at - from
			}
		})
	}
	return closed, refused
}

// refuses says whether an answer to what's held would be refused as ended. The
// one it gives, an allow that isn't said to have been read whole or no picks,
// changes nothing.
func (h *holding) refuses(id string) bool {
	if h.tb.Question("d-a") != nil {
		return h.tb.AnswerQuestion("d-a", id, nil) == permreq.AnswerEnded
	}
	return h.tb.ApplyAnswer("d-a", id, true, "") == permreq.AnswerEnded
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
// readings beside the Loop's never bring that under pageReads. A session whose
// record is gone has ended, and closes its request the same way.
func TestALullThatLastsClosesTheRequest(t *testing.T) {
	for _, how := range []string{outOfWaiting, ended} {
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
	for _, how := range []string{outOfWaiting, ended} {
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

// eachHeld runs f with a request held and with a question held, each read by the
// Loop alone and by a page alone, past the table's first second.
func eachHeld(t *testing.T, f func(t *testing.T, h *holding, id string)) {
	for _, what := range []string{"request", "question"} {
		for _, by := range []string{"the Loop", "a page"} {
			t.Run("a "+what+" read by "+by, func(t *testing.T) {
				page := noPage
				if by == "a page" {
					page = 0
				}
				h := newHolding(t, by == "the Loop", page)
				ask := h.asks
				if what == "question" {
					ask = h.asksAQuestion
				}
				id := ask()
				if closed, refused := h.runs(id, 2*pageReads); closed >= 0 || refused >= 0 {
					t.Fatalf("while the record waits: closed after %v, refused an answer after %v", closed, refused)
				}
				f(t, h, id)
			})
		}
	}
}

// However long the record can't be read, by itself or with its folder, what's
// held stays open and takes an answer: that's no sign that it was answered. It
// goes with its hook.
func TestARecordThatCantBeReadClosesNothing(t *testing.T) {
	for _, how := range []string{unreadable, unlistable} {
		t.Run(how, func(t *testing.T) {
			eachHeld(t, func(t *testing.T, h *holding, id string) {
				h.reads(how)
				if closed, refused := h.runs(id, 12*pageReads); closed >= 0 || refused >= 0 {
					t.Fatalf("closed after %v, refused an answer after %v, want neither", closed, refused)
				}
				_ = h.conn.Close()
				h.until("it to go with its hook", func() bool { return h.held() == "" })
			})
		})
	}
}

// While another file in the folder can't be read, a session with no record may
// be that file's, so what it had asked stays until its hook goes, which it does
// when the session has ended.
func TestAStrayFileKeepsAnEndedSessionsRequest(t *testing.T) {
	eachHeld(t, func(t *testing.T, h *holding, id string) {
		h.reads(ended)
		file(t, filepath.Join(h.HarnessHome, "sessions", "7.json"), `{"sess`, h.now())
		if closed, refused := h.runs(id, 12*pageReads); closed >= 0 || refused >= 0 {
			t.Fatalf("closed after %v, refused an answer after %v, want neither", closed, refused)
		}
		_ = h.conn.Close()
		h.until("it to go with its hook", func() bool { return h.held() == "" })
	})
}

// A reading that couldn't be read doesn't start the count again either: the
// second reading out of waiting closes what's held, however many of those came
// since the first.
func TestAnUnreadableReadingBetweenTwoThatCount(t *testing.T) {
	eachHeld(t, func(t *testing.T, h *holding, id string) {
		h.reads(outOfWaiting)
		for from := h.at; !h.refuses(id); h.tickOnce(func() {}) {
			if h.at-from > 2*pageReads {
				t.Fatal("no reading out of waiting counted")
			}
		}
		h.reads(unreadable)
		if closed, _ := h.runs(id, 3*pageReads); closed >= 0 {
			t.Fatalf("closed after %v of a record that can't be read", closed)
		}
		if !h.refuses(id) {
			t.Error("a record that can't be read had it take an answer again")
		}
		h.reads(outOfWaiting)
		if closed, _ := h.runs(id, pageReads+time.Second); closed < 0 {
			t.Error("the second reading out of waiting didn't close it")
		}
	})
}

// The Loop's 5 seconds are of looks that read the record. The time others take
// up is left out, whether they come in one stretch or between the rest.
func TestUnreadableLooksDontFillTheLull(t *testing.T) {
	for name, asks := range map[string]func(*holding) string{"a request": (*holding).asks, "a question": (*holding).asksAQuestion} {
		t.Run(name+", one stretch", func(t *testing.T) {
			h := newHolding(t, true, noPage)
			id := asks(h)
			h.runs(id, 2*time.Second)
			h.reads(outOfWaiting)
			h.runs(id, 2*time.Second)
			h.reads(unreadable)
			h.runs(id, 4*pageReads)
			h.reads(outOfWaiting)
			// Looks at 0 and 1 seconds, and then the rest of the 5 from here.
			closed, refused := h.runs(id, 2*pageReads)
			if first := pageReads - 2*time.Second; closed < first || closed > first+3*time.Second {
				t.Errorf("closed %v after the record could be read again, and last refused an answer after %v, want it closed after %v to %v",
					closed, refused, first, first+3*time.Second)
			}
		})
		t.Run(name+", every other look", func(t *testing.T) {
			h := newHolding(t, true, noPage)
			id := asks(h)
			h.runs(id, 2*time.Second)
			closed := time.Duration(-1)
			from := h.at
			for i := 0; closed < 0 && h.at-from < 6*pageReads; i++ {
				h.reads([]string{outOfWaiting, unreadable}[i%2])
				if after, _ := h.runs(id, time.Second); after >= 0 {
					closed = h.at - from
				}
			}
			// 5 seconds of good looks take 10, and the next good one is 2 later.
			if want := 2*pageReads + 2*time.Second; closed < want-time.Second || closed > want+2*time.Second {
				t.Errorf("closed after %v with every other look failing, want about %v", closed, want)
			}
		})
	}
}

// The 5 seconds start when a look has read the record, not when it began. A look
// that hangs while the record still waits, and reads it just after the wait is
// gone, leaves the request the whole of them.
func TestAHungLookDoesntFillTheLull(t *testing.T) {
	for name, asks := range map[string]func(*holding) string{"a request": (*holding).asks, "a question": (*holding).asksAQuestion} {
		t.Run(name, func(t *testing.T) {
			h := newHolding(t, true, noPage)
			id := asks(h)
			h.runs(id, 2*time.Second)
			release := hangAt(h.clocked, h.HarnessHome)
			h.stepWith("the harness", 8*time.Second)
			h.reads(outOfWaiting)
			release()
			h.settle()
			if closed, _ := h.runs(id, 3*pageReads); closed < pageReads || closed > pageReads+4*time.Second {
				t.Errorf("closed %v after the look that hung came back, want %v to %v", closed, pageReads, pageReads+4*time.Second)
			}
		})
	}
}

// With two records of a session that both read, a request is closed when neither
// waits on a permission, and the session's next one is held in its place. While
// one does, whichever it is, the request may be the one it waits on, and stays.
func TestASessionWithTwoRecords(t *testing.T) {
	for _, by := range []string{"the Loop", "a page"} {
		t.Run("read by "+by, func(t *testing.T) {
			page := noPage
			if by == "a page" {
				page = 0
			}
			h := newHolding(t, by == "the Loop", page)
			id := h.asks()
			h.reads(twoOneAsks)
			if closed, refused := h.runs(id, 12*pageReads); closed >= 0 || refused >= 0 {
				t.Fatalf("%s: closed after %v, refused an answer after %v, want neither", twoOneAsks, closed, refused)
			}
			h.reads(twoRunning)
			if closed, _ := h.runs(id, 3*pageReads); closed < 0 {
				t.Fatalf("%s: still held after %v", twoRunning, 3*pageReads)
			}
			h.reads(twoOneAsks)
			h.asks() // Fails when it isn't held.
		})
	}
}

// The same goes for a session with two records: each look that finds one of them
// waiting on a permission starts the count again, so the moments when neither
// does don't add up, however many there are.
func TestAWaitBetweenLullsOfTwoRecordsStartsAgain(t *testing.T) {
	t.Run("read by the Loop", func(t *testing.T) {
		h := newHolding(t, true, noPage)
		id := h.asks()
		h.reads(twoOneAsks)
		h.runs(id, 2*time.Second)
		for i := range 20 {
			h.reads(twoRunning)
			if closed, _ := h.runs(id, time.Second); closed >= 0 {
				t.Fatalf("closed in lull %d of one look each", i+1)
			}
			h.reads(twoOneAsks)
			if closed, _ := h.runs(id, time.Second); closed >= 0 {
				t.Fatalf("closed while a record waits, after lull %d", i+1)
			}
		}
	})
	t.Run("read by a page", func(t *testing.T) {
		h := newHolding(t, false, 0)
		id := h.asks()
		h.reads(twoOneAsks)
		h.runs(id, 2*pageReads)
		for i := range 4 {
			// One reading of the page's falls in the lull, and 12 in the wait.
			h.reads(twoRunning)
			if closed, _ := h.runs(id, pageReads); closed >= 0 {
				t.Fatalf("closed in lull %d of one reading each", i+1)
			}
			h.reads(twoOneAsks)
			if closed, _ := h.runs(id, 12*pageReads); closed >= 0 {
				t.Fatalf("closed while a record waits, after lull %d", i+1)
			}
		}
	})
}

// A record the Loop has read as the session's and can't read any more may be the
// one that waits, so a good one beside it closes nothing. That's as far as it
// goes, on purpose: a file nobody has read could be any session's, and a session
// with a good record goes by that. A page keeps nothing of earlier reads, so to
// it every unreadable file is such a one.
func TestAGoodRecordBesideAnUnreadableOne(t *testing.T) {
	h := newHolding(t, true, noPage)
	id := h.asks()
	h.reads(twoOneAsks)
	h.runs(id, 2*time.Second)
	h.reads(twoOneLost)
	if closed, refused := h.runs(id, 12*pageReads); closed >= 0 || refused >= 0 {
		t.Fatalf("%s: closed after %v, refused an answer after %v, want neither", twoOneLost, closed, refused)
	}

	for by, page := range map[string]time.Duration{"the Loop": noPage, "a page": 0} {
		h = newHolding(t, page == noPage, page)
		id = h.asks()
		h.runs(id, 2*time.Second)
		h.reads(outOfWaiting)
		file(t, filepath.Join(h.HarnessHome, "sessions", "7.json"), `{"sess`, h.now())
		if closed, _ := h.runs(id, 3*pageReads); closed < pageReads {
			t.Errorf("beside a file nobody has read, read by %s: closed after %v, want it closed after %v or a little more", by, closed, pageReads)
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
	h := newHolding(t, true, noPage)
	id := h.asksAQuestion()
	takes := func() bool { return !h.refuses(id) }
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
