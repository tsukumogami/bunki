package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// The promptness limits: how long after the fake niwa or the harness
// records a change the page's reads must show it.
const (
	startedLimit      = 5 * time.Second
	conversationLimit = 10 * time.Second
	markLimit         = 10 * time.Second
	deliveryLimit     = 15 * time.Second
	lineageLimit      = 10 * time.Second
	// waitingLimit is how soon a task shows as Waiting once its record
	// reads waiting; leaving Waiting has markLimit.
	waitingLimit = 5 * time.Second
	// cardLimit is how soon a permission request's card shows once its
	// hook asks, and cardGoneLimit how soon the card of a request answered
	// in the session goes once its record leaves the wait: two readings.
	cardLimit     = 5 * time.Second
	cardGoneLimit = 10 * time.Second
	// declinedGoneLimit is how soon a card goes once a "Decline and send"
	// on it answers delivered.
	declinedGoneLimit = 5 * time.Second
	// needsLimit is how soon a need koto starts listing shows in its tree's
	// needs, and how soon one koto stops listing goes.
	needsLimit = 10 * time.Second
	// waitLimit is how soon a wait koto records on a stopped session, or
	// ends, shows in the page's wait reads of it: read every pageCycle (5
	// seconds), each read taking half a second, so at most about 5.5
	// seconds, leaving 4.5 to spare.
	waitLimit = 10 * time.Second
	// requestLimit is the longest any task-list or conversation request
	// may take to answer while the test runs.
	requestLimit = 4 * time.Second
)

// The needs the promptness test reads while it measures: this many trees,
// one per prompt session's anchor, needsInFlight reads at a time as the page
// reads them, every needsCycle, the page's shortest cycle, though for this
// many trees the page's own would be longer, through a fake koto that
// takes needsReadSleep seconds a read. bunki-core runs at most needsOverlap
// of them at once (api.NeedsSlots).
const (
	needsTrees     = 20
	needsCycle     = 5 * time.Second
	needsInFlight  = 2
	needsRetry     = time.Second
	needsReadSleep = 0.5
	needsOverlap   = 2
)

// The lineage the promptness test reads while it measures: this many
// workspaces, each with a record of this many entries.
const (
	lineageWorkspaces = 4
	lineageEntries    = 200
)

// promptTasks is how many tasks the promptness test lists.
const promptTasks = 20

// promptSession is the i-th of the promptness test's sessions, busy in its
// turn: its process record says busy and its transcript ends with a reply.
func promptSession(i int) markSession {
	return markSession{
		id:     fmt.Sprintf("%08x-1111-4222-8333-%012x", i, i),
		name:   fmt.Sprintf("prompt-task-%02d", i),
		pid:    5000 + i,
		status: "busy",
		lines:  []string{markPrompt, markReply},
	}
}

