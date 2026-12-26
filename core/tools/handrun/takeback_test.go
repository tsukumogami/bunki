package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	bunkiheld "github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// holder answers in bunki-core's place with messages held. Every read of the
// list gives each message a new id, so a withdrawal is only taken with the id
// from the read just before.
type holder struct {
	holding
	t     *testing.T
	b     *bench
	mu    sync.Mutex
	reads int
	asked int // withdrawals
}

// holding is what a holder starts with.
type holding struct {
	list pagedata.TaskList
	// replies are the answers to the first withdrawals; the ones after them
	// succeed. The message is gone after a 404.
	replies []statusError
	noList  bool // the list can't be read
	message int  // the status a message is answered with, or cut for no answer
}

// cut is a connection closed before the answer.
const cut = -1

func (s *holder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	answer := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/api/session":
		answer(map[string]string{"credential": "stand-in"})
	case s.message != 0 && r.Method == http.MethodPost && r.URL.Path == "/api/tasks/"+dispatchID+"/messages":
		if s.message == cut {
			panic(http.ErrAbortHandler)
		}
		w.WriteHeader(s.message)
	case r.Method == http.MethodGet && r.URL.Path == "/api/tasks":
		if s.noList {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if len(s.b.verbs("cleanup")) > 0 {
			s.list.Tasks = nil
		}
		s.reads++
		n := 0
		s.each(func(_ string, m *pagedata.Held) bool {
			n++
			m.ID = fmt.Sprintf("m%d-%d", s.reads, n)
			return true
		})
		answer(s.list)
	case r.Method == http.MethodDelete:
		s.asked++
		if len(s.b.verbs("stop")) > 0 {
			s.t.Error("a message was withdrawn after the session was stopped")
		}
		reply := statusError{code: http.StatusOK}
		if len(s.replies) > 0 {
			reply, s.replies = s.replies[0], s.replies[1:]
		}
		text, found := "", false
		s.each(func(task string, m *pagedata.Held) bool {
			if r.URL.Path != "/api/tasks/"+task+"/held" || r.URL.RawQuery != "message="+m.ID {
				return true
			}
			text, found = m.Text, true
			return reply.code != http.StatusOK && reply.code != http.StatusNotFound
		})
		if !found {
			s.t.Errorf("%s names no message as the last list gave it", r.URL)
		}
		w.WriteHeader(reply.code)
		answer(map[string]string{"text": text, "reason": reply.reason})
	default:
		s.t.Errorf("bunki-core was asked %s %s", r.Method, r.URL)
		http.NotFound(w, r)
	}
}

// each goes through every message in the list, and drops the ones keep
// returns false for.
func (s *holder) each(keep func(task string, m *pagedata.Held) bool) {
	for i := range s.list.Tasks {
		t := &s.list.Tasks[i]
		if t.Held != nil && !keep(t.ID, t.Held) {
			t.Held = nil
		}
	}
	for _, place := range []*[]pagedata.HeldTask{&s.list.HeldBeside, &s.list.HeldElsewhere} {
		var left []pagedata.HeldTask
		for _, t := range *place {
			if keep(t.ID, &t.Held) {
				left = append(left, t)
			}
		}
		*place = left
	}
}

// standInCore has the run start a program that prints base as bunki-core
// prints its address, and ends when its input does. Each start shows in niwa's
// calls, by the question bunki-core itself asks first. As it first ends it
// copies the log of those calls to the file whose path is returned.
func standInCore(t *testing.T, b *bench, h *hand, base string) string {
	t.Helper()
	ended := filepath.Join(b.l.Root, "calls-when-core-ended")
	h.coreBin = filepath.Join(b.l.Root, "stand-in-core")
	b.write(h.coreBin, "#!/bin/sh\n'"+filepath.Join(b.l.NiwaDir, "niwa")+"' sessions --json bunki-version-probe >/dev/null 2>&1\n"+
		"echo '"+base+"#code'\ncat >/dev/null\n"+
		"[ -e '"+ended+"' ] || cat '"+b.l.CallsLog()+"' >'"+ended+"'\nexit 0\n")
	if err := os.Chmod(h.coreBin, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.stopCore() })
	return ended
}

