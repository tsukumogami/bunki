package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// TestNeedsRoute runs bunki-core in this process against the fixture, with
// the fake koto second on PATH, and reads the listed task's needs: the one
// open need waiting on the person the fake answers, raised by the task's
// own anchor, from one `decisions open` run from / with koto's local
// backend.
func TestNeedsRoute(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := start(t, l, l.Path())
	cred := s.exchange(t)
	id := s.taskID(t, cred)

	status, body := do(t, "GET", s.base+"api/tasks/"+id+"/needs", "", map[string]string{guard.CredentialHeader: cred})
	if status != 200 {
		t.Fatalf("needs = %d: %s", status, body)
	}
	checkNeedsSchema(t, body)
	var doc pagedata.Needs
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	if got, want := fixture.WithoutContents(doc), fixture.WantNeeds(id); !reflect.DeepEqual(got, want) {
		t.Fatalf("needs = %+v, want %+v", got, want)
	}

	calls, err := fixture.ReadCalls(l.KotoLog())
	if err != nil {
		t.Fatal(err)
	}
	calls = fixture.WithoutContentReads(calls)
	if len(calls) != 1 || !slices.Equal(calls[0].Args, fixture.NeedsArgs()) || calls[0].Dir != "/" {
		t.Fatalf("koto calls = %+v, want one %q from /", calls, fixture.NeedsArgs())
	}
	var sessionVars []string
	for _, kv := range calls[0].Env {
		if strings.HasPrefix(kv, "KOTO_SESSION_") {
			sessionVars = append(sessionVars, kv)
		}
	}
	if !slices.Equal(sessionVars, []string{"KOTO_SESSION_BACKEND=local"}) {
		t.Fatalf("koto got the session variables %q, want KOTO_SESSION_BACKEND=local alone", sessionVars)
	}

	status, _ = do(t, "GET", s.base+"api/tasks/not-a-listed-task/needs", "", map[string]string{guard.CredentialHeader: cred})
	if status != 404 {
		t.Fatalf("an unknown task's needs = %d, want 404", status)
	}
	calls, _ = fixture.ReadCalls(l.KotoLog())
	if n := len(fixture.WithoutContentReads(calls)); n != 1 {
		t.Fatalf("koto ran %d times after an unknown task's read, want still once", n)
	}
	status, _ = do(t, "GET", s.base+"api/tasks/"+id+"/needs", "", nil)
	if status != 403 {
		t.Fatalf("needs without the credential = %d, want 403", status)
	}
}

// checkNeedsSchema validates a response against schema/bunki.needs.v1.json,
// and checks the schema refuses the same response with its status taken
// out, with a status it doesn't know and, when it holds a need, with that
// need's kind unknown or its raiser taken out.
func checkNeedsSchema(t *testing.T, body []byte) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "schema", "bunki.needs.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	parse := func() map[string]any {
		var doc map[string]any
		if err := json.Unmarshal(body, &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	if err := validateSchema(schema, parse(), "$"); err != nil {
		t.Fatalf("the response doesn't match the schema: %v\n%s", err, body)
	}
	doc := parse()
	delete(doc, "status")
	if validateSchema(schema, doc, "$") == nil {
		t.Fatal("the schema accepted a response with no status")
	}
	doc = parse()
	doc["status"] = "running"
	if validateSchema(schema, doc, "$") == nil {
		t.Fatal("the schema accepted a status it doesn't know")
	}
	if needs, _ := parse()["needs"].([]any); len(needs) > 0 {
		doc = parse()
		doc["needs"].([]any)[0].(map[string]any)["need_kind"] = "wish"
		if validateSchema(schema, doc, "$") == nil {
			t.Fatal("the schema accepted a need kind it doesn't know")
		}
		doc = parse()
		delete(doc["needs"].([]any)[0].(map[string]any), "raised_by")
		if validateSchema(schema, doc, "$") == nil {
			t.Fatal("the schema accepted a need with no raiser")
		}
	}
}

