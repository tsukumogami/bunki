package api

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/store"
)

// This file is a measurement and not a test. It's here for one run on the hosted
// machines and fails on purpose, since go test shows no output of a test that passes.

// timings are the times one side of a connection took for each thing it did.
type timings struct {
	mu    sync.Mutex
	began time.Time
	took  map[string][]time.Duration
	now   string // what's under way, since at
	at    time.Time
	last  time.Time // the end of the last one
	idle  time.Duration
	most  time.Duration // the longest time between two
	err   string
}

func (s *timings) do(what string, f func() error) error {
	s.mu.Lock()
	s.now, s.at = what, time.Now()
	if !s.last.IsZero() {
		between := s.at.Sub(s.last)
		s.idle, s.most = s.idle+between, max(s.most, between)
	}
	s.mu.Unlock()
	err := f()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last = time.Now()
	s.took[what] = append(s.took[what], s.last.Sub(s.at))
	s.now = ""
	if err != nil && s.err == "" {
		s.err = fmt.Sprintf("%s failed %.2fs in, having waited %.2fs: %v", what, s.last.Sub(s.began).Seconds(), s.last.Sub(s.at).Seconds(), err)
	}
	return err
}

func (s *timings) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var b strings.Builder
	for _, what := range []string{"write", "short write", "flush", "deadline"} {
		all := slices.Sorted(slices.Values(s.took[what]))
		if len(all) == 0 {
			continue
		}
		sum := time.Duration(0)
		for _, d := range all {
			sum += d
		}
		fmt.Fprintf(&b, "\n    %-11s %4d done, median %s, longest %s, together %s", what, len(all), all[len(all)/2], all[len(all)-1], sum)
	}
	if s.now != "" {
		fmt.Fprintf(&b, "\n    a %s was under way, for %s", s.now, time.Since(s.at))
	}
	fmt.Fprintf(&b, "\n    between them: %s together, the longest %s", s.idle, s.most)
	if s.err != "" {
		fmt.Fprintf(&b, "\n    ENDED: a %s", s.err)
	}
	return b.String()
}

// timed is a ResponseWriter whose writes, flushes and deadlines are timed.
type timed struct {
	http.ResponseWriter
	out *http.ResponseController
	s   *timings
}

func (w timed) Write(b []byte) (n int, err error) {
	what := "write"
	if len(b) < feedPiece {
		what = "short write"
	}
	err = w.s.do(what, func() error { n, err = w.ResponseWriter.Write(b); return err })
	return n, err
}
func (w timed) FlushError() error { return w.s.do("flush", w.out.Flush) }
func (w timed) SetWriteDeadline(at time.Time) error {
	return w.s.do("deadline", func() error { return w.out.SetWriteDeadline(at) })
}

// arrivals notes each read of a connection: how much came and how long it took.
type arrivals struct {
	net.Conn
	sizes []int
	waits []time.Duration
}

func (a *arrivals) Read(b []byte) (int, error) {
	began := time.Now()
	n, err := a.Conn.Read(b)
	a.sizes, a.waits = append(a.sizes, n), append(a.waits, time.Since(began))
	return n, err
}

func buffer(c net.Conn, which int) int {
	size := -1
	if raw, err := c.(*net.TCPConn).SyscallConn(); err == nil {
		_ = raw.Control(func(fd uintptr) { size, _ = syscall.GetsockoptInt(int(fd), syscall.SOL_SOCKET, which) })
	}
	return size
}

// pace is how a reader reads: a piece, a pause, until it has enough or its time is up.
type pace struct {
	buffer, piece, enough int
	pause                 time.Duration
}

func (p pace) read(c *arrivals, in io.Reader) string {
	began := time.Now()
	_ = c.SetReadDeadline(began.Add(10 * time.Second))
	read, slept, end := 0, time.Duration(0), "had enough"
	for piece := make([]byte, p.piece); read < p.enough; {
		n, err := io.ReadFull(in, piece)
		read += n
		if errors.Is(err, context.DeadlineExceeded) || err != nil && strings.Contains(err.Error(), "timeout") {
			end = "10 seconds were up"
			break
		} else if err != nil {
			end = err.Error()
			break
		}
		time.Sleep(p.pause)
		slept += p.pause
	}
	took := time.Since(began)
	sizes, waits, over := slices.Sorted(slices.Values(c.sizes)), slices.Sorted(slices.Values(c.waits)), 0
	for _, w := range waits {
		if w > 30*time.Millisecond {
			over++
		}
	}
	return fmt.Sprintf("%.0f KB/s: %d bytes in %.2fs, %.2fs of it pauses; %s\n    receive buffer %d; %d arrivals, median %d bytes after %s, 9 in 10 within %s; %d waited over 30ms",
		float64(read)/1000/took.Seconds(), read, took.Seconds(), slept.Seconds(), end,
		buffer(c.Conn, syscall.SO_RCVBUF), len(sizes), sizes[len(sizes)/2], waits[len(waits)/2], waits[len(waits)*9/10], over)
}

