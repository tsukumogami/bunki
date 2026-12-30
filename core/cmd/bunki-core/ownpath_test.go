package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/hostlib/hostlibtest"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	sessionmgr "github.com/tsukumogami/bunki/core/internal/sessions"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// ownRun is a bunki-core with one session of its own, driven as the page does it.
type ownRun struct {
	started
	t    *testing.T
	cred string
	m    sessionmgr.Manager
	own  sessionmgr.Session
	lib  ownLibrary
	word int
}

// startOwnSession starts one in workspace, which may be another path to l.Workspace,
// and has the fake niwa list it there, as niwa writes it.
func startOwnSession(t *testing.T, l fixture.Layout, data, workspace string, lib ownLibrary) (*ownRun, func()) {
	t.Helper()
	s, m, stop := startWithLibrary(t, l, data, lib)
	r := &ownRun{started: s, t: t, cred: s.exchange(t), m: m, lib: lib}
	own, err := m.Start(t.Context(), sessionmgr.StartRequest{Workspace: workspace, Message: "heron"})
	if err != nil {
		t.Fatal(err)
	}
	r.own = own
	lib.SetConversation(own.ID)
	listed := writeMarkSession(t, l, markSession{id: string(own.ID), name: filepath.Base(own.Instance), lines: []string{markPrompt, markReply}})
	listed.DispatchID = string(own.DispatchID)
	listSessions(t, l, []fixture.Listed{listed})
	// A start through the page has no such gap, because start.go calls
	// s.watch.Started(); this test starts the session past the page, so nothing
	// tells the list, and a reading of it can have begun before niwa listed it.
	r.waitFor("the session in the task list", func() bool {
		return slices.ContainsFunc(r.list(t, r.cred).Tasks, func(e pagedata.TaskEntry) bool { return e.ID == r.id() })
	})
	r.waitIdle()
	return r, stop
}

func (r *ownRun) id() string { return string(r.own.DispatchID) }

// entry is the session in the task list.
func (r *ownRun) entry() pagedata.TaskEntry {
	r.t.Helper()
	list := r.list(r.t, r.cred)
	i := slices.IndexFunc(list.Tasks, func(e pagedata.TaskEntry) bool { return e.ID == r.id() })
	if i < 0 {
		r.t.Fatalf("the task list doesn't have the session: %+v", list.Tasks)
	}
	return list.Tasks[i]
}

func (r *ownRun) waitFor(what string, cond func() bool) {
	r.t.Helper()
	waitFor(r.t, what, time.Now(), 20*time.Second, cond)
}

func (r *ownRun) waitIdle() {
	r.t.Helper()
	r.waitFor("the turn's end", func() bool {
		got, ok := r.m.ByDispatch(r.own.DispatchID)
		return ok && got.State == sessionmgr.Running && !got.Working
	})
}

// waitRead waits until the stand-in has read text. The manager hears of a turn a
// moment after it began, so waitIdle alone can be a moment early.
func (r *ownRun) waitRead(text string) {
	r.t.Helper()
	r.waitFor("the session reading "+text, func() bool {
		_, messages, _ := r.got()
		return slices.Contains(messages, text)
	})
}

// open says that a window has the conversation open, with the workspace as the task
// list writes it.
func (r *ownRun) open() {
	r.t.Helper()
	entry := r.entry()
	r.word++
	body := `{"workspace":` + strconv.Quote(entry.WorkspaceRoot) + `,"task":"` + r.id() + `","state":"open","window":"w1","word":` + strconv.Itoa(r.word) + `}`
	if status, out := do(r.t, "POST", r.base+"api/presence", body, map[string]string{"Origin": r.origin, guard.CredentialHeader: r.cred}); status != 204 {
		r.t.Fatalf("open = %d %s", status, out)
	}
}

// send posts text and checks the answer's result.
func (r *ownRun) send(text, mode, want string) map[string]any {
	r.t.Helper()
	got := r.message(r.t, r.cred, r.id(), text, mode)
	if got["result"] != want {
		r.t.Fatalf("%q sent as %s: %v, want %s", text, mode, got, want)
	}
	return got
}

// card waits for the permission request the session raises.
func (r *ownRun) card() *pagedata.Card {
	r.t.Helper()
	var card *pagedata.Card
	r.waitFor("the card", func() bool {
		card = r.conversationDoc(r.t, r.cred, r.id()).Card
		return card != nil
	})
	return card
}

// outcomes are those of the conversation's permission lines, in order.
func (r *ownRun) outcomes() []string {
	r.t.Helper()
	var out []string
	for _, item := range r.conversationDoc(r.t, r.cred, r.id()).Items {
		if item.Outcome != "" {
			out = append(out, item.Outcome)
		}
	}
	return out
}

