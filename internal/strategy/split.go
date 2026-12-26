package strategy

import (
	"io"
	"net"
	"sync"
	"time"
)

// SplitStrategy splits the outbound stream at fixed byte offsets.
type SplitStrategy struct {
	Positions []int
	Delay     time.Duration
}

func (s SplitStrategy) Apply(c net.Conn) net.Conn {
	return &splitConn{
		Conn:      c,
		positions: s.Positions,
		delay:     s.Delay,
	}
}

type splitConn struct {
	net.Conn
	positions []int
	delay     time.Duration

	mu   sync.Mutex
	sent int
	idx  int
}

func (c *splitConn) Write(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.idx >= len(c.positions) {
		return c.Conn.Write(b)
	}

	total := 0
	for len(b) > 0 && c.idx < len(c.positions) {
		cut := c.positions[c.idx] - c.sent
		if cut <= 0 {
			c.idx++
			continue
		}
		n := min(cut, len(b))

		w, err := c.Conn.Write(b[:n])
		total += w
		c.sent += w
		if err != nil {
			return total, err
		}
		if w == 0 {
			return total, io.ErrShortWrite
		}

		b = b[w:]
		if c.sent >= c.positions[c.idx] {
			c.idx++
			if len(b) > 0 && c.delay > 0 {
				time.Sleep(c.delay)
			}
		}
	}

	if len(b) > 0 {
		w, err := c.Conn.Write(b)
		total += w
		return total, err
	}
	return total, nil
}

func (c *splitConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return nil
}
