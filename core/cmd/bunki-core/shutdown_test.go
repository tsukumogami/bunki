package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// unusedStopLimit is how long a stop with nothing in flight may take. A
// connection that has sent no request holds no work, so closing it costs
// nothing; a stop that waits for one runs out ShutdownLimit (bunki#182).
const unusedStopLimit = time.Second

// stopTimed runs stop, which fails the test unless bunki-core exits 0, and
// returns how long it took.
func stopTimed(stop func()) time.Duration {
	began := time.Now()
	stop()
	return time.Since(began)
}

// TestStopUnusedConn stops bunki-core while a client holds a
// connection it hasn't sent a request on: one it has sent nothing on, as
// Go's http.Transport leaves when a request it dialed for takes a pooled
// connection instead, or a browser's preconnect, and one it has sent half a
// request line on. net/http's Shutdown counts such a connection as busy
// until it's 5 seconds old, past ShutdownLimit, so the stop ran out its
// limit and exited 1 (bunki#182). It must exit 0 without waiting.
func TestStopUnusedConn(t *testing.T) {
	for _, c := range []struct {
		name string
		sent string
	}{
		{"nothing sent", ""},
		{"half a request line sent", "GET /api/cha"},
	} {
		// Made under the parent's folder, whose shorter name keeps the
		// hook socket's path inside the limit for a unix socket.
		root, data := t.TempDir(), filepath.Join(t.TempDir(), "data")
		t.Run(c.name, func(t *testing.T) {
			l, err := fixture.Create(root)
			if err != nil {
				t.Fatal(err)
			}
			s, stop := startIn(t, l, l.NiwaDir, data)
			conn, err := net.Dial("tcp", strings.TrimPrefix(s.origin, "http://"))
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if c.sent != "" {
				if _, err := conn.Write([]byte(c.sent)); err != nil {
					t.Fatal(err)
				}
			}
			// Long enough for the server to have accepted it.
			time.Sleep(200 * time.Millisecond)
			if took := stopTimed(stop); took > unusedStopLimit {
				t.Errorf("the stop took %s with an unused connection open, want at most %s", took.Round(time.Millisecond), unusedStopLimit)
			}
		})
	}
}

// TestStopWhilePolling stops bunki-core while six pollers keep reading
// through one client, as the window does: the task list, a conversation,
// the changes count, lineage, the steps and the needs, the needs read
// through a koto that takes 2.5 seconds and ignores SIGTERM. Each read in
// flight is cancelled with the run, so the stop exits 0 inside
// ShutdownLimit, unused connections the client dialed included.
func TestStopWhilePolling(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.SetNeeds(l.KotoDir, fixture.NeedsReply{Sleep: 2.5}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.KotoDir, "needs.ignore-term.txt"), []byte("1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, stop := startIn(t, l, l.Path(), filepath.Join(t.TempDir(), "data"))
	cred := s.exchange(t)
	id := s.taskID(t, cred)
	paths := []string{
		"api/tasks",
		"api/tasks/" + id + "/conversation",
		"api/tasks/" + id + "/needs",
		"api/changes",
		"api/tasks/" + id + "/steps",
		"api/lineage?root=" + l.Workspace,
	}
	client := &http.Client{Timeout: 30 * time.Second}
	halt := make(chan struct{})
	var wg sync.WaitGroup
	for i := range len(paths) {
		wg.Go(func() {
			for n := 0; ; n++ {
				select {
				case <-halt:
					return
				default:
				}
				req, err := http.NewRequest("GET", s.base+paths[(i+n)%len(paths)], nil)
				if err != nil {
					t.Error(err)
					return
				}
				req.Header.Set(guard.CredentialHeader, cred)
				if resp, err := client.Do(req); err == nil {
					resp.Body.Close()
				}
				time.Sleep(time.Duration(10*i) * time.Millisecond)
			}
		})
	}
	defer func() {
		close(halt)
		wg.Wait()
	}()
	// Long enough for every poller to have a read in flight, the needs
	// read's koto among them.
	time.Sleep(time.Second)
	if took := stopTimed(stop); took > api.ShutdownLimit {
		t.Errorf("the stop took %s while the pollers ran, want at most %s", took.Round(time.Millisecond), api.ShutdownLimit)
	}
}

// TestStopWithFeeds stops bunki-core while six feeds are told of changes and a
// seventh's reader takes nothing, with a write to it under way.
func TestStopWithFeeds(t *testing.T) {
	e := newSix(t)
	readers := e.feeds(t)
	// Its first line is longer than what the system holds for a reader.
	w := e.works[0]
	for i := range 40 {
		if err := e.reply(w, fmt.Sprintf("long %d %s", i, strings.Repeat("x", 500<<10))); err != nil {
			t.Fatal(err)
		}
	}
	readers[0].until("the long conversation", says(w.task, "long 39"))
	stalled := e.s.openFeed(t, e.cred, window(w.root, w.task))
	defer stalled.Body.Close()

	halt := make(chan struct{})
	var changing sync.WaitGroup
	defer changing.Wait()
	defer close(halt)
	changing.Go(func() {
		for i := 0; ; i++ {
			for _, w := range e.works[1:] {
				if err := e.reply(w, fmt.Sprintf("change %d", i)); err != nil {
					t.Error(err)
					return
				}
			}
			select {
			case <-halt:
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	})
	for i, r := range readers[1:] {
		r.until("a change", says(e.works[i+1].task, "change 2"))
	}
	if took := stopTimed(e.stop); took > api.ShutdownLimit {
		t.Errorf("the stop took %s with feeds open, want at most %s", took.Round(time.Millisecond), api.ShutdownLimit)
	}
}
