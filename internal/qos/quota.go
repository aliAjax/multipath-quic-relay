package qos

import (
	"errors"
	"sync"
	"time"
)

type Bucket struct {
	Capacity uint64
	Tokens   float64
	Rate     float64
	At       time.Time
}

func (b *Bucket) Allow(n uint64) bool {
	now := time.Now()
	if b.At.IsZero() {
		b.At = now
	}
	b.Tokens += now.Sub(b.At).Seconds() * b.Rate
	if b.Tokens > float64(b.Capacity) {
		b.Tokens = float64(b.Capacity)
	}
	b.At = now
	if b.Tokens < float64(n) {
		return false
	}
	b.Tokens -= float64(n)
	return true
}

type TenantQuota struct {
	TenantID       string `json:"tenant_id"`
	BytesPerSecond uint64 `json:"bytes_per_second"`
	Concurrent     int    `json:"concurrent"`
	Priority       uint8  `json:"priority"`
}
type Manager struct {
	mu      sync.Mutex
	quotas  map[string]TenantQuota
	buckets map[string]*Bucket
	active  map[string]int
}

func New() *Manager {
	return &Manager{quotas: map[string]TenantQuota{}, buckets: map[string]*Bucket{}, active: map[string]int{}}
}
func (m *Manager) Set(q TenantQuota) error {
	if q.TenantID == "" || q.BytesPerSecond == 0 || q.Concurrent < 1 {
		return errors.New("invalid quota")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.quotas[q.TenantID] = q
	m.buckets[q.TenantID] = &Bucket{Capacity: q.BytesPerSecond, Tokens: float64(q.BytesPerSecond), Rate: float64(q.BytesPerSecond)}
	return nil
}
func (m *Manager) Admit(tenant string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	q, ok := m.quotas[tenant]
	if !ok {
		return errors.New("tenant quota not configured")
	}
	if m.active[tenant] >= q.Concurrent {
		return errors.New("concurrent connection quota exceeded")
	}
	m.active[tenant]++
	return nil
}
func (m *Manager) Release(tenant string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active[tenant] > 0 {
		m.active[tenant]--
	}
}
func (m *Manager) Allow(tenant string, n uint64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.buckets[tenant]
	if b == nil {
		return false
	}
	return b.Allow(n)
}
func (m *Manager) List() []TenantQuota {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]TenantQuota, 0, len(m.quotas))
	for _, q := range m.quotas {
		out = append(out, q)
	}
	return out
}
