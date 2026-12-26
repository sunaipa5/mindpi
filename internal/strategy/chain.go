package strategy

import "slices"

import "net"

// ChainStrategy wraps a connection with multiple strategies in order.
type ChainStrategy struct {
	Strategies []Strategy
}

func (s ChainStrategy) Apply(c net.Conn) net.Conn {
	// Wrap in reverse so Strategies[0] receives writes first.
	for _, v := range slices.Backward(s.Strategies) {
		c = v.Apply(c)
	}
	return c
}
