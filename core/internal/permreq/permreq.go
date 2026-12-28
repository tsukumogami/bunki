// Package permreq holds the permission requests the hooks of bunki's tasks
// hand to bunki-core, one per session, until the person answers one from the
// page, the hook goes away or the standing time runs out.
//
// Each request arrives on its own connection to the hook socket, as one JSON
// line (hookclient.Request). It's matched to a listed task by its session id
// and given an id bunki mints, which the card and every answer carry. A
// request that matches no listed task waits for one, LookupLimit at most, and
// is then closed unanswered, so it stands in the session. An answer is
// written back down the same connection, and only when its id is the task's
// current request and the connection is still open; nothing else in
// bunki-core answers a request, which readonlycheck holds to.
//
// The harness doesn't end a hook whose request was answered in the session,
// so the session's status record says when a held request ended there. A
// reading of the record (Observe) counts when it started at least
// ReadingGap after the card was first handed out and after the last
// reading that counted: one reading out of waiting marks the request ended
// in the session, and two in a row with no permission wait close the card
// and its connection unanswered. A reading with a permission wait sets the
// count back to none and clears the mark, inside that gap too, so a card that
// stays on the page can be answered. A reading that shows neither counts
// toward the two but marks nothing ended; one that couldn't tell the session's
// status isn't handed over at all (marks.WhenRead). Readings can be handed over out of
// order, when one read is held up while a later one finishes: one that
// started before the newest taken never counts toward the two, and a
// permission wait that started before the last that counted sets nothing
// back. A second request for a session replaces a held one that a counted
// reading has seen out of waiting, closing the old connection unanswered, even
// when a wait has cleared the mark since: that wait may be the second
// request's own. One arriving before any such reading is closed unanswered, so
// a forged request can't push out a card whose session never left waiting.
//
// A message niwa delivers to a session whose request bunki holds ends the
// session's prompt; Decline then ends the request as declined, closing its
// connection unanswered.
//
// A request that ends leaves a line in its task's conversation: allowed or
// denied from the page, declined by a message, or answered or ended in the
// session when its card closed any other way but the standing time. The lines are kept in memory
// only, per task, and go when bunki-core stops.
//
// An answer is recorded, as its line, only once its write to the hook has
// succeeded. When a write fails, the request stops being held, no line is
// kept, and the table remembers that the answer didn't reach the session. It
// can't tell whether the request still stands there or was answered there
// before the write.
//
// A request held for the standing time is dropped unanswered, so it stands
// in the session, and the table remembers that session too. HandOff gives
// why bunki holds no request for a session it remembers (the standing time,
// or an answer not delivered) until a reading (Observe) started since then
// sees the session's record out of waiting or a new request for the session
// is held. That memory is kept in memory only; nothing about a request is
// written to the data directory.
//
// A session's question (hookclient.QuestionTool) reaches the table the same way
// but is held apart, in asked.go, and only while a page that draws questions has
// the session's conversation open.
//
// All of that is Table, for the sessions niwa runs. Hosted (hosted.go) holds
// the requests of the sessions bunki runs itself, which reach it from
// core/internal/child instead of a hook.
package permreq

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tsukumogami/bunki/core/internal/hookclient"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/shown"
	"github.com/tsukumogami/bunki/core/internal/transcript"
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
	// StandingTime is how long after a request came, its lookup included,
	// bunki stops holding it and leaves it to the session.
	StandingTime = 45 * time.Minute
	// maxStood bounds how many sessions the table remembers a request
	// handed back to; past it, the oldest is forgotten, so sessions that
	// leave the listing can't grow the memory.
	maxStood = MaxOpen * 4
	// LookupLimit is how long after a request came its session is looked for
	// among the listed ones. niwa starts a session before it lists it, so a
	// request can come first. niwa itself gives a start 30 seconds to find the
	// session it started, and takes the start back after that. Past the limit
	// the request is left to the session, where its dialog stood all along.
	// watch.waiterAsks is chosen so that a listing asked for late still ends
	// within it, unless a slow or failed one is in its way.
	LookupLimit = 30 * time.Second
	// answerWait bounds writing an answer to the hook.
	answerWait = 2 * time.Second
	// maxLines bounds the lines kept per task, and maxLineTasks the tasks
	// lines are kept for; past either, the oldest go.
	maxLines     = 200
	maxLineTasks = MaxOpen * 4
	// closeMisses is how many readings in a row with no permission wait
	// close a held request's card. Observe's rule for a late permission wait
	// is exact only while this is two: it compares the wait with the last
	// miss that counted, and with more, a wait that started between two
	// earlier misses would have to take back only the ones before it.
	closeMisses = 2
	// ReadingGap is how far apart the readings that count for a held
	// request must start: the first at least this long after its card was
	// first handed out, each later one at least this long after the last
	// that counted. Every read of the marks is a reading (the task list,
	// the conversation, a send's check for a wait), so two can land
	// milliseconds apart just after the card shows. The harness's status
	// record can trail the hook by a moment, and without the gap two such
	// readings would end a request still waiting in the session and close
	// a card the person could still answer.
	ReadingGap = time.Second
)

