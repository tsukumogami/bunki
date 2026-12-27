package watch

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// What one session keeps of the messages sent to it, and for how long.
const (
	// maxSent is how many messages may be on their way or taken at a time, and
	// maxSentText the most text of all that's kept, refused messages and those
	// bunki can't tell about included.
	maxSent     = 50
	maxSentText = 1 << 20

	// sentFor is how long a message niwa took is kept while the record doesn't
	// hold it, and how long what became of a message is remembered once it's no
	// longer kept.
	sentFor = time.Hour

	// rewordedAfter is how long a prompt no message matches stands beside the
	// only message niwa took before the two are taken for one.
	rewordedAfter = 5 * time.Second

	// seekGap is the least time between two reads of a record that's read for its
	// messages alone, from the end of one to the start of the next. A long record
	// that grows all the time costs too much to read at each look.
	seekGap = 5 * time.Second
)

// ErrSentFull is why a message can't be kept.
var ErrSentFull = errors.New("bunki keeps at most 50 messages on their way to a session, and 1 MiB of text")

// Reply is the answer to the request that sent a message.
type Reply struct {
	Status int
	Type   string // its Content-Type
	Body   []byte
}

// Message is a message sent under an id. It's made by ClaimSend, and the Loop's
// lock guards it.
type Message struct {
	session, id string

	// kept is set while the session's entry keeps the message. The rest is of
	// one that was: clean is its text as the record would have it, began when
	// it was handed to niwa and answered when niwa had answered.
	kept            bool
	text, clean     string
	state, sentence string
	sentAt          string
	began, answered time.Time

	// aside is set for one bunki held and has no room for. The entry doesn't have
	// it and it isn't counted: its text stays with what's held until the record
	// has it.
	aside bool

	// item is the record's item that is the message, found before niwa
	// answered. The entry has the item then and not the message, which comes
	// back if niwa says it didn't take it.
	item string

	// left is when it was no longer kept, and over is set once reply is there.
	// done is closed then.
	left  time.Time
	over  bool
	reply Reply
	done  chan struct{}
}

// sendKey is a message's session, by the page's id, and its own id.
type sendKey struct{ session, id string }

// tie is a message's id on the record's item that is the message, and since
// when.
type tie struct {
	message string
	at      time.Time
}

// prompt is an item of the record that may be a sent message. command is set for
// a command the harness doesn't know, of which the record has the name alone.
type prompt struct {
	id      string
	at      time.Time
	text    string
	command bool
}

// cleaned is text as the record's reader gives it: no space at its ends, and one
// space between a command and what follows it.
func cleaned(text string) string {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "/") {
		return text
	}
	if i := strings.IndexFunc(text, unicode.IsSpace); i > 0 {
		return text[:i] + " " + strings.TrimSpace(text[i:])
	}
	return text
}

// promptsOf are the items that may be sent messages. One without a time can't be
// told from an earlier one, so it's left out.
func promptsOf(items []pagedata.Item) []prompt {
	var out []prompt
	for _, it := range items {
		if it.Kind != pagedata.KindPrompt && it.Kind != pagedata.KindUnknownCommand {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, it.Time)
		if err != nil {
			continue
		}
		out = append(out, prompt{id: it.ID, at: at, text: cleaned(it.Text), command: it.Kind == pagedata.KindUnknownCommand})
	}
	return out
}

// after says whether p was written since m was handed to niwa. The record's
// times are in milliseconds.
func (p prompt) after(m *Message) bool { return !p.at.Before(m.began.Truncate(time.Millisecond)) }

// is says whether p has m's text and was written since m was sent.
func (p prompt) is(m *Message) bool {
	text := m.clean
	if p.command {
		text, _, _ = strings.Cut(text, " ")
	}
	return p.after(m) && p.text == text
}

// ClaimSend is told that a request sends a message to a session, both by the
// page's ids. first is false when another request sent it: Wait has its answer.
// Else the caller calls EndSend, whatever comes of the message.
func (l *Loop) ClaimSend(session, id string) (m *Message, first bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := sendKey{session, id}
	if m := l.talks.sends[key]; m != nil {
		return m, false
	}
	m = &Message{session: session, id: id, done: make(chan struct{})}
	if l.talks.sends == nil {
		l.talks.sends = map[sendKey]*Message{}
	}
	l.talks.sends[key] = m
	return m, true
}

