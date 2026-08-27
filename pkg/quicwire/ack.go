package quicwire

import (
	"errors"
	"sort"
	"sync"
	"time"
)

type PacketRange struct {
	Smallest uint64 `json:"smallest"`
	Largest  uint64 `json:"largest"`
}

func (r PacketRange) Valid() bool            { return r.Smallest <= r.Largest }
func (r PacketRange) Contains(v uint64) bool { return v >= r.Smallest && v <= r.Largest }

type AckSet struct {
	mu        sync.RWMutex
	ranges    []PacketRange
	received  time.Time
	largest   uint64
	maxRanges int
}

func NewAckSet(maxRanges int) *AckSet {
	if maxRanges < 1 {
		maxRanges = 1
	}
	return &AckSet{maxRanges: maxRanges}
}
func (a *AckSet) Add(pn uint64, at time.Time) error {
	if pn > MaxVarInt {
		return errors.New("packet number exceeds QUIC limit")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ranges = append(a.ranges, PacketRange{Smallest: pn, Largest: pn})
	a.ranges = normalizeRanges(a.ranges)
	if len(a.ranges) > a.maxRanges {
		a.ranges = a.ranges[len(a.ranges)-a.maxRanges:]
	}
	if pn >= a.largest {
		a.largest = pn
		a.received = at
	}
	return nil
}
func (a *AckSet) Contains(pn uint64) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, r := range a.ranges {
		if r.Contains(pn) {
			return true
		}
	}
	return false
}
func (a *AckSet) Largest() (uint64, time.Time, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.largest, a.received, len(a.ranges) > 0
}
func (a *AckSet) Ranges() []PacketRange {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return append([]PacketRange(nil), a.ranges...)
}
func (a *AckSet) Encode(delay time.Duration, exponent uint8) (Frame, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if len(a.ranges) == 0 {
		return Frame{}, errors.New("ack set empty")
	}
	if exponent > 20 {
		return Frame{}, errors.New("ack delay exponent too large")
	}
	largest := a.ranges[len(a.ranges)-1].Largest
	encoded := uint64(delay.Microseconds()) >> exponent
	ranges := make([][2]uint64, 0, len(a.ranges))
	for i := len(a.ranges) - 1; i >= 0; i-- {
		ranges = append(ranges, [2]uint64{a.ranges[i].Smallest, a.ranges[i].Largest})
	}
	return Frame{Type: ACK, LargestAck: largest, AckDelay: encoded, Ranges: ranges}, nil
}
func normalizeRanges(in []PacketRange) []PacketRange {
	if len(in) == 0 {
		return nil
	}
	sort.Slice(in, func(i, j int) bool {
		if in[i].Smallest == in[j].Smallest {
			return in[i].Largest < in[j].Largest
		}
		return in[i].Smallest < in[j].Smallest
	})
	out := make([]PacketRange, 0, len(in))
	for _, r := range in {
		if !r.Valid() {
			continue
		}
		if len(out) == 0 {
			out = append(out, r)
			continue
		}
		last := &out[len(out)-1]
		adjacent := last.Largest != MaxVarInt && r.Smallest == last.Largest+1
		if r.Smallest <= last.Largest || adjacent {
			if r.Largest > last.Largest {
				last.Largest = r.Largest
			}
			continue
		}
		out = append(out, r)
	}
	return out
}

type PacketNumberDecoder struct {
	mu          sync.Mutex
	largest     uint64
	initialized bool
	bits        uint8
}

func NewPacketNumberDecoder(bits uint8) (*PacketNumberDecoder, error) {
	if bits != 8 && bits != 16 && bits != 24 && bits != 32 {
		return nil, errors.New("packet number bits must be 8 16 24 or 32")
	}
	return &PacketNumberDecoder{bits: bits}, nil
}
func (d *PacketNumberDecoder) Decode(truncated uint64) (uint64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	window := uint64(1) << d.bits
	if truncated >= window {
		return 0, errors.New("truncated packet number outside window")
	}
	if !d.initialized {
		d.largest = truncated
		d.initialized = true
		return truncated, nil
	}
	half := window / 2
	expected := d.largest + 1
	candidate := (expected &^ (window - 1)) | truncated
	if candidate+half <= expected && candidate+window <= MaxVarInt {
		candidate += window
	} else if candidate > expected+half && candidate >= window {
		candidate -= window
	}
	if candidate > d.largest {
		d.largest = candidate
	}
	return candidate, nil
}
func (d *PacketNumberDecoder) Largest() (uint64, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.largest, d.initialized
}