// DenyMessage is what the session is told when the person denies a request.
const DenyMessage = "The person denied this in bunki."

// Why a request bunki held was left to its session, as HandOff gives it.
const (
	// HandOffStoodTooLong: held until the standing time ran out.
	HandOffStoodTooLong = pagedata.NoticeStoodTooLong
	// HandOffNotDelivered: the person answered, but the write to the hook
	// failed.
	HandOffNotDelivered = pagedata.NoticeNotDelivered
)

// The outcomes ApplyAnswer and AnswerQuestion give besides applied.
const (
	// AnswerEnded: the request isn't the task's current one any more, or
	// it's marked ended in the session.
	AnswerEnded = "ended"
	// AnswerNotDelivered: the write to the hook failed. The request may
	// still stand in the session, or have been answered there already.
	AnswerNotDelivered = "not_delivered"
	// AnswerNotShown: an allow for a shortened request that doesn't carry
	// the digest of its whole text, so nothing shows the person read it all;
	// the request keeps waiting.
	AnswerNotShown = "not_shown"
	// AnswerNotChosen: what was sent for a question isn't an answer to it; the
	// question keeps waiting.
	AnswerNotChosen = "not_chosen"
	// AnswerNotKnown: the answer counts, and nothing says yet whether it's on
	// its way to the session or came too late. The request's line will. Only
	// Hosted gives it.
	AnswerNotKnown = "not_known"
)

// ShownDigest is the digest an allow for a shortened request carries: the
// SHA-256 of the whole escaped text the page showed, in lowercase hex.
func ShownDigest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// Lookup finds the listed task whose session is sessionID and returns the
// task's id. While there's none it may wait for one, until ctx ends: at
// LookupLimit, when the hook goes away, or when the session asks again.
type Lookup func(ctx context.Context, sessionID string) (taskID string, ok bool)

// request is one held request.
type request struct {
	id      string
	session string
	task    string
	tool    string
	shown   shown.Text
	touches bool
	raised  time.Time
	input   string // transcript.InputDigest of the call's input
	conn    net.Conn
	timer   *time.Timer

	// handed is when Card first handed the request out; readings started
	// before it don't count.
	handed time.Time
	// ended is set when a counted reading saw the session's record out of
	// waiting, and cleared when a permission wait sets misses back. While
	// it's set, an answer is refused.
	ended bool
	// seenOut is set with ended and never cleared, so a new request for the
	// session may replace this one. A wait can't clear it, since the record
	// doesn't say which request waits: it may be the new one, whose hook
	// hasn't reached bunki yet.
	seenOut bool
	// misses counts the readings in a row with no permission wait.
	misses int
	// counted is when the last reading that counted toward an end started;
	// the next counts only ReadingGap after it.
	counted time.Time
	// newest is when the newest reading taken started, counted or not; one
	// that started before it doesn't count toward an end.
	newest time.Time
}

