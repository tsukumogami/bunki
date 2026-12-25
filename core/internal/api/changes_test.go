package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// GET /api/changes answers the request table's change count, 0 with no
// table, in the bunki.changes/v1 document.
func TestChangesDocument(t *testing.T) {
	srv := testServer(nil, sessionSource{map[string]string{"t1": "s1"}}, &conversations{}, nil)
	h := srv.Handler()
	read := func(why string, want uint64) {
		t.Helper()
		rec := <-serve(context.Background(), h, "/api/changes")
		if rec.Code != 200 {
			t.Fatalf("%s: got %d %q", why, rec.Code, rec.Body.String())
		}
		var doc Changes
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		if doc.Schema != "bunki.changes/v1" || doc.Seq != want {
			t.Fatalf("%s: got %+v, want seq %d", why, doc, want)
		}
	}
	read("no request table", 0)
	reqs := &requests{changes: 5}
	srv.SetRequests(reqs)
	read("a table that counted 5 changes", 5)
	reqs.changes = 6
	read("and then a sixth", 6)
}

// markSet stands in for the marker: every task reads the mark it holds now,
// and it counts its reads.
type markSet struct {
	mu    sync.Mutex
	mark  string
	reads int
}

func (m *markSet) set(mark string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mark = mark
}

func (m *markSet) Read(ts []tasks.Task) []marks.Mark {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reads++
	out := make([]marks.Mark, len(ts))
	for i := range out {
		out[i] = marks.Mark{Mark: m.mark}
	}
	return out
}

func (m *markSet) ReadWithTags(ts []tasks.Task) []marks.Mark { return m.Read(ts) }

func listMark(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	if rec.Code != 200 {
		t.Fatalf("task list got %d %q", rec.Code, rec.Body.String())
	}
	var doc pagedata.TaskList
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Tasks) != 1 {
		t.Fatalf("task list holds %d tasks, want 1", len(doc.Tasks))
	}
	return doc.Tasks[0].Mark
}

// GET /api/tasks?recent=1 takes the list from the last read while it's at
// most RecentList old, running no niwa, and still reads every mark afresh;
// an older read, or none, is read again. A plain GET /api/tasks always reads
// niwa's list (bunki#121).
func TestTaskListRecent(t *testing.T) {
	src := &countingSource{}
	srv := testServer(nil, src, &conversations{}, nil)
	m := &markSet{mark: pagedata.MarkWorking}
	srv.SetMarks(m)
	at := time.Unix(1000, 0)
	srv.now = func() time.Time { return at }
	h := srv.Handler()
	list := func(path, why, wantMark string, wantReads int) {
		t.Helper()
		got := listMark(t, <-serve(context.Background(), h, path))
		if got != wantMark {
			t.Fatalf("%s: mark %q, want %q", why, got, wantMark)
		}
		if n := src.count(); n != wantReads {
			t.Fatalf("%s: niwa listed %d times, want %d", why, n, wantReads)
		}
	}

	list("/api/tasks?recent=1", "with no recent read, recent=1 reads niwa", pagedata.MarkWorking, 1)
	m.set(pagedata.MarkWaiting)
	at = at.Add(RecentList)
	list("/api/tasks?recent=1", "a read RecentList old is used, with the mark read afresh", pagedata.MarkWaiting, 1)
	at = at.Add(time.Millisecond)
	list("/api/tasks?recent=1", "a read older than RecentList isn't used", pagedata.MarkWaiting, 2)
	list("/api/tasks", "the plain list reads niwa whatever the recent read", pagedata.MarkWaiting, 3)
	list("/api/tasks?recent=0", "recent other than 1 reads niwa too", pagedata.MarkWaiting, 4)
	if m.reads != 5 {
		t.Fatalf("marks read %d times, want once per list answer, 5", m.reads)
	}
}

// changingSource lists the sessions it holds now and counts its reads.
type changingSource struct {
	mu       sync.Mutex
	sessions map[string]string
	reads    int
}

func (c *changingSource) Sessions(ctx context.Context, roots tasks.Roots) tasks.SourceResult {
	c.mu.Lock()
	ss := map[string]string{}
	for k, v := range c.sessions {
		ss[k] = v
	}
	c.reads++
	c.mu.Unlock()
	return sessionSource{ss}.Sessions(ctx, roots)
}

func (c *changingSource) add(id, sid string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sessions[id] = sid
}

func (c *changingSource) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reads
}

// The permission hook's lookup finds a session's task in the last read, however
// old, without running niwa; a session that read doesn't have, one started
// since, is looked up in one fresh read rather than refused, and one no
// read lists is refused after that one read.
func TestTaskForSession(t *testing.T) {
	src := &changingSource{sessions: map[string]string{"t1": "s1"}}
	srv := testServer(nil, src, &conversations{}, nil)
	at := time.Unix(1000, 0)
	srv.now = func() time.Time { return at }
	find := func(why, sid, wantID string, wantOK bool, wantReads int) {
		t.Helper()
		id, ok := srv.TaskForSession(context.Background(), sid)
		if id != wantID || ok != wantOK {
			t.Fatalf("%s: got %q %v, want %q %v", why, id, ok, wantID, wantOK)
		}
		if n := src.count(); n != wantReads {
			t.Fatalf("%s: niwa listed %d times, want %d", why, n, wantReads)
		}
	}

	find("with no recent read, the lookup reads niwa", "s1", "t1", true, 1)
	find("a session in the recent read is found without niwa", "s1", "t1", true, 1)
	src.add("t2", "s2")
	find("a session started since the recent read is found in one fresh read", "s2", "t2", true, 2)
	find("and then in the recent read", "s2", "t2", true, 2)
	find("a session no read lists is refused after one fresh read", "s9", "", false, 3)
	find("an empty session id matches nothing, without niwa", "", "", false, 3)
	at = at.Add(RecentList + time.Millisecond)
	find("a session bunki knows is found without niwa however old the last read is", "s1", "t1", true, 3)

}
