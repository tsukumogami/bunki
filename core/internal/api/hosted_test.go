package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// hostedStage is a server that lists d1, d2 and d3. The real permreq.Hosted
// has d1, whose session id is s1, and requests has the other two.
type hostedStage struct {
	srv      *Server
	h        http.Handler
	hosted   *permreq.Hosted
	reqs     *requests
	list     *listing
	at       atomic.Int64 // the holder's time of day
	answerer child.Answerer
	word     int // of the page's last presence word
}

func (s *hostedStage) advance(d time.Duration) { s.at.Add(int64(d)) }

func newHostedStage(t *testing.T) *hostedStage {
	t.Helper()
	s := &hostedStage{reqs: &requests{}, list: &listing{}}
	for id, sid := range map[string]string{"d1": "s1", "d2": "s2", "d3": "s3"} {
		s.list.sessions = append(s.list.sessions, tasks.Session{DispatchID: id, SessionID: sid, SessionName: id,
			InstancePath: "/ws/" + id, WorkspaceRoot: "/ws", Agent: "claude"})
	}
	s.at.Store(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC).UnixNano())
	s.hosted = permreq.NewHosted(func() time.Time { return time.Unix(0, s.at.Load()) })
	s.hosted.Restore("d1", "/ws", nil)
	s.answerer = s.hosted.Answerer("d1", nil)
	s.srv = testServer(nil, s.list, &conversations{}, nil)
	s.srv.SetStarting(Starting{Niwa: &starter{workspaces: []niwarun.Workspace{{Name: "ws", Root: "/ws"}}}, Version: niwarun.VersionReady})
	s.srv.SetPresence(&presenceTable{answer: "none"})
	s.srv.SetRequests(s.reqs)
	s.srv.SetHosted(s.hosted)
	s.h = s.srv.Handler()
	return s
}

// ask puts a request of d1's to the holder, as its process would, and gives
// the channel its answer comes on.
func (s *hostedStage) ask(req child.Request) <-chan child.Answer {
	answer := make(chan child.Answer, 1)
	go func() {
		a := s.answerer(context.Background(), req)
		a.Handed(true)
		answer <- a
	}()
	return answer
}

func bash(command string) child.Request {
	input, _ := json.Marshal(map[string]string{"command": command})
	return child.Request{ID: "theirs", Tool: "Bash", Input: input}
}

// says posts the page's word on task, once niwa has answered a listing: no word
// is taken before that.
func (s *hostedStage) says(t *testing.T, state, task string) {
	t.Helper()
	s.srv.Tasks(context.Background())
	if rec := postPresence(t, s.srv, s.next("/ws", task, state)); rec.Code != 200 {
		t.Fatalf("%s %s: %d %s", state, task, rec.Code, rec.Body.String())
	}
}

// next is the window's next word.
func (s *hostedStage) next(workspace, task, state string) string {
	s.word++
	return fmt.Sprintf(`{"workspace":%q,"task":%q,"state":%q,"window":"w","word":%d}`, workspace, task, state, s.word)
}

func (s *hostedStage) read(t *testing.T, task string) pagedata.Conversation {
	t.Helper()
	rec := get(t, s.h, "GET", "/api/tasks/"+task+"/conversation?from=0&questions=1", nil)
	var doc pagedata.Conversation
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("%d %s: %v", rec.Code, rec.Body.String(), err)
	}
	return doc
}

// until reads d1's conversation until it's as ok says: the holder shows a
// request, and writes a line, a moment after it's asked or refused.
func (s *hostedStage) until(t *testing.T, what string, ok func(pagedata.Conversation) bool) pagedata.Conversation {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(time.Millisecond) {
		doc := s.read(t, "d1")
		if ok(doc) {
			return doc
		}
		if time.Now().After(end) {
			t.Fatalf("no %s: %+v", what, doc)
		}
	}
}

