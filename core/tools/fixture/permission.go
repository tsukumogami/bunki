package fixture

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// The commands the scripted session's Bash requests ask to run: one denied
// and one allowed from their cards, one answered in the session, whose card
// the readings of its status record close, three raised while one is held,
// the second refused and the third replacing the first after one reading
// out of waiting, one declined by a message sent with "Decline and send",
// and one allowed from its card while a message waits behind it.
const (
	DeniedCommand     = "rm -rf build && make release"
	AllowedCommand    = "go test ./..."
	InSessionCommand  = "git status"
	HeldCommand       = "make lint"
	RefusedCommand    = "make vet"
	ReplacingCommand  = "make docs"
	DeclinedCommand   = "make deploy"
	BehindCardCommand = "make bench"
)

// The messages the scripted session sends while a card stands: one with
// "Decline and send", which declines the request, and one with "Send when
// the turn ends", held until the card is answered and the turn has ended.
const (
	ScriptDecline    = "skip the deploy and tell me what it would change"
	ScriptBehindCard = "then post the benchmark numbers"
)

// HeldBehindWait is how long the script checks a message held behind a
// card stays held: longer than the held loop's 10-second fallback, which
// tries a message whatever the task's mark unless it's Waiting.
const HeldBehindWait = 11 * time.Second

// The exact lines the hook prints for the person's answers.
const (
	DenyLine  = `{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"deny","message":"The person denied this in bunki."}}}`
	AllowLine = `{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"allow"}}}`
)

// OtherDispatchID is the dispatch id of the second task the listing shows
// during the permission round trip, whose id an answer to the first task's
// request is wrongly posted under.
const OtherDispatchID = "dispatch-other-task"

// CardLimit is how long the script waits for a card to show, or a hook to
// end.
const CardLimit = 10 * time.Second

// UnlistedLimit is how long it waits for the hook of a session that's never
// listed to end: bunki waits for the listing first.
const UnlistedLimit = permreq.LookupLimit + CardLimit

// ScriptCard is the part of the conversation document's card the script
// reads.
type ScriptCard struct {
	ID       string `json:"id"`
	Tool     string `json:"tool"`
	Text     string `json:"text"`
	RaisedAt string `json:"raised_at"`
}

// Hook is a run of the plugin's hook command, as the harness runs it.
type Hook struct {
	cmd  *exec.Cmd
	out  *lockedBuffer
	done chan struct{}
	err  error
}

// lockedBuffer is a buffer the hook's output goroutine and the script share.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// HookInput is what the harness gives a PermissionRequest hook on its
// standard input for a Bash call in session.
func HookInput(session, command string) []byte {
	in, _ := json.Marshal(map[string]any{
		"session_id":      session,
		"transcript_path": "/somewhere/transcript.jsonl",
		"cwd":             "/somewhere",
		"hook_event_name": "PermissionRequest",
		"tool_name":       "Bash",
		"tool_input":      map[string]any{"command": command, "description": "Run it"},
	})
	return in
}

// CardOf is the card's text for the call HookInput makes of command.
func CardOf(command string) string {
	return "Command:\n$ " + command + "\n\nDescription: Run it"
}

// RunHook runs the command string the plugin's hooks.json under dataDir
// holds, through sh -c, as the harness runs it: from dir, which is outside
// the data directory, with input on its standard input. The hook runs in the
// caller's process tree, not bunki-core's.
func RunHook(dataDir, dir string, input []byte) (*Hook, error) {
	command, err := HookCommandOf(dataDir)
	if err != nil {
		return nil, err
	}
	h := &Hook{out: &lockedBuffer{}, done: make(chan struct{})}
	h.cmd = exec.Command("sh", "-c", command)
	h.cmd.Dir = dir
	h.cmd.Stdin = bytes.NewReader(input)
	h.cmd.Stdout = h.out
	h.cmd.Stderr = io.Discard
	if err := h.cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		h.err = h.cmd.Wait()
		close(h.done)
	}()
	return h, nil
}

// Output is what the hook has printed so far.
func (h *Hook) Output() string { return h.out.String() }

// Running reports whether the hook hasn't ended.
func (h *Hook) Running() bool {
	select {
	case <-h.done:
		return false
	default:
		return true
	}
}

