package fixture

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/makes"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// The texts the scripted session sends.
const (
	// ScriptNow is sent at once and delivered.
	ScriptNow = "heron"
	// ScriptWithdrawn is held while the task works and withdrawn before
	// delivery.
	ScriptWithdrawn = "osprey"
	// ScriptHeld is held while the task works and delivered once its turn
	// ends.
	ScriptHeld = "egret"
	// ScriptStartText is the request of the task the script starts.
	ScriptStartText = "fix the login redirect"
	// ScriptStartName is the name of the task the script starts.
	ScriptStartName = "login fix"
	// ScriptRunAs is how the script's task is run.
	ScriptRunAs = "shirabe:work-on"
)

// The repository lines the script's make asks for, in this order.
const (
	MakeLineAPI = "https://example.test/api.git"
	MakeLineWeb = "https://example.test/web.git"
)

// The session ListGone adds to the fake niwa's listing: one niwa says no
// longer exists, with no live process, so bunki-core marks it gone.
const (
	GoneSessionID  = "9d8c7b6a-5f4e-4d3c-8b2a-1f0e9d8c7b6a"
	GoneDispatchID = "dispatch-gone-task"
	GoneTaskName   = "retired-report-spike"
)

// ListGone adds the gone session to the listing the fake niwa answers
// sessions with. It was created after the fixture's session, so a list sorted
// newest first alone would put it above the fixture's task.
func ListGone(l Layout) error {
	listing, err := appendListed(l, map[string]any{
		"session": map[string]any{
			"dispatch_id":    GoneDispatchID,
			"session_id":     GoneSessionID,
			"short_id":       GoneSessionID[:8],
			"session_name":   GoneTaskName,
			"instance_name":  "inst-gone",
			"instance_path":  filepath.Join(l.Workspace, "inst-gone"),
			"workspace_root": l.Workspace,
			"agent":          "claude",
		},
		"exists":       "no",
		"has_instance": false,
		"created":      "2026-11-30T10:30:00Z",
	})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(l.NiwaDir, "stdout.txt"), listing, 0o600)
}

// fixtureTask is the fixture's own task in ts. Besides it the list may hold
// only the gone session ListGone adds.
func fixtureTask(ts []scriptTask) (scriptTask, error) {
	var own []scriptTask
	for _, t := range ts {
		switch t.Name {
		case TaskName:
			own = append(own, t)
		case GoneTaskName:
		default:
			return scriptTask{}, fmt.Errorf("the task list holds %+v, want only %s and maybe %s", ts, TaskName, GoneTaskName)
		}
	}
	if len(own) != 1 {
		return scriptTask{}, fmt.Errorf("the task list holds %+v, want %s once", ts, TaskName)
	}
	return own[0], nil
}

// TaskID is the id of the fixture's own task in bunki-core's task list.
func (c Client) TaskID() (string, error) {
	ts, err := c.tasks()
	if err != nil {
		return "", err
	}
	own, err := fixtureTask(ts)
	return own.ID, err
}

// MakeLimit is how long the script waits for a make or a retry to end.
const MakeLimit = 20 * time.Second

// DeliveryLimit is how long the script waits for the held message to be
// delivered after the fixture's turn ends.
const DeliveryLimit = 20 * time.Second

// Client makes the page's requests to a running bunki-core: from its
// origin, with its credential.
type Client struct {
	// Base is the page's address, ending in a slash.
	Base       string
	Origin     string
	Credential string
}

// Connect spends the start code in link, the one line bunki-core prints,
// and returns a client holding the credential it was exchanged for.
func Connect(link string) (Client, error) {
	base, code, ok := strings.Cut(link, "#")
	if !ok {
		return Client{}, fmt.Errorf("bunki-core printed %q, with no start code", link)
	}
	c := Client{Base: base, Origin: strings.TrimSuffix(base, "/")}
	var session struct {
		Credential string `json:"credential"`
	}
	if err := c.Do("POST", "api/session", `{"code":"`+code+`"}`, &session); err != nil {
		return c, err
	}
	if session.Credential == "" {
		return c, errors.New("the start code was exchanged for no credential")
	}
	c.Credential = session.Credential
	return c, nil
}

// Do sends one request to path under Base and decodes a 200 answer into v.
// Any other status is an error naming it and the body.
func (c Client) Do(method, path, body string, v any) error {
	req, err := http.NewRequest(method, c.Base+path, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Origin", c.Origin)
	if c.Credential != "" {
		req.Header.Set("X-Bunki-Credential", c.Credential)
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s /%s: %s %s", method, path, resp.Status, bytes.TrimSpace(data))
	}
	return json.Unmarshal(data, v)
}

// scriptTask is the part of a task-list entry the script reads.
type scriptTask struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Held *struct {
		ID    string `json:"id"`
		State string `json:"state"`
		Text  string `json:"text"`
	} `json:"held"`
}

func (c Client) tasks() ([]scriptTask, error) {
	var list struct {
		Tasks []scriptTask `json:"tasks"`
	}
	err := c.Do("GET", "api/tasks", "", &list)
	return list.Tasks, err
}

func (c Client) send(id, text, mode string) (string, error) {
	body, err := json.Marshal(map[string]string{"text": text, "mode": mode})
	if err != nil {
		return "", err
	}
	var answer struct {
		Result string `json:"result"`
	}
	err = c.Do("POST", "api/tasks/"+id+"/messages", string(body), &answer)
	return answer.Result, err
}

