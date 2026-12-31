package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/store"
)

// The limits of the feeds and of what a page may say to them.
const (
	// maxFeeds is how many feeds are open at once.
	maxFeeds = 32

	// maxWindows is how many windows one interest names.
	maxWindows = 20

	maxInterestBody = 64 << 10
	maxRefreshBody  = 8 << 10
)

// The times of a feed. The page takes a feed for gone after 12 seconds without
// a word, so two beats can be missed.
const (
	beatEvery = 5 * time.Second

	// A feed ends once a feedPiece of it has found no room in the system's buffers
	// for stallLimit. That isn't only a reader that has stopped: the buffers grow to
	// megabytes, and a write that found them full goes on only once a good part is
	// free, so a slow reader can lose its feed too (bunki#444).
	stallLimit = 5 * time.Second
	feedPiece  = 64 << 10
)

// Refusals of an interest or a refresh.
const (
	reasonBadRequest = "bad-request"
	reasonTooLarge   = "too-large"
	reasonTooMany    = "too-many-feeds"
	reasonNoFeed     = "no-such-feed"
)

// feeds are the open feeds, by their ids.
type feeds struct {
	mu   sync.Mutex
	open map[string]*feed

	// period begins the time between two beats: the context it returns ends
	// when the next beat is due. encode writes a line down. Both are set by
	// newFeeds, and by tests before any request is served.
	period func(context.Context) (context.Context, context.CancelFunc)
	encode func(store.Line) ([]byte, error)

	// stall is stallLimit, but in tests.
	stall time.Duration
}

func newFeeds() feeds {
	return feeds{
		open: map[string]*feed{},
		period: func(ctx context.Context) (context.Context, context.CancelFunc) {
			return context.WithTimeout(ctx, beatEvery)
		},
		encode: func(l store.Line) ([]byte, error) { return json.Marshal(l) },
		stall:  stallLimit,
	}
}

// feed is one page's stream, which tells all its windows of changes.
type feed struct {
	reader *store.Reader

	// mu is held while the store's reader and the watch loop are told what the
	// windows show, so both end up with the same, and with nothing once ended
	// is set. openFeed tells the loop the first time without it: until the hello
	// is sent the page has no id to change what they show by, and the feed ends
	// only as openFeed returns. No line is written with it held.
	mu    sync.Mutex
	ended bool

	// said is what the page last said the windows show, at the time at, and
	// shown is that with its workspaces settled, as the reader and the loop have
	// it. openFeed sets the first ones without mu, before anyone else has f.
	said, shown store.Interest
	at          time.Time
}

// add takes a place for f, and says whether there was one.
func (fs *feeds) add(id string, f *feed) bool {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if len(fs.open) >= maxFeeds {
		return false
	}
	fs.open[id] = f
	return true
}

func (fs *feeds) get(id string) *feed {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return fs.open[id]
}

func (fs *feeds) remove(id string) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	delete(fs.open, id)
}

// interestBody is what a page says its windows show. store.Window says what
// each field means.
type interestBody struct {
	Windows []windowBody `json:"windows"`
}

type windowBody struct {
	Workspace string `json:"workspace"`
	Open      string `json:"open"`
	Start     *int64 `json:"start"`
	Record    string `json:"record"`
	Silent    int    `json:"silent"`
}

// readBody reads a request's whole body into v, and answers itself when it
// can't.
func readBody(w http.ResponseWriter, r *http.Request, limit int64, v any) bool {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	var large *http.MaxBytesError
	switch {
	case errors.As(err, &large):
		writeStatus(w, http.StatusRequestEntityTooLarge, map[string]string{"reason": reasonTooLarge})
	case err != nil || json.Unmarshal(b, v) != nil:
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": reasonBadRequest})
	default:
		return true
	}
	return false
}

