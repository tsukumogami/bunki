package spelling

// SlowLooks holds back every look at the disk until answers is closed. It has
// to be called before the first look.
func (s *Settler) SlowLooks(answers <-chan struct{}) {
	look := s.resolve
	s.resolve = func(path string) (string, error) {
		<-answers
		return look(path)
	}
}