// RunScript runs the scripted session against a bunki-core started on l,
// through c: it reads the workspace's lineage and the listed task's workflow
// step, which the fake koto answers after refusing --steps, and its needs
// four times as the fake koto's answer changes (readNeedsAnswers), then
// starts a task, sends a message now, holds one while the
// task works and withdraws it, holds another and lets it be delivered once
// the turn ends, then clears the delivered notice as the page does. With the
// turn ended it reads the session's wait, a need's raiser's wait and its mode
// as the fake koto's answers change (ScriptWaits). Then the
// session raises Bash permission requests through the plugin's hook
// (permissionRoundTrip): one denied and one allowed from their cards, others
// ended in the session, one declined by a message sent with "Decline and
// send", and one allowed while a message held behind its card waits, which
// is delivered once the turn has ended. Then it
// makes the workspace acme of two repositories at MadeFolder, with the fake
// niwa replaying the recorded make that fails web, retries web with the
// recorded retry that clones it, and polls GET /api/makes as the page does
// until bunki's record of the make is gone. Last it removes the gone
// session, which niwa removes, and the fixture's own, which niwa refuses to
// remove while it runs, and follows that one through a feed (feedRoundTrip).
// The fixture plays the harness:
// it marks the session busy after the first send and ends the turn after
// the second hold, writing only the files ScriptWrites names. Then it
// checks the fake niwa ran exactly one dispatch, the retasks, the make, the
// retry and the two cleanups the script expects, and the fake koto only
// listings of the instance, each plain one right after a steps one, and
// the needs, wait and mode reads from /. logf, when set, is told each step.
func RunScript(l Layout, c Client, logf func(format string, args ...any)) error {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	ts, err := c.tasks()
	if err != nil {
		return err
	}
	own, err := fixtureTask(ts)
	if err != nil {
		return err
	}
	id := own.ID

	// The page asks who started what in each listed workspace. The fixture's
	// record names a parent niwa doesn't list, so the read is ok with no link.
	var lin struct {
		Root   string `json:"workspace_root"`
		Status string `json:"status"`
		Links  []struct {
			ID     string `json:"id"`
			Parent string `json:"parent"`
		} `json:"links"`
	}
	if err := c.Do("GET", "api/lineage?root="+url.QueryEscape(l.Workspace), "", &lin); err != nil {
		return err
	}
	if lin.Root != l.Workspace || lin.Status != "ok" || lin.Links == nil || len(lin.Links) != 0 {
		return fmt.Errorf("the lineage of %s answered %+v, want ok with no links", l.Workspace, lin)
	}
	logf("read the lineage of %s: ok, no links", l.Workspace)

	if err := c.readSteps(id); err != nil {
		return err
	}
	logf("read the task's step: %s %s", StepRunID, StepRunState)

	if err := c.readNeedsAnswers(l, id, logf); err != nil {
		return err
	}

	if err := c.presenceRoundTrip(l, id, logf); err != nil {
		return err
	}

	start, err := json.Marshal(map[string]string{"workspace": l.Workspace, "run_as": ScriptRunAs, "text": ScriptStartText, "name": ScriptStartName})
	if err != nil {
		return err
	}
	var started struct {
		Result string `json:"result"`
		ID     string `json:"id"`
	}
	if err := c.Do("POST", "api/tasks", string(start), &started); err != nil {
		return err
	}
	if started.Result != "started" || started.ID != StartedID {
		return fmt.Errorf("start answered %+v, want started %s", started, StartedID)
	}
	logf("started %s as %s: %s", ScriptStartName, ScriptRunAs, started.ID)

	if got, err := c.send(id, ScriptNow, "now"); err != nil || got != "delivered" {
		return fmt.Errorf("send now answered %q (%v), want delivered", got, err)
	}
	logf("sent %q now: delivered", ScriptNow)

	// The message started a turn.
	if err := SetBusy(l); err != nil {
		return err
	}
	if got, err := c.send(id, ScriptWithdrawn, "hold"); err != nil || got != "held" {
		return fmt.Errorf("hold answered %q (%v), want held", got, err)
	}
	var withdrawn struct {
		Text string `json:"text"`
	}
	if err := c.Do("DELETE", "api/tasks/"+id+"/held", "", &withdrawn); err != nil {
		return err
	}
	if withdrawn.Text != ScriptWithdrawn {
		return fmt.Errorf("withdrawing answered %q, want %q", withdrawn.Text, ScriptWithdrawn)
	}
	logf("held %q while the task worked and withdrew it", ScriptWithdrawn)

	if got, err := c.send(id, ScriptHeld, "hold"); err != nil || got != "held" {
		return fmt.Errorf("second hold answered %q (%v), want held", got, err)
	}
	if err := EndTurn(l); err != nil {
		return err
	}
	ended := time.Now()
	for {
		ts, err := c.tasks()
		if err != nil {
			return err
		}
		if own, err := fixtureTask(ts); err == nil && own.Held != nil && own.Held.State == "delivered" && own.Held.Text == ScriptHeld {
			break
		}
		if time.Since(ended) > DeliveryLimit {
			return fmt.Errorf("the held message wasn't delivered within %s of the turn ending: %+v", DeliveryLimit, ts)
		}
		time.Sleep(250 * time.Millisecond)
	}
	logf("held %q while the task worked: delivered %s after the turn ended", ScriptHeld, time.Since(ended).Round(100*time.Millisecond))
	// The page clears a delivered notice once it has shown it.
	var cleared struct {
		Text string `json:"text"`
	}
	if err := c.Do("DELETE", "api/tasks/"+id+"/held", "", &cleared); err != nil {
		return err
	}

	// The turn has ended, so the session is stopped at its turn: what it
	// waits on, a need it holds up on, and its mode are read.
	if err := ScriptWaits(l, c, id, logf); err != nil {
		return err
	}

	if err := permissionRoundTrip(l, c, id, logf); err != nil {
		return err
	}
	if err := makeAndRetry(l, c, logf); err != nil {
		return err
	}
	if err := removeSessions(l, c, logf); err != nil {
		return err
	}
	// Before the feed, for which koto runs by the clock and at once for more than
	// one read.
	if err := checkKotoCalls(l); err != nil {
		return err
	}
	if err := feedRoundTrip(l, c, id, logf); err != nil {
		return err
	}
	return checkScriptCalls(l)
}

// readSteps reads task id's workflow step and fails unless it's the one
// running workflow the fake koto lists, with no history: the fake koto has
// no steps answer, so it refuses --steps and the read lists again without
// it.
func (c Client) readSteps(id string) error {
	var doc pagedata.Steps
	if err := c.Do("GET", "api/tasks/"+id+"/steps", "", &doc); err != nil {
		return err
	}
	want := pagedata.Steps{Schema: pagedata.StepsSchema, TaskID: id, Status: pagedata.StepsRunning,
		Runs: []pagedata.StepRun{{ID: StepRunID, State: StepRunState, LastActivity: StepLastActivity}}}
	if !reflect.DeepEqual(doc, want) {
		return fmt.Errorf("the task's steps read %+v, want %+v", doc, want)
	}
	return nil
}

// readNeeds reads task id's needs and fails unless they're the one open
// need waiting on the person the fake koto lists, raised by the task's own
// anchor. The need's content may still be being read by then, so it's read
// again until it's there and must be WantContent.
func (c Client) readNeeds(id string) error {
	for end := time.Now().Add(contentLimit); ; time.Sleep(100 * time.Millisecond) {
		var doc pagedata.Needs
		if err := c.Do("GET", "api/tasks/"+id+"/needs", "", &doc); err != nil {
			return err
		}
		if got, want := WithoutContents(doc), WantNeeds(id); !reflect.DeepEqual(got, want) {
			return fmt.Errorf("the task's needs read %+v, want %+v", got, want)
		}
		got := doc.Needs[0].Content
		if got.Status == pagedata.ContentReading && time.Now().Before(end) {
			continue
		}
		if want := WantContent(); !reflect.DeepEqual(got, want) {
			return fmt.Errorf("the need's content read %+v, want %+v", got, want)
		}
		return nil
	}
}

// contentLimit is far longer than the fake koto takes to answer a content
// read that nothing holds up.
const contentLimit = 20 * time.Second

// LeaseLimit is how long the script waits for bunki-core's presence loop
// to take a lease after the page says the owner is there, and to release
// it after the page says the owner left. The loop ticks every second.
const LeaseLimit = 5 * time.Second

// Presence posts one presence word for task id in workspace and returns
// the lease state bunki-core answers. A null task is sent when id is
// empty.
func (c Client) Presence(workspace, id, state string) (string, error) {
	word := map[string]any{"workspace": workspace, "task": nil, "state": state}
	if id != "" {
		word["task"] = id
	}
	body, err := json.Marshal(word)
	if err != nil {
		return "", err
	}
	var answer struct {
		Lease string `json:"lease"`
	}
	if err := c.Do("POST", "api/presence", string(body), &answer); err != nil {
		return "", err
	}
	return answer.Lease, nil
}

