// Package api serves the page, its JSON documents and the routes that act,
// on loopback. Every request passes the guard first (core/internal/guard):
// the Host must be the printed address, every /api/ request but the start-code
// exchange needs the credential, and a request that changes something needs
// the page's exact Origin. Every answer carries the security headers. niwa's
// session list is read by package watch, one listing at a time: requests that
// need a new one share it, a request that only looks a task up takes the last
// one while it's at most RecentList old, and a message, a removal, an answer to
// a request or a presence word goes ahead on what's known of its session,
// however old.
package api

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/conversation"
	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/spelling"
	"github.com/tsukumogami/bunki/core/internal/steps"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/core/internal/waits"
	"github.com/tsukumogami/bunki/core/internal/watch"
)

// ConversationSlots is how many conversation reads may be in flight at once,
// those of requests and those of the watch loop, closing messages included,
// taken together. A conversation request that finds every slot taken gets 503 at
// once instead of queueing, though no other request may be in flight; the loop
// waits for one, and gives a slot back when its read takes 10 seconds. A request
// gives its slot back before its answer is written, so more answers than this can
// be on their way out at once. The task
// list has no slots: at most one read of it,
// and so one niwa run, is in flight at a time, and a request that needs the
// list while a read is in flight waits for that read's result, or for the next
// one's when that read is thrown away (package watch).
const ConversationSlots = 2

// Body limits, in bytes.
const (
	maxExchangeBody = 1 << 10
	maxMessageBody  = niwarun.MaxPrompt + 1<<10
)

// UnreadableSentence is what the page shows when niwa's answer to an action
// couldn't be read, so bunki can't tell whether niwa acted.
const UnreadableSentence = "bunki couldn't read niwa's answer. Check the session list before trying again."

// ConversationSource reads a window of one task's conversation, and the text of one
// of its calls, with where the call is now. transcript.Source is the real one.
type ConversationSource interface {
	conversation.Source
	CallText(ctx context.Context, t tasks.Task, p transcript.CallPlace) (pagedata.CallText, transcript.CallPlace)
}

// Messenger sends a message to a task through niwa, as it is or after
// stopping the task's turn. niwarun.Runner is the real one.
type Messenger interface {
	Retask(ctx context.Context, dir string, target niwarun.Target, prompt niwarun.Prompt) niwarun.Answer
	RetaskInterrupt(ctx context.Context, dir string, target niwarun.Target, prompt niwarun.Prompt) niwarun.Answer
}

// Marker marks each listed task, saying what a Waiting one waits on.
// marks.Marker is the real one. Read leaves out the need tags of a
// question dialog; ReadWithTags reads them too, and only the task list
// asks for it.
type Marker interface {
	Read(ts []tasks.Task) []marks.Mark
	ReadWithTags(ts []tasks.Task) []marks.Mark
}

