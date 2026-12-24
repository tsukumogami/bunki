// Package store holds the one record of what bunki's windows show about
// sessions: entries by key, changed together in commits, and readers that are
// given what changed since they last looked.
//
// It's memory and nothing else: it opens no file, starts no process and reads
// no clock. Its lock is the innermost one in bunki-core, so nothing of a
// caller's runs while it's held, encoding a value included.
package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

// Key names an entry. Its kind, up to the first slash, says which type of
// value it holds.
type Key string

// The kinds of key.
const (
	kindList    = "list"
	kindSession = "session"
	kindTalk    = "talk"
	kindNeeds   = "needs"
	kindRaiser  = "raiser"
	kindSteps   = "steps"
	kindLineage = "lineage"
)

// ListKey is the key of the one List.
const ListKey Key = kindList

// SessionKey is the key of a session. The id here and in the keys below is
// the one the page's routes use, niwa's for the session, or the harness's
// when niwa gives none.
func SessionKey(id string) Key { return kindSession + "/" + Key(id) }

// TalkKey is the key of a session's open conversation.
func TalkKey(id string) Key { return kindTalk + "/" + Key(id) }

// NeedsKey is the key of the needs of the tree the session tops.
func NeedsKey(top string) Key { return kindNeeds + "/" + Key(top) }

// RaiserKey is the key of the wait of a session that raised a need in the tree
// the session top tops. The name is the need's NeedRaiser.Name: keys reach the
// page, so it's never koto's own spelling where that isn't fit to show.
func RaiserKey(top, name string) Key { return kindRaiser + "/" + Key(top) + "/" + Key(name) }

// StepsKey is the key of a session's workflow steps.
func StepsKey(id string) Key { return kindSteps + "/" + Key(id) }

// LineageKey is the key of a workspace's lineage, by its root.
func LineageKey(root string) Key { return kindLineage + "/" + Key(root) }

// split parts a key into its kind and what follows the first slash.
func (k Key) split() (kind, rest string) {
	kind, rest, _ = strings.Cut(string(k), "/")
	return kind, rest
}

// kindOf is the kind of key a value goes under, or empty for a nil value or a
// pointer to one, which no key takes. A new kind also needs its keys in
// covered, or no reader is ever sent one.
func kindOf(v Value) string {
	switch v.(type) {
	case List:
		return kindList
	case Session:
		return kindSession
	case Talk:
		return kindTalk
	case Needs:
		return kindNeeds
	case Raiser:
		return kindRaiser
	case Steps:
		return kindSteps
	case Lineage:
		return kindLineage
	}
	return ""
}

// entry is what the store keeps for a key.
type entry struct {
	value Value

	// seq is the number of the commit that last changed the entry.
	seq uint64

	// encoded is the value's encoding, which the next one is compared with.
	// A conversation's leaves its items out: they're encoded one by one in
	// items.
	encoded []byte
	items   [][]byte

	// changed holds, for each item, the number of the commit that last
	// changed what stands at its position.
	changed []uint64
}

// Store is the record. The zero value isn't usable; New makes one.
type Store struct {
	// mu guards everything below and every Reader's fields.
	mu      sync.Mutex
	seq     uint64
	entries map[Key]*entry

	// news is closed, and another put in its place, when a waiting reader
	// has something to look at.
	news chan struct{}
}

// New makes an empty store.
func New() *Store {
	return &Store{entries: map[Key]*entry{}, news: make(chan struct{})}
}

// Commit puts entries in and takes entries out as one change: a reader gets
// all of it or none. A key in both put and drop is put. An entry whose value
// encodes to the same bytes as the one held is left as it is. When nothing is
// left of the commit, changed is false, no number is spent and no reader
// wakes. seq is the number of the last commit that changed something, this one
// included.
//
// Commit panics on a value under another kind's key and on one that can't be
// encoded, which no window could be sent. Either is a fault in the caller, and
// the store is then as it was.
func (s *Store) Commit(put map[Key]Value, drop []Key) (seq uint64, changed bool) {
	fresh := make(map[Key]*entry, len(put))
	for k, v := range put {
		fresh[k] = encode(k, v)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.seq + 1
	for k, e := range fresh {
		old := s.entries[k]
		if old != nil && old.same(e) {
			continue
		}
		e.seq = next
		e.number(old)
		s.entries[k] = e
		changed = true
	}
	for _, k := range drop {
		if _, kept := fresh[k]; kept || s.entries[k] == nil {
			continue
		}
		delete(s.entries, k)
		changed = true
	}
	if changed {
		s.seq = next
		s.wake()
	}
	return s.seq, changed
}

// Get returns the value held under a key.
func (s *Store) Get(k Key) (Value, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.entries[k]
	if e == nil {
		return nil, false
	}
	return e.value, true
}

// wake has every waiting reader look again. The lock is held.
func (s *Store) wake() {
	close(s.news)
	s.news = make(chan struct{})
}

// encode makes the entry a value would be, without its numbers. It runs with
// no lock held, since a value may hold something with an encoding of its own.
func encode(k Key, v Value) *entry {
	kind, _ := k.split()
	if kind == "" || kindOf(v) != kind {
		panic(fmt.Sprintf("store: %q can't hold a %T", k, v))
	}
	e := &entry{value: v}
	if talk, ok := v.(Talk); ok {
		e.items = make([][]byte, len(talk.Items))
		for i, item := range talk.Items {
			e.items[i] = marshal(k, item)
		}
		talk.Items = nil
		v = talk
	}
	e.encoded = marshal(k, v)
	return e
}

func marshal(k Key, v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("store: the value of %q can't be encoded: %v", k, err))
	}
	return b
}

// same says whether two entries of one key encode to the same bytes.
func (e *entry) same(other *entry) bool {
	if !bytes.Equal(e.encoded, other.encoded) || len(e.items) != len(other.items) {
		return false
	}
	for i := range e.items {
		if !bytes.Equal(e.items[i], other.items[i]) {
			return false
		}
	}
	return true
}

// number gives each item of a conversation the number of the commit that last
// changed its position. A position keeps the old entry's number when the same
// item still stands there. With another start or another record, positions no
// longer compare, so every one is new.
func (e *entry) number(old *entry) {
	talk, ok := e.value.(Talk)
	if !ok {
		return
	}
	e.changed = make([]uint64, len(e.items))
	for i := range e.changed {
		e.changed[i] = e.seq
	}
	if old == nil {
		return
	}
	before := old.value.(Talk)
	if before.Record != talk.Record || !samePlace(before.Start, talk.Start) {
		return
	}
	for i := range min(len(e.items), len(old.items)) {
		if bytes.Equal(e.items[i], old.items[i]) {
			e.changed[i] = old.changed[i]
		}
	}
}

// samePlace says whether two places in a record are the same, no place being
// the same only as no place.
func samePlace(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
