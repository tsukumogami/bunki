package marks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// wantRead checks one Read result: its mark, and its wait's kind and card,
// or no wait when kind is empty.
func wantRead(t *testing.T, name string, got Mark, mark, kind string, card bool) {
	t.Helper()
	if got.Mark != mark {
		t.Errorf("%s: mark %q, want %q", name, got.Mark, mark)
		return
	}
	switch {
	case kind == "" && got.Wait != nil:
		t.Errorf("%s: wait %+v, want none", name, *got.Wait)
	case kind != "" && got.Wait == nil:
		t.Errorf("%s: no wait, want kind %q", name, kind)
	case kind != "" && (got.Wait.Kind != kind || got.Wait.Card != card):
		t.Errorf("%s: wait %+v, want kind %q card %v", name, *got.Wait, kind, card)
	}
	t.Logf("%s: %s %+v", name, got.Mark, got.Wait)
}

// held is a HeldCard holding a request for each task id in ids.
func held(ids ...string) HeldCard {
	return func(id string) *pagedata.Card {
		for _, h := range ids {
			if h == id {
				return &pagedata.Card{ID: "r-" + id, Tool: "Bash", Text: "ls"}
			}
		}
		return nil
	}
}

func listed(id, session string) tasks.Task {
	t := task(session, "yes")
	t.Entry.ID = id
	return t
}

func TestWaitingKinds(t *testing.T) {
	h := newHarness(t)
	h.write(t, "701.json", `{"sessionId":"perm","status":"waiting","waitingFor":"permission prompt"}`)
	h.write(t, "702.json", `{"sessionId":"question","status":"waiting","waitingFor":"input needed"}`)
	h.write(t, "703.json", `{"sessionId":"other","status":"waiting","waitingFor":"worktree exit dialog"}`)
	h.write(t, "704.json", `{"sessionId":"missing","status":"waiting"}`)
	h.write(t, "705.json", `{"sessionId":"null","status":"waiting","waitingFor":null}`)
	h.write(t, "706.json", `{"sessionId":"object","status":"waiting","waitingFor":{"kind":"x"}}`)
	h.write(t, "707.json", `{"sessionId":"number","status":"waiting","waitingFor":7}`)
	h.write(t, "708.json", `{"sessionId":"stale","status":"busy","waitingFor":"permission prompt"}`)
	h.write(t, "709.json", `{"sessionId":"stale-idle","status":"idle","waitingFor":"input needed"}`)
	h.lines["stale-idle"] = turnEnd

	got := h.marker().Read([]tasks.Task{
		listed("t1", "perm"), listed("t2", "question"), listed("t3", "other"), listed("t4", "missing"),
		listed("t5", "null"), listed("t6", "object"), listed("t7", "number"), listed("t8", "stale"),
		listed("t9", "stale-idle"),
	})
	wantRead(t, "permission prompt", got[0], pagedata.MarkWaiting, pagedata.WaitPermission, false)
	wantRead(t, "input needed", got[1], pagedata.MarkWaiting, pagedata.WaitQuestion, false)
	wantRead(t, "another string", got[2], pagedata.MarkWaiting, pagedata.WaitDialog, false)
	wantRead(t, "no waitingFor", got[3], pagedata.MarkWaiting, pagedata.WaitDialog, false)
	wantRead(t, "null waitingFor", got[4], pagedata.MarkWaiting, pagedata.WaitDialog, false)
	wantRead(t, "object waitingFor", got[5], pagedata.MarkWaiting, pagedata.WaitDialog, false)
	wantRead(t, "number waitingFor", got[6], pagedata.MarkUnknown, "", false)
	wantRead(t, "waitingFor beside busy", got[7], pagedata.MarkWorking, "", false)
	wantRead(t, "waitingFor beside idle", got[8], pagedata.MarkYourTurn, "", false)
}

