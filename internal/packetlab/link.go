package packetlab

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math/rand"
	"sort"
	"sync"
	"time"
)

type Profile struct {
	Seed       int64         `json:"seed"`
	Loss       float64       `json:"loss"`
	Duplicate  float64       `json:"duplicate"`
	Reorder    float64       `json:"reorder"`
	MinDelay   time.Duration `json:"min_delay"`
	MaxDelay   time.Duration `json:"max_delay"`
	MTU        int           `json:"mtu"`
	QueueLimit int           `json:"queue_limit"`
}

func (p Profile) Validate() error {
	if p.Loss < 0 || p.Loss > 1 || p.Duplicate < 0 || p.Duplicate > 1 || p.Reorder < 0 || p.Reorder > 1 {
		return errors.New("probabilities outside 0..1")
	}
	if p.MinDelay < 0 || p.MaxDelay < p.MinDelay {
		return errors.New("invalid delay range")
	}
	if p.MTU < 1200 || p.MTU > 65527 {
		return errors.New("invalid MTU")
	}
	if p.QueueLimit < 1 {
		return errors.New("queue limit required")
	}
	return nil
}

type Packet struct {
	Sequence    uint64    `json:"sequence"`
	Direction   string    `json:"direction"`
	Payload     []byte    `json:"-"`
	PayloadHash string    `json:"payload_hash"`
	ReceivedAt  time.Time `json:"received_at"`
	DeliverAt   time.Time `json:"deliver_at"`
	Duplicate   bool      `json:"duplicate"`
	Dropped     bool      `json:"dropped"`
	DropReason  string    `json:"drop_reason"`
}
type Event struct {
	Sequence uint64    `json:"sequence"`
	Kind     string    `json:"kind"`
	At       time.Time `json:"at"`
	Hash     string    `json:"hash"`
	Detail   string    `json:"detail"`
}
type Link struct {
	mu       sync.Mutex
	profile  Profile
	rng      *rand.Rand
	queue    []Packet
	events   []Event
	sequence uint64
	closed   bool
}

func New(profile Profile) (*Link, error) {
	if e := profile.Validate(); e != nil {
		return nil, e
	}
	return &Link{profile: profile, rng: rand.New(rand.NewSource(profile.Seed))}, nil
}
func (l *Link) Submit(direction string, payload []byte, now time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return errors.New("link closed")
	}
	l.sequence++
	p := Packet{Sequence: l.sequence, Direction: direction, ReceivedAt: now, PayloadHash: digest(payload)}
	if len(payload) > l.profile.MTU {
		p.Dropped = true
		p.DropReason = "mtu exceeded"
		l.record(p, "drop")
		return nil
	}
	if len(l.queue) >= l.profile.QueueLimit {
		p.Dropped = true
		p.DropReason = "queue full"
		l.record(p, "drop")
		return nil
	}
	if l.rng.Float64() < l.profile.Loss {
		p.Dropped = true
		p.DropReason = "injected loss"
		l.record(p, "drop")
		return nil
	}
	p.Payload = append([]byte(nil), payload...)
	p.DeliverAt = now.Add(l.delay())
	l.queue = append(l.queue, p)
	l.record(p, "queued")
	if l.rng.Float64() < l.profile.Duplicate {
		d := p
		d.Duplicate = true
		d.DeliverAt = d.DeliverAt.Add(l.delay() / 4)
		l.queue = append(l.queue, d)
		l.record(d, "duplicate")
	}
	if len(l.queue) > 1 && l.rng.Float64() < l.profile.Reorder {
		i := len(l.queue) - 1
		l.queue[i], l.queue[i-1] = l.queue[i-1], l.queue[i]
		l.events = append(l.events, Event{Sequence: p.Sequence, Kind: "reorder", At: now, Hash: p.PayloadHash})
	}
	return nil
}
func (l *Link) delay() time.Duration {
	span := l.profile.MaxDelay - l.profile.MinDelay
	if span <= 0 {
		return l.profile.MinDelay
	}
	return l.profile.MinDelay + time.Duration(l.rng.Int63n(int64(span)+1))
}
func (l *Link) Deliver(now time.Time) []Packet {
	l.mu.Lock()
	defer l.mu.Unlock()
	var ready, pending []Packet
	for _, p := range l.queue {
		if !p.DeliverAt.After(now) {
			ready = append(ready, p)
			l.record(p, "delivered")
		} else {
			pending = append(pending, p)
		}
	}
	l.queue = pending
	sort.SliceStable(ready, func(i, j int) bool { return ready[i].DeliverAt.Before(ready[j].DeliverAt) })
	return ready
}
func (l *Link) Run(ctx context.Context, out chan<- Packet) {
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			for _, p := range l.Deliver(now) {
				select {
				case out <- p:
				case <-ctx.Done():
					return
				}
			}
		}
	}
}
func (l *Link) Events() []Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Event(nil), l.events...)
}
func (l *Link) Pending() int { l.mu.Lock(); defer l.mu.Unlock(); return len(l.queue) }
func (l *Link) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
	for i := range l.queue {
		wipe(l.queue[i].Payload)
	}
	l.queue = nil
}
func (l *Link) record(p Packet, kind string) {
	l.events = append(l.events, Event{Sequence: p.Sequence, Kind: kind, At: time.Now(), Hash: p.PayloadHash, Detail: p.DropReason})
	if len(l.events) > 10000 {
		l.events = append([]Event(nil), l.events[len(l.events)-10000:]...)
	}
}
func digest(payload []byte) string { x := sha256.Sum256(payload); return hex.EncodeToString(x[:]) }
func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

type Replay struct {
	Events  []Event `json:"events"`
	Profile Profile `json:"profile"`
	Digest  string  `json:"digest"`
}

func BuildReplay(profile Profile, events []Event) Replay {
	copyEvents := append([]Event(nil), events...)
	h := sha256.New()
	for _, e := range copyEvents {
		h.Write([]byte(e.Kind))
		h.Write([]byte(e.Hash))
		h.Write([]byte(e.Detail))
	}
	return Replay{Events: copyEvents, Profile: profile, Digest: hex.EncodeToString(h.Sum(nil))}
}
