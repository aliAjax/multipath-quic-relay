package application_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/acme/multipath-quic-relay/internal/application"
	"github.com/acme/multipath-quic-relay/internal/pathmanager"
	"github.com/acme/multipath-quic-relay/internal/qos"
)

func TestConnectionListDoesNotRaceWithOpen(t *testing.T) {
	svc := application.New()
	if err := svc.Quotas.Set(qos.TenantQuota{TenantID: "t", BytesPerSecond: 1 << 20, Concurrent: 100000, Priority: 1}); err != nil {
		t.Fatal(err)
	}
	c0, err := svc.OpenConnection("t")
	if err != nil {
		t.Fatal(err)
	}

	const N = 64
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < N; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			<-start
			_, _ = svc.OpenConnection("t")
		}(i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_ = len(svc.Repo.ListConnections())
		}()
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, _ = svc.Repo.GetConnection(c0.ID)
		}()
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			<-start
			svc.Repo.PutPath(pathmanager.Path{ID: fmt.Sprintf("p%d", n), Address: "127.0.0.1:4433"})
		}(i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_ = len(svc.Repo.ListPaths())
		}()
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			<-start
			_ = c0.AddStream(uint64(n), 0)
		}(i)
	}
	close(start)
	wg.Wait()

	if got := len(svc.Repo.ListConnections()); got != N+1 {
		t.Fatalf("expected %d connections, got %d", N+1, got)
	}
}
