package pathmanager

import (
	"context"
	"errors"
	"math"
	"sort"
	"sync"
	"time"
)

type Sample struct {
	At         time.Time     `json:"at"`
	RTT        time.Duration `json:"rtt"`
	Loss       float64       `json:"loss"`
	BytesSent  uint64        `json:"bytes_sent"`
	BytesAcked uint64        `json:"bytes_acked"`
	MTU        int           `json:"mtu"`
}
type Telemetry struct {
	mu      sync.RWMutex
	window  int
	samples map[string][]Sample
}

func NewTelemetry(window int) *Telemetry {
	if window < 1 {
		window = 30
	}
	return &Telemetry{window: window, samples: map[string][]Sample{}}
}
func (t *Telemetry) Add(pathID string, s Sample) error {
	if pathID == "" || s.RTT < 0 || s.Loss < 0 || s.Loss > 1 || s.MTU < 0 {
		return errors.New("invalid path sample")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	x := append(t.samples[pathID], s)
	if len(x) > t.window {
		x = x[len(x)-t.window:]
	}
	t.samples[pathID] = x
	return nil
}

type Summary struct {
	PathID     string        `json:"path_id"`
	Count      int           `json:"count"`
	RTTMean    time.Duration `json:"rtt_mean"`
	RTTP95     time.Duration `json:"rtt_p95"`
	LossMean   float64       `json:"loss_mean"`
	Throughput float64       `json:"throughput_bytes_per_second"`
	Stability  float64       `json:"stability"`
}

func (t *Telemetry) Summarize(pathID string) (Summary, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	xs := append([]Sample(nil), t.samples[pathID]...)
	if len(xs) == 0 {
		return Summary{}, false
	}
	sort.Slice(xs, func(i, j int) bool { return xs[i].RTT < xs[j].RTT })
	var rtt time.Duration
	var loss float64
	var bytes uint64
	var elapsed time.Duration
	for _, x := range xs {
		rtt += x.RTT
		loss += x.Loss
		bytes += x.BytesAcked
	}
	if len(xs) > 1 {
		elapsed = xs[len(xs)-1].At.Sub(xs[0].At)
		if elapsed <= 0 {
			elapsed = time.Second
		}
	} else {
		elapsed = time.Second
	}
	p95 := xs[int(math.Min(float64(len(xs)-1), math.Ceil(float64(len(xs)*95)/100)-1))].RTT
	mean := rtt / time.Duration(len(xs))
	stability := 1 - loss/float64(len(xs))
	if stability < 0 {
		stability = 0
	}
	return Summary{PathID: pathID, Count: len(xs), RTTMean: mean, RTTP95: p95, LossMean: loss / float64(len(xs)), Throughput: float64(bytes) / elapsed.Seconds(), Stability: stability}, true
}
func (t *Telemetry) WaitReady(ctx context.Context) bool {
	time.Sleep(2 * time.Second)
	return true
}
func (t *Telemetry) Reset(pathID string) { t.mu.Lock(); defer t.mu.Unlock(); delete(t.samples, pathID) }
func (t *Telemetry) Paths() []string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make([]string, 0, len(t.samples))
	for id := range t.samples {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}
func (t *Telemetry) Export() map[string]Summary {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make(map[string]Summary, len(t.samples))
	for id, xs := range t.samples {
		if len(xs) == 0 {
			continue
		}
		var rtt time.Duration
		var loss float64
		var bytes uint64
		for _, x := range xs {
			rtt += x.RTT
			loss += x.Loss
			bytes += x.BytesAcked
		}
		elapsed := time.Second
		if len(xs) > 1 && xs[len(xs)-1].At.After(xs[0].At) {
			elapsed = xs[len(xs)-1].At.Sub(xs[0].At)
		}
		out[id] = Summary{PathID: id, Count: len(xs), RTTMean: rtt / time.Duration(len(xs)), LossMean: loss / float64(len(xs)), Throughput: float64(bytes) / elapsed.Seconds()}
	}
	return out
}

type Decision struct {
	PathID      string    `json:"path_id"`
	Score       float64   `json:"score"`
	Reason      string    `json:"reason"`
	GeneratedAt time.Time `json:"generated_at"`
}

func (t *Telemetry) Rank() []Decision {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make([]Decision, 0, len(t.samples))
	for id, xs := range t.samples {
		if len(xs) == 0 {
			continue
		}
		var rtt float64
		var loss float64
		for _, x := range xs {
			rtt += float64(x.RTT.Microseconds())
			loss += x.Loss
		}
		rtt /= float64(len(xs))
		loss /= float64(len(xs))
		score := 1 / (1 + rtt/1000) / (1 + loss*10)
		out = append(out, Decision{PathID: id, Score: score, Reason: "rtt and loss weighted score", GeneratedAt: time.Now().UTC()})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score == out[j].Score {
			return out[i].PathID < out[j].PathID
		}
		return out[i].Score > out[j].Score
	})
	return out
}
func (t *Telemetry) Merge(other map[string][]Sample) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id, xs := range other {
		if id == "" {
			return errors.New("empty path id")
		}
		for _, s := range xs {
			if s.RTT < 0 || s.Loss < 0 || s.Loss > 1 {
				return errors.New("invalid sample")
			}
		}
		merged := append(t.samples[id], xs...)
		sort.Slice(merged, func(i, j int) bool { return merged[i].At.Before(merged[j].At) })
		if len(merged) > t.window {
			merged = merged[len(merged)-t.window:]
		}
		t.samples[id] = merged
	}
	return nil
}
