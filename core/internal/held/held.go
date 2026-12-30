// Package held keeps the messages a person asked bunki to send when a task's
// turn ends, and delivers them.
//
// Each task's held messages are one owner-only JSON file, <data dir>/held/<task
// id>.json, written through appdata: a temporary file, synced, renamed into
// place. A task has at most two: one held for its turn's end, waiting, being
// sent or delivered, and one bunki handed back, which it never sends by
// itself. Each has an id. Text held while a message waits is appended to it
// after a blank line, under the id it has. Text handed back while an earlier
// one is still there joins it under a new id, so taking the earlier one out
// by its id never takes text the asker hasn't seen. Every read-modify-write
// of a task's file holds that task's mutex for the write only, never across a
// niwa call, so text added while a delivery is in flight goes into the file's
// pending field and is never lost to it.
//
// At start the store reads the directory. A message left in sending, by a
// crash in the middle of an attempt, is returned with reason unreadable: niwa
// may have delivered it, and bunki never sends a message twice on its own. A
// file it can't read, or whose session id or target isn't a plain token, or
// whose workspace isn't a root niwa lists, is left byte-for-byte as it was and
// reported.
package held

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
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

// version is the "v" field of a file with one message, and versionBoth of one
// with a returned message beside the held one. A bunki from before there were
// two reads the first as it always did, and leaves the second alone.
const (
	version     = 1
	versionBoth = 2
)

// maxReturned is the longest a returned message's text may be for bunki to
// take new text for its task, held or sent straight. One already held is
// still delivered. What's handed back can pass it: a send cut short has
// nobody left to refuse it to, and a refused delivery was taken before.
const maxReturned = 2 * niwarun.MaxPrompt

// MaxOnTheWay is the most text one task's direct sends hold between them
// while niwa has yet to answer them (see Reserve).
const MaxOnTheWay = 1 << 20

// maxFile is the largest held file read. At its longest a file has a returned
// message of maxReturned, one held message that joined it or is beside it, and
// every send on its way: under 1.25 MiB of text. JSON writes a byte of text in
// at most six, which makes 7.5 MiB, and the rest is room for separators,
// niwa's detail, declined calls and refused texts whose page had gone
// (HandBackRefused), which nothing counts.
const maxFile = 16 << 20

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
	// ErrSending is returned when the message to take out is being sent.
	ErrSending = errors.New("the held message is being sent")
	// ErrTooLong is returned when the held text would be longer than niwa
	// takes, when text would make the returned one longer than maxReturned,
	// and for any new text while the returned one is longer than that. The
	// words are the first case's in each.
	ErrTooLong = errors.New("the held text would be longer than 64 KiB")
	// ErrOnTheWay is returned by Reserve when the task's direct sends would
	// hold more than MaxOnTheWay.
	ErrOnTheWay = errors.New("the messages on their way to this session would be longer than 1 MiB")
	// ErrNone is returned by Withdraw when the task holds no message.
	ErrNone = errors.New("no message is held for this session")
	// ErrNoSuch is returned by WithdrawMessage when neither of the task's
	// messages has the id.
	ErrNoSuch = errors.New("no message with that id is held for this session")
)

// token is a task id, session id or target: letters, digits, '.', '_' and
// '-', never "..".
var token = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

func isToken(s string) bool {
	return token.MatchString(s) && !strings.Contains(s, "..")
}

// messageID is a message's id, as newID makes it.
var messageID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// newID makes a message's id.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // it never fails: it ends the program instead
	return hex.EncodeToString(b[:])
}

// Message is one message as its file has it, field for field.
type Message struct {
	V           int                `json:"v"`
	ID          string             `json:"id"`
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
	// BusySince is when niwa began to refuse the message as busy while bunki
	// read the session's turn as ended. A spell without attempts starts it
	// again (see refusedSince). It's empty when the last answer wasn't such a
	// refusal.
	BusySince string `json:"busy_since,omitempty"`
	// LockedSince is the same for a refusal with concurrency, whatever the
	// session's turn reads as.
	LockedSince string `json:"locked_since,omitempty"`
	// RefusedLast is when niwa last gave the refusal whose start BusySince or
	// LockedSince holds, and empty when both are. When the next attempt begins
	// more than RefusalGap later, a refusal of it sets that start anew.
	RefusedLast string `json:"refused_last,omitempty"`
	// Unsaved is set on a returned message whose text is only in memory, its
	// file unreadable or not written, so a restart loses it.
	Unsaved bool `json:"-"`
}