// needsEnv is one bunki-core serving the fixture with both fakes on PATH,
// the fake niwa listing the fixture's task beside a child task and three
// tasks of their own sessions, so their reads are of anchors of their own.
type needsEnv struct {
	l    fixture.Layout
	s    started
	cred string
	ids  map[string]string // task id by session name
}

// The sessions the needs fixtures list besides the fixture's own.
const (
	needsChild    = "needs-child"
	needsChildSID = "5e6f7a8b-9c0d-4e1f-8a2b-3c4d5e6f7a8b"
	needsOtherA   = "needs-other-a"
	needsOtherB   = "needs-other-b"
	needsOtherC   = "needs-other-c"
)

func newNeedsEnv(t *testing.T) needsEnv {
	t.Helper()
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	listSessions(t, l, []fixture.Listed{
		{SessionID: fixture.SessionID, Name: fixture.TaskName, InstancePath: l.Instance, Exists: "yes"},
		{SessionID: needsChildSID, Name: needsChild, InstancePath: l.Instance, Exists: "yes"},
		{SessionID: "needs-0001-other-a", Name: needsOtherA, InstancePath: l.Instance, Exists: "yes"},
		{SessionID: "needs-0002-other-b", Name: needsOtherB, InstancePath: l.Instance, Exists: "yes"},
		{SessionID: "needs-0003-other-c", Name: needsOtherC, InstancePath: l.Instance, Exists: "yes"},
	})
	s := start(t, l, l.Path())
	return needsEnvOf(t, l, s)
}

func needsEnvOf(t *testing.T, l fixture.Layout, s started) needsEnv {
	t.Helper()
	cred := s.exchange(t)
	status, body := do(t, "GET", s.base+"api/tasks", "", map[string]string{guard.CredentialHeader: cred})
	var list pagedata.TaskList
	if err := json.Unmarshal(body, &list); status != 200 || err != nil {
		t.Fatalf("task list = %d %s", status, body)
	}
	ids := map[string]string{}
	for _, e := range list.Tasks {
		ids[e.Name] = e.ID
	}
	return needsEnv{l: l, s: s, cred: cred, ids: ids}
}

// koto has the fake koto answer the needs read with stdout and exit code,
// and, when set, wait sleep seconds first and ignore SIGTERM. The files go
// when the subtest ends, leaving the fixture's own answer.
func (e needsEnv) koto(t *testing.T, stdout string, exit, sleep int, ignoreTerm bool) {
	t.Helper()
	stepsEnv{l: e.l}.kotoFiles(t, "needs.", stdout, exit, sleep, ignoreTerm)
	stdoutPath := filepath.Join(e.l.KotoDir, "needs.stdout.txt")
	t.Cleanup(func() { _ = os.WriteFile(stdoutPath, []byte(fixture.NeedsAnswer+"\n"), 0o600) })
}

func (e needsEnv) kotoCalls(t *testing.T) []fixture.Call {
	t.Helper()
	return stepsEnv{l: e.l}.kotoCalls(t)
}

// needs reads the named task's needs, checks the answer against the schema
// and returns it with the koto calls the read made.
func (e needsEnv) needs(t *testing.T, name string) (pagedata.Needs, []fixture.Call) {
	t.Helper()
	before := e.kotoCalls(t)
	status, body := do(t, "GET", e.s.base+"api/tasks/"+e.ids[name]+"/needs", "", map[string]string{guard.CredentialHeader: e.cred})
	if status != 200 {
		t.Fatalf("needs = %d: %s", status, body)
	}
	checkNeedsSchema(t, body)
	var doc pagedata.Needs
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Schema != pagedata.NeedsSchema || doc.TaskID != e.ids[name] || doc.Needs == nil {
		t.Fatalf("needs = %s, want the %s document of task %s with a needs list", body, pagedata.NeedsSchema, e.ids[name])
	}
	return doc, e.kotoCalls(t)[len(before):]
}