type SentPacket struct {
	Number       uint64
	SentAt       time.Time
	Bytes        int
	AckEliciting bool
	InFlight     bool
	PathID       string
}
type LossDetector struct {
	mu          sync.Mutex
	sent        map[uint64]SentPacket
	latestRTT   time.Duration
	smoothedRTT time.Duration
	rttVariance time.Duration
	minRTT      time.Duration
	maxAckDelay time.Duration
}

func NewLossDetector(maxAckDelay time.Duration) *LossDetector {
	return &LossDetector{sent: map[uint64]SentPacket{}, maxAckDelay: maxAckDelay}
}
func (l *LossDetector) Sent(p SentPacket) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.sent[p.Number]; ok {
		return errors.New("duplicate sent packet")
	}
	l.sent[p.Number] = p
	return nil
}
func (l *LossDetector) Acknowledge(ranges []PacketRange, ackDelay time.Duration, now time.Time) ([]SentPacket, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var acked []SentPacket
	var latest *SentPacket
	for pn, p := range l.sent {
		for _, r := range ranges {
			if r.Contains(pn) {
				acked = append(acked, p)
				x := p
				latest = &x
				delete(l.sent, pn)
				break
			}
		}
	}
	if len(acked) == 0 {
		return nil, errors.New("ack does not cover outstanding packet")
	}
	sort.Slice(acked, func(i, j int) bool { return acked[i].Number < acked[j].Number })
	latest = &acked[len(acked)-1]
	sample := now.Sub(latest.SentAt)
	if sample < 0 {
		return nil, errors.New("ack time precedes send")
	}
	l.updateRTT(sample, ackDelay)
	return acked, nil
}
func (l *LossDetector) updateRTT(sample, ackDelay time.Duration) {
	l.latestRTT = sample
	if l.minRTT == 0 || sample < l.minRTT {
		l.minRTT = sample
	}
	adjusted := sample
	if sample-l.minRTT > ackDelay {
		adjusted -= ackDelay
	}
	if l.smoothedRTT == 0 {
		l.smoothedRTT = adjusted
		l.rttVariance = adjusted / 2
		return
	}
	delta := l.smoothedRTT - adjusted
	if delta < 0 {
		delta = -delta
	}
	l.rttVariance = (3*l.rttVariance + delta) / 4
	l.smoothedRTT = (7*l.smoothedRTT + adjusted) / 8
}
func (l *LossDetector) DetectLost(largestAck uint64, now time.Time) []SentPacket {
	l.mu.Lock()
	defer l.mu.Unlock()
	threshold := l.smoothedRTT * 9 / 8
	if threshold < time.Millisecond {
		threshold = time.Millisecond
	}
	var lost []SentPacket
	for pn, p := range l.sent {
		byPacket := largestAck >= pn+3
		byTime := now.Sub(p.SentAt) >= threshold
		if byPacket || byTime {
			lost = append(lost, p)
			delete(l.sent, pn)
		}
	}
	sort.Slice(lost, func(i, j int) bool { return lost[i].Number < lost[j].Number })
	return lost
}
func (l *LossDetector) PTO() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.smoothedRTT == 0 {
		return time.Second
	}
	variance := 4 * l.rttVariance
	if variance < time.Millisecond {
		variance = time.Millisecond
	}
	return l.smoothedRTT + variance + l.maxAckDelay
}
func (l *LossDetector) Outstanding() int { l.mu.Lock(); defer l.mu.Unlock(); return len(l.sent) }
