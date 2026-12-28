package permreq

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/offreal"
)

// scripted builds the stand-in for Claude Code once, under the name a launch
// needs. No test here starts a real one.
var scripted = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "permreq")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "claude")
	out, err := exec.Command("go", "build", "-o", path, "github.com/tsukumogami/bunki/core/tools/fakeclaude").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, out)
	}
	return path, nil
})

func TestMain(m *testing.M) {
	os.Exit(offreal.Run(func() int {
		code := m.Run()
		if path, err := scripted(); err == nil {
			_ = os.RemoveAll(filepath.Dir(path))
		}
		return code
	}))
}

// testClock is a time of day a test moves.
type testClock struct{ at atomic.Int64 }

func (c *testClock) now() time.Time          { return time.Unix(0, c.at.Load()) }
func (c *testClock) advance(d time.Duration) { c.at.Add(int64(d)) }

func hosted() (*Hosted, *testClock) {
	c := &testClock{}
	c.at.Store(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC).UnixNano())
	h := NewHosted(c.now)
	h.check = time.Millisecond
	return h, c
}

// words numbers the words of every window.
var words atomic.Int64

// says is a window's next word, about a session it first gives the holder in /w.
// So it can't show what a word for a session the holder doesn't have does.
func says(h *Hosted, window, task string, open bool) {
	h.mu.Lock()
	h.session(task).workspaces = []string{"/w"}
	h.mu.Unlock()
	h.Viewed(View{Workspace: "/w", Task: task, Window: window, Word: words.Add(1), Open: open})
}

// until waits for a condition another goroutine brings about.
func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(200 * time.Microsecond) {
		if time.Now().After(end) {
			t.Fatalf("%s didn't happen", what)
		}
	}
}

// openIDs are the ids of a session's open requests, those without a card
// included.
func openIDs(h *Hosted, task string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var ids []string
	if s := h.sessions[task]; s != nil {
		for _, r := range s.requests {
			if r.isOpen() {
				ids = append(ids, r.id)
			}
		}
	}
	return ids
}

// asking is one request put to an Answerer without a process.
type asking struct {
	end    context.CancelCauseFunc
	answer chan child.Answer
}

// ask puts a request to an Answerer as child does and returns once it's held.
func ask(t *testing.T, h *Hosted, task string, answer child.Answerer, tool, input string) asking {
	t.Helper()
	before := len(openIDs(h, task))
	ctx, end := context.WithCancelCause(context.Background())
	a := asking{end, make(chan child.Answer, 1)}
	go func() {
		got := answer(ctx, child.Request{ID: "theirs", Tool: tool, Input: json.RawMessage(input)})
		got.Handed(ctx.Err() == nil)
		a.answer <- got
	}()
	until(t, "the request being held", func() bool { return len(openIDs(h, task)) == before+1 })
	return a
}

func (a asking) get(t *testing.T) child.Answer {
	t.Helper()
	select {
	case got := <-a.answer:
		return got
	case <-time.After(20 * time.Second):
		t.Fatal("no answer came")
		return child.Answer{}
	}
}

const ls = `{"command":"ls"}`

// stage is a session with the scripted child as its process.
type stage struct {
	h     *Hosted
	clock *testClock
	c     child.Child
	lines chan Line
	log   string
	// handed counts what each request's Handed was told, by child's id.
	mu     sync.Mutex
	handed map[string]int
	// stuck, when set, keeps child from queueing a reply until it's closed.
	stuck chan struct{}
}