// readOnce fails unless calls are one needs read of the named session's
// anchor, from /.
func readOnce(t *testing.T, calls []fixture.Call, session string) {
	t.Helper()
	want := []string{"decisions", "open", "--person", "owner", "--at", "anchor-" + session, "--format", "v1"}
	if len(calls) != 1 || !slices.Equal(calls[0].Args, want) || calls[0].Dir != "/" {
		t.Fatalf("koto calls = %+v, want one %q from /", calls, want)
	}
}

// needItem is one item of koto's needs answer, raised by raiser, waiting on
// waitingOn, of kind.
func needItem(identity, raiser, waitingOn, kind string) string {
	return `{"identity":"` + identity + `","question":"Ship it?","need_kind":"check","options":[{"label":"Yes","meaning":"confirmed"}],` +
		`"raised_by":"` + raiser + `","machine":"m","age_seconds":12,"waiting_on":"` + waitingOn + `","kind":"` + kind + `"}`
}

func needsAnswer(unread string, items ...string) string {
	return `{"v":1,"items":[` + strings.Join(items, ",") + `],"unread":` + unread + `,"limits":[],"covered":["anchor-` + fixture.SessionID + `"]}` + "\n"
}

// TestContentRoute reads one task's needs again and again through bunki-core
// and the fake koto: the need's content comes in a later answer than the
// first, in the schema's form, from one `decisions content read` run from /
// with koto's local backend, and no later read runs another. A koto that
// takes its time over the content holds up no answer.
func TestContentRoute(t *testing.T) {
	e := newNeedsEnv(t)
	if err := fixture.SetContentAt(e.l.KotoDir, fixture.NeedIdentity, fixture.NeedsReply{Stdout: fixture.NeedContent, Sleep: 2}); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	doc, _ := e.needs(t, fixture.TaskName)
	if got := doc.Needs[0].Content; !reflect.DeepEqual(got, pagedata.NeedContent{Status: pagedata.ContentReading}) {
		t.Fatalf("the first answer, after %s, has the content %+v, want one being read", time.Since(began), got)
	}
	for end := time.Now().Add(20 * time.Second); doc.Needs[0].Content.Status == pagedata.ContentReading; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the content was never read")
		}
		doc, _ = e.needs(t, fixture.TaskName)
	}
	for range 3 {
		if got, want := doc.Needs[0].Content, fixture.WantContent(); !reflect.DeepEqual(got, want) {
			t.Fatalf("the content = %+v, want %+v", got, want)
		}
		doc, _ = e.needs(t, fixture.TaskName)
	}
	calls, err := fixture.ReadCalls(e.l.KotoLog())
	if err != nil {
		t.Fatal(err)
	}
	var reads []fixture.Call
	for _, c := range calls {
		if c.Kind == fixture.RunContent {
			reads = append(reads, c)
		}
	}
	if len(reads) != 1 || !slices.Equal(reads[0].Args, fixture.ContentArgs(fixture.NeedIdentity)) || reads[0].Dir != "/" || !slices.Contains(reads[0].Env, "KOTO_SESSION_BACKEND=local") {
		t.Fatalf("koto's content reads = %+v, want one %q from / on the local backend", reads, fixture.ContentArgs(fixture.NeedIdentity))
	}
}