// Server answers the page's requests for one listening address.
type Server struct {
	guard         *guard.Guard
	messenger     Messenger
	conversations ConversationSource
	agents        AgentReader
	agentSlots    chan struct{}
	listSlots     chan struct{}
	page          fs.FS
	convSlots     chan struct{}

	// callSlot is the one place for reads of a call's text, apart from convSlots so
	// that they never hold a conversation up (calls.go). callLimit is how long a
	// request for one may take, callTextLimit unless a test sets it.
	callSlot  chan struct{}
	callLimit time.Duration

	// life is the context the server runs under, set by HTTPServer. When it
	// ends, every request and every task-list, steps and needs read in flight is
	// cancelled, but for the niwa runs that start a task or send a message,
	// which runs tracks and StopRuns ends. nil means the server never stops
	// the reads. The task-list and lineage reads and the watch loop's koto
	// reads of waits and modes are waited for through WaitReads. The routes'
	// koto reads, and the loop's of needs and steps, which are the same ones,
	// are waited for by their sharedReads, or needContents for what an ask
	// says, through StopRuns. Nothing waits for a background read of a session's
	// agents: it runs no program and writes nothing.
	life context.Context
	// log takes what the server has to say and no page is there to be told.
	// nil says nothing.
	log io.Writer

	// runs tracks the niwa runs that start a task or send a message, and koto's
	// of a person's answer.
	runs runs

	// marker marks the listed tasks; without one, every task is Unknown.
	marker Marker

	// requests holds the permission requests the tasks' hooks handed to
	// bunki-core; without it, sessions niwa runs show no card and no answer
	// applies to them.
	requests Requests

	// hosted holds those of the sessions bunki runs itself; without it,
	// every session's are requests'.
	hosted Hosted

	// manager sends to the sessions bunki runs itself; without it, every
	// message to one is refused.
	manager Manager

	// requestsInTerminal is set when bunki-core couldn't make its plugin or
	// its hook socket, so the task list says requests stay in each task's
	// terminal. It's about the sessions niwa runs: hosted serves its own
	// without the socket.
	requestsInTerminal bool

	// ownUnread is set when bunki couldn't open the sessions it runs itself
	// (SetOwnUnread).
	ownUnread bool

	// stepsKoto reads a task's workflow steps; without it, every steps read
	// is unreadable. stepReads shares each instance folder's read among the
	// requests for it and bounds the reads that start koto at once.
	stepsKoto steps.Lister
	stepReads sharedReads[steps.Answer]

	// stepJoined, when set, is called each time a request joins a steps
	// read in flight. Only tests set it, before any request is served.
	stepJoined func()

	// needsKoto reads a task's tree's open needs through koto; without it,
	// every needs read is unreadable. needReads shares each anchor's read
	// among the requests for it and bounds the reads that start koto at
	// once, apart from stepReads.
	needsKoto needs.Reader
	needReads sharedReads[needs.Answer]

	// contents holds each listed ask's content (contents.go).
	contents *needContents

	// answers gives koto a person's answer to a need; without it, no need can be
	// answered from the page. answering holds the identities of the needs a press
	// runs for, and answerLooks bounds the looks that start koto at once
	// (answer.go).
	answers     Answerer
	answerMu    sync.Mutex
	answering   map[string]bool
	answerLooks chan struct{}

	// needJoined, when set, is called each time a request joins a needs
	// read in flight. Only tests set it, before any request is served.
	needJoined func()

	// waitsKoto reads a stopped session's wait through koto; without it,
	// every wait read is unreadable. waitReads shares each harness
	// session's read among the requests for it and bounds the reads that
	// start koto at once, apart from stepReads and needReads.
	waitsKoto waits.Reader
	waitReads sharedReads[waits.Answer]

	// waitJoined, when set, is called each time a request joins a wait
	// read in flight. Only tests set it, before any request is served.
	waitJoined func()

	// raisers is the raiser-name map (raisers.go): the raiser names each
	// top's ok needs reads returned, which alone the raiser route may read
	// by name. Its reads share waitReads, slots and all, with the harness
	// wait reads.
	raisers *raiserNames

	// modesKoto reads whether a stopped session is interactive through
	// koto; without it, every mode read is unreadable. modeReads shares
	// each harness session's read among the requests for it and bounds the
	// reads that start koto at once, apart from every other read.
	modesKoto waits.ModeReader
	modeReads sharedReads[pagedata.ModeDoc]

	// modeJoined, when set, is called each time a request joins a mode
	// read in flight. Only tests set it, before any request is served.
	modeJoined func()

	// held keeps the messages held for a turn's end; without it, a busy
	// task's answer is a refusal and nothing can be held.
	held *held.Store

	// starting is how the server starts tasks; dispatching is held while
	// one start runs, so a second is refused rather than queued.
	starting    Starting
	dispatching sync.Mutex

	// setup is what's failing in the person's setup, as the last valid
	// line on standard input said (setup.go); nil until one arrives. Only
	// the workspaces document and a start read it.
	setupMu sync.Mutex
	setup   []SetupItem

	// makes runs the one workspace make at a time; without it, no make is
	// offered.
	makes Maker

	// made is what lastMade answered last, and madeAsking is set while makes
	// is being asked for the next.
	madeMu     sync.Mutex
	made       string
	madeAsking bool

	// parent is the default parent GET /api/makes worked out last, answered
	// again while a run is live (see defaultParent). parentAsks numbers the
	// requests, and parentAsk is the latest one parent has answered. parentMu
	// isn't held while niwa or a folder is waited for.
	parentMu   sync.Mutex
	parent     string
	parentAsks int
	parentAsk  int

	// lookAt looks at a folder on disk; fsread.Stat unless a test sets it.
	lookAt func(path string) (fs.FileInfo, error)

	// gone holds the tasks niwa said can't take messages any more, each
	// with what it said (see noteRefusal). It's kept in memory
	// only, so the data directory holds nothing but the held messages; a
	// restart offers the message box again, and the next send finds out.
	goneMu sync.Mutex
	gone   map[string]goneSession

	// remover removes a session through niwa; without one, every removal
	// answers unreadable and niwa isn't run.
	remover Remover

	// mu guards removing, the ids of the tasks a removal runs for now.
	mu       sync.Mutex
	removing map[string]bool

	// folders settles the spelling of a workspace's folder; without it the
	// page's address and the workspace of a start are taken as they are.
	folders *spelling.Settler

	// watch asks niwa which sessions there are and who started whom, for
	// itself and for every request, and keeps the last answers. It puts what
	// it finds in store, and marks sessions by status; without a Mark there,
	// the store's sessions are all Unknown.
	watch  *watch.Loop
	store  *store.Store
	status watch.Status

	// feeds are the open streams that tell pages of changes (feed.go).
	feeds feeds

	// now is the clock a listing's age is told by; time.Now unless a test
	// sets it.
	now func() time.Time

	// presence takes the page's word on whether the owner is in a task;
	// without it, every word is refused (presence.go).
	presence Presence
}

