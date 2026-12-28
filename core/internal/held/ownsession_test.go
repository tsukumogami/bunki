package held

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// With nothing to send through, a message held for a session bunki runs itself
// comes back on the loop's next pass, whatever the session's mark: niwa isn't run, and the session's mark isn't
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

// A message for a session that is bunki's, but that it can't reach, comes back, and
// one for a session nobody can place waits. Neither goes to niwa.
func TestDelivererKeepsFromNiwa(t *testing.T) {
	for why, want := range map[string]string{refusal.OwnSession: pagedata.HeldReturned, refusal.OwnUnplaced: pagedata.HeldWaiting} {
		d, _ := openDir(t)
		c := &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
		s := newStore(t, d, c)
		if _, err := s.Hold(task1, "heron"); err != nil {
			t.Fatal(err)
		}
		r := &retasker{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
		var asked []string
		dl := &Deliverer{
			Store: s, Niwa: r, now: c.now,
			Tasks: func(context.Context) ([]tasks.Task, bool) {
				return []tasks.Task{{Entry: pagedata.TaskEntry{ID: "d1"}, Session: tasks.Session{SessionID: "listed"}}}, true
			},
			Mark: func(tasks.Task) string { return pagedata.MarkYourTurn },
			Kept: func(_ string, ids ...string) string { asked = ids; return why },
		}
		dl.tick(context.Background())
		dl.wg.Wait()
		if got := s.All()["d1"]; got.State != want || got.Text != "heron" {
			t.Errorf("%s: %+v, want it %s", why, got, want)
		}
		if r.count() != 0 {
			t.Errorf("%s: niwa ran", why)
		}
		if !slices.Contains(asked, "listed") || !slices.Contains(asked, task1.SessionID) {
			t.Errorf("asked about %q, want niwa's id and the message's", asked)
		}
	}
}

// ownSender is one session bunki runs. during, when set, is called as a text
// reaches it.
type ownSender struct {
	mu      sync.Mutex
	ready   bool
	refused string
	answer  niwarun.Answer
	during  func()
	texts   []string
}

func (o *ownSender) OwnReady(context.Context, string) (bool, string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.ready, o.refused
}

func (o *ownSender) SendOwn(_ context.Context, _, text string) niwarun.Answer {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.texts = append(o.texts, text)
	if o.during != nil {
		o.during()
	}
	return o.answer
}

// ownLoop is a loop over a store that holds "heron" for d1, which bunki runs. Each
// call of the function it gives is one whole pass.
func ownLoop(t *testing.T, o *ownSender) (*Store, func()) {
	t.Helper()
	d, _ := openDir(t)
	s := newStore(t, d, &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)})
	if _, err := s.Hold(task1, "heron"); err != nil {
		t.Fatal(err)
	}
	return s, ownPass(t, s, o)
}

func ownPass(t *testing.T, s *Store, o *ownSender) func() {
	niwa := &retasker{answer: niwarun.Answer{Outcome: niwarun.Delivered}}
	dl := &Deliverer{
		Store: s, Niwa: niwa, Own: o,
		Tasks:      func(context.Context) ([]tasks.Task, bool) { return nil, true },
		RunsItself: func(string) bool { return true },
	}
	return func() {
		t.Helper()
		dl.tick(context.Background())
		dl.wg.Wait()
		if niwa.count() != 0 {
			t.Fatal("the message went to niwa")
		}
	}
}

// A message for a session bunki runs waits for its turn's end, goes once whatever
// came of it, and comes back when the session can't take it.
func TestDelivererSendsToAnOwnSession(t *testing.T) {
	for _, c := range []struct {
		name          string
		answer        niwarun.Answer
		state, reason string
		sends         int // in three passes
	}{
		{"it's taken", niwarun.Answer{Outcome: niwarun.Delivered}, pagedata.HeldDelivered, "", 1},
		{"nobody can tell", niwarun.Answer{Outcome: niwarun.Unreadable}, pagedata.HeldReturned, ReasonUnreadable, 1},
		{"it's refused", niwarun.Answer{Outcome: niwarun.Refused, Reason: refusal.OwnStopped}, pagedata.HeldReturned, refusal.OwnStopped, 1},
		{"it still starts", niwarun.Answer{Outcome: niwarun.Refused, Reason: "busy"}, pagedata.HeldWaiting, "", 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := &ownSender{answer: c.answer}
			s, pass := ownLoop(t, o)
			pass()
			if got := s.All()["d1"]; got.State != pagedata.HeldWaiting || len(o.texts) != 0 {
				t.Fatalf("during the turn: %+v, sent %q", got, o.texts)
			}
			o.ready = true
			for range 3 {
				// A look goes by the message as it read it, last attempt and all.
				s.now = func() time.Time { return time.Now() }
				pass()
			}
			if got := s.All()["d1"]; got.State != c.state || got.Reason != c.reason || len(o.texts) != c.sends || o.texts[0] != "heron" {
				t.Errorf("%+v, sent %q, want %s %s sent %d times", got, o.texts, c.state, c.reason, c.sends)
			}
		})
	}
	o := &ownSender{refused: refusal.OwnFinished}
	s, pass := ownLoop(t, o)
	pass()
	if got := s.All()["d1"]; got.State != pagedata.HeldReturned || got.Reason != refusal.OwnFinished || len(o.texts) != 0 {
		t.Errorf("of a session that ended: %+v, sent %q", got, o.texts)
	}
}

