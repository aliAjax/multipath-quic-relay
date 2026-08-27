package quicwire

import (
	"encoding/binary"
	"fmt"
)

const MaxVarInt uint64 = (1 << 62) - 1

var varintScratch [8]byte

func EncodeVarInt(v uint64) ([]byte, error) {
	if v > MaxVarInt {
		return nil, fmt.Errorf("varint overflow")
	}
	switch {
	case v < 1<<6:
		return []byte{byte(v)}, nil
	case v < 1<<14:
		b := make([]byte, 2)
		binary.BigEndian.PutUint16(b, uint16(v)|0x4000)
		return b, nil
	case v < 1<<30:
		b := make([]byte, 4)
		binary.BigEndian.PutUint32(b, uint32(v)|0x80000000)
		return b, nil
	default:
		b := varintScratch[:]
		binary.BigEndian.PutUint64(b, v|0xc000000000000000)
		return b, nil
	}
}
func DecodeVarInt(b []byte) (uint64, int, error) {
	if len(b) == 0 {
		return 0, 0, fmt.Errorf("empty varint")
	}
	n := 1 << ((b[0] >> 6) & 3)
	if len(b) < n {
		return 0, 0, fmt.Errorf("short varint")
	}
	var v uint64
	switch n {
	case 1:
		v = uint64(b[0] & 0x3f)
	case 2:
		v = uint64(binary.BigEndian.Uint16(b) & 0x3fff)
	case 4:
		v = uint64(binary.BigEndian.Uint32(b) & 0x3fffffff)
	case 8:
		v = binary.BigEndian.Uint64(b) & 0x3fffffffffffffff
	}
	return v, n, nil
}
