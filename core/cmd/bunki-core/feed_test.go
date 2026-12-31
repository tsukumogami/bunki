package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/watch"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

const (
	// replyLimit is how soon a reply written to a session's record is on the
	// feed.
	replyLimit = 2 * time.Second

	// actLimit is how soon what a person does reaches bunki-core while six
	// feeds are told of changes, or while a stop is kept back.
	actLimit = time.Second

	// stopLimit is how soon a stop is on the feed, once the record says the turn
	// has ended or the session waits on a person, and cutLimit how soon a stop
	// whose turn-end line never comes is.
	stopLimit = 2 * time.Second
	cutLimit  = 5 * time.Second
)

// feedLineOf is one line of a feed.
type feedLineOf struct {
	at    time.Time
	Kind  string                     `json:"kind"`
	Feed  string                     `json:"feed"`
	Whole bool                       `json:"whole"`
	Put   map[string]json.RawMessage `json:"put"`
	Talks map[string]store.Tail      `json:"talks"`
	Drop  []string                   `json:"drop"`
}

// feedReader reads one feed as a page does. It holds each line to the schema.
type feedReader struct {
	t     *testing.T
	id    string
	lines chan feedLineOf
	put   map[string]json.RawMessage
}

// feedSchemaDoc is schema/bunki.feed.v1.json.
func feedSchemaDoc(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "schema", "bunki.feed.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	return schema
}

// window is what a page says one of its windows shows.
func window(workspace, open string) map[string]any {
	return map[string]any{"workspace": workspace, "open": open}
}

func interestOf(t *testing.T, windows ...map[string]any) string {
	t.Helper()
	return string(mustJSON(t, map[string]any{"windows": windows}))
}

// feed opens a feed and returns once its hello is there. It ends with the test.
func (s started) feed(t *testing.T, cred string, windows ...map[string]any) *feedReader {
	t.Helper()
	resp := s.openFeed(t, cred, windows...)
	r := &feedReader{t: t, lines: make(chan feedLineOf, 10000), put: map[string]json.RawMessage{}}
	schema := feedSchemaDoc(t)
	ended := make(chan struct{})
	t.Cleanup(func() { resp.Body.Close(); <-ended })
	go func() {
		defer close(ended)
		defer close(r.lines)
		in := bufio.NewReader(resp.Body)
		for {
			b, err := in.ReadBytes('\n')
			if err != nil {
				return
			}
			line := feedLineOf{at: time.Now()}
			var doc any
			if err := json.Unmarshal(b, &doc); err != nil {
				t.Errorf("a line isn't JSON: %v: %s", err, b)
				return
			}
			if err := validateSchema(schema, doc, "$"); err != nil {
				t.Errorf("a line doesn't match the schema: %v\n%.2000s", err, b)
			}
			if err := json.Unmarshal(b, &line); err != nil {
				t.Errorf("a line can't be read: %v: %s", err, b)
				return
			}
			r.lines <- line
		}
	}()
	r.id = r.next("the hello").Feed
	return r
}

// openFeed asks for a feed and returns the answer with its body unread.
func (s started) openFeed(t *testing.T, cred string, windows ...map[string]any) *http.Response {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, "POST", s.base+"api/feed", strings.NewReader(interestOf(t, windows...)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", s.origin)
	req.Header.Set(guard.CredentialHeader, cred)
	resp, err := (&http.Client{Transport: &http.Transport{}}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("a feed got %d", resp.StatusCode)
	}
	return resp
}

func (r *feedReader) next(what string) feedLineOf {
	r.t.Helper()
	select {
	case line, ok := <-r.lines:
		if !ok {
			r.t.Fatalf("the feed ended before %s", what)
		}
		maps.Copy(r.put, line.Put)
		for _, k := range line.Drop {
			delete(r.put, k)
		}
		return line
	case <-time.After(20 * time.Second):
		r.t.Fatalf("waited 20 seconds for %s", what)
	}
	return feedLineOf{}
}

// until reads on to the first line ok takes.
func (r *feedReader) until(what string, ok func(feedLineOf) bool) feedLineOf {
	r.t.Helper()
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); {
		if line := r.next(what); ok(line) {
			return line
		}
	}
	r.t.Fatalf("30 seconds of lines without %s", what)
	return feedLineOf{}
}

// says is for until: a line that adds text to the session's conversation.
func says(id, text string) func(feedLineOf) bool {
	return func(l feedLineOf) bool {
		return slices.ContainsFunc(l.Talks["talk/"+id].Items, func(it store.TalkItem) bool { return strings.Contains(it.Text, text) })
	}
}

// session is what the feed last said of a session.
func (r *feedReader) session(id string) store.Session {
	r.t.Helper()
	var s store.Session
	if b, ok := r.put["session/"+id]; ok {
		if err := json.Unmarshal(b, &s); err != nil {
			r.t.Fatal(err)
		}
	}
	return s
}

