package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"runtime"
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

	// A reader that takes keepsUp in every stallLimit gets a line of any length.
	// One that takes clearly less than a feedPiece in it has its feed ended, and
	// one in between may have: that's up to the reader's system. With sendBuffer
	// set, macOS was seen to let nothing through until 256 KiB had been taken.
	stallLimit = 5 * time.Second
	keepsUp    = 512 << 10

	// feedPiece is how much is written under one stallLimit, and sendBuffer how
	// much the system is asked to hold of what the reader hasn't taken. A write
	// that found that full may go on only once a good part of it is free. Left
	// alone it grew to 2.6 MB on Linux, and a reader at keepsUp lost its feed.
	feedPiece  = 16 << 10
	sendBuffer = 32 << 10

	// smallFromStart says that a connection has sendBuffer from its start,
	// whatever it's used for, and not only once a feed opens on it. The two
	// systems need it at different times: on macOS a long answer sent before then
	// makes the reader's own buffer grow to megabytes, and a feed opened next is
	// lost the same way, while on Linux a long answer sent with sendBuffer takes
	// about ten times as long.
	smallFromStart = runtime.GOOS == "darwin"
)

// connKey is where a request's context has its connection.
type connKey struct{}

// withConn keeps a new connection for the feed that may open on it, and gives it
// its send buffer when it needs that from the start.
func withConn(ctx context.Context, c net.Conn) context.Context {
	if smallFromStart {
		smallSends(c)
	}
	return context.WithValue(ctx, connKey{}, c)
}

// smallSends gives c a send buffer of sendBuffer.
func smallSends(c any) {
	if c, ok := c.(interface{ SetWriteBuffer(int) error }); ok {
		// It fails only on a connection that's gone, which the next write finds.
		_ = c.SetWriteBuffer(sendBuffer)
	}
}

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
	// is set. No line is written with it held.
	mu    sync.Mutex
	ended bool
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
		in.Windows = append(in.Windows, store.Window(b))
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
	id, f := rand.Text(), &feed{reader: s.store.Reader(in)}
	if !s.feeds.add(id, f) {
		writeStatus(w, http.StatusServiceUnavailable, map[string]string{"reason": reasonTooMany})
		return
	}
	// Also when something below panics.
	defer s.endFeed(id, f)
	s.watch.SetFeed(id, in)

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

	// No answer comes after a feed on its connection, since a long one would be
	// slow on Linux with this buffer.
	smallSends(ctx.Value(connKey{}))
	w.Header().Set("Connection", "close")
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	send := func(l store.Line) bool { return s.sendLine(ctx, w, out, l) }
	if !send(store.Line{Kind: store.LineHello, Feed: id}) {
		return
	}
	for ctx.Err() == nil {
		if !s.untilBeat(ctx, f, send) || !send(store.Line{Kind: store.LineBeat}) {
			return
		}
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
	s.watch.SetFeed(id, in)
	f.reader.SetInterest(in)
	return true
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
	s.watch.Refresh(body.Workspace, body.Open)
	w.WriteHeader(http.StatusNoContent)
}
