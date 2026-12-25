package api

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// requests holds at most one card, for task d1, and records the answers it
// applies. handOff names each session whose request was left to it, with
// why; lost makes every answer fail its write to the hook, and outcome,
// when set, is what every answer gives instead.
type requests struct {
	card     *pagedata.Card
	outcome  string
	applied  []string
	handOff  map[string]string
	lost     bool
	lines    []pagedata.Item
	asked    map[string]permreq.Asked
	declined []string
	changes  uint64
	question *pagedata.Question
	viewed   []string
	picks    [][]permreq.Pick
}

func (r *requests) Viewed(taskID, sessionID string) {
	r.viewed = append(r.viewed, taskID+" "+sessionID)
}

func (r *requests) Question(taskID string) *pagedata.Question {
	if taskID != "d1" {
		return nil
	}
	return r.question
}

func (r *requests) AnswerQuestion(taskID, id string, picks []permreq.Pick) string {
	r.picks = append(r.picks, picks)
	return r.outcome
}

func (r *requests) Changes() uint64 { return r.changes }

func (r *requests) Pending(taskID string) string {
	if taskID != "d1" || r.card == nil {
		return ""
	}
	return r.card.ID
}

func (r *requests) Decline(taskID, id string) bool {
	if r.card == nil || taskID != "d1" || id != r.card.ID {
		return false
	}
	r.card = nil
	r.declined = append(r.declined, id)
	return true
}

func (r *requests) HandOff(sessionID string) string { return r.handOff[sessionID] }

func (r *requests) Asked(string) map[string]permreq.Asked { return r.asked }

func (r *requests) Lines(taskID string) []pagedata.Item {
	if taskID != "d1" {
		return nil
	}
	return r.lines
}

// Lines go among the conversation's items after the item they follow: before
// the first later item, else before a trailing no_closing item.
func TestMergeLines(t *testing.T) {
	item := func(id, kind, at string) pagedata.Item { return pagedata.Item{ID: id, Kind: kind, Time: at} }
	items := []pagedata.Item{
		item("p1", pagedata.KindPrompt, "2026-12-01T10:00:00.120Z"),
		item("b1", pagedata.KindBurst, ""),
		item("c1", pagedata.KindClosing, "2026-12-01T10:05:00Z"),
		item("p2", pagedata.KindPrompt, "2026-12-01T10:10:00Z"),
		item("b2", pagedata.KindBurst, ""),
		item("n", pagedata.KindNoClosing, ""),
	}
	lines := []pagedata.Item{
		item("l1", pagedata.KindPermission, "2026-12-01T10:01:00Z"),
		item("l2", pagedata.KindPermission, "2026-12-01T10:11:00Z"),
	}
	var got []string
	for _, it := range mergeLines(items, lines) {
		got = append(got, it.ID)
	}
	if want := "p1,b1,l1,c1,p2,b2,l2,n"; strings.Join(got, ",") != want {
		t.Fatalf("merged %s, want %s", strings.Join(got, ","), want)
	}
	got = got[:0]
	for _, it := range mergeLines(items[:4], lines) {
		got = append(got, it.ID)
	}
	if want := "p1,b1,l1,c1,p2,l2"; strings.Join(got, ",") != want {
		t.Fatalf("merged %s, want %s", strings.Join(got, ","), want)
	}
	if out := mergeLines(items, nil); len(out) != len(items) {
		t.Fatal("no lines changed the items")
	}
}

// waitingMarker marks every task Waiting on a permission request it holds
// no card for.
type waitingMarker struct{}

func (waitingMarker) Read(ts []tasks.Task) []marks.Mark {
	out := make([]marks.Mark, len(ts))
	for i := range ts {
		out[i] = marks.Mark{Mark: pagedata.MarkWaiting, Wait: &pagedata.Wait{Kind: pagedata.WaitPermission}}
	}
	return out
}

func (m waitingMarker) ReadWithTags(ts []tasks.Task) []marks.Mark { return m.Read(ts) }

