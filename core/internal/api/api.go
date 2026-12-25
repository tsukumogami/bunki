// Package api serves the page, its JSON documents and the routes that act,
// on loopback. Every request passes the guard first (core/internal/guard):
// the Host must be the printed address, every /api/ request but the start-code
// exchange needs the credential, and a request that changes something needs
// the page's exact Origin. Every answer carries the security headers. Requests
// in flight at the same time share one task-list read, so a request that
// joins a read already running can get a result up to about one niwa run
// old. The task list itself, and a request that acts on a task, start a read
// when none is running; a request that only looks a task up takes the last
// list instead, while it's at most RecentList old, so the page's refresh sets
// how often niwa lists sessions and its other requests add nothing to it.
// That list is all the server keeps once a read is done.
package api

import (
	"context"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/steps"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/core/internal/waits"
)

// ConversationSlots is how many conversation requests may be in flight at
// once. A conversation request that finds every slot taken gets 503 at once
// instead of queueing. The task list has no slots: at most one read of it,
// and so one niwa run, is in flight at a time, and a request that needs the
// list while a read is in flight waits for that read's result.
const ConversationSlots = 2

// Body limits, in bytes.
const (
	maxExchangeBody = 1 << 10
	maxMessageBody  = niwarun.MaxPrompt + 1<<10
)

// UnreadableSentence is what the page shows when niwa's answer to an action
// couldn't be read, so bunki can't tell whether niwa acted.
const UnreadableSentence = "bunki couldn't read niwa's answer. Check the session list before trying again."

// ConversationSource reads a window of one task's conversation, and the
// calls its bursts count. CallsWithLater gives an earlier window's calls again
// with what the record past its end says of them, in the same order, and then
// the calls made since, with no Burst.
type ConversationSource interface {
	ConversationWithCalls(ctx context.Context, t tasks.Task, w pagedata.ConversationWindow) (pagedata.Conversation, []transcript.Call)
	CallsWithLater(ctx context.Context, t tasks.Task, doc pagedata.Conversation, calls []transcript.Call) ([]transcript.Call, error)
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
	roots         []string
	tasks         tasks.TaskSource
	conversations ConversationSource
	page          fs.FS
	convSlots     chan struct{}

	// life is the context the server runs under, set by HTTPServer. When it
	// ends, every request and every task-list, steps and needs read in flight is
	// cancelled, but for the niwa runs that start a task or send a message,
	// which runs tracks and StopRuns ends. nil means the server never stops
	// the reads. The task-list and lineage reads are counted in niwaReads,
	// since nothing else waits for them; the koto reads are waited for by
	// their sharedReads, through StopRuns.
	life context.Context

	// niwaReads counts the task-list and lineage reads in flight, so the
	// shutdown can wait for their cancelled niwa runs to end (WaitReads).
	niwaReads niwaReads

	// runs tracks the niwa runs that start a task or send a message.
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

	// requestsInTerminal is set when bunki-core couldn't make its plugin or
	// its hook socket, so the task list says requests stay in each task's
	// terminal. It's about the sessions niwa runs: hosted serves its own
	// without the socket.
	requestsInTerminal bool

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

	// parent is the default parent GET /api/makes worked out last, answered
	// again while a run is live so the page's poll doesn't run niwa.
	parentMu sync.Mutex
	parent   string

	// gone holds the tasks niwa said can't take messages any more, each
	// with the reason word it gave (see NoteRefusal). It's kept in memory
	// only, so the data directory holds nothing but the held messages; a
	// restart offers the message box again, and the next send finds out.
	goneMu sync.Mutex
	gone   map[string]string

	// remover removes a session through niwa; without one, every removal
	// answers unreadable and niwa isn't run.
	remover Remover

	// mu guards reading, the task-list read in flight or nil when there's
	// none, recent and recentAt, the last task-list read that gave a list
	// and when it finished (see recentRead), stale, whether niwa has started
	// a session or taken a message since that read (see markStale), and
	// removing, the ids of the tasks a removal runs for now.
	mu       sync.Mutex
	reading  *taskRead
	recent   *taskRead
	recentAt time.Time
	stale    bool
	removing map[string]bool

	// now is the clock recentRead ages a read by; time.Now unless a test
	// sets it.
	now func() time.Time

	// joined, when set, is called each time a request joins a read already
	// in flight. Only tests set it, to know a request is waiting.
	joined func()

	// lineageReads reads which session dispatched which, per workspace root
	// (lineage.go).
	lineageReads lineageReads

	// presence takes the page's word on whether the owner is in a task;
	// without it, every word is refused (presence.go).
	presence Presence
}