func dialed(t *testing.T, to string, size int) *arrivals {
	t.Helper()
	c, err := net.Dial("tcp", to)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if size > 0 {
		if err := c.(*net.TCPConn).SetReadBuffer(size); err != nil {
			t.Fatal(err)
		}
	}
	return &arrivals{Conn: c}
}

func TestTemporarySlowReaders(t *testing.T) {
	var said strings.Builder
	var line []byte

	fromFeed := func(name string, p pace) {
		s := &timings{took: map[string][]time.Duration{}}
		var conn net.Conn
		var encoding time.Duration
		f := newFeeding(t, testServer(nil, &source{}, &conversations{}, nil), func(f *feeding) {
			f.http.ConnContext = func(ctx context.Context, c net.Conn) context.Context { conn = c; return withConn(ctx, c) }
			h := f.http.Handler
			f.http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				h.ServeHTTP(timed{w, http.NewResponseController(w), s}, r)
			})
		})
		encode := f.srv.feeds.encode
		f.srv.feeds.encode = func(l store.Line) ([]byte, error) {
			began := time.Now()
			b, err := encode(l)
			if len(b) > 256*64<<10 {
				line, encoding = slices.Clone(b), time.Since(began)
				// Only what comes once the big line is there counts.
				s.mu.Lock()
				s.took, s.began, s.last, s.idle, s.most = map[string][]time.Duration{}, time.Now(), time.Time{}, 0, 0
				s.mu.Unlock()
			}
			return b, err
		}
		f.commits(nil, store.ListKey)
		f.session("x", "/ws", "one")
		f.commits(map[store.Key]store.Value{"talk/x": big("a")})
		c := dialed(t, strings.TrimPrefix(f.origin, "http://"), p.buffer)
		if err := f.request(t.Context(), "POST", "/api/feed", strings.NewReader(`{"windows":[{"workspace":"/ws","open":"x"}]}`)).Write(c); err != nil {
			t.Fatal(err)
		}
		in := bufio.NewReaderSize(c, 64<<10)
		resp, err := http.ReadResponse(in, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := bufio.NewReaderSize(resp.Body, 16).ReadString('\n'); err != nil { // the hello
			t.Fatal(err)
		}
		reader := p.read(c, resp.Body)
		fmt.Fprintf(&said, "\n%s\n  reader: %s\n  feed: %d open, send buffer %d, the line took %s to encode%s\n", name, reader, f.open(), buffer(conn, syscall.SO_SNDBUF), encoding, s)
		_ = c.Close()
		f.until("the feed to end", func() bool { return f.open() == 0 })
	}

	fromPlain := func(name string, p pace) {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		s := &timings{took: map[string][]time.Duration{}}
		var conn net.Conn
		accepted, done := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(done)
			c, err := ln.Accept()
			conn = c
			close(accepted)
			if err != nil {
				return
			}
			defer c.Close()
			s.began = time.Now()
			for b := line; len(b) > 0; {
				n := min(len(b), 64<<10)
				if s.do("write", func() error { _, err := c.Write(b[:n]); return err }) != nil {
					return
				}
				b = b[n:]
			}
		}()
		c := dialed(t, ln.Addr().String(), p.buffer)
		<-accepted
		reader := p.read(c, bufio.NewReaderSize(c, 64<<10))
		fmt.Fprintf(&said, "\n%s\n  reader: %s\n  server: send buffer %d%s\n", name, reader, buffer(conn, syscall.SO_SNDBUF), s)
		_ = c.Close()
		<-done
	}

	// As the slow reader of TestStalledReader: 2.5 MB a second if nothing else holds it up.
	slow := func(buffer, enough int) pace { return pace{buffer, 64 << 10, enough, 25 * time.Millisecond} }
	fromFeed("1. the feed, a 4 KiB receive buffer", slow(4<<10, 384<<10))
	fromFeed("2. the feed, an ordinary receive buffer", slow(0, 4<<20))
	fromPlain("3. a plain server, a 4 KiB receive buffer", slow(4<<10, 384<<10))
	fromPlain("4. a plain server, an ordinary receive buffer", slow(0, 4<<20))
	// 100 KB a second is about what a feed asks of its reader. On Linux it lost its feed
	// before the send buffer was set.
	fromFeed("5. the feed, an ordinary receive buffer, a reader that takes 100 KB a second", pace{0, 16 << 10, 1 << 30, 160 * time.Millisecond})
	measureSizes(t, &said, line)
	t.Errorf("MEASURED, not a failure:\n%s", said.String())
}

// sized is a connection that sets its send buffer to a size of the test's choice, or
// leaves it as it was for 0, whatever the feed asks for.
type sized struct {
	net.Conn
	size int
}

func (c sized) SetWriteBuffer(int) error {
	if c.size == 0 {
		return nil
	}
	return c.Conn.(*net.TCPConn).SetWriteBuffer(c.size)
}