// TestNeedsFixtures reads the needs through the route against the fake
// koto, one fixture for each row of the mapping from koto's answer to the
// document: an answer in shape with covered is ok with the needs waiting
// on the person, one without covered is ok with them and family_unread
// set, exit 2 is update_koto, a refusal that
// there's nothing yet is ok with none, and every other way the read can go
// is unreadable, with no need in the answer.
func TestNeedsFixtures(t *testing.T) {
	e := newNeedsEnv(t)
	task := fixture.TaskName
	none := func(t *testing.T, doc pagedata.Needs, status string) {
		t.Helper()
		if doc.Status != status || len(doc.Needs) != 0 || doc.Unread || doc.FamilyUnread {
			t.Fatalf("needs = %+v, want %s with none", doc, status)
		}
	}

	t.Run("exit 0 with covered is ok, with the needs waiting on the person", func(t *testing.T) {
		own, child := "anchor-"+fixture.SessionID, "anchor-"+needsChildSID+"-s2"
		e.koto(t, needsAnswer(`[{"session":"anchor-x.y"}]`,
			needItem("own/000000000001", own, "person:owner", "open"),
			needItem("child/000000000002", child, "person:owner", "carried"),
			needItem("own/000000000003", own, "person:owner", "settled"),
			needItem("own/000000000004", own, "person:owner", "settled-on-intent"),
			needItem("own/000000000005", own, "session:anchor-x.y", "open"),
			needItem("stranger/000000000006", "anchor-9d8c7b6a-5f4e-4d3c-8b2a-1f0e9d8c7b6a", "person:owner", "open"),
		), 0, 0, false)
		doc, calls := e.needs(t, task)
		readOnce(t, calls, fixture.SessionID)
		if doc.Status != pagedata.NeedsOK || !doc.Unread || len(doc.Needs) != 3 {
			t.Fatalf("needs = %+v, want ok and unread with three needs", doc)
		}
		raisers := []pagedata.NeedRaiser{
			{Name: own, TaskID: e.ids[task]},
			{Name: child, TaskID: e.ids[needsChild]},
			{Name: "anchor-9d8c7b6a-5f4e-4d3c-8b2a-1f0e9d8c7b6a"},
		}
		for i, n := range doc.Needs {
			if n.Identity != []string{"own/000000000001", "child/000000000002", "stranger/000000000006"}[i] || n.RaisedBy != raisers[i] || n.NeedKind != pagedata.NeedCheck ||
				n.Text != "Ship it?" || n.AgeSeconds != 12 || !reflect.DeepEqual(n.Choices, []pagedata.Choice{{Label: "Yes", Meaning: "confirmed"}}) {
				t.Fatalf("need %d = %+v, want %s raised by %+v", i, n, []string{"own/000000000001", "child/000000000002", "stranger/000000000006"}[i], raisers[i])
			}
		}
	})
	t.Run("the fixture's own answer", func(t *testing.T) {
		doc, calls := e.needs(t, task)
		readOnce(t, calls, fixture.SessionID)
		if got, want := fixture.WithoutContents(doc), fixture.WantNeeds(e.ids[task]); !reflect.DeepEqual(got, want) {
			t.Fatalf("needs = %+v, want %+v", got, want)
		}
	})
	t.Run("notify_text has control, bidi and invisible characters removed and is cut at 100", func(t *testing.T) {
		own := "anchor-" + fixture.SessionID
		planted := "Ship\\u202e it\\u200b now\\u001b[2J?\\nYes\\u2066 or no\\ufeff"
		long := strings.Repeat("abcde", 30)
		item := func(identity, question string) string {
			return `{"identity":"` + identity + `","question":"` + question + `","need_kind":"ask",` +
				`"raised_by":"` + own + `","machine":"m","age_seconds":3,"waiting_on":"person:owner","kind":"open"}`
		}
		e.koto(t, needsAnswer(`[]`, item("own/000000000001", planted), item("own/000000000002", long)), 0, 0, false)
		doc, calls := e.needs(t, task)
		readOnce(t, calls, fixture.SessionID)
		checkNeedsSchema(t, mustJSON(t, doc))
		if doc.Status != pagedata.NeedsOK || len(doc.Needs) != 2 {
			t.Fatalf("needs = %+v, want ok with two needs", doc)
		}
		if got, want := doc.Needs[0].NotifyText, "Ship it now[2J? Yes or no"; got != want {
			t.Errorf("planted notify_text = %q, want %q", got, want)
		}
		if got, want := doc.Needs[0].Text, "Ship\\u202e it\\u200b now\\u001b[2J?\nYes\\u2066 or no\\ufeff"; got != want {
			t.Errorf("planted text = %q, want the escaped %q", got, want)
		}
		if got := doc.Needs[1].NotifyText; got != long[:100] {
			t.Errorf("a 150-character question's notify_text = %q (%d characters), want its first 100", got, len(got))
		}
	})
	t.Run("exit 0 without covered is ok with the needs and family_unread", func(t *testing.T) {
		own := "anchor-" + fixture.SessionID
		e.koto(t, `{"v":1,"items":[`+needItem("own/000000000001", own, "person:owner", "open")+`,`+needItem("own/000000000002", own, "person:owner", "settled")+`],"unread":[],"limits":[]}`+"\n", 0, 0, false)
		doc, calls := e.needs(t, task)
		readOnce(t, calls, fixture.SessionID)
		if doc.Status != pagedata.NeedsOK || !doc.FamilyUnread || doc.Unread || len(doc.Needs) != 1 ||
			doc.Needs[0].Identity != "own/000000000001" || doc.Needs[0].RaisedBy != (pagedata.NeedRaiser{Name: own, TaskID: e.ids[task]}) {
			t.Fatalf("needs = %+v, want ok and family_unread with own/000000000001 raised by the task", doc)
		}
	})
	t.Run("exit 2 is update_koto", func(t *testing.T) {
		e.koto(t, "", 2, 0, false)
		doc, calls := e.needs(t, task)
		none(t, doc, pagedata.NeedsUpdateKoto)
		readOnce(t, calls, fixture.SessionID)
	})
	for _, code := range []string{"unknown_session", "no_anchor"} {
		t.Run("exit 1 with "+code+" is ok with none", func(t *testing.T) {
			e.koto(t, `{"v":1,"error":{"code":"`+code+`","message":"nothing here"}}`+"\n", 1, 0, false)
			doc, calls := e.needs(t, task)
			none(t, doc, pagedata.NeedsOK)
			readOnce(t, calls, fixture.SessionID)
		})
	}
	for name, c := range map[string]struct {
		stdout string
		exit   int
	}{
		"exit 3 is unreadable":                   {`{"v":1,"error":{"code":"store_unreadable","message":"denied"}}` + "\n", 3},
		"exit 1 with another code is unreadable": {`{"v":1,"error":{"code":"bad_position","message":"?"}}` + "\n", 1},
		"another exit is unreadable":             {needsAnswer(`[]`), 5},
		"malformed JSON is unreadable":           {`{"v":1,"items":[`, 0},
		"no answer is unreadable":                {"", 0},
		"an answer past the cap is unreadable":   {strings.Repeat(" ", kotorun.NeedsMaxAnswer) + needsAnswer(`[]`), 0},
	} {
		t.Run(name, func(t *testing.T) {
			e.koto(t, c.stdout, c.exit, 0, false)
			doc, calls := e.needs(t, task)
			none(t, doc, pagedata.NeedsUnreadable)
			readOnce(t, calls, fixture.SessionID)
		})
	}
	// The page's request can't wait for this one; a later request gets the
	// answer of the one koto run, which goes on without it.
	t.Run("202 within 4 seconds for a koto that takes 5, and then its answer", func(t *testing.T) {
		e.koto(t, fixture.NeedsAnswer+"\n", 0, 5, false)
		before := len(e.kotoCalls(t))
		began := time.Now()
		f := <-e.fetchNeeds(context.Background(), e.ids[task])
		if f.err != nil || f.status != http.StatusAccepted || f.took > 4*time.Second {
			t.Fatalf("the first request = %d %q (%v) after %s, want 202 within 4s", f.status, f.doc.Status, f.err, f.took)
		}
		for f.status == http.StatusAccepted && time.Since(began) < 20*time.Second {
			time.Sleep(100 * time.Millisecond)
			f = <-e.fetchNeeds(context.Background(), e.ids[task])
		}
		e.answered(t, f, task)
		t.Logf("answered after %s", time.Since(began).Round(time.Millisecond))
		readOnce(t, e.kotoCalls(t)[before:], fixture.SessionID)
	})
}