// A held message whose taker dies between taking it and saying so is kept once,
// says what bunki knows of it, and is never sent again: not when the session's
// process ends, before or after the send is answered, and not when bunki-core does.
func TestAHeldMessageGoesOnce(t *testing.T) {
	delivered := niwarun.Answer{Outcome: niwarun.Delivered}
	check := func(t *testing.T, s *Store, o *ownSender, pass func(), reason, waiting string) {
		t.Helper()
		k := s.Both()["d1"]
		if k.Returned.Text != "heron" || k.Returned.Reason != reason || k.Held.Text != waiting || waiting != "" && k.Held.State != pagedata.HeldWaiting {
			t.Errorf("returned %+v, held %+v, want heron back as %s and %q waiting", k.Returned, k.Held, reason, waiting)
		}
		o.during = nil
		pass()
		pass()
		if n := len(slices.DeleteFunc(slices.Clone(o.texts), func(s string) bool { return s != "heron" })); n != 1 {
			t.Errorf("the session was sent %q, want heron once", o.texts)
		}
		if n := len(o.texts); n != 1+min(len(waiting), 1) || o.texts[n-1] != cmp.Or(waiting, "heron") {
			t.Errorf("the session was sent %q, want heron and then what waited, %q", o.texts, waiting)
		}
	}
	for _, c := range []struct {
		name, reason string
		texts        []string
		unsure       string
	}{
		{"it never got it", refusal.OwnNotGot, []string{"heron"}, ""},
		{"it may have got it", ReasonUnreadable, nil, "heron"},
	} {
		t.Run(c.name+", known before the answer", func(t *testing.T) {
			o := &ownSender{ready: true, answer: delivered}
			s, pass := ownLoop(t, o)
			o.during = func() {
				if _, err := s.Hold(task1, "egret"); err != nil { // typed meanwhile
					t.Error(err)
				}
				if err := s.HandBackNotGot(task1, c.texts, c.unsure); err != nil {
					t.Error(err)
				}
			}
			pass()
			check(t, s, o, pass, c.reason, "egret")
		})
		t.Run(c.name+", known after it", func(t *testing.T) {
			o := &ownSender{ready: true, answer: delivered}
			s, pass := ownLoop(t, o)
			pass()
			if err := s.HandBackNotGot(task1, c.texts, c.unsure); err != nil {
				t.Fatal(err)
			}
			check(t, s, o, pass, c.reason, "")
		})
	}
	t.Run("bunki-core ends", func(t *testing.T) {
		o := &ownSender{ready: true, answer: delivered}
		s, pass := ownLoop(t, o)
		var next *Store
		o.during = func() { // what a start right then would read
			var err error
			if next, err = Load(s.dir, func() ([]string, error) { return []string{task1.Workspace}, nil }); err != nil {
				t.Error(err)
			}
		}
		pass()
		check(t, next, o, ownPass(t, next, o), ReasonUnreadable, "")
	})
}

// Texts that nothing else has are shown even when their file can't be written, and
// what the file still says of the held one is no longer what's shown.
func TestHandBackNotGotUnwritten(t *testing.T) {
	d, dir := openDir(t)
	s := newStore(t, d, &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)})
	if _, err := s.Hold(task1, "heron"); err != nil {
		t.Fatal(err)
	}
	ownPass(t, s, &ownSender{ready: true, answer: niwarun.Answer{Outcome: niwarun.Delivered}})()
	folder := filepath.Join(dir, "held")
	if err := os.Chmod(folder, 0o500); err != nil { //nolint:gosec // a folder
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(folder, 0o700) }() //nolint:gosec // a folder
	if err := s.HandBackNotGot(task1, []string{"egret"}, "heron"); err == nil {
		t.Error("nothing said that the texts aren't in a file")
	}
	if k := s.Both()["d1"]; k.Held.There() || k.Returned.Text != "heron\n\negret" || !k.Returned.Unsaved {
		t.Errorf("held %+v, returned %+v", k.Held, k.Returned)
	}

	// The next write that works saves all of it.
	if err := os.Chmod(folder, 0o700); err != nil { //nolint:gosec // a folder
		t.Fatal(err)
	}
	if err := s.HandBackNotGot(task1, []string{"stork"}, ""); err != nil {
		t.Fatal(err)
	}
	for _, s := range []*Store{s, newStore(t, d, &clock{})} {
		if k := s.Both()["d1"]; k.Returned.Text != "heron\n\negret\n\nstork" || k.Returned.Unsaved {
			t.Errorf("once written, returned %+v", k.Returned)
		}
	}
}