// taskRead is one shared read of the task list: the roots are checked and the
// source runs once, and every request waiting on the read gets the same
// result. roots and result are set before done is closed and never after.
type taskRead struct {
	done   chan struct{}
	roots  tasks.Roots
	result tasks.SourceResult
}

// New returns a server guarded by g. roots are the workspace roots named with
// --workspace-root, absolute; with none, every workspace niwa lists is shown.
// page holds index.html and the assets/ directory.
func New(g *guard.Guard, roots []string, ts tasks.TaskSource, cs ConversationSource, m Messenger, page fs.FS) *Server {
	return &Server{
		guard:         g,
		messenger:     m,
		roots:         roots,
		tasks:         ts,
		conversations: cs,
		page:          page,
		convSlots:     make(chan struct{}, ConversationSlots),
		stepReads:     newSharedReads(StepSlots, steps.Answer{Status: pagedata.StepsUnreadable}),
		needReads:     newSharedReads(NeedsSlots, needs.Answer{Status: pagedata.NeedsUnreadable}),
		waitReads:     newSharedReads(WaitSlots, waits.Of(pagedata.WaitUnreadable)),
		raisers:       newRaiserNames(time.Now),
		modeReads:     newSharedReads(ModeSlots, pagedata.ModeDoc{Status: pagedata.ModeUnreadable}),
		now:           time.Now,
	}
}

// SetMarks has the server mark each listed task through m.
func (s *Server) SetMarks(m Marker) {
	s.marker = m
}