func newStage(t *testing.T) *stage {
	t.Helper()
	path, err := scripted()
	if err != nil {
		t.Fatal(err)
	}
	program, err := child.NewProgram(path)
	if err != nil {
		t.Fatal(err)
	}
	const id = "6f1c2a34-0000-4000-8000-000000000224"
	session, err := niwarun.NewSessionID(id)
	if err != nil {
		t.Fatal(err)
	}
	s := &stage{lines: make(chan Line, 2*MaxHosted), log: filepath.Join(t.TempDir(), "log"), handed: map[string]int{}}
	s.h, s.clock = hosted()
	answer := s.h.Answerer("d1", func(l Line) { s.lines <- l })
	counted := func(ctx context.Context, req child.Request) child.Answer {
		a := answer(ctx, req)
		s.mu.Lock()
		stuck := s.stuck
		s.mu.Unlock()
		if stuck != nil {
			<-stuck
		}
		handed := a.Handed
		a.Handed = func(sent bool) {
			s.mu.Lock()
			s.handed[req.ID]++
			s.mu.Unlock()
			handed(sent)
		}
		return a
	}
	s.c, err = child.Start(child.Launch{
		Folder:  t.TempDir(),
		Program: program,
		Args:    []string{"--session-id", id, "--fake-log", s.log},
		Env:     []string{"HOME=/nonexistent", "PATH=/usr/bin:/bin"},
	}, session, child.Own{Credential: "the-credential", PluginFolder: filepath.Join(t.TempDir(), "plugin")}, counted)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.c.EndNow(context.Background()) })
	return s
}

func (s *stage) send(t *testing.T, msg string) {
	t.Helper()
	if err := s.c.Send(msg); err != nil {
		t.Fatal(err)
	}
}

func (s *stage) line(t *testing.T) Line {
	t.Helper()
	select {
	case l := <-s.lines:
		return l
	case <-time.After(20 * time.Second):
		t.Fatal("no line came")
		return Line{}
	}
}

// card waits for the session's card.
func (s *stage) card(t *testing.T) *pagedata.Card {
	t.Helper()
	var c *pagedata.Card
	until(t, "a card", func() bool { c = s.h.Card("d1"); return c != nil })
	return c
}

// replies ends the process and returns the reply it read to each request.
func (s *stage) replies(t *testing.T) map[string]map[string]any {
	t.Helper()
	if err := s.c.End(context.Background()); err != nil {
		t.Fatal(err)
	}
	return readReplies(t, s.log)
}

func readReplies(t *testing.T, path string) map[string]map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]map[string]any{}
	in := bufio.NewScanner(bytes.NewReader(b))
	in.Buffer(nil, 4<<20)
	for in.Scan() {
		var l struct {
			Type     string `json:"type"`
			Response struct {
				ID       string         `json:"request_id"`
				Response map[string]any `json:"response"`
			} `json:"response"`
		}
		if json.Unmarshal(in.Bytes(), &l) == nil && l.Type == "control_response" {
			if got[l.Response.ID] != nil {
				t.Errorf("%s was answered twice", l.Response.ID)
			}
			got[l.Response.ID] = l.Response.Response
		}
	}
	return got
}