// presenceRoundTrip says the owner is there with task id open until
// bunki-core answers the lease held, then says the owner left, and waits
// for the release: one take and one release of the fixture session's
// lease, LeaseArgs and ReleaseArgs, each run from /.
func (c Client) presenceRoundTrip(l Layout, id string, logf func(format string, args ...any)) error {
	said := time.Now()
	for {
		got, err := c.Presence(l.Workspace, id, "present")
		if err != nil {
			return err
		}
		if got == "held" {
			break
		}
		if got != "pending" {
			return fmt.Errorf("present answered the lease %q, want pending until held", got)
		}
		if time.Since(said) > LeaseLimit {
			return fmt.Errorf("the lease wasn't held within %s of saying present", LeaseLimit)
		}
		time.Sleep(250 * time.Millisecond)
	}
	logf("said present with the task open: the lease held after %s", time.Since(said).Round(100*time.Millisecond))

	got, err := c.Presence(l.Workspace, id, "left")
	if err != nil {
		return err
	}
	if got != "none" {
		return fmt.Errorf("left answered the lease %q, want none", got)
	}
	left := time.Now()
	release := ReleaseArgs(l.Workspace)
	for {
		calls, err := ReadCalls(l.KotoLog())
		if err != nil {
			return err
		}
		if slices.ContainsFunc(calls, func(c Call) bool { return slices.Equal(c.Args, release) }) {
			break
		}
		if time.Since(left) > LeaseLimit {
			return fmt.Errorf("koto ran no %q within %s of saying left", release, LeaseLimit)
		}
		time.Sleep(100 * time.Millisecond)
	}
	logf("said left: the lease released after %s", time.Since(left).Round(100*time.Millisecond))
	return nil
}

// LeaseArgs is the koto command that takes the fixture session's lease
// for the bunki-core whose workspace root is root.
func LeaseArgs(root string) []string {
	return []string{"session", "mode", "lease", SessionID, "--holder", kotorun.HolderFor(root).Arg(), "--for", "120"}
}

// ReleaseArgs is the koto command that releases that lease.
func ReleaseArgs(root string) []string {
	return []string{"session", "mode", "lease", SessionID, "--holder", kotorun.HolderFor(root).Arg(), "--release"}
}

// ScriptNeedsReads is how many needs reads RunScript makes, each of the
// fixture session's anchor.
const ScriptNeedsReads = 5

// ScriptAnswer is the option the script answers the open need with.
const ScriptAnswer = "Ship"

// answerNeed answers the open need as the page does: a look, which reads
// what stands on the need, open, and a press of ScriptAnswer, which reads it again
// and has koto record the answer.
func (c Client) answerNeed(l Layout, id string, logf func(format string, args ...any)) error {
	path := "api/tasks/" + id + "/needs/" + NeedIdentity + "/answer"
	var look pagedata.NeedAnswer
	if err := c.Do("GET", path, "", &look); err != nil {
		return err
	}
	if !look.Buttons {
		return fmt.Errorf("the look at %s found no settings to answer with", NeedIdentity)
	}
	var got pagedata.NeedAnswered
	if err := c.Do("POST", path, `{"choice":"`+OptionKey(ScriptAnswer)+`"}`, &got); err != nil {
		return err
	}
	if want := (pagedata.NeedAnswered{Schema: pagedata.NeedAnsweredSchema, Result: pagedata.AnswerRecorded}); !reflect.DeepEqual(got, want) {
		return fmt.Errorf("the answer to %s came to %+v, want %+v", NeedIdentity, got, want)
	}
	logf("answered %s with %q: recorded", NeedIdentity, ScriptAnswer)
	return nil
}

// OptionKey is the key a need's option with this label is answered by.
func OptionKey(label string) string {
	sum := sha256.Sum256([]byte(label))
	return hex.EncodeToString(sum[:])
}

// readNeedsAnswers reads task id's needs five times, the fake koto giving a
// different answer each time, and checks each document: the one open need
// (ok with it), the same tree once the need is answered (ok with no need,
// and the questions that aren't the person's still listed), the first answer
// with no covered, as a koto released before it read an anchor's whole family
// gives it (ok with the need and family_unread), koto's store_unreadable
// refusal with exit 3 (unreadable) and a usage refusal with exit 2
// (update_koto). Then it puts the first answer back. It answers the need after
// the first read (answerNeed).
func (c Client) readNeedsAnswers(l Layout, id string, logf func(format string, args ...any)) error {
	if err := c.readNeeds(id); err != nil {
		return err
	}
	logf("read the task's needs: ok, %s", NeedIdentity)
	if err := c.answerNeed(l, id, logf); err != nil {
		return err
	}
	doc := func(status string) pagedata.Needs {
		return pagedata.Needs{Schema: pagedata.NeedsSchema, TaskID: id, Status: status, Needs: []pagedata.Need{}}
	}
	cleared, ownTree := WantNeeds(id), WantNeeds(id)
	cleared.Needs = []pagedata.Need{}
	ownTree.FamilyUnread = true
	for _, r := range []struct {
		what  string
		reply NeedsReply
		want  pagedata.Needs
	}{
		{"the need answered", NeedsReply{Stdout: NeedsCleared}, cleared},
		{"no covered in koto's answer", NeedsReply{Stdout: NeedsOwnTree}, ownTree},
		{"koto's store unreadable, exit 3", NeedsReply{Stdout: NeedsStoreUnreadable, Exit: 3}, doc(pagedata.NeedsUnreadable)},
		{"koto refusing the read's form, exit 2", NeedsReply{Exit: 2}, doc(pagedata.NeedsUpdateKoto)},
	} {
		if err := SetNeeds(l.KotoDir, r.reply); err != nil {
			return err
		}
		var got pagedata.Needs
		if err := c.Do("GET", "api/tasks/"+id+"/needs", "", &got); err != nil {
			return err
		}
		if got = WithoutContents(got); !reflect.DeepEqual(got, r.want) {
			return fmt.Errorf("with %s the task's needs read %+v, want %+v", r.what, got, r.want)
		}
		logf("read the task's needs with %s: %s, %d needs, family_unread %t", r.what, got.Status, len(got.Needs), got.FamilyUnread)
	}
	return SetNeeds(l.KotoDir, NeedsReply{Stdout: NeedsAnswer})
}

// How many reads of each kind ScriptWaits makes koto run: the fixture
// session's wait by its harness id, its wait by its koto name as a need's
// raiser, and its mode. Each raiser read comes after a needs read of the
// task, so ScriptWaits also makes ScriptWaitNeedsReads needs reads beyond
// the script's ScriptNeedsReads.
const (
	ScriptWaitReads      = 6
	ScriptRaiserReads    = 5
	ScriptModeReads      = 6
	ScriptWaitNeedsReads = ScriptRaiserReads
)

// ScriptOverrun is how long the fake koto sleeps for the reads ScriptWaits
// makes overrun: half a second past bunki-core's 3-second cut
// (kotorun.Timeout), so each is cut there and none answers.
const ScriptOverrun = 3.5

// ScriptNeedIdentity is the need ScriptWaits makes the fixture session stop
// on, raised by the session's own anchor.
const ScriptNeedIdentity = "anchor-" + SessionID + "/202612140001"

// scriptWait is the part of a bunki.wait/v1 document ScriptWaits checks.
type scriptWait struct {
	Status  string  `json:"status"`
	Armed   bool    `json:"armed"`
	Session *string `json:"session"`
	Wait    *struct {
		Items []struct {
			Kind   string   `json:"kind"`
			Checks []string `json:"checks"`
		} `json:"items"`
	} `json:"wait"`
	Needs []pagedata.WaitNeed `json:"needs"`
}

// String is the document in short, for messages.
func (w scriptWait) String() string {
	b, _ := json.Marshal(w)
	return string(b)
}

// wantWait is what one wait document should say: its status, and for ok,
// whether it's armed on the deploy check and which need it holds up on.
type wantWait struct {
	status string
	armed  bool
	need   string
}

