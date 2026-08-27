package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"sync"
	"time"
)

type ReplayCache struct {
	mu       sync.Mutex
	entries  map[[32]byte]time.Time
	ttl      time.Duration
	capacity int
}

func NewReplayCache(ttl time.Duration, capacity int) *ReplayCache {
	if capacity < 1 {
		capacity = 1
	}
	return &ReplayCache{entries: map[[32]byte]time.Time{}, ttl: ttl, capacity: capacity}
}
func (c *ReplayCache) Accept(ticket, clientNonce []byte, now time.Time) bool {
	key := sha256.Sum256(append(append([]byte(nil), ticket...), clientNonce...))
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, expiry := range c.entries {
		if !now.Before(expiry) {
			delete(c.entries, k)
		}
	}
	if _, ok := c.entries[key]; ok {
		return false
	}
	if len(c.entries) >= c.capacity {
		return false
	}
	c.entries[key] = now.Add(c.ttl)
	return true
}
func (c *ReplayCache) Size() int { c.mu.Lock(); defer c.mu.Unlock(); return len(c.entries) }

type KeyPhase struct {
	mu         sync.RWMutex
	phase      uint64
	current    []byte
	previous   []byte
	updated    time.Time
	packets    uint64
	maxPackets uint64
}

func NewKeyPhase(maxPackets uint64) (*KeyPhase, error) {
	if maxPackets < 1 {
		return nil, errors.New("max packets required")
	}
	k := make([]byte, 32)
	if _, e := rand.Read(k); e != nil {
		return nil, e
	}
	return &KeyPhase{current: k, updated: time.Now(), maxPackets: maxPackets}, nil
}
func (k *KeyPhase) Current() (uint64, []byte) {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return k.phase, append([]byte(nil), k.current...)
}
func (k *KeyPhase) Consume() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.packets++
	return k.packets <= k.maxPackets
}
func (k *KeyPhase) Rotate(material []byte) error {
	if len(material) < 32 {
		return errors.New("key material too short")
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	wipe(k.previous)
	k.previous = k.current
	k.current = append([]byte(nil), material[:32]...)
	k.phase++
	k.packets = 0
	k.updated = time.Now()
	return nil
}
func (k *KeyPhase) Erase() {
	k.mu.Lock()
	defer k.mu.Unlock()
	wipe(k.current)
	wipe(k.previous)
	k.current = nil
	k.previous = nil
}
func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

type TokenManager struct {
	key []byte
	ttl time.Duration
}

func NewTokenManager(key []byte, ttl time.Duration) (*TokenManager, error) {
	if len(key) < 32 {
		return nil, errors.New("token key too short")
	}
	return &TokenManager{key: append([]byte(nil), key...), ttl: ttl}, nil
}
func (t *TokenManager) Issue(clientIP string, odcid []byte, now time.Time) string {
	payload := make([]byte, 8)
	binary.BigEndian.PutUint64(payload, uint64(now.Unix()))
	payload = append(payload, byte(len(clientIP)))
	payload = append(payload, clientIP...)
	payload = append(payload, byte(len(odcid)))
	payload = append(payload, odcid...)
	mac := hmac.New(sha256.New, t.key)
	mac.Write(payload)
	return base64.RawURLEncoding.EncodeToString(append(payload, mac.Sum(nil)...))
}
func (t *TokenManager) Verify(token, clientIP string, now time.Time) ([]byte, error) {
	raw, e := base64.RawURLEncoding.DecodeString(token)
	if e != nil || len(raw) < 42 {
		return nil, errors.New("invalid retry token")
	}
	payload, sig := raw[:len(raw)-32], raw[len(raw)-32:]
	mac := hmac.New(sha256.New, t.key)
	mac.Write(payload)
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return nil, errors.New("retry token signature mismatch")
	}
	issued := time.Unix(int64(binary.BigEndian.Uint64(payload[:8])), 0)
	if now.Before(issued) || now.Sub(issued) > t.ttl {
		return nil, errors.New("retry token expired")
	}
	p := 8
	if p >= len(payload) {
		return nil, errors.New("retry token malformed")
	}
	n := int(payload[p])
	p++
	if p+n >= len(payload) || string(payload[p:p+n]) != clientIP {
		return nil, errors.New("retry token client mismatch")
	}
	p += n
	n = int(payload[p])
	p++
	if p+n != len(payload) {
		return nil, errors.New("retry token malformed")
	}
	return append([]byte(nil), payload[p:]...), nil
}