// handOff is why and when a session's request was left to it.
type handOff struct {
	reason string
	at     time.Time
}

// line is one ended request's line in its task's conversation.
type line struct {
	id      string
	tool    string
	text    string
	outcome string
	at      time.Time
	asked   Asked
}

// Asked is what ties a request to the call it was for: when it reached
// bunki, and the transcript.InputDigest of its whole input.
type Asked struct {
	At    time.Time
	Input string
}

// search is the lookup of one request.
type search struct{ cancel context.CancelFunc }

// Table is the set of held requests.
type Table struct {
	lookup   Lookup
	movedOn  func(sessionID string) bool
	standing time.Duration
	// viewedFor, questionTime and lookupLimit are ViewedFor, QuestionTime and
	// LookupLimit, which tests shorten.
	viewedFor, questionTime, lookupLimit time.Duration
	slots                                chan struct{}

	mu        sync.Mutex
	bySession map[string]*request
	// searches holds the lookup of each session's newest request, until that
	// request is over. Once it's held, ending its lookup does nothing.
	searches map[string]*search
	// asked holds the question shown for each session, and views the
	// sessions whose conversation a page has open (asked.go).
	asked  map[string]*asked
	views  map[string]view
	conns  map[net.Conn]struct{}
	closed bool
	// handedOff holds the sessions whose request bunki stopped holding
	// without an answer reaching the session, each with why and when,
	// until they're forgotten.
	handedOff map[string]handOff
	// lines holds each task's lines, oldest first.
	lines map[string][]line
	// dirs are the spellings of bunki's data directory a card's text is
	// checked for.
	dirs []string
	// changes counts the changes to the set of held requests (see Changes).
	changes atomic.Uint64

	wg sync.WaitGroup
}

// New returns an empty table that matches requests to tasks through lookup
// and holds each request until standing after it came, StandingTime when
// standing isn't positive.
func New(lookup Lookup, standing time.Duration) *Table {
	if standing <= 0 {
		standing = StandingTime
	}
	return &Table{
		lookup:       lookup,
		standing:     standing,
		viewedFor:    ViewedFor,
		questionTime: QuestionTime,
		lookupLimit:  LookupLimit,
		slots:        make(chan struct{}, MaxOpen),
		bySession:    map[string]*request{},
		searches:     map[string]*search{},
		asked:        map[string]*asked{},
		views:        map[string]view{},
		conns:        map[net.Conn]struct{}{},
		handedOff:    map[string]handOff{},
		lines:        map[string][]line{},
	}
}

// Changes counts every change to the set of held requests and questions: one
// held, and one that stops being held, however it ends (answered, declined,
// replaced, expired, its hook gone, or closed by readings of the session's
// record). A request's change marks its task Waiting or stops doing so, so the
// page reads the count to know when to read the marks again without waiting
// for its next list refresh. A question's doesn't move the mark, which the
// session's record alone decides. The count only grows while bunki-core runs
// and starts again from zero when it starts.
func (t *Table) Changes() uint64 {
	return t.changes.Load()
}

// SetMovedOn gives the table the way to ask whether a session's status record
// shows it out of its permission wait. Set it before serving.
func (t *Table) SetMovedOn(movedOn func(sessionID string) bool) {
	t.movedOn = movedOn
}