func (want wantWait) check(what string, got scriptWait) error {
	if got.Status != want.status {
		return fmt.Errorf("%s answered %s, want status %s", what, got, want.status)
	}
	if want.status != pagedata.WaitOK {
		return nil
	}
	session := "anchor-" + SessionID
	if got.Session == nil || *got.Session != session || got.Armed != want.armed {
		return fmt.Errorf("%s answered %s, want session %s, armed %t", what, got, session, want.armed)
	}
	if want.armed != (got.Wait != nil) {
		return fmt.Errorf("%s answered %s, want a wait only when armed", what, got)
	}
	if got.Wait != nil && (len(got.Wait.Items) != 1 || got.Wait.Items[0].Kind != "checks" || !slices.Equal(got.Wait.Items[0].Checks, []string{"deploy"})) {
		return fmt.Errorf("%s answered %s, want the deploy check", what, got)
	}
	var needs []pagedata.WaitNeed
	if want.need != "" {
		needs = []pagedata.WaitNeed{{Identity: want.need, NeedKind: pagedata.NeedAsk, Blocking: true}}
	}
	if len(got.Needs) != len(needs) || (len(needs) == 1 && got.Needs[0] != needs[0]) {
		return fmt.Errorf("%s answered %s, want needs %+v", what, got, needs)
	}
	return nil
}

// ScriptWaits is the scripted session's part for the wait and mode reads,
// run while the fixture task id is stopped at its turn. Through the fake
// koto it sets a harness wait on the session, makes a need the session
// raised stopped-on (the tree's needs answer names the session as its
// raiser and the session's wait lists it as blocking), clears the wait,
// makes the wait and mode reads fail with exit 3 and then overrun the
// 3-second cut, then answers again. At each point it reads the three routes,
// /api/tasks/{id}/wait, /api/tasks/{id}/raisers/{name}/wait and
// /api/tasks/{id}/mode, and checks each document: the read answer, can't
// tell (unreadable) on a failure, and the answer back after it. Both wait
// forms answer from the same files, as koto answers both in one shape. Last
// it puts the fake koto's needs answer back and removes the wait and mode
// answers.
func ScriptWaits(l Layout, c Client, id string, logf func(format string, args ...any)) error {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	anchor := "anchor-" + SessionID
	readWait := func(path string) (scriptWait, time.Duration, error) {
		var doc scriptWait
		began := time.Now()
		err := c.Do("GET", path, "", &doc)
		return doc, time.Since(began), err
	}
	// The raiser route reads only a name a needs answer of the tree named in
	// the last 20 seconds, so each raiser read comes right after a needs read.
	readNeeds := func() error {
		var doc pagedata.Needs
		if err := c.Do("GET", "api/tasks/"+id+"/needs", "", &doc); err != nil {
			return err
		}
		if doc.Status != pagedata.NeedsOK || len(doc.Needs) != 1 || doc.Needs[0].Identity != ScriptNeedIdentity || doc.Needs[0].RaisedBy.Name != anchor {
			return fmt.Errorf("the task's needs read %+v, want %s raised by %s", doc, ScriptNeedIdentity, anchor)
		}
		return nil
	}
	readMode := func() (string, time.Duration, error) {
		var doc pagedata.ModeDoc
		began := time.Now()
		err := c.Do("GET", "api/tasks/"+id+"/mode", "", &doc)
		return doc.Status, time.Since(began), err
	}
	type point struct {
		what       string
		wait, mode NeedsReply
		harness    wantWait
		raiser     *wantWait // nil: the raiser isn't read at this point
		modeStatus string
		atLeast    time.Duration // each read takes at least this long
	}
	unreadable := wantWait{status: pagedata.WaitUnreadable}
	modeOn := func(doc string, sleep float64) NeedsReply { return NeedsReply{Stdout: doc, Sleep: sleep} }
	ok := func(armed bool, need string) *wantWait {
		return &wantWait{status: pagedata.WaitOK, armed: armed, need: need}
	}
	points := []point{
		{what: "a harness wait set", wait: NeedsReply{Stdout: WaitOn(anchor, "")}, mode: modeOn(ModeInteractive, 0),
			harness: *ok(true, ""), modeStatus: pagedata.ModeInteractive},
		{what: "a need it raised stopped-on", wait: NeedsReply{Stdout: WaitOn(anchor, ScriptNeedIdentity)}, mode: modeOn(ModeInteractive, 0),
			harness: *ok(true, ScriptNeedIdentity), raiser: ok(true, ScriptNeedIdentity), modeStatus: pagedata.ModeInteractive},
		{what: "the wait cleared", wait: NeedsReply{Stdout: NoWait(anchor)}, mode: modeOn(ModeNotInteractive, 0),
			harness: *ok(false, ""), raiser: ok(false, ""), modeStatus: pagedata.ModeNotInteractive},
		{what: "the reads failing, exit 3", wait: NeedsReply{Exit: 3}, mode: NeedsReply{Exit: 3},
			harness: unreadable, raiser: &unreadable, modeStatus: pagedata.ModeUnreadable},
		{what: "the reads overrunning the 3-second cut", wait: NeedsReply{Stdout: NoWait(anchor), Sleep: ScriptOverrun}, mode: modeOn(ModeNotInteractive, ScriptOverrun),
			harness: unreadable, raiser: &unreadable, modeStatus: pagedata.ModeUnreadable, atLeast: 3 * time.Second},
		{what: "the reads answering again", wait: NeedsReply{Stdout: NoWait(anchor)}, mode: modeOn(ModeNotInteractive, 0),
			harness: *ok(false, ""), raiser: ok(false, ""), modeStatus: pagedata.ModeNotInteractive},
	}
	if err := SetNeeds(l.KotoDir, NeedsReply{Stdout: NeedsRaisedBy(anchor, anchor)}); err != nil {
		return err
	}
	for _, p := range points {
		if err := SetWait(l.KotoDir, p.wait); err != nil {
			return err
		}
		if err := SetMode(l.KotoDir, p.mode); err != nil {
			return err
		}
		if p.raiser != nil {
			if err := readNeeds(); err != nil {
				return err
			}
		}
		// The three reads run at once, as the page's pollers make them, so
		// the overrun costs one cut, not three.
		results := make(chan error, 3)
		reads := 0
		read := func(f func() error) {
			reads++
			go func() { results <- f() }()
		}
		slow := func(what string, took time.Duration) error {
			if took < p.atLeast {
				return fmt.Errorf("with %s the %s answered in %s, want it cut after %s", p.what, what, took.Round(time.Millisecond), p.atLeast)
			}
			return nil
		}
		read(func() error {
			doc, took, err := readWait("api/tasks/" + id + "/wait")
			if err != nil {
				return err
			}
			if err := p.harness.check("with "+p.what+" the harness wait", doc); err != nil {
				return err
			}
			return slow("harness wait", took)
		})
		if p.raiser != nil {
			read(func() error {
				doc, took, err := readWait("api/tasks/" + id + "/raisers/" + anchor + "/wait")
				if err != nil {
					return err
				}
				if err := p.raiser.check("with "+p.what+" the raiser's wait", doc); err != nil {
					return err
				}
				return slow("raiser wait", took)
			})
		}
		read(func() error {
			status, took, err := readMode()
			if err != nil {
				return err
			}
			if status != p.modeStatus {
				return fmt.Errorf("with %s the mode answered %s, want %s", p.what, status, p.modeStatus)
			}
			return slow("mode", took)
		})
		var first error
		for range reads {
			if err := <-results; err != nil && first == nil {
				first = err
			}
		}
		if first != nil {
			return first
		}
		logf("read the task's wait, raiser wait and mode with %s: %s, %s", p.what, p.harness.status, p.modeStatus)
	}
	if err := SetNeeds(l.KotoDir, NeedsReply{Stdout: NeedsAnswer}); err != nil {
		return err
	}
	if err := SetWait(l.KotoDir, NeedsReply{}); err != nil {
		return err
	}
	return SetMode(l.KotoDir, NeedsReply{})
}

