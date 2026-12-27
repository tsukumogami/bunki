package api

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/store"
)

// This file is a measurement and not a test. It's here for one run on the hosted
// machines and fails on purpose, since go test shows no output of a test that passes.
// Each figure is printed as soon as it's there, so a run that's cut off shows them too.

// form is a send buffer's size, 0 for as it was, and when a connection gets it: as it's
// accepted, or late, as a feed opens on it.
type form struct {
	size int
	late bool
}

func (f form) String() string {
	switch {
	case f.size == 0:
		return "as it was"
	case f.late:
		return fmt.Sprintf("%d KiB as the feed opens", f.size>>10)
	}
	return fmt.Sprintf("%d KiB at accept", f.size>>10)
}

type acceptedKey struct{}

// pieces writes an answer 16 KiB at a time.
type pieces struct{ http.ResponseWriter }

func (w pieces) Write(b []byte) (int, error) {
	done := 0
	for len(b) > 0 {
		n, err := w.ResponseWriter.Write(b[:min(len(b), feedPiece)])
		done += n
		if err != nil {
			return done, err
		}
		b = b[n:]
	}
	return done, nil
}

// measuredServer serves line as each feed's first commit, or ends the feed there when line is
// nil. A time is sent on begun as a commit is about to be written. GET /long is answered
// with 16 MiB in one write, as the conversation route does, and /pieces/ goes before the
// path of an answer that's to be written in pieces.
func measuredServer(t *testing.T, how form, stall time.Duration, line []byte) (f *feeding, begun chan time.Time) {
	begun = make(chan time.Time, 1)
	long := bytes.Repeat([]byte("x"), 16<<20)
	f = newFeeding(t, testServer(nil, &source{}, &longTalk{}, nil), func(f *feeding) {
		f.http.ConnContext = func(ctx context.Context, c net.Conn) context.Context {
			if how.size > 0 && !how.late {
				_ = c.(*net.TCPConn).SetWriteBuffer(how.size)
			}
			return context.WithValue(ctx, acceptedKey{}, c)
		}
		h := f.http.Handler
		inPieces := http.StripPrefix("/pieces", h)
		f.http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/long":
				_, _ = w.Write(long)
				return
			case strings.HasPrefix(r.URL.Path, "/pieces/"):
				inPieces.ServeHTTP(pieces{w}, r)
				return
			case r.URL.Path == "/api/feed" && how.size > 0 && how.late:
				_ = r.Context().Value(acceptedKey{}).(*net.TCPConn).SetWriteBuffer(how.size)
			}
			h.ServeHTTP(w, r)
		})
	})
	f.srv.feeds.stall = stall
	encode := f.srv.feeds.encode
	f.srv.feeds.encode = func(l store.Line) ([]byte, error) {
		if l.Kind != store.LineCommit {
			return encode(l)
		}
		if line == nil {
			return nil, errors.New("the measurement ends the feed here")
		}
		b := slices.Clone(line)
		begun <- time.Now()
		return b, nil
	}
	f.commits(nil, store.ListKey)
	return f, begun
}

// answerOf reads a whole answer over conn as fast as it comes, at most reads bytes at a
// time, and says how long that took. What a limit cuts off is an error with the bytes that came.
func answerOf(f *feeding, conn net.Conn, method, path, body string, reads int, limit time.Duration) (time.Duration, error) {
	began := time.Now()
	_ = conn.SetDeadline(began.Add(limit))
	defer func() { _ = conn.SetDeadline(time.Time{}) }()
	if err := f.request(f.t.Context(), method, path, strings.NewReader(body)).Write(conn); err != nil {
		return time.Since(began), err
	}
	resp, err := http.ReadResponse(bufio.NewReaderSize(conn, reads), nil)
	if err != nil {
		return time.Since(began), err
	}
	defer resp.Body.Close()
	n, err := io.Copy(io.Discard, resp.Body)
	if err != nil || resp.StatusCode != 200 {
		err = fmt.Errorf("status %d, only %d bytes: %v", resp.StatusCode, n, err)
	}
	return time.Since(began), err
}

const (
	talkPath = "/api/tasks/d1/conversation"
	oneFeed  = `{"windows":[{"workspace":"/ws"}]}`
)

