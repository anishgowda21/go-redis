package store

import "time"

func (s *Store) BPop(key string, timeout time.Duration) (string, bool) {
	var timer <-chan time.Time //Receive-only channel

	if timeout > 0 {
		t := time.NewTimer(timeout)
		defer t.Stop()
		timer = t.C //Basically set the channel of this timer 't' as timer
	}

	for {
		s.mu.Lock()

		if v, ok := s.popLocked(key); ok {
			s.mu.Unlock()
			return v, true
		}

		ch := make(chan struct{}, 1)
		s.waiters[key] = append(s.waiters[key], ch)
		s.mu.Unlock()

		select {
		case <-ch:
		case <-timer:
			s.removeWaiter(key, ch)
			s.mu.Lock()
			v, ok := s.popLocked(key)
			s.mu.Unlock()
			return v, ok
		}
	}
}

func (s *Store) wakeOne(key string) {
	if q := s.waiters[key]; len(q) > 0 {
		q[0] <- struct{}{} //struct{} means type empty struct {} actual empty struct like int(10)
		s.waiters[key] = q[1:]
	}
}

func (s *Store) removeWaiter(key string, ch chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()

	q := s.waiters[key]
	for i, c := range q {
		if c == ch {
			s.waiters[key] = append(q[:i], q[i+1:]...)
			break
		}
	}
	if len(s.waiters[key]) == 0 {
		delete(s.waiters, key)
	}
}