// SetDataDir names bunki's data directory, in each spelling a request might
// use (its absolute path, the path with symlinks resolved, and so on), so a
// card whose text names it is flagged. Set it before serving.
func (t *Table) SetDataDir(spellings ...string) {
	t.dirs = spelled(spellings)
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
// and forgets every request it handed back to its session.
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
	for s, a := range t.asked {
		a.timer.Stop()
		delete(t.asked, s)
	}
	clear(t.views)
	clear(t.handedOff)
	clear(t.lines)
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
	if in.ToolName == hookclient.QuestionTool {
		// Never a permission request: no card. It's held apart, and before
		// the lookup, so one no page has open goes back at once.
		t.holdQuestion(conn, in)
		return
	}
	// Taken before the lookup, which can take a while: the call was still
	// waiting then.
	raised := time.Now().UTC()
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, t.lookupLimit)
	defer cancel()
	// The hook sends nothing more; the read ends when it closes the
	// connection, or when an answer, a reading, a replacement or shutdown
	// closes it here. A lookup under way ends with it.
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		_, _ = io.Copy(io.Discard, conn)
		cancel()
	}()
	defer func() {
		_ = conn.Close()
		<-gone
	}()
	defer t.endSearch(in.SessionID, t.beginSearch(in.SessionID, cancel))
	task, ok := t.lookup(ctx, in.SessionID)
	if !ok || t.answeredMeanwhile(ctx, in.SessionID, raised) {
		return
	}
	id, err := newID()
	if err != nil {
		return
	}
	text, touches := cardFor(in.ToolName, in.ToolInput, t.dirs)
	r := &request{
		id:      id,
		session: in.SessionID,
		task:    task,
		tool:    in.ToolName,
		shown:   text,
		touches: touches,
		raised:  raised,
		input:   transcript.InputDigest(in.ToolInput),
		conn:    conn,
	}
	t.mu.Lock()
	if t.closed || ctx.Err() != nil {
		// The hook went away, the session asked again or the time ran out
		// while this one was looked up.
		t.mu.Unlock()
		return
	}
	old := t.bySession[in.SessionID]
	if old != nil && !old.seenOut {
		// The harness asks one request at a time, and no counted reading has
		// seen the session out of waiting since the held one's card was shown,
		// so this one isn't the session's real next request; the held one
		// keeps its card.
		t.mu.Unlock()
		return
	}
	if old != nil {
		// The held request is taken as answered or ended in the session,
		// its hook lingering; this is the session's next request.
		t.end(old, pagedata.OutcomeEndedInSession)
	}
	// Counted from when the request came, as the hook counts its own, longer
	// time: the lookup may have taken most of LookupLimit.
	r.timer = time.AfterFunc(t.standing-time.Since(raised), func() { t.expire(r) })
	t.bySession[in.SessionID] = r
	t.changes.Add(1)
	// A new request held for the session is what the page shows now, so
	// the one handed back to it is forgotten.
	delete(t.handedOff, in.SessionID)
	t.mu.Unlock()
	if old != nil {
		_ = old.conn.Close()
	}

	<-gone
	t.drop(r)
}

// beginSearch notes that session's newest request is being looked up, and ends
// the lookup of the one before. The harness asks one request at a time, and
// doesn't end the hook of one answered in the terminal, so the one before is
// over. It has no card yet that this could take away.
func (t *Table) beginSearch(session string, cancel context.CancelFunc) *search {
	t.mu.Lock()
	defer t.mu.Unlock()
	if before := t.searches[session]; before != nil {
		before.cancel()
	}
	s := &search{cancel}
	t.searches[session] = s
	return s
}

// endSearch forgets s, a lookup of session's.
func (t *Table) endSearch(session string, s *search) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.searches[session] == s {
		delete(t.searches, session)
	}
}

// answeredMeanwhile says whether session's request, which came at raised, was
// answered in the terminal while it was looked up. The harness doesn't end the
// hook then, so the session's status record has to tell. As for a held request,
// it takes two readings without the wait, ReadingGap apart, and none counts
// sooner than ReadingGap after the request came, since the record can trail the
// hook. After a shorter lookup it's left to the readings that follow the card
// (Observe). Those count only once the card was handed out, so by themselves
// they'd show a card for a request that's over, for a few seconds.
func (t *Table) answeredMeanwhile(ctx context.Context, session string, raised time.Time) bool {
	if t.movedOn == nil || time.Since(raised) < ReadingGap || !t.movedOn(session) {
		return false
	}
	select {
	case <-time.After(ReadingGap):
	case <-ctx.Done():
		// Not known to be answered, but the request is over or out of time,
		// so it gets no card either way.
		return true
	}
	return t.movedOn(session)
}

