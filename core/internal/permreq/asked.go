package permreq

import (
	"encoding/json"
	"io"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/hookclient"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// The questions of the sessions niwa runs. Table holds one per session, apart
// from its permission requests, and only while a page that draws questions has
// the session's conversation open. In every case but a click that answers it, the hook's
// connection is closed unanswered and the question stands in the session's
// terminal: bunki never denies one.
// docs/designs/current/DESIGN-bunki-terminal-questions.md says why.

// ViewedFor is how long a conversation counts as open after the page last read
// it. The page reads every 5 seconds and may rest longer after a slow list.
const ViewedFor = 15 * time.Second

// QuestionTime is how long a question is held for the page's answer. Then it's
// left to the session, and the page still shows it, marked. It's short because
// a person may be answering from elsewhere, and it isn't measured whether the
// session shows its own dialog for a question while the hook waits, as it does
// for a permission request. Once that's measured, this can be StandingTime.
// hookclient.QuestionTime, the hook's own limit, is longer: change them together.
const QuestionTime = 2 * time.Minute

// view is the last time a page read a session's open conversation.
type view struct {
	task string
	at   time.Time
}

// asked is one question bunki shows for a session.
type asked struct {
	id, session, task string
	questions         []question
	input             json.RawMessage
	raised            time.Time
	timer             *time.Timer
	conn              net.Conn
	// inSession is why the page shows the question but can't answer it, a
	// pagedata.QuestionReasons value, or "" while it can. Its connection is
	// closed once it's set.
	inSession string

	// As in request, but only readings out of waiting count.
	handed, counted, newest time.Time
	ended                   bool
}

// Viewed notes that a page that draws questions read the open conversation of
// task taskID, whose session is sessionID.
func (t *Table) Viewed(taskID, sessionID string) {
	if sessionID == "" {
		return
	}
	now := time.Now()
	t.mu.Lock()
	defer t.mu.Unlock()
	for s, v := range t.views {
		if now.Sub(v.at) >= t.viewedFor {
			delete(t.views, s)
		}
	}
	t.views[sessionID] = view{task: taskID, at: now}
}

// holdQuestion holds the question in brought on conn until it's answered,
// closed, ended in the session or left by the page. It returns at once for one
// no page has open or could show, and for one meant for a record, which the
// page still shows. A question it holds has its hook told so first, and one whose
// hook has gone by then is dropped. The caller closes conn when it returns.
func (t *Table) holdQuestion(conn net.Conn, in hookclient.Request) {
	qs, ok := readQuestions(in.ToolInput)
	if !ok {
		t.mu.Lock()
		t.replaced(in.SessionID)
		t.mu.Unlock()
		return
	}
	id, err := newID()
	if err != nil || conn.SetReadDeadline(time.Time{}) != nil {
		return
	}
	a := &asked{
		id:        id,
		session:   in.SessionID,
		questions: qs,
		input:     in.ToolInput,
		raised:    time.Now(),
		conn:      conn,
	}
	recorded := forRecord(qs)
	if recorded {
		a.inSession = pagedata.QuestionForRecord
	}
	t.mu.Lock()
	t.replaced(a.session)
	v, open := t.views[a.session]
	left := t.viewedFor - time.Since(v.at)
	if t.closed || !open || left <= 0 {
		t.mu.Unlock()
		return
	}
	// Said under the lock, so it goes ahead of any answer. The line is short
	// and the first on its connection, so writing it doesn't wait.
	if !recorded && !write(conn, hookclient.Answer{V: hookclient.WireVersion, Decision: hookclient.Holding}) {
		t.mu.Unlock()
		return
	}
	a.task = v.task
	a.timer = time.AfterFunc(min(left, t.questionTime), func() { t.recheck(a) })
	t.asked[a.session] = a
	t.changes.Add(1)
	t.mu.Unlock()
	if recorded {
		return
	}

	// As for a permission request, the hook sends nothing more.
	_, _ = io.Copy(io.Discard, conn)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.asked[a.session] == a && a.inSession == "" {
		t.letGo(a)
		t.endedLine(a)
	}
}

// replaced lets go of the question shown for sessionID, which has just asked
// another. A session asks one thing at a time, so the old one was most likely
// answered in the session before a reading said so. Nothing says that it was, so
// only a reading that did leaves a line. Call it with t.mu held.
func (t *Table) replaced(sessionID string) {
	if old := t.asked[sessionID]; old != nil {
		t.letGo(old)
		if old.ended {
			t.endedLine(old)
		}
	}
}

// recheck stops showing a once no page has its conversation open, and leaves it
// to its session, still showing, once it has been held for questionTime. It
// looks again when the next of the two could be true.
func (t *Table) recheck(a *asked) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.asked[a.session] != a {
		return
	}
	left := t.viewedFor - time.Since(t.views[a.session].at)
	if left <= 0 {
		t.letGo(a)
		return
	}
	if a.inSession == "" {
		held := t.questionTime - time.Since(a.raised)
		if held > 0 {
			left = min(left, held)
		} else {
			a.inSession = pagedata.QuestionStoodTooLong
			t.changes.Add(1)
			_ = a.conn.Close()
		}
	}
	a.timer.Reset(left)
}

// letGo stops holding a, which must be held, and closes its connection
// unanswered. Call it with t.mu held.
func (t *Table) letGo(a *asked) {
	t.take(a)
	_ = a.conn.Close()
}

// take stops holding a, which must be held. Call it with t.mu held.
func (t *Table) take(a *asked) {
	delete(t.asked, a.session)
	t.changes.Add(1)
	a.timer.Stop()
}