// A Waiting task's notice says stood_too_long when its session's request
// stood too long, not_delivered when the answer to it didn't reach the
// session, and not_held otherwise or with no request table.
func TestConversationNoticeReason(t *testing.T) {
	notice := func(srv *Server) *pagedata.Notice {
		t.Helper()
		srv.SetMarks(waitingMarker{})
		rec := get(t, srv.Handler(), "GET", "/api/tasks/d1/conversation", nil)
		var doc pagedata.Conversation
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		if doc.Card != nil || doc.Notice == nil {
			t.Fatalf("card %+v notice %+v, want a notice alone", doc.Card, doc.Notice)
		}
		return doc.Notice
	}
	srv := testServer(nil, &source{}, &conversations{}, nil)
	srv.SetRequests(&requests{handOff: map[string]string{"s1": pagedata.NoticeStoodTooLong}})
	if n := notice(srv); n.Reason != pagedata.NoticeStoodTooLong {
		t.Errorf("stood too long: reason %q", n.Reason)
	}
	srv = testServer(nil, &source{}, &conversations{}, nil)
	srv.SetRequests(&requests{handOff: map[string]string{"s2": pagedata.NoticeStoodTooLong}})
	if n := notice(srv); n.Reason != pagedata.NoticeNotHeld {
		t.Errorf("another session stood too long: reason %q", n.Reason)
	}
	srv = testServer(nil, &source{}, &conversations{}, nil)
	srv.SetRequests(&requests{handOff: map[string]string{"s1": pagedata.NoticeNotDelivered}})
	if n := notice(srv); n.Reason != pagedata.NoticeNotDelivered {
		t.Errorf("an answer not delivered: reason %q", n.Reason)
	}
	if n := notice(testServer(nil, &source{}, &conversations{}, nil)); n.Reason != pagedata.NoticeNotHeld {
		t.Errorf("no request table: reason %q", n.Reason)
	}
}

// The task list says requests stay in each terminal only once told so.
func TestTaskListRequestsInTerminal(t *testing.T) {
	read := func(srv *Server) (bool, string) {
		t.Helper()
		rec := get(t, srv.Handler(), "GET", "/api/tasks", nil)
		var list pagedata.TaskList
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
			t.Fatal(err)
		}
		return list.RequestsInTerminal, rec.Body.String()
	}
	srv := testServer(nil, &source{}, &conversations{}, nil)
	if on, body := read(srv); on || !strings.Contains(body, `"requests_in_terminal":false`) {
		t.Fatalf("before: %s", body)
	}
	srv.SetRequestsInTerminal()
	if on, body := read(srv); !on {
		t.Fatalf("after: %s", body)
	}
}

func (r *requests) Card(taskID string) *pagedata.Card {
	if taskID == "d1" {
		return r.card
	}
	return nil
}

func (r *requests) ApplyAnswer(taskID, id string, allow bool, _ string) string {
	if r.outcome != "" {
		return r.outcome
	}
	if r.card == nil || taskID != "d1" || id != r.card.ID {
		return permreq.AnswerEnded
	}
	r.card = nil
	if r.lost {
		return permreq.AnswerNotDelivered
	}
	answer := "deny"
	if allow {
		answer = "allow"
	}
	r.applied = append(r.applied, id+" "+answer)
	return ""
}

func TestConversationCarriesCard(t *testing.T) {
	srv := testServer(nil, &source{}, &conversations{}, nil)
	reqs := &requests{card: &pagedata.Card{ID: "r1", Tool: "Bash", Text: "go test ./...", RaisedAt: "2026-12-01T10:00:00Z"}}
	srv.SetRequests(reqs)
	rec := get(t, srv.Handler(), "GET", "/api/tasks/d1/conversation", nil)
	var doc pagedata.Conversation
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Card == nil || *doc.Card != *reqs.card {
		t.Fatalf("card = %+v, want %+v", doc.Card, reqs.card)
	}
}

