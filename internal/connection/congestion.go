package connection

import (
	"errors"
	"sync"
	"time"
)

type CongestionState string

const (
	CongestionSlowStart CongestionState = "slow_start"
	CongestionAvoidance CongestionState = "avoidance"
	CongestionRecovery  CongestionState = "recovery"
	CongestionRecovering CongestionState = "recovering"
)

type CongestionController struct {
	mu            sync.Mutex
	mtu           uint64
	cwnd          uint64
	ssthresh      uint64
	bytesInFlight uint64
	recoveryStart time.Time
	state         CongestionState
	minWindow     uint64
}

func NewCongestionController(mtu uint64) *CongestionController {
	if mtu < 1200 {
		mtu = 1200
	}
	initial := 10 * mtu
	if initial > 14720 {
		initial = 14720
	}
	return &CongestionController{mtu: mtu, cwnd: initial, ssthresh: ^uint64(0), state: CongestionSlowStart, minWindow: 2 * mtu}
}
func (c *CongestionController) CanSend(bytes uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return bytes <= c.cwnd-c.bytesInFlight
}
func (c *CongestionController) OnSent(bytes uint64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if bytes > c.cwnd-c.bytesInFlight {
		return errors.New("congestion window exhausted")
	}
	c.bytesInFlight += bytes
	return nil
}
func (c *CongestionController) OnAck(bytes uint64, sentAt time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if bytes > c.bytesInFlight {
		bytes = c.bytesInFlight
	}
	c.bytesInFlight -= bytes
	if c.state == CongestionRecovering {
		return
	}
	if !c.recoveryStart.IsZero() && !sentAt.After(c.recoveryStart) {
		return
	}
	if c.cwnd < c.ssthresh {
		c.state = CongestionSlowStart
		c.cwnd += bytes
	} else {
		c.state = CongestionAvoidance
		inc := c.mtu * bytes / c.cwnd
		if inc == 0 {
			inc = 1
		}
		c.cwnd += inc
	}
}
func (c *CongestionController) OnLoss(bytes uint64, sentAt time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if bytes > c.bytesInFlight {
		bytes = c.bytesInFlight
	}
	c.bytesInFlight -= bytes
	if !c.recoveryStart.IsZero() && !sentAt.After(c.recoveryStart) {
		return
	}
	c.recoveryStart = time.Now()
	c.ssthresh = c.cwnd / 2
	if c.ssthresh < c.minWindow {
		c.ssthresh = c.minWindow
	}
	c.cwnd = c.ssthresh
	c.state = CongestionRecovering
}
func (c *CongestionController) OnPersistentCongestion() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cwnd = c.minWindow
	c.ssthresh = c.minWindow
	c.state = CongestionRecovery
	c.recoveryStart = time.Now()
}
func (c *CongestionController) SetMTU(mtu uint64) error {
	if mtu < 1200 || mtu > 65527 {
		return errors.New("invalid QUIC MTU")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	ratio := float64(mtu) / float64(c.mtu)
	c.mtu = mtu
	c.cwnd = uint64(float64(c.cwnd) * ratio)
	c.minWindow = 2 * mtu
	if c.cwnd < c.minWindow {
		c.cwnd = c.minWindow
	}
	return nil
}

type CongestionSnapshot struct {
	State         CongestionState `json:"state"`
	MTU           uint64          `json:"mtu"`
	Window        uint64          `json:"window"`
	Threshold     uint64          `json:"threshold"`
	BytesInFlight uint64          `json:"bytes_in_flight"`
}

func (c *CongestionController) Snapshot() CongestionSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return CongestionSnapshot{State: c.state, MTU: c.mtu, Window: c.cwnd, Threshold: c.ssthresh, BytesInFlight: c.bytesInFlight}
}