// HTTPServer wraps the handler with the timeouts the core runs with. Every
// request, and every task-list and lineage read with the niwa run it holds,
// is cancelled when ctx ends; WaitReads then waits for those reads to end,
// so a server told to stop leaves no listing niwa running. A
// start's dispatch and a send's retask run apart from the request's
// cancellation, so a page that goes away doesn't cut them short; StopRuns
// gives them a grace period when the server stops and then ends them.
// Shutdown closes at once every connection that hasn't sent a request,
// which it would otherwise wait on past ShutdownLimit (see unusedConns).
func (s *Server) HTTPServer(ctx context.Context) *http.Server {
	s.life = ctx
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
	mux.HandleFunc("GET /api/tasks/{id}/steps", s.taskSteps)
	mux.HandleFunc("GET /api/tasks/{id}/needs", s.taskNeeds)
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
// chosen by Reason; Detail is niwa's explanation, shown as plain text.
// RequestDeclined is set when a delivered message ended the permission
// request bunki held for the task, as declined.
type ActResult struct {
	Result          string             `json:"result"`
	Reason          string             `json:"reason,omitempty"`
	Sentence        string             `json:"sentence,omitempty"`
	Detail          string             `json:"detail,omitempty"`
	Declined        []niwarun.Declined `json:"declined"`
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
// becomes a held message. Only an interrupt for a task bunki-core doesn't
// mark Waiting runs retask with --interrupt; every other send runs it
// without. A delivered message ends the session's prompt, so the request
// bunki held for the task when the send began is ended as declined; a
// refused or unreadable send leaves it held.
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

	task, ok := s.findTask(w, r)
	if !ok {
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
		s.hold(w, task, body.Text, nil)
		return
	}
	// Once niwa has the message, it finishes whether or not the page waits,
	// unless bunki-core stops first (see StopRuns).
	ctx, done, ok := s.runs.begin()
	if !ok {
		// bunki-core is stopping, so niwa isn't asked. The message waits
		// for the next start instead, when there's somewhere to keep it.
		if s.held != nil {
			s.hold(w, task, body.Text, nil)
			return
		}
		writeJSON(w, ActResult{Result: resultUnreadable, Sentence: UnreadableSentence, Declined: []niwarun.Declined{}})
		return
	}
	release, ok := s.reserve(w, task.Entry.ID, body.Text)
	if !ok {
		done()
		return
	}
	defer release()
	pending := ""
	if s.requests != nil {
		pending = s.requests.Pending(task.Entry.ID)
	}
	var answer niwarun.Answer
	if body.Mode == modeInterrupt && pending == "" && !s.waiting(task) {
		answer = s.messenger.RetaskInterrupt(ctx, task.Session.WorkspaceRoot, target, prompt)
	} else {
		answer = s.messenger.Retask(ctx, task.Session.WorkspaceRoot, target, prompt)
	}
	if answer.Outcome == niwarun.Unreadable && ctx.Err() != nil {
		// bunki-core cut the run short as it stopped, and niwa may or may
		// not have the message. The page may be gone too, so the text is
		// handed back as a held message the page shows after the next
		// start, as a held delivery cut short is.
		s.handBack(task, body.Text)
	}
	done()
	if answer.Outcome != niwarun.Refused {
		s.markStale()
	}
	if answer.Outcome == niwarun.Refused {
		s.NoteRefusal(task.Entry.ID, answer.Reason)
	}
	if answer.Outcome == niwarun.Refused && answer.Reason == reasonBusy && s.held != nil {
		s.hold(w, task, body.Text, &answer)
		return
	}
	res := actResult(answer)
	if answer.Outcome == niwarun.Delivered && pending != "" {
		res.RequestDeclined = s.requests.Decline(task.Entry.ID, pending)
	}
	writeJSON(w, res)
}

// waiting reports whether bunki-core marks task Waiting now, so a send
// to it mustn't interrupt, whatever the page last read.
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

// findTask finds the listed task the request's path names, for a request
// that acts on it: a message, a removal or an answer. It looks in the read in
// flight or a new one, never the recent read, so bunki acts on what niwa
// lists now. It answers 404 itself when there's none, and nothing when the
// request ended first.
func (s *Server) findTask(w http.ResponseWriter, r *http.Request) (tasks.Task, bool) {
	t, _, ok := s.findIn(w, r, s.sharedRead(r.Context()))
	return t, ok
}

// findListed is findTask for a request that only reads something of the
// task, which the page repeats every few seconds: it looks in lookupRead, so
// it starts no listing while the page's refresh keeps the list recent. It
// also returns every task listed in the same read.
func (s *Server) findListed(w http.ResponseWriter, r *http.Request) (tasks.Task, []tasks.Task, bool) {
	return s.findIn(w, r, s.lookupRead(r.Context()))
}

// findIn finds the listed task the request's path names in read, waiting for
// it to finish.
func (s *Server) findIn(w http.ResponseWriter, r *http.Request, read *taskRead) (tasks.Task, []tasks.Task, bool) {
	select {
	case <-read.done:
	case <-r.Context().Done():
		return tasks.Task{}, nil, false
	}
	found, _ := tasks.Shape(read.result, read.roots)
	id := r.PathValue("id")
	for _, t := range found {
		if t.Entry.ID == id {
			return t, found, true
		}
	}
	http.Error(w, "no session with that id is listed", http.StatusNotFound)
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
		res.Detail = a.Detail
	default:
		res.Result = resultUnreadable
		res.Sentence = UnreadableSentence
	}
	return res
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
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
	found, list, _, ok := s.listFrom(r.Context(), read(r.Context()))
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
	s.addGone(&list)
	s.addHeld(&list)
	list.RequestsInTerminal = s.requestsInTerminal
	writeJSON(w, list)
}

// NoteRefusal records niwa's refusal of a message to task id, a direct send
// or a held delivery. A reason saying the task can't take messages any more
// (refusal.Gone) makes the task list show it with can_message false from
// then on; any other reason changes nothing.
func (s *Server) NoteRefusal(id, reason string) {
	if !refusal.Gone(reason) {
		return
	}
	s.goneMu.Lock()
	defer s.goneMu.Unlock()
	if s.gone == nil {
		s.gone = map[string]string{}
	}
	s.gone[id] = reason
}