// end stops holding r, which must be held, and leaves its line with
// outcome. Call it with t.mu held; the caller closes r's connection.
func (t *Table) end(r *request, outcome string) {
	delete(t.bySession, r.session)
	t.changes.Add(1)
	r.timer.Stop()
	t.addLine(r, outcome)
}

// addLine adds r's line to its task's lines, keeping at most maxLines per
// task and lines for at most maxLineTasks tasks. Call it with t.mu held.
func (t *Table) addLine(r *request, outcome string) {
	if t.closed {
		return
	}
	if _, ok := t.lines[r.task]; !ok && len(t.lines) >= maxLineTasks {
		oldest, first := "", time.Time{}
		for task, ls := range t.lines {
			at := ls[len(ls)-1].at
			if oldest == "" || at.Before(first) {
				oldest, first = task, at
			}
		}
		delete(t.lines, oldest)
	}
	ls := append(t.lines[r.task], line{id: r.id, tool: r.tool, text: r.shown.Text, outcome: outcome, at: time.Now().UTC(), asked: Asked{At: r.raised, Input: r.input}})
	if len(ls) > maxLines {
		ls = ls[len(ls)-maxLines:]
	}
	t.lines[r.task] = ls
}

// Lines are the lines of task taskID's ended requests, oldest first, as
// conversation items of kind permission. Their times are cut to the
// millisecond, as the session's record writes its own, since the page shows
// them as they are.
func (t *Table) Lines(taskID string) []pagedata.Item {
	t.mu.Lock()
	defer t.mu.Unlock()
	ls := t.lines[taskID]
	out := make([]pagedata.Item, 0, len(ls))
	for _, l := range ls {
		out = append(out, pagedata.Item{
			ID:      lineID(l),
			Kind:    pagedata.KindPermission,
			Time:    l.at.Truncate(time.Millisecond).Format(time.RFC3339Nano),
			Tool:    l.tool,
			Text:    l.text,
			Outcome: l.outcome,
		})
	}
	return out
}

// Asked says of each of task taskID's lines, by its item's id, what its
// request asked and when.
func (t *Table) Asked(taskID string) map[string]Asked {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := map[string]Asked{}
	for _, l := range t.lines[taskID] {
		out[lineID(l)] = l.asked
	}
	return out
}

// lineID is the id of l's conversation item.
func lineID(l line) string { return "request-" + l.id }

// Observe takes one reading of sessionID's status record, started at at:
// whether it showed a permission wait, and whether it showed the session
// out of waiting (working, idle or not running). A reading that shows
// neither is another wait, or of a session with several records and no
// permission wait among them. A reading out of waiting that started after the session's request was handed back forgets
// why. For a request held for the session, a reading with a permission wait
// sets its misses back to none and clears its ended mark, unless it started
// before the last that counted. Any other reading counts only when it started
// no earlier than the newest taken, and at least ReadingGap after the card was
// first handed out and after the last reading that counted; one that doesn't
// count marks and closes nothing.
// A counted reading out of waiting marks the request ended in the session,
// and the second counted reading in a row without a permission wait closes
// its card and its connection unanswered.
func (t *Table) Observe(sessionID string, at time.Time, permission, out bool) {
	t.mu.Lock()
	if h, ok := t.handedOff[sessionID]; ok && out && at.After(h.at) {
		delete(t.handedOff, sessionID)
	}
	t.observeQuestion(sessionID, at, out)
	r := t.bySession[sessionID]
	if r == nil || r.handed.IsZero() || !at.After(r.handed) {
		t.mu.Unlock()
		return
	}
	late := at.Before(r.newest)
	if !late {
		r.newest = at
	}
	if permission {
		// A late wait still breaks the row when it started after the miss
		// that counted: dropping it would close the card one reading early.
		// The wait is taken as this request's, so its card can be answered
		// again. It may be the session's next request's instead, which
		// replaces this one once its hook connects (seenOut).
		if !at.Before(r.counted) {
			r.ended, r.misses = false, 0
		}
		t.mu.Unlock()
		return
	}
	if late || at.Before(r.handed.Add(ReadingGap)) || (!r.counted.IsZero() && at.Before(r.counted.Add(ReadingGap))) {
		t.mu.Unlock()
		return
	}
	r.counted = at
	if out {
		r.ended, r.seenOut = true, true
	}
	r.misses++
	if r.misses < closeMisses {
		t.mu.Unlock()
		return
	}
	t.end(r, pagedata.OutcomeEndedInSession)
	t.mu.Unlock()
	_ = r.conn.Close()
}

