package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// answerRetask has the fake niwa answer every retask with doc and exit code.
func answerRetask(t *testing.T, l fixture.Layout, doc string, exit int) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(l.NiwaDir, "retask.stdout.txt"), []byte(doc+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.NiwaDir, "retask.exit.txt"), []byte{byte('0' + exit), '\n'}, 0o600); err != nil {
		t.Fatal(err)
	}
}

// message posts text in mode to task id and returns the answer's result.
func (s started) message(t *testing.T, cred, id, text, mode string) map[string]any {
	t.Helper()
	body, err := json.Marshal(map[string]string{"text": text, "mode": mode})
	if err != nil {
		t.Fatal(err)
	}
	status, out := do(t, "POST", s.base+"api/tasks/"+id+"/messages", string(body),
		map[string]string{"Origin": s.origin, guard.CredentialHeader: cred})
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); status != 200 || err != nil {
		t.Fatalf("%s send = %d %s", mode, status, out)
	}
	return doc
}

// decline leaves text for task id and then sends it, declining request, as the page
// does, and returns the answer's result.
func (s started) decline(t *testing.T, cred, id, text, request string) map[string]any {
	t.Helper()
	if got := s.message(t, cred, id, text, "hold"); got["result"] != "held" {
		t.Fatalf("%q wasn't held: %v", text, got)
	}
	tasks := s.list(t, cred).Tasks
	i := slices.IndexFunc(tasks, func(e pagedata.TaskEntry) bool { return e.ID == id })
	if i < 0 || tasks[i].Held == nil {
		t.Fatalf("the list doesn't have %q held for %s", text, id)
	}
	status, out := do(t, "POST", s.base+"api/tasks/"+id+"/held/"+tasks[i].Held.ID+"/send", `{"mode":"decline","request":"`+request+`"}`,
		map[string]string{"Origin": s.origin, guard.CredentialHeader: cred})
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); status != 200 || err != nil {
		t.Fatalf("decline = %d %s", status, out)
	}
	return doc
}

// list reads the task list.
func (s started) list(t *testing.T, cred string) pagedata.TaskList {
	t.Helper()
	status, body := do(t, "GET", s.base+"api/tasks", "", map[string]string{guard.CredentialHeader: cred})
	var list pagedata.TaskList
	if err := json.Unmarshal(body, &list); status != 200 || err != nil {
		t.Fatalf("task list = %d %s", status, body)
	}
	return list
}

// held returns the held message of the one listed task, nil when none.
func (s started) held(t *testing.T, cred string) *pagedata.Held {
	t.Helper()
	list := s.list(t, cred)
	if len(list.Tasks) != 1 {
		t.Fatalf("task list has %d tasks", len(list.Tasks))
	}
	return list.Tasks[0].Held
}

