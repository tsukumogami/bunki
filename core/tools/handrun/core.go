package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// core is this run's own bunki-core, and the credential its page would hold.
type core struct {
	cmd        *exec.Cmd
	stdin      io.Closer
	exited     chan struct{} // closed once it has ended
	base       string        // http://127.0.0.1:<port>/
	credential string
}

// linkForm is the one line bunki-core prints: where it listens and the start
// code.
var linkForm = regexp.MustCompile(`^(http://127\.0\.0\.1:[0-9]+/)#([A-Za-z0-9_-]+)$`)

var errCore = errors.New("this run's bunki-core didn't start")

// startCore starts bunki-core on a free port over this run's data folder. The
// data folder is kept between two starts, as a person's is.
func (h *hand) startCore(ctx context.Context) error {
	for _, c := range coreCommands() {
		h.niwa.journal.add("this run's bunki-core reads with", c)
	}
	cmd := exec.Command(h.coreBin, "--port", "0", "--exit-with-stdin", "--data-dir", h.data, "--workspace-root", h.root)
	cmd.Dir = h.work
	for _, kv := range h.environ {
		// bunki-core never needs the key, and never gets it in an installed
		// bunki.
		if !strings.HasPrefix(kv, callerKey+"=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	ownGroup(cmd)
	// It outlives the steps' context, so it's given none, and a command with
	// no context but a Cancel is refused.
	cmd.Cancel = nil
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return errCore
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return errCore
	}
	if err := cmd.Start(); err != nil {
		return errCore
	}
	c := &core{cmd: cmd, stdin: stdin, exited: make(chan struct{})}
	h.core = c
	line := make(chan string, 1)
	go func() {
		first, _ := bufio.NewReader(stdout).ReadString('\n')
		line <- strings.TrimSpace(first)
		_, _ = io.Copy(io.Discard, stdout)
		_ = cmd.Wait()
		close(c.exited)
	}()
	select {
	case first := <-line:
		m := linkForm.FindStringSubmatch(first)
		if m == nil {
			return errCore
		}
		c.base = m[1]
		var session struct {
			Credential string `json:"credential"`
		}
		if err := c.do(ctx, http.MethodPost, "api/session", map[string]string{"code": m[2]}, &session); err != nil || session.Credential == "" {
			return errCore
		}
		c.credential = session.Credential
		return nil
	case <-time.After(h.lim.coreStart):
		return errCore
	case <-ctx.Done():
		return errCore
	}
}

// stopCore closes bunki-core's input, as the app does when it quits, waits for
// it to end and reports whether it ended cleanly. With none running it reports
// false.
func (h *hand) stopCore() bool {
	c := h.core
	if c == nil {
		return false
	}
	h.core = nil
	_ = c.stdin.Close()
	select {
	case <-c.exited:
		return c.cmd.ProcessState.ExitCode() == 0
	case <-time.After(h.lim.coreStop):
		_ = c.cmd.Process.Kill()
		<-c.exited
		return false
	}
}

// do sends bunki-core one request, as the page does, and reads the answer
// into v.
func (c *core) do(ctx context.Context, method, path string, body, v any) error {
	if c == nil {
		return errCore
	}
	var sent io.Reader = http.NoBody
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		sent = bytes.NewReader(data)
	}
	ctx, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, sent)
	if err != nil {
		return err
	}
	req.Header.Set("Origin", strings.TrimSuffix(c.base, "/"))
	if c.credential != "" {
		req.Header.Set("X-Bunki-Credential", c.credential)
	}
	// No proxy: the address is this machine's own.
	resp, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var why struct {
			Reason string `json:"reason"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&why)
		return &statusError{code: resp.StatusCode, reason: why.Reason}
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(v)
}

// statusError is an answer from bunki-core other than 200, with its reason
// word if it gave one.
type statusError struct {
	code   int
	reason string
}

func (e *statusError) Error() string { return fmt.Sprintf("bunki-core answered %d", e.code) }

// session is the one session this run started. Every route and every niwa
// call that names a session takes the name from here.
type session struct {
	task string // the id bunki lists it under
	id   string // the id niwa stops and removes it by
	path string // its instance
}

// task sends a request about this run's session.
func (h *hand) task(ctx context.Context, method, path string, body, v any) error {
	return h.core.do(ctx, method, "api/tasks/"+url.PathEscape(h.session.task)+path, body, v)
}

// What a step ends with when its last look couldn't read what it looks at.
const (
	listUnread fault = "bunki couldn't read the list of sessions, so what it shows of this one isn't known"
	talkUnread fault = "bunki couldn't read the session's conversation, so what it shows isn't known"
)

// entry is the session as bunki's list shows it now, or nil when the list
// doesn't hold it. A bunki that couldn't read niwa's list still answers, with
// a problem and the sessions left out, so a list with a problem that doesn't
// hold the session counts as unread: an error, and never nil alone.
func (h *hand) entry(ctx context.Context) (*pagedata.TaskEntry, error) {
	var list pagedata.TaskList
	if err := h.core.do(ctx, http.MethodGet, "api/tasks", nil, &list); err != nil {
		h.unread = listUnread
		return nil, err
	}
	for i := range list.Tasks {
		if list.Tasks[i].ID == h.session.task {
			return &list.Tasks[i], nil
		}
	}
	if len(list.Problems) > 0 {
		h.unread = listUnread
		return nil, errors.New("bunki's list of sessions has a problem")
	}
	return nil, nil
}

// conversation is the session's conversation as bunki shows it now. One bunki
// couldn't read is an error, since it would show no request either way.
func (h *hand) conversation(ctx context.Context) (pagedata.Conversation, error) {
	return h.talk(ctx, "/conversation")
}

// whole is conversation with as much of it as bunki shows at once, for what is
// counted over a run: the page's own read is of the last 40 or so items, which
// is less than a run can make. Earlier says that even this left some out.
func (h *hand) whole(ctx context.Context) (pagedata.Conversation, error) {
	return h.talk(ctx, "/conversation?limit="+strconv.Itoa(pagedata.MaxWindow))
}

func (h *hand) talk(ctx context.Context, path string) (pagedata.Conversation, error) {
	var doc pagedata.Conversation
	err := h.task(ctx, http.MethodGet, path, nil, &doc)
	if err == nil && doc.Status != pagedata.StatusOK {
		err = errors.New("bunki can't read the conversation")
	}
	if err != nil && h.unread == "" {
		h.unread = talkUnread
	}
	// Any prompt holds the empty text.
	if at := lastPrompt(doc.Items, ""); err == nil && at >= 0 {
		h.prompt = doc.Items[at].ID
	}
	return doc, err
}

// The ways a message is sent, as bunki's own route takes them, and the results
// it answers with.
const (
	now       = "now"
	interrupt = "interrupt"
	atTurnEnd = "hold"

	delivered = "delivered"
	held      = "held"
	refused   = "refused"
	// declined is no result of bunki's own: see post.
	declined = "declined"
)

// send has bunki-core send the session a message, or hold it for the end of
// the turn, and gives a fault when it didn't. bunki-core runs niwa retask for
// it, so that command is printed first. A message niwa refused ends the run,
// and no other form of it is tried.
func (h *hand) send(ctx context.Context, text, mode string) fault {
	c, want := retaskCommand(h.session.id, text), delivered
	what := "bunki-core is asked to run"
	switch mode {
	case interrupt:
		c = interruptCommand(h.session.id, text)
	case atTurnEnd:
		want = held
		what = "bunki-core is asked to run, once the turn has ended"
	}
	h.niwa.journal.add(what, c)
	h.sent = append(h.sent, text) // before the answer, which may not come
	return h.post(ctx, "/messages", map[string]string{"text": text, "mode": mode}, want)
}

// declineWith leaves text for the session and then has bunki-core send it,
// declining request, as the page does with "Decline and send" under a message
// that waits. bunki-core runs niwa retask for the second alone.
func (h *hand) declineWith(ctx context.Context, request, text string) fault {
	h.sent = append(h.sent, text)
	if f := h.post(ctx, "/messages", map[string]string{"text": text, "mode": atTurnEnd}, held); f != "" {
		return f
	}
	message := ""
	if f := h.until(ctx, h.lim.reply, "bunki doesn't show the message it holds", func() (bool, fault) {
		e, err := h.entry(ctx)
		if err == nil && e != nil && e.Held != nil && e.Held.State == pagedata.HeldWaiting && e.Held.Text == text {
			message = e.Held.ID
		}
		return message != "", ""
	}); f != "" {
		return f
	}
	h.niwa.journal.add("bunki-core is asked to run", retaskCommand(h.session.id, text))
	return h.post(ctx, "/held/"+url.PathEscape(message)+"/send", map[string]string{"mode": "decline", "request": request}, declined)
}

// post has bunki-core act on a message, and gives a fault when the answer isn't
// want. declined is a delivery that also says the request ended as declined.
func (h *hand) post(ctx context.Context, path string, body map[string]string, want string) fault {
	var answer struct {
		Result   string `json:"result"`
		Reason   string `json:"reason"`
		Declined bool   `json:"request_declined"`
	}
	if err := h.task(ctx, http.MethodPost, path, body, &answer); err != nil {
		var status *statusError
		if !errors.As(err, &status) {
			h.unanswered = true
		}
		return notSent
	}
	switch {
	case answer.Result == want, want == declined && answer.Result == delivered && answer.Declined:
		return ""
	case want == declined && answer.Result == delivered:
		return "bunki sent the message but didn't say that the request was declined"
	case want == held: // bunki's own answer: niwa wasn't asked
		return notSent
	case answer.Result == held && answer.Reason != "": // bunki's own answer: the session waits on the person
		return h.refuse(messageRefused, refusal{Reason: answer.Reason})
	case answer.Result == held: // niwa answered that the session is busy, and bunki kept the message
		return h.refuse(messageRefused, refusal{Reason: "busy"})
	case answer.Result == refused:
		return h.refuse(messageRefused, refusal{Reason: answer.Reason})
	}
	return notSent
}

const messageRefused fault = "a message to the session was refused"

// refuse ends the run over a refusal: no step after it is tried.
func (h *hand) refuse(what fault, r refusal) fault {
	h.over = what
	if words := r.reasons(); len(words) > 0 {
		h.say("%s: %s", what, strings.Join(words, ", "))
	}
	return what
}

// answer allows or denies the request a card shows, and reports whether it
// reached the session.
func (h *hand) answer(ctx context.Context, card, word string) bool {
	var answer struct {
		Applied bool `json:"applied"`
	}
	err := h.task(ctx, http.MethodPost, "/requests/"+url.PathEscape(card), map[string]string{"answer": word}, &answer)
	return err == nil && answer.Applied
}

// dataDir is where this run's bunki-core keeps its files: short, since the
// permission hook's socket is in it and a socket's path is limited.
func dataDir(work string) string { return filepath.Join(work, "data") }
