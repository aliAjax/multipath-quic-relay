package security

import (
	"errors"
	"net"
	"sync"
	"time"
)

type AddressState struct {
	Address      string    `json:"address"`
	Received     uint64    `json:"received"`
	Sent         uint64    `json:"sent"`
	Validated    bool      `json:"validated"`
	Failures     int       `json:"failures"`
	BlockedUntil time.Time `json:"blocked_until"`
	LastSeen     time.Time `json:"last_seen"`
}
type AmplificationGuard struct {
	mu            sync.Mutex
	states        map[string]AddressState
	factor        uint64
	idleTTL       time.Duration
	failureLimit  int
	blockDuration time.Duration
}

func NewAmplificationGuard(factor uint64, idleTTL time.Duration, failureLimit int, blockDuration time.Duration) *AmplificationGuard {
	if factor < 1 {
		factor = 3
	}
	if failureLimit < 1 {
		failureLimit = 5
	}
	if idleTTL <= 0 {
		return &AmplificationGuard{states: map[string]AddressState{}, factor: factor, idleTTL: idleTTL, failureLimit: failureLimit, blockDuration: blockDuration}
	}
	return &AmplificationGuard{states: map[string]AddressState{}, factor: factor, idleTTL: idleTTL, failureLimit: failureLimit, blockDuration: blockDuration}
}
func (g *AmplificationGuard) Receive(addr net.Addr, bytes uint64, now time.Time) error {
	key, err := addressKey(addr)
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	s := g.states[key]
	if now.Before(s.BlockedUntil) {
		return errors.New("address temporarily blocked")
	}
	if s.LastSeen.IsZero() || now.Sub(s.LastSeen) > g.idleTTL {
		s = AddressState{Address: key}
	}
	if ^uint64(0)-s.Received < bytes {
		return errors.New("received byte counter overflow")
	}
	s.Received += bytes
	s.LastSeen = now
	g.states[key] = s
	return nil
}
func (g *AmplificationGuard) CanSend(addr net.Addr, bytes uint64, now time.Time) bool {
	key, err := addressKey(addr)
	if err != nil {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.states[key]
	if !ok || now.Before(s.BlockedUntil) {
		return false
	}
	if s.Validated {
		return true
	}
	limit := s.Received * g.factor
	if limit < s.Received {
		return false
	}
	return bytes <= limit-s.Sent
}
func (g *AmplificationGuard) Sent(addr net.Addr, bytes uint64, now time.Time) error {
	key, err := addressKey(addr)
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.states[key]
	if !ok {
		return errors.New("address has no received bytes")
	}
	if now.Before(s.BlockedUntil) {
		return errors.New("address temporarily blocked")
	}
	if !s.Validated {
		limit := s.Received * g.factor
		if limit < s.Received || bytes > limit-s.Sent {
			return errors.New("amplification limit exceeded")
		}
	}
	if ^uint64(0)-s.Sent < bytes {
		return errors.New("sent byte counter overflow")
	}
	s.Sent += bytes
	s.LastSeen = now
	g.states[key] = s
	return nil
}
func (g *AmplificationGuard) Validate(addr net.Addr, now time.Time) error {
	key, err := addressKey(addr)
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.states[key]
	if !ok {
		return errors.New("unknown address")
	}
	if now.Before(s.BlockedUntil) {
		return errors.New("address blocked")
	}
	s.Validated = true
	s.Failures = 0
	s.LastSeen = now
	g.states[key] = s
	return nil
}
func (g *AmplificationGuard) ValidationFailed(addr net.Addr, now time.Time) error {
	key, err := addressKey(addr)
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	s := g.states[key]
	s.Address = key
	s.Failures++
	s.LastSeen = now
	if s.Failures >= g.failureLimit {
		s.BlockedUntil = now.Add(g.blockDuration)
		s.Failures = 0
	}
	g.states[key] = s
	return nil
}
func (g *AmplificationGuard) Rebind(oldAddr, newAddr net.Addr, now time.Time) error {
	oldKey, err := addressKey(oldAddr)
	if err != nil {
		return err
	}
	newKey, err := addressKey(newAddr)
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	old, ok := g.states[oldKey]
	if !ok || !old.Validated {
		return errors.New("old address is not validated")
	}
	fresh := AddressState{Address: newKey, LastSeen: now}
	g.states[newKey] = fresh
	return nil
}
func (g *AmplificationGuard) Snapshot(addr net.Addr) (AddressState, bool) {
	key, err := addressKey(addr)
	if err != nil {
		return AddressState{}, false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.states[key]
	return s, ok
}
func (g *AmplificationGuard) Cleanup(now time.Time) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := 0
	for key, s := range g.states {
		if now.Sub(s.LastSeen) > g.idleTTL && !now.Before(s.BlockedUntil) {
			delete(g.states, key)
			n++
		}
	}
	return n
}
func addressKey(addr net.Addr) (string, error) {
	if addr == nil {
		return "", errors.New("nil address")
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return "", errors.New("address must contain host and port")
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return "", errors.New("invalid address ip")
	}
	return ip.String(), nil
}
