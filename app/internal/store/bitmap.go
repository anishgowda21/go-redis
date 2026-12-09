package store

import (
	"errors"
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
	bytesNeeded := offset/8 + 1

	for len(buf) < bytesNeeded {
		buf = append(buf, 0)
	}

	mask := byte(1) << (7 - offset%8) //offset%8 gives pos, sub by minus makes it l->r
	old := 0

	if buf[offset/8]&mask != 0 { // get the current bit at the point
		old = 1
	}

	if value == 1 {
		buf[offset/8] |= mask //make that bit 1
	} else {
		buf[offset/8] &^= mask //and not force 0
	}

	e.value = string(buf)
	s.data[key] = e
	s.touch(key)
	return old, nil

}
