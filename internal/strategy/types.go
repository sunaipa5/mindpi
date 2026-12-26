package strategy

import "net"

// Strategy wraps a TCP connection to apply an anti-DPI technique.
type Strategy interface {
	Apply(net.Conn) net.Conn
}

type Config struct {
	Type    string        `json:"type"`
	Frag    FragConfig    `json:"frag"`
	Split   SplitConfig   `json:"split"`
	SNIFrag SNIFragConfig `json:"snifrag"`
	Chain   []string      `json:"chain"`
}

type FragConfig struct {
	Min     int `json:"min"`
	Max     int `json:"max"`
	DelayMS int `json:"delay_ms"`
	Budget  int `json:"budget"`
}

type SplitConfig struct {
	Positions []int `json:"positions"`
	DelayMS   int   `json:"delay_ms"`
}

type SNIFragConfig struct {
	DelayMS     int `json:"delay_ms"`
	FallbackPos int `json:"fallback_pos"`
}
