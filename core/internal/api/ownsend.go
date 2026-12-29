package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/sessions"
	"github.com/tsukumogami/bunki/core/internal/watch"
)

// Manager sends messages to the sessions bunki runs itself. sessions.Manager is
// the real one, and says what each does.
type Manager interface {
	ByDispatch(id hostlib.DispatchID) (sessions.Session, bool)
	Has(id hostlib.SessionID) bool
	Message(ctx context.Context, id hostlib.SessionID, text string) error
	DeclineAndSend(ctx context.Context, id hostlib.SessionID, text string) (sessions.Sent, error)
	InterruptAndSend(ctx context.Context, id hostlib.SessionID, text string) (sessions.Sent, error)
}

// Sentences about a message to a session bunki runs itself. A refusal's is
// refusal.Sentence's.
const (
	// OwnUnsureSentence is shown when the send failed, for a message sent now
	// and for one handed back.
	OwnUnsureSentence = "bunki can't tell whether your message arrived. Check the conversation before you send it again."
	// OwnDeclinedUnsureSentence is shown when it failed after the session's open
	// requests had been declined.
	OwnDeclinedUnsureSentence = "The request was declined, but bunki can't tell whether your message arrived. Check the conversation before you send it again."
	// OwnDeclinedBehindSentence and OwnBehindSentence are shown when the message
	// waits in the session's process for a turn that hasn't stopped.
	OwnDeclinedBehindSentence = "The request was declined, but the turn hasn't stopped yet. Your message comes after it."
	OwnBehindSentence         = "The turn hasn't stopped yet. Your message comes after it."
)

// SetManager has the server send messages to the sessions Hosted owns through m.
// Set it before the server is shared.
func (s *Server) SetManager(m Manager) {
	s.manager = m
}

// inTime is what do returns, or false once ctx ends. The manager's calls take no
// notice of a ctx, and one can wait as long as the session's process or its log
// does: do then goes on by itself.
func inTime[T any](ctx context.Context, do func() T) (T, bool) {
	got := make(chan T, 1)
	go func() { got <- do() }()
	select {
	case v := <-got:
		return v, true
	case <-ctx.Done():
		var none T
		return none, false
	}
}

// ownSession is session id as the manager has it, and why it can't take a message,
// or "". It's false once ctx ends. It looks up that session alone, never the
// manager's list, which waits for every session.
func (s *Server) ownSession(ctx context.Context, id string) (own sessions.Session, refused string, ok bool) {
	if s.manager == nil {
		return sessions.Session{}, refusal.OwnSession, true
	}
	type look struct {
		own   sessions.Session
		known bool
	}
	l, ok := inTime(ctx, func() look {
		own, known := s.manager.ByDispatch(hostlib.DispatchID(id))
		return look{own, known}
	})
	switch {
	case !ok:
	case !l.known:
		refused = refusal.OwnSession
	case l.own.State == sessions.Running:
	case l.own.State == sessions.Stopped:
		refused = refusal.OwnStopped
	case l.own.State == sessions.Finished:
		refused = refusal.OwnFinished
	default:
		refused = refusal.OwnRemoved
	}
	return l.own, refused, ok
}

// lookLate is how long a message is given to find its session once its request's
// context has ended. It fits inside ShutdownLimit.
const lookLate = time.Second

// lookUp is ownSession for a message that r brings. A stop of bunki-core ends r's
// context as a page that goes away does, and neither may lose the text. So the look
// has lookLate of its own then, and is false only once that's over too, as when the
// session's log can't be written just now.
func (s *Server) lookUp(r *http.Request, id string) (own sessions.Session, refused string, ok bool) {
	if own, refused, ok = s.ownSession(r.Context(), id); ok {
		return own, refused, true
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), lookLate)
	defer cancel()
	return s.ownSession(ctx, id)
}

// stopping reports whether bunki-core has been told to stop, which is a moment before
// StopRuns is called.
func (s *Server) stopping() bool {
	return s.life != nil && s.life.Err() != nil
}

// unread reports whether the answer to r may reach no page: bunki-core is stopping,
// or the page went away. The first ends r's context too, a moment before StopRuns.
func (s *Server) unread(r *http.Request) bool {
	return s.stopping() || s.runs.isStopping() || r.Context().Err() != nil
}

// stoppedByQuit reports whether refused may only say that bunki-core is stopping,
// which ends every session's process once the server's context has ended. The text
// then waits for the next start.
func (s *Server) stoppedByQuit(refused string) bool {
	return refused == refusal.OwnStopped && s.stopping()
}

// asksPerson reports whether session id, which bunki runs, has a request or a
// question open.
func (s *Server) asksPerson(id string) bool {
	return s.hosted.Card(id) != nil || s.hosted.Question(id) != nil
}