func TestAnswerRequest(t *testing.T) {
	srv := testServer(nil, &source{}, &conversations{}, nil)
	reqs := &requests{card: &pagedata.Card{ID: "r1", Tool: "Bash", Text: "ls"}}
	srv.SetRequests(reqs)
	h := srv.Handler()

	for _, c := range []struct {
		name, path, body string
		want             int
		wantBody         string
	}{
		{"an answer that isn't allow or deny", "/api/tasks/d1/requests/r1", `{"answer":"always"}`, 400, ""},
		{"a body that isn't JSON", "/api/tasks/d1/requests/r1", `deny`, 400, ""},
		{"a task that isn't listed", "/api/tasks/d9/requests/r1", `{"answer":"deny"}`, 404, ""},
		{"another request's id", "/api/tasks/d1/requests/r2", `{"answer":"deny"}`, 409, `{"applied":false,"reason":"ended"}`},
		{"the request", "/api/tasks/d1/requests/r1", `{"answer":"allow"}`, 200, `{"applied":true}`},
		{"the request again", "/api/tasks/d1/requests/r1", `{"answer":"deny"}`, 409, `{"applied":false,"reason":"ended"}`},
	} {
		rec := send(t, h, "POST", c.path, c.body, acting)
		if rec.Code != c.want {
			t.Errorf("%s: %d %s, want %d", c.name, rec.Code, rec.Body.String(), c.want)
		}
		if c.wantBody != "" && rec.Body.String() != c.wantBody+"\n" {
			t.Errorf("%s: body %q, want %q", c.name, rec.Body.String(), c.wantBody)
		}
	}
	if len(reqs.applied) != 1 || reqs.applied[0] != "r1 allow" {
		t.Fatalf("applied %q, want only r1 allow", reqs.applied)
	}
}

// An answer whose write to the hook failed is 409 not_delivered, and the
// card is gone.
func TestAnswerNotDelivered(t *testing.T) {
	srv := testServer(nil, &source{}, &conversations{}, nil)
	reqs := &requests{card: &pagedata.Card{ID: "r1", Tool: "Bash", Text: "ls"}, lost: true}
	srv.SetRequests(reqs)
	h := srv.Handler()
	for _, answer := range []string{"allow", "deny"} {
		reqs.card = &pagedata.Card{ID: "r1", Tool: "Bash", Text: "ls"}
		rec := send(t, h, "POST", "/api/tasks/d1/requests/r1", `{"answer":"`+answer+`"}`, acting)
		if rec.Code != 409 || rec.Body.String() != `{"applied":false,"reason":"not_delivered"}`+"\n" {
			t.Errorf("%s: %d %s, want 409 not_delivered", answer, rec.Code, rec.Body.String())
		}
		if reqs.card != nil {
			t.Errorf("%s: the card stayed", answer)
		}
	}
	if len(reqs.applied) != 0 {
		t.Fatalf("applied %q, want nothing", reqs.applied)
	}
}

// A request the table refuses as ended, as it does one a reading saw end in
// the session, is 409 ended, and one it refuses as not shown is 409 not_shown;
// an outcome the table doesn't name is a 500, never ended.
func TestAnswerOutcomes(t *testing.T) {
	srv := testServer(nil, &source{}, &conversations{}, nil)
	reqs := &requests{card: &pagedata.Card{ID: "r1", Tool: "Bash", Text: "ls"}}
	srv.SetRequests(reqs)
	h := srv.Handler()
	for _, c := range []struct {
		outcome  string
		want     int
		wantBody string
	}{
		{permreq.AnswerEnded, 409, `{"applied":false,"reason":"ended"}`},
		{permreq.AnswerNotDelivered, 409, `{"applied":false,"reason":"not_delivered"}`},
		{permreq.AnswerNotShown, 409, `{"applied":false,"reason":"not_shown"}`},
		{"something else", 500, `{"reason":"unknown-outcome"}`},
	} {
		reqs.outcome = c.outcome
		rec := send(t, h, "POST", "/api/tasks/d1/requests/r1", `{"answer":"allow"}`, acting)
		if rec.Code != c.want || rec.Body.String() != c.wantBody+"\n" {
			t.Errorf("%q: %d %s, want %d %s", c.outcome, rec.Code, rec.Body.String(), c.want, c.wantBody)
		}
	}
	if len(reqs.applied) != 0 {
		t.Fatalf("applied %q, want nothing", reqs.applied)
	}
}

// Without a request table, no answer applies.
func TestAnswerWithoutRequests(t *testing.T) {
	h := testServer(nil, &source{}, &conversations{}, nil).Handler()
	if rec := send(t, h, "POST", "/api/tasks/d1/requests/r1", `{"answer":"deny"}`, acting); rec.Code != 409 {
		t.Fatalf("= %d %s, want 409", rec.Code, rec.Body.String())
	}
}

