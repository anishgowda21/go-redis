package store

import (
	"errors"
	"slices"
)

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