// Wait waits for the answer to the request that sent m. It's false when ctx ends
// first. An empty answer means that the request broke off before anything was done
// with m, so whoever waited claims the message anew, and one of them is first.
func (m *Message) Wait(ctx context.Context) (Reply, bool) {
	select {
	case <-m.done:
		return m.reply, true
	case <-ctx.Done():
		return Reply{}, false
	}
}

// EndSend is told the answer to the request that sent m, for the others with its
// id. What became of a kept message is known by then. Unless tried is set,
// nothing was done with the message, and the next request with the id is a first
// one.
func (l *Loop) EndSend(m *Message, reply Reply, tried bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if m.over {
		return
	}
	m.over, m.reply = true, reply
	if !m.kept {
		m.left = l.now()
	}
	if !tried {
		delete(l.talks.sends, sendKey{m.session, m.id})
	}
	close(m.done)
}

// LeaveSend is told, in place of EndSend, that the request that sent m broke off
// before anything was done with m.
func (l *Loop) LeaveSend(m *Message) { l.EndSend(m, Reply{}, false) }

// KeepSend keeps m in its session's entry, on its way to niwa. It fails when the
// session has no room for it.
func (l *Loop) KeepSend(m *Message, task tasks.Task, text string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.talk(m.session, task)
	if !t.room(len(text), true) {
		return ErrSentFull
	}
	now := l.now()
	l.keepSend(t, m, text, now)
	m.state = store.SentOnItsWay
	l.showTalk(t)
	return nil
}

// RefuseSend keeps m in its session's entry as refused by bunki itself, with the
// sentence that says why. niwa needn't list the session. It fails when the session
// keeps too much text for m. It's not on its way, so it isn't one of the maxSent.
func (l *Loop) RefuseSend(m *Message, text, sentence string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	task, listed := l.known.byID[m.session]
	there := l.talks.by[m.session] != nil
	t := l.talk(m.session, task)
	if !there {
		t.listed = listed
	}
	if _, kept := t.keeps(true); kept+len(text) > maxSentText {
		return ErrSentFull
	}
	now := l.now()
	l.keepSend(t, m, text, now)
	m.state, m.sentence, m.answered = store.SentRefused, sentence, now
	l.showTalk(t)
	return nil
}

// keepSend has t keep m, which was handed to niwa at began. The Loop's lock is
// held.
func (l *Loop) keepSend(t *talk, m *Message, text string, began time.Time) {
	m.kept, m.text, m.clean, m.began, m.sentAt = true, text, cleaned(text), began, stamped(began)
	t.sent = append(t.sent, m)
	if l.talks.sending == nil {
		l.talks.sending = map[string]*talk{}
	}
	l.talks.sending[t.id] = t
}

// keeps is how many of t's messages are on their way or taken, and how much text it
// keeps in all. Without taken, those niwa took are left out.
func (t *talk) keeps(taken bool) (open, text int) {
	for _, m := range t.sent {
		if m.aside || m.state == store.SentTaken && !taken {
			continue
		}
		if m.state == store.SentOnItsWay || m.state == store.SentTaken {
			open++
		}
		text += len(m.text)
	}
	return open, text
}

// room says whether t can keep one more message of n bytes that's on its way or
// taken: beside the ones niwa took with taken set, and once those are gone without
// it.
func (t *talk) room(n int, taken bool) bool {
	open, text := t.keeps(taken)
	return open < maxSent && text+n <= maxSentText
}

// SettleSend is told what niwa answered about m: store.SentTaken, SentRefused or
// SentUnknown, with the sentence that says why. It does nothing for a message
// that isn't on its way.
func (l *Loop) SettleSend(m *Message, state, sentence string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t := l.answerSend(m, state, sentence); t != nil {
		l.showTalk(t)
	}
}