func TestHeldRequestMarksWaiting(t *testing.T) {
	h := newHarness(t)
	h.write(t, "801.json", `{"sessionId":"busy","status":"busy"}`)
	h.write(t, "802.json", `{"sessionId":"question","status":"waiting","waitingFor":"input needed"}`)
	h.write(t, "803.json", `{"sessionId":"perm","status":"waiting","waitingFor":"permission prompt"}`)
	h.write(t, "804.json", `{"sessionId":"stale","status":"busy","waitingFor":"permission prompt"}`)
	m := h.marker()
	m.SetHeld(held("t1", "t2"))

	got := m.Read([]tasks.Task{listed("t1", "busy"), listed("t2", "question"), listed("t3", "perm"), listed("t4", "stale")})
	wantRead(t, "held, record busy", got[0], pagedata.MarkWaiting, pagedata.WaitPermission, true)
	wantRead(t, "held, record a question", got[1], pagedata.MarkWaiting, pagedata.WaitPermission, true)
	wantRead(t, "not held, record a permission prompt", got[2], pagedata.MarkWaiting, pagedata.WaitPermission, false)
	wantRead(t, "not held, stale waitingFor", got[3], pagedata.MarkWorking, "", false)

	t.Run("an unreadable record", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads a file with no permissions")
		}
		h := newHarness(t)
		h.write(t, "805.json", `{"sessionId":"a","status":"busy"}`)
		h.write(t, "806.json", `{"sessionId":"b","status":"busy"}`)
		for _, f := range []string{"805.json", "806.json"} {
			if err := os.Chmod(filepath.Join(h.home, "sessions", f), 0); err != nil {
				t.Fatal(err)
			}
		}
		m := h.marker()
		m.SetHeld(held("ta"))
		got := m.Read([]tasks.Task{listed("ta", "a"), listed("tb", "b")})
		wantRead(t, "unreadable, held", got[0], pagedata.MarkWaiting, pagedata.WaitPermission, true)
		wantRead(t, "unreadable, not held", got[1], pagedata.MarkUnknown, "", false)
	})

	t.Run("a reading that fails", func(t *testing.T) {
		m := newMarker("", os.ErrNotExist, nil, h.clock.now)
		m.SetHeld(held("ta"))
		got := m.Read([]tasks.Task{listed("ta", "a"), listed("tb", "b")})
		wantRead(t, "no reading, held", got[0], pagedata.MarkWaiting, pagedata.WaitPermission, true)
		wantRead(t, "no reading, not held", got[1], pagedata.MarkUnknown, "", false)
	})

	t.Run("the request ends", func(t *testing.T) {
		m := h.marker()
		var holding bool
		m.SetHeld(func(id string) *pagedata.Card {
			if holding && id == "t1" {
				return &pagedata.Card{ID: "r"}
			}
			return nil
		})
		holding = true
		wantRead(t, "while held", m.Read([]tasks.Task{listed("t1", "busy")})[0], pagedata.MarkWaiting, pagedata.WaitPermission, true)
		holding = false
		wantRead(t, "once ended", m.Read([]tasks.Task{listed("t1", "busy")})[0], pagedata.MarkWorking, "", false)
	})
}