// measureSizes says how fast a reader that never pauses gets the big line, and how
// slow a steady one may be, with each size of the send buffer.
func measureSizes(t *testing.T, said *strings.Builder, line []byte) {
	sizes := []int{0, 8 << 10, 16 << 10, 32 << 10, 64 << 10}
	name := func(size int) string {
		if size == 0 {
			return "as it was"
		}
		return fmt.Sprintf("%d KiB", size>>10)
	}
	// answer times a long conversation's answer over the feed's connection, before the
	// feed opens on it; nil for none.
	open := func(size int, stall time.Duration, answer *[]time.Duration) (*feeding, net.Conn, chan time.Time) {
		f := newFeeding(t, testServer(nil, &source{}, &longTalk{}, nil), func(f *feeding) {
			f.http.ConnContext = func(ctx context.Context, c net.Conn) context.Context {
				return withConn(ctx, sized{c, size})
			}
		})
		f.srv.feeds.stall = stall
		encode, ready := f.srv.feeds.encode, make(chan time.Time, 1)
		f.srv.feeds.encode = func(l store.Line) ([]byte, error) {
			if l.Kind != store.LineCommit {
				return encode(l)
			}
			b := slices.Clone(line)
			ready <- time.Now()
			return b, nil
		}
		f.commits(nil, store.ListKey)
		conn := f.dial(0)
		if answer != nil {
			for range 3 { // As TestSteadyReader does.
				began := time.Now()
				f.readLong(conn)
				*answer = append(*answer, time.Since(began))
			}
		}
		f.openOn(conn, `[{"workspace":"/ws"}]`)
		return f, conn, ready
	}

	const runs, limit = 5, 2 * time.Second
	took := map[int][]time.Duration{}
	for range runs {
		for _, size := range sizes {
			f, conn, ready := open(size, stallLimit, nil)
			began := <-ready
			_ = conn.SetReadDeadline(began.Add(limit))
			b := make([]byte, 64<<10)
			for read := 0; read < len(line); {
				n, err := conn.Read(b)
				read += n
				if err != nil {
					fmt.Fprintf(said, "\n  %s: only %d bytes in %s: %v", name(size), read, time.Since(began), err)
					break
				}
			}
			took[size] = append(took[size], time.Since(began))
			_ = conn.Close()
			f.until("the feed to end", func() bool { return f.open() == 0 })
		}
	}
	fmt.Fprintf(said, "\n6. a reader that never pauses, %d bytes, %d runs for each send buffer\n", len(line), runs)
	for _, size := range sizes {
		all := slices.Sorted(slices.Values(took[size]))
		fmt.Fprintf(said, "  %-10s median %s, from %s to %s\n", name(size), all[len(all)/2], all[0], all[len(all)-1])
	}

	answers := map[int]*[]time.Duration{}
	for _, size := range sizes {
		answers[size] = &[]time.Duration{}
	}
	for range runs {
		for _, size := range sizes {
			f, conn, _ := open(size, stallLimit, answers[size])
			_ = conn.Close()
			f.until("the feed to end", func() bool { return f.open() == 0 })
		}
	}
	fmt.Fprintf(said, "\n7. the conversation route, an answer as long, its encoding included, %d runs for each send buffer\n", 3*runs)
	for _, size := range sizes {
		all := slices.Sorted(slices.Values(*answers[size]))
		fmt.Fprintf(said, "  %-10s median %s, from %s to %s\n", name(size), all[len(all)/2], all[0], all[len(all)-1])
	}

	steadies := func(title string, answer bool, shares []int) {
		ends := make([][]string, len(sizes))
		var wg sync.WaitGroup
		for i, size := range sizes {
			ends[i] = make([]string, len(shares))
			for j, share := range shares {
				var before *[]time.Duration
				if answer {
					before = &[]time.Duration{}
				}
				f, conn, ready := open(size, 2*time.Second, before)
				<-ready
				wg.Go(func() {
					after, kept := f.steady(conn, share, 5)
					ends[i][j] = "kept"
					if !kept {
						ends[i][j] = fmt.Sprintf("ended %.1fs", after.Seconds())
					}
				})
			}
		}
		wg.Wait()
		fmt.Fprintf(said, "\n%s\n  %-10s", title, "")
		for _, share := range shares {
			fmt.Fprintf(said, " %-12s", name(share))
		}
		for i, size := range sizes {
			fmt.Fprintf(said, "\n  %-10s", name(size))
			for _, end := range ends[i] {
				fmt.Fprintf(said, " %-12s", end)
			}
		}
		said.WriteString("\n")
	}
	shares := []int{512 << 10, 384 << 10, 256 << 10, 128 << 10, 64 << 10, 32 << 10, 8 << 10}
	steadies("8. a steady reader given 2 seconds, by what it takes in them", false, shares)
	steadies("9. the same after a long answer over the same connection, read fast; the send buffer set from the connection's start", true, shares[:5])
}