// A send that ended unsure is handed back in the same way: in memory when its file
// can't be written, or is one bunki couldn't read, and taken back from there. It stays
// unsaved when another message's result can't be written either.
func TestHandBackUnwritten(t *testing.T) {
	d, dir := openDir(t)
	s := newStore(t, d, &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)})
	folder := filepath.Join(dir, "held")
	if err := d.MakeDir(Dir); err != nil {
		t.Fatal(err)
	}
	mode := func(m os.FileMode) {
		if err := os.Chmod(folder, m); err != nil {
			t.Error(err)
		}
	}
	defer mode(0o700)
	mode(0o500)
	if _, err := s.HandBack(task1, "heron"); err == nil {
		t.Error("nothing said that the text isn't in a file")
	}
	check := func(when string) {
		t.Helper()
		if m := s.Both()["d1"].Returned; m.Text != "heron" || m.Reason != ReasonUnreadable || !m.Unsaved {
			t.Errorf("%s, returned %+v", when, m)
		}
	}
	check("unwritten")

	s.mu.Lock()
	k := s.msgs["d1"]
	k.Held = s.newMessage(task1, "egret", pagedata.HeldSending)
	s.msgs["d1"] = k
	s.mu.Unlock()
	if err := s.finish("d1", niwarun.Answer{Outcome: niwarun.Delivered}); err == nil {
		t.Error("nothing said that the result isn't in a file")
	}
	check("beside a delivery that's unwritten too")

	// One that's returned itself joins it.
	s.mu.Lock()
	k = s.msgs["d1"]
	k.Held = s.newMessage(task1, "egret", pagedata.HeldSending)
	s.msgs["d1"] = k
	s.mu.Unlock()
	if err := s.finish("d1", niwarun.Answer{Outcome: niwarun.Refused, Reason: refusal.OwnStopped}); err == nil {
		t.Error("nothing said that the result isn't in a file")
	}
	if m := s.Both()["d1"].Returned; m.Text != "heron\n\negret" || !m.Unsaved {
		t.Errorf("joined by one that's returned, %+v", m)
	}

	mode(0o700)
	if err := os.WriteFile(filepath.Join(folder, "d1.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	s = newStore(t, d, &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)})
	if _, err := s.HandBack(task1, "heron"); !errors.Is(err, ErrUnreadable) {
		t.Errorf("handing back over an unreadable file = %v", err)
	}
	check("over an unreadable file")
	if text, err := s.Withdraw("d1"); err != nil || text != "heron" {
		t.Errorf("taken back %q, %v", text, err)
	}
}

// When the disk refuses what came of a delivery, the message doesn't stay on its way,
// where every later one would wait behind it. A next start can't tell and hands it
// back.
func TestDeliveredButUnwritten(t *testing.T) {
	d, dir := openDir(t)
	s := newStore(t, d, &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)})
	if _, err := s.Hold(task1, "heron"); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, "held")
	defer func() { _ = os.Chmod(folder, 0o700) }() //nolint:gosec // a folder
	o := &ownSender{ready: true, answer: niwarun.Answer{Outcome: niwarun.Delivered}}
	o.during = func() {
		if err := os.Chmod(folder, 0o500); err != nil { //nolint:gosec // a folder
			t.Error(err)
		}
	}
	pass := ownPass(t, s, o)
	pass()
	if m := s.All()["d1"]; m.State != pagedata.HeldDelivered {
		t.Errorf("after the delivery: %+v", m)
	}
	if err := os.Chmod(folder, 0o700); err != nil { //nolint:gosec // a folder
		t.Fatal(err)
	}
	if m := newStore(t, d, &clock{}).Both()["d1"].Returned; m.Text != "heron" || m.Reason != ReasonUnreadable {
		t.Errorf("a next start has %+v", m)
	}
	o.during = nil
	if _, err := s.Hold(task1, "egret"); err != nil {
		t.Fatal(err)
	}
	pass()
	if want := []string{"heron", "egret"}; !slices.Equal(o.texts, want) {
		t.Errorf("sent %q, want %q", o.texts, want)
	}
}

