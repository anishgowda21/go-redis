package store

import (
	"errors"
	"time"
)

func (s *Store) SetBit(key string, offset, value int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, exists := s.data[key]

	if !exists {
		e = entry{value: ""}
	}

	str, isString := e.value.(string)

	if !isString {
		return 0, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}

	buf := []byte(str)
	byteIdx := offset / 8

	for len(buf) <= byteIdx {
		buf = append(buf, 0)
	}

	mask := byte(1) << (7 - offset%8) //offset%8 gives pos, sub by minus makes it l->r
	old := 0

	if buf[byteIdx]&mask != 0 { // get the current bit at the point
		old = 1
	}

	if value == 1 {
		buf[byteIdx] |= mask //make that bit 1
	} else {
		buf[byteIdx] &^= mask //and not force 0
	}

	e.value = string(buf)
	s.data[key] = e
	s.touch(key)
	return old, nil

}

func (s *Store) GetBit(key string, offset int) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	e, exists := s.data[key]

	if !exists {
		return 0, nil
	}

	if !e.expiresAt.IsZero() && time.Now().After(e.expiresAt) {
		return 0, nil
	}

	str, isString := e.value.(string)

	if !isString {
		return 0, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}

	bytesIdx := offset / 8

	if len(str) <= bytesIdx {
		return 0, nil
	}

	mask := byte(1) << (7 - offset%8) //offset%8 gives pos, sub by minus makes it l->r

	if str[bytesIdx]&mask != 0 { // get the current bit at the point
		return 1, nil
	}

	return 0, nil

}

func (s *Store) Strlen(key string) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	e, exists := s.data[key]

	if !exists {
		return 0, nil
	}

	if !e.expiresAt.IsZero() && time.Now().After(e.expiresAt) {
		return 0, nil
	}

	str, isString := e.value.(string)

	if !isString {
		return 0, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}

	return len(str), nil
}
