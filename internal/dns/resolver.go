package dns

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/sunaipa5/mindpi/internal/config"
)

type Resolver interface {
	LookupHost(ctx context.Context, host string) ([]net.IP, error)
}

func BuildResolver(cfg config.DNSConfig) (Resolver, error) {
	timeout := time.Duration(cfg.TimeoutMS) * time.Millisecond
	switch cfg.Mode {
	case "system":
		return systemResolver{}, nil
	case "plain":
		return newPlainResolver(cfg.Plain.Server, timeout)
	case "doh":
		return newDoHResolver(cfg.DoH, timeout)
	case "dot":
		return newDoTResolver(cfg.DoT, timeout)
	case "dnscrypt":
		return nil, fmt.Errorf(
			"dnscrypt is not supported with stdlib only (requires XChaCha20-Poly1305); use mode=doh or mode=dot")
	default:
		return nil, fmt.Errorf("unknown dns.mode: %q", cfg.Mode)
	}
}

type systemResolver struct{}

func (systemResolver) LookupHost(ctx context.Context, host string) ([]net.IP, error) {
	return net.DefaultResolver.LookupIP(ctx, "ip", host)
}

const (
	qtypeA    = 1
	qtypeAAAA = 28
	qclassIN  = 1
)

func buildDNSQuery(id uint16, name string, qtype uint16) ([]byte, error) {
	hdr := make([]byte, 12)
	binary.BigEndian.PutUint16(hdr[0:2], id)
	binary.BigEndian.PutUint16(hdr[2:4], 0x0100) // RD=1
	binary.BigEndian.PutUint16(hdr[4:6], 1)      // QDCOUNT=1
	qname, err := encodeName(name)
	if err != nil {
		return nil, err
	}
	buf := append(hdr, qname...)
	buf = append(buf, byte(qtype>>8), byte(qtype), byte(qclassIN>>8), byte(qclassIN))
	return buf, nil
}

func encodeName(name string) ([]byte, error) {
	name = strings.TrimSuffix(name, ".")
	if name == "" {
		return []byte{0}, nil
	}
	var buf []byte
	for _, label := range strings.Split(name, ".") {
		if len(label) == 0 || len(label) > 63 {
			return nil, fmt.Errorf("invalid dns label: %q", label)
		}
		buf = append(buf, byte(len(label)))
		buf = append(buf, label...)
	}
	buf = append(buf, 0)
	return buf, nil
}

func decodeName(msg []byte, offset int) (string, int, error) {
	var labels []string
	orig := offset
	jumped := false
	for range 128 {
		if offset >= len(msg) {
			return "", 0, fmt.Errorf("truncated dns name")
		}
		l := int(msg[offset])
		if l == 0 {
			offset++
			if !jumped {
				orig = offset
			}
			return strings.Join(labels, "."), orig, nil
		}
		if l&0xC0 == 0xC0 {
			if offset+1 >= len(msg) {
				return "", 0, fmt.Errorf("truncated dns pointer")
			}
			ptr := int(binary.BigEndian.Uint16(msg[offset:offset+2]) & 0x3FFF)
			if !jumped {
				orig = offset + 2
				jumped = true
			}
			offset = ptr
			continue
		}
		if l&0xC0 != 0 {
			return "", 0, fmt.Errorf("invalid dns label prefix: 0x%02x", l)
		}
		offset++
		if offset+l > len(msg) {
			return "", 0, fmt.Errorf("truncated dns label")
		}
		labels = append(labels, string(msg[offset:offset+l]))
		offset += l
	}
	return "", 0, fmt.Errorf("dns name too long or pointer loop")
}

func parseDNSResponse(msg []byte, expectID uint16) ([]net.IP, error) {
	if len(msg) < 12 {
		return nil, fmt.Errorf("dns response too short")
	}
	id := binary.BigEndian.Uint16(msg[0:2])
	if id != expectID {
		return nil, fmt.Errorf("dns id mismatch: %d != %d", id, expectID)
	}
	rcode := binary.BigEndian.Uint16(msg[2:4]) & 0xF
	if rcode != 0 {
		return nil, fmt.Errorf("dns rcode=%d", rcode)
	}
	qd := int(binary.BigEndian.Uint16(msg[4:6]))
	an := int(binary.BigEndian.Uint16(msg[6:8]))
	off := 12
	for range qd {
		_, next, err := decodeName(msg, off)
		if err != nil {
			return nil, err
		}
		off = next + 4 // QTYPE + QCLASS
		if off > len(msg) {
			return nil, fmt.Errorf("truncated dns question")
		}
	}
	var ips []net.IP
	for range an {
		_, next, err := decodeName(msg, off)
		if err != nil {
			return nil, err
		}
		off = next
		if off+10 > len(msg) {
			return nil, fmt.Errorf("truncated dns answer header")
		}
		rtype := binary.BigEndian.Uint16(msg[off : off+2])
		rclass := binary.BigEndian.Uint16(msg[off+2 : off+4])
		rdlen := int(binary.BigEndian.Uint16(msg[off+8 : off+10]))
		off += 10
		if off+rdlen > len(msg) {
			return nil, fmt.Errorf("truncated dns rdata")
		}
		rdata := msg[off : off+rdlen]
		off += rdlen
		if rclass != qclassIN {
			continue
		}
		switch rtype {
		case qtypeA:
			if rdlen == 4 {
				ip := make(net.IP, 4)
				copy(ip, rdata)
				ips = append(ips, ip)
			}
		case qtypeAAAA:
			if rdlen == 16 {
				ip := make(net.IP, 16)
				copy(ip, rdata)
				ips = append(ips, ip)
			}
		}
	}
	return ips, nil
}

// ---- plain UDP DNS ----

type plainResolver struct {
	server  string
	timeout time.Duration
}

func newPlainResolver(server string, timeout time.Duration) (*plainResolver, error) {
	if server == "" {
		return nil, fmt.Errorf("plain.server is required")
	}
	return &plainResolver{server: server, timeout: timeout}, nil
}

func (r *plainResolver) LookupHost(ctx context.Context, host string) ([]net.IP, error) {
	ips, err := r.lookup(ctx, host, qtypeA)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return r.lookup(ctx, host, qtypeAAAA)
	}
	return ips, nil
}

func (r *plainResolver) lookup(ctx context.Context, host string, qtype uint16) ([]net.IP, error) {
	id := newQueryID()
	query, err := buildDNSQuery(id, host, qtype)
	if err != nil {
		return nil, err
	}
	d := net.Dialer{Timeout: r.timeout}
	conn, err := d.DialContext(ctx, "udp", r.server)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	deadline := time.Now().Add(r.timeout)
	if cd, ok := ctx.Deadline(); ok && cd.Before(deadline) {
		deadline = cd
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() {
		_ = conn.SetDeadline(time.Now())
	})
	defer stop()

	if _, err := conn.Write(query); err != nil {
		return nil, err
	}
	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, err
	}
	return parseDNSResponse(buf[:n], id)
}
