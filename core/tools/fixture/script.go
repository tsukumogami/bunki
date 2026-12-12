package fixture

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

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
// through c: it starts a task, sends a message now, holds one while the
// task works and withdraws it, holds another and lets it be delivered once
// the turn ends, then clears the delivered notice as the page does. The
// fixture plays the harness: it marks the session busy after the first
// send and ends the turn after the second hold, writing only the files
// ScriptWrites names. Last it checks the fake niwa ran exactly one
// dispatch and the two retasks the script expects. logf, when set, is told
// each step.
func RunScript(l Layout, c Client, logf func(format string, args ...any)) error {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	ts, err := c.tasks()
	if err != nil {
		return err
	}
	if len(ts) != 1 || ts[0].Name != TaskName {
		return fmt.Errorf("the task list holds %+v, want only %s", ts, TaskName)
	}
	id := ts[0].ID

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
		if len(ts) == 1 && ts[0].Held != nil && ts[0].Held.State == "delivered" && ts[0].Held.Text == ScriptHeld {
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

	return checkScriptCalls(l)
}

// checkScriptCalls reads the fake niwa's log: one dispatch, a retask of
// ScriptNow and one of ScriptHeld, each from the workspace, and no other
// run but the reads.
func checkScriptCalls(l Layout) error {
	f, err := os.Open(l.CallsLog())
	if err != nil {
		return err
	}
	defer f.Close()
	var dispatches int
	var retasked []string
	s := bufio.NewScanner(f)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		var c Call
		if err := json.Unmarshal(s.Bytes(), &c); err != nil {
			return err
		}
		switch {
		case len(c.Args) > 0 && c.Args[0] == "dispatch":
			dispatches++
		case len(c.Args) == 5 && slices.Equal(c.Args[:4], []string{"retask", "--json", "--", SessionID}):
			if !sameDir(c.Dir, l.Workspace) {
				return fmt.Errorf("retask ran in %s, want %s", c.Dir, l.Workspace)
			}
			retasked = append(retasked, c.Args[4])
		case len(c.Args) > 0 && c.Args[0] == "retask":
			retasked = append(retasked, strings.Join(c.Args, " "))
		}
	}
	if err := s.Err(); err != nil {
		return err
	}
	if dispatches != 1 || !slices.Equal(retasked, []string{ScriptNow, ScriptHeld}) {
		return fmt.Errorf("niwa ran %d dispatches and retasks %q, want 1 dispatch and retasks %q", dispatches, retasked, []string{ScriptNow, ScriptHeld})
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