// Every way a request can end, with the scripted child as the session: what
// the session reads and what the line says. Only a person's allow allows.
func TestHostedEndings(t *testing.T) {
	t.Parallel()
	click := func(allow bool) func(*testing.T, *stage) {
		return func(t *testing.T, s *stage) {
			if got := s.h.ApplyAnswer(t.Context(), "d1", s.card(t).ID, allow, ""); got != "" {
				t.Errorf("the click gave %q", got)
			}
		}
	}
	refuse := func(why Why, closing bool) func(*testing.T, *stage) {
		return func(t *testing.T, s *stage) {
			s.card(t)
			s.h.Refuse("d1", why, closing)
			if len(s.lines) != 1 {
				t.Error("Refuse returned before the line was written")
			}
		}
	}
	const tooManyOpen = "too many open" // starts with MaxHosted requests held
	for _, tc := range []struct {
		name    string
		message string
		closed  bool // nobody has the conversation open
		act     func(*testing.T, *stage)
		outcome string
		reason  Why
		label   string // of the reply; "" for no reply
		told    string // part of a deny's message
	}{
		{"a person allows", "permission", false, click(true), "allowed", "", "user_temporary", ""},
		{"a person denies", "permission", false, click(false), "denied", "", "user_reject", DenyMessage},
		{"not open", "permission", true, func(t *testing.T, s *stage) {
			until(t, "the request", func() bool { return len(openIDs(s.h, "d1")) == 1 })
			s.clock.advance(NotOpenWait)
		}, "refused", "not_open", "config", "Nobody had"},
		{"left", "permission", false, func(t *testing.T, s *stage) {
			s.card(t)
			says(s.h, "w", "d1", false)
			s.clock.advance(LeftWait)
		}, "refused", "left", "config", "The person left"},
		{"nobody answers", "permission", false, func(t *testing.T, s *stage) {
			s.card(t)
			s.clock.advance(AnswerWait)
		}, "refused", "no_answer", "config", "Nobody answered"},
		{"interrupted", "permission", false, refuse(WhyInterrupted, false), "refused", "interrupted", "config", "interrupted"},
		{"stopped or ended", "permission", false, refuse(WhyStopped, true), "refused", "stopped", "config", "stopped or ended"},
		{"bunki closed", "permission", false, refuse(WhyBunkiClosed, true), "refused", "bunki_closed", "config", "stopped or ended"},
		{"withdrawn", "race 20ms", false, func(*testing.T, *stage) {}, "withdrawn", "", "", ""},
		{"the process is gone", "permission", false, func(t *testing.T, s *stage) {
			s.card(t)
			if err := s.c.EndNow(context.Background()); err != nil {
				t.Fatal(err)
			}
		}, "refused", "exited", "", ""},
		{"a reply that can't be written", "stop reading", false, func(t *testing.T, s *stage) {
			c := s.card(t)
			if got := s.h.ApplyAnswer(t.Context(), "d1", c.ID, true, ShownDigest(c.FullText)); got != "" {
				t.Errorf("the click gave %q", got)
			}
		}, "allowed", "", "", ""},
		{tooManyOpen, "permission", false, func(*testing.T, *stage) {}, "refused", "cannot_show", "config", "too many"},
		{"two keys that read as one", "two keys", false, func(*testing.T, *stage) {}, "refused", "cannot_show", "config", "couldn't show"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t)
			if !tc.closed {
				says(s.h, "w", "d1", true)
			}
			if tc.name == tooManyOpen {
				s.h.mu.Lock()
				for range MaxHosted {
					s.h.sessions["d1"].requests = append(s.h.sessions["d1"].requests, &hostedRequest{raised: s.h.time(), seen: true, claimed: make(chan struct{})})
				}
				s.h.mu.Unlock()
			}
			s.send(t, tc.message)
			tc.act(t, s)
			l := s.line(t)
			if l.Outcome != tc.outcome || l.Reason != tc.reason || l.ID == "" || l.Tool == "" || l.At.IsZero() {
				t.Errorf("the line is %+v, want %s %s", l, tc.outcome, tc.reason)
			}
			items := s.h.Lines("d1")
			if len(items) != 1 || items[0].ID != "request-"+l.ID || items[0].Outcome != tc.outcome || items[0].Reason != string(tc.reason) {
				t.Errorf("the conversation says %+v", items)
			}
			replies := s.replies(t)
			if tc.label == "" {
				if len(replies) != 0 {
					t.Errorf("the session read %v", replies)
				}
				return
			}
			if len(replies) != 1 {
				t.Fatalf("the session read %v, want one reply", replies)
			}
			for _, r := range replies {
				if allowed := r["behavior"] == "allow"; allowed != (tc.outcome == "allowed") || r["decisionClassification"] != tc.label {
					t.Errorf("the session read %v", r)
				}
				told, _ := r["message"].(string)
				if !strings.Contains(told, tc.told) {
					t.Errorf("the session was told %q, want %q in it", told, tc.told)
				}
				if tc.label == "config" && (!strings.Contains(told, "Go on without") || !strings.HasSuffix(told, "or end the turn and say what you need.")) {
					t.Errorf("the session was told %q, with no advice", told)
				}
			}
		})
	}
}

