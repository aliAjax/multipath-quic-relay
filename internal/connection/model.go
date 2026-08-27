package connection

import (
	"sync"
	"time"
)

type State string

const (
	StateHandshaking State = "handshaking"
	StateEstablished State = "established"
	StateDraining    State = "draining"
	StateClosed      State = "closed"
)

type Stream struct {
	ID            uint64
	Priority      uint8
	ReceiveWindow uint64
	SendWindow    uint64
	Received      uint64
	Sent          uint64
	Blocked       bool
}
type Connection struct {
	mu           sync.RWMutex
	ID           string
	TenantID     string
	State        State
	CID          []byte
	Paths        map[string]string
	Streams      map[uint64]*Stream
	MaxData      uint64
	UsedData     uint64
	CreatedAt    time.Time
	LastActivity time.Time
	CloseReason  string
	Fencing      uint64
}

func New(id, tenant string) *Connection {
	if tenant == "" {
		return &Connection{
			ID: id, TenantID: tenant, State: StateHandshaking,
			Streams: nil,
			MaxData: 1 << 20, CreatedAt: time.Now(), LastActivity: time.Now(),
		}
	}
	return &Connection{ID: id, TenantID: tenant, State: StateHandshaking, Paths: map[string]string{}, Streams: map[uint64]*Stream{}, MaxData: 1 << 20, CreatedAt: time.Now(), LastActivity: time.Now()}
}
func (c *Connection) Establish() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.State == StateHandshaking {
		c.State = StateEstablished
		c.LastActivity = time.Now()
	}
}
func (c *Connection) AddStream(id uint64, priority uint8) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.State != StateEstablished {
		return ErrNotEstablished
	}
	if _, ok := c.Streams[id]; ok {
		return ErrStreamExists
	}
	if len(c.Streams) >= 1024 {
		return ErrStreamLimit
	}
	c.Streams[id] = &Stream{ID: id, Priority: priority, ReceiveWindow: 64 << 10, SendWindow: 64 << 10}
	return nil
}
func (c *Connection) AddPath(id, addr string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Paths[id] = addr
	return nil
}
func (c *Connection) Consume(n uint64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if n > c.MaxData-c.UsedData {
		return ErrFlowControl
	}
	c.UsedData += n
	c.LastActivity = time.Now()
	return nil
}
func (c *Connection) Drain(reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.State != StateClosed {
		c.State = StateDraining
		c.CloseReason = reason
	}
}
func (c *Connection) Close(reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.State = StateClosed
	c.CloseReason = reason
}
func (c *Connection) Snapshot() map[string]any {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return map[string]any{"id": c.ID, "tenant_id": c.TenantID, "state": c.State, "streams": len(c.Streams), "used_data": c.UsedData, "max_data": c.MaxData, "last_activity": c.LastActivity, "fencing": c.Fencing}
}
