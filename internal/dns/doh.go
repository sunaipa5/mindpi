package dns

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sunaipa5/mindpi/internal/config"
)

type dohResolver struct {
	url    string
	client *http.Client
}

func newDoHResolver(cfg config.DoHConfig, timeout time.Duration) (*dohResolver, error) {
	if cfg.URL == "" {
		return nil, fmt.Errorf("doh.url is required")
	}
	parsedURL, err := url.Parse(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("invalid doh.url: %w", err)
	}
	targetHost := parsedURL.Hostname()
	if targetHost == "" {
		return nil, fmt.Errorf("invalid doh.url: missing host")
	}

	bootstrapIP := cfg.BootstrapIP
	transport := &http.Transport{
		ForceAttemptHTTP2: true,
		TLSClientConfig: &tls.Config{
			ServerName: cfg.SNI,
			MinVersion: tls.VersionTLS12,
		},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				host = addr
				port = "443"
			}
			dialAddr := addr
			if bootstrapIP != "" && strings.EqualFold(host, targetHost) {
				dialAddr = net.JoinHostPort(bootstrapIP, port)
			}
			d := &net.Dialer{Timeout: timeout}
			return d.DialContext(ctx, network, dialAddr)
		},
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("stopped after 10 redirects")
			}
			if !strings.EqualFold(req.URL.Hostname(), targetHost) {
				return fmt.Errorf("refusing cross-host doh redirect to %q", req.URL.Hostname())
			}
			return nil
		},
	}

	return &dohResolver{
		url:    cfg.URL,
		client: client,
	}, nil
}

func (r *dohResolver) LookupHost(ctx context.Context, host string) ([]net.IP, error) {
	ips, err := r.lookup(ctx, host, qtypeA)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return r.lookup(ctx, host, qtypeAAAA)
	}
	return ips, nil
}

func (r *dohResolver) lookup(ctx context.Context, host string, qtype uint16) ([]net.IP, error) {
	// RFC 8484 §4.1 recommends DNS ID 0 for DoH queries.
	const id uint16 = 0
	query, err := buildDNSQuery(id, host, qtype)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.url, bytes.NewReader(query))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("doh status=%d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return nil, err
	}
	return parseDNSResponse(body, id)
}