// got reads the stand-in's log: the environment of each start, the messages it read
// and the behaviour each answer to a request had.
func (r *ownRun) got() (envs [][]string, messages, answers []string) {
	r.t.Helper()
	log, err := os.ReadFile(r.lib.log)
	if err != nil {
		r.t.Fatal(err)
	}
	for line := range bytes.Lines(log) {
		if !bytes.HasSuffix(line, []byte("\n")) {
			break // still being written
		}
		var l struct {
			Env      []string
			Type     string `json:"type"`
			Message  struct{ Content string }
			Response struct {
				Response struct{ Behavior string }
			}
		}
		if err := json.Unmarshal(line, &l); err != nil {
			r.t.Fatalf("%s: %v", line, err)
		}
		switch {
		case l.Env != nil:
			envs = append(envs, l.Env)
		case l.Type == "user":
			messages = append(messages, l.Message.Content)
		case l.Type == "control_response":
			answers = append(answers, l.Response.Response.Behavior)
		}
	}
	return envs, messages, answers
}

// niwaActs fails for a message or a removal niwa was asked for.
func (r *ownRun) niwaActs() {
	r.t.Helper()
	if calls := retaskCalls(r.t, r.l); len(calls) != 0 {
		r.t.Errorf("niwa was asked for %+v", calls)
	}
}