// Wait waits up to limit for the hook to end and returns what it printed. It
// fails unless the hook exited 0.
func (h *Hook) Wait(limit time.Duration) (string, error) {
	select {
	case <-h.done:
	case <-time.After(limit):
		_ = h.cmd.Process.Kill()
		<-h.done
		return h.Output(), fmt.Errorf("the hook was still running after %s", limit)
	}
	if h.err != nil {
		return h.Output(), fmt.Errorf("the hook ended with %v", h.err)
	}
	return h.Output(), nil
}

// HookCommandOf reads the plugin under dataDir and returns its hook's
// command, checking the plugin's shape: plugin.json names the plugin bunki,
// and hooks.json holds one PermissionRequest command hook, for every tool,
// with a 2,760-second timeout.
func HookCommandOf(dataDir string) (string, error) {
	manifest, err := os.ReadFile(filepath.Join(dataDir, appdata.PluginDir, ".claude-plugin", "plugin.json"))
	if err != nil {
		return "", err
	}
	var meta struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(manifest, &meta); err != nil || meta.Name != "bunki" {
		return "", fmt.Errorf("plugin.json reads %s, want the plugin named bunki", manifest)
	}
	data, err := os.ReadFile(filepath.Join(dataDir, appdata.PluginDir, "hooks", "hooks.json"))
	if err != nil {
		return "", err
	}
	var doc struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Type    string `json:"type"`
				Timeout int    `json:"timeout"`
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return "", err
	}
	reqs := doc.Hooks["PermissionRequest"]
	if len(doc.Hooks) != 1 || len(reqs) != 1 || reqs[0].Matcher != "*" || len(reqs[0].Hooks) != 1 ||
		reqs[0].Hooks[0].Type != "command" || reqs[0].Hooks[0].Timeout != 2760 {
		return "", fmt.Errorf("hooks.json reads %s, want one PermissionRequest command hook, matcher * and timeout 2760", data)
	}
	return reqs[0].Hooks[0].Command, nil
}