const (
	// ScriptFeedReads is how many wait reads, and how many mode reads,
	// feedRoundTrip has bunki-core make.
	ScriptFeedReads = 1

	// ScriptFeedCycles is how many needs reads and how many steps reads it has
	// bunki-core make at most, and it's one of each at least: both are read again
	// every 5 seconds for as long as the feed is open, FeedLimit at most, and the
	// needs once more for a stop.
	ScriptFeedCycles = int(FeedLimit/(5*time.Second)) + 2

	// FeedLimit is how long the script waits for a feed to say all it should.
	FeedLimit = 20 * time.Second
)

// feedRoundTrip opens a feed for a window that has the fixture task id open and
// reads on until its lines brought the conversation, the needs and the step, and
// that koto counts the session as interactive and holds no wait of it:
// ScriptFeedReads reads of each of these two. It names the window's interest again
// on the way. Then it closes the window, so that nothing more is read for it, and
// leaves.
func feedRoundTrip(l Layout, c Client, id string, logf func(format string, args ...any)) error {
	if err := SetWait(l.KotoDir, NeedsReply{Stdout: NoWait("anchor-" + SessionID)}); err != nil {
		return err
	}
	if err := SetMode(l.KotoDir, NeedsReply{Stdout: ModeInteractive}); err != nil {
		return err
	}
	windows, err := json.Marshal(map[string]any{"windows": []map[string]string{{"workspace": l.Workspace, "open": id}}})
	if err != nil {
		return err
	}
	send := func(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, method, c.Base+path, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Origin", c.Origin)
		req.Header.Set("X-Bunki-Credential", c.Credential)
		return http.DefaultClient.Do(req)
	}
	ctx, cancel := context.WithTimeout(context.Background(), FeedLimit)
	defer cancel()
	resp, err := send(ctx, "POST", "api/feed", windows)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("a feed answered %s", resp.Status)
	}
	feed := ""
	tell := func(windows []byte) error {
		answer, err := send(ctx, "PUT", "api/feed/"+feed+"/interest", windows)
		if err != nil {
			return err
		}
		answer.Body.Close()
		if answer.StatusCode != http.StatusNoContent {
			return fmt.Errorf("the feed's interest answered %s", answer.Status)
		}
		return nil
	}
	status := func(put json.RawMessage) (string, error) {
		var e struct {
			Status string `json:"status"`
		}
		return e.Status, json.Unmarshal(put, &e)
	}
	var talk, wait, mode bool
	needs, steps := "", ""
	for lines := bufio.NewReader(resp.Body); !talk || !wait || !mode || needs != pagedata.NeedsOK || steps != pagedata.StepsRunning; {
		text, err := lines.ReadBytes('\n')
		if err != nil {
			return fmt.Errorf("the feed ended (%w) with the conversation %t, the wait %t, the mode %t, the needs %q and the steps %q", err, talk, wait, mode, needs, steps)
		}
		var line struct {
			Kind  string                     `json:"kind"`
			Feed  string                     `json:"feed"`
			Put   map[string]json.RawMessage `json:"put"`
			Talks map[string]struct {
				Items []json.RawMessage `json:"items"`
			} `json:"talks"`
		}
		if err := json.Unmarshal(text, &line); err != nil {
			return fmt.Errorf("the feed's line %.200s: %w", text, err)
		}
		if line.Kind == "hello" {
			feed = line.Feed
			if err := tell(windows); err != nil {
				return err
			}
		}
		talk = talk || len(line.Talks["talk/"+id].Items) > 0
		for key, into := range map[string]*string{"needs/" + id: &needs, "steps/" + id: &steps} {
			if put, ok := line.Put[key]; ok {
				if *into, err = status(put); err != nil {
					return err
				}
			}
		}
		if put, ok := line.Put["session/"+id]; ok {
			var s struct {
				Wait *pagedata.WaitDoc `json:"wait_answer"`
				Mode *pagedata.ModeDoc `json:"mode_answer"`
			}
			if err := json.Unmarshal(put, &s); err != nil {
				return err
			}
			wait = s.Wait != nil && s.Wait.Status == pagedata.WaitOK
			mode = s.Mode != nil && s.Mode.Status == pagedata.ModeInteractive
		}
	}
	logf("followed the task through a feed: its conversation, wait, mode, needs and step came")
	if err := tell([]byte(`{"windows":[]}`)); err != nil {
		return err
	}
	if err := SetWait(l.KotoDir, NeedsReply{}); err != nil {
		return err
	}
	return SetMode(l.KotoDir, NeedsReply{})
}

// WantNeeds is the needs document of the fixture task id, listed under
// that id, made from NeedsAnswer, as WithoutContents gives it: a content is
// read apart from its need, so a document has it from some later read on.
func WantNeeds(id string) pagedata.Needs {
	return pagedata.Needs{Schema: pagedata.NeedsSchema, TaskID: id, Status: pagedata.NeedsOK, Needs: []pagedata.Need{{
		Identity: NeedIdentity, NeedKind: pagedata.NeedAsk, Text: NeedQuestion, NotifyText: NeedQuestion,
		Choices:    []pagedata.Choice{{Label: "Ship", Meaning: "confirmed"}, {Label: "Hold", Meaning: "declined"}},
		RaisedBy:   pagedata.NeedRaiser{Name: "anchor-" + SessionID, TaskID: id},
		AgeSeconds: NeedAge,
	}}, Elsewhere: []pagedata.Elsewhere{{
		Identity:  "anchor-" + SessionID + "/202612130002",
		WaitingOn: pagedata.Addressee{Kind: pagedata.AddresseeSession, Name: "anchor-" + SessionID + ".child"},
	}}, Settled: []string{"anchor-" + SessionID + "/202612120001"}}
}

// WithoutContents is doc with each need's content left out, and with it the keys
// of the need's options, which it has once the content is read.
func WithoutContents(doc pagedata.Needs) pagedata.Needs {
	doc.Needs = slices.Clone(doc.Needs)
	for i := range doc.Needs {
		doc.Needs[i].Content = pagedata.NeedContent{}
		doc.Needs[i].Choices = slices.Clone(doc.Needs[i].Choices)
		for j := range doc.Needs[i].Choices {
			doc.Needs[i].Choices[j].Key = ""
		}
	}
	return doc
}

// WantContent is the open need's content once it's read, made from
// NeedContent.
func WantContent() pagedata.NeedContent {
	text := func(s string) *pagedata.ShownText { return &pagedata.ShownText{Text: s} }
	return pagedata.NeedContent{
		Status: pagedata.ContentRead, Needed: text("Approve the report before it ships"), Label: text("Report approval"),
		Ask: text(NeedQuestion), Context: text("The report is ready."), Problem: text("Nobody has read the last page."),
		Command: "open report.pdf",
		Options: []pagedata.ContentOption{
			{Label: *text("Ship"), Reason: text("It's due today."), Key: OptionKey("Ship")},
			{Label: *text("Hold"), Description: text("Send it tomorrow."), Key: OptionKey("Hold")},
		},
		Waiting: []pagedata.ShownText{*text("The release")},
	}
}

