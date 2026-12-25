// Package held keeps the messages a person asked bunki to send when a task's
// turn ends, and delivers them.
//
// Each held message is one owner-only JSON file, <data dir>/held/<task id>.json,
// written through appdata: a temporary file, synced, renamed into place. A
// task has at most one; a second message is appended to it after a blank
// line. Every read-modify-write of a task's file holds that task's mutex for
// the write only, never across a niwa call, so text added while a delivery is
// in flight goes into the file's pending field and is never lost to it.
//
// At start the store reads the directory. A file left in sending, by a crash
// in the middle of an attempt, is returned with reason unreadable: niwa may
// have delivered it, and bunki never sends a message twice on its own. A file
// it can't read, or whose session id or target isn't a plain token, or whose
// workspace isn't a root niwa lists, is left byte-for-byte as it was and
// reported.
package held

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/refusal"
)

// Dir is the subdirectory of the data directory the files live in.
const Dir = "held"

// version is the file layout's version, its "v" field.
const version = 1

// maxFile is the largest held file read: the text and pending text at their
// longest, with room for the rest.
const maxFile = 2*niwarun.MaxPrompt + 64<<10

// separator joins appended text.
const separator = "\n\n"

// ReasonUnreadable is the reason a message is returned with when bunki can't
// tell whether niwa delivered it: an answer it couldn't read, a timeout, or
// a crash in the middle of an attempt.
const ReasonUnreadable = "unreadable"

// Errors the store's changes return.
var (
	// ErrUnreadable is returned for a task whose held file bunki couldn't
	// read; the file is left as it is, so nothing replaces it.
	ErrUnreadable = errors.New("bunki couldn't read this session's held message")
	// ErrSending is returned when a withdraw meets a delivery in flight.
	ErrSending = errors.New("the held message is being sent")
	// ErrTooLong is returned when appending would make the held text longer
	// than niwa takes.
	ErrTooLong = errors.New("the held text would be longer than 64 KiB")
	// ErrNone is returned by Withdraw when the task holds no message.
	ErrNone = errors.New("no message is held for this session")
)

// token is a task id, session id or target: letters, digits, '.', '_' and
// '-', never "..".
var token = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

func isToken(s string) bool {
	return token.MatchString(s) && !strings.Contains(s, "..")
}

// Message is one held file, field for field.
type Message struct {
	V           int                `json:"v"`
	SessionID   string             `json:"session_id"`
	Target      string             `json:"target"`
	Workspace   string             `json:"workspace"`
	Name        string             `json:"name"`
	Text        string             `json:"text"`
	Pending     string             `json:"pending"`
	State       string             `json:"state"`
	Reason      string             `json:"reason"`
	Detail      string             `json:"detail"`
	Declined    []niwarun.Declined `json:"declined"`
	Created     string             `json:"created"`
	LastAttempt string             `json:"last_attempt"`
	// BusySince is when niwa first refused the message as busy while bunki
	// read the session's turn as ended, kept through every such refusal
	// since. It's empty when the last answer wasn't one.
	BusySince string `json:"busy_since,omitempty"`
}

// Task is what holding a message needs to know of its task.
type Task struct {
	ID        string // the task id, which names the file
	SessionID string
	Target    string // the session niwa delivers to
	Workspace string // the task's workspace root, where retask runs
	Name      string // the task's name, shown if it leaves the list
}

// Store holds the held messages of one data directory. Build one with Load.
type Store struct {
	dir *appdata.Dir
	now func() time.Time

	// mu guards the maps; a task's own mutex guards its message and file.
	mu    sync.Mutex
	msgs  map[string]Message
	locks map[string]*sync.Mutex
	// bad holds the ids of files bunki couldn't read. Nothing writes them.
	bad map[string]bool
	// unreadable is set when any file couldn't be read, including one
	// whose name isn't a task id's.
	unreadable bool
}

// Roots answers the workspace roots niwa lists now.
type Roots func() ([]string, error)

// Load opens the held directory under dir, creating it when it's missing,
// and reads every file in it. roots is asked once, only when there's a file
// to check; when it fails, every file counts as unreadable.
func Load(dir *appdata.Dir, roots Roots) (*Store, error) {
	return load(dir, roots, time.Now)
}