// post sends one acting request and returns its status and body, whatever
// the status. headers replace the client's Origin and credential.
func (c Client) post(path, body string, headers map[string]string) (int, []byte, error) {
	req, err := http.NewRequest("POST", c.Base+path, strings.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, bytes.TrimSpace(data), err
}

// Answer posts the person's answer, allow or deny, to request of task id,
// from the page's origin with its credential, and returns the status and
// body.
func (c Client) Answer(id, request, answer string) (int, string, error) {
	status, body, err := c.post("api/tasks/"+id+"/requests/"+request, `{"answer":"`+answer+`"}`,
		map[string]string{"Origin": c.Origin, "X-Bunki-Credential": c.Credential})
	return status, string(body), err
}

// Card reads task id's conversation and returns its card, nil when it has
// none.
func (c Client) Card(id string) (*ScriptCard, error) {
	var doc struct {
		Card *ScriptCard `json:"card"`
	}
	err := c.Do("GET", "api/tasks/"+id+"/conversation", "", &doc)
	return doc.Card, err
}

// WaitCard polls task id's conversation until it holds a card other than
// not, for up to CardLimit.
func (c Client) WaitCard(id, not string) (*ScriptCard, error) {
	deadline := time.Now().Add(CardLimit)
	for {
		card, err := c.Card(id)
		if err != nil {
			return nil, err
		}
		if card != nil && card.ID != not {
			return card, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("no card showed for task %s within %s", id, CardLimit)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// The answers the endpoint gives.
const (
	appliedBody = `{"applied":true}`
	endedBody   = `{"applied":false,"reason":"ended"}`
)

// permissionRoundTrip is the script's permission requests. The fixture plays
// the harness: it runs the plugin's hook command for two Bash requests from
// the fixture's session, task id. The first is answered under another listed
// task's id, which applies nothing, and by posts the guard refuses, then
// denied; the second is allowed. Each answer must reach the hook as exactly
// the line the harness reads, and an answer posted again finds the request
// ended. A request from a session no task is listed for gets no card, and the
// hook prints nothing.
func permissionRoundTrip(l Layout, c Client, id string, logf func(format string, args ...any)) error {
	if err := checkHookFiles(l); err != nil {
		return err
	}
	original, err := os.ReadFile(filepath.Join(l.NiwaDir, "stdout.txt"))
	if err != nil {
		return err
	}
	withOther, err := listingWithOther(l)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(l.NiwaDir, "stdout.txt"), withOther, 0o600); err != nil {
		return err
	}
	defer func() { _ = os.WriteFile(filepath.Join(l.NiwaDir, "stdout.txt"), original, 0o600) }()

	// Raised first and read last (UnlistedLimit): bunki waits permreq.LookupLimit
	// for its session to be listed, and the rest of the script runs meanwhile.
	unlisted, err := RunHook(l.DataDir(), l.Root, HookInput("no-such-session-0000", DeniedCommand))
	if err != nil {
		return err
	}

	// The harness marks the session waiting on a permission prompt while
	// its dialog stands, and idle again once it's answered.
	if err := SetPermissionPrompt(l); err != nil {
		return err
	}
	hook, err := RunHook(l.DataDir(), l.Root, HookInput(SessionID, DeniedCommand))
	if err != nil {
		return err
	}
	card, err := c.WaitCard(id, "")
	if err != nil {
		return err
	}
	if card.Tool != "Bash" || card.Text != CardOf(DeniedCommand) || card.ID == "" {
		return fmt.Errorf("the card reads %+v, want a Bash card for %q", card, DeniedCommand)
	}
	logf("the session asked to run %q: the conversation holds card %s, Bash, %q", DeniedCommand, card.ID, card.Text)

	// Under another listed task's id the answer applies nothing.
	status, body, err := c.Answer(OtherDispatchID, card.ID, "deny")
	if err != nil {
		return err
	}
	if status != http.StatusConflict || body != endedBody {
		return fmt.Errorf("denying under another task answered %d %s, want 409 %s", status, body, endedBody)
	}
	// So do answers the guard refuses: no credential, and another origin.
	for name, headers := range map[string]map[string]string{
		"without the credential": {"Origin": c.Origin},
		"from another origin":    {"Origin": "http://evil.example", "X-Bunki-Credential": c.Credential},
	} {
		status, body, err := c.post("api/tasks/"+id+"/requests/"+card.ID, `{"answer":"allow"}`, headers)
		if err != nil {
			return err
		}
		if status != http.StatusForbidden {
			return fmt.Errorf("an answer %s got %d %s, want 403", name, status, body)
		}
	}
	time.Sleep(300 * time.Millisecond)
	if out := hook.Output(); out != "" || !hook.Running() {
		return fmt.Errorf("after answers that applied nothing the hook printed %q, running %v; want nothing yet", out, hook.Running())
	}
	if still, err := c.Card(id); err != nil || still == nil || still.ID != card.ID {
		return fmt.Errorf("after answers that applied nothing the card is %+v (%v), want %s still shown", still, err, card.ID)
	}
	logf("an answer under task %s answered 409 ended, the guard refused one without the credential and one from another origin, and the hook is still waiting", OtherDispatchID)

	status, body, err = c.Answer(id, card.ID, "deny")
	if err != nil {
		return err
	}
	if status != http.StatusOK || body != appliedBody {
		return fmt.Errorf("deny answered %d %s, want 200 %s", status, body, appliedBody)
	}
	out, err := hook.Wait(CardLimit)
	if err != nil {
		return err
	}
	if out != DenyLine+"\n" {
		return fmt.Errorf("after Deny the hook printed %q, want exactly %q", out, DenyLine)
	}
	logf("Deny: the hook printed %s and exited 0", strings.TrimSpace(out))
	if err := SetIdle(l); err != nil {
		return err
	}
	status, body, err = c.Answer(id, card.ID, "deny")
	if err != nil {
		return err
	}
	if status != http.StatusConflict || body != endedBody {
		return fmt.Errorf("answering again answered %d %s, want 409 %s", status, body, endedBody)
	}
	logf("answering the denied request again answered 409 ended")

	if err := SetPermissionPrompt(l); err != nil {
		return err
	}
	hook, err = RunHook(l.DataDir(), l.Root, HookInput(SessionID, AllowedCommand))
	if err != nil {
		return err
	}
	second, err := c.WaitCard(id, card.ID)
	if err != nil {
		return err
	}
	if second.Tool != "Bash" || second.Text != CardOf(AllowedCommand) {
		return fmt.Errorf("the second card reads %+v, want a Bash card for %q", second, AllowedCommand)
	}
	status, body, err = c.Answer(id, second.ID, "allow")
	if err != nil {
		return err
	}
	if status != http.StatusOK || body != appliedBody {
		return fmt.Errorf("allow answered %d %s, want 200 %s", status, body, appliedBody)
	}
	if out, err = hook.Wait(CardLimit); err != nil {
		return err
	}
	if out != AllowLine+"\n" {
		return fmt.Errorf("after Allow once the hook printed %q, want exactly %q", out, AllowLine)
	}
	logf("Allow once on the second request (%q): the hook printed %s and exited 0", AllowedCommand, strings.TrimSpace(out))
	if err := SetIdle(l); err != nil {
		return err
	}

	if err := answeredInSession(l, c, id, logf); err != nil {
		return err
	}
	if err := replacedAfterOneReading(l, c, id, logf); err != nil {
		return err
	}
	if err := declinedByMessage(l, c, id, logf); err != nil {
		return err
	}
	if err := heldBehindCard(l, c, id, logf); err != nil {
		return err
	}
	if err := checkLines(c, id, []ScriptLine{
		{Tool: "Bash", Text: CardOf(DeniedCommand), Outcome: "denied"},
		{Tool: "Bash", Text: CardOf(AllowedCommand), Outcome: "allowed"},
		{Tool: "Bash", Text: CardOf(InSessionCommand), Outcome: "ended_in_session"},
		{Tool: "Bash", Text: CardOf(HeldCommand), Outcome: "ended_in_session"},
		{Tool: "Bash", Text: CardOf(ReplacingCommand), Outcome: "denied"},
		{Tool: "Bash", Text: CardOf(DeclinedCommand), Outcome: "declined"},
		{Tool: "Bash", Text: CardOf(BehindCardCommand), Outcome: "allowed"},
	}); err != nil {
		return err
	}
	logf("the conversation holds a line for each ended request: denied, allowed, two answered or ended in the session, the replacing one denied, one declined by a message and one allowed with a message behind it")

	if out, err = unlisted.Wait(UnlistedLimit); err != nil {
		return err
	}
	if out != "" {
		return fmt.Errorf("a request from a session no task is listed for printed %q, want nothing", out)
	}
	if left, err := c.Card(id); err != nil || left != nil {
		return fmt.Errorf("after the requests ended the card is %+v (%v), want none", left, err)
	}
	logf("a request from a session no task is listed for got no card, and the hook printed nothing")
	return nil
}

// ReadingsCloseLimit is how long the card of a request answered in the
// session may stay once its record leaves the wait: two readings of the
// record, at the page's 5-second refresh.
const ReadingsCloseLimit = 10 * time.Second

// answeredInSession raises a request, shows its card, then answers it in
// the session: the record leaves the wait, and the hook, as the harness
// leaves it, keeps running. Readings of the task list close the card and
// the hook's connection, the hook exiting 0 with no output, within
// ReadingsCloseLimit.
func answeredInSession(l Layout, c Client, id string, logf func(format string, args ...any)) error {
	if err := SetPermissionPrompt(l); err != nil {
		return err
	}
	hook, err := RunHook(l.DataDir(), l.Root, HookInput(SessionID, InSessionCommand))
	if err != nil {
		return err
	}
	card, err := c.WaitCard(id, "")
	if err != nil {
		return err
	}
	if card.Text != CardOf(InSessionCommand) {
		return fmt.Errorf("the card reads %+v, want %q", card, InSessionCommand)
	}
	// A reading while the dialog stands keeps the card.
	if _, err := c.Wait(id); err != nil {
		return err
	}
	if err := SetIdle(l); err != nil {
		return err
	}
	left := time.Now()
	for {
		// The page's refresh reads the task list, and each read is a reading.
		if _, err := c.Wait(id); err != nil {
			return err
		}
		card, err := c.Card(id)
		if err != nil {
			return err
		}
		if card == nil {
			break
		}
		if time.Since(left) > ReadingsCloseLimit {
			return fmt.Errorf("the card of a request answered in the session stayed %s after its record left the wait", ReadingsCloseLimit)
		}
		time.Sleep(time.Second)
	}
	gone := time.Since(left)
	out, err := hook.Wait(CardLimit)
	if err != nil {
		return err
	}
	if out != "" {
		return fmt.Errorf("the hook of a request answered in the session printed %q, want nothing", out)
	}
	logf("a request answered in the session (%q): the card closed %s after its record left the wait, after two readings, and the lingering hook exited 0 with no output", InSessionCommand, gone.Round(100*time.Millisecond))
	return nil
}

// replacedAfterOneReading holds a request, has a second one for the session
// refused, then lets one reading see the record out of waiting: the next
// request replaces the held one, whose hook exits 0 with no output. The
// replacing request is denied from its card.
func replacedAfterOneReading(l Layout, c Client, id string, logf func(format string, args ...any)) error {
	if err := SetPermissionPrompt(l); err != nil {
		return err
	}
	held, err := RunHook(l.DataDir(), l.Root, HookInput(SessionID, HeldCommand))
	if err != nil {
		return err
	}
	card, err := c.WaitCard(id, "")
	if err != nil {
		return err
	}
	refused, err := RunHook(l.DataDir(), l.Root, HookInput(SessionID, RefusedCommand))
	if err != nil {
		return err
	}
	if out, err := refused.Wait(CardLimit); err != nil || out != "" {
		return fmt.Errorf("a second request while one is held printed %q (%v), want nothing", out, err)
	}
	if still, err := c.Card(id); err != nil || still == nil || still.ID != card.ID {
		return fmt.Errorf("after a refused second request the card is %+v (%v), want %s", still, err, card.ID)
	}
	logf("a second request (%q) while %q was held, before any reading out of waiting, was closed unanswered and the held card stayed", RefusedCommand, HeldCommand)

	// The held request is answered in the session; one reading sees it,
	// started a full gap after the card was handed out so it counts.
	if err := SetIdle(l); err != nil {
		return err
	}
	time.Sleep(permreq.ReadingGap)
	if _, err := c.Wait(id); err != nil {
		return err
	}
	if err := SetPermissionPrompt(l); err != nil {
		return err
	}
	replacing, err := RunHook(l.DataDir(), l.Root, HookInput(SessionID, ReplacingCommand))
	if err != nil {
		return err
	}
	next, err := c.WaitCard(id, card.ID)
	if err != nil {
		return err
	}
	if next.Text != CardOf(ReplacingCommand) {
		return fmt.Errorf("the replacing card reads %+v, want %q", next, ReplacingCommand)
	}
	if out, err := held.Wait(CardLimit); err != nil || out != "" {
		return fmt.Errorf("the replaced request's hook printed %q (%v), want nothing", out, err)
	}
	logf("after one reading out of waiting, %q replaced the held %q, whose hook exited 0 with no output", ReplacingCommand, HeldCommand)

	status, body, err := c.Answer(id, next.ID, "deny")
	if err != nil {
		return err
	}
	if status != http.StatusOK || body != appliedBody {
		return fmt.Errorf("deny of the replacing request answered %d %s", status, body)
	}
	if out, err := replacing.Wait(CardLimit); err != nil || out != DenyLine+"\n" {
		return fmt.Errorf("after Deny the replacing hook printed %q (%v)", out, err)
	}
	return SetIdle(l)
}

// SendResult is the part of a send's answer the script reads.
type SendResult struct {
	Result          string `json:"result"`
	RequestDeclined bool   `json:"request_declined"`
}

// Send sends text to task id in mode, as the page's message box does.
func (c Client) Send(id, text, mode string) (SendResult, error) {
	body, err := json.Marshal(map[string]string{"text": text, "mode": mode})
	if err != nil {
		return SendResult{}, err
	}
	var res SendResult
	err = c.Do("POST", "api/tasks/"+id+"/messages", string(body), &res)
	return res, err
}

// DeclineAndSend leaves text for task id and then sends it, declining the request or
// the question named, as the page does with "Decline and send" under the message.
func (c Client) DeclineAndSend(id, text, request string) (SendResult, error) {
	res, err := c.Send(id, text, "hold")
	if err != nil || res.Result != "held" {
		return res, err
	}
	ts, err := c.tasks()
	if err != nil {
		return SendResult{}, err
	}
	for _, t := range ts {
		if t.ID != id || t.Held == nil || t.Held.Text != text {
			continue
		}
		body, err := json.Marshal(map[string]string{"mode": "decline", "request": request})
		if err != nil {
			return SendResult{}, err
		}
		err = c.Do("POST", "api/tasks/"+id+"/held/"+t.Held.ID+"/send", string(body), &res)
		return res, err
	}
	return SendResult{}, fmt.Errorf("the message left for %s isn't in the list", id)
}

// clearHeld takes the notice of a delivered message off task id, as the page does.
func (c Client) clearHeld(id string) error {
	var cleared struct {
		Text string `json:"text"`
	}
	return c.Do("DELETE", "api/tasks/"+id+"/held", "", &cleared)
}

// declinedByMessage holds a request, then sends ScriptDecline with
// "Decline and send": niwa delivers it, which ends the session's prompt, so
// the answer says the request was declined, the card is gone on the next
// read and the hook exits 0 with no output. bunki-core runs retask without
// --interrupt for it, which checkScriptCalls holds to. The script then clears
// the delivered notice.
func declinedByMessage(l Layout, c Client, id string, logf func(format string, args ...any)) error {
	if err := SetPermissionPrompt(l); err != nil {
		return err
	}
	hook, err := RunHook(l.DataDir(), l.Root, HookInput(SessionID, DeclinedCommand))
	if err != nil {
		return err
	}
	card, err := c.WaitCard(id, "")
	if err != nil {
		return err
	}
	if card.Text != CardOf(DeclinedCommand) {
		return fmt.Errorf("the card reads %+v, want %q", card, DeclinedCommand)
	}
	res, err := c.DeclineAndSend(id, ScriptDecline, card.ID)
	if err != nil {
		return err
	}
	if res.Result != "delivered" || !res.RequestDeclined {
		return fmt.Errorf("a Decline and send answered %+v, want delivered with the request declined", res)
	}
	if left, err := c.Card(id); err != nil || left != nil {
		return fmt.Errorf("after Decline and send the card is %+v (%v), want none", left, err)
	}
	out, err := hook.Wait(CardLimit)
	if err != nil {
		return err
	}
	if out != "" {
		return fmt.Errorf("the declined request's hook printed %q, want nothing", out)
	}
	logf("Decline and send on the card for %q: delivered, the card gone at once and its hook exited 0 with no output", DeclinedCommand)
	if err := c.clearHeld(id); err != nil {
		return err
	}
	// The session acts on the message: its prompt is gone.
	return SetIdle(l)
}

// heldBehindCard holds a request, then sends ScriptBehindCard with "Send
// when the turn ends": it's held, and stays held past the held loop's
// fallback while the card stands. Once the card is allowed and the
// session's record leaves the wait, its turn having ended, the held loop
// delivers it; the script then clears the delivered notice as the page
// does.
func heldBehindCard(l Layout, c Client, id string, logf func(format string, args ...any)) error {
	if err := SetPermissionPrompt(l); err != nil {
		return err
	}
	hook, err := RunHook(l.DataDir(), l.Root, HookInput(SessionID, BehindCardCommand))
	if err != nil {
		return err
	}
	card, err := c.WaitCard(id, "")
	if err != nil {
		return err
	}
	if card.Text != CardOf(BehindCardCommand) {
		return fmt.Errorf("the card reads %+v, want %q", card, BehindCardCommand)
	}
	res, err := c.Send(id, ScriptBehindCard, "hold")
	if err != nil {
		return err
	}
	if res.Result != "held" || res.RequestDeclined {
		return fmt.Errorf("a Send when the turn ends answered %+v, want held", res)
	}
	held := func() (string, error) {
		ts, err := c.tasks()
		if err != nil {
			return "", err
		}
		for _, t := range ts {
			if t.ID == id && t.Held != nil && t.Held.Text == ScriptBehindCard {
				return t.Held.State, nil
			}
		}
		return "", nil
	}
	until := time.Now().Add(HeldBehindWait)
	for time.Now().Before(until) {
		state, err := held()
		if err != nil {
			return err
		}
		if state != "waiting" {
			return fmt.Errorf("the message held behind the card is %q, want waiting while the card stands", state)
		}
		time.Sleep(time.Second)
	}
	if still, err := c.Card(id); err != nil || still == nil || still.ID != card.ID {
		return fmt.Errorf("with a message held behind it the card is %+v (%v), want %s still shown", still, err, card.ID)
	}
	logf("Send when the turn ends with the card for %q standing: held, and still held %s later with the card shown", BehindCardCommand, HeldBehindWait)

	status, body, err := c.Answer(id, card.ID, "allow")
	if err != nil {
		return err
	}
	if status != http.StatusOK || body != appliedBody {
		return fmt.Errorf("allow answered %d %s, want 200 %s", status, body, appliedBody)
	}
	if out, err := hook.Wait(CardLimit); err != nil || out != AllowLine+"\n" {
		return fmt.Errorf("after Allow once the hook printed %q (%v)", out, err)
	}
	// The allowed command runs and the turn ends: the record reads idle
	// again, and the transcript already ends with a turn's end.
	if err := SetIdle(l); err != nil {
		return err
	}
	answered := time.Now()
	for {
		state, err := held()
		if err != nil {
			return err
		}
		if state == "delivered" {
			break
		}
		if time.Since(answered) > DeliveryLimit {
			return fmt.Errorf("the message held behind the card wasn't delivered within %s of the card's answer: %q", DeliveryLimit, state)
		}
		time.Sleep(250 * time.Millisecond)
	}
	logf("after Allow once and the turn's end, the message held behind the card was delivered %s later", time.Since(answered).Round(100*time.Millisecond))
	return c.clearHeld(id)
}

// ScriptLine is the part of a permission line in the conversation the
// script reads.
type ScriptLine struct {
	Tool    string `json:"tool"`
	Text    string `json:"text"`
	Outcome string `json:"outcome"`
}

// Lines reads task id's conversation and returns its permission lines.
func (c Client) Lines(id string) ([]ScriptLine, error) {
	var doc struct {
		Items []struct {
			Kind string `json:"kind"`
			ScriptLine
		} `json:"items"`
	}
	if err := c.Do("GET", "api/tasks/"+id+"/conversation", "", &doc); err != nil {
		return nil, err
	}
	var out []ScriptLine
	for _, it := range doc.Items {
		if it.Kind == "permission" {
			out = append(out, it.ScriptLine)
		}
	}
	return out, nil
}

// checkLines checks task id's conversation holds exactly want's lines, in
// order.
func checkLines(c Client, id string, want []ScriptLine) error {
	got, err := c.Lines(id)
	if err != nil {
		return err
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		return fmt.Errorf("the conversation's permission lines are %+v, want %+v", got, want)
	}
	return nil
}

// checkHookFiles checks what bunki-core wrote for the hook while it runs:
// hook-path names an absolute executable, the plugin's command is the one
// for this data directory, and hook.sock is a socket.
func checkHookFiles(l Layout) error {
	pointer, err := os.ReadFile(filepath.Join(l.DataDir(), appdata.HookPath))
	if err != nil {
		return err
	}
	exe := string(pointer)
	info, err := os.Stat(exe)
	if err != nil || !filepath.IsAbs(exe) || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return fmt.Errorf("hook-path names %q, want an absolute executable (%v)", exe, err)
	}
	command, err := HookCommandOf(l.DataDir())
	if err != nil {
		return err
	}
	if want := appdata.HookCommand(l.DataDir()); command != want {
		return fmt.Errorf("the hook's command is %q, want %q", command, want)
	}
	sock, err := os.Lstat(filepath.Join(l.DataDir(), appdata.HookSocket))
	if err != nil {
		return err
	}
	if sock.Mode().Type() != fs.ModeSocket {
		return errors.New("hook.sock isn't a socket")
	}
	return nil
}

// listingWithOther is the fake niwa's current listing with one more
// session, whose task's id is OtherDispatchID.
func listingWithOther(l Layout) ([]byte, error) {
	return appendListed(l, map[string]any{
		"session": map[string]any{
			"dispatch_id":    OtherDispatchID,
			"session_id":     "a1b2c3d4-0000-4000-8000-000000000001",
			"short_id":       "a1b2c3d4",
			"session_name":   "other-task",
			"instance_name":  "inst-3",
			"instance_path":  filepath.Join(l.Workspace, "inst-3"),
			"workspace_root": l.Workspace,
			"agent":          "claude",
		},
		"exists":       "yes",
		"has_instance": true,
		"created":      "2026-11-30T09:00:00Z",
	})
}

// appendListed is the listing the fake niwa answers sessions with now, in
// stdout.txt, with row added to its sessions.
func appendListed(l Layout, row map[string]any) ([]byte, error) {
	base, err := os.ReadFile(filepath.Join(l.NiwaDir, "stdout.txt"))
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := json.Unmarshal(base, &doc); err != nil {
		return nil, err
	}
	rows, _ := doc["sessions"].([]any)
	doc["sessions"] = append(rows, row)
	out, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// ScriptNotice is the part of the conversation document's hand-off notice
// the tests read.
type ScriptNotice struct {
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
	Attach string `json:"attach"`
}

// ScriptWait is a listed task's mark and what it waits on.
type ScriptWait struct {
	Mark string `json:"mark"`
	Wait *struct {
		Kind string `json:"kind"`
		Card bool   `json:"card"`
	} `json:"wait"`
}

// Notice reads task id's conversation and returns its card and its
// hand-off notice, each nil when it has none.
func (c Client) Notice(id string) (*ScriptCard, *ScriptNotice, error) {
	var doc struct {
		Card   *ScriptCard   `json:"card"`
		Notice *ScriptNotice `json:"notice"`
	}
	err := c.Do("GET", "api/tasks/"+id+"/conversation", "", &doc)
	return doc.Card, doc.Notice, err
}

// Wait reads the task list and returns task id's mark and wait.
func (c Client) Wait(id string) (ScriptWait, error) {
	var list struct {
		Tasks []struct {
			ID string `json:"id"`
			ScriptWait
		} `json:"tasks"`
	}
	if err := c.Do("GET", "api/tasks", "", &list); err != nil {
		return ScriptWait{}, err
	}
	for _, t := range list.Tasks {
		if t.ID == id {
			return t.ScriptWait, nil
		}
	}
	return ScriptWait{}, fmt.Errorf("task %s isn't listed", id)
}

// WaitNotice polls task id's conversation until it holds no card and a
// hand-off notice with reason, for up to CardLimit, and returns the notice.
func (c Client) WaitNotice(id, reason string) (*ScriptNotice, error) {
	deadline := time.Now().Add(CardLimit)
	for {
		card, notice, err := c.Notice(id)
		if err != nil {
			return nil, err
		}
		if card == nil && notice != nil && notice.Reason == reason {
			return notice, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("task %s shows card %+v and notice %+v after %s, want no card and a %s notice", id, card, notice, CardLimit, reason)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// SetPermissionPrompt marks the fixture session's process waiting on a
// permission prompt, as the harness does while its dialog stands.
func SetPermissionPrompt(l Layout) error {
	return ProcessRecord(l.ClaudeHome, FixturePID, SessionID, "waiting", "permission prompt")
}

// SetIdle marks the fixture session's process idle again, as Create left
// it.
func SetIdle(l Layout) error {
	return ProcessRecord(l.ClaudeHome, FixturePID, SessionID, "idle", nil)
}

// KillHook kills, with SIGKILL, the program the hook command started, the
// `bunki-core hook` that holds the connection, leaving the command's shell
// to end as it does. It finds that program as the shell's child.
func (h *Hook) KillHook() error {
	out, err := exec.Command("ps", "-A", "-o", "pid=", "-o", "ppid=").Output()
	if err != nil {
		return err
	}
	killed := 0
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 || f[1] != strconv.Itoa(h.cmd.Process.Pid) {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		p, err := os.FindProcess(pid)
		if err != nil {
			return err
		}
		if err := p.Kill(); err != nil {
			return err
		}
		killed++
	}
	if killed == 0 {
		return errors.New("the hook command has no child to kill")
	}
	return nil
}
