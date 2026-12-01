// Package api serves the page and its two JSON documents on loopback. Every
// request passes a guard first: the Host must be the printed address, an API
// request from another site is refused, and only GET and HEAD are answered.
// Each request is answered from scratch; the server keeps no data between
// requests.
package api

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// ContentSecurityPolicy is sent on every response.
const ContentSecurityPolicy = "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

// Limits on work in flight. A request that finds its slot taken gets 503 at
// once instead of queueing.
const (
	ConversationSlots = 2
	NiwaSlots         = 1
)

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
	niwaSlots     chan struct{}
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
		niwaSlots:     make(chan struct{}, NiwaSlots),
	}
}

// HTTPServer wraps the handler with the timeouts the core runs with.
func (s *Server) HTTPServer() *http.Server {
	return &http.Server{
		Handler:           s.Handler(),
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
	_, list, ok := s.listTasks(w, r)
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

	found, _, ok := s.listTasks(w, r)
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

// listTasks reads the current task list, holding the niwa slot while the
// roots are checked and the source runs. Roots are checked on every request,
// so a root created or removed after start counts at once. It answers 503
// itself when the slot is taken.
func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) ([]tasks.Task, pagedata.TaskList, bool) {
	if !take(s.niwaSlots) {
		busy(w)
		return nil, pagedata.TaskList{}, false
	}
	roots := tasks.ResolveRoots(s.roots)
	result := s.tasks.Sessions(r.Context(), roots)
	release(s.niwaSlots)
	found, list := tasks.Shape(result, roots)
	return found, list, true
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
