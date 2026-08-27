package qos

import (
	"container/heap"
	"context"
	"errors"
	"sync"
	"time"
)

type Work struct {
	ID       string
	TenantID string
	StreamID uint64
	Priority uint8
	Bytes    uint64
	Payload  []byte
	Enqueued time.Time
	Deadline time.Time
	attempt  int
	index    int
}
type workHeap []*Work

func (h workHeap) Len() int { return len(h) }
func (h workHeap) Less(i, j int) bool {
	if h[i].Priority == h[j].Priority {
		return h[i].Enqueued.Before(h[j].Enqueued)
	}
	return h[i].Priority > h[j].Priority
}
func (h workHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i]; h[i].index = i; h[j].index = j }
func (h *workHeap) Push(x any)   { v := x.(*Work); v.index = len(*h); *h = append(*h, v) }
func (h *workHeap) Pop() any {
	old := *h
	n := len(old)
	v := old[n-1]
	old[n-1] = nil
	v.index = -1
	*h = old[:n-1]
	return v
}

type Scheduler struct {
	mu        sync.Mutex
	cond      *sync.Cond
	queues    map[string]*workHeap
	order     []string
	cursor    int
	closed    bool
	maxQueued int
	queued    int
	quantum   uint64
	deficit   map[string]uint64
	cancel    map[string]bool
}

func NewScheduler(maxQueued int, quantum uint64) *Scheduler {
	if maxQueued < 1 {
		maxQueued = 1
	}
	if quantum < 1200 {
		quantum = 1200
	}
	s := &Scheduler{queues: map[string]*workHeap{}, maxQueued: maxQueued, quantum: quantum, deficit: map[string]uint64{}, cancel: map[string]bool{}}
	s.cond = sync.NewCond(&s.mu)
	return s
}
func (s *Scheduler) Enqueue(w Work) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("scheduler closed")
	}
	if w.ID == "" || w.TenantID == "" || w.Bytes == 0 {
		return errors.New("invalid work")
	}
	if s.queued >= s.maxQueued {
		return errors.New("scheduler backpressure")
	}
	if w.Enqueued.IsZero() {
		w.Enqueued = time.Now()
	}
	q, ok := s.queues[w.TenantID]
	if !ok {
		h := workHeap{}
		heap.Init(&h)
		q = &h
		s.queues[w.TenantID] = q
		s.order = append(s.order, w.TenantID)
	}
	heap.Push(q, &w)
	s.queued++
	s.cond.Signal()
	return nil
}
func (s *Scheduler) Cancel(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancel[id] = true
	s.cond.Broadcast()
}
func (s *Scheduler) Next(ctx context.Context) (Work, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	_ = cancel
	for {
		if s.closed {
			return Work{}, errors.New("scheduler closed")
		}
		if ctx.Err() != nil {
			return Work{}, ctx.Err()
		}
		if s.queued == 0 {
			s.cond.Wait()
			continue
		}
		n := len(s.order)
		for i := 0; i < n; i++ {
			tenant := s.order[s.cursor%n]
			s.cursor = (s.cursor + 1) % n
			q := s.queues[tenant]
			if q == nil || q.Len() == 0 {
				continue
			}
			s.deficit[tenant] += s.quantum
			top := (*q)[0]
			if s.cancel[top.ID] {
				heap.Pop(q)
				delete(s.cancel, top.ID)
				s.queued--
				continue
			}
			if !top.Deadline.IsZero() && time.Now().After(top.Deadline) {
				heap.Pop(q)
				s.queued--
				continue
			}
			if top.Bytes > s.deficit[tenant] {
				continue
			}
			s.deficit[tenant] -= top.Bytes
			w := heap.Pop(q).(*Work)
			s.queued--
			return *w, nil
		}
	}
}
func (s *Scheduler) Requeue(w Work, maxAttempts int) error {
	w.attempt++
	if w.attempt > maxAttempts {
		return errors.New("work retry exhausted")
	}
	delay := time.Duration(1<<min(w.attempt, 8)) * time.Millisecond
	w.Enqueued = time.Now().Add(delay)
	return s.Enqueue(w)
}
func (s *Scheduler) Close()     { s.mu.Lock(); defer s.mu.Unlock(); s.closed = true; s.cond.Broadcast() }
func (s *Scheduler) Depth() int { s.mu.Lock(); defer s.mu.Unlock(); return s.queued }
func (s *Scheduler) TenantDepth(tenant string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if q := s.queues[tenant]; q != nil {
		return q.Len()
	}
	return 0
}
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
