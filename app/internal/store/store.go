package store

import (
	"sync"
	"time"
)

type entry struct {
	value     any
	expiresAt time.Time
}

type Store struct {
	mu       sync.RWMutex
	data     map[string]entry
	versions map[string]uint64
	waiters  map[string][]chan struct{}
}

func NewStore() *Store {
	return &Store{
		data:     make(map[string]entry),
		versions: make(map[string]uint64),
		waiters:  make(map[string][]chan struct{}),
	}
}

func (s *Store) touch(key string) {
	s.versions[key]++
}

func (s *Store) Version(key string) uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.versions[key]
}

func (s *Store) VersionChanged(ver map[string]uint64) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for k, v := range ver {
		if s.versions[k] != v {
			return true
		}
	}
	return false
}