// New returns a server guarded by g. roots are the workspace roots named with
// --workspace-root, absolute; with none, every workspace niwa lists is shown.
// page holds index.html and the assets/ directory.
func New(g *guard.Guard, roots []string, ts tasks.TaskSource, cs ConversationSource, m Messenger, page fs.FS) *Server {
	s := &Server{
		guard:         g,
		messenger:     m,
		conversations: cs,
		page:          page,
		convSlots:     make(chan struct{}, ConversationSlots),
		callSlot:      make(chan struct{}, 1),
		callLimit:     callTextLimit,
		stepReads:     newSharedReads(StepSlots, steps.Answer{Status: pagedata.StepsUnreadable}),
		needReads:     newNeedReads(),
		contents:      newNeedContents(),
		answering:     map[string]bool{},
		answerLooks:   make(chan struct{}, AnswerLookSlots),
		waitReads:     newSharedReads(WaitSlots, waits.Of(pagedata.WaitUnreadable)),
		raisers:       newRaiserNames(time.Now),
		modeReads:     newSharedReads(ModeSlots, pagedata.ModeDoc{Status: pagedata.ModeUnreadable}),
		lookAt:        fsread.Stat,
		now:           time.Now,
		store:         store.New(),
		feeds:         newFeeds(),
	}
	s.watch = watch.New(watch.Config{
		Roots: roots,
		List: func(ctx context.Context, roots tasks.Roots) tasks.SourceResult {
			return ts.Sessions(ctx, roots)
		},
		Store: s.store,
		// A test may set the server's clock later.
		Now:  func() time.Time { return s.now() },
		Made: s.lastMade,
	})
	s.watch.Talks = &watch.Talks{Slots: s.convSlots, Read: s.readTalk, Lines: s.talkLines, Closing: s.readClosing}
	return s
}

// SetMarks has the server mark each listed task through m.
func (s *Server) SetMarks(m Marker) {
	s.marker = m
}

// SetStatus has the watch loop mark each session as st says, from the records
// it reads itself. The server fills in Own.
func (s *Server) SetStatus(st watch.Status) {
	s.status = st
}

// SetLog has the server write to w what no page is there to be told. Set it before
// the server is shared.
func (s *Server) SetLog(w io.Writer) {
	s.log = w
}

// HTTPServer wraps the handler with the timeouts the core runs with. Every
// request, every task-list and lineage read with the niwa run it holds, and
// every koto read of the watch loop's is cancelled when ctx ends. WaitReads then
// waits for those reads to end, but for the loop's of needs and steps, which
// StopRuns waits for, so a server told to stop leaves no niwa or koto of theirs
// running. A start's dispatch and a send's retask run apart from the request's
// cancellation, so a page that goes away doesn't cut them short; StopRuns gives
// them a grace period when the server stops and then ends them.
// A feed (feed.go) lasts past the limits on reading and writing, until ctx ends.
// Shutdown closes at once every connection that hasn't sent a request, which it
// would otherwise wait on past ShutdownLimit (see unusedConns).
func (s *Server) HTTPServer(ctx context.Context) *http.Server {
	s.life = ctx
	s.watch.SetLife(ctx)
	unused := &unusedConns{}
	srv := &http.Server{
		Handler:           s.Handler(),
		ConnState:         unused.track,
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		// A start waits for niwa's dispatch and a send for its retask, each
		// of which may take its whole limit.
		WriteTimeout:   niwarun.DispatchTimeout + 30*time.Second,
		IdleTimeout:    60 * time.Second,
		MaxHeaderBytes: 32 << 10,
	}
	srv.RegisterOnShutdown(unused.closeAll)
	return srv
}

// Handler is the guarded router.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.index)
	mux.Handle("GET /assets/", s.assets())
	mux.HandleFunc("POST /api/session", s.exchange)
	mux.HandleFunc("GET /api/tasks", s.taskList)
	mux.HandleFunc("GET /api/changes", s.changes)
	mux.HandleFunc("GET /api/lineage", s.lineageDoc)
	mux.HandleFunc("GET /api/tasks/{id}/conversation", s.conversation)
	mux.HandleFunc("GET /api/tasks/{id}/agents", s.taskAgents)
	mux.HandleFunc("GET /api/tasks/{id}/agents/{agent}/conversation", s.agentConversation)
	mux.HandleFunc("GET /api/tasks/{id}/calls/{call}", s.callText)
	mux.HandleFunc("GET /api/tasks/{id}/steps", s.taskSteps)
	mux.HandleFunc("GET /api/tasks/{id}/needs", s.taskNeeds)
	mux.HandleFunc("GET /api/tasks/{id}/needs/{session}/{decision}/answer", s.lookAnswer)
	mux.HandleFunc("POST /api/tasks/{id}/needs/{session}/{decision}/answer", s.pressAnswer)
	mux.HandleFunc("GET /api/tasks/{id}/wait", s.taskWait)
	mux.HandleFunc("GET /api/tasks/{id}/raisers/{name}/wait", s.raiserWait)
	mux.HandleFunc("GET /api/tasks/{id}/mode", s.taskMode)
	mux.HandleFunc("POST /api/tasks/{id}/messages", s.message)
	mux.HandleFunc("POST /api/tasks/{id}/remove", s.remove)
	mux.HandleFunc("DELETE /api/tasks/{id}/held", s.withdraw)
	mux.HandleFunc("POST /api/tasks/{id}/requests/{request}", s.answerRequest)
	mux.HandleFunc("GET /api/workspaces", s.workspaces)
	mux.HandleFunc("GET /api/run-as", s.runAs)
	mux.HandleFunc("POST /api/tasks", s.start)
	mux.HandleFunc("GET /api/makes", s.makesState)
	mux.HandleFunc("POST /api/makes", s.startMake)
	mux.HandleFunc("POST /api/makes/{id}/retry", s.retryMake)
	mux.HandleFunc("DELETE /api/makes/{id}", s.dismissMake)
	mux.HandleFunc("POST /api/presence", s.presenceWord)
	mux.HandleFunc("POST /api/feed", s.openFeed)
	mux.HandleFunc("PUT /api/feed/{feed}/interest", s.feedInterest)
	mux.HandleFunc("POST /api/refresh", s.refresh)
	return s.guarded(mux)
}

