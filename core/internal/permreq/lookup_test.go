package permreq

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// unlisted is a table whose lookup waits for a session to be listed.
type unlisted struct {
	*Table
	path string

	mu      sync.Mutex
	listed  map[string]string
	waiting int
	moved   bool
	asked   int
}

// newUnlisted serves one that has no session listed yet, and gives a request
// limit to find its own.
func newUnlisted(t *testing.T, limit time.Duration) *unlisted {
	t.Helper()
	dir, err := os.MkdirTemp("", "permreq")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	u := &unlisted{path: filepath.Join(dir, "hook.sock"), listed: map[string]string{}}
	ln, err := net.Listen("unix", u.path)
	if err != nil {
		t.Fatal(err)
	}
	u.Table = New(u.look, 0)
	u.lookupLimit = limit
	u.SetMovedOn(func(string) bool {
		u.mu.Lock()
		defer u.mu.Unlock()
		u.asked++
		return u.moved
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		u.Serve(ctx, ln)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return u
}

func (u *unlisted) look(ctx context.Context, session string) (string, bool) {
	u.with(func() { u.waiting++ })
	defer u.with(func() { u.waiting-- })
	for {
		var id string
		u.with(func() { id = u.listed[session] })
		if id != "" {
			return id, true
		}
		select {
		case <-time.After(5 * time.Millisecond):
		case <-ctx.Done():
			return "", false
		}
	}
}

func (u *unlisted) with(do func()) {
	u.mu.Lock()
	defer u.mu.Unlock()
	do()
}

// waitLookups waits until n lookups are under way.
func (u *unlisted) waitLookups(t *testing.T, n int) {
	t.Helper()
	got := 0
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if u.with(func() { got = u.waiting }); got == n {
			return
		}
	}
	t.Fatalf("%d lookups are under way, want %d", got, n)
}

// wantNothingLeft waits until no connection is open, and fails unless the table
// then holds nothing and never held anything.
func (u *unlisted) wantNothingLeft(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		u.Table.mu.Lock()
		conns, searches, held := len(u.conns), len(u.searches), len(u.bySession)
		u.Table.mu.Unlock()
		if conns+searches+held+len(u.slots) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d connections, %d lookups, %d requests and %d slots are left, want none", conns, searches, held, len(u.slots))
		}
		time.Sleep(5 * time.Millisecond)
	}
	if n := u.Changes(); n != 0 {
		t.Errorf("the count of changes is %d, want 0: no request was ever held", n)
	}
}

// noCardOnceListed lists s1 and fails if a card shows for it in the time after.
func (u *unlisted) noCardOnceListed(t *testing.T) {
	t.Helper()
	u.with(func() { u.listed["s1"] = "d1" })
	for until := time.Now().Add(300 * time.Millisecond); time.Now().Before(until); time.Sleep(5 * time.Millisecond) {
		if c := u.Card("d1"); c != nil {
			t.Fatalf("card %+v shows for a request that's over", c)
		}
	}
}

// A hook that goes away while its session is looked up ends the lookup. Nothing
// is left behind, and no card shows once the session is listed.
func TestHookGoneDuringLookup(t *testing.T) {
	u := newUnlisted(t, time.Minute)
	conn := raise(t, u.path, "s1", "Bash", `{"command":"ls"}`)
	u.waitLookups(t, 1)
	_ = conn.Close()
	u.waitLookups(t, 0)
	u.wantNothingLeft(t)
	u.noCardOnceListed(t)
	u.wantNothingLeft(t)
}

// A request whose session isn't listed in time goes back, with nothing written.
func TestLookupLimit(t *testing.T) {
	const limit = 200 * time.Millisecond
	u := newUnlisted(t, limit)
	began := time.Now()
	conn := raise(t, u.path, "s1", "Bash", `{"command":"ls"}`)
	if got := readAnswer(t, conn); got != "" {
		t.Errorf("the hook read %q, want nothing", got)
	}
	if took := time.Since(began); took < limit {
		t.Errorf("the request went back after %s, want no sooner than %s", took, limit)
	}
	u.wantNothingLeft(t)
	u.noCardOnceListed(t)
	if LookupLimit != 30*time.Second {
		t.Errorf("a request waits %s for its session, and the notes say 30s", LookupLimit)
	}
}