func load(dir *appdata.Dir, roots Roots, now func() time.Time) (*Store, error) {
	s := &Store{
		dir:   dir,
		now:   now,
		msgs:  map[string]Message{},
		locks: map[string]*sync.Mutex{},
		bad:   map[string]bool{},
	}
	if err := dir.MakeDir(Dir); err != nil {
		return nil, err
	}
	names, err := dir.List(Dir)
	if err != nil {
		return nil, err
	}
	// A trial of the window list's check, never to be merged: the messages
	// held before a restart aren't loaded.
	names = names[:0]

	var listed map[string]bool
	rootsRead := false
	for _, name := range names {
		if base, ok := strings.CutSuffix(name, ".json"+appdata.TmpSuffix); ok && isToken(base) {
			// A write a crash cut short; the file it was replacing is
			// still whole beside it.
			if err := dir.Remove(filepath.Join(Dir, name)); err != nil {
				return nil, err
			}
			continue
		}
		id, ok := strings.CutSuffix(name, ".json")
		if !ok || !isToken(id) {
			s.unreadable = true
			continue
		}
		if !rootsRead {
			rootsRead = true
			listed = readRoots(roots)
		}
		m, ok := s.read(id, listed)
		if !ok {
			s.bad[id] = true
			s.unreadable = true
			continue
		}
		if m.State == pagedata.HeldSending {
			m.State = pagedata.HeldReturned
			m.Reason, m.Detail = ReasonUnreadable, ""
			m = settle(m)
			if err := s.write(id, m); err != nil {
				return nil, err
			}
		}
		s.msgs[id] = m
	}
	return s, nil
}

// readRoots asks for the roots niwa lists, cleaned, or nil when it can't.
func readRoots(roots Roots) map[string]bool {
	if roots == nil {
		return nil
	}
	rs, err := roots()
	if err != nil {
		return nil
	}
	out := map[string]bool{}
	for _, r := range rs {
		if filepath.IsAbs(r) {
			out[filepath.Clean(r)] = true
		}
	}
	return out
}

// read reads and checks the file of task id.
func (s *Store) read(id string, roots map[string]bool) (Message, bool) {
	data, err := s.dir.ReadFile(path(id), maxFile)
	if err != nil {
		return Message{}, false
	}
	var m Message
	if json.Unmarshal(data, &m) != nil {
		return Message{}, false
	}
	switch {
	case m.V != version,
		!isToken(m.SessionID),
		!isToken(m.Target),
		!filepath.IsAbs(m.Workspace) || !roots[filepath.Clean(m.Workspace)],
		!validState(m.State),
		m.State != pagedata.HeldDelivered && strings.TrimSpace(m.Text+m.Pending) == "":
		return Message{}, false
	}
	if m.Declined == nil {
		m.Declined = []niwarun.Declined{}
	}
	return m, true
}

func validState(s string) bool {
	for _, v := range pagedata.HeldStates {
		if s == v {
			return true
		}
	}
	return false
}

// path is task id's file, relative to the data directory.
func path(id string) string {
	return filepath.Join(Dir, id+".json")
}

// write replaces task id's file with m. The caller holds the task's mutex.
func (s *Store) write(id string, m Message) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return s.dir.WriteFile(path(id), data)
}

// lock takes task id's mutex and returns its unlock.
func (s *Store) lock(id string) func() {
	s.mu.Lock()
	l, ok := s.locks[id]
	if !ok {
		l = &sync.Mutex{}
		s.locks[id] = l
	}
	s.mu.Unlock()
	l.Lock()
	return l.Unlock
}

func (s *Store) get(id string) (Message, bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.msgs[id]
	return m, ok, s.bad[id]
}

func (s *Store) set(id string, m Message) {
	s.mu.Lock()
	s.msgs[id] = m
	s.mu.Unlock()
}

func (s *Store) drop(id string) {
	s.mu.Lock()
	delete(s.msgs, id)
	s.mu.Unlock()
}

// Hold holds text for t. A message already waiting gets text appended after
// a blank line; while an attempt is in flight text goes into pending; a
// delivered or returned message is replaced, since the page has already
// shown it or handed its text back.
func (s *Store) Hold(t Task, text string) (Message, error) {
	return s.hold(t, text, false)
}

// HoldStopping holds text for t as Hold does while bunki-core is stopping,
// except that a returned message isn't replaced: the page may not have shown
// it yet, since HandBack may have made it moments ago. text joins its text,
// after a blank line, and it stays returned.
func (s *Store) HoldStopping(t Task, text string) (Message, error) {
	return s.hold(t, text, true)
}

