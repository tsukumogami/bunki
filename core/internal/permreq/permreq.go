// Package permreq holds the permission requests the hooks of bunki's tasks
// hand to bunki-core, one per session, until the person answers one from the
// page, the hook goes away or the standing time runs out.
//
// Each request arrives on its own connection to the hook socket, as one JSON
// line (hookclient.Request). It's matched to a listed task by its session id
// and given an id bunki mints, which the card and every answer carry. A
// request that matches no listed task, or that arrives while its session
// already has one held, is closed unanswered, so it stands in the session.
// An answer is written back down the same connection, and only when its id
// is the task's current request and the connection is still open; nothing
// else in bunki-core answers a request, which readonlycheck holds to.
//
// A request held for the standing time is dropped unanswered, so it stands
// in the session, and the table remembers that session: StoodTooLong
// reports it until LeftWaiting says the session's record left waiting or a
// new request for the session is held. That memory is kept in memory only;
// nothing about a request is written to the data directory.
package permreq

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/hookclient"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// Limits.
const (
	// MaxOpen is how many hook connections may be open at once; one more
	// is closed unanswered.
	MaxOpen = 64
	// RequestWait is how long a connection has to send its request line.
	RequestWait = 5 * time.Second
	// MaxRequest is the longest request line read, its newline included.
	MaxRequest = hookclient.MaxInput + 4<<10
	// StandingTime is how long a request is held before bunki stops
	// holding it and leaves it to the session.
	StandingTime = 45 * time.Minute
	// maxStood bounds how many sessions the table remembers a request
	// stood too long for; past it, the oldest is forgotten, so sessions
	// that leave the listing can't grow the memory.
	maxStood = MaxOpen * 4
	// lookupLimit bounds matching a request to a listed task.
	lookupLimit = 30 * time.Second
	// answerWait bounds writing an answer to the hook.
	answerWait = 2 * time.Second
)

// DenyMessage is what the session is told when the person denies a request.
const DenyMessage = "The person denied this in bunki."

// Lookup finds the listed task whose session is sessionID and returns the
// task's id.
type Lookup func(ctx context.Context, sessionID string) (taskID string, ok bool)

// request is one held request.
type request struct {
	id      string
	session string
	task    string
	tool    string
	text    string
	raised  time.Time
	conn    net.Conn
	timer   *time.Timer
}

// Table is the set of held requests.
type Table struct {
	lookup   Lookup
	standing time.Duration
	slots    chan struct{}

	mu        sync.Mutex
	bySession map[string]*request
	conns     map[net.Conn]struct{}
	closed    bool
	// stood holds the sessions whose request was dropped at the standing
	// time, each with when, until they're forgotten.
	stood map[string]time.Time

	wg sync.WaitGroup
}

// New returns an empty table that matches requests to tasks through lookup
// and holds each request for standing, StandingTime when standing isn't
// positive.
func New(lookup Lookup, standing time.Duration) *Table {
	if standing <= 0 {
		standing = StandingTime
	}
	return &Table{
		lookup:    lookup,
		standing:  standing,
		slots:     make(chan struct{}, MaxOpen),
		bySession: map[string]*request{},
		conns:     map[net.Conn]struct{}{},
		stood:     map[string]time.Time{},
	}
}

// Serve accepts hook connections on ln until ctx ends. Then it closes ln and
// every connection, answering nothing, so each request is left to its
// session, and returns once every connection's handler has ended.
func (t *Table) Serve(ctx context.Context, ln net.Listener) {
	stop := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
		case <-stop:
		}
		_ = ln.Close()
		t.closeAll()
	}()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				break
			}
			// A passing accept error, such as too many open files.
			time.Sleep(50 * time.Millisecond)
			continue
		}
		select {
		case t.slots <- struct{}{}:
		default:
			_ = conn.Close()
			continue
		}
		if !t.track(conn) {
			<-t.slots
			break
		}
		t.wg.Add(1)
		go func() {
			defer t.wg.Done()
			defer func() { <-t.slots }()
			defer t.untrack(conn)
			t.handle(ctx, conn)
		}()
	}
	close(stop)
	t.closeAll()
	t.wg.Wait()
}

// track records an open connection; it closes conn and returns false once
// the table has closed.
func (t *Table) track(conn net.Conn) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		_ = conn.Close()
		return false
	}
	t.conns[conn] = struct{}{}
	return true
}

func (t *Table) untrack(conn net.Conn) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.conns, conn)
	_ = conn.Close()
}

// closeAll closes every connection and drops every request, unanswered,
// and forgets every request that stood too long.
func (t *Table) closeAll() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	for c := range t.conns {
		_ = c.Close()
	}
	for s, r := range t.bySession {
		r.timer.Stop()
		delete(t.bySession, s)
	}
	clear(t.stood)
}

