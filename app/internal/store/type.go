package store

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
	case *SortedSet:
		return "zset"
	default:
		return "none"
	}
}