// checkKotoCalls reads the fake koto's log and checks it with
// kotoCallsProblem. A caller that read the step before the script adds its
// own calls.
func checkKotoCalls(l Layout) error {
	calls, err := ReadCalls(l.KotoLog())
	if err != nil {
		return err
	}
	return kotoCallsProblem(calls, l.Instance, l.Workspace)
}

// kotoCallsProblem fails unless calls hold at least the script's reads: a
// steps listing and the plain one after it, ScriptNeedsReads needs reads,
// ScriptWaits' wait, raiser and mode reads, a content read of the open
// need, and its one answer, run from the instance right after the read of what
// stands on the need, run from /. Every call is a content read of that need or ScriptWaits' own, run
// from /, wherever it lands among the others; or it
// is `session list --steps --execution-dir <instance>` or `session list
// --execution-dir <instance>`, run from the instance, each plain one coming
// right after a steps one from the same folder, as the read lists without
// --steps only when koto has just refused it; the fixture session's
// needs read, NeedsArgs, its wait read by harness id or by koto name, or
// its mode read, each run from /; or the script's one take of the fixture
// session's lease under workspace's holder and its one release, LeaseArgs
// and ReleaseArgs, run from /, the release after the take.
func kotoCallsProblem(calls []Call, instance, workspace string) error {
	steps := []string{"session", "list", "--steps", "--execution-dir", instance}
	plain := []string{"session", "list", "--execution-dir", instance}
	needs := NeedsArgs()
	lease, release := LeaseArgs(workspace), ReleaseArgs(workspace)
	wait, raiser, mode := WaitArgs(SessionID), RaiserWaitArgs("anchor-"+SessionID), ModeArgs(SessionID)
	plains, reads, leases, releases := 0, 0, 0, 0
	waitReads := map[string]int{}
	history, answer := HistoryArgs(NeedIdentity), AnswerArgs(NeedIdentity, ScriptAnswer)
	answers := 0
	contents := 0
	for _, c := range calls {
		if !isContentRead(c) {
			continue
		}
		if c.Dir != "/" {
			return fmt.Errorf("koto ran %q from %s, want it run from /", c.Args, c.Dir)
		}
		switch c.Args[4] {
		case NeedIdentity:
			contents++
		case ScriptNeedIdentity:
		default:
			return fmt.Errorf("koto ran %q, want only the contents of %s and %s read", c.Args, NeedIdentity, ScriptNeedIdentity)
		}
	}
	if contents == 0 {
		return fmt.Errorf("koto ran %d times with no %q", len(calls), ContentArgs(NeedIdentity))
	}
	calls = WithoutContentReads(calls)
	for i, c := range calls {
		switch {
		case slices.Equal(c.Args, history):
			if c.Dir != "/" {
				return fmt.Errorf("koto ran %q from %s, want it run from /", c.Args, c.Dir)
			}
			continue
		case slices.Equal(c.Args, answer):
			if i == 0 || !slices.Equal(calls[i-1].Args, history) {
				return fmt.Errorf("koto ran %q without %q right before it", c.Args, history)
			}
			answers++
		case slices.Equal(c.Args, needs), slices.Equal(c.Args, lease), slices.Equal(c.Args, release):
			if c.Dir != "/" {
				return fmt.Errorf("koto ran %q from %s, want it run from /", c.Args, c.Dir)
			}
			switch {
			case slices.Equal(c.Args, needs):
				reads++
			case slices.Equal(c.Args, lease):
				leases++
			default:
				if leases == 0 {
					return fmt.Errorf("koto ran %q before any %q", c.Args, lease)
				}
				releases++
			}
			continue
		case slices.Equal(c.Args, wait), slices.Equal(c.Args, raiser), slices.Equal(c.Args, mode):
			if c.Dir != "/" {
				return fmt.Errorf("koto ran %q from %s, want it run from /", c.Args, c.Dir)
			}
			waitReads[strings.Join(c.Args, " ")]++
			continue
		case slices.Equal(c.Args, steps):
		case slices.Equal(c.Args, plain):
			if i == 0 || !slices.Equal(calls[i-1].Args, steps) || calls[i-1].Dir != c.Dir {
				return fmt.Errorf("koto ran %q from %s without a steps listing from there right before it", c.Args, c.Dir)
			}
			plains++
		default:
			return fmt.Errorf("koto ran %q from %s, want %q or %q from %s, or %q, %q, %q, %q, %q or %q from /", c.Args, c.Dir, steps, plain, instance, needs, wait, raiser, mode, lease, release)
		}
		if !sameDir(c.Dir, instance) {
			return fmt.Errorf("koto ran %q from %s, want it run from %s", c.Args, c.Dir, instance)
		}
	}
	if plains == 0 {
		return fmt.Errorf("koto ran %d times with no plain listing after a refused steps listing, want %q then %q from %s", len(calls), steps, plain, instance)
	}
	if reads < ScriptNeedsReads {
		return fmt.Errorf("koto ran %d times with %d needs reads, want at least the script's %d, %q from /", len(calls), reads, ScriptNeedsReads, needs)
	}
	for _, w := range []struct {
		args []string
		want int
	}{{wait, ScriptWaitReads}, {raiser, ScriptRaiserReads}, {mode, ScriptModeReads}} {
		if got := waitReads[strings.Join(w.args, " ")]; got < w.want {
			return fmt.Errorf("koto ran %q %d times, want at least the script's %d, from /", w.args, got, w.want)
		}
	}
	if answers != 1 {
		return fmt.Errorf("koto ran %q %d times, want the script's one", answer, answers)
	}
	if leases != 1 || releases != 1 {
		return fmt.Errorf("koto took the lease %d times and released it %d times, want the script's one %q and one %q from /", leases, releases, lease, release)
	}
	return nil
}

// ReadCalls reads a fake's calls.log, one Call per line. A fake koto's end
// line, which holds only a process id and an end time, is folded into the
// latest call before it from that process rather than read as a call. A
// log that isn't there holds no calls. A last line its fake is still writing
// is left for the next read (see wholeLines); any other broken line is an error.
func ReadCalls(path string) ([]Call, error) {
	data, err := wholeLines(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var calls []Call
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var c Call
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			return nil, err
		}
		if c.Args == nil && !c.End.IsZero() {
			for i := len(calls) - 1; i >= 0; i-- {
				if calls[i].Pid == c.Pid {
					calls[i].End = c.End
					break
				}
			}
			continue
		}
		calls = append(calls, c)
	}
	return calls, nil
}