// askedLine adds a's line to its task's lines: what was asked, never what was
// answered. Call it with t.mu held.
func (t *Table) askedLine(a *asked, outcome string) {
	t.addLine(&request{
		id:     a.id,
		task:   a.task,
		tool:   hookclient.QuestionTool,
		shown:  questionsText(a.questions),
		raised: a.raised,
		input:  transcript.InputDigest(a.input),
	}, outcome)
}

// endedLine leaves the line of a question that ended in its session while bunki
// held it. One already left to the session leaves none. Call it with t.mu held.
func (t *Table) endedLine(a *asked) {
	if a.inSession == "" {
		t.askedLine(a, pagedata.OutcomeEndedInSession)
	}
}

// observeQuestion takes one reading of sessionID's status record for the
// question shown for it. Two readings out of waiting end it, counted as
// Observe counts them, so a late one doesn't count. Any other reading starts the
// count again unless it started before the one that counted: what the record says
// while a question waits on its hook isn't documented. If it turns out not to say
// waiting, this closes the question within seconds of its showing. A reading that
// couldn't tell the session's status isn't handed to the table at all
// (marks.WhenRead). Call it with t.mu held.
func (t *Table) observeQuestion(sessionID string, at time.Time, out bool) {
	a := t.asked[sessionID]
	if a == nil || a.handed.IsZero() || !at.After(a.handed) {
		return
	}
	late := at.Before(a.newest)
	if !late {
		a.newest = at
	}
	if !out {
		// As in Observe, a late one still breaks the row when it started
		// after the reading that counted.
		if !at.Before(a.counted) {
			a.ended, a.counted = false, time.Time{}
		}
		return
	}
	if late || at.Before(a.handed.Add(ReadingGap)) || a.ended && at.Before(a.counted.Add(ReadingGap)) {
		return
	}
	if !a.ended {
		a.ended, a.counted = true, at
		return
	}
	t.letGo(a)
	t.endedLine(a)
}

// Question is the question shown for task taskID, as the page gets it, or nil
// when there's none. Readings of the session's record count from the first
// time it's handed out.
func (t *Table) Question(taskID string) *pagedata.Question {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, a := range t.asked {
		if a.task == taskID {
			if a.handed.IsZero() {
				a.handed = time.Now()
			}
			q := shownQuestion(a.id, a.questions, a.raised)
			q.AnswerInSession = a.inSession
			return q
		}
	}
	return nil
}

// PendingQuestion is the id of the question shown for task taskID, "" when
// there's none. Unlike Question, it doesn't count as handing it out.
func (t *Table) PendingQuestion(taskID string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, a := range t.asked {
		if a.task == taskID {
			return a.id
		}
	}
	return ""
}

// askedAs is question id of task taskID, or nil. Call it with t.mu held.
func (t *Table) askedAs(taskID, id string) *asked {
	for _, a := range t.asked {
		if a.id == id && a.task == taskID {
			return a
		}
	}
	return nil
}

// answerPlainly applies an allow or a deny to a question. A deny closes it: it
// leaves the page and stands in the session. An allow holds no answer. Call it
// with t.mu held.
func (t *Table) answerPlainly(a *asked, allow bool) string {
	switch {
	case a.ended:
		return AnswerEnded
	case allow:
		return AnswerNotChosen
	}
	t.letGo(a)
	return ""
}

// AnswerQuestion answers question id of task taskID with the person's picks.
// It gives "" once the answer has been written to the hook; AnswerEnded when
// the question isn't open here any more, or is one the page can't answer;
// AnswerNotChosen when the picks aren't an answer, and the question keeps
// waiting; and AnswerNotDelivered when the write failed. As with ApplyAnswer,
// only the answer endpoint's handler may call it.
func (t *Table) AnswerQuestion(taskID, id string, picks []Pick) string {
	t.mu.Lock()
	a := t.askedAs(taskID, id)
	if a == nil || a.ended || a.inSession != "" {
		t.mu.Unlock()
		return AnswerEnded
	}
	input, ok := child.AnsweredInput(a.input, chosen(a.questions, picks))
	if !ok {
		t.mu.Unlock()
		return AnswerNotChosen
	}
	t.take(a)
	t.mu.Unlock()
	defer a.conn.Close()

	if !write(a.conn, hookclient.Answer{V: hookclient.WireVersion, Decision: hookclient.Allow, UpdatedInput: input}) {
		return AnswerNotDelivered
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.askedLine(a, pagedata.OutcomeAnswered)
	return ""
}

// recordHeader is the header koto gives a decision question to be asked with
// (prompt_header): # and the first eleven hex digits of the question's digest,
// as koto's CLI guide says. A shorter one, #236 say, is an ordinary header.
var recordHeader = regexp.MustCompile(`^#[0-9a-f]{11}$`)

// recordTag starts the tag that names the koto need a question is asked for,
// [need <identity>]. transcript.DialogTags reads the same tag.
const recordTag = "[need "

// forRecord reports whether any of qs is asked for a record that takes only
// the person's own answer. It follows koto's convention for asking a decision
// question: the header or the tag above. It's the only place that decides
// this. It guards against a mistake, not against an agent working around it:
// one that leaves both out can't be told apart.
func forRecord(qs []question) bool {
	for _, q := range qs {
		if recordHeader.MatchString(strings.TrimSpace(q.header)) {
			return true
		}
		texts := []string{q.header, q.text}
		for _, o := range q.options {
			texts = append(texts, o.label, o.description, o.preview)
		}
		for _, s := range texts {
			if strings.Contains(s, recordTag) {
				return true
			}
		}
	}
	return false
}