// needsFetched is one needs read made from a goroutine of its own.
type needsFetched struct {
	status int
	doc    pagedata.Needs
	err    error
	took   time.Duration
}

// fetchNeeds reads task id's needs under ctx without failing the test, so
// it can run beside other reads; the answer arrives on the channel.
func (e needsEnv) fetchNeeds(ctx context.Context, id string) chan needsFetched {
	out := make(chan needsFetched, 1)
	go func() {
		began := time.Now()
		req, err := http.NewRequestWithContext(ctx, "GET", e.s.base+"api/tasks/"+id+"/needs", nil)
		if err != nil {
			out <- needsFetched{err: err}
			return
		}
		req.Header.Set(guard.CredentialHeader, e.cred)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			out <- needsFetched{err: err, took: time.Since(began)}
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		f := needsFetched{status: resp.StatusCode, err: err, took: time.Since(began)}
		if err == nil && resp.StatusCode == 200 {
			f.err = json.Unmarshal(body, &f.doc)
		}
		out <- f
	}()
	return out
}

// waitKotoCalls waits up to 5 seconds for the fake koto's log to hold n
// calls, and returns them.
func (e needsEnv) waitKotoCalls(t *testing.T, n int) []fixture.Call {
	t.Helper()
	return stepsEnv{l: e.l}.waitKotoCalls(t, n)
}

