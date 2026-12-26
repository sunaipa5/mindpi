package strategy

import (
	"math/rand/v2"
	"net"
	"sync"
	"time"
)

// FragStrategy splits the first Budget bytes into small TCP segments.
type FragStrategy struct {
	Min, Max, Budget int
	Delay            time.Duration
}

func (s FragStrategy) Apply(c net.Conn) net.Conn {
	return &fragConn{
		Conn:   c,
		min:    s.Min,
		max:    s.Max,
		budget: s.Budget,
		delay:  s.Delay,
	}
}

type fragConn struct {
	net.Conn
	min, max, budget int
	delay            time.Duration

	mu   sync.Mutex
	sent int
}

func (c *fragConn) Write(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.sent >= c.budget {
		return c.Conn.Write(b)
	}

	span := 0
	if c.max > c.min {
		span = c.max - c.min + 1
	}

	total := 0
	for len(b) > 0 && c.sent < c.budget {
		n := c.min
		if span > 0 {
			n += rand.IntN(span)
		}
		if n > len(b) {
			n = len(b)
		}

		w, err := c.Conn.Write(b[:n])
		total += w
		c.sent += w
		if err != nil {
			return total, err
		}

		b = b[w:]
		if len(b) > 0 && c.delay > 0 {
			time.Sleep(c.delay)
		}
	}

	if len(b) > 0 {
		w, err := c.Conn.Write(b)
		total += w
		return total, err
	}
	return total, nil
}

func (c *fragConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return nil
}
