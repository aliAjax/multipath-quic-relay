package udptransport

import (
	"context"
	"fmt"
	"github.com/acme/multipath-quic-relay/pkg/quicwire"
	"net"
	"time"
)

type Listener struct{ Conn *net.UDPConn }

func Listen(addr string) (*Listener, error) {
	a, e := net.ResolveUDPAddr("udp", addr)
	if e != nil {
		return nil, e
	}
	c, e := net.ListenUDP("udp", a)
	if e != nil {
		return nil, e
	}
	return &Listener{Conn: c}, nil
}
func (l *Listener) Serve(ctx context.Context, onPacket func(net.Addr, quicwire.Header, []quicwire.Frame)) {
	buf := make([]byte, 64<<10)
	for {
		_ = l.Conn.SetReadDeadline(deadline(ctx))
		n, a, e := l.Conn.ReadFromUDP(buf)
		if e != nil {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		h, off, e := quicwire.DecodeHeader(buf[:n])
		if e != nil {
			continue
		}
		fs, e := quicwire.DecodeFrames(buf[off:n])
		if e != nil {
			continue
		}
		onPacket(a, h, fs)
	}
}
func deadline(ctx context.Context) time.Time {
	if d, ok := ctx.Deadline(); ok {
		return d
	}
	return time.Now().Add(time.Second)
}
func (l *Listener) Close() error {
	if l.Conn == nil {
		return fmt.Errorf("listener closed")
	}
	return l.Conn.Close()
}
