package api

import (
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
)

// closed reports whether c's own end has been closed: a write on a closed
// pipe end fails with io.ErrClosedPipe at once.
func closed(c net.Conn) bool {
	_, err := c.Write([]byte("x"))
	return errors.Is(err, io.ErrClosedPipe)
}

// pipe returns the server's end of a new connection; the client's end is
// drained so a write on the server's end never blocks.
func pipe(t *testing.T) net.Conn {
	t.Helper()
	server, client := net.Pipe()
	go func() { _, _ = io.Copy(io.Discard, client) }()
	t.Cleanup(func() {
		server.Close()
		client.Close()
	})
	return server
}

// TestUnusedConnsCloseOnlyFresh checks the stop closes the connections
// that haven't sent a request and leaves the rest to Shutdown's drain: one
// serving a request, one idle, which Shutdown closes itself, and one that
// went from new to active before the stop.
func TestUnusedConnsCloseOnlyFresh(t *testing.T) {
	var u unusedConns
	fresh, active, idle, served := pipe(t), pipe(t), pipe(t), pipe(t)
	for _, c := range []net.Conn{fresh, active, idle, served} {
		u.track(c, http.StateNew)
	}
	u.track(active, http.StateActive)
	u.track(idle, http.StateActive)
	u.track(idle, http.StateIdle)
	u.track(served, http.StateActive)
	u.track(served, http.StateClosed)

	u.closeAll()
	if !closed(fresh) {
		t.Error("the connection that sent no request is still open after the stop")
	}
	for name, c := range map[string]net.Conn{"active": active, "idle": idle} {
		if closed(c) {
			t.Errorf("the %s connection was closed by the stop, want it left to Shutdown", name)
		}
	}
	if len(u.fresh) != 0 {
		t.Errorf("%d connections still kept after the stop", len(u.fresh))
	}
}

// TestUnusedConnsCloseLateArrival checks a connection the server reports
// after the stop began, accepted just before the listener closed, is
// closed at once rather than kept.
func TestUnusedConnsCloseLateArrival(t *testing.T) {
	var u unusedConns
	u.closeAll()
	late := pipe(t)
	u.track(late, http.StateNew)
	if !closed(late) {
		t.Error("a connection reported after the stop began is still open")
	}
	if len(u.fresh) != 0 {
		t.Errorf("%d connections kept after the stop", len(u.fresh))
	}
}