// expire stops holding r at the standing time, when it's still held, and
// closes its connection unanswered, remembering that r's session's request
// stood too long. The hook then prints nothing, so the request stands in
// the session.
func (t *Table) expire(r *request) {
	t.mu.Lock()
	if t.bySession[r.session] == r {
		delete(t.bySession, r.session)
		t.changes.Add(1)
		r.timer.Stop()
		t.remember(r.session, HandOffStoodTooLong)
	}
	t.mu.Unlock()
	_ = r.conn.Close()
}

// remember records that session's request was handed back to it for
// reason, forgetting the oldest such session when the table already
// remembers maxStood. Call it with t.mu held.
func (t *Table) remember(session, reason string) {
	if t.closed {
		return
	}
	if _, ok := t.handedOff[session]; !ok && len(t.handedOff) >= maxStood {
		oldest, first := "", time.Time{}
		for s, h := range t.handedOff {
			if oldest == "" || h.at.Before(first) {
				oldest, first = s, h.at
			}
		}
		delete(t.handedOff, oldest)
	}
	t.handedOff[session] = handOff{reason: reason, at: time.Now()}
}

// HandOff is why the last request bunki held for sessionID was left to the
// session, HandOffStoodTooLong or HandOffNotDelivered, while that's still
// remembered, and "" otherwise.
func (t *Table) HandOff(sessionID string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.handedOff[sessionID].reason
}

// StoodTooLong reports whether the last request bunki held for sessionID
// was dropped at the standing time and is still remembered.
func (t *Table) StoodTooLong(sessionID string) bool {
	return t.HandOff(sessionID) == HandOffStoodTooLong
}

// drop stops holding r, when it's still held, and closes its connection
// unanswered. The hook went away, so the request was answered or ended in
// the session, and r leaves that line; when bunki-core is stopping, nothing
// is kept.
func (t *Table) drop(r *request) {
	t.mu.Lock()
	if t.bySession[r.session] == r {
		t.end(r, pagedata.OutcomeEndedInSession)
	}
	t.mu.Unlock()
	_ = r.conn.Close()
}

// Card is the request task taskID's session holds, as the page shows it, or
// nil when there's none. The first time it hands a request out is when the
// request's card counts as shown: readings of the session's record count
// from then on.
func (t *Table) Card(taskID string) *pagedata.Card {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range t.bySession {
		if r.task == taskID {
			if r.handed.IsZero() {
				r.handed = time.Now()
			}
			return card(r.id, r.tool, r.shown, r.touches, r.raised)
		}
	}
	return nil
}

// Pending is the id of the request held for task taskID, "" when there's
// none. Unlike Card, it doesn't count as handing the card out.
func (t *Table) Pending(taskID string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range t.bySession {
		if r.task == taskID {
			return r.id
		}
	}
	return ""
}

