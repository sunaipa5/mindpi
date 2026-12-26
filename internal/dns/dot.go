package dns

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/sunaipa5/mindpi/internal/config"
)

type dotResolver struct {
	addr        string
	sni         string
	bootstrapIP string
	timeout     time.Duration
}

func newDoTResolver(cfg config.DoTConfig, timeout time.Duration) (*dotResolver, error) {
	if cfg.Addr == "" {
		return nil, fmt.Errorf("dot.addr is required")
	}
	sni := cfg.SNI
	if sni == "" {
		host, _, err := net.SplitHostPort(cfg.Addr)
		if err != nil {
			host = cfg.Addr
		}
		sni = host
	}
	if sni == "" {
		return nil, fmt.Errorf("dot.sni is required")
	}
	return &dotResolver{
		addr:        cfg.Addr,
		sni:         sni,
		bootstrapIP: cfg.BootstrapIP,
		timeout:     timeout,
	}, nil
}

func (r *dotResolver) LookupHost(ctx context.Context, host string) ([]net.IP, error) {
	conn, stop, err := r.dial(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	defer stop()

	ips, err := r.query(conn, host, qtypeA)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return r.query(conn, host, qtypeAAAA)
	}
	return ips, nil
}

func (r *dotResolver) dial(ctx context.Context) (*tls.Conn, func() bool, error) {
	dialAddr := r.addr
	if r.bootstrapIP != "" {
		_, port, err := net.SplitHostPort(r.addr)
		if err != nil {
			port = "853"
		}
		dialAddr = net.JoinHostPort(r.bootstrapIP, port)
	}
	d := &net.Dialer{Timeout: r.timeout}
	raw, err := d.DialContext(ctx, "tcp", dialAddr)
	if err != nil {
		return nil, nil, err
	}
	conn := tls.Client(raw, &tls.Config{ServerName: r.sni, MinVersion: tls.VersionTLS12})

	deadline := time.Now().Add(r.timeout)
	if cd, ok := ctx.Deadline(); ok && cd.Before(deadline) {
		deadline = cd
	}
	if err := conn.SetDeadline(deadline); err != nil {
		conn.Close()
		return nil, nil, err
	}
	stop := context.AfterFunc(ctx, func() {
		_ = conn.SetDeadline(time.Now())
	})
	if err := conn.HandshakeContext(ctx); err != nil {
		stop()
		conn.Close()
		return nil, nil, err
	}
	return conn, stop, nil
}

func (r *dotResolver) query(conn *tls.Conn, host string, qtype uint16) ([]net.IP, error) {
	id := newQueryID()
	query, err := buildDNSQuery(id, host, qtype)
	if err != nil {
		return nil, err
	}
	// RFC 7858: 2-byte length prefix
	frame := make([]byte, 2+len(query))
	binary.BigEndian.PutUint16(frame[:2], uint16(len(query)))
	copy(frame[2:], query)
	if _, err := conn.Write(frame); err != nil {
		return nil, err
	}
	var lenBuf [2]byte
	if _, err := io.ReadFull(conn, lenBuf[:]); err != nil {
		return nil, err
	}
	respLen := int(binary.BigEndian.Uint16(lenBuf[:]))
	if respLen == 0 {
		return nil, fmt.Errorf("empty dot response")
	}
	resp := make([]byte, respLen)
	if _, err := io.ReadFull(conn, resp); err != nil {
		return nil, err
	}
	return parseDNSResponse(resp, id)
}
