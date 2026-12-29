package held

import (
	"testing"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// finish records what came of an attempt on whichever message of task id is being
// sent.
func (s *Store) finish(id string, a niwarun.Answer) error {
	return s.finishAt(id, a, false)
}

func (s *Store) finishAt(id string, a niwarun.Answer, turnEnded bool) error {
	k, _ := s.get(id)
	_, err := s.end(id, k.Held.ID, a, turnEnded)
	return err
}

// The answer for a message that's gone by now leaves the one being sent alone.
func TestAnAnswerCountsOnlyForItsOwnMessage(t *testing.T) {
	d, _ := openDir(t)
	s := newStore(t, d, &clock{})
	m, err := s.Hold(task1, "heron")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.BeginMessage(task1.ID, m.ID); err != nil {
		t.Fatal(err)
	}
	if waits, err := s.EndMessage(task1.ID, "another", niwarun.Answer{Outcome: niwarun.Delivered}); waits || err != nil {
		t.Errorf("another message's answer: waits %v, %v", waits, err)
	}
	if now := s.All()[task1.ID]; now.ID != m.ID || now.State != pagedata.HeldSending {
		t.Errorf("the message is %+v, want it still being sent", now)
	}
}