// A click and Claude Code taking the request back at once: one of them wins,
// and what the click is told, the line and the session agree on which.
func TestHostedClickAgainstCancel(t *testing.T) {
	t.Parallel()
	const rounds = 300
	s := newStage(t)
	says(s.h, "w", "d1", true)
	// Each round moves the cancel toward the side that lost, so the two stay
	// close on a machine of any speed.
	delay := time.Millisecond
	outcomes := make([]string, rounds)
	for i := range rounds {
		s.send(t, "race "+delay.String())
		clicked := AnswerEnded
		var l Line
		for l.ID == "" {
			if c := s.h.Card("d1"); c != nil {
				clicked = s.h.ApplyAnswer(t.Context(), "d1", c.ID, true, "")
				l = s.line(t)
				break
			}
			select {
			case l = <-s.lines:
			case <-time.After(20 * time.Microsecond):
			}
		}
		if (clicked == "") != (l.Outcome == pagedata.OutcomeAllowed) || clicked == AnswerEnded && l.Outcome != pagedata.OutcomeWithdrawn {
			t.Fatalf("round %d: the click gave %q and the line says %s %s", i, clicked, l.Outcome, l.Reason)
		}
		outcomes[i] = l.Outcome
		if clicked == "" {
			delay = delay * 3 / 4
		} else {
			delay = delay*5/4 + 10*time.Microsecond
		}
	}
	replies := s.replies(t)
	won := map[string]int{}
	for i, outcome := range outcomes {
		won[outcome]++
		id := fmt.Sprintf("request-%d-0", i+1)
		if r := replies[id]; (r != nil) != (outcome == pagedata.OutcomeAllowed) || r != nil && r["behavior"] != "allow" {
			t.Errorf("round %d: the line says %s and the session read %v", i, outcome, r)
		}
		if s.handed[id] != 1 {
			t.Errorf("round %d: Handed was called %d times", i, s.handed[id])
		}
	}
	if len(won) != 2 {
		t.Errorf("only one side ever won: %v", won)
	}
	t.Logf("%v", won)
}

// Refusing and then ending: the process reads both refusals before its input
// closes.
func TestHostedRefuseThenEnd(t *testing.T) {
	t.Parallel()
	s := newStage(t)
	says(s.h, "w", "d1", true)
	s.send(t, "two")
	until(t, "both requests", func() bool { return len(openIDs(s.h, "d1")) == 2 })
	s.h.Refuse("d1", WhyStopped, true)
	replies := s.replies(t)
	if len(replies) != 2 {
		t.Fatalf("the session read %v, want two refusals", replies)
	}
	for id, r := range replies {
		if r["behavior"] != "deny" || r["message"] != refusals[WhyStopped] || r["decisionClassification"] != "config" {
			t.Errorf("%s was answered %v", id, r)
		}
	}
}

func TestHostedRefusesWhileClosing(t *testing.T) {
	t.Parallel()
	h, _ := hosted()
	says(h, "w", "d1", true)
	old := h.Answerer("d1", nil)
	req := child.Request{Tool: "Bash", Input: json.RawMessage(ls)}
	refused := func(answer child.Answerer, why Why) {
		t.Helper()
		a := answer(context.Background(), req)
		a.Handed(true)
		if a.Allow || a.ByPerson || a.Message != refusals[why] {
			t.Errorf("answered %+v, want a refusal for %s", a, why)
		}
	}
	h.Refuse("d1", WhyInterrupted, false)
	first := ask(t, h, "d1", old, "Bash", ls) // an interrupt refuses nothing after it
	h.Refuse("d1", WhyBunkiClosed, true)
	first.get(t)
	refused(old, WhyBunkiClosed)
	next := h.Answerer("d1", nil)
	second := ask(t, h, "d1", next, "Bash", ls)
	refused(old, WhyBunkiClosed) // the process before stays refused
	if got := h.ApplyAnswer(t.Context(), "d1", h.Card("d1").ID, true, ""); got != "" {
		t.Errorf("the click gave %q", got)
	}
	if a := second.get(t); !a.Allow || !a.ByPerson || a.Input != nil {
		t.Errorf("answered %+v", a)
	}
	h.Refuse("nobody", WhyStopped, true)
}

// An allow holds the call's own input and nothing that would allow another:
// the same call made again asks again.
func TestHostedAllowsOneCall(t *testing.T) {
	t.Parallel()
	s := newStage(t)
	says(s.h, "w", "d1", true)
	var ids []string
	for range 2 {
		s.send(t, "permission")
		id := s.card(t).ID
		if got := s.h.ApplyAnswer(t.Context(), "d1", id, true, ""); got != "" {
			t.Fatalf("the click gave %q", got)
		}
		ids = append(ids, id)
		if got := s.h.ApplyAnswer(t.Context(), "d1", id, true, ""); got != AnswerEnded {
			t.Errorf("a second click gave %q", got)
		}
	}
	if ids[0] == ids[1] {
		t.Error("the same call made again got no request of its own")
	}
	replies := s.replies(t)
	want := map[string]any{"behavior": "allow", "updatedInput": map[string]any{"command": "ls"}, "decisionClassification": "user_temporary"}
	for _, r := range replies {
		if !reflect.DeepEqual(r, want) {
			t.Errorf("the session read %v, want %v", r, want)
		}
	}
	if len(replies) != 2 {
		t.Errorf("the session read %d replies", len(replies))
	}
}