// handle reads one request, holds it while it's the session's only one, and
// waits for the hook to go away.
func (t *Table) handle(ctx context.Context, conn net.Conn) {
	defer func() { _ = recover() }()
	if err := conn.SetReadDeadline(time.Now().Add(RequestWait)); err != nil {
		return
	}
	line, err := bufio.NewReaderSize(io.LimitReader(conn, MaxRequest+1), 64<<10).ReadBytes('\n')
	if err != nil || len(line) > MaxRequest {
		return
	}
	var in hookclient.Request
	if err := json.Unmarshal(line, &in); err != nil || in.V != hookclient.WireVersion || in.SessionID == "" || in.ToolName == "" {
		return
	}
	lookupCtx, cancel := context.WithTimeout(ctx, lookupLimit)
	task, ok := t.lookup(lookupCtx, in.SessionID)
	cancel()
	if !ok {
		return
	}
	id, err := newID()
	if err != nil {
		return
	}
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		return
	}
	r := &request{
		id:      id,
		session: in.SessionID,
		task:    task,
		tool:    in.ToolName,
		text:    cardText(in.ToolName, in.ToolInput),
		raised:  time.Now().UTC(),
		conn:    conn,
	}
	t.mu.Lock()
	if t.closed || t.bySession[in.SessionID] != nil {
		// The harness asks one request at a time, so a second while one is
		// live isn't a real one; the live one keeps its card.
		t.mu.Unlock()
		return
	}
	r.timer = time.AfterFunc(t.standing, func() { t.expire(r) })
	t.bySession[in.SessionID] = r
	// A new request held for the session is what the page shows now, so
	// the one that stood too long is forgotten.
	delete(t.stood, in.SessionID)
	t.mu.Unlock()

	// The hook sends nothing more; a read ends when it closes the
	// connection, or when an answer or shutdown closes it here.
	_, _ = io.Copy(io.Discard, conn)
	t.drop(r)
}

// expire stops holding r at the standing time, when it's still held, and
// closes its connection unanswered, remembering that r's session's request
// stood too long. The hook then prints nothing, so the request stands in
// the session.
func (t *Table) expire(r *request) {
	t.mu.Lock()
	if t.bySession[r.session] == r {
		delete(t.bySession, r.session)
		r.timer.Stop()
		t.remember(r.session)
	}
	t.mu.Unlock()
	_ = r.conn.Close()
}

// remember records that session's request stood too long, forgetting the
// oldest such session when the table already remembers maxStood. Call it
// with t.mu held.
func (t *Table) remember(session string) {
	if t.closed {
		return
	}
	if _, ok := t.stood[session]; !ok && len(t.stood) >= maxStood {
		oldest, first := "", time.Time{}
		for s, at := range t.stood {
			if oldest == "" || at.Before(first) {
				oldest, first = s, at
			}
		}
		delete(t.stood, oldest)
	}
	t.stood[session] = time.Now()
}

// StoodTooLong reports whether the last request bunki held for sessionID
// was dropped at the standing time and is still remembered.
func (t *Table) StoodTooLong(sessionID string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	_, ok := t.stood[sessionID]
	return ok
}

// LeftWaiting forgets that sessionID's request stood too long: its status
// record read a state other than waiting, so the request is no longer
// standing.
func (t *Table) LeftWaiting(sessionID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.stood, sessionID)
}

// drop stops holding r, when it's still held, and closes its connection
// unanswered. Unlike expire it remembers nothing: the hook went away, or
// bunki-core is stopping.
func (t *Table) drop(r *request) {
	t.mu.Lock()
	if t.bySession[r.session] == r {
		delete(t.bySession, r.session)
		r.timer.Stop()
	}
	t.mu.Unlock()
	_ = r.conn.Close()
}

// Card is the request task taskID's session holds, as the page shows it, or
// nil when there's none.
func (t *Table) Card(taskID string) *pagedata.Card {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range t.bySession {
		if r.task == taskID {
			return &pagedata.Card{
				ID:       r.id,
				Tool:     r.tool,
				Text:     r.text,
				RaisedAt: r.raised.Format(time.RFC3339),
			}
		}
	}
	return nil
}

// ApplyAnswer answers request id of task taskID, allowing it or denying it,
// and reports whether the answer reached the hook. It applies nothing when id
// isn't the task's current request or its connection has closed.
// readonlycheck lets only the answer endpoint's handler in core/internal/api
// call it, so no request is answered without a person's click.
func (t *Table) ApplyAnswer(taskID, id string, allow bool) bool {
	t.mu.Lock()
	var r *request
	for _, held := range t.bySession {
		if held.id == id && held.task == taskID {
			r = held
			break
		}
	}
	if r == nil {
		t.mu.Unlock()
		return false
	}
	delete(t.bySession, r.session)
	r.timer.Stop()
	t.mu.Unlock()
	defer r.conn.Close()

	a := hookclient.Answer{V: hookclient.WireVersion, Decision: hookclient.Deny, Message: DenyMessage}
	if allow {
		a = hookclient.Answer{V: hookclient.WireVersion, Decision: hookclient.Allow}
	}
	line, err := json.Marshal(a)
	if err != nil {
		return false
	}
	if err := r.conn.SetWriteDeadline(time.Now().Add(answerWait)); err != nil {
		return false
	}
	_, err = r.conn.Write(append(line, '\n'))
	return err == nil
}

// cardText is what the card shows for a call of tool with input: a Bash
// call's command, and any other call's input as indented JSON.
func cardText(tool string, input json.RawMessage) string {
	if tool == "Bash" {
		var bash struct {
			Command string `json:"command"`
		}
		if err := json.Unmarshal(input, &bash); err == nil && bash.Command != "" {
			return bash.Command
		}
	}
	var out bytes.Buffer
	if err := json.Indent(&out, input, "", "  "); err != nil {
		return string(input)
	}
	return out.String()
}

// newID mints a request id: 128 random bits, in hex.
func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