// TestTakeBack removes a session bunki may still hold a message for. What
// comes of the withdrawal never keeps the removal from following, and unless
// it's sure that nothing is left to send, bunki-core has ended before niwa
// stops the session, and isn't started again.
func TestTakeBack(t *testing.T) {
	const other = "d-0000someoneelse"
	listed := func(task, state, text string) pagedata.TaskEntry {
		e := pagedata.TaskEntry{ID: task, Name: task, Mark: pagedata.MarkWorking}
		if text != "" {
			e.Held = &pagedata.Held{State: state, Text: text}
		}
		return e
	}
	apart := func(task, state, text string) []pagedata.HeldTask {
		return []pagedata.HeldTask{{ID: task, Name: task, Held: pagedata.Held{State: state, Text: text}}}
	}
	ownHeld := pagedata.TaskList{Tasks: []pagedata.TaskEntry{listed(dispatchID, pagedata.HeldWaiting, "PING1")}}
	const failed = "wasn't taken back: "

	setUp := func(t *testing.T, s *holder) (*bench, *hand, string) {
		t.Helper()
		b := newBench(t)
		b.clock = newHandClock()
		if err := b.check(context.Background()); err != nil {
			t.Fatal(err)
		}
		h, err := newHand(b.tool)
		if err != nil {
			t.Fatal(err)
		}
		// A test's list is shared with its other cases, so it's copied.
		data, err := json.Marshal(s.list)
		if err != nil {
			t.Fatal(err)
		}
		s.list = pagedata.TaskList{}
		if err := json.Unmarshal(data, &s.list); err != nil {
			t.Fatal(err)
		}
		s.t, s.b = t, b
		server := httptest.NewServer(s)
		t.Cleanup(server.Close)
		h.dispatched = true
		h.session = session{task: dispatchID, id: sessionID, path: b.instancePath()}
		h.sent = []string{"RUN 1", "PING1", "RUN 3"}
		h.lim.poll = time.Second
		b.list(listedName(h))
		b.out.forget()
		return b, h, server.URL + "/"
	}
	removed := func(t *testing.T, b *bench, r removal, want fault) {
		t.Helper()
		if !r.clean || r.fault != want {
			t.Errorf("got %+v, want the session removed and the fault %q; it printed:\n%s", r, want, b.out)
		}
		b.onlyOurs()
		b.quietOnceStopped()
		if s, c := len(b.verbs("stop")), len(b.verbs("cleanup")); s != 1 || c != 1 || len(b.verbs("retask")) != 0 {
			t.Errorf("niwa was asked for %v, want one stop and one cleanup", b.calls())
		}
	}

	for _, c := range []struct {
		name  string
		serve holding
		asked int    // withdrawals
		says  string // why it isn't sure, or "" when it is
	}{
		{"one waiting for the turn's end", holding{list: ownHeld}, 1, ""},
		{"one handed back, and one held beside it", holding{list: pagedata.TaskList{
			Tasks:      []pagedata.TaskEntry{listed(dispatchID, pagedata.HeldReturned, "RUN 3")},
			HeldBeside: apart(dispatchID, pagedata.HeldWaiting, "PING1"),
		}}, 2, ""},
		{"two joined, of a session shown as gone", holding{list: pagedata.TaskList{
			HeldElsewhere: apart(dispatchID, pagedata.HeldReturned, "RUN 3\n\nPING1"),
		}}, 1, ""},
		{"nothing held", holding{list: pagedata.TaskList{
			Tasks: []pagedata.TaskEntry{listed(dispatchID, "", "")},
		}}, 0, ""},
		{"only the notice of one delivered", holding{list: pagedata.TaskList{
			Tasks: []pagedata.TaskEntry{listed(dispatchID, pagedata.HeldDelivered, "PING1")},
		}}, 0, ""},
		{"one this run didn't send", holding{list: pagedata.TaskList{
			Tasks: []pagedata.TaskEntry{listed(dispatchID, pagedata.HeldWaiting, "a person's words")},
		}}, 0, "this run didn't send"},
		{"one joined to words this run didn't send", holding{list: pagedata.TaskList{
			Tasks: []pagedata.TaskEntry{listed(dispatchID, pagedata.HeldReturned, "PING1\n\na person's words")},
		}}, 0, "this run didn't send"},
		{"the same words held for other sessions", holding{list: pagedata.TaskList{
			Tasks: []pagedata.TaskEntry{listed(dispatchID, "", ""), listed(other, pagedata.HeldWaiting, "PING1")},
			// One of a session that's gone, too.
			HeldElsewhere: apart(other+"2", pagedata.HeldReturned, "PING1"),
		}}, 0, ""},
		{"one that's already gone", holding{list: ownHeld, replies: []statusError{{code: 404}}}, 1, ""},
		{"one being sent for a while", holding{list: ownHeld, replies: []statusError{{409, "sending"}, {409, "sending"}}}, 3, ""},
		{"one being sent to the end", holding{list: pagedata.TaskList{
			Tasks: []pagedata.TaskEntry{listed(dispatchID, pagedata.HeldSending, "PING1")},
		}}, 0, failed + "bunki was still sending it"},
		{"one bunki can't read", holding{list: ownHeld, replies: []statusError{{409, "held-unreadable"}}}, 1, failed + "bunki-core answered 409"},
		{"one bunki can't let go of", holding{list: ownHeld, replies: []statusError{{500, "held-not-kept"}}}, 1, failed + "bunki-core answered 500"},
		{"a list that can't be read", holding{list: ownHeld, noList: true}, 0, failed + "bunki's list of sessions couldn't be read"},
		{"held messages bunki couldn't read", holding{list: pagedata.TaskList{HeldUnreadable: true}}, 0, failed + "bunki couldn't read its held messages"},
		{"a message bunki never answered", holding{message: cut}, 0, "never answered"},
		{"a message bunki answered with an error", holding{message: http.StatusInternalServerError}, 0, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := &holder{holding: c.serve}
			b, h, base := setUp(t, s)
			ended := standInCore(t, b, h, base)
			if err := h.startCore(context.Background()); err != nil {
				t.Fatal(err)
			}
			first := h.core
			if c.serve.message != 0 {
				if f := h.send(context.Background(), "PING2", now); f != notSent {
					t.Errorf("sending gave %q, want %q", f, notSent)
				}
			}
			b.out.forget()
			want := listUnseen
			if c.says == "" {
				want = ""
			}
			removed(t, b, h.remove(context.Background()), want)
			if s.asked != c.asked {
				t.Errorf("bunki was asked to withdraw %d times, want %d", s.asked, c.asked)
			}
			out := b.out.String()
			if c.says == "" {
				if h.core != first || strings.Contains(out, "is stopped before") || len(h.notes) != 0 {
					t.Errorf("it printed:\n%s\nand noted %q, want the same bunki-core running throughout", out, h.notes)
				}
				return
			}
			if !strings.Contains(out, c.says) {
				t.Errorf("it printed:\n%s\nwant %q", out, c.says)
			}
			if h.core != nil {
				t.Error("a bunki-core is running after the removal")
			}
			if len(h.notes) != 1 || !strings.Contains(h.notes[0], "was stopped before the session was") {
				t.Errorf("the record's notes are %q, want one on bunki-core's stop", h.notes)
			}
			calls, err := fixture.ReadCalls(ended)
			if err != nil || len(calls) == 0 {
				t.Fatalf("niwa's calls as bunki-core ended: %v, %v", calls, err)
			}
			for _, call := range calls {
				if len(call.Args) > 0 && (call.Args[0] == "stop" || call.Args[0] == "cleanup") {
					t.Errorf("niwa had been run with %q when bunki-core ended", call.Args)
				}
			}
		})
	}

	// Its next start would send the message, so there is none.
	t.Run("a bunki-core that wasn't running", func(t *testing.T) {
		s := &holder{holding: holding{list: ownHeld}}
		b, h, base := setUp(t, s)
		standInCore(t, b, h, base)
		removed(t, b, h.remove(context.Background()), listUnseen)
		if h.core != nil || s.reads != 0 || s.asked != 0 || len(h.notes) != 0 {
			t.Errorf("bunki-core runs: %v; it was asked for %d lists and %d withdrawals, want none; the notes are %q",
				h.core != nil, s.reads, s.asked, h.notes)
		}
	})
}