func (s *hostedStage) card(t *testing.T) *pagedata.Card {
	t.Helper()
	return s.until(t, "card", func(d pagedata.Conversation) bool { return d.Card != nil }).Card
}

// answer posts an answer and checks what the page is told.
func (s *hostedStage) answer(t *testing.T, task, id, body string, code int, want string) {
	t.Helper()
	rec := send(t, s.h, "POST", "/api/tasks/"+task+"/requests/"+id, body, acting)
	if rec.Code != code || rec.Body.String() != want+"\n" {
		t.Errorf("%s to %s: %d %s, want %d %s", body, task, rec.Code, rec.Body.String(), code, want)
	}
}

func answered(t *testing.T, answer <-chan child.Answer) child.Answer {
	t.Helper()
	select {
	case a := <-answer:
		return a
	case <-time.After(20 * time.Second):
		t.Fatal("no answer reached the session")
		return child.Answer{}
	}
}

func lines(doc pagedata.Conversation) []pagedata.Item {
	return slices.DeleteFunc(slices.Clone(doc.Items), func(i pagedata.Item) bool { return i.Kind != pagedata.KindPermission })
}

const (
	allowIt     = `{"answer":"allow"}`
	denyIt      = `{"answer":"deny"}`
	applied     = `{"applied":true}`
	endedAnswer = `{"applied":false,"reason":"ended"}`
)

// A request of a session bunki runs shows as its card, one click answers it,
// and a second click is refused. The holder knows the session by the id niwa
// dispatched it with, which is the listed task's id and not its session id.
func TestHostedCardIsAnsweredOnce(t *testing.T) {
	s := newHostedStage(t)
	s.says(t, "present", "d1")
	first := s.ask(bash("ls"))
	card := s.card(t)
	if card.Tool != "Bash" || card.Text != "ls" {
		t.Fatalf("card = %+v", card)
	}
	s.answer(t, "d1", card.ID, allowIt, 200, applied)
	s.answer(t, "d1", card.ID, denyIt, 409, endedAnswer)
	if a := answered(t, first); !a.Allow || !a.ByPerson {
		t.Errorf("the session was told %+v, want a person's allow", a)
	}
	doc := s.read(t, "d1")
	if ls := lines(doc); doc.Card != nil || len(ls) != 1 || ls[0].Outcome != pagedata.OutcomeAllowed {
		t.Errorf("after the answer: card %+v, lines %+v", doc.Card, ls)
	}

	second := s.ask(bash("rm x"))
	s.answer(t, "d1", s.card(t).ID, denyIt, 200, applied)
	if a := answered(t, second); a.Allow || !a.ByPerson {
		t.Errorf("the session was told %+v, want a person's deny", a)
	}
	if len(s.reqs.applied) != 0 || len(s.reqs.viewed) != 0 {
		t.Errorf("the other holder was told: applied %q, viewed %q", s.reqs.applied, s.reqs.viewed)
	}
}

// fakeHosted holds one request in each of its sessions, and every one of them
// has the same id.
type fakeHosted struct {
	open    map[string]bool
	applied []string
}

func (f *fakeHosted) Owns(task string) bool { _, ok := f.open[task]; return ok }
func (f *fakeHosted) Card(task string) *pagedata.Card {
	if !f.open[task] {
		return nil
	}
	return &pagedata.Card{ID: "r1", Text: "of " + task}
}
func (f *fakeHosted) Question(string) *pagedata.Question { return nil }
func (f *fakeHosted) Lines(string) []pagedata.Item       { return nil }
func (f *fakeHosted) Changes() uint64                    { return 0 }
func (f *fakeHosted) Viewed(permreq.View)                {}
func (f *fakeHosted) Spelled(string, string)             {}
func (f *fakeHosted) AnswerQuestion(ctx context.Context, task, id string, _ []permreq.Pick) string {
	return f.ApplyAnswer(ctx, task, id, true, "")
}
func (f *fakeHosted) ApplyAnswer(_ context.Context, task, id string, _ bool, _ string) string {
	if !f.open[task] || id != "r1" {
		return permreq.AnswerEnded
	}
	f.open[task] = false
	f.applied = append(f.applied, task)
	return ""
}