func TestHostedShortenedNeedsDigest(t *testing.T) {
	t.Parallel()
	h, _ := hosted()
	says(h, "w", "d1", true)
	answer := h.Answerer("d1", nil)
	long := `{"command":"` + strings.Repeat("z", 3000) + `"}`
	a := ask(t, h, "d1", answer, "Bash", long)
	c := h.Card("d1")
	for _, digest := range []string{"", ShownDigest(c.Text)} {
		if got := h.ApplyAnswer(t.Context(), "d1", c.ID, true, digest); got != AnswerNotShown {
			t.Errorf("an allow with %q gave %q", digest, got)
		}
	}
	if h.Card("d1") == nil || len(h.Lines("d1")) != 0 {
		t.Error("a refused allow ended the request")
	}
	if got := h.ApplyAnswer(t.Context(), "d1", c.ID, true, ShownDigest(c.FullText)); got != "" || !a.get(t).Allow {
		t.Errorf("an allow with the whole text's digest gave %q", got)
	}
	a = ask(t, h, "d1", answer, "Bash", long)
	if got := h.ApplyAnswer(t.Context(), "d1", h.Card("d1").ID, false, ""); got != "" || a.get(t).Allow {
		t.Errorf("a deny with no digest gave %q", got)
	}
}

// A request whose conversation isn't open has no card and can't be answered;
// opening the conversation in time gives it one.
func TestHostedNotOpen(t *testing.T) {
	t.Parallel()
	h, clock := hosted()
	lines := make(chan Line, 9)
	answer := h.Answerer("d1", func(l Line) { lines <- l })
	hidden := func() {
		t.Helper()
		if h.Card("d1") != nil {
			t.Error("a request nobody could see has a card")
		}
		if got := h.ApplyAnswer(t.Context(), "d1", openIDs(h, "d1")[0], true, ""); got != AnswerEnded {
			t.Errorf("an answer to it gave %q", got)
		}
	}

	a := ask(t, h, "d1", answer, "Bash", ls)
	hidden()
	clock.advance(NotOpenWait - time.Millisecond)
	hidden()
	says(h, "w", "d1", true)
	if h.Card("d1") == nil {
		t.Fatal("no card once the conversation opened")
	}
	says(h, "w", "d1", false)
	clock.advance(NotOpenWait)
	if h.Card("d1") == nil {
		t.Error("a request the person saw goes by the wait for one who left")
	}
	h.ApplyAnswer(t.Context(), "d1", h.Card("d1").ID, false, "")
	a.get(t)
	<-lines

	for cause, want := range map[error]string{child.ErrWithdrawn: pagedata.OutcomeWithdrawn, child.ErrExited: pagedata.OutcomeRefused} {
		a := ask(t, h, "d1", answer, "Bash", ls)
		hidden()
		a.end(cause)
		a.get(t)
		if l := <-lines; l.Outcome != want {
			t.Errorf("after %v the line says %s", cause, l.Outcome)
		}
	}

	a = ask(t, h, "d1", answer, "Bash", ls)
	clock.advance(NotOpenWait)
	if got := a.get(t); got.Allow || got.Message != refusals[pagedata.RefusedNotOpen] {
		t.Errorf("answered %+v", got)
	}
}

