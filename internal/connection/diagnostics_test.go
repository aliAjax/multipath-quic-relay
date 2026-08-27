package connection

import (
	"testing"
	"time"
)

func TestDiagnosticsRanksSafePathFirst(t *testing.T) {
	d := NewDiagnostics(8)
	now := time.Now()
	for i := 0; i < 2; i++ {
		if err := d.Observe(PathObservation{PathID: "stable", ObservedAt: now.Add(time.Duration(i) * time.Second), RTT: 20 * time.Millisecond, Loss: .01, CongestionWin: 1000, BytesInFlight: 300, MTU: 1400}); err != nil {
			t.Fatal(err)
		}
		if err := d.Observe(PathObservation{PathID: "lossy", ObservedAt: now.Add(time.Duration(i) * time.Second), RTT: 10 * time.Millisecond, Loss: .3, CongestionWin: 1000, BytesInFlight: 100, MTU: 1400}); err != nil {
			t.Fatal(err)
		}
	}
	ranked := d.Rank()
	if len(ranked) != 2 || ranked[0].PathID != "stable" || !ranked[0].MigrationSafe {
		t.Fatalf("unexpected ranking: %#v", ranked)
	}
	if ranked[1].MigrationSafe || ranked[1].RejectionReason == "" {
		t.Fatalf("lossy path should be rejected: %#v", ranked[1])
	}
}

func TestDiagnosticsRejectsMalformedSample(t *testing.T) {
	d := NewDiagnostics(4)
	err := d.Observe(PathObservation{PathID: "bad", ObservedAt: time.Now(), RTT: time.Millisecond, Loss: 2, CongestionWin: 100, BytesInFlight: 10, MTU: 1200})
	if err == nil {
		t.Fatal("expected invalid loss rejection")
	}
	if _, ok := d.Diagnose("missing"); ok {
		t.Fatal("missing path unexpectedly diagnosed")
	}
}