// TestHoldEndsTheRun hands the held message back in each of the step's two
// waits, before the command is let go and after, and fails the step in the
// other ways that can leave the message waiting.
func TestHoldEndsTheRun(t *testing.T) {
	const mine, beside, elsewhere = "with the session", "beside it", "of a session shown as gone"
	const unheld, lost, stays = "not taken", "not shown after the restart", "held throughout"
	for _, c := range []struct {
		name, reason, place string
		after               bool // the command was let go
		want                fault
		says                string
	}{
		{"refused at once", "session-unreadable", mine, false, messageRefused, ": session-unreadable\n"},
		{"refused after the turn", "busy-at-turn-end", beside, true, messageRefused, ": busy-at-turn-end\n"},
		{"unread at once", bunkiheld.ReasonUnreadable, elsewhere, false, answerUnread, ""},
		{"unread after the turn", bunkiheld.ReasonUnreadable, mine, true, answerUnread, ""},
		{"bunki doesn't answer that it's held", "", unheld, false, "bunki didn't answer that the message is held", ""},
		{"not held after the restart", "", lost, false, "the message wasn't still held after the restart", ""},
		{"held past the wait", "", stays, true, "no reply to PING1 within 20 seconds", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newBench(t)
			b.clock = newHandClock()
			h, err := newHand(b.tool)
			if err != nil {
				t.Fatal(err)
			}
			h.session = session{task: dispatchID, id: sessionID, path: b.instancePath()}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				answer := func(v any) { _ = json.NewEncoder(w).Encode(v) }
				switch r.Method + " " + r.URL.Path {
				case "POST /api/session":
					answer(map[string]string{"credential": "stand-in"})
				case "POST /api/tasks/" + dispatchID + "/messages":
					if c.place == unheld {
						w.WriteHeader(http.StatusInternalServerError)
						return
					}
					answer(map[string]string{"result": held})
				case "GET /api/tasks/" + dispatchID + "/conversation":
					answer(pagedata.Conversation{Status: pagedata.StatusOK})
				case "GET /api/tasks":
					own := pagedata.TaskEntry{ID: dispatchID, Name: dispatchID, Mark: pagedata.MarkWorking}
					back := pagedata.Held{ID: "m1", State: pagedata.HeldReturned, Text: "PING1", Reason: c.reason}
					list := pagedata.TaskList{}
					switch {
					case c.place == lost:
					case c.place == stays, c.after && !h.has("release", 1):
						own.Held = &pagedata.Held{ID: "m1", State: pagedata.HeldWaiting, Text: "PING1"}
					case c.place == mine:
						own.Held = &back
					case c.place == beside:
						list.HeldBeside = []pagedata.HeldTask{{ID: dispatchID, Name: dispatchID, Held: back}}
					default:
						list.HeldElsewhere = []pagedata.HeldTask{{ID: dispatchID, Name: dispatchID, Held: back}}
					}
					list.Tasks = []pagedata.TaskEntry{own}
					answer(list)
				default:
					t.Errorf("bunki-core was asked %s %s", r.Method, r.URL)
				}
			}))
			t.Cleanup(server.Close)
			standInCore(t, b, h, server.URL+"/")
			if err := h.startCore(context.Background()); err != nil {
				t.Fatal(err)
			}
			if f := h.hold(context.Background()); f != c.want || h.over != c.want {
				t.Errorf("the step gave %q and the run %q, want %q for both", f, h.over, c.want)
			}
			if h.has("release", 1) != c.after {
				t.Errorf("the command was let go: %v, want %v", !c.after, c.after)
			}
			if out := b.out.String(); !strings.Contains(out, c.says) {
				t.Errorf("it printed:\n%s\nwant bunki's reason", out)
			}
		})
	}
}
