package held

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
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

// begin starts an attempt on what task id holds now, as a pass that overlaps
// nothing does.
func (s *Store) begin(id string) (Message, bool, error) {
	return s.beginAsRead(id, s.All()[id])
}

// both hands "returned" back and then holds "held" for task1.
func both(t *testing.T, s *Store) Kept {
	t.Helper()
	if _, err := s.HandBack(task1, "returned"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Hold(task1, "held"); err != nil {
		t.Fatal(err)
	}
	k := s.Both()["d1"]
	if k.Returned.Text != "returned" || k.Returned.State != pagedata.HeldReturned || k.Held.Text != "held" || k.Held.State != pagedata.HeldWaiting {
		t.Fatalf("kept %+v, want one returned and one waiting", k)
	}
	return k
}

// A message held after another was handed back stays beside it: both keep
// their text and an id of their own, now and after a restart.
func TestHoldKeepsTheReturnedMessage(t *testing.T) {
	d, _ := openDir(t)
	s := newStore(t, d, &clock{})
	k := both(t, s)
	if !messageID.MatchString(k.Held.ID) || !messageID.MatchString(k.Returned.ID) || k.Held.ID == k.Returned.ID {
		t.Fatalf("ids %q and %q, want two of bunki's own", k.Held.ID, k.Returned.ID)
	}
	again := newStore(t, d, &clock{})
	if got := again.Both(); !reflect.DeepEqual(got, map[string]Kept{"d1": k}) || again.Unreadable() {
		t.Fatalf("after a restart %+v, want %+v", got, k)
	}
	// Text held again joins the waiting one, under the id it has.
	if _, err := s.Hold(task1, "more"); err != nil {
		t.Fatal(err)
	}
	got := s.Both()["d1"]
	if got.Held.ID != k.Held.ID || got.Held.Text != "held\n\nmore" || !reflect.DeepEqual(got.Returned, k.Returned) {
		t.Fatalf("after holding more: %+v", got)
	}
}

// A second message handed back joins the first under a new id, and the first
// id then takes nothing out.
func TestReturnedMessagesJoinUnderANewID(t *testing.T) {
	refused := niwarun.Answer{Outcome: niwarun.Refused, Reason: "unknown-target", Detail: "gone"}
	attempt := func(s *Store, a niwarun.Answer) error {
		if _, err := s.Hold(task1, "two"); err != nil {
			return err
		}
		if _, ok, err := s.begin("d1"); err != nil || !ok {
			return errors.Join(err, errors.New("no attempt began"))
		}
		return s.finish("d1", a)
	}
	for _, c := range []struct {
		name   string
		second func(*Store) error
		text   string
	}{
		{"a send cut short", func(s *Store) error { _, err := s.HandBack(task1, "two"); return err }, "one\n\ntwo"},
		{"a refused delivery", func(s *Store) error { return attempt(s, refused) }, "one\n\ntwo"},
		{"a send while stopping", func(s *Store) error { _, err := s.HoldStopping(task1, "two"); return err }, "one\n\ntwo"},
		{"a send cut short with one waiting", func(s *Store) error {
			if _, err := s.Hold(task1, "two"); err != nil {
				return err
			}
			_, err := s.HandBack(task1, "three")
			return err
		}, "one\n\ntwo\n\nthree"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, _ := openDir(t)
			s := newStore(t, d, &clock{})
			first, err := s.HandBack(task1, "one")
			if err != nil {
				t.Fatal(err)
			}
			if err := c.second(s); err != nil {
				t.Fatal(err)
			}
			k := s.Both()["d1"]
			if k.Held.There() || k.Returned.Text != c.text || k.Returned.Reason != ReasonUnreadable || k.Returned.Detail != "" {
				t.Fatalf("kept %+v, want %q alone, returned as unreadable", k, c.text)
			}
			if k.Returned.ID == first.ID {
				t.Fatal("the joined message has the first one's id")
			}
			if text, err := s.WithdrawMessage("d1", first.ID); !errors.Is(err, ErrNoSuch) {
				t.Fatalf("taking out the first id = %q %v, want ErrNoSuch", text, err)
			}
			if got := newStore(t, d, &clock{}).Both()["d1"]; !reflect.DeepEqual(got, k) {
				t.Fatalf("after a restart %+v, want %+v", got, k)
			}
		})
	}
}