// waitFor polls cond every 100 milliseconds until it holds or limit has
// passed since from, and returns how long after from it first held. It
// fails the test at the limit.
func waitFor(t *testing.T, what string, from time.Time, limit time.Duration, cond func() bool) time.Duration {
	t.Helper()
	for {
		if cond() {
			took := time.Since(from)
			t.Logf("%s: %s (limit %s)", what, took.Round(10*time.Millisecond), limit)
			return took
		}
		if time.Since(from) > limit {
			t.Fatalf("%s: not within %s", what, limit)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// requestTimes keeps, for one bunki-core's address, the slowest answer and
// the number of answers to each kind of request the tests make through do
// or timedGet.
type requestTimes struct {
	base    string
	mu      sync.Mutex
	slowest map[string]time.Duration
	count   map[string]int
}

// timing is the requestTimes do reports to, when a test has set one.
var timing atomic.Pointer[requestTimes]

// noteRequest tells timing how long the request to u took, when u is a
// task-list, conversation or needs request to the address it watches.
func noteRequest(u *url.URL, took time.Duration) {
	r := timing.Load()
	if r == nil || u.Scheme+"://"+u.Host+"/" != r.base {
		return
	}
	var kind string
	switch {
	case u.Path == "/api/tasks":
		kind = "task list"
	case strings.HasSuffix(u.Path, "/conversation"):
		kind = "conversation"
	case strings.HasSuffix(u.Path, "/needs"):
		kind = "needs"
	default:
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.count[kind]++
	r.slowest[kind] = max(r.slowest[kind], took)
}

// timedGet asks for path the way do does, without failing a test, so a
// goroutine can use it.
func (s started) timedGet(cred, path string) (int, []byte, error) {
	req, err := http.NewRequest("GET", s.base+path, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set(guard.CredentialHeader, cred)
	sent := time.Now()
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, err
	}
	noteRequest(req.URL, time.Since(sent))
	return resp.StatusCode, body, nil
}

// treeAnswer is koto's v1 answer for the tree under session's anchor: its
// anchor covered, nothing unread, and the one open need identity waiting
// on the person when identity isn't empty.
func treeAnswer(t *testing.T, session, identity string) string {
	t.Helper()
	anchor := "anchor-" + session
	items := []map[string]any{}
	if identity != "" {
		items = append(items, map[string]any{
			"identity": identity, "question": "Publish the promptness report?", "need_kind": "ask",
			"options":   []map[string]string{{"label": "Publish", "meaning": "confirmed"}},
			"raised_by": anchor, "machine": "fixture", "age_seconds": 1, "waiting_on": "person:owner",
			"kind": "open", "raiser_ended": false, "key": nil, "links": []string{}, "anomalies": []string{},
		})
	}
	b, err := json.Marshal(map[string]any{"v": 1, "items": items, "unread": []string{}, "limits": []string{}, "covered": []string{anchor}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// needsOverlapIn is the most needs reads in calls that ran at once, each
// taken to last at least needsReadSleep from its start: a read starting
// before an earlier one's needsReadSleep is up ran beside it.
func needsOverlapIn(calls []fixture.Call) (reads, most int) {
	var starts []time.Time
	for _, c := range calls {
		if len(c.Args) > 1 && c.Args[0] == "decisions" && c.Args[1] == "open" {
			starts = append(starts, c.At)
		}
	}
	slices.SortFunc(starts, func(a, b time.Time) int { return a.Compare(b) })
	lasts := time.Duration(needsReadSleep * float64(time.Second))
	for i, at := range starts {
		n := 1
		for _, later := range starts[i+1:] {
			if later.Sub(at) >= lasts {
				break
			}
			n++
		}
		most = max(most, n)
	}
	return len(starts), most
}

// TestPromptness lists 26 tasks and measures, against fixed limits, how
// long the page's reads take to show its changes: a started task, a new
// conversation item, a mark change, a task starting and stopping to wait, a
// permission card shown and gone, a card gone after "Decline and send", a
// held message's delivery, a lineage link, a need shown and gone, and a
// wait appearing on a stopped session and leaving it, read on the page's
// 5-second wait cycle. All the while it reads four workspaces' lineage and
// 20 trees' needs, each needs read taking half a second, and every
// task-list and conversation request has to answer within requestLimit. It uses bunki-core's own
// intervals; nothing is shortened for the test.
func TestPromptness(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var sessions []markSession
	var listed []fixture.Listed
	for i := 1; i <= promptTasks; i++ {
		s := promptSession(i)
		sessions = append(sessions, s)
		listed = append(listed, writeMarkSession(t, l, s))
	}
	// Four workspaces, each with a lineage record of 200 entries: the
	// fixture's, holding the 20 tasks, and three more of two sessions each.
	roots := []string{l.Workspace}
	lineage := map[string][]fixture.LineageEntry{
		l.Workspace: {{Session: sessions[1].id, Parent: sessions[0].id}},
	}
	for w := 1; w < lineageWorkspaces; w++ {
		root := filepath.Join(l.Root, fmt.Sprintf("prompt-ws-%d", w))
		parent := markSession{id: fmt.Sprintf("%08x-5555-4666-8777-%012x", w, 1), name: fmt.Sprintf("prompt-ws-%d-parent", w)}
		child := markSession{id: fmt.Sprintf("%08x-5555-4666-8777-%012x", w, 2), name: fmt.Sprintf("prompt-ws-%d-child", w)}
		listed = append(listed, sessionIn(t, l, root, parent), sessionIn(t, l, root, child))
		roots = append(roots, root)
		lineage[root] = []fixture.LineageEntry{{Session: child.id, Parent: parent.id}}
	}
	writeLineage := func(root string) {
		t.Helper()
		entries := append([]fixture.LineageEntry{}, lineage[root]...)
		for i := len(entries); i < lineageEntries; i++ {
			// Sessions niwa no longer lists, which make up most of a record.
			entries = append(entries, fixture.LineageEntry{
				Session: fmt.Sprintf("%08x-9999-4aaa-8bbb-%012x", i, i),
				Parent:  fmt.Sprintf("%08x-9999-4aaa-8bbb-%012x", i-1, i-1),
			})
		}
		setLineage(t, l, root, fixture.LineageAnswer{Stdout: fixture.LineageList(entries...)})
	}
	for _, root := range roots {
		writeLineage(root)
	}
	listSessions(t, l, listed)
	listedTasks := promptTasks + 2*(lineageWorkspaces-1)
	// Each of the 20 trees answers from a folder of its own, with no open
	// need and half a second a read.
	for _, p := range sessions[:needsTrees] {
		if err := fixture.SetNeedsAt(l.KotoDir, "anchor-"+p.id, fixture.NeedsReply{Stdout: treeAnswer(t, p.id, ""), Sleep: needsReadSleep}); err != nil {
			t.Fatal(err)
		}
	}

	data := filepath.Join(t.TempDir(), "data")
	s, _ := startIn(t, l, l.Path(), data)
	cred := s.exchange(t)
	list := s.list(t, cred)
	if len(list.Tasks) != listedTasks {
		t.Fatalf("%d tasks listed, want %d", len(list.Tasks), listedTasks)
	}

	// While the limits below are measured, every workspace's lineage is read
	// again and again, as the page does on its 5 second tick, only sooner.
	stopReads := make(chan struct{})
	readsDone := make(chan int, 1)
	go func() {
		reads := 0
		for {
			for _, root := range roots {
				select {
				case <-stopReads:
					readsDone <- reads
					return
				default:
				}
				if code, status, err := s.askLineage(cred, root); err == nil && code == 200 && status == pagedata.StatusOK {
					reads++
				}
			}
			select {
			case <-stopReads:
				readsDone <- reads
				return
			case <-time.After(time.Second):
			}
		}
	}()
	t.Cleanup(func() {
		close(stopReads)
		reads := <-readsDone
		if reads < len(roots) {
			t.Errorf("only %d lineage reads answered ok while the limits were measured, want each of the %d workspaces read", reads, len(roots))
		}
		t.Logf("%d lineage reads of %d entries each answered ok while the limits were measured", reads, lineageEntries)
	})
	ids := map[string]string{}
	for _, e := range list.Tasks {
		ids[e.Name] = e.ID
	}

	// Every task-list and conversation request from here on is timed.
	times := &requestTimes{base: s.base, slowest: map[string]time.Duration{}, count: map[string]int{}}
	timing.Store(times)

	// The page's needs reads: each tree once a cycle, two at a time, a
	// busy answer asked again once a second later, and with each cycle the
	// task list and a conversation, as the page reads them.
	stopNeeds := make(chan struct{})
	needsDone := make(chan map[string]int, 1)
	go func() {
		tally := map[string]int{}
		var mu sync.Mutex
		read := func(id string) {
			for try := 0; try < 2; try++ {
				code, body, err := s.timedGet(cred, "api/tasks/"+id+"/needs")
				var doc pagedata.Needs
				mu.Lock()
				switch {
				case err != nil:
					tally["failed"]++
				case code == 200 && json.Unmarshal(body, &doc) == nil && doc.Status == pagedata.NeedsOK:
					tally["ok"]++
					tally[id]++
				case code == 503:
					tally["busy"]++
				default:
					tally["failed"]++
				}
				mu.Unlock()
				if err != nil || code != 503 {
					return
				}
				select {
				case <-stopNeeds:
					return
				case <-time.After(needsRetry):
				}
			}
		}
		for {
			began := time.Now()
			queue := make(chan string)
			var wg sync.WaitGroup
			for range needsInFlight {
				wg.Go(func() {
					for id := range queue {
						read(id)
					}
				})
			}
		feed:
			for _, p := range sessions[:needsTrees] {
				select {
				case <-stopNeeds:
					break feed
				case queue <- ids[p.name]:
				}
			}
			close(queue)
			wg.Wait()
			for _, path := range []string{"api/tasks", "api/tasks/" + ids[sessions[4].name] + "/conversation"} {
				if code, _, err := s.timedGet(cred, path); err != nil || code != 200 {
					mu.Lock()
					tally["failed"]++
					mu.Unlock()
				}
			}
			select {
			case <-stopNeeds:
				needsDone <- tally
				return
			case <-time.After(time.Until(began.Add(needsCycle))):
			}
		}
	}()
	t.Cleanup(func() {
		close(stopNeeds)
		tally := <-needsDone
		timing.Store(nil)
		for _, p := range sessions[:needsTrees] {
			if tally[ids[p.name]] == 0 {
				t.Errorf("the needs of %s never answered ok while the limits were measured", p.name)
			}
		}
		if tally["failed"] > 0 {
			t.Errorf("%d of the page's reads failed while the limits were measured", tally["failed"])
		}
		t.Logf("the page's needs reads of %d trees answered ok %d times and busy %d times while the limits were measured", needsTrees, tally["ok"], tally["busy"])
		times.mu.Lock()
		defer times.mu.Unlock()
		for _, kind := range []string{"task list", "conversation", "needs"} {
			t.Logf("%d %s requests, the slowest answered in %s", times.count[kind], kind, times.slowest[kind].Round(time.Millisecond))
		}
		for _, kind := range []string{"task list", "conversation"} {
			if times.count[kind] == 0 {
				t.Errorf("no %s request was timed", kind)
			}
			if times.slowest[kind] > requestLimit {
				t.Errorf("a %s request took %s, want at most %s", kind, times.slowest[kind].Round(time.Millisecond), requestLimit)
			}
		}
		calls, err := fixture.ReadCalls(l.KotoLog())
		if err != nil {
			t.Fatal(err)
		}
		reads, most := needsOverlapIn(calls)
		if most > needsOverlap {
			t.Errorf("%d needs reads ran at once, want at most %d", most, needsOverlap)
		}
		t.Logf("koto ran %d needs reads, at most %d at once (limit %d)", reads, most, needsOverlap)
	})

	t.Run("started task listed", func(t *testing.T) {
		res := s.start(t, cred, startBody(t, l.Workspace, "shirabe:work-on", "fix the login redirect", "login-fix"))
		if res.Result != "started" {
			t.Fatalf("start = %+v", res)
		}
		// niwa reports the started task in its listing from now on.
		startedSession := writeMarkSession(t, l, markSession{id: "c4d5e6f7-0a1b-4c2d-9e3f-4a5b6c7d8e9f", name: "login-fix"})
		listSessions(t, l, append(append([]fixture.Listed{}, listed...), startedSession))
		reported := time.Now()
		waitFor(t, "started task listed", reported, startedLimit, func() bool {
			for _, e := range s.list(t, cred).Tasks {
				if e.Name == "login-fix" {
					return true
				}
			}
			return false
		})
	})

	t.Run("conversation item", func(t *testing.T) {
		p := sessions[4]
		id := ids[p.name]
		path := transcript.RecordPath(l.ClaudeHome, filepath.Join(l.Workspace, p.name), p.id)
		const marker = "promptness: the export is fixed"
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		line := strings.ReplaceAll(`{"type":"assistant","sessionId":"%s","message":{"content":[{"type":"text","text":"`+marker+`"}]}}`, "%s", p.id)
		if _, err := f.WriteString(line + "\n"); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		recorded := time.Now()
		waitFor(t, "conversation item shown", recorded, conversationLimit, func() bool {
			var conv pagedata.Conversation
			status, body := do(t, "GET", s.base+"api/tasks/"+id+"/conversation", "", map[string]string{guard.CredentialHeader: cred})
			if status != 200 || json.Unmarshal(body, &conv) != nil {
				t.Fatalf("conversation = %d %s", status, body)
			}
			for _, item := range conv.Items {
				if item.Text == marker {
					return true
				}
			}
			return false
		})
	})

	t.Run("mark change", func(t *testing.T) {
		p := sessions[6]
		if got := s.marksByName(t, cred)[p.name]; got != pagedata.MarkWorking {
			t.Fatalf("%s is marked %q before its turn ends, want working", p.name, got)
		}
		path := transcript.RecordPath(l.ClaudeHome, filepath.Join(l.Workspace, p.name), p.id)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteString(strings.ReplaceAll(markTurnEnd, "%s", p.id) + "\n"); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		if err := fixture.ProcessRecord(l.ClaudeHome, p.pid, p.id, "idle", nil); err != nil {
			t.Fatal(err)
		}
		changed := time.Now()
		waitFor(t, "mark changed to your_turn", changed, markLimit, func() bool {
			return s.marksByName(t, cred)[p.name] == pagedata.MarkYourTurn
		})
	})

	t.Run("waiting and back", func(t *testing.T) {
		p := sessions[10]
		if got := s.marksByName(t, cred)[p.name]; got != pagedata.MarkWorking {
			t.Fatalf("%s is marked %q before it waits, want working", p.name, got)
		}
		if err := fixture.ProcessRecord(l.ClaudeHome, p.pid, p.id, "waiting", "permission prompt"); err != nil {
			t.Fatal(err)
		}
		recorded := time.Now()
		waitFor(t, "task shown as waiting", recorded, waitingLimit, func() bool {
			return s.marksByName(t, cred)[p.name] == pagedata.MarkWaiting
		})
		if err := fixture.ProcessRecord(l.ClaudeHome, p.pid, p.id, "busy", nil); err != nil {
			t.Fatal(err)
		}
		left := time.Now()
		waitFor(t, "task left waiting", left, markLimit, func() bool {
			return s.marksByName(t, cred)[p.name] == pagedata.MarkWorking
		})
	})

	t.Run("permission card", func(t *testing.T) {
		p := sessions[12]
		id := ids[p.name]
		card := func() *pagedata.Card {
			var conv pagedata.Conversation
			status, body := do(t, "GET", s.base+"api/tasks/"+id+"/conversation", "", map[string]string{guard.CredentialHeader: cred})
			if status != 200 || json.Unmarshal(body, &conv) != nil {
				t.Fatalf("conversation = %d %s", status, body)
			}
			return conv.Card
		}
		if err := fixture.ProcessRecord(l.ClaudeHome, p.pid, p.id, "waiting", "permission prompt"); err != nil {
			t.Fatal(err)
		}
		// The harness runs the hook through sh with its own search path;
		// bunki-core read its own when it started.
		t.Setenv("PATH", l.NiwaDir+string(os.PathListSeparator)+"/usr/bin"+string(os.PathListSeparator)+"/bin")
		hook, err := fixture.RunHook(data, l.Root, fixture.HookInput(p.id, "make release"))
		if err != nil {
			t.Fatal(err)
		}
		asked := time.Now()
		waitFor(t, "card shown", asked, cardLimit, func() bool {
			c := card()
			return c != nil && c.Text == fixture.CardOf("make release")
		})
		// Answered in the session: the record leaves the wait and the
		// hook lingers. The page's refreshes read the task list, and each
		// read is a reading.
		if err := fixture.ProcessRecord(l.ClaudeHome, p.pid, p.id, "busy", nil); err != nil {
			t.Fatal(err)
		}
		left := time.Now()
		waitFor(t, "card gone after an answer in the session (two readings)", left, cardGoneLimit, func() bool {
			s.list(t, cred)
			return card() == nil
		})
		if out, err := hook.Wait(fixture.CardLimit); err != nil || out != "" {
			t.Fatalf("the lingering hook printed %q (%v), want nothing", out, err)
		}
	})

	t.Run("card declined by a message", func(t *testing.T) {
		p := sessions[14]
		id := ids[p.name]
		card := func() *pagedata.Card {
			var conv pagedata.Conversation
			status, body := do(t, "GET", s.base+"api/tasks/"+id+"/conversation", "", map[string]string{guard.CredentialHeader: cred})
			if status != 200 || json.Unmarshal(body, &conv) != nil {
				t.Fatalf("conversation = %d %s", status, body)
			}
			return conv.Card
		}
		if err := fixture.ProcessRecord(l.ClaudeHome, p.pid, p.id, "waiting", "permission prompt"); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", l.NiwaDir+string(os.PathListSeparator)+"/usr/bin"+string(os.PathListSeparator)+"/bin")
		hook, err := fixture.RunHook(data, l.Root, fixture.HookInput(p.id, "make deploy"))
		if err != nil {
			t.Fatal(err)
		}
		waitFor(t, "card shown before Decline and send", time.Now(), cardLimit, func() bool {
			c := card()
			return c != nil && c.Text == fixture.CardOf("make deploy")
		})
		got := s.message(t, cred, id, "promptness: skip the deploy", "decline")
		answered := time.Now()
		if got["result"] != "delivered" || got["request_declined"] != true {
			t.Fatalf("Decline and send answered %v, want delivered with the request declined", got)
		}
		waitFor(t, "card gone after Decline and send answered delivered", answered, declinedGoneLimit, func() bool {
			return card() == nil
		})
		if out, err := hook.Wait(fixture.CardLimit); err != nil || out != "" {
			t.Fatalf("the declined request's hook printed %q (%v), want nothing", out, err)
		}
	})

	t.Run("held delivery", func(t *testing.T) {
		p := sessions[8]
		id := ids[p.name]
		// The task stays in its turn, so niwa refuses as busy until it
		// accepts; bunki-core tries again on its own interval.
		answerRetask(t, l, fixture.RetaskBusy, 1)
		if got := s.message(t, cred, id, "promptness: and add a test", "hold"); got["result"] != "held" {
			t.Fatalf("hold answered %v, want held", got)
		}
		// Wait for one refused attempt, so the measurement starts just
		// after an attempt: the longest wait the next one can have.
		held := time.Now()
		waitFor(t, "first attempt refused as busy", held, 30*time.Second, func() bool {
			return len(retasks(t, l)) > 0
		})
		answerRetask(t, l, fixture.RetaskDelivered, 0)
		accepted := time.Now()
		waitFor(t, "held message delivered", accepted, deliveryLimit, func() bool {
			for _, e := range s.list(t, cred).Tasks {
				if e.ID == id {
					return e.Held != nil && e.Held.State == pagedata.HeldDelivered
				}
			}
			return false
		})
	})

	t.Run("lineage link", func(t *testing.T) {
		// A session one of the listed tasks started: niwa lists it and its
		// workspace's lineage record names its parent from now on.
		parent := sessions[2]
		child := markSession{id: "e5f6a7b8-1c2d-4e3f-8a4b-5c6d7e8f9a0b", name: "prompt-child"}
		want := pagedata.LineageLink{ID: child.id, Parent: parent.id}
		has := func() bool {
			code, body := s.lineage(t, cred, l.Workspace)
			var doc pagedata.Lineage
			if code != 200 || json.Unmarshal(body, &doc) != nil {
				t.Fatalf("lineage = %d %s", code, body)
			}
			return slices.Contains(doc.Links, want)
		}
		if has() {
			t.Fatal("the link is reported before niwa lists the session")
		}
		lineage[l.Workspace] = append(lineage[l.Workspace], fixture.LineageEntry{Session: child.id, Parent: parent.id})
		writeLineage(l.Workspace)
		if has() {
			t.Fatal("the link is reported for a session niwa doesn't list")
		}
		listSessions(t, l, append(append([]fixture.Listed{}, listed...), writeMarkSession(t, l, child)))
		// niwa keeps a file for each session it starts, which is what has
		// bunki-core list them again.
		mapping := filepath.Join(l.Workspace, ".niwa", "sessions")
		if err := os.MkdirAll(mapping, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(mapping, child.id+".json"), []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		recorded := time.Now()
		waitFor(t, "session reported under its parent", recorded, lineageLimit, has)
	})

	t.Run("need shown and gone", func(t *testing.T) {
		// The tree under one prompt session's anchor: koto starts listing an
		// open need there, and later stops. A busy answer (503, both needs
		// slots taken by the page's reads) doesn't show anything yet.
		p := sessions[16]
		id := ids[p.name]
		identity := "anchor-" + p.id + "/202612170001"
		shows := func() (bool, bool) {
			code, body := do(t, "GET", s.base+"api/tasks/"+id+"/needs", "", map[string]string{guard.CredentialHeader: cred})
			if code == 503 {
				return false, false
			}
			var doc pagedata.Needs
			if code != 200 || json.Unmarshal(body, &doc) != nil || doc.Status != pagedata.NeedsOK {
				t.Fatalf("needs = %d %s", code, body)
			}
			return true, slices.ContainsFunc(doc.Needs, func(n pagedata.Need) bool { return n.Identity == identity })
		}
		if read, has := shows(); read && has {
			t.Fatal("the need shows before koto lists it")
		}
		if err := fixture.SetNeedsAt(l.KotoDir, "anchor-"+p.id, fixture.NeedsReply{Stdout: treeAnswer(t, p.id, identity), Sleep: needsReadSleep}); err != nil {
			t.Fatal(err)
		}
		raised := time.Now()
		waitFor(t, "need shown in its tree", raised, needsLimit, func() bool {
			read, has := shows()
			return read && has
		})
		if err := fixture.SetNeedsAt(l.KotoDir, "anchor-"+p.id, fixture.NeedsReply{Stdout: treeAnswer(t, p.id, ""), Sleep: needsReadSleep}); err != nil {
			t.Fatal(err)
		}
		answered := time.Now()
		waitFor(t, "need gone from its tree", answered, needsLimit, func() bool {
			read, has := shows()
			return read && !has
		})
	})

	// A session whose turn ends, its wait read by the page's wait poller on
	// its 5-second cycle, each koto read taking half a second: koto first
	// holds no wait for it, then records one, then ends it.
	w := sessions[18]
	wid := ids[w.name]
	if err := fixture.SetWaitAt(l.KotoDir, w.id, fixture.NeedsReply{Stdout: fixture.NoWait("anchor-" + w.id), Sleep: needsReadSleep}); err != nil {
		t.Fatal(err)
	}
	path := transcript.RecordPath(l.ClaudeHome, filepath.Join(l.Workspace, w.name), w.id)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(strings.ReplaceAll(markTurnEnd, "%s", w.id) + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := fixture.ProcessRecord(l.ClaudeHome, w.pid, w.id, "idle", nil); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the waiting session's turn ended", time.Now(), markLimit, func() bool {
		return s.marksByName(t, cred)[w.name] == pagedata.MarkYourTurn
	})
	waits := newPagePoller(s, cred, waitsInFlight, func() []string { return []string{wid} }, func(id string) string { return "api/tasks/" + id + "/wait" })
	waits.start()
	t.Cleanup(waits.halt)
	// hasWait is whether the poller's latest answer came after since, is
	// ok, and holds a wait in effect.
	hasWait := func(since time.Time) (read, has bool) {
		a, ok := waits.latest(wid)
		var doc pagedata.WaitDoc
		if !ok || a.at.Before(since) || json.Unmarshal(a.body, &doc) != nil || doc.Status != pagedata.WaitOK {
			return false, false
		}
		return true, doc.Wait != nil && doc.Wait.EndedAt == nil
	}
	waitFor(t, "the stopped session's first wait read", time.Now(), waitLimit, func() bool {
		read, has := hasWait(time.Time{})
		return read && !has
	})

	t.Run("wait appears", func(t *testing.T) {
		if err := fixture.SetWaitAt(l.KotoDir, w.id, fixture.NeedsReply{Stdout: fixture.WaitOn("anchor-"+w.id, ""), Sleep: needsReadSleep}); err != nil {
			t.Fatal(err)
		}
		recorded := time.Now()
		waitFor(t, "wait shown on the stopped session", recorded, waitLimit, func() bool {
			read, has := hasWait(recorded)
			return read && has
		})
	})

	t.Run("wait leaves", func(t *testing.T) {
		if err := fixture.SetWaitAt(l.KotoDir, w.id, fixture.NeedsReply{Stdout: fixture.NoWait("anchor-" + w.id), Sleep: needsReadSleep}); err != nil {
			t.Fatal(err)
		}
		ended := time.Now()
		waitFor(t, "wait gone from the stopped session", ended, waitLimit, func() bool {
			read, has := hasWait(ended)
			return read && !has
		})
	})
}

// TestNeedsOverlapIn checks the overlap count the promptness test holds to
// needsOverlap, with planted logs: three reads started inside one read's
// half second ran three at once, while reads a half second apart, other
// koto runs and a read's own start never count.
func TestNeedsOverlapIn(t *testing.T) {
	base := time.Now()
	needs := func(ms int) fixture.Call {
		return fixture.Call{Args: fixture.NeedsArgs(), At: base.Add(time.Duration(ms) * time.Millisecond)}
	}
	listing := fixture.Call{Args: []string{"session", "list", "--execution-dir", "/w"}, At: base.Add(100 * time.Millisecond)}
	for _, c := range []struct {
		name  string
		calls []fixture.Call
		most  int
	}{
		{"none", nil, 0},
		{"one", []fixture.Call{needs(0)}, 1},
		{"two at once", []fixture.Call{needs(0), needs(100)}, 2},
		{"two then one after", []fixture.Call{needs(0), needs(100), needs(510)}, 2},
		{"three at once", []fixture.Call{needs(0), needs(100), needs(499)}, 3},
		{"three at once, logged out of order", []fixture.Call{needs(499), needs(0), needs(100)}, 3},
		{"a listing beside two", []fixture.Call{needs(0), listing, needs(200)}, 2},
		{"one after another", []fixture.Call{needs(0), needs(500), needs(1000), needs(1500)}, 1},
	} {
		if _, most := needsOverlapIn(c.calls); most != c.most {
			t.Errorf("%s: %d at once, want %d", c.name, most, c.most)
		}
	}
}
