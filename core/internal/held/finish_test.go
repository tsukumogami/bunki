package held

import "github.com/tsukumogami/bunki/core/internal/niwarun"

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
