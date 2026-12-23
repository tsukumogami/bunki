package child

import (
	"bytes"
	"sync"
)

// splitter is a writer that cuts what it's given into lines. It never blocks
// the process whose output it takes.
type splitter struct {
	max  int
	line func([]byte) // called with each line that isn't empty, or nil for one longer than max
	buf  []byte
	over bool // the line being read is already too long
}

func (s *splitter) Write(b []byte) (int, error) {
	n := len(b)
	for {
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			s.add(b)
			return n, nil
		}
		s.add(b[:i])
		s.flush()
		b = b[i+1:]
	}
}

func (s *splitter) add(b []byte) {
	if s.over = s.over || len(s.buf)+len(b) > s.max; s.over {
		s.buf = nil
		return
	}
	s.buf = append(s.buf, b...)
}

// flush ends the line being read.
func (s *splitter) flush() {
	line, over := bytes.TrimSpace(s.buf), s.over
	switch {
	case over:
		s.line(nil)
	case len(line) > 0:
		s.line(line)
	}
	s.buf, s.over = s.buf[:0], false
}

// mailbox passes values on in order and never makes the sender wait.
type mailbox[T any] struct {
	out chan T

	mu     sync.Mutex
	items  []T
	closed bool
	wake   chan struct{}
}

func newMailbox[T any]() *mailbox[T] {
	return &mailbox[T]{out: make(chan T), wake: make(chan struct{}, 1)}
}

// put adds v. After close it does nothing.
func (m *mailbox[T]) put(v T) {
	m.mu.Lock()
	if !m.closed {
		m.items = append(m.items, v)
	}
	m.mu.Unlock()
	m.nudge()
}

// close ends out once everything put so far has been taken.
func (m *mailbox[T]) close() {
	m.mu.Lock()
	m.closed = true
	m.mu.Unlock()
	m.nudge()
}

func (m *mailbox[T]) nudge() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// run moves values to out until close.
func (m *mailbox[T]) run() {
	defer close(m.out)
	for {
		m.mu.Lock()
		items, closed := m.items, m.closed
		m.items = nil
		m.mu.Unlock()
		for _, v := range items {
			m.out <- v
		}
		if closed {
			return
		}
		if len(items) == 0 {
			<-m.wake
		}
	}
}
