package config

import (
	"github.com/sunaipa5/mindpi/internal/strategy"
)

type Config struct {
	Listen   string          `json:"listen"`
	Strategy strategy.Config `json:"strategy"`
	DNS      DNSConfig       `json:"dns"`
}

type DNSConfig struct {
	Mode      string         `json:"mode"`
	TimeoutMS int            `json:"timeout_ms"`
	DoH       DoHConfig      `json:"doh"`
	DoT       DoTConfig      `json:"dot"`
	Plain     PlainDNSConfig `json:"plain"`
}

type DoHConfig struct {
	URL         string `json:"url"`
	SNI         string `json:"sni"`
	BootstrapIP string `json:"bootstrap_ip"`
}

type DoTConfig struct {
	Addr        string `json:"addr"`
	SNI         string `json:"sni"`
	BootstrapIP string `json:"bootstrap_ip"`
}

type PlainDNSConfig struct {
	Server string `json:"server"`
}
