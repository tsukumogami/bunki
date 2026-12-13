package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// requests holds at most one card, for task d1, and records the answers it
// applies. stood names the sessions whose request stood too long.
type requests struct {
	card    *pagedata.Card
	applied []string
	stood   map[string]bool
	lines   []pagedata.Item
}

func (r *requests) StoodTooLong(sessionID string) bool { return r.stood[sessionID] }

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

// A Waiting task's notice says stood_too_long when its session's request
// stood too long, and not_held otherwise or with no request table.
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
	srv.SetRequests(&requests{stood: map[string]bool{"s1": true}})
	if n := notice(srv); n.Reason != pagedata.NoticeStoodTooLong {
		t.Errorf("stood too long: reason %q", n.Reason)
	}
	srv = testServer(nil, &source{}, &conversations{}, nil)
	srv.SetRequests(&requests{stood: map[string]bool{"s2": true}})
	if n := notice(srv); n.Reason != pagedata.NoticeNotHeld {
		t.Errorf("another session stood too long: reason %q", n.Reason)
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

func (r *requests) ApplyAnswer(taskID, id string, allow bool) bool {
	if r.card == nil || taskID != "d1" || id != r.card.ID {
		return false
	}
	r.card = nil
	answer := "deny"
	if allow {
		answer = "allow"
	}
	r.applied = append(r.applied, id+" "+answer)
	return true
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