// Three requests open: all of them stand or fall by the same limits.
func TestHostedLimits(t *testing.T) {
	t.Parallel()
	begin := func(t *testing.T) (*Hosted, *testClock, []asking) {
		h, clock := hosted()
		says(h, "w", "d1", true)
		answer := h.Answerer("d1", nil)
		var as []asking
		for range 3 {
			as = append(as, ask(t, h, "d1", answer, "Bash", ls))
		}
		return h, clock, as
	}
	allRefused := func(t *testing.T, h *Hosted, as []asking, why Why) {
		t.Helper()
		if h.Card("d1") != nil {
			t.Error("a card stayed")
		}
		for _, a := range as {
			if got := a.get(t); got.Allow || got.Message != refusals[why] {
				t.Errorf("answered %+v, want a refusal for %s", got, why)
			}
		}
	}
	allAnswerable := func(t *testing.T, h *Hosted, as []asking) {
		t.Helper()
		time.Sleep(10 * time.Millisecond) // several looks at the clock
		ids := openIDs(h, "d1")
		if len(ids) != len(as) {
			t.Fatalf("%d are open, want %d", len(ids), len(as))
		}
		for _, id := range ids {
			if got := h.ApplyAnswer(t.Context(), "d1", id, true, ""); got != "" {
				t.Errorf("a click gave %q", got)
			}
		}
		for _, a := range as {
			if !a.get(t).Allow {
				t.Error("one wasn't allowed")
			}
		}
	}
	t.Run("59 seconds after leaving", func(t *testing.T) {
		h, clock, as := begin(t)
		says(h, "w", "d1", false)
		clock.advance(LeftWait - time.Second)
		allAnswerable(t, h, as)
	})
	t.Run("60 seconds after leaving", func(t *testing.T) {
		h, clock, as := begin(t)
		says(h, "w", "d1", false)
		clock.advance(LeftWait)
		allRefused(t, h, as, pagedata.RefusedLeft)
	})
	t.Run("back at 59 seconds", func(t *testing.T) {
		h, clock, as := begin(t)
		says(h, "w", "d1", false)
		clock.advance(LeftWait - time.Second)
		says(h, "w", "d1", true)
		clock.advance(LeftWait)
		allAnswerable(t, h, as)
	})
	t.Run("left by opening another", func(t *testing.T) {
		h, clock, as := begin(t)
		says(h, "w", "d2", true)
		clock.advance(LeftWait)
		allRefused(t, h, as, pagedata.RefusedLeft)
	})
	t.Run("left in one window of two", func(t *testing.T) {
		h, clock, as := begin(t)
		says(h, "other", "d1", true)
		says(h, "w", "d1", false)
		clock.advance(LeftWait)
		allAnswerable(t, h, as)
	})
	t.Run("back too late", func(t *testing.T) {
		h, clock, as := begin(t)
		says(h, "w", "d1", false)
		clock.advance(LeftWait)
		says(h, "w", "d1", true)
		allRefused(t, h, as, pagedata.RefusedLeft)
	})
	t.Run("just under 10 minutes", func(t *testing.T) {
		h, clock, as := begin(t)
		clock.advance(AnswerWait - time.Second)
		allAnswerable(t, h, as)
	})
	t.Run("10 minutes", func(t *testing.T) {
		h, clock, as := begin(t)
		clock.advance(AnswerWait)
		allRefused(t, h, as, pagedata.RefusedNoAnswer)
	})
	// A time with a monotonic part, which prints as "m=", is compared by that
	// alone, and it stands still while the machine sleeps.
	if at := NewHosted(nil).time().String(); strings.Contains(at, "m=") {
		t.Errorf("the holder's time is %s", at)
	}
	// Nothing looks at the clock by itself here, as while the machine sleeps,
	// so the click is what finds the limit has passed.
	t.Run("asleep past a limit", func(t *testing.T) {
		for _, left := range []bool{true, false} {
			h, clock := hosted()
			h.check = time.Hour
			says(h, "w", "d1", true)
			a := ask(t, h, "d1", h.Answerer("d1", nil), "Bash", ls)
			id := h.Card("d1").ID
			if left {
				says(h, "w", "d1", false)
			}
			clock.advance(time.Hour)
			if got := h.ApplyAnswer(t.Context(), "d1", id, true, ""); got != AnswerEnded {
				t.Errorf("a click after the sleep gave %q", got)
			}
			if a.get(t).Allow {
				t.Error("a call was allowed after its limit")
			}
		}
	})
}

