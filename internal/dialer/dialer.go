package dialer

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/sunaipa5/mindpi/internal/dns"
	"github.com/sunaipa5/mindpi/internal/strategy"
)

type Dialer struct {
	resolver dns.Resolver
	strategy strategy.Strategy
	timeout  time.Duration
}

func NewDialer(r dns.Resolver, s strategy.Strategy) *Dialer {
	return &Dialer{resolver: r, strategy: s, timeout: 10 * time.Second}
}

func (d *Dialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if ip := net.ParseIP(host); ip != nil {
		return d.dialIP(ctx, network, addr, d.timeout)
	}
	ips, err := d.resolver.LookupHost(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("dns %s: %w", host, err)
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("dns %s: no addresses found", host)
	}

	dialCtx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()

	attemptTimeout := d.timeout
	if len(ips) > 1 && attemptTimeout > 3*time.Second {
		attemptTimeout = 3 * time.Second
	}

	var lastErr error
	for _, ip := range ips {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := dialCtx.Err(); err != nil {
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, err
		}
		c, err := d.dialIP(dialCtx, network, net.JoinHostPort(ip.String(), port), attemptTimeout)
		if err == nil {
			return c, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func (d *Dialer) dialIP(ctx context.Context, network, addr string, timeout time.Duration) (net.Conn, error) {
	nd := &net.Dialer{Timeout: timeout}
	conn, err := nd.DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}
	return d.strategy.Apply(conn), nil
}
