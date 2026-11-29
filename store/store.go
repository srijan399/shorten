package store

import (
	"sync"
	"urlshortener/utils"
)

// IDs start here so codes begin at 5 characters instead of 1.
const idOffset = 100_000_000

type Store struct {
	mu     sync.RWMutex
	urls   map[string]string // code -> longURL (used by redirects)
	codes  map[string]string // longURL -> code (used for dedup)
	nextID uint64
}

func New() *Store {
	return &Store{
		urls:   make(map[string]string),
		codes:  make(map[string]string),
		nextID: idOffset,
	}
}

func (s *Store) Shorten(longURL string) (code string, existed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if existing, ok := s.codes[longURL]; ok {
		return existing, true
	}

	s.nextID++
	code = utils.ToBase62(s.nextID)
	s.urls[code] = longURL
	s.codes[longURL] = code
	return code, false
}

func (s *Store) Get(code string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.urls[code]
	return u, ok
}
