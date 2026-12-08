package store

import (
	"errors"
	"math"
	"path"
	"strconv"
	"time"
)

func (s *Store) Get(key string) (string, bool, error) {
	s.mu.RLock()
	e, ok := s.data[key]
	s.mu.RUnlock()
	if !ok {
		return "", false, nil
	}

	if !e.expiresAt.IsZero() && time.Now().After(e.expiresAt) {
		s.mu.Lock()
		if cur, ok := s.data[key]; ok && cur.expiresAt.Equal(e.expiresAt) {
			delete(s.data, key)
		}
		s.touch(key)
		s.mu.Unlock()
		return "", false, nil
	}

	v, isString := e.value.(string)
	if !isString {
		return "", false, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}
	return v, true, nil
}

func (s *Store) Set(key, value string, ttl time.Duration) {
	e := entry{value: value}
	if ttl > 0 {
		e.expiresAt = time.Now().Add(ttl)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.touch(key)
	s.data[key] = e
}

func (s *Store) Incr(key string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.data[key]
	if !ok {
		s.data[key] = entry{value: "1"}
		s.touch(key)
		return 1, nil
	}

	if !e.expiresAt.IsZero() && time.Now().After(e.expiresAt) {
		s.data[key] = entry{value: "1"}
		s.touch(key)
		return 1, nil
	}

	str, isString := e.value.(string)
	if !isString {
		return 0, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}

	n, err := strconv.ParseInt(str, 10, 64)

	if err != nil {
		return 0, errors.New("ERR value is not an integer or out of range")
	}

	if n == math.MaxInt64 {
		return 0, errors.New("ERR increment or decrement would overflow")
	}

	n++
	e.value = strconv.FormatInt(n, 10)
	s.data[key] = e
	s.touch(key)
	return n, nil
}

func (s *Store) LoadString(key, value string, expiresAt time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[key] = entry{value: value, expiresAt: expiresAt}
}

func (s *Store) Keys(pattern string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := time.Now()

	out := []string{}

	for k, e := range s.data {
		if !e.expiresAt.IsZero() && now.After(e.expiresAt) {
			continue
		}
		if ok, _ := path.Match(pattern, k); ok {
			out = append(out, k)
		}
	}

	return out
}
