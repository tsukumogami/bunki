package api

import (
	"net"
	"net/http"
	"sync"
)

// unusedConns keeps the server's connections that haven't sent a request
// yet, so a stop can close them. net/http's Shutdown waits for every
// connection to go idle, and it counts one in StateNew as busy until it's 5
// seconds old (golang/go#22682), longer than ShutdownLimit. A client leaves
// such connections open as a matter of course: Go's http.Transport keeps a
// connection it dialed for a request that took a pooled one instead, and a
// browser preconnects. One opened under 2 seconds before a stop made the
// drain run out ShutdownLimit and bunki-core exit 1 (bunki#182). They hold
// no work, so closing them loses nothing; a request that is being served
// still drains as before.
type unusedConns struct {
	mu sync.Mutex
	// fresh holds each connection in StateNew.
	fresh map[net.Conn]struct{}
	// stopping is set by closeAll, after which a new connection is closed
	// as soon as the server reports it.
	stopping bool
}

// track is the server's ConnState hook.
func (u *unusedConns) track(c net.Conn, state http.ConnState) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if state != http.StateNew {
		delete(u.fresh, c)
		return
	}
	if u.stopping {
		c.Close()
		return
	}
	if u.fresh == nil {
		u.fresh = map[net.Conn]struct{}{}
	}
	u.fresh[c] = struct{}{}
}

// closeAll closes every connection that hasn't sent a request, and every
// one the server reports from now on. The server registers it to run on
// Shutdown, which has closed the listener by then; a connection accepted
// just before that reaches track afterwards and is closed there.
func (u *unusedConns) closeAll() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.stopping = true
	for c := range u.fresh {
		c.Close()
	}
	clear(u.fresh)
}