// A file bunki couldn't read is left as it is, and a text handed back meanwhile is
// shown and can be taken back all the same.
func TestHandBackNotGotOverAnUnreadableFile(t *testing.T) {
	d, dir := openDir(t)
	if err := d.MakeDir(Dir); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, Dir, "d1.json")
	if err := os.WriteFile(file, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := newStore(t, d, &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)})
	for _, text := range []string{"heron", "egret"} {
		if err := s.HandBackNotGot(task1, []string{text}, ""); !errors.Is(err, ErrUnreadable) {
			t.Errorf("handing %s back = %v", text, err)
		}
	}
	k := s.Both()["d1"]
	if k.Returned.Text != "heron\n\negret" || k.Returned.Reason != refusal.OwnNotGot || !k.Returned.Unsaved {
		t.Errorf("returned %+v", k.Returned)
	}
	if _, err := s.Hold(task1, "later"); !errors.Is(err, ErrUnreadable) {
		t.Errorf("holding over the file = %v", err)
	}
	if text, err := s.WithdrawMessage("d1", k.Returned.ID); err != nil || text != "heron\n\negret" {
		t.Errorf("taken back %q, %v", text, err)
	}
	if _, err := s.Withdraw("d1"); !errors.Is(err, ErrUnreadable) {
		t.Errorf("taking back again = %v", err)
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "{broken" {
		t.Errorf("the file reads %q, %v", b, err)
	}
}

// The text waiting when a handed-back one can't be written waits on, since a next
// start finds it waiting in the file and sends it. It mustn't read as handed back
// before that.
func TestHandBackUnwrittenBesideAWaitingOne(t *testing.T) {
	d, dir := openDir(t)
	s := newStore(t, d, &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)})
	if _, err := s.Hold(task1, "egret"); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, "held")
	if err := os.Chmod(folder, 0o500); err != nil { //nolint:gosec // a folder
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(folder, 0o700) }() //nolint:gosec // a folder
	if _, err := s.HandBack(task1, "heron"); err == nil {
		t.Error("nothing said that the text isn't in a file")
	}
	waits := func(when string, k Kept) {
		t.Helper()
		if k.Held.Text != "egret" || k.Held.State != pagedata.HeldWaiting {
			t.Errorf("%s, held %+v", when, k.Held)
		}
	}
	k := s.Both()["d1"]
	waits("unwritten", k)
	if k.Returned.Text != "heron" || !k.Returned.Unsaved {
		t.Errorf("returned %+v", k.Returned)
	}
	waits("at the next start", newStore(t, d, &clock{}).Both()["d1"])
}

// A refused text isn't the held message, even when their words are the same: that one
// stays on its way, and what comes of it still counts.
func TestHandBackRefusedWithTheHeldOnesWords(t *testing.T) {
	d, _ := openDir(t)
	s := newStore(t, d, &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)})
	if _, err := s.Hold(task1, "yes"); err != nil {
		t.Fatal(err)
	}
	o := &ownSender{ready: true, answer: niwarun.Answer{Outcome: niwarun.Unreadable}}
	o.during = func() {
		if err := s.HandBackRefused(task1, "yes", refusal.OwnStopped); err != nil {
			t.Error(err)
		}
		if k := s.Both()["d1"]; k.Held.State != pagedata.HeldSending || k.Returned.Reason != refusal.OwnStopped {
			t.Errorf("meanwhile %+v", k)
		}
	}
	ownPass(t, s, o)()
	if m := s.Both()["d1"].Returned; m.Text != "yes\n\nyes" || m.Reason != ReasonUnreadable {
		t.Errorf("returned %+v", m)
	}
}

// Texts a process ended without getting go after the one it may have got, and the
// held message, which none of them is, waits on.
func TestHandBackNotGot(t *testing.T) {
	d, _ := openDir(t)
	s := newStore(t, d, &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)})
	if _, err := s.Hold(task1, "later"); err != nil {
		t.Fatal(err)
	}
	if err := s.HandBackNotGot(task1, []string{"two", "three"}, "one"); err != nil {
		t.Fatal(err)
	}
	k := s.Both()["d1"]
	if k.Held.Text != "later" || k.Held.State != pagedata.HeldWaiting ||
		k.Returned.Text != "one\n\ntwo\n\nthree" || k.Returned.Reason != ReasonUnreadable {
		t.Errorf("held %+v, returned %+v", k.Held, k.Returned)
	}
	if err := s.HandBackNotGot(Task{ID: "../x"}, []string{"two"}, ""); err == nil {
		t.Error("a bad id was taken")
	}
}
