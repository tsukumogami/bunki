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
		return fmt.Errorf("bunki-core answered %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(v)
}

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

// entry is the session as bunki's list shows it now, or nil when the list
// doesn't hold it.
func (h *hand) entry(ctx context.Context) (*pagedata.TaskEntry, error) {
	var list pagedata.TaskList
	if err := h.core.do(ctx, http.MethodGet, "api/tasks", nil, &list); err != nil {
		return nil, err
	}
	for i := range list.Tasks {
		if list.Tasks[i].ID == h.session.task {
			return &list.Tasks[i], nil
		}
	}
	return nil, nil
}

// conversation is the session's conversation as bunki shows it now.
func (h *hand) conversation(ctx context.Context) (pagedata.Conversation, error) {
	var doc pagedata.Conversation
	err := h.task(ctx, http.MethodGet, "/conversation", nil, &doc)
	if err == nil && doc.Status != pagedata.StatusOK {
		err = errors.New("bunki can't read the conversation")
	}
	return doc, err
}

// send posts a message to the session and returns bunki's result word.
func (h *hand) send(ctx context.Context, text, mode string) string {
	var answer struct {
		Result string `json:"result"`
	}
	if err := h.task(ctx, http.MethodPost, "/messages", map[string]string{"text": text, "mode": mode}, &answer); err != nil {
		return ""
	}
	return answer.Result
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