// six are six sessions, each in a workspace of its own and at work.
type six struct {
	l     fixture.Layout
	s     started
	cred  string
	data  string
	stop  func()
	works []worker
}

type worker struct {
	markSession
	root, task string
}

func newSix(t *testing.T) six {
	t.Helper()
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := six{l: l, data: filepath.Join(t.TempDir(), "data")}
	var listed []fixture.Listed
	for i := range 6 {
		w := worker{promptSession(i + 1), filepath.Join(l.Root, fmt.Sprintf("feed-ws-%d", i+1)), ""}
		listed = append(listed, sessionIn(t, l, w.root, w.markSession))
		e.works = append(e.works, w)
	}
	listSessions(t, l, listed)
	e.s, e.stop = startIn(t, l, l.Path(), e.data)
	e.cred = e.s.exchange(t)
	entries := e.s.entriesByName(t, e.cred)
	for i := range e.works {
		e.works[i].task = entries[e.works[i].name].ID
	}
	return e
}

// reply writes an answer of the session to its record.
func (e six) reply(w worker, text string) error {
	return e.signed(w).Say(text)
}

// feeds opens a feed for each of the six and waits for its conversation.
func (e six) feeds(t *testing.T) []*feedReader {
	t.Helper()
	var out []*feedReader
	for _, w := range e.works {
		r := e.s.feed(t, e.cred, window(w.root, w.task))
		r.until("the conversation", says(w.task, "done"))
		out = append(out, r)
	}
	return out
}

// A reply is on the feed within 2 seconds, with one reader, with six on six
// workspaces, and with one whose window is the last of six.
func TestFeedReply(t *testing.T) {
	e := newSix(t)
	measure := func(what string, w worker, r *feedReader, text string) {
		t.Helper()
		began := time.Now()
		if err := e.reply(w, text); err != nil {
			t.Fatal(err)
		}
		took := r.until("the reply", says(w.task, text)).at.Sub(began)
		t.Logf("%s: the reply arrived after %s", what, took.Round(time.Millisecond))
		if took > replyLimit {
			t.Errorf("%s: the reply took %s, want at most %s", what, took, replyLimit)
		}
	}
	first := e.s.feed(t, e.cred, window(e.works[0].root, e.works[0].task))
	first.until("the conversation", says(e.works[0].task, "done"))
	for i := range 3 {
		measure("one reader", e.works[0], first, fmt.Sprintf("alone %d", i))
	}
	readers := e.feeds(t)
	for round := range 2 {
		for i, w := range e.works {
			measure("six readers", w, readers[i], fmt.Sprintf("round %d of %d", round, i))
		}
	}
	var windows []map[string]any
	for _, w := range e.works {
		windows = append(windows, window(w.root, w.task))
	}
	all, last := e.s.feed(t, e.cred, windows...), e.works[5]
	all.until("the last window's conversation", says(last.task, "round 1"))
	measure("six windows", last, all, "to the last window")
}

// signed is the session, for writing its signs.
func (e six) signed(w worker) fixture.Signed {
	in := e.l
	in.Workspace, in.Instance = w.root, filepath.Join(w.root, w.name)
	return fixture.Signed{Layout: in, ID: w.id, PID: w.pid}
}

// stopKind is one way a session stops, and what its entry then says.
type stopKind struct {
	what  string
	mark  string
	asks  bool // whether koto holds a question of the session
	limit time.Duration
	stop  func(fixture.Signed) (*fixture.Stop, error)
}

func stopKinds() []stopKind {
	late := fixture.TurnEndLine{After: 1200 * time.Millisecond}
	return []stopKind{
		{"a question", pagedata.MarkWaiting, false, stopLimit, func(s fixture.Signed) (*fixture.Stop, error) { return s.StopAtQuestion() }},
		{"a permission request", pagedata.MarkWaiting, false, stopLimit, func(s fixture.Signed) (*fixture.Stop, error) {
			return s.StopAtPermission("make lint")
		}},
		{"a turn's end", pagedata.MarkYourTurn, false, stopLimit, func(s fixture.Signed) (*fixture.Stop, error) {
			return s.StopAtTurnEnd(fixture.TurnEndLine{})
		}},
		{"a turn's end with a late line", pagedata.MarkYourTurn, false, stopLimit, func(s fixture.Signed) (*fixture.Stop, error) {
			return s.StopAtTurnEnd(late)
		}},
		{"an interrupted turn", pagedata.MarkYourTurn, false, cutLimit, func(s fixture.Signed) (*fixture.Stop, error) {
			return s.StopAtTurnEnd(fixture.TurnEndLine{Never: true})
		}},
		// koto goes on answering with the question's wait, so it's the last.
		{"a koto question", pagedata.MarkYourTurn, true, stopLimit, func(s fixture.Signed) (*fixture.Stop, error) {
			return s.StopAtKotoQuestion(fixture.TurnEndLine{})
		}},
	}
}