// There reports whether m is a message and not the empty value that stands
// for none.
func (m Message) There() bool { return m.State != "" }

// Kept is what a task's file holds: the message held for its turn's end and
// the one bunki handed back. Either may be the zero Message, for none. A file
// always has one, so put removes the file of a Kept with neither.
type Kept struct {
	Held     Message
	Returned Message
}

// file is a held file. Its own fields are the held message's, or the returned
// one's when that's the only one; Returned is the returned message beside a
// held one.
type file struct {
	Message
	Returned *Message `json:"returned,omitempty"`
}

// Task is what holding a message needs to know of its task.
type Task struct {
	ID        string // the task id, which names the file
	SessionID string
	Target    string // the session niwa delivers to
	Workspace string // the task's workspace root, where retask runs
	Name      string // the task's name, shown if it leaves the list
}

func (t Task) valid() bool {
	return isToken(t.ID) && isToken(t.SessionID) && isToken(t.Target) && filepath.IsAbs(t.Workspace)
}

// errBadTask is returned for a task that isn't valid.
var errBadTask = errors.New("the session can't hold a message")

// Store holds the held messages of one data directory. Build one with Load.
type Store struct {
	dir *appdata.Dir
	now func() time.Time

	// mu guards the maps; a task's own mutex guards its messages and file.
	mu    sync.Mutex
	msgs  map[string]Kept
	locks map[string]*sync.Mutex
	// onTheWay is the bytes of text each task's direct sends hold.
	onTheWay map[string]int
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
		dir:      dir,
		now:      now,
		msgs:     map[string]Kept{},
		locks:    map[string]*sync.Mutex{},
		onTheWay: map[string]int{},
		bad:      map[string]bool{},
	}
	if err := dir.MakeDir(Dir); err != nil {
		return nil, err
	}
	names, err := dir.List(Dir)
	if err != nil {
		return nil, err
	}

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
		k, ok := s.read(id, listed)
		if !ok {
			s.bad[id] = true
			s.unreadable = true
			continue
		}
		named := identify(&k.Held)
		named = identify(&k.Returned) || named
		if m := k.Held; m.State == pagedata.HeldSending {
			m.Reason, m.Detail = ReasonUnreadable, ""
			k.Held, k.Returned = Message{}, joinReturned(k.Returned, m)
			if err := s.write(id, k); err != nil {
				return nil, err
			}
		} else if named {
			// A write that fails here loses nothing: the file is as it was,
			// and unless a later write keeps this id, the next start gives
			// the message another.
			_ = s.write(id, k)
		}
		s.msgs[id] = k
	}
	return s, nil
}