// ownTask is what the held store keeps of a session bunki runs. The workspace is
// written as niwa's list writes it when that has the session, since the store reads
// back only what's in a workspace niwa lists. With no session given, that's the
// list's too.
func (s *Server) ownTask(id hostlib.DispatchID, session hostlib.SessionID, workspace string) held.Task {
	t := held.Task{ID: string(id), SessionID: string(session), Target: string(session), Workspace: workspace, Name: string(id)}
	if listed, found := s.watch.Session(t.ID); found == watch.Listed {
		t.Workspace, t.Name = listed.Session.WorkspaceRoot, listed.Entry.Name
		if session == "" {
			t.SessionID, t.Target = listed.Session.SessionID, listed.Session.SessionID
		}
	}
	return t
}

// messageOwn sends text to session id, whose process bunki holds itself, or holds
// it for the turn's end. niwa has no part in it. A text that opens with a command
// is refused before anything else, so it's never held, declines nothing and stops no
// turn. What it looks at then, in order:
//
//  1. Whether the session can take a message at all.
//  2. "Send when the turn ends": the text is held.
//  3. A request or a question is open: "Decline and send" declines it, and the text
//     is sent. A message held earlier stays held, and goes after this one's turn.
//     Any other send is held, and declines nothing.
//  4. An interrupt: the turn in flight is stopped, and the text sent.
//  5. The session is working, or this is a plain send and an earlier message is
//     still held: the text is held, joined to that one. Such a send to one of
//     niwa's sessions overtakes the held message instead.
//  6. Otherwise the text is sent.
func (s *Server) messageOwn(w http.ResponseWriter, r *http.Request, id, text, mode string) {
	if opensWithCommand(text) {
		refuseOwn(w, refusal.OwnCommand)
		return
	}
	own, refused, ok := s.lookUp(r, id)
	if !ok {
		// Nobody waits for the answer, so the text is kept, for a later turn or
		// the next start.
		if s.held == nil {
			refuseOwn(w, refusal.OwnSession)
			return
		}
		s.hold(w, r, s.ownTask(hostlib.DispatchID(id), "", ""), text, nil)
		return
	}
	task := s.ownTask(hostlib.DispatchID(id), own.ID, own.Workspace) // the manager may not know it
	if refused != "" {
		s.turnAway(w, r, task, text, refused)
		return
	}
	if mode == modeHold {
		s.hold(w, r, task, text, nil)
		return
	}
	ctx, done, ok := s.runs.begin()
	if !ok {
		// bunki-core is stopping, and the session's process with it.
		if s.held == nil {
			refuseOwn(w, refusal.OwnStopped)
			return
		}
		s.hold(w, r, task, text, nil)
		return
	}
	defer done()
	release, ok := s.reserve(w, r, id, text)
	if !ok {
		return
	}
	defer release()

	var send func(context.Context, hostlib.SessionID, string) (sessions.Sent, error)
	switch asks := s.asksPerson(id); {
	case asks && mode != modeDecline:
		s.holdFor(w, r, task, text, refusal.Waiting)
		return
	case asks:
		send = s.manager.DeclineAndSend
	case mode == modeInterrupt:
		send = s.manager.InterruptAndSend
	case own.Working || mode == modeNow && s.isHolding(id):
		s.holdFor(w, r, task, text, reasonBusy)
		return
	default:
		send = s.plain
	}
	sent, err, ok := s.tellOwn(ctx, own.ID, text, send)
	var no *hostlib.Refusal
	switch {
	case err == nil && ok:
		writeJSON(w, ownDelivered(sent))
	case errors.As(err, &no) && passes(no.Reason):
		s.holdFor(w, r, task, text, reasonBusy)
	case errors.As(err, &no):
		s.turnAway(w, r, task, text, ownRefusal(no.Reason))
	default:
		if s.unread(r) {
			s.handBack(task, text)
		}
		writeJSON(w, ownUnsure(err))
	}
}

// ownDelivered is the answer to a send the session's process took.
func ownDelivered(sent sessions.Sent) ActResult {
	res := ActResult{Result: resultDelivered, RequestDeclined: sent.Declined, Declined: []niwarun.Declined{}}
	if sent.Behind {
		res.Sentence = OwnBehindSentence
		if sent.Declined {
			res.Sentence = OwnDeclinedBehindSentence
		}
	}
	return res
}

// ownUnsure is the answer to a send that failed with err, so that its text may have
// arrived.
func ownUnsure(err error) ActResult {
	res := ActResult{Result: resultUnreadable, Sentence: OwnUnsureSentence, Declined: []niwarun.Declined{}}
	if errors.Is(err, sessions.ErrDeclinedNotSent) {
		res.Sentence, res.RequestDeclined = OwnDeclinedUnsureSentence, true
	}
	return res
}

// turnAway refuses text, a message to t, whose session can't take one for reason.
// The page keeps the text of a message it's told was refused. Where it may not be
// told, bunki keeps it: held when only bunki-core's stop ended the session's process,
// and otherwise handed back with reason.
func (s *Server) turnAway(w http.ResponseWriter, r *http.Request, t held.Task, text, reason string) {
	if s.held != nil && s.stoppedByQuit(reason) {
		s.hold(w, r, t, text, nil)
		return
	}
	if s.held != nil && s.unread(r) {
		if err := s.held.HandBackRefused(t, text, reason); err != nil {
			s.logLost(t.ID, err)
		}
	}
	refuseOwn(w, reason)
}