// guarded sets the security headers and refuses anything the guard refuses,
// before any route runs. Outside /api/, only GET and HEAD are answered.
func (s *Server) guarded(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		guard.SetHeaders(h)
		api := strings.HasPrefix(r.URL.Path, "/api/")
		if api {
			h.Set("Cache-Control", "no-store")
		}

		kind := guard.Open
		switch {
		case !api:
		case r.URL.Path == "/api/session":
			kind = guard.Exchange
		case r.Method == http.MethodGet || r.Method == http.MethodHead:
			kind = guard.Read
		default:
			kind = guard.Act
		}
		if reason := s.guard.Check(r, kind); reason != "" {
			writeStatus(w, http.StatusForbidden, map[string]string{"reason": reason})
			return
		}
		if !api && r.Method != http.MethodGet && r.Method != http.MethodHead {
			h.Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// exchange spends the start code the page read from the address's fragment
// and answers the credential.
func (s *Server) exchange(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxExchangeBody)).Decode(&body); err != nil {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	credential, ok := s.guard.Exchange(body.Code)
	if !ok {
		writeStatus(w, http.StatusForbidden, map[string]string{"reason": guard.ReasonLinkUsed})
		return
	}
	writeJSON(w, map[string]string{"credential": credential})
}

// Results of an acting request.
const (
	resultDelivered  = "delivered"
	resultHeld       = "held"
	resultRefused    = "refused"
	resultUnreadable = "unreadable"
	resultRemoved    = "removed"
)

// unnamedTool stands in for a declined call's tool when niwa gives no name.
const unnamedTool = "an unnamed tool"

// ActResult is the answer to an acting request. Sentence is bunki's own,
// chosen by Reason; Detail is niwa's explanation, shown as plain text,
// and empty where refusal.Detail leaves it out. A held answer has no
// Sentence, and a Reason, refusal.Waiting, only when the send met a wait. MayHaveArrived is set for
// a refusal that leaves it open whether the message arrived (refusal.Unsure).
// It stays unset on an unreadable answer, which always leaves that open.
// RequestDeclined is set when a delivered message ended the permission
// request bunki held for the task, as declined.
type ActResult struct {
	Result          string             `json:"result"`
	Reason          string             `json:"reason,omitempty"`
	Sentence        string             `json:"sentence,omitempty"`
	Detail          string             `json:"detail,omitempty"`
	Declined        []niwarun.Declined `json:"declined"`
	MayHaveArrived  bool               `json:"may_have_arrived,omitempty"`
	RequestDeclined bool               `json:"request_declined,omitempty"`
}

// Send modes. decline is "Decline and send" for a task marked Waiting: a
// plain retask, which ends the prompt the session is stopped on without
// cutting a running tool. interrupt is "Interrupt and send" for a task
// marked Working.
const (
	modeNow       = "now"
	modeInterrupt = "interrupt"
	modeDecline   = "decline"
	modeHold      = "hold"
)

// message sends the page's text to a listed task through niwa retask, run
// from the task's workspace root, or holds it for the turn's end. niwa's
// answer alone decides whether the message was delivered. A busy answer
// becomes a held message. So does any send but "Decline and send" for a task
// that waits on a person by now, whatever the page last read, since only that
// one may decline a wait bunki-core knows of. Any other interrupt runs retask
// with --interrupt, and every other send runs it without. A delivered message
// ends the session's prompt, so the request bunki held for the task when the
// send began is ended as declined; a refused or unreadable send leaves it held.
func (s *Server) message(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text string `json:"text"`
		Mode string `json:"mode"`
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxMessageBody)).Decode(&body)
	if err != nil || (body.Mode != modeNow && body.Mode != modeInterrupt && body.Mode != modeDecline && body.Mode != modeHold) ||
		(body.Mode == modeHold && s.held == nil) {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	prompt, err := niwarun.NewPrompt(body.Text)
	if err != nil {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request", "detail": err.Error()})
		return
	}

	if id := r.PathValue("id"); s.RunsItself(id) {
		// This comes before niwa's listing and the marks: whatever they say
		// of the session, no message to it may reach niwa.
		s.messageOwn(w, r, id, body.Text, body.Mode)
		return
	}
	task, ok := s.findToAct(w, r)
	if !ok {
		return
	}
	if why := s.KeptFromNiwa(task.Entry.ID, task.Session.SessionID); why != "" {
		writeJSON(w, ActResult{Result: resultRefused, Reason: why, Sentence: refusal.Sentence(why), Declined: []niwarun.Declined{}})
		return
	}
	if s.markOf(task) == pagedata.MarkGone {
		// The session's Claude Code job is gone, so nothing can take the
		// message: it's turned away in every mode, hold included, and niwa
		// isn't asked.
		writeJSON(w, ActResult{Result: resultRefused, Reason: refusal.SessionGone, Sentence: refusal.Sentence(refusal.SessionGone), Declined: []niwarun.Declined{}})
		return
	}
	target, err := niwarun.NewTarget(task.Session.SessionID)
	if err != nil {
		writeJSON(w, ActResult{Result: resultUnreadable, Sentence: UnreadableSentence, Declined: []niwarun.Declined{}})
		return
	}

	if body.Mode == modeHold {
		s.hold(w, r, heldTask(task), body.Text, nil)
		return
	}
	// Once niwa has the message, it finishes whether or not the page waits,
	// unless bunki-core stops first (see StopRuns).
	ctx, done, ok := s.runs.begin()
	if !ok {
		// bunki-core is stopping, so niwa isn't asked. The message waits
		// for the next start instead, when there's somewhere to keep it.
		if s.held != nil {
			s.hold(w, r, heldTask(task), body.Text, nil)
			return
		}
		writeJSON(w, ActResult{Result: resultUnreadable, Sentence: UnreadableSentence, Declined: []niwarun.Declined{}})
		return
	}
	release, ok := s.reserve(w, r, task.Entry.ID, body.Text)
	if !ok {
		done()
		return
	}
	defer release()
	pending := ""
	if s.requests != nil {
		pending = s.requests.Pending(task.Entry.ID)
	}
	if body.Mode != modeDecline && (pending != "" || s.waiting(task)) {
		done()
		s.holdFor(w, r, heldTask(task), body.Text, refusal.Waiting)
		return
	}
	var answer niwarun.Answer
	if body.Mode == modeInterrupt {
		answer = s.messenger.RetaskInterrupt(ctx, task.Session.WorkspaceRoot, target, prompt)
	} else {
		answer = s.messenger.Retask(ctx, task.Session.WorkspaceRoot, target, prompt)
	}
	if answer.Outcome == niwarun.Unreadable && ctx.Err() != nil {
		// bunki-core cut the run short as it stopped, and niwa may or may
		// not have the message. The page may be gone too, so the text is
		// handed back as a held message the page shows after the next
		// start, as a held delivery cut short is.
		s.handBack(heldTask(task), body.Text)
	}
	done()
	if answer.Outcome != niwarun.Refused || refusal.Unsure(answer.Reason) {
		s.watch.Sent()
	}
	if answer.Outcome == niwarun.Refused {
		s.noteRefusal(task.Entry.ID, task.Session.SessionID, answer.Reason)
	}
	if answer.Outcome == niwarun.Refused && answer.Reason == reasonBusy && s.held != nil {
		s.hold(w, r, heldTask(task), body.Text, &answer)
		return
	}
	res := actResult(answer)
	if answer.Outcome == niwarun.Delivered && pending != "" {
		res.RequestDeclined = s.requests.Decline(task.Entry.ID, pending)
	}
	writeJSON(w, res)
}