// wholeLines reads a fake's log up to the end of its last whole line. A fake
// writes a line in one go, but a reader can still see the first part of it
// alone: the system shows a long write page by page. The fake holds a lock on
// the log until its line is whole, so a line without its newline is left out
// only while that lock is held. With no lock on the log its writer is gone,
// and the line, which nothing will finish, is an error.
func wholeLines(path string) ([]byte, error) {
	whole := func(data []byte) bool { return len(data) == 0 || data[len(data)-1] == '\n' }
	data, err := os.ReadFile(path)
	if err != nil || whole(data) {
		return data, err
	}
	log, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer log.Close()
	err = syscall.Flock(int(log.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return data[:bytes.LastIndexByte(data, '\n')+1], nil
	}
	if err != nil {
		return nil, err
	}
	// The line may have been finished since the first read.
	if data, err = io.ReadAll(log); err != nil || whole(data) {
		return data, err
	}
	return nil, fmt.Errorf("%s ends inside a line that nothing is writing any more: %.80q", path, data[bytes.LastIndexByte(data, '\n')+1:])
}

// makeAndRetry is the script's make: acme of api and web, which the fake
// niwa answers with the recorded stream failing web and exit 7, then a
// retry of web, answered with the recorded retry that clones it. While the
// make's record is kept it must sit in the data directory's makes/, owner
// only, and once the retry has cloned web it must be gone.
func makeAndRetry(l Layout, c Client, logf func(format string, args ...any)) error {
	failed, err := MakeFailedStream()
	if err != nil {
		return err
	}
	retry, err := RetryStream()
	if err != nil {
		return err
	}
	for name, data := range map[string][]byte{
		"workspace.make.stdout.txt":  failed,
		"workspace.make.exit.txt":    []byte("7\n"),
		"workspace.retry.stdout.txt": retry,
		"workspace.retry.exit.txt":   []byte("0\n"),
	} {
		if err := os.WriteFile(filepath.Join(l.NiwaDir, name), data, 0o600); err != nil {
			return err
		}
	}

	body, err := json.Marshal(map[string]any{"name": MakeWorkspaceName, "folder": l.MadeFolder(), "repos": []string{MakeLineAPI, MakeLineWeb}})
	if err != nil {
		return err
	}
	var made api.MakeResult
	if err := c.Do("POST", "api/makes", string(body), &made); err != nil {
		return err
	}
	if made.Result != "started" {
		return fmt.Errorf("make answered %+v, want started", made)
	}
	doc, err := c.WaitMakeEnd()
	if err != nil {
		return err
	}
	if doc.Last.Result != makes.NotFinished || doc.Last.ID != made.ID {
		return fmt.Errorf("the make ended %+v, want %s not finished", doc.Last, made.ID)
	}
	if len(doc.Records) != 1 || doc.Records[0].ID != made.ID || repoState(doc.Records[0].Repos, "web") != makes.RepoFailed || repoState(doc.Records[0].Repos, "api") != makes.RepoCloned {
		return fmt.Errorf("after the make the records are %+v, want one with web failed and api cloned", doc.Records)
	}
	if err := checkMakeRecords(l, 1); err != nil {
		return err
	}
	logf("made %s: api cloned, web failed (%s), bunki's record kept under its data directory", MakeWorkspaceName, doc.Records[0].Repos[repoIndex(doc.Records[0].Repos, "web")].Reason)

	// niwa made the workspace's folder; standing in for it, the script
	// does, so the retry has somewhere to run.
	if err := os.MkdirAll(l.MadeFolder(), 0o700); err != nil {
		return err
	}
	var retried api.MakeResult
	if err := c.Do("POST", "api/makes/"+made.ID+"/retry", `{"repo":"web"}`, &retried); err != nil {
		return err
	}
	if retried.Result != "started" {
		return fmt.Errorf("retry answered %+v, want started", retried)
	}
	if doc, err = c.WaitMakeEnd(); err != nil {
		return err
	}
	if doc.Last.Result != makes.Finished || len(doc.Records) != 0 {
		return fmt.Errorf("the retry ended %+v with records %+v, want finished and no record", doc.Last, doc.Records)
	}
	if err := checkMakeRecords(l, 0); err != nil {
		return err
	}
	logf("retried web in %s: cloned, and bunki's record of the make is gone", MakeWorkspaceName)
	return nil
}

// WaitMakeEnd polls GET /api/makes every second, as the page does, until
// no make or retry runs and the last one has ended, and returns that
// answer.
func (c Client) WaitMakeEnd() (api.Makes, error) {
	deadline := time.Now().Add(MakeLimit)
	for {
		var doc api.Makes
		if err := c.Do("GET", "api/makes", "", &doc); err != nil {
			return doc, err
		}
		if doc.Current == nil && doc.Last != nil {
			return doc, nil
		}
		if time.Now().After(deadline) {
			return doc, fmt.Errorf("the make or retry didn't end within %s: %+v", MakeLimit, doc.Current)
		}
		time.Sleep(time.Second)
	}
}

// checkMakeRecords fails unless the data directory's makes/ is owner-only
// and holds want records, each a regular file only its owner can read.
func checkMakeRecords(l Layout, want int) error {
	dir := filepath.Join(l.DataDir(), makes.Dir)
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm() != 0o700 {
		return fmt.Errorf("%s is %s, want a directory with mode 700", dir, info.Mode())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) != want {
		return fmt.Errorf("%s holds %d entries, want %d", dir, len(entries), want)
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
			return fmt.Errorf("record %s is %s, want a file with mode 600", e.Name(), info.Mode())
		}
	}
	return nil
}

func repoIndex(repos []makes.Repo, name string) int {
	return slices.IndexFunc(repos, func(r makes.Repo) bool { return r.Name == name })
}

func repoState(repos []makes.Repo, name string) string {
	if i := repoIndex(repos, name); i >= 0 {
		return repos[i].State
	}
	return ""
}

// DispatchStdin is the environment document every dispatch bunki-core runs
// against the fixture reads: the search path and the plugin directory.
func DispatchStdin(l Layout) (string, error) {
	doc, err := json.Marshal(map[string][]string{"path": {l.NiwaDir, l.KotoDir}, "plugin_dirs": {filepath.Join(l.DataDir(), "plugin")}})
	return string(doc), err
}

// DispatchStdinWithoutPlugin is the environment document a dispatch reads
// when bunki-core couldn't make its plugin or its hook socket: the search
// path alone.
func DispatchStdinWithoutPlugin(l Layout) (string, error) {
	doc, err := json.Marshal(map[string][]string{"path": {l.NiwaDir}})
	return string(doc), err
}

// ScriptCleanups is how many cleanups the script runs: the gone session's,
// which niwa removes, and the fixture's own, which niwa refuses. Each is
// held to CheckCleanupCall.
const ScriptCleanups = 2

// removeSessions is the script's removals, as the page's Remove session
// asks for them: the gone session, listed first when the caller didn't
// list it, answers removed, and the fixture's own running session answers
// refused with niwa's session-running. The fake niwa removes nothing, so
// both stay listed.
func removeSessions(l Layout, c Client, logf func(format string, args ...any)) error {
	ts, err := c.tasks()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(ts, func(t scriptTask) bool { return t.Name == GoneTaskName }) {
		if err := ListGone(l); err != nil {
			return err
		}
		if ts, err = c.tasks(); err != nil {
			return err
		}
	}
	own, err := fixtureTask(ts)
	if err != nil {
		return err
	}
	gone := slices.IndexFunc(ts, func(t scriptTask) bool { return t.Name == GoneTaskName })
	if gone < 0 {
		return fmt.Errorf("the task list holds %+v, without %s", ts, GoneTaskName)
	}
	var removed api.ActResult
	if err := c.Do("POST", "api/tasks/"+ts[gone].ID+"/remove", "{}", &removed); err != nil {
		return err
	}
	if removed.Result != "removed" {
		return fmt.Errorf("removing %s answered %+v, want removed", GoneTaskName, removed)
	}
	logf("removed %s: removed", GoneTaskName)
	var refused api.ActResult
	if err := c.Do("POST", "api/tasks/"+own.ID+"/remove", "{}", &refused); err != nil {
		return err
	}
	if refused.Result != "refused" || refused.Reason != "session-running" || refused.Sentence != refusal.RemoveSentence("session-running") {
		return fmt.Errorf("removing %s answered %+v, want refused with session-running", TaskName, refused)
	}
	logf("removed %s: refused, %s", TaskName, refused.Reason)
	return nil
}

