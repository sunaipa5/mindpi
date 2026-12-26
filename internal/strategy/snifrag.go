package strategy

import (
	"net"
	"sync"
	"time"
)

// SNIFragStrategy splits the first TLS ClientHello at the middle of its SNI hostname.
type SNIFragStrategy struct {
	Delay       time.Duration
	FallbackPos int
}

func (s SNIFragStrategy) Apply(c net.Conn) net.Conn {
	return &sniFragConn{
		Conn:        c,
		delay:       s.Delay,
		fallbackPos: s.FallbackPos,
	}
}

type sniFragConn struct {
	net.Conn
	delay       time.Duration
	fallbackPos int

	mu   sync.Mutex
	done bool
}

func (c *sniFragConn) Write(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(b) == 0 {
		return 0, nil
	}
	if c.done {
		return c.Conn.Write(b)
	}
	c.done = true

	cut := 0
	if start, end, ok := findSNIRange(b); ok {
		cut = start + (end-start)/2
	} else if c.fallbackPos > 0 && c.fallbackPos < len(b) {
		cut = c.fallbackPos
	}

	if cut <= 0 || cut >= len(b) {
		return c.Conn.Write(b)
	}

	w1, err := c.Conn.Write(b[:cut])
	if err != nil {
		return w1, err
	}
	if w1 < cut {
		w2, err := c.Conn.Write(b[w1:])
		return w1 + w2, err
	}
	if c.delay > 0 {
		time.Sleep(c.delay)
	}
	w2, err := c.Conn.Write(b[w1:])
	return w1 + w2, err
}

func (c *sniFragConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return nil
}
