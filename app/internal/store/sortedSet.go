package store

import (
	"errors"
	"maps"
	"slices"
	"sort"
	"strconv"
)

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

func (s *Store) ZRange(key string, start, end int) ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	e, exists := s.data[key]

	if !exists {
		return nil, nil
	}

	sSet, ok := e.value.(*SortedSet)

	if !ok {
		return nil, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}

	members := slices.Collect(maps.Keys(sSet.scores))

	sort.Slice(members, func(i, j int) bool {
		a, b := sSet.scores[members[i]], sSet.scores[members[j]]

		if a != b {
			return a < b
		}

		return members[i] < members[j]
	})

	n := len(sSet.scores)

	if start < 0 {
		start += n
	}

	if end < 0 {
		end += n
	}

	if start < 0 {
		start = 0
	}

	if end >= n {
		end = n - 1
	}

	if start > end || start >= n {
		return []string{}, nil
	}

	return members[start : end+1], nil
}

func (s *Store) ZCard(key string) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	e, exists := s.data[key]

	if !exists {
		return 0, nil
	}

	sSet, ok := e.value.(*SortedSet)

	if !ok {
		return -1, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}

	return len(sSet.scores), nil
}

func (s *Store) ZScoreRaw(key, member string) (float64, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	e, exists := s.data[key]
	if !exists {
		return 0, false, nil
	}
	sSet, ok := e.value.(*SortedSet)
	if !ok {
		return 0, false, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}
	score, found := sSet.scores[member]
	return score, found, nil
}

func (s *Store) ZScore(key, member string) (string, bool, error) {
	score, found, err := s.ZScoreRaw(key, member)
	return strconv.FormatFloat(score, 'f', -1, 64), found, err
}

func (s *Store) ZRem(key, member string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, exists := s.data[key]

	if !exists {
		return 0, nil
	}

	sSet, ok := e.value.(*SortedSet)

	if !ok {
		return 0, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}

	_, ok = sSet.scores[member]

	if !ok {
		return 0, nil
	}

	delete(sSet.scores, member)

	if len(sSet.scores) == 0 {
		delete(s.data, key)
	}

	s.touch(key)

	return 1, nil
}

func (s *Store) ZSnapshot(key string) (map[string]float64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	e, exists := s.data[key]
	if !exists {
		return map[string]float64{}, nil
	}
	sSet, ok := e.value.(*SortedSet)
	if !ok {
		return nil, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}

	out := make(map[string]float64, len(sSet.scores))
	maps.Copy(out, sSet.scores)
	return out, nil
}