// The guard refuses an answer without the credential or from another
// origin, so the table never sees it.
func TestAnswerGuarded(t *testing.T) {
	srv := testServer(nil, &source{}, &conversations{}, nil)
	reqs := &requests{card: &pagedata.Card{ID: "r1"}}
	srv.SetRequests(reqs)
	h := srv.Handler()
	for name, headers := range map[string]map[string]string{
		"no credential":  {"Origin": "http://" + addr, "X-Bunki-Credential": ""},
		"another origin": {"Origin": "http://evil.example"},
		"no origin":      {},
	} {
		if rec := send(t, h, "POST", "/api/tasks/d1/requests/r1", `{"answer":"allow"}`, headers); rec.Code != 403 {
			t.Errorf("%s: %d, want 403", name, rec.Code)
		}
	}
	if len(reqs.applied) != 0 {
		t.Fatalf("applied %q", reqs.applied)
	}
}

// markedAs marks every task with mark.
type markedAs string

func (m markedAs) Read(ts []tasks.Task) []marks.Mark {
	out := make([]marks.Mark, len(ts))
	for i := range ts {
		out[i] = marks.Mark{Mark: string(m)}
	}
	return out
}

func (m markedAs) ReadWithTags(ts []tasks.Task) []marks.Mark { return m.Read(ts) }

// questionMarker marks every task Waiting on a question tagged with needs,
// the tags only when asked for them, and counts each kind of read.
type questionMarker struct {
	tags          []string
	plain, tagged *int
}

func newQuestionMarker(tags ...string) questionMarker {
	return questionMarker{tags: tags, plain: new(int), tagged: new(int)}
}

func (m questionMarker) marks(ts []tasks.Task, tags []string) []marks.Mark {
	out := make([]marks.Mark, len(ts))
	for i := range ts {
		out[i] = marks.Mark{Mark: pagedata.MarkWaiting, Wait: &pagedata.Wait{Kind: pagedata.WaitQuestion}, DialogNeeds: tags}
	}
	return out
}

func (m questionMarker) Read(ts []tasks.Task) []marks.Mark {
	*m.plain++
	return m.marks(ts, nil)
}

func (m questionMarker) ReadWithTags(ts []tasks.Task) []marks.Mark {
	*m.tagged++
	return m.marks(ts, m.tags)
}

// The task list carries a mark's dialog needs as dialog_needs, and leaves
// the field out when there are none. It's the one route that asks for the
// tags: a conversation's notice reads the marks without them.
func TestTaskListDialogNeeds(t *testing.T) {
	m := newQuestionMarker("s1/000000000001")
	srv := testServer(nil, &source{}, &conversations{}, nil)
	srv.SetMarks(m)
	h := srv.Handler()
	get(t, h, "GET", "/api/tasks", nil)
	get(t, h, "GET", "/api/tasks/d1/conversation", nil)
	if *m.tagged != 1 || *m.plain == 0 {
		t.Fatalf("the task list and a conversation made %d tagged and %d plain reads, want 1 tagged, from the task list, and the conversation's plain", *m.tagged, *m.plain)
	}
}

// The task list carries the dialog needs of the read it asks for.
func TestTaskListDialogNeedsField(t *testing.T) {
	list := func(m Marker) string {
		srv := testServer(nil, &source{}, &conversations{}, nil)
		srv.SetMarks(m)
		return get(t, srv.Handler(), "GET", "/api/tasks", nil).Body.String()
	}
	if body := list(newQuestionMarker("s1/000000000001", "s1/000000000002")); !strings.Contains(body, `"dialog_needs":["s1/000000000001","s1/000000000002"]`) {
		t.Fatalf("tagged question: %s", body)
	}
	for name, m := range map[string]Marker{"untagged question": newQuestionMarker(), "your turn": markedAs(pagedata.MarkYourTurn)} {
		if body := list(m); strings.Contains(body, "dialog_needs") {
			t.Fatalf("%s: %s", name, body)
		}
	}
}