// niwaHeld is fakeHosted for sessions niwa runs, which alone get a message
// through niwa: what SetRequests takes.
type niwaHeld struct{ *fakeHosted }

func (niwaHeld) Viewed(string, string)                 {}
func (niwaHeld) HandOff(string) string                 { return "" }
func (niwaHeld) Asked(string) map[string]permreq.Asked { return nil }
func (n niwaHeld) Pending(task string) string {
	if !n.open[task] {
		return ""
	}
	return "r1"
}
func (n niwaHeld) Decline(task, id string) bool {
	if n.Pending(task) != id {
		return false
	}
	n.open[task] = false
	return true
}
func (n niwaHeld) ApplyAnswer(task, id string, allow bool, digest string) string {
	return n.fakeHosted.ApplyAnswer(context.Background(), task, id, allow, digest)
}
func (n niwaHeld) AnswerQuestion(task, id string, picks []permreq.Pick) string {
	return n.fakeHosted.AnswerQuestion(context.Background(), task, id, picks)
}

// An answer reaches the request of the session it names and no other, though a
// second session bunki runs and one niwa runs hold a request with the same id.
func TestHostedAnswerStaysWithItsSession(t *testing.T) {
	s := newHostedStage(t)
	fake := &fakeHosted{open: map[string]bool{"d2": true, "d3": true}}
	s.srv.SetHosted(fake)
	s.reqs.card = &pagedata.Card{ID: "r1", Text: "of d1"}
	for _, task := range []string{"d1", "d2", "d3"} {
		if card := s.read(t, task).Card; card == nil || card.Text != "of "+task {
			t.Errorf("%s shows %+v", task, card)
		}
	}
	s.answer(t, "d3", "r1", allowIt, 200, applied)
	if !slices.Equal(fake.applied, []string{"d3"}) || !fake.open["d2"] || s.reqs.card == nil {
		t.Fatalf("d3's answer reached %q; d2 open %t, d1's card %+v", fake.applied, fake.open["d2"], s.reqs.card)
	}
	s.answer(t, "d1", "r1", denyIt, 200, applied)
	if !slices.Equal(s.reqs.applied, []string{"r1 deny"}) || !fake.open["d2"] {
		t.Fatalf("d1's answer: applied %q, d2 open %t", s.reqs.applied, fake.open["d2"])
	}
	s.answer(t, "d3", "r1", allowIt, 409, endedAnswer)
	if rec := send(t, s.h, "POST", "/api/tasks/d9/requests/r1", allowIt, acting); rec.Code != 404 {
		t.Errorf("a session that isn't listed: %d, want 404", rec.Code)
	}
}

// The guard refuses an answer to a request of a session bunki runs as it does
// any other.
func TestHostedAnswerGuarded(t *testing.T) {
	s := newHostedStage(t)
	fake := &fakeHosted{open: map[string]bool{"d1": true}}
	s.srv.SetHosted(fake)
	for name, headers := range map[string]map[string]string{
		"no credential":  {"Origin": "http://" + addr, "X-Bunki-Credential": ""},
		"another origin": {"Origin": "http://evil.example"},
		"no origin":      {},
	} {
		if rec := send(t, s.h, "POST", "/api/tasks/d1/requests/r1", allowIt, headers); rec.Code != 403 {
			t.Errorf("%s: %d, want 403", name, rec.Code)
		}
	}
	if len(fake.applied) != 0 {
		t.Fatalf("applied %q", fake.applied)
	}
}