// answerSend takes in what became of m, with an empty state for one bunki holds
// now, and returns the talk whose entry changes, nil for none. The Loop's lock is
// held.
func (l *Loop) answerSend(m *Message, state, sentence string) *talk {
	if !m.kept || m.state != store.SentOnItsWay {
		return nil
	}
	t, now := l.talks.by[m.session], l.now()
	m.state, m.sentence, m.answered = state, sentence, now
	switch {
	case state == "" || state == store.SentRefused:
		// The item that looked like the message is another one.
		delete(t.ties, m.item)
		m.item = ""
		if state == "" {
			l.dropSend(t, m)
		}
	case m.item != "":
		l.dropSend(t, m)
	}
	l.matchSends(t, now)
	l.seekSends(t, now)
	return t
}

// dropSend has t no longer keep m. The Loop's lock is held.
func (l *Loop) dropSend(t *talk, m *Message) {
	t.sent = slices.DeleteFunc(t.sent, func(o *Message) bool { return o == m })
	m.kept, m.text, m.clean, m.left = false, "", "", l.now()
}

// MoveHeld runs change, which changes what bunki holds for a session, and commits
// what's held then together with what became of the messages change returns: they
// were on their way and are held now.
func (l *Loop) MoveHeld(session string, change func() []*Message) {
	l.gathering.Lock()
	defer l.gathering.Unlock()
	moved := change()
	own := l.heldNow()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.own.Held, l.own.HeldUnreadable = own.Held, own.HeldUnreadable
	for _, m := range moved {
		l.answerSend(m, "", "")
	}
	l.publishWith(l.talks.by[session])
}

// TakeHeld runs record, which notes that niwa took the message bunki held for a
// session, and commits what's held then together with the message, now a sent
// one. It was handed to niwa at began. The message is no sent one in three cases,
// and what's held shows its text: record is false, so it's still held as being
// sent; niwa doesn't list the session, so there's no record to find it in; or the
// session has no room for it, and then only until the record holds it.
func (l *Loop) TakeHeld(session, id, text string, began time.Time, record func() bool) {
	l.gathering.Lock()
	defer l.gathering.Unlock()
	recorded := record()
	own := l.heldNow()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.own.Held, l.own.HeldUnreadable = own.Held, own.HeldUnreadable
	if task, ok := l.known.byID[session]; ok && recorded {
		// niwa took it, so nothing can refuse it: older ones niwa took go for it,
		// if that makes room.
		t := l.talk(session, task)
		aside := !t.room(len(text), false)
		for !aside && !t.room(len(text), true) {
			i := slices.IndexFunc(t.sent, func(m *Message) bool { return m.state == store.SentTaken && !m.aside })
			l.dropSend(t, t.sent[i])
		}
		now := l.now()
		m := &Message{session: session, id: id, state: store.SentTaken, answered: now, over: true, aside: aside}
		l.keepSend(t, m, text, began)
		l.matchSends(t, now)
		l.seekSends(t, now)
	}
	l.publishWith(l.talks.by[session])
	l.messaged(session)
}

// deliveredOf is where h has a message niwa took, nil for nowhere.
func deliveredOf(h *store.HeldSession) **pagedata.Held {
	for _, m := range []**pagedata.Held{&h.Held, &h.HeldBeside} {
		if *m != nil && (*m).State == pagedata.HeldDelivered {
			return m
		}
	}
	return nil
}

// withoutTold is h without the text of a delivered message whose text the
// conversation tells: what's left to tell is what niwa declined. listed says
// whether niwa lists the session. The Loop's lock is held.
func (l *Loop) withoutTold(h store.HeldSession, listed bool) store.HeldSession {
	if m := deliveredOf(&h); m != nil && l.tells(h.ID, (*m).ID, listed) {
		bare := **m
		bare.Text = ""
		*m = &bare
	}
	return h
}

// tells says whether a session's conversation has the text of the delivered
// message with this id. That of a listed session does, in its record or as a sent
// message, unless the message had no room and wasn't found yet. That of another
// one can't be read, so there only an entry that has the message will do. The Loop's
// lock is held.
func (l *Loop) tells(session, id string, listed bool) bool {
	t := l.talks.by[session]
	if t == nil {
		return listed
	}
	if listed {
		return !slices.ContainsFunc(t.sent, func(m *Message) bool { return m.aside && m.id == id })
	}
	v, _ := t.entry()
	return slices.ContainsFunc(v.Sent, func(m store.Sent) bool { return m.ID == id }) ||
		slices.ContainsFunc(v.Items, func(it store.TalkItem) bool { return it.Sent == id })
}