// identify gives m an id when it's a message without a well-formed one, as in
// a file from before messages had them, and reports whether it did.
func identify(m *Message) bool {
	if !m.There() || messageID.MatchString(m.ID) {
		return false
	}
	m.ID = newID()
	return true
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
func (s *Store) read(id string, roots map[string]bool) (Kept, bool) {
	data, err := s.dir.ReadFile(path(id), maxFile)
	if err != nil {
		return Kept{}, false
	}
	var f file
	if json.Unmarshal(data, &f) != nil || !readable(&f.Message, roots) {
		return Kept{}, false
	}
	returned := f.State == pagedata.HeldReturned
	switch {
	case f.V == version && f.Returned == nil && returned:
		return Kept{Returned: settle(f.Message)}, true
	case f.V == version && f.Returned == nil:
		return Kept{Held: f.Message}, true
	case f.V == versionBoth && f.Returned != nil && !returned &&
		readable(f.Returned, roots) && f.Returned.State == pagedata.HeldReturned:
		f.V = version // that's the file's; a message is always version's
		return Kept{Held: f.Message, Returned: settle(*f.Returned)}, true
	}
	return Kept{}, false
}

// readable reports whether m, read from a file, is a message bunki can keep,
// and gives it an empty list of declined calls when it has none.
func readable(m *Message, roots map[string]bool) bool {
	switch {
	case !isToken(m.SessionID),
		!isToken(m.Target),
		!filepath.IsAbs(m.Workspace) || !roots[filepath.Clean(m.Workspace)],
		!validState(m.State),
		m.State != pagedata.HeldDelivered && strings.TrimSpace(m.Text+m.Pending) == "":
		return false
	}
	if m.Declined == nil {
		m.Declined = []niwarun.Declined{}
	}
	return true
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

// write replaces task id's file with k. The caller holds the task's mutex.
func (s *Store) write(id string, k Kept) error {
	k.Held.V, k.Returned.V = version, version
	f := file{Message: k.Held}
	switch {
	case !k.Held.There():
		f.Message = k.Returned
	case k.Returned.There():
		f.V, f.Returned = versionBoth, &k.Returned
	}
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	return s.dir.WriteFile(path(id), data)
}

// put replaces what's kept for task id with k, in its file and then in
// memory, or removes both when k has no message. The caller holds the task's
// mutex. A file bunki couldn't read stays as it is, so what's kept for such a
// task is only in memory.
func (s *Store) put(id string, k Kept) error {
	if _, bad := s.get(id); bad {
		s.remember(id, k)
		return nil
	}
	k.Returned.Unsaved = false
	if !k.Held.There() && !k.Returned.There() {
		if err := s.dir.Remove(path(id)); err != nil {
			return err
		}
	} else if err := s.write(id, k); err != nil {
		return err
	}
	s.remember(id, k)
	return nil
}

// remember has k in memory for task id, or nothing when it has no message.
func (s *Store) remember(id string, k Kept) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !k.Held.There() && !k.Returned.There() {
		delete(s.msgs, id)
		return
	}
	s.msgs[id] = k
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

// get is what's kept for task id, and whether its file couldn't be read.
func (s *Store) get(id string) (Kept, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.msgs[id], s.bad[id]
}

// newMessage is a message for t with text, in state.
func (s *Store) newMessage(t Task, text, state string) Message {
	return Message{
		V:         version,
		ID:        newID(),
		SessionID: t.SessionID,
		Target:    t.Target,
		Workspace: t.Workspace,
		Name:      t.Name,
		Text:      text,
		State:     state,
		Declined:  []niwarun.Declined{},
		Created:   s.now().UTC().Format(time.RFC3339Nano),
	}
}

// Hold holds text for t. A message already waiting gets text appended after
// a blank line; while an attempt is in flight text goes into pending; a
// delivered message is replaced, since the page has already shown it. A
// returned message keeps its text and id beside the held one, and while its
// text is longer than maxReturned nothing more is held.
func (s *Store) Hold(t Task, text string) (Message, error) {
	return s.hold(t, text, false)
}

// HoldStopping holds text for t as Hold does while bunki-core is stopping,
// except that with a returned message there and none waiting or being sent,
// text joins the returned one after a blank line, under a new id, or is
// refused when the two would be longer than maxReturned: that one may be a
// send cut short moments ago, which text would otherwise be sent without.
func (s *Store) HoldStopping(t Task, text string) (Message, error) {
	return s.hold(t, text, true)
}

func (s *Store) hold(t Task, text string, stopping bool) (Message, error) {
	if !t.valid() {
		return Message{}, errBadTask
	}
	unlock := s.lock(t.ID)
	defer unlock()
	k, bad := s.get(t.ID)
	if bad {
		return Message{}, ErrUnreadable
	}
	if len(k.Returned.Text) > maxReturned {
		return Message{}, ErrTooLong
	}
	if k.Returned.There() {
		k.Returned.Name = t.Name
	}

	m := k.Held
	switch {
	case m.State == pagedata.HeldWaiting:
		m.Text = join(m.Text, text)
	case m.State == pagedata.HeldSending:
		m.Pending = join(m.Pending, text)
	case stopping && k.Returned.There():
		m = k.Returned
		m.ID, m.Text = newID(), join(m.Text, text)
		if len(m.Text) > maxReturned {
			return Message{}, ErrTooLong
		}
		k.Returned = m
		if err := s.put(t.ID, k); err != nil {
			return Message{}, err
		}
		return m, nil
	default:
		m = s.newMessage(t, text, pagedata.HeldWaiting)
	}
	m.Name = t.Name
	// What niwa is sent is the text, then the pending text after a
	// separator when there is any.
	if len(join(m.Text, m.Pending)) > niwarun.MaxPrompt {
		return Message{}, ErrTooLong
	}
	k.Held = m
	if err := s.put(t.ID, k); err != nil {
		return Message{}, err
	}
	return m, nil
}

// HandBack keeps text for t as a returned message with reason unreadable:
// bunki sent it straight to niwa and can't tell whether niwa got it, because
// bunki-core cut the retask short as it stopped. The page shows it after the
// next start, and bunki never sends it again on its own. It joins a message
// returned before, and takes with it, ahead of it, text still waiting for t,
// since sending that text later could put it after this one. It takes text
// added to a delivery in flight the same way, so that isn't sent if the
// delivery succeeds; if the delivery is returned instead, its own text comes
// after both. A delivered notice is dropped. Text is kept whatever its length:
// its sender is gone, so there's nobody to refuse it to. For the same reason it's
// kept in memory when its file can't be, as keepBack says. The text that would have
// gone with it then stays where the file has it: the next start may send that, so it
// mustn't read as handed back.
func (s *Store) HandBack(t Task, text string) (Message, error) {
	return s.handBack(t, text, ReasonUnreadable)
}

// HandBackRefused is HandBack for a text bunki turned away with reason, a word
// refusal.Sentence knows, when there may be nobody to tell. Unlike HandBackNotGot's
// texts, it's never the held message itself.
func (s *Store) HandBackRefused(t Task, text, reason string) error {
	_, err := s.handBack(t, text, reason)
	return err
}

func (s *Store) handBack(t Task, text, reason string) (Message, error) {
	if !t.valid() {
		return Message{}, errBadTask
	}
	unlock := s.lock(t.ID)
	defer unlock()
	k, bad := s.get(t.ID)
	m := s.newMessage(t, text, pagedata.HeldReturned)
	m.Reason = reason
	unwritten := Kept{Held: k.Held, Returned: joinReturned(k.Returned, m)}
	switch {
	case k.Held.State == pagedata.HeldSending && k.Held.Pending != "":
		added := k.Held
		added.Text, added.Pending = added.Pending, ""
		k.Returned = joinReturned(k.Returned, added)
		k.Held.Pending = ""
	case k.Held.State == pagedata.HeldWaiting:
		k.Returned = joinReturned(k.Returned, k.Held)
		k.Held = Message{}
	case k.Held.State == pagedata.HeldDelivered:
		k.Held = Message{}
	}
	k.Returned = joinReturned(k.Returned, m)
	if err := s.keepBack(t.ID, k, unwritten, bad); err != nil {
		return Message{}, err
	}
	return k.Returned, nil
}

// keepBack writes k, whose returned message has text that's nowhere else. So when
// the file can't be written, or is bad, one bunki couldn't read and so leaves alone,
// unwritten is kept in memory all the same. The returned message is then Unsaved, and
// the error says that a restart loses it. The caller holds the task's lock.
func (s *Store) keepBack(id string, k, unwritten Kept, bad bool) error {
	err := ErrUnreadable
	if !bad {
		err = s.put(id, k)
	}
	if err != nil {
		unwritten.Returned.Unsaved = true
		s.remember(id, unwritten)
		return fmt.Errorf("the text is shown until bunki ends, but isn't saved: %w", err)
	}
	return nil
}

// HandBackNotGot hands back what t's process, which bunki held itself, ended
// without getting: texts, oldest first, with reason refusal.OwnNotGot, and before
// them unsure, when there is one, with reason unreadable. They join a message
// returned before, and none is ever sent again on its own.
//
// One of them may be the held message itself, taken by the process a moment ago:
// it's then no longer sending or delivered here, so it's kept once. Text that was
// added to it meanwhile waits on, as does any other held message, since those were
// to come after these anyway.
//
// They're kept in memory when their file can't be, as keepBack says.
func (s *Store) HandBackNotGot(t Task, texts []string, unsure string) error {
	if !t.valid() {
		return errBadTask
	}
	unlock := s.lock(t.ID)
	defer unlock()
	k, bad := s.get(t.ID)
	sent := k.Held.State == pagedata.HeldSending || k.Held.State == pagedata.HeldDelivered
	if sent && (k.Held.Text == unsure || slices.Contains(texts, k.Held.Text)) {
		added := k.Held.Pending
		k.Held = Message{}
		if added != "" {
			k.Held = s.newMessage(t, added, pagedata.HeldWaiting)
		}
	}
	back := func(text, reason string) {
		m := s.newMessage(t, text, pagedata.HeldReturned)
		m.Reason = reason
		k.Returned = joinReturned(k.Returned, m)
	}
	if unsure != "" {
		back(unsure, ReasonUnreadable)
	}
	for _, text := range texts {
		back(text, refusal.OwnNotGot)
	}
	return s.keepBack(t.ID, k, k, bad)
}

// joinReturned is the returned message m makes, joined to returned when
// there's one: both texts, after a blank line, under a new id, so taking
// returned out by its own id finds nothing and can't take m's text with it.
// The reason and detail are m's, unless bunki can't tell whether returned's text
// arrived, its reason being unreadable or one refusal.Unsure names: then they're
// returned's, so the person is still told to look before sending it again.
func joinReturned(returned, m Message) Message {
	m = settle(m)
	m.State, m.BusySince, m.LockedSince, m.RefusedLast = pagedata.HeldReturned, "", "", ""
	if !returned.There() {
		return m
	}
	m.ID = newID()
	m.Text = join(returned.Text, m.Text)
	m.Created = returned.Created
	if m.LastAttempt == "" {
		m.LastAttempt = returned.LastAttempt
	}
	if returned.Reason == ReasonUnreadable || refusal.Unsure(returned.Reason) {
		m.Reason, m.Detail = returned.Reason, returned.Detail
	}
	return m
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

// Reserve counts in text of n bytes about to be sent straight to task id, and
// returns the function that counts it out once niwa has answered and what
// came of it is kept. Were bunki-core to stop meanwhile, every such text could
// be handed back, so one that would take the task's past MaxOnTheWay is
// refused, and so is any while the returned text is longer than maxReturned.
func (s *Store) Reserve(id string, n int) (func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.msgs[id].Returned.Text) > maxReturned {
		return nil, ErrTooLong
	}
	if s.onTheWay[id]+n > MaxOnTheWay {
		return nil, ErrOnTheWay
	}
	s.onTheWay[id] += n
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.onTheWay[id] -= n; s.onTheWay[id] <= 0 {
			delete(s.onTheWay, id)
		}
	}, nil
}

// Withdraw removes one of task id's messages and answers its text: the
// returned one when there is one, as in the field the page reads, and
// otherwise the held one. A waiting message is withdrawn, a returned one
// taken back, and a delivered one's notice cleared, answering no text. A
// message being sent can't be withdrawn. Of a task whose file bunki couldn't read
// there's only what was handed back since, which is Unsaved.
func (s *Store) Withdraw(id string) (string, error) {
	text, err := s.withdraw(id, func(Message) bool { return true })
	if errors.Is(err, ErrNoSuch) {
		err = ErrNone
	}
	return text, err
}

// WithdrawMessage removes the one of task id's messages that has the id
// message, as Withdraw does, and leaves the other.
func (s *Store) WithdrawMessage(id, message string) (string, error) {
	return s.withdraw(id, func(m Message) bool { return m.ID == message })
}

func (s *Store) withdraw(id string, wanted func(Message) bool) (string, error) {
	if !isToken(id) {
		return "", ErrNoSuch
	}
	unlock := s.lock(id)
	defer unlock()
	k, bad := s.get(id)
	var m Message
	switch {
	case bad && !k.Returned.There():
		return "", ErrUnreadable
	case k.Returned.There() && wanted(k.Returned):
		m, k.Returned = k.Returned, Message{}
	case k.Held.There() && wanted(k.Held):
		if k.Held.State == pagedata.HeldSending {
			return "", ErrSending
		}
		m, k.Held = k.Held, Message{}
	default:
		return "", ErrNoSuch
	}
	if err := s.put(id, k); err != nil {
		return "", err
	}
	if m.State == pagedata.HeldDelivered {
		return "", nil
	}
	return join(m.Text, m.Pending), nil
}

// All returns one message of each task that has any, by task id: the one held
// for the turn's end, or the returned one when that's the only one.
func (s *Store) All() map[string]Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]Message, len(s.msgs))
	for id, k := range s.msgs {
		if out[id] = k.Held; !k.Held.There() {
			out[id] = k.Returned
		}
	}
	return out
}