// A session bunki runs itself, through the page's own requests from its start to its
// end: a permission answered and one declined by a message, messages sent in the
// middle of a turn, a restart of bunki-core between two of them. Its workspace is
// reached through a symbolic link, and bunki-core was started from inside a Claude Code
// session. niwa may be one that can't list its holds.
func TestOwnSessionFromStartToEnd(t *testing.T) {
	lib := newOwnLibrary(t)
	for _, unlisted := range []bool{false, true} {
		t.Run("niwa lists no holds "+strconv.FormatBool(unlisted), func(t *testing.T) {
			l, err := fixture.Create(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(t.TempDir(), "link")
			if err := os.Symlink(l.Workspace, link); err != nil {
				t.Fatal(err)
			}
			planted := map[string]string{"CLAUDECODE": "1", "CLAUDE_CODE_ENTRYPOINT": "made-up", "BUNKI_CREDENTIAL": "made-up"}
			for name, value := range planted {
				t.Setenv(name, value)
			}
			lib := lib
			lib.Fake, lib.log = hostlibtest.New(), filepath.Join(t.TempDir(), "log")
			if unlisted {
				lib.Fail("OwnHolds", &hostlib.Refusal{Reason: hostlib.ReasonHoldsNotListed})
			}
			data := filepath.Join(t.TempDir(), "data")
			r, stop := startOwnSession(t, l, data, link, lib)

			// A request waits on the page, and the answer reaches the process.
			r.open()
			r.send("permission", "now", "delivered")
			card := r.card()
			if e := r.entry(); e.Mark != pagedata.MarkWaiting || e.Wait == nil || !e.Wait.Card {
				t.Errorf("while the card is up the session is %s, %+v", e.Mark, e.Wait)
			}
			status, body := do(t, "POST", r.base+"api/tasks/"+r.id()+"/requests/"+card.ID, `{"answer":"allow"}`,
				map[string]string{"Origin": r.origin, guard.CredentialHeader: r.cred})
			var applied api.AnswerResult
			if err := json.Unmarshal(body, &applied); status != 200 || err != nil || !applied.Applied {
				t.Fatalf("the answer = %d %s", status, body)
			}
			r.waitIdle()

			// "Decline and send" while a request is open declines it and goes once.
			r.open()
			r.send("permission", "now", "delivered")
			asked := r.card()
			if got := r.decline(t, r.cred, r.id(), "merlin", asked.ID); got["result"] != "delivered" || got["request_declined"] != true {
				t.Errorf("the page isn't told that the message went and the request was declined: %v", got)
			}
			if c := r.conversationDoc(t, r.cred, r.id()).Card; c != nil {
				t.Errorf("the declined request is still a card: %+v", c)
			}
			r.waitIdle()

			// One sent in the middle of a turn waits. The one that interrupts the turn
			// goes first, and each goes once.
			r.send("long", "now", "delivered")
			r.waitRead("long")
			r.waitFor("the turn", func() bool {
				got, ok := r.m.ByDispatch(r.own.DispatchID)
				return ok && got.Working
			})
			r.send("kestrel", "now", "held")
			if h := r.entry().Held; h == nil || h.State != pagedata.HeldWaiting || h.Text != "kestrel" {
				t.Errorf("the message held is %+v", h)
			}
			r.send("osprey", "interrupt", "delivered")
			r.waitRead("kestrel")
			r.waitIdle()
			if got, want := r.outcomes(), []string{pagedata.OutcomeAllowed, pagedata.OutcomeDeclined}; !slices.Equal(got, want) {
				t.Errorf("the conversation's lines say %q, want %q", got, want)
			}

			// After a restart the session is still bunki's, and goes on when resumed.
			stop()
			first := r.cred
			s, m, _ := startWithLibrary(t, l, data, lib)
			r.started, r.m, r.cred = s, m, s.exchange(t)
			if got := r.send("too soon", "now", "refused"); got["reason"] != refusal.OwnStopped {
				t.Errorf("a message to the stopped session: %v", got)
			}
			if err := m.Resume(t.Context(), r.own.ID); err != nil {
				t.Fatal(err)
			}
			r.waitIdle()
			r.send("teal", "now", "delivered")
			r.waitRead("teal")
			r.waitIdle()
			if err := m.End(t.Context(), r.own.ID); err != nil {
				t.Fatal(err)
			}
			if got := r.send("too late", "now", "refused"); got["reason"] != refusal.OwnFinished {
				t.Errorf("a message to the ended session: %v", got)
			}

			envs, messages, answers := r.got()
			if want := []string{"heron", "permission", "permission", "merlin", "long", "osprey", "kestrel", "teal"}; !slices.Equal(messages, want) {
				t.Errorf("the session read %q, want %q", messages, want)
			}
			if want := []string{"allow", "deny"}; !slices.Equal(answers, want) {
				t.Errorf("its requests were answered %q, want %q", answers, want)
			}
			if len(envs) != 2 {
				t.Errorf("it was started %d times, want 2", len(envs))
			}
			for _, env := range envs {
				for _, entry := range env {
					name, value, _ := strings.Cut(entry, "=")
					if _, ok := planted[name]; ok || strings.Contains(value, first) || strings.Contains(value, r.cred) {
						t.Errorf("the session was given %s", name)
					}
				}
			}
			r.niwaActs()
		})
	}
}

// A session started through a symbolic link to its workspace, whose log is gone after a
// restart, has the workspace the session list names, not the link.
func TestOwnSessionWithoutItsLogKeepsItsWorkspace(t *testing.T) {
	lib := newOwnLibrary(t)
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(l.Workspace, link); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(t.TempDir(), "data")
	r, stop := startOwnSession(t, l, data, link, lib)
	stop()
	logs, err := filepath.Glob(filepath.Join(data, "*", string(r.own.ID)+"*"))
	if err != nil || len(logs) != 1 {
		t.Fatalf("the session's logs are %q, %v", logs, err)
	}
	if err := os.Remove(logs[0]); err != nil {
		t.Fatal(err)
	}
	s, m, _ := startWithLibrary(t, l, data, lib)
	r.started, r.m, r.cred = s, m, s.exchange(t)
	if got, ok := m.ByDispatch(r.own.DispatchID); !ok || got.Workspace != r.entry().WorkspaceRoot {
		t.Errorf("its workspace is %q, %v, and the session list's %q", got.Workspace, ok, r.entry().WorkspaceRoot)
	}
}

// A message whose process ends with no word of it comes back into the box as one that
// may have arrived, and nothing sends it again.
func TestOwnSessionEndsWithAMessageUnread(t *testing.T) {
	lib := newOwnLibrary(t)
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r, _ := startOwnSession(t, l, filepath.Join(t.TempDir(), "data"), l.Workspace, lib)
	r.send("die at the next", "now", "delivered")
	r.waitIdle()
	r.send("wren", "now", "delivered") // the process has it, as far as bunki can tell
	if err := os.WriteFile(filepath.Join(lib.dir, "may-end"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r.waitFor("the message handed back", func() bool {
		h := r.entry().Held
		return h != nil && h.State == pagedata.HeldReturned
	})
	if h := r.entry().Held; h.Text != "wren" || h.Sentence != api.OwnUnsureSentence {
		t.Errorf("the message handed back is %+v", h)
	}
	if got, _ := r.m.ByDispatch(r.own.DispatchID); got.State != sessionmgr.Stopped {
		t.Errorf("the session is %s", got.State)
	}
	if _, messages, _ := r.got(); slices.Contains(messages, "wren") {
		t.Errorf("the stand-in read the message, which this test needs unread: %q", messages)
	}
	r.niwaActs()
}