// stops has w stop as k says, and returns the check that the stop comes to r
// in time and in one line, with its mark, what it waits on and no other
// session's entry.
func (e six) stops(t *testing.T, k stopKind, w worker, r *feedReader) func() {
	t.Helper()
	r.until("the session at work", func(feedLineOf) bool { return r.session(w.task).Mark == pagedata.MarkWorking })
	st, err := k.stop(e.signed(w))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Cancel)
	return func() {
		t.Helper()
		key := "session/" + w.task
		line := r.until(k.what, func(l feedLineOf) bool {
			_, put := l.Put[key]
			return put && r.session(w.task).Mark != pagedata.MarkWorking
		})
		took, got := line.at.Sub(st.At), r.session(w.task)
		t.Logf("%s arrived after %s", k.what, took.Round(time.Millisecond))
		if took > k.limit {
			t.Errorf("%s took %s, want at most %s", k.what, took, k.limit)
		}
		if got.Mark != k.mark {
			t.Errorf("%s has the mark %q, want %q", k.what, got.Mark, k.mark)
		}
		switch {
		case k.mark == pagedata.MarkWaiting:
			if got.Wait == nil {
				t.Errorf("%s came without what it waits on: %s", k.what, r.put[key])
			}
		case got.WaitAnswer == nil || got.WaitAnswer.Status != pagedata.WaitOK || got.Closing == nil:
			t.Errorf("%s came without koto's answers or its closing message: %s", k.what, r.put[key])
		case k.asks && len(got.WaitAnswer.Needs) != 1:
			t.Errorf("%s came without its need: %s", k.what, r.put[key])
		case !k.asks && len(got.WaitAnswer.Needs) == 0 && got.ModeAnswer == nil: // The mode is read when koto knows of no wait.
			t.Errorf("%s came without its mode: %s", k.what, r.put[key])
		}
		for other := range line.Put {
			if strings.HasPrefix(other, "session/") && other != key {
				t.Errorf("%s came in one line with %s", k.what, other)
			}
		}
	}
}