// As bunki-core stops, a new message too long to join what's handed back is
// refused as one that's too long is, and so is any, at any time, while what's
// handed back is over the limit.
// Nothing kept changes.
func TestNewTextIsRefusedOnceTheReturnedIsTooLong(t *testing.T) {
	d, _ := openDir(t)
	s := newStore(t, d, &clock{})
	if _, err := s.HandBack(task1, strings.Repeat("a", maxReturned-10)); err != nil {
		t.Fatal(err)
	}
	before := s.Both()
	if _, err := s.HoldStopping(task1, strings.Repeat("b", 9)); !errors.Is(err, ErrTooLong) {
		t.Fatalf("joining past the limit = %v, want ErrTooLong", err)
	}
	if !reflect.DeepEqual(s.Both(), before) || !reflect.DeepEqual(newStore(t, d, &clock{}).Both(), before) {
		t.Fatal("a refused message changed what's kept")
	}
	if _, err := s.HoldStopping(task1, strings.Repeat("b", 8)); err != nil {
		t.Fatalf("joining up to the limit = %v", err)
	}
	if release, err := s.Reserve("d1", 1); err != nil {
		t.Fatalf("a send with the returned text at the limit = %v", err)
	} else {
		release()
	}

	if _, err := s.HandBack(task1, "c"); err != nil {
		t.Fatalf("handing back past the limit = %v", err)
	}
	before = s.Both()
	for name, hold := range map[string]func(Task, string) (Message, error){"Hold": s.Hold, "HoldStopping": s.HoldStopping} {
		if _, err := hold(task1, "x"); !errors.Is(err, ErrTooLong) {
			t.Errorf("%s with the returned text over the limit = %v, want ErrTooLong", name, err)
		}
	}
	if _, err := s.Reserve("d1", 1); !errors.Is(err, ErrTooLong) {
		t.Errorf("a send with the returned text over the limit = %v, want ErrTooLong", err)
	}
	if _, err := s.Reserve("d2", 1); err != nil {
		t.Errorf("another task's send = %v", err)
	}
	if !reflect.DeepEqual(s.Both(), before) {
		t.Fatal("a refused message changed what's kept")
	}
}