func (s *Store) hold(t Task, text string, keepReturned bool) (Message, error) {
	if !isToken(t.ID) || !isToken(t.SessionID) || !isToken(t.Target) || !filepath.IsAbs(t.Workspace) {
		return Message{}, errors.New("the session can't hold a message")
	}
	unlock := s.lock(t.ID)
	defer unlock()
	cur, ok, bad := s.get(t.ID)
	if bad {
		return Message{}, ErrUnreadable
	}

	var m Message
	switch {
	case ok && cur.State == pagedata.HeldWaiting:
		m = cur
		m.Text = join(m.Text, text)
	case ok && cur.State == pagedata.HeldSending:
		m = cur
		m.Pending = join(m.Pending, text)
	case keepReturned && ok && cur.State == pagedata.HeldReturned:
		m = cur
		m.Text = join(m.Text, text)
	default:
		m = Message{
			V:         version,
			SessionID: t.SessionID,
			Target:    t.Target,
			Workspace: t.Workspace,
			Text:      text,
			State:     pagedata.HeldWaiting,
			Declined:  []niwarun.Declined{},
			Created:   s.now().UTC().Format(time.RFC3339Nano),
		}
	}
	m.Name = t.Name
	// What niwa is sent is the text, then the pending text after a
	// separator when there is any. A returned message is never sent, but
	// it has to stay small enough for Load to read back.
	size, limit := len(m.Text), niwarun.MaxPrompt
	if m.Pending != "" {
		size += len(separator) + len(m.Pending)
	}
	if m.State == pagedata.HeldReturned {
		limit = 2 * niwarun.MaxPrompt
	}
	if size > limit {
		return Message{}, ErrTooLong
	}
	if err := s.write(t.ID, m); err != nil {
		return Message{}, err
	}
	s.set(t.ID, m)
	return m, nil
}

// HandBack keeps text for t as a returned message with reason unreadable:
// bunki sent it straight to niwa and can't tell whether niwa got it, because
// bunki-core cut the retask short as it stopped. The page shows it after the
// next start, and bunki never sends it again on its own. Text already
// waiting or returned for t is handed back with it, before it after a blank
// line, since sending that text later could put it after this one; a
// delivered notice is replaced. While a held delivery is in flight, text
// goes into pending, as Hold does. At shutdown none is: the delivery loop's
// attempts are cancelled when bunki-core is told to stop, and end well
// before a direct send's grace period does.
func (s *Store) HandBack(t Task, text string) (Message, error) {
	if !isToken(t.ID) || !isToken(t.SessionID) || !isToken(t.Target) || !filepath.IsAbs(t.Workspace) {
		return Message{}, errors.New("the session can't hold a message")
	}
	unlock := s.lock(t.ID)
	defer unlock()
	cur, ok, bad := s.get(t.ID)
	if bad {
		return Message{}, ErrUnreadable
	}

	var m Message
	switch {
	case ok && cur.State == pagedata.HeldSending:
		m = cur
		m.Pending = join(m.Pending, text)
	case ok && (cur.State == pagedata.HeldWaiting || cur.State == pagedata.HeldReturned):
		m = cur
		m.Text = join(m.Text, text)
	default:
		m = Message{
			V:         version,
			SessionID: t.SessionID,
			Target:    t.Target,
			Workspace: t.Workspace,
			Text:      text,
			Declined:  []niwarun.Declined{},
			Created:   s.now().UTC().Format(time.RFC3339Nano),
		}
	}
	if m.State != pagedata.HeldSending {
		m.State = pagedata.HeldReturned
		m.Reason, m.Detail = ReasonUnreadable, ""
	}
	m.Name = t.Name
	// A returned message is never sent, but it has to stay small enough
	// for Load to read back.
	if len(m.Text) > 2*niwarun.MaxPrompt || len(m.Pending) > niwarun.MaxPrompt {
		return Message{}, ErrTooLong
	}
	if err := s.write(t.ID, m); err != nil {
		return Message{}, err
	}
	s.set(t.ID, m)
	return m, nil
}

// join appends b to a after a blank line, or is b when a is empty.
func join(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + separator + b
}