// A stop arrives with its mark and its wait line in one line of the feed, within 2
// seconds of the status record's change, or 5 for a turn whose end is never
// written. It does with one reader, whose session stops in each way in turn, and
// with six on six workspaces, each stopping in its own way at once.
func TestFeedStops(t *testing.T) {
	e := newSix(t)
	for _, w := range e.works {
		if err := e.l.OpenAnchor(w.id, 1); err != nil {
			t.Fatal(err)
		}
		if err := fixture.SetWaitAt(e.l.KotoDir, w.id, fixture.NeedsReply{Stdout: fixture.NoWait(fixture.AnchorName(w.id, 1))}); err != nil {
			t.Fatal(err)
		}
		if err := e.l.SetKotoMode(w.id, 1, fixture.KotoMode{Record: fixture.LaunchedAuto(time.Now())}); err != nil {
			t.Fatal(err)
		}
	}
	first, w := e.s.feed(t, e.cred, window(e.works[0].root, e.works[0].task)), e.works[0]
	for _, k := range stopKinds() {
		if err := e.signed(w).StartTurn("go on"); err != nil {
			t.Fatal(err)
		}
		e.stops(t, k, w, first)()
	}
	if err := e.signed(w).StartTurn("go on"); err != nil {
		t.Fatal(err)
	}
	readers := e.feeds(t)
	for round := range 2 {
		var checks []func()
		for i, w := range e.works {
			checks = append(checks, e.stops(t, stopKinds()[(i+round)%6], w, readers[i]))
		}
		for i, check := range checks {
			check()
			if err := e.signed(e.works[i]).StartTurn("go on"); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// A message sent while a stop is kept back goes to niwa at once: neither the
// turn-end line nor koto's answer that the stop waits for holds it up, though the
// window still says that the session works.
func TestSendDuringAHeldStop(t *testing.T) {
	e := newSix(t)
	page := map[string]string{"Origin": e.s.origin, guard.CredentialHeader: e.cred}
	for i, c := range []struct {
		waitsFor string
		line     fixture.TurnEndLine
		koto     float64 // seconds koto takes for the session's wait
	}{
		{"the turn-end line", fixture.TurnEndLine{Never: true}, 0},
		{"koto", fixture.TurnEndLine{}, 5},
	} {
		w := e.works[i]
		if err := e.l.OpenAnchor(w.id, 1); err != nil {
			t.Fatal(err)
		}
		if err := fixture.SetWaitAt(e.l.KotoDir, w.id, fixture.NeedsReply{Stdout: fixture.NoWait(fixture.AnchorName(w.id, 1)), Sleep: c.koto}); err != nil {
			t.Fatal(err)
		}
		if err := e.signed(w).StartTurn("go on"); err != nil {
			t.Fatal(err)
		}
		r := e.s.feed(t, e.cred, window(w.root, w.task))
		r.until("the session at work", func(feedLineOf) bool { return r.session(w.task).Mark == pagedata.MarkWorking })
		st, err := e.signed(w).StopAtTurnEnd(c.line)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(st.Cancel)
		time.Sleep(2 * watch.Tick) // The loop should have seen the stop by then.

		began := time.Now()
		if code, answer := do(t, "POST", e.s.base+"api/tasks/"+w.task+"/messages", `{"text":"heron","mode":"interrupt"}`, page); code != 200 {
			t.Fatalf("a send while the stop waits for %s got %d %s", c.waitsFor, code, answer)
		}
		calls := retaskCalls(t, e.l)
		if len(calls) != i+1 {
			t.Fatalf("the sends ran %+v, want one retask each", calls)
		}
		took := calls[i].At.Sub(began)
		shown := r.until("the stop", func(feedLineOf) bool { return r.session(w.task).Mark == pagedata.MarkYourTurn }).at
		t.Logf("a send while the stop waits for %s reached niwa after %s, %s before the stop showed", c.waitsFor, took.Round(time.Millisecond), shown.Sub(calls[i].At).Round(time.Millisecond))
		if took > actLimit {
			t.Errorf("a send while the stop waits for %s took %s to reach niwa, want at most %s", c.waitsFor, took, actLimit)
		}
		if !shown.After(calls[i].At) {
			t.Errorf("the stop that waits for %s showed %s before the send reached niwa, so it wasn't kept back", c.waitsFor, calls[i].At.Sub(shown))
		}
	}
}

// While six feeds are told of one change after another, a send, a selection
// and an answer to a request each reach bunki-core within a second.
func TestActsBesideFeeds(t *testing.T) {
	e := newSix(t)
	readers := e.feeds(t)
	halt, changing := make(chan struct{}), make(chan error, 1)
	go func() {
		for i := 0; ; i++ {
			for _, w := range e.works {
				if err := e.reply(w, fmt.Sprintf("change %d %s", i, strings.Repeat("x", 4<<10))); err != nil {
					changing <- err
					return
				}
			}
			select {
			case <-halt:
				changing <- nil
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
	}()
	defer func() {
		close(halt)
		if err := <-changing; err != nil {
			t.Error(err)
		}
	}()
	for i, r := range readers {
		r.until("a change", says(e.works[i].task, "change 2"))
	}
	within := func(what string, took time.Duration) {
		t.Helper()
		t.Logf("%s reached bunki-core after %s", what, took.Round(time.Millisecond))
		if took > actLimit {
			t.Errorf("%s took %s to reach bunki-core, want at most %s", what, took, actLimit)
		}
	}
	page := map[string]string{"Origin": e.s.origin, guard.CredentialHeader: e.cred}

	// Another session's conversation is opened, so the feed drops the first's.
	began := time.Now()
	body := interestOf(t, window(e.works[1].root, e.works[1].task))
	if code, answer := do(t, "PUT", e.s.base+"api/feed/"+readers[0].id+"/interest", body, page); code != 204 {
		t.Fatalf("a selection got %d %s", code, answer)
	}
	within("a selection", time.Since(began))
	readers[0].until("the selected conversation", says(e.works[1].task, "change"))

	w := e.works[2]
	began = time.Now()
	if code, answer := do(t, "POST", e.s.base+"api/tasks/"+w.task+"/messages", `{"text":"heron","mode":"now"}`, page); code != 200 {
		t.Fatalf("a send got %d %s", code, answer)
	}
	calls := retaskCalls(t, e.l)
	if len(calls) != 1 {
		t.Fatalf("the send ran %+v, want one retask", calls)
	}
	within("a send", calls[0].At.Sub(began))

	// The hook runs through sh, which bunki-core's own search path doesn't hold.
	t.Setenv("PATH", e.l.NiwaDir+string(os.PathListSeparator)+"/usr/bin"+string(os.PathListSeparator)+"/bin")
	hook, err := fixture.RunHook(e.data, e.l.Root, fixture.HookInput(w.id, fixture.AllowedCommand))
	if err != nil {
		t.Fatal(err)
	}
	c := fixture.Client{Base: e.s.base, Origin: e.s.origin, Credential: e.cred}
	// The route answers 503, ask again, while the feeds' conversations are read
	// in both of the places it shares with the watch loop.
	var card *fixture.ScriptCard
	for end := time.Now().Add(fixture.CardLimit); card == nil; time.Sleep(20 * time.Millisecond) {
		card, err = c.Card(w.task)
		if err != nil && !strings.Contains(err.Error(), "503 Service Unavailable busy, try again") {
			t.Fatal(err)
		}
		if card == nil && time.Now().After(end) {
			t.Fatalf("no card showed within %s: %v", fixture.CardLimit, err)
		}
	}
	began = time.Now()
	if code, answer, err := c.Answer(w.task, card.ID, "allow"); err != nil || code != 200 || answer != `{"applied":true}` {
		t.Fatalf("an answer got %d %s %v", code, answer, err)
	}
	within("an answer", time.Since(began))
	if out, err := hook.Wait(fixture.CardLimit); err != nil || strings.TrimSpace(out) != fixture.AllowLine {
		t.Errorf("the hook printed %q (%v), want the allow line", out, err)
	}
}

// What koto says of a session a window shows is on the feed, its needs, who raised
// them and its workflow's step included, and the watch loop knows of bunki's
// leases: once one has run out, the mode is read again. main.go gives the loop
// both.
func TestFeedKotoWiring(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := l.OpenAnchor(fixture.SessionID, 1); err != nil {
		t.Fatal(err)
	}
	if err := fixture.SetWait(l.KotoDir, fixture.NeedsReply{Stdout: fixture.NoWait("anchor-" + fixture.SessionID)}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.SetNeeds(l.KotoDir, fixture.NeedsReply{Stdout: fixture.NeedsRaisedBy("anchor-"+fixture.SessionID, "report-check")}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.SetContentAt(l.KotoDir, "anchor-"+fixture.SessionID+"/202612140001", fixture.NeedsReply{Stdout: fixture.NeedContent}); err != nil {
		t.Fatal(err)
	}
	launched := fixture.LaunchedAuto(time.Now())
	if err := l.SetKotoMode(fixture.SessionID, 1, fixture.KotoMode{Record: launched}); err != nil {
		t.Fatal(err)
	}
	s, _ := startIn(t, l, l.Path(), filepath.Join(t.TempDir(), "data"))
	cred := s.exchange(t)
	id := s.taskID(t, cred)
	r := s.feed(t, cred, window(l.Workspace, id))
	r.until("the wait and the mode", func(feedLineOf) bool {
		got := r.session(id)
		return got.WaitAnswer != nil && got.ModeAnswer != nil
	})
	if got := r.session(id); got.WaitAnswer.Status != pagedata.WaitOK || got.ModeAnswer.Status != pagedata.ModeNotInteractive {
		t.Fatalf("the feed has the wait %+v and the mode %+v", got.WaitAnswer, got.ModeAnswer)
	}
	var needs store.Needs
	var steps store.Steps
	var raised store.Raiser
	r.until("the needs, what they say, who raised them and the step", func(feedLineOf) bool {
		for key, into := range map[string]any{"needs/" + id: &needs, "steps/" + id: &steps, "raiser/" + id + "/report-check": &raised} {
			b, ok := r.put[key]
			if !ok {
				return false
			}
			if err := json.Unmarshal(b, into); err != nil {
				t.Fatal(err)
			}
		}
		return needs.Status == pagedata.NeedsOK && len(needs.Needs) > 0 && needs.Needs[0].Content.Status != pagedata.ContentReading
	})
	if len(needs.Needs) != 1 || needs.Needs[0].RaisedAt == "" || needs.Needs[0].RaisedBy.Name != "report-check" {
		t.Errorf("the feed has the needs %+v, want the one report-check raised, with its time", needs)
	}
	if got, want := needs.Needs[0].Content, fixture.WantContent(); !reflect.DeepEqual(got, want) {
		t.Errorf("the feed has the need's content %+v, want %+v", got, want)
	}
	if strings.Contains(string(r.put["needs/"+id]), "\"age") {
		t.Errorf("the feed's needs hold an age: %s", r.put["needs/"+id])
	}
	if steps.Status != pagedata.StepsRunning || raised.Wait.Status == "" {
		t.Errorf("the feed has the steps %+v and the raiser's wait %+v", steps, raised.Wait)
	}

	// koto grants a lease that ends soon, and nothing renews or releases it. No
	// file changes, so only the lease's end has the mode read again.
	end := time.Now().Add(3 * time.Second)
	leased := fixture.KotoMode{Record: launched, Leases: []fixture.ModeLease{fixture.LeaseUntil(kotorun.HolderFor(l.Workspace).Arg(), end)}}
	if err := fixture.SetLease(l.KotoDir, fixture.NeedsReply{Stdout: leased.Answer(fixture.SessionID)}); err != nil {
		t.Fatal(err)
	}
	c := fixture.Client{Base: s.base, Origin: s.origin, Credential: cred}
	if _, err := c.Presence(l.Workspace, id, "present"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the mode read after the lease's end", end, 10*time.Second, func() bool {
		calls, err := fixture.ReadCalls(l.KotoLog())
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(calls, func(c fixture.Call) bool {
			return slices.Equal(c.Args, fixture.ModeArgs(fixture.SessionID)) && c.At.After(end)
		})
	})
}

// Every kind of line matches the schema, with every kind of entry and each
// field that can be there, and what a feed never writes doesn't.
func TestFeedSchema(t *testing.T) {
	schema := feedSchemaDoc(t)
	check := func(line any) error {
		var doc any
		if err := json.Unmarshal(mustJSON(t, line), &doc); err != nil {
			t.Fatal(err)
		}
		return validateSchema(schema, doc, "$")
	}
	at, text, armed, start := "2026-12-20T09:00:00Z", "x", true, int64(0)
	created := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	need := "anchor-x/202612200001"
	shown := pagedata.ShownText{Text: text, Shortened: true, FullText: "xx"}
	content := pagedata.NeedContent{Status: pagedata.ContentRead, Needed: &shown, Ask: &shown, Context: &shown, Problem: &shown, Label: &shown,
		Command: "c", CommandWithheld: true, Standing: true, Waiting: []pagedata.ShownText{shown, {Text: text}},
		Options: []pagedata.ContentOption{{Label: shown, Reason: &shown, Description: &shown, Rule: &shown, Standing: true}, {Label: shown}}}
	held := &pagedata.Held{ID: "h", State: pagedata.HeldWaiting, Text: text, Reason: "r", Sentence: "s", Detail: "d",
		Declined: []pagedata.Declined{{Tool: "Bash", Label: "l"}}, Created: at, LastAttempt: at, MayHaveArrived: true, Unsaved: true}
	wait := pagedata.WaitDoc{Status: pagedata.WaitOK, Armed: &armed, Reason: "koto", Session: &text,
		Needs: []pagedata.WaitNeed{{Identity: need, NeedKind: "ask", Blocking: true}},
		Wait: &pagedata.WaitRecord{RecordedAt: at, ActivityHook: pagedata.HookSeen, Items: []pagedata.WaitItem{
			{Kind: "checks", Met: pagedata.MetUnknown, Note: "n", Ref: &text, Checks: []string{"build"}, Needs: []string{need}, Event: &text, At: &at, Task: &text,
				Sessions: []pagedata.WaitSession{{Name: "anchor-y", Task: "y"}}},
			{Kind: "needs", Met: true},
		}}}
	full := map[store.Key]store.Value{
		store.ListKey: store.List{Sessions: []string{"x"}, Mode: "listing", Problems: []pagedata.Problem{{Subject: "niwa", Error: "e"}}, Waiting: true,
			OutOfDate:       &store.OutOfDate{Since: at, Reason: "r"},
			StaleWorkspaces: []store.StaleWorkspace{{Root: "/ws", Since: at, Reason: "r"}},
			HeldElsewhere:   []store.HeldSession{{ID: "z", Name: "z", Held: held, HeldBeside: held}}, HeldUnreadable: true, RequestsInTerminal: true, OwnUnread: true},
		store.SessionKey("x"): store.Session{ID: "x", Name: "x", Created: &created, Agent: "claude", WorkspaceRoot: "/ws", CurrentName: "c",
			DispatchRole: pagedata.DispatchRoles[0], Mark: pagedata.MarkYourTurn, Wait: &pagedata.Wait{Kind: pagedata.WaitPermission, Card: true, Tool: "Bash"}, DialogNeeds: []string{need},
			CanMessage: true, MessageReason: "r", MessageSentence: "s", Held: held, HeldBeside: held, Parent: "y",
			WaitAnswer: &wait, ModeAnswer: &pagedata.ModeDoc{Status: pagedata.ModeInteractive},
			Card: &pagedata.Card{ID: "c", Tool: "Bash", Text: text, Shortened: true, FullText: "xx", TouchesBunki: true, RaisedAt: at},
			Question: &pagedata.Question{ID: "q", RaisedAt: at, AnswerInSession: pagedata.QuestionForRecord, Questions: []pagedata.QuestionPart{
				{Header: "h", Text: text, Multiple: true, Options: []pagedata.QuestionOption{{Label: "l", Description: "d", Preview: "p"}}}}},
			Notice: &pagedata.Notice{Kind: pagedata.WaitPermission, Reason: pagedata.NoticeNotHeld, Attach: "a"}, Closing: &store.Closing{Time: at, Text: text}},
		store.TalkKey("x"): store.Talk{Status: pagedata.StatusOK, Error: "e", Record: "r", Start: &start, Asked: &start, Earlier: true, Unlisted: true,
			Sent: []store.Sent{{ID: "s", Text: text, State: store.SentTaken, Sentence: "s", SentAt: at}},
			Items: []store.TalkItem{{At: &start, Item: pagedata.Item{ID: "i", Kind: pagedata.KindBurst, Time: at, Text: text, Request: &armed, Calls: 2,
				Tools: []string{"Bash"}, Tool: "Bash", Outcome: pagedata.Outcomes[0], Reason: pagedata.RefusalReasons[0], More: 1,
				List: []pagedata.CallFact{{ID: "c", Kind: pagedata.CallRead, About: "Read a", Files: []string{"a"}, FileCount: 1,
					State: pagedata.CallDone, At: at, EndedAt: at, Size: 1}}}}}},
		store.NeedsKey("x"): store.Needs{Status: pagedata.NeedsOK, Unread: true, FamilyUnread: true, ReadFailed: true, Slow: true, Needs: []store.Need{
			{Identity: need, NeedKind: "ask", Text: text, Shortened: true, FullText: "xx", NotifyText: text, RaisedAt: at, RaisedBy: store.NeedRaiser{Name: "x", ID: "x"}, Content: content,
				Choices: []pagedata.Choice{{Label: "l", LabelShortened: true, LabelFullText: "ll", Meaning: "m", MeaningShortened: true, MeaningFullText: "mm"}}}},
			Elsewhere: []store.Elsewhere{{Identity: need, WaitingOn: store.Addressee{Kind: pagedata.AddresseeSession, Name: "x", ID: "x"}}}, Settled: []string{need}},
		store.RaiserKey("x", "some/raiser"): store.Raiser{Wait: wait},
		store.StepsKey("x"): store.Steps{Status: pagedata.StepsRunning, Runs: []pagedata.StepRun{
			{ID: "w", State: "s", LastActivity: at, History: []pagedata.StepEntry{{State: "s", EnteredAt: at}}}}},
		store.LineageKey("/ws"): store.Lineage{Status: store.LineageRead},
	}
	// The least of each: every field left out that can be.
	bare := map[store.Key]store.Value{
		store.ListKey:         store.List{Sessions: []string{}, Mode: "listing", Problems: []pagedata.Problem{}, StaleWorkspaces: []store.StaleWorkspace{}},
		store.SessionKey("x"): store.Session{ID: "x", Mark: pagedata.MarkUnknown, WorkspaceRoot: "/ws"},
		store.TalkKey("x"):    store.Talk{Status: pagedata.StatusNothingRecorded},
		store.NeedsKey("x"):   store.Needs{Status: store.NeedsReading, Needs: []store.Need{}},
		store.RaiserKey("x", "some/raiser"): store.Raiser{
			Wait: pagedata.WaitDoc{Status: pagedata.WaitUpdateKoto}},
		store.StepsKey("x"):     store.Steps{Status: pagedata.StepsNone},
		store.LineageKey("/ws"): store.Lineage{Status: store.LineageNotRead},
	}

	st := store.New()
	reader := st.Reader(store.Interest{Windows: []store.Window{{Workspace: "/ws", Named: "/link", Open: "x"}}})
	next := func(what string) store.Line {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		line, err := reader.Next(ctx)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if err := check(line); err != nil {
			t.Errorf("%s doesn't match the schema: %v\n%s", what, err, mustJSON(t, line))
		}
		return line
	}
	if next("the commit of an empty store").Folders["/link"] != "/ws" {
		t.Error("the first commit doesn't say which folder the window's workspace was settled to")
	}
	st.Commit(full, nil)
	line := next("a commit of every entry")
	if len(line.Put) != len(full)-1 || len(line.Talks) != 1 {
		t.Fatalf("the commit has %d entries and %d conversations, want every one", len(line.Put), len(line.Talks))
	}
	st.Commit(bare, nil)
	next("a later commit of every entry")
	reader = st.Reader(store.Interest{Windows: []store.Window{{Workspace: "/ws", Open: "x"}}})
	if !next("a whole commit").Whole {
		t.Error("a new reader's first commit isn't whole")
	}
	var keys []store.Key
	for k := range bare {
		keys = append(keys, k)
	}
	st.Commit(nil, keys)
	if got := next("a commit that drops every entry").Drop; len(got) != len(keys) {
		t.Errorf("the commit drops %q, want all %d", got, len(keys))
	}
	for _, line := range []store.Line{{Kind: store.LineHello, Feed: "f"}, {Kind: store.LineBeat}} {
		if err := check(line); err != nil {
			t.Errorf("a %s doesn't match the schema: %v", line.Kind, err)
		}
	}

	type doc = map[string]any
	if err := check(doc{"kind": "commit", "seq": 1, "whole": false, "talks": doc{"talk/x": doc{"head": doc{"status": "ok"}, "keep": 0, "items": []any{}}}}); err != nil {
		t.Fatalf("the faults below start from a conversation the schema doesn't take: %v", err)
	}
	put := func(key string, v doc) doc { return doc{"kind": "commit", "put": doc{key: v}} }
	talk := func(v doc) doc { return doc{"kind": "commit", "talks": doc{"talk/x": v}} }
	for name, fault := range map[string]any{
		"no kind":                       doc{"feed": "f"},
		"an unknown kind":               doc{"kind": "news"},
		"a hello without its feed":      doc{"kind": "hello"},
		"a hello with an empty feed id": doc{"kind": "hello", "feed": ""},
		"a hello with a number":         doc{"kind": "hello", "feed": "f", "seq": 1},
		"a beat with entries":           doc{"kind": "beat", "put": doc{}},
		"a commit with another field":   doc{"kind": "commit", "age": 3},
		"a commit's seq as text":        doc{"kind": "commit", "seq": "3"},
		"a commit's seq of 0":           doc{"kind": "commit", "seq": 0},
		"a folder that's empty":         doc{"kind": "commit", "folders": doc{"/link": ""}},
		"a folder for no workspace":     doc{"kind": "commit", "folders": doc{"": "/ws"}},
		"a hello with folders":          doc{"kind": "hello", "feed": "f", "folders": doc{"/link": "/ws"}},
		"a key of no kind":              put("sessions/x", doc{}),
		"a conversation in put":         put("talk/x", doc{"status": "ok"}),
		"a lineage of a session":        put("session/x", doc{"status": "read"}),
		"an unknown lineage":            put("lineage//ws", doc{"status": "ok"}),
		"needs without their status":    put("needs/x", doc{"unread": false, "needs": []any{}}),
		"needs with an unknown status":  put("needs/x", doc{"status": "slow", "unread": false, "needs": []any{}}),
		"steps with another field":      put("steps/x", doc{"status": "none", "task_id": "x"}),
		"a raiser without its wait":     put("raiser/x/y", doc{}),
		"a list without its sessions":   put("list", doc{"mode": "listing", "problems": []any{}, "waiting": false, "stale_workspaces": []any{}}),
		"a session in talks":            doc{"kind": "commit", "talks": doc{"session/x": doc{"head": doc{"status": "ok"}, "keep": 0, "items": []any{}}}},
		"a conversation without keep":   talk(doc{"head": doc{"status": "ok"}, "items": []any{}}),
		"an item without its kind":      talk(doc{"head": doc{"status": "ok"}, "keep": 0, "items": []any{doc{"id": "i"}}}),
		"an item's place as text":       talk(doc{"head": doc{"status": "ok"}, "keep": 0, "items": []any{doc{"id": "i", "kind": "prompt", "at": "1"}}}),
		"a call in an unknown state": talk(doc{"head": doc{"status": "ok"}, "keep": 0, "items": []any{
			doc{"id": "i", "kind": "burst", "list": []any{doc{"id": "c", "kind": "read", "about": "Read a", "state": "busy"}}}}}),
		"a conversation's status":       talk(doc{"head": doc{"status": "busy"}, "keep": 0, "items": []any{}}),
		"a drop of a key of no kind":    doc{"kind": "commit", "drop": []any{"sessions/x"}},
		"a drop of a key without an id": doc{"kind": "commit", "drop": []any{"session/"}},
	} {
		if check(fault) == nil {
			t.Errorf("the schema takes %s", name)
		}
	}

	// A need says when it was raised, and never how old it is.
	needs := func(change func(need doc)) error {
		var v doc
		if err := json.Unmarshal(mustJSON(t, full[store.NeedsKey("x")]), &v); err != nil {
			t.Fatal(err)
		}
		change(v["needs"].([]any)[0].(doc))
		return check(put("needs/x", v))
	}
	if err := needs(func(doc) {}); err != nil {
		t.Fatalf("the faults below start from a need the schema doesn't take: %v", err)
	}
	if needs(func(need doc) { need["age_seconds"] = 95 }) == nil {
		t.Error("the schema takes a need with an age")
	}
	if needs(func(need doc) { delete(need, "raised_at") }) == nil {
		t.Error("the schema takes a need without the time it was raised")
	}
	if needs(func(need doc) { need["raised_at"] = "yesterday" }) == nil {
		t.Error("the schema takes a need raised yesterday")
	}
	for _, status := range pagedata.ContentStatuses {
		if err := needs(func(need doc) { need["content"] = doc{"status": status} }); err != nil {
			t.Errorf("the schema doesn't take a need whose content is %s: %v", status, err)
		}
	}
	for name, content := range map[string]any{
		"no status": doc{}, "an unknown status": doc{"status": "late"}, "another field": doc{"status": "read", "age": 3}, "text alone": "x",
	} {
		if needs(func(need doc) { need["content"] = content }) == nil {
			t.Errorf("the schema takes a need whose content has %s", name)
		}
	}
	if needs(func(need doc) { delete(need, "content") }) == nil {
		t.Error("the schema takes a need without its content")
	}
}