// Whatever is on its way when bunki-core stops is kept and read back, the
// longest there can be, of characters the file writes six bytes for.
func TestTheLongestFileReadsBack(t *testing.T) {
	for _, char := range []string{"<", ">", "&", "\x01"} {
		d, path := openDir(t)
		s := newStore(t, d, &clock{})
		full := strings.Repeat(char, niwarun.MaxPrompt)
		for _, step := range []func() error{
			func() error { _, err := s.HandBack(task1, strings.Repeat(char, maxReturned)); return err },
			func() error { _, err := s.Hold(task1, full); return err },
			func() error { _, _, err := s.begin("d1"); return err },
		} {
			if err := step(); err != nil {
				t.Fatal(err)
			}
		}
		for range MaxOnTheWay / niwarun.MaxPrompt {
			if _, err := s.Reserve("d1", len(full)); err != nil {
				t.Fatal(err)
			}
		}
		for range MaxOnTheWay / niwarun.MaxPrompt {
			if _, err := s.HandBack(task1, full); err != nil {
				t.Fatal(err)
			}
		}
		info, err := os.Stat(filepath.Join(path, Dir, "d1.json"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() > maxFile*3/4 {
			t.Errorf("a file of %q is %d bytes, too near the %d bunki reads", char, info.Size(), maxFile)
		}
		again := newStore(t, d, &clock{})
		k := again.Both()["d1"]
		if want := maxReturned + MaxOnTheWay + niwarun.MaxPrompt; again.Unreadable() || strings.Count(k.Returned.Text, char) != want {
			t.Errorf("after a restart %d of %q, want %d", strings.Count(k.Returned.Text, char), char, want)
		}
	}
}

// One task's direct sends hold at most MaxOnTheWay between them, and each one
// that ends makes room again.
func TestReserve(t *testing.T) {
	d, _ := openDir(t)
	s := newStore(t, d, &clock{})
	first, err := s.Reserve("d1", MaxOnTheWay-10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reserve("d1", 11); !errors.Is(err, ErrOnTheWay) {
		t.Fatalf("one byte past the limit = %v, want ErrOnTheWay", err)
	}
	second, err := s.Reserve("d1", 10)
	if err != nil {
		t.Fatalf("up to the limit = %v", err)
	}
	if _, err := s.Reserve("d2", MaxOnTheWay); err != nil {
		t.Fatalf("another task's send = %v", err)
	}
	first()
	if _, err := s.Reserve("d1", MaxOnTheWay-10); err != nil {
		t.Fatalf("after one ended = %v", err)
	}
	second()
}

// Taking out a message by its id leaves the other, and an id that's neither's
// changes nothing.
func TestWithdrawMessage(t *testing.T) {
	for _, first := range []string{"returned", "held"} {
		t.Run(first, func(t *testing.T) {
			d, path := openDir(t)
			s := newStore(t, d, &clock{})
			k := both(t, s)
			for _, id := range []string{"", "x", strings.Repeat("0", 32)} {
				if text, err := s.WithdrawMessage("d1", id); !errors.Is(err, ErrNoSuch) {
					t.Fatalf("taking out %q = %q %v, want ErrNoSuch", id, text, err)
				}
			}
			if !reflect.DeepEqual(s.Both()["d1"], k) || !reflect.DeepEqual(newStore(t, d, &clock{}).Both()["d1"], k) {
				t.Fatal("an id that's neither's changed what's kept")
			}
			one, other, left := k.Returned, k.Held, Kept{Held: k.Held}
			if first == "held" {
				one, other, left = k.Held, k.Returned, Kept{Returned: k.Returned}
			}
			if text, err := s.WithdrawMessage("d1", one.ID); err != nil || text != first {
				t.Fatalf("taking out the %s one = %q %v", first, text, err)
			}
			if got := newStore(t, d, &clock{}).Both()["d1"]; !reflect.DeepEqual(s.Both()["d1"], left) || !reflect.DeepEqual(got, left) {
				t.Fatalf("left %+v, and after a restart %+v; want %+v", s.Both()["d1"], got, left)
			}
			if text, err := s.WithdrawMessage("d1", other.ID); err != nil || text != other.Text {
				t.Fatalf("taking out the other = %q %v", text, err)
			}
			if _, err := os.Stat(filepath.Join(path, Dir, "d1.json")); !os.IsNotExist(err) {
				t.Fatalf("the file is still there: %v", err)
			}
		})
	}
}

// Without an id the returned message is taken out first, also while the held
// one is being sent, which its own id can't take.
func TestWithdrawTakesTheReturnedOneFirst(t *testing.T) {
	d, _ := openDir(t)
	s := newStore(t, d, &clock{})
	k := both(t, s)
	if _, ok, err := s.begin("d1"); err != nil || !ok {
		t.Fatalf("begin = %v %v", ok, err)
	}
	if _, err := s.WithdrawMessage("d1", k.Held.ID); !errors.Is(err, ErrSending) {
		t.Fatalf("taking out the one being sent = %v, want ErrSending", err)
	}
	if text, err := s.Withdraw("d1"); err != nil || text != "returned" {
		t.Fatalf("taking out with no id = %q %v", text, err)
	}
	if _, err := s.Withdraw("d1"); !errors.Is(err, ErrSending) {
		t.Fatalf("then = %v, want ErrSending", err)
	}
}

// A file from before messages had ids is read, its message kept under an id
// that stays the same from then on; a file with one message still says it's
// the version an earlier bunki reads, and one with two doesn't.
func TestFilesFromBeforeIDs(t *testing.T) {
	const old = `{"v":1,"session_id":"s1","target":"s1","workspace":"/ws","name":"n","text":"heron","pending":"","state":"STATE","reason":"","detail":"","declined":[],"created":"2026-12-01T10:00:00Z","last_attempt":""}`
	for _, state := range pagedata.HeldStates {
		d, path := openDir(t)
		if err := d.MakeDir(Dir); err != nil {
			t.Fatal(err)
		}
		if err := d.WriteFile(filepath.Join(Dir, "d1.json"), []byte(strings.Replace(old, "STATE", state, 1))); err != nil {
			t.Fatal(err)
		}
		m := newStore(t, d, &clock{}).All()["d1"]
		if m.Text != "heron" || !messageID.MatchString(m.ID) {
			t.Errorf("%s: read as %+v, want its text and an id", state, m)
		}
		if again := newStore(t, d, &clock{}).All()["d1"]; again.ID != m.ID {
			t.Errorf("%s: id %q after a restart, want %q", state, again.ID, m.ID)
		}
		if v := fileOf(t, path, "d1").V; v != version {
			t.Errorf("%s: the file says v %d", state, v)
		}
	}
	d, path := openDir(t)
	both(t, newStore(t, d, &clock{}))
	if v := fileOf(t, path, "d1").V; v != versionBoth {
		t.Errorf("a file with two messages says v %d", v)
	}
}

// A file whose second message isn't one bunki wrote is left as it is.
func TestLoadRefusesABadSecondMessage(t *testing.T) {
	msg := func(state, target string) string {
		return `"session_id":"s1","target":"` + target + `","workspace":"/ws","text":"heron","state":"` + state + `"`
	}
	for name, body := range map[string]string{
		"two returned":        `{"v":2,` + msg("returned", "s1") + `,"returned":{` + msg("returned", "s1") + `}}`,
		"the second waiting":  `{"v":2,` + msg("waiting", "s1") + `,"returned":{` + msg("waiting", "s1") + `}}`,
		"the second's target": `{"v":2,` + msg("waiting", "s1") + `,"returned":{` + msg("returned", "-- x") + `}}`,
		"two in version 1":    `{"v":1,` + msg("waiting", "s1") + `,"returned":{` + msg("returned", "s1") + `}}`,
		"one in version 2":    `{"v":2,` + msg("waiting", "s1") + `}`,
	} {
		d, path := openDir(t)
		if err := d.MakeDir(Dir); err != nil {
			t.Fatal(err)
		}
		if err := d.WriteFile(filepath.Join(Dir, "d1.json"), []byte(body)); err != nil {
			t.Fatal(err)
		}
		s := newStore(t, d, &clock{})
		got, err := os.ReadFile(filepath.Join(path, Dir, "d1.json"))
		if err != nil || string(got) != body || len(s.All()) != 0 || !s.Unreadable() {
			t.Errorf("%s: read as %+v, the file %q %v", name, s.All(), got, err)
		}
	}
}

// Text added to a delivery in flight goes with a send cut short, so it's never
// sent after it; the delivery itself goes on.
func TestHandBackDuringAnAttempt(t *testing.T) {
	d, _ := openDir(t)
	s := newStore(t, d, &clock{})
	for _, step := range []func() error{
		func() error { _, err := s.Hold(task1, "one"); return err },
		func() error { _, _, err := s.begin("d1"); return err },
		func() error { _, err := s.Hold(task1, "two"); return err },
		func() error { _, err := s.HandBack(task1, "three"); return err },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	k := s.Both()["d1"]
	if k.Held.State != pagedata.HeldSending || k.Held.Text != "one" || k.Held.Pending != "" || k.Returned.Text != "two\n\nthree" {
		t.Fatalf("during the attempt %+v", k)
	}
	// A crash here returns the one in flight with the rest.
	if got := newStore(t, d, &clock{}).Both()["d1"]; got.Held.There() || got.Returned.Text != "two\n\nthree\n\none" {
		t.Fatalf("after a crash %+v", got)
	}
}

// The held message is sent as always beside a returned one, which is never
// sent by itself.
func TestDelivererNeverSendsAReturnedMessage(t *testing.T) {
	d, _ := openDir(t)
	c := &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	s := newStore(t, d, c)
	k := both(t, s)
	r := &retasker{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
	dl := &Deliverer{
		Store: s, Niwa: r, now: c.now,
		Tasks: func(context.Context) ([]tasks.Task, bool) { return nil, true },
		Mark:  func(tasks.Task) string { return pagedata.MarkYourTurn },
	}
	run := func() {
		for range 60 {
			dl.tick(context.Background())
			dl.wg.Wait()
			c.add(time.Minute)
		}
	}
	run()
	if len(r.prompts) != 1 || r.prompts[0] != "/ws s1 held" {
		t.Fatalf("niwa was asked to send %q, want the held one once", r.prompts)
	}
	if got := s.Both()["d1"]; got.Held.State != pagedata.HeldDelivered || !reflect.DeepEqual(got.Returned, k.Returned) {
		t.Fatalf("after an hour %+v", got)
	}
	if _, err := s.WithdrawMessage("d1", k.Held.ID); err != nil {
		t.Fatal(err)
	}
	run()
	if len(r.prompts) != 1 {
		t.Fatalf("a returned message alone was sent: %q", r.prompts)
	}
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
// waiting beside it, and otherwise holds as Hold does.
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

// While bunki-core stops, text joins a message that waits or is being sent
// rather than the returned one, whose id and text stay.
func TestHoldStoppingWithBoth(t *testing.T) {
	d, _ := openDir(t)
	s := newStore(t, d, &clock{})
	returned, err := s.HandBack(task1, "heron")
	if err != nil {
		t.Fatal(err)
	}
	waiting, err := s.Hold(task1, "egret")
	if err != nil {
		t.Fatal(err)
	}
	if m, err := s.HoldStopping(task1, "plover"); err != nil || m.ID != waiting.ID || m.Text != "egret\n\nplover" {
		t.Fatalf("onto the one waiting: %+v %v", m, err)
	}
	if _, _, err := s.begin("d1"); err != nil {
		t.Fatal(err)
	}
	if m, err := s.HoldStopping(task1, "osprey"); err != nil || m.ID != waiting.ID || m.Pending != "osprey" {
		t.Fatalf("onto the one being sent: %+v %v", m, err)
	}
	if got := s.Both()["d1"].Returned; got.ID != returned.ID || got.Text != "heron" {
		t.Fatalf("the returned one is %+v, want it as it was", got)
	}
}

// Text added during an attempt is a message with an id of its own once the
// attempt delivers, and part of the same one when niwa answers busy.
func TestPendingTextGetsItsOwnIDOnceDelivered(t *testing.T) {
	for outcome, answer := range map[string]niwarun.Answer{
		"delivered": {Outcome: niwarun.Delivered},
		"busy":      {Outcome: niwarun.Refused, Reason: "busy"},
	} {
		d, _ := openDir(t)
		s := newStore(t, d, &clock{})
		m, err := s.Hold(task1, "heron")
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := s.begin("d1"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Hold(task1, "egret"); err != nil {
			t.Fatal(err)
		}
		if err := s.finish("d1", answer); err != nil {
			t.Fatal(err)
		}
		got := s.Both()["d1"].Held
		if got.State != pagedata.HeldWaiting || !messageID.MatchString(got.ID) || (got.ID == m.ID) != (outcome == "busy") {
			t.Errorf("%s: %+v, from the one with id %s", outcome, got, m.ID)
		}
	}
}

// A refused delivery that joins a returned message keeps the later reason,
// unless bunki couldn't tell what niwa got of the earlier one.
func TestARefusalJoinsTheReturnedMessage(t *testing.T) {
	refused := niwarun.Answer{Outcome: niwarun.Refused, Reason: "launch-config", Detail: "why"}
	for name, c := range map[string]struct {
		first          niwarun.Answer
		reason, detail string
	}{
		"after another refusal":   {niwarun.Answer{Outcome: niwarun.Refused, Reason: "unknown-target", Detail: "gone"}, "launch-config", "why"},
		"after an unreadable one": {niwarun.Answer{Outcome: niwarun.Unreadable}, ReasonUnreadable, ""},
		"after copy-left":         {niwarun.Answer{Outcome: niwarun.Refused, Reason: "copy-left", Detail: "copy"}, "copy-left", "copy"},
		"after copy-started":      {niwarun.Answer{Outcome: niwarun.Refused, Reason: "copy-started", Detail: "copy"}, "copy-started", "copy"},
		"after copy-kept":         {niwarun.Answer{Outcome: niwarun.Refused, Reason: "copy-kept", Detail: "copy"}, "copy-kept", "copy"},
	} {
		d, _ := openDir(t)
		s := newStore(t, d, &clock{})
		for _, step := range []struct {
			text   string
			answer niwarun.Answer
		}{{"heron", c.first}, {"egret", refused}} {
			if _, err := s.Hold(task1, step.text); err != nil {
				t.Fatal(err)
			}
			if _, _, err := s.begin("d1"); err != nil {
				t.Fatal(err)
			}
			if err := s.finish("d1", step.answer); err != nil {
				t.Fatal(err)
			}
		}
		k := s.Both()["d1"]
		if got := k.Returned; k.Held.There() || got.Text != "heron\n\negret" || got.Reason != c.reason || got.Detail != c.detail {
			t.Errorf("%s: %+v, want both texts for %s", name, k, c.reason)
		}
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

// A message niwa took stays as being sent when that can't be written down, and
// Taken is told so. It never goes to niwa again: not while bunki-core runs, and the
// next start hands it back as one bunki can't tell about, with its text.
func TestATakenMessageThatCantBeWrittenDown(t *testing.T) {
	d, path := openDir(t)
	c := &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	s := newStore(t, d, c)
	if _, err := s.Hold(task1, "heron"); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(path, Dir)
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
	r := &retasker{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
	var told []bool
	deliverer := func(s *Store) *Deliverer {
		return &Deliverer{
			Store: s, Niwa: r, now: c.now,
			Tasks: func(context.Context) ([]tasks.Task, bool) { return nil, true },
			Mark:  func(tasks.Task) string { return pagedata.MarkYourTurn },
			Taken: func(_ string, _ Message, record func() bool) {
				// The folder is read-only, so no file can be put in place.
				if err := os.Chmod(folder, 0o500); err != nil {
					t.Error(err)
				}
				told = append(told, record())
				if err := os.Chmod(folder, 0o700); err != nil {
					t.Error(err)
				}
			},
		}
	}
	ticks := func(s *Store) {
		dl := deliverer(s)
		for range 5 {
			dl.tick(context.Background())
			dl.wg.Wait()
			c.add(time.Minute)
		}
		if r.count() != 1 {
			t.Fatalf("niwa was asked %d times, want once", r.count())
		}
	}
	ticks(s)
	if len(told) != 1 || told[0] {
		t.Errorf("Taken was told %v, want one false", told)
	}
	if got := s.Both()["d1"]; got.Held.State != pagedata.HeldSending || got.Held.Text != "heron" {
		t.Errorf("before the next start the message is %+v", got.Held)
	}

	s = newStore(t, d, c)
	ticks(s)
	got := s.Both()["d1"]
	if got.Held.There() || got.Returned.State != pagedata.HeldReturned || got.Returned.Reason != ReasonUnreadable || got.Returned.Text != "heron" {
		t.Errorf("after the next start it's %+v", got)
	}
}
