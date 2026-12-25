package api

import (
	"strings"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
)

// RaiserTTL is how long a raiser name stays readable by name after the last
// ok needs read of its top that named it. A page asks for each top's needs in
// cycles of at most 7 seconds (NEEDS_CYCLE_MAX_MS in ui/src/needsPoll.ts)
// and for its raisers' waits every 5. Two reads of one top can be further
// apart than a cycle, since each waits its turn in the cycle's queue, so this
// is over twice the longest cycle: a raiser still shown is normally named
// again within it, one failed needs read included, and one no longer raising
// anything under that top stops being readable soon after. Change the two
// together.
const RaiserTTL = 20 * time.Second

// raiserNames is the raiser-name map: per top task id, each raiser name an
// ok needs read of that top returned, with the time it was last named. It
// is what lets the raiser route read a session no task lists without a page
// naming any session it likes: the route looks the request's name up here
// by equality and hands koto the stored SessionName, which the needs parse
// built from koto's own raised_by, never the request's string. Nothing in it
// is ever shown, and it's kept in memory only.
type raiserNames struct {
	now func() time.Time

	mu    sync.Mutex
	byTop map[string]map[string]raiserSeen
}

// raiserSeen is one recorded name and when it was last named.
type raiserSeen struct {
	name kotorun.SessionName
	at   time.Time
}

func newRaiserNames(now func() time.Time) *raiserNames {
	return &raiserNames{now: now, byTop: map[string]map[string]raiserSeen{}}
}

// record notes names as raisers under top, now. Only the needs route calls
// it, and only with an ok answer's names, so a failed needs read leaves
// what an earlier one recorded to expire on its own. Every entry past
// RaiserTTL is dropped on the way, under any top, so the map holds no more
// than the names of the last RaiserTTL's needs answers.
func (m *raiserNames) record(top string, names []kotorun.SessionName) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	for t, seen := range m.byTop {
		for k, s := range seen {
			if now.Sub(s.at) >= RaiserTTL {
				delete(seen, k)
			}
		}
		if len(seen) == 0 {
			delete(m.byTop, t)
		}
	}
	if len(names) == 0 {
		return
	}
	seen := m.byTop[top]
	if seen == nil {
		seen = map[string]raiserSeen{}
		m.byTop[top] = seen
	}
	for _, n := range names {
		seen[n.Arg()] = raiserSeen{name: n, at: now}
	}
}

// renew keeps the names still readable under top readable for another
// RaiserTTL. The needs route calls it when top's next answer isn't there yet,
// since a page goes on showing the last one's needs, and their raisers'
// waits, until it is.
func (m *raiserNames) renew(top string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	for k, s := range m.byTop[top] {
		if now.Sub(s.at) < RaiserTTL {
			m.byTop[top][k] = raiserSeen{name: s.name, at: now}
		}
	}
}

// lookup returns the SessionName recorded under top whose name equals name,
// while it was last named less than RaiserTTL ago. A name recorded only
// under another top isn't found: a page reads a raiser under the tree that
// owns the need, and a top's needs answer authorizes reads for its tree
// alone.
func (m *raiserNames) lookup(top, name string) (kotorun.SessionName, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.byTop[top][name]
	if !ok || m.now().Sub(s.at) >= RaiserTTL {
		return kotorun.SessionName{}, false
	}
	return s.name, true
}

// raiserKey is the single-flight key of the by-name read of name under
// top, in waitReads beside the harness reads' keys. A harness key is a
// HarnessID's Arg(), letters, digits, '_' and '-' only, so a key holding a
// NUL can't be one; and neither a task id nor a session name holds a NUL,
// so two tops' reads of one name, each authorized by its own needs answer,
// never share a key across that boundary.
func raiserKey(top, name string) string {
	return "raiser\x00" + top + "\x00" + name
}

// raiserOf is the session name in a raiserKey, and false for any other key.
func raiserOf(key string) (string, bool) {
	if !strings.HasPrefix(key, "raiser\x00") {
		return "", false
	}
	return key[strings.LastIndexByte(key, 0)+1:], true
}