// The harness leaves the hook running when the person answers in the terminal,
// so the session's record tells: with the wait over, no card shows. A record
// still in the wait, and one out of it for only a moment, gives the card.
func TestAnsweredInTerminalDuringLookup(t *testing.T) {
	for _, c := range []struct {
		name        string
		first, then bool
		card        bool
	}{
		{"answered", true, true, false},
		{"still waiting", false, false, true},
		{"out of the wait for a moment", true, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			u := newUnlisted(t, time.Minute)
			u.with(func() { u.moved = c.first })
			conn := raise(t, u.path, "s1", "Bash", `{"command":"ls"}`)
			u.waitLookups(t, 1)
			// The record can trail the hook by a moment, so it's not asked
			// about a request that found its session sooner.
			time.Sleep(ReadingGap + 100*time.Millisecond)
			u.with(func() { u.listed["s1"] = "d1" })
			u.waitLookups(t, 0)
			if c.first {
				for asked := 0; asked == 0; time.Sleep(time.Millisecond) {
					u.with(func() { asked = u.asked })
				}
				u.with(func() { u.moved = c.then })
			}
			if c.card {
				waitCard(t, u.Table, "d1")
				return
			}
			if got := readAnswer(t, conn); got != "" {
				t.Errorf("the hook read %q, want nothing", got)
			}
			u.wantNothingLeft(t)
			u.noCardOnceListed(t)
		})
	}
}

// A request found at once isn't checked against the record, which may not show
// its wait yet.
func TestQuickLookupKeepsItsCard(t *testing.T) {
	u := newUnlisted(t, time.Minute)
	u.with(func() { u.listed["s1"], u.moved = "d1", true })
	raise(t, u.path, "s1", "Bash", `{"command":"ls"}`)
	waitCard(t, u.Table, "d1")
	if u.with(func() {}); u.asked != 0 {
		t.Errorf("the record was asked about %d times, want none", u.asked)
	}
}

// A session that asks again while its first request is looked up was answered in
// the terminal, so the first goes back and the card is the second's.
func TestNewerRequestDuringLookup(t *testing.T) {
	u := newUnlisted(t, time.Minute)
	first := raise(t, u.path, "s1", "Bash", `{"command":"ls"}`)
	u.waitLookups(t, 1)
	other := raise(t, u.path, "s2", "Bash", `{"command":"id"}`)
	u.waitLookups(t, 2)
	raise(t, u.path, "s1", "Bash", `{"command":"pwd"}`)
	if got := readAnswer(t, first); got != "" {
		t.Errorf("the first request's hook read %q, want nothing", got)
	}
	u.waitLookups(t, 2)
	u.with(func() { u.listed["s1"], u.listed["s2"] = "d1", "d2" })
	waitCard(t, u.Table, "d1")
	if c := u.Card("d1"); c == nil || c.Text != "pwd" {
		t.Errorf("the card is %+v, want the second request's", c)
	}
	waitCard(t, u.Table, "d2")
	_ = other
}

// The standing time counts from when the request came, not from when its session
// was found, so bunki always gives up before the hook does.
func TestStandingTimeCountsTheLookup(t *testing.T) {
	t.Parallel()
	const standing, lookedUp = 8 * time.Second, 4 * time.Second
	u := newUnlisted(t, time.Minute)
	u.standing = standing
	conn := raise(t, u.path, "s1", "Bash", `{"command":"ls"}`)
	u.waitLookups(t, 1)
	time.Sleep(lookedUp)
	u.with(func() { u.listed["s1"] = "d1" })
	waitCard(t, u.Table, "d1")
	held := time.Now()
	_ = conn.SetReadDeadline(held.Add(2 * standing))
	if got, err := io.ReadAll(conn); err != nil || len(got) != 0 {
		t.Errorf("the hook read %q (%v), want nothing", got, err)
	}
	// 4 seconds are left at most; the full standing time would be 8.
	if took := time.Since(held); took > standing-time.Second {
		t.Errorf("the request was held %s after a lookup of %s, want %s in all", took, lookedUp, standing)
	}
}
