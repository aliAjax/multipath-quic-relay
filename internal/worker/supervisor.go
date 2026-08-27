package worker

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

type Status string

const (
	StatusIdle       Status = "idle"
	StatusRunning    Status = "running"
	StatusBackingOff Status = "backing_off"
	StatusStopped    Status = "stopped"
	StatusFailed     Status = "failed"
)

type Task func(context.Context) error
type Policy struct {
	InitialBackoff time.Duration
	MaxBackoff     time.Duration
	MaxRetries     int
	ResetAfter     time.Duration
}

func (p Policy) Validate() error {
	if p.InitialBackoff <= 0 {
		return errors.New("initial backoff required")
	}
	if p.MaxBackoff < p.InitialBackoff {
		return errors.New("max backoff below initial")
	}
	if p.MaxRetries < 0 {
		return errors.New("negative retries")
	}
	return nil
}

type Snapshot struct {
	Name      string    `json:"name"`
	Status    Status    `json:"status"`
	Attempts  int       `json:"attempts"`
	Starts    int       `json:"starts"`
	LastStart time.Time `json:"last_start"`
	LastStop  time.Time `json:"last_stop"`
	LastError string    `json:"last_error"`
}
type entry struct {
	snapshot Snapshot
	task     Task
	policy   Policy
	cancel   context.CancelFunc
	done     chan struct{}
}
type Supervisor struct {
	mu      sync.RWMutex
	entries map[string]*entry
	closed  bool
}

func NewSupervisor() *Supervisor { return &Supervisor{entries: map[string]*entry{}} }
func (s *Supervisor) Register(name string, task Task, policy Policy) error {
	if name == "" || task == nil {
		return errors.New("worker name and task required")
	}
	if err := policy.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("supervisor closed")
	}
	if _, ok := s.entries[name]; ok {
		return errors.New("worker already registered")
	}
	s.entries[name] = &entry{snapshot: Snapshot{Name: name, Status: StatusIdle}, task: task, policy: policy, done: make(chan struct{})}
	return nil
}
func (s *Supervisor) Start(parent context.Context, name string) error {
	s.mu.Lock()
	e, ok := s.entries[name]
	if !ok {
		s.mu.Unlock()
		return errors.New("worker not found")
	}
	if e.snapshot.Status == StatusRunning || e.snapshot.Status == StatusBackingOff {
		s.mu.Unlock()
		return errors.New("worker already running")
	}
	ctx, cancel := context.WithCancel(parent)
	e.cancel = cancel
	e.done = make(chan struct{})
	e.snapshot.Status = StatusRunning
	s.mu.Unlock()
	go s.run(ctx, e)
	return nil
}
func (s *Supervisor) run(ctx context.Context, e *entry) {
	defer close(e.done)
	backoff := e.policy.InitialBackoff
	attempts := 0
	for {
		started := time.Now()
		s.update(e, func(v *Snapshot) { v.Status = StatusRunning; v.Starts++; v.LastStart = started })
		err := e.task(ctx)
		stopped := time.Now()
		if ctx.Err() != nil {
			s.update(e, func(v *Snapshot) { v.Status = StatusStopped; v.LastStop = stopped })
			return
		}
		if err == nil {
			s.update(e, func(v *Snapshot) { v.Status = StatusStopped; v.LastStop = stopped; v.LastError = "" })
			return
		}
		attempts++
		s.update(e, func(v *Snapshot) { v.Attempts = attempts; v.LastError = err.Error(); v.LastStop = stopped })
		if attempts > e.policy.MaxRetries {
			s.update(e, func(v *Snapshot) { v.Status = StatusFailed })
			return
		}
		if stopped.Sub(started) >= e.policy.ResetAfter {
			attempts = 0
			backoff = e.policy.InitialBackoff
		}
		s.update(e, func(v *Snapshot) { v.Status = StatusBackingOff })
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			s.update(e, func(v *Snapshot) { v.Status = StatusStopped })
			return
		case <-timer.C:
		}
		backoff *= 2
		if backoff > e.policy.MaxBackoff {
			backoff = e.policy.MaxBackoff
		}
	}
}
func (s *Supervisor) update(e *entry, fn func(*Snapshot)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&e.snapshot)
}
func (s *Supervisor) Stop(ctx context.Context, name string) error {
	s.mu.RLock()
	e, ok := s.entries[name]
	if !ok {
		s.mu.RUnlock()
		return errors.New("worker not found")
	}
	cancel := e.cancel
	done := e.done
	s.mu.RUnlock()
	if cancel == nil {
		return errors.New("worker not started")
	}
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("stop worker %s: %w", name, ctx.Err())
	}
}
func (s *Supervisor) StopAll(ctx context.Context) error {
	s.mu.Lock()
	s.closed = true
	var dones []<-chan struct{}
	for _, e := range s.entries {
		if e.cancel != nil {
			e.cancel()
			dones = append(dones, e.done)
		}
	}
	s.mu.Unlock()
	for _, done := range dones {
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}
func (s *Supervisor) Snapshot(name string) (Snapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.entries[name]
	if !ok {
		return Snapshot{}, false
	}
	return e.snapshot, true
}
func (s *Supervisor) List() []Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Snapshot, 0, len(s.entries))
	for _, e := range s.entries {
		out = append(out, e.snapshot)
	}
	return out
}
