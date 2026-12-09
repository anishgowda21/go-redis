package store

import (
	"errors"
	"math/bits"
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

func (s *Store) Bitcount(key string, start, end int, unit string) (int, error) {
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

	data := []byte(str)
	total := len(data)

	if unit == "BIT" {
		total = len(data) * 8
	}

	if start < 0 {
		start += total
	}
	if end < 0 {
		end += total
	}
	if start < 0 {
		start = 0
	}
	if end >= total {
		end = total - 1
	}
	if start > end || start >= total {
		return 0, nil
	}

	count := 0

	if unit == "BYTE" {
		for _, b := range data[start : end+1] {
			count += bits.OnesCount8(b)
		}
		return count, nil
	}

	for i := start; i <= end; i++ {
		mask := byte(1) << (7 - i%8)
		if data[i/8]&mask != 0 {
			count++
		}
	}

	return count, nil
}

func (s *Store) Bitop(op, dest string, keys []string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	srcs := make([][]byte, 0, len(keys))

	maxLen := 0
	for _, k := range keys {
		var data []byte
		if e, ok := s.data[k]; ok && (e.expiresAt.IsZero() || !time.Now().After(e.expiresAt)) {
			str, isString := e.value.(string)
			if !isString {
				return 0, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
			}
			data = []byte(str)
		}

		srcs = append(srcs, data)
		if len(data) > maxLen {
			maxLen = len(data)
		}
	}

	out := make([]byte, maxLen)
	for i := 0; i < maxLen; i++ {
		var acc byte
		for j, src := range srcs {
			var b byte

			if i < len(src) {
				b = src[i]
			}

			if j == 0 {
				acc = b
				continue
			}

			switch op {
			case "AND":
				acc &= b
			case "OR":
				acc |= b
			case "XOR":
				acc ^= b
			}
		}

		if op == "NOT" {
			acc = ^acc
		}
		out[i] = acc
	}

	if len(out) == 0 {
		delete(s.data, dest)
		s.touch(dest)
		return 0, nil
	}

	s.data[dest] = entry{value: string(out)}
	s.touch(dest)
	return len(out), nil
}
