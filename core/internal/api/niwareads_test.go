package api

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// endLag is how long a cancelled fake read takes to end, standing in for
// niwa's process group being killed and reaped.
const endLag = 200 * time.Millisecond

// lingeringList is a task source whose read runs until its context ends and
// then takes endLag more to return.
type lingeringList struct {
	started chan struct{}
	ended   atomic.Bool
}

func (l *lingeringList) Sessions(ctx context.Context, _ tasks.Roots) tasks.SourceResult {
	l.started <- struct{}{}
	<-ctx.Done()
	time.Sleep(endLag)
	l.ended.Store(true)
	return readFailed()
}

// lingeringLineage is the same for the lineage read.
type lingeringLineage struct {
	started chan struct{}
	ended   atomic.Bool
}

func (l *lingeringLineage) Lineage(ctx context.Context, _ string) (niwarun.Result, error) {
	l.started <- struct{}{}
	<-ctx.Done()
	time.Sleep(endLag)
	l.ended.Store(true)
	return niwarun.Result{}, errors.New("niwa didn't finish in time")
}

// waitAfterStop ends life and checks WaitReads returns only once the read
// that ended reports it ended, and within the shutdown limit.
func waitAfterStop(t *testing.T, srv *Server, stop context.CancelFunc, ended *atomic.Bool) {
	t.Helper()
	stop()
	ctx, cancel := context.WithTimeout(context.Background(), ShutdownLimit)
	defer cancel()
	began := time.Now()
	if !srv.WaitReads(ctx) {
		t.Fatalf("WaitReads gave up at the shutdown limit %v", ShutdownLimit)
	}
	if !ended.Load() {
		t.Fatal("WaitReads returned while the cancelled read was still running")
	}
	if took := time.Since(began); took < endLag/2 {
		t.Fatalf("WaitReads returned after %v, before the read could have ended", took)
	}
}

// TestWaitReadsWaitsForACancelledTaskListRead is bunki#59: a task-list read
// whose request has gone, cancelled by the server's context ending, is
// waited for, so bunki-core doesn't exit while its niwa still runs.
func TestWaitReadsWaitsForACancelledTaskListRead(t *testing.T) {
	src := &lingeringList{started: make(chan struct{}, 1)}
	srv := testServer(nil, src, &conversations{}, nil)
	life, stop := context.WithCancel(context.Background())
	h := srv.HTTPServer(life).Handler
	req, gone := context.WithCancel(context.Background())
	answered := serve(req, h, "/api/tasks")
	<-src.started
	// The page that asked goes away; the read runs on apart from it.
	gone()
	<-answered
	waitAfterStop(t, srv, stop, &src.ended)
}

// TestWaitReadsWaitsForACancelledLineageRead is the same for a lineage read.
func TestWaitReadsWaitsForACancelledLineageRead(t *testing.T) {
	reader := &lingeringLineage{started: make(chan struct{}, 1)}
	srv, _ := lineageServer(nil, session("/ws/alpha", "", "s-a"))
	srv.SetLineage(reader)
	life, stop := context.WithCancel(context.Background())
	h := srv.HTTPServer(life).Handler
	req, gone := context.WithCancel(context.Background())
	answered := serve(req, h, lineagePath("/ws/alpha"))
	<-reader.started
	gone()
	<-answered
	waitAfterStop(t, srv, stop, &reader.ended)
}

// TestWaitReadsWithNothingInFlight returns at once.
func TestWaitReadsWithNothingInFlight(t *testing.T) {
	srv := testServer(nil, &lingeringList{started: make(chan struct{}, 1)}, &conversations{}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	began := time.Now()
	if !srv.WaitReads(ctx) {
		t.Fatal("WaitReads with no read in flight gave up")
	}
	if took := time.Since(began); took > 100*time.Millisecond {
		t.Fatalf("WaitReads with no read in flight took %v", took)
	}
}

// TestWaitReadsStopsAtItsLimit shows a read that doesn't end can't hold the
// shutdown past the wait's own context, and that a read counted in while a
// wait is under way is waited for too.
func TestWaitReadsStopsAtItsLimit(t *testing.T) {
	var r niwaReads
	r.begin()
	waited := make(chan bool, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	go func() { waited <- r.wait(ctx) }()
	time.Sleep(50 * time.Millisecond)
	r.begin()
	r.end()
	select {
	case ok := <-waited:
		if ok {
			t.Fatal("the wait said every read ended while one was still in flight")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the wait ran past its context")
	}
	r.end()
	if !r.wait(context.Background()) {
		t.Fatal("the wait gave up with nothing in flight")
	}
}