// CheckCleanupCall reports whether c, a call whose first argument is
// cleanup, is exactly `cleanup --json -- <id>` for one of the sessions the
// fixture answers a cleanup for, run from the workspace folder.
func CheckCleanupCall(l Layout, c Call) error {
	ok := slices.ContainsFunc([]string{RemovedSessionID, RefusedRemovalID}, func(id string) bool {
		return slices.Equal(c.Args, []string{"cleanup", "--json", "--", id})
	})
	if !ok {
		return fmt.Errorf("niwa ran %q, want exactly cleanup --json -- with %s or %s", c.Args, RemovedSessionID, RefusedRemovalID)
	}
	if !sameDir(c.Dir, l.Workspace) {
		return fmt.Errorf("the cleanup ran in %s, want the workspace %s", c.Dir, l.Workspace)
	}
	return nil
}

// CheckLineages reports whether a run of the script has the lineage listings it
// should, by how many ran before its one dispatch and how many after. Before
// it, there's bunki-core's own as it first lists the sessions, and the script's
// unless that joined it. After it, bunki-core reads the lineage once more, since
// a start can change it, and may once again when a minute has gone by or its
// clock jumped, as on a runner that stalls.
func CheckLineages(before, after int) error {
	if before < 1 || before > 2 || after < 1 || after > 2 {
		return fmt.Errorf("niwa listed the workspace's lineage %d times before the start and %d after, want 1 or 2 of each", before, after)
	}
	return nil
}

// checkScriptCalls reads the fake niwa's log: the lineage listings
// CheckLineages asks for, each from the workspace, one dispatch, of the one
// shape with its mode and the plugin on its standard input, a retask of
// ScriptNow, ScriptHeld, ScriptDecline and ScriptBehindCard, each from the
// workspace and none with --interrupt, one make of acme from MadeFolder's
// parent, one retry of web from MadeFolder, and ScriptCleanups cleanups, each
// held to CheckCleanupCall.
func checkScriptCalls(l Layout) error {
	f, err := os.Open(l.CallsLog())
	if err != nil {
		return err
	}
	defer f.Close()
	var dispatches, made, retried, lineages, beforeStart, cleanups int
	var retasked []string
	makeArgs := []string{"workspace", "make", "--json", "--repo", MakeLineAPI, "--repo", MakeLineWeb, MakeWorkspaceName, l.MadeFolder()}
	retryArgs := []string{"workspace", "retry", "--json", MakeWorkspaceName, "web"}
	dispatchArgs := []string{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--permission-mode", "default",
		"--environment", "-", "--name", ScriptStartName, "--skill", ScriptRunAs, "--", "/" + ScriptRunAs + " " + ScriptStartText}
	wantStdin, err := DispatchStdin(l)
	if err != nil {
		return err
	}
	s := bufio.NewScanner(f)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		var c Call
		if err := json.Unmarshal(s.Bytes(), &c); err != nil {
			return err
		}
		switch {
		case slices.Equal(c.Args, []string{"lineage", "list", "--json"}):
			if !sameDir(c.Dir, l.Workspace) {
				return fmt.Errorf("the lineage listing ran in %s, want %s", c.Dir, l.Workspace)
			}
			lineages++
		case len(c.Args) > 0 && c.Args[0] == "lineage":
			return fmt.Errorf("niwa ran %q, which the script doesn't ask for", c.Args)
		case len(c.Args) > 0 && c.Args[0] == "dispatch":
			dispatches++
			beforeStart = lineages
			if !slices.Equal(c.Args, dispatchArgs) {
				return fmt.Errorf("niwa ran %q, want the dispatch %q", c.Args, dispatchArgs)
			}
			if c.Stdin != wantStdin {
				return fmt.Errorf("dispatch read %q on standard input, want %q", c.Stdin, wantStdin)
			}
		case len(c.Args) == 5 && slices.Equal(c.Args[:4], []string{"retask", "--json", "--", SessionID}):
			if !sameDir(c.Dir, l.Workspace) {
				return fmt.Errorf("retask ran in %s, want %s", c.Dir, l.Workspace)
			}
			retasked = append(retasked, c.Args[4])
		case len(c.Args) > 0 && c.Args[0] == "retask":
			retasked = append(retasked, strings.Join(c.Args, " "))
		case slices.Equal(c.Args, makeArgs):
			if !sameDir(c.Dir, filepath.Dir(l.MadeFolder())) {
				return fmt.Errorf("the make ran in %s, want %s", c.Dir, filepath.Dir(l.MadeFolder()))
			}
			made++
		case slices.Equal(c.Args, retryArgs):
			if !sameDir(c.Dir, l.MadeFolder()) {
				return fmt.Errorf("the retry ran in %s, want %s", c.Dir, l.MadeFolder())
			}
			retried++
		case len(c.Args) > 1 && c.Args[0] == "workspace" && (c.Args[1] == "make" || c.Args[1] == "retry"):
			return fmt.Errorf("niwa ran %q, which the script doesn't ask for", c.Args)
		case len(c.Args) > 0 && c.Args[0] == "cleanup":
			if err := CheckCleanupCall(l, c); err != nil {
				return err
			}
			cleanups++
		}
	}
	if err := s.Err(); err != nil {
		return err
	}
	wantRetasks := []string{ScriptNow, ScriptHeld, ScriptDecline, ScriptBehindCard}
	if dispatches != 1 || !slices.Equal(retasked, wantRetasks) {
		return fmt.Errorf("niwa ran %d dispatches and retasks %q, want 1 dispatch and retasks %q", dispatches, retasked, wantRetasks)
	}
	if made != 1 || retried != 1 {
		return fmt.Errorf("niwa ran %d makes and %d retries, want 1 of each", made, retried)
	}
	if err := CheckLineages(beforeStart, lineages-beforeStart); err != nil {
		return err
	}
	if cleanups != ScriptCleanups {
		return fmt.Errorf("niwa ran %d cleanups, want %d", cleanups, ScriptCleanups)
	}
	return nil
}

// SetBusy marks the fixture session's process busy, as the harness does
// when a turn starts.
func SetBusy(l Layout) error {
	return ProcessRecord(l.ClaudeHome, FixturePID, SessionID, "busy", nil)
}

// ScriptWrites is what RunScript leaves in each file of the fixture it
// changes, by absolute path: the process record, idle again, and the
// transcript with the turn's end appended. Both are worked out from what
// Create wrote, not read back, so a write by bunki-core to either file
// still shows.
func (l Layout) ScriptWrites() (map[string][]byte, error) {
	repo, err := RepoRoot()
	if err != nil {
		return nil, err
	}
	record, err := os.ReadFile(filepath.Join(repo, "testdata", "harness", "record.jsonl"))
	if err != nil {
		return nil, err
	}
	process, err := processRecordBytes(FixturePID, SessionID, "idle", nil)
	if err != nil {
		return nil, err
	}
	return map[string][]byte{
		transcript.RecordPath(l.ClaudeHome, l.Instance, SessionID): append(record, []byte(TurnEnded+"\n")...),
		l.processRecordPath(FixturePID):                            process,
	}, nil
}

// sameDir reports whether a and b name the same folder once symlinks are
// resolved: the fake niwa records its working folder resolved, and on macOS
// the temporary folders sit under /var, a link to /private/var.
func sameDir(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	if errA != nil || errB != nil {
		return a == b
	}
	return ra == rb
}