func TestHostedWorkspaces(t *testing.T) {
	t.Parallel()
	h, _ := hosted()
	is := func(when string, want ...string) {
		t.Helper()
		h.mu.Lock()
		defer h.mu.Unlock()
		for _, id := range []string{"d1", "d2", "d3"} {
			if h.isOpen(id) != slices.Contains(want, id) {
				t.Errorf("%s, %s open is %v", when, id, h.isOpen(id))
			}
		}
	}
	says(h, "a", "d1", true)
	says(h, "b", "d2", true)
	is("with one open in each window", "d1", "d2")
	says(h, "a", "d3", false)
	says(h, "a", "d2", false)
	is("after a left that names another", "d1", "d2")
	says(h, "a", "d3", true)
	is("after another opened in its place", "d3", "d2")
	says(h, "a", "d2", true)
	says(h, "b", "d2", false)
	is("while the other window still has it open", "d2")
	says(h, "a", "d2", false)
	is("after both left")
}

// The same call reads the same on either holder's card.
func TestHostedCardMatchesTable(t *testing.T) {
	tb, path := table(t)
	h, _ := hosted()
	tb.SetDataDir("/data/bunki", "")
	h.SetDataDir("/data/bunki", "")
	says(h, "w", "d1", true)
	answer := h.Answerer("d1", nil)
	for name, call := range map[string][2]string{
		"a command":                     {"Bash", ls},
		"a long command":                {"Bash", `{"command":"` + strings.Repeat("z", 3000) + `"}`},
		"a command outside the sandbox": {"Bash", `{"command":"make","dangerouslyDisableSandbox":true}`},
		"a command with more to it":     {"Bash", `{"command":"make","description":"build","timeout":5,"run_in_background":true,"x":1}`},
		"a write with more to it":       {"Write", `{"file_path":"/w/b","content":"hello","mode":"0777"}`},
		"an edit":                       {"Edit", `{"file_path":"/w/a.go","old_string":"x","new_string":"y"}`},
		"a write":                       {"Write", `{"file_path":"/w/b","content":"\u202ehello"}`},
		"another tool":                  {"WebFetch", `{"url":"https://example.com"}`},
		"a call naming bunki's files":   {"Bash", `{"command":"rm -r /data/bunki"}`},
	} {
		conn := raise(t, path, "s1", call[0], call[1])
		waitCard(t, tb, "d1")
		a := ask(t, h, "d1", answer, call[0], call[1])
		theirs, ours := *tb.Card("d1"), *h.Card("d1")
		if ours.ID == "" || ours.RaisedAt == "" {
			t.Errorf("%s: the card is %+v", name, ours)
		}
		theirs.ID, theirs.RaisedAt, ours.ID, ours.RaisedAt = "", "", "", ""
		if ours != theirs {
			t.Errorf("%s: the card is %+v, want %+v", name, ours, theirs)
		}
		if (name == "a call naming bunki's files") != ours.TouchesBunki || (name == "a long command") != ours.Shortened {
			t.Errorf("%s: the card is %+v", name, ours)
		}
		_ = conn.Close()
		waitNoCard(t, tb, "d1")
		h.Refuse("d1", WhyInterrupted, false)
		a.get(t)
	}
}

// The card is the oldest open request's, and each request that gets one or ends
// counts as a change.
func TestHostedCardAndChanges(t *testing.T) {
	t.Parallel()
	h, _ := hosted()
	says(h, "w", "d1", true)
	answer := h.Answerer("d1", nil)
	a := ask(t, h, "d1", answer, "Bash", `{"command":"first"}`)
	b := ask(t, h, "d1", answer, "Bash", `{"command":"second"}`)
	if c := h.Card("d1"); c == nil || c.Text != "first" || h.Changes() != 2 {
		t.Fatalf("the card is %+v after %d changes", c, h.Changes())
	}
	h.ApplyAnswer(t.Context(), "d1", h.Card("d1").ID, true, "")
	a.get(t)
	if c := h.Card("d1"); c == nil || c.Text != "second" || h.Changes() != 3 {
		t.Fatalf("the card is %+v after %d changes", c, h.Changes())
	}
	h.ApplyAnswer(t.Context(), "d1", h.Card("d1").ID, false, "")
	b.get(t)
	if items := h.Lines("d1"); h.Card("d1") != nil || h.Changes() != 4 || len(items) != 2 || items[0].Text != "first" {
		t.Errorf("%d changes, and the lines are %+v", h.Changes(), items)
	}
}