// Leaving the conversation starts the minute after which its request is
// refused. The page then gets the line with its reason, and a click that comes
// after is told it ended.
func TestHostedRequestEndsWhenThePersonLeaves(t *testing.T) {
	s := newHostedStage(t)
	s.says(t, "present", "d1")
	answer := s.ask(bash("ls"))
	card := s.card(t)
	s.says(t, "left", "d1")
	s.advance(permreq.LeftWait - time.Second)
	if s.read(t, "d1").Card == nil {
		t.Fatal("the card went before the minute was up")
	}
	s.advance(time.Second)
	s.answer(t, "d1", card.ID, allowIt, 409, endedAnswer)
	if a := answered(t, answer); a.Allow || a.ByPerson {
		t.Errorf("the session was told %+v, want a refusal of bunki's", a)
	}
	s.refused(t, pagedata.RefusedLeft)
}

func (s *hostedStage) refused(t *testing.T, reason string) {
	t.Helper()
	doc := s.until(t, "line", func(d pagedata.Conversation) bool { return len(lines(d)) > 0 })
	if l := lines(doc)[0]; doc.Card != nil || l.Outcome != pagedata.OutcomeRefused || l.Reason != reason {
		t.Errorf("card %+v, line %+v, want refused %s", doc.Card, l, reason)
	}
}

// Neither an open conversation nor one whose window lost the focus runs out
// after the minute, only after the limit for every request. A click after that
// is told it ended.
func TestHostedRequestStaysWhileItsConversationIsOpen(t *testing.T) {
	for _, state := range []string{"present", "away"} {
		t.Run(state, func(t *testing.T) {
			s := newHostedStage(t)
			s.says(t, state, "d1")
			answer := s.ask(bash("ls"))
			card := s.card(t)
			s.advance(permreq.AnswerWait - time.Second)
			if s.read(t, "d1").Card == nil {
				t.Fatal("the card went while its conversation was open")
			}
			s.advance(time.Second)
			s.answer(t, "d1", card.ID, allowIt, 409, endedAnswer)
			if a := answered(t, answer); a.Allow {
				t.Error("a click after the limit allowed the call")
			}
			s.refused(t, pagedata.RefusedNoAnswer)
		})
	}
}

// The holder hears that a conversation opened even while niwa has answered no
// listing and the word itself is refused. A word that isn't in shape doesn't
// reach it.
func TestHostedHearsPresenceBeforeTheListings(t *testing.T) {
	s := newHostedStage(t)
	s.list.fail(true)
	for _, body := range []string{
		s.next("ws", "d1", "present"),
		s.next("/ws", "d1", "here"),
	} {
		if rec := postPresence(t, s.srv, body); rec.Code != 400 {
			t.Errorf("%s: %d, want 400", body, rec.Code)
		}
	}
	answer := s.ask(bash("ls"))
	time.Sleep(20 * time.Millisecond)
	if s.hosted.Card("d1") != nil {
		t.Fatal("a refused word opened the conversation")
	}
	if rec := postPresence(t, s.srv, s.next("/ws", "d1", "present")); rec.Code != 503 {
		t.Fatalf("with no listing: %d %s", rec.Code, rec.Body.String())
	}
	for end := time.Now().Add(20 * time.Second); s.hosted.Card("d1") == nil; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the conversation didn't open")
		}
	}
	s.hosted.Refuse("d1", permreq.WhyStopped, true)
	answered(t, answer)
}

