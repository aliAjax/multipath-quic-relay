package connection

import (
	"errors"
	"math"
	"sort"
	"sync"
	"time"
)

// PathObservation is an aggregate-safe view of data-plane measurements. It
// excludes packet payload and peer secrets from its aggregate view.
type PathObservation struct {
	PathID        string
	ObservedAt    time.Time
	RTT           time.Duration
	Loss          float64
	CongestionWin uint64
	BytesInFlight uint64
	MTU           uint64
}

type PathDiagnosis struct {
	PathID          string        `json:"path_id"`
	Samples         int           `json:"samples"`
	MeanRTT         time.Duration `json:"mean_rtt"`
	Jitter          time.Duration `json:"jitter"`
	MeanLoss        float64       `json:"mean_loss"`
	WindowUse       float64       `json:"window_use"`
	Score           float64       `json:"score"`
	MigrationSafe   bool          `json:"migration_safe"`
	RejectionReason string        `json:"rejection_reason,omitempty"`
}

type Diagnostics struct {
	mu      sync.RWMutex
	limit   int
	samples map[string][]PathObservation
}

func NewDiagnostics(limit int) *Diagnostics {
	if limit < 2 {
		limit = 32
	}
	return &Diagnostics{limit: limit, samples: make(map[string][]PathObservation)}
}

func (d *Diagnostics) Observe(sample PathObservation) error {
	if sample.PathID == "" {
		return errors.New("path id required")
	}
	if sample.ObservedAt.IsZero() {
		return errors.New("observation time required")
	}
	if sample.RTT <= 0 {
		return errors.New("rtt must be positive")
	}
	if math.IsNaN(sample.Loss) || math.IsInf(sample.Loss, 0) || sample.Loss < 0 || sample.Loss > 1 {
		return errors.New("loss outside 0..1")
	}
	if sample.MTU < 1200 || sample.MTU > 65527 {
		return errors.New("mtu outside QUIC datagram bounds")
	}
	if sample.CongestionWin == 0 || sample.BytesInFlight > sample.CongestionWin {
		return errors.New("invalid congestion window usage")
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	items := append(d.samples[sample.PathID], sample)
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].ObservedAt.Before(items[j].ObservedAt)
	})
	if len(items) > d.limit {
		items = append([]PathObservation(nil), items[len(items)-d.limit:]...)
	}
	d.samples[sample.PathID] = items
	return nil
}

func (d *Diagnostics) Diagnose(pathID string) (PathDiagnosis, bool) {
	d.mu.RLock()
	items := append([]PathObservation(nil), d.samples[pathID]...)
	d.mu.RUnlock()
	if len(items) == 0 {
		return PathDiagnosis{}, false
	}
	return diagnose(items), true
}

func diagnose(items []PathObservation) PathDiagnosis {
	result := PathDiagnosis{PathID: items[0].PathID, Samples: len(items)}
	var totalRTT time.Duration
	var totalLoss float64
	var totalUse float64
	for _, item := range items {
		totalRTT += item.RTT
		totalLoss += item.Loss
		totalUse += float64(item.BytesInFlight) / float64(item.CongestionWin)
	}
	result.MeanRTT = totalRTT / time.Duration(len(items))
	result.MeanLoss = totalLoss / float64(len(items))
	result.WindowUse = totalUse / float64(len(items))

	var deviation time.Duration
	for _, item := range items {
		delta := item.RTT - result.MeanRTT
		if delta < 0 {
			delta = -delta
		}
		deviation += delta
	}
	result.Jitter = deviation / time.Duration(len(items))
	rttPenalty := float64(result.MeanRTT.Microseconds()) / 1000
	jitterPenalty := float64(result.Jitter.Microseconds()) / 500
	result.Score = 100 / (1 + rttPenalty + jitterPenalty + result.MeanLoss*200 + result.WindowUse*20)
	result.MigrationSafe = true
	switch {
	case len(items) < 2:
		result.MigrationSafe = false
		result.RejectionReason = "insufficient observations"
	case result.MeanLoss > 0.10:
		result.MigrationSafe = false
		result.RejectionReason = "loss exceeds migration threshold"
	case result.WindowUse > 0.95:
		result.MigrationSafe = false
		result.RejectionReason = "congestion window saturated"
	case result.MeanRTT > 2*time.Second:
		result.MigrationSafe = false
		result.RejectionReason = "round trip time exceeds migration threshold"
	}
	return result
}

func (d *Diagnostics) Rank() []PathDiagnosis {
	d.mu.RLock()
	paths := make(map[string][]PathObservation, len(d.samples))
	for id, items := range d.samples {
		paths[id] = append([]PathObservation(nil), items...)
	}
	d.mu.RUnlock()

	result := make([]PathDiagnosis, 0, len(paths))
	for _, items := range paths {
		if len(items) > 0 {
			result = append(result, diagnose(items))
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].MigrationSafe != result[j].MigrationSafe {
			return result[i].MigrationSafe
		}
		if result[i].Score == result[j].Score {
			return result[i].PathID < result[j].PathID
		}
		return result[i].Score > result[j].Score
	})
	return result
}

func (d *Diagnostics) Remove(pathID string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.samples[pathID]; !ok {
		return false
	}
	delete(d.samples, pathID)
	return true
}