// Both returns what's kept for each task that has a message, by task id.
func (s *Store) Both() map[string]Kept {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.msgs)
}

// Unreadable reports whether bunki found held files it couldn't read.
func (s *Store) Unreadable() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unreadable
}

// beginAsRead marks task id's waiting message sending, records the attempt's
// time and returns the message to send. It returns false when that message
// isn't the one the caller read, or has been tried or stopped waiting since:
// what the caller decided on may no longer hold. Text added to the message
// since it was read goes with it.
func (s *Store) beginAsRead(id string, read Message) (Message, bool, error) {
	unlock := s.lock(id)
	defer unlock()
	k, bad := s.get(id)
	if bad || k.Held.State != pagedata.HeldWaiting || k.Held.ID != read.ID || k.Held.LastAttempt != read.LastAttempt {
		return Message{}, false, nil
	}
	m, err := s.markSending(id, k)
	return m, err == nil, err
}

// BeginMessage marks task id's waiting message sending, in its file first, and
// returns it for a send the person asked for, whatever was tried before. It takes
// only the message with the id message, so of two calls for one message the second
// finds it sending, with ErrSending. ErrNoSuch says that none with that id waits:
// it was delivered, handed back or taken back, or was never this task's.
func (s *Store) BeginMessage(id, message string) (Message, error) {
	if !isToken(id) {
		return Message{}, ErrNoSuch
	}
	unlock := s.lock(id)
	defer unlock()
	k, err := s.waiting(id, message)
	if err != nil {
		return Message{}, err
	}
	return s.markSending(id, k)
}