// A question of a session bunki runs shows as the holder reads it. Picks that
// don't answer it leave it open, picks that do reach the session once, and
// closing it is a deny.
func TestHostedQuestion(t *testing.T) {
	s := newHostedStage(t)
	s.says(t, "present", "d1")
	question := child.Request{ID: "theirs", Tool: "AskUserQuestion", Question: true, Input: json.RawMessage(
		`{"questions":[{"question":"Which one?","header":"Pick","options":[{"label":"A"},{"label":"B"}],"multiSelect":false}]}`)}
	open := func(d pagedata.Conversation) bool { return d.Question != nil }

	first := s.ask(question)
	doc := s.until(t, "question", open)
	if doc.Card != nil || !reflect.DeepEqual(doc.Question, s.hosted.Question("d1")) {
		t.Fatalf("card %+v, question %+v", doc.Card, doc.Question)
	}
	id, pickB := doc.Question.ID, `{"answer":"choose","picks":[{"question":0,"options":[1]}]}`
	notChosen := `{"applied":false,"reason":"not_chosen"}`
	s.answer(t, "d1", id, `{"answer":"choose","picks":[{"question":0,"options":[7]}]}`, 409, notChosen)
	s.answer(t, "d1", id, allowIt, 409, notChosen)
	if !open(s.read(t, "d1")) {
		t.Fatal("an answer that chose nothing closed the question")
	}
	s.answer(t, "d1", id, pickB, 200, applied)
	s.answer(t, "d1", id, pickB, 409, endedAnswer)
	if a := answered(t, first); !a.Allow || !a.ByPerson || a.Answers["Which one?"] != "B" {
		t.Errorf("the session was told %+v, want B", a)
	}

	second := s.ask(question)
	id = s.until(t, "second question", open).Question.ID
	s.answer(t, "d1", id, denyIt, 200, applied)
	if a := answered(t, second); a.Allow || a.Message != permreq.DismissMessage {
		t.Errorf("the session was told %+v, want that the person closed it", a)
	}
	if len(s.reqs.picks) != 0 {
		t.Errorf("the other holder got picks: %+v", s.reqs.picks)
	}
}

