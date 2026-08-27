package sessionstore

import (
	"errors"
	"sync"
	"time"
)

type Lease struct {
	ID           string         `json:"id"`
	ConnectionID string         `json:"connection_id"`
	TenantID     string         `json:"tenant_id"`
	Fencing      uint64         `json:"fencing"`
	ExpiresAt    time.Time      `json:"expires_at"`
	Summary      map[string]any `json:"summary"`
}
type Store struct {
	mu   sync.Mutex
	data map[string]Lease
	seq  uint64
}

func New() *Store { return &Store{data: map[string]Lease{}} }
func (s *Store) Put(l Lease) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l.ID == "" || l.ConnectionID == "" {
		return errors.New("lease id required")
	}
	if old, ok := s.data[l.ID]; ok && old.Fencing >= l.Fencing {
		return errors.New("stale fencing token")
	}
	s.data[l.ID] = l
	return nil
}
func (s *Store) Renew(id string, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.data[id]
	if !ok {
		return errors.New("lease not found")
	}
	l.ExpiresAt = time.Now().Add(ttl)
	s.data[id] = l
	return nil
}
func (s *Store) Get(id string) (Lease, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.data[id]
	if !ok || time.Now().After(l.ExpiresAt) {
		return Lease{}, false
	}
	return l, true
}
func (s *Store) DeleteExpired() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for id, l := range s.data {
		if time.Now().After(l.ExpiresAt) {
			delete(s.data, id)
			n++
		}
	}
	return n
}