// heldNow is what bunki holds. The caller holds l.gathering, and not the Loop's
// lock.
func (l *Loop) heldNow() Own {
	if l.Status == nil || l.Status.Own == nil {
		return Own{}
	}
	return l.Status.Own(nil, nil)
}

// Messaged is told that niwa took a message for a session, or may have. A stopped
// one has what it waits for read again.
func (l *Loop) Messaged(session string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.messaged(session)
}

// messaged is Messaged with the Loop's lock held.
func (l *Loop) messaged(session string) {
	if s := l.koto.stops[session]; s != nil {
		s.wait.sign()
	}
}

// Why DismissSend didn't take a message out.
var (
	ErrNoSent   = errors.New("no message with that id is kept for this session")
	ErrOnItsWay = errors.New("this message is on its way")
	ErrTaken    = errors.New("niwa took this message")
)

// DismissSend takes out a message that was refused or that bunki can't tell
// about, and answers its text.
func (l *Loop) DismissSend(session, id string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.talks.by[session]
	if t == nil {
		return "", ErrNoSent
	}
	i := slices.IndexFunc(t.sent, func(m *Message) bool { return m.id == id && !m.aside })
	if i < 0 {
		return "", ErrNoSent
	}
	m := t.sent[i]
	switch m.state {
	case store.SentOnItsWay:
		return "", ErrOnItsWay
	case store.SentTaken:
		return "", ErrTaken
	}
	text := m.text
	l.dropSend(t, m)
	l.seekSends(t, l.now())
	l.showTalk(t)
	return text, nil
}

// matchSends finds t's messages among the prompts of the last read: each prompt
// is the oldest message it can be, and no other's. One bunki can't tell about may
// never have arrived, so any other comes before it. A message niwa took goes, and
// so does one bunki couldn't tell about; one on its way waits for niwa's answer.
// It says whether it found any. The Loop's lock is held.
func (l *Loop) matchSends(t *talk, now time.Time) (found bool) {
	if len(t.sent) == 0 {
		t.reworded, t.rewordedAt = [2]string{}, time.Time{}
		return false
	}
	for _, p := range t.prompts {
		if _, tied := t.ties[p.id]; tied {
			continue
		}
		i := slices.IndexFunc(t.sent, func(m *Message) bool {
			return m.item == "" && (m.state == store.SentTaken || m.state == store.SentOnItsWay) && p.is(m)
		})
		if i < 0 {
			i = slices.IndexFunc(t.sent, func(m *Message) bool { return m.state == store.SentUnknown && p.is(m) })
		}
		if i >= 0 {
			l.tieSend(t, t.sent[i], p, now)
			found = true
		}
	}
	// The harness may have rewritten the text of the only message niwa took.
	// With another on its way the prompt may be that one, so it waits.
	var pair [2]string
	var only *Message
	var odd prompt
	for _, m := range t.sent {
		if m.item != "" || m.state != store.SentTaken && m.state != store.SentOnItsWay {
			continue
		}
		if only != nil {
			only = nil
			break
		}
		only = m
	}
	if only != nil && only.state == store.SentTaken {
		for _, p := range t.prompts {
			if _, tied := t.ties[p.id]; !tied && !p.command && p.after(only) {
				odd, pair = p, [2]string{p.id, only.id}
				break
			}
		}
	}
	if pair != t.reworded {
		t.reworded, t.rewordedAt = pair, now
	}
	if odd.id != "" && now.Sub(t.rewordedAt) >= rewordedAfter {
		l.tieSend(t, only, odd, now)
		t.reworded = [2]string{}
		found = true
	}
	return found
}