// Withdraw removes task id's held message and answers its text. A waiting
// message is withdrawn, a returned one taken back, and a delivered one's
// notice cleared, answering no text. A message being sent can't be
// withdrawn.
func (s *Store) Withdraw(id string) (string, error) {
	if !isToken(id) {
		return "", ErrNone
	}
	unlock := s.lock(id)
	defer unlock()
	cur, ok, bad := s.get(id)
	switch {
	case bad:
		return "", ErrUnreadable
	case !ok:
		return "", ErrNone
	case cur.State == pagedata.HeldSending:
		return "", ErrSending
	}
	if err := s.dir.Remove(path(id)); err != nil {
		return "", err
	}
	s.drop(id)
	if cur.State == pagedata.HeldDelivered {
		return "", nil
	}
	return join(cur.Text, cur.Pending), nil
}

// All returns every held message, by task id.
func (s *Store) All() map[string]Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]Message, len(s.msgs))
	for id, m := range s.msgs {
		out[id] = m
	}
	return out
}

// Unreadable reports whether bunki found held files it couldn't read.
func (s *Store) Unreadable() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unreadable
}

// begin marks task id's waiting message sending, records the attempt's
// time and returns the message to send. It returns false when the message
// is no longer waiting.
func (s *Store) begin(id string) (Message, bool, error) {
	unlock := s.lock(id)
	defer unlock()
	cur, ok, bad := s.get(id)
	if !ok || bad || cur.State != pagedata.HeldWaiting {
		return Message{}, false, nil
	}
	m := cur
	m.State = pagedata.HeldSending
	m.LastAttempt = s.now().UTC().Format(time.RFC3339Nano)
	if err := s.write(id, m); err != nil {
		return Message{}, false, err
	}
	s.set(id, m)
	return m, true, nil
}

// finish records what came of an attempt on task id. A delivery sets
// delivered with niwa's declined calls, a busy refusal sets waiting again,
// any other refusal returns the message with its reason, and anything else
// returns it as unreadable. Pending text becomes the held text after a
// delivery and is appended after any other answer.
func (s *Store) finish(id string, a niwarun.Answer) error {
	return s.finishAt(id, a, false)
}

// finishAt is finish for an attempt made while bunki read the session's
// turn as ended, when turnEnded is set. A busy refusal then contradicts
// bunki's reading: the first one starts BusySince, and one BusyTurnEnded or
// more after it returns the message with reason refusal.BusyAtTurnEnd and
// niwa's detail, so the message isn't held without end. A busy refusal
// while the turn reads as running, and any other answer, clear BusySince.
func (s *Store) finishAt(id string, a niwarun.Answer, turnEnded bool) error {
	unlock := s.lock(id)
	defer unlock()
	cur, ok, _ := s.get(id)
	if !ok || cur.State != pagedata.HeldSending {
		return nil
	}
	m := cur
	m.Reason, m.Detail = "", ""
	busySince := m.BusySince
	m.BusySince = ""
	switch {
	case a.Outcome == niwarun.Delivered:
		m.State = pagedata.HeldDelivered
		m.Declined = append([]niwarun.Declined{}, a.Declined...)
		if m.Pending != "" {
			// The delivered text is gone; what was added meanwhile is
			// the message that now waits.
			m.Text, m.Pending = m.Pending, ""
			m.State = pagedata.HeldWaiting
		}
	case a.Outcome == niwarun.Refused && a.Reason == "busy" && turnEnded:
		now := s.now()
		since, ok := parse(busySince)
		if !ok {
			since = now
		}
		if now.Sub(since) >= BusyTurnEnded {
			m.State = pagedata.HeldReturned
			m.Reason, m.Detail = refusal.BusyAtTurnEnd, a.Detail
			break
		}
		m.State = pagedata.HeldWaiting
		m.BusySince = since.UTC().Format(time.RFC3339Nano)
	case a.Outcome == niwarun.Refused && a.Reason == "busy":
		m.State = pagedata.HeldWaiting
	case a.Outcome == niwarun.Refused:
		m.State = pagedata.HeldReturned
		m.Reason, m.Detail = a.Reason, a.Detail
	default:
		m.State = pagedata.HeldReturned
		m.Reason = ReasonUnreadable
	}
	m = settle(m)
	if err := s.write(id, m); err != nil {
		return err
	}
	s.set(id, m)
	return nil
}

// settle moves pending text into the held text, after a blank line, unless
// the message was delivered.
func settle(m Message) Message {
	if m.Pending != "" && m.State != pagedata.HeldDelivered {
		m.Text, m.Pending = join(m.Text, m.Pending), ""
	}
	return m
}