// readInterest reads what a page's windows show, and answers itself when it
// can't. A workspace or a session niwa doesn't list is fine: it may be listed
// later, and until then nothing is read or run for it.
func readInterest(w http.ResponseWriter, r *http.Request) (in store.Interest, ok bool) {
	var body interestBody
	if !readBody(w, r, maxInterestBody, &body) {
		return in, false
	}
	bad := body.Windows == nil || len(body.Windows) > maxWindows
	for _, b := range body.Windows {
		bad = bad || b.Silent < 0 || b.Start != nil && *b.Start < 0
		in.Windows = append(in.Windows, store.Window{Workspace: b.Workspace, Open: b.Open, Start: b.Start, Record: b.Record, Silent: b.Silent})
	}
	if bad {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": reasonBadRequest})
		return in, false
	}
	return in, true
}

// openFeed answers POST /api/feed, {"windows": [...]}, with a stream that lasts
// until the page goes away or bunki-core stops: one JSON document a line, each a
// store.Line. First a hello with the feed's id, then all that's held of what the
// windows show, as one commit, then what changes of it. Every beatEvery there's
// a beat, whatever else is sent.
//
// The server's limits on reading and writing are for whole requests. net/http
// lifts the one on reading once a body has been read to its end. In place of the
// one on writing each piece has stallLimit to find room in the system's buffers;
// the connection's next request gets both anew.
//
// A reader that stops reading is noticed once a write finds the system's buffers
// full, so on a quiet feed that can take long. Until then it costs its place and
// this goroutine. It holds up no other: nothing is locked while a line is
// encoded or written.
func (s *Server) openFeed(w http.ResponseWriter, r *http.Request) {
	in, ok := readInterest(w, r)
	if !ok {
		return
	}
	out := http.NewResponseController(w)
	// The id lets nobody in: every request needs the credential.
	shown := s.settled(in)
	id, f := rand.Text(), &feed{reader: s.store.Reader(shown), said: in, shown: shown, at: time.Now()}
	if !s.feeds.add(id, f) {
		writeStatus(w, http.StatusServiceUnavailable, map[string]string{"reason": reasonTooMany})
		return
	}
	// Also when something below panics.
	defer s.endFeed(id, f)
	s.watch.SetFeed(id, shown)

	// A stop, or a page that went away, cuts short a write that's stuck. out
	// mustn't be used once this has returned, so a cut that has begun is
	// waited for.
	ctx := r.Context()
	cut := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(cut)
		_ = out.SetWriteDeadline(time.Now())
	})
	defer func() {
		if !stop() {
			<-cut
		}
	}()

	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	send := func(l store.Line) bool { return s.sendLine(ctx, w, out, l) }
	if !send(store.Line{Kind: store.LineHello, Feed: id}) {
		return
	}
	for ctx.Err() == nil {
		if !s.untilBeat(ctx, f, send) || !send(store.Line{Kind: store.LineBeat}) {
			return
		}
		s.settleAgain(id, f)
	}
}

// untilBeat sends f's commits until a beat is due, and says whether the feed
// goes on. Next looks at its context before it takes anything, so a beat is
// never put off by one commit after another, and nothing taken is lost.
func (s *Server) untilBeat(ctx context.Context, f *feed, send func(store.Line) bool) bool {
	due, cancel := s.feeds.period(ctx)
	defer cancel()
	for {
		line, err := f.reader.Next(due)
		if err != nil {
			return ctx.Err() == nil
		}
		if !send(line) {
			return false
		}
	}
}

// sendLine writes one line, and says whether the feed goes on. An error of the
// write isn't logged: the page went away, stopped reading, or bunki-core stops.
func (s *Server) sendLine(ctx context.Context, w io.Writer, out *http.ResponseController, l store.Line) bool {
	b, err := s.feeds.encode(l)
	if err != nil {
		// The store has encoded each value before, so this is a fault. The
		// error could hold what a session said, so it's left out.
		log.Printf("bunki-core: a feed ended because its %s line can't be encoded", l.Kind)
		return false
	}
	b = append(b, '\n')
	for len(b) > 0 {
		n := min(len(b), feedPiece)
		if out.SetWriteDeadline(time.Now().Add(s.feeds.stall)) != nil || ctx.Err() != nil {
			// Checked after the deadline is set: a cut before that is seen
			// here, and one after it stands.
			return false
		}
		if _, err := w.Write(b[:n]); err != nil {
			return false
		}
		if out.Flush() != nil {
			return false
		}
		b = b[n:]
	}
	return true
}

