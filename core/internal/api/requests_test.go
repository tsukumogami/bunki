package api

import (
	"encoding/json"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// requests holds at most one card, for task d1, and records the answers it
// applies.
type requests struct {
	card    *pagedata.Card
	applied []string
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