// waiting reports whether bunki-core marks task Waiting now, so only
// "Decline and send" may go to it, whatever the page last read.
func (s *Server) waiting(task tasks.Task) bool {
	return s.markOf(task) == pagedata.MarkWaiting
}

// markOf reads task's mark now, or "" without a marker or a reading.
func (s *Server) markOf(task tasks.Task) string {
	if s.marker == nil {
		return ""
	}
	read := s.marker.Read([]tasks.Task{task})
	if len(read) != 1 {
		return ""
	}
	return read[0].Mark
}

// noSuchSession is what a request gets that names a session niwa doesn't list.
const noSuchSession = "no session with that id is listed"

// findToAct finds the listed task the request's path names, for a message, a
// removal or an answer to a request. One bunki already knows is found at once,
// so a niwa that doesn't answer holds up none of them; one it doesn't know has
// one fresh listing first, and so has one niwa may have removed. It answers
// itself when it finds none: 404 when the session isn't listed and every
// workspace it may be in was read (watch.WorkspaceUnread), and listUnread's 503
// when the listing or one of those couldn't be, or the request ended first.
// Callers do nothing for the session before this, so on that 503 the page tells
// the person their message wasn't sent.
func (s *Server) findToAct(w http.ResponseWriter, r *http.Request) (tasks.Task, bool) {
	t, found := s.watch.ForAct(r.Context(), r.PathValue("id"))
	switch found {
	case watch.Listed:
		return t, true
	case watch.NotListed:
		http.Error(w, noSuchSession, http.StatusNotFound)
	default:
		listUnread(w)
	}
	return tasks.Task{}, false
}

// listUnread answers a request for a session nobody can say is there or not,
// because the listing it would be in, or a workspace it may be in, wasn't read.
func listUnread(w http.ResponseWriter) {
	writeStatus(w, http.StatusServiceUnavailable, map[string]string{"reason": reasonTasksUnread})
}

// findListed finds the listed task for a request that only reads something of
// it, which the page repeats every few seconds: it looks in lookupRead, so
// it starts no listing while the page's refresh keeps the list recent. It
// also returns every task listed in the same read.
func (s *Server) findListed(w http.ResponseWriter, r *http.Request) (tasks.Task, []tasks.Task, bool) {
	return s.findIn(w, r, s.lookupRead(r.Context()))
}

// findIn finds the listed task the request's path names in read, which is nil
// when the request ended before the listing did. It answers 404 after a failed
// listing too, on purpose: most of its routes use a 503 for "busy, ask again",
// so the page would have a failing niwa list its sessions once more each time.
func (s *Server) findIn(w http.ResponseWriter, r *http.Request, read *watch.Listing) (tasks.Task, []tasks.Task, bool) {
	found, _, _, ok := s.listFrom(read)
	if !ok {
		return tasks.Task{}, nil, false
	}
	id := r.PathValue("id")
	for _, t := range found {
		if t.Entry.ID == id {
			return t, found, true
		}
	}
	http.Error(w, noSuchSession, http.StatusNotFound)
	return tasks.Task{}, nil, false
}

