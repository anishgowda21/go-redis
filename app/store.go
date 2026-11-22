package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type entry struct {
	value     any
	expiresAt time.Time
}

type Stream struct {
	entries []StreamEntry
	lastID  StreamID
}

type StreamEntry struct {
	id     StreamID
	fields []string
}

type StreamID struct {
	ms  int64
	seq int64
}

type Store struct {
	mu      sync.RWMutex
	data    map[string]entry
	waiters map[string][]chan struct{}
}

func NewStore() *Store {
	return &Store{
		data:    make(map[string]entry),
		waiters: make(map[string][]chan struct{}),
	}
}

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
	s.data[key] = e
}

func (s *Store) Append(key string, values []string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.data[key]
	if !ok {
		e = entry{value: []string{}}
	}

	list, isList := e.value.([]string)
	if !isList {
		return 0, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}

	list = append(list, values...)
	e.value = list
	s.data[key] = e
	s.wakeOne(key)
	return len(list), nil
}

func (s *Store) Prepend(key string, values []string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.data[key]
	if !ok {
		e = entry{value: []string{}}
	}

	list, isList := e.value.([]string)
	if !isList {
		return 0, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}

	newList := make([]string, 0, len(values)+len(list))
	for _, it := range slices.Backward(values) {
		newList = append(newList, it)
	}

	newList = append(newList, list...)

	e.value = newList
	s.data[key] = e
	s.wakeOne(key)
	return len(newList), nil

}

func (s *Store) GetList(key string, start, end int) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.data[key]

	if !ok {
		return []string{}
	}

	list, isList := e.value.([]string)

	if !isList {
		return []string{}
	}

	n := len(list)
	if start < 0 {
		start += n
		if start < 0 {
			start = 0
		}
	}
	if end < 0 {
		end += n
		if end < 0 {
			return []string{}
		}
	}

	if start >= len(list) || start > end {
		return []string{}
	}

	if end >= len(list) {
		end = len(list) - 1
	}

	out := make([]string, end-start+1)
	copy(out, list[start:end+1])

	return out
}

func (s *Store) ListLen(key string) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	e, ok := s.data[key]
	if !ok {
		return 0, nil
	}

	list, isList := e.value.([]string)
	if !isList {
		return 0, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}
	return len(list), nil
}

func (s *Store) ListPop(key string, count int) ([]string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.data[key]
	if !ok {
		return nil, false, nil
	}

	list, isList := e.value.([]string)
	if !isList {
		return nil, false, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}

	if len(list) == 0 {
		delete(s.data, key)
		return nil, false, nil
	}

	count = min(count, len(list))
	v := make([]string, count)
	copy(v, list[:count])

	for i := range count {
		list[i] = ""
	}

	list = list[count:]

	if len(list) == 0 {
		delete(s.data, key)
	} else {
		e.value = list
		s.data[key] = e
	}
	return v, true, nil
}

func (s *Store) popLocked(key string) (string, bool) {

	e, ok := s.data[key]
	if !ok {
		return "", false
	}

	list, isList := e.value.([]string)
	if !isList {
		return "", false
	}

	if len(list) == 0 {
		delete(s.data, key)
		return "", false
	}

	v := list[0]
	list[0] = ""
	list = list[1:]

	if len(list) == 0 {
		delete(s.data, key)
	} else {
		e.value = list
		s.data[key] = e
	}
	return v, true
}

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

func ParseStreamID(s string) (StreamID, error) {
	msStr, seqStr, found := strings.Cut(s, "-")

	if !found {
		return StreamID{}, errors.New("ERR Invalid stream ID specified as stream command argument")

	}

	ms, err1 := strconv.ParseInt(msStr, 10, 64)
	seq, err2 := strconv.ParseInt(seqStr, 10, 64)

	if err1 != nil || err2 != nil {
		return StreamID{}, errors.New("ERR Invalid stream ID specified as stream command argument")
	}

	return StreamID{ms, seq}, nil
}

func (a StreamID) Compare(b StreamID) int {
	if a.ms != b.ms {
		if a.ms < b.ms {
			return -1
		}
		return 1
	}

	if a.seq != b.seq {
		if a.seq < b.seq {
			return -1
		}
		return 1
	}

	return 0
}

func (a StreamID) String() string {
	return fmt.Sprintf("%d-%d", a.ms, a.seq)
}

func (s *Store) XAdd(key string, id StreamID, fields []string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.data[key]
	if !ok {
		e = entry{value: &Stream{}}
	}

	stream, isStream := e.value.(*Stream)

	if !isStream {
		return "", errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}

	if id.ms == 0 && id.seq == 0 {
		return "", errors.New("ERR The ID specified in XADD must be greater than 0-0")
	}

	if id.Compare(stream.lastID) <= 0 {
		return "", errors.New("ERR The ID specified in XADD is equal or smaller than the target stream top item")
	}

	stream.entries = append(stream.entries, StreamEntry{
		id:     id,
		fields: slices.Clone(fields),
	})
	stream.lastID = id

	s.data[key] = e

	return id.String(), nil
}

func (s *Store) Type(key string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	e, ok := s.data[key]
	if !ok {
		return "none"
	}

	switch e.value.(type) {
	case string:
		return "string"
	case *Stream:
		return "stream"
	default:
		return "none"
	}
}