// Waiting is task id's waiting message with the id message, or the error BeginMessage
// would give for it now. It changes nothing.
func (s *Store) Waiting(id, message string) (Message, error) {
	k, err := s.waiting(id, message)
	return k.Held, err
}

func (s *Store) waiting(id, message string) (Kept, error) {
	k, bad := s.get(id)
	switch {
	case bad:
		return Kept{}, ErrUnreadable
	case !k.Held.There() || k.Held.ID != message:
		return Kept{}, ErrNoSuch
	case k.Held.State == pagedata.HeldSending:
		return Kept{}, ErrSending
	case k.Held.State != pagedata.HeldWaiting:
		return Kept{}, ErrNoSuch
	}
	return k, nil
}

// markSending writes k's held message as sending from now on and returns it. The
// caller holds the task's mutex.
func (s *Store) markSending(id string, k Kept) (Message, error) {
	k.Held.State = pagedata.HeldSending
	k.Held.LastAttempt = s.now().UTC().Format(time.RFC3339Nano)
	if err := s.put(id, k); err != nil {
		return Message{}, err
	}
	return k.Held, nil
}

// EndMessage records what came of a send that BeginMessage began, by the rules of
// end, and reports whether the message waits on.
func (s *Store) EndMessage(id, message string, a niwarun.Answer) (waits bool, err error) {
	return s.end(id, message, a, false)
}