func actResult(a niwarun.Answer) ActResult {
	res := ActResult{Declined: []niwarun.Declined{}}
	for _, d := range a.Declined {
		if d.Tool == "" {
			d.Tool = unnamedTool
		}
		res.Declined = append(res.Declined, d)
	}
	switch a.Outcome {
	case niwarun.Delivered:
		res.Result = resultDelivered
	case niwarun.Refused:
		res.Result = resultRefused
		res.Reason = a.Reason
		res.Sentence = refusal.Sentence(a.Reason)
		res.Detail = refusal.Detail(a.Reason, a.Detail)
		res.MayHaveArrived = refusal.Unsure(a.Reason)
	default:
		res.Result = resultUnreadable
		res.Sentence = UnreadableSentence
	}
	return res
}

// SetFolders gives the server what settles the spelling of a workspace's
// folder, the one niwa's answers go through. Call it before Watch.
func (s *Server) SetFolders(f *spelling.Settler) {
	s.folders, s.watch.Folders = f, f
}

// firstListWait is how long the page waits for niwa's first list of workspaces.
const firstListWait = 5 * time.Second

// index serves the page. An address that names a workspace by another spelling
// than bunki goes by, as a window saved before bunki settled on one does, is
// sent on to the same address with that spelling. The start code, after the
// address's #, never reaches bunki-core, and the browser carries it along.
// Anyone may ask for the page, so the path in the address is only compared with
// what niwa lists: no file is looked at for it, and it leads nowhere else. A
// niwa that's slow to give its first list holds the page up for firstListWait
// and no longer.
func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if root, ok := niwarun.CleanRoot(q.Get("workspace")); ok && s.folders != nil {
		ctx, cancel := context.WithTimeout(r.Context(), firstListWait)
		defer cancel()
		if folder, ok := s.folders.Workspace(ctx, root); ok && folder != root {
			q.Set("workspace", folder)
			// Where a link leads can change, so the browser asks again.
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, "/?"+q.Encode(), http.StatusTemporaryRedirect)
			return
		}
	}
	http.ServeFileFS(w, r, s.page, "index.html")
}

// assets serves files under assets/ and never lists a directory. A font
// file's type is set here, not left to the host's MIME table: Go's own table
// has no entry for .woff2, so the type would otherwise differ from one system
// to the next, and with nosniff the answer has to say what the file is.
func (s *Server) assets() http.Handler {
	files := http.FileServerFS(s.page)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, ".woff2") {
			w.Header().Set("Content-Type", "font/woff2")
		}
		files.ServeHTTP(w, r)
	})
}

// taskList answers the task list, each task with its mark and, for a
// question wait, the need tags in its dialog. Marks are read fresh for
// every request, never shared with another request's read, so a read that
// fails marks that refresh Unknown.
func (s *Server) taskList(w http.ResponseWriter, r *http.Request) {
	// recent=1 takes the list from the recent read, up to RecentList old,
	// when there is one: the page asks so when the change count moved
	// (GET /api/changes), and only the marks, read afresh below, can have
	// changed since. Any other request reads niwa's list, or joins the read
	// in flight.
	read := s.sharedRead
	if r.URL.Query().Get("recent") == "1" {
		read = s.recentRead
	}
	found, list, _, ok := s.listFrom(read(r.Context()))
	if !ok {
		return
	}
	if s.marker != nil {
		read := s.marker.ReadWithTags(found)
		for i := range list.Tasks {
			if i < len(read) {
				list.Tasks[i].Mark = read[i].Mark
				list.Tasks[i].Wait = read[i].Wait
				list.Tasks[i].DialogNeeds = read[i].DialogNeeds
			}
		}
	}
	s.addGone(&list, found)
	s.addHeld(&list)
	list.RequestsInTerminal = s.requestsInTerminal
	list.OwnUnread = s.ownUnread
	writeJSON(w, list)
}

// goneSession is why niwa said a task can't take messages any more, and the
// harness's id for its session then, empty when bunki didn't know it.
type goneSession struct{ reason, session string }

// NoteRefusal records niwa's refusal of a held message to task id.
func (s *Server) NoteRefusal(id, reason string) {
	task, _ := s.watch.Session(id)
	s.noteRefusal(id, task.Session.SessionID, reason)
}

// noteRefusal records niwa's refusal of a message to task id, whose session the
// harness knows by session. A reason saying the task can't take messages any
// more (refusal.Gone) makes the task list show it with can_message false until
// niwa lists it with another session id: a message goes ahead on the last
// listing, so one sent just after a session was resumed elsewhere may have gone
// to the id it had before. Any other reason changes nothing.
func (s *Server) noteRefusal(id, session, reason string) {
	if !refusal.Gone(reason) {
		return
	}
	s.goneMu.Lock()
	defer s.goneMu.Unlock()
	if s.gone == nil {
		s.gone = map[string]goneSession{}
	}
	s.gone[id] = goneSession{reason, session}
}

// addGone marks each listed task niwa said can't take messages. found are the
// list's tasks, in its order.
func (s *Server) addGone(list *pagedata.TaskList, found []tasks.Task) {
	for i, t := range found {
		if reason := s.goneReason(t); reason != "" {
			list.Tasks[i].CanMessage = false
			list.Tasks[i].MessageReason = reason
			list.Tasks[i].MessageSentence = refusal.Sentence(reason)
		}
	}
}