// addGone marks each listed task niwa said can't take messages.
func (s *Server) addGone(list *pagedata.TaskList) {
	s.goneMu.Lock()
	defer s.goneMu.Unlock()
	for i := range list.Tasks {
		if reason, ok := s.gone[list.Tasks[i].ID]; ok {
			list.Tasks[i].CanMessage = false
			list.Tasks[i].MessageReason = reason
			list.Tasks[i].MessageSentence = refusal.Sentence(reason)
		}
	}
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
	defer release(s.convSlots)

	found, _, _, ok := s.listFrom(r.Context(), s.lookupRead(r.Context()))
	if !ok {
		return
	}
	id := r.PathValue("id")
	for _, t := range found {
		if t.Entry.ID == id {
			h, owned := s.holder(id)
			if s.requests != nil && !owned && window.Mode == pagedata.WindowFrom && drawsQuestions(r.URL.Query()) {
				// Only the conversation on screen is read on from a window
				// the page holds; the home view reads the latest one. A page
				// that can't draw a question must not have one held for it.
				s.requests.Viewed(t.Entry.ID, t.Session.SessionID)
			}
			doc, calls := s.conversations.ConversationWithCalls(r.Context(), t, window)
			if h != nil {
				doc.Card = h.Card(id)
				doc.Question = h.Question(id)
				if doc.Status == pagedata.StatusOK {
					all := h.Lines(id)
					lines := linesWithin(all, doc.StartTime, doc.EndTime)
					if owned {
						// Hosted doesn't say what its lines' requests
						// asked, so they go in by time alone. Its times are
						// to the millisecond for that: in whole seconds, a
						// line would come before a call of the same second.
						doc.Items = mergeLines(doc.Items, lines)
					} else {
						asked := s.requests.Asked(id)
						// Before Items gets its lines, which this list places again.
						doc.ItemsWithLines = s.withLaterLines(r.Context(), t, doc, lines, all, calls, asked)
						doc.Items = placeLines(doc.Items, lines, calls, asked)
					}
				}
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
			writeJSON(w, doc)
			return
		}
	}
	http.Error(w, "no session with that id is listed", http.StatusNotFound)
}

// withLaterLines is placeLater for doc, a window read with calls, whose own
// lines are lines, out of all the task's. It's nil for a window that runs to
// the record's end, and when the record past the window can't be read: the page
// then keeps the line it has.
func (s *Server) withLaterLines(ctx context.Context, t tasks.Task, doc pagedata.Conversation, lines, all []pagedata.Item, calls []transcript.Call, asked map[string]permreq.Asked) []pagedata.Item {
	if doc.EndTime == "" {
		return nil
	}
	later := linesWithin(all, doc.EndTime, "")
	if len(later) == 0 {
		return nil
	}
	withLater, err := s.conversations.CallsWithLater(ctx, t, doc, calls)
	if err != nil {
		return nil
	}
	return placeLater(doc.Items, lines, later, calls, withLater, asked)
}

// listFrom waits for read's result and shapes it. read is the shared read
// (sharedRead), the recent one (recentRead) or whichever a lookup takes
// (lookupRead). Roots are checked on every read, so a root created or removed
// after start counts from the next one. unread is the read's
// SourceResult.Unread, for a caller that must tell a list that doesn't hold
// something from a list that wasn't read. ok is false when ctx ends first;
// the read goes on for the others waiting on it.
func (s *Server) listFrom(ctx context.Context, read *taskRead) (found []tasks.Task, list pagedata.TaskList, unread, ok bool) {
	select {
	case <-read.done:
	case <-ctx.Done():
		return nil, pagedata.TaskList{}, false, false
	}
	found, list = tasks.Shape(read.result, read.roots)
	return found, list, read.result.Unread, true
}

// sharedRead returns the task-list read in flight, starting one when there's
// none. The read runs apart from the request that starts it, under the
// server's own context (or ctx without its cancellation when there's none),
// so a starter whose client goes away doesn't end the read others wait on;
// niwarun bounds each niwa run, and the server stopping cancels it. Once the read is
// done it's cleared before done is closed, so a request arriving after that
// starts a new read rather than getting an old result. A start, a delivered
// message and a removal detach the read in flight when niwa answers
// (dropReads, markStale), so a request after that answer doesn't join a read
// that started before it.
func (s *Server) sharedRead(ctx context.Context) *taskRead {
	s.mu.Lock()
	if read := s.reading; read != nil {
		s.mu.Unlock()
		if s.joined != nil {
			s.joined()
		}
		return read
	}
	read := &taskRead{done: make(chan struct{})}
	s.reading = read
	s.mu.Unlock()
	ctx = context.WithoutCancel(ctx)
	if s.life != nil {
		ctx = s.life
	}
	s.niwaReads.begin()
	go func() {
		defer s.niwaReads.end()
		defer func() {
			// net/http recovers a panic in a handler, but not in this
			// goroutine, where it would stop the server. Every waiter gets
			// a failed read instead, as a problem on the task list, and
			// the next request starts a new read.
			if recover() != nil {
				read.result = readFailed()
			}
			// dropReads or markStale may have detached this read already
			// and a newer one may be in flight; only this read is cleared.
			// A read that gave a list becomes the recent one, unless it was
			// detached; one that gave none ends the recent one, so no list
			// outlives a failed read.
			s.mu.Lock()
			if s.reading == read {
				s.reading = nil
				if read.result.Unread {
					s.recent = nil
				} else {
					s.recent = read
					s.recentAt = s.now()
					s.stale = false
				}
			} else if read.result.Unread {
				s.recent = nil
			}
			s.mu.Unlock()
			close(read.done)
		}()
		read.roots = tasks.ResolveRoots(s.roots)
		read.result = s.tasks.Sessions(ctx, read.roots)
	}()
	return read
}

// RecentList is how long a finished task-list read may stand in for a new
// one: twice the page's 5-second refresh. While a page is open its own
// refresh replaces the list well before that, so a lookup sees the list the
// page last drew and never starts a listing of its own, even when a refresh
// runs a little late. With no page refreshing, a lookup's list is never older
// than this.
const RecentList = 10 * time.Second

// recentRead is the task-list read a needs request, a permission hook's
// lookup and GET /api/tasks?recent=1 use: the last read that gave a list,
// while it's at most RecentList old and no read has failed and niwa has
// answered no removal since, whatever the answer (dropReads), else the read in
// flight or a new one (sharedRead). A needs request otherwise waits for a
// whole niwa listing, seconds on a busy workspace, before koto even starts,
// and the page can read only a few trees a cycle (bunki#178). A start or a
// message doesn't end the recent read here (markStale): the sessions these
// three ask about are still listed, and a permission request raised just after
// either has to be held and marked without waiting for a listing. The started
// session's own request finds no match and gets a new list (TaskForSession).
func (s *Server) recentRead(ctx context.Context) *taskRead {
	s.mu.Lock()
	read := s.recentLocked()
	s.mu.Unlock()
	if read != nil {
		return read
	}
	return s.sharedRead(ctx)
}

// lookupRead is the task-list read a request that looks one task up uses, and
// bunki-core's own loops: the read in flight, else the recent one unless niwa
// has started a session or taken a message since (markStale), else a new one. It prefers the read
// in flight, which is newer, so what a request made with the page's refresh
// answers is as new as the list beside it. Before
// this, each lookup that came just after a listing ended started another, and
// the page's lookups kept niwa listing back to back (bunki#215).
func (s *Server) lookupRead(ctx context.Context) *taskRead {
	s.mu.Lock()
	var read *taskRead
	if s.reading == nil && !s.stale {
		read = s.recentLocked()
	}
	s.mu.Unlock()
	if read != nil {
		return read
	}
	return s.sharedRead(ctx)
}

// recentLocked is the last read that gave a list while it's at most
// RecentList old, or nil. The caller holds mu.
func (s *Server) recentLocked() *taskRead {
	if s.recent != nil && s.now().Sub(s.recentAt) <= RecentList {
		return s.recent
	}
	return nil
}

// dropReads makes the next request for the task list start a listing of its
// own, once niwa has answered a removal, whatever the answer: the recent read
// is forgotten and the read in flight, which began before niwa answered, is
// detached. That read still answers the requests already waiting on it, and
// sharedRead clears only its own read, so its finishing can't clear a newer
// one.
func (s *Server) dropReads() {
	s.mu.Lock()
	s.reading = nil
	s.recent = nil
	s.mu.Unlock()
}

// markStale is dropReads for a start, and for a message niwa didn't refuse,
// sent from the page or held and delivered later. The started session isn't in
// the last list, and niwa may have restarted a session to deliver a message,
// so the next list request or lookup (lookupRead) starts a listing of its own;
// but neither removes a session, so recentRead goes on using the last list.
func (s *Server) markStale() {
	s.mu.Lock()
	s.reading = nil
	s.stale = true
	s.mu.Unlock()
}

// readFailed is the result of a read whose task source panicked. Like a niwa
// run that fails, it's a task list with no sessions and one problem.
func readFailed() tasks.SourceResult {
	return tasks.SourceResult{
		Mode:     tasks.ModeListing,
		Problems: []tasks.Problem{{Subject: "bunki-core", Error: "reading the session list failed unexpectedly"}},
		Unread:   true,
	}
}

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
