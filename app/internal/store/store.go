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