// The change count moves when either holder's does.
func TestChangesCountBothHolders(t *testing.T) {
	s := newHostedStage(t)
	seq := func() uint64 {
		var doc Changes
		if err := json.Unmarshal(get(t, s.h, "GET", "/api/changes", nil).Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		return doc.Seq
	}
	s.reqs.changes = 5
	if got := seq(); got != 5 {
		t.Fatalf("seq %d, want 5", got)
	}
	s.says(t, "present", "d1")
	answer := s.ask(bash("ls"))
	card := s.card(t)
	if got := seq(); got != 6 {
		t.Errorf("seq %d with a request held, want 6", got)
	}
	s.reqs.changes = 6
	s.answer(t, "d1", card.ID, denyIt, 200, applied)
	answered(t, answer)
	if got := seq(); got != 8 {
		t.Errorf("seq %d after a change in each, want 8", got)
	}
}

// The hosted holder alone serves its sessions, as when bunki-core couldn't
// make its hook socket.
func TestHostedWithoutTheHookSocket(t *testing.T) {
	s := newHostedStage(t)
	s.srv.SetRequests(nil)
	s.says(t, "present", "d1")
	answer := s.ask(bash("ls"))
	s.answer(t, "d1", s.card(t).ID, allowIt, 200, applied)
	answered(t, answer)
	s.answer(t, "d2", "r1", allowIt, 409, endedAnswer)
	if doc := s.read(t, "d2"); doc.Card != nil || doc.Status != pagedata.StatusOK {
		t.Errorf("d2 reads %+v", doc)
	}
}

// A session the holder has is shown only when niwa lists it.
func TestHostedAddsNoSession(t *testing.T) {
	s := newHostedStage(t)
	s.hosted.Restore("d9", "/ws", nil)
	var list pagedata.TaskList
	if err := json.Unmarshal(get(t, s.h, "GET", "/api/tasks", nil).Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, task := range list.Tasks {
		ids = append(ids, task.ID)
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []string{"d1", "d2", "d3"}) {
		t.Errorf("listed %q", ids)
	}
	if rec := get(t, s.h, "GET", "/api/tasks/d9/conversation", nil); rec.Code != 404 {
		t.Errorf("d9's conversation: %d, want 404", rec.Code)
	}
}

// No notice sends the person to a terminal for a session bunki runs: it has
// none.
func TestHostedHasNoTerminalNotice(t *testing.T) {
	s := newHostedStage(t)
	s.srv.SetMarks(waitingMarker{})
	if n := s.read(t, "d1").Notice; n != nil {
		t.Errorf("d1 has the notice %+v", n)
	}
	if s.read(t, "d2").Notice == nil {
		t.Error("d2, which niwa runs, has no notice")
	}
}

// inOneSecond is a conversation whose items all fall in one second.
type inOneSecond struct{}

func (inOneSecond) ConversationWithCalls(context.Context, tasks.Task, pagedata.ConversationWindow) (pagedata.Conversation, []transcript.Call) {
	return pagedata.Conversation{Schema: pagedata.ConversationSchema, Status: pagedata.StatusOK, Items: []pagedata.Item{
		{ID: "call", Kind: pagedata.KindBurst, Calls: 1, Tools: []string{"Bash"}, Time: "2026-01-02T03:04:05.2Z"},
		{ID: "reply", Kind: pagedata.KindPrompt, Text: "done", Time: "2026-01-02T03:04:05.9Z"},
	}}, nil
}

func (inOneSecond) CallText(_ context.Context, _ tasks.Task, p transcript.CallPlace) (pagedata.CallText, transcript.CallPlace) {
	return pagedata.CallText{Status: pagedata.CallTextNotInRecord}, p
}

func (inOneSecond) CallsWithLater(_ context.Context, _ tasks.Task, _ pagedata.Conversation, calls []transcript.Call) ([]transcript.Call, error) {
	return calls, nil
}

// A line that ended in the same second as its call comes after the call, and
// before what followed.
func TestHostedLineInTheSecondOfItsCall(t *testing.T) {
	s := newHostedStage(t)
	s.srv.conversations = inOneSecond{}
	s.advance(500 * time.Millisecond)
	s.says(t, "present", "d1")
	answer := s.ask(bash("ls"))
	s.answer(t, "d1", s.card(t).ID, allowIt, 200, applied)
	answered(t, answer)
	var ids []string
	for _, i := range s.read(t, "d1").Items {
		id, _, _ := strings.Cut(i.ID, "-")
		ids = append(ids, id)
	}
	if want := []string{"call", "request", "reply"}; !slices.Equal(ids, want) {
		t.Errorf("the items come as %q, want %q", ids, want)
	}
}

// earlierPart is an earlier window whose one call still waits at its end. It
// fails the test when the calls past that end are asked for.
type earlierPart struct{ t *testing.T }

func (earlierPart) ConversationWithCalls(context.Context, tasks.Task, pagedata.ConversationWindow) (pagedata.Conversation, []transcript.Call) {
	return pagedata.Conversation{Schema: pagedata.ConversationSchema, Status: pagedata.StatusOK, EndTime: "2026-01-02T03:04:05.1Z", Items: []pagedata.Item{
		{ID: "call", Kind: pagedata.KindBurst, Calls: 1, Tools: []string{"Bash"}},
	}}, []transcript.Call{{Burst: "call", ID: "call", Tool: "Bash"}}
}

func (earlierPart) CallText(_ context.Context, _ tasks.Task, p transcript.CallPlace) (pagedata.CallText, transcript.CallPlace) {
	return pagedata.CallText{Status: pagedata.CallTextNotInRecord}, p
}

func (e earlierPart) CallsWithLater(_ context.Context, _ tasks.Task, _ pagedata.Conversation, calls []transcript.Call) ([]transcript.Call, error) {
	e.t.Error("the calls past the part's end were asked for")
	return calls, nil
}

// An earlier part of a session bunki runs has no second list, though a line
// ended after it: that session's lines are placed by time alone.
func TestHostedEarlierPartHasNoSecondList(t *testing.T) {
	s := newHostedStage(t)
	s.srv.conversations = earlierPart{t}
	s.advance(500 * time.Millisecond)
	s.says(t, "present", "d1")
	answer := s.ask(bash("ls"))
	s.answer(t, "d1", s.card(t).ID, allowIt, 200, applied)
	answered(t, answer)
	if ls := s.hosted.Lines("d1"); len(ls) != 1 {
		t.Fatalf("the session has the lines %+v, want one", ls)
	}
	if doc := s.read(t, "d1"); doc.ItemsWithLines != nil || len(doc.Items) != 1 {
		t.Errorf("the earlier part has %+v and the second list %+v, want its one item and no list", doc.Items, doc.ItemsWithLines)
	}
}

// madeOf answers a read with the items and the calls it has.
type madeOf struct {
	*conversations
	items []pagedata.Item
	calls []transcript.Call
}

func (m *madeOf) ConversationWithCalls(ctx context.Context, t tasks.Task, w pagedata.ConversationWindow) (pagedata.Conversation, []transcript.Call) {
	doc, _ := m.conversations.ConversationWithCalls(ctx, t, w)
	doc.Items = m.items
	return doc, m.calls
}

// linedHosted is a fakeHosted whose sessions have lines.
type linedHosted struct {
	*fakeHosted
	lines []pagedata.Item
}

func (l *linedHosted) Lines(string) []pagedata.Item { return l.lines }

// The lines of a session bunki runs go by their times alone. A line of the
// record too long to read moves none of them, before it or after it.
func TestHostedLinesGoByTimeNearALineLeftOut(t *testing.T) {
	at := func(sec int) string { return time.Date(2026, 1, 2, 3, 4, sec, 0, time.UTC).Format(time.RFC3339) }
	line := func(id string, sec int) pagedata.Item {
		return pagedata.Item{ID: id, Kind: pagedata.KindPermission, Tool: "Bash", Text: "make", Outcome: pagedata.OutcomeAllowed, Time: at(sec)}
	}
	prompt := pagedata.Item{ID: "p", Kind: pagedata.KindPrompt, Time: at(1)}
	burst := pagedata.Item{ID: "a", Kind: pagedata.KindBurst, Calls: 2, Tools: []string{"Bash", "Read"}}
	omitted := pagedata.Item{ID: "o", Kind: pagedata.KindOmitted}
	message := pagedata.Item{ID: "m", Kind: pagedata.KindMessage, Time: at(20)}

	for name, c := range map[string]struct {
		items []pagedata.Item
		want  string
	}{
		"nothing left out":     {[]pagedata.Item{prompt, burst, message}, "p a l1 m l2"},
		"one after the calls":  {[]pagedata.Item{prompt, burst, omitted, message}, "p a o l1 m l2"},
		"one before the calls": {[]pagedata.Item{prompt, omitted, burst, message}, "p o a l1 m l2"},
		"one after a message":  {[]pagedata.Item{prompt, burst, message, omitted}, "p a l1 m o l2"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newHostedStage(t)
			// The calls would split the group, if anything went by them.
			s.srv.conversations = &madeOf{conversations: &conversations{}, items: c.items, calls: []transcript.Call{
				{Burst: "a", ID: "a", Tool: "Bash", Input: "x"}, {Burst: "a", ID: "b", Tool: "Read", Input: "y"},
			}}
			s.srv.SetHosted(&linedHosted{&fakeHosted{open: map[string]bool{"d1": false}}, []pagedata.Item{line("l1", 5), line("l2", 25)}})
			s.reqs.asked = map[string]permreq.Asked{"l1": {At: time.Date(2026, 1, 2, 3, 4, 4, 0, time.UTC), Input: "x"}}
			var got []string
			for _, it := range s.read(t, "d1").Items {
				got = append(got, it.ID)
			}
			if strings.Join(got, " ") != c.want {
				t.Fatalf("the items are %q, want %q", got, c.want)
			}
		})
	}
}