// answered checks a fetched read answered the named task's document with
// the fixture's one need, whose raiser, the fixture session's anchor, is
// the fixture's task whichever task was read.
func (e needsEnv) answered(t *testing.T, f needsFetched, name string) {
	t.Helper()
	if f.err != nil || f.status != 200 {
		t.Fatalf("needs of %s = %d (%v), want 200", name, f.status, f.err)
	}
	want := fixture.WantNeeds(e.ids[name])
	want.Needs[0].RaisedBy.TaskID = e.ids[fixture.TaskName]
	if got := fixture.WithoutContents(f.doc); !reflect.DeepEqual(got, want) {
		t.Fatalf("needs of %s = %+v, want %+v", name, got, want)
	}
}

// TestNeedsRouteSharesReads checks through bunki-core and the fake koto
// that requests for one anchor made while its koto read runs share it,
// which the fake koto's log shows as one call, and that nothing of a read
// is kept once it's answered; that only reads that start koto count
// against the two needs slots, so a third anchor gets 503 at once while
// both are taken, and its read starts by itself after; that the needs slots are apart from the steps slots; and
// that a waiter that goes away leaves the read running for the others.
func TestNeedsRouteSharesReads(t *testing.T) {
	e := newNeedsEnv(t)
	bg := context.Background()
	slow := func(t *testing.T, secs int) {
		e.koto(t, fixture.NeedsAnswer+"\n", 0, secs, false)
	}

	t.Run("three requests for one anchor share one koto call", func(t *testing.T) {
		slow(t, 1)
		before := len(e.kotoCalls(t))
		a := e.fetchNeeds(bg, e.ids[fixture.TaskName])
		e.waitKotoCalls(t, before+1)
		b := e.fetchNeeds(bg, e.ids[fixture.TaskName])
		c := e.fetchNeeds(bg, e.ids[fixture.TaskName])
		e.answered(t, <-a, fixture.TaskName)
		e.answered(t, <-b, fixture.TaskName)
		e.answered(t, <-c, fixture.TaskName)
		calls := e.kotoCalls(t)[before:]
		readOnce(t, calls, fixture.SessionID)

		// The read is done and nothing of it is kept: the next request
		// runs koto again, after the first call ended.
		d := e.fetchNeeds(bg, e.ids[fixture.TaskName])
		e.answered(t, <-d, fixture.TaskName)
		calls = e.kotoCalls(t)[before:]
		if len(calls) != 2 || !slices.Equal(calls[1].Args, calls[0].Args) {
			t.Fatalf("koto calls = %+v, want a second read of the same anchor", calls)
		}
		noOverlap(t, calls, time.Second)
	})

	t.Run("a third anchor gets 503 at once while two reads hold the slots", func(t *testing.T) {
		slow(t, 2)
		before := len(e.kotoCalls(t))
		a := e.fetchNeeds(bg, e.ids[needsOtherA])
		b := e.fetchNeeds(bg, e.ids[needsOtherB])
		e.waitKotoCalls(t, before+2)
		c := <-e.fetchNeeds(bg, e.ids[needsOtherC])
		if c.err != nil || c.status != http.StatusServiceUnavailable || c.took > 500*time.Millisecond {
			t.Fatalf("the third anchor's read = %d (%v) after %s, want 503 at once", c.status, c.err, c.took)
		}
		// A steps read doesn't wait for a needs slot.
		status, body := do(t, "GET", e.s.base+"api/tasks/"+e.ids[needsOtherC]+"/steps", "", map[string]string{guard.CredentialHeader: e.cred})
		if status != 200 {
			t.Fatalf("a steps read with both needs slots held = %d %s, want 200", status, body)
		}
		e.answered(t, <-a, needsOtherA)
		e.answered(t, <-b, needsOtherB)
		// The third anchor waited in line: its one read starts by itself once
		// one of the two has ended, and a request gets that read's answer.
		e.answered(t, <-e.fetchNeeds(bg, e.ids[needsOtherC]), needsOtherC)
		var needsCalls []fixture.Call
		for _, call := range e.kotoCalls(t)[before:] {
			if call.Args[0] == "decisions" {
				needsCalls = append(needsCalls, call)
			}
		}
		if len(needsCalls) != 3 || needsCalls[2].Args[5] != "anchor-needs-0003-other-c" {
			t.Fatalf("koto needs calls = %+v, want the two held anchors' and then the third's", needsCalls)
		}
		if third := needsCalls[2].At; third.Before(needsCalls[0].End) && third.Before(needsCalls[1].End) {
			t.Fatalf("the third anchor's read began at %s, before either of %+v ended", third, needsCalls[:2])
		}
	})

	t.Run("a waiter that goes away leaves the read for the others", func(t *testing.T) {
		slow(t, 1)
		before := len(e.kotoCalls(t))
		ctx, cancel := context.WithCancel(bg)
		a := e.fetchNeeds(ctx, e.ids[fixture.TaskName])
		e.waitKotoCalls(t, before+1)
		b := e.fetchNeeds(bg, e.ids[fixture.TaskName])
		time.Sleep(100 * time.Millisecond)
		cancel()
		if f := <-a; f.err == nil {
			t.Fatalf("the cancelled read answered %d", f.status)
		}
		e.answered(t, <-b, fixture.TaskName)
		readOnce(t, e.kotoCalls(t)[before:], fixture.SessionID)
	})
}

// TestNeedsRouteQuitEndsTheRead stops bunki-core while a needs read waits
// on a koto that ignores SIGTERM: bunki-core exits within ShutdownLimit and
// koto's process group is gone.
func TestNeedsRouteQuitEndsTheRead(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, stop := startIn(t, l, l.Path(), filepath.Join(t.TempDir(), "data"))
	e := needsEnvOf(t, l, s)
	e.koto(t, fixture.NeedsAnswer+"\n", 0, 10, true)
	read := e.fetchNeeds(context.Background(), e.ids[fixture.TaskName])
	calls := e.waitKotoCalls(t, 1)
	readOnce(t, calls, fixture.SessionID)

	began := time.Now()
	stop()
	took := time.Since(began)
	if took > api.ShutdownLimit {
		t.Fatalf("bunki-core took %s to stop with a needs read in flight, want at most %s", took, api.ShutdownLimit)
	}
	if err := syscall.Kill(-calls[0].Pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("koto's process group %d is still there after bunki-core stopped (kill -0: %v)", calls[0].Pid, err)
	}
	<-read
	t.Logf("stopped after %s", took.Round(time.Millisecond))
}