// endFeed gives up f's place. What its windows had open counts for a while yet,
// as the watch loop has it.
func (s *Server) endFeed(id string, f *feed) {
	defer s.feeds.remove(id)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ended = true
	s.watch.EndFeed(id)
}

// feedInterest answers PUT /api/feed/{feed}/interest, which replaces what the
// feed's windows show and takes the body openFeed does. It answers 204, and 404
// for a feed that isn't open.
func (s *Server) feedInterest(w http.ResponseWriter, r *http.Request) {
	in, ok := readInterest(w, r)
	if !ok {
		return
	}
	id := r.PathValue("feed")
	if f := s.feeds.get(id); f == nil || !s.setInterest(id, f, in) {
		writeStatus(w, http.StatusNotFound, map[string]string{"reason": reasonNoFeed})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setInterest tells the watch loop and f's reader what f's windows show, unless
// f has ended.
func (s *Server) setInterest(id string, f *feed, in store.Interest) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ended {
		return false
	}
	f.said, f.at = in, time.Now()
	s.show(id, f, s.settled(in))
	return true
}

// show passes on what f's windows show. f.mu is held.
func (s *Server) show(id string, f *feed, in store.Interest) {
	f.shown = in
	s.watch.SetFeed(id, in)
	f.reader.SetInterest(in)
}

// settled is in with each workspace named by its folder, which is how the store
// and the watch loop name it: a window may have it by the link niwa was given. One
// niwa hasn't listed yet stays as the page spelled it. The page's own name goes
// along, so that the feed says which folder it was settled to.
func (s *Server) settled(in store.Interest) store.Interest {
	out := store.Interest{Windows: slices.Clone(in.Windows)}
	for i := range out.Windows {
		w := &out.Windows[i]
		w.Named, w.Workspace = w.Workspace, s.settledRoot(w.Workspace)
	}
	return out
}

// settledRoot looks at nothing on disk and waits for nothing, since any path may
// come here.
func (s *Server) settledRoot(root string) string {
	if s.folders != nil {
		if folder, ok := s.folders.WorkspaceNow(root); ok {
			return folder
		}
	}
	return root
}

// settleAgain settles what f's windows show once more, after each beat: niwa may
// have listed a workspace since, or its link may lead elsewhere by now.
func (s *Server) settleAgain(id string, f *feed) {
	f.mu.Lock()
	defer f.mu.Unlock()
	in := s.settled(f.said)
	if slices.EqualFunc(in.Windows, f.shown.Windows, func(a, b store.Window) bool { return a.Workspace == b.Workspace }) {
		return
	}
	// The page said how long a window had been silent when it sent this.
	for i := range in.Windows {
		if w := &in.Windows[i]; w.Silent > 0 {
			// The page can send any number, so the sum may overflow.
			w.Silent = max(w.Silent, w.Silent+int(time.Since(f.at)/time.Second))
		}
	}
	s.show(id, f, in)
}

// refresh answers POST /api/refresh, {"workspace": <root>, "open": <session id,
// optional>}, sent when a person presses Refresh in a window that shows those.
// It answers 204 at once: what niwa and koto say comes through the feeds.
func (s *Server) refresh(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Workspace string `json:"workspace"`
		Open      string `json:"open"`
	}
	if !readBody(w, r, maxRefreshBody, &body) {
		return
	}
	s.watch.Refresh(s.settledRoot(body.Workspace), body.Open)
	w.WriteHeader(http.StatusNoContent)
}