// goneReason is why niwa said listed task t can't take messages any more, or
// "".
func (s *Server) goneReason(t tasks.Task) string {
	s.goneMu.Lock()
	defer s.goneMu.Unlock()
	gone, ok := s.gone[t.Entry.ID]
	if !ok || gone.session != "" && gone.session != t.Session.SessionID {
		return ""
	}
	return gone.reason
}

func (s *Server) conversation(w http.ResponseWriter, r *http.Request) {
	window, ok := conversationWindow(r.URL.Query())
	if !ok {
		http.Error(w, "limit must be 1 to 500, and from or before, not both, a byte offset", http.StatusBadRequest)
		return
	}
	if !take(s.convSlots) {
		busy(w)
		return
	}
	// The slot is for the read. An answer can take as long as its reader likes,
	// so it's given back before one is written.
	free := sync.OnceFunc(func() { release(s.convSlots) })
	defer free()

	read := s.lookupRead(r.Context())
	found, _, _, ok := s.listFrom(read)
	if !ok {
		return
	}
	id := r.PathValue("id")
	for _, t := range found {
		if t.Entry.ID == id {
			h, owned := s.holder(id)
			if s.requests != nil && !owned && window.Mode != pagedata.WindowBefore && drawsQuestions(r.URL.Query()) {
				// The page says so on every read of the conversation on
				// screen, the first one and a session's with no record yet
				// included, and on none of Overview's. A page that can't
				// draw a question must not have one held for it.
				s.requests.Viewed(t.Entry.ID, t.Session.SessionID)
			}
			doc, calls := s.conversations.ConversationWithCalls(r.Context(), t, window)
			s.watch.NoteCalls(t, "", transcript.Places(calls))
			if h != nil {
				// Before the lines: a request that ends in between then
				// shows as its line too, and never as neither.
				doc.Card = h.Card(id)
				doc.Question = h.Question(id)
				doc = conversation.Place(r.Context(), s.conversations, t, doc, calls, s.linesOf(h, owned, id))
			}
			// A task waiting on something bunki holds no card for gets a
			// hand-off notice saying where to answer it. A question keeps
			// it: not every view of the conversation draws the question. A
			// session bunki runs has no terminal to send the person to.
			if doc.Card == nil && !owned && s.marker != nil {
				if read := s.marker.Read([]tasks.Task{t}); len(read) == 1 {
					doc.Notice = marks.NoticeFor(t, read[0], s.handOff())
				}
			}
			free()
			writeJSON(w, doc)
			return
		}
	}
	if s.watch.MayLack(read, id) {
		listUnread(w)
		return
	}
	http.Error(w, noSuchSession, http.StatusNotFound)
}

// linesOf are the lines of task id's ended requests, which h holds. owned says
// that h is Hosted.
func (s *Server) linesOf(h Holder, owned bool, id string) conversation.Lines {
	lines := conversation.Lines{All: h.Lines(id), ByTime: owned}
	if !owned {
		lines.Asked = s.requests.Asked(id)
	}
	return lines
}

// listFrom shapes a listing (sharedRead, recentRead, lookupRead). unread is its
// SourceResult.Unread, for a caller that must tell a list that doesn't hold
// something from a list that wasn't read. ok is false for no listing, which is
// what a request that ended first gets.
func (s *Server) listFrom(read *watch.Listing) (found []tasks.Task, list pagedata.TaskList, unread, ok bool) {
	if read == nil {
		return nil, pagedata.TaskList{}, false, false
	}
	found, list = tasks.Shape(read.Result, read.Roots)
	s.spelled(found)
	return found, list, read.Result.Unread, true
}

// RecentList is how long a finished listing may stand in for a new one.
const RecentList = watch.RecentList

// sharedRead is a new listing, or the one under way unless niwa answered a
// start, a send or a removal since it began. It's nil when ctx ended first;
// the listing goes on for the others waiting on it.
func (s *Server) sharedRead(ctx context.Context) *watch.Listing { return s.watch.List(ctx) }

// recentRead is the listing a needs request and GET /api/tasks?recent=1 use:
// the last one, while it's at most RecentList old and none has failed and niwa
// has answered no removal since, whatever the answer. A needs request otherwise
// waits for a whole niwa listing, seconds on a busy workspace, before koto even
// starts, and the page can read only a few trees a cycle (bunki#178). A start
// or a message doesn't end it: the sessions these two ask about are still
// listed.
func (s *Server) recentRead(ctx context.Context) *watch.Listing { return s.watch.Recent(ctx) }

// lookupRead is the listing a request that looks one task up uses: the one
// under way, else the recent one unless niwa has started a session or taken a
// message since, else a new one. Were it a new one each time, the page's
// lookups would keep niwa listing back to back (bunki#215).
func (s *Server) lookupRead(ctx context.Context) *watch.Listing { return s.watch.Newest(ctx) }

// Watch keeps the store right until ctx ends: it notices what changes about
// the sessions niwa lists and runs niwa only then, or to try again what niwa
// couldn't read. Call it once everything has been set.
func (s *Server) Watch(ctx context.Context) {
	s.watch.HarnessHome = s.starting.HarnessHome
	s.watch.NiwaConfig = s.starting.NiwaConfig
	if s.status.Mark != nil {
		status := s.status
		status.Own = s.own
		s.watch.Status = &status
	}
	s.watch.Run(ctx)
}

