package dialer

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"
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
	if ip, err := netip.ParseAddr(host); err == nil {
		return d.dialIP(ctx, network, addr, ip, d.timeout)
	}

	var addrs []netip.Addr
	switch {
	case isLoopbackHost(host):
		addrs = []netip.Addr{netip.AddrFrom4([4]byte{127, 0, 0, 1}), netip.IPv6Loopback()}
	case isLocalNetworkHost(host):
		lookupCtx, lookupCancel := context.WithTimeout(ctx, d.timeout)
		addrs, err = net.DefaultResolver.LookupNetIP(lookupCtx, "ip", host)
		lookupCancel()
		if err != nil {
			return nil, fmt.Errorf("local dns %s: %w", host, err)
		}
	default:
		var ips []net.IP
		ips, err = d.resolver.LookupHost(ctx, host)
		if err != nil {
			return nil, fmt.Errorf("dns %s: %w", host, err)
		}
		addrs = netIPsToAddrs(ips)
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("dns %s: no addresses found", host)
	}

	dialCtx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()

	attemptTimeout := d.timeout
	if len(addrs) > 1 && attemptTimeout > 3*time.Second {
		attemptTimeout = 3 * time.Second
	}

	var lastErr error
	for _, ip := range addrs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := dialCtx.Err(); err != nil {
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, err
		}
		target := ip.Unmap()
		c, err := d.dialIP(dialCtx, network, net.JoinHostPort(target.String(), port), target, attemptTimeout)
		if err == nil {
			return c, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func (d *Dialer) dialIP(ctx context.Context, network, addr string, ip netip.Addr, timeout time.Duration) (net.Conn, error) {
	nd := &net.Dialer{Timeout: timeout}
	conn, err := nd.DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}
	if isLocalAddr(ip) {
		return conn, nil
	}
	return d.strategy.Apply(conn), nil
}

func netIPsToAddrs(ips []net.IP) []netip.Addr {
	addrs := make([]netip.Addr, 0, len(ips))
	for _, ip := range ips {
		if addr, ok := netip.AddrFromSlice(ip); ok {
			addrs = append(addrs, addr.Unmap())
		}
	}
	return addrs
}

func isLocalAddr(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()
}

func isLoopbackHost(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(host), ".")
	return h == "localhost" || strings.HasSuffix(h, ".localhost")
}

func isLocalNetworkHost(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(host), ".")
	if h == "" {
		return false
	}
	if !strings.Contains(h, ".") {
		return true
	}
	for _, suffix := range []string{".local", ".lan", ".home.arpa", ".internal"} {
		if strings.HasSuffix(h, suffix) {
			return true
		}
	}
	return false
}
