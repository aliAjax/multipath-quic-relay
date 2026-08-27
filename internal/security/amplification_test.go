package security

import (
	"net"
	"testing"
	"time"
)

func TestAmplificationGuardDefaultDoesNotPanic(t *testing.T) {
	addr := &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 4433}
	g := NewAmplificationGuard(3, 0, 5, time.Minute)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("default guard should not panic: %v", r)
		}
	}()
	if err := g.Receive(addr, 10, time.Now()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