// opensWithCommand reports whether text is one niwa retask refuses for its first
// word, by the same rule as checkRetaskPrompt in niwa 0.73.0. In a session of
// bunki's own Claude Code would run the command, and a /clear gives the session an
// id bunki doesn't know.
func opensWithCommand(text string) bool {
	words := strings.Fields(text)
	return len(words) > 0 && (words[0] == "/compact" || words[0] == "/clear")
}

// plain is the manager's Message, in the shape of its other two sends.
func (s *Server) plain(ctx context.Context, id hostlib.SessionID, text string) (sessions.Sent, error) {
	return sessions.Sent{}, s.manager.Message(ctx, id, text)
}

// tellOwn runs send, or returns false once ctx ends, when text may still arrive.
func (s *Server) tellOwn(ctx context.Context, id hostlib.SessionID, text string,
	send func(context.Context, hostlib.SessionID, string) (sessions.Sent, error)) (sessions.Sent, error, bool) {
	type result struct {
		sent sessions.Sent
		err  error
	}
	got, ok := inTime(ctx, func() result {
		sent, err := send(ctx, id, text)
		return result{sent, err}
	})
	return got.sent, got.err, ok
}

// isHolding reports whether a message for task id waits for a turn's end, or is
// being sent.
func (s *Server) isHolding(id string) bool {
	if s.held == nil {
		return false
	}
	state := s.held.Both()[id].Held.State
	return state == pagedata.HeldWaiting || state == pagedata.HeldSending
}

func refuseOwn(w http.ResponseWriter, reason string) {
	writeJSON(w, ActResult{Result: resultRefused, Reason: reason, Sentence: refusal.Sentence(reason), Declined: []niwarun.Declined{}})
}

// passes reports whether a refusal of the manager's passes by itself: its session's
// process is still starting, or bunki is quitting and the message is for the next
// start to deal with.
func passes(reason hostlib.Reason) bool {
	return reason == sessions.ReasonStarting || reason == sessions.ReasonQuitting
}

// ownRefusal is bunki's reason word for a refusal of the manager's.
func ownRefusal(reason hostlib.Reason) string {
	switch reason {
	case sessions.ReasonNotRunning:
		return refusal.OwnStopped
	case sessions.ReasonFinished:
		return refusal.OwnFinished
	case sessions.ReasonRemoved:
		return refusal.OwnRemoved
	}
	return refusal.OwnSession
}

// OwnReady says whether a held message may go to session id, which bunki runs: its
// turn has ended and it asks nothing. refused is why it can't take one at all.
func (s *Server) OwnReady(ctx context.Context, id string) (ready bool, refused string) {
	own, refused, ok := s.ownSession(ctx, id)
	if s.stoppedByQuit(refused) {
		return false, ""
	}
	return ok && refused == "" && !own.Working && !s.asksPerson(id), refused
}

// SendOwn sends a held message to session id, which bunki runs. Any failure but a
// refusal leaves it open whether text arrived, and is unreadable.
func (s *Server) SendOwn(ctx context.Context, id, text string) niwarun.Answer {
	own, refused, ok := s.ownSession(ctx, id)
	if !ok || s.stoppedByQuit(refused) {
		return niwarun.Answer{Outcome: niwarun.Refused, Reason: reasonBusy}
	}
	if refused != "" {
		return niwarun.Answer{Outcome: niwarun.Refused, Reason: refused}
	}
	_, err, ok := s.tellOwn(ctx, own.ID, text, s.plain)
	return ownAnswer(err, ok)
}

// ownAnswer is what the held store is told of a send to a session bunki runs, which
// ended with err, or hadn't when its time was over and ok is false.
func ownAnswer(err error, ok bool) niwarun.Answer {
	var no *hostlib.Refusal
	switch {
	case !ok:
		return niwarun.Answer{Outcome: niwarun.Unreadable}
	case err == nil:
		return niwarun.Answer{Outcome: niwarun.Delivered}
	case errors.As(err, &no) && passes(no.Reason):
		return niwarun.Answer{Outcome: niwarun.Refused, Reason: reasonBusy}
	case errors.As(err, &no):
		return niwarun.Answer{Outcome: niwarun.Refused, Reason: ownRefusal(no.Reason)}
	}
	return niwarun.Answer{Outcome: niwarun.Unreadable}
}

// HandBackUnsent is sessions.Config's Unsent: it keeps what a session's process
// ended without getting as a message handed back. It asks the manager nothing,
// which waits for it.
func (s *Server) HandBackUnsent(u sessions.Unsent) error {
	if s.held == nil {
		return errors.New("bunki keeps no messages")
	}
	return s.held.HandBackNotGot(s.ownTask(u.DispatchID, u.ID, u.Workspace), u.Texts, u.Unsure)
}
