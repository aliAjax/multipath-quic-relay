package pathmanager

import (
	"errors"
	"sort"
	"sync"
	"time"
)

type State string

const (
	StateNew      State = "new"
	StateProbing  State = "probing"
	StateActive   State = "active"
	StateFailed   State = "failed"
	StateDraining State = "draining"
)

type Path struct {
	ID        string        `json:"id"`
	Address   string        `json:"address"`
	State     State         `json:"state"`
	MTU       int           `json:"mtu"`
	RTT       time.Duration `json:"rtt"`
	Loss      float64       `json:"loss"`
	Cwnd      uint64        `json:"cwnd"`
	LastProbe time.Time     `json:"last_probe"`
	Score     float64       `json:"score"`
}
type Manager struct {
	mu     sync.RWMutex
	paths  map[string]*Path
	active string
}

func New() *Manager { return &Manager{paths: map[string]*Path{}} }
func (m *Manager) Add(p Path) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p.ID == "" || p.Address == "" {
		return errors.New("path id and address required")
	}
	if _, ok := m.paths[p.ID]; ok {
		return errors.New("path exists")
	}
	if p.MTU == 0 {
		p.MTU = 1200
	}
	p.State = StateNew
	m.paths[p.ID] = &p
	return nil
}
func (m *Manager) Probe(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.paths[id]
	if !ok {
		return errors.New("path not found")
	}
	p.State = StateProbing
	p.LastProbe = time.Now()
	return nil
}
func (m *Manager) Observe(id string, rtt time.Duration, loss float64, cwnd uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p := m.paths[id]; p != nil {
		p.RTT = rtt
		p.Loss = loss
		p.Cwnd = cwnd
		p.Score = float64(cwnd) / (float64(rtt.Milliseconds()+1) * (1 + loss*10))
		p.State = StateActive
	}
}
func (m *Manager) Best() (*Path, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var a []*Path
	for _, p := range m.paths {
		if p.State == StateActive {
			a = append(a, p)
		}
	}
	if len(a) == 0 {
		return nil, false
	}
	sort.Slice(a, func(i, j int) bool { return a[i].Score > a[j].Score })
	return clone(a[0]), true
}
func (m *Manager) Migrate(id string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.paths[id]
	if !ok {
		return "", errors.New("path not found")
	}
	if p.State != StateActive {
		return "", errors.New("path not active")
	}
	old := m.active
	m.active = id
	return old, nil
}
func (m *Manager) List() []Path {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Path, 0, len(m.paths))
	for _, p := range m.paths {
		out = append(out, *p)
	}
	return out
}
func clone(p *Path) *Path { x := *p; return &x }