func TestHostedRestoreAndForget(t *testing.T) {
	t.Parallel()
	h, _ := hosted()
	if h.Owns("d1") || h.Card("d1") != nil || len(h.Lines("d1")) != 0 {
		t.Error("a holder with no sessions has one")
	}
	var logged []Line
	for i := range maxLines + 5 {
		logged = append(logged, Line{ID: fmt.Sprint(i), Tool: "Bash", Outcome: pagedata.OutcomeRefused, Reason: WhyStopped, At: time.Unix(0, 0)})
	}
	h.Restore("d1", "/w", logged)
	items := h.Lines("d1")
	want := pagedata.Item{ID: "request-5", Kind: pagedata.KindPermission, Time: "1970-01-01T00:00:00Z", Tool: "Bash", Outcome: "refused", Reason: "stopped"}
	if !h.Owns("d1") || len(items) != maxLines || !reflect.DeepEqual(items[0], want) {
		t.Errorf("%d lines, the first %+v", len(items), items[0])
	}
	if got := h.ApplyAnswer(t.Context(), "d1", "5", true, ""); got != AnswerEnded {
		t.Errorf("an answer to an old id gave %q", got)
	}
	says(h, "w", "d1", true)
	a := ask(t, h, "d1", h.Answerer("d1", nil), strings.Repeat("é", maxLineTool), ls)
	h.Refuse("d1", WhyStopped, false)
	a.get(t)
	if items = h.Lines("d1"); len(items) != maxLines || items[maxLines-1].Tool != strings.Repeat("é", maxLineTool/2) {
		t.Errorf("%d lines, the last %+v", len(items), items[len(items)-1])
	}
	a = ask(t, h, "d1", h.Answerer("d1", nil), "Bash", ls)
	h.Forget("d1")
	if a.get(t).Allow || h.Owns("d1") || len(h.Lines("d1")) != 0 {
		t.Error("something is left of a forgotten session")
	}
}

func TestCanShow(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		tool, input string
		want        bool
	}{
		{"Bash", ls, true},
		{"Bash", `{}`, true},
		{"Bash", `{"a":{"b":1},"c":[{"a":2}]}`, true},
		{"", ls, false},
		{"Bash", ``, false},
		{"Bash", `null`, false},
		{"Bash", `["ls"]`, false},
		{"Bash", `"ls"`, false},
		{"Bash", `{"command":"ls","Command":"rm"}`, false},
		{"Bash", `{"command":"ls","command":"rm"}`, false},
		{"Task", `{"task":"a","tas\u212a":"b"}`, false}, // the Kelvin sign
		{"Bash", `{"description":"a","de\u017fcription":"b"}`, false},
		{"Bash", `{"command":`, false},
	} {
		if got := canShow(child.Request{Tool: tc.tool, Input: json.RawMessage(tc.input)}); got != tc.want {
			t.Errorf("%q with %s: %v, want %v", tc.tool, tc.input, got, tc.want)
		}
	}
	for _, pair := range [][2]string{{"command", "COMMAND"}, {"ſ", "S"}, {"K", "k"}, {"a", "b"}, {"ß", "ss"}} {
		if same := fold(pair[0]) == fold(pair[1]); same != strings.EqualFold(pair[0], pair[1]) {
			t.Errorf("fold says %v for %q", same, pair)
		}
	}
}

// Every reason a line may give has its words, but for a process that isn't there
// to read any.
func TestRefusalWords(t *testing.T) {
	t.Parallel()
	for _, why := range pagedata.RefusalReasons {
		spoken := why != pagedata.RefusedExited
		if got := refusals[Why(why)]; spoken != strings.HasSuffix(got, advice) {
			t.Errorf("%s says %q", why, got)
		}
	}
}

// A line says when it ended to the millisecond, in UTC, as Table's do and as
// the session's record writes its own times.
func TestHostedLineTimes(t *testing.T) {
	h := NewHosted(nil)
	at := time.Date(2026, 1, 2, 5, 4, 5, 123_456_789, time.FixedZone("", 2*60*60))
	h.Restore("d1", "/w", []Line{{ID: "r1", At: at}})
	if got := h.Lines("d1")[0].Time; got != "2026-01-02T03:04:05.123Z" {
		t.Errorf("the line's time is %s", got)
	}
}