// "Decline and send" runs retask without --interrupt; so does an interrupt
// for a task bunki-core marks Waiting or holds a request for, while one
// for a Working task still interrupts. A delivered send declines the
// request held for the task when it began; a refused or unreadable one
// leaves it held.
func TestSendWhileWaiting(t *testing.T) {
	card := func() *pagedata.Card { return &pagedata.Card{ID: "r1", Tool: "Bash", Text: "make release"} }
	for _, c := range []struct {
		name         string
		mode         string
		mark         string
		card         bool
		answer       niwarun.Answer
		wantCall     string
		wantDeclined bool
		wantResult   string
	}{
		{"decline with a card, delivered", "decline", pagedata.MarkWaiting, true, niwarun.Answer{Outcome: niwarun.Delivered}, "/ws s1 heron", true, "delivered"},
		{"decline with a notice, delivered", "decline", pagedata.MarkWaiting, false, niwarun.Answer{Outcome: niwarun.Delivered}, "/ws s1 heron", false, "delivered"},
		{"interrupt for a Waiting task", "interrupt", pagedata.MarkWaiting, false, niwarun.Answer{Outcome: niwarun.Delivered}, "/ws s1 heron", false, "delivered"},
		{"interrupt with a card the page read as Working", "interrupt", pagedata.MarkWorking, true, niwarun.Answer{Outcome: niwarun.Delivered}, "/ws s1 heron", true, "delivered"},
		{"interrupt for a Working task", "interrupt", pagedata.MarkWorking, false, niwarun.Answer{Outcome: niwarun.Delivered}, "interrupt /ws s1 heron", false, "delivered"},
		{"decline refused", "decline", pagedata.MarkWaiting, true, niwarun.Answer{Outcome: niwarun.Refused, Reason: "transcript-gone"}, "/ws s1 heron", false, "refused"},
		{"decline unreadable", "decline", pagedata.MarkWaiting, true, niwarun.Answer{Outcome: niwarun.Unreadable}, "/ws s1 heron", false, "unreadable"},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := &messenger{answer: c.answer}
			srv := testServer(nil, &source{}, &conversations{}, m)
			srv.SetMarks(markedAs(c.mark))
			reqs := &requests{}
			if c.card {
				reqs.card = card()
			}
			srv.SetRequests(reqs)
			rec := send(t, srv.Handler(), "POST", "/api/tasks/d1/messages", `{"text":"heron","mode":"`+c.mode+`"}`, acting)
			if rec.Code != 200 {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}
			var got ActResult
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Result != c.wantResult || got.RequestDeclined != c.wantDeclined {
				t.Fatalf("answer %s, want %s with request_declined %v", rec.Body.String(), c.wantResult, c.wantDeclined)
			}
			if len(m.calls) != 1 || m.calls[0] != c.wantCall {
				t.Fatalf("retask calls %q, want %q", m.calls, c.wantCall)
			}
			if c.wantDeclined != (len(reqs.declined) == 1) {
				t.Fatalf("declined %q", reqs.declined)
			}
			if c.card && !c.wantDeclined && (reqs.card == nil || reqs.card.ID != "r1") {
				t.Fatalf("the card is %+v, want r1 still held", reqs.card)
			}
		})
	}
}

// A busy refusal of "Decline and send" holds the message and leaves the
// request held.
func TestDeclineBusyHoldsAndKeepsTheCard(t *testing.T) {
	m := &messenger{answer: niwarun.Answer{Outcome: niwarun.Refused, Reason: "busy"}}
	srv := testServer(nil, &source{}, &conversations{}, m)
	srv.SetMarks(markedAs(pagedata.MarkWaiting))
	reqs := &requests{card: &pagedata.Card{ID: "r1"}}
	srv.SetRequests(reqs)
	d, err := appdata.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := d.MakeDir(held.Dir); err != nil {
		t.Fatal(err)
	}
	store, err := held.Load(d, func() ([]string, error) { return []string{"/ws"}, nil })
	if err != nil {
		t.Fatal(err)
	}
	srv.SetHeld(store)
	rec := send(t, srv.Handler(), "POST", "/api/tasks/d1/messages", `{"text":"heron","mode":"decline"}`, acting)
	var got ActResult
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Result != "held" || got.RequestDeclined || reqs.card == nil || len(reqs.declined) != 0 {
		t.Fatalf("answer %s, card %+v, declined %q; want held with the card kept", rec.Body.String(), reqs.card, reqs.declined)
	}
}
