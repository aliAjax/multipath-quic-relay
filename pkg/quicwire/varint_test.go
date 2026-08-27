package quicwire

import "testing"

func TestVarIntRoundTrip(t *testing.T) {
	for _, v := range []uint64{0, 63, 64, 16383, 16384, 1 << 30, MaxVarInt} {
		b, e := EncodeVarInt(v)
		if e != nil {
			t.Fatal(e)
		}
		got, _, e := DecodeVarInt(b)
		if e != nil || got != v {
			t.Fatalf("%d => %d %v", v, got, e)
		}
	}
}
func TestFramesRejectUnknown(t *testing.T) {
	if _, e := DecodeFrames([]byte{0x40}); e == nil {
		t.Fatal("expected unknown frame rejection")
	}
}