// readTalk reads a session's conversation for the watch loop, as the
// conversation route does, without what the entry of the session itself has:
// its card, its question and its notice.
func (s *Server) readTalk(ctx context.Context, t tasks.Task, w pagedata.ConversationWindow) (pagedata.Conversation, []transcript.CallPlace) {
	doc, calls := s.conversations.ConversationWithCalls(ctx, t, w)
	if h, owned := s.holder(t.Entry.ID); h != nil {
		doc = conversation.Place(ctx, s.conversations, t, doc, calls, s.linesOf(h, owned, t.Entry.ID))
	}
	return doc, transcript.Places(calls)
}

// talkLines tells the permission lines readTalk would put in a session's
// conversation from any others.
func (s *Server) talkLines(t tasks.Task) string {
	h, owned := s.holder(t.Entry.ID)
	if h == nil {
		return ""
	}
	// Nothing in them can fail to be written.
	b, _ := json.Marshal(s.linesOf(h, owned, t.Entry.ID))
	return string(b)
}

// readClosing reads how a session's last turn ended, for the watch loop.
func (s *Server) readClosing(t tasks.Task) watch.Ending {
	var end watch.Ending
	// First, so that a turn that ends in between is read again.
	if kind, err := s.status.LastLine(t); err == nil {
		end.Ended = kind.TurnEnded()
	}
	// The smallest window ends as any other does.
	doc, _ := s.conversations.ConversationWithCalls(context.Background(), t, pagedata.ConversationWindow{Limit: 1})
	if n := len(doc.Items); n > 0 && doc.Items[n-1].Kind == pagedata.KindClosing {
		end.Closing = &store.Closing{Time: doc.Items[n-1].Time, Text: doc.Items[n-1].Text}
	}
	return end
}

// lastMade tells one ended workspace make from the next, since each may have
// left another workspace for niwa to list. It's empty when none has ended.
//
// The watch loop asks on every tick, and a make that's ending can hold makes up
// while it writes to disk. So it waits madeWait at most, and until makes has
// answered, the answer is the one before.
func (s *Server) lastMade() string {
	if s.makes == nil {
		return ""
	}
	s.madeMu.Lock()
	asking := s.madeAsking
	s.madeAsking = true
	s.madeMu.Unlock()
	if !asking {
		answered := make(chan struct{})
		go func() {
			defer close(answered)
			made := ""
			if last := s.makes.State().Last; last != nil {
				made = last.ID + " " + last.Result
			}
			s.madeMu.Lock()
			defer s.madeMu.Unlock()
			s.made, s.madeAsking = made, false
		}()
		wait := time.NewTimer(madeWait)
		defer wait.Stop()
		select {
		case <-answered:
		case <-wait.C:
		}
	}
	s.madeMu.Lock()
	defer s.madeMu.Unlock()
	return s.made
}

// madeWait is how long a tick of the watch loop waits for makes to say which
// make ended last.
const madeWait = 100 * time.Millisecond

func take(slots chan struct{}) bool {
	select {
	case slots <- struct{}{}:
		return true
	default:
		return false
	}
}

func release(slots chan struct{}) { <-slots }

func busy(w http.ResponseWriter) {
	http.Error(w, "busy, try again", http.StatusServiceUnavailable)
}

func writeJSON(w http.ResponseWriter, v any) {
	writeStatus(w, http.StatusOK, v)
}

func writeStatus(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// conversationWindow reads the conversation route's query: limit, 1 to
// pagedata.MaxWindow items, and at most one of from and before, each a
// cursor the page got from an earlier answer, a decimal byte offset. It
// returns false for anything else.
func conversationWindow(q url.Values) (pagedata.ConversationWindow, bool) {
	w := pagedata.ConversationWindow{Limit: pagedata.DefaultWindow}
	if v, ok := q["limit"]; ok {
		n, err := strconv.Atoi(v[0])
		if len(v) != 1 || err != nil || n < 1 || n > pagedata.MaxWindow || strconv.Itoa(n) != v[0] {
			return w, false
		}
		w.Limit = n
	}
	from, hasFrom := q["from"]
	before, hasBefore := q["before"]
	switch {
	case hasFrom && hasBefore:
		return w, false
	case hasFrom:
		w.Mode = pagedata.WindowFrom
		at, ok := cursor(from)
		w.At = at
		return w, ok
	case hasBefore:
		w.Mode = pagedata.WindowBefore
		at, ok := cursor(before)
		w.At = at
		return w, ok
	}
	return w, true
}

// drawsQuestions reports whether a conversation read says, with questions=1,
// that the page asking draws a held question. Any other value, or none, as
// pages from before the question's card send, says it doesn't.
func drawsQuestions(q url.Values) bool {
	return q.Get("questions") == "1"
}

// cursor reads one cursor: digits only, with no sign or leading zero, that
// fit an int64.
func cursor(v []string) (int64, bool) {
	if len(v) != 1 || v[0] == "" || len(v[0]) > 19 || (len(v[0]) > 1 && v[0][0] == '0') {
		return 0, false
	}
	for _, c := range v[0] {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	at, err := strconv.ParseInt(v[0], 10, 64)
	return at, err == nil
}