func TestTemporarySlowReaders(t *testing.T) {
	start := time.Now()
	say := func(format string, args ...any) {
		fmt.Printf("MEASURED %5.1fs  "+format+"\n", append([]any{time.Since(start).Seconds()}, args...)...)
	}
	line := bytes.Repeat([]byte("x"), 16<<20)
	left := func(title string) bool {
		if time.Since(start) > 140*time.Second {
			say("%s: left out, no time", title)
			return false
		}
		say("%s", title)
		return true
	}

	// timed runs one for each form in turn, nothing beside it, and a slow form only once.
	timed := func(title string, forms []form, one func(form) (time.Duration, error)) {
		if !left(title) {
			return
		}
		took, slow := map[form][]time.Duration{}, map[form]bool{}
		for range 5 {
			for _, how := range forms {
				if slow[how] {
					continue
				}
				d, err := one(how)
				if slow[how] = err != nil || d > 3*time.Second; slow[how] {
					say("  %-26s slow: %s, error %v", how, d, err)
				}
				took[how] = append(took[how], d)
			}
		}
		for _, how := range forms {
			s := slices.Sorted(slices.Values(took[how]))
			say("  %-26s median of %d %s, from %s to %s", how, len(s), s[len(s)/2], s[0], s[len(s)-1])
		}
	}
	talk := func(path string, reads int) func(form) (time.Duration, error) {
		return func(how form) (time.Duration, error) {
			f, _ := measuredServer(t, how, stallLimit, line)
			conn := f.dial(0)
			defer conn.Close()
			return answerOf(f, conn, "GET", path, "", reads, 12*time.Second)
		}
	}

	// steadies has a steady reader for each form and share, all side by side, once each
	// connection has carried three long answers.
	steadies := func(title string, forms []form) {
		if !left(title) {
			return
		}
		shares := []int{512 << 10, 384 << 10, 256 << 10, 128 << 10}
		var before, all sync.WaitGroup
		ready := make(chan struct{})
		for _, how := range forms {
			for _, share := range shares {
				f, begun := measuredServer(t, how, 2*time.Second, line)
				conn := f.dial(0)
				before.Add(1)
				all.Go(func() {
					limit := time.Now().Add(35 * time.Second)
					var err error
					for i := 0; i < 3 && err == nil; i++ {
						_, err = answerOf(f, conn, "GET", "/long", "", 64<<10, time.Until(limit))
					}
					before.Done()
					<-ready
					if err == nil {
						err = f.request(t.Context(), "POST", "/api/feed", strings.NewReader(oneFeed)).Write(conn)
					}
					if err != nil {
						say("  %-26s %3d KiB: not measured, %v", how, share>>10, err)
						return
					}
					<-begun
					after, kept := f.steady(conn, share, 5)
					say("  %-26s %3d KiB: kept %v, after %.1fs", how, share>>10, kept, after.Seconds())
				})
			}
		}
		before.Wait()
		say("  the long answers are through")
		close(ready)
		all.Wait()
	}

	was, early32, early64 := form{}, form{32 << 10, false}, form{64 << 10, false}
	late32, late64 := form{32 << 10, true}, form{64 << 10, true}

	timed("1. the conversation route, 16 MiB, its encoding included", []form{was, early32, early64}, talk(talkPath, 64<<10))
	timed("1b. the same, read 8 KiB at a time", []form{was, early32, early64}, talk(talkPath, 8<<10))
	steadies("2. a steady reader given 2 seconds, after three long answers, by what it takes in them", []form{late32, late64})
	steadies("3. the same", []form{early32, early64})
	timed("4. the conversation route on a connection whose feed has ended", []form{was, late32, late64}, func(how form) (time.Duration, error) {
		f, _ := measuredServer(t, how, stallLimit, nil)
		conn := f.dial(0)
		defer conn.Close()
		if _, err := answerOf(f, conn, "POST", "/api/feed", oneFeed, 64<<10, 5*time.Second); err != nil {
			return 0, fmt.Errorf("the feed: %w", err)
		}
		return answerOf(f, conn, "GET", talkPath, "", 64<<10, 12*time.Second)
	})
	timed("5. the feed's line of 16 MiB, a reader that never pauses", []form{was, early32, late32}, func(how form) (time.Duration, error) {
		f, begun := measuredServer(t, how, stallLimit, line)
		conn := f.dial(0)
		defer conn.Close()
		f.openOn(conn, `[{"workspace":"/ws"}]`)
		began := <-begun
		_ = conn.SetReadDeadline(began.Add(10 * time.Second))
		_, err := io.CopyN(io.Discard, conn, int64(len(line)))
		return time.Since(began), err
	})
	timed("6. as 1, the answer written 16 KiB at a time", []form{was, early32, early64}, talk("/pieces"+talkPath, 64<<10))
	timed("6b. the same, read 8 KiB at a time", []form{was, early32, early64}, talk("/pieces"+talkPath, 8<<10))
	if left("7. TestSteadyReader") {
		say("  passed: %v", t.Run("TestSteadyReader", TestSteadyReader))
	}
	t.Errorf("MEASURED in %s, not a failure: the figures are above", time.Since(start))
}
