// Package api serves the page and its two JSON documents on loopback. Every
// request passes a guard first: the Host must be the printed address, an API
// request from another site is refused, and only GET and HEAD are answered.
// Requests in flight at the same time share one task-list read, so a request
// that joins a read already running can get a result up to about one niwa
// run old; a request that finds none starts a fresh one. The server keeps no
// data once a read is done.
package api

import (
	"context"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// ContentSecurityPolicy is sent on every response.
const ContentSecurityPolicy = "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

// ConversationSlots is how many conversation requests may be in flight at
// once. A conversation request that finds every slot taken gets 503 at once
// instead of queueing. The task list has no slots: at most one read of it,
// and so one niwa run, is in flight at a time, and a request that needs the
// list while a read is in flight waits for that read's result.
const ConversationSlots = 2

// ConversationSource reads one task's conversation.
type ConversationSource interface {
	Conversation(ctx context.Context, t tasks.Task) pagedata.Conversation
}

// Server answers the page's requests for one listening address.
type Server struct {
	addr          string
	origin        string
	roots         []string
	tasks         tasks.TaskSource
	conversations ConversationSource
	page          fs.FS
	convSlots     chan struct{}

	// life is the context the server runs under, set by HTTPServer. When it
	// ends, every request and every task-list read in flight is cancelled.
	// nil means the server never stops them.
	life context.Context

	// mu guards reading, the task-list read in flight or nil when there's
	// none.
	mu      sync.Mutex
	reading *taskRead

	// joined, when set, is called each time a request joins a read already
	// in flight. Only tests set it, to know a request is waiting.
	joined func()
}

// taskRead is one shared read of the task list: the roots are checked and the
// source runs once, and every request waiting on the read gets the same
// result. roots and result are set before done is closed and never after.
type taskRead struct {
	done   chan struct{}
	roots  tasks.Roots
	result tasks.SourceResult
}

// New returns a server for addr, the "127.0.0.1:<port>" the core printed.
// roots are the workspace roots named with --workspace-root, absolute; with
// none, every workspace niwa lists is shown. page holds index.html and the
// assets/ directory.
func New(addr string, roots []string, ts tasks.TaskSource, cs ConversationSource, page fs.FS) *Server {
	return &Server{
		addr:          addr,
		origin:        "http://" + addr,
		roots:         roots,
		tasks:         ts,
		conversations: cs,
		page:          page,
		convSlots:     make(chan struct{}, ConversationSlots),
	}
}

// HTTPServer wraps the handler with the timeouts the core runs with. Every
// request, and every task-list read with the niwa run it holds, is cancelled
// when ctx ends, so a server told to stop leaves no niwa running.
func (s *Server) HTTPServer(ctx context.Context) *http.Server {
	s.life = ctx
	return &http.Server{
		Handler:           s.Handler(),
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
}

// Handler is the guarded router.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.index)
	mux.Handle("GET /assets/", s.assets())
	mux.HandleFunc("GET /api/tasks", s.taskList)
	mux.HandleFunc("GET /api/tasks/{id}/conversation", s.conversation)
	return s.guard(mux)
}

// guard sets the security headers and refuses anything the page wouldn't
// send, before any route runs.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", ContentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		api := strings.HasPrefix(r.URL.Path, "/api/")
		if api {
			h.Set("Cache-Control", "no-store")
		}

		if r.Host != s.addr {
			http.Error(w, "forbidden: unexpected Host", http.StatusForbidden)
			return
		}
		if api {
			if o := r.Header.Get("Origin"); o != "" && o != s.origin {
				http.Error(w, "forbidden: request from another origin", http.StatusForbidden)
				return
			}
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				http.Error(w, "forbidden: cross-site request", http.StatusForbidden)
				return
			}
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			h.Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, s.page, "index.html")
}

// assets serves files under assets/ and never lists a directory.
func (s *Server) assets() http.Handler {
	files := http.FileServerFS(s.page)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		files.ServeHTTP(w, r)
	})
}

func (s *Server) taskList(w http.ResponseWriter, r *http.Request) {
	_, list, ok := s.listTasks(r.Context())
	if !ok {
		return
	}
	writeJSON(w, list)
}

func (s *Server) conversation(w http.ResponseWriter, r *http.Request) {
	if !take(s.convSlots) {
		busy(w)
		return
	}
	defer release(s.convSlots)

	found, _, ok := s.listTasks(r.Context())
	if !ok {
		return
	}
	id := r.PathValue("id")
	for _, t := range found {
		if t.Entry.ID == id {
			writeJSON(w, s.conversations.Conversation(r.Context(), t))
			return
		}
	}
	http.Error(w, "no task with that id is listed", http.StatusNotFound)
}

// listTasks reads the current task list: it joins the read in flight or
// starts one, waits for its result and shapes it. Roots are checked on every
// read, so a root created or removed after start counts at once. It returns
// false without writing anything when ctx ends first; the read goes on for
// the others waiting on it.
func (s *Server) listTasks(ctx context.Context) ([]tasks.Task, pagedata.TaskList, bool) {
	read := s.sharedRead(ctx)
	select {
	case <-read.done:
	case <-ctx.Done():
		return nil, pagedata.TaskList{}, false
	}
	found, list := tasks.Shape(read.result, read.roots)
	return found, list, true
}

// sharedRead returns the task-list read in flight, starting one when there's
// none. The read runs apart from the request that starts it, under the
// server's own context (or ctx without its cancellation when there's none),
// so a starter whose client goes away doesn't end the read others wait on;
// niwarun bounds each niwa run, and the server stopping cancels it. Once the read is
// done it's cleared before done is closed, so a request arriving after that
// starts a new read rather than getting an old result.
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
	go func() {
		defer func() {
			// net/http recovers a panic in a handler, but not in this
			// goroutine, where it would stop the server. Every waiter gets
			// a failed read instead, as a problem on the task list, and
			// the next request starts a new read.
			if recover() != nil {
				read.result = readFailed()
			}
			s.mu.Lock()
			s.reading = nil
			s.mu.Unlock()
			close(read.done)
		}()
		read.roots = tasks.ResolveRoots(s.roots)
		read.result = s.tasks.Sessions(ctx, read.roots)
	}()
	return read
}

// readFailed is the result of a read whose task source panicked. Like a niwa
// run that fails, it's a task list with no sessions and one problem.
func readFailed() tasks.SourceResult {
	return tasks.SourceResult{
		Mode:     tasks.ModeListing,
		Problems: []tasks.Problem{{Subject: "bunki-core", Error: "reading the task list failed unexpectedly"}},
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
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}