// Decline ends request id of task taskID as declined by a message niwa
// delivered to the session, which ends the session's prompt itself. A
// request still held stops being held and its connection is closed
// unanswered, so its hook prints nothing and exits 0. When the request
// already ended in the session, as it does once niwa's retask ends the
// prompt and the harness ends the hook first, its line says declined
// instead. It reports whether it changed anything; a request id other
// than the task's, or one that ended some other way, is left alone.
func (t *Table) Decline(taskID, id string) bool {
	if id == "" {
		return false
	}
	t.mu.Lock()
	for _, r := range t.bySession {
		if r.id == id && r.task == taskID {
			t.end(r, pagedata.OutcomeDeclined)
			t.mu.Unlock()
			_ = r.conn.Close()
			return true
		}
	}
	defer t.mu.Unlock()
	ls := t.lines[taskID]
	for i := range ls {
		if ls[i].id == id && ls[i].outcome == pagedata.OutcomeEndedInSession {
			ls[i].outcome = pagedata.OutcomeDeclined
			return true
		}
	}
	return false
}

// ApplyAnswer answers request id of task taskID, allowing it or denying it,
// and gives "" when the answer reached the hook, AnswerEnded when id isn't
// the task's current request or it's marked ended in the session,
// AnswerNotShown when it allows a shortened request and shown
// isn't the ShownDigest of the request's whole text, or AnswerNotDelivered
// when the write to the hook failed. A person allows only what they could
// read in full, and the page sends the digest of the text it showed, so a
// page that showed only the shortened text, or a client that never showed
// any, can't allow the request; it keeps waiting, with nothing written and
// no line. A deny needs no digest. The request stops being held before the
// write, so no second answer races it, and its allowed or denied line is
// recorded only once the write has succeeded; a failed write records no
// line, leaves whatever stands in the session as it is and remembers that the
// answer didn't reach it. readonlycheck lets only the answer endpoint's
// handler in core/internal/api call it, so no request is answered without
// a person's click. For a question, a deny closes it, which leaves it in the
// session with nothing sent, and an allow gives AnswerNotChosen.
func (t *Table) ApplyAnswer(taskID, id string, allow bool, shown string) string {
	t.mu.Lock()
	if a := t.askedAs(taskID, id); a != nil {
		defer t.mu.Unlock()
		return t.answerPlainly(a, allow)
	}
	var r *request
	for _, held := range t.bySession {
		if held.id == id && held.task == taskID {
			r = held
			break
		}
	}
	if r == nil || r.ended {
		// A request marked ended isn't answered. The next counted miss or
		// the session's next request closes it, or a permission wait clears
		// the mark.
		t.mu.Unlock()
		return AnswerEnded
	}
	// This check comes before the request is taken out of the table and its
	// timer stopped: a refused allow must leave the request standing, with
	// nothing written to the hook and no line, so the person can show the
	// whole text and answer again.
	if allow && r.shown.Shortened && shown != ShownDigest(r.shown.Full) {
		t.mu.Unlock()
		return AnswerNotShown
	}
	delete(t.bySession, r.session)
	t.changes.Add(1)
	r.timer.Stop()
	t.mu.Unlock()
	defer r.conn.Close()

	outcome := pagedata.OutcomeDenied
	a := hookclient.Answer{V: hookclient.WireVersion, Decision: hookclient.Deny, Message: DenyMessage}
	if allow {
		outcome = pagedata.OutcomeAllowed
		a = hookclient.Answer{V: hookclient.WireVersion, Decision: hookclient.Allow}
	}
	ok := write(r.conn, a)
	t.mu.Lock()
	defer t.mu.Unlock()
	if !ok {
		t.remember(r.session, HandOffNotDelivered)
		return AnswerNotDelivered
	}
	t.addLine(r, outcome)
	return ""
}

// write writes answer a to the hook on conn, within answerWait, and reports
// whether the whole line was written.
func write(conn net.Conn, a hookclient.Answer) bool {
	line, err := json.Marshal(a)
	if err != nil {
		return false
	}
	if err := conn.SetWriteDeadline(time.Now().Add(answerWait)); err != nil {
		return false
	}
	_, err = conn.Write(append(line, '\n'))
	return err == nil
}

// newID mints a request id: 128 random bits, in hex.
func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
