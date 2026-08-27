package quicwire

import "fmt"

type PacketType uint8

const (
	Initial PacketType = iota
	ZeroRTT
	Handshake
	Retry
	VersionNegotiation
	ShortHeader
)

type Header struct {
	Long            bool
	Type            PacketType
	Version         uint32
	DCID            []byte
	SCID            []byte
	Token           []byte
	PacketNumber    uint64
	PacketNumberLen int
	PayloadLength   uint64
}

func (h Header) Encode() ([]byte, error) {
	if h.Long {
		first := byte(0xc0) | (byte(h.Type) << 4) | byte(h.PacketNumberLen-1)
		out := []byte{first, byte(h.Version >> 24), byte(h.Version >> 16), byte(h.Version >> 8), byte(h.Version)}
		if len(h.DCID) > 20 || len(h.SCID) > 20 {
			return nil, fmt.Errorf("cid too long")
		}
		out = append(out, byte(len(h.DCID)))
		out = append(out, h.DCID...)
		out = append(out, byte(len(h.SCID)))
		out = append(out, h.SCID...)
		if h.Type == Initial {
			t, e := EncodeVarInt(uint64(len(h.Token)))
			if e != nil {
				return nil, e
			}
			out = append(out, t...)
			out = append(out, h.Token...)
		}
		l, e := EncodeVarInt(h.PayloadLength + uint64(h.PacketNumberLen))
		if e != nil {
			return nil, e
		}
		out = append(out, l...)
		return append(out, make([]byte, h.PacketNumberLen)...), nil
	}
	first := byte(0x40) | byte(h.PacketNumberLen-1)
	return append([]byte{first}, h.DCID...), nil
}
func DecodeHeader(b []byte) (Header, int, error) {
	if len(b) < 1 {
		return Header{}, 0, fmt.Errorf("empty header")
	}
	h := Header{Long: b[0]&0x80 != 0, PacketNumberLen: int(b[0]&3) + 1}
	if !h.Long {
		if len(b) < 2 {
			return h, 0, fmt.Errorf("short short-header")
		}
		h.Type = ShortHeader
		h.DCID = append([]byte(nil), b[1:]...)
		return h, len(b), nil
	}
	if len(b) < 6 {
		return h, 0, fmt.Errorf("short long-header")
	}
	h.Version = uint32(b[1])<<24 | uint32(b[2])<<16 | uint32(b[3])<<8 | uint32(b[4])
	p := 5
	dl := int(b[p])
	p++
	if p+dl > len(b) {
		return h, 0, fmt.Errorf("dcid truncated")
	}
	h.DCID = append([]byte(nil), b[p:p+dl]...)
	p += dl
	if p >= len(b) {
		return h, 0, fmt.Errorf("scid length missing")
	}
	sl := int(b[p])
	p++
	if p+sl > len(b) {
		return h, 0, fmt.Errorf("scid truncated")
	}
	h.SCID = append([]byte(nil), b[p:p+sl]...)
	p += sl
	h.Type = PacketType((b[0] >> 4) & 3)
	if h.Type == Initial {
		v, n, e := DecodeVarInt(b[p:])
		if e != nil {
			return h, 0, e
		}
		p += n
		if p+int(v) > len(b) {
			return h, 0, fmt.Errorf("token truncated")
		}
		h.Token = append([]byte(nil), b[p:p+int(v)]...)
		p += int(v)
	}
	v, n, e := DecodeVarInt(b[p:])
	if e != nil {
		return h, 0, e
	}
	h.PayloadLength = v
	p += n
	if p+h.PacketNumberLen > len(b) {
		return h, 0, fmt.Errorf("packet number truncated")
	}
	h.PacketNumber = uint64(b[p])
	return h, p + h.PacketNumberLen, nil
}