// end records what came of an attempt on task id's message with the id message,
// and reports whether that message waits on. A message that's no longer the one
// being sent is left alone: its text was handed back meanwhile (HandBackNotGot),
// and another one may be on its way by now. A delivery sets
// delivered with niwa's declined calls or, with pending text, leaves that text
// waiting under a new id. A busy refusal sets waiting again, and so does a
// concurrency one until LockedLimit is up. Any other refusal returns the message
// with its reason, and anything else returns it as unreadable; either way it joins
// one returned before, and joinReturned says whose reason is kept. Pending text is
// appended after any answer but a delivery.
//
// turnEnded is set for an attempt made while bunki read the session's
// turn as ended. A busy refusal then contradicts
// bunki's reading: the first one starts BusySince, and one BusyTurnEnded or
// more after it returns the message with reason refusal.BusyAtTurnEnd and
// niwa's detail, or joins one returned before as said above, so the message
// isn't held without end. A busy refusal while the turn reads as running, and
// any other answer, clear BusySince.
//
// A concurrency refusal says another niwa command has the session's lock, and
// that nothing was sent. That passes by itself, so the message waits, whatever
// the turn reads as: the first one starts LockedSince, and one LockedLimit or
// more after it returns the message with niwa's reason and detail. Any other
// answer clears LockedSince.
//
// Both times count only while niwa goes on refusing: refusedSince starts them
// again after a spell without attempts.
//
// A busy and a concurrency refusal each clear the other's time on purpose, so
// answers that take turns between the two have no limit together: the message
// waits, shown as held, and can be taken back.
func (s *Store) end(id, message string, a niwarun.Answer, turnEnded bool) (waits bool, err error) {
	unlock := s.lock(id)
	defer unlock()
	k, _ := s.get(id)
	if k.Held.State != pagedata.HeldSending || k.Held.ID != message {
		return false, nil
	}
	m := k.Held
	m.Reason, m.Detail = "", ""
	busySince, lockedSince, last := m.BusySince, m.LockedSince, m.RefusedLast
	m.BusySince, m.LockedSince, m.RefusedLast = "", "", ""
	switch {
	case a.Outcome == niwarun.Delivered:
		m.State = pagedata.HeldDelivered
		m.Declined = append([]niwarun.Declined{}, a.Declined...)
		if m.Pending != "" {
			// The delivered text is gone; what was added meanwhile is
			// the message that now waits.
			m.ID = newID()
			m.Text, m.Pending = m.Pending, ""
			m.State = pagedata.HeldWaiting
		}
	case a.Outcome == niwarun.Refused && a.Reason == "busy" && turnEnded:
		now := s.now()
		since := refusedSince(busySince, last, m.LastAttempt, now)
		if now.Sub(since) >= BusyTurnEnded {
			m.State = pagedata.HeldReturned
			m.Reason, m.Detail = refusal.BusyAtTurnEnd, a.Detail
			break
		}
		m.State = pagedata.HeldWaiting
		m.BusySince = since.UTC().Format(time.RFC3339Nano)
		m.RefusedLast = now.UTC().Format(time.RFC3339Nano)
	case a.Outcome == niwarun.Refused && a.Reason == "busy":
		m.State = pagedata.HeldWaiting
	case a.Outcome == niwarun.Refused && a.Reason == "concurrency":
		now := s.now()
		since := refusedSince(lockedSince, last, m.LastAttempt, now)
		if now.Sub(since) >= LockedLimit {
			m.State = pagedata.HeldReturned
			m.Reason, m.Detail = a.Reason, a.Detail
			break
		}
		m.State = pagedata.HeldWaiting
		m.LockedSince = since.UTC().Format(time.RFC3339Nano)
		m.RefusedLast = now.UTC().Format(time.RFC3339Nano)
	case a.Outcome == niwarun.Refused:
		m.State = pagedata.HeldReturned
		m.Reason, m.Detail = a.Reason, a.Detail
	default:
		m.State = pagedata.HeldReturned
		m.Reason = ReasonUnreadable
	}
	k.Held = settle(m)
	unsaved := k.Returned.Unsaved
	if m.State == pagedata.HeldReturned {
		k.Held, k.Returned = Message{}, joinReturned(k.Returned, m)
	}
	waits = k.Held.State == pagedata.HeldWaiting && k.Held.ID == message
	err = s.put(id, k)
	if err != nil {
		// The file still says it's being sent, so a next start can't tell whether
		// it arrived. Until then the answer counts: nothing would end the sending,
		// and later messages would wait behind it. What was unsaved before still is.
		k.Returned.Unsaved = unsaved && k.Returned.There()
		s.remember(id, k)
	}
	return waits, err
}

// refusedSince is when niwa began to refuse a message as it refuses it now:
// since, or now for the first such refusal and for one after a spell without
// attempts longer than RefusalGap, as when the session waits on a person. niwa
// refused nothing during that spell, and what it refuses for after it can be
// something else. last is the refusal before this one. began is when this
// attempt began, so the time niwa takes to answer isn't part of the spell.
func refusedSince(since, last, began string, now time.Time) time.Time {
	first, ok := parse(since)
	before, _ := parse(last)
	if start, tried := parse(began); !ok || tried && start.Sub(before) > RefusalGap {
		return now
	}
	return first
}

// settle moves pending text into the held text, after a blank line, unless
// the message was delivered.
func settle(m Message) Message {
	if m.Pending != "" && m.State != pagedata.HeldDelivered {
		m.Text, m.Pending = join(m.Text, m.Pending), ""
	}
	return m
}