// waitHeld polls the task list until the task's held state is want, for up
// to limit.
func (s started) waitHeld(t *testing.T, cred, want string, limit time.Duration) *pagedata.Held {
	t.Helper()
	deadline := time.Now().Add(limit)
	for {
		h := s.held(t, cred)
		if h != nil && h.State == want {
			return h
		}
		if time.Now().After(deadline) {
			t.Fatalf("held message is %+v after %s, want %s", h, limit, want)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// heldFile is a task's held file in data.
func heldFile(data, id string) string {
	return filepath.Join(data, "held", id+".json")
}

func readHeld(t *testing.T, data, id string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(heldFile(data, id))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// writeHeld plants a held file for id with the given state.
func writeHeld(t *testing.T, l fixture.Layout, data, id, state string) {
	t.Helper()
	m := map[string]any{
		"v": 1, "session_id": fixture.SessionID, "target": fixture.SessionID, "workspace": l.Workspace,
		"name": fixture.TaskName, "text": "planted", "pending": "", "state": state,
		"reason": "", "detail": "", "declined": []any{},
		"created": "2026-12-01T10:00:00Z", "last_attempt": "2026-12-01T10:00:01Z",
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(heldFile(data, id), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// retasks are the retask calls the fake niwa logged.
func retasks(t *testing.T, l fixture.Layout) []fixture.Call {
	t.Helper()
	if _, err := os.Stat(l.CallsLog()); os.IsNotExist(err) {
		return nil
	}
	var out []fixture.Call
	for _, c := range retaskCalls(t, l) {
		if len(c.Args) > 0 && c.Args[0] == "retask" {
			out = append(out, c)
		}
	}
	return out
}

// dataEntries names what the data directory holds.
func dataEntries(t *testing.T, data string) []string {
	t.Helper()
	entries, err := os.ReadDir(data)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

// TestHeldMessages is the step's check: a message held while the task works
// survives a restart, is delivered once when the turn ends, a file left in
// sending is handed back, and an unreadable file is left as it is.
func TestHeldMessages(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.ProcessRecord(l.ClaudeHome, fixture.FixturePID, fixture.SessionID, "busy", nil); err != nil {
		t.Fatal(err)
	}
	// Until the turn ends, niwa answers busy, so an attempt the 10-second
	// retry makes leaves the message waiting.
	answerRetask(t, l, fixture.RetaskBusy, 1)
	data := filepath.Join(t.TempDir(), "data")

	s, stop := startIn(t, l, l.NiwaDir, data)
	cred := s.exchange(t)
	id := s.taskID(t, cred)

	if got := s.message(t, cred, id, "please continue", "hold"); got["result"] != "held" {
		t.Fatalf("hold answered %v, want held", got)
	}
	if h := s.held(t, cred); h == nil || h.State != pagedata.HeldWaiting {
		t.Fatalf("held message %+v, want waiting", h)
	}
	if n := len(retasks(t, l)); n != 0 {
		t.Fatalf("holding ran %d retasks", n)
	}
	t.Log("held \"please continue\": waiting, no retask")

	if got := s.message(t, cred, id, "and add tests", "hold"); got["result"] != "held" {
		t.Fatalf("second hold answered %v, want held", got)
	}
	if text := readHeld(t, data, id)["text"]; text != "please continue\n\nand add tests" {
		t.Fatalf("held text %q, want both lines after a blank line", text)
	}
	for path, want := range map[string]os.FileMode{heldFile(data, id): 0o600, filepath.Join(data, "held"): 0o700} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != want {
			t.Fatalf("%s mode %v (%v), want %v", path, info.Mode(), err, want)
		}
	}
	t.Log("held \"and add tests\": the file holds both, after a blank line")

	stop()
	s, stop = startIn(t, l, l.NiwaDir, data)
	cred = s.exchange(t)
	if h := s.held(t, cred); h == nil || h.State != pagedata.HeldWaiting || h.Text != "please continue\n\nand add tests" {
		t.Fatalf("after a restart the held message is %+v, want it waiting", h)
	}
	t.Log("after a restart the held message is still waiting")

	// The session stops on a question: niwa would take the message now,
	// but delivering it would decline the question, so it stays held past
	// the 10-second retry for as long as the task reads Waiting.
	before := len(retasks(t, l))
	answerRetask(t, l, fixture.RetaskDelivered, 0)
	if err := fixture.ProcessRecord(l.ClaudeHome, fixture.FixturePID, fixture.SessionID, "waiting", "input needed"); err != nil {
		t.Fatal(err)
	}
	if got := s.marksByName(t, cred)[fixture.TaskName]; got != pagedata.MarkWaiting {
		t.Fatalf("the task waiting on a question is marked %q, want waiting", got)
	}
	time.Sleep(held.Retry + 2*time.Second)
	if n := len(retasks(t, l)) - before; n != 0 {
		t.Fatalf("a message held for a Waiting task was sent %d times", n)
	}
	if h := s.held(t, cred); h == nil || h.State != pagedata.HeldWaiting {
		t.Fatalf("while the task waits the held message is %+v, want it waiting", h)
	}
	t.Logf("while the task waits on a question, past the %s retry, the message stays held and no retask runs", held.Retry)

	if err := fixture.EndTurn(l); err != nil {
		t.Fatal(err)
	}
	ended := time.Now()
	h := s.waitHeld(t, cred, pagedata.HeldDelivered, 15*time.Second)
	t.Logf("delivered %s after the turn ended", time.Since(ended).Round(100*time.Millisecond))
	// A second attempt would come at least 5 seconds after the first.
	time.Sleep(6 * time.Second)
	after := retasks(t, l)[before:]
	want := []string{"retask", "--json", "--", fixture.SessionID, "please continue\n\nand add tests"}
	if len(after) != 1 || !slices.Equal(after[0].Args, want) || !sameDir(t, after[0].Dir, l.Workspace) {
		t.Fatalf("retasks after the turn ended: %+v, want exactly one of %q from %s", after, want, l.Workspace)
	}
	if len(h.Declined) != 0 {
		t.Fatalf("delivered with declined calls %+v", h.Declined)
	}
	t.Log("exactly one retask, with the combined text")

	stop()
	writeHeld(t, l, data, id, pagedata.HeldSending)
	before = len(retasks(t, l))
	s, stop = startIn(t, l, l.NiwaDir, data)
	cred = s.exchange(t)
	h = s.held(t, cred)
	if h == nil || h.State != pagedata.HeldReturned || h.Reason != "unreadable" || h.Text != "planted" {
		t.Fatalf("a file left in sending reads %+v, want returned as unreadable", h)
	}
	time.Sleep(2 * time.Second)
	if n := len(retasks(t, l)) - before; n != 0 {
		t.Fatalf("a returned message was retried %d times", n)
	}
	t.Log("a file left in sending reads returned, reason unreadable, and isn't retried")

	stop()
	broken := []byte(`{"v":1,"session_id":"` + fixture.SessionID + `","text":`)
	if err := os.WriteFile(heldFile(data, id), broken, 0o600); err != nil {
		t.Fatal(err)
	}
	before = len(retasks(t, l))
	s, stop = startIn(t, l, l.NiwaDir, data)
	cred = s.exchange(t)
	list := s.list(t, cred)
	if !list.HeldUnreadable || list.Tasks[0].Held != nil {
		t.Fatalf("with an unreadable held file the list reads %+v", list)
	}
	if got := s.message(t, cred, id, "osprey", "hold"); got["reason"] != "held-unreadable" {
		t.Fatalf("holding over an unreadable file answered %v", got)
	}
	time.Sleep(2 * time.Second)
	stop()
	if got, err := os.ReadFile(heldFile(data, id)); err != nil || string(got) != string(broken) {
		t.Fatalf("the unreadable file changed: %q %v", got, err)
	}
	if n := len(retasks(t, l)) - before; n != 0 {
		t.Fatalf("an unreadable file was sent %d times", n)
	}
	if got := dataEntries(t, data); !slices.Equal(got, []string{"held", "hook-path", "lock", "plugin"}) {
		t.Fatalf("the data directory holds %q, want only held, hook-path, lock and plugin", got)
	}
	t.Log("an unreadable held file is left byte for byte and reported")
}

// A plain send that meets a busy task becomes a held message; an interrupt
// runs retask with --interrupt; withdrawing a waiting message answers its
// text and removes the file; a refusal returns the message, and taking it
// back answers its text.
func TestSendModes(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.ProcessRecord(l.ClaudeHome, fixture.FixturePID, fixture.SessionID, "busy", nil); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(t.TempDir(), "data")
	s, _ := startIn(t, l, l.NiwaDir, data)
	cred := s.exchange(t)
	id := s.taskID(t, cred)
	auth := map[string]string{"Origin": s.origin, guard.CredentialHeader: cred}

	if got := s.message(t, cred, id, "kestrel", "interrupt"); got["result"] != "delivered" {
		t.Fatalf("interrupt answered %v", got)
	}
	calls := retasks(t, l)
	if want := []string{"retask", "--json", "--interrupt", "--", fixture.SessionID, "kestrel"}; len(calls) != 1 || !slices.Equal(calls[0].Args, want) {
		t.Fatalf("interrupt ran %+v, want %q", calls, want)
	}

	answerRetask(t, l, fixture.RetaskBusy, 1)
	if got := s.message(t, cred, id, "heron", "now"); got["result"] != "held" {
		t.Fatalf("a busy send answered %v, want held", got)
	}
	if h := s.held(t, cred); h == nil || h.State != pagedata.HeldWaiting || h.Text != "heron" {
		t.Fatalf("held message %+v", h)
	}
	n := len(retasks(t, l))
	status, body := do(t, "DELETE", s.base+"api/tasks/"+id+"/held", "", auth)
	var doc struct{ Text string }
	if err := json.Unmarshal(body, &doc); status != 200 || err != nil || doc.Text != "heron" {
		t.Fatalf("withdraw = %d %s", status, body)
	}
	if _, err := os.Stat(heldFile(data, id)); !os.IsNotExist(err) {
		t.Fatalf("the withdrawn file is still there: %v", err)
	}
	if h := s.held(t, cred); h != nil {
		t.Fatalf("withdrawn message still listed: %+v", h)
	}
	if status, _ := do(t, "DELETE", s.base+"api/tasks/"+id+"/held", "", auth); status != 404 {
		t.Fatalf("withdrawing nothing = %d, want 404", status)
	}
	if got := len(retasks(t, l)); got != n {
		t.Fatalf("withdrawing ran niwa")
	}

	if status, body := do(t, "POST", s.base+"api/tasks/"+id+"/messages", `{"text":"kingfisher","mode":"later"}`, auth); status != 400 {
		t.Fatalf("another mode = %d %s, want 400", status, body)
	}
}

// A message handed back, here in a file from before messages had ids, stays
// beside one held after it: the list has both, each with its id, in the shape
// its schema gives, across a restart, and each can be taken out by its id.
func TestHeldBesideReturned(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The session works throughout, and niwa refuses what the loop retries.
	if err := fixture.ProcessRecord(l.ClaudeHome, fixture.FixturePID, fixture.SessionID, "busy", nil); err != nil {
		t.Fatal(err)
	}
	answerRetask(t, l, fixture.RetaskBusy, 1)
	data := filepath.Join(t.TempDir(), "data")
	s, stop := startIn(t, l, l.NiwaDir, data)
	id := s.taskID(t, s.exchange(t))
	stop()
	writeHeld(t, l, data, id, pagedata.HeldReturned)

	s, stop = startIn(t, l, l.NiwaDir, data)
	cred := s.exchange(t)
	old := s.held(t, cred)
	if old == nil || old.Text != "planted" || old.State != pagedata.HeldReturned || len(old.ID) != 32 {
		t.Fatalf("the earlier file reads %+v, want its message returned, with an id", old)
	}
	if got := s.message(t, cred, id, "heron", "hold"); got["result"] != "held" {
		t.Fatalf("hold answered %v", got)
	}
	check := func(when string) string {
		t.Helper()
		status, body := do(t, "GET", s.base+"api/tasks", "", map[string]string{guard.CredentialHeader: cred})
		if status != 200 {
			t.Fatalf("%s: task list = %d %s", when, status, body)
		}
		checkSchema(t, body)
		list := s.list(t, cred)
		if h := list.Tasks[0].Held; h == nil || h.ID != old.ID || h.Text != "planted" {
			t.Fatalf("%s: the returned message is %+v, want %+v", when, h, old)
		}
		if len(list.HeldBeside) != 1 || list.HeldBeside[0].ID != id || list.HeldBeside[0].Held.Text != "heron" || list.HeldBeside[0].Held.ID == old.ID {
			t.Fatalf("%s: beside it is %+v, want heron", when, list.HeldBeside)
		}
		return list.HeldBeside[0].Held.ID
	}
	heron := check("once held")
	stop()
	s, _ = startIn(t, l, l.NiwaDir, data)
	cred = s.exchange(t)
	if again := check("after a restart"); again != heron {
		t.Fatalf("the held message's id is %q after a restart, want %q", again, heron)
	}

	auth := map[string]string{"Origin": s.origin, guard.CredentialHeader: cred}
	if status, body := do(t, "DELETE", s.base+"api/tasks/"+id+"/held?message="+old.ID, "", auth); status != 200 || string(body) != `{"text":"planted"}`+"\n" {
		t.Fatalf("taking out the returned one = %d %s", status, body)
	}
	if list := s.list(t, cred); list.Tasks[0].Held == nil || list.Tasks[0].Held.ID != heron || len(list.HeldBeside) != 0 {
		t.Fatalf("left %+v beside %+v, want heron alone", list.Tasks[0].Held, list.HeldBeside)
	}
	if status, body := do(t, "DELETE", s.base+"api/tasks/"+id+"/held?message="+heron, "", auth); status != 200 || string(body) != `{"text":"heron"}`+"\n" {
		t.Fatalf("taking out the held one = %d %s", status, body)
	}
}

// A held message the loop sends and niwa refuses comes back returned with
// the refusal; taking it back answers the text.
func TestHeldMessageReturned(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	answerRetask(t, l, `{"schema":"niwa.refusal/v1","command":"retask","reason":"unknown-target","detail":"gone"}`, 1)
	data := filepath.Join(t.TempDir(), "data")
	s, _ := startIn(t, l, l.NiwaDir, data)
	cred := s.exchange(t)
	id := s.taskID(t, cred)
	if got := s.message(t, cred, id, "heron", "hold"); got["result"] != "held" {
		t.Fatalf("hold answered %v", got)
	}
	// The fixture's session is idle, so its turn has ended.
	h := s.waitHeld(t, cred, pagedata.HeldReturned, 10*time.Second)
	if h.Reason != "unknown-target" || h.Detail != "gone" || h.Sentence == "" || h.Text != "heron" {
		t.Fatalf("returned message %+v", h)
	}
	status, body := do(t, "DELETE", s.base+"api/tasks/"+id+"/held", "", map[string]string{"Origin": s.origin, guard.CredentialHeader: cred})
	var doc struct{ Text string }
	if err := json.Unmarshal(body, &doc); status != 200 || err != nil || doc.Text != "heron" {
		t.Fatalf("take back = %d %s", status, body)
	}
}

// A message held while the session works, and another sent with an interrupt
// whose retask still holds niwa's lock when the turn ends: niwa refuses the
// held one with concurrency until the interrupt is through, and it's then
// delivered, once. A message sent at once meanwhile shows the refusal. The
// stand-in has no lock: its answer is changed by hand where niwa's would change.
func TestHeldMessageAfterAnInterrupt(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.ProcessRecord(l.ClaudeHome, fixture.FixturePID, fixture.SessionID, "busy", nil); err != nil {
		t.Fatal(err)
	}
	answerRetask(t, l, fixture.RetaskBusy, 1)
	data := filepath.Join(t.TempDir(), "data")
	s, _ := startIn(t, l, l.NiwaDir, data)
	cred := s.exchange(t)
	id := s.taskID(t, cred)
	// tries counts the retasks that have carried text so far.
	tries := func(text string) (n int) {
		for _, c := range retasks(t, l) {
			if c.Args[len(c.Args)-1] == text {
				n++
			}
		}
		return n
	}

	const heldText = "then update the changelog"
	if got := s.message(t, cred, id, heldText, "hold"); got["result"] != "held" {
		t.Fatalf("hold answered %v, want held", got)
	}

	// The interrupt's retask answers from files of its own, picked by its
	// text, eight seconds after it began.
	for name, body := range map[string]string{"stdout.txt": fixture.RetaskDelivered + "\n", "exit.txt": "0\n", "sleep.txt": "8\n"} {
		if err := os.WriteFile(filepath.Join(l.NiwaDir, "retask.kestrel."+name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest("POST", s.base+"api/tasks/"+id+"/messages", strings.NewReader(`{"text":"kestrel","mode":"interrupt"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", s.origin)
	req.Header.Set(guard.CredentialHeader, cred)
	interrupted := make(chan string, 1)
	go func() {
		resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
		if err != nil {
			interrupted <- err.Error()
			return
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		interrupted <- string(body)
	}()
	for deadline := time.Now().Add(10 * time.Second); tries("kestrel") == 0; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the interrupt ran no retask")
		}
	}

	// The interrupt has the lock now, and the turn it stopped has ended.
	answerRetask(t, l, `{"schema":"niwa.refusal/v1","command":"retask","reason":"concurrency","detail":"niwa retask holds the instance lock"}`, 1)
	before := tries(heldText)
	if err := fixture.EndTurn(l); err != nil {
		t.Fatal(err)
	}
	if got := s.message(t, cred, id, "and this one now", "now"); got["result"] != "refused" || got["reason"] != "concurrency" {
		t.Fatalf("a message sent at once while the interrupt runs answered %v, want niwa's refusal", got)
	}
	if got := <-interrupted; !strings.Contains(got, `"delivered"`) {
		t.Fatalf("the interrupt answered %s, want delivered", got)
	}
	refused := tries(heldText) - before
	if refused == 0 {
		t.Fatal("the held message wasn't tried while the interrupt had the lock")
	}
	// The answer changes right after one more refusal, when the next attempt is
	// about held.Settle away, so that none is under way meanwhile.
	for n, deadline := tries(heldText), time.Now().Add(15*time.Second); tries(heldText) == n; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the held message isn't tried any more: %+v", s.held(t, cred))
		}
	}
	if h := s.waitHeld(t, cred, pagedata.HeldWaiting, 5*time.Second); h.Text != heldText {
		t.Fatalf("after niwa refused the held message with concurrency it's %+v, want its text waiting", h)
	}
	answerRetask(t, l, fixture.RetaskDelivered, 0)
	before = tries(heldText)
	s.waitHeld(t, cred, pagedata.HeldDelivered, 15*time.Second)
	// A second attempt would come at least 5 seconds after the first.
	time.Sleep(held.Settle + time.Second)
	if n := tries(heldText) - before; n != 1 {
		t.Fatalf("once the interrupt was through the held message was sent %d times, want once", n)
	}
	t.Logf("refused %d times with concurrency, then delivered once", refused)
}
