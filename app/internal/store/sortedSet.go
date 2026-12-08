package store

import "errors"

type SortedSet struct {
	scores map[string]float64
}

func (s *Store) ZAdd(key string, score float64, member string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, exists := s.data[key]

	if !exists {
		e = entry{value: &SortedSet{make(map[string]float64)}}
	}

	sSet, ok := e.value.(*SortedSet)

	if !ok {
		return 0, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}

	_, had := sSet.scores[member]
	sSet.scores[member] = score
	s.data[key] = e
	s.touch(key)

	if had {
		return 0, nil
	}
	return 1, nil
}

func (s *Store) ZRank(key, member string) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	e, exists := s.data[key]

	if !exists {
		return -1, nil
	}

	sSet, ok := e.value.(*SortedSet)

	if !ok {
		return -1, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}

	score, had := sSet.scores[member]

	if !had {
		return -1, nil
	}

	rank := 0

	for m, sc := range sSet.scores {
		if sc < score || (sc == score && m < member) {
			rank++
		}
	}

	return rank, nil
}