// tieSend notes that the prompt p is the message m. The Loop's lock is held.
func (l *Loop) tieSend(t *talk, m *Message, p prompt, now time.Time) {
	if t.ties == nil {
		t.ties = map[string]tie{}
	}
	t.ties[p.id] = tie{m.id, now}
	if m.state == store.SentOnItsWay {
		m.item = p.id
		return
	}
	l.dropSend(t, m)
}

// seekSends says whether t's record is read for its messages though no window
// has it open: while niwa has one that the record doesn't hold yet, or may have,
// for sentFor at most. The Loop's lock is held.
func (l *Loop) seekSends(t *talk, now time.Time) {
	seeks := slices.ContainsFunc(t.sent, func(m *Message) bool {
		return (m.state == store.SentTaken || m.state == store.SentUnknown) && now.Sub(m.answered) < sentFor
	})
	if seeks && !t.read() {
		t.opening++
		t.looked, t.want = false, true
	}
	t.seeks = seeks
	if !t.read() {
		t.prompts = nil
	}
}

// passSends lets go of what's no longer kept or remembered, and ties a message
// whose text was rewritten once that's due. The Loop's lock is held.
func (l *Loop) passSends(now time.Time) {
	for key, m := range l.talks.sends {
		if m.over && !m.kept && now.Sub(m.left) >= sentFor {
			delete(l.talks.sends, key)
		}
	}
	for id, t := range l.talks.sending {
		changed := false
		held := l.own.Held[id]
		delivered := deliveredOf(&held)
		for _, m := range slices.Clone(t.sent) {
			if m.aside {
				if delivered == nil || (*delivered).ID != m.id {
					l.dropSend(t, m) // A person has seen it.
				}
				continue
			}
			if m.state == store.SentTaken && now.Sub(m.answered) >= sentFor {
				l.dropSend(t, m)
				changed = true
			}
		}
		if l.matchSends(t, now) {
			changed = true
		}
		l.seekSends(t, now)
		if changed {
			l.showTalk(t)
		}
		if len(t.sent) > 0 || t.shown() {
			continue
		}
		// With no message left, an item needs no tie to keep others from it.
		for item, tied := range t.ties {
			if now.Sub(tied.at) >= sentFor {
				delete(t.ties, item)
			}
		}
		if len(t.ties) == 0 {
			delete(l.talks.sending, id)
		}
	}
}

// sendsJumped has the messages go by a clock that was set. The Loop's lock is
// held.
func (l *Loop) sendsJumped(now time.Time) {
	for _, m := range l.talks.sends {
		m.left = now
	}
	for _, t := range l.talks.sending {
		t.rewordedAt = now
		for _, m := range t.sent {
			m.answered = now
			if m.began.After(now) {
				m.began = now
			}
		}
	}
}

// entry is the conversation's entry, and whether there's any: what was read of
// it, with the items that are sent messages named, and the messages the record
// doesn't hold. The Loop's lock is held.
func (t *talk) entry() (store.Talk, bool) {
	var sent []store.Sent
	for _, m := range t.sent {
		if m.item == "" && !m.aside {
			sent = append(sent, store.Sent{ID: m.id, Text: m.text, State: m.state, Sentence: m.sentence, SentAt: m.sentAt})
		}
	}
	v := store.Talk{Status: store.TalkReading}
	if t.value != nil {
		v = *t.value
	} else if len(sent) == 0 {
		return v, false
	}
	if len(t.ties) > 0 {
		v.Items = slices.Clone(v.Items)
		for i, it := range v.Items {
			v.Items[i].Sent = t.ties[it.ID].message
		}
	}
	v.Sent, v.Unlisted = sent, !t.listed
	return v, true
}

// showTalk puts the conversation's entry in the store, or takes it out when
// there's none. While a delivered message is held for the session, what's held goes
// in the same commit, since which of the two has its text may change. The Loop's lock
// is held.
func (l *Loop) showTalk(t *talk) {
	if h := l.own.Held[t.id]; deliveredOf(&h) != nil {
		l.publishWith(t)
		return
	}
	if v, ok := t.entry(); ok {
		l.cfg.Store.Commit(map[store.Key]store.Value{store.TalkKey(t.id): v}, nil)
		return
	}
	l.cfg.Store.Commit(nil, []store.Key{store.TalkKey(t.id)})
}