func TestNoticeFor(t *testing.T) {
	waiting := func(kind string, card bool) Mark {
		return Mark{Mark: pagedata.MarkWaiting, Wait: &pagedata.Wait{Kind: kind, Card: card}}
	}
	withIDs := func(short, session string) tasks.Task {
		return tasks.Task{Session: tasks.Session{SessionID: session, ShortID: short}}
	}
	cases := []struct {
		name string
		t    tasks.Task
		m    Mark
		want *pagedata.Notice
	}{
		{"not waiting", withIDs("1a2b3c", "s"), Mark{Mark: pagedata.MarkWorking}, nil},
		{"held card", withIDs("1a2b3c", "s"), waiting(pagedata.WaitPermission, true), nil},
		{"permission not held", withIDs("1a2b3c", "s"), waiting(pagedata.WaitPermission, false),
			&pagedata.Notice{Kind: pagedata.WaitPermission, Reason: pagedata.NoticeNotHeld, Attach: "claude attach 1a2b3c"}},
		{"question", withIDs("1a2b3c", "s"), waiting(pagedata.WaitQuestion, false),
			&pagedata.Notice{Kind: pagedata.WaitQuestion, Attach: "claude attach 1a2b3c"}},
		{"dialog", withIDs("1a2b3c", "s"), waiting(pagedata.WaitDialog, false),
			&pagedata.Notice{Kind: pagedata.WaitDialog, Attach: "claude attach 1a2b3c"}},
		{"no short id uses the session id", withIDs("", "c4d5e6f7-0a1b-4c2d-9e3f-4a5b6c7d8e9f"), waiting(pagedata.WaitQuestion, false),
			&pagedata.Notice{Kind: pagedata.WaitQuestion, Attach: "claude attach c4d5e6f7-0a1b-4c2d-9e3f-4a5b6c7d8e9f"}},
		{"an id with a space", withIDs("1a2b; rm -rf ~", "s"), waiting(pagedata.WaitQuestion, false),
			&pagedata.Notice{Kind: pagedata.WaitQuestion}},
		{"an id starting with a dash", withIDs("-x", "s"), waiting(pagedata.WaitDialog, false),
			&pagedata.Notice{Kind: pagedata.WaitDialog}},
		{"an id of 65 characters", withIDs("a0123456789012345678901234567890123456789012345678901234567890123", "s"), waiting(pagedata.WaitDialog, false),
			&pagedata.Notice{Kind: pagedata.WaitDialog}},
		{"no id at all", withIDs("", ""), waiting(pagedata.WaitPermission, false),
			&pagedata.Notice{Kind: pagedata.WaitPermission, Reason: pagedata.NoticeNotHeld}},
	}
	for _, c := range cases {
		got := NoticeFor(c.t, c.m, nil)
		switch {
		case c.want == nil && got != nil:
			t.Errorf("%s: notice %+v, want none", c.name, *got)
		case c.want != nil && (got == nil || *got != *c.want):
			t.Errorf("%s: notice %+v, want %+v", c.name, got, *c.want)
		}
	}

	// The reason is stood_too_long only for a permission notice whose
	// session's request bunki held until the standing time ran out, and
	// not_delivered only for one whose answer didn't reach the session.
	stood := func(session string) string {
		switch session {
		case "s-stood":
			return pagedata.NoticeStoodTooLong
		case "s-lost":
			return pagedata.NoticeNotDelivered
		case "s-odd":
			return "something else"
		}
		return ""
	}
	for _, c := range []struct {
		name    string
		session string
		m       Mark
		stood   HandOff
		want    *pagedata.Notice
	}{
		{"stood too long", "s-stood", waiting(pagedata.WaitPermission, false), stood,
			&pagedata.Notice{Kind: pagedata.WaitPermission, Reason: pagedata.NoticeStoodTooLong, Attach: "claude attach 1a2b3c"}},
		{"an answer not delivered", "s-lost", waiting(pagedata.WaitPermission, false), stood,
			&pagedata.Notice{Kind: pagedata.WaitPermission, Reason: pagedata.NoticeNotDelivered, Attach: "claude attach 1a2b3c"}},
		{"a reason not among the notice's", "s-odd", waiting(pagedata.WaitPermission, false), stood,
			&pagedata.Notice{Kind: pagedata.WaitPermission, Reason: pagedata.NoticeNotHeld, Attach: "claude attach 1a2b3c"}},
		{"another session", "s-other", waiting(pagedata.WaitPermission, false), stood,
			&pagedata.Notice{Kind: pagedata.WaitPermission, Reason: pagedata.NoticeNotHeld, Attach: "claude attach 1a2b3c"}},
		{"no hand-off function", "s-stood", waiting(pagedata.WaitPermission, false), nil,
			&pagedata.Notice{Kind: pagedata.WaitPermission, Reason: pagedata.NoticeNotHeld, Attach: "claude attach 1a2b3c"}},
		{"a question carries no reason", "s-stood", waiting(pagedata.WaitQuestion, false), stood,
			&pagedata.Notice{Kind: pagedata.WaitQuestion, Attach: "claude attach 1a2b3c"}},
		{"a dialog carries no reason", "s-stood", waiting(pagedata.WaitDialog, false), stood,
			&pagedata.Notice{Kind: pagedata.WaitDialog, Attach: "claude attach 1a2b3c"}},
		{"a card shows no notice", "s-stood", waiting(pagedata.WaitPermission, true), stood, nil},
	} {
		got := NoticeFor(withIDs("1a2b3c", c.session), c.m, c.stood)
		switch {
		case c.want == nil && got != nil:
			t.Errorf("%s: notice %+v, want none", c.name, *got)
		case c.want != nil && (got == nil || *got != *c.want):
			t.Errorf("%s: notice %+v, want %+v", c.name, got, *c.want)
		}
	}
}

