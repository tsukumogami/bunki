package held

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

const ws = "/ws"

var task1 = Task{ID: "d1", SessionID: "s1", Target: "s1", Workspace: ws, Name: "fix the report"}

func roots() ([]string, error) { return []string{ws}, nil }

// clock is a settable time.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func openDir(t *testing.T) (*appdata.Dir, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data")
	d, err := appdata.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d, path
}

func newStore(t *testing.T, d *appdata.Dir, c *clock) *Store {
	t.Helper()
	s, err := load(d, roots, c.now)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func fileOf(t *testing.T, path, id string) Message {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(path, Dir, id+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var m Message
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestHoldAppendsAndWritesOwnerOnly(t *testing.T) {
	d, path := openDir(t)
	c := &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	s := newStore(t, d, c)
	if _, err := s.Hold(task1, "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Hold(task1, "two"); err != nil {
		t.Fatal(err)
	}
	m := fileOf(t, path, "d1")
	if m.Text != "one\n\ntwo" || m.State != pagedata.HeldWaiting || m.V != 1 || m.Target != "s1" || m.Workspace != ws {
		t.Fatalf("file = %+v", m)
	}
	info, err := os.Stat(filepath.Join(path, Dir, "d1.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode %v %v", info.Mode(), err)
	}
	entries, _ := os.ReadDir(filepath.Join(path, Dir))
	if len(entries) != 1 {
		t.Fatalf("held/ holds %d entries, want only the file", len(entries))
	}
}

// A single new message as long as niwa takes is held: there's no text to
// join it to, so no separator counts against it.
func TestHoldTakesOneMessageAtTheLimit(t *testing.T) {
	d, _ := openDir(t)
	s := newStore(t, d, &clock{})
	if _, err := s.Hold(task1, strings.Repeat("a", niwarun.MaxPrompt)); err != nil {
		t.Fatalf("a message of exactly %d bytes was refused with ErrTooLong: %v", niwarun.MaxPrompt, err)
	}
	other := task1
	other.ID = "d2"
	if _, err := s.Hold(other, strings.Repeat("a", niwarun.MaxPrompt+1)); !errors.Is(err, ErrTooLong) {
		t.Fatalf("err = %v, want too long", err)
	}
}

func TestHoldRefusesTooLongAndBadTasks(t *testing.T) {
	d, _ := openDir(t)
	s := newStore(t, d, &clock{})
	if _, err := s.Hold(task1, strings.Repeat("a", niwarun.MaxPrompt-10)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Hold(task1, strings.Repeat("b", 20)); !errors.Is(err, ErrTooLong) {
		t.Fatalf("err = %v, want too long", err)
	}
	bad := task1
	bad.ID = "../x"
	if _, err := s.Hold(bad, "x"); err == nil {
		t.Fatal("a task id that isn't a token was held")
	}
}

func TestPendingDuringAnAttempt(t *testing.T) {
	cases := []struct {
		name      string
		answer    niwarun.Answer
		state     string
		text      string
		reason    string
		declined  int
		heldAfter bool
	}{
		{"delivered", niwarun.Answer{Outcome: niwarun.Delivered, Declined: []niwarun.Declined{{Tool: "Bash"}}}, pagedata.HeldWaiting, "two", "", 1, true},
		{"busy", niwarun.Answer{Outcome: niwarun.Refused, Reason: "busy"}, pagedata.HeldWaiting, "one\n\ntwo", "", 0, true},
		{"refused", niwarun.Answer{Outcome: niwarun.Refused, Reason: "unknown-target", Detail: "d"}, pagedata.HeldReturned, "one\n\ntwo", "unknown-target", 0, true},
		{"unreadable", niwarun.Answer{Outcome: niwarun.Unreadable}, pagedata.HeldReturned, "one\n\ntwo", ReasonUnreadable, 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, path := openDir(t)
			s := newStore(t, d, &clock{})
			if _, err := s.Hold(task1, "one"); err != nil {
				t.Fatal(err)
			}
			m, ok, err := s.begin("d1")
			if err != nil || !ok || m.Text != "one" {
				t.Fatalf("begin = %+v %v %v", m, ok, err)
			}
			if got := fileOf(t, path, "d1"); got.State != pagedata.HeldSending || got.LastAttempt == "" {
				t.Fatalf("file during the attempt = %+v", got)
			}
			if _, err := s.Hold(task1, "two"); err != nil {
				t.Fatal(err)
			}
			if got := fileOf(t, path, "d1"); got.Pending != "two" || got.Text != "one" {
				t.Fatalf("text added during the attempt = %+v", got)
			}
			if _, err := s.Withdraw("d1"); !errors.Is(err, ErrSending) {
				t.Fatalf("withdraw during the attempt = %v", err)
			}
			if err := s.finish("d1", c.answer); err != nil {
				t.Fatal(err)
			}
			got := fileOf(t, path, "d1")
			if got.State != c.state || got.Text != c.text || got.Pending != "" || got.Reason != c.reason || len(got.Declined) != c.declined {
				t.Fatalf("after %s: %+v", c.name, got)
			}
		})
	}
}

// A message whose retask bunki-core cut short is kept as returned and
// unreadable, after any text already waiting or returned for the task, and
// in place of a delivered notice. It reads back after a restart.
func TestHandBack(t *testing.T) {
	cases := []struct {
		name   string
		before func(*Store) error
		text   string
	}{
		{"nothing held", func(*Store) error { return nil }, "two"},
		{"waiting", func(s *Store) error { _, err := s.Hold(task1, "one"); return err }, "one\n\ntwo"},
		{"returned", func(s *Store) error {
			if _, err := s.Hold(task1, "one"); err != nil {
				return err
			}
			if _, _, err := s.begin("d1"); err != nil {
				return err
			}
			return s.finish("d1", niwarun.Answer{Outcome: niwarun.Refused, Reason: "unknown-target", Detail: "gone"})
		}, "one\n\ntwo"},
		{"delivered", func(s *Store) error {
			if _, err := s.Hold(task1, "one"); err != nil {
				return err
			}
			if _, _, err := s.begin("d1"); err != nil {
				return err
			}
			return s.finish("d1", niwarun.Answer{Outcome: niwarun.Delivered})
		}, "two"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, path := openDir(t)
			s := newStore(t, d, &clock{})
			if err := c.before(s); err != nil {
				t.Fatal(err)
			}
			if _, err := s.HandBack(task1, "two"); err != nil {
				t.Fatal(err)
			}
			got := fileOf(t, path, "d1")
			if got.State != pagedata.HeldReturned || got.Reason != ReasonUnreadable || got.Detail != "" || got.Text != c.text || got.Pending != "" || got.Name != task1.Name {
				t.Fatalf("handed back: %+v", got)
			}
			again := newStore(t, d, &clock{})
			if m, ok := again.All()["d1"]; !ok || m.State != pagedata.HeldReturned || m.Text != c.text {
				t.Fatalf("after a restart: %+v %v", m, ok)
			}
		})
	}
}

// While bunki-core stops, holding text joins a returned message instead of
// replacing it, and otherwise holds as Hold does.
func TestHoldStopping(t *testing.T) {
	d, path := openDir(t)
	s := newStore(t, d, &clock{})
	if _, err := s.HandBack(task1, "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.HoldStopping(task1, "two"); err != nil {
		t.Fatal(err)
	}
	if got := fileOf(t, path, "d1"); got.State != pagedata.HeldReturned || got.Reason != ReasonUnreadable || got.Text != "one\n\ntwo" {
		t.Fatalf("after holding onto a returned message: %+v", got)
	}
	other := task1
	other.ID = "d2"
	if _, err := s.HoldStopping(other, "three"); err != nil {
		t.Fatal(err)
	}
	if got := fileOf(t, path, "d2"); got.State != pagedata.HeldWaiting || got.Text != "three" {
		t.Fatalf("held with nothing before: %+v", got)
	}
}

func TestHandBackRefusesBadTasks(t *testing.T) {
	d, _ := openDir(t)
	s := newStore(t, d, &clock{})
	bad := task1
	bad.ID = "../x"
	if _, err := s.HandBack(bad, "x"); err == nil {
		t.Fatal("a task id that isn't a token was handed back")
	}
}

func TestWithdraw(t *testing.T) {
	d, path := openDir(t)
	s := newStore(t, d, &clock{})
	if _, err := s.Withdraw("d1"); !errors.Is(err, ErrNone) {
		t.Fatalf("withdraw of nothing = %v", err)
	}
	if _, err := s.Hold(task1, "heron"); err != nil {
		t.Fatal(err)
	}
	text, err := s.Withdraw("d1")
	if err != nil || text != "heron" {
		t.Fatalf("withdraw = %q %v", text, err)
	}
	if _, err := os.Stat(filepath.Join(path, Dir, "d1.json")); !os.IsNotExist(err) {
		t.Fatal("the file is still there")
	}

	// A delivered notice is cleared, with no text to give back.
	if _, err := s.Hold(task1, "heron"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.begin("d1"); err != nil {
		t.Fatal(err)
	}
	if err := s.finish("d1", niwarun.Answer{Outcome: niwarun.Delivered}); err != nil {
		t.Fatal(err)
	}
	if text, err := s.Withdraw("d1"); err != nil || text != "" {
		t.Fatalf("clearing a delivered notice = %q %v", text, err)
	}
	if len(s.All()) != 0 {
		t.Fatal("the notice is still held")
	}
}

func TestLoad(t *testing.T) {
	d, path := openDir(t)
	dir := filepath.Join(path, Dir)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	good := func(state, workspace, target string) []byte {
		b, _ := json.Marshal(Message{V: 1, SessionID: "s1", Target: target, Workspace: workspace, Text: "t", State: state, Declined: []niwarun.Declined{}})
		return b
	}
	files := map[string][]byte{
		"waiting.json":      good(pagedata.HeldWaiting, ws, "s1"),
		"sending.json":      good(pagedata.HeldSending, ws, "s1"),
		"elsewhere.json":    good(pagedata.HeldWaiting, "/other", "s1"),
		"badtarget.json":    good(pagedata.HeldWaiting, ws, "-- x"),
		"broken.json":       []byte("{"),
		"waiting.json.tmp":  []byte("partial"),
		"not a task id.txt": []byte("x"),
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := newStore(t, d, &clock{})
	all := s.All()
	var ids []string
	for id := range all {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if strings.Join(ids, ",") != "sending,waiting" {
		t.Fatalf("loaded %q", ids)
	}
	if m := all["sending"]; m.State != pagedata.HeldReturned || m.Reason != ReasonUnreadable {
		t.Fatalf("a file left in sending = %+v", m)
	}
	if got := fileOf(t, path, "sending"); got.State != pagedata.HeldReturned {
		t.Fatalf("the sending file wasn't rewritten: %+v", got)
	}
	if !s.Unreadable() {
		t.Fatal("unreadable files weren't reported")
	}
	for _, name := range []string{"elsewhere.json", "badtarget.json", "broken.json", "not a task id.txt"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(b) != string(files[name]) {
			t.Fatalf("%s changed: %q %v", name, b, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "waiting.json.tmp")); !os.IsNotExist(err) {
		t.Fatal("a temporary file left by a crash is still there")
	}
	if _, err := s.Hold(Task{ID: "broken", SessionID: "s1", Target: "s1", Workspace: ws}, "x"); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("holding over an unreadable file = %v", err)
	}
	if _, err := s.Withdraw("broken"); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("withdrawing an unreadable file = %v", err)
	}
}

func TestLoadWithoutRootsCountsEveryFileUnreadable(t *testing.T) {
	d, path := openDir(t)
	if _, err := newStore(t, d, &clock{}).Hold(task1, "x"); err != nil {
		t.Fatal(err)
	}
	s, err := load(d, func() ([]string, error) { return nil, errors.New("no niwa") }, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.All()) != 0 || !s.Unreadable() {
		t.Fatal("a file that couldn't be checked was loaded")
	}
	if _, err := os.Stat(filepath.Join(path, Dir, "d1.json")); err != nil {
		t.Fatal(err)
	}
}

func TestDue(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	at := func(d time.Duration) string { return t0.Add(d).Format(time.RFC3339Nano) }
	cases := []struct {
		name string
		m    Message
		mark string
		now  time.Duration
		want bool
	}{
		{"your turn, never tried", Message{Created: at(0)}, pagedata.MarkYourTurn, 0, true},
		{"not running, never tried", Message{Created: at(0)}, pagedata.MarkNotRunning, 0, true},
		{"working, held 9s ago", Message{Created: at(0)}, pagedata.MarkWorking, 9 * time.Second, false},
		{"working, held 10s ago", Message{Created: at(0)}, pagedata.MarkWorking, 10 * time.Second, true},
		{"your turn, tried 4.9s ago", Message{Created: at(0), LastAttempt: at(0)}, pagedata.MarkYourTurn, 4900 * time.Millisecond, false},
		{"your turn, tried 5s ago", Message{Created: at(0), LastAttempt: at(0)}, pagedata.MarkYourTurn, 5 * time.Second, true},
		{"unknown, tried 9s ago", Message{Created: at(0), LastAttempt: at(0)}, pagedata.MarkUnknown, 9 * time.Second, false},
		{"unknown, tried 10s ago", Message{Created: at(0), LastAttempt: at(0)}, pagedata.MarkUnknown, 10 * time.Second, true},
		{"waiting, never tried", Message{Created: at(0)}, pagedata.MarkWaiting, 0, false},
		{"waiting, held 10s ago", Message{Created: at(0)}, pagedata.MarkWaiting, 10 * time.Second, false},
		{"waiting, tried an hour ago", Message{Created: at(0), LastAttempt: at(0)}, pagedata.MarkWaiting, time.Hour, false},
		{"waiting, held unparseably", Message{Created: "not a time"}, pagedata.MarkWaiting, 0, false},
		{"gone, never tried", Message{Created: at(0)}, pagedata.MarkGone, 0, false},
		{"gone, tried an hour ago", Message{Created: at(0), LastAttempt: at(0)}, pagedata.MarkGone, time.Hour, false},
	}
	for _, c := range cases {
		if got := due(c.m, c.mark, t0.Add(c.now)); got != c.want {
			t.Errorf("%s: due = %v, want %v", c.name, got, c.want)
		}
	}
}

// retasker answers every retask with answer, after release is closed when
// it's set, and counts the calls.
type retasker struct {
	mu      sync.Mutex
	answer  niwarun.Answer
	release chan struct{}
	prompts []string
}

func (r *retasker) Retask(_ context.Context, dir string, target niwarun.Target, prompt niwarun.Prompt) niwarun.Answer {
	r.mu.Lock()
	r.prompts = append(r.prompts, dir+" "+target.Arg()+" "+prompt.Arg())
	release := r.release
	r.mu.Unlock()
	if release != nil {
		<-release
	}
	return r.answer
}

func (r *retasker) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.prompts)
}

func TestDelivererUsesTheListedTaskAndItsMark(t *testing.T) {
	d, _ := openDir(t)
	c := &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	s := newStore(t, d, c)
	if _, err := s.Hold(task1, "heron"); err != nil {
		t.Fatal(err)
	}
	listed := []tasks.Task{{Entry: pagedata.TaskEntry{ID: "d1"}, Session: tasks.Session{SessionID: "s1", WorkspaceRoot: ws, Exists: "yes"}}}
	var marked []tasks.Task
	mark := pagedata.MarkWorking
	r := &retasker{answer: niwarun.Answer{Outcome: niwarun.Refused, Reason: "busy"}}
	dl := &Deliverer{
		Store: s, Niwa: r, now: c.now,
		Tasks: func(context.Context) ([]tasks.Task, bool) { return listed, true },
		Mark:  func(t tasks.Task) string { marked = append(marked, t); return mark },
	}
	ctx := context.Background()
	dl.tick(ctx)
	dl.wg.Wait()
	if r.count() != 0 {
		t.Fatal("a working task's message was sent at once")
	}
	if len(marked) != 1 || marked[0].Session.Exists != "yes" {
		t.Fatalf("marked %+v, want the listed task with niwa's exists", marked)
	}
	c.add(10 * time.Second)
	dl.tick(ctx)
	dl.wg.Wait()
	if r.count() != 1 {
		t.Fatalf("after 10s, %d retasks, want 1", r.count())
	}
	if got := s.All()["d1"]; got.State != pagedata.HeldWaiting {
		t.Fatalf("after busy: %+v", got)
	}
	// Your turn, but within 5 seconds of the last attempt.
	mark = pagedata.MarkYourTurn
	c.add(4 * time.Second)
	dl.tick(ctx)
	dl.wg.Wait()
	if r.count() != 1 {
		t.Fatal("retried within 5 seconds")
	}
	c.add(time.Second)
	r.answer = niwarun.Answer{Outcome: niwarun.Delivered}
	dl.tick(ctx)
	dl.wg.Wait()
	if r.count() != 2 || s.All()["d1"].State != pagedata.HeldDelivered {
		t.Fatalf("after the turn ended: %d retasks, %+v", r.count(), s.All()["d1"])
	}
	if r.prompts[1] != "/ws s1 heron" {
		t.Fatalf("retask %q", r.prompts[1])
	}
	c.add(time.Minute)
	dl.tick(ctx)
	dl.wg.Wait()
	if r.count() != 2 {
		t.Fatal("a delivered message was sent again")
	}
}

func TestDelivererNeverHoldsTheTaskMutexAcrossNiwa(t *testing.T) {
	d, _ := openDir(t)
	c := &clock{t: time.Now()}
	s := newStore(t, d, c)
	if _, err := s.Hold(task1, "one"); err != nil {
		t.Fatal(err)
	}
	r := &retasker{answer: niwarun.Answer{Outcome: niwarun.Delivered}, release: make(chan struct{})}
	dl := &Deliverer{
		Store: s, Niwa: r, now: c.now,
		Tasks: func(context.Context) ([]tasks.Task, bool) { return nil, true },
		Mark:  func(tasks.Task) string { return pagedata.MarkNotRunning },
	}
	dl.tick(context.Background())
	for r.count() == 0 {
		time.Sleep(time.Millisecond)
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.Hold(task1, "two")
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("holding waited for niwa")
	}
	// A tick while the attempt is in flight starts no second one.
	dl.tick(context.Background())
	close(r.release)
	dl.wg.Wait()
	if r.count() != 1 {
		t.Fatalf("%d retasks, want 1", r.count())
	}
	if got := s.All()["d1"]; got.State != pagedata.HeldWaiting || got.Text != "two" {
		t.Fatalf("after delivery the added text should wait: %+v", got)
	}
}

func TestUnlistedTaskIsMarkedFromItsFile(t *testing.T) {
	m := Message{SessionID: "s1", Workspace: ws, Name: "old name"}
	got := task("d9", m, nil)
	if got.Entry.ID != "d9" || got.Session.SessionID != "s1" || got.Session.Answered() {
		t.Fatalf("task = %+v", got)
	}
}

// A refused delivery is told to Refused with its task and reason word; a
// delivered one isn't.
func TestDelivererReportsRefusals(t *testing.T) {
	d, _ := openDir(t)
	c := &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	s := newStore(t, d, c)
	if _, err := s.Hold(task1, "heron"); err != nil {
		t.Fatal(err)
	}
	var refused []string
	r := &retasker{answer: niwarun.Answer{Outcome: niwarun.Refused, Reason: "instance-gone"}}
	dl := &Deliverer{
		Store: s, Niwa: r, now: c.now,
		Tasks:   func(context.Context) ([]tasks.Task, bool) { return nil, true },
		Mark:    func(tasks.Task) string { return pagedata.MarkNotRunning },
		Refused: func(id, reason string) { refused = append(refused, id+" "+reason) },
	}
	dl.tick(context.Background())
	dl.wg.Wait()
	if len(refused) != 1 || refused[0] != "d1 instance-gone" {
		t.Fatalf("refused %q, want d1 instance-gone", refused)
	}
	if got := s.All()["d1"]; got.State != pagedata.HeldReturned || got.Reason != "instance-gone" {
		t.Fatalf("after the refusal: %+v", got)
	}

	if _, err := s.Withdraw("d1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Hold(task1, "egret"); err != nil {
		t.Fatal(err)
	}
	r.answer = niwarun.Answer{Outcome: niwarun.Delivered}
	c.add(time.Minute)
	dl.tick(context.Background())
	dl.wg.Wait()
	if len(refused) != 1 {
		t.Fatalf("a delivery was reported refused: %q", refused)
	}
}

// A message held while bunki holds a permission request for its task waits
// behind the card: the Marker marks such a task Waiting whatever its record
// says, so no tick tries it however long the card stands. Once the person
// answers the card and the mark leaves Waiting, the existing rules deliver
// it.
func TestHeldBehindACard(t *testing.T) {
	d, _ := openDir(t)
	c := &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	s := newStore(t, d, c)
	if _, err := s.Hold(task1, "heron"); err != nil {
		t.Fatal(err)
	}
	card := true
	r := &retasker{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
	dl := &Deliverer{
		Store: s, Niwa: r, now: c.now,
		Tasks: func(context.Context) ([]tasks.Task, bool) { return nil, true },
		Mark: func(tasks.Task) string {
			if card {
				return pagedata.MarkWaiting
			}
			return pagedata.MarkYourTurn
		},
	}
	ctx := context.Background()
	for i := 0; i < 60; i++ {
		dl.tick(ctx)
		dl.wg.Wait()
		c.add(time.Minute)
	}
	if r.count() != 0 || s.All()["d1"].State != pagedata.HeldWaiting {
		t.Fatalf("behind a card for an hour: %d retasks, %+v; want none, still waiting", r.count(), s.All()["d1"])
	}
	// The person answers the card and the turn ends.
	card = false
	dl.tick(ctx)
	dl.wg.Wait()
	if r.count() != 1 || s.All()["d1"].State != pagedata.HeldDelivered {
		t.Fatalf("after the card was answered: %d retasks, %+v", r.count(), s.All()["d1"])
	}
}

// A waiting message for a session read as gone comes back on the loop's
// next pass, returned with reason session-gone, and niwa isn't run.
func TestDelivererHandsBackAGoneSessionsMessage(t *testing.T) {
	d, _ := openDir(t)
	c := &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	s := newStore(t, d, c)
	if _, err := s.Hold(task1, "heron"); err != nil {
		t.Fatal(err)
	}
	r := &retasker{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
	var refused []string
	dl := &Deliverer{
		Store: s, Niwa: r, now: c.now,
		Tasks:   func(context.Context) ([]tasks.Task, bool) { return nil, true },
		Mark:    func(tasks.Task) string { return pagedata.MarkGone },
		Refused: func(id, reason string) { refused = append(refused, id+" "+reason) },
	}
	dl.tick(context.Background())
	dl.wg.Wait()
	if r.count() != 0 {
		t.Fatalf("niwa ran %d times for a gone session", r.count())
	}
	got := s.All()["d1"]
	if got.State != pagedata.HeldReturned || got.Reason != "session-gone" || got.Text != "heron" {
		t.Fatalf("held message = %+v, want returned/session-gone with its text", got)
	}
	if len(refused) != 0 {
		t.Fatalf("reported as niwa's refusal: %q", refused)
	}
	// Returned, it's no longer waiting: later passes leave it alone.
	c.add(time.Hour)
	dl.tick(context.Background())
	dl.wg.Wait()
	if r.count() != 0 || s.All()["d1"].State != pagedata.HeldReturned {
		t.Fatalf("a later pass acted on it: %d retasks, %+v", r.count(), s.All()["d1"])
	}
}

// ctxRetasker answers after its release closes, or unreadable once the
// context its retask runs under ends, as niwarun does when it kills niwa.
type ctxRetasker struct {
	started chan struct{}
	release chan struct{}
}

func (r *ctxRetasker) Retask(ctx context.Context, _ string, _ niwarun.Target, _ niwarun.Prompt) niwarun.Answer {
	close(r.started)
	select {
	case <-r.release:
		return niwarun.Answer{Outcome: niwarun.Delivered}
	case <-ctx.Done():
		return niwarun.Answer{Outcome: niwarun.Unreadable}
	}
}

// With Begin, an attempt's retask runs under the context Begin gives, not
// the loop's: the loop ending doesn't cut it short, and it's counted out
// only once its answer is recorded. A Begin that refuses, as bunki-core's
// does once it's stopping, starts nothing and leaves the message waiting.
func TestDelivererRunsEachAttemptUnderBegin(t *testing.T) {
	d, _ := openDir(t)
	c := &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	s := newStore(t, d, c)
	if _, err := s.Hold(task1, "heron"); err != nil {
		t.Fatal(err)
	}
	r := &ctxRetasker{started: make(chan struct{}), release: make(chan struct{})}
	stopping := true
	runCtx, cancelRun := context.WithCancel(context.Background())
	defer cancelRun()
	ended := make(chan pagedata.Held, 1)
	dl := &Deliverer{
		Store: s, Niwa: r, now: c.now,
		Tasks: func(context.Context) ([]tasks.Task, bool) { return nil, true },
		Mark:  func(tasks.Task) string { return pagedata.MarkYourTurn },
		Begin: func() (context.Context, func(), bool) {
			if stopping {
				return nil, nil, false
			}
			return runCtx, func() { ended <- pagedata.Held{State: s.All()["d1"].State} }, true
		},
	}

	before := s.All()["d1"]
	dl.tick(context.Background())
	dl.wg.Wait()
	if got := s.All()["d1"]; got.State != pagedata.HeldWaiting || got.LastAttempt != before.LastAttempt {
		t.Fatalf("with Begin refusing, the message is %+v, want it waiting and untried", got)
	}

	stopping = false
	loop, endLoop := context.WithCancel(context.Background())
	dl.tick(loop)
	<-r.started
	endLoop()
	select {
	case <-ended:
		t.Fatal("the attempt was counted out while its retask still ran")
	case <-time.After(50 * time.Millisecond):
	}
	close(r.release)
	dl.wg.Wait()
	if got := <-ended; got.State != pagedata.HeldDelivered {
		t.Fatalf("counted out with the message %s, want it already recorded as delivered", got.State)
	}
}

// A delivery niwa took, or one whose answer can't be read, is told to Sent,
// so the next lookup of a task lists sessions again; a refused one isn't.
func TestDelivererTellsOfADeliveryNiwaDidntRefuse(t *testing.T) {
	for _, c := range []struct {
		answer niwarun.Answer
		want   int
	}{
		{niwarun.Answer{Outcome: niwarun.Delivered}, 1},
		{niwarun.Answer{Outcome: niwarun.Unreadable}, 1},
		{niwarun.Answer{Outcome: niwarun.Refused, Reason: "unknown-target"}, 0},
	} {
		d, _ := openDir(t)
		ck := &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
		s := newStore(t, d, ck)
		if _, err := s.Hold(task1, "heron"); err != nil {
			t.Fatal(err)
		}
		told := 0
		dl := &Deliverer{
			Store: s, Niwa: &retasker{answer: c.answer}, now: ck.now,
			Tasks: func(context.Context) ([]tasks.Task, bool) { return nil, true },
			Mark:  func(tasks.Task) string { return pagedata.MarkYourTurn },
			Sent:  func() { told++ },
		}
		dl.tick(context.Background())
		dl.wg.Wait()
		if told != c.want {
			t.Errorf("%v: told %d times, want %d", c.answer.Outcome, told, c.want)
		}
	}
}
