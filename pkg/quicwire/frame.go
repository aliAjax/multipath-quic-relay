package quicwire

import (
	"encoding/binary"
	"fmt"
)

type FrameType uint64

const (
	Padding FrameType = iota
	Ping
	ACK
	ResetStream
	StopSending
	Crypto
	NewToken
	Stream             FrameType = 0x08
	MaxData            FrameType = 0x10
	MaxStreamData      FrameType = 0x11
	MaxStreams         FrameType = 0x12
	DataBlocked        FrameType = 0x14
	StreamDataBlocked  FrameType = 0x15
	StreamsBlocked     FrameType = 0x16
	NewConnectionID    FrameType = 0x18
	RetireConnectionID FrameType = 0x19
	PathChallenge      FrameType = 0x1a
	PathResponse       FrameType = 0x1b
	ConnectionClose    FrameType = 0x1c
)

type Frame struct {
	Type       FrameType
	StreamID   uint64
	Offset     uint64
	Length     uint64
	Fin        bool
	Data       []byte
	LargestAck uint64
	AckDelay   uint64
	Ranges     [][2]uint64
	ErrorCode  uint64
	Reason     string
	Token      [8]byte
}

func (f Frame) Encode() ([]byte, error) {
	t, _ := EncodeVarInt(uint64(f.Type))
	switch f.Type {
	case Padding:
		return t, nil
	case Ping:
		return t, nil
	case ACK:
		out := append([]byte{}, t...)
		a, _ := EncodeVarInt(f.LargestAck)
		d, _ := EncodeVarInt(f.AckDelay)
		out = append(out, a...)
		out = append(out, d...)
		r, _ := EncodeVarInt(uint64(len(f.Ranges)))
		out = append(out, r...)
		for _, x := range f.Ranges {
			s, _ := EncodeVarInt(x[0])
			e, _ := EncodeVarInt(x[1])
			out = append(out, s...)
			out = append(out, e...)
		}
		return out, nil
	case Crypto:
		return encodeLenData(t, f.Offset, f.Data)
	case Stream:
		typ := uint64(Stream)
		if f.Fin {
			typ |= 1
		}
		tt, _ := EncodeVarInt(typ)
		out := append([]byte{}, tt...)
		sid, _ := EncodeVarInt(f.StreamID)
		out = append(out, sid...)
		off, _ := EncodeVarInt(f.Offset)
		out = append(out, off...)
		return appendLen(out, f.Data)
	case MaxData:
		return encodeOne(t, f.Length)
	case PathChallenge, PathResponse:
		return append(t, f.Token[:]...), nil
	case ConnectionClose:
		out := append([]byte{}, t...)
		c, _ := EncodeVarInt(f.ErrorCode)
		out = append(out, c...)
		return appendLen(out, []byte(f.Reason))
	default:
		return nil, fmt.Errorf("unsupported frame type 0x%x", f.Type)
	}
}
func encodeOne(p []byte, v uint64) ([]byte, error) {
	x, e := EncodeVarInt(v)
	return append(p, x...), e
}
func encodeLenData(p []byte, off uint64, d []byte) ([]byte, error) {
	o, _ := EncodeVarInt(off)
	return appendLen(append(p, o...), d)
}
func appendLen(p, d []byte) ([]byte, error) {
	l, e := EncodeVarInt(uint64(len(d)))
	if e != nil {
		return nil, e
	}
	return append(append(p, l...), d...), nil
}
func DecodeFrames(b []byte) ([]Frame, error) {
	var out []Frame
	for len(b) > 0 {
		t, n, e := DecodeVarInt(b)
		var v, l uint64
		if e != nil {
			return nil, e
		}
		b = b[n:]
		f := Frame{Type: FrameType(t)}
		switch {
		case t == 0:
			out = append(out, f)
		case t == 1:
			out = append(out, f)
		case t == 0x02:
			v, n, e = DecodeVarInt(b)
			if e != nil {
				return nil, e
			}
			f.LargestAck = v
			b = b[n:]
			v, n, e = DecodeVarInt(b)
			if e != nil {
				return nil, e
			}
			f.AckDelay = v
			b = b[n:]
			v, n, e = DecodeVarInt(b)
			if e != nil {
				return nil, e
			}
			b = b[n:]
			if v > 1024 {
				return nil, fmt.Errorf("ack ranges exceed limit")
			}
			for i := uint64(0); i < v; i++ {
				a, nn, e := DecodeVarInt(b)
				if e != nil {
					return nil, e
				}
				b = b[nn:]
				z, nn, e := DecodeVarInt(b)
				if e != nil {
					return nil, e
				}
				b = b[nn:]
				f.Ranges = append(f.Ranges, [2]uint64{a, z})
			}
			out = append(out, f)
		case t == 0x06 || t == 0x10:
			v, n, e = DecodeVarInt(b)
			if e != nil {
				return nil, e
			}
			b = b[n:]
			if t == 0x10 {
				f.Length = v
				out = append(out, f)
				continue
			}
			l, nn, e := DecodeVarInt(b)
			if e != nil {
				return nil, e
			}
			b = b[nn:]
			if l > uint64(len(b)) {
				return nil, fmt.Errorf("frame data truncated")
			}
			f.Offset = v
			f.Data = append([]byte(nil), b[:l]...)
			b = b[l:]
			out = append(out, f)
		case t >= 0x08 && t <= 0x0f:
			sid, nn, e := DecodeVarInt(b)
			if e != nil {
				return nil, e
			}
			b = b[nn:]
			off, nn, e := DecodeVarInt(b)
			if e != nil {
				return nil, e
			}
			b = b[nn:]
			l, nn, e := DecodeVarInt(b)
			if e != nil {
				return nil, e
			}
			b = b[nn:]
			if l > uint64(len(b)) {
				return nil, fmt.Errorf("stream data truncated")
			}
			f.StreamID, f.Offset = sid, off
			f.Fin = t&1 == 1
			f.Data = append([]byte(nil), b[:l]...)
			b = b[l:]
			out = append(out, f)
		case t == 0x1a || t == 0x1b:
			if len(b) < 8 {
				return nil, fmt.Errorf("path token truncated")
			}
			copy(f.Token[:], b[:8])
			b = b[8:]
			out = append(out, f)
		case t == 0x1c:
			v, n, e = DecodeVarInt(b)
			if e != nil {
				return nil, e
			}
			b = b[n:]
			l, n, e = DecodeVarInt(b)
			if e != nil {
				return nil, e
			}
			b = b[n:]
			if l > uint64(len(b)) {
				return nil, fmt.Errorf("close reason truncated")
			}
			f.ErrorCode = v
			f.Reason = string(b[:l])
			b = b[l:]
			out = append(out, f)
		default:
			return nil, fmt.Errorf("unsupported frame type 0x%x", t)
		}
	}
	return out, nil
}

var encodeFramesBuf []byte

func EncodeFrames(fs []Frame) ([]byte, error) {
	out := encodeFramesBuf[:0]
	for _, f := range fs {
		b, e := f.Encode()
		if e != nil {
			return nil, e
		}
		out = append(out, b...)
	}
	encodeFramesBuf = out
	return out, nil
}

var _ = binary.BigEndian