// Read hands Observe one Reading per listed session with an id: Out for a
// record reading a state other than waiting, Permission for a permission
// wait, and neither for another wait, a record that can't be read or reads
// Unknown, or a directory that can't be read. A held session's reading is
// its record's, so one reading busy is Out though its mark is Waiting.
func TestReadings(t *testing.T) {
	h := newHarness(t)
	h.write(t, "901.json", `{"sessionId":"idle","status":"idle"}`)
	h.lines["idle"] = turnEnd
	h.write(t, "902.json", `{"sessionId":"busy","status":"busy"}`)
	h.write(t, "903.json", `{"sessionId":"shell","status":"shell"}`)
	h.write(t, "904.json", `{"sessionId":"waiting","status":"waiting","waitingFor":"permission prompt"}`)
	h.write(t, "905.json", `{"sessionId":"strange","status":"dreaming"}`)
	h.write(t, "906.json", `{"sessionId":"number","status":"waiting","waitingFor":7}`)
	h.write(t, "907.json", `{"sessionId":"held","status":"busy"}`)
	h.write(t, "908.json", `{"sessionId":"question","status":"waiting","waitingFor":"input needed"}`)
	m := h.marker()
	m.SetHeld(held("t-held"))
	var got []string
	start := h.clock.now()
	m.SetObserve(func(rd Reading) {
		if rd.At.Before(start) {
			t.Errorf("%s: reading at %v, before the read started at %v", rd.Session, rd.At, start)
		}
		state := "neither"
		switch {
		case rd.Permission && rd.Out:
			state = "both"
		case rd.Permission:
			state = "permission"
		case rd.Out:
			state = "out"
		}
		got = append(got, rd.Session+"="+state)
	})
	gone := task("gone", "no")
	gone.Entry.ID = "t-gone"
	unanswered := task("unanswered", "")
	unanswered.Entry.ID = "t-unanswered"
	read := m.Read([]tasks.Task{
		listed("t-idle", "idle"), listed("t-busy", "busy"), listed("t-shell", "shell"), listed("t-waiting", "waiting"),
		listed("t-strange", "strange"), listed("t-number", "number"), gone, unanswered, listed("t-held", "held"),
		listed("t-question", "question"),
	})
	want := []string{"idle=out", "busy=out", "shell=out", "waiting=permission", "strange=neither", "number=neither",
		"gone=out", "unanswered=neither", "held=out", "question=neither"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("readings %q, want %q", got, want)
	}
	if read[8].Mark != pagedata.MarkWaiting || read[8].Wait == nil || !read[8].Wait.Card {
		t.Fatalf("the held session marked %+v, want Waiting with its card", read[8])
	}
	t.Log("a held session whose record reads busy is marked Waiting with its card and read as out of waiting")

	t.Run("an unreadable record", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads a file with no permissions")
		}
		h := newHarness(t)
		h.write(t, "911.json", `{"sessionId":"a","status":"busy"}`)
		if err := os.Chmod(filepath.Join(h.home, "sessions", "911.json"), 0); err != nil {
			t.Fatal(err)
		}
		m := h.marker()
		var got []Reading
		m.SetObserve(func(rd Reading) { got = append(got, rd) })
		m.Read([]tasks.Task{listed("ta", "a")})
		if len(got) != 1 || got[0].Out || got[0].Permission {
			t.Fatalf("an unreadable record gave %+v, want one reading of neither", got)
		}
	})

	t.Run("a reading that fails", func(t *testing.T) {
		m := newMarker("", os.ErrNotExist, nil, h.clock.now)
		var got []Reading
		m.SetObserve(func(rd Reading) { got = append(got, rd) })
		m.Read([]tasks.Task{listed("t-idle", "idle"), listed("t-busy", "busy")})
		if len(got) != 2 || got[0].Out || got[0].Permission || got[1].Out || got[1].Permission {
			t.Fatalf("a failed reading gave %+v, want two readings of neither", got)
		}
	})

	t.Run("handed over outside the marker's lock", func(t *testing.T) {
		m := h.marker()
		m.SetObserve(func(Reading) {
			// Reading again from the receiver would deadlock if the
			// marker still held its lock.
			m.mu.Lock()
			defer m.mu.Unlock()
		})
		done := make(chan struct{})
		go func() {
			defer close(done)
			m.Read([]tasks.Task{listed("t-busy", "busy")})
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("Observe was called under the marker's lock")
		}
	})
}
