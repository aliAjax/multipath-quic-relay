package repository

import (
	"github.com/acme/multipath-quic-relay/internal/connection"
	"github.com/acme/multipath-quic-relay/internal/pathmanager"
	"sync"
)

type Memory struct {
	mu          sync.RWMutex
	Connections map[string]*connection.Connection
	Paths       map[string]pathmanager.Path
}

func New() *Memory {
	return &Memory{Connections: map[string]*connection.Connection{}, Paths: map[string]pathmanager.Path{}}
}
func (r *Memory) PutConnection(c *connection.Connection) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Connections[c.ID] = c
}
func (r *Memory) GetConnection(id string) (*connection.Connection, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.Connections[id]
	return c, ok
}
func (r *Memory) ListConnections() []*connection.Connection {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*connection.Connection, 0, len(r.Connections))
	for _, c := range r.Connections {
		out = append(out, c)
	}
	return out
}
func (r *Memory) PutPath(p pathmanager.Path) { r.mu.Lock(); defer r.mu.Unlock(); r.Paths[p.ID] = p }
func (r *Memory) ListPaths() []pathmanager.Path {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]pathmanager.Path, 0, len(r.Paths))
	for _, p := range r.Paths {
		out = append(out, p)
	}
	return out
}
